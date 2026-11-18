package full

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"tetra_language/tools/internal/verify"
	verifyexec "tetra_language/tools/internal/verify/exec"
)

func TestLanesRunTogetherAndOneFailureStopsTheRest(t *testing.T) {
	lanes := [][]inventoryLeg{{{ID: "suite"}}, {{ID: "a"}, {ID: "b"}}}
	started := make(chan struct{})
	run := func(ctx context.Context, leg inventoryLeg) legOutcome {
		switch leg.ID {
		case "suite":
			close(started)
			<-ctx.Done()
			return legOutcome{err: ctx.Err(), result: legResult{ID: leg.ID, Status: "incomplete"}}
		case "a":
			select {
			case <-started:
			case <-time.After(10 * time.Second):
				t.Error("the suite did not start beside the first leg")
			}
			return legOutcome{err: errors.New("leg a broke"),
				result: legResult{ID: leg.ID, Status: "incomplete"}}
		}
		t.Errorf("leg %s started after a failure", leg.ID)
		return legOutcome{}
	}
	l := startLanes(context.Background(), lanes, run)
	defer l.stop()
	for _, id := range []string{"a", "suite", "b"} {
		outcome := l.take(id)
		if outcome.err == nil || outcome.err.Error() != "leg a broke" ||
			outcome.result.Status != "incomplete" {
			t.Fatalf("leg %s: %+v", id, outcome)
		}
	}
}

// onePassFixture is a plan with one command leg before a sharded suite. The
// command job ends only after a shard job has started, so the run can finish
// only when the two lanes run at the same time.
func onePassFixture(t *testing.T, cases []string) (Options, tierInventory, []byte, *fakeMaps,
	verifyexec.Executor, map[string]time.Duration) {
	t.Helper()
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
		{ID: "first", Kind: "command", Class: "merge", CommandLines: []string{"true"},
			CPUSeconds: 20, WallSeconds: 20, Validator: "none"},
		{ID: "suite", Kind: "sharded", Class: "cold", Patterns: []string{"./sample"},
			Cases: cases, CPUSeconds: 20, WallSeconds: 300,
			ShardLimits: &shardLimits{WallSeconds: 20, DefaultCPUSeconds: 20, MaxJobs: 12,
				CompilerSlots: 3, LightRSSMiB: 700}},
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
	var once sync.Once
	budgets := map[string]time.Duration{}
	shard := make(chan struct{})
	executor := auditExecutor(func(ctx context.Context, job verifyexec.Job) (
		verifyexec.Outcome, error,
	) {
		if deadline, ok := ctx.Deadline(); ok {
			mu.Lock()
			budgets[strings.Fields(job.Name)[0]] = time.Until(deadline)
			mu.Unlock()
		}
		switch {
		case job.Name == "first":
			select {
			case <-shard:
				return verifyexec.Outcome{}, nil
			case <-time.After(20 * time.Second):
				return verifyexec.Outcome{}, errors.New("the suite did not run beside this leg")
			}
		case strings.HasPrefix(job.Name, "list tetra_language/sample"):
			_, err := fmt.Fprintln(job.Stdout, "TestPass")
			return verifyexec.Outcome{}, err
		case strings.HasPrefix(job.Name, "shard tetra_language/sample:"):
			once.Do(func() { close(shard) })
			_, _ = fmt.Fprintln(job.Stdout, `{"Action":"output","Test":"TestPass",`+
				`"Output":"--- PASS: TestPass (0.00s)\n"}`)
			_, _ = fmt.Fprintln(job.Stdout, `{"Action":"pass","Test":"TestPass","Elapsed":1}`)
			return verifyexec.Outcome{CPUSeconds: 1, MemoryPeakBytes: 1}, nil
		default:
			return base.Run(ctx, job)
		}
	})
	return opts, plan, raw, maps, executor, budgets
}

func readOnlyRecord(t *testing.T, opts Options) fullRecord {
	t.Helper()
	runs, err := os.ReadDir(opts.RunDir)
	if err != nil || len(runs) != 1 {
		t.Fatalf("runs=%v err=%v", runs, err)
	}
	data, err := os.ReadFile(filepath.Join(opts.RunDir, runs[0].Name(), "full.json"))
	if err != nil {
		t.Fatal(err)
	}
	var record fullRecord
	if err := json.Unmarshal(data, &record); err != nil {
		t.Fatal(err)
	}
	return record
}

func TestOnePassRunsSuiteBesideOtherLegsAndLeavesMapsOut(t *testing.T) {
	opts, plan, raw, maps, executor, budgets := onePassFixture(t, []string{"./sample/TestPass"})
	opts.SkipMaps = true
	code, err := runPlan(context.Background(), opts, verify.Services{Executor: executor}, plan, raw)
	if code != 0 || err != nil || maps.called != 0 {
		t.Fatalf("code=%d err=%v maps=%d output=%s", code, err, maps.called, opts.Output)
	}
	// A leg beside the suite may wait for a slot for as long as the suite may run.
	if first := budgets["first"]; first > 320*time.Second || first < 310*time.Second {
		t.Fatalf("first leg may run for %v; want its own 20 s plus the suite's 300 s", first)
	}
	record := readOnlyRecord(t, opts)
	if len(record.Legs) != 3 || record.Legs[0].Status != "passed" ||
		record.Legs[1].Status != "passed" || record.Legs[2].Status != "passed" ||
		!strings.Contains(record.Legs[2].Detail, "not collected") {
		t.Fatalf("legs=%+v", record.Legs)
	}
	if !strings.Contains(opts.Output.(*bytes.Buffer).String(), "verify full --maps") {
		t.Fatalf("the missing maps were not disclosed: %s", opts.Output)
	}
}

func TestOnePassRequiresEveryListedCase(t *testing.T) {
	opts, plan, raw, _, executor, _ := onePassFixture(t,
		[]string{"./sample/TestPass", "./sample/TestSoak/2M"})
	opts.SkipMaps = true
	code, err := runPlan(context.Background(), opts, verify.Services{Executor: executor}, plan, raw)
	if code == 0 || err != nil {
		t.Fatalf("code=%d err=%v", code, err)
	}
	record := readOnlyRecord(t, opts)
	if record.Legs[1].Status != "failed" ||
		!strings.Contains(record.Legs[1].Detail, "./sample/TestSoak/2M") ||
		strings.Contains(record.Legs[1].Detail, "TestPass,") {
		t.Fatalf("suite leg=%+v", record.Legs[1])
	}
	if entries, _ := os.ReadDir(opts.AnchorDir); len(entries) != 0 {
		for _, entry := range entries {
			if strings.HasSuffix(entry.Name(), ".json") {
				t.Fatalf("an anchor was written: %v", entries)
			}
		}
	}
}

func TestShardParallelismIsBounded(t *testing.T) {
	for _, tc := range []struct {
		name   string
		limits shardLimits
		ok     bool
	}{
		{"default", shardLimits{}, true},
		{"twelve jobs with three compiler slots", shardLimits{MaxJobs: 12, CompilerSlots: 3,
			LightRSSMiB: 700}, true},
		{"four compiler slots", shardLimits{MaxJobs: 12, CompilerSlots: 4}, false},
		{"many jobs without a compiler bound", shardLimits{MaxJobs: 12}, false},
		{"light jobs without a compiler bound", shardLimits{LightRSSMiB: 700}, false},
		{"more slots than jobs", shardLimits{MaxJobs: 2, CompilerSlots: 3}, false},
		{"too many jobs", shardLimits{MaxJobs: 17, CompilerSlots: 3}, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			tc.limits.WallSeconds, tc.limits.DefaultCPUSeconds = 20, 20
			plan := tierInventory{State: "complete", Legs: []inventoryLeg{
				{ID: "suite", Kind: "sharded", Class: "cold", Patterns: []string{"./sample"},
					CPUSeconds: 20, WallSeconds: 20, ShardLimits: &tc.limits},
				{ID: "maps", Kind: "maps", Class: "cold", CPUSeconds: 20, WallSeconds: 20},
			}}
			err := validatePlan(plan)
			if tc.ok && err != nil ||
				!tc.ok && (err == nil || !strings.Contains(err.Error(), "shard parallelism")) {
				t.Fatalf("error=%v", err)
			}
		})
	}
}

func TestColdRunAboveTheEstimateLimitNeedsConsent(t *testing.T) {
	root := t.TempDir()
	if err := os.MkdirAll(filepath.Join(root, "scripts/ci"), 0o700); err != nil {
		t.Fatal(err)
	}
	inventory := `{"cold_estimate":"long plan","cold_overhead_wall_seconds":100,"legs":[` +
		`{"id":"suite","kind":"sharded","class":"cold","expected_wall_seconds":3300,` +
		`"expected_cpu_seconds":10,"wall_seconds":4950},` +
		`{"id":"other","kind":"command","class":"cold","expected_wall_seconds":20,` +
		`"expected_cpu_seconds":10,"wall_seconds":30}]}`
	if err := os.WriteFile(filepath.Join(root, "scripts/ci/test-tiers.json"),
		[]byte(inventory), 0o600); err != nil {
		t.Fatal(err)
	}
	for _, mutants := range []bool{false, true} {
		var output bytes.Buffer
		slots := &observingColdSlots{output: &output}
		opts := Options{Cold: true, Mutants: mutants, SkipMaps: true, Root: root, Output: &output,
			Slots: slots}
		code, err := Run(context.Background(), opts, verify.Services{Executor: forbiddenExecutor{}})
		if code != 4 || err != nil || !slots.deadline.IsZero() ||
			!strings.HasPrefix(output.String(), "Cold run estimate: long plan; 3400 wall s") ||
			!strings.Contains(output.String(), "is above the 55 min limit") ||
			!strings.Contains(output.String(), "--allow-long") {
			t.Fatalf("mutants=%t code=%d err=%v output=%q", mutants, code, err, output.String())
		}
	}
	var output bytes.Buffer
	slots := &observingColdSlots{output: &output}
	base := t.TempDir()
	opts := Options{Cold: true, AllowLong: true, SkipMaps: true, Root: root, Output: &output,
		Slots: slots, AnchorDir: filepath.Join(base, "anchors"), RunDir: filepath.Join(base, "runs"),
		Maps: &fakeMaps{}, VerifyImage: func(context.Context, SlotLease) error { return nil }}
	_, _ = Run(context.Background(), opts, verify.Services{Executor: forbiddenExecutor{}})
	if strings.Contains(output.String(), "is above the 55 min limit") {
		t.Fatalf("an allowed long run was refused: %q", output.String())
	}
	// An allowed long run keeps the 1.5x ratio: 1.5 x 3,400 s = 85 min.
	if !slots.deadline.IsZero() {
		if remaining := time.Until(slots.deadline); remaining > 85*time.Minute ||
			remaining < 84*time.Minute {
			t.Fatalf("deadline after %v; want about 85 min", remaining)
		}
	}
}

func TestLightShardOverTheLightLimitIsAWarning(t *testing.T) {
	leg := inventoryLeg{ID: "suite", ShardLimits: &shardLimits{LightRSSMiB: 700}}
	shards := []shardTiming{
		{Package: "p/light", Index: 0, MemoryPeak: 699 << 20, Light: true},
		{Package: "p/light", Index: 1, MemoryPeak: 900 << 20, Light: true},
		{Package: "p/slot", Index: 0, MemoryPeak: 4096 << 20},
	}
	want := "suite: 1 light shards used more than the 700 MiB light limit: p/light:1 (900 MiB)"
	if got := lightOverLimit(leg, shards); got != want {
		t.Fatalf("warning = %q; want %q", got, want)
	}
	if got := lightOverLimit(leg, shards[:1]); got != "" {
		t.Fatalf("warning = %q for a shard under the limit", got)
	}
	if got := lightOverLimit(inventoryLeg{ID: "suite"}, shards); got != "" {
		t.Fatalf("warning = %q without a light limit", got)
	}
}
