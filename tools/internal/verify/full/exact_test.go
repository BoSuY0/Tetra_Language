package full

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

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
	for _, name := range []string{"scripts/ci/test-tiers.json", inventory.Script,
		inventory.QuickScript, exactProfilePath} {
		path := filepath.Join(root, name)
		var raw []byte
		if name != exactProfilePath {
			raw, err = os.ReadFile(filepath.Join(source, name))
			if err != nil {
				t.Fatal(err)
			}
		} else {
			var profile map[string]json.RawMessage
			if err := json.Unmarshal(original, &profile); err != nil {
				t.Fatal(err)
			}
			profile["unresolved"] = json.RawMessage(`["fixture is missing an applicable Linux profile"]`)
			raw, err = json.Marshal(profile)
			if err != nil {
				t.Fatal(err)
			}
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
	for _, out := range []verifyexec.Outcome{
		{}, {SwapAccounted: true, SwapInPages: 1}, {SwapAccounted: true, SwapOutPages: 1},
	} {
		executor := exactNoSwap{exactSwapFixture(out)}
		if _, err := executor.Run(context.Background(), verifyexec.Job{}); err == nil {
			t.Fatalf("unsafe scope passed: %+v", out)
		}
	}
	executor := exactNoSwap{exactSwapFixture{SwapAccounted: true}}
	if _, err := executor.Run(context.Background(), verifyexec.Job{}); err != nil {
		t.Fatal(err)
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
