//go:build linux && amd64

package controlseal

import (
	"crypto/ed25519"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"syscall"
	"testing"
	"time"
)

func TestCSE3001PreTraceLaunchContextReceiveAuthenticatesKernelCredential(t *testing.T) {
	pair, err := syscall.Socketpair(
		syscall.AF_UNIX,
		syscall.SOCK_SEQPACKET|syscall.SOCK_CLOEXEC,
		0,
	)
	if err != nil {
		t.Fatal(err)
	}
	defer syscall.Close(pair[0])
	defer syscall.Close(pair[1])
	for _, fd := range pair {
		if err := syscall.SetsockoptInt(
			fd, syscall.SOL_SOCKET, syscall.SO_PASSCRED, 1,
		); err != nil {
			t.Fatal(err)
		}
	}
	context := preTraceLaunchContextFixtureV1(TraceRoleCandidate)
	wire, err := context.MarshalBinary()
	if err != nil {
		t.Fatal(err)
	}
	if written, err := syscall.SendmsgN(pair[0], wire, nil, nil, 0); err != nil ||
		written != len(wire) {
		t.Fatalf("send launch context: %d, %v", written, err)
	}
	now, err := monotonicNowV1()
	if err != nil {
		t.Fatal(err)
	}
	got, observation, receivedNS, err := ReceiveProtectedTraceLaunchContextV1(
		pair[1], TraceRoleCandidate,
		now+uint64((time.Second).Nanoseconds()),
	)
	if err != nil {
		t.Fatal(err)
	}
	wantCredential := PeerIdentity{
		PID: uint32(os.Getpid()),
		UID: uint32(os.Geteuid()),
		GID: uint32(os.Getegid()),
	}
	if got != context || receivedNS <= now ||
		observation.PayloadBytes != ControlSealPreTraceLaunchContextBytesV1 ||
		observation.RightsCount != 0 ||
		len(observation.Credentials) != 1 ||
		observation.Credentials[0] != wantCredential ||
		observation.ReceiveFlags != MessageCmsgCloexec {
		t.Fatalf("launch-context observation drifted: %#v at %d", observation, receivedNS)
	}
}

func TestCSE3001ProtectedTraceBootstrapV9SendsContextsBeforeDerivedHellos(t *testing.T) {
	attempt := testDigest("protected-trace-bootstrap-v9-attempt")
	candidateIdentity := testDigest("protected-trace-v9-candidate-identity")
	workerIdentity := testDigest("protected-trace-v9-worker-identity")
	candidateResponse := traceResponseFixture(
		TraceRoleCandidate, attempt, candidateIdentity,
	)
	workerResponse := traceResponseFixture(
		TraceRoleWorker, attempt, workerIdentity,
	)
	candidateELF := buildProtectedTraceEndpointFixtureV9(
		t, TraceRoleCandidate, candidateResponse, "T4C9CAND",
	)
	workerELF := buildProtectedTraceEndpointFixtureV9(
		t, TraceRoleWorker, workerResponse, "T4C9WORK",
	)
	currentExecutable := []byte("capture-producer-controller-v9-executable")
	inputs := runtimeInputBytesV6Fixture()
	inputs.CandidateELF = candidateELF.raw
	inputs.WorkerELF = workerELF.raw
	inputs.ControllerELF = currentExecutable

	publicKey, privateKey := traceAuthorityKeyFixture(t)
	contract := protectedTraceContractFixtureV9(
		t, inputs, currentExecutable, publicKey, attempt,
	)
	closure := RuntimeInputClosureV9{
		Contract: contract,
		Inputs:   runtimeInputBytesV8FromV6(inputs, currentExecutable),
	}
	now, err := monotonicNowV1()
	if err != nil {
		t.Fatal(err)
	}
	input := ProtectedTraceBootstrapInputV9{
		Closure:             closure,
		AuthorityFD:         902,
		CandidateELFFD:      int(candidateELF.file.Fd()),
		WorkerELFFD:         int(workerELF.file.Fd()),
		DeadlineMonotonicNS: now + uint64((5 * time.Second).Nanoseconds()),
	}
	dependencies := protectedTraceBootstrapDependenciesV9{
		processIdentity: func(endpoint ProtectedEndpointV1, role uint32) ([32]byte, error) {
			switch role {
			case TraceRoleCandidate:
				return candidateIdentity, nil
			case TraceRoleWorker:
				return workerIdentity, nil
			default:
				return [32]byte{}, fmt.Errorf("unexpected role %d", role)
			}
		},
		exchange: func(exchangeInput TraceAuthorityExchangeInputV9) (
			TraceAuthorityTranscriptV1, error,
		) {
			candidateHello := traceHelloFixtureV1(TraceRoleCandidate, attempt)
			workerHello := traceHelloFixtureV1(TraceRoleWorker, attempt)
			if exchangeInput.Contract.SHA256 != contract.SHA256 ||
				exchangeInput.AttemptBindingSHA256 != attempt ||
				exchangeInput.CandidatePIDFDIdentitySHA256 != candidateIdentity ||
				exchangeInput.WorkerPIDFDIdentitySHA256 != workerIdentity ||
				exchangeInput.CandidateTraceHelloSHA256 != sha256.Sum256(candidateHello[:]) ||
				exchangeInput.WorkerTraceHelloSHA256 != sha256.Sum256(workerHello[:]) {
				return TraceAuthorityTranscriptV1{}, fmt.Errorf("trace exchange input drifted")
			}
			return protectedTraceTranscriptFixtureV9(
				t, exchangeInput, publicKey, privateKey,
			), nil
		},
	}
	result, err := bootstrapProtectedTraceEndpointsV9(input, dependencies)
	if err != nil {
		t.Fatal(err)
	}
	defer closeProtectedTraceBootstrapResultV9(&result)

	candidateContext, err := ParseControlSealPreTraceLaunchContextV1(
		result.CandidateLaunchContext[:], TraceRoleCandidate,
	)
	if err != nil {
		t.Fatal(err)
	}
	workerContext, err := ParseControlSealPreTraceLaunchContextV1(
		result.WorkerLaunchContext[:], TraceRoleWorker,
	)
	if err != nil {
		t.Fatal(err)
	}
	identity := contract.ExecutionIdentityV1()
	controllerIdentity, _ := contract.Digest("controller_identity_sha256")
	receiptSinkPolicy, _ := contract.Digest("receipt_sink_policy_sha256")
	captureReadyCallsite, _ := contract.Digest("capture_ready_callsite_sha256")
	wantCandidate := ControlSealPreTraceLaunchContextV1{
		ImageRole:                  TraceRoleCandidate,
		Sequence:                   0,
		AttemptBindingSHA256:       attempt,
		ExecutionGenerationID:      identity.ExecutionGenerationID,
		RoleELFSHA256:              sha256.Sum256(candidateELF.raw),
		ControllerIdentitySHA256:   controllerIdentity,
		CaptureContractSHA256:      contract.SHA256,
		ReceiptSinkPolicySHA256:    receiptSinkPolicy,
		CaptureReadyCallsiteSHA256: captureReadyCallsite,
	}
	wantWorker := wantCandidate
	wantWorker.ImageRole = TraceRoleWorker
	wantWorker.Sequence = 1
	wantWorker.RoleELFSHA256 = sha256.Sum256(workerELF.raw)
	if candidateContext != wantCandidate || workerContext != wantWorker {
		t.Fatal("V9 launch contexts differ from exact C9 authority")
	}
	if result.CandidateHello != traceHelloFixtureV1(TraceRoleCandidate, attempt) ||
		result.WorkerHello != traceHelloFixtureV1(TraceRoleWorker, attempt) {
		t.Fatal("child Hello was not derived from its launch context")
	}
	if !(result.CandidateLaunchContextSentNS < result.WorkerLaunchContextSentNS &&
		result.WorkerLaunchContextSentNS < result.CandidateHelloReceivedNS &&
		result.CandidateHelloReceivedNS < result.WorkerHelloReceivedNS &&
		result.WorkerHelloReceivedNS <= result.Transcript.Exchange.Candidate.RequestSentNS) {
		t.Fatalf("V9 launch-context order drifted: %#v", result)
	}
	for role, row := range map[string]struct {
		endpoint    ProtectedEndpointV1
		observation PacketObservation
	}{
		"candidate": {result.Candidate, result.CandidateHelloObservation},
		"worker":    {result.Worker, result.WorkerHelloObservation},
	} {
		if row.observation.PayloadBytes != ProtectedTraceHelloBytesV1 ||
			row.observation.RightsCount != 0 ||
			len(row.observation.Credentials) != 1 ||
			row.observation.Credentials[0].PID != uint32(row.endpoint.Process.Pid) ||
			row.observation.Credentials[0].UID != uint32(os.Geteuid()) ||
			row.observation.Credentials[0].GID != uint32(os.Getegid()) ||
			row.observation.ReceiveFlags != MessageCmsgCloexec {
			t.Fatalf("%s Hello observation drifted: %#v", role, row.observation)
		}
	}
	assertProtectedTraceEndpointMarkerV1(t, &result.Candidate, "T4C9CAND")
	assertProtectedTraceEndpointMarkerV1(t, &result.Worker, "T4C9WORK")
}

func buildProtectedTraceEndpointFixtureV9(
	t *testing.T,
	role uint32,
	receipt [TraceResponseBytesV1]byte,
	marker string,
) protectedTraceEndpointFixtureV1 {
	t.Helper()
	if len(marker) != 8 {
		t.Fatal("endpoint marker must have eight bytes")
	}
	var contextPrefix [32]byte
	copy(contextPrefix[0:8], "T4CSLCX1")
	binary.LittleEndian.PutUint32(contextPrefix[8:12], 1)
	binary.LittleEndian.PutUint32(contextPrefix[12:16], ControlSealPreTraceLaunchContextBytesV1)
	binary.LittleEndian.PutUint32(contextPrefix[16:20], role)
	binary.LittleEndian.PutUint32(contextPrefix[20:24], 0x0f)
	if role == TraceRoleWorker {
		binary.LittleEndian.PutUint64(contextPrefix[24:32], 1)
	}
	var helloPrefix [32]byte
	copy(helloPrefix[0:16], "TETRATRACEHELLO1")
	binary.LittleEndian.PutUint32(helloPrefix[16:20], ProtectedTraceHelloBytesV1)
	binary.LittleEndian.PutUint32(helloPrefix[20:24], 1)
	binary.LittleEndian.PutUint32(helloPrefix[24:28], role)
	binary.LittleEndian.PutUint32(helloPrefix[28:32], 7)
	assembly := fmt.Sprintf(`
.global _start
.section .text
_start:
  xor %%rax, %%rax
  mov $3, %%rdi
  lea context(%%rip), %%rsi
  mov $256, %%rdx
  syscall
  cmp $256, %%rax
  jne fail

  cld
  lea context(%%rip), %%rsi
  lea context_prefix(%%rip), %%rdi
  mov $32, %%rcx
  repe cmpsb
  jne fail

  lea context+32(%%rip), %%rsi
  lea hello+32(%%rip), %%rdi
  mov $4, %%rcx
  rep movsq

  mov $1, %%rax
  mov $3, %%rdi
  lea hello(%%rip), %%rsi
  mov $64, %%rdx
  syscall
  cmp $64, %%rax
  jne fail

  xor %%rax, %%rax
  mov $3, %%rdi
  lea received(%%rip), %%rsi
  mov $512, %%rdx
  syscall
  cmp $512, %%rax
  jne fail

  cld
  lea received(%%rip), %%rsi
  lea expected(%%rip), %%rdi
  mov $512, %%rcx
  repe cmpsb
  jne fail

  mov $1, %%rax
  mov $3, %%rdi
  lea marker(%%rip), %%rsi
  mov $8, %%rdx
  syscall
  cmp $8, %%rax
  jne fail
  xor %%rdi, %%rdi
  jmp exit
fail:
  mov $111, %%rdi
exit:
  mov $60, %%rax
  syscall
.section .rodata
context_prefix:
  .byte %s
expected:
  .byte %s
marker:
  .ascii %q
.section .data
hello:
  .byte %s
  .zero 32
.section .bss
  .balign 8
context:
  .zero 256
received:
  .zero 512
`, assemblyBytesV1(contextPrefix[:]), assemblyBytesV1(receipt[:]), marker,
		assemblyBytesV1(helloPrefix[:]))
	directory := t.TempDir()
	assemblyPath := filepath.Join(directory, "endpoint.S")
	executablePath := filepath.Join(directory, "endpoint.elf")
	if err := os.WriteFile(assemblyPath, []byte(assembly), 0o600); err != nil {
		t.Fatal(err)
	}
	command := exec.Command(
		"cc", "-nostdlib", "-static", "-no-pie", "-Wl,--build-id=none",
		"-Wl,-z,noexecstack", "-o", executablePath, assemblyPath,
	)
	if output, err := command.CombinedOutput(); err != nil {
		t.Fatalf("build V9 protected trace endpoint: %v\n%s", err, output)
	}
	raw, err := os.ReadFile(executablePath)
	if err != nil {
		t.Fatal(err)
	}
	file, err := os.Open(executablePath)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = file.Close() })
	return protectedTraceEndpointFixtureV1{file: file, raw: raw}
}

func protectedTraceContractFixtureV9(
	t *testing.T,
	inputs RuntimeInputBytesV6,
	currentExecutable []byte,
	publicKey [ed25519.PublicKeySize]byte,
	attempt [32]byte,
) CaptureContractV9 {
	t.Helper()
	raw := captureContractV9RuntimeFixture(t, inputs, currentExecutable)
	var value map[string]any
	if err := json.Unmarshal(raw, &value); err != nil {
		t.Fatal(err)
	}
	keyID := TraceAuthorityKeyIDV1(publicKey)
	peer := PeerIdentity{PID: 701, UID: 1000, GID: 1000}
	identity := TraceAuthorityEndpointIdentityV2(keyID, peer, 0x1020_3040_5060_7080)
	value["attempt_binding_sha256"] = hex.EncodeToString(attempt[:])
	value["trace_authority_public_key_ed25519_hex"] = hex.EncodeToString(publicKey[:])
	value["trace_authority_key_id_sha256"] = hex.EncodeToString(keyID[:])
	value["trace_authority_identity_sha256"] = hex.EncodeToString(identity[:])
	contract, err := ParseCaptureContractV9(canonicalJSONV6(t, value))
	if err != nil {
		t.Fatal(err)
	}
	return contract
}

func protectedTraceTranscriptFixtureV9(
	t *testing.T,
	input TraceAuthorityExchangeInputV9,
	publicKey [ed25519.PublicKeySize]byte,
	privateKey ed25519.PrivateKey,
) TraceAuthorityTranscriptV1 {
	t.Helper()
	controller := PeerIdentity{
		PID: uint32(os.Getpid()), UID: uint32(os.Getuid()), GID: uint32(os.Getgid()),
	}
	peer := PeerIdentity{PID: 701, UID: 1000, GID: 1000}
	cookie := uint64(0x1020_3040_5060_7080)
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
		ContractSHA256:          input.Contract.SHA256,
		AuthorityIdentitySHA256: identity,
		Peer:                    peer,
		SocketCookie:            cookie,
		Candidate: TraceRoleExchangeV1{
			Request: candidateRequest,
			Response: traceResponseFixture(
				TraceRoleCandidate, input.AttemptBindingSHA256,
				input.CandidatePIDFDIdentitySHA256,
			),
			RequestObservation:  tracePacketObservation(TraceRequestBytesV1, 1, controller),
			ResponseObservation: tracePacketObservation(TraceResponseBytesV1, 0, peer),
			RequestSentNS:       base + 10,
			ResponseReceivedNS:  base + 20,
		},
		Worker: TraceRoleExchangeV1{
			Request: workerRequest,
			Response: traceResponseFixture(
				TraceRoleWorker, input.AttemptBindingSHA256,
				input.WorkerPIDFDIdentitySHA256,
			),
			RequestObservation:  tracePacketObservation(TraceRequestBytesV1, 1, controller),
			ResponseObservation: tracePacketObservation(TraceResponseBytesV1, 0, peer),
			RequestSentNS:       base + 30,
			ResponseReceivedNS:  base + 40,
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
		CandidateRequestReceivedNS:           base + 11,
		CandidateResponseSentNS:              base + 19,
		WorkerRequestReceivedNS:              base + 31,
		WorkerResponseSentNS:                 base + 39,
	}
	attestation, _, err := BuildTraceAuthorityAttestationV1(
		exchange, finalize, TraceAuthorityKeyIDV1(publicKey), provider, privateKey,
	)
	if err != nil {
		t.Fatal(err)
	}
	return TraceAuthorityTranscriptV1{
		Exchange:               exchange,
		PublicKey:              publicKey,
		KeyID:                  TraceAuthorityKeyIDV1(publicKey),
		Finalize:               finalize,
		FinalizeObservation:    tracePacketObservation(TraceFinalizeBytesV1, 0, controller),
		FinalizeSentNS:         base + 50,
		Attestation:            attestation,
		AttestationObservation: tracePacketObservation(TraceAttestationBytesV1, 0, peer),
		AttestationReceivedNS:  base + 60,
	}
}
