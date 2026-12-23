package reporting

import (
	"context"
	"time"

	"cloud-manager/internal/monitoring"
)

func (w *Writer) Write(ctx context.Context, report monitoring.Report) (string, error) {
	stamp := report.End.UTC().Format("20060102T150405Z")
	return w.files.Write(ctx, "metrics-"+stamp+".json", report)
}

func (w *Writer) writeHistory(ctx context.Context, report monitoring.Report) (string, error) {
	layout := "20060102T150405Z"
	stem := "metrics-" + report.End.UTC().Format(layout) + "-history-" + report.Start.UTC().Format(layout)
	return w.files.Write(ctx, stem+"-"+time.Now().UTC().Format("20060102T150405.000000000Z")+".json", report)
}
