package memory_test

import (
	"context"
	"os"
	"os/exec"
	"testing"
	"time"
)

// Retain the invoking test's deadline in the fresh helper. Its compiler-heavy
// parent can time out; neither the helper nor its traced child may outlive it.
func nativeRSSHelperCommandV10c(t *testing.T, args ...string) *exec.Cmd {
	t.Helper()
	ctx := context.Background()
	if deadline, ok := t.Deadline(); ok {
		var cancel context.CancelFunc
		ctx, cancel = context.WithDeadline(ctx, deadline)
		t.Cleanup(cancel)
		args = append([]string{"-test.timeout=" + time.Until(deadline).String()}, args...)
	}
	return exec.CommandContext(ctx, os.Args[0], args...)
}
