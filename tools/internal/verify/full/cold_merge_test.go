package full

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"tetra_language/tools/internal/verify"
	verifyexec "tetra_language/tools/internal/verify/exec"
	"tetra_language/tools/internal/verify/ledger"
)

func TestColdReplacesMergeOnlyForMatchingCommands(t *testing.T) {
	base := tierInventory{Legs: []inventoryLeg{
		{ID: "merge.go", Kind: "go", Class: "merge",
			CommandLines: []string{"go test -json ./... -timeout=45m"}},
		{ID: "cold.unsharded", Kind: "go", Class: "cold",
			CommandLines: []string{"go test -json ./... -timeout=120m"}},
	}}
	if !coldReplacesMerge(base) {
		t.Fatal("identical commands with the two required timeouts did not match")
	}
	base.Legs[1].CommandLines = []string{"go test -json ./other/... -timeout=120m"}
	if coldReplacesMerge(base) {
		t.Fatal("different package patterns matched")
	}
}

func TestColdMergeRequiresEveryPackageWithinDeadline(t *testing.T) {
	for _, tc := range []struct {
		name, events, reason string
	}{
		{"pass", `{"Action":"start","Package":"p"}` + "\n" +
			`{"Action":"pass","Package":"p","Elapsed":2699.9}`, ""},
		{"deadline", `{"Action":"start","Package":"slow"}` + "\n" +
			`{"Action":"pass","Package":"slow","Elapsed":2700}`, "slow exceeded 45 minutes"},
		{"unfinished", `{"Action":"start","Package":"stuck"}`, "stuck did not finish"},
		{"missing elapsed", `{"Action":"start","Package":"p"}` + "\n" +
			`{"Action":"pass","Package":"p"}`, "p has no valid duration"},
		{"no files", `{"Action":"start","Package":"p"}` + "\n" +
			`{"Action":"output","Package":"p","Output":"[no test files]"}` + "\n" +
			`{"Action":"skip","Package":"p"}`, ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			err := checkMergeTimeout(strings.NewReader(tc.events))
			if tc.reason == "" && err != nil ||
				tc.reason != "" && (err == nil || !strings.Contains(err.Error(), tc.reason)) {
				t.Fatalf("error=%v, want %q", err, tc.reason)
			}
		})
	}
}

func TestColdRunsOneUnshardedSuiteAndReportsShardResources(t *testing.T) {
	opts, plan, _, slots, maps := machineFixture(t)
	image := slots.lease.path
	if err := os.MkdirAll(filepath.Join(image, "sample"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(image, "sample", "sample_test.go"),
		[]byte("package sample\nfunc TestPass() {}\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	plan.Legs = []inventoryLeg{
		{ID: "merge.go", Kind: "go", Class: "merge", Validator: "none",
			CommandLines: []string{"go test -json ./sample -count=1 -timeout=45m"},
			CPUSeconds:   20, WallSeconds: 20},
		{ID: "cold.unsharded", Kind: "go", Class: "cold", Validator: "none",
			CommandLines: []string{"go test -json ./sample -count=1 -timeout=120m"},
			CPUSeconds:   20, WallSeconds: 20},
		{ID: "cold.sharded-historical-soaks", Kind: "sharded", Class: "cold",
			Patterns: []string{"./sample"}, CPUSeconds: 20, WallSeconds: 20,
			ShardLimits: &shardLimits{WallSeconds: 20, DefaultCPUSeconds: 20}},
		{ID: "maps", Kind: "maps", Class: "cold", CPUSeconds: 20, WallSeconds: 20},
	}
	raw, err := json.Marshal(plan)
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(image, "scripts/ci/test-tiers.json")
	if err := os.WriteFile(path, raw, 0o600); err != nil {
		t.Fatal(err)
	}
	base := &fakeExecutor{}
	var mu sync.Mutex
	counts := map[string]int{}
	executor := auditExecutor(func(ctx context.Context, job verifyexec.Job) (
		verifyexec.Outcome, error,
	) {
		mu.Lock()
		counts[job.Name]++
		mu.Unlock()
		switch {
		case job.Name == "cold.unsharded":
			for _, line := range []string{
				`{"Action":"start","Package":"tetra_language/sample"}`,
				`{"Action":"output","Package":"tetra_language/sample","Test":"TestPass",` +
					`"Output":"--- PASS: TestPass (0.00s)\n"}`,
				`{"Action":"pass","Package":"tetra_language/sample","Test":"TestPass"}`,
				`{"Action":"pass","Package":"tetra_language/sample","Elapsed":1}`,
			} {
				_, _ = fmt.Fprintln(job.Stdout, line)
			}
			return verifyexec.Outcome{}, nil
		case strings.HasPrefix(job.Name, "list tetra_language/sample"):
			_, err := fmt.Fprintln(job.Stdout, "TestPass")
			return verifyexec.Outcome{}, err
		case strings.HasPrefix(job.Name, "shard tetra_language/sample:"):
			_, _ = fmt.Fprintln(job.Stdout, `{"Action":"output","Test":"TestPass",`+
				`"Output":"--- PASS: TestPass (0.00s)\n"}`)
			_, _ = fmt.Fprintln(job.Stdout, `{"Action":"pass","Test":"TestPass","Elapsed":1}`)
			return verifyexec.Outcome{CPUSeconds: 4.25, MemoryPeakBytes: 1234}, nil
		default:
			return base.Run(ctx, job)
		}
	})
	code, err := runPlan(context.Background(), opts, verify.Services{Executor: executor}, plan, raw)
	if code != 0 || err != nil {
		t.Fatalf("code=%d err=%v", code, err)
	}
	if counts["merge.go"] != 0 || counts["cold.unsharded"] != 1 || maps.called != 1 {
		t.Fatalf("jobs=%v maps=%d", counts, maps.called)
	}
	runs, err := os.ReadDir(opts.RunDir)
	if err != nil || len(runs) != 1 {
		t.Fatalf("runs=%v err=%v", runs, err)
	}
	dir := filepath.Join(opts.RunDir, runs[0].Name())
	data, err := os.ReadFile(filepath.Join(dir, "full.json"))
	if err != nil {
		t.Fatal(err)
	}
	var record fullRecord
	if err := json.Unmarshal(data, &record); err != nil {
		t.Fatal(err)
	}
	if record.Legs[0].Status != "passed" || record.Legs[2].CPU != 4.25 ||
		record.Legs[2].Memory != 1234 || len(record.Legs[2].Shards) != 1 ||
		record.Legs[2].Shards[0].CPUSeconds != 4.25 || record.Legs[3].Status != "passed" {
		t.Fatalf("legs=%+v", record.Legs)
	}
	receipt, err := ledger.ReadReceipt(dir)
	if err != nil || !strings.Contains(strings.Join(receipt.Warnings, "\n"),
		"shard CPU 4.250 seconds; maximum shard memory 1234 bytes") {
		t.Fatalf("receipt=%+v err=%v", receipt, err)
	}
}
