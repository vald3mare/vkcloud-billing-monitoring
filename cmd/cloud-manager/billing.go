package main

import (
	"context"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"cloud-manager/internal/billing"
	"cloud-manager/internal/billing/reporting"
	"cloud-manager/internal/config"
	"cloud-manager/internal/vkcloud"
)

func runBillingMonth(logger *slog.Logger, path, month string, check bool) error {
	cfg, err := config.LoadBilling(path)
	if err != nil {
		return fmt.Errorf("load billing config: %w", err)
	}
	location, err := time.LoadLocation(cfg.Calendar.Timezone)
	if err != nil {
		return fmt.Errorf("load billing timezone: %w", err)
	}
	if _, err := billing.ParseMonth(month, location); err != nil {
		return err
	}
	if check {
		logger.Info("billing configuration valid")
		return nil
	}

	cloud, err := vkcloud.NewClient(&http.Client{Timeout: 45 * time.Second}, vkcloud.CredentialsFromEnv(""))
	if err != nil {
		return fmt.Errorf("create VK Cloud client: %w", err)
	}
	collector, err := newBillingCollector(cfg, cloud, location)
	if err != nil {
		return err
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	ctx, cancel := context.WithTimeout(ctx, cfg.Billing.Schedule.Timeout.Value())
	defer cancel()
	if err := collector.RunMonth(ctx, month); err != nil {
		return err
	}
	logger.Info("billing report written", "month", month)
	return nil
}

func newBillingCollector(cfg config.Config, cloud *vkcloud.Client, location *time.Location) (billing.Collector, error) {
	charges, err := cloud.ForBilling()
	if err != nil {
		return nil, fmt.Errorf("configure VK Cloud Billing API: %w", err)
	}
	if cfg.Reports != nil {
		writer := reporting.NewCalendarWriter(cfg.Billing.OutputDir, cfg.Reports.OutputDir)
		return billing.NewCalendarCollector(cloud, charges, writer, cfg.Metrics.OutputDir, cfg.Billing.ProjectPID, location), nil
	}
	writer := reporting.NewWriter(cfg.Billing.OutputDir)
	return billing.NewCollector(cloud, charges, writer, cfg.Metrics.OutputDir, cfg.Billing.ProjectPID, location), nil
}
