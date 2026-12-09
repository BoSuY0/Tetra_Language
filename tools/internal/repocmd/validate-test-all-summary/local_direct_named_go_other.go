//go:build !linux || !amd64

package command

import (
	"fmt"
	"io"
)

func runLocalDirectNamedGo(_ []string, _, diagnostic io.Writer) int {
	fmt.Fprintln(diagnostic, "direct named Go original readback is unavailable outside Linux/amd64")
	return 2
}
