//go:build !linux

package main

import (
	"fmt"
	"io"
)

func reconcileLineBreak(_ string, _ []string, _ io.Writer, diagnostic io.Writer) int {
	fmt.Fprintln(diagnostic,
		"LineBreak reconciliation unavailable: the local receipt reader requires Linux")
	return 2
}
