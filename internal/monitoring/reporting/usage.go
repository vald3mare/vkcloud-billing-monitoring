package reporting

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"cloud-manager/internal/instance"
	"cloud-manager/internal/monitoring/history"
)

type usagePeriod struct {
	file       string
	start, end time.Time
}

func (j *UsageJob) Run(ctx context.Context) error {
	archiveErr := j.snapshots.Run(ctx)
	return errors.Join(archiveErr, j.runAt(ctx, time.Now()))
}

func (j *UsageJob) runAt(ctx context.Context, now time.Time) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	var due []usagePeriod
	var failures []error
	for _, period := range closedUsagePeriods(now.In(j.location)) {
		exists, err := j.workbooks.HasXLSM(period.file, period.key())
		if err != nil {
			failures = append(failures, err)
		} else if !exists {
			due = append(due, period)
		}
	}
	if len(due) == 0 {
		return errors.Join(failures...)
	}

	vms, err := j.inventory.ListVMs(ctx)
	if err != nil {
		failures = append(failures, fmt.Errorf("list VMs for usage reports: %w", err))
		return errors.Join(failures...)
	}
	inventory := make(map[string]instance.InventoryVM, len(vms))
	for _, vm := range vms {
		inventory[strings.ToLower(vm.ID)] = vm
	}
	for _, period := range due {
		if err := j.writePeriod(ctx, period, inventory); err != nil {
			failures = append(failures, fmt.Errorf("write %s: %w", period.file, err))
		}
	}
	return errors.Join(failures...)
}

func (j *UsageJob) writePeriod(ctx context.Context, period usagePeriod, inventory map[string]instance.InventoryVM) error {
	summaries, issues, err := history.Read(ctx, j.archiveDir, period.start, period.end, nil)
	if err != nil {
		return err
	}
	return j.workbooks.WriteXLSM(ctx, period.file, period.key(), usageSheet(period, inventory, summaries, len(issues)))
}

func (p usagePeriod) key() string {
	return p.start.Format("2006-01-02")
}

func closedUsagePeriods(now time.Time) []usagePeriod {
	today := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, now.Location())
	daysSinceMonday := (int(today.Weekday()) + 6) % 7
	weekEnd := today.AddDate(0, 0, -daysSinceMonday)
	monthEnd := time.Date(now.Year(), now.Month(), 1, 0, 0, 0, 0, now.Location())
	return []usagePeriod{
		{file: "vm-load-weekly.xlsm", start: weekEnd.AddDate(0, 0, -7), end: weekEnd},
		{file: "vm-load-monthly.xlsm", start: monthEnd.AddDate(0, -1, 0), end: monthEnd},
	}
}
