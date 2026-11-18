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

	verifyexec "tetra_language/tools/internal/verify/exec"
	"tetra_language/tools/internal/verify/maps"
	"tetra_language/tools/internal/verify/selector"
	"tetra_language/tools/internal/verify/slot"
)

func TestMergeSetProfiles(t *testing.T) {
	parent := "mode: set\nexample/a.go:1.1,2.2 1 0\nexample/a.go:4.1,5.2 2 1\n"
	child := "mode: set\nexample/a.go:1.1,2.2 1 1\n"
	merged, err := MergeSetProfiles(strings.NewReader(parent), strings.NewReader(child))
	if err != nil || !bytes.Contains(merged, []byte("example/a.go:1.1,2.2 1 1\n")) {
		t.Fatalf("merged = %s, %v", merged, err)
	}
	for _, tc := range []struct{ name, profile string }{
		{"wrong mode", "mode: count\nexample/a.go:1.1,2.2 1 1\n"},
		{"empty", "mode: set\n"},
		{"conflicting block", "mode: set\nexample/a.go:1.1,2.2 2 1\n"},
		{"invalid count", "mode: set\nexample/a.go:1.1,2.2 1 2\n"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			_, err := MergeSetProfiles(strings.NewReader(parent), strings.NewReader(tc.profile))
			if err == nil {
				t.Fatal("accepted incomplete or incompatible profile")
			}
		})
	}
}

func TestCoverageOutputKeepsTestMainOutput(t *testing.T) {
	output := []byte("=== RUN   TestA\n--- PASS: TestA (0.00s)\nPASS\n" +
		"coverage: 20.0% of statements\npost-run output\n")
	trimmed, err := withoutCoverageReport(output)
	if err != nil || bytes.Contains(trimmed, []byte("coverage:")) ||
		!bytes.Contains(trimmed, []byte("post-run output\n")) {
		t.Fatalf("trimmed output = %q, %v", trimmed, err)
	}
	if _, err := withoutCoverageReport([]byte("PASS\nno coverage report\n")); err == nil {
		t.Fatal("accepted a missing coverage report")
	}
}

type fakeCoverageExecutor struct {
	t     *testing.T
	calls int
}

func (f *fakeCoverageExecutor) Run(_ context.Context,
	job verifyexec.Job) (verifyexec.Outcome, error) {
	f.calls++
	if job.Class != "cold" {
		f.t.Fatalf("coverage class = %s", job.Class)
	}
	var profile, report, testOut, testErr string
	for _, arg := range job.Argv {
		if strings.HasPrefix(arg, "-coverprofile=") {
			profile = strings.TrimPrefix(arg, "-coverprofile=")
		}
		if strings.HasPrefix(arg, "-exec=") {
			fields := strings.Fields(strings.TrimPrefix(arg, "-exec="))
			if len(fields) == 8 {
				report = fields[2]
				testOut, testErr = fields[4], fields[6]
			}
		}
	}
	if profile == "" || report == "" || testOut == "" || testErr == "" {
		f.t.Fatalf("missing instrumentation arguments: %v", job.Argv)
	}
	data := "mode: set\ntetra_language/compiler/example.go:2.14,2.24 1 1\n"
	if err := os.WriteFile(profile, []byte(data), 0o600); err != nil {
		f.t.Fatal(err)
	}
	trace := TraceReport{Schema: "tetra.verify.process-trace.v1", Complete: true,
		Executions: []Execution{{PID: 1, Digest: Digest([]byte("instrumented"))}}}
	raw, _ := json.Marshal(trace)
	if err := os.WriteFile(report, raw, 0o600); err != nil {
		f.t.Fatal(err)
	}
	testOutput := "=== RUN   TestA\n--- PASS: TestA (0.01s)\nPASS\n" +
		"coverage: 100.0% of statements\n"
	if err := os.WriteFile(testOut, []byte(testOutput), 0o600); err != nil {
		f.t.Fatal(err)
	}
	if err := os.WriteFile(testErr, nil, 0o600); err != nil {
		f.t.Fatal(err)
	}
	_, _ = fmt.Fprint(job.Stdout, testOutput+"ok example 2s\n")
	return verifyexec.Outcome{}, nil
}

func TestInstrumentationIsExplicitAndBound(t *testing.T) {
	root := t.TempDir()
	if err := os.Mkdir(filepath.Join(root, "compiler"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "compiler", "example.go"),
		[]byte("package example\nfunc A() int { return 1 }\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	work := filepath.Join(root, ".cache", "work")
	if err := os.MkdirAll(filepath.Join(work, "covdata"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(filepath.Join(work, "telemetry"), 0o700); err != nil {
		t.Fatal(err)
	}
	source, err := maps.SourceTree(root, "compiler")
	if err != nil {
		t.Fatal(err)
	}
	store, _ := NewStore(root)
	hash := Digest([]byte("image"))
	image := slot.Image{Digest: "sha256:" + hash, Sealed: true, Level: slot.Quick}
	test := selector.Test{Package: "./compiler", Name: "TestA"}
	binding, _ := NewBinding(test, image, hash, hash, hash)
	_, normalized := testOutput("TestA", []byte("=== RUN   TestA\n--- PASS: TestA (0.01s)\nPASS\n"))
	pass := Pass{Schema: "tetra.verify.pass.v2", RunID: "run", Binding: binding, Passed: true,
		OutputDigest: outputDigest(normalized, nil), LedgerDigest: hash, Inputs: maps.InputSet{
			Complete: true, Digest: hash}, Observation: maps.Observation{TestID: test.ID(),
			TestLog: []byte("# test log\n"), TestLogComplete: true, ModulesComplete: true,
			ProcessesComplete: true, EnvironmentComplete: true, OtherReadsComplete: true,
			ImmutableInputs: true}}
	if err := store.WritePass(pass); err != nil {
		t.Fatal(err)
	}
	req := InstrumentRequest{Pass: pass, Image: image, ImageRoot: root, TraceBinary: "/bin/true",
		ParentProfile: filepath.Join(work, "parent"), ChildProfile: filepath.Join(work, "child"),
		ChildDir: filepath.Join(work, "covdata"), LedgerPath: filepath.Join(work, "ledger"),
		TracePath: filepath.Join(work, "trace"), Environment: []string{"PATH=/bin",
			"TEST_TELEMETRY_DIR=" + filepath.Join(work, "telemetry")}, Source: source}
	executor := &fakeCoverageExecutor{t: t}
	_, err = Instrument(context.Background(), executor, store, req)
	if err == nil || executor.calls != 0 {
		t.Fatal("started an unattested rerun")
	}
	req.EquivalentExecution = true
	reach, err := Instrument(context.Background(), executor, store, req)
	if err != nil || !reach.Complete || reach.TestID != test.ID() || reach.Image != image.Digest {
		t.Fatalf("coverage = %+v, %v", reach, err)
	}
	if _, err := store.ReadCoverage("run", test.ID(), image.Digest, source.Digest); err != nil {
		t.Fatal(err)
	}
	if _, err := store.ReadCoverage("run", test.ID(), "other", source.Digest); err == nil {
		t.Fatal("accepted coverage for another image")
	}
}
