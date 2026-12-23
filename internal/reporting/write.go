package reporting

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
)

func (w *Writer) Exists(jsonName, csvName string) (bool, error) {
	w.mu.Lock()
	defer w.mu.Unlock()
	for _, name := range []string{jsonName, csvName} {
		info, err := os.Stat(filepath.Join(w.directory, name))
		if errors.Is(err, os.ErrNotExist) {
			return false, nil
		}
		if err != nil {
			return false, err
		}
		if !info.Mode().IsRegular() {
			return false, fmt.Errorf("report %q is not a regular file", name)
		}
	}
	return true, nil
}

func (w *Writer) Write(ctx context.Context, jsonName, csvName string, report any, encodeCSV func(io.Writer) error) (string, error) {
	if err := ctx.Err(); err != nil {
		return "", err
	}
	if err := os.MkdirAll(w.directory, 0750); err != nil {
		return "", fmt.Errorf("create report directory: %w", err)
	}
	staging, err := os.MkdirTemp(w.directory, ".reports-*")
	if err != nil {
		return "", err
	}
	defer os.RemoveAll(staging)

	if err := writeFile(filepath.Join(staging, jsonName), func(output io.Writer) error {
		encoder := json.NewEncoder(output)
		encoder.SetIndent("", "  ")
		return encoder.Encode(report)
	}); err != nil {
		return "", fmt.Errorf("write JSON: %w", err)
	}
	if err := writeFile(filepath.Join(staging, csvName), encodeCSV); err != nil {
		return "", fmt.Errorf("write CSV: %w", err)
	}

	if err := w.publish(ctx, staging, jsonName, csvName); err != nil {
		return "", err
	}
	return filepath.Join(w.directory, jsonName), nil
}

func writeFile(path string, encode func(io.Writer) error) error {
	file, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if err != nil {
		return err
	}
	err = encode(file)
	return errors.Join(err, file.Close())
}

func (w *Writer) publish(ctx context.Context, staging, jsonName, csvName string) error {
	w.mu.Lock()
	defer w.mu.Unlock()
	if err := ctx.Err(); err != nil {
		return err
	}

	csvPath := filepath.Join(w.directory, csvName)
	backup := filepath.Join(staging, "previous.csv")
	backupErr := os.Link(csvPath, backup)
	if backupErr != nil && !errors.Is(backupErr, os.ErrNotExist) {
		return fmt.Errorf("preserve previous CSV: %w", backupErr)
	}
	if err := os.Rename(filepath.Join(staging, csvName), csvPath); err != nil {
		return fmt.Errorf("publish CSV: %w", err)
	}
	if err := os.Rename(filepath.Join(staging, jsonName), filepath.Join(w.directory, jsonName)); err != nil {
		publishErr := fmt.Errorf("publish JSON: %w", err)
		var rollbackErr error
		if backupErr == nil {
			rollbackErr = os.Rename(backup, csvPath)
		} else {
			rollbackErr = os.Remove(csvPath)
		}
		if rollbackErr != nil {
			return errors.Join(publishErr, fmt.Errorf("restore CSV: %w", rollbackErr))
		}
		return publishErr
	}
	return nil
}
