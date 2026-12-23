package reporting

import (
	"context"
	"log/slog"
	"path/filepath"
	"time"

	"cloud-manager/internal/billing"
	"cloud-manager/internal/instance"
	"cloud-manager/internal/monitoring"
	"cloud-manager/internal/monitoring/history"
	"cloud-manager/internal/reporting"
	"cloud-manager/internal/rightsizing"
)

type Writer struct {
	files *reporting.Writer
}

type vmInventory interface {
	ComputeInventory(ctx context.Context) ([]instance.InventoryVM, []instance.Flavor, error)
}

type rangeSource interface {
	QueryRange(ctx context.Context, query monitoring.RangeQuery) ([]monitoring.Series, error)
}

type HistoricalMetrics struct {
	source rangeSource
	step   time.Duration
	logger *slog.Logger
}

type UsageJob struct {
	snapshots  monitoring.Collector
	historical *HistoricalMetrics
	inventory  vmInventory
	archiveDir string
	legacyDir  string
	computeDir string
	weekly     *reporting.Writer
	monthly    *reporting.Writer
	location   *time.Location
	costs      *billing.Archive
	management string
}

type UsageReport struct {
	Start          time.Time          `json:"start"`
	EndExclusive   time.Time          `json:"end_exclusive"`
	Status         string             `json:"status"`
	PeriodOpen     bool               `json:"period_open,omitempty"`
	Policy         rightsizing.Policy `json:"policy"`
	IdleCPU        int                `json:"idle_cpu_percent"`
	HighLoad       int                `json:"high_load_percent"`
	VMs            []VMUsage          `json:"vms"`
	Unattributed   *billing.Cost      `json:"unattributed,omitempty"`
	ArchiveIssues  []string           `json:"archive_issues,omitempty"`
	HistoryIssues  []string           `json:"history_issues,omitempty"`
	InventoryIssue string             `json:"inventory_issue,omitempty"`
}

type VMUsage struct {
	VM          instance.InventoryVM `json:"vm"`
	Present     bool                 `json:"present_in_nova"`
	Hostname    string               `json:"hostname,omitempty"`
	Workload    history.Workload     `json:"workload"`
	Utilization history.Utilization  `json:"utilization"`
	Cost        *billing.Cost        `json:"cost,omitempty"`
	Advice      rightsizing.Advice   `json:"recommendation"`
}

func NewArchiveWriter(directory string) *Writer {
	return &Writer{files: reporting.NewWriter(directory)}
}

func RawDirectory(root string) string {
	return filepath.Join(root, "compute", "raw")
}

func NewHistoricalMetrics(source rangeSource, step time.Duration, logger *slog.Logger) *HistoricalMetrics {
	return &HistoricalMetrics{source: source, step: max(step, time.Second), logger: logger}
}

func NewUsageJob(snapshots monitoring.Collector, historical *HistoricalMetrics, inventory vmInventory, root, legacyDir string, location *time.Location, costs *billing.Archive, management string) *UsageJob {
	return &UsageJob{
		snapshots: snapshots, historical: historical, inventory: inventory, archiveDir: RawDirectory(root), legacyDir: legacyDir,
		computeDir: filepath.Join(root, "compute"),
		weekly:     reporting.NewWriter(filepath.Join(root, "compute", "weekly")),
		monthly:    reporting.NewWriter(filepath.Join(root, "compute", "monthly")),
		location:   location, costs: costs, management: management,
	}
}
