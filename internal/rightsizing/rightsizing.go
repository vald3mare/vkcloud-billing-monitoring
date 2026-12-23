package rightsizing

import (
	"cloud-manager/internal/instance"
	"cloud-manager/internal/monitoring"
)

type Status string

const (
	Downsize         Status = "DOWNSIZE"
	Keep             Status = "KEEP"
	UpsideReview     Status = "UPSIDE_REVIEW"
	InsufficientData Status = "INSUFFICIENT_DATA"
	ManualReview     Status = "MANUAL_REVIEW"
)

type Policy struct {
	MinimumCoverage  float64 `json:"minimum_coverage_percent"`
	CPUTargetP95     float64 `json:"cpu_target_p95"`
	CPUPeakLimit     float64 `json:"cpu_peak_limit"`
	RAMTargetP95     float64 `json:"ram_target_p95"`
	RAMPeakLimit     float64 `json:"ram_peak_limit"`
	MinimumAvailable float64 `json:"minimum_available_ram_percent"`
}

type Input struct {
	VM                instance.InventoryVM
	Present           bool
	Managed           bool
	AllocationKnown   bool
	AllocationChanged bool
	CPU, RAM          monitoring.Summary
	Available, Swap   monitoring.Summary
}

type Advice struct {
	Status         Status           `json:"status"`
	Reason         string           `json:"reason"`
	RequiredVCPUs  int              `json:"required_vcpu,omitempty"`
	RequiredRAMMiB float64          `json:"required_ram_mib,omitempty"`
	Preliminary    bool             `json:"preliminary,omitempty"`
	Recommended    *instance.Flavor `json:"recommended_flavor,omitempty"`
}

func DefaultPolicy() Policy {
	return Policy{
		MinimumCoverage: 90, CPUTargetP95: 60, CPUPeakLimit: 85,
		RAMTargetP95: 70, RAMPeakLimit: 80, MinimumAvailable: 20,
	}
}
