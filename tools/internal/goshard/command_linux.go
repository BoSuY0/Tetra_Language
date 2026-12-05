//go:build linux

package goshard

import (
	"context"
	"fmt"
	"os/exec"
	"path/filepath"
	"syscall"
	"time"

	"tetra_language/tools/internal/verify/admission"
	verifyexec "tetra_language/tools/internal/verify/exec"
)

// Kill the complete process group on timeout, including native test children.
func command(ctx context.Context, name string, args ...string) *exec.Cmd {
	cmd := exec.CommandContext(ctx, name, args...)
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	cmd.Cancel = func() error { return syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL) }
	cmd.WaitDelay = 2 * time.Second
	return cmd
}

func useExactMemoryScopes(opts *Options) error {
	executor, err := admission.New(admission.Config{})
	if err != nil {
		return err
	}
	if reason := executor.Limitation(); reason != "" {
		return fmt.Errorf("exact memory tests require kernel accounting for each job: %s", reason)
	}
	opts.Executor = executor
	opts.Class = "cold"
	return nil
}

func localSoakExecutor(root, out string) (verifyexec.Executor, string) {
	legacyDir := filepath.Join(out, "soak-locks")
	executor, err := admission.New(admission.Config{
		StateDir:  filepath.Join(legacyDir, "verify-admission"),
		LegacyDir: legacyDir,
		HeavyPath: filepath.Join(root, "tools/internal/verify/admission/legacy-heavy.sh"),
	})
	if err != nil {
		return nil, err.Error()
	}
	if reason := executor.Limitation(); reason != "" {
		return nil, reason
	}
	return executor, ""
}
