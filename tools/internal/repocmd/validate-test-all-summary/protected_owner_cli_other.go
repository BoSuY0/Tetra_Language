//go:build !linux

package command

import (
	"fmt"
	"io"
)

func runProtectedOwnerComparison(_ []string, _, diagnostic io.Writer) int {
	fmt.Fprintln(diagnostic, "protected test-all comparison is unavailable outside Linux")
	return 2
}

func runProtectedHostSmokeObservation(_ []string, _, diagnostic io.Writer) int {
	fmt.Fprintln(diagnostic, "protected host-smoke observation is unavailable outside Linux")
	return 2
}
