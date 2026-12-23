package reporting

import (
	"context"
	"io"

	"cloud-manager/internal/monitoring"
)

func (w *Writer) Write(ctx context.Context, report monitoring.Report) (string, error) {
	stamp := report.End.UTC().Format("20060102T150405Z")
	return w.files.Write(ctx, "metrics-"+stamp+".json", "summary-"+stamp+".csv", report, func(output io.Writer) error {
		return writeCSV(output, report)
	})
}
