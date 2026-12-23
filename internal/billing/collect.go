package billing

import (
	"context"
	"errors"
	"fmt"
	"time"

	"cloud-manager/internal/calendar"
)

func (c *collector) Run(ctx context.Context) error {
	return c.runAt(ctx, time.Now())
}

func (c *collector) runAt(ctx context.Context, now time.Time) error {
	current := monthStart(now, c.location)
	previous := current.AddDate(0, -1, 0)
	if c.calendarReports {
		return c.runCalendar(ctx, now.In(c.location), previous)
	}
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

func (c *collector) runCalendar(ctx context.Context, now, previousMonth time.Time) error {
	weekStart, weekEnd := calendar.ClosedWeek(now)
	hasMonth, monthErr := c.writer.HasMonthly(previousMonth.Format(monthLayout))
	hasWeek, weekErr := c.writer.HasWeekly(weekStart.Format(dayLayout))
	monthDue := monthErr == nil && !hasMonth
	weekDue := weekErr == nil && !hasWeek
	if !monthDue && !weekDue {
		return errors.Join(monthErr, weekErr)
	}
	vms, err := c.inventory.ListVMs(ctx)
	if err != nil {
		return errors.Join(monthErr, weekErr, fmt.Errorf("list VMs: %w", err))
	}
	if monthDue {
		monthErr = c.collect(ctx, previousMonth, now, vms)
	}
	if weekDue {
		report, err := c.collectCharges(ctx, ClosedPeriod(weekStart, weekEnd), false, vms)
		if err == nil {
			report.Weekly = true
			err = c.writer.Write(ctx, report)
		}
		weekErr = err
	}
	return errors.Join(monthErr, weekErr)
}

func (c *collector) RunMonth(ctx context.Context, month string) error {
	return c.runMonthAt(ctx, month, time.Now())
}

func (c *collector) runMonthAt(ctx context.Context, value string, now time.Time) error {
	month, err := ParseMonth(value, c.location)
	if err != nil {
		return err
	}
	current := monthStart(now, c.location)
	if month.After(current) {
		return fmt.Errorf("billing month %s is in the future", value)
	}
	if c.calendarReports && month.Equal(current) {
		return fmt.Errorf("billing month %s is still open", value)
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
	report, err := c.collectCharges(ctx, period, monthly, vms)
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

func (c *collector) collectCharges(ctx context.Context, period Period, monthly bool, vms []VM) (Report, error) {
	charges, err := c.charges.Charges(ctx, c.pid, period)
	if err != nil {
		return Report{}, fmt.Errorf("billing %s: %w", period.DateFrom, err)
	}
	links, err := c.inventory.ResourceLinks(ctx, charges)
	if err != nil {
		return Report{}, fmt.Errorf("billing resource ownership: %w", err)
	}
	return aggregate(c.pid, period, monthly, vms, charges, links, c.location)
}
