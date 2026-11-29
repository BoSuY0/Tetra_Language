// Package verify defines the hooks used by the verify runner.
package verify

import (
	"context"

	verifyexec "tetra_language/tools/internal/verify/exec"
)

// Narrower may name a proof that permits a selected test to be skipped.
// The default is nil, which runs every selected test.
type Narrower interface {
	Skip(ctx context.Context, testID string) (proof string, err error)
}

// PreSeal prepares derived inputs after capture and before a slot is sealed.
type PreSeal interface {
	Prepare(ctx context.Context, slot string) error
}

// Services is the injection boundary for admission and proof implementations.
// Zero values run every test with the direct executor and no pre-seal hook.
type Services struct {
	Narrower Narrower
	PreSeal  PreSeal
	Executor verifyexec.Executor
}

func (s Services) EffectiveExecutor() verifyexec.Executor {
	if s.Executor != nil {
		return s.Executor
	}
	return verifyexec.Direct{}
}
