//go:build linux && amd64

package controlseal

import (
	"os"
	"strings"
	"syscall"
	"testing"
)

func TestCSE3004ReceiptReadbackBarrierV1AuthenticatesExactPacketsOnce(
	t *testing.T,
) {
	pair := receiptBarrierSocketPairV1(t)
	signal := candidateReceiptSealedFixtureV1()
	sentSignal, err := SendCandidateReceiptSealedV1(pair[0], signal)
	if err != nil {
		t.Fatal(err)
	}
	peer := receiptBarrierCurrentPeerV1()
	receivedSignal, err := ReceiveCandidateReceiptSealedV1(
		pair[1],
		peer,
		signal,
	)
	if err != nil {
		t.Fatal(err)
	}
	if receivedSignal.Record != signal ||
		receivedSignal.SHA256 != sentSignal.SHA256 ||
		receivedSignal.Wire != sentSignal.Wire ||
		receivedSignal.Observation.PayloadBytes !=
			ControlSealCandidateReceiptSealedBytesV1 ||
		receivedSignal.Observation.RightsCount != 0 ||
		len(receivedSignal.Observation.Credentials) != 1 ||
		receivedSignal.Observation.Credentials[0] != peer ||
		sentSignal.SentMonotonicNS == 0 ||
		receivedSignal.ReceivedMonotonicNS == 0 {
		t.Fatalf(
			"candidate barrier observation drifted: send=%+v receive=%+v",
			sentSignal,
			receivedSignal,
		)
	}

	accepted := ControllerReceiptReadbackAcceptedV1{
		AttemptBindingSHA256:         signal.AttemptBindingSHA256,
		ExecutionGenerationID:        signal.ExecutionGenerationID,
		CandidateReceiptSealedSHA256: sentSignal.SHA256,
		ReceiptSealReadbackSHA256:    filledReceiptBarrierDigestV1(0x66),
	}
	sentAccepted, err := SendControllerReceiptReadbackAcceptedV1(
		pair[1],
		accepted,
	)
	if err != nil {
		t.Fatal(err)
	}
	receivedAccepted, err := ReceiveControllerReceiptReadbackAcceptedV1(
		pair[0],
		peer,
		accepted,
	)
	if err != nil {
		t.Fatal(err)
	}
	if receivedAccepted.Record != accepted ||
		receivedAccepted.SHA256 != sentAccepted.SHA256 ||
		receivedAccepted.Wire != sentAccepted.Wire ||
		receivedAccepted.Observation.RightsCount != 0 ||
		len(receivedAccepted.Observation.Credentials) != 1 ||
		receivedAccepted.Observation.Credentials[0] != peer ||
		sentAccepted.SentMonotonicNS == 0 ||
		receivedAccepted.ReceivedMonotonicNS == 0 {
		t.Fatalf(
			"controller barrier observation drifted: send=%+v receive=%+v",
			sentAccepted,
			receivedAccepted,
		)
	}
}

func TestCSE3004ReceiptReadbackBarrierV1RejectsRightsShortAndWrongCredential(
	t *testing.T,
) {
	signal := candidateReceiptSealedFixtureV1()
	wire, err := signal.MarshalBinary()
	if err != nil {
		t.Fatal(err)
	}
	peer := receiptBarrierCurrentPeerV1()
	for name, send := range map[string]func(*testing.T, int){
		"rights": func(t *testing.T, fd int) {
			right, err := os.Open("/dev/null")
			if err != nil {
				t.Fatal(err)
			}
			defer right.Close()
			if written, err := syscall.SendmsgN(
				fd,
				wire,
				syscall.UnixRights(int(right.Fd())),
				nil,
				0,
			); err != nil || written != len(wire) {
				t.Fatalf("send rights mutation: %d, %v", written, err)
			}
		},
		"short": func(t *testing.T, fd int) {
			if written, err := syscall.SendmsgN(
				fd,
				wire[:len(wire)-1],
				nil,
				nil,
				0,
			); err != nil || written != len(wire)-1 {
				t.Fatalf("send short mutation: %d, %v", written, err)
			}
		},
		"wrong credential": func(t *testing.T, fd int) {
			if written, err := syscall.SendmsgN(
				fd,
				wire,
				nil,
				nil,
				0,
			); err != nil || written != len(wire) {
				t.Fatalf("send credential mutation: %d, %v", written, err)
			}
		},
	} {
		t.Run(name, func(t *testing.T) {
			pair := receiptBarrierSocketPairV1(t)
			send(t, pair[0])
			wantPeer := peer
			if name == "wrong credential" {
				wantPeer.PID++
			}
			if _, err := ReceiveCandidateReceiptSealedV1(
				pair[1],
				wantPeer,
				signal,
			); FailureCode(err) != "CSE3004" {
				t.Fatalf("failure = %v, want CSE3004", err)
			}
		})
	}
}

func TestCSE3004ReceiptReadbackBarrierV1HasNoPollPeekRetryOrSleep(
	t *testing.T,
) {
	raw, err := os.ReadFile("receipt_readback_barrier_v1_linux_x64.go")
	if err != nil {
		t.Fatal(err)
	}
	source := string(raw)
	for _, forbidden := range []string{
		"waitTraceAuthorityFDV1",
		"poll(",
		"Poll(",
		"MSG_PEEK",
		"MessagePeek",
		"time.Sleep",
		"for {",
		"for attempt",
	} {
		if strings.Contains(source, forbidden) {
			t.Fatalf("receipt barrier contains forbidden %q", forbidden)
		}
	}
	if strings.Count(source, "syscall.SendmsgN(") != 1 ||
		strings.Count(source, "syscall.Recvmsg(") != 1 {
		t.Fatal("receipt barrier must have one physical send and receive implementation")
	}
}

func receiptBarrierSocketPairV1(t *testing.T) [2]int {
	t.Helper()
	raw, err := syscall.Socketpair(
		syscall.AF_UNIX,
		syscall.SOCK_SEQPACKET|syscall.SOCK_CLOEXEC,
		0,
	)
	if err != nil {
		t.Fatal(err)
	}
	pair := [2]int{raw[0], raw[1]}
	for _, fd := range pair {
		t.Cleanup(func() { _ = syscall.Close(fd) })
		if err := syscall.SetsockoptInt(
			fd,
			syscall.SOL_SOCKET,
			syscall.SO_PASSCRED,
			1,
		); err != nil {
			t.Fatal(err)
		}
	}
	return pair
}

func receiptBarrierCurrentPeerV1() PeerIdentity {
	return PeerIdentity{
		PID: uint32(os.Getpid()),
		UID: uint32(os.Getuid()),
		GID: uint32(os.Getgid()),
	}
}
