//go:build !linux

package main

import (
	"fmt"
	"io"
)

func runTestAllCapture(_ []string, _, diagnostic io.Writer) int {
	fmt.Fprintln(diagnostic, "test-all capture is unavailable outside Linux")
	return 2
}
