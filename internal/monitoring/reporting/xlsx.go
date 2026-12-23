package reporting

import (
	"cmp"
	"context"
	"io"
	"math"
	"slices"
	"strings"
	"time"

	"cloud-manager/internal/monitoring"
	"cloud-manager/internal/reporting"
)

type vmMetrics struct {
	hostname string
	metrics  map[int]metricStats
}

type metricStats struct {
	value   float64
	samples int
	maximum *float64
}

func writeXLSX(ctx context.Context, output io.Writer, report monitoring.Report) error {
	sheet := reporting.Sheet{Name: "Метрики", Columns: []reporting.Column{
		{Header: "vm_uuid", Width: 40}, {Header: "hostname", Width: 28},
		{Header: "start", Width: 27}, {Header: "end", Width: 27},
	}}
	byVM := make(map[string]*vmMetrics)
	results := slices.Clone(report.Results)
	slices.SortStableFunc(results, func(a, b monitoring.Result) int {
		return cmp.Compare(metricOrder(a.Query.Name), metricOrder(b.Query.Name))
	})
	for _, result := range results {
		avgColumn := len(sheet.Columns)
		sheet.Columns = append(sheet.Columns, metricColumns(result.Query.Name)...)
		for _, line := range result.Series {
			id := strings.ToLower(line.Labels["vm_uuid"])
			if id == "" {
				continue
			}
			vm := byVM[id]
			if vm == nil {
				vm = &vmMetrics{metrics: make(map[int]metricStats)}
				byVM[id] = vm
			}
			vm.hostname = cmp.Or(vm.hostname, line.Labels["hostname"])
			stats := vm.metrics[avgColumn]
			stats.add(line.Summary)
			vm.metrics[avgColumn] = stats
		}
	}

	ids := make([]string, 0, len(byVM))
	for id := range byVM {
		ids = append(ids, id)
	}
	slices.Sort(ids)
	start := report.Start.UTC().Format(time.RFC3339Nano)
	end := report.End.UTC().Format(time.RFC3339Nano)
	for _, id := range ids {
		vm := byVM[id]
		row := make([]any, len(sheet.Columns))
		row[0], row[1], row[2], row[3] = id, vm.hostname, start, end
		for column, stats := range vm.metrics {
			if stats.samples > 0 {
				row[column] = stats.value
			}
			if stats.maximum != nil {
				row[column+1] = *stats.maximum
			}
		}
		sheet.Rows = append(sheet.Rows, row)
	}
	return reporting.WriteXLSX(ctx, output, sheet)
}

func (a *metricStats) add(summary monitoring.Summary) {
	if summary.Max != nil && (a.maximum == nil || *summary.Max > *a.maximum) {
		a.maximum = summary.Max
	}
	if summary.Avg == nil || summary.Samples == 0 {
		return
	}
	value := *summary.Avg
	weight := float64(summary.Samples) / float64(a.samples+summary.Samples)
	if math.Signbit(a.value) == math.Signbit(value) {
		a.value += (value - a.value) * weight
	} else {
		a.value = a.value*(1-weight) + value*weight
	}
	a.samples += summary.Samples
}

func metricOrder(name string) int {
	switch name {
	case monitoring.CPUUsagePercent:
		return 0
	case monitoring.RAMUsagePercent:
		return 1
	default:
		return 2
	}
}

func metricColumns(name string) []reporting.Column {
	average, maximum := name+" avg", name+" max"
	switch name {
	case monitoring.CPUUsagePercent:
		average, maximum = "CPU среднее, %", "CPU максимум, %"
	case monitoring.RAMUsagePercent:
		average, maximum = "RAM среднее, %", "RAM максимум, %"
	}
	return []reporting.Column{
		{Header: average, Width: 23, Decimal: true},
		{Header: maximum, Width: 23, Decimal: true},
	}
}
