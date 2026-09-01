//go:build !linux

package evidencestop

import "os/exec"

// Continue is a no-op on systems without the Linux evidence checkpoint.
func Continue(_ *exec.Cmd) func() {
	return func() {}
}
