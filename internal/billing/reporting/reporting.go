package reporting

import (
	"cloud-manager/internal/billing"
	"cloud-manager/internal/reporting"
)

type Writer struct {
	files   *reporting.Writer
	weekly  *reporting.Writer
	monthly *reporting.Writer
}

func NewWriter(directory string) *Writer {
	return &Writer{files: reporting.NewWriter(directory)}
}

func NewCalendarWriter(root, currentDirectory string) *Writer {
	return &Writer{
		files:   reporting.NewWriter(currentDirectory),
		weekly:  reporting.NewWriter(billing.CalendarDirectory(root, true)),
		monthly: reporting.NewWriter(billing.CalendarDirectory(root, false)),
	}
}
