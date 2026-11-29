package main

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"sort"
	"strings"
	"testing"

	"tetra_language/tools/internal/verify/evidence"
	verifyexec "tetra_language/tools/internal/verify/exec"
	verifyfull "tetra_language/tools/internal/verify/full"
	"tetra_language/tools/internal/verify/ledger"
	"tetra_language/tools/internal/verify/maps"
	"tetra_language/tools/internal/verify/proof"
	"tetra_language/tools/internal/verify/selector"
	"tetra_language/tools/internal/verify/slot"
)

type replayFixtureExecutor struct {
	t       *testing.T
	fixture verdictFixture
	calls   int
}

func (e *replayFixtureExecutor) Run(_ context.Context,
	job verifyexec.Job) (verifyexec.Outcome, error) {
	e.calls++
	args := map[string]string{}
	for i := 1; i+1 < len(job.Argv); i++ {
		if strings.HasPrefix(job.Argv[i], "-") && !strings.HasPrefix(job.Argv[i+1], "-") {
			args[job.Argv[i]] = job.Argv[i+1]
		}
	}
	if job.Name == "build replay worker" {
		if err := os.WriteFile(args["-o"], []byte("test worker"), 0o700); err != nil {
			e.t.Fatal(err)
		}
		return verifyexec.Outcome{}, nil
	}
	if job.Name != "replay build" ||
		!strings.Contains(strings.Join(job.Argv, " "), "-replay-validated") {
		e.t.Fatalf("unexpected replay job: %+v", job)
	}
	var verdict map[string]any
	if err := json.Unmarshal(e.fixture.verdict, &verdict); err != nil {
		e.t.Fatal(err)
	}
	verdict["current_image_identity"] = args["-image-id"]
	verdict["current_compiler_identity"] = evidence.Digest([]byte("test worker"))
	builder, err := replayFileDigest(filepath.Join(runtime.GOROOT(), "bin", "go"))
	if err != nil {
		e.t.Fatal(err)
	}
	verdict["go_builder_identity"] = builder
	data, err := json.Marshal(verdict)
	if err != nil {
		e.t.Fatal(err)
	}
	if err := os.WriteFile(args["-verdict-record"], data, 0o600); err != nil {
		e.t.Fatal(err)
	}
	return verifyexec.Outcome{}, nil
}

func TestShadowReplayPersistsAValidatedVerdict(t *testing.T) {
	for _, status := range []string{"equal", "changed"} {
		t.Run(status, func(t *testing.T) { testShadowReplayVerdict(t, status) })
	}
}

func testShadowReplayVerdict(t *testing.T, status string) {
	t.Helper()
	base := os.Getenv("TETRA_FULL_SLOT_FIXTURE_DIR")
	if base == "" {
		t.Skip("set TETRA_FULL_SLOT_FIXTURE_DIR to a task-owned Btrfs directory")
	}
	root, err := os.MkdirTemp(base, "shadow-replay-")
	if err != nil {
		t.Fatal(err)
	}
	image := filepath.Join(root, ".cache", "v", "1")
	if err := os.MkdirAll(filepath.Dir(image), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := fullCommand(context.Background(), "btrfs", "subvolume", "create", image); err != nil {
		t.Fatal(err)
	}
	defer func() {
		if err := slot.Cleanup(context.Background(), image, []string{".cache"}); err != nil {
			t.Errorf("retain fixture image: %v", err)
			return
		}
		if err := os.RemoveAll(root); err != nil {
			t.Errorf("remove fixture: %v", err)
		}
	}()
	for _, dir := range []string{"scripts/ci", ".cache"} {
		if err := os.MkdirAll(filepath.Join(image, dir), 0o700); err != nil {
			t.Fatal(err)
		}
	}
	manifest := `{"schema":"tetra.verify.slot-manifest.v1","scratch":[".cache"]}`
	if err := os.WriteFile(filepath.Join(image, "scripts/ci/verify-slot-manifest.json"),
		[]byte(manifest), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := fullCommand(context.Background(), "btrfs", "property", "set", "-ts", image,
		"ro", "true"); err != nil {
		t.Fatal(err)
	}
	fixture := makeVerdictFixture(t, status)
	const previous = "20261109T010201-0123456789abcdef"
	const current = "20261109T010202-0123456789abcdef"
	previousDir := filepath.Join(root, ".cache/verify/runs", previous)
	currentDir := filepath.Join(root, ".cache/verify/runs", current)
	for _, dir := range []string{filepath.Join(previousDir, "replay", "test"), currentDir,
		filepath.Join(root, ".cache", "modules")} {
		if err := os.MkdirAll(dir, 0o700); err != nil {
			t.Fatal(err)
		}
	}
	artifact := func(name string, data []byte) replayArtifact {
		t.Helper()
		path := filepath.Join(previousDir, "replay", "test", name)
		if err := os.WriteFile(path, data, 0o700); err != nil {
			t.Fatal(err)
		}
		return replayArtifact{Path: "replay/test/" + name, SHA256: evidence.Digest(data)}
	}
	entry := artifact("entry.jsonl", fixture.ledger)
	validation := artifact("validation.json", fixture.validation)
	validator := artifact("validator", []byte("validator"))
	baseline := replayBaseline{Schema: "tetra.verify.replay-baseline.v1", Run: previous,
		Test: fixture.binding.TestID, Image: fixture.binding.BaselineImage,
		RecordedImage: fixture.binding.BaselineImage, Ledger: entry,
		Validation: validation, Validator: validator}
	previousLog, err := ledger.Open(filepath.Join(previousDir, "ledger.jsonl"))
	if err != nil {
		t.Fatal(err)
	}
	for _, value := range []replayArtifact{entry, validation, validator} {
		data, _ := json.Marshal(value)
		event := ledger.Event{Kind: "replay_artifact", Detail: string(data)}
		if err := previousLog.Append(event); err != nil {
			t.Fatal(err)
		}
	}
	data, _ := json.Marshal(baseline)
	if err := previousLog.Append(ledger.Event{Kind: "replay_baseline", Test: baseline.Test,
		Detail: string(data)}); err != nil {
		t.Fatal(err)
	}
	if err := previousLog.Close(); err != nil {
		t.Fatal(err)
	}
	log, err := ledger.Open(filepath.Join(currentDir, "ledger.jsonl"))
	if err != nil {
		t.Fatal(err)
	}
	defer log.Close()
	executor := &replayFixtureExecutor{t: t, fixture: fixture}
	worker := filepath.Join(currentDir, "replay", "compiler-worker")
	if err := os.MkdirAll(filepath.Dir(worker), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(worker, []byte("test worker"), 0o700); err != nil {
		t.Fatal(err)
	}
	builder, err := replayFileDigest(filepath.Join(runtime.GOROOT(), "bin", "go"))
	if err != nil {
		t.Fatal(err)
	}
	replay := shadowReplay{root: root, run: current, imagePath: image, class: "interactive",
		image: slot.Image{Sealed: true}, executor: executor, log: log, env: []string{
			"GOMODCACHE=" + filepath.Join(root, ".cache/modules"),
			"GOCACHE=" + filepath.Join(root, ".cache/gocache"),
			"GOTMPDIR=" + filepath.Join(root, ".cache/gotmp"),
		}, worker: worker, workerDigest: evidence.Digest([]byte("test worker")), goBuilder: builder,
		modules: filepath.Join(root, ".cache/modules")}
	pass := evidence.Pass{RunID: previous, Passed: true, Seconds: 5, LedgerDigest: entry.SHA256,
		Binding: evidence.Binding{Test: selector.Test{Package: "./sample", Name: "TestOne"},
			ImageDigest: baseline.RecordedImage}}
	facts := proof.TestEvidence{ProcessClassKnown: true,
		Previous: proof.PreviousPass{ImageEvidence: proof.ImageEvidence{NonCompiler: "same",
			CompilerNonGo: "same", Inputs: maps.InputSet{Complete: true, Digest: "same"}}},
		Current: proof.ImageEvidence{NonCompiler: "same", CompilerNonGo: "same",
			Inputs: maps.InputSet{Complete: true, Digest: "same"}}}
	replay.declined = map[string]string{baseline.Test: "declined by the wall plan"}
	if outcome, detail := replay.consult(context.Background(), baseline.Test, pass, facts); outcome !=
		nil || !strings.Contains(detail, "declined by the wall plan") || executor.calls != 0 {
		t.Fatalf("declined replay ran: outcome=%+v detail=%q calls=%d", outcome, detail,
			executor.calls)
	}
	replay.declined = nil
	outcome, detail := replay.consult(context.Background(), baseline.Test, pass, facts)
	if outcome == nil || outcome.ReportedStatus != status || outcome.Candidate ||
		executor.calls != 1 {
		t.Fatalf("outcome=%+v detail=%q calls=%d", outcome, detail, executor.calls)
	}
	raw, err := os.ReadFile(filepath.Join(currentDir, "ledger.jsonl"))
	if err != nil || !strings.Contains(string(raw), `"kind":"replay_measurement"`) ||
		!strings.Contains(string(raw), `"kind":"replay_consult"`) {
		t.Fatalf("missing replay records: %s: %v", raw, err)
	}
}

func TestReplayBaselineRequiresPriorArtifactRecords(t *testing.T) {
	const run = "20261109T010203-0123456789abcdef"
	const testID = "./p/TestOne"
	for _, tc := range []struct {
		name, fault string
		want        bool
	}{
		{"recorded artifacts", "", true},
		{"unrecorded validation", "missing", false},
		{"changed artifact", "changed", false},
		{"wrong image", "image", false},
		{"duplicate baseline", "duplicate", false},
		{"escaping path", "escape", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			root := t.TempDir()
			dir := filepath.Join(root, ".cache", "verify", "runs", run)
			artifactDir := filepath.Join(dir, "replay", "test")
			if err := os.MkdirAll(artifactDir, 0o700); err != nil {
				t.Fatal(err)
			}
			makeArtifact := func(name string) replayArtifact {
				t.Helper()
				data := []byte(name)
				if err := os.WriteFile(filepath.Join(artifactDir, name), data, 0o600); err != nil {
					t.Fatal(err)
				}
				return replayArtifact{Path: "replay/test/" + name, SHA256: evidence.Digest(data)}
			}
			entry := makeArtifact("entry.jsonl")
			validation := makeArtifact("validation.json")
			validator := makeArtifact("validator")
			snapshot := makeArtifact(".entry.jsonl.environment-example")
			image := "sha256:" + evidence.Digest([]byte("image"))
			pass := evidence.Pass{RunID: run, Passed: true, LedgerDigest: entry.SHA256,
				Binding: evidence.Binding{Test: selector.Test{Package: "./p", Name: "TestOne"},
					ImageDigest: image}}
			baseline := replayBaseline{Schema: "tetra.verify.replay-baseline.v1", Run: run,
				Test: testID, Image: image, RecordedImage: image, Ledger: entry,
				Validation: validation, Validator: validator, Environments: []replayArtifact{snapshot}}
			if tc.fault == "image" {
				baseline.RecordedImage = "sha256:" + evidence.Digest([]byte("other"))
			}
			if tc.fault == "escape" {
				baseline.Validation.Path = "../validation.json"
			}
			log, err := ledger.Open(filepath.Join(dir, "ledger.jsonl"))
			if err != nil {
				t.Fatal(err)
			}
			for _, artifact := range []replayArtifact{baseline.Ledger, baseline.Validator,
				baseline.Validation, snapshot} {
				if tc.fault == "missing" && artifact == baseline.Validation {
					continue
				}
				data, _ := json.Marshal(artifact)
				if err := log.Append(ledger.Event{Kind: "replay_artifact", Detail: string(data)}); err != nil {
					t.Fatal(err)
				}
			}
			data, _ := json.Marshal(baseline)
			event := ledger.Event{Kind: "replay_baseline", Test: testID, Detail: string(data)}
			if err := log.Append(event); err != nil {
				t.Fatal(err)
			}
			if tc.fault == "duplicate" {
				if err := log.Append(event); err != nil {
					t.Fatal(err)
				}
			}
			if err := log.Close(); err != nil {
				t.Fatal(err)
			}
			if tc.fault == "changed" {
				if err := os.WriteFile(filepath.Join(artifactDir, "validation.json"),
					[]byte("changed"), 0o600); err != nil {
					t.Fatal(err)
				}
			}
			_, err = loadReplayBaseline(root, pass)
			if (err == nil) != tc.want {
				t.Fatalf("baseline error=%v want success=%t", err, tc.want)
			}
		})
	}
}

func TestReplayMeasuredCostRequiresCompletedSealedRun(t *testing.T) {
	root := t.TempDir()
	test := "./p/TestOne"
	for _, tc := range []struct {
		run, status string
		sealed      bool
		seconds     float64
	}{
		{"20261109T010201-0123456789abcdef", "passed", true, 4.5},
		{"20261109T010202-0123456789abcdef", "passed", false, 3},
		{"20261109T010203-0123456789abcdef", "failed", true, 2},
	} {
		dir := filepath.Join(root, ".cache/verify/runs", tc.run)
		if err := os.MkdirAll(dir, 0o700); err != nil {
			t.Fatal(err)
		}
		log, err := ledger.Open(filepath.Join(dir, "ledger.jsonl"))
		if err != nil {
			t.Fatal(err)
		}
		if err := log.Append(ledger.Event{Kind: "replay_measurement", Test: test,
			Status: "passed", Detail: "worker-excluded-v1", Seconds: tc.seconds}); err != nil {
			t.Fatal(err)
		}
		if err := log.Append(ledger.Event{Kind: "replay_measurement", Test: test,
			Status: "passed", Seconds: 0.1}); err != nil {
			t.Fatal(err)
		}
		if err := log.Append(ledger.Event{Kind: "replay_worker", Status: "passed",
			Seconds: tc.seconds * 2}); err != nil {
			t.Fatal(err)
		}
		if err := log.Append(ledger.Event{Kind: "end", Status: tc.status}); err != nil {
			t.Fatal(err)
		}
		if err := log.Close(); err != nil {
			t.Fatal(err)
		}
		result := ledger.Result{ID: test, Status: tc.status, Seconds: tc.seconds * 10}
		receipt := ledger.Receipt{Schema: "tetra.verify.receipt.v1", Run: tc.run,
			Status: tc.status, CheckClass: "quick", Sealed: tc.sealed, Results: []ledger.Result{result}}
		if err := ledger.WriteReceipt(dir, receipt); err != nil {
			t.Fatal(err)
		}
		action := "pass"
		if tc.status == "failed" {
			action = "fail"
		}
		line := `{"Action":"` + action + `","Package":"tetra_language/p","Test":"TestOne"}` + "\n"
		if err := os.WriteFile(filepath.Join(dir, "results.jsonl"), []byte(line), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	if got := replayMeasuredCost(root, "", test); got != 4.5 {
		t.Fatalf("cost=%v, want 4.5", got)
	}
	if got := replayMeasuredCost(root, "20261109T010201-0123456789abcdef", test); got != 0 {
		t.Fatalf("current run supplied a measurement: %v", got)
	}
	if got := replayWorkerMeasuredCost(root, ""); got != 9 {
		t.Fatalf("worker cost=%v, want 9", got)
	}
	if got := replayFreshSeconds(root, "", test); got != 20 {
		t.Fatalf("fresh test duration=%v, want latest sealed result 20", got)
	}
	if got := replayFreshSeconds(root, "20261109T010203-0123456789abcdef", test); got != 45 {
		t.Fatalf("fresh test duration=%v, want untraced duration 45", got)
	}
}

func TestReplayBuildsWorkerOncePerRun(t *testing.T) {
	root := t.TempDir()
	runDir := filepath.Join(root, "replay")
	if err := os.MkdirAll(runDir, 0o700); err != nil {
		t.Fatal(err)
	}
	log, err := ledger.Open(filepath.Join(root, "ledger.jsonl"))
	if err != nil {
		t.Fatal(err)
	}
	defer log.Close()
	probe := &replayFixtureExecutor{t: t}
	replay := shadowReplay{root: root, run: "run", imagePath: root, class: "interactive",
		executor: probe, log: log, env: []string{"PATH=" + os.Getenv("PATH"),
			"GOCACHE=" + root, "GOTMPDIR=" + root}}
	recorder := replayRecorder{runDir: root, log: log}
	first, err := replay.ensureWorker(context.Background(), &recorder, root, 0)
	if err != nil || first <= 0 || probe.calls != 1 {
		t.Fatalf("first build cost=%v calls=%d error=%v", first, probe.calls, err)
	}
	second, err := replay.ensureWorker(context.Background(), &recorder, root, 0)
	if err != nil || second != 0 || probe.calls != 1 {
		t.Fatalf("reused worker cost=%v calls=%d error=%v", second, probe.calls, err)
	}
	if err := os.WriteFile(replay.worker, []byte("changed"), 0o700); err != nil {
		t.Fatal(err)
	}
	if _, err := replay.ensureWorker(context.Background(), &recorder, root, 0); err == nil {
		t.Fatal("accepted a changed worker")
	}
}

func TestReplayFreshSecondsIncludesFullRun(t *testing.T) {
	root := t.TempDir()
	const run = "20261109T010204-0123456789abcdef"
	const test = "./p/TestOne"
	dir := filepath.Join(root, ".cache/verify/runs", run)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	log, err := ledger.Open(filepath.Join(dir, "ledger.jsonl"))
	if err != nil {
		t.Fatal(err)
	}
	if err := log.Append(ledger.Event{Kind: "end", Status: "passed"}); err != nil {
		t.Fatal(err)
	}
	if err := log.Close(); err != nil {
		t.Fatal(err)
	}
	receipt := ledger.Receipt{Schema: "tetra.verify.receipt.v1", Run: run, Status: "passed",
		Sealed: true, Results: []ledger.Result{{ID: test, Status: "passed", Seconds: 7}}}
	if err := ledger.WriteReceipt(dir, receipt); err != nil {
		t.Fatal(err)
	}
	for name, data := range map[string]string{
		"results.jsonl": `{"Action":"pass","Package":"tetra_language/p","Test":"TestOne"}` + "\n",
		"full.json":     `{"schema":"tetra.verify.full-result.v1","run":"` + run + `"}`,
	} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(data), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	if got := replayFreshSeconds(root, "", test); got != 7 {
		t.Fatalf("full run fresh duration=%v, want 7", got)
	}
}

func TestShadowSummaryShowsWhenNoComparisonWasMade(t *testing.T) {
	lines := shadowSummaryLines([]evidence.RuleSummary{
		{Rule: proof.ExactRepeat, Candidates: 0, Compared: 0},
		{Rule: proof.EqualOutput, Candidates: 2, Compared: 2, Differences: 1},
	})
	if len(lines) != 2 || !strings.Contains(lines[0], "differences: not compared") ||
		!strings.Contains(lines[1], "2 candidates, 2 compared, differences: 1") {
		t.Fatalf("summary lines=%v", lines)
	}
}

func TestReplayProcessReasonUsesPerTestClassification(t *testing.T) {
	for _, tc := range []struct {
		facts  proof.TestEvidence
		reason string
	}{
		{proof.TestEvidence{}, "unavailable"},
		{proof.TestEvidence{ProcessClassKnown: true, ProcessScanImage: "other"}, "unavailable"},
		{proof.TestEvidence{ProcessClassKnown: true, ProcessScanImage: "image",
			ProcessBehavior: true}, "reads process behavior"},
		{proof.TestEvidence{ProcessClassKnown: true, ProcessScanImage: "image"}, "no reached"},
	} {
		if got := replayProcessReason("image", tc.facts); !strings.Contains(got, tc.reason) {
			t.Fatalf("process reason=%q, want %q", got, tc.reason)
		}
	}
}

func TestShadowPersistsBeforeFreshRunAndDoesNotExpandSubtests(t *testing.T) {
	root := t.TempDir()
	if err := os.MkdirAll(filepath.Join(root, ".cache"), 0o700); err != nil {
		t.Fatal(err)
	}
	tests := []selector.Test{{Package: "./p", Name: "TestOne"},
		{Package: "./p", Name: "TestTwo/child"}}
	shadow, err := newShadowRun(root, "run", tests, slot.Image{}, nil, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	proof, err := shadow.Skip(context.Background(), "./p/TestTwo/child")
	if err != nil || proof != "" {
		t.Fatalf("subtest proof=%q error=%v", proof, err)
	}
	if len(shadow.engine.Decisions()) != 0 {
		t.Fatal("subtest request was expanded to a top-level decision")
	}
	if proof, err := shadow.Skip(context.Background(), "./p/TestOne"); err != nil || proof != "" {
		t.Fatalf("shadow proof=%q error=%v", proof, err)
	}
	decisions := shadow.engine.Decisions()
	if len(decisions) != 3 {
		t.Fatalf("decisions=%+v", decisions)
	}
	for _, decision := range decisions {
		if decision.WouldSkip || decision.Enforced {
			t.Fatalf("unproved test was considered skippable: %+v", decision)
		}
	}
	log, err := ledger.Open(filepath.Join(root, "ledger.jsonl"))
	if err != nil {
		t.Fatal(err)
	}
	defer log.Close()
	results := []ledger.Result{{ID: "./p/TestOne", Status: "passed", Seconds: 0.1},
		{ID: "./p/TestTwo/child", Status: "passed"}}
	if err := shadow.compare(results, true, log); err != nil {
		t.Fatal(err)
	}
	comparison, err := shadow.store.ReadComparison("run", "./p/TestOne")
	if err != nil || !comparison.Fresh.Completed || !comparison.Fresh.Passed ||
		len(comparison.Decisions) != 3 {
		t.Fatalf("comparison=%+v error=%v", comparison, err)
	}
}

func TestQuickAuditDisablementTurnsRuleOff(t *testing.T) {
	root := t.TempDir()
	store := verifyfull.AuditStore{Dir: filepath.Join(root, ".cache/verify/full-audit")}
	if err := store.Disable(verifyfull.AuditRegression{Rule: proof.ExactRepeat, RunID: "audit",
		AnchorID: "cold", TestID: "./p/TestOne", Detail: "mismatch"}); err != nil {
		t.Fatal(err)
	}
	disabled, err := store.Disabled()
	if err != nil {
		t.Fatal(err)
	}
	test := selector.Test{Package: "./p", Name: "TestOne"}
	image := slot.Image{Digest: "new", Sealed: true, Level: slot.Quick}
	shadow, err := newShadowRun(root, "run", []selector.Test{test}, image, nil,
		map[proof.Rule]bool{proof.ExactRepeat: true}, disabled)
	if err != nil {
		t.Fatal(err)
	}
	old := proof.ImageEvidence{Image: "old", Sealed: true, BoundToImage: true,
		Binary: "binary", Environment: "env", BuildConfiguration: "build", NonCompiler: "closure",
		Inputs: maps.InputSet{Digest: "inputs", Complete: true}}
	now := old
	now.Image = "new"
	shadow.bound[test.ID()] = proof.TestEvidence{Previous: proof.PreviousPass{TestID: test.ID(),
		RunID: "previous", Fresh: true, Passed: true, ImageEvidence: old}, Current: now, Kind: "go",
		Class: "ordinary", ClassificationKnown: true, NativeKnown: true, Deterministic: true}
	shadow.passes[test.ID()] = evidence.Pass{OutputDigest: evidence.Digest([]byte("pass"))}
	result, err := shadow.Skip(context.Background(), test.ID())
	if err != nil || result != "" {
		t.Fatalf("disabled proof=%q error=%v", result, err)
	}
	for _, decision := range shadow.engine.Decisions() {
		if decision.Rule == proof.ExactRepeat {
			t.Fatalf("disabled rule reached shadow mode: %+v", decision)
		}
	}
}

func TestShadowLoadsOnlyLedgerBoundPasses(t *testing.T) {
	const previous = "20261109T010203-0123456789abcdef"
	test := selector.Test{Package: "./p", Name: "TestOne"}
	for _, tc := range []struct {
		name, fault string
		wantPass    bool
		complete    bool
	}{
		{name: "bound incomplete observation", wantPass: true},
		{name: "complete observation and environment contract", wantPass: true, complete: true},
		{name: "complete observation without environment contract", fault: "no_contract", complete: true},
		{name: "wrong receipt image", fault: "image"},
		{name: "duplicate ledger event", fault: "duplicate"},
		{name: "approved skipped child", fault: "approved_child"},
		{name: "damaged pass", fault: "damage"},
		{name: "failed receipt", fault: "failed"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			root := t.TempDir()
			dir := filepath.Join(root, ".cache/verify/runs", previous)
			if err := os.MkdirAll(dir, 0o700); err != nil {
				t.Fatal(err)
			}
			store, err := evidence.NewStore(root)
			if err != nil {
				t.Fatal(err)
			}
			digest := evidence.Digest([]byte("value"))
			binding := evidence.Binding{Test: test, ImageDigest: "sha256:" + digest,
				ImageLevel: slot.Quick, Binary: digest, Environment: digest,
				BuildConfiguration: digest}
			pass := evidence.Pass{Schema: "tetra.verify.pass.v2", RunID: previous, Binding: binding,
				Passed: true, OutputDigest: digest, LedgerDigest: digest, Seconds: 2,
				Observation: maps.Observation{TestID: test.ID(), TestLog: []byte("# test log\n"),
					InputReasons: []string{"child reads not observed"}}}
			if tc.complete {
				pass.Inputs = maps.InputSet{Complete: true, Digest: digest}
				pass.Observation.InputReasons = nil
				pass.Observation.TestLogComplete, pass.Observation.ModulesComplete = true, true
				pass.Observation.ProcessesComplete, pass.Observation.EnvironmentComplete = true, true
				pass.Observation.OtherReadsComplete, pass.Observation.ImmutableInputs = true, true
			}
			if err := store.WritePass(pass); err != nil {
				t.Fatal(err)
			}
			if tc.fault == "damage" {
				path := filepath.Join(root, ".cache/verify/evidence/pass",
					evidence.Digest([]byte(previous+"\x00"+test.ID()))+".json")
				if err := os.WriteFile(path, []byte("{"), 0o600); err != nil {
					t.Fatal(err)
				}
			}
			if tc.fault == "image" {
				binding.ImageDigest = "sha256:" + evidence.Digest([]byte("other"))
			}
			detail, _ := json.Marshal(binding)
			log, err := ledger.Open(filepath.Join(dir, "ledger.jsonl"))
			if err != nil {
				t.Fatal(err)
			}
			event := ledger.Event{Kind: "recorded_pass", Test: test.ID(), Detail: string(detail), Seconds: 2}
			if err := log.Append(event); err != nil {
				t.Fatal(err)
			}
			if tc.complete && tc.fault != "no_contract" {
				if err := recordEnvironmentContract(log, pass); err != nil {
					t.Fatal(err)
				}
			}
			if tc.fault == "duplicate" {
				if err := log.Append(event); err != nil {
					t.Fatal(err)
				}
			}
			status := "passed"
			if tc.fault == "failed" {
				status = "failed"
			}
			if err := log.Append(ledger.Event{Kind: "end", Status: status}); err != nil {
				t.Fatal(err)
			}
			if err := log.Close(); err != nil {
				t.Fatal(err)
			}
			result := ledger.Result{ID: test.ID(), Status: status}
			receipt := ledger.Receipt{Schema: "tetra.verify.receipt.v1", Run: previous,
				Status: status, Image: "sha256:" + digest, CaptureLevel: slot.Quick,
				Sealed: true, Results: []ledger.Result{result}}
			if tc.fault == "approved_child" {
				receipt.Results = append(receipt.Results, ledger.Result{ID: test.ID() + "/child",
					Status: "approved-skip", Detail: "fixture missing (env_unset: FIXTURE empty)"})
			}
			if err := ledger.WriteReceipt(dir, receipt); err != nil {
				t.Fatal(err)
			}
			action := "pass"
			if status == "failed" {
				action = "fail"
			}
			line := `{"Action":"` + action + `","Package":"tetra_language/p","Test":"TestOne"}` + "\n"
			if tc.fault == "approved_child" {
				line += `{"Action":"output","Package":"tetra_language/p",` +
					`"Test":"TestOne/child","Output":"p_test.go:1: fixture missing\n"}` + "\n" +
					`{"Action":"skip","Package":"tetra_language/p","Test":"TestOne/child"}` + "\n"
			}
			if err := os.WriteFile(filepath.Join(dir, "results.jsonl"), []byte(line), 0o600); err != nil {
				t.Fatal(err)
			}
			current := slot.Image{Digest: "sha256:" + digest, Sealed: true, Level: slot.Quick}
			shadow, err := newShadowRun(root, "current", []selector.Test{test}, current, nil, nil, nil)
			if err != nil {
				t.Fatal(err)
			}
			_, found := shadow.passes[test.ID()]
			if found != tc.wantPass {
				t.Fatalf("found=%t reason=%s", found, shadow.reasons[test.ID()])
			}
			// The second walk reads the stored summary and must agree with the full read.
			storedBefore, fullBefore := ledger.SummaryReads()
			again, err := newShadowRun(root, "current", []selector.Test{test}, current, nil, nil, nil)
			storedAfter, fullAfter := ledger.SummaryReads()
			if err != nil || !reflect.DeepEqual(again.passes, shadow.passes) ||
				storedAfter != storedBefore+1 || fullAfter != fullBefore {
				t.Fatalf("summary walk differs: error=%v stored=%d full=%d", err,
					storedAfter-storedBefore, fullAfter-fullBefore)
			}
			if skipped, err := shadow.Skip(context.Background(), test.ID()); err != nil || skipped != "" {
				t.Fatalf("skip=%q error=%v", skipped, err)
			}
			if tc.wantPass && !tc.complete &&
				!strings.Contains(shadow.reasons[test.ID()], "child reads not observed") {
				t.Fatalf("missing observed reason: %s", shadow.reasons[test.ID()])
			}
			if tc.wantPass && !tc.complete {
				anchor := verifyfull.Anchor{Receipt: receipt, Proof: proof.Anchor{ID: "1",
					Image: receipt.Image, Finished: true, Cold: true,
					Tests: map[string]proof.AnchorTest{test.ID(): {Status: "passed"}}}}
				anchor.Receipt.EnvironmentDigest = "environment"
				lease := proofLeaseFixture{image: slot.Image{Digest: current.Digest,
					Level: slot.Full, Sealed: true, GitTree: "tree"}}
				bound, err := (fullProofBinder{root: root}).Bind(context.Background(), lease,
					anchor, []string{test.ID()}, "environment")
				if err != nil {
					t.Fatal(err)
				}
				full := bound.(*fullBoundProofs)
				if full.passes[test.ID()].OutputDigest != digest {
					t.Fatal("full shadow did not load the cold run's pass")
				}
				if err := full.BeginShadow("full-current"); err != nil {
					t.Fatal(err)
				}
				decision, _, err := full.Decide(context.Background(), "merge.go", test.ID())
				if err != nil || decision.WouldSkip ||
					!strings.Contains(decision.Detail, "child reads not observed") {
					t.Fatalf("full decision=%+v err=%v", decision, err)
				}
				results := map[string][]ledger.Result{"merge.go": {{ID: test.ID(), Status: "passed"}}}
				recorded, err := full.FinishShadow(results)
				if err != nil || len(recorded) != 1 || len(recorded[0].Decisions) != 3 {
					t.Fatalf("full shadow=%+v err=%v", recorded, err)
				}
			}
			log, err = ledger.Open(filepath.Join(root, "comparison-log"))
			if err != nil {
				t.Fatal(err)
			}
			fresh := []ledger.Result{{ID: test.ID(), Status: "passed"}}
			if err := shadow.compare(fresh, true, log); err != nil {
				t.Fatal(err)
			}
			_ = log.Close()
			comparison, err := store.ReadComparison("current", test.ID())
			if err != nil || (comparison.PreviousOutput != "") != tc.wantPass {
				t.Fatalf("comparison=%+v err=%v", comparison, err)
			}
		})
	}
}

type shadowBinaryProbe struct {
	job    verifyexec.Job
	mutate func()
}

func (p *shadowBinaryProbe) Run(_ context.Context, job verifyexec.Job) (verifyexec.Outcome, error) {
	p.job = job
	if p.mutate != nil {
		p.mutate()
	}
	return verifyexec.Outcome{}, nil
}

func TestShadowRunsThePreparedTestBinary(t *testing.T) {
	root := t.TempDir()
	path := filepath.Join(root, "test-binary")
	if err := os.WriteFile(path, []byte("binary"), 0o700); err != nil {
		t.Fatal(err)
	}
	probe := &shadowBinaryProbe{}
	executor := shadowTestExecutor{inner: probe, imagePath: root,
		binaries: map[string]shadowBinary{
			"./pkg": {path: path, digest: evidence.Digest([]byte("binary"))}}}
	job := verifyexec.Job{Argv: []string{"go", "test", "-json", "-count=1", "-p=1",
		"-run", "^(TestOne)$", "./pkg"}, Env: []string{"PATH=" + os.Getenv("PATH")}}
	if _, err := executor.Run(context.Background(), job); err != nil {
		t.Fatal(err)
	}
	if probe.job.Dir != filepath.Join(root, "pkg") || len(probe.job.Argv) != 12 ||
		probe.job.Argv[5] != "tetra_language/pkg" || probe.job.Argv[6] != path ||
		probe.job.Argv[7] != "-test.paniconexit0" || probe.job.Argv[9] != "-test.timeout=10m0s" ||
		probe.job.Argv[11] != "-test.run=^(TestOne)$" {
		t.Fatalf("executed job = %+v", probe.job)
	}
	probe.mutate = func() { _ = os.WriteFile(path, []byte("changed"), 0o700) }
	if _, err := executor.Run(context.Background(), job); err == nil {
		t.Fatal("accepted a binary changed during execution")
	}
	if _, err := executor.Run(context.Background(), job); err == nil {
		t.Fatal("accepted a binary changed before execution")
	}
}

func TestNativeClassificationRequiresCompleteExecutionObservation(t *testing.T) {
	binary := evidence.Digest([]byte("binary"))
	initial := maps.ObservedInput{Operation: "execute", Snapshot: `{"open":"file:493:` + binary + `"}`}
	for _, tc := range []struct {
		name   string
		change func(*evidence.Pass)
		native bool
		known  bool
	}{
		{"only test binary", func(*evidence.Pass) {}, false, true},
		{"compiler entry", func(p *evidence.Pass) { p.LedgerDigest = evidence.Digest([]byte("entry")) },
			true, true},
		{"another executable", func(p *evidence.Pass) {
			p.Observation.ObservedInputs = append(p.Observation.ObservedInputs,
				maps.ObservedInput{Operation: "execute", Snapshot: `{"open":"file:493:other"}`})
		}, true, true},
		{"missing test binary", func(p *evidence.Pass) { p.Observation.ObservedInputs = nil },
			false, false},
		{"incomplete input map", func(p *evidence.Pass) { p.Inputs.Complete = false }, false, false},
		{"partial detached child", func(p *evidence.Pass) {
			p.Inputs.Complete, p.Inputs.CompleteExceptDetached = false, true
			p.Observation.CompleteExceptDetached = true
			p.Observation.DetachedChildren = []maps.DetachedChild{{Path: "/native"}}
			p.Observation.ProcessesComplete, p.Observation.OtherReadsComplete = false, false
		}, true, true},
		{"partial without child", func(p *evidence.Pass) {
			p.Inputs.Complete, p.Inputs.CompleteExceptDetached = false, true
			p.Observation.CompleteExceptDetached = true
		}, false, false},
		{"incomplete processes", func(p *evidence.Pass) { p.Observation.ProcessesComplete = false },
			false, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			pass := evidence.Pass{Binding: evidence.Binding{Binary: binary},
				LedgerDigest: evidence.Digest(nil), Inputs: maps.InputSet{Complete: true},
				Observation: maps.Observation{ProcessesComplete: true, OtherReadsComplete: true,
					ObservedInputs: []maps.ObservedInput{initial}}}
			tc.change(&pass)
			native, known := nativeFromObservation(pass)
			if native != tc.native || known != tc.known {
				t.Fatalf("native=%t known=%t", native, known)
			}
		})
	}
}

func TestCompatibleInputFingerprint(t *testing.T) {
	for _, tc := range []struct {
		name    string
		version int
		inputs  []maps.ObservedInput
		want    bool
	}{
		{"current lookup", maps.InputFingerprintVersion,
			[]maps.ObservedInput{{Operation: "lookup"}}, true},
		{"old lookup", 0, []maps.ObservedInput{{Operation: "lookup"}}, false},
		{"old failed lookup", 0, []maps.ObservedInput{{Operation: "lookup", Errno: 2}}, true},
		{"old read", 0, []maps.ObservedInput{{Operation: "read"}}, true},
		{"unknown future version", maps.InputFingerprintVersion + 1, nil, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			pass := evidence.Pass{Inputs: maps.InputSet{FingerprintVersion: tc.version},
				Observation: maps.Observation{ObservedInputs: tc.inputs}}
			if got := compatibleInputFingerprint(pass); got != tc.want {
				t.Fatalf("compatible=%t, want %t", got, tc.want)
			}
		})
	}
}

func TestClosureDigestSeparatesCompilerAndTestInputs(t *testing.T) {
	root := t.TempDir()
	write := func(name, value string) {
		t.Helper()
		path := filepath.Join(root, name)
		if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(value), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	write("go.work", "go 1.26.0\n")
	write("compiler/compiler.go", "compiler")
	write("compiler/compiler_test.go", "test")
	write("compiler/data.txt", "compiler data")
	write("helper/helper.go", "helper")
	write("tools/cmd/verify/main.go", "verifier")
	write("tools/internal/verify/hooks.go", "runner")
	write("scripts/ci/verify", "launcher")
	worker := []closurePackage{
		{Dir: filepath.Join(root, "compiler"), ImportPath: "tetra_language/compiler",
			GoFiles: []string{"compiler.go"}, EmbedFiles: []string{"data.txt"}},
		{Dir: filepath.Join(root, "helper"), ImportPath: "tetra_language/helper",
			GoFiles: []string{"helper.go"}},
	}
	tests := []closurePackage{
		{Dir: filepath.Join(root, "compiler"), ImportPath: "tetra_language/compiler",
			ForTest: "tetra_language/compiler", GoFiles: []string{"compiler.go", "compiler_test.go"}},
		{Dir: filepath.Join(root, "helper"), ImportPath: "tetra_language/helper",
			GoFiles: []string{"helper.go"}},
	}
	encode := func(packages []closurePackage) []byte {
		t.Helper()
		var raw []byte
		for _, pkg := range packages {
			data, err := json.Marshal(pkg)
			if err != nil {
				t.Fatal(err)
			}
			raw = append(raw, data...)
			raw = append(raw, '\n')
		}
		return raw
	}
	calculate := func() closureRecord {
		t.Helper()
		record, err := closureDigest(root, "./compiler", encode(tests), encode(worker))
		if err != nil {
			t.Fatal(err)
		}
		return record
	}
	baseline := calculate()
	write("compiler/compiler.go", "changed compiler")
	afterCompiler := calculate()
	if baseline.NonCompiler != afterCompiler.NonCompiler ||
		baseline.CompilerNonGo != afterCompiler.CompilerNonGo {
		t.Fatal("compiler Go source was included in the non-compiler inputs")
	}
	write("compiler/compiler_test.go", "changed test")
	afterTest := calculate()
	if baseline.NonCompiler == afterTest.NonCompiler {
		t.Fatal("test source change was not bound")
	}
	write("tools/cmd/verify/main.go", "changed verifier")
	if afterTest.NonCompiler == calculate().NonCompiler {
		t.Fatal("verifier source change was not bound")
	}
	write("tools/cmd/verify/main.go", "verifier")
	write("helper/helper.go", "changed shared helper")
	if afterTest.NonCompiler == calculate().NonCompiler {
		t.Fatal("non-compiler dependency shared with the worker was not bound")
	}
	write("compiler/data.txt", "changed data")
	if baseline.CompilerNonGo == calculate().CompilerNonGo {
		t.Fatal("compiler non-Go input change was not bound")
	}
}

func TestReplayLookupSourceRejectsMissingAndSymbolicPaths(t *testing.T) {
	root := t.TempDir()
	if got := replayLookupSource(root); got != "" {
		t.Fatalf("missing lookup source has digest %q", got)
	}
	dir := filepath.Join(root, "compiler", "internal", "module")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, "loader.go")
	content := []byte("lookup source")
	if err := os.WriteFile(path, content, 0o600); err != nil {
		t.Fatal(err)
	}
	if got := replayLookupSource(root); got != evidence.Digest(content) {
		t.Fatalf("lookup source digest = %q", got)
	}
	if err := os.Rename(path, path+".actual"); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(path+".actual", path); err != nil {
		t.Fatal(err)
	}
	if got := replayLookupSource(root); got != "" {
		t.Fatalf("symbolic lookup source has digest %q", got)
	}
}

func TestReplayContextRequiresCurrentEnvironmentAndEachEntry(t *testing.T) {
	root := t.TempDir()
	const run = "20261109T010205-0123456789abcdef"
	runPath := filepath.Join(root, ".cache", "verify", "runs", run)
	replayDir := filepath.Join(runPath, "replay", "test")
	if err := os.MkdirAll(replayDir, 0o700); err != nil {
		t.Fatal(err)
	}
	image := filepath.Join(root, "image")
	replay := shadowReplay{root: root, imagePath: image, env: []string{
		"PATH=" + os.Getenv("PATH"), "HOME=" + root}}
	env, err := goTestEnvironment(replay.env, filepath.Join(image, "p"))
	if err != nil {
		t.Fatal(err)
	}
	sort.Strings(env)
	envJSON, _ := json.Marshal(env)
	snapshot, _ := json.Marshal(struct {
		Schema string   `json:"schema"`
		Values []string `json:"values"`
	}{"tetra.test.environment.v1", env})
	snapshotPath := filepath.Join(replayDir, "snapshot")
	if err := os.WriteFile(snapshotPath, snapshot, 0o600); err != nil {
		t.Fatal(err)
	}
	snapshotDigest := evidence.Digest(snapshot)
	entry := map[string]any{"test": "./p/TestContext", "env_digest": evidence.Digest(envJSON),
		"runtime_digest": evidence.Digest([]byte("runtime")), "build": map[string]any{
			"process_args":         []string{"test.test", "-test.run=TestContext"},
			"environment_snapshot": map[string]string{"digest": snapshotDigest}}}
	entryJSON, _ := json.Marshal(entry)
	ledgerPath := filepath.Join(replayDir, "entry.jsonl")
	if err := os.WriteFile(ledgerPath, append(entryJSON, '\n'), 0o600); err != nil {
		t.Fatal(err)
	}
	baseline := replayBaseline{Run: run, Test: "./p/TestContext",
		Ledger:       replayArtifact{Path: "replay/test/entry.jsonl"},
		Environments: []replayArtifact{{Path: "replay/test/snapshot", SHA256: snapshotDigest}}}
	got, err := replay.currentReplayContext(baseline)
	if err != nil || got.environment != evidence.Digest(envJSON) || got.snapshot != snapshotDigest ||
		got.arguments == "" || got.runtime == "" {
		t.Fatalf("context=%+v error=%v", got, err)
	}
	build := entry["build"].(map[string]any)
	build["process_args"] = []string{"test.test", "--", "child"}
	entryJSON, _ = json.Marshal(entry)
	if err := os.WriteFile(ledgerPath, append(entryJSON, '\n'), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := replay.currentReplayContext(baseline); err == nil ||
		!strings.Contains(err.Error(), "self-exec invariant") {
		t.Fatalf("unsafe replay arguments were accepted: %v", err)
	}
	build["process_args"] = []string{"test.test", "-test.run=TestContext"}
	entryJSON, _ = json.Marshal(entry)
	if err := os.WriteFile(ledgerPath, append(entryJSON, '\n'), 0o600); err != nil {
		t.Fatal(err)
	}
	replay.env = append(replay.env, "CHANGED=value")
	if _, err := replay.currentReplayContext(baseline); err == nil ||
		!strings.Contains(err.Error(), "CHANGED") || strings.Contains(err.Error(), "value") {
		t.Fatalf("changed job environment diagnostic: %v", err)
	}
	replay.env = replay.env[:len(replay.env)-1]
	entry["env_digest"] = evidence.Digest([]byte("other"))
	entryJSON, _ = json.Marshal(entry)
	if err := os.WriteFile(ledgerPath, append(entryJSON, '\n'), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := replay.currentReplayContext(baseline); err == nil {
		t.Fatal("accepted a compiler entry with a different environment")
	}
}
