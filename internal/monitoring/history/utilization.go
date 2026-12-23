package history

import (
	"slices"
	"time"

	"cloud-manager/internal/monitoring"
	"cloud-manager/internal/monitoring/statistics"
)

type observations struct {
	sum   float64
	count int
}

func workloadStats(series map[seriesKey]*archivedSeries, start, end time.Time) (Workload, Utilization) {
	cpu, cpuStep := measurements(series, monitoring.CPUUsagePercent)
	ram, ramStep := measurements(series, monitoring.RAMUsagePercent)
	available, availableStep := measurements(series, monitoring.RAMAvailablePercent)
	swap, swapStep := measurements(series, monitoring.SwapUsagePercent)
	workload := Workload{
		CPU: measurementSummary(cpu, cpuStep, start, end), RAM: measurementSummary(ram, ramStep, start, end),
		Available: measurementSummary(available, availableStep, start, end), Swap: measurementSummary(swap, swapStep, start, end),
		Raw: rawSeries(series),
	}
	return workload, Utilization{
		CPUIdle: share(cpu, func(value float64) bool { return value <= IdleCPUPercent }),
		CPUHigh: share(cpu, highLoad),
		RAMHigh: share(ram, highLoad),
	}
}

func highLoad(value float64) bool {
	return value >= HighLoadPercent
}

func measurements(series map[seriesKey]*archivedSeries, metric string) (map[float64]observations, time.Duration) {
	var step time.Duration
	var matching []seriesKey
	for key, line := range series {
		if key.expression == metric && line.query.Name == metric && len(line.points) > 0 {
			if step == 0 || step > line.step {
				step = line.step
			}
			matching = append(matching, key)
		}
	}
	slices.SortFunc(matching, compareSeries)
	points := make(map[float64]observations)
	for _, key := range matching {
		for timestamp, raw := range series[key].points {
			value, valid := statistics.ParseValue(raw)
			if !valid || value < 0 || value > 100 {
				continue
			}
			samples := points[timestamp]
			samples.sum += value
			samples.count++
			points[timestamp] = samples
		}
	}
	return points, step
}

func measurementSummary(points map[float64]observations, step time.Duration, start, end time.Time) monitoring.Summary {
	if len(points) == 0 {
		return monitoring.Summary{}
	}
	values := make([]float64, 0, len(points))
	slots := make(map[int64]struct{})
	from := float64(start.Unix())
	for timestamp, point := range points {
		values = append(values, point.sum/float64(point.count))
		slots[int64((timestamp-from)/step.Seconds())] = struct{}{}
	}
	expected := int64((end.Sub(start)-1)/step) + 1
	summary := monitoring.Summary(statistics.CalculateNumbers(values, expected))
	summary.CoveragePercent = 100 * float64(len(slots)) / float64(expected)
	return summary
}

func rawSeries(series map[seriesKey]*archivedSeries) []monitoring.Result {
	keys := make([]seriesKey, 0, len(series))
	for key := range series {
		keys = append(keys, key)
	}
	slices.SortFunc(keys, compareSeries)
	results := make([]monitoring.Result, 0, len(keys))
	for _, key := range keys {
		line := series[key]
		points := make([]monitoring.Sample, 0, len(line.points))
		for timestamp, value := range line.points {
			points = append(points, monitoring.Sample{Timestamp: timestamp, Value: value})
		}
		slices.SortFunc(points, func(a, b monitoring.Sample) int {
			if a.Timestamp < b.Timestamp {
				return -1
			}
			if a.Timestamp > b.Timestamp {
				return 1
			}
			return 0
		})
		results = append(results, monitoring.Result{Query: line.query, Series: []monitoring.Series{{Labels: line.labels, Values: points}}})
	}
	return results
}

func share(points map[float64]observations, matches func(float64) bool) *float64 {
	if len(points) == 0 {
		return nil
	}
	var count int
	for _, samples := range points {
		if matches(samples.sum / float64(samples.count)) {
			count++
		}
	}
	value := 100 * float64(count) / float64(len(points))
	return &value
}
