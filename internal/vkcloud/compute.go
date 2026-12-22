package vkcloud

import (
	"context"
	"fmt"
	"net/http"
	"net/url"
	"strings"

	"cloud-manager/internal/instance"
)

type serverResponse struct {
	Server struct {
		ID        string  `json:"id"`
		Name      string  `json:"name"`
		Status    string  `json:"status"`
		TaskState *string `json:"OS-EXT-STS:task_state"`
	} `json:"server"`
}

func (c *Client) Get(ctx context.Context, id string) (instance.Server, error) {
	s, err := c.authenticated(ctx)
	if err != nil {
		return instance.Server{}, err
	}
	address, err := computeAddress(s, id)
	if err != nil {
		return instance.Server{}, err
	}
	response, err := c.request(ctx, s.token, http.MethodGet, address, nil)
	if err != nil {
		return instance.Server{}, err
	}
	defer response.Body.Close()
	if err := c.checkResponse(response, http.StatusOK, s.token); err != nil {
		return instance.Server{}, err
	}
	var data serverResponse
	if err := decode(response, &data); err != nil {
		return instance.Server{}, err
	}
	srv := data.Server
	result := instance.Server{ID: srv.ID, Name: srv.Name, Status: instance.Status(srv.Status)}
	if srv.TaskState != nil {
		result.TaskState = *srv.TaskState
	}
	return result, nil
}

func (c *Client) Start(ctx context.Context, id string) error {
	return c.action(ctx, id, "os-start")
}

func (c *Client) Stop(ctx context.Context, id string) error {
	return c.action(ctx, id, "os-stop")
}

func (c *Client) action(ctx context.Context, id, operation string) error {
	s, err := c.authenticated(ctx)
	if err != nil {
		return err
	}
	address, err := computeAddress(s, id)
	if err != nil {
		return err
	}
	response, err := c.request(ctx, s.token, http.MethodPost, address+"/action", map[string]any{operation: nil})
	if err != nil {
		return err
	}
	defer response.Body.Close()
	return c.checkResponse(response, http.StatusAccepted, s.token)
}

func computeAddress(s session, id string) (string, error) {
	if s.computeURL == "" {
		return "", fmt.Errorf("no unique Nova public endpoint: verify OS_REGION_NAME or set OS_COMPUTE_ENDPOINT")
	}
	if _, err := endpoint(s.computeURL); err != nil {
		return "", fmt.Errorf("invalid Nova endpoint: %w", err)
	}
	return strings.TrimRight(s.computeURL, "/") + "/servers/" + url.PathEscape(id), nil
}
