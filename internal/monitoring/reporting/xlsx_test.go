package reporting

import (
	"context"
	"path/filepath"
	"reflect"
	"testing"
	"time"

	"github.com/xuri/excelize/v2"

	"cloud-manager/internal/monitoring"
)

func TestMonitoringWorkbookGroupsByVM(t *testing.T) {
	dir := t.TempDir()
	end := time.Date(2026, 12, 22, 12, 0, 0, 0, time.UTC)
	low, high := 2.0, 8.0
	cpuAverage, cpuMaximum := 32.25, 82.0
	ramAverage, ramMaximum := 64.5, 90.0
	report := monitoring.Report{
		Start: end.Add(-3 * time.Minute), End: end, Step: "1m",
		Results: []monitoring.Result{{
			Query: monitoring.Query{Name: "cpu", Namespace: "mcs/vm", Expression: "cpu_usage_user"},
			Series: []monitoring.Series{
				{Labels: map[string]string{"vm_uuid": "VM-A", "hostname": "=host", "cpu": "0"}, Summary: monitoring.Summary{Avg: &low, Max: &low, Samples: 1}},
				{Labels: map[string]string{"vm_uuid": "vm-a", "cpu": "1"}, Summary: monitoring.Summary{Avg: &high, Max: &high, Samples: 3}},
				{Labels: map[string]string{"vm_uuid": "vm-b"}, Summary: monitoring.Summary{Avg: &low, Max: &low, Samples: 2}},
				{Labels: map[string]string{"cpu": "2"}},
			},
		}, {
			Query: monitoring.Query{Name: monitoring.CPUUsagePercent},
			Series: []monitoring.Series{{
				Labels:  map[string]string{"vm_uuid": "vm-a"},
				Summary: monitoring.Summary{Avg: &cpuAverage, Max: &cpuMaximum, Samples: 2},
			}},
		}, {
			Query: monitoring.Query{Name: monitoring.RAMUsagePercent},
			Series: []monitoring.Series{{
				Labels:  map[string]string{"vm_uuid": "vm-a"},
				Summary: monitoring.Summary{Avg: &ramAverage, Max: &ramMaximum, Samples: 2},
			}},
		}},
	}
	if _, err := NewWriter(dir).Write(context.Background(), report); err != nil {
		t.Fatal(err)
	}
	book, err := excelize.OpenFile(filepath.Join(dir, "summary-20261222T120000Z.xlsx"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = book.Close() })
	if got := book.GetSheetList(); !reflect.DeepEqual(got, []string{"Метрики"}) {
		t.Fatalf("unexpected sheets: %v", got)
	}
	summary, err := book.GetRows("Метрики")
	if err != nil {
		t.Fatal(err)
	}
	want := [][]string{
		{"vm_uuid", "hostname", "start", "end", "CPU среднее, %", "CPU максимум, %", "RAM среднее, %", "RAM максимум, %", "cpu avg", "cpu max"},
		{"vm-a", "=host", "2026-12-22T11:57:00Z", "2026-12-22T12:00:00Z", "32.25", "82.00", "64.50", "90.00", "6.50", "8.00"},
		{"vm-b", "", "2026-12-22T11:57:00Z", "2026-12-22T12:00:00Z", "", "", "", "", "2.00", "2.00"},
	}
	if !reflect.DeepEqual(summary, want) {
		t.Fatalf("unexpected summary: %v", summary)
	}
	if formula, err := book.GetCellFormula("Метрики", "B2"); err != nil || formula != "" {
		t.Fatalf("hostname was interpreted as a formula: %q, %v", formula, err)
	}
}
