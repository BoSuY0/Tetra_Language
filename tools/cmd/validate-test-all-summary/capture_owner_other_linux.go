//go:build linux && !amd64

package main

import (
	"fmt"
	"io"
)

func runOwnerCaptureSeal(_ []string, _, diagnostic io.Writer) int {
	fmt.Fprintln(diagnostic, "test-all original sealing is unavailable outside Linux amd64")
	return 2
}
