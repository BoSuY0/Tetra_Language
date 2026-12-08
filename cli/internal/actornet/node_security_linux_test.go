//go:build linux

package actornet

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"syscall"
	"testing"
	"time"

	"tetra_language/compiler"
	"tetra_language/compiler/actorwire"
	"tetra_language/internal/evidencestop"
)

const actorInheritedSocketProbe = "TETRA_TEST_ACTOR_INHERITED_SOCKET_PROBE"

func buildActorSocketProbe(t *testing.T, input, output string) {
	t.Helper()
	if installed := os.Getenv("TETRA_PHASE9_COMPILER"); installed != "" {
		ctx, cancel := context.WithTimeout(t.Context(), 15*time.Second)
		defer cancel()
		command := exec.CommandContext(ctx, installed,
			"build", "--target", "linux-x64", "--runtime", "builtin", "-o", output, input)
		command.Dir = filepath.Dir(input)
		if log, err := command.CombinedOutput(); err != nil {
			t.Fatalf("installed compiler: %v: %s", err, log)
		}
		t.Log("actor descriptor probe built with the installed compiler")
		return
	}
	if err := compiler.BuildFile(input, output, "linux-x64"); err != nil {
		t.Fatal(err)
	}
}

func checkActorDescriptorRejections(t *testing.T, program string) {
	t.Helper()
	welcome, err := actorwire.EncodeFrame(actorwire.Frame{
		Type: actorwire.FrameHelloAck, SourceNodeID: 1, DestNodeID: 1,
		SequenceID: 1, Payload: []int32{1},
	})
	if err != nil {
		t.Fatal(err)
	}
	t.Run("missing_descriptor", func(t *testing.T) {
		requireNativeActorSocketRejection(t, program)
	})
	t.Run("stream_descriptor", func(t *testing.T) {
		endpoint := actorSocketRecord(t, syscall.SOCK_STREAM, welcome)
		requireNativeActorSocketRejection(t, program, endpoint)
	})
	t.Run("oversized_record", func(t *testing.T) {
		endpoint := actorSocketRecord(t, syscall.SOCK_SEQPACKET, append(welcome, 0))
		requireNativeActorSocketRejection(t, program, endpoint)
	})
	t.Run("peer_is_not_runtime_parent", func(t *testing.T) {
		endpoint := actorSocketRecord(t, syscall.SOCK_SEQPACKET, welcome)
		binary, err := os.Executable()
		if err != nil {
			t.Fatal(err)
		}
		ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
		defer cancel()
		command := exec.CommandContext(ctx, binary,
			"-test.run=^TestNativeActorNodeAttachesThroughVerifiedPacketSocket$")
		command.Env = append(os.Environ(), actorInheritedSocketProbe+"="+program)
		command.ExtraFiles = []*os.File{endpoint}
		if log, err := command.CombinedOutput(); err != nil {
			t.Fatalf("intermediate launcher: %v: %s", err, log)
		}
	})
}

func actorSocketRecord(t *testing.T, socketType int, welcome []byte) *os.File {
	t.Helper()
	pair, err := syscall.Socketpair(syscall.AF_UNIX, socketType|syscall.SOCK_CLOEXEC, 0)
	if err != nil {
		t.Fatal(err)
	}
	peer := os.NewFile(uintptr(pair[0]), "node-probe-peer")
	endpoint := os.NewFile(uintptr(pair[1]), "node-probe-runtime")
	t.Cleanup(func() { _ = peer.Close(); _ = endpoint.Close() })
	if size, err := peer.Write(welcome); err != nil || size != len(welcome) {
		t.Fatalf("queue welcome: %d bytes, %v", size, err)
	}
	return endpoint
}

func checkIntermediateActorLauncher(t *testing.T, program string) {
	t.Helper()
	// This socket belongs to the grandparent. Verify the record's receiver has
	// the right socket type and the kernel still reports the original peer.
	if kind, err := syscall.GetsockoptInt(3, syscall.SOL_SOCKET, syscall.SO_TYPE); err != nil ||
		kind != syscall.SOCK_SEQPACKET {
		t.Fatalf("inherited socket type = %d, %v", kind, err)
	}
	peer, err := syscall.GetsockoptUcred(3, syscall.SOL_SOCKET, syscall.SO_PEERCRED)
	if err != nil || int(peer.Pid) != os.Getppid() || peer.Uid != uint32(os.Geteuid()) {
		t.Fatalf("inherited socket peer = %+v, %v", peer, err)
	}
	socket := os.NewFile(3, "inherited-node-probe-runtime")
	defer socket.Close()
	requireNativeActorSocketRejection(t, program, socket)
}

func requireNativeActorSocketRejection(t *testing.T, program string, files ...*os.File) {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), 3*time.Second)
	defer cancel()
	output, err := evidencestop.RetryLaunch(func() ([]byte, error) {
		command := exec.CommandContext(ctx, program)
		command.Dir = filepath.Dir(program)
		command.ExtraFiles = files
		return combinedOutputContinuingEvidenceStops(command)
	})
	var exit *exec.ExitError
	if ctx.Err() != nil || !errors.As(err, &exit) || exit.ExitCode() != 17 || len(output) != 0 {
		t.Fatalf("expected native actor socket rejection: %v (%q)", err, output)
	}
}
