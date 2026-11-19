package exec

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"syscall"
	"time"
)

// Direct executes jobs in the current process context. Admission is a separate
// concern; callers must reserve capacity before using it.
type Direct struct{}

func (Direct) Run(ctx context.Context, j Job) (Outcome, error) {
	var out Outcome
	if j.ExactLane != "" {
		return out, errors.New("direct executor cannot enforce exact lane controls")
	}
	if j.CPUBudgetSeconds != 0 {
		return out, errors.New("direct executor cannot enforce a CPU budget")
	}
	if len(j.Argv) == 0 {
		return out, errors.New("empty command")
	}
	if err := ctx.Err(); err != nil {
		return out, err
	}
	cmd := exec.Command(j.Argv[0], j.Argv[1:]...)
	cmd.Dir, cmd.Env, cmd.Stdout, cmd.Stderr = j.Dir, j.Env, j.Stdout, j.Stderr
	if len(j.InheritedFiles) > 0 {
		if j.CompilerWeight < 0 || j.CompilerWeight > 4 {
			return out, errors.New("invalid inherited-file descriptor offset")
		}
		for _, file := range j.InheritedFiles {
			if file == nil {
				return out, errors.New("an inherited file is missing")
			}
		}
		cmd.ExtraFiles = append(make([]*os.File, 2+j.CompilerWeight), j.InheritedFiles...)
	}
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	out.StartedAt = time.Now()
	if err := cmd.Start(); err != nil {
		out.EndedAt = time.Now()
		return out, fmt.Errorf("start %s: %w", j.Name, err)
	}
	done := make(chan error, 1)
	go func() { done <- cmd.Wait() }()
	var err error
	select {
	case err = <-done:
	case <-ctx.Done():
		// Kill the process group, including compilers launched by go test.
		_ = syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL)
		<-done
		err = ctx.Err()
	}
	out.EndedAt = time.Now()
	if cmd.ProcessState != nil {
		out.ExitCode = cmd.ProcessState.ExitCode()
		out.CPUSeconds = (cmd.ProcessState.UserTime() + cmd.ProcessState.SystemTime()).Seconds()
	}
	if err == nil {
		return out, nil
	}
	var exit *exec.ExitError
	if errors.As(err, &exit) {
		return out, nil
	}
	return out, err
}
