package history

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"cloud-manager/internal/instance"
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

func Read(ctx context.Context, directory string, start, end time.Time, vmIDs []string, legacy ...string) (map[string]*Summary, []string, error) {
	return read(ctx, append(legacy, directory), start, end, vmIDs, false)
}

func ReadWorkload(ctx context.Context, directory, legacy string, start, end time.Time) (map[string]*Summary, []string, error) {
	return read(ctx, []string{legacy, directory}, start, end, nil, true)
}

func read(ctx context.Context, directories []string, start, end time.Time, vmIDs []string, workload bool) (map[string]*Summary, []string, error) {
	byVM := make(map[string]map[seriesKey]*archivedSeries, len(vmIDs))
	for _, id := range vmIDs {
		byVM[id] = make(map[seriesKey]*archivedSeries)
	}
	var issues []string
	names, paths, err := snapshots(directories)
	if err != nil {
		return nil, nil, err
	}
	allocations := make(map[string]Allocation)
	var before *monitoring.Report
	for _, name := range names {
		if err := ctx.Err(); err != nil {
			return nil, nil, err
		}
		stamp := strings.TrimSuffix(strings.TrimPrefix(name, "metrics-"), ".json")
		first := start
		if workload {
			first = start.AddDate(0, 0, -1)
		}
		if fileEnd, err := time.Parse("20060102T150405Z", stamp); err == nil && fileEnd.Add(time.Second).Before(first) {
			continue
		}
		snapshot, err := readSnapshot(paths[name])
		if err != nil {
			issues = append(issues, name)
			continue
		}
		if workload && snapshot.InventoryAt != nil {
			at := *snapshot.InventoryAt
			switch {
			case !at.After(start) && !at.Before(first):
				before = &snapshot
			case at.After(start) && at.Before(end.AddDate(0, 0, 1)):
				if before != nil {
					trackInventory(allocations, *before, end)
					before = nil
				}
				trackInventory(allocations, snapshot, end)
			}
		}
		if snapshot.End.Before(start) || !snapshot.Start.Before(end) {
			continue
		}
		step, err := time.ParseDuration(snapshot.Step)
		if err != nil || step < time.Second || snapshot.Start.IsZero() || snapshot.End.Before(snapshot.Start) {
			issues = append(issues, name)
			continue
		}
		addSnapshot(byVM, snapshot, step, start, end, vmIDs == nil)
	}

	for id := range allocations {
		if byVM[id] == nil {
			byVM[id] = make(map[seriesKey]*archivedSeries)
		}
	}
	summaries := make(map[string]*Summary, len(byVM))
	for id, series := range byVM {
		if err := ctx.Err(); err != nil {
			return nil, nil, err
		}
		summary := summarizeHistory(series, start, end, len(issues) > 0)
		if workload {
			summary.Workload, summary.Utilization = workloadStats(series, start, end)
			summary.Workload.Allocation = allocations[id]
		}
		summaries[id] = summary
	}
	return summaries, issues, nil
}

func snapshots(directories []string) ([]string, map[string]string, error) {
	paths := make(map[string]string)
	for _, directory := range directories {
		if directory == "" {
			continue
		}
		entries, err := os.ReadDir(directory)
		if err != nil && !errors.Is(err, os.ErrNotExist) {
			return nil, nil, err
		}
		for _, entry := range entries {
			name := entry.Name()
			if !entry.IsDir() && strings.HasPrefix(name, "metrics-") && strings.HasSuffix(name, ".json") {
				paths[name] = filepath.Join(directory, name)
			}
		}
	}
	names := make([]string, 0, len(paths))
	for name := range paths {
		names = append(names, name)
	}
	slices.Sort(names)
	return names, paths, nil
}

func trackInventory(allocations map[string]Allocation, snapshot monitoring.Report, end time.Time) {
	at := *snapshot.InventoryAt
	for _, vm := range snapshot.Inventory {
		id := strings.ToLower(vm.ID)
		if id == "" || vm.Shape.VCPUs <= 0 || vm.Shape.RAMMiB <= 0 {
			continue
		}
		allocation, found := allocations[id]
		if !found {
			if !at.Before(end) {
				continue
			}
			allocation.Shape = vm.Shape
			allocation.From = at
		} else if !SameAllocation(allocation.Shape, vm.Shape) {
			allocation.Changed = true
		} else if allocation.Shape.ExtraSpecs == nil && vm.Shape.ExtraSpecs != nil {
			allocation.Shape = vm.Shape
		}
		allocation.Protected = allocation.Protected || vm.Protected
		if at.After(allocation.Through) {
			allocation.Through = at
		}
		allocations[id] = allocation
	}
}

func SameAllocation(a, b instance.Flavor) bool {
	return a.ID == b.ID && a.Name == b.Name && a.VCPUs == b.VCPUs && a.RAMMiB == b.RAMMiB &&
		a.DiskGiB == b.DiskGiB && a.EphemeralGiB == b.EphemeralGiB && a.SwapMiB == b.SwapMiB &&
		(a.ExtraSpecs == nil || b.ExtraSpecs == nil || a.SameExtraSpecs(b))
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

func addSnapshot(byVM map[string]map[seriesKey]*archivedSeries, snapshot monitoring.Report, step time.Duration, start, end time.Time, allVMs bool) {
	from, to := float64(start.Unix()), float64(end.Unix())
	for _, result := range snapshot.Results {
		for _, series := range result.Series {
			id := strings.ToLower(series.Labels["vm_uuid"])
			if id == "" {
				continue
			}
			vm := byVM[id]
			if vm == nil {
				if !allVMs || !slices.ContainsFunc(series.Values, func(point monitoring.Sample) bool {
					return point.Timestamp >= from && point.Timestamp < to
				}) {
					continue
				}
				vm = make(map[seriesKey]*archivedSeries)
				byVM[id] = vm
			}
			labels, _ := json.Marshal(series.Labels)
			expression := result.Query.Expression
			switch result.Query.Name {
			case monitoring.CPUUsagePercent:
				if result.Query.Namespace == "mcs/vm" && strings.Contains(expression, "cpu_usage_idle") &&
					!strings.Contains(expression, "cpu_usage_user") && !strings.Contains(expression, "cpu_usage_system") {
					expression = result.Query.Name
				}
			case monitoring.RAMUsagePercent, monitoring.RAMAvailablePercent, monitoring.SwapUsagePercent:
				if result.Query.Namespace == "mcs/vm" && canonicalMemoryQuery(result.Query) {
					expression = result.Query.Name
				}
			}
			key := seriesKey{result.Query.Namespace, expression, string(labels)}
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
					_, exists := history.points[point.Timestamp]
					if _, valid := statistics.ParseValue(point.Value); valid || !exists {
						history.points[point.Timestamp] = point.Value
					}
				}
			}
		}
	}
}

func canonicalMemoryQuery(query monitoring.Query) bool {
	switch query.Name {
	case monitoring.RAMUsagePercent:
		return strings.Contains(query.Expression, "mem_used_percent")
	case monitoring.RAMAvailablePercent:
		return strings.Contains(query.Expression, "mem_available_percent")
	case monitoring.SwapUsagePercent:
		return strings.Contains(query.Expression, "swap_used_percent")
	}
	return false
}

func summarizeHistory(series map[seriesKey]*archivedSeries, start, end time.Time, archiveIssues bool) *Summary {
	result := &Summary{Status: "missing", Series: make([]MetricSummary, 0, len(series))}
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
			if _, valid := statistics.ParseValue(value); !valid {
				continue
			}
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
