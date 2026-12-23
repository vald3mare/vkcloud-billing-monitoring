package reporting

import "cloud-manager/internal/reporting"

type Writer struct {
	files     *reporting.Writer
	workbooks *reporting.Writer
}

func NewWriter(directory string) *Writer {
	return &Writer{files: reporting.NewWriter(directory)}
}

func NewCalendarWriter(directory, outputDir string) *Writer {
	return &Writer{files: reporting.NewWriter(directory), workbooks: reporting.NewWriter(outputDir)}
}
