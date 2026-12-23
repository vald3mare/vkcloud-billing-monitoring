package main

import (
	"context"
	"flag"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"cloud-manager/internal/calendar"
	"cloud-manager/internal/config"
	"cloud-manager/internal/instance"
	"cloud-manager/internal/monitoring"
	"cloud-manager/internal/monitoring/reporting"
	"cloud-manager/internal/scheduler"
	"cloud-manager/internal/vkcloud"
)

func main() {
	logger := slog.New(slog.NewJSONHandler(os.Stdout, nil))

	if err := run(logger); err != nil {
		logger.Error("cloud-manager failed", "error", err)
		os.Exit(1)
	}
}

func run(logger *slog.Logger) error {
	path := flag.String("config", "configs/config.json", "path to configuration file")
	once := flag.Bool("once", false, "run enabled jobs once and exit")
	dryRun := flag.Bool("dry-run", false, "force dry run for VM management")
	check := flag.Bool("check-config", false, "validate configuration and calendar without contacting the cloud")
	var billingMonth, reportWeek, reportMonth *string
	flag.Func("billing-month", "generate only the billing report for YYYY-MM", func(value string) error {
		billingMonth = &value
		return nil
	})
	flag.Func("report-week", "generate reports for a closed week starting YYYY-MM-DD", func(value string) error {
		reportWeek = &value
		return nil
	})
	flag.Func("report-month", "generate reports for a closed month YYYY-MM", func(value string) error {
		reportMonth = &value
		return nil
	})
	flag.Parse()

	if reportWeek != nil || reportMonth != nil {
		if billingMonth != nil || (reportWeek != nil && reportMonth != nil) {
			return fmt.Errorf("select one report period flag")
		}
		if reportWeek != nil {
			return runCalendarReport(logger, *path, *reportWeek, true, *check)
		}
		return runCalendarReport(logger, *path, *reportMonth, false, *check)
	}

	if billingMonth != nil {
		return runBillingMonth(logger, *path, *billingMonth, *check)
	}

	cfg, err := config.Load(*path)
	if err != nil {
		return fmt.Errorf("load config: %w", err)
	}

	cal, err := calendar.NewCalendar(cfg.Calendar.Timezone, cfg.Calendar.Holidays, cfg.Calendar.Workdays, cfg.Calendar.WorkHours, cfg.Instances.WorkHours)
	if err != nil {
		return err
	}

	if *check {
		logger.Info("configuration valid")
		return nil
	}

	credentials := vkcloud.CredentialsFromEnv(cfg.Metrics.Endpoint)
	cloud, err := vkcloud.NewClient(&http.Client{Timeout: 45 * time.Second}, credentials)
	if err != nil {
		return fmt.Errorf("create VK Cloud client: %w", err)
	}
	location, err := time.LoadLocation(cfg.Calendar.Timezone)
	if err != nil {
		return err
	}

	instanceDryRun := cfg.Instances.DryRun || *dryRun
	var jobs []scheduler.Registration
	if cfg.Instances.Enabled {
		controller := instance.NewController(cloud, cal, cfg.Instances.ServerIDs, instanceDryRun, logger)
		jobs = append(jobs, scheduler.Registration{
			Name:     "instances",
			Interval: cfg.Instances.Schedule.Interval.Value(),
			Timeout:  cfg.Instances.Schedule.Timeout.Value(),
			Job:      controller,
		})
	}

	if cfg.Billing.Enabled {
		collector, err := newBillingCollector(cfg, cloud, location)
		if err != nil {
			return err
		}
		jobs = append(jobs, scheduler.Registration{
			Name:     "billing",
			Interval: cfg.Billing.Schedule.Interval.Value(),
			Timeout:  cfg.Billing.Schedule.Timeout.Value(),
			Job:      collector,
		})
	}

	if cfg.Metrics.Enabled {
		writer := reporting.NewArchiveWriter(reporting.RawDirectory(reportRoot(cfg)))
		snapshots := monitoring.NewInventoryCollector(cloud, cloud, writer, cfg.Metrics.Queries, cfg.Metrics.Lookback.Value(), cfg.Metrics.Step.Value(), logger)
		jobs = append(jobs, scheduler.Registration{
			Name:     "metrics",
			Interval: cfg.Metrics.Schedule.Interval.Value(),
			Timeout:  cfg.Metrics.Schedule.Timeout.Value(),
			Job:      newUsageJob(cfg, snapshots, cloud, location, logger),
		})
	}

	s, err := scheduler.NewScheduler(logger, jobs...)
	if err != nil {
		return err
	}

	ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer cancel()

	logger.Info("cloud-manager started", "jobs", len(jobs), "dry_run", instanceDryRun)
	if *once {
		return s.RunOnce(ctx)
	}

	s.Run(ctx)
	logger.Info("cloud-manager stopped")
	return nil
}
