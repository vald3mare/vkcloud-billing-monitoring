package reporting

import (
	"context"
	"io"

	"cloud-manager/internal/monitoring"
	"cloud-manager/internal/reporting"
)

func (w *Writer) Write(ctx context.Context, report monitoring.Report) (string, error) {
	stamp := report.End.UTC().Format("20060102T150405Z")
	outputs := []reporting.Output{{Name: "summary-" + stamp + ".csv", Encode: func(output io.Writer) error {
		return writeCSV(output, report)
	}}}
	if !w.archiveOnly {
		outputs = append(outputs, reporting.Output{Name: "summary-" + stamp + ".xlsx", Encode: func(output io.Writer) error {
			return writeXLSX(ctx, output, report)
		}})
	}
	return w.files.Write(ctx, "metrics-"+stamp+".json", report, outputs...)
}
