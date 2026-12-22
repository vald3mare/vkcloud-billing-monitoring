package vkcloud

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"time"

	"cloud-manager/internal/monitoring"
)

type rangeResponse struct {
	Status string `json:"status"`
	Data   struct {
		Result []struct {
			Metric map[string]string   `json:"metric"`
			Values [][]json.RawMessage `json:"values"`
		} `json:"result"`
	} `json:"data"`
}

func (c *Client) QueryRange(ctx context.Context, query monitoring.RangeQuery) ([]monitoring.Series, error) {
	if c.cred.MonitoringURL == "" {
		return nil, fmt.Errorf("monitoring URL not configured")
	}
	s, err := c.authenticated(ctx)
	if err != nil {
		return nil, err
	}
	address := strings.TrimRight(c.cred.MonitoringURL, "/") + "/" + url.PathEscape(c.cred.ProjectID) + "/query_range"
	params := url.Values{
		"namespace": {query.Namespace},
		"query":     {query.Expression},
		"start":     {query.Start.UTC().Format(time.RFC3339Nano)},
		"end":       {query.End.UTC().Format(time.RFC3339Nano)},
		"step":      {query.Step.String()},
	}
	response, err := c.request(ctx, s.token, http.MethodGet, address+"?"+params.Encode(), nil)
	if err != nil {
		return nil, err
	}
	defer response.Body.Close()
	if err := c.checkResponse(response, http.StatusOK, s.token); err != nil {
		return nil, err
	}
	var data rangeResponse
	if err := decode(response, &data); err != nil {
		return nil, err
	}
	if data.Status != "success" {
		return nil, fmt.Errorf("monitoring query returned non-success status")
	}
	if data.Data.Result == nil {
		return nil, fmt.Errorf("monitoring response missing data.result")
	}
	result := make([]monitoring.Series, 0, len(data.Data.Result))
	for _, item := range data.Data.Result {
		series := monitoring.Series{Labels: item.Metric, Values: make([]monitoring.Sample, 0, len(item.Values))}
		for _, point := range item.Values {
			if len(point) != 2 {
				return nil, fmt.Errorf("invalid metric sample")
			}
			var sample monitoring.Sample
			if err := json.Unmarshal(point[0], &sample.Timestamp); err != nil {
				return nil, fmt.Errorf("decode timestamp: %w", err)
			}
			if err := json.Unmarshal(point[1], &sample.Value); err != nil {
				return nil, fmt.Errorf("decode value: %w", err)
			}
			series.Values = append(series.Values, sample)
		}
		result = append(result, series)
	}
	return result, nil
}
