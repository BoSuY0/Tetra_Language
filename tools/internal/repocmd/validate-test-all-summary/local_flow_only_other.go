//go:build !linux || !amd64

package command

import (
	"fmt"
	"io"
)

func runLocalFlowOnly(_ []string, _, diagnostic io.Writer) int {
	fmt.Fprintln(diagnostic, "local Flow readback is unavailable outside Linux/amd64")
	return 2
}
