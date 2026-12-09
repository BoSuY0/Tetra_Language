package command

import (
	"bytes"
	"encoding/json"
	"slices"
	"strings"
	"testing"
)

func syntheticV3WireFact(f protectedV3Fact) protectedV3WireFact {
	return protectedV3WireFact{
		FamilyID: f.Key.FamilyID, ID: f.Key.ID, Revision: f.Revision, InputSHA256: f.InputSHA256,
		InvocationSHA256: f.InvocationSHA256, ApplicabilitySHA: f.ApplicabilitySHA256,
		Mode: f.Mode, Target: f.Target, Outcome: f.Outcome, StartMS: f.StartMS, EndMS: f.EndMS,
		Action: f.Action, Exit: f.Exit, Artifact: f.Artifact, ArtifactSHA256: f.ArtifactSHA256,
		ExceptionSHA256: f.ExceptionSHA256,
	}
}

func syntheticV3Wire(t *testing.T, f protectedV3Fixture) map[string]any {
	t.Helper()
	id := f.witness.Identity
	identity := map[string]any{
		"repository_id": id.RepositoryID, "run_id": id.RunID, "job_id": id.JobID,
		"run_attempt": id.RunAttempt, "observer_sha": id.ObserverSHA, "candidate_sha": id.CandidateSHA,
		"candidate_tree": id.CandidateTree, "base_sha": id.BaseSHA, "attempt_id": id.AttemptID,
		"profile": id.Profile, "mode": id.Mode, "target": id.Target, "plan_sha256": id.PlanSHA256,
		"contract_sha256": id.ContractSHA256, "environment_sha256": id.EnvironmentSHA256,
	}
	rows := make([]map[string]any, 0, len(f.witness.Facts))
	for _, fact := range f.witness.Facts {
		var row map[string]any
		if err := json.Unmarshal(protectedV3JSON(t, syntheticV3WireFact(fact)), &row); err != nil {
			t.Fatal(err)
		}
		rows = append(rows, row)
	}
	doc := map[string]any{"schema": protectedV3WireSchema, "identity": identity, "terminals": rows}
	if f.witness.RunStartMS != 0 {
		doc["run_start_ms"] = f.witness.RunStartMS
	}
	if f.witness.RetainedFailure != nil {
		doc["retained_failure"] = syntheticV3WireFact(*f.witness.RetainedFailure)
	}
	return doc
}

func syntheticV3WireProof(t *testing.T, f protectedV3Fixture, raw []byte) fixtureGitHubAuthority {
	t.Helper()
	proof := f.authority(t)
	proof.subject = bytes.Clone(raw)
	proof.certificate.SubjectSHA256 = providerWitnessDigest(raw)
	proof.custody.SubjectSHA256 = proof.certificate.SubjectSHA256
	return proof
}

func reconcileSyntheticV3Wire(
	t *testing.T, f protectedV3Fixture, raw []byte, proof githubWitnessVerifier,
) (protectedV3Report, error) {
	t.Helper()
	bundle := f.authority(t).bundle
	return f.expected.reconcileVersionedGitHubV3(t.Context(), f.policy, proof, raw, bundle,
		f.files, validateV3Fixture)
}

func TestProtectedV3WireKeepsAuthenticatedFactsAndRunClocksSeparate(t *testing.T) {
	canonical, advisory := newProtectedV3Fixture(t, "canonical"), newProtectedV3Fixture(t, "advisory")
	canonical.witness.RunStartMS, advisory.witness.RunStartMS = 108, 102
	canonical.witness.Facts = []protectedV3Fact{
		canonical.fact(protectedV3CGO, "failed", 126),
		canonical.fact(protectedV3Go, "passed", 137),
	}
	advisory.witness.Facts = []protectedV3Fact{
		advisory.fact(protectedV3CGO, "exception", 111),
		advisory.fact(protectedV3Go, "passed", 122),
	}
	var runs []protectedV3Report
	for _, f := range []protectedV3Fixture{canonical, advisory} {
		raw := protectedV3JSON(t, syntheticV3Wire(t, f))
		proof := syntheticV3WireProof(t, f, raw)
		report, err := reconcileSyntheticV3Wire(t, f, raw, proof)
		if err != nil || !report.Bound || report.Complete {
			t.Fatalf("wrong authenticated receipt result: %+v (%v)", report, err)
		}
		runs = append(runs, report)
	}
	result := compareProtectedV3(runs[0], runs[1])
	if !result.ComparableRuns || result.Status != "incomplete" ||
		result.CanonicalStatus != "failed" || result.CanonicalFirstMS == nil ||
		*result.CanonicalFirstMS != 18 || result.AdvisoryFirstMS == nil ||
		*result.AdvisoryFirstMS != 20 ||
		!slices.Equal(result.MissedFailures, []protectedV3Key{protectedV3CGO}) ||
		!slices.Equal(result.AdvisoryExceptions, []protectedV3Key{protectedV3CGO}) {
		t.Fatalf("named failure, exception or actual timing changed in normalization: %+v", result)
	}
	raw := protectedV3JSON(t, syntheticV3Wire(t, canonical))
	proof := syntheticV3WireProof(t, canonical, raw)
	proof.custody.JobID++
	if report, err := reconcileSyntheticV3Wire(t, canonical, raw, proof); err == nil || report.Bound ||
		len(report.Units) != 0 || !strings.Contains(err.Error(), "exact witness bytes") {
		t.Fatalf("the wire bypassed exact job custody: %+v (%v)", report, err)
	}
	proof = syntheticV3WireProof(t, canonical, raw)
	report, err := reconcileSyntheticV3Wire(t, canonical, append(raw, '\n'), proof)
	if err == nil || report.Bound {
		t.Fatalf("the wire accepted bytes other than the verified subject: %+v (%v)", report, err)
	}
	advisory.witness.RunStartMS = 0
	raw = protectedV3JSON(t, syntheticV3Wire(t, advisory))
	proof = syntheticV3WireProof(t, advisory, raw)
	untimed, err := reconcileSyntheticV3Wire(t, advisory, raw, proof)
	result = compareProtectedV3(runs[0], untimed)
	if err != nil || !untimed.Bound || untimed.Complete || result.AdvisoryFirstMS != nil {
		t.Fatalf("missing observed run start was not preserved: %+v (%v)",
			result, err)
	}
}

func TestProtectedV3WireRejectsUnboundAndAmbiguousEnvelopes(t *testing.T) {
	for _, tc := range []struct {
		name   string
		change func(map[string]any, []byte) []byte
	}{
		{"wrong profile", func(doc map[string]any, _ []byte) []byte {
			doc["identity"].(map[string]any)["profile"] = "quick"
			return nil
		}},
		{"wrong plan", func(doc map[string]any, _ []byte) []byte {
			doc["identity"].(map[string]any)["plan_sha256"] = strings.Repeat("f", 64)
			return nil
		}},
		{"wrong contract", func(doc map[string]any, _ []byte) []byte {
			doc["identity"].(map[string]any)["contract_sha256"] = strings.Repeat("f", 64)
			return nil
		}},
		{"impossible provider ID", func(doc map[string]any, _ []byte) []byte {
			doc["identity"].(map[string]any)["run_id"] = -1
			return nil
		}},
		{"aliased key", func(doc map[string]any, _ []byte) []byte {
			doc["Identity"] = doc["identity"]
			return nil
		}},
		{"unknown schema", func(doc map[string]any, _ []byte) []byte {
			doc["schema"] = "tetra.test-all.canonical-go-observation.v1"
			return nil
		}},
		{"missing terminal array", func(doc map[string]any, _ []byte) []byte {
			delete(doc, "terminals")
			return nil
		}},
		{"null start", func(doc map[string]any, _ []byte) []byte {
			doc["run_start_ms"] = nil
			return nil
		}},
		{"stale start", func(doc map[string]any, _ []byte) []byte {
			doc["run_start_ms"] = 99
			return nil
		}},
		{"start after attestation", func(doc map[string]any, _ []byte) []byte {
			doc["run_start_ms"] = 161
			return nil
		}},
		{"duplicate nested key", func(_ map[string]any, raw []byte) []byte {
			return bytes.Replace(raw, []byte(`"repository_id":`),
				[]byte(`"repository_id":1,"repository_id":`), 1)
		}},
		{"overbound shape", func(doc map[string]any, _ []byte) []byte {
			doc["terminals"] = make([]int, 16_001)
			return nil
		}},
		{"overbound bytes", func(_ map[string]any, _ []byte) []byte {
			return bytes.Repeat([]byte(" "), (8<<20)+1)
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := newProtectedV3Fixture(t, "canonical")
			f.witness.Facts = []protectedV3Fact{f.fact(protectedV3Go, "passed", 124)}
			doc := syntheticV3Wire(t, f)
			raw := tc.change(doc, protectedV3JSON(t, doc))
			if raw == nil {
				raw = protectedV3JSON(t, doc)
			}
			proof := syntheticV3WireProof(t, f, raw)
			got, err := reconcileSyntheticV3Wire(t, f, raw, proof)
			if err == nil || got.Bound || got.Status != "incomplete" || len(got.Units) != 0 {
				t.Fatalf("unbound or ambiguous envelope qualified: %+v (%v)", got, err)
			}
		})
	}
}

func TestProtectedV3WireRefusesRowsWithoutOverwritingBoundFailure(t *testing.T) {
	for _, tc := range []struct {
		name   string
		change func(map[string]any, map[string]any)
	}{
		{"stale fact", func(_ map[string]any, row map[string]any) { row["start_ms"] = 104 }},
		{"impossible interval", func(_ map[string]any, row map[string]any) { row["end_ms"] = 109 }},
		{"fact after attestation", func(_ map[string]any, row map[string]any) { row["end_ms"] = 161 }},
		{"missing actual input", func(_ map[string]any, row map[string]any) {
			delete(row, "input_sha256")
		}},
		{"wrong invocation", func(_ map[string]any, row map[string]any) {
			row["invocation_sha256"] = strings.Repeat("f", 64)
		}},
		{"invented leaf exit", func(_ map[string]any, row map[string]any) { row["exit_code"] = 0 }},
		{"ambiguous null exit", func(_ map[string]any, row map[string]any) { row["exit_code"] = nil }},
		{"local reported-pass", func(_ map[string]any, row map[string]any) {
			row["outcome"] = "reported-pass"
		}},
		{"extra field", func(_ map[string]any, row map[string]any) { row["expected_start_ms"] = 110 }},
		{"unknown key", func(_ map[string]any, row map[string]any) { row["id"] = "another-case" }},
		{"unknown artifact path", func(_ map[string]any, row map[string]any) {
			row["artifact"] = "../x"
		}},
		{"duplicate keyed terminal", func(doc map[string]any, row map[string]any) {
			doc["terminals"] = []map[string]any{row, row}
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := newProtectedV3Fixture(t, "canonical")
			f.witness.Facts = []protectedV3Fact{f.fact(protectedV3Go, "passed", 124)}
			failure := f.fact(protectedV3Wrapper, "failed", 122)
			delete(f.files, failure.Artifact)
			failure.Artifact, failure.ArtifactSHA256 = "", ""
			f.witness.RetainedFailure = &failure
			doc := syntheticV3Wire(t, f)
			tc.change(doc, doc["terminals"].([]map[string]any)[0])
			raw := protectedV3JSON(t, doc)
			proof := syntheticV3WireProof(t, f, raw)
			got, err := reconcileSyntheticV3Wire(t, f, raw, proof)
			if err != nil || !got.Bound || got.Complete || got.Status != "failed" ||
				got.Units[protectedV3Go].state != "missing" ||
				got.Units[protectedV3Wrapper].state != "failed" ||
				!slices.ContainsFunc(got.Gaps, func(gap string) bool {
					return strings.Contains(gap, "were refused")
				}) {
				t.Fatalf("invalid terminal hid unrelated failure or qualified: %+v (%v)", got, err)
			}
		})
	}
}
