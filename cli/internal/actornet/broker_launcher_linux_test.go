package actornet

import (
	"context"
	"os"
	"syscall"
	"testing"
	"time"
)

func TestBrokerLauncherSeqpacketRequiresKernelCredentials(t *testing.T) {
	fds, err := syscall.Socketpair(
		syscall.AF_UNIX,
		syscall.SOCK_SEQPACKET|syscall.SOCK_CLOEXEC,
		0,
	)
	if err != nil {
		t.Fatalf("socketpair: %v", err)
	}
	receiverFile := os.NewFile(uintptr(fds[0]), "broker-control-receiver")
	senderFile := os.NewFile(uintptr(fds[1]), "broker-control-sender")
	defer senderFile.Close()
	receiver, err := NewBrokerSeqpacketV1(receiverFile)
	if err != nil {
		t.Fatalf("new seqpacket: %v", err)
	}
	defer receiver.CloseV1()
	if _, err := syscall.SendmsgN(fds[1], []byte("packet"), nil, nil, 0); err != nil {
		t.Fatalf("send packet: %v", err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	packet, observed, err := receiver.ReceivePacketV1(ctx, 32)
	if err != nil {
		t.Fatalf("receive packet: %v", err)
	}
	if string(packet) != "packet" || observed.CredentialsCount != 1 ||
		observed.Credentials.PID != uint32(os.Getpid()) || observed.RightsCount != 0 {
		t.Fatalf("packet observation = %q %+v", packet, observed)
	}
}
