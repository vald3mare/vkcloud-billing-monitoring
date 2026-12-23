package billing

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"cloud-manager/internal/monitoring"
	"cloud-manager/internal/monitoring/statistics"
)

type seriesKey struct {
	namespace  string
	expression string
	labels     string
}

type archivedSeries struct {
	query  monitoring.Query
	labels map[string]string
	step   time.Duration
	points map[float64]string
}

func (c *collector) addHistory(ctx context.Context, report *Report, start time.Time) error {
	end := start.AddDate(0, 1, 0)
	byVM := make(map[string]map[seriesKey]*archivedSeries, len(report.VMs))
	for _, vm := range report.VMs {
		byVM[vm.ID] = make(map[seriesKey]*archivedSeries)
	}
	entries, err := os.ReadDir(c.archiveDir)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	for _, entry := range entries {
		if err := ctx.Err(); err != nil {
			return err
		}
		name := entry.Name()
		if entry.IsDir() || !strings.HasPrefix(name, "metrics-") || !strings.HasSuffix(name, ".json") {
			continue
		}
		stamp := strings.TrimSuffix(strings.TrimPrefix(name, "metrics-"), ".json")
		if fileEnd, err := time.Parse("20060102T150405Z", stamp); err == nil && fileEnd.Add(time.Second).Before(start) {
			continue
		}
		snapshot, err := readSnapshot(filepath.Join(c.archiveDir, name))
		if err != nil {
			report.ArchiveIssues = append(report.ArchiveIssues, name)
			continue
		}
		if snapshot.End.Before(start) || !snapshot.Start.Before(end) {
			continue
		}
		step, err := time.ParseDuration(snapshot.Step)
		if err != nil || step < time.Second || snapshot.Start.IsZero() || snapshot.End.Before(snapshot.Start) {
			report.ArchiveIssues = append(report.ArchiveIssues, name)
			continue
		}
		addSnapshot(byVM, snapshot, step, start, end)
	}

	for i := range report.VMs {
		if err := ctx.Err(); err != nil {
			return err
		}
		vm := &report.VMs[i]
		vm.Monitoring = summarizeHistory(byVM[vm.ID], start, end, len(report.ArchiveIssues) > 0)
	}
	return nil
}

func readSnapshot(path string) (monitoring.Report, error) {
	file, err := os.Open(path)
	if err != nil {
		return monitoring.Report{}, err
	}
	defer file.Close()
	var snapshot monitoring.Report
	err = json.NewDecoder(file).Decode(&snapshot)
	return snapshot, err
}

func addSnapshot(byVM map[string]map[seriesKey]*archivedSeries, snapshot monitoring.Report, step time.Duration, start, end time.Time) {
	from, to := float64(start.Unix()), float64(end.Unix())
	for _, result := range snapshot.Results {
		for _, series := range result.Series {
			vm := byVM[strings.ToLower(series.Labels["vm_uuid"])]
			if vm == nil {
				continue
			}
			labels, _ := json.Marshal(series.Labels)
			key := seriesKey{result.Query.Namespace, result.Query.Expression, string(labels)}
			history := vm[key]
			if history == nil {
				history = &archivedSeries{
					query: result.Query, labels: series.Labels, step: step, points: make(map[float64]string),
				}
				vm[key] = history
			}
			history.step = min(history.step, step)
			for _, point := range series.Values {
				if point.Timestamp >= from && point.Timestamp < to {
					if _, valid := statistics.ParseValue(point.Value); valid {
						history.points[point.Timestamp] = point.Value
					}
				}
			}
		}
	}
}

func summarizeHistory(series map[seriesKey]*archivedSeries, start, end time.Time, archiveIssues bool) *Monitoring {
	result := &Monitoring{Status: "missing", Series: make([]MetricSummary, 0, len(series))}
	keys := make([]seriesKey, 0, len(series))
	for key := range series {
		keys = append(keys, key)
	}
	slices.SortFunc(keys, compareSeries)
	var filled int64
	for _, key := range keys {
		history := series[key]
		expected := int64((end.Sub(start)-1)/history.step) + 1
		slots := make(map[int64]bool)
		values := make([]string, 0, len(history.points))
		for timestamp, value := range history.points {
			values = append(values, value)
			slots[int64((timestamp-float64(start.Unix()))/history.step.Seconds())] = true
		}
		summary := monitoring.Summary(statistics.Calculate(values, expected))
		summary.CoveragePercent = 100 * float64(len(slots)) / float64(expected)
		result.Series = append(result.Series, MetricSummary{
			Query: history.query, Labels: history.labels, Step: history.step.String(),
			ExpectedSamples: expected, Summary: summary,
		})
		result.Samples += summary.Samples
		result.ExpectedSamples += expected
		filled += int64(len(slots))
	}
	if result.ExpectedSamples > 0 {
		result.CoveragePercent = 100 * float64(filled) / float64(result.ExpectedSamples)
	}
	if result.Samples > 0 {
		result.Status = "partial"
		if filled == result.ExpectedSamples && !archiveIssues {
			result.Status = "complete"
		}
	}
	return result
}

func compareSeries(a, b seriesKey) int {
	if comparison := strings.Compare(a.namespace, b.namespace); comparison != 0 {
		return comparison
	}
	if comparison := strings.Compare(a.expression, b.expression); comparison != 0 {
		return comparison
	}
	return strings.Compare(a.labels, b.labels)
}
