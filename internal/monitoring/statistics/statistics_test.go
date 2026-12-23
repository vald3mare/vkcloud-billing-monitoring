package statistics

import (
	"math"
	"testing"
)

func TestCalculate(t *testing.T) {
	for _, tc := range []struct {
		name     string
		values   []string
		expected int64
		want     [5]float64
		samples  int
		coverage float64
	}{
		{"even with invalid values", []string{"8", "NaN", "2", "+Inf", "4", "-Inf", "6", "bad", "1e999"}, 8, [5]float64{2, 8, 5, 5, 7.7}, 4, 50},
		{"odd with negative values", []string{"1", "-2", "0"}, 3, [5]float64{-2, 1, -1.0 / 3, 0, 0.9}, 3, 100},
		{"valid zero", []string{"0"}, 4, [5]float64{}, 1, 25},
		{"more samples than expected", []string{"2", "2"}, 1, [5]float64{2, 2, 2, 2, 2}, 2, 100},
		{"large values", []string{"1e308", "1e308"}, 2, [5]float64{1e308, 1e308, 1e308, 1e308, 1e308}, 2, 100},
		{"opposite large values", []string{"-1e308", "1e308"}, 2, [5]float64{-1e308, 1e308, 0, 0, 9e307}, 2, 100},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got := Calculate(tc.values, tc.expected)
			if got.Samples != tc.samples || got.CoveragePercent != tc.coverage {
				t.Fatalf("got %d samples with %g%% coverage, want %d with %g%%", got.Samples, got.CoveragePercent, tc.samples, tc.coverage)
			}
			for i, value := range []*float64{got.Min, got.Max, got.Avg, got.Median, got.P95} {
				want := tc.want[i]
				if value == nil || math.IsNaN(*value) || math.Abs(*value-want) > 1e-12*max(1, math.Abs(want)) {
					t.Fatalf("unexpected statistic at index %d, want %g: %+v", i, want, got)
				}
			}
		})
	}
}

func TestCalculateWithoutValidSamples(t *testing.T) {
	for _, tc := range []struct {
		name   string
		values []string
	}{
		{"empty", nil},
		{"invalid", []string{"", "n/a", "NaN", "-Inf", "Infinity"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := Calculate(tc.values, 61); got != (Summary{}) {
				t.Fatalf("empty statistics: %+v", got)
			}
		})
	}
}
