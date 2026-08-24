//go:build linux && amd64

package controlseal

import (
	"bytes"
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

func TestCSE3001ProtectedTraceHelloV1IsExactAndAttemptBound(t *testing.T) {
	attempt := testDigest("protected-trace-attempt")
	hello := traceHelloFixtureV1(TraceRoleCandidate, attempt)
	parsed, err := parseProtectedTraceHelloV1(hello[:], TraceRoleCandidate, attempt)
	if err != nil || parsed != hello {
		t.Fatalf("parse trace hello: %v", err)
	}

	mutations := []struct {
		name string
		edit func(*[ProtectedTraceHelloBytesV1]byte)
	}{
		{"magic", func(raw *[ProtectedTraceHelloBytesV1]byte) { raw[0] ^= 0xff }},
		{"bytes", func(raw *[ProtectedTraceHelloBytesV1]byte) { raw[16] ^= 1 }},
		{"abi", func(raw *[ProtectedTraceHelloBytesV1]byte) { raw[20] ^= 1 }},
		{"role", func(raw *[ProtectedTraceHelloBytesV1]byte) { raw[24] ^= 1 }},
		{"flags", func(raw *[ProtectedTraceHelloBytesV1]byte) { raw[28] ^= 1 }},
		{"attempt", func(raw *[ProtectedTraceHelloBytesV1]byte) { raw[32] ^= 1 }},
	}
	for _, mutation := range mutations {
		mutated := hello
		mutation.edit(&mutated)
		if _, err := parseProtectedTraceHelloV1(
			mutated[:], TraceRoleCandidate, attempt,
		); FailureCode(err) != "CSE3001" {
			t.Fatalf("%s mutation failure = %v, want CSE3001", mutation.name, err)
		}
	}
	if _, err := parseProtectedTraceHelloV1(
		hello[:], TraceRoleWorker, attempt,
	); FailureCode(err) != "CSE3001" {
		t.Fatalf("role substitution failure = %v, want CSE3001", err)
	}
}

func TestCSE3001ProtectedTraceProcessIdentityV1UsesFrozenPreimage(t *testing.T) {
	bootID, err := decodeTraceBootIDV1("00112233-4455-6677-8899-aabbccddeeff\n")
	if err != nil {
		t.Fatal(err)
	}
	sample := protectedTraceProcessSampleV1{
		PIDNamespaceMajor:   0x01020304,
		PIDNamespaceMinor:   0x05060708,
		PIDNamespaceInode:   0x1112131415161718,
		TGID:                0x21222324,
		StarttimeTicks:      0x3132333435363738,
		TraceExecGeneration: 0x4142434445464748,
	}
	got, err := protectedTraceProcessIdentityV1(bootID, sample)
	if err != nil {
		t.Fatal(err)
	}
	var scalars [40]byte
	binary.LittleEndian.PutUint32(scalars[0:4], sample.PIDNamespaceMajor)
	binary.LittleEndian.PutUint32(scalars[4:8], sample.PIDNamespaceMinor)
	binary.LittleEndian.PutUint64(scalars[8:16], sample.PIDNamespaceInode)
	binary.LittleEndian.PutUint32(scalars[16:20], sample.TGID)
	binary.LittleEndian.PutUint64(scalars[24:32], sample.StarttimeTicks)
	binary.LittleEndian.PutUint64(scalars[32:40], sample.TraceExecGeneration)
	hasher := sha256.New()
	_, _ = hasher.Write([]byte("tetra.trace-isolation.process-identity.v1\x00"))
	_, _ = hasher.Write(bootID[:])
	_, _ = hasher.Write(scalars[:])
	var want [32]byte
	copy(want[:], hasher.Sum(nil))
	if got != want {
		t.Fatalf("process identity = %x, want %x", got, want)
	}

	invalid := sample
	invalid.TraceExecGeneration = 0
	if _, err := protectedTraceProcessIdentityV1(
		bootID, invalid,
	); FailureCode(err) != "CSE3001" {
		t.Fatalf("zero generation failure = %v, want CSE3001", err)
	}
	if _, err := decodeTraceBootIDV1(
		"00112233-4455-6677-8899-aabbccddeezz\n",
	); FailureCode(err) != "CSE3001" {
		t.Fatalf("malformed boot id failure = %v, want CSE3001", err)
	}
}

func TestCSE3001ProtectedTraceBootstrapForwardsOnlyMatchingReceipts(t *testing.T) {
	attempt := testDigest("protected-trace-bootstrap-attempt")
	candidateIdentity := testDigest("protected-trace-candidate-identity")
	workerIdentity := testDigest("protected-trace-worker-identity")
	candidateResponse := traceResponseFixture(
		TraceRoleCandidate, attempt, candidateIdentity,
	)
	workerResponse := traceResponseFixture(
		TraceRoleWorker, attempt, workerIdentity,
	)
	candidateELF := buildProtectedTraceEndpointFixtureV1(
		t, TraceRoleCandidate, attempt, candidateResponse, "T4CANDOK",
	)
	workerELF := buildProtectedTraceEndpointFixtureV1(
		t, TraceRoleWorker, attempt, workerResponse, "T4WORKOK",
	)
	currentExecutable := []byte("capture-producer-and-controller-executable")
	inputs := runtimeInputBytesV6Fixture()
	inputs.CandidateELF = candidateELF.raw
	inputs.WorkerELF = workerELF.raw
	inputs.ControllerELF = currentExecutable

	publicKey, privateKey := traceAuthorityKeyFixture(t)
	contract := protectedTraceContractFixtureV8(
		t, inputs, currentExecutable, publicKey, attempt,
	)
	closure := RuntimeInputClosureV8{
		Contract: contract,
		Inputs:   runtimeInputBytesV8FromV6(inputs, currentExecutable),
	}
	now, err := monotonicNowV1()
	if err != nil {
		t.Fatal(err)
	}
	input := ProtectedTraceBootstrapInputV8{
		Closure:             closure,
		AuthorityFD:         900,
		CandidateELFFD:      int(candidateELF.file.Fd()),
		WorkerELFFD:         int(workerELF.file.Fd()),
		DeadlineMonotonicNS: now + uint64((5 * time.Second).Nanoseconds()),
	}
	dependencies := protectedTraceBootstrapDependenciesV8{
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
		exchange: func(exchangeInput TraceAuthorityExchangeInputV8) (
			TraceAuthorityTranscriptV1, error,
		) {
			candidateHello := traceHelloFixtureV1(TraceRoleCandidate, attempt)
			workerHello := traceHelloFixtureV1(TraceRoleWorker, attempt)
			if exchangeInput.Contract.SHA256 != contract.SHA256 ||
				exchangeInput.AttemptBindingSHA256 != attempt ||
				exchangeInput.CandidatePIDFDIdentitySHA256 != candidateIdentity ||
				exchangeInput.WorkerPIDFDIdentitySHA256 != workerIdentity ||
				exchangeInput.CandidateTraceHelloSHA256 != sha256.Sum256(
					candidateHello[:],
				) || exchangeInput.WorkerTraceHelloSHA256 != sha256.Sum256(
				workerHello[:],
			) {
				return TraceAuthorityTranscriptV1{}, fmt.Errorf("trace exchange input drifted")
			}
			return protectedTraceTranscriptFixtureV8(
				t,
				exchangeInput,
				publicKey,
				privateKey,
			), nil
		},
	}
	result, err := bootstrapProtectedTraceEndpointsV8(input, dependencies)
	if err != nil {
		t.Fatal(err)
	}
	defer closeProtectedTraceBootstrapResultV8(&result)

	assertProtectedTraceEndpointMarkerV1(t, &result.Candidate, "T4CANDOK")
	assertProtectedTraceEndpointMarkerV1(t, &result.Worker, "T4WORKOK")
	if result.CandidateHello != traceHelloFixtureV1(TraceRoleCandidate, attempt) ||
		result.WorkerHello != traceHelloFixtureV1(TraceRoleWorker, attempt) ||
		result.CandidateProcessIdentitySHA256 != candidateIdentity ||
		result.WorkerProcessIdentitySHA256 != workerIdentity {
		t.Fatal("protected trace bootstrap result drifted")
	}
	if _, err := ValidateTraceAuthorityTranscriptV1(result.Transcript); err != nil {
		t.Fatal(err)
	}
}

func TestCSE3001ProtectedTraceBootstrapRejectsSubstitutionAndReapsBoth(t *testing.T) {
	attempt := testDigest("protected-trace-bootstrap-rollback-attempt")
	candidateIdentity := testDigest("protected-trace-rollback-candidate")
	workerIdentity := testDigest("protected-trace-rollback-worker")
	candidateResponse := traceResponseFixture(
		TraceRoleCandidate, attempt, candidateIdentity,
	)
	workerResponse := traceResponseFixture(
		TraceRoleWorker, attempt, workerIdentity,
	)
	candidateELF := buildProtectedTraceEndpointFixtureV1(
		t, TraceRoleCandidate, attempt, candidateResponse, "T4CANDNO",
	)
	workerELF := buildProtectedTraceEndpointFixtureV1(
		t, TraceRoleWorker, attempt, workerResponse, "T4WORKNO",
	)
	currentExecutable := []byte("capture-producer-controller-rollback-executable")
	inputs := runtimeInputBytesV6Fixture()
	inputs.CandidateELF = candidateELF.raw
	inputs.WorkerELF = workerELF.raw
	inputs.ControllerELF = currentExecutable
	publicKey, privateKey := traceAuthorityKeyFixture(t)
	contract := protectedTraceContractFixtureV8(
		t, inputs, currentExecutable, publicKey, attempt,
	)
	now, err := monotonicNowV1()
	if err != nil {
		t.Fatal(err)
	}
	input := ProtectedTraceBootstrapInputV8{
		Closure: RuntimeInputClosureV8{
			Contract: contract,
			Inputs:   runtimeInputBytesV8FromV6(inputs, currentExecutable),
		},
		AuthorityFD:         901,
		CandidateELFFD:      int(candidateELF.file.Fd()),
		WorkerELFFD:         int(workerELF.file.Fd()),
		DeadlineMonotonicNS: now + uint64((5 * time.Second).Nanoseconds()),
	}
	var launchedPIDs []int
	dependencies := protectedTraceBootstrapDependenciesV8{
		processIdentity: func(endpoint ProtectedEndpointV1, role uint32) ([32]byte, error) {
			launchedPIDs = append(launchedPIDs, endpoint.Process.Pid)
			if role == TraceRoleCandidate {
				return candidateIdentity, nil
			}
			return workerIdentity, nil
		},
		exchange: func(exchangeInput TraceAuthorityExchangeInputV8) (
			TraceAuthorityTranscriptV1, error,
		) {
			transcript := protectedTraceTranscriptFixtureV8(
				t, exchangeInput, publicKey, privateKey,
			)
			transcript.Exchange.Worker.Response[0] ^= 0xff
			return transcript, nil
		},
	}
	if _, err := bootstrapProtectedTraceEndpointsV8(
		input, dependencies,
	); FailureCode(err) != "CSE3001" {
		t.Fatalf("substituted transcript failure = %v, want CSE3001", err)
	}
	if len(launchedPIDs) != 2 {
		t.Fatalf("sampled endpoint count = %d, want 2", len(launchedPIDs))
	}
	for _, pid := range launchedPIDs {
		if err := syscall.Kill(pid, 0); err != syscall.ESRCH {
			t.Fatalf("rolled-back endpoint %d remains live: %v", pid, err)
		}
	}
}

type protectedTraceEndpointFixtureV1 struct {
	file *os.File
	raw  []byte
}

func buildProtectedTraceEndpointFixtureV1(
	t *testing.T,
	role uint32,
	attempt [32]byte,
	receipt [TraceResponseBytesV1]byte,
	marker string,
) protectedTraceEndpointFixtureV1 {
	t.Helper()
	if len(marker) != 8 {
		t.Fatal("endpoint marker must have eight bytes")
	}
	hello := traceHelloFixtureV1(role, attempt)
	assembly := fmt.Sprintf(`
.global _start
.section .text
_start:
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
hello:
  .byte %s
expected:
  .byte %s
marker:
  .ascii %q
.section .bss
  .balign 8
received:
  .zero 512
`, assemblyBytesV1(hello[:]), assemblyBytesV1(receipt[:]), marker)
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
		t.Fatalf("build protected trace endpoint: %v\n%s", err, output)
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

func assemblyBytesV1(raw []byte) string {
	var output bytes.Buffer
	for index, value := range raw {
		if index != 0 {
			output.WriteByte(',')
		}
		_, _ = fmt.Fprintf(&output, "0x%02x", value)
	}
	return output.String()
}

func traceHelloFixtureV1(role uint32, attempt [32]byte) [ProtectedTraceHelloBytesV1]byte {
	var raw [ProtectedTraceHelloBytesV1]byte
	copy(raw[0:16], "TETRATRACEHELLO1")
	binary.LittleEndian.PutUint32(raw[16:20], ProtectedTraceHelloBytesV1)
	binary.LittleEndian.PutUint32(raw[20:24], 1)
	binary.LittleEndian.PutUint32(raw[24:28], role)
	binary.LittleEndian.PutUint32(raw[28:32], 7)
	copy(raw[32:64], attempt[:])
	return raw
}

func protectedTraceContractFixtureV8(
	t *testing.T,
	inputs RuntimeInputBytesV6,
	currentExecutable []byte,
	publicKey [ed25519.PublicKeySize]byte,
	attempt [32]byte,
) CaptureContractV8 {
	t.Helper()
	raw := captureContractV8RuntimeFixture(t, inputs, currentExecutable)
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
	contract, err := ParseCaptureContractV8(canonicalJSONV6(t, value))
	if err != nil {
		t.Fatal(err)
	}
	return contract
}

func protectedTraceTranscriptFixtureV8(
	t *testing.T,
	input TraceAuthorityExchangeInputV8,
	publicKey [ed25519.PublicKeySize]byte,
	privateKey ed25519.PrivateKey,
) TraceAuthorityTranscriptV1 {
	t.Helper()
	controller := PeerIdentity{
		PID: uint32(os.Getpid()),
		UID: uint32(os.Getuid()),
		GID: uint32(os.Getgid()),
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
			RequestSentNS:       10,
			ResponseReceivedNS:  20,
		},
		Worker: TraceRoleExchangeV1{
			Request: workerRequest,
			Response: traceResponseFixture(
				TraceRoleWorker, input.AttemptBindingSHA256,
				input.WorkerPIDFDIdentitySHA256,
			),
			RequestObservation:  tracePacketObservation(TraceRequestBytesV1, 1, controller),
			ResponseObservation: tracePacketObservation(TraceResponseBytesV1, 0, peer),
			RequestSentNS:       30,
			ResponseReceivedNS:  40,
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
		FinalizeSentNS:         50,
		Attestation:            attestation,
		AttestationObservation: tracePacketObservation(TraceAttestationBytesV1, 0, peer),
		AttestationReceivedNS:  60,
	}
}

func assertProtectedTraceEndpointMarkerV1(
	t *testing.T,
	endpoint *ProtectedEndpointV1,
	want string,
) {
	t.Helper()
	marker := make([]byte, len(want))
	read, err := syscall.Read(endpoint.ControlFD, marker)
	if err != nil || read != len(marker) || string(marker) != want {
		t.Fatalf("endpoint marker = %q/%d, %v, want %q", marker, read, err, want)
	}
	state, err := endpoint.Process.Wait()
	endpoint.Process = nil
	if err != nil || !state.Success() {
		t.Fatalf("endpoint exit = %v, %v", state, err)
	}
}
