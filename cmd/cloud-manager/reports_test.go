package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"cloud-manager/internal/monitoring"
	"cloud-manager/internal/monitoring/reporting"
	"cloud-manager/internal/rightsizing"
)

func TestParseClosedReportPeriod(t *testing.T) {
	location, err := time.LoadLocation("Europe/Moscow")
	if err != nil {
		t.Fatal(err)
	}
	now := time.Date(2026, 12, 31, 21, 0, 0, 0, time.UTC)
	for _, test := range []struct {
		value  string
		weekly bool
		end    string
	}{
		{"2026-12", false, "2027-01-01"},
		{"2026-12-21", true, "2026-12-28"},
		{"2026-12-22", true, ""},
		{"2026-12-28", true, ""},
		{"2027-01", false, ""},
		{"", true, ""},
	} {
		t.Run(test.value, func(t *testing.T) {
			start, end, err := parseReportPeriod(test.value, test.weekly, location, now)
			if test.end == "" {
				if err == nil {
					t.Fatal("invalid or open period accepted")
				}
				return
			}
			if err != nil || start.Location() != location || end.Format(time.DateOnly) != test.end {
				t.Fatalf("period = %s — %s, %v", start, end, err)
			}
		})
	}
}

func TestCalendarReportBackfillsFromMonitoringAPI(t *testing.T) {
	now := time.Date(2026, 12, 23, 15, 30, 0, 0, time.UTC)
	location, err := time.LoadLocation("Europe/Moscow")
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name, value, stem string
		weekly, open      bool
		start, end        time.Time
		samples           int
	}{
		{"closed month", "2026-11", "monthly/vm-load-monthly-2026-11", false, false,
			time.Date(2026, 11, 1, 0, 0, 0, 0, location), time.Date(2026, 12, 1, 0, 0, 0, 0, location), 30},
		{"month to date", "2026-12", "monthly/vm-load-monthly-2026-12-partial", false, true,
			time.Date(2026, 12, 1, 0, 0, 0, 0, location), now, 23},
		{"closed week", "2026-12-14", "weekly/vm-load-weekly-2026-12-14", true, false,
			time.Date(2026, 12, 14, 0, 0, 0, 0, location), time.Date(2026, 12, 21, 0, 0, 0, 0, location), 7},
	} {
		t.Run(tc.name, func(t *testing.T) {
			const vmID = "aaaaaaaa-aaaa-aaaa-aaaa-aaaaaaaaaaaa"
			var requestMu sync.Mutex
			var windows [][2]time.Time
			var fillGap bool
			mux := http.NewServeMux()
			mux.HandleFunc("POST /v3/auth/tokens", func(w http.ResponseWriter, _ *http.Request) {
				w.Header().Set("X-Subject-Token", "test-token")
				w.WriteHeader(http.StatusCreated)
				fmt.Fprintf(w, `{"token":{"expires_at":%q}}`, time.Now().Add(time.Hour).Format(time.RFC3339))
			})
			mux.HandleFunc("GET /nova/servers/detail", func(w http.ResponseWriter, _ *http.Request) {
				fmt.Fprintf(w, `{"servers":[{"id":%q,"name":"worker","status":"ACTIVE","flavor":{"original_name":"a","vcpus":8,"ram":16384,"extra_specs":{}}}]}`, vmID)
			})
			mux.HandleFunc("GET /nova/flavors/detail", func(w http.ResponseWriter, _ *http.Request) {
				fmt.Fprint(w, `{"flavors":[{"id":"a","name":"a","vcpus":8,"ram":16384,"extra_specs":{}},{"id":"b","name":"b","vcpus":4,"ram":8192,"extra_specs":{}}]}`)
			})
			mux.HandleFunc("GET /monitoring/project/query_range", func(w http.ResponseWriter, r *http.Request) {
				params := r.URL.Query()
				start, startErr := time.Parse(time.RFC3339Nano, params.Get("start"))
				end, endErr := time.Parse(time.RFC3339Nano, params.Get("end"))
				step, stepErr := time.ParseDuration(params.Get("step"))
				expression := params.Get("query")
				if startErr != nil || endErr != nil || stepErr != nil || step != 24*time.Hour ||
					start.Before(tc.start) || end.After(tc.end) || end.Sub(start) > 7*24*time.Hour ||
					params.Get("namespace") != "mcs/vm" || !strings.Contains(expression, vmID) ||
					r.Header.Get("X-Auth-Token") != "test-token" || strings.Contains(expression, "cpu_usage_user") {
					t.Errorf("unexpected monitoring request: %v", params)
					w.WriteHeader(http.StatusBadRequest)
					return
				}
				cpu := strings.Contains(expression, "cpu_usage_idle")
				requestMu.Lock()
				windows = append(windows, [2]time.Time{start, end})
				skip := cpu && !fillGap
				requestMu.Unlock()
				value := "30"
				if cpu {
					value = "20"
				} else if strings.Contains(expression, "swap_used_percent") {
					value = "0"
				}
				var points [][]any
				for at := start; !at.After(end); at = at.Add(step) {
					if skip && at.Equal(tc.start) {
						continue
					}
					sample := []any{at.Unix(), value}
					points = append(points, sample, sample)
				}
				if err := json.NewEncoder(w).Encode(map[string]any{"status": "success", "data": map[string]any{
					"result": []any{map[string]any{"metric": map[string]string{"vm_uuid": vmID}, "values": points}},
				}}); err != nil {
					t.Error(err)
				}
			})
			server := httptest.NewTLSServer(mux)
			defer server.Close()
			t.Setenv("OS_AUTH_URL", server.URL+"/v3")
			t.Setenv("OS_COMPUTE_ENDPOINT", server.URL+"/nova")
			t.Setenv("OS_USERNAME", "tester")
			t.Setenv("OS_PASSWORD", "test-password")
			t.Setenv("OS_PROJECT_ID", "project")
			t.Setenv("OS_USER_DOMAIN_NAME", "Default")
			t.Setenv("OS_USER_DOMAIN_ID", "")

			root := t.TempDir()
			configPath := filepath.Join(root, "config.json")
			cfg := fmt.Sprintf(`{"calendar":{"timezone":"Europe/Moscow"},"reports":{"output_dir":%q},
				"metrics":{"enabled":true,"endpoint":%q,"step":"24h","lookback":"24h",
				"output_dir":%q,"queries":[{"name":"cpu-user","expression":"cpu_usage_user","namespace":"mcs/vm"}]}}`,
				root, server.URL+"/monitoring", filepath.Join(root, "legacy"))
			if err := os.WriteFile(configPath, []byte(cfg), 0600); err != nil {
				t.Fatal(err)
			}
			var logs bytes.Buffer
			logger := slog.New(slog.NewJSONHandler(&logs, nil))
			generate := func() reporting.UsageReport {
				t.Helper()
				if err := runCalendarReportAt(logger, configPath, tc.value, tc.weekly, false, now, server.Client()); err != nil {
					t.Fatal(err)
				}
				file, err := os.ReadFile(filepath.Join(root, "compute", tc.stem+".json"))
				if err != nil {
					t.Fatal(err)
				}
				var report reporting.UsageReport
				if err := json.Unmarshal(file, &report); err != nil {
					t.Fatal(err)
				}
				return report
			}
			first := generate()
			if first.Status != "partial" || len(first.VMs) != 1 || first.VMs[0].Workload.CPU.Samples != tc.samples-1 {
				t.Fatalf("unexpected first report: %+v", first)
			}
			requestMu.Lock()
			initialRequests := len(windows)
			fillGap = true
			requestMu.Unlock()
			final := generate()
			wantStatus := "complete"
			if tc.open {
				wantStatus = "partial"
			}
			vm := final.VMs[0]
			if !final.Start.Equal(tc.start) || !final.EndExclusive.Equal(tc.end) || final.PeriodOpen != tc.open ||
				final.Status != wantStatus || vm.Workload.CPU.Samples != tc.samples || vm.Workload.RAM.Samples != tc.samples ||
				vm.Advice.Status != rightsizing.ManualReview || !vm.Advice.Preliminary || vm.Advice.Recommended != nil ||
				vm.Advice.RequiredVCPUs != 3 || vm.Advice.RequiredRAMMiB <= 0 || !vm.Workload.Allocation.From.IsZero() {
				t.Fatalf("unexpected final report: status %s, VM %+v", final.Status, vm)
			}
			requestMu.Lock()
			requested := slices.Clone(windows)
			requestMu.Unlock()
			if initialRequests < 4 || len(requested) != initialRequests+1 || !requested[0][0].Equal(tc.start) || !requested[initialRequests-1][1].Equal(tc.end) {
				t.Fatalf("incorrect backfill windows: initial %d, windows %v", initialRequests, requested)
			}
			if !strings.Contains(logs.String(), `"coverage_percent":`) {
				t.Fatalf("missing query coverage log: %s", logs.String())
			}
			rawFiles, err := filepath.Glob(filepath.Join(root, "compute", "raw", "*.json"))
			if err != nil || len(rawFiles) < 2 {
				t.Fatalf("history not present in the archive: %v, %v", rawFiles, err)
			}
			for _, name := range rawFiles {
				body, err := os.ReadFile(name)
				if err != nil {
					t.Fatal(err)
				}
				var snapshot monitoring.Report
				if err := json.Unmarshal(body, &snapshot); err != nil || snapshot.InventoryAt != nil || len(snapshot.Inventory) != 0 {
					t.Fatalf("backfill fabricated an inventory snapshot: %s, %v", body, err)
				}
			}
		})
	}
}
