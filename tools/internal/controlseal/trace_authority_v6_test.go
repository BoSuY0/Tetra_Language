package controlseal

import (
	"crypto/ed25519"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"strings"
	"testing"
	"tetra_language/tools/internal/releasefixture"
)

func TestCSE3001CaptureContractV6BindsEd25519AuthorityKey(t *testing.T) {
	publicKey, _ := traceAuthorityKeyFixture(t)
	raw := captureContractV6AuthorityFixture(t, publicKey)
	contract, err := ParseCaptureContractV6(raw)
	if err != nil {
		t.Fatal(err)
	}
	if contract.SHA256 != sha256.Sum256(raw) ||
		contract.TraceAuthorityPublicKey != publicKey ||
		contract.TraceAuthorityKeyID != TraceAuthorityKeyIDV1(publicKey) {
		t.Fatal("C6 contract authority key binding drifted")
	}

	var value map[string]any
	if err := json.Unmarshal(raw, &value); err != nil {
		t.Fatal(err)
	}
	mutations := []func(map[string]any){
		func(current map[string]any) {
			current["trace_authority_public_key_ed25519_hex"] =
				strings.Repeat("0", ed25519.PublicKeySize*2)
		},
		func(current map[string]any) {
			digest := testDigest("substitute-key")
			current["trace_authority_public_key_ed25519_hex"] =
				hex.EncodeToString(digest[:])
		},
		func(current map[string]any) {
			digest := testDigest("substitute-key-id")
			current["trace_authority_key_id_sha256"] =
				hex.EncodeToString(digest[:])
		},
		func(current map[string]any) {
			current["schema"] = "tetra.v1.control-seal-capture-contract.v5"
		},
	}
	for index, mutate := range mutations {
		var current map[string]any
		if err := json.Unmarshal(raw, &current); err != nil {
			t.Fatal(err)
		}
		mutate(current)
		mutated := canonicalJSONV6(t, current)
		if _, err := ParseCaptureContractV6(mutated); FailureCode(err) != "CSE3001" {
			t.Fatalf("mutation %d failure = %v, want CSE3001", index, err)
		}
	}
}

func TestCSE3001TraceAuthorityTranscriptV1RequiresValidProviderSignature(t *testing.T) {
	transcript := traceAuthorityTranscriptFixture(t)
	digests, err := ValidateTraceAuthorityTranscriptV1(transcript)
	if err != nil {
		t.Fatal(err)
	}
	if digests.AttestedExchangeSHA256 == ([32]byte{}) ||
		digests.FinalizeSHA256 == ([32]byte{}) ||
		digests.AttestationSHA256 == ([32]byte{}) {
		t.Fatal("signed transcript returned a zero authority digest")
	}

	mutations := map[string]func(*TraceAuthorityTranscriptV1){
		"signature": func(value *TraceAuthorityTranscriptV1) {
			value.Attestation[511] ^= 1
		},
		"public-key": func(value *TraceAuthorityTranscriptV1) {
			value.PublicKey[0] ^= 1
		},
		"finalize-right": func(value *TraceAuthorityTranscriptV1) {
			value.FinalizeObservation.RightsCount = 1
		},
		"attestation-credential": func(value *TraceAuthorityTranscriptV1) {
			value.AttestationObservation.Credentials[0].PID++
		},
		"packet-order": func(value *TraceAuthorityTranscriptV1) {
			value.FinalizeSentNS = value.Exchange.Worker.ResponseReceivedNS
		},
	}
	for name, mutate := range mutations {
		t.Run(name, func(t *testing.T) {
			value := cloneTraceAuthorityTranscriptV1(transcript)
			mutate(&value)
			if _, err := ValidateTraceAuthorityTranscriptV1(value); FailureCode(err) != "CSE3001" {
				t.Fatalf("failure = %v, want CSE3001", err)
			}
		})
	}
}

func TestCSE3009LaunchReceiptV4ReplaysSignedTraceAuthorityOffline(t *testing.T) {
	contract := traceAuthorityContractFixture(t)
	transcript := traceAuthorityTranscriptFixtureForContract(t, contract.SHA256)
	tracePair := append(
		append([]byte(nil), transcript.Exchange.Candidate.Response[:]...),
		transcript.Exchange.Worker.Response[:]...,
	)
	fields, err := TraceAuthorityLaunchFieldsV4(transcript)
	if err != nil {
		t.Fatal(err)
	}
	fields["schema"] = "tetra.v1.control-seal-evidence-launch-receipt.v4"
	raw := canonicalJSONV6(t, fields)
	if _, err := ValidateLaunchReceiptTraceAuthorityV4(contract, raw, tracePair); err != nil {
		t.Fatal(err)
	}

	mutations := map[string]func(map[string]any){
		"old-schema": func(value map[string]any) {
			value["schema"] = "tetra.v1.control-seal-evidence-launch-receipt.v3"
		},
		"request": func(value map[string]any) {
			encoded := value["trace_request_candidate_hex"].(string)
			value["trace_request_candidate_hex"] = "0" + encoded[1:]
		},
		"signature-duplicate": func(value map[string]any) {
			value["trace_authority_signature_ed25519_hex"] = strings.Repeat("0", 128)
		},
		"provider-time": func(value map[string]any) {
			value["provider_worker_response_sent_monotonic_ns_u64"] = "38"
		},
		"missing-key": func(value map[string]any) {
			delete(value, "trace_authority_public_key_ed25519_hex")
		},
	}
	for name, mutate := range mutations {
		t.Run(name, func(t *testing.T) {
			current, err := TraceAuthorityLaunchFieldsV4(transcript)
			if err != nil {
				t.Fatal(err)
			}
			current["schema"] = "tetra.v1.control-seal-evidence-launch-receipt.v4"
			mutate(current)
			mutated := canonicalJSONV6(t, current)
			if _, err := ValidateLaunchReceiptTraceAuthorityV4(
				contract, mutated, tracePair,
			); FailureCode(err) != "CSE3009" {
				t.Fatalf("failure = %v, want CSE3009", err)
			}
		})
	}
	mutatedPair := append([]byte(nil), tracePair...)
	mutatedPair[700] ^= 1
	if _, err := ValidateLaunchReceiptTraceAuthorityV4(
		contract, raw, mutatedPair,
	); FailureCode(err) != "CSE3009" {
		t.Fatalf("trace-pair failure = %v, want CSE3009", err)
	}
}

func TestCSE3009LaunchReceiptV4ReplaysC8IdentityAndSignedTraceAuthority(t *testing.T) {
	contract := traceAuthorityContractV8Fixture(t)
	transcript := traceAuthorityTranscriptFixtureForContractAndAttempt(
		t,
		contract.SHA256,
		contract.ExecutionIdentityV1().AttemptBindingSHA256,
	)
	tracePair := append(
		append([]byte(nil), transcript.Exchange.Candidate.Response[:]...),
		transcript.Exchange.Worker.Response[:]...,
	)
	fields, err := TraceAuthorityLaunchFieldsV4(transcript)
	if err != nil {
		t.Fatal(err)
	}
	identity := contract.ExecutionIdentityV1()
	fields["schema"] = "tetra.v1.control-seal-evidence-launch-receipt.v4"
	fields["attempt_binding_sha256"] = hex.EncodeToString(identity.AttemptBindingSHA256[:])
	fields["execution_generation_id"] = hex.EncodeToString(identity.ExecutionGenerationID[:])
	fields["head_commit"] = hex.EncodeToString(identity.HeadCommitSHA256[:])
	fields["source_tree_sha256"] = hex.EncodeToString(identity.SourceTreeSHA256[:])
	fields["dirty"] = false
	raw := canonicalJSONV6(t, fields)
	if _, err := ValidateLaunchReceiptTraceAuthorityV8(
		contract,
		raw,
		tracePair,
	); err != nil {
		t.Fatal(err)
	}

	fields["source_tree_sha256"] = hexDigestV6([]byte("changed-source"))
	if _, err := ValidateLaunchReceiptTraceAuthorityV8(
		contract,
		canonicalJSONV6(t, fields),
		tracePair,
	); FailureCode(err) != "CSE3009" {
		t.Fatalf("C8 L4 identity substitution failure = %v, want CSE3009", err)
	}

	wrongAttemptTranscript := traceAuthorityTranscriptFixtureForContractAndAttempt(
		t,
		contract.SHA256,
		testDigest("different-C8-signed-trace-attempt"),
	)
	wrongAttemptPair := append(
		append([]byte(nil), wrongAttemptTranscript.Exchange.Candidate.Response[:]...),
		wrongAttemptTranscript.Exchange.Worker.Response[:]...,
	)
	wrongAttemptFields, err := TraceAuthorityLaunchFieldsV4(wrongAttemptTranscript)
	if err != nil {
		t.Fatal(err)
	}
	wrongAttemptFields["schema"] = "tetra.v1.control-seal-evidence-launch-receipt.v4"
	wrongAttemptFields["attempt_binding_sha256"] = hex.EncodeToString(
		identity.AttemptBindingSHA256[:],
	)
	wrongAttemptFields["execution_generation_id"] = hex.EncodeToString(
		identity.ExecutionGenerationID[:],
	)
	wrongAttemptFields["head_commit"] = hex.EncodeToString(identity.HeadCommitSHA256[:])
	wrongAttemptFields["source_tree_sha256"] = hex.EncodeToString(identity.SourceTreeSHA256[:])
	wrongAttemptFields["dirty"] = false
	if _, err := ValidateLaunchReceiptTraceAuthorityV8(
		contract,
		canonicalJSONV6(t, wrongAttemptFields),
		wrongAttemptPair,
	); FailureCode(err) != "CSE3009" {
		t.Fatalf("C8 L4 signed-attempt substitution failure = %v, want CSE3009", err)
	}
}

func traceAuthorityTranscriptFixture(t *testing.T) TraceAuthorityTranscriptV1 {
	return traceAuthorityTranscriptFixtureForContract(t, testDigest("capture-contract-v6"))
}

func traceAuthorityTranscriptFixtureForContract(
	t *testing.T,
	contractSHA256 [32]byte,
) TraceAuthorityTranscriptV1 {
	return traceAuthorityTranscriptFixtureForContractAndAttempt(
		t,
		contractSHA256,
		testDigest("trace-attempt-v6"),
	)
}

func traceAuthorityTranscriptFixtureForContractAndAttempt(
	t *testing.T,
	contractSHA256 [32]byte,
	attempt [32]byte,
) TraceAuthorityTranscriptV1 {
	t.Helper()
	publicKey, privateKey := traceAuthorityKeyFixture(t)
	keyID := TraceAuthorityKeyIDV1(publicKey)
	peer := PeerIdentity{PID: 501, UID: 1000, GID: 1000}
	controller := PeerIdentity{PID: 601, UID: 1000, GID: 1000}
	cookie := uint64(0x1234_5678_90ab_cdef)
	identity := TraceAuthorityEndpointIdentityV2(keyID, peer, cookie)
	candidatePIDFD := testDigest("candidate-pidfd-v6")
	workerPIDFD := testDigest("worker-pidfd-v6")
	candidateRequest, err := BuildTraceRequestV1(TraceRoleCandidate, 0,
		attempt, testDigest("candidate-hello-v6"), candidatePIDFD)
	if err != nil {
		t.Fatal(err)
	}
	workerRequest, err := BuildTraceRequestV1(TraceRoleWorker, 1,
		attempt, testDigest("worker-hello-v6"), workerPIDFD)
	if err != nil {
		t.Fatal(err)
	}
	candidateResponse := traceResponseFixture(TraceRoleCandidate, attempt, candidatePIDFD)
	workerResponse := traceResponseFixture(TraceRoleWorker, attempt, workerPIDFD)
	exchange := TraceExchangeV1{
		ContractSHA256:          contractSHA256,
		AuthorityIdentitySHA256: identity,
		Peer:                    peer,
		SocketCookie:            cookie,
		Candidate: TraceRoleExchangeV1{
			Request: candidateRequest, Response: candidateResponse,
			RequestObservation:  tracePacketObservation(128, 1, controller),
			ResponseObservation: tracePacketObservation(512, 0, peer),
			RequestSentNS:       10, ResponseReceivedNS: 20,
		},
		Worker: TraceRoleExchangeV1{
			Request: workerRequest, Response: workerResponse,
			RequestObservation:  tracePacketObservation(128, 1, controller),
			ResponseObservation: tracePacketObservation(512, 0, peer),
			RequestSentNS:       30, ResponseReceivedNS: 40,
		},
	}
	finalize, _, err := BuildTraceFinalizeV1(exchange)
	if err != nil {
		t.Fatal(err)
	}
	provider := TraceAuthorityProviderObservationV1{
		CandidateRequestCredential:           controller,
		CandidateRequestCredentialsCmsgCount: 1,
		WorkerRequestCredential:              controller,
		WorkerRequestCredentialsCmsgCount:    1,
		CandidateRequestReceivedNS:           11,
		CandidateResponseSentNS:              19,
		WorkerRequestReceivedNS:              31,
		WorkerResponseSentNS:                 39,
	}
	attestation, _, err := BuildTraceAuthorityAttestationV1(
		exchange, finalize, keyID, provider, privateKey,
	)
	if err != nil {
		t.Fatal(err)
	}
	return TraceAuthorityTranscriptV1{
		Exchange: exchange, PublicKey: publicKey, KeyID: keyID,
		Finalize:               finalize,
		FinalizeObservation:    tracePacketObservation(256, 0, controller),
		FinalizeSentNS:         50,
		Attestation:            attestation,
		AttestationObservation: tracePacketObservation(512, 0, peer),
		AttestationReceivedNS:  60,
	}
}

func traceAuthorityContractFixture(t *testing.T) CaptureContractV6 {
	t.Helper()
	publicKey, _ := traceAuthorityKeyFixture(t)
	raw := captureContractV6AuthorityFixture(t, publicKey)
	var value map[string]any
	if err := json.Unmarshal(raw, &value); err != nil {
		t.Fatal(err)
	}
	peer := PeerIdentity{PID: 501, UID: 1000, GID: 1000}
	identity := TraceAuthorityEndpointIdentityV2(
		TraceAuthorityKeyIDV1(publicKey), peer, 0x1234_5678_90ab_cdef,
	)
	value["trace_authority_identity_sha256"] = hex.EncodeToString(identity[:])
	contract, err := ParseCaptureContractV6(canonicalJSONV6(t, value))
	if err != nil {
		t.Fatal(err)
	}
	return contract
}

func traceAuthorityContractV8Fixture(t *testing.T) CaptureContractV8 {
	t.Helper()
	publicKey, _ := traceAuthorityKeyFixture(t)
	raw := captureContractV8RuntimeFixture(
		t,
		runtimeInputBytesV6Fixture(),
		[]byte("capture-producer-executable"),
	)
	var value map[string]any
	if err := json.Unmarshal(raw, &value); err != nil {
		t.Fatal(err)
	}
	value["trace_authority_public_key_ed25519_hex"] = hex.EncodeToString(publicKey[:])
	keyID := TraceAuthorityKeyIDV1(publicKey)
	value["trace_authority_key_id_sha256"] = hex.EncodeToString(keyID[:])
	peer := PeerIdentity{PID: 501, UID: 1000, GID: 1000}
	identity := TraceAuthorityEndpointIdentityV2(
		keyID,
		peer,
		0x1234_5678_90ab_cdef,
	)
	value["trace_authority_identity_sha256"] = hex.EncodeToString(identity[:])
	contract, err := ParseCaptureContractV8(canonicalJSONV6(t, value))
	if err != nil {
		t.Fatal(err)
	}
	return contract
}

func traceAuthorityKeyFixture(t *testing.T) ([32]byte, ed25519.PrivateKey) {
	t.Helper()
	seed := sha256.Sum256([]byte("tetra trace authority deterministic test key"))
	privateKey := ed25519.NewKeyFromSeed(seed[:])
	var publicKey [32]byte
	copy(publicKey[:], privateKey[32:])
	return publicKey, privateKey
}

func traceResponseFixture(role uint32, attempt, pidfdIdentity [32]byte) [512]byte {
	raw := testTraceReceipt(role, attempt)
	copy(raw[160:192], pidfdIdentity[:])
	for index := 352; index < 384; index++ {
		raw[index] = 0
	}
	hasher := sha256.New()
	_, _ = hasher.Write([]byte("tetra.trace-isolation.receipt.v1\x00"))
	_, _ = hasher.Write(raw)
	copy(raw[352:384], hasher.Sum(nil))
	var result [512]byte
	copy(result[:], raw)
	return result
}

func tracePacketObservation(
	payload uint64,
	rights uint32,
	credential PeerIdentity,
) PacketObservation {
	return PacketObservation{
		PayloadBytes: payload, RightsCount: rights,
		Credentials: []PeerIdentity{credential}, ReceiveFlags: MessageCmsgCloexec,
	}
}

func cloneTraceAuthorityTranscriptV1(value TraceAuthorityTranscriptV1) TraceAuthorityTranscriptV1 {
	value.Exchange.Candidate.RequestObservation.Credentials = append(
		[]PeerIdentity(nil), value.Exchange.Candidate.RequestObservation.Credentials...,
	)
	value.Exchange.Candidate.ResponseObservation.Credentials = append(
		[]PeerIdentity(nil), value.Exchange.Candidate.ResponseObservation.Credentials...,
	)
	value.Exchange.Worker.RequestObservation.Credentials = append(
		[]PeerIdentity(nil), value.Exchange.Worker.RequestObservation.Credentials...,
	)
	value.Exchange.Worker.ResponseObservation.Credentials = append(
		[]PeerIdentity(nil), value.Exchange.Worker.ResponseObservation.Credentials...,
	)
	value.FinalizeObservation.Credentials = append(
		[]PeerIdentity(nil), value.FinalizeObservation.Credentials...,
	)
	value.AttestationObservation.Credentials = append(
		[]PeerIdentity(nil), value.AttestationObservation.Credentials...,
	)
	return value
}

func captureContractV6AuthorityFixture(t *testing.T, publicKey [32]byte) []byte {
	t.Helper()
	schemaRaw, err := releasefixture.Read(
		"control-seal-capture-contract.v6.schema.json",
	)
	if err != nil {
		t.Fatal(err)
	}
	var schema struct {
		Required   []string                  `json:"required"`
		Properties map[string]map[string]any `json:"properties"`
	}
	if err := json.Unmarshal(schemaRaw, &schema); err != nil {
		t.Fatal(err)
	}
	digests := runtimeInputDigestStringsV6(runtimeInputBytesV6Fixture())
	value := make(map[string]any, len(schema.Required))
	for _, name := range schema.Required {
		property := schema.Properties[name]
		if constant, ok := property["const"]; ok {
			value[name] = constant
			continue
		}
		switch name {
		case "delegated_proc_fd_table":
			value[name] = delegatedProcFDTableV6Fixture()
		case "trace_authority_public_key_ed25519_hex":
			value[name] = hex.EncodeToString(publicKey[:])
		case "trace_authority_key_id_sha256":
			keyID := TraceAuthorityKeyIDV1(publicKey)
			value[name] = hex.EncodeToString(keyID[:])
		default:
			if digest, ok := digests[name]; ok {
				value[name] = digest
			} else {
				value[name] = hexDigestV6([]byte("fixture:" + name))
			}
		}
	}
	return canonicalJSONV6(t, value)
}

func TestCSE3001TraceFinalizeV1HasExactFrozenBytes(t *testing.T) {
	transcript := traceAuthorityTranscriptFixture(t)
	raw := transcript.Finalize
	if string(raw[0:8]) != "T4CSTFN1" ||
		binary.LittleEndian.Uint32(raw[8:12]) != 1 ||
		binary.LittleEndian.Uint32(raw[12:16]) != 256 {
		t.Fatalf("finalize fixed bytes drifted: %x", raw[:16])
	}
	if raw[240] != 0 || raw[255] != 0 {
		t.Fatal("finalize reserved tail is not zero")
	}
}
