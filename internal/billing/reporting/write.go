package reporting

import (
	"context"
	"io"
	"time"

	"cloud-manager/internal/billing"
	"cloud-manager/internal/reporting"
)

func (w *Writer) HasMonthly(month string) (bool, error) {
	return w.hasReport("monthly-"+month, "billing-summary-"+month, month)
}

func (w *Writer) HasWeekly(start string) (bool, error) {
	stem := "billing-weekly-" + start
	return w.hasReport(stem, stem, start)
}

func (w *Writer) hasReport(stem, workbook, period string) (bool, error) {
	exists, err := w.files.Exists(stem+".json", stem+".csv")
	if err != nil || !exists || w.workbooks == nil {
		return exists, err
	}
	return w.workbooks.HasXLSM(workbook+".xlsm", period)
}

func (w *Writer) Write(ctx context.Context, report billing.Report) error {
	base, err := report.ArchiveStem()
	if err != nil {
		return err
	}
	outputs := []reporting.Output{{Name: base + ".csv", Encode: func(output io.Writer) error {
		return writeCSV(output, report)
	}}}
	if w.workbooks == nil {
		outputs = append(outputs, reporting.Output{Name: base + ".xlsx", Encode: func(output io.Writer) error {
			return reporting.WriteXLSX(ctx, output, billingSheet(report))
		}})
	}
	if _, err := w.files.Write(ctx, base+".json", report, outputs...); err != nil {
		return err
	}
	if w.workbooks != nil {
		if report.Weekly {
			return w.workbooks.WriteXLSM(ctx, base+".xlsm", report.Period.DateFrom, billingSheet(report))
		}
		date, err := time.Parse("2006-01-02", report.Period.DateFrom)
		if err != nil {
			return err
		}
		month := date.Format("2006-01")
		return w.workbooks.WriteXLSM(ctx, "billing-summary-"+month+".xlsm", month, billingSheet(report))
	}
	return nil
}
