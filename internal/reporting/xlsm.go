package reporting

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"

	"github.com/xuri/excelize/v2"
)

func (w *Writer) HasXLSM(name, period string) (found bool, err error) {
	w.mu.Lock()
	defer w.mu.Unlock()
	path := filepath.Join(w.directory, name)
	book, err := excelize.OpenFile(path, excelize.Options{
		UnzipSizeLimit: 64 << 20, UnzipXMLSizeLimit: 4 << 20,
	})
	if errors.Is(err, os.ErrNotExist) {
		return false, nil
	}
	if err != nil {
		return false, fmt.Errorf("open %s: %w", name, err)
	}
	defer func() { err = errors.Join(err, book.Close()) }()
	props, err := book.GetDocProps()
	if err != nil {
		return false, err
	}
	return props.Subject == period, nil
}

func (w *Writer) WriteXLSM(ctx context.Context, name, period string, sheet Sheet) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if err := os.MkdirAll(w.directory, 0750); err != nil {
		return err
	}
	staging, err := os.MkdirTemp(w.directory, ".reports-*")
	if err != nil {
		return err
	}
	defer os.RemoveAll(staging)

	if err := writeFile(filepath.Join(staging, name), func(output io.Writer) error {
		return writeWorkbook(ctx, output, sheet, name, period)
	}); err != nil {
		return err
	}
	return w.publish(ctx, staging, []string{name})
}
