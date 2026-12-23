package reporting

import (
	"cmp"
	"math"
	"slices"
	"strings"
	"time"

	"cloud-manager/internal/billing"
	"cloud-manager/internal/instance"
	"cloud-manager/internal/monitoring"
	"cloud-manager/internal/monitoring/history"
	"cloud-manager/internal/reporting"
	"cloud-manager/internal/rightsizing"
)

func buildUsageReport(period usagePeriod, inventory map[string]instance.InventoryVM, summaries map[string]*history.Summary, flavors []instance.Flavor, costs *billing.Report, issues []string, management string) UsageReport {
	report := UsageReport{
		Start: period.start, EndExclusive: period.end, Policy: rightsizing.DefaultPolicy(),
		Status: "complete", PeriodOpen: period.open,
		IdleCPU: history.IdleCPUPercent, HighLoad: history.HighLoadPercent,
		VMs: []VMUsage{}, ArchiveIssues: issues,
	}
	if period.open || len(issues) > 0 {
		report.Status = "partial"
	}
	seen := make(map[string]bool, len(inventory)+len(summaries))
	for id := range inventory {
		seen[id] = true
	}
	for id := range summaries {
		seen[id] = true
	}
	byVM := make(map[string]billing.VMReport)
	if costs != nil {
		report.Unattributed = &costs.Unattributed.Cost
		for _, vm := range costs.VMs {
			id := strings.ToLower(vm.ID)
			if id != "" {
				seen[id] = true
				byVM[id] = vm
			}
		}
	}
	ids := make([]string, 0, len(seen))
	for id := range seen {
		ids = append(ids, id)
	}
	slices.Sort(ids)
	for _, id := range ids {
		vm, present := inventory[id]
		vm.ID = id
		row := VMUsage{VM: vm, Present: present}
		if summary := summaries[id]; summary != nil {
			row.Workload, row.Utilization = summary.Workload, summary.Utilization
			for _, metric := range summary.Series {
				row.Hostname = cmp.Or(row.Hostname, metric.Labels["hostname"], metric.Labels["host"])
			}
		}
		if present && (row.Workload.CPU.CoveragePercent < 100 || row.Workload.RAM.CoveragePercent < 100) {
			report.Status = "partial"
		}
		if billed, ok := byVM[id]; ok {
			row.VM.Name = cmp.Or(row.VM.Name, billed.Name)
			row.Cost = &billed.Cost
		}
		row.VM.Name = cmp.Or(row.VM.Name, row.Hostname)
		if !present {
			row.VM.Status = "absent_from_nova"
		}
		allocation := row.Workload.Allocation
		hasEvidence := !allocation.From.IsZero()
		row.Advice = report.Policy.Recommend(rightsizing.Input{
			VM: vm, Present: present,
			Managed:           strings.EqualFold(id, management) || allocation.Protected,
			AllocationKnown:   hasEvidence && !allocation.From.After(period.start) && !allocation.Through.Before(period.end) && len(issues) == 0,
			AllocationChanged: allocation.Changed || hasEvidence && vm.Shape.VCPUs > 0 && !history.SameAllocation(allocation.Shape, vm.Shape),
			CPU:               row.Workload.CPU, RAM: row.Workload.RAM, Available: row.Workload.Available, Swap: row.Workload.Swap,
		}, flavors)
		report.VMs = append(report.VMs, row)
	}
	return report
}

func usageSheet(report UsageReport) reporting.Sheet {
	sheet := reporting.Sheet{Name: "Нагрузка ВМ", Columns: []reporting.Column{
		{Header: "name", Width: 32}, {Header: "current_vcpu", Width: 16}, {Header: "recommended_vcpu", Width: 20},
		{Header: "current_ram_gib", Width: 19, Decimal: true}, {Header: "recommended_ram_gib", Width: 23, Decimal: true},
		{Header: "recommended_flavor", Width: 24}, {Header: "recommendation", Width: 23}, {Header: "reason", Width: 54},
		{Header: "cost_total", Width: 18, Decimal: true}, {Header: "cost_money", Width: 18, Decimal: true}, {Header: "cost_bonus", Width: 18, Decimal: true},
	}}
	sheet.Columns = append(sheet.Columns, utilizationColumns("cpu")...)
	sheet.Columns = append(sheet.Columns, utilizationColumns("ram")...)
	sheet.Columns = append(sheet.Columns,
		reporting.Column{Header: "cpu_idle_percent", Width: 19, Decimal: true},
		reporting.Column{Header: "cpu_high_percent", Width: 19, Decimal: true},
		reporting.Column{Header: "ram_high_percent", Width: 19, Decimal: true},
		reporting.Column{Header: "vm_uuid", Width: 40}, reporting.Column{Header: "status", Width: 19},
		reporting.Column{Header: "flavor", Width: 23}, reporting.Column{Header: "zone", Width: 18},
		reporting.Column{Header: "hostname", Width: 26}, reporting.Column{Header: "ip_addresses", Width: 32},
		reporting.Column{Header: "cpu_samples", Width: 15}, reporting.Column{Header: "ram_samples", Width: 15},
		reporting.Column{Header: "cpu_coverage_percent", Width: 23, Decimal: true},
		reporting.Column{Header: "ram_coverage_percent", Width: 23, Decimal: true},
		reporting.Column{Header: "ram_available_min", Width: 20, Decimal: true},
		reporting.Column{Header: "swap_max", Width: 15, Decimal: true},
	)
	for _, row := range report.VMs {
		var recommended instance.Flavor
		if row.Advice.Recommended != nil {
			recommended = *row.Advice.Recommended
		}
		calculatedCPU, calculatedRAM := positive(recommended.VCPUs), gib(recommended.RAMMiB)
		if row.Advice.Preliminary {
			calculatedCPU = positive(row.Advice.RequiredVCPUs)
			calculatedRAM = gib(int(math.Ceil(row.Advice.RequiredRAMMiB)))
		}
		var total, money, bonus any
		if row.Cost != nil {
			total = reporting.DecimalCell(row.Cost.Total.String())
			money = reporting.DecimalCell(row.Cost.Money.String())
			bonus = reporting.DecimalCell(row.Cost.Bonus.String())
		}
		values := []any{
			row.VM.Name, positive(row.VM.Shape.VCPUs), calculatedCPU,
			gib(row.VM.Shape.RAMMiB), calculatedRAM, recommended.Name, string(row.Advice.Status), row.Advice.Reason,
			total, money, bonus,
		}
		values = append(values, utilizationValues(row.Workload.CPU)...)
		values = append(values, utilizationValues(row.Workload.RAM)...)
		values = append(values,
			optionalNumber(row.Utilization.CPUIdle), optionalNumber(row.Utilization.CPUHigh), optionalNumber(row.Utilization.RAMHigh),
			row.VM.ID, row.VM.Status, row.VM.Flavor, row.VM.Zone, row.Hostname, strings.Join(row.VM.Addresses, ", "),
			row.Workload.CPU.Samples, row.Workload.RAM.Samples, row.Workload.CPU.CoveragePercent, row.Workload.RAM.CoveragePercent,
			optionalNumber(row.Workload.Available.Min), optionalNumber(row.Workload.Swap.Max),
		)
		sheet.Rows = append(sheet.Rows, values)
	}
	label := "Период"
	end := report.EndExclusive.AddDate(0, 0, -1).Format(time.DateOnly)
	if report.Status == "partial" {
		label += " (partial)"
	}
	if report.PeriodOpen {
		end = report.EndExclusive.Format(time.DateTime)
	}
	sheet.Footer = [][]any{{label, report.Start.Format(time.DateOnly) + " — " + end, report.Start.Location().String()}}
	if report.Unattributed != nil {
		sheet.Footer = append(sheet.Footer, []any{"Непривязанные расходы", nil, nil, nil, nil, nil, nil, nil, reporting.DecimalCell(report.Unattributed.Total.String())})
	}
	return sheet
}

func utilizationColumns(prefix string) []reporting.Column {
	fields := []string{"min", "avg", "median", "p95", "max"}
	columns := make([]reporting.Column, 0, len(fields))
	for _, name := range fields {
		columns = append(columns, reporting.Column{Header: prefix + "_" + name, Width: 14, Decimal: true})
	}
	return columns
}

func utilizationValues(summary monitoring.Summary) []any {
	return []any{
		optionalNumber(summary.Min), optionalNumber(summary.Avg), optionalNumber(summary.Median),
		optionalNumber(summary.P95), optionalNumber(summary.Max),
	}
}

func optionalNumber(value *float64) any {
	if value == nil {
		return nil
	}
	return *value
}

func positive(value int) any {
	if value <= 0 {
		return nil
	}
	return value
}

func gib(value int) any {
	if value <= 0 {
		return nil
	}
	return float64(value) / 1024
}
