package vkcloud

import (
	"context"
	"fmt"
	"net/http"
	"testing"
)

func TestComputeInventoryUsesInlineFlavorAndPaginatedCatalog(t *testing.T) {
	client := mockBillingClient(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		version := r.Header.Get("OpenStack-API-Version")
		switch r.URL.Path {
		case "/nova/servers/detail":
			if version != "compute 2.47" {
				t.Errorf("server microversion = %q", version)
			}
			fmt.Fprint(w, `{"servers":[{"id":"vm","name":"worker","status":"ACTIVE","OS-EXT-AZ:availability_zone":"zone-a","metadata":{"critical":"true"},"flavor":{"original_name":"a","vcpus":8,"ram":16384,"disk":40,"ephemeral":4,"swap":0,"extra_specs":{"hw:cpu_policy":"shared"}}}]}`)
		case "/nova/flavors/detail":
			if version != "compute 2.61" {
				t.Errorf("catalog microversion = %q", version)
			}
			if r.URL.Query().Get("marker") == "a-id" {
				fmt.Fprint(w, `{"flavors":[{"id":"b-id","name":"b","vcpus":4,"ram":8192,"disk":40,"OS-FLV-EXT-DATA:ephemeral":4,"extra_specs":{}},{"id":"disabled","OS-FLV-DISABLED:disabled":true}]}`)
				return
			}
			fmt.Fprint(w, `{"flavors":[{"id":"a-id","name":"a","vcpus":8,"ram":16384,"disk":40,"OS-FLV-EXT-DATA:ephemeral":4,"extra_specs":{"hw:cpu_policy":"dedicated"}}],"flavors_links":[{"rel":"next","href":"?marker=a-id"}]}`)
		default:
			t.Errorf("unexpected request %s", r.URL)
			http.NotFound(w, r)
		}
	}))
	vms, flavors, err := client.ComputeInventory(context.Background())
	if err != nil || len(vms) != 1 || len(flavors) != 2 {
		t.Fatalf("inventory = %+v, %+v, %v", vms, flavors, err)
	}
	vm := vms[0]
	if vm.Shape.ID != "a-id" || vm.Shape.VCPUs != 8 || vm.Shape.EphemeralGiB != 4 ||
		vm.Zone != "zone-a" || !vm.Protected || !vm.Shape.SpecsKnown || vm.Shape.Specialized ||
		vm.Shape.ExtraSpecs["hw:cpu_policy"] != "shared" || !flavors[0].Specialized || flavors[1].VCPUs != 4 {
		t.Fatalf("incorrect inline flavor or catalog: %+v, %+v", vm, flavors)
	}
}

func TestComputeInventoryFallsBackToFlavorID(t *testing.T) {
	client := mockBillingClient(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("OpenStack-API-Version") != "" {
			w.WriteHeader(http.StatusNotAcceptable)
			return
		}
		switch r.URL.Path {
		case "/nova/servers/detail":
			fmt.Fprint(w, `{"servers":[{"id":"vm","flavor":{"id":"legacy"}}]}`)
		case "/nova/flavors/detail":
			fmt.Fprint(w, `{"flavors":[]}`)
		case "/nova/flavors/legacy":
			fmt.Fprint(w, `{"flavor":{"id":"legacy","name":"custom","vcpus":6,"ram":12288,"disk":40,"swap":"1024"}}`)
		case "/nova/flavors/legacy/os-extra_specs":
			fmt.Fprint(w, `{"extra_specs":{"pci_passthrough:alias":"gpu:1"}}`)
		default:
			t.Errorf("unexpected request %s", r.URL)
			http.NotFound(w, r)
		}
	}))
	vms, _, err := client.ComputeInventory(context.Background())
	if err != nil || len(vms) != 1 || vms[0].Flavor != "custom" || vms[0].Shape.VCPUs != 6 ||
		vms[0].Shape.RAMMiB != 12288 || vms[0].Shape.SwapMiB != 1024 || !vms[0].Shape.Specialized {
		t.Fatalf("legacy inventory = %+v, %v", vms, err)
	}
}
