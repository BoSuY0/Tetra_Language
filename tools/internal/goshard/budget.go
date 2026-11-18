package goshard

import (
	"context"
	"fmt"
	"math"
	"sync"
)

// packageMeter gives each shard of a package the CPU budget that remains when
// it starts. Shards of one package can overlap, so each one alone is held to
// the remainder and their sum is checked as each one ends.
type packageMeter struct {
	mu        sync.Mutex
	remaining float64
}

func packageMeters(jobs []shard, opts Options) (map[string]*packageMeter, error) {
	meters := make(map[string]*packageMeter)
	for _, job := range jobs {
		pkg := job.Package.ImportPath
		if meters[pkg] != nil {
			continue
		}
		budget, ok := opts.PackageCPUBudgets[pkg]
		if !ok {
			budget = opts.DefaultCPUBudgetSeconds
			ok = budget != 0
		}
		if !ok {
			if opts.RequireCPUBudget {
				return nil, fmt.Errorf("no CPU budget for package %s", pkg)
			}
			continue
		}
		if budget <= 0 || math.IsNaN(budget) || math.IsInf(budget, 0) {
			return nil, fmt.Errorf("invalid CPU budget for package %s", pkg)
		}
		meters[pkg] = &packageMeter{remaining: budget}
	}
	return meters, nil
}

func (m *packageMeter) run(ctx context.Context, job shard, run func(shard) jobResult) jobResult {
	if err := ctx.Err(); err != nil {
		return jobResult{Job: job, Err: err}
	}
	m.mu.Lock()
	remaining := m.remaining
	m.mu.Unlock()
	if remaining <= 0 {
		return jobResult{Job: job, Err: fmt.Errorf("package CPU budget exhausted")}
	}
	job.CPUBudgetSeconds = remaining
	result := run(job)
	if result.CPUSeconds < 0 || math.IsNaN(result.CPUSeconds) ||
		math.IsInf(result.CPUSeconds, 0) {
		result.Err = fmt.Errorf("invalid package CPU accounting")
		return result
	}
	m.mu.Lock()
	m.remaining -= result.CPUSeconds
	remaining = m.remaining
	m.mu.Unlock()
	if remaining < 0 && result.Err == nil {
		result.Err = fmt.Errorf("package CPU budget exceeded")
	}
	return result
}
