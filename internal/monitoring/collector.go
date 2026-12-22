package monitoring

import (
	"context"
	"fmt"
	"time"
)

func (c *collector) Run(ctx context.Context) error {
	end := time.Now().UTC().Truncate(c.step)
	start := end.Add(-c.lookback)
	report := Report{Start: start, End: end, Step: c.step.String(), Results: make([]Result, 0, len(c.queries))}
	for _, query := range c.queries {
		series, err := c.source.QueryRange(ctx, RangeQuery{Query: query, Start: start, End: end, Step: c.step})
		if err != nil {
			return fmt.Errorf("query %q: %w", query.Name, err)
		}
		if len(series) == 0 {
			c.logger.Warn("no metrics returned", "query", query.Name)
		}
		report.Results = append(report.Results, Result{Query: query, Series: series})
	}
	path, err := c.writer.Write(ctx, report)
	if err != nil {
		return fmt.Errorf("write report: %w", err)
	}
	c.logger.Info("metrics exported", "path", path, "queries", len(report.Results))
	return nil
}
