//go:build !linux || !amd64

package main

import (
	"fmt"
	"io"
)

func runBranchArmMemoryOriginal(_ []string, _, diagnostic io.Writer) int {
	fmt.Fprintln(diagnostic, "branch-arm Memory original readback is unavailable outside Linux/amd64")
	return 2
}
