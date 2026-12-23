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

func newUsageJob(cfg config.Config, snapshots monitoring.Collector, cloud *vkcloud.Client, location *time.Location, logger *slog.Logger) *reporting.UsageJob {
	root := reportRoot(cfg)
	var costs *billing.Archive
	if cfg.Billing.Enabled {
		costs = billing.NewArchive(root, cfg.Billing.ProjectPID)
	}
	var historical *reporting.HistoricalMetrics
	if cfg.Metrics.Endpoint != "" {
		historical = reporting.NewHistoricalMetrics(cloud, cfg.Metrics.Step.Value(), logger)
	}
	return reporting.NewUsageJob(snapshots, historical, cloud, root, cfg.Metrics.OutputDir, location, costs, cfg.Instances.ManagementID)
}

func reportRoot(cfg config.Config) string {
	if cfg.Reports != nil {
		return cfg.Reports.OutputDir
	}
	return "reports"
}

func runCalendarReport(logger *slog.Logger, path, value string, weekly, check bool) error {
	return runCalendarReportAt(logger, path, value, weekly, check, time.Now(), &http.Client{Timeout: 45 * time.Second})
}

func runCalendarReportAt(logger *slog.Logger, path, value string, weekly, check bool, now time.Time, httpClient *http.Client) error {
	cfg, err := config.Load(path)
	if err != nil {
		return fmt.Errorf("load config: %w", err)
	}
	location, err := time.LoadLocation(cfg.Calendar.Timezone)
	if err != nil {
		return err
	}
	start, end, err := parseReportPeriod(value, weekly, location, now)
	if err != nil {
		return err
	}
	if check {
		logger.Info("report configuration valid")
		return nil
	}
	cloud, err := vkcloud.NewClient(httpClient, vkcloud.CredentialsFromEnv(cfg.Metrics.Endpoint))
	if err != nil {
		return err
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	var costErr error
	if cfg.Billing.Enabled {
		billingCtx, cancel := context.WithTimeout(ctx, cfg.Billing.Schedule.Timeout.Value())
		costs, err := newBillingCollector(cfg, cloud, location)
		if err != nil {
			costErr = err
		} else if weekly {
			costErr = costs.RunWeek(billingCtx, value)
		} else {
			costErr = costs.RunMonth(billingCtx, value)
		}
		cancel()
	}
	ctx, cancel := context.WithTimeout(ctx, max(5*time.Minute, cfg.Metrics.Schedule.Timeout.Value()))
	defer cancel()
	job := newUsageJob(cfg, nil, cloud, location, logger)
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
		if weekly {
			return time.Time{}, time.Time{}, fmt.Errorf("report week is still open")
		}
		if !start.Before(now) {
			return time.Time{}, time.Time{}, fmt.Errorf("report month has no elapsed time")
		}
		end = now.In(location).Truncate(time.Second)
		if !start.Before(end) {
			return time.Time{}, time.Time{}, fmt.Errorf("report month has no elapsed time")
		}
	}
	return start, end, nil
}
