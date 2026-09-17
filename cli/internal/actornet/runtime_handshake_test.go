package actornet

import (
	"encoding/binary"
	"io"
	"net"
	"strconv"
	"strings"
	"testing"
	"time"

	"tetra_language/compiler/actorwire"
)

func TestLinuxRuntimeReceivesFragmentedHelloAck(t *testing.T) {
	for _, split := range []int{1, 5, 28, actorwire.FrameSize - 1} {
		t.Run(strconv.Itoa(split), func(t *testing.T) {
			got := runNativeTransportTest(t, "    return 42\n", func(conn net.Conn) {
				raw, err := actorwire.EncodeFrame(helloAckFrame(1))
				if err != nil {
					t.Fatal(err)
				}
				if _, err := conn.Write(raw[:split]); err != nil {
					t.Fatal(err)
				}
				time.Sleep(50 * time.Millisecond)
				if _, err := conn.Write(raw[split:]); err != nil {
					t.Fatal(err)
				}
			})
			if got != 42 {
				t.Fatalf("HELLO_ACK split %d: exit=%d, want 42", split, got)
			}
		})
	}
}

func TestLinuxRuntimeRejectsMalformedHelloAck(t *testing.T) {
	for _, tc := range []struct {
		name   string
		offset int
		value  uint16
	}{
		{"version", actorwire.FrameVersionOffset, 2},
		{"source", actorwire.FrameSourceNodeOffset, 2},
		{"destination", actorwire.FrameDestNodeOffset, 2},
		{"missing_epoch_slot", actorwire.FrameSlotCountOffset, 0},
		{"excess_slots", actorwire.FrameSlotCountOffset, 9},
		{"zero_epoch", actorwire.FramePayloadOffset, 0},
		{"epoch_above_uint16", actorwire.FramePayloadOffset + 2, 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got := runNativeTransportTest(t, "    return 42\n", func(conn net.Conn) {
				raw, err := actorwire.EncodeFrame(helloAckFrame(1))
				if err != nil {
					t.Fatal(err)
				}
				binary.LittleEndian.PutUint16(raw[tc.offset:], tc.value)
				if _, err := conn.Write(raw); err != nil {
					t.Fatal(err)
				}
			})
			if got != 91 {
				t.Fatalf("malformed HELLO_ACK accepted: exit=%d, want connect failure (91)", got)
			}
		})
	}
}

func TestLinuxRuntimeHelloAckHasBoundedWait(t *testing.T) {
	got := runNativeTransportTest(t, "    return 42\n", func(conn net.Conn) {
		started := time.Now()
		var b [1]byte
		n, err := conn.Read(b[:])
		if n != 0 || err != io.EOF {
			t.Fatalf("silent handshake was not closed by runtime: n=%d err=%v", n, err)
		}
		if elapsed := time.Since(started); elapsed > 7*time.Second {
			t.Fatalf("handshake wait took %s, want bounded 5s deadline", elapsed)
		}
	})
	if got != 91 {
		t.Fatalf("silent handshake exit=%d, want connect failure (91)", got)
	}
}

func TestLinuxRuntimePartialHelloAckDoesNotRestartDeadline(t *testing.T) {
	got := runNativeTransportTest(t, "    return 42\n", func(conn net.Conn) {
		raw, err := actorwire.EncodeFrame(helloAckFrame(1))
		if err != nil {
			t.Fatal(err)
		}
		started := time.Now()
		if _, err := conn.Write(raw[:1]); err != nil {
			t.Fatal(err)
		}
		time.Sleep(2 * time.Second)
		if _, err := conn.Write(raw[1:2]); err != nil {
			t.Fatal(err)
		}
		// A fresh 5s timeout after the second byte would run past this bound.
		if err := conn.SetReadDeadline(started.Add(6500 * time.Millisecond)); err != nil {
			t.Fatal(err)
		}
		var b [1]byte
		if n, err := conn.Read(b[:]); n != 0 || err != io.EOF {
			t.Fatalf("partial progress extended the handshake deadline: n=%d err=%v", n, err)
		}
	})
	if got != 91 {
		t.Fatalf("partial HELLO_ACK exit=%d, want bounded connect failure (91)", got)
	}
}

func TestLinuxRuntimeReceivesFragmentedSpawnAck(t *testing.T) {
	body := `    let peer: actor = core.spawn_remote(2, "worker")
    let result: Int = core.send(peer, 42)
    return result

func worker() -> Int:
    return 0
`
	got := runNativeTransportTest(t, body, func(conn net.Conn) {
		writeTestFrame(t, conn, helloAckFrame(1))
		spawn := readTestFrame(t, conn)
		if spawn.Type != actorwire.FrameSpawnReq {
			t.Fatalf("expected spawn request, got %+v", spawn)
		}
		raw, err := actorwire.EncodeFrame(spawnAckFrame(spawn, 3, 1, 1))
		if err != nil {
			t.Fatal(err)
		}
		if _, err := conn.Write(raw[:5]); err != nil {
			t.Fatal(err)
		}
		time.Sleep(50 * time.Millisecond)
		if _, err := conn.Write(raw[5:]); err != nil {
			t.Fatal(err)
		}
		// A failed native spawn closes/exits instead of producing this frame.
		sent := readTestFrame(t, conn)
		if sent.Type != actorwire.FrameSendI32 || sent.Payload[0] != 42 {
			t.Fatalf("post-spawn send = %+v", sent)
		}
	})
	if got != 42 {
		t.Fatalf("fragmented SPAWN_ACK exit=%d, want 42", got)
	}
}

func TestLinuxRuntimeRemoteSendFailureDoesNotSignalOrReuseStream(t *testing.T) {
	for _, send := range []string{
		"core.send(peer, 42)", "core.send_msg(peer, 42, 7)",
		"core.send_typed(peer, Packet.value(42))",
	} {
		t.Run(send, func(t *testing.T) {
			body := `    let peer: actor = core.spawn_remote(2, "worker")
    var i: Int = 0
    var failures: Int = 0
    while i < 100000:
        let result: Int = SEND
        if result == -1:
            failures = failures + 1
        if failures == 3:
            if core.actor_node_status(1) != 1:
                return 93
            return 42
        i = i + 1
    return 92

func worker() -> Int:
    return 0
`
			body = strings.ReplaceAll(body, "SEND", send)
			preamble := "enum Packet:\n    case value(Int)\n"
			got := runNativeTransportProgramTest(t, preamble, body, func(conn net.Conn) {
				writeTestFrame(t, conn, helloAckFrame(1))
				spawn := readTestFrame(t, conn)
				writeTestFrame(t, conn, spawnAckFrame(spawn, 3, 1, 1))
				_ = readTestFrame(t, conn) // native sender has acquired the valid handle
				tcp := conn.(*net.TCPConn)
				if err := tcp.SetLinger(0); err != nil {
					t.Fatal(err)
				}
				if err := tcp.Close(); err != nil {
					t.Fatal(err)
				}
			})
			if got != 42 {
				t.Fatalf("closed-stream sends exit=%d, want checked failures (42)", got)
			}
		})
	}
}

func TestLinuxRuntimeSlowReaderBoundsOutboundWait(t *testing.T) {
	body := `    let peer: actor = core.spawn_remote(2, "worker")
    var i: Int = 0
    while i < 1000000:
        let result: Int = core.send(peer, 42)
        if result == -1:
            if core.actor_node_status(1) != 1:
                return 93
            return 42
        i = i + 1
    return 92

func worker() -> Int:
    return 0
`
	got := runNativeTransportTest(t, body, func(conn net.Conn) {
		if err := conn.(*net.TCPConn).SetReadBuffer(1024); err != nil {
			t.Fatal(err)
		}
		writeTestFrame(t, conn, helloAckFrame(1))
		spawn := readTestFrame(t, conn)
		writeTestFrame(t, conn, spawnAckFrame(spawn, 3, 1, 1))
		// Keep the connection open but never drain application frames.
	})
	if got != 42 {
		t.Fatalf("slow-reader send exit=%d, want bounded failure (42)", got)
	}
}

func TestLinuxRuntimeConnectionReplacementIsTransactional(t *testing.T) {
	for _, valid := range []bool{true, false} {
		t.Run(strconv.FormatBool(valid), func(t *testing.T) {
			second, err := net.ListenTCP("tcp", &net.TCPAddr{IP: net.IPv4(127, 0, 0, 1)})
			if err != nil {
				t.Fatal(err)
			}
			defer second.Close()
			port := second.Addr().(*net.TCPAddr).Port
			expected := "0"
			if !valid {
				expected = "1"
			}
			body := `    let partial: actor.recv_result_i32 = core.recv_poll()
    if partial.error == 0:
        return 92
    let replacement: Int = core.actor_node_connect(1, PORT)
    if replacement != EXPECTED:
        return 93
    if core.actor_node_status(1) != 0:
        return 94
    return core.recv()
`
			body = strings.ReplaceAll(body, "PORT", strconv.Itoa(port))
			body = strings.ReplaceAll(body, "EXPECTED", expected)
			got := runNativeTransportTest(t, body, func(first net.Conn) {
				ack, err := actorwire.EncodeFrame(helloAckFrame(1))
				if err != nil {
					t.Fatal(err)
				}
				raw, err := actorwire.EncodeFrame(nativePayloadFrame(42))
				if err != nil {
					t.Fatal(err)
				}
				if _, err := first.Write(append(ack, raw[:5]...)); err != nil {
					t.Fatal(err)
				}
				if err := second.SetDeadline(time.Now().Add(2 * time.Second)); err != nil {
					t.Fatal(err)
				}
				next, err := second.AcceptTCP()
				if err != nil {
					t.Fatal(err)
				}
				defer next.Close()
				_ = readTestFrame(t, next)
				reply := helloAckFrame(1)
				closed, retained := first, net.Conn(next)
				payload := raw
				if !valid {
					reply.Payload = []int32{0} // invalid epoch must not publish the fd
					closed, retained = next, first
					payload = raw[5:] // failed replacement preserves the old prefix
				}
				writeTestFrame(t, next, reply)
				if err := closed.SetReadDeadline(time.Now().Add(2 * time.Second)); err != nil {
					t.Fatal(err)
				}
				var b [1]byte
				if n, err := closed.Read(b[:]); n != 0 || err != io.EOF {
					t.Fatalf("replaced/rejected connection still open: n=%d err=%v", n, err)
				}
				if _, err := retained.Write(payload); err != nil {
					t.Fatal(err)
				}
			})
			if got != 42 {
				t.Fatalf("connection replacement valid=%v: exit=%d, want 42", valid, got)
			}
		})
	}
}
