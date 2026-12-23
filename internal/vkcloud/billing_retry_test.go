package vkcloud

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"

	"cloud-manager/internal/billing"
)

func TestBillingRetries(t *testing.T) {
	for _, tc := range []struct {
		name     string
		statuses []int
	}{
		{"rate limit and bad gateway", []int{http.StatusTooManyRequests, http.StatusBadGateway, http.StatusOK}},
		{"service unavailable and gateway timeout", []int{http.StatusServiceUnavailable, http.StatusGatewayTimeout, http.StatusOK}},
		{"attempt limit", []int{http.StatusTooManyRequests, http.StatusServiceUnavailable, http.StatusGatewayTimeout}},
		{"forbidden", []int{http.StatusForbidden}},
		{"internal server error", []int{http.StatusInternalServerError}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			var attempts []time.Time
			closed := 0
			client := newBillingRetryTestClient(func(req *http.Request) (*http.Response, error) {
				attempt := len(attempts)
				if attempt >= len(tc.statuses) || closed != attempt {
					t.Fatalf("unexpected attempt %d with %d closed responses", attempt+1, closed)
				}
				if req.Method != http.MethodGet || req.Header.Get("Authorization") != "Bearer test-token" {
					t.Fatalf("unexpected request: %s with Authorization %q", req.Method, req.Header.Get("Authorization"))
				}
				attempts = append(attempts, time.Now())
				return &http.Response{
					StatusCode: tc.statuses[attempt],
					Body:       &billingTestBody{Reader: strings.NewReader(`{"items":[]}`), onClose: func() { closed++ }},
				}, nil
			})
			charges, err := client.Charges(context.Background(), "mcs123", billing.Period{})
			lastStatus := tc.statuses[len(tc.statuses)-1]
			if lastStatus == http.StatusOK {
				if err != nil || charges == nil || len(charges) != 0 {
					t.Fatalf("unexpected result after retries: %+v, %v", charges, err)
				}
			} else if err == nil || !strings.Contains(err.Error(), fmt.Sprintf("HTTP %d", lastStatus)) {
				t.Fatalf("expected HTTP %d error, got %v", lastStatus, err)
			}
			if len(attempts) != len(tc.statuses) || closed != len(attempts) {
				t.Fatalf("got %d attempts and %d closed responses, want %d", len(attempts), closed, len(tc.statuses))
			}
			for i := 1; i < len(attempts); i++ {
				want := billingBackoff << (i - 1)
				if elapsed := attempts[i].Sub(attempts[i-1]); elapsed < want {
					t.Errorf("wait before attempt %d was %v, want at least %v", i+1, elapsed, want)
				}
			}
		})
	}
}

func TestBillingRetryCancellation(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	attempts := 0
	client := newBillingRetryTestClient(func(*http.Request) (*http.Response, error) {
		attempts++
		return &http.Response{
			StatusCode: http.StatusTooManyRequests,
			Body:       &billingTestBody{Reader: strings.NewReader(""), onClose: cancel},
		}, nil
	})
	if _, err := client.Charges(ctx, "mcs123", billing.Period{}); !errors.Is(err, context.Canceled) {
		t.Fatalf("expected cancellation, got %v", err)
	}
	if attempts != 1 {
		t.Fatalf("got %d attempts, want 1", attempts)
	}
}

type billingTestTransport func(*http.Request) (*http.Response, error)

func (transport billingTestTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	return transport(req)
}

type billingTestBody struct {
	io.Reader
	onClose func()
}

func (body *billingTestBody) Close() error {
	body.onClose()
	return nil
}

func newBillingRetryTestClient(transport billingTestTransport) *Client {
	return &Client{
		http:       &http.Client{Transport: transport},
		cred:       Credentials{BillingBearerToken: "test-token"},
		billingURL: "https://billing.example",
	}
}
