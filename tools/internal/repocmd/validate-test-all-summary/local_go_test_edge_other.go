//go:build !linux || !amd64

package command

import (
	"fmt"
	"io"
)

func runLocalGoTestEdge(_ []string, _, diagnostic io.Writer) int {
	fmt.Fprintln(diagnostic, "local Go test edge readback is unavailable outside Linux/amd64")
	return 2
}
