package reporting

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"

	"cloud-manager/internal/monitoring"
)

func (w *Writer) Write(ctx context.Context, report monitoring.Report) (string, error) {
	if err := ctx.Err(); err != nil {
		return "", err
	}
	if err := os.MkdirAll(w.directory, 0750); err != nil {
		return "", fmt.Errorf("create report directory: %w", err)
	}
	file, err := os.CreateTemp(w.directory, ".metrics-*.tmp")
	if err != nil {
		return "", err
	}
	defer os.Remove(file.Name())
	encoder := json.NewEncoder(file)
	encoder.SetIndent("", "  ")
	if err := encoder.Encode(report); err != nil {
		_ = file.Close()
		return "", err
	}
	if err := file.Close(); err != nil {
		return "", err
	}
	if err := ctx.Err(); err != nil {
		return "", err
	}
	path := filepath.Join(w.directory, fmt.Sprintf("metrics-%s.json", report.End.UTC().Format("20060102T150405Z")))
	if err := os.Rename(file.Name(), path); err != nil {
		return "", err
	}
	return path, nil
}
