//go:build !linux || !amd64

package evidence

import (
	"errors"
	"io"
)

func Trace(argv []string, stdout, stderr io.Writer) (TraceReport, error) {
	return TraceWithOptions(argv, stdout, stderr, TraceOptions{})
}

func TraceWithOptions(argv []string, stdout, stderr io.Writer,
	_ TraceOptions) (TraceReport, error) {
	return TraceReport{}, errors.New("complete process tracing is unavailable on this platform")
}
