package controlseal

import (
	"encoding/json"
	"testing"
)

func TestCSE3009DomainVerdictV3DefersPromotionWhenRetainedReplayRejects(
	t *testing.T,
) {
	contract := traceAuthorityContractV8Fixture(t)
	bundle, y2 := rawOutputEnvelopeFixtureFullV8(t, contract)
	raw, _, err := BuildRawEvidenceOutputEnvelopeV8(contract, bundle, y2)
	if err != nil {
		t.Fatal(err)
	}
	envelope, err := ParseRawEvidenceOutputEnvelopeV8(raw, contract)
	if err != nil {
		t.Fatal(err)
	}
	called := false
	_, err = buildDomainVerdictV3(domainVerdictAuthorityV3{
		trusted:        trustedCaptureContractV8(contract),
		contractSHA256: contract.SHA256,
		identity:       contract.ExecutionIdentityV1(),
		launchSchema:   "tetra.v1.control-seal-evidence-launch-receipt.v4",
		validateY2: func(raw []byte) error {
			return ValidateRawEvidenceReceiptExecutionIdentityV1(contract, raw)
		},
		validateLaunch: func(
			launchRaw []byte,
			traceRaw []byte,
		) (TraceAuthorityTranscriptDigestsV1, error) {
			return ValidateLaunchReceiptTraceAuthorityV8(contract, launchRaw, traceRaw)
		},
		validateDeferredReplay: func(
			_ []byte,
			_ map[string]json.RawMessage,
			_ map[string]json.RawMessage,
			_ map[string]json.RawMessage,
			_ map[string]json.RawMessage,
		) error {
			called = true
			return failure("CSE3009", "retained deferred replay rejected")
		},
		validateFinalVerdict: func(raw []byte) error {
			return ValidateDomainVerdictExecutionIdentityV1(contract, raw)
		},
	}, envelope)
	if FailureCode(err) != "CSE3009" || !called {
		t.Fatalf("deferred replay failure = %v, called = %v", err, called)
	}
}

func TestCSE3009DomainVerdictV15RejectsPartialHistoricalProjection(t *testing.T) {
	inputs := controlSealStaticSeccompFixtureV8(t)
	contract, err := ParseCaptureContractV15(captureContractV15RuntimeFixture(
		t,
		runtimeInputBytesV6FromV8(inputs),
		inputs.CurrentExecutable,
	))
	if err != nil {
		t.Fatal(err)
	}
	identity := contract.ExecutionIdentityV1()
	launch := canonicalJSONV6(t, map[string]any{
		"schema":                  "tetra.v1.control-seal-evidence-launch-receipt.v13",
		"attempt_binding_sha256":  digestTextV1(identity.AttemptBindingSHA256),
		"execution_generation_id": digestTextV1(identity.ExecutionGenerationID),
		"head_commit":             digestTextV1(identity.HeadCommitSHA256),
		"source_tree_sha256":      digestTextV1(identity.SourceTreeSHA256),
		"capture_contract_sha256": digestTextV1(contract.SHA256),
		"dirty":                   false,
	})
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
	raw, _, err := BuildRawEvidenceOutputEnvelopeV15(contract, bundle, y2)
	if err != nil {
		t.Fatal(err)
	}
	envelope, err := ParseRawEvidenceOutputEnvelopeV15(raw, contract)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := BuildDomainVerdictV15(
		contract,
		inputs,
		envelope,
	); FailureCode(err) != "CSE3009" {
		t.Fatalf("partial historical projection failure = %v, want CSE3009", err)
	}
}
