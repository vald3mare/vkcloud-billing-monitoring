package history

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
	"time"

	"cloud-manager/internal/instance"
	"cloud-manager/internal/monitoring"
)

func TestAllocationUsesInventoryObservationTime(t *testing.T) {
	dir := t.TempDir()
	start := time.Date(2026, 12, 14, 0, 0, 0, 0, time.UTC)
	end := start.AddDate(0, 0, 7)
	for _, observation := range []struct {
		at         time.Time
		cpus       int
		afterStart bool
	}{
		{start.Add(-time.Hour), 8, false},
		{start.Add(time.Hour), 8, true},
		{end.Add(-time.Hour), 4, true},
		{end.Add(time.Hour), 4, true},
	} {
		inventory := []instance.InventoryVM{{ID: "existing", Shape: instance.Flavor{VCPUs: observation.cpus, RAMMiB: 16384}}}
		if observation.afterStart {
			inventory = append(inventory, instance.InventoryVM{ID: "new", Shape: instance.Flavor{VCPUs: 4, RAMMiB: 8192}})
		}
		snapshot := monitoring.Report{
			Start: observation.at.Add(-24 * time.Hour), End: observation.at, InventoryAt: &observation.at,
			Inventory: inventory, Step: "1h",
		}
		data, err := json.Marshal(snapshot)
		if err != nil {
			t.Fatal(err)
		}
		name := "metrics-" + observation.at.Format("20060102T150405Z") + ".json"
		if err := os.WriteFile(filepath.Join(dir, name), data, 0600); err != nil {
			t.Fatal(err)
		}
	}
	summaries, issues, err := ReadWorkload(context.Background(), dir, "", start, end)
	if err != nil || len(issues) != 0 || len(summaries) != 2 {
		t.Fatalf("read workload: %v, %v, %v", summaries, issues, err)
	}
	existing, created := summaries["existing"].Workload.Allocation, summaries["new"].Workload.Allocation
	if !existing.Changed || !existing.From.Before(start) || !existing.Through.After(end) || !created.From.After(start) {
		t.Fatalf("allocation history: existing %+v, new %+v", existing, created)
	}
}

func TestAllocationDiscardsLegacySpecializedFlagAndDetectsNewSpecChanges(t *testing.T) {
	start := time.Date(2026, 12, 14, 0, 0, 0, 0, time.UTC)
	end := start.AddDate(0, 0, 7)
	vm := instance.InventoryVM{ID: "existing", Shape: instance.Flavor{
		ID: "general", VCPUs: 4, RAMMiB: 8192, SpecsKnown: true, Specialized: true,
	}}
	allocations := make(map[string]Allocation)
	trackInventory(allocations, monitoring.Report{InventoryAt: &start, Inventory: []instance.InventoryVM{vm}}, end)
	if allocations[vm.ID].Protected {
		t.Fatal("legacy specialized flag marked the VM as protected")
	}
	observed := start.Add(time.Hour)
	vm.Shape.ExtraSpecs = map[string]string{}
	trackInventory(allocations, monitoring.Report{InventoryAt: &observed, Inventory: []instance.InventoryVM{vm}}, end)
	if allocation := allocations[vm.ID]; allocation.Changed || allocation.Shape.ExtraSpecs == nil {
		t.Fatalf("new flavor details were not recorded: %+v", allocation)
	}
	observed = observed.Add(time.Hour)
	vm.Shape.ExtraSpecs = map[string]string{"resources:VGPU": "1"}
	trackInventory(allocations, monitoring.Report{InventoryAt: &observed, Inventory: []instance.InventoryVM{vm}}, end)
	if !allocations[vm.ID].Changed {
		t.Fatal("change to extra specs was missed")
	}
}
