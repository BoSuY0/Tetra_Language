//go:build linux && amd64

package controlseal

import (
	"crypto/sha256"
	"encoding/binary"
	"syscall"
	"testing"
)

func TestCSE3002ControlChannelBindingV1UsesExactKernelSocketIdentity(t *testing.T) {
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
			fd,
			syscall.SOL_SOCKET,
			syscall.SO_PASSCRED,
			1,
		); err != nil {
			t.Fatal(err)
		}
	}
	attempt := testDigest("control-channel-binding-attempt")
	generation := testDigest("control-channel-binding-generation")
	child := testDigest("control-channel-binding-child")
	controller := testDigest("control-channel-binding-controller")
	binding, err := ObserveControlChannelBindingV1(
		pair[0],
		attempt,
		generation,
		TraceRoleCandidate,
		child,
		controller,
	)
	if err != nil {
		t.Fatal(err)
	}
	digest, err := binding.DigestV1()
	if err != nil {
		t.Fatal(err)
	}
	var scalars [36]byte
	binary.LittleEndian.PutUint32(scalars[0:4], TraceRoleCandidate)
	binary.LittleEndian.PutUint64(scalars[4:12], binding.SocketCookie)
	binary.LittleEndian.PutUint64(scalars[12:20], binding.StDev)
	binary.LittleEndian.PutUint64(scalars[20:28], binding.StIno)
	binary.LittleEndian.PutUint32(scalars[28:32], 1)
	hasher := sha256.New()
	hasher.Write([]byte("tetra.control-seal.control-channel-binding.v1\x00"))
	hasher.Write(attempt[:])
	hasher.Write(generation[:])
	hasher.Write(scalars[:4])
	hasher.Write(child[:])
	hasher.Write(controller[:])
	hasher.Write(scalars[4:32])
	var want [32]byte
	copy(want[:], hasher.Sum(nil))
	if digest != want || binding.Passcred != 1 ||
		binding.SocketCookie == 0 || binding.StDev == 0 || binding.StIno == 0 {
		t.Fatalf("control-channel binding drifted: %+v", binding)
	}

	if _, err := ObserveControlChannelBindingV1(
		pair[0],
		attempt,
		generation,
		ControlSealRecipientCandidateV1,
		child,
		controller,
	); FailureCode(err) != "CSE3002" {
		t.Fatalf("bootstrap recipient role failure = %v, want CSE3002", err)
	}
	if err := syscall.SetsockoptInt(
		pair[0],
		syscall.SOL_SOCKET,
		syscall.SO_PASSCRED,
		0,
	); err != nil {
		t.Fatal(err)
	}
	if _, err := ObserveControlChannelBindingV1(
		pair[0],
		attempt,
		generation,
		TraceRoleCandidate,
		child,
		controller,
	); FailureCode(err) != "CSE3002" {
		t.Fatalf("PASSCRED drift failure = %v, want CSE3002", err)
	}
}
