package full

import (
	"context"
	"errors"
	"fmt"
	"math"
	"sync"

	verifyexec "tetra_language/tools/internal/verify/exec"
)

// mapBudgetExecutor admits no new jobs after completed jobs reach the ceiling.
// Jobs already admitted finish under their individual budgets.
type mapBudgetExecutor struct {
	inner   verifyexec.Executor
	ceiling float64
	mu      sync.Mutex
	cpu     float64
	invalid error
	active  int
}

func (e *mapBudgetExecutor) Run(ctx context.Context,
	job verifyexec.Job,
) (verifyexec.Outcome, error) {
	e.mu.Lock()
	if e.invalid != nil || e.cpu >= e.ceiling {
		err := errors.Join(e.invalid, fmt.Errorf("map CPU budget reached: %.3f of %.3f seconds",
			e.cpu, e.ceiling))
		e.mu.Unlock()
		return verifyexec.Outcome{}, err
	}
	e.active++
	e.mu.Unlock()
	outcome, err := e.inner.Run(ctx, job)
	e.mu.Lock()
	e.active--
	if outcome.CPUSeconds < 0 || math.IsNaN(outcome.CPUSeconds) ||
		math.IsInf(outcome.CPUSeconds, 0) {
		e.invalid = errors.New("invalid map CPU accounting")
	} else {
		e.cpu += outcome.CPUSeconds
	}
	e.mu.Unlock()
	return outcome, err
}

func (e *mapBudgetExecutor) state() (float64, error) {
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.active != 0 {
		return e.cpu, fmt.Errorf("map collector returned with %d jobs still running", e.active)
	}
	if e.invalid != nil {
		return e.cpu, e.invalid
	}
	if e.cpu >= e.ceiling {
		return e.cpu, fmt.Errorf("map CPU budget reached: %.3f seconds; ceiling %.3f",
			e.cpu, e.ceiling)
	}
	return e.cpu, nil
}
