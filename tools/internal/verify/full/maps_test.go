package full

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"tetra_language/tools/internal/verify"
	verifyexec "tetra_language/tools/internal/verify/exec"
	"tetra_language/tools/internal/verify/ledger"
	"tetra_language/tools/internal/verify/liveonly"
	"tetra_language/tools/internal/verify/proof"
)

func TestMapAggregateCPUBudgetStopsJobsAndMarksIncomplete(t *testing.T) {
	opts, plan, _, slots, maps := machineFixture(t)
	plan.Legs[len(plan.Legs)-1].CPUSeconds = 10
	raw, err := json.Marshal(plan)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(slots.lease.path, "scripts/ci/test-tiers.json"),
		raw, 0o600); err != nil {
		t.Fatal(err)
	}
	maps.mapJobs = 3
	base := &fakeExecutor{}
	executor := auditExecutor(func(ctx context.Context, job verifyexec.Job) (
		verifyexec.Outcome, error,
	) {
		if job.Name == "map job" {
			return verifyexec.Outcome{CPUSeconds: 6}, nil
		}
		return base.Run(ctx, job)
	})
	code, err := runPlan(context.Background(), opts, verify.Services{Executor: executor}, plan, raw)
	if code != 2 || err != nil || maps.accepted != 2 {
		t.Fatalf("code=%d err=%v accepted=%d", code, err, maps.accepted)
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
	leg := record.Legs[len(record.Legs)-1]
	if leg.Status != "incomplete" || leg.CPU != 12 ||
		!strings.Contains(leg.Detail, "12.000 seconds; ceiling 10.000") {
		t.Fatalf("map leg=%+v", leg)
	}
	receipt, err := ledger.ReadReceipt(dir)
	if err != nil || !strings.Contains(strings.Join(receipt.Warnings, "\n"), leg.Detail) {
		t.Fatalf("receipt=%+v err=%v", receipt, err)
	}
}

func TestMapBudgetLetsStartedJobsFinish(t *testing.T) {
	started := make(chan struct{}, 3)
	release := make(chan struct{})
	inner := auditExecutor(func(ctx context.Context, _ verifyexec.Job) (verifyexec.Outcome, error) {
		started <- struct{}{}
		<-release
		return verifyexec.Outcome{CPUSeconds: 5}, ctx.Err()
	})
	meter := &mapBudgetExecutor{inner: inner, ceiling: 5}
	done := make(chan error, 2)
	for i := 0; i < 2; i++ {
		go func() {
			_, err := meter.Run(context.Background(), verifyexec.Job{})
			done <- err
		}()
	}
	<-started
	<-started
	close(release)
	if err := <-done; err != nil {
		t.Fatal(err)
	}
	if err := <-done; err != nil {
		t.Fatal(err)
	}
	if cpu, err := meter.state(); cpu != 10 || err == nil {
		t.Fatalf("cpu=%v err=%v", cpu, err)
	}
	if _, err := meter.Run(context.Background(), verifyexec.Job{}); err == nil {
		t.Fatal("a new map job started beyond the budget")
	}
	select {
	case <-started:
		t.Fatal("a new map job reached the executor")
	default:
	}
}

func TestNormalizeMaps(t *testing.T) {
	const a, b = "./sample/TestA", "./sample/TestB"
	for _, tc := range []struct {
		name    string
		maps    []MapResult
		summary string
		bad     bool
	}{
		{"missing", nil, "0 of 2 complete", false},
		{"partial", []MapResult{{Test: a, Complete: true}}, "1 of 2 complete", false},
		{"incomplete", []MapResult{{Test: b, Reason: "unobserved"}}, "0 of 2 complete", false},
		{"duplicate", []MapResult{{Test: a, Complete: true}, {Test: a, Complete: true}}, "", true},
		{"unknown", []MapResult{{Test: "other", Complete: true}}, "", true},
		{"missing reason", []MapResult{{Test: a}}, "", true},
		{"complete with reason", []MapResult{{Test: a, Complete: true, Reason: "x"}}, "", true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got, err := normalizeMaps([]string{b, a}, tc.maps)
			if (err != nil) != tc.bad {
				t.Fatalf("maps=%+v err=%v", got, err)
			}
			if !tc.bad && (len(got) != 2 || got[0].Test != a || got[1].Test != b ||
				mapSummary(got) != tc.summary) {
				t.Fatalf("maps=%+v summary=%s", got, mapSummary(got))
			}
		})
	}
}

func TestFullRefusesUnwiredLiveOnlyBeforeJobs(t *testing.T) {
	opts, plan, _, slots, _ := machineFixture(t)
	plan.LiveOnly = []liveonly.Entry{{Package: "./sample", Test: "TestLive", Reason: "fixture",
		Inputs: []string{"sample/file"}}}
	raw, err := json.Marshal(plan)
	if err != nil {
		t.Fatal(err)
	}
	executor := &fakeExecutor{}
	code, err := runPlan(context.Background(), opts, verify.Services{Executor: executor}, plan, raw)
	if code != 4 || err != nil || slots.acquired != 0 || len(executor.jobs) != 0 ||
		!strings.Contains(opts.Output.(interface{ String() string }).String(), "live-only") {
		t.Fatalf("code=%d err=%v slots=%d jobs=%d", code, err, slots.acquired, len(executor.jobs))
	}
}

func TestMapLedgerReasonReportedSeparately(t *testing.T) {
	opts, plan, raw, _, collector := machineFixture(t)
	collector.results = []MapResult{{Test: "./sample/TestPass", Complete: true,
		LedgerReason: "entry ledger is empty"}}
	code, err := runPlan(context.Background(), opts, verify.Services{Executor: &fakeExecutor{}},
		plan, raw)
	if code != 0 || err != nil {
		t.Fatalf("code=%d err=%v", code, err)
	}
	output := opts.Output.(interface{ String() string }).String()
	if !strings.Contains(output, "maps: 1 of 1 complete") ||
		!strings.Contains(output, "entry ledger ./sample/TestPass: entry ledger is empty") {
		t.Fatalf("missing independent map or ledger report: %s", output)
	}
}

func TestMapLegRunsAfterPassingSuiteAndReportsBlockedSuite(t *testing.T) {
	for _, tc := range []struct {
		name, fail, status string
		calls              int
	}{
		{"passed", "", "passed", 1},
		{"failed suite", "first", "incomplete", 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			opts, plan, raw, _, maps := machineFixture(t)
			_, _ = runPlan(context.Background(), opts,
				verify.Services{Executor: &fakeExecutor{fail: tc.fail}}, plan, raw)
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
			last := record.Legs[len(record.Legs)-1]
			if maps.called != tc.calls || last.ID != "maps" || last.Status != tc.status {
				t.Fatalf("calls=%d leg=%+v", maps.called, last)
			}
		})
	}
}

func TestColdAnchorWithIncompleteMapsRunsFresh(t *testing.T) {
	for _, tc := range []struct {
		name    string
		maps    []MapResult
		reason  string
		wantErr bool
	}{
		{"incomplete", []MapResult{{Test: "./sample/TestPass", Reason: "unobserved reads"}},
			"unobserved reads", false},
		{"unreported", []MapResult{}, "collector did not report a map", false},
		{"threshold skip", []MapResult{{Test: "./sample/TestPass",
			Reason: "recording skipped: below 10 seconds"}}, "recording skipped: below 10 seconds", false},
		{"recording failed", []MapResult{{Test: "./sample/TestPass",
			Reason: "recording failed: tracer failed"}}, "recording failed: tracer failed", false},
		{"invalid", []MapResult{{Test: "./sample/TestPass"}}, "", true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			opts, plan, raw, _, maps := machineFixture(t)
			maps.results = tc.maps
			executor := &fakeExecutor{}
			code, err := runPlan(context.Background(), opts,
				verify.Services{Executor: executor}, plan, raw)
			if tc.wantErr {
				if code != 2 || err == nil {
					t.Fatalf("code=%d err=%v", code, err)
				}
				if _, err := os.Stat(filepath.Join(opts.AnchorDir, "1.json")); !errors.Is(err, os.ErrNotExist) {
					t.Fatalf("invalid report created anchor: %v", err)
				}
				return
			}
			if code != 0 || err != nil {
				t.Fatalf("cold code=%d err=%v", code, err)
			}
			anchor, err := latestAnchor(opts.AnchorDir, opts.RunDir, planDigest(raw))
			if err != nil || anchor.Maps != "0 of 1 complete" ||
				len(anchor.MapResults) != 1 || anchor.MapResults[0].Reason != tc.reason {
				t.Fatalf("anchor=%+v err=%v", anchor, err)
			}
			opts.Cold = false
			code, err = runPlan(context.Background(), opts,
				verify.Services{Executor: executor}, plan, raw)
			if code != 0 || err != nil {
				t.Fatalf("ordinary code=%d err=%v", code, err)
			}
			output := opts.Output.(interface{ String() string }).String()
			if !strings.Contains(output, "maps: 0 of 1 complete") ||
				!strings.Contains(output, "ran fresh: cold map incomplete: "+tc.reason) {
				t.Fatalf("missing map report: %s", output)
			}
			runs := 0
			for _, job := range executor.jobs {
				if job.Name == "go-tests" {
					runs++
				}
			}
			if runs != 2 {
				t.Fatalf("fresh test jobs=%d", runs)
			}
		})
	}
}

func TestColdAnchorCreatesDirectoryWithSeparateLock(t *testing.T) {
	opts, plan, raw, _, _ := machineFixture(t)
	opts.ColdLockDir = filepath.Join(opts.Root, "shared-lock")
	code, err := runPlan(context.Background(), opts,
		verify.Services{Executor: &fakeExecutor{}}, plan, raw)
	if code != 0 || err != nil {
		t.Fatalf("code=%d err=%v", code, err)
	}
	if _, err := latestAnchor(opts.AnchorDir, opts.RunDir, planDigest(raw)); err != nil {
		t.Fatalf("anchor was not published: %v", err)
	}
}

func TestProofDecisionControlsPartialColdMap(t *testing.T) {
	const id = "./sample/TestPass"
	for _, tc := range []struct {
		name string
		maps []MapResult
		want int
	}{
		{"legacy anchor", nil, 1},
		{"incomplete", []MapResult{{Test: id, Reason: "unobserved"}}, 1},
		{"complete", []MapResult{{Test: id, Complete: true}}, 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			opts, _, _, slots, _ := machineFixture(t)
			if err := os.MkdirAll(filepath.Join(slots.lease.path, "sample"), 0o700); err != nil {
				t.Fatal(err)
			}
			path := filepath.Join(slots.lease.path, "sample", "sample_test.go")
			if err := os.WriteFile(path, []byte("package sample\nfunc TestPass() {}\n"), 0o600); err != nil {
				t.Fatal(err)
			}
			bound := fixedBound{image: "image-1", anchorID: "1", anchorImage: "old-image",
				decisionAnchor: "1", complete: true, nativeKnown: true, enforced: true}
			opts.Proofs = fixedBinder{bound}
			anchor := anchorBody{Number: 1, Receipt: ledger.Receipt{Image: "old-image"},
				Tests: map[string]proof.AnchorTest{id: {Status: "passed"}}, MapResults: tc.maps,
				Legs: []legResult{{ID: "go", Tests: []ledger.Result{{ID: id, Status: "passed"}}}}}
			leg := inventoryLeg{ID: "go", Kind: "go", Class: "merge", CPUSeconds: 10,
				WallSeconds: 10, CommandLines: []string{"go test -json ./sample -count=1"}}
			plans, _, err := planProofs(context.Background(), opts, &fakeExecutor{}, "run",
				slots.lease, anchor, tierInventory{Legs: []inventoryLeg{leg}}, nil,
				AuditStore{Dir: filepath.Join(opts.Root, "audit")})
			if err != nil || len(plans["go"].omitted) != tc.want {
				t.Fatalf("plans=%+v err=%v", plans, err)
			}
		})
	}
}
