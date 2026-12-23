package reporting

import (
	"encoding/csv"
	"encoding/json"
	"io"
	"strconv"
	"strings"

	"cloud-manager/internal/billing"
)

func writeCSV(output io.Writer, report billing.Report) error {
	if _, err := io.WriteString(output, "\uFEFF"); err != nil {
		return err
	}
	writer := csv.NewWriter(output)
	writer.UseCRLF = true
	header := []string{
		"project_pid", "date_from", "date_to", "timezone", "vm_uuid", "name", "absent_from_nova",
		"money", "bonus", "total", "compute_total", "volume_total", "ip_total", "other_total", "expenses",
	}
	if report.Monthly {
		header = append(header, "monitoring_status", "monitoring_samples", "monitoring_expected_samples", "monitoring_coverage_percent", "metrics")
	}
	if err := writer.Write(header); err != nil {
		return err
	}
	for _, vm := range report.VMs {
		expenses, err := json.Marshal(vm.Expenses)
		if err != nil {
			return err
		}
		row := []string{
			report.ProjectPID, report.Period.DateFrom, report.Period.DateTo, report.Period.Timezone,
			vm.ID, csvText(vm.Name), strconv.FormatBool(vm.Absent),
			vm.Cost.Money.String(), vm.Cost.Bonus.String(), vm.Cost.Total.String(),
			vm.Categories["compute"].Total.String(), vm.Categories["volume"].Total.String(),
			vm.Categories["ip"].Total.String(), vm.Categories["other"].Total.String(), string(expenses),
		}
		if report.Monthly {
			metrics := vm.Monitoring
			if metrics == nil {
				metrics = &billing.Monitoring{Status: "missing", Series: []billing.MetricSummary{}}
			}
			series, err := json.Marshal(metrics.Series)
			if err != nil {
				return err
			}
			row = append(row, metrics.Status, strconv.Itoa(metrics.Samples),
				strconv.FormatInt(metrics.ExpectedSamples, 10), strconv.FormatFloat(metrics.CoveragePercent, 'f', -1, 64), string(series))
		}
		if err := writer.Write(row); err != nil {
			return err
		}
	}
	writer.Flush()
	return writer.Error()
}

func csvText(value string) string {
	trimmed := strings.TrimSpace(value)
	if trimmed != "" && strings.ContainsRune("=+-@", rune(trimmed[0])) {
		return "'" + value
	}
	return value
}
