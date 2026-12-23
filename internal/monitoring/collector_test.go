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
	return []Series{
		{
			Labels: map[string]string{"vm_uuid": "vm", "cpu": "0"},
			Values: []Sample{{Timestamp: 123, Value: "5"}, {Timestamp: 183, Value: "NaN"}},
		},
		{
			Labels: map[string]string{"vm_uuid": "vm", "cpu": "1"},
			Values: []Sample{{Timestamp: 123, Value: "Inf"}},
		},
	}, nil
}

type sink struct{ report *Report }

func (s *sink) Write(_ context.Context, r Report) (string, error) {
	s.report = &r
	return "metrics.json", nil
}
func TestCollector(t *testing.T) {
	s := &source{}
	w := &sink{}
	lookback := time.Hour + 30*time.Second
	c := NewCollector(s, w, []Query{{Name: "cpu", Expression: "cpu_usage_user"}}, lookback, time.Minute, slog.New(slog.NewTextHandler(io.Discard, nil)))
	if err := c.Run(context.Background()); err != nil {
		t.Fatal(err)
	}
	if w.report == nil || len(w.report.Results) != 1 || s.received.End.Sub(s.received.Start) != lookback {
		t.Fatal("invalid report")
	}
	series := w.report.Results[0].Series
	if len(series) != 2 || len(series[0].Values) != 2 || series[0].Values[1] != (Sample{Timestamp: 183, Value: "NaN"}) {
		t.Fatalf("original series changed: %+v", series)
	}
	first := series[0].Summary
	if first.Samples != 1 || first.Avg == nil || *first.Avg != 5 || first.CoveragePercent != float64(1)/61*100 {
		t.Fatalf("unexpected summary: %+v", first)
	}
	if series[1].Summary != (Summary{}) || series[1].Values[0].Value != "Inf" {
		t.Fatalf("unexpected empty summary: %+v", series[1])
	}
	s.fail = true
	w.report = nil
	if err := c.Run(context.Background()); err == nil || w.report != nil {
		t.Fatal("failed query must not publish incomplete report")
	}
}
