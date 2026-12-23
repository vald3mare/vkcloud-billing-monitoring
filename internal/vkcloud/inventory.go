package vkcloud

import (
	"cmp"
	"context"
	"fmt"
	"net/http"
	"net/url"
	"slices"
	"strings"

	"cloud-manager/internal/instance"
)

type inventoryPage struct {
	Servers []inventoryServer `json:"servers"`
	Links   []inventoryLink   `json:"servers_links"`
}

type inventoryLink struct {
	Rel  string `json:"rel"`
	Href string `json:"href"`
}

type inventoryServer struct {
	ID     string `json:"id"`
	Name   string `json:"name"`
	Status string `json:"status"`
	Zone   string `json:"OS-EXT-AZ:availability_zone"`
	Flavor struct {
		novaFlavor
		OriginalName string `json:"original_name"`
	} `json:"flavor"`
	Metadata  map[string]string `json:"metadata"`
	Addresses map[string][]struct {
		Address string `json:"addr"`
	} `json:"addresses"`
}

func (c *Client) ListVMs(ctx context.Context) ([]instance.InventoryVM, error) {
	return c.listVMs(ctx, "")
}

func (c *Client) listVMs(ctx context.Context, version string) ([]instance.InventoryVM, error) {
	s, err := c.authenticated(ctx)
	if err != nil {
		return nil, err
	}
	base, err := endpoint(s.computeURL)
	if err != nil {
		return nil, fmt.Errorf("Nova inventory endpoint: %w", err)
	}
	address, err := url.Parse(strings.TrimRight(base.String(), "/") + "/servers/detail?limit=100")
	if err != nil {
		return nil, err
	}
	path := address.EscapedPath()
	visited := make(map[string]bool)
	seen := make(map[string]bool)
	vms := make([]instance.InventoryVM, 0)
	for address != nil {
		pageURL := address.String()
		if visited[pageURL] {
			return nil, fmt.Errorf("Nova inventory pagination loop")
		}
		visited[pageURL] = true
		var page inventoryPage
		if err := c.readCompute(ctx, s.token, pageURL, version, &page); err != nil {
			return nil, err
		}
		if page.Servers == nil {
			return nil, fmt.Errorf("Nova inventory response missing servers")
		}
		for _, server := range page.Servers {
			if server.ID == "" {
				return nil, fmt.Errorf("Nova inventory response missing server ID")
			}
			if !seen[server.ID] {
				vms = append(vms, server.vm())
				seen[server.ID] = true
			}
		}
		address, err = nextInventoryPage(address, base, path, page.Links)
		if err != nil {
			return nil, err
		}
	}
	return vms, nil
}

func (s inventoryServer) vm() instance.InventoryVM {
	var addresses []string
	for _, network := range s.Addresses {
		for _, address := range network {
			if address.Address != "" {
				addresses = append(addresses, address.Address)
			}
		}
	}
	slices.Sort(addresses)
	flavor := s.Flavor.novaFlavor
	flavor.Name = cmp.Or(s.Flavor.OriginalName, flavor.Name)
	shape := flavor.model()
	protected := strings.EqualFold(s.Metadata["critical"], "true") ||
		strings.EqualFold(s.Metadata["rightsizing"], "protected") ||
		strings.EqualFold(s.Metadata["role"], "management")
	return instance.InventoryVM{
		ID: s.ID, Name: s.Name, Status: s.Status, Zone: s.Zone,
		Flavor: cmp.Or(shape.Name, shape.ID), Addresses: slices.Compact(addresses), Shape: shape, Protected: protected,
	}
}

func nextInventoryPage(address, base *url.URL, path string, links []inventoryLink) (*url.URL, error) {
	var next *url.URL
	for _, link := range links {
		if link.Rel != "next" {
			continue
		}
		href, err := address.Parse(link.Href)
		if err != nil || href.Scheme != base.Scheme || href.Host != base.Host || href.User != nil ||
			href.Fragment != "" || href.EscapedPath() != path || next != nil {
			return nil, fmt.Errorf("invalid Nova inventory pagination link")
		}
		next = href
	}
	return next, nil
}

func (c *Client) readInventory(ctx context.Context, token, address string, result any, optional bool) (bool, error) {
	response, err := c.request(ctx, token, http.MethodGet, address, nil)
	if err != nil {
		return false, err
	}
	defer response.Body.Close()
	if optional && (response.StatusCode == http.StatusForbidden || response.StatusCode == http.StatusNotFound) {
		return false, nil
	}
	if err := c.checkResponse(response, http.StatusOK, token); err != nil {
		return false, err
	}
	return true, decode(response, result)
}
