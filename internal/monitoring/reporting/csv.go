package reporting

import (
	"encoding/csv"
	"encoding/json"
	"io"
	"strconv"
	"strings"
	"time"

	"cloud-manager/internal/monitoring"
)

func writeCSV(output io.Writer, report monitoring.Report) error {
	if _, err := io.WriteString(output, "\uFEFF"); err != nil {
		return err
	}
	writer := csv.NewWriter(output)
	writer.UseCRLF = true
	if err := writer.Write([]string{
		"start", "end", "hostname", "vm_uuid", "query_name", "metric", "labels",
		"min", "max", "avg", "median", "p95", "samples", "coverage_percent",
	}); err != nil {
		return err
	}

	start := report.Start.UTC().Format(time.RFC3339Nano)
	end := report.End.UTC().Format(time.RFC3339Nano)
	for _, result := range report.Results {
		for _, series := range result.Series {
			labels, err := json.Marshal(series.Labels)
			if err != nil {
				return err
			}
			metric := series.Labels["__name__"]
			if metric == "" {
				metric = result.Query.Expression
			}
			summary := series.Summary
			if err := writer.Write([]string{
				start, end, csvText(series.Labels["hostname"]), csvText(series.Labels["vm_uuid"]),
				csvText(result.Query.Name), csvText(metric), string(labels),
				formatOptionalNumber(summary.Min), formatOptionalNumber(summary.Max), formatOptionalNumber(summary.Avg),
				formatOptionalNumber(summary.Median), formatOptionalNumber(summary.P95), strconv.Itoa(summary.Samples),
				strconv.FormatFloat(summary.CoveragePercent, 'f', -1, 64),
			}); err != nil {
				return err
			}
		}
	}
	writer.Flush()
	return writer.Error()
}

func formatOptionalNumber(value *float64) string {
	if value == nil {
		return ""
	}
	return strconv.FormatFloat(*value, 'g', -1, 64)
}

func csvText(value string) string {
	trimmed := strings.TrimSpace(value)
	if trimmed != "" && strings.ContainsRune("=+-@", rune(trimmed[0])) {
		return "'" + value
	}
	return value
}
