package full

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	verifyexec "tetra_language/tools/internal/verify/exec"
)

func TestShardAggregateBudgetMakesLegIncomplete(t *testing.T) {
	root := t.TempDir()
	if err := os.Mkdir(filepath.Join(root, "sample"), 0o700); err != nil {
		t.Fatal(err)
	}
	leg := inventoryLeg{ID: "shards", Kind: "sharded", CPUSeconds: 4, WallSeconds: 20,
		Patterns:    []string{"./sample"},
		ShardLimits: &shardLimits{WallSeconds: 20, DefaultCPUSeconds: 20}}
	base := &fakeExecutor{}
	executor := auditExecutor(func(ctx context.Context, job verifyexec.Job) (
		verifyexec.Outcome, error,
	) {
		switch {
		case job.Name == "list tetra_language/sample":
			_, _ = fmt.Fprintln(job.Stdout, "TestPass")
		case strings.HasPrefix(job.Name, "shard tetra_language/sample:"):
			_, _ = fmt.Fprintln(job.Stdout, `{"Action":"output","Test":"TestPass",`+
				`"Output":"--- PASS: TestPass (0.00s)\n"}`)
			_, _ = fmt.Fprintln(job.Stdout, `{"Action":"pass","Test":"TestPass"}`)
			return verifyexec.Outcome{CPUSeconds: 5}, nil
		default:
			return base.Run(ctx, job)
		}
		return verifyexec.Outcome{}, nil
	})
	result, tests, err := runSharded(context.Background(), executor, "run", root, root, root,
		nil, leg, legProofs{})
	if err != nil || result.Status != "incomplete" || result.CPU != 5 || len(tests) != 1 ||
		!strings.Contains(result.Detail, "5.000 seconds reached ceiling 4.000") {
		t.Fatalf("result=%+v tests=%+v err=%v", result, tests, err)
	}
}

func TestShardResourcesSumCPUAndKeepMaximumPeak(t *testing.T) {
	outcomes := []verifyexec.Outcome{
		{CPUSeconds: 100, MemoryPeakBytes: 900},
		{CPUSeconds: 2.5, MemoryPeakBytes: 300},
		{CPUSeconds: 3.25, MemoryPeakBytes: 700},
	}
	next := 0
	executor := &boundedExecutor{budget: 10, executor: auditExecutor(
		func(_ context.Context, job verifyexec.Job) (verifyexec.Outcome, error) {
			if job.CPUBudgetSeconds != 10 {
				t.Fatalf("CPU budget = %v", job.CPUBudgetSeconds)
			}
			result := outcomes[next]
			next++
			return result, nil
		})}
	for _, name := range []string{"build example", "shard example:0", "shard example:1"} {
		if _, err := executor.Run(context.Background(), verifyexec.Job{Name: name}); err != nil {
			t.Fatal(err)
		}
	}
	if executor.shardCPU != 5.75 || executor.shardPeak != 700 {
		t.Fatalf("CPU=%v peak=%v", executor.shardCPU, executor.shardPeak)
	}
}
