package actornet

import (
	"context"
	"errors"
	"net"
	"testing"
	"time"

	"tetra_language/compiler/actorwire"
)

func TestBrokerCloseClosesUnregisteredConnections(t *testing.T) {
	for _, partial := range []bool{false, true} {
		name := "idle"
		if partial {
			name = "partial-frame"
		}
		t.Run(name, func(t *testing.T) {
			broker, stop := startTestBroker(t, Config{})
			defer stop()
			conn := dialTestNode(t, broker.Addr())
			defer conn.Close()
			if partial {
				if _, err := conn.Write([]byte{1}); err != nil {
					t.Fatal(err)
				}
			}
			waitForBrokerReport(t, broker, func(r Report) bool {
				return r.AcceptedConnections == 1
			})
			done := make(chan error, 1)
			go func() { done <- broker.Close() }()
			select {
			case err := <-done:
				if err != nil {
					t.Fatal(err)
				}
			case <-time.After(time.Second):
				conn.Close()
				t.Fatal("Close waited for an unregistered client to disconnect")
			}
			broker.mu.Lock()
			remaining := len(broker.conns)
			broker.mu.Unlock()
			if remaining != 0 {
				t.Fatalf("tracked connections after Close = %d", remaining)
			}
		})
	}
}

func TestBrokerHandshakeDeadlineClosesIdleAndPartialClients(t *testing.T) {
	for _, partial := range []bool{false, true} {
		broker, stop := startTestBroker(t, Config{HandshakeTimeout: 50 * time.Millisecond})
		conn := dialTestNode(t, broker.Addr())
		if partial {
			if _, err := conn.Write([]byte{1}); err != nil {
				t.Fatal(err)
			}
		}
		if err := conn.SetReadDeadline(time.Now().Add(time.Second)); err != nil {
			t.Fatal(err)
		}
		var one [1]byte
		_, err := conn.Read(one[:])
		conn.Close()
		stop()
		var netErr net.Error
		if err == nil || (errors.As(err, &netErr) && netErr.Timeout()) {
			t.Fatalf("partial=%v: idle client was not disconnected: %v", partial, err)
		}
	}
}

func TestBrokerHandshakeDeadlineClearedAfterRegistration(t *testing.T) {
	broker, stop := startTestBroker(t, Config{HandshakeTimeout: 100 * time.Millisecond})
	defer stop()
	conn := dialTestNode(t, broker.Addr())
	defer conn.Close()
	writeTestFrame(t, conn, actorwire.Frame{
		Type: actorwire.FrameHello, SourceNodeID: 1, DestNodeID: 1,
	})
	if frame := readTestFrame(t, conn); frame.Type != actorwire.FrameHelloAck {
		t.Fatalf("hello reply = %+v", frame)
	}
	time.Sleep(150 * time.Millisecond)
	writeTestFrame(t, conn, actorwire.Frame{
		Type: actorwire.FrameSendTyped, SourceNodeID: 1, DestNodeID: 2,
	})
	if frame := readTestFrame(t, conn); frame.Type != actorwire.FrameNodeDown {
		t.Fatalf("post-handshake reply = %+v", frame)
	}
}

func TestBrokerRejectsConnectionTrackingAfterClose(t *testing.T) {
	broker, err := NewBroker(Config{})
	if err != nil {
		t.Fatal(err)
	}
	if err := broker.Close(); err != nil {
		t.Fatal(err)
	}
	server, client := net.Pipe()
	defer server.Close()
	defer client.Close()
	if broker.trackConnection(server) {
		t.Fatal("accepted a worker after shutdown")
	}
	if _, ok := broker.registerNode(1, server); ok {
		t.Fatal("registered a node after shutdown")
	}
	if err := broker.Serve(context.Background()); err != nil {
		t.Fatal(err)
	}
}

func TestBrokerRepeatedHelloDoesNotLeaveRegisteredNodes(t *testing.T) {
	broker, stop := startTestBroker(t, Config{})
	defer stop()
	conn := dialTestNode(t, broker.Addr())
	defer conn.Close()
	for _, id := range []uint16{1, 2} {
		writeTestFrame(t, conn, actorwire.Frame{
			Type: actorwire.FrameHello, SourceNodeID: id, DestNodeID: id,
		})
		frame := readTestFrame(t, conn)
		if id == 1 && frame.Type != actorwire.FrameHelloAck {
			t.Fatalf("first hello = %+v", frame)
		}
		if id == 2 && frame.Type != actorwire.FrameError {
			t.Fatalf("repeated hello = %+v", frame)
		}
	}
	waitForBrokerReport(t, broker, func(r Report) bool { return r.ConnectedNodes == 0 })
}
