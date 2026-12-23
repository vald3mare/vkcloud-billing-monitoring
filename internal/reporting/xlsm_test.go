package reporting

import (
	"archive/zip"
	"context"
	"io"
	"path/filepath"
	"strings"
	"testing"

	"github.com/xuri/excelize/v2"
)

func TestXLSMStoresPeriodAndWorkbookType(t *testing.T) {
	dir := t.TempDir()
	writer := NewWriter(dir)
	const name = "report.xlsm"
	if found, err := writer.HasXLSM(name, "2026-12"); err != nil || found {
		t.Fatalf("unexpected missing workbook state: %t, %v", found, err)
	}
	if err := writer.WriteXLSM(context.Background(), name, "2026-12", Sheet{
		Name: "Report", Columns: []Column{{Header: "value", Width: 12}}, Rows: [][]any{{1}},
	}); err != nil {
		t.Fatal(err)
	}
	for period, want := range map[string]bool{"2026-12": true, "2027-01": false} {
		if got, err := writer.HasXLSM(name, period); err != nil || got != want {
			t.Fatalf("period %s: got %t, want %t: %v", period, got, want, err)
		}
	}
	file, err := zip.OpenReader(filepath.Join(dir, name))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = file.Close() })
	for _, entry := range file.File {
		if entry.Name == "xl/vbaProject.bin" {
			t.Fatal("workbook contains a VBA project")
		}
	}
	types, err := file.Open("[Content_Types].xml")
	if err != nil {
		t.Fatal(err)
	}
	defer types.Close()
	body, err := io.ReadAll(types)
	if err != nil || !strings.Contains(string(body), excelize.ContentTypeMacro) {
		t.Fatalf("missing XLSM workbook content type: %s, %v", body, err)
	}
}
