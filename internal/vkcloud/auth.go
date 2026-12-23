package vkcloud

import (
	"context"
	"fmt"
	"net/http"
	"strings"
	"time"
)

type session struct {
	token      string
	expires    time.Time
	computeURL string
	volumeURL  string
	networkURL string
}

type catalogEndpoint struct {
	Interface string `json:"interface"`
	Region    string `json:"region"`
	RegionID  string `json:"region_id"`
	URL       string `json:"url"`
}

type catalogService struct {
	Type      string            `json:"type"`
	Endpoints []catalogEndpoint `json:"endpoints"`
}

type tokenResponse struct {
	Token struct {
		Expires time.Time        `json:"expires_at"`
		Catalog []catalogService `json:"catalog"`
	} `json:"token"`
}

func (c *Client) authenticated(ctx context.Context) (session, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.auth.token != "" && time.Until(c.auth.expires) > time.Minute {
		return c.auth, nil
	}
	s, err := c.authenticate(ctx)
	if err != nil {
		return session{}, err
	}
	c.auth = s
	return s, nil
}

func (c *Client) invalidate(token string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.auth.token == token {
		c.auth = session{}
	}
}

func (c *Client) authenticate(ctx context.Context) (session, error) {
	domain := map[string]string{"name": c.cred.UserDomainName}
	if c.cred.UserDomainID != "" {
		domain = map[string]string{"id": c.cred.UserDomainID}
	}
	body := map[string]any{"auth": map[string]any{
		"identity": map[string]any{
			"methods": []string{"password"},
			"password": map[string]any{"user": map[string]any{
				"name": c.cred.Username, "password": c.cred.Password, "domain": domain,
			}},
		},
		"scope": map[string]any{"project": map[string]string{"id": c.cred.ProjectID}},
	}}
	response, err := c.request(ctx, "", http.MethodPost, strings.TrimRight(c.cred.AuthURL, "/")+"/auth/tokens", body)
	if err != nil {
		return session{}, fmt.Errorf("Keystone authentication: %w", err)
	}
	defer response.Body.Close()
	if err := c.checkResponse(response, http.StatusCreated, ""); err != nil {
		return session{}, fmt.Errorf("Keystone authentication: %w", err)
	}
	var data tokenResponse
	if err := decode(response, &data); err != nil {
		return session{}, fmt.Errorf("decode Keystone token: %w", err)
	}
	token := response.Header.Get("X-Subject-Token")
	if token == "" || !data.Token.Expires.After(time.Now()) {
		return session{}, fmt.Errorf("Keystone returned missing or expired token")
	}
	computeURL := c.cred.ComputeURL
	if computeURL == "" {
		computeURL = findEndpoint(data.Token.Catalog, c.cred.Region, "compute")
	}
	volumeURL := findEndpoint(data.Token.Catalog, c.cred.Region, "volumev3")
	if volumeURL == "" {
		volumeURL = findEndpoint(data.Token.Catalog, c.cred.Region, "block-storage")
	}
	return session{
		token: token, expires: data.Token.Expires,
		computeURL: projectEndpoint(computeURL, c.cred.ProjectID),
		volumeURL:  projectEndpoint(volumeURL, c.cred.ProjectID),
		networkURL: findEndpoint(data.Token.Catalog, c.cred.Region, "network"),
	}, nil
}

func projectEndpoint(address, projectID string) string {
	address = strings.ReplaceAll(address, "%(tenant_id)s", projectID)
	return strings.ReplaceAll(address, "%(project_id)s", projectID)
}

func findEndpoint(services []catalogService, region, serviceType string) string {
	var matches []string
	for _, service := range services {
		if service.Type != serviceType {
			continue
		}
		for _, ep := range service.Endpoints {
			if ep.Interface == "public" && (region == "" || ep.Region == region || ep.RegionID == region) {
				matches = append(matches, ep.URL)
			}
		}
	}
	if len(matches) == 1 {
		return matches[0]
	}
	return ""
}
