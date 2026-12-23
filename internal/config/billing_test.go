package config

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestBillingConfigDefaultsAndPID(t *testing.T) {
	for _, tc := range []struct {
		name      string
		config    string
		scheduled bool
		manual    bool
	}{
		{
			"existing metrics-only config",
			`{"metrics":{"enabled":true,"endpoint":"https://cloud.example/v2","queries":[{"name":"cpu","expression":"cpu_usage_user"}]}}`,
			true, false,
		},
		{"billing-only daemon", `{"billing":{"enabled":true,"project_pid":"mcs12345"}}`, true, true},
		{"billing only on demand", `{"billing":{"enabled":false,"project_pid":"mcs12345"}}`, false, true},
		{"missing PID", `{"billing":{"enabled":true}}`, false, false},
		{"OpenStack ID is not a PID", `{"billing":{"enabled":true,"project_pid":"aaaaaaaa-aaaa-aaaa-aaaa-aaaaaaaaaaaa"}}`, false, false},
		{"invalid timeout", `{"billing":{"enabled":true,"project_pid":"mcs12345","schedule":{"timeout":"0s"}}}`, false, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "config.json")
			if err := os.WriteFile(path, []byte(tc.config), 0600); err != nil {
				t.Fatal(err)
			}
			cfg, err := Load(path)
			if (err == nil) != tc.scheduled {
				t.Errorf("scheduled config: %v", err)
			}
			if tc.name == "existing metrics-only config" && cfg.Billing.Enabled {
				t.Fatal("billing enabled in old configuration")
			}
			cfg, err = LoadBilling(path)
			if (err == nil) != tc.manual {
				t.Errorf("manual config: %v", err)
			}
			if err == nil && (cfg.Billing.Schedule.Interval.Value() != 24*time.Hour ||
				cfg.Billing.Schedule.Timeout.Value() != 5*time.Minute || cfg.Billing.OutputDir != "reports/billing") {
				t.Fatalf("unexpected billing defaults: %+v", cfg.Billing)
			}
		})
	}
}
