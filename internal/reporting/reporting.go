package reporting

import (
	"io"
	"sync"
)

type Output struct {
	Name   string
	Encode func(io.Writer) error
}

type Column struct {
	Header  string
	Width   float64
	Decimal bool
}

type Sheet struct {
	Name    string
	Columns []Column
	Rows    [][]any
	Footer  [][]any
}

type Writer struct {
	directory string
	mu        sync.Mutex
}

func NewWriter(directory string) *Writer {
	return &Writer{directory: directory}
}
