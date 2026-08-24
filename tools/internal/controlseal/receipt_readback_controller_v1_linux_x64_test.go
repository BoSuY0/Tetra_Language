//go:build linux && amd64

package controlseal

import (
	"bytes"
	"os"
	"strings"
	"syscall"
	"testing"
)

type controllerReceiptBarrierCandidateResultV1 struct {
	signal CandidateReceiptSealedSendV1
	raw    []byte
	packet PacketObservation
	timeNS uint64
	err    error
}

func TestCSE3004ControllerReceiptReadbackBarrierV1IsCausal(t *testing.T) {
	runtimeReceipt := controlSealReadbackTestRuntimeReceipt()
	readbackInput, _, cleanupReceipt := liveReceiptSealReadbackInputV2(
		t,
		runtimeReceipt[:],
		true,
	)
	defer cleanupReceipt()
	controllerFD, candidateFD, cleanupSockets := controllerReceiptBarrierSocketpairV1(t)
	defer cleanupSockets()
	signal := readbackInput.CandidateReceiptSealedObservation.Record
	candidateResult := make(chan controllerReceiptBarrierCandidateResultV1, 1)
	go func() {
		sent, err := SendCandidateReceiptSealedV1(candidateFD, signal)
		if err != nil {
			candidateResult <- controllerReceiptBarrierCandidateResultV1{err: err}
			return
		}
		raw, packet, receivedNS, err := receiveReceiptReadbackBarrierPacketV1(
			candidateFD,
			ControlSealControllerReceiptReadbackAcceptedBytesV1,
		)
		candidateResult <- controllerReceiptBarrierCandidateResultV1{
			signal: sent,
			raw:    raw,
			packet: packet,
			timeNS: receivedNS,
			err:    err,
		}
	}()

	result, err := RunControllerReceiptReadbackBarrierV1(
		ControllerReceiptReadbackBarrierInputV1{
			CandidateControlFD:     controllerFD,
			CandidatePeer:          readbackInput.CandidatePeer,
			CandidateReceiptSealed: signal,
			ReadbackInput:          readbackInput,
		},
	)
	if err != nil {
		t.Fatalf("run controller receipt barrier: %v", err)
	}
	candidate := <-candidateResult
	if candidate.err != nil {
		t.Fatalf("candidate receipt barrier: %v", candidate.err)
	}
	accepted, err := ParseControllerReceiptReadbackAcceptedV1(candidate.raw)
	if err != nil {
		t.Fatalf("parse candidate-observed acceptance: %v", err)
	}
	if err := ValidateCredentialledPacket(
		candidate.packet,
		PeerIdentity{
			PID: uint32(os.Getpid()),
			UID: uint32(os.Getuid()),
			GID: uint32(os.Getgid()),
		},
		ControlSealControllerReceiptReadbackAcceptedBytesV1,
		0,
	); err != nil {
		t.Fatalf("authenticate controller acceptance: %v", err)
	}
	readbackSHA256, err := result.ReceiptSealReadback.DigestV2()
	if err != nil {
		t.Fatalf("digest controller readback: %v", err)
	}
	wantAccepted := ControllerReceiptReadbackAcceptedV1{
		AttemptBindingSHA256:         signal.AttemptBindingSHA256,
		ExecutionGenerationID:        signal.ExecutionGenerationID,
		CandidateReceiptSealedSHA256: result.CandidateReceiptSealedObservation.SHA256,
		ReceiptSealReadbackSHA256:    readbackSHA256,
	}
	if accepted != wantAccepted || result.ReceiptReadbackAccepted != wantAccepted ||
		result.ReceiptSealReadbackSHA256 != readbackSHA256 ||
		result.ReceiptReadbackAcceptedSend.SHA256 != mustControllerReceiptAcceptedDigestV1(
			t,
			wantAccepted,
		) ||
		result.CandidateReceiptSealedObservation.SHA256 != candidate.signal.SHA256 ||
		!bytes.Equal(result.ReceiptReadbackAcceptedSend.Wire[:], candidate.raw) {
		t.Fatalf("controller receipt barrier result = %#v; candidate = %#v", result, candidate)
	}
	if result.CandidateReceiptSealedObservation.ReceivedMonotonicNS <=
		readbackInput.CandidateCommitSentMonotonicNS ||
		result.ReceiptSealReadback.ObservationStartedNS <=
			result.CandidateReceiptSealedObservation.ReceivedMonotonicNS ||
		result.ReceiptReadbackAcceptedSend.SentMonotonicNS <=
			result.ReceiptSealReadback.ObservationCompletedNS ||
		candidate.timeNS < result.ReceiptReadbackAcceptedSend.SentMonotonicNS {
		t.Fatalf(
			"controller receipt barrier timeline = %#v; candidate time = %d",
			result,
			candidate.timeNS,
		)
	}
	parsedReadback, err := ParseControlSealReceiptSealReadbackV2(
		result.ReceiptSealReadbackWire[:],
	)
	if err != nil || parsedReadback != result.ReceiptSealReadback {
		t.Fatalf("controller readback wire = %#v, %v", parsedReadback, err)
	}
}

func TestCSE3004ControllerReceiptReadbackBarrierV1RejectsSignalMismatchBeforeReadback(
	t *testing.T,
) {
	runtimeReceipt := controlSealReadbackTestRuntimeReceipt()
	readbackInput, _, cleanupReceipt := liveReceiptSealReadbackInputV2(
		t,
		runtimeReceipt[:],
		true,
	)
	defer cleanupReceipt()
	controllerFD, candidateFD, cleanupSockets := controllerReceiptBarrierSocketpairV1(t)
	defer cleanupSockets()
	actual := readbackInput.CandidateReceiptSealedObservation.Record
	want := actual
	want.RuntimeReceiptSHA256[0] ^= 1
	sent := make(chan error, 1)
	go func() {
		_, err := SendCandidateReceiptSealedV1(candidateFD, actual)
		sent <- err
	}()
	_, err := RunControllerReceiptReadbackBarrierV1(
		ControllerReceiptReadbackBarrierInputV1{
			CandidateControlFD:     controllerFD,
			CandidatePeer:          readbackInput.CandidatePeer,
			CandidateReceiptSealed: want,
			ReadbackInput:          readbackInput,
		},
	)
	if sendErr := <-sent; sendErr != nil {
		t.Fatalf("send mismatched signal: %v", sendErr)
	}
	if FailureCode(err) != "CSE3004" {
		t.Fatalf("failure = %v, want CSE3004", err)
	}
}

func TestCSE3004ControllerReceiptReadbackBarrierV1HasOneSequence(t *testing.T) {
	source, err := os.ReadFile("receipt_readback_controller_v1_linux_x64.go")
	if err != nil {
		t.Fatalf("read controller barrier source: %v", err)
	}
	text := string(source)
	ordered := []string{
		"ReceiveCandidateReceiptSealedV1(",
		"ObserveControlSealReceiptSealReadbackV2(",
		"SendControllerReceiptReadbackAcceptedV1(",
	}
	position := -1
	for _, token := range ordered {
		next := strings.Index(text[position+1:], token)
		if next < 0 {
			t.Fatalf("controller barrier sequence lacks %q", token)
		}
		position += next + 1
	}
	for _, token := range ordered {
		if count := strings.Count(text, token); count != 1 {
			t.Fatalf("controller barrier %q count = %d, want 1", token, count)
		}
	}
	for _, forbidden := range []string{"for {", "time.Sleep", "Poll(", "MSG_PEEK", "Pread("} {
		if strings.Contains(text, forbidden) {
			t.Fatalf("controller barrier contains forbidden alternate %q", forbidden)
		}
	}
}

func controllerReceiptBarrierSocketpairV1(t *testing.T) (int, int, func()) {
	t.Helper()
	fds, err := syscall.Socketpair(
		syscall.AF_UNIX,
		syscall.SOCK_SEQPACKET|syscall.SOCK_CLOEXEC,
		0,
	)
	if err != nil {
		t.Fatalf("create controller barrier socketpair: %v", err)
	}
	cleanup := func() {
		_ = syscall.Close(fds[1])
		_ = syscall.Close(fds[0])
	}
	for _, fd := range fds {
		if err := syscall.SetsockoptInt(fd, syscall.SOL_SOCKET, syscall.SO_PASSCRED, 1); err != nil {
			cleanup()
			t.Fatalf("enable controller barrier SO_PASSCRED: %v", err)
		}
	}
	return fds[0], fds[1], cleanup
}

func mustControllerReceiptAcceptedDigestV1(
	t *testing.T,
	record ControllerReceiptReadbackAcceptedV1,
) [32]byte {
	t.Helper()
	digest, err := record.DigestV1()
	if err != nil {
		t.Fatalf("digest controller receipt acceptance: %v", err)
	}
	return digest
}
