//go:build !linux || !amd64

package command

import (
	"fmt"
	"io"
)

func runLocalGoCGOV5(_ []string, _ io.Writer, diagnostic io.Writer) int {
	fmt.Fprintln(diagnostic,
		"local v5 readback unsupported on this platform; protected conclusion: INCOMPLETE")
	return 2
}
