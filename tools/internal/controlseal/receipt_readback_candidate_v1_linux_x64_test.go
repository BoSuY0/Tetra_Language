//go:build linux && amd64

package controlseal

import (
	"os"
	"strings"
	"testing"
)

type candidateReceiptBarrierControllerResultV1 struct {
	signal CandidateReceiptSealedObservationV1
	send   ControllerReceiptReadbackAcceptedSendV1
	err    error
}

func TestCSE3004CandidateReceiptReadbackBarrierV1AuthenticatesAcceptance(t *testing.T) {
	controllerFD, candidateFD, cleanup := controllerReceiptBarrierSocketpairV1(t)
	defer cleanup()
	peer := PeerIdentity{
		PID: uint32(os.Getpid()),
		UID: uint32(os.Getuid()),
		GID: uint32(os.Getgid()),
	}
	signal := CandidateReceiptSealedV1{
		AttemptBindingSHA256:  filledReceiptBarrierDigestV1(0x11),
		ExecutionGenerationID: filledReceiptBarrierDigestV1(0x22),
		BootstrapCommitSHA256: filledReceiptBarrierDigestV1(0x33),
		RuntimeReceiptSHA256:  filledReceiptBarrierDigestV1(0x44),
	}
	commitNS, err := monotonicNowV1()
	if err != nil {
		t.Fatalf("sample candidate commit time: %v", err)
	}
	sealedNS, err := monotonicNowV1()
	if err != nil || sealedNS <= commitNS {
		t.Fatalf("sample candidate sealed time: %v", err)
	}
	controllerResult := make(chan candidateReceiptBarrierControllerResultV1, 1)
	go func() {
		observation, err := ReceiveCandidateReceiptSealedV1(controllerFD, peer, signal)
		if err != nil {
			controllerResult <- candidateReceiptBarrierControllerResultV1{err: err}
			return
		}
		accepted := ControllerReceiptReadbackAcceptedV1{
			AttemptBindingSHA256:         signal.AttemptBindingSHA256,
			ExecutionGenerationID:        signal.ExecutionGenerationID,
			CandidateReceiptSealedSHA256: observation.SHA256,
			ReceiptSealReadbackSHA256:    filledReceiptBarrierDigestV1(0x55),
		}
		send, err := SendControllerReceiptReadbackAcceptedV1(controllerFD, accepted)
		controllerResult <- candidateReceiptBarrierControllerResultV1{
			signal: observation,
			send:   send,
			err:    err,
		}
	}()

	result, err := RunCandidateReceiptReadbackBarrierV1(
		CandidateReceiptReadbackBarrierInputV1{
			ControlFD:                      candidateFD,
			ControllerPeer:                 peer,
			Signal:                         signal,
			BothCommitsObservedMonotonicNS: commitNS,
			ReceiptSealedMonotonicNS:       sealedNS,
		},
	)
	if err != nil {
		t.Fatalf("run candidate receipt barrier: %v", err)
	}
	controller := <-controllerResult
	if controller.err != nil {
		t.Fatalf("controller receipt barrier: %v", controller.err)
	}
	signalSHA256, err := signal.DigestV1()
	if err != nil {
		t.Fatalf("digest candidate signal: %v", err)
	}
	if result.SignalSend.SHA256 != signalSHA256 ||
		controller.signal.SHA256 != signalSHA256 ||
		result.AcceptedObservation.Record.CandidateReceiptSealedSHA256 != signalSHA256 ||
		result.AcceptedObservation.Record.ReceiptSealReadbackSHA256 !=
			filledReceiptBarrierDigestV1(0x55) ||
		result.AcceptedObservation.SHA256 != controller.send.SHA256 ||
		result.SignalSend.SentMonotonicNS <= sealedNS ||
		controller.signal.ReceivedMonotonicNS < result.SignalSend.SentMonotonicNS ||
		result.AcceptedObservation.ReceivedMonotonicNS < controller.send.SentMonotonicNS {
		t.Fatalf("candidate barrier result = %#v; controller = %#v", result, controller)
	}
}

func TestCSE3004CandidateReceiptReadbackBarrierV1RejectsWrongSignalDigest(t *testing.T) {
	controllerFD, candidateFD, cleanup := controllerReceiptBarrierSocketpairV1(t)
	defer cleanup()
	peer := PeerIdentity{PID: uint32(os.Getpid()), UID: uint32(os.Getuid()), GID: uint32(os.Getgid())}
	signal := CandidateReceiptSealedV1{
		AttemptBindingSHA256:  filledReceiptBarrierDigestV1(0x11),
		ExecutionGenerationID: filledReceiptBarrierDigestV1(0x22),
		BootstrapCommitSHA256: filledReceiptBarrierDigestV1(0x33),
		RuntimeReceiptSHA256:  filledReceiptBarrierDigestV1(0x44),
	}
	commitNS, _ := monotonicNowV1()
	sealedNS, _ := monotonicNowV1()
	controllerDone := make(chan error, 1)
	go func() {
		observation, err := ReceiveCandidateReceiptSealedV1(controllerFD, peer, signal)
		if err != nil {
			controllerDone <- err
			return
		}
		accepted := ControllerReceiptReadbackAcceptedV1{
			AttemptBindingSHA256:         signal.AttemptBindingSHA256,
			ExecutionGenerationID:        signal.ExecutionGenerationID,
			CandidateReceiptSealedSHA256: observation.SHA256,
			ReceiptSealReadbackSHA256:    filledReceiptBarrierDigestV1(0x55),
		}
		accepted.CandidateReceiptSealedSHA256[0] ^= 1
		_, err = SendControllerReceiptReadbackAcceptedV1(controllerFD, accepted)
		controllerDone <- err
	}()
	_, err := RunCandidateReceiptReadbackBarrierV1(
		CandidateReceiptReadbackBarrierInputV1{
			ControlFD:                      candidateFD,
			ControllerPeer:                 peer,
			Signal:                         signal,
			BothCommitsObservedMonotonicNS: commitNS,
			ReceiptSealedMonotonicNS:       sealedNS,
		},
	)
	if controllerErr := <-controllerDone; controllerErr != nil {
		t.Fatalf("send wrong controller acceptance: %v", controllerErr)
	}
	if FailureCode(err) != "CSE3004" {
		t.Fatalf("failure = %v, want CSE3004", err)
	}
}

func TestCSE3004CandidateReceiptReadbackBarrierV1HasOneSequence(t *testing.T) {
	source, err := os.ReadFile("receipt_readback_candidate_v1_linux_x64.go")
	if err != nil {
		t.Fatalf("read candidate barrier source: %v", err)
	}
	text := string(source)
	ordered := []string{
		"SendCandidateReceiptSealedV1(",
		"ReceiveControllerReceiptReadbackAcceptedForSignalV1(",
	}
	position := -1
	for _, token := range ordered {
		next := strings.Index(text[position+1:], token)
		if next < 0 {
			t.Fatalf("candidate barrier sequence lacks %q", token)
		}
		position += next + 1
		if count := strings.Count(text, token); count != 1 {
			t.Fatalf("candidate barrier %q count = %d, want 1", token, count)
		}
	}
	for _, forbidden := range []string{"for {", "time.Sleep", "Poll(", "MSG_PEEK", "Pread("} {
		if strings.Contains(text, forbidden) {
			t.Fatalf("candidate barrier contains forbidden alternate %q", forbidden)
		}
	}
}
