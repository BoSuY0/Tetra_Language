//go:build !linux

package command

import (
	"fmt"
	"io"
)

func runTestAllCapture(_ []string, _, diagnostic io.Writer) int {
	fmt.Fprintln(diagnostic, "test-all capture is unavailable outside Linux")
	return 2
}

func runNestedComparison(_ []string, _, diagnostic io.Writer) int {
	fmt.Fprintln(diagnostic, "test-all nested comparison is unavailable outside Linux")
	return 2
}
