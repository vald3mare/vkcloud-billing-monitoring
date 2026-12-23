package history

import (
	"time"

	"cloud-manager/internal/monitoring"
	"cloud-manager/internal/monitoring/statistics"
)

type observations struct {
	sum   float64
	count int
}

func utilization(series map[seriesKey]*archivedSeries, start time.Time) Utilization {
	cpu := measurementSlots(series, start, monitoring.CPUUsagePercent)
	ram := measurementSlots(series, start, monitoring.RAMUsagePercent)
	return Utilization{
		CPUIdle: share(cpu, func(value float64) bool { return value <= IdleCPUPercent }),
		CPUHigh: share(cpu, highLoad),
		RAMHigh: share(ram, highLoad),
	}
}

func highLoad(value float64) bool {
	return value >= HighLoadPercent
}

func measurementSlots(series map[seriesKey]*archivedSeries, start time.Time, metric string) map[int64]observations {
	var step time.Duration
	var matching []*archivedSeries
	for _, line := range series {
		if line.query.Name == metric && len(line.points) > 0 {
			if step == 0 || step > line.step {
				step = line.step
			}
			matching = append(matching, line)
		}
	}
	slots := make(map[int64]observations)
	from := float64(start.Unix())
	for _, line := range matching {
		for timestamp, raw := range line.points {
			value, valid := statistics.ParseValue(raw)
			if !valid || value < 0 || value > 100 {
				continue
			}
			slot := int64((timestamp - from) / step.Seconds())
			samples := slots[slot]
			samples.sum += value
			samples.count++
			slots[slot] = samples
		}
	}
	return slots
}

func share(slots map[int64]observations, matches func(float64) bool) *float64 {
	if len(slots) == 0 {
		return nil
	}
	var count int
	for _, samples := range slots {
		if matches(samples.sum / float64(samples.count)) {
			count++
		}
	}
	value := 100 * float64(count) / float64(len(slots))
	return &value
}
