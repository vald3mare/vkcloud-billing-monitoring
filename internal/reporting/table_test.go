package reporting

import (
	"bytes"
	"context"
	"encoding/csv"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/xuri/excelize/v2"
)

func TestTableExportsTheSameColumnsAndValues(t *testing.T) {
	dir := t.TempDir()
	writer := NewWriter(dir)
	sheet := Sheet{
		Name:    "Report",
		Columns: []Column{{Header: "name"}, {Header: "active"}, {Header: "total", Decimal: true}},
		Rows:    [][]any{{"ВМ, одна", false, 1.125}, {"=formula", true, DecimalCell("-9007199254740993.125")}},
		Footer:  [][]any{{"Период", "2026-12-01 — 2026-12-31"}, {"Итого", nil, 1.125}},
	}
	if err := writer.WriteTable(context.Background(), "report", "revision", nil, sheet); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(filepath.Join(dir, "report.csv"))
	if err != nil {
		t.Fatal(err)
	}
	content, hasBOM := bytes.CutPrefix(data, []byte("\uFEFF"))
	if !hasBOM || !bytes.HasSuffix(content, []byte("\r\n")) {
		t.Fatal("expected UTF-8 BOM and CRLF in CSV")
	}
	csvRows, err := csv.NewReader(bytes.NewReader(content)).ReadAll()
	if err != nil {
		t.Fatal(err)
	}
	book, err := excelize.OpenFile(filepath.Join(dir, "report.xlsx"))
	if err != nil {
		t.Fatal(err)
	}
	defer book.Close()
	rows, err := book.GetRows("Report")
	if err != nil {
		t.Fatal(err)
	}
	for i, row := range rows {
		padded := make([]string, len(csvRows[0]))
		copy(padded, row)
		rows[i] = padded
	}
	if !reflect.DeepEqual(rows, csvRows) || rows[1][2] != "1.13" || rows[2][0] != "'=formula" || rows[2][2] != "-9007199254740993.13" {
		t.Fatalf("CSV rows %v, XLSX rows %v", csvRows, rows)
	}
}

func TestTableWriterRestoresPreviousSidecarsOnJSONPublishFailure(t *testing.T) {
	for _, hadPrevious := range []bool{false, true} {
		dir := t.TempDir()
		if err := os.Mkdir(filepath.Join(dir, "report.json"), 0700); err != nil {
			t.Fatal(err)
		}
		names := []string{"report.csv", "report.xlsx"}
		for _, name := range names {
			if hadPrevious {
				if err := os.WriteFile(filepath.Join(dir, name), []byte(name), 0600); err != nil {
					t.Fatal(err)
				}
			}
		}

		sheet := Sheet{Name: "Report", Columns: []Column{{Header: "name"}}}
		err := NewWriter(dir).WriteTable(context.Background(), "report", "revision", nil, sheet)
		if err == nil || !strings.Contains(err.Error(), "publish JSON") {
			t.Fatalf("expected a JSON publish failure, got %v", err)
		}
		for _, name := range names {
			actual, err := os.ReadFile(filepath.Join(dir, name))
			if hadPrevious {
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
	}
}
