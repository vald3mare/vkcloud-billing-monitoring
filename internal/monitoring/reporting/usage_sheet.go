package reporting

import (
	"cmp"
	"slices"
	"strings"

	"cloud-manager/internal/instance"
	"cloud-manager/internal/monitoring"
	"cloud-manager/internal/monitoring/history"
	"cloud-manager/internal/reporting"
)

type usageMetric struct {
	metricStats
	expected int64
	covered  float64
}

func usageSheet(period usagePeriod, inventory map[string]instance.InventoryVM, summaries map[string]*history.Summary, archiveIssues int) reporting.Sheet {
	sheet := reporting.Sheet{Name: "Нагрузка ВМ", Columns: []reporting.Column{
		{Header: "Имя ВМ", Width: 32}, {Header: "UUID", Width: 40}, {Header: "Hostname", Width: 28},
		{Header: "CPU среднее, %", Width: 21, Decimal: true}, {Header: "CPU максимум, %", Width: 22, Decimal: true},
		{Header: "RAM среднее, %", Width: 21, Decimal: true}, {Header: "RAM максимум, %", Width: 22, Decimal: true},
		{Header: "Покрытие CPU, %", Width: 22, Decimal: true}, {Header: "Покрытие RAM, %", Width: 22, Decimal: true},
		{Header: "Статус Nova", Width: 21}, {Header: "Зона", Width: 22}, {Header: "Тип ВМ", Width: 25}, {Header: "IP-адреса", Width: 40},
	}}
	seen := make(map[string]bool, len(inventory)+len(summaries))
	for id := range inventory {
		seen[id] = true
	}
	for id := range summaries {
		seen[id] = true
	}
	ids := make([]string, 0, len(seen))
	for id := range seen {
		ids = append(ids, id)
	}
	slices.Sort(ids)
	for _, id := range ids {
		vm, present := inventory[id]
		status := vm.Status
		if !present {
			status = "Нет в Nova"
		}
		var cpu, ram usageMetric
		var hostname string
		if summary := summaries[id]; summary != nil {
			for _, metric := range summary.Series {
				hostname = cmp.Or(hostname, metric.Labels["hostname"], metric.Labels["host"])
				switch metric.Query.Name {
				case monitoring.CPUUsagePercent:
					cpu.add(metric)
				case monitoring.RAMUsagePercent:
					ram.add(metric)
				}
			}
		}
		sheet.Rows = append(sheet.Rows, []any{
			cmp.Or(vm.Name, hostname), id, hostname, cpu.average(), cpu.peak(), ram.average(), ram.peak(),
			cpu.coverage(), ram.coverage(), status, vm.Zone, vm.Flavor, strings.Join(vm.Addresses, ", "),
		})
	}
	sheet.Footer = [][]any{{"Период", period.start.Format("2006-01-02") + " — " + period.end.AddDate(0, 0, -1).Format("2006-01-02"), period.start.Location().String()}}
	if archiveIssues > 0 {
		sheet.Footer = append(sheet.Footer, []any{"Ошибки в архиве", archiveIssues})
	}
	return sheet
}

func (m *usageMetric) add(metric history.MetricSummary) {
	m.metricStats.add(metric.Summary)
	m.expected += metric.ExpectedSamples
	m.covered += float64(metric.ExpectedSamples) * metric.Summary.CoveragePercent
}

func (m *usageMetric) average() any {
	if m.samples == 0 {
		return nil
	}
	return m.value
}

func (m *usageMetric) peak() any {
	if m.maximum == nil {
		return nil
	}
	return *m.maximum
}

func (m *usageMetric) coverage() float64 {
	if m.expected == 0 {
		return 0
	}
	return m.covered / float64(m.expected)
}
