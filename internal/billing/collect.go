package billing

import (
	"context"
	"errors"
	"fmt"
	"time"
)

func (c *collector) Run(ctx context.Context) error {
	return c.runAt(ctx, time.Now())
}

func (c *collector) runAt(ctx context.Context, now time.Time) error {
	current := monthStart(now, c.location)
	previous := current.AddDate(0, -1, 0)
	exists, checkErr := c.writer.HasMonthly(previous.Format(monthLayout))
	vms, err := c.inventory.ListVMs(ctx)
	if err != nil {
		return fmt.Errorf("list VMs: %w", err)
	}
	var previousErr error
	if checkErr == nil && !exists {
		previousErr = c.collect(ctx, previous, now, vms)
	}
	return errors.Join(checkErr, previousErr, c.collect(ctx, current, now, vms))
}

func (c *collector) RunMonth(ctx context.Context, month string) error {
	return c.runMonthAt(ctx, month, time.Now())
}

func (c *collector) runMonthAt(ctx context.Context, value string, now time.Time) error {
	month, err := ParseMonth(value, c.location)
	if err != nil {
		return err
	}
	if month.After(monthStart(now, c.location)) {
		return fmt.Errorf("billing month %s is in the future", value)
	}
	vms, err := c.inventory.ListVMs(ctx)
	if err != nil {
		return fmt.Errorf("list VMs: %w", err)
	}
	return c.collect(ctx, month, now, vms)
}

func (c *collector) collect(ctx context.Context, month, now time.Time, vms []VM) error {
	period := periodFor(month, now)
	monthly := month.Before(monthStart(now, c.location))
	charges, err := c.charges.Charges(ctx, c.pid, period)
	if err != nil {
		return fmt.Errorf("billing %s: %w", period.DateFrom, err)
	}
	links, err := c.inventory.ResourceLinks(ctx, charges)
	if err != nil {
		return fmt.Errorf("billing resource ownership: %w", err)
	}
	report, err := aggregate(c.pid, period, monthly, vms, charges, links, c.location)
	if err != nil {
		return err
	}
	if monthly {
		if err := c.addHistory(ctx, &report, month); err != nil {
			return fmt.Errorf("read monitoring archive: %w", err)
		}
	}
	if err := c.writer.Write(ctx, report); err != nil {
		return fmt.Errorf("write billing report: %w", err)
	}
	return nil
}
