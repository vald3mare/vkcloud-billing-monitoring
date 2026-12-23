package rightsizing

import (
	"cmp"
	"math"
	"slices"
	"strings"

	"cloud-manager/internal/instance"
	"cloud-manager/internal/monitoring"
)

func (p Policy) Recommend(in Input, flavors []instance.Flavor) Advice {
	current := in.VM.Shape
	specialization := current.Specialization()
	switch {
	case !in.Present:
		return Advice{Status: ManualReview, Reason: "ВМ отсутствует в Nova"}
	case in.Managed || in.VM.Protected:
		return Advice{Status: ManualReview, Reason: "Управляющая или защищённая ВМ"}
	case specialization != "":
		return Advice{Status: ManualReview, Reason: "Специализированный flavor (" + specialization + ")"}
	case in.AllocationChanged || strings.Contains(in.VM.Status, "RESIZE"):
		return Advice{Status: ManualReview, Reason: "Конфигурация ВМ менялась или меняется сейчас"}
	case current.VCPUs <= 0 || current.RAMMiB <= 0:
		return Advice{Status: InsufficientData, Reason: "Nova не вернула текущие vCPU и RAM"}
	case !in.AllocationKnown:
		advice := p.requirements(in)
		if advice.RequiredVCPUs > 0 || advice.RequiredRAMMiB > 0 {
			advice.Status = ManualReview
			advice.Reason = "Предварительный расчёт по текущей конфигурации. Историческая конфигурация не подтверждена"
			advice.Preliminary = true
			return advice
		}
		return Advice{Status: InsufficientData, Reason: "Нет подтверждённой истории конфигурации ВМ на границах периода"}
	case !sufficient(in.CPU, p.MinimumCoverage) || !sufficient(in.RAM, p.MinimumCoverage):
		return Advice{Status: InsufficientData, Reason: "Недостаточное покрытие CPU/RAM или отсутствуют P95 и максимум"}
	case !current.SpecsKnown || current.ID == "":
		return Advice{Status: ManualReview, Reason: "Не подтверждены параметры совместимости текущего flavor"}
	}

	advice := p.requirements(in)
	cpu, ram := advice.RequiredVCPUs, advice.RequiredRAMMiB
	if cpu > current.VCPUs || ram > float64(current.RAMMiB) {
		advice.Status, advice.Reason = UpsideReview, "P95 или пик указывают на возможную нехватку ресурсов"
		return advice
	}

	ramSafe := in.Available.Min != nil && *in.Available.Min >= p.MinimumAvailable && in.Available.CoveragePercent >= p.MinimumCoverage &&
		in.Swap.Max != nil && *in.Swap.Max == 0 && in.Swap.CoveragePercent >= p.MinimumCoverage
	minimumRAM := ram
	if !ramSafe {
		minimumRAM = float64(current.RAMMiB)
	}
	var eligible []instance.Flavor
	for _, flavor := range flavors {
		if !compatible(current, flavor) || flavor.VCPUs < cpu || float64(flavor.RAMMiB) < minimumRAM ||
			flavor.VCPUs > current.VCPUs || flavor.RAMMiB > current.RAMMiB ||
			(flavor.VCPUs == current.VCPUs && flavor.RAMMiB == current.RAMMiB) {
			continue
		}
		eligible = append(eligible, flavor)
	}
	if len(eligible) == 0 {
		if !ramSafe && ram < float64(current.RAMMiB) {
			advice.Status, advice.Reason = ManualReview, "Для сокращения RAM нужны данные о доступной памяти и отсутствии swap"
		} else {
			advice.Status, advice.Reason = Keep, "В каталоге нет меньшего совместимого flavor с достаточными ресурсами"
		}
		return advice
	}
	best := slices.MinFunc(eligible, func(a, b instance.Flavor) int {
		return cmp.Or(cmp.Compare(a.VCPUs, b.VCPUs), cmp.Compare(a.RAMMiB, b.RAMMiB), cmp.Compare(a.ID, b.ID))
	})
	advice.Status, advice.Reason, advice.Recommended = Downsize, "Совместимый flavor укладывается в пределы P95 и пика", &best
	if !ramSafe {
		advice.Reason += ". Объём RAM сохранён из-за данных о памяти или swap"
	}
	return advice
}

func (p Policy) requirements(in Input) Advice {
	var advice Advice
	current := in.VM.Shape
	if sufficient(in.CPU, 0) {
		cpu := float64(current.VCPUs) * max(*in.CPU.P95/p.CPUTargetP95, *in.CPU.Max/p.CPUPeakLimit)
		advice.RequiredVCPUs = max(1, int(math.Ceil(cpu)))
	}
	if sufficient(in.RAM, 0) {
		advice.RequiredRAMMiB = float64(current.RAMMiB) * max(*in.RAM.P95/p.RAMTargetP95, *in.RAM.Max/p.RAMPeakLimit)
	}
	return advice
}

func sufficient(summary monitoring.Summary, coverage float64) bool {
	return summary.Samples > 0 && summary.CoveragePercent >= coverage && summary.P95 != nil && summary.Max != nil
}

func compatible(current, flavor instance.Flavor) bool {
	return flavor.ID != "" && flavor.SpecsKnown && flavor.Specialization() == "" && current.SameExtraSpecs(flavor) &&
		flavor.DiskGiB >= current.DiskGiB && flavor.EphemeralGiB >= current.EphemeralGiB &&
		flavor.SwapMiB >= current.SwapMiB
}
