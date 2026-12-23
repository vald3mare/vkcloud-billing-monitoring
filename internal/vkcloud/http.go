package vkcloud

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
)

const maxResponseSize = 32 << 20

func endpoint(raw string) (*url.URL, error) {
	u, err := url.Parse(raw)
	if err != nil || u.Scheme != "https" || u.Host == "" || u.User != nil || u.RawQuery != "" || u.Fragment != "" {
		return nil, fmt.Errorf("endpoint must be an absolute HTTPS URL without user info, query or fragment")
	}
	return u, nil
}

func (c *Client) request(ctx context.Context, token, method, address string, body any) (*http.Response, error) {
	return c.requestWithHeader(ctx, "X-Auth-Token", token, method, address, body)
}

func (c *Client) requestWithHeader(ctx context.Context, header, token, method, address string, body any, extra ...[2]string) (*http.Response, error) {
	var input io.Reader
	if body != nil {
		data, err := json.Marshal(body)
		if err != nil {
			return nil, err
		}
		input = bytes.NewReader(data)
	}
	req, err := http.NewRequestWithContext(ctx, method, address, input)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Accept", "application/json")
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if token != "" {
		req.Header.Set(header, token)
	}
	for _, field := range extra {
		req.Header.Set(field[0], field[1])
	}
	return c.http.Do(req)
}

func (c *Client) checkResponse(response *http.Response, expected int, token string) error {
	if response.StatusCode == expected {
		return nil
	}
	if response.StatusCode == http.StatusUnauthorized && token != "" {
		c.invalidate(token)
	}
	return fmt.Errorf("cloud API: HTTP %d (expected %d, request ID %q)", response.StatusCode, expected, response.Header.Get("X-Openstack-Request-Id"))
}

func decode(response *http.Response, result any) error {
	content, err := io.ReadAll(io.LimitReader(response.Body, maxResponseSize+1))
	if err != nil {
		return err
	}
	if len(content) > maxResponseSize {
		return fmt.Errorf("API response exceeds %d bytes", maxResponseSize)
	}
	return json.Unmarshal(content, result)
}
