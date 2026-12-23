package reporting

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"cloud-manager/internal/billing"
	"cloud-manager/internal/calendar"
	"cloud-manager/internal/instance"
	"cloud-manager/internal/monitoring/history"
	"cloud-manager/internal/reporting"
)

type usagePeriod struct {
	stem       string
	start, end time.Time
	weekly     bool
	open       bool
}

type usageOutput struct {
	usagePeriod
	writer   *reporting.Writer
	revision string
	hasCosts bool
}

func (j *UsageJob) Run(ctx context.Context) error {
	archiveErr := j.snapshots.Run(ctx)
	return errors.Join(archiveErr, j.runAt(ctx, time.Now()))
}

func (j *UsageJob) Generate(ctx context.Context, start, end time.Time, weekly bool) error {
	return j.render(ctx, []usagePeriod{newUsagePeriod(start, end, weekly)}, true)
}

func (j *UsageJob) runAt(ctx context.Context, now time.Time) error {
	now = now.In(j.location)
	periods := closedUsagePeriods(now)
	if j.historical == nil {
		return j.render(ctx, periods, false)
	}
	older, err := j.pendingPeriod(now, periods)
	if older != nil {
		periods = append(periods, *older)
	}
	return errors.Join(err, j.render(ctx, periods, false))
}

func (j *UsageJob) render(ctx context.Context, periods []usagePeriod, force bool) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	var due []usageOutput
	var failures []error
	for _, period := range periods {
		output, err := j.outputFor(period)
		if err != nil {
			failures = append(failures, fmt.Errorf("check %s: %w", period.stem, err))
			continue
		}
		if force {
			due = append(due, output)
			continue
		}
		exists, err := output.writer.HasTable(period.stem, output.revision)
		if err != nil {
			failures = append(failures, err)
		} else if !exists {
			due = append(due, output)
		}
	}
	if len(due) == 0 {
		return errors.Join(failures...)
	}

	vms, flavors, inventoryErr := j.inventory.ComputeInventory(ctx)
	if inventoryErr != nil && vms == nil {
		return errors.Join(append(failures, fmt.Errorf("list VMs for usage reports: %w", inventoryErr))...)
	}
	inventory := make(map[string]instance.InventoryVM, len(vms))
	for _, vm := range vms {
		inventory[strings.ToLower(vm.ID)] = vm
	}
	for _, output := range due {
		if err := j.writePeriod(ctx, output, inventory, flavors, inventoryErr); err != nil {
			failures = append(failures, fmt.Errorf("write %s: %w", output.stem, err))
		}
	}
	return errors.Join(failures...)
}

func (j *UsageJob) outputFor(period usagePeriod) (usageOutput, error) {
	output := usageOutput{usagePeriod: period, writer: j.monthly, revision: period.stem}
	if period.weekly {
		output.writer = j.weekly
	}
	if j.historical != nil {
		output.revision += "/history"
	}
	if j.costs == nil || period.open {
		return output, nil
	}
	revision, err := j.costs.Revision(billing.ClosedPeriod(period.start, period.end), period.weekly)
	if err != nil {
		return usageOutput{}, err
	}
	output.revision += "/billing-" + revision
	output.hasCosts = revision != ""
	return output, nil
}

func (j *UsageJob) writePeriod(ctx context.Context, output usageOutput, inventory map[string]instance.InventoryVM, flavors []instance.Flavor, inventoryErr error) error {
	summaries, issues, err := history.ReadWorkload(ctx, j.archiveDir, j.legacyDir, output.start, output.end)
	if err != nil {
		return err
	}
	var historyIssues []string
	if j.historical != nil {
		var added bool
		added, historyIssues, err = j.historical.fill(ctx, output.usagePeriod, inventory, summaries, NewArchiveWriter(j.archiveDir))
		if err != nil {
			return err
		}
		if added {
			summaries, issues, err = history.ReadWorkload(ctx, j.archiveDir, j.legacyDir, output.start, output.end)
			if err != nil {
				return err
			}
		}
	}
	var costs *billing.Report
	if output.hasCosts {
		report, err := j.costs.Read(billing.ClosedPeriod(output.start, output.end), output.weekly)
		if err != nil {
			return fmt.Errorf("read billing archive: %w", err)
		}
		costs = &report
	}
	report := buildUsageReport(output.usagePeriod, inventory, summaries, flavors, costs, issues, j.management)
	report.HistoryIssues = historyIssues
	if inventoryErr != nil || len(historyIssues) > 0 {
		report.Status = "partial"
	}
	if inventoryErr != nil {
		report.InventoryIssue = inventoryErr.Error()
	}
	revision := output.revision
	if report.Status == "partial" && j.historical != nil {
		revision += "/partial"
	}
	return output.writer.WriteTable(ctx, output.stem, revision, report, usageSheet(report))
}

func newUsagePeriod(start, end time.Time, weekly bool) usagePeriod {
	stem := "vm-load-monthly-" + start.Format("2006-01")
	open := !weekly && end.Before(start.AddDate(0, 1, 0))
	if weekly {
		stem = "vm-load-weekly-" + start.Format(time.DateOnly)
	} else if open {
		stem += "-partial"
	}
	return usagePeriod{stem: stem, start: start, end: end, weekly: weekly, open: open}
}

func closedUsagePeriods(now time.Time) []usagePeriod {
	weekStart, weekEnd := calendar.ClosedWeek(now)
	monthEnd := calendar.MonthStart(now)
	return []usagePeriod{
		newUsagePeriod(weekStart, weekEnd, true),
		newUsagePeriod(monthEnd.AddDate(0, -1, 0), monthEnd, false),
	}
}
