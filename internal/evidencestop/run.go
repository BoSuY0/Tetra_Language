package evidencestop

import (
	"errors"
	"os/exec"
	"runtime"
	"syscall"
	"time"
)

// Run starts command, continues strict-runtime evidence stops, and waits for exit.
func Run(command *exec.Cmd) error {
	if err := command.Start(); err != nil {
		return err
	}
	stop := Continue(command)
	err := command.Wait()
	stop()
	return err
}

// RetryLaunch retries only a Linux launch that failed before the program ran.
// A concurrent fork can briefly inherit a writer for a fresh executable.
func RetryLaunch[T any](launch func() (T, error)) (T, error) {
	for attempt := 0; ; attempt++ {
		result, err := launch()
		if runtime.GOOS != "linux" || !errors.Is(err, syscall.ETXTBSY) || attempt == 100 {
			return result, err
		}
		time.Sleep(2 * time.Millisecond)
	}
}

// RunRetryLaunch creates a fresh command if the previous launch was busy.
func RunRetryLaunch(command func() *exec.Cmd) error {
	_, err := RetryLaunch(func() (struct{}, error) {
		return struct{}{}, Run(command())
	})
	return err
}
