//go:build linux && amd64

package controlseal

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"strings"
	"testing"
)

func TestCSE3009LaunchReceiptV5ReplaysC9ContextsHellosAndTraceAuthority(t *testing.T) {
	contract, transcript, result := launchReceiptV5Fixture(t)
	fields := launchReceiptV5Fields(t, contract, transcript, result)
	tracePair := append(
		append([]byte(nil), transcript.Exchange.Candidate.Response[:]...),
		transcript.Exchange.Worker.Response[:]...,
	)
	raw := canonicalJSONV6(t, fields)
	if _, err := ValidateLaunchReceiptTraceAuthorityV9(
		contract, raw, tracePair,
	); err != nil {
		t.Fatal(err)
	}

	mutations := map[string]func(map[string]any){
		"candidate-context": func(value map[string]any) {
			encoded := value["candidate_launch_context_hex"].(string)
			value["candidate_launch_context_hex"] = "f" + encoded[1:]
		},
		"context-pair-digest": func(value map[string]any) {
			value["launch_context_pair_sha256"] = strings.Repeat("0", 64)
		},
		"worker-hello": func(value map[string]any) {
			encoded := value["worker_trace_hello_hex"].(string)
			value["worker_trace_hello_hex"] = encoded[:126] + "00"
		},
		"hello-credential": func(value map[string]any) {
			value["candidate_trace_hello_credential_pid"] = uint32(0)
		},
		"time-order": func(value map[string]any) {
			value["worker_launch_context_sent_monotonic_ns_u64"] =
				value["candidate_launch_context_sent_monotonic_ns_u64"]
		},
		"retry": func(value map[string]any) {
			value["launch_context_retry_count"] = 1
		},
		"callsite": func(value map[string]any) {
			value["capture_ready_callsite_sha256"] = hexDigestV6([]byte("substitute-callsite"))
		},
		"old-schema": func(value map[string]any) {
			value["schema"] = "tetra.v1.control-seal-evidence-launch-receipt.v4"
		},
	}
	for name, mutate := range mutations {
		t.Run(name, func(t *testing.T) {
			current := cloneJSONMapV8(t, fields)
			mutate(current)
			if _, err := ValidateLaunchReceiptTraceAuthorityV9(
				contract, canonicalJSONV6(t, current), tracePair,
			); FailureCode(err) != "CSE3009" {
				t.Fatalf("failure = %v, want CSE3009", err)
			}
		})
	}
}

func TestCSE3009TraceLaunchContextFieldsV5UseExactBinaryRoots(t *testing.T) {
	contract, _, result := launchReceiptV5Fixture(t)
	fields, err := TraceLaunchContextFieldsV5(contract, result)
	if err != nil {
		t.Fatal(err)
	}
	candidate, err := ParseControlSealPreTraceLaunchContextV1(
		result.CandidateLaunchContext[:], TraceRoleCandidate,
	)
	if err != nil {
		t.Fatal(err)
	}
	worker, err := ParseControlSealPreTraceLaunchContextV1(
		result.WorkerLaunchContext[:], TraceRoleWorker,
	)
	if err != nil {
		t.Fatal(err)
	}
	candidateDigest, _ := candidate.DigestV1()
	workerDigest, _ := worker.DigestV1()
	pairDigest, _ := ControlSealPreTraceLaunchContextPairDigestV1(candidate, worker)
	candidateHelloDigest := sha256.Sum256(result.CandidateHello[:])
	workerHelloDigest := sha256.Sum256(result.WorkerHello[:])
	for name, want := range map[string]string{
		"candidate_launch_context_sha256": hex.EncodeToString(candidateDigest[:]),
		"worker_launch_context_sha256":    hex.EncodeToString(workerDigest[:]),
		"launch_context_pair_sha256":      hex.EncodeToString(pairDigest[:]),
		"candidate_trace_hello_sha256":    hex.EncodeToString(candidateHelloDigest[:]),
		"worker_trace_hello_sha256":       hex.EncodeToString(workerHelloDigest[:]),
	} {
		if fields[name] != want {
			t.Fatalf("%s = %v, want %s", name, fields[name], want)
		}
	}
}

func launchReceiptV5Fixture(
	t *testing.T,
) (CaptureContractV9, TraceAuthorityTranscriptV1, ProtectedTraceBootstrapResultV9) {
	t.Helper()
	publicKey, privateKey := traceAuthorityKeyFixture(t)
	inputs := runtimeInputBytesV6Fixture()
	currentExecutable := []byte("capture-producer-executable-v9-launch-receipt")
	raw := captureContractV9RuntimeFixture(t, inputs, currentExecutable)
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
	contract, err := ParseCaptureContractV9(canonicalJSONV6(t, value))
	if err != nil {
		t.Fatal(err)
	}
	candidateContext, workerContext, err := preTraceLaunchContextsV1(contract)
	if err != nil {
		t.Fatal(err)
	}
	candidateContextRaw, _ := candidateContext.MarshalBinary()
	workerContextRaw, _ := workerContext.MarshalBinary()
	candidateHello, _ := ProtectedTraceHelloFromLaunchContextV1(candidateContext)
	workerHello, _ := ProtectedTraceHelloFromLaunchContextV1(workerContext)
	candidateIdentity := testDigest("launch-v5-candidate-identity")
	workerIdentity := testDigest("launch-v5-worker-identity")
	exchangeInput := TraceAuthorityExchangeInputV9{
		Contract:                     contract,
		AttemptBindingSHA256:         candidateContext.AttemptBindingSHA256,
		CandidateTraceHelloSHA256:    sha256.Sum256(candidateHello[:]),
		WorkerTraceHelloSHA256:       sha256.Sum256(workerHello[:]),
		CandidatePIDFDIdentitySHA256: candidateIdentity,
		WorkerPIDFDIdentitySHA256:    workerIdentity,
	}
	transcript := protectedTraceTranscriptFixtureV9(
		t, exchangeInput, publicKey, privateKey,
	)
	base := transcript.Exchange.Candidate.RequestSentNS
	controllerUID, controllerGID := uint32(1000), uint32(1000)
	result := ProtectedTraceBootstrapResultV9{
		CandidateHello: candidateHello,
		WorkerHello:    workerHello,
		CandidateHelloObservation: PacketObservation{
			PayloadBytes: ProtectedTraceHelloBytesV1,
			Credentials:  []PeerIdentity{{PID: 801, UID: controllerUID, GID: controllerGID}},
			ReceiveFlags: MessageCmsgCloexec,
		},
		WorkerHelloObservation: PacketObservation{
			PayloadBytes: ProtectedTraceHelloBytesV1,
			Credentials:  []PeerIdentity{{PID: 802, UID: controllerUID, GID: controllerGID}},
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

func launchReceiptV5Fields(
	t *testing.T,
	contract CaptureContractV9,
	transcript TraceAuthorityTranscriptV1,
	result ProtectedTraceBootstrapResultV9,
) map[string]any {
	t.Helper()
	fields, err := TraceAuthorityLaunchFieldsV4(transcript)
	if err != nil {
		t.Fatal(err)
	}
	contextFields, err := TraceLaunchContextFieldsV5(contract, result)
	if err != nil {
		t.Fatal(err)
	}
	for name, value := range contextFields {
		fields[name] = value
	}
	identity := contract.ExecutionIdentityV1()
	fields["schema"] = "tetra.v1.control-seal-evidence-launch-receipt.v5"
	fields["attempt_binding_sha256"] = hex.EncodeToString(identity.AttemptBindingSHA256[:])
	fields["execution_generation_id"] = hex.EncodeToString(identity.ExecutionGenerationID[:])
	fields["head_commit"] = hex.EncodeToString(identity.HeadCommitSHA256[:])
	fields["source_tree_sha256"] = hex.EncodeToString(identity.SourceTreeSHA256[:])
	fields["dirty"] = false
	callsite, _ := contract.Digest("capture_ready_callsite_sha256")
	fields["capture_ready_callsite_sha256"] = hex.EncodeToString(callsite[:])
	return fields
}
