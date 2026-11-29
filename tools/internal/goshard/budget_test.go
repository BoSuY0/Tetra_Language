package goshard

import (
	"context"
	"strings"
	"testing"

	verifyexec "tetra_language/tools/internal/verify/exec"
)

func TestPackageCPUBudgetCarriesAcrossShards(t *testing.T) {
	job := shard{Package: goPackage{ImportPath: "example/pkg"}}
	meters, err := packageMeters([]shard{job}, Options{RequireCPUBudget: true,
		PackageCPUBudgets: map[string]float64{"example/pkg": 1}})
	if err != nil {
		t.Fatal(err)
	}
	meter := meters[job.Package.ImportPath]
	for i, want := range []float64{1, 0.6} {
		result := meter.run(context.Background(), job, func(actual shard) jobResult {
			if actual.CPUBudgetSeconds < want-0.00001 || actual.CPUBudgetSeconds > want+0.00001 {
				t.Fatalf("shard %d budget = %f, want %f", i, actual.CPUBudgetSeconds, want)
			}
			return jobResult{Job: actual, CPUSeconds: 0.4}
		})
		if result.Err != nil {
			t.Fatal(result.Err)
		}
	}
	result := meter.run(context.Background(), job, func(actual shard) jobResult {
		return jobResult{Job: actual, CPUSeconds: 0.3}
	})
	if result.Err == nil || !strings.Contains(result.Err.Error(), "budget exceeded") {
		t.Fatalf("over-budget result = %+v", result)
	}
	called := false
	result = meter.run(context.Background(), job, func(actual shard) jobResult {
		called = true
		return jobResult{Job: actual}
	})
	if result.Err == nil || called {
		t.Fatalf("exhausted package started another shard: %+v", result)
	}
}

func TestScopeSwapInvalidatesOnlyItsOwnSoak(t *testing.T) {
	for _, tc := range []struct {
		name string
		out  verifyexec.Outcome
		want bool
	}{
		{"accounted and unchanged", verifyexec.Outcome{SwapAccounted: true}, false},
		{"job swapped", verifyexec.Outcome{SwapAccounted: true, SwapInPages: 1}, true},
		{"job swapped out", verifyexec.Outcome{SwapAccounted: true, SwapOutPages: 2}, true},
		{"unavailable", verifyexec.Outcome{}, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			result := jobResult{Tests: []testResult{{Name: "TestSoak", Outcome: "pass"}}}
			err := invalidateScopeSwap(&result, tc.out)
			if (err != nil) != tc.want || (result.Tests[0].Outcome == "not_measured") != tc.want {
				t.Fatalf("result=%+v err=%v", result, err)
			}
			if (result.Swap != nil) != tc.out.SwapAccounted || result.Swap != nil &&
				(result.Swap.InPages != tc.out.SwapInPages || result.Swap.OutPages != tc.out.SwapOutPages) {
				t.Fatalf("recorded swap=%+v, kernel outcome=%+v", result.Swap, tc.out)
			}
		})
	}
}

func TestPackageCPUBudgetRequiresEveryPackage(t *testing.T) {
	_, err := packageMeters([]shard{{Package: goPackage{ImportPath: "example/missing"}}},
		Options{RequireCPUBudget: true})
	if err == nil || !strings.Contains(err.Error(), "example/missing") {
		t.Fatalf("missing budget: %v", err)
	}
}

func TestPackageCPUBudgetUsesDeclaredDefault(t *testing.T) {
	jobs := []shard{{Package: goPackage{ImportPath: "example/a"}},
		{Package: goPackage{ImportPath: "example/b"}}}
	meters, err := packageMeters(jobs, Options{RequireCPUBudget: true,
		DefaultCPUBudgetSeconds: 20, PackageCPUBudgets: map[string]float64{"example/b": 40}})
	if err != nil || meters["example/a"].remaining != 20 || meters["example/b"].remaining != 40 {
		t.Fatalf("meters=%v err=%v", meters, err)
	}
}
