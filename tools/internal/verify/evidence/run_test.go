package evidence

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

	verifyexec "tetra_language/tools/internal/verify/exec"
	"tetra_language/tools/internal/verify/maps"
	"tetra_language/tools/internal/verify/selector"
	"tetra_language/tools/internal/verify/slot"
)

type fakeRecordExecutor struct {
	t         *testing.T
	status    string
	unknown   bool
	detached  bool
	freeRun   bool
	untraced  bool
	external  string
	outputDir *string
	wantTmp   string
	wantGoTmp string
}

func (f fakeRecordExecutor) Run(_ context.Context, job verifyexec.Job) (verifyexec.Outcome, error) {
	f.t.Helper()
	base := 4
	if f.untraced || len(job.Argv) == 5 {
		base = 0
	}
	if job.Class != "interactive" || len(job.Argv) != base+5 ||
		job.Argv[base+1] != "-test.run=^TestA$" {
		f.t.Fatalf("unexpected recording job: %+v", job)
	}
	env := strings.Join(job.Env, "\n")
	var tmp, gotmp, ledger string
	for _, entry := range job.Env {
		if strings.HasPrefix(entry, "TMPDIR=") {
			tmp = strings.TrimPrefix(entry, "TMPDIR=")
		}
		if strings.HasPrefix(entry, "GOTMPDIR=") {
			gotmp = strings.TrimPrefix(entry, "GOTMPDIR=")
		}
		if strings.HasPrefix(entry, "TETRA_TEST_ENTRY_LEDGER=") {
			ledger = strings.TrimPrefix(entry, "TETRA_TEST_ENTRY_LEDGER=")
		}
	}
	if tmp != f.wantTmp || gotmp != f.wantGoTmp {
		f.t.Fatalf("recording changed TMPDIR or GOTMPDIR: %q, %q", tmp, gotmp)
	}
	dir := filepath.Dir(ledger)
	entries, err := os.ReadDir(dir)
	if err != nil || len(entries) != 2 ||
		entries[0].Name() != "entry.jsonl" || entries[1].Name() != "test.log" {
		f.t.Fatalf("recording output directory is not fresh: %s, %v", dir, err)
	}
	if f.outputDir != nil {
		*f.outputDir = dir
		if err := os.WriteFile(filepath.Join(dir, "created"), []byte("test"), 0o600); err != nil {
			f.t.Fatal(err)
		}
	}
	if !strings.Contains(env, "TETRA_TEST_ENTRY_TEST=./compiler/example/TestA") {
		f.t.Fatalf("wrong canonical ID: %s", env)
	}
	testLog := "# test log\n"
	if f.freeRun {
		testLog += "open " + ledger + "\n"
	}
	if err := os.WriteFile(strings.TrimPrefix(job.Argv[base+4], "-test.testlogfile="),
		[]byte(testLog), 0o600); err != nil {
		f.t.Fatal(err)
	}
	binary, _ := os.ReadFile(job.Argv[base])
	trace := TraceReport{Schema: "tetra.verify.process-trace.v1", Complete: true,
		InputsComplete: true, Paths: []PathObservation{{Operation: "open", Path: job.Argv[base]}},
		Executions: []Execution{{PID: 1, Digest: Digest(binary)}}}
	if f.detached {
		trace.Complete, trace.InputsComplete = false, false
		trace.CompleteExceptDetached, trace.InputsCompleteExceptDetached = true, true
		trace.DetachedChildren = []Execution{{PID: 2, Path: "/built/helper", Digest: Digest(binary)}}
		if f.freeRun {
			trace.FreeRunIntervals = 1
		}
	}
	if f.external != "" {
		snapshot, err := maps.SnapshotObserved(f.external, "open", 0)
		if err != nil {
			f.t.Fatal(err)
		}
		trace.Paths = append(trace.Paths, PathObservation{Operation: "open", Path: f.external,
			Snapshot: snapshot})
		if err := os.WriteFile(f.external, []byte("changed"), 0o600); err != nil {
			f.t.Fatal(err)
		}
	}
	if f.unknown {
		trace.Executions = append(trace.Executions, Execution{PID: 2, Digest: Digest([]byte("other"))})
	}
	if f.status == "FAIL" {
		trace.ExitCode = 1
	}
	if base != 0 {
		data, _ := json.Marshal(trace)
		if err := os.WriteFile(job.Argv[2], data, 0o600); err != nil {
			f.t.Fatal(err)
		}
	}
	_, _ = fmt.Fprintf(job.Stdout, "=== RUN   TestA\n--- %s: TestA (0.01s)\n%s\n",
		f.status, f.status)
	start := time.Now()
	return verifyexec.Outcome{ExitCode: trace.ExitCode, StartedAt: start,
		EndedAt: start.Add(time.Second)}, nil
}

func TestRecordOneNamedTest(t *testing.T) {
	for _, tc := range []struct {
		name, status string
		unknown      bool
		untraced     bool
		external     bool
		wantPass     bool
		complete     bool
	}{
		{"pass", "PASS", false, false, false, true, true},
		{"unknown child", "PASS", true, false, false, true, true},
		{"detached child", "PASS", false, false, false, true, false},
		{"detached child free-run output", "PASS", false, false, false, true, false},
		{"detached child with external drift", "PASS", false, false, true, true, false},
		{"external drift", "PASS", false, false, true, true, false},
		{"untraced", "PASS", false, true, false, true, false},
		{"fail", "FAIL", false, false, false, false, false},
		{"skip", "SKIP", false, false, false, false, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			root := t.TempDir()
			binary := filepath.Join(root, "test-binary")
			if err := os.WriteFile(binary, []byte("binary"), 0o600); err != nil {
				t.Fatal(err)
			}
			work := filepath.Join(root, ".cache", "work")
			if err := os.MkdirAll(work, 0o700); err != nil {
				t.Fatal(err)
			}
			if err := os.Mkdir(filepath.Join(work, "telemetry"), 0o700); err != nil {
				t.Fatal(err)
			}
			store, _ := NewStore(root)
			var streamed bytes.Buffer
			test := selector.Test{Package: "./compiler/example", Name: "TestA"}
			image := slot.Image{Digest: "sha256:" + Digest([]byte("image")),
				Level: slot.Quick, Sealed: true}
			req := RecordRequest{RunID: "run", ImageRoot: root, Binary: binary,
				TraceBinary: "/bin/true", LedgerPath: filepath.Join(work, "ledger"),
				TestLogPath: filepath.Join(work, "testlog"), TracePath: filepath.Join(work, "trace"),
				Test: test, Image: image, Environment: []string{"PATH=/bin",
					"TEST_TELEMETRY_DIR=" + filepath.Join(work, "telemetry")},
				BuildConfiguration: []byte("configuration"), Class: "interactive",
				Manifest: maps.ScriptManifest{Schema: "tetra.verify.script-inputs.v1",
					Tests: map[string][]maps.Script{}},
				Attestation: InputAttestation{CompilerEntriesComplete: true, OtherReadsComplete: true,
					ImmutableInputs: true}, Untraced: tc.untraced, Stdout: &streamed}
			var outputDir string
			fake := fakeRecordExecutor{t: t, status: tc.status, unknown: tc.unknown,
				untraced: tc.untraced, outputDir: &outputDir,
				detached: strings.HasPrefix(tc.name, "detached child"),
				freeRun:  strings.Contains(tc.name, "free-run")}
			if tc.external {
				fake.external = filepath.Join(t.TempDir(), "external")
				if err := os.WriteFile(fake.external, []byte("before"), 0o600); err != nil {
					t.Fatal(err)
				}
			}
			result, err := Record(context.Background(), fake, store, req)
			if err != nil {
				t.Fatal(err)
			}
			if _, err := os.Stat(outputDir); !os.IsNotExist(err) {
				t.Fatalf("recording output directory was not removed: %s, %v", outputDir, err)
			}
			if result.RetriedUntraced != (tc.status == "FAIL" && !tc.untraced) {
				t.Fatalf("unexpected untraced retry state: %+v", result)
			}
			if (result.Pass != nil) != tc.wantPass {
				t.Fatalf("result = %+v", result)
			}
			if !strings.Contains(streamed.String(), "=== RUN   TestA\n") {
				t.Fatal("test output was not streamed")
			}
			if result.Pass != nil {
				if result.Pass.Inputs.Complete != tc.complete {
					t.Fatalf("inputs = %+v, refusals %v", result.Pass.Inputs, result.Refusals)
				}
				if !tc.untraced && len(result.Pass.Observation.ObservedInputs) < 1 {
					t.Fatalf("missing observed path: %+v", result.Pass.Observation)
				}
				if tc.complete && len(result.Pass.Observation.InputReasons) != 0 {
					t.Fatalf("complete observation has refusals: %+v", result.Pass.Observation)
				}
				if fake.detached && result.Pass.Inputs.CompleteExceptDetached == tc.external {
					t.Fatalf("wrong detached input state: %+v", result.Pass.Inputs)
				}
				if fake.freeRun && (result.Pass.Observation.FreeRunIntervals != 1 ||
					len(result.Refusals) != 0) {
					t.Fatalf("free-run output was not kept as scratch: %+v", result)
				}
				if tc.external && !strings.Contains(strings.Join(result.Refusals, "\n"),
					"mutable input changed during the test") {
					t.Fatalf("missing external drift refusal: %v", result.Refusals)
				}
				if _, err := store.ReadPass("run", result.Pass.Binding); err != nil {
					t.Fatal(err)
				}
			}
		})
	}
}

func TestRecordOutputEnvironmentStable(t *testing.T) {
	root := t.TempDir()
	work := filepath.Join(root, ".cache", "work")
	if err := os.MkdirAll(filepath.Join(work, "telemetry"), 0o700); err != nil {
		t.Fatal(err)
	}
	binary := filepath.Join(root, "binary")
	if err := os.WriteFile(binary, []byte("binary"), 0o600); err != nil {
		t.Fatal(err)
	}
	store, err := NewStore(root)
	if err != nil {
		t.Fatal(err)
	}
	test := selector.Test{Package: "./compiler/example", Name: "TestA"}
	image := slot.Image{Digest: "sha256:" + Digest([]byte("image")), Level: slot.Quick, Sealed: true}
	req := RecordRequest{ImageRoot: root, Binary: binary, TraceBinary: "/bin/true", Test: test,
		Image: image, Environment: []string{"TMPDIR=/original/tmp", "GOTMPDIR=/original/gotmp",
			"TEST_TELEMETRY_DIR=" + filepath.Join(work, "telemetry")},
		BuildConfiguration: []byte("configuration"), Class: "interactive",
		Manifest: maps.ScriptManifest{Schema: "tetra.verify.script-inputs.v1",
			Tests: map[string][]maps.Script{}}}
	run := func(name string) (RecordResult, string) {
		t.Helper()
		dir := filepath.Join(work, name)
		if err := os.Mkdir(dir, 0o700); err != nil {
			t.Fatal(err)
		}
		req.RunID = name
		req.LedgerPath, req.TestLogPath = filepath.Join(dir, "ledger"), filepath.Join(dir, "log")
		req.TracePath = filepath.Join(dir, "trace")
		var outputDir string
		result, err := Record(context.Background(),
			fakeRecordExecutor{t: t, status: "PASS", outputDir: &outputDir,
				wantTmp: "/original/tmp", wantGoTmp: "/original/gotmp"}, store, req)
		if err != nil || result.Pass == nil || !result.Pass.Inputs.Complete {
			t.Fatalf("record %s: %+v, %v", name, result, err)
		}
		return result, outputDir
	}
	first, firstScratch := run("first")
	second, secondScratch := run("second")
	if firstScratch != secondScratch ||
		first.Pass.Binding.Environment != second.Pass.Binding.Environment ||
		first.Pass.Inputs != second.Pass.Inputs {
		t.Fatal("a fresh scratch changed an otherwise identical environment or input map")
	}
	if err := os.Mkdir(firstScratch, 0o700); err != nil {
		t.Fatal(err)
	}
	sentinel := filepath.Join(firstScratch, "sentinel")
	if err := os.WriteFile(sentinel, []byte("keep"), 0o600); err != nil {
		t.Fatal(err)
	}
	_, fallback := run("collision")
	if fallback == firstScratch {
		t.Fatal("reused an existing scratch directory")
	}
	if data, err := os.ReadFile(sentinel); err != nil || string(data) != "keep" {
		t.Fatalf("changed existing scratch data: %q, %v", data, err)
	}
}

func TestRecordOutputCleanupRejectsReplacement(t *testing.T) {
	parent := t.TempDir()
	path, remove, err := newRecordOutputDir(parent, "identity")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(path, path+"-moved"); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(path, 0o700); err != nil {
		t.Fatal(err)
	}
	sentinel := filepath.Join(path, "sentinel")
	if err := os.WriteFile(sentinel, []byte("keep"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := remove(); err == nil {
		t.Fatal("removed a replacement scratch directory")
	}
	if data, err := os.ReadFile(sentinel); err != nil || string(data) != "keep" {
		t.Fatalf("replacement directory changed: %q, %v", data, err)
	}
}

type refusedTraceExecutor struct {
	t             *testing.T
	calls         int
	tracedFailure bool
}

func (f *refusedTraceExecutor) Run(_ context.Context,
	job verifyexec.Job) (verifyexec.Outcome, error) {
	f.t.Helper()
	f.calls++
	ledger := ""
	for _, assignment := range job.Env {
		if strings.HasPrefix(assignment, "TETRA_TEST_ENTRY_LEDGER=") {
			ledger = strings.TrimPrefix(assignment, "TETRA_TEST_ENTRY_LEDGER=")
		}
	}
	base := 4
	if f.calls == 2 {
		base = 0
	}
	log := strings.TrimPrefix(job.Argv[base+4], "-test.testlogfile=")
	if f.calls == 1 {
		for _, path := range []string{ledger, log} {
			if err := os.WriteFile(path, []byte("partial"), 0o600); err != nil {
				f.t.Fatal(err)
			}
		}
		trace := TraceReport{Reason: "restricted syscall",
			Paths: []PathObservation{{Operation: "open", Path: "/interrupted"}}}
		exit := 125
		if f.tracedFailure {
			binary, err := os.ReadFile(job.Argv[4])
			if err != nil {
				f.t.Fatal(err)
			}
			trace = TraceReport{Schema: "tetra.verify.process-trace.v1", Complete: true, ExitCode: 1,
				Executions: []Execution{{PID: 1, Digest: Digest(binary)}}}
			exit = 1
		}
		data, _ := json.Marshal(trace)
		if err := os.WriteFile(job.Argv[2], data, 0o600); err != nil {
			f.t.Fatal(err)
		}
		if f.tracedFailure {
			_, _ = fmt.Fprint(job.Stdout, "=== RUN   TestA\n--- FAIL: TestA (0.01s)\nFAIL\n")
		} else {
			_, _ = fmt.Fprint(job.Stdout, "partial output")
		}
		return verifyexec.Outcome{ExitCode: exit}, nil
	}
	if f.calls != 2 || len(job.Argv) != 5 {
		f.t.Fatalf("unexpected untraced retry: %+v", job)
	}
	for _, path := range []string{ledger, log} {
		data, err := os.ReadFile(path)
		if err != nil || len(data) != 0 {
			f.t.Fatalf("retry output %s was not cleared: %q, %v", path, data, err)
		}
	}
	if err := os.WriteFile(log, []byte("# test log\n"), 0o600); err != nil {
		f.t.Fatal(err)
	}
	_, _ = fmt.Fprint(job.Stdout, "=== RUN   TestA\n--- PASS: TestA (0.01s)\nPASS\n")
	now := time.Now()
	return verifyexec.Outcome{StartedAt: now, EndedAt: now.Add(time.Second)}, nil
}

func TestRecordRetriesRefusedTrace(t *testing.T) {
	testRecordRetry(t, false, "restricted syscall")
}

func TestRecordRetriesTraceFailure(t *testing.T) {
	testRecordRetry(t, true, "traced test failed; untraced result decides the verdict")
}

func testRecordRetry(t *testing.T, tracedFailure bool, expectedReason string) {
	t.Helper()
	root := t.TempDir()
	work := filepath.Join(root, ".cache", "work")
	if err := os.MkdirAll(filepath.Join(work, "telemetry"), 0o700); err != nil {
		t.Fatal(err)
	}
	binary := filepath.Join(root, "binary")
	if err := os.WriteFile(binary, []byte("binary"), 0o600); err != nil {
		t.Fatal(err)
	}
	store, err := NewStore(root)
	if err != nil {
		t.Fatal(err)
	}
	executor := &refusedTraceExecutor{t: t, tracedFailure: tracedFailure}
	req := RecordRequest{RunID: "retry", ImageRoot: root, Binary: binary,
		TraceBinary: "/bin/true", LedgerPath: filepath.Join(work, "ledger"),
		TestLogPath: filepath.Join(work, "testlog"), TracePath: filepath.Join(work, "trace"),
		Test: selector.Test{Package: "./compiler/example", Name: "TestA"},
		Image: slot.Image{Digest: "sha256:" + Digest([]byte("image")),
			Level: slot.Quick, Sealed: true},
		Environment:        []string{"TEST_TELEMETRY_DIR=" + filepath.Join(work, "telemetry")},
		BuildConfiguration: []byte("configuration"), Class: "interactive",
		Manifest: maps.ScriptManifest{Schema: "tetra.verify.script-inputs.v1",
			Tests: map[string][]maps.Script{}}}
	result, err := Record(context.Background(), executor, store, req)
	if err != nil || executor.calls != 2 || !result.RetriedUntraced || result.Pass == nil ||
		result.Pass.Inputs.Complete {
		t.Fatalf("retry result: %+v, %v", result, err)
	}
	if result.Pass.Binding.Binary != Digest([]byte("binary")) {
		t.Fatal("the retry did not retain the test binary binding")
	}
	if len(result.Refusals) == 0 || result.Refusals[0] != expectedReason {
		t.Fatalf("lost trace refusal: %+v", result.Refusals)
	}
	if len(result.Refusals) != 1 {
		t.Fatalf("reported a duplicate trace refusal: %+v", result.Refusals)
	}
	reasons := strings.Join(result.Pass.Observation.InputReasons, "\n")
	if !strings.Contains(reasons, expectedReason) {
		t.Fatal("the stored observation lost the trace refusal")
	}
	if len(result.Pass.Observation.ObservedInputs) != 0 {
		t.Fatal("attached paths from the interrupted run to the untraced retry")
	}
}

func TestOutputComparisonKeepsExactBytes(t *testing.T) {
	first := []byte("=== RUN   TestA\n=== RUN   TestA/Sub\n    useful output\n" +
		"    --- PASS: TestA/Sub (0.10s)\n--- PASS: TestA (0.20s)\nPASS\n")
	second := strings.ReplaceAll(string(first), "0.10s", "0.30s")
	status, output := testOutput("TestA", first)
	status2, output2 := testOutput("TestA", []byte(second))
	if status != "pass" || status2 != "pass" || string(output) == string(output2) {
		t.Fatalf("status = %s/%s; duration difference was lost", status, status2)
	}
	_, after := testOutput("TestA", append(first, []byte("post-run output\n")...))
	if string(after) == string(output) {
		t.Fatal("ignored output after the test result")
	}
	if outputDigest([]byte{0xff}, nil) == outputDigest([]byte{0xfe}, nil) {
		t.Fatal("lost a non-UTF-8 output difference")
	}
	status, _ = testOutput("TestA", []byte("testing: warning: no tests to run\nPASS\n"))
	if status != "unknown" {
		t.Fatal("accepted zero tests")
	}
	skipped := []byte("=== RUN   TestA\n=== RUN   TestA/Sub\n--- PASS: TestA (0.00s)\n" +
		"    --- SKIP: TestA/Sub (0.00s)\nPASS\n")
	if status, _ = testOutput("TestA", skipped); status != "unknown" {
		t.Fatal("accepted a skipped subtest as a complete top-level pass")
	}
}

func TestGoTelemetryRequiresRepositoryCache(t *testing.T) {
	root, outside := t.TempDir(), t.TempDir()
	store, _ := NewStore(root)
	cache := filepath.Join(root, ".cache")
	valid := filepath.Join(cache, "telemetry")
	if err := os.MkdirAll(valid, 0o700); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(cache, "link")
	if err := os.Symlink(outside, link); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name, path string
		valid      bool
	}{
		{"missing", "", false},
		{"outside", outside, false},
		{"symlink", link, false},
		{"inside", valid, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			err := requireTelemetryInCache(store, map[string]string{"TEST_TELEMETRY_DIR": tc.path})
			if (err == nil) != tc.valid {
				t.Fatalf("telemetry directory accepted=%t, error=%v", err == nil, err)
			}
		})
	}
}

func TestGoTelemetryAllowsOnlyPrivateDisabledHome(t *testing.T) {
	root, outside := t.TempDir(), t.TempDir()
	store, _ := NewStore(root)
	home := filepath.Join(root, ".cache", "home")
	modeDir := filepath.Join(home, ".config", "go", "telemetry")
	if err := os.MkdirAll(modeDir, 0o700); err != nil {
		t.Fatal(err)
	}
	mode := filepath.Join(modeDir, "mode")
	if err := os.WriteFile(mode, []byte("off\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name string
		env  map[string]string
		want bool
	}{
		{"private", map[string]string{"HOME": home}, true},
		{"outside", map[string]string{"HOME": outside}, false},
		{"xdg override", map[string]string{"HOME": home, "XDG_CONFIG_HOME": outside}, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if err := requireTelemetryInCache(store, tc.env); (err == nil) != tc.want {
				t.Fatalf("accepted=%t err=%v", err == nil, err)
			}
		})
	}
	if err := os.WriteFile(mode, []byte("on\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := requireTelemetryInCache(store, map[string]string{"HOME": home}); err == nil {
		t.Fatal("enabled telemetry was accepted")
	}
}
