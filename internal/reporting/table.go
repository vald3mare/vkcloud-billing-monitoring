package reporting

import (
	"context"
	"encoding/csv"
	"errors"
	"fmt"
	"io"
	"math"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/xuri/excelize/v2"
)

func (w *Writer) HasTable(stem, revision string) (bool, error) {
	exists, err := w.Exists(stem+".json", stem+".csv", stem+".xlsx")
	if err != nil || !exists {
		return exists, err
	}
	return w.hasWorkbook(stem+".xlsx", revision)
}

func (w *Writer) hasWorkbook(name, revision string) (found bool, err error) {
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
	return props.Subject == revision, nil
}

func (w *Writer) WriteTable(ctx context.Context, stem, revision string, report any, sheet Sheet) error {
	sheet.Rows = tableRows(sheet.Rows, sheet.Columns)
	sheet.Footer = tableRows(sheet.Footer, sheet.Columns)
	_, err := w.Write(ctx, stem+".json", report,
		Output{Name: stem + ".csv", Encode: func(output io.Writer) error {
			return writeTableCSV(ctx, output, sheet)
		}},
		Output{Name: stem + ".xlsx", Encode: func(output io.Writer) error {
			return writeWorkbook(ctx, output, sheet, stem+".xlsx", revision)
		}},
	)
	return err
}

func tableRows(rows [][]any, columns []Column) [][]any {
	result := make([][]any, len(rows))
	for i, row := range rows {
		result[i] = make([]any, len(row))
		for j, value := range row {
			decimal := columns[j].Decimal
			switch cell := value.(type) {
			case float64:
				if decimal && math.Abs(cell) < 1e13 {
					value = DecimalCell(strconv.FormatFloat(cell, 'f', -1, 64))
				}
			case string:
				text := strings.TrimSpace(cell)
				if text != "" && strings.ContainsRune("=+-@", rune(text[0])) {
					if _, err := strconv.ParseFloat(text, 64); !decimal || err != nil {
						value = "'" + cell
					}
				}
			}
			result[i][j] = value
		}
	}
	return result
}

func writeTableCSV(ctx context.Context, output io.Writer, sheet Sheet) error {
	if _, err := io.WriteString(output, "\uFEFF"); err != nil {
		return err
	}
	writer := csv.NewWriter(output)
	writer.UseCRLF = true
	header := make([]string, len(sheet.Columns))
	for i, column := range sheet.Columns {
		header[i] = column.Header
	}
	if err := writer.Write(header); err != nil {
		return err
	}
	for _, rows := range [][][]any{sheet.Rows, sheet.Footer} {
		for _, row := range rows {
			if err := ctx.Err(); err != nil {
				return err
			}
			fields := make([]string, len(header))
			for i, cell := range row {
				fields[i] = csvCell(cell, sheet.Columns[i].Decimal)
			}
			if err := writer.Write(fields); err != nil {
				return err
			}
		}
	}
	writer.Flush()
	return writer.Error()
}

func csvCell(value any, decimal bool) string {
	switch cell := value.(type) {
	case nil:
		return ""
	case float64:
		if decimal {
			return strconv.FormatFloat(cell, 'f', 2, 64)
		}
		return strconv.FormatFloat(cell, 'g', -1, 64)
	case bool:
		return strings.ToUpper(strconv.FormatBool(cell))
	default:
		return fmt.Sprint(cell)
	}
}
