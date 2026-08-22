package controlseal

import (
	"encoding/hex"
	"encoding/json"
	"testing"
)

func TestCSE3009C15ExecutionIdentityAndRawOutputUseActiveLineage(t *testing.T) {
	inputs := runtimeInputBytesV6Fixture()
	contract, err := ParseCaptureContractV15(captureContractV15RuntimeFixture(
		t,
		inputs,
		[]byte("capture-producer-executable-v15-active-lineage"),
	))
	if err != nil {
		t.Fatal(err)
	}
	identity := contract.ExecutionIdentityV1()
	launch := canonicalJSONV6(t, map[string]any{
		"schema":                  "tetra.v1.control-seal-evidence-launch-receipt.v13",
		"attempt_binding_sha256":  hex.EncodeToString(identity.AttemptBindingSHA256[:]),
		"execution_generation_id": hex.EncodeToString(identity.ExecutionGenerationID[:]),
		"head_commit":             hex.EncodeToString(identity.HeadCommitSHA256[:]),
		"source_tree_sha256":      hex.EncodeToString(identity.SourceTreeSHA256[:]),
		"capture_contract_sha256": hex.EncodeToString(contract.SHA256[:]),
		"dirty":                   false,
	})
	if err := ValidateLaunchReceiptExecutionIdentityV15(contract, launch); err != nil {
		t.Fatal(err)
	}

	transcript := traceAuthorityTranscriptFixtureForContractAndAttempt(
		t,
		contract.SHA256,
		identity.AttemptBindingSHA256,
	)
	tracePair := append(
		append([]byte(nil), transcript.Exchange.Candidate.Response[:]...),
		transcript.Exchange.Worker.Response[:]...,
	)
	bundle, y2 := rawOutputEnvelopeFixtureObjectsFullV8(
		t,
		contract.SHA256,
		identity,
		tracePair,
		launch,
	)
	if err := ValidateRawEvidenceReceiptExecutionIdentityV15(contract, y2); err != nil {
		t.Fatal(err)
	}
	raw, _, err := BuildRawEvidenceOutputEnvelopeV15(contract, bundle, y2)
	if err != nil {
		t.Fatal(err)
	}
	parsed, err := ParseRawEvidenceOutputEnvelopeV15(raw, contract)
	if err != nil {
		t.Fatal(err)
	}
	if !equalBytesV1(parsed.RawBundle, bundle) || !equalBytesV1(parsed.Y2, y2) {
		t.Fatal("C15 raw-output replay drifted")
	}

	verdict := canonicalJSONV6(t, map[string]any{
		"attempt_binding_sha256":               hex.EncodeToString(identity.AttemptBindingSHA256[:]),
		"execution_generation_id":              hex.EncodeToString(identity.ExecutionGenerationID[:]),
		"head_commit":                          hex.EncodeToString(identity.HeadCommitSHA256[:]),
		"source_tree_sha256":                   hex.EncodeToString(identity.SourceTreeSHA256[:]),
		"validator_executable_binding_sha256":  hex.EncodeToString(identity.ValidatorExecutableBindingSHA256[:]),
		"control_seal_capture_contract_sha256": hex.EncodeToString(contract.SHA256[:]),
		"dirty":                                false,
	})
	if err := ValidateDomainVerdictExecutionIdentityV15(contract, verdict); err != nil {
		t.Fatal(err)
	}

	var substituted map[string]any
	if err := json.Unmarshal(y2, &substituted); err != nil {
		t.Fatal(err)
	}
	substituted["capture_producer_binding_sha256"] = hexDigestV6(
		[]byte("substituted-c15-producer"),
	)
	if _, _, err := BuildRawEvidenceOutputEnvelopeV15(
		contract,
		bundle,
		canonicalJSONV6(t, substituted),
	); FailureCode(err) != "CSE3009" {
		t.Fatalf("substituted C15 producer failure = %v, want CSE3009", err)
	}
}
