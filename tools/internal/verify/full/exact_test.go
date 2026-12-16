package full

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"tetra_language/tools/internal/goshard"
	"tetra_language/tools/internal/verify"
	verifyexec "tetra_language/tools/internal/verify/exec"
	"tetra_language/tools/internal/verify/ledger"
	"tetra_language/tools/internal/verify/liveonly"
)

func TestExactColdRefusesUnresolvedProfile(t *testing.T) {
	source, inventory := readTestInventory(t)
	root := t.TempDir()
	var output bytes.Buffer
	_, original, err := loadExactProfile(source, inventory)
	if err != nil {
		t.Fatalf("load exact inventory: %v", err)
	}
	quickScript := []byte("#!/bin/sh\nexit 0\n")
	inventory.QuickScriptSHA256 = fmt.Sprintf("%x", sha256.Sum256(quickScript))
	for _, name := range []string{"scripts/ci/test-tiers.json", inventory.Script,
		inventory.QuickScript, exactProfilePath} {
		path := filepath.Join(root, name)
		var raw []byte
		switch name {
		case "scripts/ci/test-tiers.json":
			raw, err = json.Marshal(inventory)
		case inventory.QuickScript:
			raw = quickScript
		case exactProfilePath:
			var profile map[string]json.RawMessage
			if err := json.Unmarshal(original, &profile); err != nil {
				t.Fatal(err)
			}
			profile["unresolved"] = json.RawMessage(`["fixture is missing an applicable Linux profile"]`)
			raw, err = json.Marshal(profile)
		default:
			raw, err = os.ReadFile(filepath.Join(source, name))
		}
		if err != nil {
			t.Fatal(err)
		}
		if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, raw, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	opts := Options{Root: root, Cold: true, SkipMaps: true, Output: &output,
		ExactCold: &ExactColdOptions{Started: time.Now(), Slots: 8}}
	code, err := Run(context.Background(), opts, verify.Services{Executor: forbiddenExecutor{}})
	if err != nil || code != 4 || !strings.Contains(output.String(), "unresolved exact profile") {
		t.Fatalf("exact refuse code=%d err=%v output=%s", code, err, &output)
	}
}

func TestExactColdReconcileRetainsEveryRequiredResult(t *testing.T) {
	root, inventory := readTestInventory(t)
	profile, _, err := loadExactProfile(root, inventory)
	if err != nil {
		t.Fatal(err)
	}
	fixture := func() map[string]exactTerminal {
		tests := make(map[string]exactTerminal)
		passed := exactTerminal{outcome: "pass"}
		for name, count := range profile.Samples {
			tests[name] = exactTerminal{"pass", count}
		}
		for name, length := range profile.Unicode {
			tests[name] = passed
			tests[name+"/failure-status"] = passed
			for start := 0; start < length; start += 4096 {
				batch := fmt.Sprintf("%s/%05d-%05d", name, start, min(length, start+4096)-1)
				tests[batch] = passed
			}
		}
		for _, name := range profile.Controls {
			tests[name] = passed
		}
		return tests
	}
	if err := profile.reconcile(fixture()); err != nil {
		t.Fatal(err)
	}
	memory, unicode := "", ""
	for name := range profile.Samples {
		memory = name
		break
	}
	for name := range profile.Unicode {
		unicode = name
		break
	}
	for _, tc := range []struct {
		name string
		id   string
		add  *exactTerminal
	}{
		{"missing sample leaf", memory, nil},
		{"reduced sample count", memory, &exactTerminal{"pass", profile.Samples[memory] - 1}},
		{"unexpected sample leaf", memory + "extra", &exactTerminal{"pass", 1}},
		{"missing Unicode range", unicode + "/00000-04095", nil},
		{"overlapping Unicode range", unicode + "/00100-00255", &exactTerminal{outcome: "pass"}},
		{"missing Unicode failure control", unicode + "/failure-status", nil},
		{"skipped cap failure control", profile.Controls[0], &exactTerminal{outcome: "skip"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			tests := fixture()
			if tc.add == nil {
				delete(tests, tc.id)
			} else {
				tests[tc.id] = *tc.add
			}
			if err := profile.reconcile(tests); err == nil {
				t.Fatal("incomplete exact evidence passed")
			}
		})
	}
}

func TestExactColdExternalMustComeFromEnumerationAndPassLive(t *testing.T) {
	const pkg = "tetra_language/tools/example"
	const id = "./tools/example/TestLive"
	root := t.TempDir()
	listed := map[string][]string{pkg: {"TestLive", "TestOther"}, "tetra_language": {"TestRoot"}}
	data, err := json.Marshal(map[string]any{
		"schema": "tetra.test.go-shard.tests.v1", "packages": listed,
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "tests.json"), data, 0o600); err != nil {
		t.Fatal(err)
	}
	packages := map[string]bool{pkg: true, "tetra_language": true}
	terminal := map[string]exactTerminal{
		"./TestRoot":                {outcome: "pass"},
		"./tools/example/TestOther": {outcome: "pass"},
	}
	external := map[string][]string{pkg: {"TestLive"}}
	if err := checkExactRoster(root, packages, terminal, external); err != nil {
		t.Fatal(err)
	}
	if got, err := canonicalTest("tetra_language", "TestRoot"); got != "./TestRoot" || err != nil {
		t.Fatalf("root test ID: %q %v", got, err)
	}
	terminal[id] = exactTerminal{outcome: "pass"}
	if err := checkExactRoster(root, packages, terminal, external); err == nil {
		t.Fatal("live-only case executed in shards")
	}
	delete(terminal, id)
	delete(terminal, "./TestRoot")
	if err := checkExactRoster(root, packages, terminal, external); err == nil {
		t.Fatal("missing root test was not detected")
	}
	disposition := exactExternalTest{id, "required_live"}
	if !sameExternalTests([]exactExternalTest{disposition}, []string{id}) ||
		sameExternalTests([]exactExternalTest{{id, "pass"}}, []string{id}) ||
		sameExternalTests([]exactExternalTest{disposition, disposition}, []string{id, "other"}) {
		t.Fatal("external disposition did not match exactly")
	}
	entries := []liveonly.Entry{{Package: "./tools/example", Test: "TestLive"}}
	pass := ledger.Result{ID: id, Status: "passed"}
	if err := requireExactLive(entries, []ledger.Result{pass}); err != nil {
		t.Fatal(err)
	}
	for _, bad := range [][]ledger.Result{
		nil, {pass, pass}, {{ID: id, Status: "approved-skip"}}, {{ID: id + "/child", Status: "passed"}},
	} {
		if err := requireExactLive(entries, bad); err == nil {
			t.Fatalf("invalid live evidence passed: %+v", bad)
		}
	}
}

func TestExactColdRejectsDuplicateGoTerminal(t *testing.T) {
	const pkg = "tetra_language/tools/example"
	const name = "TestLive"
	var stream bytes.Buffer
	out := json.NewEncoder(&stream)
	for _, event := range []goEvent{
		{Package: pkg, Action: "start"},
		{Package: pkg, Test: name, Action: "run"},
		{Package: pkg, Test: name, Action: "output", Output: "--- PASS: TestLive (0.00s)"},
		{Package: pkg, Test: name, Action: "pass"},
		{Package: pkg, Test: name, Action: "pass"},
		{Package: pkg, Action: "pass"},
	} {
		if err := out.Encode(event); err != nil {
			t.Fatal(err)
		}
	}
	_, err := parseGoLogWithPolicy(&stream, []string{"./tools/example/TestLive"}, true)
	if err == nil || !strings.Contains(err.Error(), "duplicate exact terminal") {
		t.Fatalf("duplicate receipt evidence not rejected: %v", err)
	}
}

type exactSwapFixture verifyexec.Outcome

func (e exactSwapFixture) Run(_ context.Context, job verifyexec.Job) (verifyexec.Outcome, error) {
	if !job.NoSwap {
		return verifyexec.Outcome{}, fmt.Errorf("job was not protected against swap")
	}
	return verifyexec.Outcome(e), nil
}

func TestExactColdRejectsUnmeasuredOrUnsafeAdmission(t *testing.T) {
	job := verifyexec.Job{Name: "control", RunKey: "run", ExactLane: "quiet-0",
		CompilerWeight: 1, MemoryMiB: 256, CPUBudgetSeconds: 60}
	for _, out := range []verifyexec.Outcome{
		{}, {SwapAccounted: true, SwapInPages: 1}, {SwapAccounted: true, SwapOutPages: 1},
		{SwapAccounted: true},
	} {
		executor := exactNoSwap{exactSwapFixture(out)}
		if _, err := executor.Run(context.Background(), job); err == nil {
			t.Fatalf("unsafe scope passed: %+v", out)
		}
	}
	scoped := verifyexec.Outcome{SwapAccounted: true,
		Exact: &verifyexec.ExactScope{Cgroup: "/scope/job", Removed: true,
			EffectiveCPUs: "0", ReservedCPUs: "0,1",
			SwapEvents: map[string]uint64{"max": 0, "high": 0, "fail": 0}},
		ExactMeter: &verifyexec.ExactMeterReceipt{Job: job.Name, RunKey: job.RunKey,
			Lane: job.ExactLane, Phase: "quiet", Admitted: 1, Released: 2,
			Weight: 1, MemoryHintBytes: 256 << 20, JobCPUCapUsec: 60000000}}
	executor := exactNoSwap{exactSwapFixture(scoped)}
	if _, err := executor.Run(context.Background(), job); err != nil {
		t.Fatal(err)
	}
	scoped.ExactMeter.MemoryHintBytes--
	if _, err := executor.Run(context.Background(), job); err == nil {
		t.Fatal("the meter dropped part of the memory reservation")
	}
	digest := strings.Repeat("a", 64)
	valid := ExactAdmissionEvidence{Complete: true, CompilerPeak: 4, ScopeLedgerSHA256: digest,
		CompilerLedgerSHA256: digest, CompilerInventorySHA256: digest}
	if err := valid.validate(); err != nil {
		t.Fatal(err)
	}
	for _, evidence := range []ExactAdmissionEvidence{
		{CompilerPeak: 4},
		{Complete: true, CompilerPeak: 5},
		{Complete: true, CompilerPeak: 4, CPULeaks: 1},
		{Complete: true, CompilerPeak: 4, SwapPages: 1},
		{Complete: true, CompilerPeak: 4, LiveDescendants: 1},
		{Complete: true, CompilerPeak: 4, ScopeLedgerSHA256: digest},
	} {
		if err := evidence.validate(); err == nil {
			t.Fatalf("unsafe whole-run admission passed: %+v", evidence)
		}
	}
}

type exactExecFunc func(context.Context, verifyexec.Job) (verifyexec.Outcome, error)

func (f exactExecFunc) Run(ctx context.Context, job verifyexec.Job) (verifyexec.Outcome, error) {
	return f(ctx, job)
}

func TestExactColdLiveWorkDrainsBeforeQuietAndFinalControls(t *testing.T) {
	legs := []inventoryLeg{
		{ID: "side", Kind: "command"}, {ID: "shards", Kind: "sharded"}, {ID: "live", Kind: "live"},
	}
	order := executionLegs(legs, true)
	if order[0].ID != "side" || order[1].ID != "live" || order[2].ID != "shards" ||
		executionLegs(legs, false)[1].ID != "shards" {
		t.Fatalf("wrong exact or light leg order: %+v", order)
	}
	ctx := context.Background()
	drained := false
	transition := exactQuiet{begin: func(context.Context) error {
		drained = true
		return nil
	}}
	if err := transition.complete(); err == nil {
		t.Fatal("a missing quiet barrier passed")
	}
	if err := transition.start(ctx); err != nil || transition.complete() != nil {
		t.Fatalf("quiet was not entered once: %v", err)
	}
	var jobs []string
	destination := &exactFinalJobs{Executor: exactLane{
		lane: "quiet-0", Executor: exactExecFunc(func(_ context.Context, job verifyexec.Job) (
			verifyexec.Outcome, error,
		) {
			if !drained || job.ExactLane != "quiet-0" || job.CompilerWeight != 1 ||
				job.MemoryMiB != 256 || job.CPUBudgetSeconds != 60 {
				t.Fatalf("unexpected exact final control: %+v", job)
			}
			jobs = append(jobs, job.Name)
			return verifyexec.Outcome{ExactMeter: &verifyexec.ExactMeterReceipt{Phase: "quiet"}}, nil
		}),
	}}
	original := verifyexec.Job{Name: "go toolchain path", Argv: []string{"go", "env", "GOROOT"},
		CompilerWeight: 1, MemoryMiB: 256, CPUBudgetSeconds: 60}
	wrong := original
	wrong.Argv = []string{"go", "build", "./cli/cmd/tetra"}
	if _, err := destination.Run(ctx, wrong); err == nil || len(jobs) != 0 {
		t.Fatal("an undeclared command entered the final lane")
	}
	if _, err := destination.Run(ctx, original); err != nil {
		t.Fatal(err)
	}
	original.Name, original.Argv = "go launcher path", []string{"bash", "-euo", "pipefail", "-c",
		"command -v go"}
	if _, err := destination.Run(ctx, original); err != nil {
		t.Fatal(err)
	}
	if strings.Join(jobs, " ") != strings.Join(ExactFinalControlIDs(), " ") {
		t.Fatalf("final controls differ from roster: %v", jobs)
	}
	if err := transition.start(ctx); err == nil || transition.complete() == nil {
		t.Fatal("duplicate quiet handoff was not rejected")
	}
}

func TestExactColdReusesCompilerOnlyInExactPlan(t *testing.T) {
	legs := []inventoryLeg{
		{ID: "merge.linux-native-build", Kind: "command", CommandLines: []string{"go build"}},
		{ID: "cold.sharded-historical-soaks", Kind: "sharded"},
		{ID: "cold.cache-free-compiler", Kind: "command", CommandLines: []string{"separate build"}},
	}
	exact := executionLegs(legs, true)
	if len(exact) != 3 || exact[0].ID != legs[2].ID || exact[1].ID != legs[0].ID ||
		exact[2].ID != legs[1].ID || len(exact[0].CommandLines) != 6 ||
		!strings.Contains(exact[0].CommandLines[4], "<run-dir>/reference-tetra ./cli/cmd/tetra") ||
		!strings.HasSuffix(exact[0].CommandLines[5], "bootstrap.sh --self-host -o <run-dir>/tetra") ||
		len(exact[1].CommandLines) != 2 || !strings.Contains(exact[0].CommandLines[2], "mktemp") ||
		!strings.Contains(exact[1].CommandLines[1], "install") || exact[1].WallSeconds != 6 {
		t.Fatalf("exact plan did not reuse one fresh compiler: %+v", exact)
	}
	normal := executionLegs(legs, false)
	if len(normal) != 3 || normal[0].ID != "merge.linux-native-build" ||
		normal[0].CommandLines[0] != "go build" || normal[2].CommandLines[0] != "separate build" {
		t.Fatalf("ordinary plan changed: %+v", normal)
	}
}

func TestExactColdLanePlanRequiresDisjointQuietCores(t *testing.T) {
	lane := func(id string, cpu int) goshard.SealedLane {
		return goshard.SealedLane{ID: id, CPUs: []int{cpu}, ReservedCPUs: []int{cpu}}
	}
	plan := goshard.SealedPlacement{
		Setup: lane("setup", 0), Exact: lane("native", 1),
		Prep: []goshard.SealedLane{lane("prep", 2)}, Regular: []goshard.SealedLane{lane("regular", 3)},
		Quiet: []goshard.SealedLane{lane("q0", 4), lane("q1", 5), lane("q2", 6)},
	}
	if err := checkExactLanePlan(&plan, 1); err != nil {
		t.Fatal(err)
	}
	plan.Quiet[0].ReservedCPUs = append(plan.Quiet[0].ReservedCPUs, 1)
	if err := checkExactLanePlan(&plan, 1); err == nil {
		t.Fatal("quiet reused a native sibling")
	}
}

func TestExactColdDoesNotInheritHostDesktop(t *testing.T) {
	env := []string{"WAYLAND_DISPLAY=private", "DBUS_SESSION_BUS_ADDRESS=private",
		"AT_SPI_BUS_ADDRESS=private", "DISPLAY=private", "XDG_RUNTIME_DIR=private",
		"TETRA_SURFACE2_EXHAUSTIVE_UNICODE=1"}
	after := strings.Join(exactEnvironment(env, "/scratch"), "\n")
	if strings.Contains(after, "private") ||
		!strings.Contains(after, "TETRA_SURFACE2_EXHAUSTIVE_UNICODE=1") {
		t.Fatalf("wrong exact job environment: %s", after)
	}
}
