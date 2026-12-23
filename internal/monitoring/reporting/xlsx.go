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
	averages map[int]metricAverage
}

type metricAverage struct {
	value   float64
	samples int
}

func writeXLSX(ctx context.Context, output io.Writer, report monitoring.Report) error {
	sheet := reporting.Sheet{Name: "Метрики", Columns: []reporting.Column{
		{Header: "vm_uuid", Width: 40}, {Header: "hostname", Width: 28},
		{Header: "start", Width: 27}, {Header: "end", Width: 27},
	}}
	byVM := make(map[string]*vmMetrics)
	for _, result := range report.Results {
		avgColumn := len(sheet.Columns)
		for _, line := range result.Series {
			id := strings.ToLower(line.Labels["vm_uuid"])
			if id == "" {
				continue
			}
			if len(sheet.Columns) == avgColumn {
				sheet.Columns = append(sheet.Columns,
					reporting.Column{Header: result.Query.Name + " avg", Width: 24, Decimal: true},
					reporting.Column{Header: result.Query.Name + " samples", Width: 24},
				)
			}
			vm := byVM[id]
			if vm == nil {
				vm = &vmMetrics{averages: make(map[int]metricAverage)}
				byVM[id] = vm
			}
			vm.hostname = cmp.Or(vm.hostname, line.Labels["hostname"])
			average := vm.averages[avgColumn]
			average.add(line.Summary)
			vm.averages[avgColumn] = average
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
		for column, average := range vm.averages {
			row[column+1] = average.samples
			if average.samples > 0 {
				row[column] = average.value
			}
		}
		sheet.Rows = append(sheet.Rows, row)
	}
	return reporting.WriteXLSX(ctx, output, sheet)
}

func (a *metricAverage) add(summary monitoring.Summary) {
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
