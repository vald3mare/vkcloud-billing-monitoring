package reporting

import (
	"bytes"
	"context"
	"encoding/csv"
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"testing"
	"time"

	"github.com/xuri/excelize/v2"

	"cloud-manager/internal/billing"
	billingreports "cloud-manager/internal/billing/reporting"
	"cloud-manager/internal/instance"
	"cloud-manager/internal/monitoring"
	"cloud-manager/internal/rightsizing"
)

type usageInventory struct {
	calls int
}

func (i *usageInventory) ComputeInventory(context.Context) ([]instance.InventoryVM, []instance.Flavor, error) {
	i.calls++
	return []instance.InventoryVM{
		{ID: "vm01", Name: "worker", Status: "ACTIVE", Zone: "zone-a", Flavor: "small",
			Shape: instance.Flavor{ID: "small", Name: "small", VCPUs: 4, RAMMiB: 8192, SpecsKnown: true}},
		{ID: "vm02", Name: "idle-without-metrics", Status: "SHUTOFF"},
	}, nil, nil
}

func TestClosedUsagePeriodsAtCalendarBoundary(t *testing.T) {
	loc, err := time.LoadLocation("Europe/Moscow")
	if err != nil {
		t.Fatal(err)
	}
	before := time.Date(2027, 1, 31, 20, 59, 59, 0, time.UTC)
	for _, tc := range []struct {
		now                  time.Time
		weekStart, weekEnd   string
		monthStart, monthEnd string
	}{
		{before, "2027-01-18", "2027-01-25", "2026-12-01", "2027-01-01"},
		{before.Add(time.Second), "2027-01-25", "2027-02-01", "2027-01-01", "2027-02-01"},
	} {
		periods := closedUsagePeriods(tc.now.In(loc))
		week, month := periods[0], periods[1]
		if week.start.Format(time.DateOnly) != tc.weekStart || week.end.Format("2006-01-02") != tc.weekEnd ||
			month.start.Format(time.DateOnly) != tc.monthStart || month.end.Format("2006-01-02") != tc.monthEnd {
			t.Fatalf("wrong periods at %s: %+v", tc.now, periods)
		}
	}
}

func TestPendingPeriodRevisitsOlderIncompleteReports(t *testing.T) {
	root := t.TempDir()
	now := time.Date(2027, 2, 1, 1, 0, 0, 0, time.UTC)
	job := NewUsageJob(nil, nil, nil, root, "", time.UTC, nil, "")
	dir := filepath.Join(root, "compute", "monthly")
	if err := os.MkdirAll(dir, 0700); err != nil {
		t.Fatal(err)
	}
	for _, file := range []struct {
		name, status string
		age          time.Duration
	}{
		{"vm-load-monthly-2026-10.json", "partial", time.Hour},
		{"vm-load-monthly-2026-11.json", "complete", 72 * time.Hour},
		{"vm-load-monthly-2026-11-partial.json", "partial", 96 * time.Hour},
		{"vm-load-monthly-2026-12.json", "partial", 48 * time.Hour},
	} {
		path := filepath.Join(dir, file.name)
		if err := os.WriteFile(path, []byte(`{"status":"`+file.status+`","vms":[]}`), 0600); err != nil {
			t.Fatal(err)
		}
		at := now.Add(-file.age)
		if err := os.Chtimes(path, at, at); err != nil {
			t.Fatal(err)
		}
	}
	pending, err := job.pendingPeriod(now, closedUsagePeriods(now))
	if err != nil || pending == nil || pending.stem != "vm-load-monthly-2026-12" {
		t.Fatalf("unexpected report queued for backfill: %+v, %v", pending, err)
	}
}

func TestUsageArchivesDedupeAndReconcileCosts(t *testing.T) {
	ctx := context.Background()
	legacy, root := t.TempDir(), t.TempDir()
	now := time.Date(2027, 2, 1, 1, 0, 0, 0, time.UTC)
	start := time.Date(2027, 1, 25, 0, 0, 0, 0, time.UTC)
	end := start.AddDate(0, 0, 7)
	labels := map[string]string{"vm_uuid": "vm01", "hostname": "worker-host"}
	first, second, third := float64(start.Unix()), float64(start.AddDate(0, 0, 1).Unix()), float64(start.AddDate(0, 0, 2).Unix())
	for _, snapshot := range []struct {
		end           time.Time
		dir, selector string
		points        []monitoring.Sample
	}{
		{end.Add(-time.Hour), legacy, `vm_uuid="vm01"`, []monitoring.Sample{{Timestamp: first, Value: "5"}, {Timestamp: second, Value: "80"}}},
		{end, RawDirectory(root), `vm_uuid=~"vm01|vm02"`, []monitoring.Sample{{Timestamp: second, Value: "80"}, {Timestamp: third, Value: "NaN"}, {Timestamp: float64(end.Unix()), Value: "99"}}},
	} {
		report := monitoring.Report{Start: start, End: snapshot.end, Step: "24h", Results: []monitoring.Result{
			{Query: monitoring.Query{Name: monitoring.CPUUsagePercent, Namespace: "mcs/vm", Expression: "100 - cpu_usage_idle{" + snapshot.selector + "}"},
				Series: []monitoring.Series{{Labels: labels, Values: snapshot.points}}},
			{Query: monitoring.Query{Name: "memory", Namespace: "mcs/vm", Expression: "mem_used_percent{" + snapshot.selector + "}"},
				Series: []monitoring.Series{{Labels: labels, Values: []monitoring.Sample{{Timestamp: first, Value: "55"}}}}},
			{Query: monitoring.Query{Name: "cpu-user", Namespace: "mcs/vm", Expression: "cpu_usage_user"},
				Series: []monitoring.Series{{Labels: labels, Values: []monitoring.Sample{{Timestamp: third, Value: "95"}}}}},
		}}
		if _, err := NewArchiveWriter(snapshot.dir).Write(ctx, report); err != nil {
			t.Fatal(err)
		}
	}
	rawFiles, err := os.ReadDir(RawDirectory(root))
	if err != nil || len(rawFiles) != 1 || filepath.Ext(rawFiles[0].Name()) != ".json" {
		t.Fatalf("unexpected raw archive files: %v, %v", rawFiles, err)
	}
	inventory := &usageInventory{}
	job := NewUsageJob(nil, nil, inventory, root, legacy, time.UTC, billing.NewArchive(root, "mcs123"), "")
	for _, run := range []time.Time{now, now.Add(time.Hour)} {
		if err := job.runAt(ctx, run); err != nil {
			t.Fatal(err)
		}
	}
	if inventory.calls != 1 {
		t.Fatalf("got %d inventory calls, want 1", inventory.calls)
	}
	weekly := filepath.Join(root, "compute", "weekly", "vm-load-weekly-2027-01-25")
	monthly := filepath.Join(root, "compute", "monthly", "vm-load-monthly-2027-01")
	weekBefore := readUsage(t, weekly)
	monthBefore := readUsage(t, monthly)
	firstVM := weekBefore.VMs[0]
	if len(weekBefore.VMs) != 2 || firstVM.VM.Name != "worker" || firstVM.Advice.Status != rightsizing.ManualReview ||
		firstVM.Workload.CPU.Samples != 2 || firstVM.Workload.CPU.Avg == nil || *firstVM.Workload.CPU.Avg != 42.5 ||
		firstVM.Workload.RAM.Samples != 1 || firstVM.Workload.CPU.CoveragePercent >= 30 ||
		*firstVM.Utilization.CPUIdle != 50 || *firstVM.Utilization.CPUHigh != 50 || len(firstVM.Workload.Raw) != 3 ||
		weekBefore.VMs[1].Workload.CPU.Avg != nil || monthBefore.VMs[0].Workload.CPU.CoveragePercent >= 7 {
		t.Fatalf("unexpected report: %+v", weekBefore.VMs)
	}
	amounts := billing.Report{ProjectPID: "mcs123", Weekly: true, Period: billing.ClosedPeriod(start, end),
		VMs: []billing.VMReport{{ID: "vm01", Spending: billing.Spending{Cost: billing.Cost{Total: "0.12500000000001"}}}}}
	if err := billingreports.NewCalendarWriter(root, root).Write(ctx, amounts); err != nil {
		t.Fatal(err)
	}
	if err := job.runAt(ctx, now.Add(2*time.Hour)); err != nil {
		t.Fatal(err)
	}
	enriched := readUsage(t, weekly)
	if enriched.VMs[0].Cost == nil || enriched.VMs[0].Cost.Total != "0.12500000000001" || inventory.calls != 2 {
		t.Fatalf("weekly cost was not reconciled: %+v, calls %d", enriched.VMs[0], inventory.calls)
	}
	assertUsageTables(t, weekly)
	if err := job.runAt(ctx, now.AddDate(0, 0, 7)); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(readUsage(t, weekly), enriched) || !reflect.DeepEqual(readUsage(t, monthly), monthBefore) {
		t.Fatal("report for a previous period was overwritten")
	}
}

func readUsage(t *testing.T, stem string) UsageReport {
	t.Helper()
	data, err := os.ReadFile(stem + ".json")
	if err != nil {
		t.Fatal(err)
	}
	var report UsageReport
	if err := json.Unmarshal(data, &report); err != nil {
		t.Fatal(err)
	}
	return report
}

func assertUsageTables(t *testing.T, stem string) {
	t.Helper()
	data, err := os.ReadFile(stem + ".csv")
	if err != nil {
		t.Fatal(err)
	}
	csvRows, err := csv.NewReader(bytes.NewReader(bytes.TrimPrefix(data, []byte("\uFEFF")))).ReadAll()
	if err != nil {
		t.Fatal(err)
	}
	book, err := excelize.OpenFile(stem + ".xlsx")
	if err != nil {
		t.Fatal(err)
	}
	defer book.Close()
	bookRows, err := book.GetRows("Нагрузка ВМ")
	if err != nil {
		t.Fatal(err)
	}
	if len(csvRows) != len(bookRows) {
		t.Fatalf("different row counts: %d != %d", len(csvRows), len(bookRows))
	}
	for i, row := range bookRows {
		padded := make([]string, len(csvRows[0]))
		copy(padded, row)
		if !slices.Equal(padded, csvRows[i]) {
			t.Fatalf("different row %d: %v != %v", i, padded, csvRows[i])
		}
	}
	for column, want := range map[string]string{"cpu_avg": "42.50", "cpu_p95": "76.25", "ram_avg": "55.00", "cost_total": "0.13", "recommendation": "MANUAL_REVIEW"} {
		i := slices.Index(csvRows[0], column)
		if i < 0 || csvRows[1][i] != want {
			t.Errorf("%s: expected %q in %v", column, want, csvRows[1])
		}
	}
}
