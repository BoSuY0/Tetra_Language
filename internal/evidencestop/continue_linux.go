//go:build linux

package evidencestop

import (
	"os/exec"
	"syscall"
	"time"
)

// Continue periodically resumes a Linux child that reaches an evidence checkpoint.
func Continue(command *exec.Cmd) func() {
	stop := make(chan struct{})
	done := make(chan struct{})
	go func() {
		defer close(done)
		ticker := time.NewTicker(5 * time.Millisecond)
		defer ticker.Stop()
		for {
			select {
			case <-ticker.C:
				_ = command.Process.Signal(syscall.SIGCONT)
			case <-stop:
				return
			}
		}
	}()
	return func() {
		close(stop)
		<-done
	}
}
