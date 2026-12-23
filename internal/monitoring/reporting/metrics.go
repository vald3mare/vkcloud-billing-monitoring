package reporting

import (
	"context"

	"cloud-manager/internal/monitoring"
)

func (w *Writer) Write(ctx context.Context, report monitoring.Report) (string, error) {
	stamp := report.End.UTC().Format("20060102T150405Z")
	return w.files.Write(ctx, "metrics-"+stamp+".json", report)
}
