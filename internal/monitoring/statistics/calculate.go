package statistics

import (
	"math"
	"slices"
	"strconv"
)

func Calculate(values []string, expectedSamples int64) Summary {
	numbers := make([]float64, 0, len(values))
	for _, value := range values {
		if number, ok := ParseValue(value); ok {
			numbers = append(numbers, number)
		}
	}

	return CalculateNumbers(numbers, expectedSamples)
}

func CalculateNumbers(numbers []float64, expectedSamples int64) Summary {
	summary := Summary{Samples: len(numbers)}
	if summary.Samples == 0 {
		return summary
	}
	if expectedSamples > 0 {
		summary.CoveragePercent = 100 * min(1, float64(summary.Samples)/float64(expectedSamples))
	}

	slices.Sort(numbers)
	low, high := numbers[0], numbers[len(numbers)-1]
	avg := average(numbers, max(math.Abs(low), math.Abs(high)))
	median := percentile(numbers, 0.5)
	p95 := percentile(numbers, 0.95)
	summary.Min, summary.Max = &low, &high
	summary.Avg, summary.Median, summary.P95 = &avg, &median, &p95
	return summary
}

func ParseValue(value string) (float64, bool) {
	number, err := strconv.ParseFloat(value, 64)
	return number, err == nil && !math.IsNaN(number) && !math.IsInf(number, 0)
}

func average(numbers []float64, scale float64) float64 {
	if scale == 0 {
		return 0
	}
	var sum, correction float64
	for _, number := range numbers {
		value := number / scale
		next := sum + value
		if math.Abs(sum) >= math.Abs(value) {
			correction += (sum - next) + value
		} else {
			correction += (value - next) + sum
		}
		sum = next
	}
	mean := (sum + correction) / float64(len(numbers))
	return max(-1, min(1, mean)) * scale
}

func percentile(numbers []float64, fraction float64) float64 {
	position := float64(len(numbers)-1) * fraction
	lower, upper := numbers[int(position)], numbers[int(math.Ceil(position))]
	weight := position - math.Floor(position)
	if lower < 0 && upper > 0 {
		return lower*(1-weight) + upper*weight
	}
	return lower + (upper-lower)*weight
}
