package evidencestop

import "os/exec"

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
