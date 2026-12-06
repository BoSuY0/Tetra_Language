package actornet

import (
	"context"
	"net"
	"testing"
	"time"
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
			conn := dialTestNode(t, broker.Addr(), 1)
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

func TestBrokerRejectsConnectionTrackingAfterClose(t *testing.T) {
	broker, err := NewBroker(Config{TLS: mustActorTestPKI(t).broker})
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
	if _, ok := broker.registerNode(1, server, false, time.Time{}); ok {
		t.Fatal("registered a node after shutdown")
	}
	if err := broker.Serve(context.Background()); err != nil {
		t.Fatal(err)
	}
}
