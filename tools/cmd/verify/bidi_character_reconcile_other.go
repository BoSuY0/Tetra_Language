//go:build !linux

package main

import (
	"fmt"
	"io"
)

func reconcileBidiCharacter(_ string, _ []string, _ io.Writer, diagnostic io.Writer) int {
	fmt.Fprintln(diagnostic, "BidiCharacter reconciliation unavailable outside Linux")
	return 2
}
