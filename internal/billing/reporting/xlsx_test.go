package reporting

import (
	"context"
	"path/filepath"
	"reflect"
	"testing"

	"github.com/xuri/excelize/v2"

	"cloud-manager/internal/billing"
	"cloud-manager/internal/monitoring"
)

func TestBillingWorkbookHasOneSheetWithAmounts(t *testing.T) {
	dir := t.TempDir()
	mean := 30.125
	report := billing.Report{
		ProjectPID: "mcs123", Monthly: true, Total: billing.Cost{Total: "5.510"},
		Period: billing.Period{DateFrom: "2026-12-01", DateTo: "2026-12-31", Timezone: "Europe/Moscow"},
		VMs: []billing.VMReport{{
			ID: "vm01", Name: "worker",
			Spending: billing.Spending{
				Cost:       billing.Cost{Money: "1.005", Bonus: "2.505", Total: "3.510"},
				Categories: map[string]billing.Cost{"volume": {Total: "2.005"}},
			},
			Monitoring: &billing.Monitoring{
				Status: "partial", Samples: 2, ExpectedSamples: 4, CoveragePercent: 50,
				Series: []billing.MetricSummary{{
					Query:           monitoring.Query{Name: "cpu"},
					Labels:          map[string]string{"vm_uuid": "vm01"},
					ExpectedSamples: 4,
					Summary:         monitoring.Summary{Avg: &mean, Samples: 2, CoveragePercent: 50},
				}},
			},
		}},
		Unattributed: billing.Spending{
			Cost:     billing.Cost{Total: "9007199254740993.125"},
			Expenses: []billing.Expense{{ChargeDetail: billing.ChargeDetail{ResourceID: "unmapped"}}},
		},
		ArchiveIssues: []string{"metrics-damaged.json"},
	}
	if err := NewWriter(dir).Write(context.Background(), report); err != nil {
		t.Fatal(err)
	}
	book, err := excelize.OpenFile(filepath.Join(dir, "monthly-2026-12.xlsx"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = book.Close() })
	if got := book.GetSheetList(); !reflect.DeepEqual(got, []string{"Биллинг"}) {
		t.Fatalf("unexpected sheets: %v", got)
	}
	rows, err := book.GetRows("Биллинг")
	wantHeader := []string{"vm_uuid", "name", "absent_from_nova", "money", "bonus", "total", "compute_total", "volume_total", "ip_total", "other_total"}
	if err != nil || len(rows) != 7 || !reflect.DeepEqual(rows[0], wantHeader) {
		t.Fatalf("unexpected billing table: %v, %v", rows, err)
	}
	for cell, want := range map[string]string{
		"A2": "vm01", "D2": "1.01", "F2": "3.51", "H2": "2.01",
		"B4": "Итого по проекту", "F4": "5.51", "B5": "Непривязанные расходы", "F5": "9007199254740993.13",
		"B6": "mcs123", "B7": "2026-12-01 — 2026-12-31", "C7": "Europe/Moscow",
	} {
		got, err := book.GetCellValue("Биллинг", cell)
		if err != nil || got != want {
			t.Errorf("Биллинг!%s = %q, want %q: %v", cell, got, want, err)
		}
	}
}
