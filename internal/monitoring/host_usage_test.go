package monitoring

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"slices"
	"strings"
	"testing"
	"time"
)

type rangeSourceFunc func(context.Context, RangeQuery) ([]Series, error)

func (f rangeSourceFunc) QueryRange(ctx context.Context, query RangeQuery) ([]Series, error) {
	return f(ctx, query)
}

func TestCollectorHostUsage(t *testing.T) {
	const known = "aaaaaaaa-aaaa-aaaa-aaaa-aaaaaaaaaaaa"
	const unknown = "bbbbbbbb-bbbb-bbbb-bbbb-bbbbbbbbbbbb"
	for _, tc := range []struct {
		name        string
		configured  string
		memoryFails bool
	}{
		{name: "both default metrics", configured: "cpu-user"},
		{name: "memory unavailable", configured: "cpu-user", memoryFails: true},
		{name: "explicit CPU query", configured: CPUUsagePercent},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var names []string
			point := func(id, value string) Series {
				return Series{Labels: map[string]string{"vm_uuid": id}, Values: []Sample{{Timestamp: 123, Value: value}}}
			}
			source := rangeSourceFunc(func(_ context.Context, query RangeQuery) ([]Series, error) {
				names = append(names, query.Name)
				if len(names) == 1 {
					return []Series{point(known, "20")}, nil
				}
				matcher := `vm_uuid=~"` + known + `"`
				if query.Namespace != "mcs/vm" || !strings.Contains(query.Expression, matcher) || query.Step != time.Minute {
					t.Errorf("unexpected host usage query: %+v", query)
				}
				switch query.Name {
				case CPUUsagePercent:
					if !strings.Contains(query.Expression, "cpu_usage_idle") ||
						!strings.Contains(query.Expression, "cpu_usage_system") {
						t.Errorf("unexpected CPU expression: %s", query.Expression)
					}
					return []Series{point(known, "40"), point(unknown, "100")}, nil
				case RAMUsagePercent:
					if !strings.Contains(query.Expression, "mem_used_percent") {
						t.Errorf("unexpected RAM expression: %s", query.Expression)
					}
					if tc.memoryFails {
						return nil, errors.New("RAM unavailable")
					}
					return []Series{point(known, "65")}, nil
				default:
					t.Fatalf("unexpected query %s", query.Name)
					return nil, nil
				}
			})
			writer := &sink{}
			c := NewCollector(source, writer, []Query{{Name: tc.configured}}, time.Hour, time.Minute,
				slog.New(slog.NewTextHandler(io.Discard, nil)))
			if err := c.Run(context.Background()); err != nil {
				t.Fatal(err)
			}
			want := []string{tc.configured, RAMUsagePercent}
			if tc.configured != CPUUsagePercent {
				want = []string{tc.configured, CPUUsagePercent, RAMUsagePercent}
			}
			if !slices.Equal(names, want) || len(writer.report.Results) != len(want) {
				t.Fatalf("unexpected queries or results: %v, %+v", names, writer.report.Results)
			}
			cpu := writer.report.Results[len(want)-2].Series
			expectedCPU := 40.0
			if tc.configured == CPUUsagePercent {
				expectedCPU = 20
			}
			if len(cpu) != 1 || cpu[0].Labels["vm_uuid"] != known ||
				cpu[0].Summary.Avg == nil || *cpu[0].Summary.Avg != expectedCPU {
				t.Fatalf("unexpected CPU result: %+v", cpu)
			}
			ram := writer.report.Results[len(want)-1].Series
			if tc.memoryFails {
				if len(ram) != 0 {
					t.Fatalf("expected empty RAM result, got %+v", ram)
				}
			} else if len(ram) != 1 || ram[0].Summary.Avg == nil || *ram[0].Summary.Avg != 65 {
				t.Fatalf("unexpected RAM result: %+v", ram)
			}
		})
	}
}
