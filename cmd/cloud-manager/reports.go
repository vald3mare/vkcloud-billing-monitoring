package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"cloud-manager/internal/billing"
	"cloud-manager/internal/config"
	"cloud-manager/internal/monitoring"
	"cloud-manager/internal/monitoring/reporting"
	"cloud-manager/internal/vkcloud"
)

func newUsageJob(cfg config.Config, snapshots monitoring.Collector, cloud *vkcloud.Client, location *time.Location) *reporting.UsageJob {
	root := reportRoot(cfg)
	var costs *billing.Archive
	if cfg.Billing.Enabled {
		costs = billing.NewArchive(root, cfg.Billing.ProjectPID)
	}
	return reporting.NewUsageJob(snapshots, cloud, root, cfg.Metrics.OutputDir, location, costs, cfg.Instances.ManagementID)
}

func reportRoot(cfg config.Config) string {
	if cfg.Reports != nil {
		return cfg.Reports.OutputDir
	}
	return "reports"
}

func runCalendarReport(logger *slog.Logger, path, value string, weekly, check bool) error {
	cfg, err := config.Load(path)
	if err != nil {
		return fmt.Errorf("load config: %w", err)
	}
	location, err := time.LoadLocation(cfg.Calendar.Timezone)
	if err != nil {
		return err
	}
	start, end, err := parseReportPeriod(value, weekly, location, time.Now())
	if err != nil {
		return err
	}
	if check {
		logger.Info("report configuration valid")
		return nil
	}
	cloud, err := vkcloud.NewClient(&http.Client{Timeout: 45 * time.Second}, vkcloud.CredentialsFromEnv(""))
	if err != nil {
		return err
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	ctx, cancel := context.WithTimeout(ctx, max(5*time.Minute, cfg.Metrics.Schedule.Timeout.Value()+cfg.Billing.Schedule.Timeout.Value()))
	defer cancel()

	var costErr error
	if cfg.Billing.Enabled {
		costs, err := newBillingCollector(cfg, cloud, location)
		if err != nil {
			costErr = err
		} else if weekly {
			costErr = costs.RunWeek(ctx, value)
		} else {
			costErr = costs.RunMonth(ctx, value)
		}
	}
	job := newUsageJob(cfg, nil, cloud, location)
	return errors.Join(costErr, job.Generate(ctx, start, end, weekly))
}

func parseReportPeriod(value string, weekly bool, location *time.Location, now time.Time) (time.Time, time.Time, error) {
	var start, end time.Time
	if weekly {
		date, err := time.ParseInLocation(time.DateOnly, value, location)
		if err != nil || date.Year() < 1 || date.Weekday() != time.Monday || date.Format(time.DateOnly) != value {
			return start, end, fmt.Errorf("report week must be the Monday date in YYYY-MM-DD format")
		}
		start, end = date, date.AddDate(0, 0, 7)
	} else {
		month, err := billing.ParseMonth(value, location)
		if err != nil {
			return start, end, err
		}
		start, end = month, month.AddDate(0, 1, 0)
	}
	if end.After(now) {
		return time.Time{}, time.Time{}, fmt.Errorf("report period is still open")
	}
	return start, end, nil
}
