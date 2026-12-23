package reporting

import "cloud-manager/internal/reporting"

type Writer struct {
	files *reporting.Writer
}

func NewWriter(directory string) *Writer {
	return &Writer{files: reporting.NewWriter(directory)}
}
