package billing

import (
	"context"
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"testing"
	"time"

	"cloud-manager/internal/monitoring"
)

func TestMonthlyMonitoringFromRawSamples(t *testing.T) {
	location, err := time.LoadLocation("Europe/Moscow")
	if err != nil {
		t.Fatal(err)
	}
	start := time.Date(2026, 12, 1, 0, 0, 0, 0, location)
	end := start.AddDate(0, 1, 0)
	step := 24 * time.Hour
	timestamp := func(day int) float64 { return float64(start.AddDate(0, 0, day).Unix()) }
	query := monitoring.Query{Name: "cpu", Namespace: "mcs/vm", Expression: "cpu_usage_user"}
	labels := map[string]string{"vm_uuid": activeID, "cpu": "0"}
	archive := t.TempDir()
	write := func(report monitoring.Report) {
		t.Helper()
		data, err := json.Marshal(report)
		if err != nil {
			t.Fatal(err)
		}
		name := "metrics-" + report.End.UTC().Format("20060102T150405Z") + ".json"
		if err := os.WriteFile(filepath.Join(archive, name), data, 0600); err != nil {
			t.Fatal(err)
		}
	}
	write(monitoring.Report{Start: start.Add(-step), End: start.Add(step), Step: step.String(), Results: []monitoring.Result{{
		Query: query,
		Series: []monitoring.Series{{Labels: labels, Values: []monitoring.Sample{
			{Timestamp: timestamp(-1), Value: "800"},
			{Timestamp: timestamp(0), Value: "10"},
			{Timestamp: timestamp(1), Value: "20"},
		}}},
	}}})
	write(monitoring.Report{Start: start, End: end, Step: step.String(), Results: []monitoring.Result{{
		Query: query,
		Series: []monitoring.Series{
			{Labels: labels, Values: []monitoring.Sample{
				{Timestamp: timestamp(0), Value: "NaN"},
				{Timestamp: timestamp(1), Value: "30"},
				{Timestamp: timestamp(3), Value: "50"},
				{Timestamp: timestamp(31), Value: "800"},
			}},
			{Labels: map[string]string{"vm_uuid": activeID, "cpu": "1"}, Values: []monitoring.Sample{
				{Timestamp: timestamp(1), Value: "70"},
			}},
		},
	}}})
	report := Report{VMs: []VMReport{{ID: activeID}, {ID: managementID}}}
	c := collector{archiveDir: archive}
	if err := c.addHistory(context.Background(), &report, start); err != nil {
		t.Fatal(err)
	}
	active := report.VMs[0].Monitoring
	if active.Status != "partial" || active.Samples != 4 || active.ExpectedSamples != 62 ||
		active.CoveragePercent != 100*float64(4)/62 || len(active.Series) != 2 {
		t.Fatalf("bad monitoring coverage: %+v", active)
	}
	first := active.Series[0].Summary
	if first.Samples != 3 || first.Avg == nil || math.Abs(*first.Avg-30) > 1e-12 || first.Max == nil || *first.Max != 50 {
		t.Fatalf("monthly statistics must use deduplicated samples: %+v", first)
	}
	if missing := report.VMs[1].Monitoring; missing.Status != "missing" || missing.Samples != 0 || missing.CoveragePercent != 0 {
		t.Fatalf("missing archive data not indicated: %+v", missing)
	}
}
