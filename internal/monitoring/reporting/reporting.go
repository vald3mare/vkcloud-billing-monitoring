package reporting

import (
	"context"
	"time"

	"cloud-manager/internal/instance"
	"cloud-manager/internal/monitoring"
	"cloud-manager/internal/reporting"
)

type Writer struct {
	files       *reporting.Writer
	archiveOnly bool
}

type vmInventory interface {
	ListVMs(ctx context.Context) ([]instance.InventoryVM, error)
}

type UsageJob struct {
	snapshots  monitoring.Collector
	inventory  vmInventory
	archiveDir string
	workbooks  *reporting.Writer
	location   *time.Location
}

func NewWriter(directory string) *Writer {
	return &Writer{files: reporting.NewWriter(directory)}
}

func NewArchiveWriter(directory string) *Writer {
	return &Writer{files: reporting.NewWriter(directory), archiveOnly: true}
}

func NewUsageJob(snapshots monitoring.Collector, inventory vmInventory, archiveDir, outputDir string, location *time.Location) *UsageJob {
	return &UsageJob{
		snapshots: snapshots, inventory: inventory, archiveDir: archiveDir,
		workbooks: reporting.NewWriter(outputDir), location: location,
	}
}
