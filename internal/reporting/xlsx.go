package reporting

import (
	"context"
	"errors"
	"fmt"
	"io"
	"unicode/utf8"

	"github.com/xuri/excelize/v2"
)

func WriteXLSX(ctx context.Context, output io.Writer, sheet Sheet) error {
	return writeWorkbook(ctx, output, sheet, "", "")
}

func writeWorkbook(ctx context.Context, output io.Writer, sheet Sheet, filename, period string) (err error) {
	if err := ctx.Err(); err != nil {
		return err
	}
	book := excelize.NewFile()
	defer func() { err = errors.Join(err, book.Close()) }()
	if filename != "" {
		book.Path = filename
		if err := book.SetDocProps(&excelize.DocProperties{Subject: period}); err != nil {
			return err
		}
	}
	if err := book.SetDefaultFont("Arial"); err != nil {
		return err
	}
	headerStyle, err := book.NewStyle(&excelize.Style{
		Font: &excelize.Font{Family: "Arial", Bold: true, Color: "FFFFFF"},
		Fill: excelize.Fill{Type: "pattern", Pattern: 1, Color: []string{"243B53"}},
	})
	if err != nil {
		return err
	}
	decimalStyle, err := book.NewStyle(&excelize.Style{NumFmt: 4, Font: &excelize.Font{Family: "Arial"}})
	if err != nil {
		return err
	}
	if err := book.SetSheetName("Sheet1", sheet.Name); err != nil {
		return err
	}
	if err := writeSheet(ctx, book, sheet, headerStyle, decimalStyle); err != nil {
		return fmt.Errorf("sheet %q: %w", sheet.Name, err)
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	return book.Write(output)
}

func writeSheet(ctx context.Context, book *excelize.File, sheet Sheet, headerStyle, decimalStyle int) error {
	header := make([]string, len(sheet.Columns))
	for i, column := range sheet.Columns {
		header[i] = column.Header
		name, err := excelize.ColumnNumberToName(i + 1)
		if err != nil {
			return err
		}
		width := max(column.Width, min(48, float64(utf8.RuneCountInString(column.Header)+4)))
		if err := book.SetColWidth(sheet.Name, name, name, width); err != nil {
			return err
		}
		if column.Decimal {
			if err := book.SetColStyle(sheet.Name, name, decimalStyle); err != nil {
				return err
			}
		}
	}
	if err := book.SetSheetRow(sheet.Name, "A1", &header); err != nil {
		return err
	}
	lastHeader, err := excelize.CoordinatesToCellName(len(header), 1)
	if err != nil {
		return err
	}
	if err := book.SetCellStyle(sheet.Name, "A1", lastHeader, headerStyle); err != nil {
		return err
	}
	if err := writeSheetRows(ctx, book, sheet.Name, 2, sheet.Rows); err != nil {
		return err
	}
	if err := writeSheetRows(ctx, book, sheet.Name, len(sheet.Rows)+3, sheet.Footer); err != nil {
		return err
	}
	lastCell, err := excelize.CoordinatesToCellName(len(header), len(sheet.Rows)+1)
	if err != nil {
		return err
	}
	if err := book.AutoFilter(sheet.Name, "A1:"+lastCell, nil); err != nil {
		return err
	}
	return book.SetPanes(sheet.Name, &excelize.Panes{
		Freeze: true, YSplit: 1, TopLeftCell: "A2", ActivePane: "bottomLeft",
	})
}

func writeSheetRows(ctx context.Context, book *excelize.File, sheet string, firstRow int, rows [][]any) error {
	for i, row := range rows {
		if err := ctx.Err(); err != nil {
			return err
		}
		if err := book.SetSheetRow(sheet, fmt.Sprintf("A%d", firstRow+i), &row); err != nil {
			return err
		}
	}
	return nil
}
