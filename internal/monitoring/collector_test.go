package monitoring

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"testing"
	"time"
)

type source struct {
	fail     bool
	received RangeQuery
}

func (s *source) QueryRange(_ context.Context, q RangeQuery) ([]Series, error) {
	s.received = q
	if s.fail {
		return nil, errors.New("API unavailable")
	}
	return []Series{{Labels: map[string]string{"vm_uuid": "vm"}, Values: []Sample{{Timestamp: 123, Value: "5"}}}}, nil
}

type sink struct{ report *Report }

func (s *sink) Write(_ context.Context, r Report) (string, error) {
	s.report = &r
	return "metrics.json", nil
}
func TestCollector(t *testing.T) {
	s := &source{}
	w := &sink{}
	c := NewCollector(s, w, []Query{{Name: "cpu", Expression: "cpu_usage_user"}}, time.Hour, time.Minute, slog.New(slog.NewTextHandler(io.Discard, nil)))
	if err := c.Run(context.Background()); err != nil {
		t.Fatal(err)
	}
	if w.report == nil || len(w.report.Results) != 1 || s.received.End.Sub(s.received.Start) != time.Hour {
		t.Fatal("invalid report")
	}
	s.fail = true
	w.report = nil
	if err := c.Run(context.Background()); err == nil || w.report != nil {
		t.Fatal("failed query must not publish incomplete report")
	}
}
