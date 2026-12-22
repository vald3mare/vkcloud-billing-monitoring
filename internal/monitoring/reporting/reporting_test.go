package reporting

import (
	"context"
	"encoding/json"
	"os"
	"testing"
	"time"

	"cloud-manager/internal/monitoring"
)

func TestWriter(t *testing.T) {
	dir := t.TempDir()
	w := NewWriter(dir)
	report := monitoring.Report{End: time.Date(2026, 12, 22, 12, 0, 0, 0, time.UTC), Step: "1m0s", Results: []monitoring.Result{}}
	path, err := w.Write(context.Background(), report)
	if err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var actual monitoring.Report
	if err := json.Unmarshal(data, &actual); err != nil || !actual.End.Equal(report.End) {
		t.Fatalf("bad report: %v", err)
	}
	if _, err := w.Write(context.Background(), report); err != nil {
		t.Fatal(err)
	}
	files, err := os.ReadDir(dir)
	if err != nil || len(files) != 1 {
		t.Fatalf("expected one atomic report: %v", err)
	}
}
