package monitoring

import (
	"context"
	"fmt"
	"slices"
	"time"

	"cloud-manager/internal/monitoring/statistics"
)

func (c *collector) Run(ctx context.Context) error {
	end := time.Now().UTC().Truncate(c.step)
	start := end.Add(-c.lookback)
	expectedSamples := int64(c.lookback/c.step) + 1
	report := Report{Start: start, End: end, Step: c.step.String(), Results: make([]Result, 0, len(c.queries))}
	if c.inventory != nil {
		inventoryAt := time.Now().UTC()
		vms, _, err := c.inventory.ComputeInventory(ctx)
		if err != nil {
			if vms == nil {
				return fmt.Errorf("list VMs for monitoring: %w", err)
			}
			c.logger.Warn("flavor inventory incomplete", "error", err)
		}
		report.Inventory = vms
		report.InventoryAt = &inventoryAt
	}
	for _, query := range c.queries {
		if c.inventory != nil && isStandardHostQuery(query.Name) {
			continue
		}
		series, err := c.source.QueryRange(ctx, RangeQuery{Query: query, Start: start, End: end, Step: c.step})
		if err != nil {
			if c.inventory != nil && ctx.Err() == nil {
				c.logger.Warn("configured metric unavailable", "query", query.Name, "error", err)
				report.Results = append(report.Results, Result{Query: query, Series: []Series{}})
				continue
			}
			return fmt.Errorf("query %q: %w", query.Name, err)
		}
		if len(series) == 0 {
			c.logger.Warn("no metrics returned", "query", query.Name)
		}
		report.Results = append(report.Results, Result{Query: query, Series: summarize(series, expectedSamples)})
	}
	if err := c.collectHostUsage(ctx, &report, expectedSamples); err != nil {
		return err
	}
	path, err := c.writer.Write(ctx, report)
	if err != nil {
		return fmt.Errorf("write report: %w", err)
	}
	c.logger.Info("metrics exported", "path", path, "queries", len(report.Results))
	return nil
}

func summarize(series []Series, expectedSamples int64) []Series {
	results := slices.Clone(series)
	for i := range results {
		values := make([]string, len(results[i].Values))
		for j, sample := range results[i].Values {
			values[j] = sample.Value
		}
		results[i].Summary = Summary(statistics.Calculate(values, expectedSamples))
	}
	return results
}
