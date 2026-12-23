package history

import (
	"time"

	"cloud-manager/internal/instance"
	"cloud-manager/internal/monitoring"
)

type Summary struct {
	Status          string          `json:"status"`
	Samples         int             `json:"samples"`
	ExpectedSamples int64           `json:"expected_samples"`
	CoveragePercent float64         `json:"coverage_percent"`
	Series          []MetricSummary `json:"series"`
	Utilization     Utilization     `json:"-"`
	Workload        Workload        `json:"-"`
}

type Workload struct {
	CPU        monitoring.Summary  `json:"cpu"`
	RAM        monitoring.Summary  `json:"ram"`
	Available  monitoring.Summary  `json:"ram_available"`
	Swap       monitoring.Summary  `json:"swap"`
	Raw        []monitoring.Result `json:"raw_metrics"`
	Allocation Allocation          `json:"allocation_history"`
}

type Allocation struct {
	Shape     instance.Flavor `json:"shape"`
	From      time.Time       `json:"from"`
	Through   time.Time       `json:"through"`
	Changed   bool            `json:"changed"`
	Protected bool            `json:"protected"`
}

type Utilization struct {
	CPUIdle *float64 `json:"cpu_idle_percent"`
	CPUHigh *float64 `json:"cpu_high_percent"`
	RAMHigh *float64 `json:"ram_high_percent"`
}

const (
	IdleCPUPercent  = 5
	HighLoadPercent = 80
)

type MetricSummary struct {
	Query           monitoring.Query   `json:"query"`
	Labels          map[string]string  `json:"labels"`
	Step            string             `json:"step"`
	ExpectedSamples int64              `json:"expected_samples"`
	Summary         monitoring.Summary `json:"summary"`
}
