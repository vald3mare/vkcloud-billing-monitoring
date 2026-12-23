package reporting

import (
	"context"
	"time"

	"cloud-manager/internal/billing"
)

func (w *Writer) HasMonthly(month string) (bool, error) {
	if w.monthly != nil {
		return w.monthly.HasTable("billing-monthly-"+month, month)
	}
	return w.files.Exists("monthly-"+month+".json", "monthly-"+month+".csv", "monthly-"+month+".xlsx")
}

func (w *Writer) HasWeekly(start string) (bool, error) {
	stem := "billing-weekly-" + start
	if w.weekly != nil {
		return w.weekly.HasTable(stem, start)
	}
	return w.files.Exists(stem+".json", stem+".csv", stem+".xlsx")
}

func (w *Writer) Write(ctx context.Context, report billing.Report) error {
	if w.monthly != nil && (report.Monthly || report.Weekly) {
		stem, err := report.CalendarStem()
		if err != nil {
			return err
		}
		if report.Weekly {
			return w.weekly.WriteTable(ctx, stem, report.Period.DateFrom, report, billingSheet(report))
		}
		date, err := time.Parse(time.DateOnly, report.Period.DateFrom)
		if err != nil {
			return err
		}
		return w.monthly.WriteTable(ctx, stem, date.Format("2006-01"), report, billingSheet(report))
	}
	base, err := report.ArchiveStem()
	if err != nil {
		return err
	}
	return w.files.WriteTable(ctx, base, report.Period.DateFrom, report, billingSheet(report))
}
