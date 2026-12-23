package monitoring

import (
	"context"
	"fmt"
	"regexp"
	"slices"
	"strings"
)

var vmUUID = regexp.MustCompile(`^[0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{12}$`)

func (c *collector) collectHostUsage(ctx context.Context, report *Report, expectedSamples int64) error {
	ids := make(map[string]bool)
	configured := make(map[string]bool)
	for _, vm := range report.Inventory {
		if vmUUID.MatchString(vm.ID) {
			ids[vm.ID] = true
		}
	}
	for _, result := range report.Results {
		configured[result.Query.Name] = true
		if c.inventory != nil {
			continue
		}
		for _, series := range result.Series {
			if id := series.Labels["vm_uuid"]; vmUUID.MatchString(id) {
				ids[id] = true
			}
		}
	}
	if len(ids) == 0 {
		return nil
	}

	uuids := make([]string, 0, len(ids))
	for id := range ids {
		uuids = append(uuids, id)
	}
	slices.Sort(uuids)
	queries := HostUsageQueries(uuids)
	if c.inventory == nil {
		queries = queries[:2]
	}
	for _, query := range queries {
		if configured[query.Name] {
			continue
		}
		result := Result{Query: query, Series: []Series{}}
		series, err := c.source.QueryRange(ctx, RangeQuery{
			Query: query, Start: report.Start, End: report.End, Step: c.step,
		})
		if ctxErr := ctx.Err(); ctxErr != nil {
			return ctxErr
		}
		if err != nil {
			c.logger.Warn("host metric unavailable", "query", query.Name, "error", err)
		} else {
			matched := make([]Series, 0, len(series))
			for _, line := range series {
				if ids[line.Labels["vm_uuid"]] {
					matched = append(matched, line)
				}
			}
			result.Series = summarize(matched, expectedSamples)
		}
		report.Results = append(report.Results, result)
	}
	return nil
}

func HostUsageQueries(uuids []string) []Query {
	valid := make([]string, 0, len(uuids))
	for _, id := range uuids {
		if vmUUID.MatchString(id) {
			valid = append(valid, id)
		}
	}
	if len(valid) == 0 {
		return nil
	}
	matcher := fmt.Sprintf("vm_uuid=~%q", strings.Join(valid, "|"))
	return []Query{
		{
			Name: CPUUsagePercent, Namespace: "mcs/vm",
			Expression: fmt.Sprintf(
				`(100 - avg by (vm_uuid) (cpu_usage_idle{%[1]s,cpu="cpu-total"})) or (100 - avg by (vm_uuid) (cpu_usage_idle{%[1]s,cpu!="cpu-total",cpu!=""}))`, matcher,
			),
		},
		{
			Name: RAMUsagePercent, Namespace: "mcs/vm",
			Expression: fmt.Sprintf("avg by (vm_uuid) (mem_used_percent{%s})", matcher),
		},
		{
			Name: RAMAvailablePercent, Namespace: "mcs/vm",
			Expression: fmt.Sprintf("avg by (vm_uuid) (mem_available_percent{%s})", matcher),
		},
		{
			Name: SwapUsagePercent, Namespace: "mcs/vm",
			Expression: fmt.Sprintf("avg by (vm_uuid) (swap_used_percent{%s})", matcher),
		},
	}
}

func isStandardHostQuery(name string) bool {
	switch name {
	case CPUUsagePercent, RAMUsagePercent, RAMAvailablePercent, SwapUsagePercent:
		return true
	default:
		return false
	}
}
