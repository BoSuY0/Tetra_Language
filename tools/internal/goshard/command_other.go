//go:build !linux

package goshard

import (
	"context"
	"errors"
	"os/exec"

	verifyexec "tetra_language/tools/internal/verify/exec"
)

func command(ctx context.Context, name string, args ...string) *exec.Cmd {
	return exec.CommandContext(ctx, name, args...)
}

func useExactMemoryScopes(*Options) error {
	return errors.New("exact memory job accounting requires Linux")
}

func localSoakExecutor(_, _ string) (verifyexec.Executor, string) {
	return nil, "per-job swap accounting requires Linux"
}
