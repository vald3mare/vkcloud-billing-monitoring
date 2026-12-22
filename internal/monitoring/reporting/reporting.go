package reporting

type Writer struct {
	directory string
}

func NewWriter(directory string) *Writer {
	return &Writer{directory: directory}
}
