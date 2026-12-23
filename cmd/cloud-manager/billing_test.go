package main

import (
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestManualBillingConfigCheck(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.json")
	config := `{"instances":{"enabled":true,"dry_run":false},"billing":{"project_pid":"mcs123"}}`
	if err := os.WriteFile(path, []byte(config), 0600); err != nil {
		t.Fatal(err)
	}
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	if err := runBillingMonth(logger, path, "2026-12", true); err != nil {
		t.Fatal(err)
	}
	if err := runBillingMonth(logger, path, "", true); err == nil || !strings.Contains(err.Error(), "YYYY-MM") {
		t.Fatalf("expected invalid empty month, got %v", err)
	}
}
