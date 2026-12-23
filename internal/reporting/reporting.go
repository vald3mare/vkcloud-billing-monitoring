package reporting

import "sync"

type Writer struct {
	directory string
	mu        sync.Mutex
}

func NewWriter(directory string) *Writer {
	return &Writer{directory: directory}
}
