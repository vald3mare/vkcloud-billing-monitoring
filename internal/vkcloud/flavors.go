package vkcloud

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"strings"

	"cloud-manager/internal/instance"
)

type novaFlavor struct {
	ID              string            `json:"id"`
	Name            string            `json:"name"`
	VCPUs           int               `json:"vcpus"`
	RAMMiB          int               `json:"ram"`
	DiskGiB         int               `json:"disk"`
	Ephemeral       int               `json:"OS-FLV-EXT-DATA:ephemeral"`
	InlineEphemeral int               `json:"ephemeral"`
	Swap            json.RawMessage   `json:"swap"`
	ExtraSpecs      map[string]string `json:"extra_specs"`
	Disabled        bool              `json:"OS-FLV-DISABLED:disabled"`
}

type flavorPage struct {
	Flavors []novaFlavor    `json:"flavors"`
	Links   []inventoryLink `json:"flavors_links"`
}

var errNovaVersion = errors.New("Nova microversion unavailable")

func (c *Client) ComputeInventory(ctx context.Context) ([]instance.InventoryVM, []instance.Flavor, error) {
	vms, err := c.listVMs(ctx, "2.47")
	if errors.Is(err, errNovaVersion) {
		vms, err = c.ListVMs(ctx)
	}
	if err != nil {
		return nil, nil, err
	}
	session, err := c.authenticated(ctx)
	if err != nil {
		return vms, nil, err
	}
	flavors, flavorErr := c.listFlavors(ctx, session)
	byID := make(map[string]instance.Flavor, len(flavors))
	byName := make(map[string][]instance.Flavor, len(flavors))
	for _, flavor := range flavors {
		byID[flavor.ID] = flavor
		byName[flavor.Name] = append(byName[flavor.Name], flavor)
	}
	for i := range vms {
		vm := &vms[i]
		known, found := byID[vm.Shape.ID]
		if !found && vm.Shape.ID != "" {
			known, found = c.flavorByID(ctx, session, vm.Shape.ID)
			if found {
				byID[vm.Shape.ID] = known
			}
		}
		if vm.Shape.ID == "" {
			matches := byName[vm.Shape.Name]
			if len(matches) == 1 && matches[0].VCPUs == vm.Shape.VCPUs && matches[0].RAMMiB == vm.Shape.RAMMiB &&
				matches[0].DiskGiB == vm.Shape.DiskGiB && matches[0].EphemeralGiB == vm.Shape.EphemeralGiB {
				known, found = matches[0], true
			}
		}
		if found {
			if vm.Shape.VCPUs > 0 && vm.Shape.RAMMiB > 0 {
				vm.Shape.ID = known.ID
				vm.Shape.SpecsKnown = vm.Shape.SpecsKnown || known.SpecsKnown
				vm.Shape.Specialized = vm.Shape.Specialized || known.Specialized
			} else {
				vm.Shape = known
			}
			vm.Flavor = vm.Shape.Name
		}
	}
	return vms, flavors, flavorErr
}

func (c *Client) listFlavors(ctx context.Context, s session) ([]instance.Flavor, error) {
	base, err := endpoint(s.computeURL)
	if err != nil {
		return nil, err
	}
	address, err := url.Parse(strings.TrimRight(base.String(), "/") + "/flavors/detail?limit=100")
	if err != nil {
		return nil, err
	}
	path, version := address.EscapedPath(), "2.61"
	visited := make(map[string]bool)
	var flavors []instance.Flavor
	for address != nil {
		pageURL := address.String()
		if visited[pageURL] {
			return nil, fmt.Errorf("Nova flavor pagination loop")
		}
		visited[pageURL] = true
		var page flavorPage
		err := c.readCompute(ctx, s.token, pageURL, version, &page)
		if errors.Is(err, errNovaVersion) {
			version = ""
			err = c.readCompute(ctx, s.token, pageURL, version, &page)
		}
		if err != nil {
			return nil, err
		}
		for _, flavor := range page.Flavors {
			if !flavor.Disabled {
				flavors = append(flavors, c.enrichFlavor(ctx, s, flavor))
			}
		}
		address, err = nextInventoryPage(address, base, path, page.Links)
		if err != nil {
			return nil, err
		}
	}
	return flavors, nil
}

func (c *Client) flavorByID(ctx context.Context, s session, id string) (instance.Flavor, bool) {
	if !validResourceSegment(id) {
		return instance.Flavor{}, false
	}
	var data struct {
		Flavor novaFlavor `json:"flavor"`
	}
	address := strings.TrimRight(s.computeURL, "/") + "/flavors/" + url.PathEscape(id)
	err := c.readCompute(ctx, s.token, address, "", &data)
	if err != nil || data.Flavor.ID != id {
		return instance.Flavor{}, false
	}
	return c.enrichFlavor(ctx, s, data.Flavor), true
}

func (c *Client) enrichFlavor(ctx context.Context, s session, value novaFlavor) instance.Flavor {
	if value.ExtraSpecs == nil && validResourceSegment(value.ID) {
		address := strings.TrimRight(s.computeURL, "/") + "/flavors/" + url.PathEscape(value.ID) + "/os-extra_specs"
		var data struct {
			ExtraSpecs map[string]string `json:"extra_specs"`
		}
		if err := c.readCompute(ctx, s.token, address, "", &data); err == nil {
			value.ExtraSpecs = data.ExtraSpecs
		}
	}
	return value.model()
}

func (f novaFlavor) model() instance.Flavor {
	name := strings.ToLower(f.Name)
	swap, _ := strconv.Atoi(strings.Trim(string(f.Swap), `"`))
	return instance.Flavor{
		ID: f.ID, Name: f.Name, VCPUs: f.VCPUs, RAMMiB: f.RAMMiB,
		DiskGiB: f.DiskGiB, EphemeralGiB: max(f.Ephemeral, f.InlineEphemeral), SwapMiB: swap,
		SpecsKnown:  f.ExtraSpecs != nil,
		Specialized: len(f.ExtraSpecs) != 0 || strings.Contains(name, "gpu") || strings.Contains(name, "baremetal"),
	}
}

func (c *Client) readCompute(ctx context.Context, token, address, version string, result any) error {
	var headers [][2]string
	if version != "" {
		headers = append(headers, [2]string{"OpenStack-API-Version", "compute " + version})
	}
	response, err := c.requestWithHeader(ctx, "X-Auth-Token", token, http.MethodGet, address, nil, headers...)
	if err != nil {
		return err
	}
	defer response.Body.Close()
	if version != "" && response.StatusCode == http.StatusNotAcceptable {
		return errNovaVersion
	}
	if err := c.checkResponse(response, http.StatusOK, token); err != nil {
		return err
	}
	return decode(response, result)
}
