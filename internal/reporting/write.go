package reporting

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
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

func (w *Writer) Write(ctx context.Context, jsonName string, report any, outputs ...Output) (string, error) {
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
	names := make([]string, 0, len(outputs)+1)
	for _, output := range outputs {
		if err := ctx.Err(); err != nil {
			return "", err
		}
		if err := writeFile(filepath.Join(staging, output.Name), output.Encode); err != nil {
			return "", fmt.Errorf("write %s: %w", reportFormat(output.Name), err)
		}
		names = append(names, output.Name)
	}

	names = append(names, jsonName)
	if err := w.publish(ctx, staging, names); err != nil {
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

func (w *Writer) publish(ctx context.Context, staging string, names []string) error {
	w.mu.Lock()
	defer w.mu.Unlock()
	if err := ctx.Err(); err != nil {
		return err
	}

	backups := make([]string, len(names)-1)
	for i, name := range names[:len(names)-1] {
		backup := filepath.Join(staging, "previous-"+name)
		if err := os.Link(filepath.Join(w.directory, name), backup); err == nil {
			backups[i] = backup
		} else if !errors.Is(err, os.ErrNotExist) {
			return fmt.Errorf("preserve previous %s: %w", reportFormat(name), err)
		}
	}

	for i, name := range names {
		path := filepath.Join(w.directory, name)
		if err := os.Rename(filepath.Join(staging, name), path); err != nil {
			publishErr := fmt.Errorf("publish %s: %w", reportFormat(name), err)
			return errors.Join(publishErr, w.restore(names[:i], backups[:i]))
		}
	}
	return nil
}

func (w *Writer) restore(names, backups []string) error {
	var failures []error
	for i := len(names) - 1; i >= 0; i-- {
		path := filepath.Join(w.directory, names[i])
		var err error
		if backups[i] != "" {
			err = os.Rename(backups[i], path)
		} else {
			err = os.Remove(path)
		}
		if err != nil {
			failures = append(failures, fmt.Errorf("restore %s: %w", reportFormat(names[i]), err))
		}
	}
	return errors.Join(failures...)
}

func reportFormat(name string) string {
	return strings.ToUpper(strings.TrimPrefix(filepath.Ext(name), "."))
}
