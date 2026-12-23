package config

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"cloud-manager/internal/calendar"
)

func TestProtectedServerAndDefaultDryRun(t *testing.T) {
	for _, tc := range []struct {
		name, config string
		valid        bool
	}{
		{"protected", `{"instances":{"enabled":true,"management_id":"aaaaaaaa-aaaa-aaaa-aaaa-aaaaaaaaaaaa","server_ids":["AAAAAAAA-AAAA-AAAA-AAAA-AAAAAAAAAAAA"]}}`, false},
		{"safe", `{"instances":{"enabled":true,"management_id":"aaaaaaaa-aaaa-aaaa-aaaa-aaaaaaaaaaaa","server_ids":["bbbbbbbb-bbbb-bbbb-bbbb-bbbbbbbbbbbb"]}}`, true},
		{"unknown field", `{"instances":{"enabled":true,"dryrun":false}}`, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "config.json")
			if err := os.WriteFile(path, []byte(tc.config), 0600); err != nil {
				t.Fatal(err)
			}
			cfg, err := Load(path)
			if (err == nil) != tc.valid {
				t.Fatalf("unexpected error: %v", err)
			}
			if tc.valid && !cfg.Instances.DryRun {
				t.Fatal("dry-run must default to true")
			}
		})
	}
}

func TestCalendarConfigurationCompatibility(t *testing.T) {
	for _, tc := range []struct {
		name, workHours string
		configured      bool
	}{
		{"deployed configuration", "", false},
		{"with working hours", `,"work_hours":{"start":"07:30","end":"18:30"}`, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			payload := `{"calendar":{"timezone":"Europe/Moscow","holidays":[],"workdays":[]` + tc.workHours +
				`},"metrics":{"enabled":true,"endpoint":"https://cloud.example/v2","queries":[{"name":"cpu","expression":"cpu_usage_user"}]}}`
			path := filepath.Join(t.TempDir(), "config.json")
			if err := os.WriteFile(path, []byte(payload), 0600); err != nil {
				t.Fatal(err)
			}

			cfg, err := Load(path)
			if err != nil {
				t.Fatal(err)
			}
			if (cfg.Calendar.WorkHours != nil) != tc.configured {
				t.Fatalf("unexpected work hours: %+v", cfg.Calendar.WorkHours)
			}
			if got := cfg.Metrics.Queries[0].Namespace; got != "default" {
				t.Fatalf("default namespace = %q, want default", got)
			}
			cal, err := calendar.NewCalendar(cfg.Calendar.Timezone, cfg.Calendar.Holidays, cfg.Calendar.Workdays, cfg.Calendar.WorkHours)
			if err != nil {
				t.Fatal(err)
			}
			start := time.Date(2026, 12, 22, 4, 30, 0, 0, time.UTC)
			if !cal.IsWorkingTime(start) || cal.IsWorkingTime(start.Add(-time.Minute)) == tc.configured {
				t.Fatal("unexpected working time around 07:30")
			}
		})
	}
}
