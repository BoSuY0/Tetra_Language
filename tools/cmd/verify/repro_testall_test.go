package main

import (
	"bytes"
	"context"
	"debug/buildinfo"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	verifyexec "tetra_language/tools/internal/verify/exec"
)

func TestTestAllAuditRecordsAndReplaysBoundFailure(t *testing.T) {
	repo, err := filepath.Abs("../../..")
	if err != nil {
		t.Fatal(err)
	}
	root, control := t.TempDir(), t.TempDir()
	executable := filepath.Join(root, auditExecutable)
	build := exec.Command("go", "build", "-buildvcs=false", "-o", executable,
		"./tools/cmd/validate-ownership-audit")
	build.Dir = repo
	build.Env = append(os.Environ(), "CGO_ENABLED=0", "GOOS=linux", "GOARCH=amd64", "GOAMD64=v1",
		"GOTOOLCHAIN=go1.26.5", "GOEXPERIMENT=nodwarf5")
	if out, err := build.CombinedOutput(); err != nil {
		t.Fatalf("build the real audit validator: %v\n%s", err, out)
	}
	tool := readAuditFixture(t, executable)
	info, err := buildinfo.Read(bytes.NewReader(tool))
	if err != nil {
		t.Fatal(err)
	}
	quickGit(t, root, "init", "-q", "--object-format=sha1")
	writeAcceptFile(t, root, ".gitignore", "/"+auditExecutable+"\n")
	healthy := readAuditFixture(t, filepath.Join(repo, auditPath))
	writeAcceptFile(t, root, auditPath, string(healthy))
	observe := func(want int) []byte {
		t.Helper()
		var out bytes.Buffer
		p := auditArgv()
		cmd := exec.Command(p[0], p[1:]...)
		cmd.Dir, cmd.Env, cmd.Stdout, cmd.Stderr = root, auditEnv(), &out, &out
		code := 0
		if err := cmd.Run(); err != nil {
			exit, ok := err.(*exec.ExitError)
			if !ok {
				t.Fatal(err)
			}
			code = exit.ExitCode()
		}
		if want != code {
			t.Fatalf("audit exit %d; want %d: %s", code, want, out.Bytes())
		}
		return out.Bytes()
	}
	observe(0)
	source := strings.Replace(string(healthy), "Status: achieved.", "Status: not achieved.", 1)
	writeAcceptFile(t, root, auditPath, source)
	sha := quickCommit(t, root, "")
	primary := observe(1)
	id := auditIdentity{
		CandidateSHA: sha, CandidateTree: quickGit(t, root, "rev-parse", "HEAD^{tree}"),
		AttemptID: "audit-fail-1", PlanSHA256: strings.Repeat("a", 64),
		Profile: "separate.test-all-full", Mode: "full",
	}
	expected := auditBinding{Schema: auditBindingSchema, TestAllIdentity: id,
		Target: auditTarget, Toolchain: info.GoVersion, ExecutableSHA256: auditSHA(tool),
		InputSHA256: auditSHA([]byte(source)), OriginalSHA256: auditSHA(primary),
		Argv: auditArgv(), Env: auditEnv()}
	diag := struct {
		Schema string `json:"schema"`
		auditIdentity
		First auditFailure      `json:"first_required_failure"`
		Log   map[string]string `json:"log"`
	}{"tetra.test-all.shadow-failure.v1", id, auditFailure{Step: auditStep, ExitCode: 1},
		map[string]string{"status": "bound", "sha256": auditSHA(primary)}}
	args := []string{
		"", filepath.Join(control, "binding.json"), filepath.Join(control, "failure.json"),
		filepath.Join(control, "step.log"), executable,
	}
	keep := func(t *testing.T, filename string, value []byte) {
		t.Helper()
		if err := os.WriteFile(filename, value, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	originalDiagnostic := auditFixtureJSON(t, diag)
	expected.DiagnosticSHA256 = auditSHA(originalDiagnostic)
	keep(t, args[1], auditFixtureJSON(t, expected))
	keep(t, args[2], originalDiagnostic)
	keep(t, args[3], primary)
	run := func(t *testing.T, mode string, want int, reason string) []byte {
		t.Helper()
		var out, diagnostic bytes.Buffer
		args[0] = mode
		if code := reproTestAll(root, args, &out, &diagnostic); code != want ||
			!strings.Contains(diagnostic.String(), reason) {
			t.Fatalf("%s: exit %d, stdout %s, stderr %s", mode, code, &out, &diagnostic)
		}
		return out.Bytes()
	}
	for _, scenario := range []string{
		"foreign attempt", "wrong tree", "changed log", "missing log", "shell argv",
		"foreign executable", "unsupported step", "healthy result", "extra environment",
	} {
		t.Run(scenario, func(t *testing.T) {
			b, d := expected, diag
			reason := "missing, conflicting or foreign primary failure"
			switch scenario {
			case "foreign attempt":
				d.AttemptID = "old"
			case "wrong tree":
				b.CandidateTree, d.CandidateTree = strings.Repeat("a", 40), strings.Repeat("a", 40)
				reason = "expected candidate tree does not match"
			case "changed log":
				keep(t, args[3], []byte("changed"))
				reason = "original failure log missing or changed"
			case "missing log":
				if err := os.Remove(args[3]); err != nil {
					t.Fatal(err)
				}
				reason = "original failure log missing or changed"
			case "shell argv":
				b.Argv = []string{"/bin/sh", "-c", "touch should-not-exist"}
				reason = "invalid or unsupported independent binding"
			case "extra environment":
				b.Env = append(slices.Clone(b.Env), "UNAPPROVED=fixture")
				reason = "invalid or unsupported independent binding"
			case "foreign executable":
				b.ExecutableSHA256 = strings.Repeat("b", 64)
				reason = "missing, changed or unsupported pinned validator binary"
			case "unsupported step":
				d.First.Step = "repo test script"
			case "healthy result":
				d.First.ExitCode = 0
			}
			raw := auditFixtureJSON(t, d)
			b.DiagnosticSHA256 = auditSHA(raw)
			keep(t, args[1], auditFixtureJSON(t, b))
			keep(t, args[2], raw)
			run(t, "record", 2, reason)
			keep(t, args[3], primary)
		})
	}
	if _, err := os.Stat(filepath.Join(root, ".cache")); !os.IsNotExist(err) {
		t.Fatalf("refused records created state: %v", err)
	}
	if _, err := os.Stat(filepath.Join(root, "should-not-exist")); !os.IsNotExist(err) {
		t.Fatalf("report content ran: %v", err)
	}
	keep(t, args[1], auditFixtureJSON(t, expected))
	keep(t, args[2], originalDiagnostic)
	bundlePath := strings.TrimSpace(string(run(t, "record", 0, "")))
	bundleBytes := readAuditFixture(t, bundlePath)
	var bundle auditBundle
	if err := json.Unmarshal(bundleBytes, &bundle); err != nil ||
		bundle.Schema != auditBundleSchema || bundle.InputBlob !=
		quickGit(t, root, "rev-parse", "HEAD:"+auditPath) {
		t.Fatalf("wrong retained bundle: %s (%v)", bundleBytes, err)
	}
	keep(t, bundlePath, []byte("{}"))
	run(t, "replay", 2, "missing or conflicting retained bundle")
	keep(t, bundlePath, bundleBytes)
	var result auditReplay
	if err := json.Unmarshal(run(t, "replay", 1, ""), &result); err != nil ||
		result.Status != "failed" || result.ExitCode == nil || *result.ExitCode != 1 ||
		result.OutputSHA256 != auditSHA(primary) || result.Original != bundle.Original ||
		result.ID == expected.AttemptID || result.Cause != auditUnknown {
		t.Fatalf("wrong replay: %+v (%v)", result, err)
	}
	run(t, "replay", 2, "diagnostic attempt already claimed")
	if !bytes.Equal(bundleBytes, readAuditFixture(t, bundlePath)) ||
		!bytes.Equal(primary, readAuditFixture(t, args[3])) {
		t.Fatal("replay changed the original bundle or log")
	}
	ledgerPath := filepath.Join(filepath.Dir(bundlePath), "diagnostic", "ledger.jsonl")
	ledger := readAuditFixture(t, ledgerPath)
	if bytes.Count(ledger, []byte{'\n'}) != 2 || !bytes.Contains(ledger, []byte(result.OutputSHA256)) {
		t.Fatalf("unexpected diagnostic ledger: %s", ledger)
	}
}

func TestTestAllAuditReplaySuccessCannotReplaceFailure(t *testing.T) {
	dir := t.TempDir()
	original := auditFailure{Step: auditStep, ExitCode: 1}
	bundle := auditBundle{Original: original, Binding: auditBinding{
		TestAllIdentity: auditIdentity{AttemptID: "original"}, Argv: []string{"not trusted"},
		Env: []string{"OTHER=not trusted"},
	}}
	calls := 0
	executor := auditExecutorFunc(func(
		_ context.Context, job verifyexec.Job,
	) (verifyexec.Outcome, error) {
		calls++
		if !slices.Equal(job.Argv, auditArgv()) || !slices.Equal(job.Env, auditEnv()) {
			t.Fatal("executor received data from the report instead of its fixed command")
		}
		if string(readAuditFixture(t, filepath.Join(job.Dir, auditPath))) != "source" {
			t.Fatal("wrong staged source")
		}
		fmt.Fprint(job.Stdout, "diagnostic success")
		return verifyexec.Outcome{ExitCode: 0}, nil
	})
	got, err := runAuditReplay(t.Context(), dir, bundle, []byte("source"), []byte("tool"), executor)
	if err != nil || got.Status != "passed" || got.Original != original || got.Cause != auditUnknown {
		t.Fatalf("original failure was not preserved: %+v, %v", got, err)
	}
	_, err = runAuditReplay(t.Context(), dir, bundle, nil, nil, executor)
	if err == nil || calls != 1 {
		t.Fatal("second diagnostic was not refused")
	}
}

type auditExecutorFunc func(context.Context, verifyexec.Job) (verifyexec.Outcome, error)

func (f auditExecutorFunc) Run(ctx context.Context, j verifyexec.Job) (verifyexec.Outcome, error) {
	return f(ctx, j)
}

func readAuditFixture(t *testing.T, path string) []byte {
	t.Helper()
	value, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return value
}

func auditFixtureJSON(t *testing.T, value any) []byte {
	t.Helper()
	raw, err := json.Marshal(value)
	if err != nil {
		t.Fatal(err)
	}
	return raw
}
