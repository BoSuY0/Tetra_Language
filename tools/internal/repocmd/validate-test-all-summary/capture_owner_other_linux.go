//go:build linux && !amd64

package command

import (
	"fmt"
	"io"
)

func runOwnerCaptureSeal(_ []string, _, diagnostic io.Writer) int {
	fmt.Fprintln(diagnostic, "test-all original sealing is unavailable outside Linux amd64")
	return 2
}
