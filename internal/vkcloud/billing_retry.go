package vkcloud

import (
	"context"
	"net/http"
	"time"
)

const (
	billingMaxAttempts = 3
	billingBackoff     = 250 * time.Millisecond
)

func (c *Client) getBillingReport(ctx context.Context, header, token, address string) (*http.Response, error) {
	delay := billingBackoff
	for attempt := 1; ; attempt++ {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		response, err := c.requestWithHeader(ctx, header, token, http.MethodGet, address, nil)
		if err != nil {
			return nil, err
		}
		if attempt == billingMaxAttempts || !retryBillingStatus(response.StatusCode) {
			return response, nil
		}
		response.Body.Close()

		timer := time.NewTimer(delay)
		select {
		case <-ctx.Done():
			timer.Stop()
			return nil, ctx.Err()
		case <-timer.C:
		}
		delay *= 2
	}
}

func retryBillingStatus(status int) bool {
	switch status {
	case http.StatusTooManyRequests, http.StatusBadGateway, http.StatusServiceUnavailable, http.StatusGatewayTimeout:
		return true
	default:
		return false
	}
}
