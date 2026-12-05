package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestAuditIncidentProjectsRetainedFailureAcrossCutoff(t *testing.T) {
	incident := t.TempDir()
	group := auditReplayGroup{Unit: auditStep, Target: auditTarget, Symptom: auditGroupSymptom}
	dir := filepath.Join(incident, group.claimName(), auditRetentionDir)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	encode := func(value any) []byte {
		t.Helper()
		raw, err := json.Marshal(value)
		if err != nil {
			t.Fatal(err)
		}
		return raw
	}
	write := func(name string, raw []byte) auditRetainedFile {
		t.Helper()
		if err := os.WriteFile(filepath.Join(dir, name), raw, 0o400); err != nil {
			t.Fatal(err)
		}
		return auditFileRef(name, raw)
	}
	id := auditIdentity{CandidateSHA: strings.Repeat("a", 40), CandidateTree: strings.Repeat("b", 40),
		AttemptID: "original-attempt", PlanSHA256: strings.Repeat("c", 64), Mode: "full",
		Profile: "separate.test-all-full"}
	original := auditFailure{Step: auditStep, ExitCode: 1}
	logBytes, input, tool := []byte(auditStatusMismatch), []byte("# audit fixture\n"), []byte(
		"inert retained fixture bytes\n")
	var failure testAllFailureRecord
	failure.Schema, failure.auditIdentity, failure.First = testAllFailureSchema, id, original
	failure.Log.Status, failure.Log.SHA256 = "bound", auditSHA(logBytes)
	failureRef := write("original-failure.json", encode(failure))
	inputRef, toolRef := write("audit-input.md", input), write("validator.bin", tool)
	binding := auditBinding{Schema: auditBindingSchema, TestAllIdentity: id, Target: auditTarget,
		Toolchain:        auditToolchain,
		ExecutableSHA256: toolRef.SHA256, InputSHA256: inputRef.SHA256,
		DiagnosticSHA256: failureRef.SHA256,
		OriginalSHA256:   failure.Log.SHA256, Argv: auditArgv(), Env: auditEnv()}
	bindingRef := write("binding.json", encode(binding))
	claim := auditGroupClaim{Schema: auditGroupClaimSchema, Group: group, OriginalVerdict: "FAIL",
		DiagnosticID: "diagnostic-attempt",
		Original: auditBundle{Schema: auditBundleSchema, BindingSHA256: bindingRef.SHA256,
			Binding:   binding,
			InputPath: auditPath, InputBlob: strings.Repeat("d", 40), Original: original}}
	claimRef := write("claim.json", append(encode(claim), '\n'))
	logRef := auditFileRef("original.log", logBytes)
	inputsRef := write("inputs.json", encode(auditRetainedInputs{
		Schema: "tetra.verify.audit-retained-inputs.v1", OriginalAttemptID: id.AttemptID,
		DiagnosticID: claim.DiagnosticID,
		Claim:        claimRef, Files: []auditRetainedFile{bindingRef, failureRef, logRef, inputRef,
			toolRef},
	}))
	combined := write("combined.log", []byte("separate diagnostic fixture output\n"))
	start := auditReplay{Schema: auditReplaySchema, ID: claim.DiagnosticID, AttemptID: id.AttemptID,
		BindingSHA256: bindingRef.SHA256, Original: original, Cause: auditUnknown, Status: "started"}
	replay := start
	exit := 0
	replay.Status, replay.ExitCode, replay.OutputSHA256 = "passed", &exit, combined.SHA256
	ledgerRef := write("diagnostic-ledger.jsonl", bytes.Join([][]byte{encode(start), encode(replay),
		nil}, []byte{'\n'}))
	diagnosticRef := write("diagnostic.json", encode(auditRetainedDiagnostic{
		Schema: "tetra.verify.audit-retained-diagnostic.v1", Inputs: inputsRef, Replay: replay,
		ObservedExitCode: &exit,
		ExitStatus:       "observed", TerminalStatus: "settled", Ledger: &ledgerRef,
		StreamKind:   "combined-stdout-stderr",
		StreamStatus: "exact", Stream: &combined,
	}))
	result := auditGroupResult{Schema: auditGroupResultSchema, Group: group, OriginalVerdict: "FAIL",
		OriginalAttemptID: id.AttemptID, Original: original, DiagnosticStatus: "passed",
		Diagnostic:      &replay,
		RetentionStatus: "complete", RetainedInputs: &inputsRef, RetainedDiagnostic: &diagnosticRef}
	raw := append(encode(result), '\n')
	receipt := filepath.Join(t.TempDir(), "group-result.json")
	if err := os.WriteFile(receipt, raw, 0o400); err != nil {
		t.Fatal(err)
	}
	read := func(root string, timeArgs ...string) auditIncidentView {
		t.Helper()
		var out, diagnostic bytes.Buffer
		args := []string{"incident", "--incident-dir", root, "--receipt", receipt, "--receipt-sha256",
			auditSHA(raw), "--lifecycle", "open"}
		if code := reproTestAll("", append(args, timeArgs...), &out, &diagnostic); code != 0 ||
			diagnostic.Len() != 0 {
			t.Fatalf("incident read = exit %d: %s", code, diagnostic.String())
		}
		var view auditIncidentView
		if err := json.Unmarshal(out.Bytes(), &view); err != nil {
			t.Fatal(err)
		}
		if view.OriginalVerdict != "FAIL" || view.Original != original || view.OriginalAttempt !=
			id.AttemptID ||
			view.Cause != "unknown" || view.DiagnosticStatus != "passed" ||
			view.RetentionIntent != "hold-for-open-incident" || view.Lifecycle != "open" {
			t.Fatalf("availability or later pass changed original triage: %+v", view)
		}
		return view
	}
	item := func(view auditIncidentView, name string) auditIncidentItem {
		t.Helper()
		for _, e := range view.Evidence {
			if e.Name == name {
				return e
			}
		}
		t.Fatalf("missing availability for %s", name)
		return auditIncidentItem{}
	}
	for _, tc := range []struct{ observed, status, reason string }{
		{"2026-01-01T00:02:00Z", "unavailable", "missing-at-or-after-cutoff"},
		{"2026-01-01T00:00:00Z", "pending", "missing-before-cutoff"},
		{"", "unavailable", "missing-without-cutoff-basis"},
	} {
		view := read(incident, "--time-basis", "independent-clock", "--observed-at", tc.observed,
			"--cutoff", "2026-01-01T00:01:00Z")
		log := item(view, "original.log")
		if log.Status != tc.status || log.Reason != tc.reason || log.Retained != nil ||
			view.ScopeStatus != "bound" || view.Scope == nil || *view.Scope != id {
			t.Fatalf("original log or scope = %+v / %s; wanted %s/%s", log, view.ScopeStatus, tc.status,
				tc.reason)
		}
		for _, ref := range []auditRetainedFile{claimRef, failureRef, combined, ledgerRef, inputsRef,
			diagnosticRef} {
			got := item(view, ref.Name)
			if got.Status != "retained" || got.Retained == nil || *got.Retained != ref {
				t.Fatalf("retained bytes missing from view: %+v", got)
			}
		}
	}
	unknown := read(filepath.Join(incident, "undelivered"))
	if unknown.ScopeStatus != "unavailable" || unknown.Scope != nil || unknown.Time.Status !=
		"unavailable" {
		t.Fatalf("unknown scope or time was invented: %+v", unknown)
	}
	if _, err := os.Stat(filepath.Join(dir, "original.log")); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("view changed the missing original: %v", err)
	}
	var ignored bytes.Buffer
	if code := reproTestAll("", []string{"incident", "--incident-dir", incident, "--receipt", receipt,
		"--receipt-sha256", strings.Repeat("e", 64)}, &ignored, io.Discard); code != 2 ||
		ignored.Len() != 0 {
		t.Fatalf("view accepted a receipt under a different pin: exit %d", code)
	}
}
