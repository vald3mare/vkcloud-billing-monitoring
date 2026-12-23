package reporting

import (
	"context"
	"io"
	"time"

	"cloud-manager/internal/billing"
	"cloud-manager/internal/reporting"
)

func (w *Writer) HasMonthly(month string) (bool, error) {
	return w.files.Exists("monthly-"+month+".json", "monthly-"+month+".csv")
}

func (w *Writer) Write(ctx context.Context, report billing.Report) error {
	date, err := time.Parse("2006-01-02", report.Period.DateFrom)
	if err != nil {
		return err
	}
	prefix := "billing-"
	if report.Monthly {
		prefix = "monthly-"
	}
	base := prefix + date.Format("2006-01")
	_, err = w.files.Write(ctx, base+".json", report,
		reporting.Output{Name: base + ".csv", Encode: func(output io.Writer) error {
			return writeCSV(output, report)
		}},
		reporting.Output{Name: base + ".xlsx", Encode: func(output io.Writer) error {
			return writeXLSX(ctx, output, report)
		}},
	)
	return err
}
