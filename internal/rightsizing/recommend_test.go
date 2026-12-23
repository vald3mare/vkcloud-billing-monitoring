package rightsizing

import (
	"testing"

	"cloud-manager/internal/instance"
	"cloud-manager/internal/monitoring"
)

func TestRecommendedFlavorIncludesHeadroomAndPeak(t *testing.T) {
	policy := DefaultPolicy()
	input := rightsizingInput()
	flavors := []instance.Flavor{
		{ID: "below-cpu", VCPUs: 4, RAMMiB: 8192, DiskGiB: 40, SpecsKnown: true},
		{ID: "below-ram", VCPUs: 5, RAMMiB: 6144, DiskGiB: 40, SpecsKnown: true},
		{ID: "unknown", VCPUs: 5, RAMMiB: 7168, DiskGiB: 40},
		{ID: "smaller-disk", VCPUs: 5, RAMMiB: 7168, DiskGiB: 39, SpecsKnown: true},
		{ID: "gpu", Name: "gpu-small", VCPUs: 5, RAMMiB: 7168, DiskGiB: 40, SpecsKnown: true},
		{ID: "target", VCPUs: 5, RAMMiB: 8192, DiskGiB: 40, SpecsKnown: true},
		{ID: "cpu-only", VCPUs: 5, RAMMiB: 16384, DiskGiB: 40, SpecsKnown: true},
	}
	advice := policy.Recommend(input, flavors)
	if advice.Status != Downsize || advice.RequiredVCPUs != 5 || advice.RequiredRAMMiB != 6553.6 ||
		advice.Recommended == nil || advice.Recommended.ID != "target" || advice.Reason == "" {
		t.Fatalf("unexpected advice: %+v", advice)
	}
	input.Swap = monitoring.Summary{}
	advice = policy.Recommend(input, flavors)
	if advice.Status != Downsize || advice.Recommended == nil || advice.Recommended.ID != "cpu-only" {
		t.Fatalf("RAM reduced without swap data: %+v", advice)
	}
	advice = policy.Recommend(input, flavors[:len(flavors)-1])
	if advice.Status != ManualReview || advice.Recommended != nil {
		t.Fatalf("unsafe recommendation: %+v", advice)
	}
}

func TestRecommendationGuards(t *testing.T) {
	for _, test := range []struct {
		name   string
		modify func(*Input)
		status Status
	}{
		{"missing from Nova", func(in *Input) { in.Present = false }, ManualReview},
		{"management", func(in *Input) { in.Managed = true }, ManualReview},
		{"critical", func(in *Input) { in.VM.Protected = true }, ManualReview},
		{"specialized", func(in *Input) { in.VM.Shape.ExtraSpecs = map[string]string{"resources:VGPU": "1"} }, ManualReview},
		{"configuration changed", func(in *Input) { in.AllocationChanged = true }, ManualReview},
		{"no allocation data", func(in *Input) { in.VM.Shape.VCPUs = 0 }, InsufficientData},
		{"unconfirmed configuration", func(in *Input) { in.AllocationKnown = false }, InsufficientData},
		{"poor coverage", func(in *Input) { in.RAM.CoveragePercent = 89 }, InsufficientData},
		{"high CPU peak", func(in *Input) { peak := 86.0; in.CPU.Max = &peak }, UpsideReview},
		{"no compatible flavor", func(*Input) {}, Keep},
	} {
		t.Run(test.name, func(t *testing.T) {
			input := rightsizingInput()
			test.modify(&input)
			advice := DefaultPolicy().Recommend(input, nil)
			if advice.Status != test.status || advice.Recommended != nil || advice.Reason == "" {
				t.Fatalf("unexpected advice: %+v", advice)
			}
		})
	}
}

func TestRecommendWithExtraSpecs(t *testing.T) {
	input := rightsizingInput()
	input.VM.Shape.ExtraSpecs = map[string]string{
		"hw:cpu_policy": "shared", "aggregate_instance_extra_specs:pool": "general",
	}
	flavors := []instance.Flavor{
		{ID: "different-pool", VCPUs: 5, RAMMiB: 7168, DiskGiB: 40, SpecsKnown: true, ExtraSpecs: map[string]string{
			"aggregate_instance_extra_specs:pool": "other",
		}},
		{ID: "same-pool", VCPUs: 5, RAMMiB: 8192, DiskGiB: 40, SpecsKnown: true, ExtraSpecs: map[string]string{
			"aggregate_instance_extra_specs:pool": "general",
		}},
	}
	advice := DefaultPolicy().Recommend(input, flavors)
	if advice.Status != Downsize || advice.Recommended == nil || advice.Recommended.ID != "same-pool" {
		t.Fatalf("unexpected advice: %+v", advice)
	}
	advice = DefaultPolicy().Recommend(input, flavors[:1])
	if advice.Status != Keep || advice.Recommended != nil {
		t.Fatalf("recommended a flavor from a different pool: %+v", advice)
	}
	input.VM.Shape.ExtraSpecs["pci_passthrough:alias"] = "gpu:1"
	advice = DefaultPolicy().Recommend(input, flavors)
	if advice.Status != ManualReview || advice.Reason != "Специализированный flavor (pci_passthrough:alias)" {
		t.Fatalf("unexpected GPU advice: %+v", advice)
	}
}

func rightsizingInput() Input {
	p95, cpuPeak, ramPeak, available, swap := 20.0, 51.0, 32.0, 40.0, 0.0
	return Input{
		VM:      instance.InventoryVM{Shape: instance.Flavor{ID: "current", VCPUs: 8, RAMMiB: 16384, DiskGiB: 40, SpecsKnown: true}},
		Present: true, AllocationKnown: true,
		CPU:       monitoring.Summary{P95: &p95, Max: &cpuPeak, Samples: 100, CoveragePercent: 100},
		RAM:       monitoring.Summary{P95: &p95, Max: &ramPeak, Samples: 100, CoveragePercent: 100},
		Available: monitoring.Summary{Min: &available, Samples: 100, CoveragePercent: 100},
		Swap:      monitoring.Summary{Max: &swap, Samples: 100, CoveragePercent: 100},
	}
}
