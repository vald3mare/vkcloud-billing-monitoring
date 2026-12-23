package billing

import (
	"context"
	"encoding/json"
	"errors"
	"reflect"
	"testing"
	"time"
)

const (
	activeID     = "aaaaaaaa-aaaa-aaaa-aaaa-aaaaaaaaaaaa"
	deletedID    = "bbbbbbbb-bbbb-bbbb-bbbb-bbbbbbbbbbbb"
	managementID = "cccccccc-cccc-cccc-cccc-cccccccccccc"
)

func TestExactAmountsAndAttribution(t *testing.T) {
	first := time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)
	period := periodFor(first, first.AddDate(0, 1, 0))
	vms := []VM{{ID: activeID, Name: "worker"}, {ID: managementID, Name: "manager"}}
	usage := Decimal("1.125")
	compute := ChargeDetail{ResourceType: "compute", ResourceID: activeID, ParameterCode: "vcpu", Unit: "hour"}
	charges := []Charge{
		{Day: "2026-12-01", Detail: compute, Money: "9999999999999999.0000000001", Bonus: "0.10", Value: &usage},
		{Day: "2026-12-02", Detail: compute, Money: "0.0000000002", Bonus: "0.20", Value: &usage},
		{Day: "2026-12-02", Detail: ChargeDetail{ResourceType: "volume", ResourceID: "disk"}, Money: "1.25", Bonus: "0.00"},
		{Day: "2026-12-01", Detail: ChargeDetail{ResourceType: "volume", ResourceID: "disk"}, Money: "2.50"},
		{Day: "2026-12-02", Detail: ChargeDetail{ResourceType: "ip_external", ResourceID: "192.0.2.1"}, Bonus: "0.75"},
		{Day: "2026-12-02", Detail: ChargeDetail{ServiceCode: "ias", ResourceType: "compute", ResourceID: deletedID}, Money: "5", Labels: map[string]string{"name": "removed"}},
		{Day: "2026-12-02", Detail: ChargeDetail{ResourceType: "backup", ResourceID: "shared"}, Money: "3", Labels: map[string]string{"vm_uuid": activeID}},
		{Day: "2026-12-02", Detail: ChargeDetail{ResourceType: "volume", ResourceID: "ambiguous"}, Money: "4"},
	}
	links := []ResourceLink{
		{ResourceType: "volume", ResourceID: "disk", VMID: activeID, Since: first.Add(time.Hour)},
		{ResourceType: "floating_ip", ResourceID: "192.0.2.1", VMID: activeID, Since: first},
		{ResourceType: "volume", ResourceID: "ambiguous", VMID: activeID, Since: first},
		{ResourceType: "volume", ResourceID: "ambiguous", VMID: managementID, Since: first},
		{ResourceType: "snapshot", ResourceID: "shared", VMID: activeID, Since: first},
	}
	got, err := aggregate("mcs123", period, true, vms, charges, links, time.UTC)
	if err != nil {
		t.Fatal(err)
	}
	if len(got.VMs) != 3 || got.VMs[1].Name != "removed" || !got.VMs[1].Absent || got.VMs[2].Name != "manager" {
		t.Fatalf("unexpected VM inventory: %+v", got.VMs)
	}
	worker := got.VMs[0]
	if worker.Cost != (Cost{Money: "10000000000000000.2500000003", Bonus: "1.05", Total: "10000000000000001.3000000003"}) {
		t.Fatalf("unexpected VM costs: %+v", worker.Cost)
	}
	if expense := worker.Expenses[0]; expense.Usage == nil || *expense.Usage != "2.250" {
		t.Fatalf("wrong consumption: %+v", expense)
	}
	if worker.Categories["volume"].Total != "1.25" || worker.Categories["ip"].Total != "0.75" ||
		got.Unattributed.Cost.Total != "9.50" || got.Total.Total != "10000000000000015.8000000003" {
		t.Fatalf("unexpected breakdown or project total: %+v", got)
	}
}

func TestDecimalJSON(t *testing.T) {
	var value Decimal
	for input, want := range map[string]Decimal{
		`"1.0000000000000000000001"`: "1.0000000000000000000001",
		`1.0000000000000000000001`:   "1.0000000000000000000001",
		`"1.2300e-2"`:                "0.012300",
		`1.2300e-2`:                  "0.012300",
		`"-12.50"`:                   "-12.50",
		`-12.50`:                     "-12.50",
		`"010"`:                      "10",
		`9007199254740993`:           "9007199254740993",
	} {
		if err := json.Unmarshal([]byte(input), &value); err != nil || value != want {
			t.Errorf("%s decoded as %q, want %q: %v", input, value, want, err)
		}
		encoded, err := json.Marshal(value)
		if err != nil || string(encoded) != `"`+string(want)+`"` {
			t.Errorf("%s encoded as %s, want JSON string %q: %v", input, encoded, want, err)
		}
	}
	for _, invalid := range []string{`"NaN"`, `"1/3"`, `"1e9999"`, `1e9999`, `null`, `true`, `{}`, `[]`} {
		if err := json.Unmarshal([]byte(invalid), &value); err == nil {
			t.Errorf("accepted invalid decimal %s", invalid)
		}
	}
}

type fakeCloud struct {
	periods []Period
	money   Decimal
	fail    error
}

func (s *fakeCloud) ListVMs(context.Context) ([]VM, error) {
	return []VM{{ID: activeID, Name: "vm"}}, nil
}

func (s *fakeCloud) Charges(_ context.Context, _ string, period Period) ([]Charge, error) {
	s.periods = append(s.periods, period)
	if s.fail != nil {
		return nil, s.fail
	}
	return []Charge{{Day: period.DateFrom, Detail: ChargeDetail{ResourceID: activeID, ResourceType: "compute"}, Money: s.money}}, nil
}

func (s *fakeCloud) ResourceLinks(context.Context, []Charge) ([]ResourceLink, error) {
	return nil, nil
}

type fakeWriter struct {
	reports map[string]Report
}

func (w *fakeWriter) HasMonthly(month string) (bool, error) {
	_, exists := w.reports["monthly/"+month]
	return exists, nil
}

func (w *fakeWriter) HasWeekly(start string) (bool, error) {
	_, exists := w.reports["weekly/"+start]
	return exists, nil
}

func (w *fakeWriter) Write(_ context.Context, report Report) error {
	if report.Weekly {
		w.reports["weekly/"+report.Period.DateFrom] = report
		return nil
	}
	prefix := "current/"
	if report.Monthly {
		prefix = "monthly/"
	}
	w.reports[prefix+report.Period.DateFrom[:7]] = report
	return nil
}

func TestCollectorAcrossNewYearAndRerun(t *testing.T) {
	location, err := time.LoadLocation("Europe/Moscow")
	if err != nil {
		t.Fatal(err)
	}
	now := time.Date(2026, 12, 31, 21, 15, 0, 0, time.UTC)
	source := &fakeCloud{money: "0.1000"}
	writer := &fakeWriter{reports: make(map[string]Report)}
	c := NewCollector(source, source, writer, t.TempDir(), "mcs123", location).(*collector)
	ctx := context.Background()
	if err := c.runAt(ctx, now); err != nil {
		t.Fatal(err)
	}
	want := []Period{
		{DateFrom: "2026-12-01", DateTo: "2026-12-31", Timezone: "Europe/Moscow"},
		{DateFrom: "2027-01-01", DateTo: "2027-01-01", Timezone: "Europe/Moscow"},
	}
	if !reflect.DeepEqual(source.periods, want) {
		t.Fatalf("unexpected periods: %+v", source.periods)
	}
	if err := c.runAt(ctx, now.AddDate(0, 0, 1)); err != nil {
		t.Fatal(err)
	}
	if len(source.periods) != 3 || source.periods[2].DateTo != "2027-01-02" {
		t.Fatalf("previous month regenerated or current range is wrong: %+v", source.periods)
	}
	source.money = "0.230000000001"
	for i := 0; i < 2; i++ {
		if err := c.runMonthAt(ctx, "2026-12", now); err != nil {
			t.Fatal(err)
		}
	}
	if got := writer.reports["monthly/2026-12"]; got.Total.Total != source.money || got.VMs[0].Monitoring.Status != "missing" {
		t.Fatalf("wrong regenerated report: %+v", got)
	}
	source.fail = errors.New("API unavailable")
	if err := c.runMonthAt(ctx, "2026-12", now); !errors.Is(err, source.fail) {
		t.Fatalf("API failure lost: %v", err)
	}
	if got := writer.reports["monthly/2026-12"].Total.Total; got != source.money {
		t.Fatalf("failed refresh replaced successful report: %s", got)
	}
}

func TestMonthBounds(t *testing.T) {
	february, err := ParseMonth("2024-02", time.UTC)
	if err != nil {
		t.Fatal(err)
	}
	if got := periodFor(february, february.AddDate(0, 1, 0)); got.DateTo != "2024-02-29" {
		t.Fatalf("wrong leap month: %+v", got)
	}
	for _, value := range []string{"2024-2", "2024-00", "2024-13", "0000-01", "2024-02-01"} {
		if _, err := ParseMonth(value, time.UTC); err == nil {
			t.Errorf("accepted invalid month %s", value)
		}
	}
}

func TestCalendarCollectorFetchesEachClosedPeriodOnce(t *testing.T) {
	now := time.Date(2027, 1, 1, 1, 0, 0, 0, time.UTC)
	source := &fakeCloud{money: "12.03"}
	writer := &fakeWriter{reports: make(map[string]Report)}
	c := NewCalendarCollector(source, source, writer, t.TempDir(), "", "mcs123", time.UTC).(*collector)
	for i := 0; i < 2; i++ {
		if err := c.runAt(context.Background(), now); err != nil {
			t.Fatal(err)
		}
	}
	want := []Period{
		{DateFrom: "2026-12-01", DateTo: "2026-12-31", Timezone: "UTC"},
		{DateFrom: "2026-12-21", DateTo: "2026-12-27", Timezone: "UTC"},
	}
	if !reflect.DeepEqual(source.periods, want) {
		t.Fatalf("unexpected billing periods: %+v", source.periods)
	}
	if err := c.runMonthAt(context.Background(), "2027-01", now); err != nil {
		t.Fatal(err)
	}
	if got := writer.reports["current/2027-01"]; got.Monthly || got.Period.DateTo != "2027-01-01" {
		t.Fatalf("unexpected month to date: %+v", got)
	}
}
