package runproc

import (
	"fmt"
	"io"
	"os/exec"
	"runtime/debug"
	"slices"
	"time"

	"tetra_language/internal/evidencestop"
)

func SplitArgs(args []string) (flags, program []string) {
	if separator := slices.Index(args, "--"); separator >= 0 {
		return args[:separator], args[separator+1:]
	}
	return args, nil
}

// After a build the CLI waits with no more use for compiler scratch space.
// Release it once, off the launch path. Short commands skip the forced collection.
func releaseAfterLaunch() *time.Timer {
	return time.AfterFunc(150*time.Millisecond, debug.FreeOSMemory)
}

func Native(path, dir string, stdout, stderr io.Writer, args ...string) int {
	defer releaseAfterLaunch().Stop()
	err := evidencestop.RunRetryLaunch(func() *exec.Cmd {
		cmd := exec.Command(path, args...)
		cmd.Dir, cmd.Stdout, cmd.Stderr = dir, stdout, stderr
		return cmd
	})
	if err == nil {
		return 0
	}
	if exit, ok := err.(*exec.ExitError); ok {
		return exit.ExitCode()
	}
	fmt.Fprintln(stderr, err)
	return 1
}

func WASI(
	path, name, program, helper string, stdout, stderr io.Writer, args ...string,
) (int, error) {
	var cmd *exec.Cmd
	switch name {
	case "wasmtime":
		cmd = exec.Command(program, append([]string{"run", path}, args...)...)
	case "node-wasi":
		cmd = exec.Command(program, append([]string{helper, path}, args...)...)
	default:
		return 0, fmt.Errorf("unsupported WASI runner %q", name)
	}
	cmd.Stdout, cmd.Stderr = stdout, stderr
	defer releaseAfterLaunch().Stop()
	if err := cmd.Run(); err != nil {
		if exit, ok := err.(*exec.ExitError); ok {
			return exit.ExitCode(), nil
		}
		return 0, err
	}
	return cmd.ProcessState.ExitCode(), nil
}
