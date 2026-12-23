package reporting

import (
	"bytes"
	"context"
	"testing"

	"github.com/xuri/excelize/v2"
)

func TestWorkbookFormatting(t *testing.T) {
	var out bytes.Buffer
	if err := WriteXLSX(context.Background(), &out, Sheet{
		Name:    "Summary",
		Columns: []Column{{Header: "vm_uuid", Width: 40}, {Header: "avg", Width: 15, Decimal: true}},
		Rows:    [][]any{{"vm01", 1.234}},
		Footer:  [][]any{{"total", 3.5}},
	}); err != nil {
		t.Fatal(err)
	}
	book, err := excelize.OpenReader(&out)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = book.Close() })
	if panes, err := book.GetPanes("Summary"); err != nil || !panes.Freeze || panes.YSplit != 1 {
		t.Fatalf("header not frozen: %+v, %v", panes, err)
	}
	if width, err := book.GetColWidth("Summary", "A"); err != nil || width != 40 {
		t.Fatalf("unexpected column width: %v, %v", width, err)
	}
	found := false
	for _, filter := range book.GetDefinedName() {
		if filter.Name == "_xlnm._FilterDatabase" && filter.Scope == "Summary" && filter.RefersTo == "'Summary'!$A$1:$B$2" {
			found = true
		}
	}
	if !found {
		t.Fatalf("autofilter range missing: %+v", book.GetDefinedName())
	}
	raw, err := book.GetCellValue("Summary", "B2", excelize.Options{RawCellValue: true})
	if err != nil || raw != "1.234" {
		t.Fatalf("numeric cell raw value = %q, %v", raw, err)
	}
	display, err := book.GetCellValue("Summary", "B2")
	if err != nil || display != "1.23" {
		t.Fatalf("numeric cell display = %q, %v", display, err)
	}
	footer, err := book.GetCellValue("Summary", "B3")
	if err != nil || footer != "3.50" {
		t.Fatalf("numeric footer display = %q, %v", footer, err)
	}
}
