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
		"./tools/internal/repocmd/validate-ownership-audit")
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
		First  auditFailure      `json:"first_required_failure"`
		Log    map[string]string `json:"log"`
		Target any               `json:"target,omitempty"`
	}{"tetra.test-all.shadow-failure.v1", id, auditFailure{Step: auditStep, ExitCode: 1},
		map[string]string{"status": "bound", "sha256": auditSHA(primary)},
		map[string]string{"legacy": "extra metadata"}}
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
	grouped := func(t *testing.T, diagnosticStatus, evidenceStatus string) {
		t.Helper()
		paths := []string{args[2]}
		if evidenceStatus != "" {
			paths = append(append([]string{"--audit-evidence"}, args[1:]...), args[2])
		}
		raw, report := readTestAllFailureGroups(t, root, 1, paths...)
		if report.OriginalVerdict != "FAIL" || len(report.Groups) != 1 ||
			len(report.Groups[0].Attempts) != 1 || report.AuditEvidence != evidenceStatus {
			t.Fatalf("wrong original verdict or group: %s", raw)
		}
		group := report.Groups[0]
		attempt := group.Attempts[0]
		wantTarget := ""
		if evidenceStatus == "verified" {
			wantTarget = auditTarget
		}
		if group.Unit != auditStep || group.Target != wantTarget ||
			group.Symptom != "terminal-exit" || attempt.Original != bundle.Original ||
			attempt.auditIdentity != id || attempt.Conflict || len(attempt.Deliveries) != 1 {
			t.Fatalf("wrong audit failure projection: %s", raw)
		}
		delivery := attempt.Deliveries[0]
		if delivery.TargetStatus != "invalid" || delivery.DiagnosticStatus != diagnosticStatus {
			t.Fatalf("wrong target metadata or diagnostic status: %s", raw)
		}
		if evidenceStatus == "verified" {
			if attempt.Cause != "product" || attempt.CauseEvidence == nil ||
				attempt.CauseEvidence.LogSHA256 != auditSHA(primary) ||
				attempt.CauseEvidence.BindingSHA256 != bundle.BindingSHA256 ||
				attempt.CauseEvidence.ReportSHA256 != delivery.ReportSHA256 {
				t.Fatalf("verified cause not tied to its original observation: %s", raw)
			}
		} else if attempt.Cause != "unknown" || attempt.CauseEvidence != nil {
			t.Fatalf("unverified cause was credited: %s", raw)
		}
		if diagnosticStatus == "unavailable" && delivery.Diagnostic != nil ||
			diagnosticStatus != "unavailable" &&
				(delivery.Diagnostic == nil || delivery.Diagnostic.Original != bundle.Original ||
					delivery.Diagnostic.ID == id.AttemptID) {
			t.Fatalf("diagnostic and original were not separate: %s", raw)
		}
	}
	grouped(t, "unavailable", "")
	grouped(t, "unavailable", "verified")
	absentTarget, differentTarget := "", "macos-arm64"
	for _, scenario := range []struct {
		name, declared string
		otherTarget    *string
		conflict       bool
		split          bool
	}{
		{name: "omitted target"},
		{name: "corroborating target with an absent delivery",
			declared: auditTarget, otherTarget: &absentTarget},
		{name: "different declared target on another delivery",
			otherTarget: &differentTarget, conflict: true, split: true},
		{name: "different declared target on the verified delivery",
			declared: differentTarget, conflict: true},
	} {
		t.Run(scenario.name, func(t *testing.T) {
			targetDir := t.TempDir()
			writeDiagnostic := func(name, target string) (string, string) {
				t.Helper()
				d := diag
				d.Target = nil
				if target != "" {
					d.Target = target
				}
				reportPath := filepath.Join(targetDir, name)
				raw := auditFixtureJSON(t, d)
				keep(t, reportPath, raw)
				return reportPath, auditSHA(raw)
			}
			reportPath, reportSHA := writeDiagnostic("failure.json", scenario.declared)
			b := expected
			b.DiagnosticSHA256 = reportSHA
			bindingPath := filepath.Join(targetDir, "binding.json")
			bindingBytes := auditFixtureJSON(t, b)
			keep(t, bindingPath, bindingBytes)
			paths := []string{"--audit-evidence", bindingPath, reportPath, args[3], args[4], reportPath}
			var otherSHA string
			if scenario.otherTarget != nil {
				otherPath, sha := writeDiagnostic("other.json", *scenario.otherTarget)
				paths = append(paths, otherPath)
				otherSHA = sha
			}
			raw, report := readTestAllFailureGroups(t, root, 1, paths...)
			count := 1
			if scenario.split {
				count++
			}
			if report.OriginalVerdict != "FAIL" || report.AuditEvidence != "verified" ||
				len(report.Groups) != count || report.Groups[0].Target != auditTarget ||
				len(report.Groups[0].Attempts) != 1 {
				t.Fatalf("verified target lost or misgrouped: %s", raw)
			}
			attempt := report.Groups[0].Attempts[0]
			evidence := testAllAuditEvidence{Target: auditTarget, ReportSHA256: reportSHA,
				BindingSHA256: auditSHA(bindingBytes), LogSHA256: auditSHA(primary)}
			if attempt.Original != bundle.Original || attempt.auditIdentity != id ||
				attempt.Conflict != scenario.conflict || attempt.Cause != "product" ||
				attempt.CauseEvidence == nil || *attempt.CauseEvidence != evidence {
				t.Fatalf("original terminal or its verified evidence changed: %s", raw)
			}
			wantDeliveryCount := 1
			if scenario.otherTarget != nil && !scenario.split {
				wantDeliveryCount++
			}
			if len(attempt.Deliveries) != wantDeliveryCount {
				t.Fatalf("delivery lost or misgrouped: %s", raw)
			}
			deliveries := make(map[string]testAllDelivery)
			for _, delivery := range attempt.Deliveries {
				deliveries[delivery.ReportSHA256] = delivery
			}
			source := deliveries[reportSHA]
			status := "known"
			if scenario.declared == "" {
				status = "absent"
			}
			if source.Target != scenario.declared || source.TargetStatus != status ||
				source.VerifiedAudit == nil || *source.VerifiedAudit != evidence {
				t.Fatalf("raw target or exact-delivery join lost: %s", raw)
			}
			if scenario.split {
				other := report.Groups[1]
				if other.Target != *scenario.otherTarget || len(other.Attempts) != 1 {
					t.Fatalf("conflicting declaration not retained in its bucket: %s", raw)
				}
				second := other.Attempts[0]
				if !second.Conflict || second.Cause != "unknown" || second.CauseEvidence != nil ||
					len(second.Deliveries) != 1 || second.Deliveries[0].ReportSHA256 != otherSHA ||
					second.Deliveries[0].VerifiedAudit != nil {
					t.Fatalf("verified evidence leaked onto a different delivery: %s", raw)
				}
			} else if scenario.otherTarget != nil {
				other := deliveries[otherSHA]
				if other.TargetStatus != "absent" || other.VerifiedAudit != nil {
					t.Fatalf("absent metadata acquired evidence or caused conflict: %s", raw)
				}
			}
		})
	}
	if _, err := os.Stat(filepath.Join(filepath.Dir(bundlePath), "diagnostic")); !os.IsNotExist(err) {
		t.Fatalf("grouping claimed or started a diagnostic: %v", err)
	}
	keep(t, args[1], []byte("{}"))
	grouped(t, "unavailable", "unavailable")
	keep(t, args[1], auditFixtureJSON(t, expected))
	if err := os.Remove(args[3]); err != nil {
		t.Fatal(err)
	}
	grouped(t, "unavailable", "unavailable")
	keep(t, args[3], primary)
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
	grouped(t, "failed", "verified")
	grouped(t, "failed", "")
	keep(t, ledgerPath, bytes.SplitAfter(ledger, []byte{'\n'})[0])
	grouped(t, "unavailable", "verified")
	keep(t, ledgerPath, bytes.Replace(ledger, []byte(id.AttemptID), []byte("foreign"), 1))
	grouped(t, "unavailable", "verified")
	keep(t, ledgerPath, ledger)
	t.Run("one grouped diagnostic across distinct originals", func(t *testing.T) {
		checkGroupedAuditReplay(t, root, executable, expected, bundle.InputBlob, observe)
	})
}

func TestTestAllAuditReplaySuccessCannotReplaceFailure(t *testing.T) {
	root := t.TempDir()
	state, err := auditState(root, true)
	if err != nil {
		t.Fatal(err)
	}
	original := auditFailure{Step: auditStep, ExitCode: 1}
	identity := auditIdentity{
		AttemptID: "original", CandidateSHA: strings.Repeat("a", 40),
		CandidateTree: strings.Repeat("b", 40), PlanSHA256: strings.Repeat("c", 64),
		Mode: "full", Profile: "separate.test-all-full",
	}
	diagnostic := testAllFailureRecord{
		Schema: testAllFailureSchema, auditIdentity: identity, First: original,
	}
	diagnostic.Log.Status, diagnostic.Log.SHA256 = "bound", auditSHA([]byte("untyped failure"))
	raw := auditFixtureJSON(t, diagnostic)
	writeAcceptFile(t, root, "original.json", string(raw))
	dir := filepath.Join(state, auditSHA([]byte(identity.AttemptID)))
	binding := auditBinding{Schema: auditBindingSchema, TestAllIdentity: identity,
		Target: auditTarget, Toolchain: auditToolchain, Argv: auditArgv(), Env: auditEnv(),
		InputSHA256: auditSHA([]byte("source")), ExecutableSHA256: auditSHA([]byte("tool")),
		DiagnosticSHA256: auditSHA(raw), OriginalSHA256: diagnostic.Log.SHA256}
	bundle := auditBundle{Schema: auditBundleSchema, Original: original, Binding: binding,
		BindingSHA256: auditSHA(auditFixtureJSON(t, binding)),
		InputPath:     auditPath, InputBlob: strings.Repeat("d", 40)}
	writeAcceptFile(t, dir, "bundle.json", string(auditFixtureJSON(t, bundle)))
	execution := bundle
	execution.Binding.Argv, execution.Binding.Env = []string{"not trusted"}, []string{"OTHER=fixture"}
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
	got, err := runAuditReplay(t.Context(), dir, execution, []byte("source"), []byte("tool"), executor)
	if err != nil || got.Status != "passed" || got.Original != original || got.Cause != auditUnknown {
		t.Fatalf("original failure was not preserved: %+v, %v", got, err)
	}
	_, err = runAuditReplay(t.Context(), dir, bundle, nil, nil, executor)
	if err == nil || calls != 1 {
		t.Fatal("second diagnostic was not refused")
	}
	path := filepath.Join(root, "original.json")
	out, report := readTestAllFailureGroups(t, root, 1, path, filepath.Join(root, "lost.json"))
	if report.OriginalVerdict != "FAIL" || !slices.Equal(report.UnavailableInputs, []int{2}) ||
		len(report.Groups) != 1 || len(report.Groups[0].Attempts) != 1 {
		t.Fatalf("later success or missing report changed the original result: %s", out)
	}
	attempt := report.Groups[0].Attempts[0]
	if attempt.Original != original || attempt.Cause != "unknown" || attempt.CauseEvidence != nil ||
		len(attempt.Deliveries) != 1 || attempt.Deliveries[0].DiagnosticStatus != "passed" ||
		attempt.Deliveries[0].Diagnostic == nil || attempt.Deliveries[0].Diagnostic.ID != got.ID ||
		!bytes.Equal(raw, readAuditFixture(t, path)) {
		t.Fatalf("diagnostic pass became flake evidence or altered the original: %s", out)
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
