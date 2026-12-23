package vkcloud

import (
	"context"
	"fmt"
	"net/http"
	"net/url"
	"strings"

	"cloud-manager/internal/billing"
)

type inventoryPage struct {
	Servers []struct {
		ID   string `json:"id"`
		Name string `json:"name"`
	} `json:"servers"`
	Links []struct {
		Rel  string `json:"rel"`
		Href string `json:"href"`
	} `json:"servers_links"`
}

func (c *Client) ListVMs(ctx context.Context) ([]billing.VM, error) {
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
	var vms []billing.VM
	for address != nil {
		pageURL := address.String()
		if visited[pageURL] {
			return nil, fmt.Errorf("Nova inventory pagination loop")
		}
		visited[pageURL] = true
		var page inventoryPage
		if _, err := c.readInventory(ctx, s.token, pageURL, &page, false); err != nil {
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
				vms = append(vms, billing.VM{ID: server.ID, Name: server.Name})
				seen[server.ID] = true
			}
		}
		var next *url.URL
		for _, link := range page.Links {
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
		address = next
	}
	return vms, nil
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
