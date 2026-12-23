package config

import (
	"os"
	"path/filepath"
	"strings"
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
			cal, err := calendar.NewCalendar(cfg.Calendar.Timezone, cfg.Calendar.Holidays, cfg.Calendar.Workdays, cfg.Calendar.WorkHours, cfg.Instances.WorkHours)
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

func TestInstanceWorkHoursConfiguration(t *testing.T) {
	const (
		managementID = "aaaaaaaa-aaaa-aaaa-aaaa-aaaaaaaaaaaa"
		serverID     = "bbbbbbbb-bbbb-bbbb-bbbb-bbbbbbbbbbbb"
		hours        = `{"start":"10:00","end":"22:00"}`
	)
	for _, tc := range []struct {
		name, workHours, wantError string
	}{
		{"normalized UUID", `"` + strings.ToUpper(serverID) + `":` + hours, ""},
		{"unmanaged UUID", `"cccccccc-cccc-cccc-cccc-cccccccccccc":` + hours, "instances.server_ids"},
		{"management UUID", `"` + managementID + `":` + hours, "instances.server_ids"},
		{"invalid UUID", `"worker":` + hours, "instances.server_ids"},
		{"duplicate UUID", `"` + serverID + `":` + hours + `,"` + strings.ToUpper(serverID) + `":` + hours, "duplicate"},
		{"overnight", `"` + serverID + `":{"start":"22:00","end":"10:00"}`, "start must be before end"},
		{"null interval", `"` + serverID + `":null`, "expected HH:MM"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			payload := `{"instances":{"enabled":true,"management_id":"` + managementID +
				`","server_ids":["` + serverID + `"],"work_hours":{` + tc.workHours + `}}}`
			path := filepath.Join(t.TempDir(), "config.json")
			if err := os.WriteFile(path, []byte(payload), 0600); err != nil {
				t.Fatal(err)
			}
			cfg, err := Load(path)
			if tc.wantError != "" {
				if err == nil || !strings.Contains(err.Error(), tc.wantError) {
					t.Fatalf("got %v, want %q", err, tc.wantError)
				}
				return
			}
			if err != nil || len(cfg.Instances.WorkHours) != 1 || cfg.Instances.WorkHours[serverID].Start != "10:00" {
				t.Fatalf("unexpected normalized configuration: %+v, %v", cfg.Instances.WorkHours, err)
			}
		})
	}
}
