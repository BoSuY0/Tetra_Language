//go:build linux && amd64

package controlseal

import (
	"encoding/hex"
	"encoding/json"
	"fmt"
	"strings"
	"testing"
)

func TestCSE3010DomainVerdictV10ReplaysL6ReservationShape(t *testing.T) {
	contract, launch, tracePair := domainVerdictV10Fixture(t)
	bundle, y2 := rawOutputEnvelopeFixtureObjectsFullV8(
		t,
		contract.SHA256,
		contract.ExecutionIdentityV1(),
		tracePair,
		launch,
	)
	raw, _, err := BuildRawEvidenceOutputEnvelopeV10(contract, bundle, y2)
	if err != nil {
		t.Fatal(err)
	}
	envelope, err := ParseRawEvidenceOutputEnvelopeV10(raw, contract)
	if err != nil {
		t.Fatal(err)
	}
	verdict, err := BuildDomainVerdictV10(contract, envelope)
	if err != nil {
		t.Fatal(err)
	}
	if err := ValidateDomainVerdictExecutionIdentityV10(contract, verdict); err != nil {
		t.Fatal(err)
	}

	mutated := cloneJSONMapV8(t, decodeJSONMapV10(t, launch))
	mutated["candidate_private_sink_reservation_sha256"] = strings.Repeat("0", 64)
	mutatedLaunch := canonicalJSONV6(t, mutated)
	mutatedBundle, mutatedY2 := rawOutputEnvelopeFixtureObjectsFullV8(
		t,
		contract.SHA256,
		contract.ExecutionIdentityV1(),
		tracePair,
		mutatedLaunch,
	)
	mutatedRaw, _, err := BuildRawEvidenceOutputEnvelopeV10(
		contract, mutatedBundle, mutatedY2,
	)
	if err != nil {
		t.Fatal(err)
	}
	mutatedEnvelope, err := ParseRawEvidenceOutputEnvelopeV10(mutatedRaw, contract)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := BuildDomainVerdictV10(
		contract, mutatedEnvelope,
	); FailureCode(err) != "CSE3009" {
		t.Fatalf("L6 reservation substitution failure = %v, want CSE3009", err)
	}
}

func domainVerdictV10Fixture(
	t *testing.T,
) (CaptureContractV10, []byte, []byte) {
	t.Helper()
	contract, transcript, result := launchReceiptV6Fixture(t)
	fields, err := TraceAuthorityLaunchFieldsV4(transcript)
	if err != nil {
		t.Fatal(err)
	}
	contexts, err := TraceLaunchContextFieldsV6(contract, result)
	if err != nil {
		t.Fatal(err)
	}
	for name, value := range contexts {
		fields[name] = value
	}
	identity := contract.ExecutionIdentityV1()
	fields["schema"] = "tetra.v1.control-seal-evidence-launch-receipt.v6"
	fields["attempt_binding_sha256"] = hex.EncodeToString(identity.AttemptBindingSHA256[:])
	fields["execution_generation_id"] = hex.EncodeToString(identity.ExecutionGenerationID[:])
	fields["head_commit"] = hex.EncodeToString(identity.HeadCommitSHA256[:])
	fields["source_tree_sha256"] = hex.EncodeToString(identity.SourceTreeSHA256[:])
	fields["dirty"] = false
	fields["status"] = "TRACE_READY_BOOTSTRAP_PROC_EXCHANGE_CLOSED"
	fields["protocol_abi"] = 3
	fields["capture_ready_sha256"] = hexDigestV6([]byte("ready"))
	fields["proc_exchange_root_sha256"] = hexDigestV6([]byte("exchange"))
	fields["worker_proc_ready_sha256"] = hexDigestV6([]byte("worker-ready"))
	fields["candidate_control_channel_closed_before_receipt_use"] = true
	fields["promotion_eligible"] = false
	captureReadyCallsite, _ := contract.Digest("capture_ready_callsite_sha256")
	fields["capture_ready_callsite_sha256"] = hex.EncodeToString(captureReadyCallsite[:])

	reservation := CandidatePrivateSinkReservationV2{
		AttemptBindingSHA256:          identity.AttemptBindingSHA256,
		ExecutionGenerationID:         identity.ExecutionGenerationID,
		PrivateSinkFD:                 199,
		PrePrepareEBADF:               9,
		PrePrepareFcntlCallsiteSHA256: bootstrapReservationTestDigest("domain-v10-pre-prepare"),
	}
	reservationSHA256, err := reservation.DigestV2()
	if err != nil {
		t.Fatal(err)
	}
	candidateProgram, _ := contract.Digest("candidate_seccomp_profile_sha256")
	adoption := CandidateReceiptSinkAdoptionV1{
		AttemptBindingSHA256:         identity.AttemptBindingSHA256,
		ExecutionGenerationID:        identity.ExecutionGenerationID,
		PrivateSinkReservationSHA256: reservationSHA256,
		BootstrapCommitSHA256:        bootstrapReservationTestDigest("domain-v10-commit"),
		SinkObjectIdentitySHA256:     bootstrapReservationTestDigest("domain-v10-sink"),
		ReceiptSealReadbackSHA256:    bootstrapReservationTestDigest("domain-v10-readback"),
		CandidateProgramSHA256:       candidateProgram,
		PreDup3FcntlCallsiteSHA256:   bootstrapReservationTestDigest("domain-v10-pre-dup3"),
		Dup3CallsiteSHA256:           bootstrapReservationTestDigest("domain-v10-dup3"),
		CloseSourceCallsiteSHA256:    bootstrapReservationTestDigest("domain-v10-close"),
		SourceFD:                     198,
		TargetFD:                     199,
		ExpectedEBADF:                9,
	}
	bootstrap, err := BootstrapReservationLaunchFieldsV6(contract, reservation, adoption)
	if err != nil {
		t.Fatal(err)
	}
	for name, value := range bootstrap {
		fields[name] = value
	}
	fields["bootstrap_capability_commit_sha256"] = hex.EncodeToString(
		adoption.BootstrapCommitSHA256[:],
	)
	fields["candidate_receipt_seal_readback_sha256"] = hex.EncodeToString(
		adoption.ReceiptSealReadbackSHA256[:],
	)
	fields["candidate_seccomp_profile_sha256"] = hex.EncodeToString(candidateProgram[:])
	identities := make([]string, 9)
	identities[0] = hex.EncodeToString(adoption.SinkObjectIdentitySHA256[:])
	for index := 1; index < len(identities); index++ {
		value := bootstrapReservationTestDigest(fmt.Sprintf("domain-v10-object-%d", index))
		identities[index] = hex.EncodeToString(value[:])
	}
	fields["bootstrap_capability_identity_sha256s"] = identities
	tracePair := append(
		append([]byte(nil), transcript.Exchange.Candidate.Response[:]...),
		transcript.Exchange.Worker.Response[:]...,
	)
	return contract, canonicalJSONV6(t, fields), tracePair
}

func decodeJSONMapV10(t *testing.T, raw []byte) map[string]any {
	t.Helper()
	var result map[string]any
	if err := json.Unmarshal(raw, &result); err != nil {
		t.Fatal(err)
	}
	return result
}
