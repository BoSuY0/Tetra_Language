//go:build !linux && !darwin

package main

import "os/exec"

func configureWebProbeProcess(*exec.Cmd) {}

func terminateWebProbeProcess(cmd *exec.Cmd) error {
	if cmd.Process == nil {
		return nil
	}
	return cmd.Process.Kill()
}
