package billing

import (
	"context"
	"time"

	"cloud-manager/internal/monitoring/history"
)

func (c *collector) addHistory(ctx context.Context, report *Report, start time.Time) error {
	ids := make([]string, 0, len(report.VMs))
	for _, vm := range report.VMs {
		ids = append(ids, vm.ID)
	}
	summaries, issues, err := history.Read(ctx, c.archiveDir, start, start.AddDate(0, 1, 0), ids, c.legacyArchive)
	if err != nil {
		return err
	}
	report.ArchiveIssues = issues
	for i := range report.VMs {
		vm := &report.VMs[i]
		vm.Monitoring = summaries[vm.ID]
	}
	return nil
}
