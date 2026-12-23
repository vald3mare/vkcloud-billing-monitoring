package reporting

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"time"

	"cloud-manager/internal/instance"
	"cloud-manager/internal/monitoring"
	"cloud-manager/internal/monitoring/history"
	"cloud-manager/internal/monitoring/statistics"
)

const (
	historyWindow        = 7 * 24 * time.Hour
	historyVMsPerRequest = 50
)

func (h *HistoricalMetrics) fill(ctx context.Context, period usagePeriod, inventory map[string]instance.InventoryVM, summaries map[string]*history.Summary, archive *Writer) (bool, []string, error) {
	ids := make([]string, 0, len(inventory)+len(summaries))
	for id := range inventory {
		ids = append(ids, id)
	}
	for id := range summaries {
		if _, exists := inventory[id]; !exists {
			ids = append(ids, id)
		}
	}
	slices.Sort(ids)
	newData := false
	var issues []string
	window := max(1, min(int64(historyWindow/h.step), 10_000))
	for start := period.start; start.Before(period.end); {
		if err := ctx.Err(); err != nil {
			return newData, issues, err
		}
		end := start.Add(time.Duration(window) * h.step)
		if end.After(period.end) {
			end = period.end
		}
		report := monitoring.Report{Start: start, End: end, Step: h.step.String()}
		expected := int((end.Sub(start)-1)/h.step) + 1
		for queryIndex, metric := range []string{
			monitoring.CPUUsagePercent, monitoring.RAMUsagePercent, monitoring.RAMAvailablePercent, monitoring.SwapUsagePercent,
		} {
			covered, missing := missingHistory(ids, summaries, metric, start, end, h.step, expected)
			for len(missing) > 0 {
				size := min(len(missing), historyVMsPerRequest)
				batch := missing[:size]
				missing = missing[size:]
				queries := monitoring.HostUsageQueries(batch)
				if len(queries) == 0 {
					continue
				}
				query := queries[queryIndex]
				series, err := h.source.QueryRange(ctx, monitoring.RangeQuery{Query: query, Start: start, End: end, Step: h.step})
				if ctx.Err() != nil {
					return newData, issues, ctx.Err()
				}
				if err != nil {
					issues = append(issues, fmt.Sprintf("%s %s — %s: %v", metric, start.Format(time.RFC3339), end.Format(time.RFC3339), err))
					h.logger.Warn("historical metrics query failed", "start", start, "end", end, "metric", metric, "vms", len(batch), "error", err)
					continue
				}
				added, points, validVMs := newHistory(series, batch, covered, start, end, h.step)
				h.logger.Info("historical metrics queried", "start", start, "end", end, "metric", metric,
					"vms", len(batch), "vms_with_data", validVMs, "points", points,
					"coverage_percent", 100*float64(points)/(float64(expected)*float64(len(batch))))
				if len(added) > 0 {
					report.Results = append(report.Results, monitoring.Result{Query: query, Series: added})
				}
			}
		}
		if len(report.Results) > 0 {
			if _, err := archive.writeHistory(ctx, report); err != nil {
				return newData, issues, err
			}
			newData = true
		}
		start = end
	}
	return newData, issues, nil
}

func missingHistory(ids []string, summaries map[string]*history.Summary, metric string, start, end time.Time, step time.Duration, expected int) (map[string]map[int]bool, []string) {
	covered := make(map[string]map[int]bool)
	var missing []string
	for _, id := range ids {
		slots := make(map[int]bool)
		if summary := summaries[id]; summary != nil {
			for _, result := range summary.Workload.Raw {
				if result.Query.Name != metric {
					continue
				}
				for _, series := range result.Series {
					for _, point := range series.Values {
						if slot, ok := historySlot(point, start, end, step); ok {
							slots[slot] = true
						}
					}
				}
			}
		}
		if len(slots) < expected {
			covered[id] = slots
			missing = append(missing, id)
		}
	}
	return covered, missing
}

func newHistory(series []monitoring.Series, ids []string, covered map[string]map[int]bool, start, end time.Time, step time.Duration) ([]monitoring.Series, int, int) {
	received := make(map[string]map[int]bool, len(ids))
	for _, id := range ids {
		received[id] = make(map[int]bool)
	}
	var added []monitoring.Series
	var points, validVMs int
	for _, line := range series {
		id := strings.ToLower(line.Labels["vm_uuid"])
		slots, requested := received[id]
		if !requested {
			continue
		}
		var samples []monitoring.Sample
		for _, point := range line.Values {
			slot, ok := historySlot(point, start, end, step)
			if !ok || slots[slot] {
				continue
			}
			if len(slots) == 0 {
				validVMs++
			}
			slots[slot] = true
			points++
			if !covered[id][slot] {
				samples = append(samples, point)
			}
		}
		if len(samples) > 0 {
			added = append(added, monitoring.Series{Labels: line.Labels, Values: samples})
		}
	}
	return added, points, validVMs
}

func historySlot(point monitoring.Sample, start, end time.Time, step time.Duration) (int, bool) {
	from := float64(start.Unix()) + float64(start.Nanosecond())/float64(time.Second)
	to := float64(end.Unix()) + float64(end.Nanosecond())/float64(time.Second)
	if point.Timestamp < from || point.Timestamp >= to {
		return 0, false
	}
	value, ok := statistics.ParseValue(point.Value)
	return int((point.Timestamp - from) / step.Seconds()), ok && value >= 0 && value <= 100
}
