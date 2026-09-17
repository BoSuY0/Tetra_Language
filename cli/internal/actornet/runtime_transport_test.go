package actornet

import (
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"testing"
	"time"

	"tetra_language/compiler"
	"tetra_language/compiler/actorwire"
)

// runNativeTransportTest executes the generated runtime, not a Go scheduler model.
// The peer runs on the test goroutine so Fatal also runs deferred process cleanup.
func runNativeTransportTest(t *testing.T, body string, peer func(net.Conn)) int {
	t.Helper()
	return runNativeTransportProgramTest(t, "", body, peer)
}

func runNativeTransportProgramTest(
	t *testing.T, preamble, body string, peer func(net.Conn),
) int {
	t.Helper()
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("native actor transport requires linux/amd64")
	}
	listener, err := net.ListenTCP("tcp", &net.TCPAddr{IP: net.IPv4(127, 0, 0, 1)})
	if err != nil {
		t.Fatal(err)
	}
	defer listener.Close()
	port := listener.Addr().(*net.TCPAddr).Port
	dir := t.TempDir()
	src := filepath.Join(dir, "transport.tetra")
	program := preamble + "\nfunc main() -> Int\nuses actors, runtime:\n" +
		"    let connected: Int = core.actor_node_connect(1, " + strconv.Itoa(port) + ")\n" +
		"    if connected != 0:\n        return 91\n" + body
	if err := os.WriteFile(src, []byte(program), 0o600); err != nil {
		t.Fatal(err)
	}
	binary := filepath.Join(dir, "transport")
	if _, err := compiler.BuildFileWithStatsOpt(
		src, binary, "linux-x64", compiler.BuildOptions{Jobs: 1},
	); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, binary)
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	defer func() {
		if cmd.ProcessState == nil {
			_ = cmd.Process.Kill()
			_ = cmd.Wait()
		}
	}()
	if err := listener.SetDeadline(time.Now().Add(2 * time.Second)); err != nil {
		t.Fatal(err)
	}
	conn, err := listener.AcceptTCP()
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	if got := readTestFrame(t, conn); got.Type != actorwire.FrameHello {
		t.Fatalf("first frame = %+v, want HELLO", got)
	}
	if err := conn.SetDeadline(time.Now().Add(8 * time.Second)); err != nil {
		t.Fatal(err)
	}
	peer(conn)
	err = cmd.Wait()
	if ctx.Err() != nil {
		t.Fatal("native runtime timed out")
	}
	var exitErr *exec.ExitError
	if err != nil && !errors.As(err, &exitErr) {
		t.Fatal(err)
	}
	return cmd.ProcessState.ExitCode()
}

func nativePayloadFrame(value int32) actorwire.Frame {
	return actorwire.Frame{
		Type: actorwire.FrameSendI32, SourceNodeID: 2, DestNodeID: 1,
		SequenceID: uint32(value), Payload: []int32{value},
	}
}

func TestLinuxRuntimeWaitsForDelayedRemoteMessage(t *testing.T) {
	got := runNativeTransportTest(t, "    return core.recv()\n", func(conn net.Conn) {
		writeTestFrame(t, conn, helloAckFrame(1))
		time.Sleep(100 * time.Millisecond)
		writeTestFrame(t, conn, nativePayloadFrame(42))
	})
	if got != 42 {
		t.Fatalf("delayed receive = %d, want 42", got)
	}
}

func TestLinuxRuntimeRetainsPartialRemoteFrame(t *testing.T) {
	for split := 1; split < actorwire.FrameSize; split++ {
		t.Run(strconv.Itoa(split), func(t *testing.T) {
			// Polling isolates stream parsing from the blocking-receive idle path.
			body := `    var attempts: Int = 0
    while attempts < 100000000:
        let result: actor.recv_result_i32 = core.recv_poll()
        if result.error == 0:
            return result.value
        attempts = attempts + 1
    return 90
`
			got := runNativeTransportTest(t, body, func(conn net.Conn) {
				writeTestFrame(t, conn, helloAckFrame(1))
				raw, err := actorwire.EncodeFrame(nativePayloadFrame(42))
				if err != nil {
					t.Fatal(err)
				}
				if _, err := conn.Write(raw[:split]); err != nil {
					t.Fatal(err)
				}
				time.Sleep(100 * time.Millisecond)
				if _, err := conn.Write(raw[split:]); err != nil {
					t.Fatal(err)
				}
				// A second complete frame also detects loss and misalignment.
				writeTestFrame(t, conn, nativePayloadFrame(43))
			})
			if got != 42 {
				t.Fatalf("split at %d: first receive = %d, want 42", split, got)
			}
		})
	}
}

func TestLinuxRuntimeCoalescedRemoteFramesKeepOrder(t *testing.T) {
	body := `    let first: Int = core.recv()
    let second: Int = core.recv()
    if first != 42:
        return 92
    return second
`
	got := runNativeTransportTest(t, body, func(conn net.Conn) {
		writeTestFrames(t, conn, helloAckFrame(1), nativePayloadFrame(42), nativePayloadFrame(43))
	})
	if got != 43 {
		t.Fatalf("second receive = %d, want 43", got)
	}
}

func TestLinuxRuntimeRemoteEOFMarksConnectionDown(t *testing.T) {
	for _, prefix := range []int{0, 1, actorwire.FrameSize - 1} {
		t.Run(strconv.Itoa(prefix), func(t *testing.T) {
			body := `    var attempts: Int = 0
    while attempts < 100000000:
        let result: actor.recv_result_i32 = core.recv_poll()
        if result.error == 0:
            return 92
        if core.actor_node_status(1) == 1:
            return 42
        attempts = attempts + 1
    return 90
`
			got := runNativeTransportTest(t, body, func(conn net.Conn) {
				writeTestFrame(t, conn, helloAckFrame(1))
				if prefix != 0 {
					raw, err := actorwire.EncodeFrame(nativePayloadFrame(42))
					if err != nil {
						t.Fatal(err)
					}
					if _, err := conn.Write(raw[:prefix]); err != nil {
						t.Fatal(err)
					}
				}
				if err := conn.Close(); err != nil {
					t.Fatal(err)
				}
			})
			if got != 42 {
				t.Fatalf("EOF after %d bytes: result = %d, want node-down (42)", prefix, got)
			}
		})
	}
}

func TestLinuxRuntimeMainReturnDoesNotWaitForIdleRemoteChild(t *testing.T) {
	body := `    let child: actor = core.spawn("child")
    return 42

func child() -> Int
uses actors:
    return core.recv()
`
	got := runNativeTransportTest(t, body, func(conn net.Conn) {
		writeTestFrame(t, conn, helloAckFrame(1))
	})
	if got != 42 {
		t.Fatalf("main exit with idle child = %d, want 42", got)
	}
}

func TestLinuxRuntimeRejectsInvalidInboundDestinationsAndHeaders(t *testing.T) {
	for _, tc := range []struct {
		name   string
		offset int
		value  uint16
	}{
		{"unused_actor", actorwire.FrameActorIDOffset, 1},
		{"last_unused_actor", actorwire.FrameActorIDOffset, 127},
		{"outside_actor_table", actorwire.FrameActorIDOffset, 128},
		{"maximum_actor_id", actorwire.FrameActorIDOffset, 65535},
		{"excess_slots", actorwire.FrameSlotCountOffset, 9},
		{"zero_source", actorwire.FrameSourceNodeOffset, 0},
		{"outside_source_table", actorwire.FrameSourceNodeOffset, 128},
		{"wrong_destination_node", actorwire.FrameDestNodeOffset, 2},
	} {
		t.Run(tc.name, func(t *testing.T) {
			body := `    let result: actor.recv_result_i32 = core.recv_poll()
    if result.error == 0:
        return 92
    if core.actor_node_status(1) != 1:
        return 93
    return 42
`
			got := runNativeTransportTest(t, body, func(conn net.Conn) {
				ack, err := actorwire.EncodeFrame(helloAckFrame(1))
				if err != nil {
					t.Fatal(err)
				}
				raw, err := actorwire.EncodeFrame(nativePayloadFrame(42))
				if err != nil {
					t.Fatal(err)
				}
				binary.LittleEndian.PutUint16(raw[tc.offset:], tc.value)
				if _, err := conn.Write(append(ack, raw...)); err != nil {
					t.Fatal(err)
				}
			})
			if got != 42 {
				t.Fatalf("invalid inbound frame = %d, want rejection (42)", got)
			}
		})
	}
}

func TestLinuxRuntimeRejectsRemoteMessageToCompletedActor(t *testing.T) {
	body := `    let child: actor = core.spawn("child")
    let waited: actor.wait_result = core.actor_wait(child)
    let result: actor.recv_result_i32 = core.recv_poll()
    if result.error == 0:
        return 92
    if core.actor_node_status(1) != 1:
        return 93
    return 42

func child() -> Int:
    return 0
`
	got := runNativeTransportTest(t, body, func(conn net.Conn) {
		frame := nativePayloadFrame(42)
		frame.ActorID = 1
		writeTestFrames(t, conn, helloAckFrame(1), frame)
	})
	if got != 42 {
		t.Fatalf("completed actor inbound = %d, want rejection (42)", got)
	}
}

func TestLinuxRuntimeRemoteMailboxAdmission(t *testing.T) {
	for _, initial := range []int{255, 256} {
		for _, inbound := range []bool{false, true} {
			t.Run(fmt.Sprintf("local=%d/remote=%v", initial, inbound), func(t *testing.T) {
				body := fmt.Sprintf(`    var i: Int = 0
    while i < %d:
        let sent: Int = core.send(core.self(), i)
        if sent != i:
            return 92
        i = i + 1
    let first: actor.recv_result_i32 = core.recv_poll()
    if first.error != 0:
        return 93
    let refill: Int = core.send(core.self(), 900)
    if refill == -2:
        return 77
    if refill != 900:
        return 94
    return 42
`, initial)
				got := runNativeTransportTest(t, body, func(conn net.Conn) {
					frames := []actorwire.Frame{helloAckFrame(1)}
					if inbound {
						frames = append(frames, nativePayloadFrame(42))
					}
					writeTestFrames(t, conn, frames...)
				})
				if got != 42 {
					t.Fatalf("refill after dequeue = %d, want success (42)", got)
				}
			})
		}
	}
}
