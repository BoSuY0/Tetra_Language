//go:build !linux || !amd64

package command

import (
	"fmt"
	"io"
)

func runLocalNativeV4(_ []string, _ io.Writer, diagnostic io.Writer) int {
	fmt.Fprintln(diagnostic, "local native v4 storage readback is unsupported on this platform")
	return 2
}
