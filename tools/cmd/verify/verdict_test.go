package main

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"io"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"tetra_language/tools/internal/verify/evidence"
	"tetra_language/tools/internal/verify/proof"
)

type verdictFixture struct {
	ledger, validation, verdict []byte
	binding                     proof.VerdictBinding
}

func TestRealVerdictAdapter(t *testing.T) {
	base := os.Getenv("TETRA_REAL_VERDICT_BASE")
	if base == "" {
		t.Skip("set TETRA_REAL_VERDICT_BASE to run the real verdict pair")
	}
	ledgerPath := filepath.Join(base, "ledger.jsonl")
	validationPath := filepath.Join(base, "validation.json")
	digestFile := func(path string) string {
		t.Helper()
		file, err := os.Open(path)
		if err != nil {
			t.Fatal(err)
		}
		h := sha256.New()
		_, err = io.Copy(h, file)
		_ = file.Close()
		if err != nil {
			t.Fatal(err)
		}
		return hex.EncodeToString(h.Sum(nil))
	}
	readText := func(path string) string {
		t.Helper()
		data, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		return strings.TrimSpace(string(data))
	}
	requested := strings.Fields(readText(filepath.Join(base, "requested.txt")))
	binding := proof.VerdictBinding{TestID: "./compiler/tests/memory/TestHeapSumFrameNativeV10c",
		LedgerDigest: digestFile(ledgerPath), ValidationDigest: digestFile(validationPath),
		BaselineImage: readText(filepath.Join(base, "baseline-image.txt")),
		Validator:     digestFile(filepath.Join(base, "validator")), RequestedTests: requested}
	for _, tc := range []struct{ variant, status string }{{"comment", "equal"}, {"heap", "changed"}} {
		t.Run(tc.variant, func(t *testing.T) {
			binding.CurrentImage = readText(filepath.Join(base, tc.variant+"-image.txt"))
			verdict, err := os.Open(filepath.Join(base, tc.variant+"-verdict.json"))
			if err != nil {
				t.Fatal(err)
			}
			defer verdict.Close()
			validation, err := os.Open(validationPath)
			if err != nil {
				t.Fatal(err)
			}
			defer validation.Close()
			ledger, err := os.Open(ledgerPath)
			if err != nil {
				t.Fatal(err)
			}
			defer ledger.Close()
			outcome, err := proof.ReadBuildVerdict(verdict, validation, ledger, binding)
			if err != nil || outcome.ReportedStatus != tc.status || outcome.Candidate ||
				outcome.Entries != 12 {
				t.Fatalf("outcome=%+v error=%v", outcome, err)
			}
			t.Logf("%s: status=%s entries=%d changed=%d candidate=%t reason=%s",
				tc.variant, outcome.ReportedStatus, outcome.Entries, outcome.Changed,
				outcome.Candidate, outcome.Reason)
		})
	}
}

func makeVerdictFixture(t *testing.T, status string) verdictFixture {
	t.Helper()
	digest := func(value string) string { return evidence.Digest([]byte(value)) }
	id := "./sample/TestOne"
	args := []string{"/test", "-test.run=^TestOne$"}
	argsJSON, _ := json.Marshal(args)
	compiler, environment, runtime := digest("compiler"), digest("environment"), digest("runtime")
	snapshot, worker, builder := digest("snapshot"), digest("worker"), digest("builder")
	entry := map[string]any{"schema": "tetra.test.entry-ledger.v1", "test": id,
		"entry": "BuildFile", "env_digest": environment, "runtime_digest": runtime,
		"build": map[string]any{"process_args": args,
			"environment_snapshot": map[string]string{"digest": snapshot},
			"files": []map[string]string{{"class": "compiler", "path": "/proc/self/exe",
				"digest": compiler}}}}
	line, _ := json.Marshal(entry)
	ledger := append(append([]byte(nil), line...), '\n')
	ledgerDigest, entryDigest := digest(string(ledger)), digest(string(line))
	image, current, validator := "sha256:"+digest("old"), "sha256:"+digest("new"), digest("validator")
	validation := map[string]any{"schema": "tetra.test.build-validation.v1",
		"ledger_digest": ledgerDigest, "image_identity": image, "validator_identity": validator,
		"entries": []map[string]any{{"index": 0, "entry_digest": entryDigest,
			"compiler_identity": compiler, "validated": true, "reason": ""}}}
	validationRaw, _ := json.Marshal(validation)
	reason := ""
	if status == "changed" {
		reason = "output_mismatch"
	} else if status == "refused" {
		reason = "tracer_refusal"
	}
	testStatus := status
	if status == "refused" {
		testStatus = "unknown"
	}
	verdict := map[string]any{"schema": "tetra.test.build-verdict.v1", "ledger_digest": ledgerDigest,
		"validation_digest": digest(string(validationRaw)), "baseline_image_identity": image,
		"current_image_identity": current, "baseline_compiler_identities": []string{compiler},
		"current_compiler_identity": worker, "go_builder_identity": builder,
		"validator_identity": validator, "requested_tests": []string{id},
		"entries": []map[string]any{{"index": 0, "entry_digest": entryDigest, "test": id,
			"baseline_compiler_identity": compiler, "status": status, "reason": reason}},
		"tests": []map[string]any{{"test": id, "status": testStatus, "reason": reason,
			"entries": []int{0}}}}
	verdictRaw, _ := json.Marshal(verdict)
	return verdictFixture{ledger: ledger, validation: validationRaw, verdict: verdictRaw,
		binding: proof.VerdictBinding{TestID: id, LedgerDigest: ledgerDigest,
			ValidationDigest: digest(string(validationRaw)), VerdictDigest: digest(string(verdictRaw)),
			BaselineImage: image, CurrentImage: current,
			Validator: validator, CurrentWorker: worker, GoBuilder: builder,
			EnvironmentDigest: environment, EnvironmentSnapshot: snapshot, RuntimeDigest: runtime,
			ArgumentsDigest: digest(string(argsJSON)), RequestedTests: []string{id},
			Attestation: proof.VerdictAttestation{LedgerOrigin: true, ValidationOrigin: true,
				VerdictOrigin: true,
				ImageLease:    true, WorkerProvenance: true, ToolchainAndModules: true, Instruments: true,
				TestAttribution: true, WholeEnvironment: true, NonCompilerInputs: true,
				CacheAndProfile: true}}}
}

func TestVerdictAdapterRequiresBoundLookupSource(t *testing.T) {
	fixture := makeVerdictFixture(t, "equal")
	var entry map[string]any
	if err := json.Unmarshal(bytes.TrimSpace(fixture.ledger), &entry); err != nil {
		t.Fatal(err)
	}
	build := entry["build"].(map[string]any)
	build["files"] = append(build["files"].([]any), map[string]string{
		"class": "present", "path": "source.tetra", "digest": evidence.Digest([]byte("source")),
	})
	line, _ := json.Marshal(entry)
	fixture.ledger = append(line, '\n')
	fixture.binding.LedgerDigest = evidence.Digest(fixture.ledger)
	lookup := evidence.Digest([]byte("lookup source"))
	var validation map[string]any
	_ = json.Unmarshal(fixture.validation, &validation)
	validation["ledger_digest"] = fixture.binding.LedgerDigest
	validation["lookup_source_bound_digest"] = lookup
	validation["entries"].([]any)[0].(map[string]any)["entry_digest"] = evidence.Digest(line)
	fixture.validation, _ = json.Marshal(validation)
	fixture.binding.ValidationDigest = evidence.Digest(fixture.validation)
	var verdict map[string]any
	_ = json.Unmarshal(fixture.verdict, &verdict)
	verdict["ledger_digest"] = fixture.binding.LedgerDigest
	verdict["validation_digest"] = fixture.binding.ValidationDigest
	verdict["entries"].([]any)[0].(map[string]any)["entry_digest"] = evidence.Digest(line)
	fixture.verdict, _ = json.Marshal(verdict)
	fixture.binding.VerdictDigest = evidence.Digest(fixture.verdict)
	for _, tc := range []struct {
		name, digest string
		candidate    bool
		wantError    bool
	}{
		{name: "matching", digest: lookup, candidate: true},
		{name: "missing"},
		{name: "changed", digest: evidence.Digest([]byte("changed")), wantError: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			binding := fixture.binding
			binding.LookupSourceDigest = tc.digest
			outcome, err := proof.ReadBuildVerdict(bytes.NewReader(fixture.verdict),
				bytes.NewReader(fixture.validation), bytes.NewReader(fixture.ledger), binding)
			if (err != nil) != tc.wantError || outcome.Candidate != tc.candidate {
				t.Fatalf("outcome=%+v error=%v", outcome, err)
			}
			if tc.name == "missing" && !strings.Contains(outcome.Reason, "module lookup source") {
				t.Fatalf("missing lookup reason: %q", outcome.Reason)
			}
		})
	}
}

func TestVerdictAdapterAuthentication(t *testing.T) {
	for _, tc := range []struct {
		name, status string
		change       func(*verdictFixture)
		candidate    bool
		wantError    bool
	}{
		{name: "bound equal", status: "equal", candidate: true},
		{name: "changed", status: "changed"},
		{name: "refused", status: "refused"},
		{name: "unattested inputs", status: "equal", change: func(f *verdictFixture) {
			f.binding.Attestation.NonCompilerInputs = false
		}},
		{name: "untrusted instruments", status: "equal", change: func(f *verdictFixture) {
			f.binding.Attestation.Instruments = false
		}},
		{name: "wrong worker", status: "equal", change: func(f *verdictFixture) {
			f.binding.CurrentWorker = evidence.Digest([]byte("other"))
		}},
		{name: "wrong verdict digest", status: "equal", wantError: true, change: func(f *verdictFixture) {
			f.binding.VerdictDigest = evidence.Digest([]byte("other"))
		}},
		{name: "wrong environment", status: "equal", wantError: true, change: func(f *verdictFixture) {
			f.binding.EnvironmentDigest = evidence.Digest([]byte("other"))
		}},
		{name: "wrong arguments", status: "equal", wantError: true, change: func(f *verdictFixture) {
			f.binding.ArgumentsDigest = evidence.Digest([]byte("other"))
		}},
		{name: "wrong image", status: "equal", wantError: true, change: func(f *verdictFixture) {
			f.binding.CurrentImage = "sha256:" + evidence.Digest([]byte("other"))
		}},
		{name: "wrong validator", status: "equal", wantError: true, change: func(f *verdictFixture) {
			f.binding.Validator = evidence.Digest([]byte("other"))
		}},
		{name: "wrong request", status: "equal", wantError: true, change: func(f *verdictFixture) {
			f.binding.RequestedTests = []string{f.binding.TestID, "./sample/TestOther"}
		}},
		{name: "truncated ledger", status: "equal", wantError: true, change: func(f *verdictFixture) {
			f.ledger = f.ledger[:len(f.ledger)-1]
		}},
		{name: "changed validation", status: "equal", wantError: true, change: func(f *verdictFixture) {
			f.validation = append(f.validation, ' ')
		}},
		{name: "changed attribution", status: "equal", wantError: true, change: func(f *verdictFixture) {
			f.verdict = bytes.Replace(f.verdict, []byte(`"test":"./sample/TestOne"`),
				[]byte(`"test":"./sample/TestOther"`), 1)
			f.binding.VerdictDigest = evidence.Digest(f.verdict)
		}},
		{name: "missing replay reason", status: "equal", wantError: true,
			change: func(f *verdictFixture) {
				var object map[string]any
				_ = json.Unmarshal(f.verdict, &object)
				delete(object["entries"].([]any)[0].(map[string]any), "reason")
				f.verdict, _ = json.Marshal(object)
				f.binding.VerdictDigest = evidence.Digest(f.verdict)
			}},
		{name: "missing test reason", status: "equal", wantError: true, change: func(f *verdictFixture) {
			var object map[string]any
			_ = json.Unmarshal(f.verdict, &object)
			delete(object["tests"].([]any)[0].(map[string]any), "reason")
			f.verdict, _ = json.Marshal(object)
			f.binding.VerdictDigest = evidence.Digest(f.verdict)
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			fixture := makeVerdictFixture(t, tc.status)
			if tc.change != nil {
				tc.change(&fixture)
			}
			outcome, err := proof.ReadBuildVerdict(bytes.NewReader(fixture.verdict),
				bytes.NewReader(fixture.validation), bytes.NewReader(fixture.ledger), fixture.binding)
			if (err != nil) != tc.wantError || (!tc.wantError && outcome.Candidate != tc.candidate) {
				t.Fatalf("outcome=%+v error=%v", outcome, err)
			}
			if tc.candidate {
				claim := proof.CheckClaim(outcome.Replay, proof.Claim{Kind: "no-output-change",
					ReplayCoverageComplete: true})
				if claim.Status != "holds" {
					t.Fatalf("candidate report=%+v", claim)
				}
			} else if !tc.wantError && tc.status == "equal" &&
				!strings.Contains(outcome.Reason, "not a candidate") {
				t.Fatalf("missing refusal: %+v", outcome)
			}
		})
	}
}

func TestReplayConsultUsesMeasuredCosts(t *testing.T) {
	for _, tc := range []struct {
		name           string
		test, cost     float64
		ready, consult bool
	}{
		{"unknown duration", 0, 20, true, false},
		{"non-finite duration", math.NaN(), 20, true, false},
		{"unknown cost", 60, 0, true, true},
		{"invalid cost", 60, -1, true, false},
		{"slower replay", 3, 20, true, false},
		{"equal cost", 20, 20, true, false},
		{"missing inputs", 60, 0, false, false},
		{"profitable and bound", 60, 20, true, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got := proof.ConsultReplay(tc.test, tc.cost, tc.ready)
			if got.Consult != tc.consult || got.Reason == "" {
				t.Fatalf("decision=%+v", got)
			}
			calls := 0
			decision, outcome, err := proof.ConsultAndReplay(context.Background(), tc.test,
				tc.cost, tc.ready, func(context.Context) (proof.VerdictOutcome, error) {
					calls++
					return proof.VerdictOutcome{TestID: "./sample/TestOne"}, nil
				})
			if err != nil || decision.Consult != tc.consult || (outcome != nil) != tc.consult ||
				calls != boolCount(tc.consult) {
				t.Fatalf("decision=%+v calls=%d error=%v", decision, calls, err)
			}
		})
	}
}

func boolCount(value bool) int {
	if value {
		return 1
	}
	return 0
}
