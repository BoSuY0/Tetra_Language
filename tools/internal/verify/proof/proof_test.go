package proof

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"tetra_language/tools/internal/verify/maps"
)

const testID = "./compiler/example/TestA"

func TestReadRuleSettingsFailsClosed(t *testing.T) {
	for _, tc := range []struct {
		name, body string
		absent     bool
		warning    bool
		run, full  int
	}{
		{"absent", "", true, false, 0, 0},
		{"enabled", `{"schema":"tetra.verify.rules.v1","run":["N1","N3"],"full":["N3"]}`,
			false, false, 2, 1},
		{"malformed", `{`, false, true, 0, 0},
		{"schema", `{"schema":"other","run":["N1"]}`, false, true, 0, 0},
		{"unknown", `{"schema":"tetra.verify.rules.v1","run":["N1","N9"]}`,
			false, true, 0, 0},
		{"full N1", `{"schema":"tetra.verify.rules.v1","run":["N1"],"full":["N1"]}`,
			false, true, 0, 0},
		{"duplicate field", `{"schema":"tetra.verify.rules.v1","run":["N9"],"run":["N1"]}`,
			false, true, 0, 0},
		{"null rules", `{"schema":"tetra.verify.rules.v1","full":null}`, false, true, 0, 0},
		{"trailing", `{"schema":"tetra.verify.rules.v1"} {}`, false, true, 0, 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			root := t.TempDir()
			path := filepath.Join(root, "scripts/ci/verify-rules.json")
			if !tc.absent {
				if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(path, []byte(tc.body), 0o600); err != nil {
					t.Fatal(err)
				}
			}
			settings, warning := ReadRuleSettings(root)
			if len(settings.Run) != tc.run || len(settings.Full) != tc.full ||
				(warning != "") != tc.warning {
				t.Fatalf("settings=%+v warning=%q", settings, warning)
			}
		})
	}
}

func TestNamedProofsRespectChangedEvidenceAndDisabledRules(t *testing.T) {
	const other = "./compiler/example/TestB"
	for _, tc := range []struct {
		name       string
		change     bool
		disabled   bool
		wantProven int
	}{
		{"all", false, false, 2},
		{"one changed", true, false, 1},
		{"disabled", false, true, 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			first, second := fixture(t), fixture(t)
			second.Previous.TestID = other
			if tc.change {
				second.Current.Inputs.Digest = "changed"
			}
			engine, err := New(Config{Named: []string{testID, other}, Mode: "run",
				Evidence: map[string]TestEvidence{testID: first, other: second},
				Enforce:  map[Rule]bool{ExactRepeat: true}, Disabled: map[Rule]bool{ExactRepeat: tc.disabled}})
			if err != nil {
				t.Fatal(err)
			}
			proven := 0
			for _, id := range []string{testID, other} {
				free := engine.ProvenWithoutReplay(id)
				result, err := engine.Skip(context.Background(), id)
				if err != nil {
					t.Fatal(err)
				}
				if result != "" {
					proven++
				}
				if free != (result != "") {
					t.Fatalf("%s: proven without replay %t, skip %q", id, free, result)
				}
			}
			if proven != tc.wantProven {
				t.Fatalf("proven=%d want=%d", proven, tc.wantProven)
			}
		})
	}
}

func fixture(t *testing.T) TestEvidence {
	t.Helper()
	scan, err := ReadProcessScan(strings.NewReader(
		`{"schema":"tetra.test.process-behavior-scan.v1","entries":[]}`))
	if err != nil {
		t.Fatal(err)
	}
	replay, err := ReadReplay(strings.NewReader(`{"schema":"tetra.test.build-replay.v1",` +
		`"mode":"replay","tests":[{"test":"` + testID + `","inside_record":true,` +
		`"reason":"","entries":[{"index":0,"entry":"BuildFileWithStatsOpt",` +
		`"status":"equal","unrecordable":false,"reason":""}]}]}`))
	if err != nil {
		t.Fatal(err)
	}
	sources := maps.Sources{Digest: "old", Files: map[string]maps.SourceFile{
		"compiler/a.go": {Outer: "same", Functions: []maps.Function{{ID: "f", Body: "old"}}},
	}}
	currentSources := maps.Sources{Digest: "new", Files: map[string]maps.SourceFile{
		"compiler/a.go": {Outer: "same", Functions: []maps.Function{{ID: "f", Body: "new"}}},
	}}
	old := ImageEvidence{Image: "image1", Sealed: true, BoundToImage: true,
		Binary: "binary", Environment: "env",
		BuildConfiguration: "build", NonCompiler: "packages", CompilerNonGo: "other-compiler-inputs",
		Inputs: maps.InputSet{Digest: "inputs", Complete: true}, Sources: sources}
	current := old
	current.Image = "image2"
	current.Sources = currentSources
	return TestEvidence{Previous: PreviousPass{TestID: testID, RunID: "cold1", Fresh: true,
		Passed: true, OutputDigest: "output", ImageEvidence: old}, Current: current,
		Reachability: maps.Reachability{TestID: testID, Image: "image1", SourceDigest: "old",
			Reached: map[string]bool{}, Complete: true},
		Replay: replay, Kind: "go", Class: "ordinary", ClassificationKnown: true, Deterministic: true,
		NativeKnown: true, ProcessClassKnown: true, ProcessScan: scan, ProcessScanImage: "image2"}
}

func TestRulesDefaultToShadowAndCompare(t *testing.T) {
	engine, err := New(Config{Named: []string{testID}, Evidence: map[string]TestEvidence{
		testID: fixture(t),
	}, Mode: "run"})
	if err != nil {
		t.Fatal(err)
	}
	if proof, err := engine.Skip(context.Background(), testID); err != nil || proof != "" {
		t.Fatalf("shadow returned proof %q, %v", proof, err)
	}
	if err := engine.Observe(testID, true, "different"); err != nil {
		t.Fatal(err)
	}
	decisions := engine.Decisions()
	if len(decisions) != 3 {
		t.Fatalf("decisions = %+v", decisions)
	}
	for _, decision := range decisions {
		if !decision.WouldSkip || decision.Enforced || !decision.Observed || decision.Difference {
			t.Errorf("decision = %+v", decision)
		}
	}
	if _, err := engine.Skip(context.Background(), "not-named"); err == nil {
		t.Fatal("accepted an unnamed test")
	}
}

func TestRuleRefusals(t *testing.T) {
	for _, tc := range []struct {
		name   string
		rule   Rule
		change func(*TestEvidence)
	}{
		{"binary changed", ExactRepeat, func(e *TestEvidence) { e.Current.Binary = "different" }},
		{"environment changed", ExactRepeat, func(e *TestEvidence) { e.Current.Environment = "other" }},
		{"build configuration changed", ExactRepeat, func(e *TestEvidence) {
			e.Current.BuildConfiguration = "other"
		}},
		{"missing input", ExactRepeat, func(e *TestEvidence) { e.Current.Inputs.Complete = false }},
		{"unclassified", ExactRepeat, func(e *TestEvidence) { e.ClassificationKnown = false }},
		{"always run", ExactRepeat, func(e *TestEvidence) { e.Class = "always" }},
		{"unknown determinism", ExactRepeat, func(e *TestEvidence) { e.Deterministic = false }},
		{"soak", ExactRepeat, func(e *TestEvidence) { e.Class = "soak" }},
		{"rss", Unreached, func(e *TestEvidence) { e.Class = "rss" }},
		{"reached", Unreached, func(e *TestEvidence) { e.Reachability.Reached["f"] = true }},
		{"missing map", Unreached, func(e *TestEvidence) { e.Reachability.Complete = false }},
		{"compiler non-Go input", Unreached, func(e *TestEvidence) { e.Current.CompilerNonGo = "other" }},
		{"map for another test", Unreached, func(e *TestEvidence) { e.Reachability.TestID = "other" }},
		{"unsealed image", ExactRepeat, func(e *TestEvidence) { e.Current.Sealed = false }},
		{"non-function", Unreached, func(e *TestEvidence) {
			file := e.Current.Sources.Files["compiler/a.go"]
			file.Outer = "changed"
			e.Current.Sources.Files["compiler/a.go"] = file
		}},
		{"process behavior", EqualOutput, func(e *TestEvidence) { e.ProcessBehavior = true }},
		{"unknown class", EqualOutput, func(e *TestEvidence) { e.ProcessClassKnown = false }},
		{"scan from another image", EqualOutput, func(e *TestEvidence) { e.ProcessScanImage = "other" }},
		{"environment", EqualOutput, func(e *TestEvidence) { e.Current.Environment = "other" }},
		{"non-compiler package", EqualOutput, func(e *TestEvidence) { e.Current.NonCompiler = "other" }},
		{"missing replay", EqualOutput, func(e *TestEvidence) { e.Replay = ReplayReport{} }},
		{"not a fresh pass", EqualOutput, func(e *TestEvidence) { e.Previous.Fresh = false }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			evidence := fixture(t)
			tc.change(&evidence)
			engine, err := New(Config{Named: []string{testID}, Evidence: map[string]TestEvidence{
				testID: evidence,
			}, Mode: "run", Enforce: map[Rule]bool{tc.rule: true}})
			if err != nil {
				t.Fatal(err)
			}
			if got, err := engine.Skip(context.Background(), testID); err != nil || got != "" {
				t.Fatalf("unexpected proof %q, %v", got, err)
			}
		})
	}
}

func TestExactRepeatRequiresEachFact(t *testing.T) {
	for _, tc := range []struct {
		name, reason string
		change       func(*TestEvidence)
	}{
		{"unchanged", "", func(*TestEvidence) {}},
		{"classification", "test classification is unknown", func(x *TestEvidence) {
			x.ClassificationKnown = false
		}},
		{"native", "native execution classification is unknown", func(x *TestEvidence) {
			x.NativeKnown = false
		}},
		{"determinism", "test determinism is unknown", func(x *TestEvidence) {
			x.Deterministic = false
		}},
		{"native recording", "", func(x *TestEvidence) { x.Native = true }},
		{"recorder environment", "test observes recorder-only environment variables",
			func(x *TestEvidence) { x.RecorderEnvironmentObserved = true }},
		{"baseline", "no fresh passing baseline", func(x *TestEvidence) { x.Previous.Fresh = false }},
		{"baseline inputs", "baseline input map is incomplete", func(x *TestEvidence) {
			x.Previous.Inputs.Complete = false
		}},
		{"current inputs", "current input recheck is incomplete", func(x *TestEvidence) {
			x.Current.Inputs.Complete = false
		}},
		{"changed inputs", "recorded inputs changed", func(x *TestEvidence) {
			x.Current.Inputs.Digest = "other"
		}},
		{"missing binary", "test binary is unknown", func(x *TestEvidence) { x.Current.Binary = "" }},
		{"changed binary", "test binary changed", func(x *TestEvidence) { x.Current.Binary = "other" }},
		{"missing environment", "test environment is unknown", func(x *TestEvidence) {
			x.Current.Environment = ""
		}},
		{"changed environment", "test environment changed", func(x *TestEvidence) {
			x.Current.Environment = "other"
		}},
		{"missing configuration", "test build configuration is unknown", func(x *TestEvidence) {
			x.Current.BuildConfiguration = ""
		}},
		{"changed configuration", "test build configuration changed", func(x *TestEvidence) {
			x.Current.BuildConfiguration = "other"
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			x := fixture(t)
			tc.change(&x)
			e, err := New(Config{Named: []string{testID}, Mode: "run",
				Evidence: map[string]TestEvidence{testID: x}})
			if err != nil {
				t.Fatal(err)
			}
			candidate, reason := e.candidate(testID, ExactRepeat)
			if candidate != (tc.reason == "") || reason != tc.reason {
				t.Fatalf("candidate=%t reason=%q", candidate, reason)
			}
		})
	}
}

func TestExactRepeatRefusesEntryLedgerTests(t *testing.T) {
	for _, id := range []string{
		"./compiler/internal/entryledger/TestRecord",
		"./compiler/internal/entryledger/capture/TestCapture",
	} {
		t.Run(id, func(t *testing.T) {
			x := fixture(t)
			x.Native, x.Previous.TestID = true, id
			engine, err := New(Config{Named: []string{id}, Mode: "run",
				Evidence: map[string]TestEvidence{id: x}})
			if err != nil {
				t.Fatal(err)
			}
			candidate, reason := engine.candidate(id, ExactRepeat)
			if candidate || reason != "entry ledger tests manipulate recorder-only environment variables" {
				t.Fatalf("candidate=%t reason=%q", candidate, reason)
			}
		})
	}
}

func TestAnchorRules(t *testing.T) {
	base := Anchor{ID: "cold1", Image: "image1", Finished: true, Cold: true,
		Tests: map[string]AnchorTest{testID: {Status: "passed"}}}
	if _, err := New(Config{Mode: "full"}); err == nil {
		t.Fatal("accepted no anchor")
	}
	for _, tc := range []struct {
		name   string
		change func(*Config, *TestEvidence)
		want   bool
	}{
		{"cold pass", func(*Config, *TestEvidence) {}, true},
		{"non-Go", func(_ *Config, e *TestEvidence) { e.Kind = "non-go" }, false},
		{"older proof", func(_ *Config, e *TestEvidence) { e.Previous.RunID = "other" }, false},
		{"no proof on proof", func(c *Config, _ *TestEvidence) {
			c.LastCold.Tests = map[string]AnchorTest{testID: {Status: "passed", Proof: "N1"}}
		}, false},
		{"testkit edit", func(c *Config, e *TestEvidence) {
			c.ChangedPaths = []string{"compiler/internal/testkit/native.go"}
			e.Native = true
		}, false},
		{"unknown changed files", func(c *Config, e *TestEvidence) {
			c.ChangesComplete = false
			e.Native = true
		}, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			evidence := fixture(t)
			config := Config{Named: []string{testID}, Mode: "full", LastCold: base,
				ChangesComplete: true, Enforce: map[Rule]bool{EqualOutput: true}}
			tc.change(&config, &evidence)
			config.Evidence = map[string]TestEvidence{testID: evidence}
			engine, err := New(config)
			if err != nil {
				t.Fatal(err)
			}
			got, err := engine.Skip(context.Background(), testID)
			if err != nil || (got != "") != tc.want {
				t.Fatalf("proof %q, %v", got, err)
			}
		})
	}
}

func TestPartialInputsOnlyPermitEqualOutput(t *testing.T) {
	for _, tc := range []struct {
		name    string
		partial bool
		change  func(*TestEvidence)
		want    map[Rule]bool
	}{
		{"complete", false, func(*TestEvidence) {},
			map[Rule]bool{ExactRepeat: true, Unreached: true, EqualOutput: true}},
		{"partial", true, func(*TestEvidence) {}, map[Rule]bool{EqualOutput: true}},
		{"changed digest", true, func(x *TestEvidence) { x.Current.Inputs.Digest = "other" }, nil},
		{"missing digest", true, func(x *TestEvidence) { x.Current.Inputs.Digest = "" }, nil},
		{"incomplete replay", true, func(x *TestEvidence) { x.Replay = ReplayReport{} }, nil},
		{"process behavior", true, func(x *TestEvidence) { x.ProcessBehavior = true }, nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			x := fixture(t)
			if tc.partial {
				x.Previous.Inputs.Complete, x.Current.Inputs.Complete = false, false
				x.Previous.Inputs.CompleteExceptDetached = true
				x.Current.Inputs.CompleteExceptDetached = true
			}
			tc.change(&x)
			engine, err := New(Config{Named: []string{testID}, Mode: "run",
				Evidence: map[string]TestEvidence{testID: x}})
			if err != nil {
				t.Fatal(err)
			}
			for _, rule := range rules {
				got, reason := engine.candidate(testID, rule)
				if got != tc.want[rule] {
					t.Errorf("%s candidate=%t reason=%q", rule, got, reason)
				}
			}
		})
	}

	x := fixture(t)
	x.Native = true
	x.Previous.Inputs.Complete, x.Current.Inputs.Complete = false, false
	x.Previous.Inputs.CompleteExceptDetached, x.Current.Inputs.CompleteExceptDetached = true, true
	anchor := Anchor{ID: "cold1", Image: "image1", Finished: true, Cold: true,
		Tests: map[string]AnchorTest{testID: {Status: "passed"}}}
	engine, err := New(Config{Named: []string{testID}, Mode: "full", LastCold: anchor,
		ChangesComplete: true, ChangedPaths: []string{"runtime/native.c"},
		Evidence: map[string]TestEvidence{testID: x}})
	if err != nil {
		t.Fatal(err)
	}
	if ok, reason := engine.candidate(testID, EqualOutput); ok ||
		reason != "native test must run after a runtime, linker, or testkit edit" {
		t.Fatalf("runtime edit: candidate=%t reason=%q", ok, reason)
	}
}

func TestDisabledAndFreshModes(t *testing.T) {
	for _, mode := range []string{"run", "cold", "release"} {
		t.Run(mode, func(t *testing.T) {
			engine, err := New(Config{Named: []string{testID}, Mode: mode,
				Evidence: map[string]TestEvidence{testID: fixture(t)},
				Disabled: map[Rule]bool{ExactRepeat: true},
				Enforce:  map[Rule]bool{ExactRepeat: true}})
			if err != nil {
				t.Fatal(err)
			}
			if proof, err := engine.Skip(context.Background(), testID); err != nil || proof != "" {
				t.Fatalf("proof %q, error %v", proof, err)
			}
			for _, decision := range engine.Decisions() {
				if decision.Rule == ExactRepeat || (mode != "run" && decision.WouldSkip) {
					t.Fatalf("decision %+v", decision)
				}
			}
		})
	}
}

func TestObservedDifferenceIsNotLost(t *testing.T) {
	engine, err := New(Config{Named: []string{testID}, Mode: "run",
		Evidence: map[string]TestEvidence{testID: fixture(t)}})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := engine.Skip(context.Background(), testID); err != nil {
		t.Fatal(err)
	}
	if err := engine.Observe(testID, false, ""); err != nil {
		t.Fatal(err)
	}
	if err := engine.Observe(testID, true, "output"); err != nil {
		t.Fatal(err)
	}
	for _, decision := range engine.Decisions() {
		if !decision.Difference {
			t.Fatalf("difference was lost: %+v", decision)
		}
	}
}
