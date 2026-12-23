package reporting

import (
	"bytes"
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"testing"
	"time"

	"cloud-manager/internal/monitoring"
)

func TestWriter(t *testing.T) {
	dir := t.TempDir()
	w := NewArchiveWriter(dir)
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

	if _, err := w.Write(context.Background(), report); err != nil {
		t.Fatal(err)
	}
	files, err := os.ReadDir(dir)
	if err != nil || len(files) != 1 {
		t.Fatalf("expected exactly one archive file, got %v: %v", files, err)
	}
}
