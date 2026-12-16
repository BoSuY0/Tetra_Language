package full

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"tetra_language/tools/internal/verify"
	verifyexec "tetra_language/tools/internal/verify/exec"
	"tetra_language/tools/internal/verify/ledger"
	"tetra_language/tools/internal/verify/proof"
	"tetra_language/tools/internal/verify/skips"
)

func TestApprovedSkipChecksReasonAndJobEnvironment(t *testing.T) {
	entry := skips.Entry{Package: "./p", Test: "TestSkipped/sub", Reason: "fixture unavailable",
		When: skips.Condition{Kind: "env_unset", Names: []string{"FIXTURE"}}}
	for _, tc := range []struct {
		name, message, test string
		env                 []string
		want                string
	}{
		{"approved", "fixture unavailable", "TestSkipped/sub", nil, "passed"},
		{"condition false", "fixture unavailable", "TestSkipped/sub",
			[]string{"FIXTURE=x"}, "incomplete"},
		{"reason differs", "another reason", "TestSkipped/sub", nil, "incomplete"},
		{"name differs", "fixture unavailable", "TestSkipped/other", nil, "incomplete"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			leg := inventoryLeg{ID: "test", Kind: "go", Validator: "none", CPUSeconds: 10,
				WallSeconds: 10, CommandLines: []string{"true"}, ApprovedSkips: []skips.Entry{entry}}
			executor := auditExecutor(func(_ context.Context, job verifyexec.Job) (
				verifyexec.Outcome, error,
			) {
				encoder := json.NewEncoder(job.Stdout)
				for _, event := range []goEvent{
					{Action: "output", Package: "tetra_language/p", Test: tc.test,
						Output: "    fixture_test.go:12: " + tc.message + "\n"},
					{Action: "output", Package: "tetra_language/p", Test: tc.test,
						Output: "--- SKIP: " + tc.test + " (0.00s)\n"},
					{Action: "skip", Package: "tetra_language/p", Test: tc.test},
					{Action: "pass", Package: "tetra_language/p"},
				} {
					_ = encoder.Encode(event)
				}
				return verifyexec.Outcome{}, nil
			})
			dir := t.TempDir()
			result, tests, err := runLeg(context.Background(), executor, "run", dir, dir, dir,
				tc.env, leg)
			if err != nil || result.Status != tc.want || len(tests) != 1 {
				t.Fatalf("result=%+v tests=%+v err=%v", result, tests, err)
			}
			if tc.want == "passed" && (tests[0].Status != "approved-skip" ||
				tests[0].Detail != "fixture unavailable (env_unset: FIXTURE empty)") {
				t.Fatalf("approved result=%+v", tests[0])
			}
		})
	}
}

func TestApprovedSkipIsRecordedWithoutProvingParent(t *testing.T) {
	opts, plan, _, slots, _ := machineFixture(t)
	plan.ApprovedSkips = []skips.Entry{{Package: "./sample", Test: "TestPass/display",
		Reason: "display unavailable", When: skips.Condition{Kind: "no_wayland"}}}
	raw, err := json.Marshal(plan)
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(slots.lease.path, "scripts/ci/test-tiers.json")
	if err := os.WriteFile(path, raw, 0o600); err != nil {
		t.Fatal(err)
	}
	base := &fakeExecutor{}
	executor := auditExecutor(func(ctx context.Context, job verifyexec.Job) (
		verifyexec.Outcome, error,
	) {
		if job.Name != "go-tests" {
			return base.Run(ctx, job)
		}
		encoder := json.NewEncoder(job.Stdout)
		for _, event := range []goEvent{
			{Action: "output", Package: "tetra_language/sample", Test: "TestPass/display",
				Output: "    fixture_test.go:12: display unavailable\n"},
			{Action: "output", Package: "tetra_language/sample", Test: "TestPass/display",
				Output: "--- SKIP: TestPass/display (0.00s)\n"},
			{Action: "skip", Package: "tetra_language/sample", Test: "TestPass/display"},
			{Action: "output", Package: "tetra_language/sample", Test: "TestPass",
				Output: "--- PASS: TestPass (0.00s)\n"},
			{Action: "pass", Package: "tetra_language/sample", Test: "TestPass"},
			{Action: "pass", Package: "tetra_language/sample"},
		} {
			_ = encoder.Encode(event)
		}
		return verifyexec.Outcome{}, nil
	})
	opts.BaseEnvironment = []string{"PATH=/bin"}
	code, err := runPlan(context.Background(), opts, verify.Services{Executor: executor}, plan, raw)
	if code != 0 || err != nil {
		t.Fatalf("code=%d err=%v", code, err)
	}
	anchor, err := latestAnchor(opts.AnchorDir, opts.RunDir, planDigest(raw))
	if err != nil || anchor.Tests["./sample/TestPass"].Status != "skipped" ||
		anchor.Tests["./sample/TestPass/display"].Status != "skipped" {
		t.Fatalf("anchor=%+v err=%v", anchor, err)
	}
	if err := verifyAnchorPlan(anchor, plan); err != nil {
		t.Fatal(err)
	}
	// The receipt names the approved skip itself; the ledger checks it against the leg output.
	stored, err := ledger.ReadReceipt(filepath.Join(opts.RunDir, anchor.Receipt.Run))
	if err != nil || stored.Status != "passed" {
		t.Fatalf("stored receipt=%+v err=%v", stored, err)
	}
	statuses := map[string]ledger.Result{}
	for _, result := range stored.Results {
		statuses[result.ID] = result
	}
	skip := statuses["./sample/TestPass/display"]
	if skip.Status != "approved-skip" || skip.Proof != "" ||
		!strings.HasPrefix(skip.Detail, "display unavailable (no_wayland: ") ||
		statuses["./sample/TestPass"].Status != "passed" {
		t.Fatalf("receipt results=%+v", stored.Results)
	}
	// Proof sources are the "passed" anchor tests. An anchor that calls the approved skip, or the
	// test that contains it, a pass is refused even with a matching checksum.
	for _, id := range []string{"./sample/TestPass/display", "./sample/TestPass"} {
		forged := anchor
		forged.Tests = map[string]proof.AnchorTest{}
		for name, test := range anchor.Tests {
			forged.Tests[name] = test
		}
		forged.Tests[id] = proof.AnchorTest{Status: "passed"}
		sum, err := checksum(forged)
		if err != nil {
			t.Fatal(err)
		}
		data, err := json.Marshal(anchorFile{Body: forged, Checksum: sum})
		if err != nil {
			t.Fatal(err)
		}
		name := filepath.Join(opts.AnchorDir, fmt.Sprintf("%d.json", anchor.Number))
		if err := os.WriteFile(name, data, 0o600); err != nil {
			t.Fatal(err)
		}
		_, err = latestAnchor(opts.AnchorDir, opts.RunDir, planDigest(raw))
		if err == nil || !strings.Contains(err.Error(), "no fresh passing result for "+id) {
			t.Fatalf("forged pass for %s: %v", id, err)
		}
	}
	if !strings.Contains(strings.Join(anchor.Receipt.Warnings, "\n"),
		"approved skip ./sample/TestPass/display: display unavailable (no_wayland:") {
		t.Fatalf("warnings=%v", anchor.Receipt.Warnings)
	}
}

func TestUnapprovedSkipMakesGoLegIncomplete(t *testing.T) {
	leg := inventoryLeg{ID: "cold.test", Kind: "go", CommandLines: []string{"true"},
		CPUSeconds: 10, WallSeconds: 10, Validator: "none"}
	executor := auditExecutor(func(_ context.Context, job verifyexec.Job) (verifyexec.Outcome, error) {
		for _, line := range []string{
			`{"Action":"start","Package":"tetra_language/p"}`,
			`{"Action":"run","Package":"tetra_language/p","Test":"TestSkipped"}`,
			`{"Action":"output","Package":"tetra_language/p","Test":"TestSkipped",` +
				`"Output":"--- SKIP: TestSkipped (0.00s)\n"}`,
			`{"Action":"skip","Package":"tetra_language/p","Test":"TestSkipped"}`,
			`{"Action":"pass","Package":"tetra_language/p","Elapsed":0.1}`,
		} {
			if _, err := fmt.Fprintln(job.Stdout, line); err != nil {
				return verifyexec.Outcome{}, err
			}
		}
		return verifyexec.Outcome{}, nil
	})
	dir := t.TempDir()
	result, tests, err := runLeg(context.Background(), executor, "run", dir, dir, dir, nil, leg)
	if err != nil || result.Status != "incomplete" || len(tests) != 1 ||
		tests[0].Status != "skipped" || !strings.Contains(result.Detail, "./p/TestSkipped") {
		t.Fatalf("result=%+v tests=%+v err=%v", result, tests, err)
	}
}

func TestLegRecordsWhatItsExecutorBound(t *testing.T) {
	bound := []string{"TETRA_VERIFY_CODEGRAPH_COPY=/image/.cache/codegraph-run-1",
		"codegraph_copy_digest=sha256:" + strings.Repeat("ab", 32)}
	for _, tc := range []struct {
		name   string
		refuse error
		status string
	}{{"passing leg", nil, "passed"}, {"refused leg", errors.New("copy differs"), "incomplete"}} {
		t.Run(tc.name, func(t *testing.T) {
			leg := inventoryLeg{ID: "merge.knowledge-graph-baseline", Kind: "command",
				CommandLines: []string{"true"}, CPUSeconds: 10, WallSeconds: 10, Validator: "none"}
			executor := auditExecutor(func(context.Context, verifyexec.Job) (
				verifyexec.Outcome, error,
			) {
				if tc.refuse != nil {
					return verifyexec.Outcome{}, tc.refuse
				}
				return verifyexec.Outcome{Bound: bound}, nil
			})
			dir := t.TempDir()
			result, _, err := runLeg(context.Background(), executor, "run", dir, dir, dir, nil, leg)
			if (err != nil) != (tc.refuse != nil) || result.Status != tc.status {
				t.Fatalf("result=%+v err=%v", result, err)
			}
			if tc.refuse == nil && strings.Join(result.Environment, "\n") != strings.Join(bound, "\n") {
				t.Fatalf("leg environment = %v", result.Environment)
			}
			if tc.refuse != nil && (len(result.Environment) != 0 ||
				!strings.Contains(result.Detail, "copy differs")) {
				t.Fatalf("refused leg: %+v", result)
			}
		})
	}
}

func TestUnapprovedSkipIsNamedInReadableIncompleteReceipt(t *testing.T) {
	opts, plan, raw, _, maps := machineFixture(t)
	base := &fakeExecutor{}
	executor := auditExecutor(func(ctx context.Context, job verifyexec.Job) (
		verifyexec.Outcome, error,
	) {
		if job.Name != "go-tests" {
			return base.Run(ctx, job)
		}
		for _, line := range []string{
			`{"Action":"output","Package":"tetra_language/sample","Test":"TestPass",` +
				`"Output":"--- SKIP: TestPass (0.00s)\n"}`,
			`{"Action":"skip","Package":"tetra_language/sample","Test":"TestPass"}`,
			`{"Action":"pass","Package":"tetra_language/sample"}`,
		} {
			_, _ = fmt.Fprintln(job.Stdout, line)
		}
		return verifyexec.Outcome{}, nil
	})
	code, err := runPlan(context.Background(), opts, verify.Services{Executor: executor}, plan, raw)
	if code != 2 || err != nil || maps.called != 0 {
		t.Fatalf("code=%d err=%v maps=%d", code, err, maps.called)
	}
	runs, err := os.ReadDir(opts.RunDir)
	if err != nil || len(runs) != 1 {
		t.Fatalf("runs=%v err=%v", runs, err)
	}
	receipt, err := ledger.ReadReceipt(filepath.Join(opts.RunDir, runs[0].Name()))
	if err != nil || receipt.Status != "incomplete" || len(receipt.Results) != 1 ||
		receipt.Results[0].ID != "./sample/TestPass" ||
		!strings.Contains(strings.Join(receipt.Warnings, "\n"), "unapproved skip") {
		t.Fatalf("receipt=%+v err=%v", receipt, err)
	}
}

func TestApprovedSkipInventoryRequiresExactNamesAndConditions(t *testing.T) {
	_, inventory := readTestInventory(t)
	if err := skips.Validate(inventory.ApprovedSkips); err != nil {
		t.Fatal(err)
	}
	for i := 1; i <= 4; i++ {
		name := fmt.Sprintf("TestSurfacePersistentKernelPresenterBuildsWithClosedRegistry"+
			"AndRunsLinuxX64/lanes-%d/display", i)
		found := skips.Match(inventory.ApprovedSkips, "./compiler/driver", name,
			"real Linux Wayland target unavailable")
		if len(found) != 1 || found[0].When.Kind != "no_wayland" {
			t.Fatalf("missing lane %d: %+v", i, found)
		}
	}
	name := "TestNewSurfaceAppGeneratesSurface2Studio/display"
	if len(skips.Match(inventory.ApprovedSkips, "./cli/internal/cmd", name,
		"real Linux Wayland target unavailable")) == 0 {
		t.Fatal("missing studio display skip")
	}
	for _, rule := range inventory.ApprovedSkips {
		if rule.Package == "./compiler" || rule.Package == "./cli/cmd/tetra" {
			t.Fatalf("obsolete skip owner: %+v", rule)
		}
	}
}
