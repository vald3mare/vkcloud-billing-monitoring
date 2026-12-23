package reporting

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/xuri/excelize/v2"

	"cloud-manager/internal/instance"
	"cloud-manager/internal/monitoring"
)

type usageInventory struct {
	calls int
}

func (i *usageInventory) ListVMs(context.Context) ([]instance.InventoryVM, error) {
	i.calls++
	return []instance.InventoryVM{{
		ID: "vm01", Name: "worker", Status: "ACTIVE", Zone: "zone-a", Flavor: "small",
		Addresses: []string{"192.0.2.1"},
	}}, nil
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
		if week.key() != tc.weekStart || week.end.Format("2006-01-02") != tc.weekEnd ||
			month.key() != tc.monthStart || month.end.Format("2006-01-02") != tc.monthEnd {
			t.Fatalf("wrong periods at %s: %+v", tc.now, periods)
		}
	}
}

func TestUsageJobPublishesTwoFixedWorkbooks(t *testing.T) {
	ctx := context.Background()
	archive, output := t.TempDir(), t.TempDir()
	now := time.Date(2027, 2, 1, 1, 0, 0, 0, time.UTC)
	start := time.Date(2027, 1, 25, 0, 0, 0, 0, time.UTC)
	end := start.AddDate(0, 0, 7)
	writer := NewArchiveWriter(archive)
	labels := map[string]string{"vm_uuid": "vm01", "hostname": "worker-host"}
	first := float64(start.Unix())
	second := float64(start.AddDate(0, 0, 1).Unix())
	for i, snapshot := range []struct {
		end        time.Time
		expression string
		points     []monitoring.Sample
	}{
		{end.Add(-time.Hour), "cpu for one VM", []monitoring.Sample{{Timestamp: first, Value: "20"}, {Timestamp: second, Value: "40"}}},
		{end, "cpu for two VMs", []monitoring.Sample{{Timestamp: second, Value: "60"}, {Timestamp: float64(end.Unix()), Value: "99"}}},
	} {
		report := monitoring.Report{Start: start, End: snapshot.end, Step: "24h", Results: []monitoring.Result{{
			Query:  monitoring.Query{Name: monitoring.CPUUsagePercent, Namespace: "mcs/vm", Expression: snapshot.expression},
			Series: []monitoring.Series{{Labels: labels, Values: snapshot.points}},
		}}}
		if _, err := writer.Write(ctx, report); err != nil {
			t.Fatalf("write archive snapshot %d: %v", i, err)
		}
	}
	if files, err := filepath.Glob(filepath.Join(archive, "*.xls*")); err != nil || len(files) != 0 {
		t.Fatalf("unexpected archive workbooks: %v, %v", files, err)
	}

	inventory := &usageInventory{}
	job := NewUsageJob(nil, inventory, archive, output, time.UTC)
	if err := job.runAt(ctx, now); err != nil {
		t.Fatal(err)
	}
	if err := job.runAt(ctx, now.Add(time.Hour)); err != nil {
		t.Fatal(err)
	}
	if inventory.calls != 1 {
		t.Fatalf("got %d inventory calls, want 1", inventory.calls)
	}
	files, err := os.ReadDir(output)
	if err != nil || len(files) != 2 {
		t.Fatalf("unexpected office files: %v, %v", files, err)
	}
	for name, coverage := range map[string]string{"vm-load-weekly.xlsm": "28.57", "vm-load-monthly.xlsm": "6.45"} {
		book, err := excelize.OpenFile(filepath.Join(output, name))
		if err != nil {
			t.Fatal(err)
		}
		for cell, want := range map[string]string{
			"A2": "worker", "B2": "vm01", "C2": "worker-host", "D2": "40.00", "E2": "60.00",
			"F2": "", "H2": coverage, "I2": "0.00", "J2": "ACTIVE", "K2": "zone-a", "L2": "small", "M2": "192.0.2.1",
		} {
			value, err := book.GetCellValue("Нагрузка ВМ", cell)
			if err != nil || value != want {
				t.Errorf("%s %s = %q, want %q: %v", name, cell, value, want, err)
			}
		}
		if err := book.Close(); err != nil {
			t.Fatal(err)
		}
	}

	if err := job.runAt(ctx, now.AddDate(0, 0, 7)); err != nil {
		t.Fatal(err)
	}
	if ok, err := job.workbooks.HasXLSM("vm-load-weekly.xlsm", "2027-02-01"); err != nil || !ok {
		t.Fatalf("weekly workbook was not replaced: %t, %v", ok, err)
	}
	if ok, err := job.workbooks.HasXLSM("vm-load-monthly.xlsm", "2027-01-01"); err != nil || !ok {
		t.Fatalf("monthly workbook changed within the month: %t, %v", ok, err)
	}
}
