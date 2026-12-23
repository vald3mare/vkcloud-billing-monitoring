package reporting

import (
	"bytes"
	"context"
	"encoding/csv"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"cloud-manager/internal/billing"
)

func TestWriteReplacesReportsAndKeepsOneCSVRowPerVM(t *testing.T) {
	ctx := context.Background()
	dir := t.TempDir()
	writer := NewWriter(dir)
	report := billing.Report{
		ProjectPID: "mcs123",
		Period:     billing.Period{DateFrom: "2026-12-01", DateTo: "2026-12-31", Timezone: "Europe/Moscow"},
		VMs: []billing.VMReport{
			{ID: "one", Name: "первая, ВМ", Monitoring: &billing.Monitoring{Status: "partial", Samples: 5, ExpectedSamples: 10, CoveragePercent: 50}},
			{ID: "two", Name: "вторая", Monitoring: &billing.Monitoring{Status: "missing"}},
		},
	}
	report.VMs[0].Cost.Total = "1.0000000000001"
	report.Unattributed.Cost.Total = "2"
	if err := writer.Write(ctx, report); err != nil {
		t.Fatal(err)
	}
	report.Monthly = true
	for _, amount := range []billing.Decimal{"1.0000000000001", "3.0000000000001", "3.0000000000001"} {
		report.VMs[0].Cost.Total = amount
		if err := writer.Write(ctx, report); err != nil {
			t.Fatal(err)
		}
	}
	if found, err := writer.HasMonthly("2026-12"); err != nil || !found {
		t.Fatalf("monthly pair was not found: %t, %v", found, err)
	}
	entries, err := os.ReadDir(dir)
	if err != nil || len(entries) != 6 {
		t.Fatalf("expected two sets of three report files: %v, %v", entries, err)
	}
	body, err := os.ReadFile(filepath.Join(dir, "monthly-2026-12.json"))
	if err != nil {
		t.Fatal(err)
	}
	var published billing.Report
	if err := json.Unmarshal(body, &published); err != nil {
		t.Fatal(err)
	}
	if published.VMs[0].Cost.Total != "3.0000000000001" || published.Unattributed.Cost.Total != "2" {
		t.Fatalf("unexpected report content: %s", body)
	}
	csvPath := filepath.Join(dir, "monthly-2026-12.csv")
	data, err := os.ReadFile(csvPath)
	if err != nil {
		t.Fatal(err)
	}
	data = bytes.TrimPrefix(data, []byte("\uFEFF"))
	rows, err := csv.NewReader(bytes.NewReader(data)).ReadAll()
	if err != nil || len(rows) != 7 {
		t.Fatalf("expected two VM rows: %v, %v", rows, err)
	}
	if rows[1][1] != "первая, ВМ" || rows[1][5] != "3.00" || rows[2][1] != "вторая" ||
		rows[4][1] != "Непривязанные расходы" || rows[4][5] != "2.00" {
		t.Fatalf("unexpected monthly CSV: %v", rows)
	}
	if err := os.Remove(csvPath); err != nil {
		t.Fatal(err)
	}
	if found, err := writer.HasMonthly("2026-12"); err != nil || found {
		t.Fatalf("incomplete monthly pair was accepted: %t, %v", found, err)
	}
}

func TestCalendarWriterPreservesPastPeriods(t *testing.T) {
	output := t.TempDir()
	writer := NewCalendarWriter(output, t.TempDir())
	for _, date := range []string{"2026-12-01", "2027-01-01"} {
		report := billing.Report{Monthly: true, Period: billing.Period{DateFrom: date}}
		if err := writer.Write(context.Background(), report); err != nil {
			t.Fatal(err)
		}
	}
	for _, month := range []string{"2026-12", "2027-01"} {
		if found, err := writer.HasMonthly(month); err != nil || !found {
			t.Fatalf("missing month %s: %v", month, err)
		}
	}
	files, err := os.ReadDir(filepath.Join(output, "billing", "monthly"))
	if err != nil || len(files) != 6 {
		t.Fatalf("unexpected report files: %v, %v", files, err)
	}
}
