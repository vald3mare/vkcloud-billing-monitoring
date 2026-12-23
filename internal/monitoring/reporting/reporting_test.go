package reporting

import (
	"bytes"
	"context"
	"encoding/csv"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"cloud-manager/internal/monitoring"
)

func TestWriter(t *testing.T) {
	dir := t.TempDir()
	w := NewWriter(dir)
	end := time.Date(2026, 12, 22, 12, 0, 0, 0, time.UTC)
	minimum, maximum, average, median, p95 := 2.0, 4.0, 3.0, 3.0, 3.9
	report := monitoring.Report{
		Start: end.Add(-3 * time.Minute),
		End:   end,
		Step:  "1m0s",
		Results: []monitoring.Result{{
			Query: monitoring.Query{Name: "cpu,user", Namespace: "mcs/vm", Expression: "cpu_usage_user"},
			Series: []monitoring.Series{
				{
					Labels: map[string]string{"__name__": "cpu_usage_user", "vm_uuid": "vm", "hostname": "узел, «один»", "cpu": "0"},
					Values: []monitoring.Sample{{Timestamp: 123, Value: "2"}, {Timestamp: 183, Value: "NaN"}, {Timestamp: 243, Value: "4"}},
					Summary: monitoring.Summary{
						Min: &minimum, Max: &maximum, Avg: &average, Median: &median, P95: &p95, Samples: 2, CoveragePercent: 50,
					},
				},
				{
					Labels: map[string]string{"vm_uuid": "vm", "cpu": "1"},
					Values: []monitoring.Sample{{Timestamp: 123, Value: "NaN"}},
				},
			},
		}},
	}
	path, err := w.Write(context.Background(), report)
	if err != nil {
		t.Fatal(err)
	}
	if filepath.Base(path) != "metrics-20261222T120000Z.json" {
		t.Fatalf("unexpected JSON path: %s", path)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var actual monitoring.Report
	if err := json.Unmarshal(data, &actual); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(actual, report) || !bytes.Contains(data, []byte(`"min": null`)) {
		t.Fatalf("unexpected JSON report: %s", data)
	}

	data, err = os.ReadFile(filepath.Join(dir, "summary-20261222T120000Z.csv"))
	if err != nil {
		t.Fatal(err)
	}
	content, hasBOM := bytes.CutPrefix(data, []byte("\uFEFF"))
	if !hasBOM || !bytes.HasSuffix(content, []byte("\r\n")) {
		t.Fatal("expected UTF-8 BOM and CRLF in CSV")
	}
	rows, err := csv.NewReader(bytes.NewReader(content)).ReadAll()
	if err != nil {
		t.Fatal(err)
	}
	want := [][]string{
		{"start", "end", "hostname", "vm_uuid", "query_name", "metric", "labels", "min", "max", "avg", "median", "p95", "samples", "coverage_percent"},
		{"2026-12-22T11:57:00Z", "2026-12-22T12:00:00Z", "узел, «один»", "vm", "cpu,user", "cpu_usage_user",
			`{"__name__":"cpu_usage_user","cpu":"0","hostname":"узел, «один»","vm_uuid":"vm"}`, "2", "4", "3", "3", "3.9", "2", "50"},
		{"2026-12-22T11:57:00Z", "2026-12-22T12:00:00Z", "", "vm", "cpu,user", "cpu_usage_user",
			`{"cpu":"1","vm_uuid":"vm"}`, "", "", "", "", "", "0", "0"},
	}
	if !reflect.DeepEqual(rows, want) {
		t.Fatalf("unexpected CSV rows: %q", rows)
	}

	if _, err := w.Write(context.Background(), report); err != nil {
		t.Fatal(err)
	}
	files, err := os.ReadDir(dir)
	if err != nil || len(files) != 3 {
		t.Fatalf("expected exactly three report files, got %v: %v", files, err)
	}
}

func TestWriterRollsBackSidecarsOnJSONPublishFailure(t *testing.T) {
	for _, tc := range []struct {
		name        string
		hadPrevious bool
	}{
		{"first export", false},
		{"repeat export", true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			end := time.Date(2026, 12, 22, 12, 0, 0, 0, time.UTC)
			jsonPath := filepath.Join(dir, "metrics-20261222T120000Z.json")
			names := []string{"summary-20261222T120000Z.csv", "summary-20261222T120000Z.xlsx"}
			if err := os.Mkdir(jsonPath, 0700); err != nil {
				t.Fatal(err)
			}
			if tc.hadPrevious {
				for _, name := range names {
					if err := os.WriteFile(filepath.Join(dir, name), []byte(name), 0600); err != nil {
						t.Fatal(err)
					}
				}
			}

			_, err := NewWriter(dir).Write(context.Background(), monitoring.Report{End: end})
			if err == nil || !strings.Contains(err.Error(), "publish JSON") {
				t.Fatalf("expected a JSON publish failure, got %v", err)
			}
			for _, name := range names {
				actual, err := os.ReadFile(filepath.Join(dir, name))
				if tc.hadPrevious {
					if err != nil || string(actual) != name {
						t.Fatalf("previous %s was lost: %q, %v", name, actual, err)
					}
				} else if !errors.Is(err, os.ErrNotExist) {
					t.Fatalf("%s was published without JSON: %v", name, err)
				}
			}
			staged, err := filepath.Glob(filepath.Join(dir, ".reports-*"))
			if err != nil || len(staged) != 0 {
				t.Fatalf("unexpected staging files: %v, %v", staged, err)
			}
		})
	}
}

func TestCSVFormulaLikeText(t *testing.T) {
	for value, want := range map[string]string{
		"node-01": "node-01",
		"+ node":  "'+ node",
		"  =1+1":  "'  =1+1",
		"@node":   "'@node",
		"- node":  "'- node",
		"":        "",
	} {
		if got := csvText(value); got != want {
			t.Errorf("csvText(%q) = %q, want %q", value, got, want)
		}
	}
}
