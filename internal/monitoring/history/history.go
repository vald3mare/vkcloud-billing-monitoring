package history

import "cloud-manager/internal/monitoring"

type Summary struct {
	Status          string          `json:"status"`
	Samples         int             `json:"samples"`
	ExpectedSamples int64           `json:"expected_samples"`
	CoveragePercent float64         `json:"coverage_percent"`
	Series          []MetricSummary `json:"series"`
	Utilization     Utilization     `json:"-"`
}

type Utilization struct {
	CPUIdle *float64
	CPUHigh *float64
	RAMHigh *float64
}

const (
	IdleCPUPercent = 5
	HighLoadPercent = 80
)

type MetricSummary struct {
	Query           monitoring.Query   `json:"query"`
	Labels          map[string]string  `json:"labels"`
	Step            string             `json:"step"`
	ExpectedSamples int64              `json:"expected_samples"`
	Summary         monitoring.Summary `json:"summary"`
}
