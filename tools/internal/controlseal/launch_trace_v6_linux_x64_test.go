//go:build linux && amd64

package controlseal

import (
	"crypto/ed25519"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"os"
	"strings"
	"testing"
)

func TestCSE3009LaunchReceiptV6ReplaysC10ReservationAndAdoption(t *testing.T) {
	contract, transcript, result := launchReceiptV6Fixture(t)
	fields, err := TraceAuthorityLaunchFieldsV4(transcript)
	if err != nil {
		t.Fatal(err)
	}
	contextFields, err := TraceLaunchContextFieldsV6(contract, result)
	if err != nil {
		t.Fatal(err)
	}
	for name, value := range contextFields {
		fields[name] = value
	}
	identity := contract.ExecutionIdentityV1()
	fields["schema"] = "tetra.v1.control-seal-evidence-launch-receipt.v6"
	fields["attempt_binding_sha256"] = hex.EncodeToString(identity.AttemptBindingSHA256[:])
	fields["execution_generation_id"] = hex.EncodeToString(identity.ExecutionGenerationID[:])
	fields["head_commit"] = hex.EncodeToString(identity.HeadCommitSHA256[:])
	fields["source_tree_sha256"] = hex.EncodeToString(identity.SourceTreeSHA256[:])
	fields["dirty"] = false
	captureReadyCallsite, _ := contract.Digest("capture_ready_callsite_sha256")
	fields["capture_ready_callsite_sha256"] = hex.EncodeToString(captureReadyCallsite[:])

	reservation := CandidatePrivateSinkReservationV2{
		AttemptBindingSHA256:          identity.AttemptBindingSHA256,
		ExecutionGenerationID:         identity.ExecutionGenerationID,
		PrivateSinkFD:                 199,
		PrePrepareEBADF:               9,
		PrePrepareFcntlCallsiteSHA256: bootstrapReservationTestDigest("v6-pre-prepare-fcntl"),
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
		BootstrapCommitSHA256:        bootstrapReservationTestDigest("v6-commit"),
		SinkObjectIdentitySHA256:     bootstrapReservationTestDigest("v6-sink"),
		ReceiptSealReadbackSHA256:    bootstrapReservationTestDigest("v6-readback"),
		CandidateProgramSHA256:       candidateProgram,
		PreDup3FcntlCallsiteSHA256:   bootstrapReservationTestDigest("v6-pre-dup3-fcntl"),
		Dup3CallsiteSHA256:           bootstrapReservationTestDigest("v6-dup3"),
		CloseSourceCallsiteSHA256:    bootstrapReservationTestDigest("v6-close198"),
		SourceFD:                     198,
		TargetFD:                     199,
		ExpectedEBADF:                9,
	}
	bootstrapFields, err := BootstrapReservationLaunchFieldsV6(
		contract, reservation, adoption,
	)
	if err != nil {
		t.Fatal(err)
	}
	for name, value := range bootstrapFields {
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
		value := bootstrapReservationTestDigest("v6-object-" + string(rune('0'+index)))
		identities[index] = hex.EncodeToString(value[:])
	}
	fields["bootstrap_capability_identity_sha256s"] = identities

	tracePair := append(
		append([]byte(nil), transcript.Exchange.Candidate.Response[:]...),
		transcript.Exchange.Worker.Response[:]...,
	)
	raw := canonicalJSONV6(t, fields)
	if _, err := ValidateLaunchReceiptTraceAuthorityV10(
		contract, raw, tracePair,
	); err != nil {
		t.Fatal(err)
	}
	if err := ValidateBootstrapReservationLaunchFieldsV6(
		contract, raw, reservation, adoption,
	); err != nil {
		t.Fatal(err)
	}

	mutations := map[string]func(map[string]any){
		"old schema": func(value map[string]any) {
			value["schema"] = "tetra.v1.control-seal-evidence-launch-receipt.v5"
		},
		"reservation digest": func(value map[string]any) {
			value["candidate_private_sink_reservation_sha256"] = strings.Repeat("0", 64)
		},
		"adoption digest": func(value map[string]any) {
			value["candidate_receipt_sink_adoption_sha256"] = strings.Repeat("0", 64)
		},
		"commit": func(value map[string]any) {
			value["bootstrap_capability_commit_sha256"] = hexDigestV6([]byte("substitute-commit"))
		},
		"receipt readback": func(value map[string]any) {
			value["candidate_receipt_seal_readback_sha256"] = hexDigestV6([]byte("substitute-readback"))
		},
		"sink identity": func(value map[string]any) {
			rows := value["bootstrap_capability_identity_sha256s"].([]any)
			rows[0] = hexDigestV6([]byte("substitute-sink"))
		},
		"profile": func(value map[string]any) {
			profile := value["bootstrap_reservation_replay_profile"].(map[string]any)
			profile["prepare_digest_future_observation"] = "ALLOWED"
		},
	}
	for name, mutate := range mutations {
		t.Run(name, func(t *testing.T) {
			current := cloneJSONMapV8(t, fields)
			mutate(current)
			mutated := canonicalJSONV6(t, current)
			if name == "old schema" {
				if _, err := ValidateLaunchReceiptTraceAuthorityV10(
					contract, mutated, tracePair,
				); FailureCode(err) != "CSE3009" {
					t.Fatalf("failure = %v, want CSE3009", err)
				}
				return
			}
			if err := ValidateBootstrapReservationLaunchFieldsV6(
				contract, mutated, reservation, adoption,
			); FailureCode(err) != "CSE3009" {
				t.Fatalf("failure = %v, want CSE3009", err)
			}
		})
	}
}

func launchReceiptV6Fixture(
	t *testing.T,
) (CaptureContractV10, TraceAuthorityTranscriptV1, ProtectedTraceBootstrapResultV10) {
	t.Helper()
	publicKey, privateKey := traceAuthorityKeyFixture(t)
	inputs := runtimeInputBytesV6Fixture()
	raw := captureContractV10RuntimeFixture(
		t, inputs, []byte("capture-producer-executable-v10-launch-receipt"),
	)
	var value map[string]any
	if err := json.Unmarshal(raw, &value); err != nil {
		t.Fatal(err)
	}
	keyID := TraceAuthorityKeyIDV1(publicKey)
	peer := PeerIdentity{PID: 701, UID: 1000, GID: 1000}
	authorityIdentity := TraceAuthorityEndpointIdentityV2(
		keyID, peer, 0x1020_3040_5060_7080,
	)
	value["trace_authority_public_key_ed25519_hex"] = hex.EncodeToString(publicKey[:])
	value["trace_authority_key_id_sha256"] = hex.EncodeToString(keyID[:])
	value["trace_authority_identity_sha256"] = hex.EncodeToString(authorityIdentity[:])
	contract, err := ParseCaptureContractV10(canonicalJSONV6(t, value))
	if err != nil {
		t.Fatal(err)
	}
	candidateContext, workerContext, err := preTraceLaunchContextsV10(contract)
	if err != nil {
		t.Fatal(err)
	}
	candidateContextRaw, _ := candidateContext.MarshalBinary()
	workerContextRaw, _ := workerContext.MarshalBinary()
	candidateHello, _ := ProtectedTraceHelloFromLaunchContextV1(candidateContext)
	workerHello, _ := ProtectedTraceHelloFromLaunchContextV1(workerContext)
	candidateIdentity := testDigest("launch-v6-candidate-identity")
	workerIdentity := testDigest("launch-v6-worker-identity")
	transcript := protectedTraceTranscriptFixtureV10(
		t,
		TraceAuthorityExchangeInputV10{
			Contract:                     contract,
			AttemptBindingSHA256:         candidateContext.AttemptBindingSHA256,
			CandidateTraceHelloSHA256:    sha256.Sum256(candidateHello[:]),
			WorkerTraceHelloSHA256:       sha256.Sum256(workerHello[:]),
			CandidatePIDFDIdentitySHA256: candidateIdentity,
			WorkerPIDFDIdentitySHA256:    workerIdentity,
		},
		publicKey,
		privateKey,
	)
	base := transcript.Exchange.Candidate.RequestSentNS
	result := ProtectedTraceBootstrapResultV10{
		CandidateHello: candidateHello,
		WorkerHello:    workerHello,
		CandidateHelloObservation: PacketObservation{
			PayloadBytes: ProtectedTraceHelloBytesV1,
			Credentials:  []PeerIdentity{{PID: 801, UID: 1000, GID: 1000}},
			ReceiveFlags: MessageCmsgCloexec,
		},
		WorkerHelloObservation: PacketObservation{
			PayloadBytes: ProtectedTraceHelloBytesV1,
			Credentials:  []PeerIdentity{{PID: 802, UID: 1000, GID: 1000}},
			ReceiveFlags: MessageCmsgCloexec,
		},
		CandidateLaunchContextSentNS:   base - 40,
		WorkerLaunchContextSentNS:      base - 30,
		CandidateHelloReceivedNS:       base - 20,
		WorkerHelloReceivedNS:          base - 10,
		CandidateProcessIdentitySHA256: candidateIdentity,
		WorkerProcessIdentitySHA256:    workerIdentity,
		Transcript:                     transcript,
	}
	copy(result.CandidateLaunchContext[:], candidateContextRaw)
	copy(result.WorkerLaunchContext[:], workerContextRaw)
	return contract, transcript, result
}

func protectedTraceTranscriptFixtureV10(
	t *testing.T,
	input TraceAuthorityExchangeInputV10,
	publicKey [ed25519.PublicKeySize]byte,
	privateKey ed25519.PrivateKey,
) TraceAuthorityTranscriptV1 {
	t.Helper()
	controller := PeerIdentity{
		PID: uint32(os.Getpid()), UID: uint32(os.Getuid()), GID: uint32(os.Getgid()),
	}
	peer := PeerIdentity{PID: 701, UID: 1000, GID: 1000}
	identity, ok := input.Contract.Digest("trace_authority_identity_sha256")
	if !ok {
		t.Fatal("trace authority identity absent")
	}
	candidateRequest, err := BuildTraceRequestV1(
		TraceRoleCandidate, 0, input.AttemptBindingSHA256,
		input.CandidateTraceHelloSHA256, input.CandidatePIDFDIdentitySHA256,
	)
	if err != nil {
		t.Fatal(err)
	}
	workerRequest, err := BuildTraceRequestV1(
		TraceRoleWorker, 1, input.AttemptBindingSHA256,
		input.WorkerTraceHelloSHA256, input.WorkerPIDFDIdentitySHA256,
	)
	if err != nil {
		t.Fatal(err)
	}
	base, err := monotonicNowV1()
	if err != nil {
		t.Fatal(err)
	}
	exchange := TraceExchangeV1{
		ContractSHA256: input.Contract.SHA256, AuthorityIdentitySHA256: identity,
		Peer: peer, SocketCookie: 0x1020_3040_5060_7080,
		Candidate: TraceRoleExchangeV1{
			Request: candidateRequest,
			Response: traceResponseFixture(
				TraceRoleCandidate, input.AttemptBindingSHA256,
				input.CandidatePIDFDIdentitySHA256,
			),
			RequestObservation:  tracePacketObservation(TraceRequestBytesV1, 1, controller),
			ResponseObservation: tracePacketObservation(TraceResponseBytesV1, 0, peer),
			RequestSentNS:       base + 10, ResponseReceivedNS: base + 20,
		},
		Worker: TraceRoleExchangeV1{
			Request: workerRequest,
			Response: traceResponseFixture(
				TraceRoleWorker, input.AttemptBindingSHA256,
				input.WorkerPIDFDIdentitySHA256,
			),
			RequestObservation:  tracePacketObservation(TraceRequestBytesV1, 1, controller),
			ResponseObservation: tracePacketObservation(TraceResponseBytesV1, 0, peer),
			RequestSentNS:       base + 30, ResponseReceivedNS: base + 40,
		},
	}
	finalize, _, err := BuildTraceFinalizeV1(exchange)
	if err != nil {
		t.Fatal(err)
	}
	provider := TraceAuthorityProviderObservationV1{
		CandidateRequestCredential: controller, CandidateRequestCredentialsCmsgCount: 1,
		WorkerRequestCredential: controller, WorkerRequestCredentialsCmsgCount: 1,
		CandidateRequestReceivedNS: base + 11, CandidateResponseSentNS: base + 19,
		WorkerRequestReceivedNS: base + 31, WorkerResponseSentNS: base + 39,
	}
	attestation, _, err := BuildTraceAuthorityAttestationV1(
		exchange, finalize, TraceAuthorityKeyIDV1(publicKey), provider, privateKey,
	)
	if err != nil {
		t.Fatal(err)
	}
	return TraceAuthorityTranscriptV1{
		Exchange: exchange, PublicKey: publicKey, KeyID: TraceAuthorityKeyIDV1(publicKey),
		Finalize:               finalize,
		FinalizeObservation:    tracePacketObservation(TraceFinalizeBytesV1, 0, controller),
		FinalizeSentNS:         base + 50,
		Attestation:            attestation,
		AttestationObservation: tracePacketObservation(TraceAttestationBytesV1, 0, peer),
		AttestationReceivedNS:  base + 60,
	}
}
