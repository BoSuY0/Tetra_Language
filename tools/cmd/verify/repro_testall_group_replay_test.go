package main

import (
	"bytes"
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	verifyexec "tetra_language/tools/internal/verify/exec"
)

func checkGroupedAuditReplay(
	t *testing.T, root, executable string, expected auditBinding, inputBlob string,
	observe func(int) []byte,
) {
	t.Helper()
	incidentDir := func() string {
		t.Helper()
		path := filepath.Join(t.TempDir(), "incident")
		if err := os.Mkdir(path, 0o700); err != nil {
			t.Fatal(err)
		}
		return path
	}
	incident := incidentDir()
	terminal := auditFailure{Step: auditStep, ExitCode: 1}
	group := auditReplayGroup{Unit: auditStep, Target: auditTarget, Symptom: "audit-status-mismatch"}
	type original struct {
		paths   []string
		binding auditBinding
		raw     [][]byte
	}
	capture := func(id, target string) original {
		t.Helper()
		dir := t.TempDir()
		b := expected
		b.AttemptID = id
		log := observe(1)
		b.OriginalSHA256 = auditSHA(log)
		f := testAllFailureRecord{
			Schema: testAllFailureSchema, auditIdentity: b.TestAllIdentity, First: terminal,
		}
		if target != "" {
			f.Target = auditFixtureJSON(t, target)
		}
		f.Log.Status, f.Log.SHA256 = "bound", b.OriginalSHA256
		report := auditFixtureJSON(t, f)
		b.DiagnosticSHA256 = auditSHA(report)
		raw := [][]byte{auditFixtureJSON(t, b), report, log}
		names := []string{"binding.json", "failure.json", "original.log"}
		paths := make([]string, len(names))
		for i, name := range names {
			writeAcceptFile(t, dir, name, string(raw[i]))
			paths[i] = filepath.Join(dir, name)
		}
		return original{paths, b, raw}
	}
	a := capture("group-primary-one", "")
	b := capture("group-primary-two", auditTarget)
	run := func(state string, binding original, want int, message string) auditGroupResult {
		t.Helper()
		args := append([]string{"replay-group", state}, binding.paths...)
		args = append(args, executable)
		var out, diagnostic bytes.Buffer
		if code := reproTestAll(root, args, &out, &diagnostic); code != want ||
			!strings.Contains(diagnostic.String(), message) {
			t.Fatalf("group replay exit %d (want %d), out %s stderr %s", code, want, &out, &diagnostic)
		}
		var got auditGroupResult
		if message == "original failure log missing or changed" {
			if out.Len() != 0 {
				t.Fatalf("unverified original reported a result: %s", &out)
			}
			return got
		}
		if err := json.Unmarshal(out.Bytes(), &got); err != nil ||
			got.Schema != auditGroupResultSchema || got.Group != group || got.OriginalVerdict != "FAIL" ||
			got.OriginalAttemptID != binding.binding.AttemptID || got.Original != terminal {
			t.Fatalf("original terminal or group changed: %s (%v)", &out, err)
		}
		return got
	}
	got := run(incident, a, 1, "")
	if got.Diagnostic == nil || got.Diagnostic.ID == "" || got.Diagnostic.ID == a.binding.AttemptID ||
		got.Diagnostic.AttemptID != a.binding.AttemptID || got.DiagnosticStatus != "failed" ||
		got.Diagnostic.ExitCode == nil || *got.Diagnostic.ExitCode != 1 ||
		got.Diagnostic.OutputSHA256 != a.binding.OriginalSHA256 {
		t.Fatalf("real grouped diagnostic did not retain its distinct result: %+v", got)
	}
	groupDir := filepath.Join(incident, group.claimName())
	claimPath := filepath.Join(groupDir, "claim.json")
	claimBytes := readAuditFixture(t, claimPath)
	var claim auditGroupClaim
	if err := json.Unmarshal(claimBytes, &claim); err != nil ||
		claim.Schema != auditGroupClaimSchema || claim.Group != group ||
		claim.OriginalVerdict != "FAIL" || claim.Original.Original != terminal ||
		claim.Original.Binding.TestAllIdentity != a.binding.TestAllIdentity ||
		claim.Original.Binding.DiagnosticSHA256 != a.binding.DiagnosticSHA256 ||
		claim.Original.Binding.OriginalSHA256 != a.binding.OriginalSHA256 ||
		claim.Original.BindingSHA256 != auditSHA(a.raw[0]) || claim.Original.InputPath != auditPath ||
		claim.Original.InputBlob != inputBlob || claim.DiagnosticID != got.Diagnostic.ID ||
		!slices.Equal(claim.Original.Binding.Argv, auditArgv()) ||
		!slices.Equal(claim.Original.Binding.Env, auditEnv()) {
		t.Fatalf("wrong retained verified invocation: %s (%v)", claimBytes, err)
	}
	ledgerPath := filepath.Join(groupDir, "diagnostic", "ledger.jsonl")
	ledger := readAuditFixture(t, ledgerPath)
	records := bytes.Split(ledger, []byte{'\n'})
	var start, end auditReplay
	if len(records) != 3 || len(records[2]) != 0 ||
		json.Unmarshal(records[0], &start) != nil || json.Unmarshal(records[1], &end) != nil ||
		start.Status != "started" || end.Status != got.DiagnosticStatus ||
		start.ID != claim.DiagnosticID || end.ID != start.ID ||
		start.AttemptID != a.binding.AttemptID || end.AttemptID != start.AttemptID ||
		start.Original != terminal || end.Original != terminal ||
		start.BindingSHA256 != claim.Original.BindingSHA256 || end.BindingSHA256 != start.BindingSHA256 {
		t.Fatalf("wrong separate diagnostic ledger: %s", ledger)
	}
	checkRetainedAuditBytes(t, groupDir, got, claimBytes, [][]byte{
		a.raw[0], a.raw[1], a.raw[2], readAuditFixture(t, filepath.Join(root, auditPath)),
		readAuditFixture(t, executable),
	}, ledger)

	refused := run(incident, b, 2, "group diagnostic already claimed in this incident")
	if refused.DiagnosticStatus != "unavailable" || refused.Diagnostic != nil ||
		refused.RetentionStatus != "unavailable" || refused.RetainedInputs != nil ||
		refused.RetainedDiagnostic != nil {
		t.Fatalf("duplicate group launched or borrowed a diagnostic: %+v", refused)
	}
	if entries, err := os.ReadDir(incident); err != nil || len(entries) != 1 ||
		!bytes.Equal(claimBytes, readAuditFixture(t, claimPath)) ||
		!bytes.Equal(ledger, readAuditFixture(t, ledgerPath)) {
		t.Fatalf("second original changed the first claim or diagnostic: %v, %v", entries, err)
	}

	interrupted := incidentDir()
	if err := os.Mkdir(filepath.Join(interrupted, group.claimName()), 0o700); err != nil {
		t.Fatal(err)
	}
	refused = run(interrupted, b, 2, "group diagnostic already claimed in this incident")
	if entries, err := os.ReadDir(filepath.Join(interrupted, group.claimName())); err != nil ||
		len(entries) != 0 || refused.Diagnostic != nil {
		t.Fatalf("an interrupted claim reset the budget: %v, %v, %+v", entries, err, refused)
	}

	missing := incidentDir()
	incomplete := b
	incomplete.paths = slices.Clone(b.paths)
	incomplete.paths[2] = filepath.Join(missing, "missing.log")
	run(missing, incomplete, 2, "original failure log missing or changed")
	if entries, err := os.ReadDir(missing); err != nil || len(entries) != 0 {
		t.Fatalf("unavailable exact inputs claimed or ran a diagnostic: %v, %v", entries, err)
	}
	t.Run("retention failure leaves the original and consumes no second launch", func(t *testing.T) {
		ctx := t.Context()
		var original auditOriginalEvidence
		bundle, source, program, err := loadAuditBundleWithEvidence(ctx, root,
			append(slices.Clone(b.paths), executable), &original)
		if err != nil {
			t.Fatal(err)
		}
		blocked := incidentDir()
		blockedClaim := auditGroupClaim{Schema: auditGroupClaimSchema, Group: group,
			OriginalVerdict: "FAIL", Original: bundle, DiagnosticID: "storage-control"}
		dir, err := claimAuditGroup(blocked, blockedClaim)
		if err != nil {
			t.Fatal(err)
		}
		if err := os.Mkdir(filepath.Join(dir, auditRetentionDir), 0o700); err != nil {
			t.Fatal(err)
		}
		claimBefore := readAuditFixture(t, filepath.Join(dir, "claim.json"))
		var diagnostic bytes.Buffer
		got := auditGroupResult{OriginalVerdict: "FAIL", Original: terminal,
			OriginalAttemptID: b.binding.AttemptID, DiagnosticStatus: "unavailable",
			RetentionStatus: "unavailable"}
		code := runRetainedAuditReplay(
			ctx, dir, blockedClaim, original, source, program, &got, &diagnostic,
		)
		if code != 2 || got.OriginalVerdict != "FAIL" || got.Original != terminal ||
			got.OriginalAttemptID != b.binding.AttemptID || got.RetentionStatus != "unavailable" ||
			got.Diagnostic != nil || got.RetainedInputs != nil || got.RetainedDiagnostic != nil ||
			!strings.Contains(diagnostic.String(), "input retention unavailable") {
			t.Fatalf("storage failure changed the primary or claimed exact retention: %+v %s",
				got, &diagnostic)
		}
		if _, err := os.Stat(filepath.Join(dir, "diagnostic")); !os.IsNotExist(err) {
			t.Fatalf("unretained inputs reached the executor: %v", err)
		}
		run(blocked, b, 2, "group diagnostic already claimed in this incident")
		if !bytes.Equal(claimBefore, readAuditFixture(t, filepath.Join(dir, "claim.json"))) {
			t.Fatal("failed storage or refused retry rewrote the claim")
		}
	})
	terminalControl := func(t *testing.T) (string, auditRetainedFile) {
		t.Helper()
		dir, err := claimAuditGroup(incidentDir(), claim)
		if err != nil {
			t.Fatal(err)
		}
		var original auditOriginalEvidence
		_, source, program, err := loadAuditBundleWithEvidence(context.Background(), root,
			append(slices.Clone(a.paths), executable), &original)
		if err != nil {
			t.Fatal(err)
		}
		inputs, err := retainAuditInputs(dir, claim, original, source, program)
		if err != nil {
			t.Fatal(err)
		}
		return dir, inputs
	}
	t.Run("missing stream does not become exact", func(t *testing.T) {
		dir, inputs := terminalControl(t)
		writeAcceptFile(t, dir, "diagnostic/ledger.jsonl", string(ledger))
		ref, complete, err := retainAuditDiagnostic(dir, claim, inputs, *got.Diagnostic,
			&auditReplayCapture{exitCode: got.Diagnostic.ExitCode})
		if err == nil || complete || ref == nil {
			t.Fatalf("missing stream credited as exact: %+v %t %v", ref, complete, err)
		}
		raw := readRetainedAuditRef(t, filepath.Join(dir, auditRetentionDir), *ref, nil)
		var diagnostic auditRetainedDiagnostic
		if err := json.Unmarshal(raw, &diagnostic); err != nil ||
			diagnostic.ObservedExitCode == nil || *diagnostic.ObservedExitCode != 1 ||
			diagnostic.ExitStatus != "observed" || diagnostic.TerminalStatus != "settled" ||
			diagnostic.Replay.Original != terminal || diagnostic.Replay.ID != claim.DiagnosticID ||
			diagnostic.Stream != nil || diagnostic.StreamStatus != "unavailable" ||
			diagnostic.Ledger == nil {
			t.Fatalf("missing output altered the observed terminal or manufactured bytes: %s (%v)", raw, err)
		}
		if _, err := os.Stat(filepath.Join(dir, auditRetentionDir, "combined.log")); !os.IsNotExist(err) {
			t.Fatalf("missing stream left a placeholder file: %v", err)
		}
	})
	for _, tc := range []struct {
		name, exitStatus, terminalStatus string
		exitCode                         int
		incomplete                       bool
	}{
		{"non-numeric exit", "unavailable", "incomplete", -1, true},
		{"numeric exit without a settled ledger", "observed", "incomplete", 0, true},
		{"captured bytes differ from the settled digest", "observed", "settled", 1, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir, inputs := terminalControl(t)
			stream, ledgerBytes := a.raw[2], ledger
			replay := *got.Diagnostic
			if tc.incomplete {
				replay.Status, replay.ExitCode, replay.OutputSHA256 = "incomplete", nil, ""
				ledgerBytes = bytes.Join([][]byte{records[0], auditFixtureJSON(t, replay), nil},
					[]byte{'\n'})
			} else {
				stream = stream[:len(stream)-1]
			}
			writeAcceptFile(t, dir, "diagnostic/ledger.jsonl", string(ledgerBytes))
			capture := &auditReplayCapture{}
			capture.stream.Write(stream)
			capture.recordOutcome(verifyexec.Outcome{ExitCode: tc.exitCode}, nil, false)
			ref, complete, err := retainAuditDiagnostic(dir, claim, inputs, replay, capture)
			if err == nil || complete || ref == nil {
				t.Fatalf("unsettled evidence credited as complete: %+v %t %v", ref, complete, err)
			}
			stored := filepath.Join(dir, auditRetentionDir)
			raw := readRetainedAuditRef(t, stored, *ref, nil)
			var diagnostic auditRetainedDiagnostic
			if err := json.Unmarshal(raw, &diagnostic); err != nil ||
				diagnostic.ExitStatus != tc.exitStatus || diagnostic.TerminalStatus != tc.terminalStatus ||
				diagnostic.StreamStatus != "observed" || diagnostic.Stream == nil ||
				diagnostic.Replay.Status != replay.Status ||
				diagnostic.Replay.OutputSHA256 != replay.OutputSHA256 ||
				diagnostic.Replay.Original != terminal || diagnostic.Replay.ID != claim.DiagnosticID ||
				diagnostic.Ledger == nil {
				t.Fatalf("unsettled diagnostic changed terminal or stream facts: %s (%v)", raw, err)
			}
			if tc.exitCode < 0 {
				if diagnostic.ObservedExitCode != nil || bytes.Contains(raw, []byte("observed_exit_code")) {
					t.Fatalf("non-numeric exit written as a numeric value: %s", raw)
				}
			} else if diagnostic.ObservedExitCode == nil || *diagnostic.ObservedExitCode != tc.exitCode {
				t.Fatalf("actual numeric observation lost: %s", raw)
			}
			readRetainedAuditRef(t, stored, *diagnostic.Stream, stream)
			readRetainedAuditRef(t, stored, *diagnostic.Ledger, ledgerBytes)
		})
	}
	for _, preserved := range []original{a, b} {
		for i, path := range preserved.paths {
			if !bytes.Equal(preserved.raw[i], readAuditFixture(t, path)) {
				t.Fatal("original report, binding or log was modified")
			}
		}
	}
}

func checkRetainedAuditBytes(
	t *testing.T, groupDir string, result auditGroupResult,
	claim []byte, expected [][]byte, ledger []byte,
) {
	t.Helper()
	if result.RetentionStatus != "complete" ||
		result.RetainedInputs == nil || result.RetainedDiagnostic == nil {
		t.Fatalf("real grouped diagnostic was not fully retained: %+v", result)
	}
	dir := filepath.Join(groupDir, auditRetentionDir)
	inputsRaw := readRetainedAuditRef(t, dir, *result.RetainedInputs, nil)
	var inputs auditRetainedInputs
	if err := json.Unmarshal(inputsRaw, &inputs); err != nil ||
		inputs.OriginalAttemptID != result.OriginalAttemptID ||
		inputs.DiagnosticID != result.Diagnostic.ID || len(inputs.Files) != len(expected) ||
		inputs.Claim.Name != "claim.json" {
		t.Fatalf("wrong retained input index: %s (%v)", inputsRaw, err)
	}
	readRetainedAuditRef(t, dir, inputs.Claim, claim)
	names := []string{"binding.json", "original-failure.json", "original.log", "audit-input.md",
		"validator.bin"}
	for i, file := range inputs.Files {
		if file.Name != names[i] {
			t.Fatalf("missing input role %s: %+v", names[i], file)
		}
		readRetainedAuditRef(t, dir, file, expected[i])
	}
	raw := readRetainedAuditRef(t, dir, *result.RetainedDiagnostic, nil)
	var diagnostic auditRetainedDiagnostic
	if err := json.Unmarshal(raw, &diagnostic); err != nil ||
		diagnostic.Inputs != *result.RetainedInputs || diagnostic.Stream == nil ||
		diagnostic.StreamKind != "combined-stdout-stderr" || diagnostic.StreamStatus != "exact" ||
		diagnostic.ObservedExitCode == nil || *diagnostic.ObservedExitCode != 1 ||
		diagnostic.ExitStatus != "observed" || diagnostic.TerminalStatus != "settled" ||
		diagnostic.Replay.ID != result.Diagnostic.ID || diagnostic.Replay.Original != result.Original ||
		diagnostic.Stream.SHA256 != result.Diagnostic.OutputSHA256 || diagnostic.Ledger == nil {
		t.Fatalf("wrong retained diagnostic terminal or stream: %s (%v)", raw, err)
	}
	readRetainedAuditRef(t, dir, *diagnostic.Ledger, ledger)
	combined := readRetainedAuditRef(t, dir, *diagnostic.Stream, expected[2])
	if _, err := writeAuditRetainedFile(dir, diagnostic.Stream.Name, []byte("other")); err == nil {
		t.Fatal("retention replaced already published output")
	}
	readRetainedAuditRef(t, dir, *diagnostic.Stream, combined)
}

func readRetainedAuditRef(t *testing.T, dir string, ref auditRetainedFile, expected []byte) []byte {
	t.Helper()
	path := filepath.Join(dir, ref.Name)
	raw := readAuditFixture(t, path)
	if info, err := os.Lstat(path); err != nil || !info.Mode().IsRegular() ||
		info.Mode().Perm() != 0o400 || ref != auditFileRef(ref.Name, raw) ||
		(expected != nil && !bytes.Equal(raw, expected)) {
		t.Fatalf("retained bytes or immutable file mode differ: %s: %v", path, err)
	}
	return raw
}
