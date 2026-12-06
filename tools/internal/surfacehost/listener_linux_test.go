//go:build linux

package surfacehost

import (
	"context"
	"errors"
	"net"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestListenAndServeUnixRecordsPeerPID(t *testing.T) {
	socketPath := filepath.Join(shortSocketDir(t), "host.sock")
	backend := &recordingBackend{nextHandle: 11}
	reporting := NewReportingBackend(
		backend,
		"wayland",
		socketPath,
	)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	errCh := make(chan error, 1)
	go func() {
		errCh <- ListenAndServeUnix(ctx, socketPath, reporting)
	}()
	conn := dialSurfaceHostUnix(t, socketPath)
	if err := WriteRequest(conn, Request{
		Op:        OpOpen,
		RequestID: 1,
		Width:     320,
		Height:    200,
		Payload:   []byte("Counter"),
	}); err != nil {
		t.Fatalf("write open: %v", err)
	}
	if resp, err := ReadResponse(conn); err != nil || resp.Status != 0 {
		t.Fatalf("open response = %#v, %v", resp, err)
	}
	_ = conn.Close()
	cancel()
	if err := <-errCh; err != nil {
		t.Fatalf("ListenAndServeUnix: %v", err)
	}
	if len(backend.closeHandles) != 1 || backend.closeHandles[0] != 11 {
		t.Fatalf("closed surfaces after disconnect = %v, want [11]", backend.closeHandles)
	}
	if reporting.Snapshot().AppPID != os.Getpid() {
		t.Fatalf(
			"app_pid = %d, want current pid %d",
			reporting.Snapshot().AppPID,
			os.Getpid(),
		)
	}
}

func dialSurfaceHostUnix(t *testing.T, path string) *net.UnixConn {
	t.Helper()
	deadline := time.Now().Add(2 * time.Second)
	var lastErr error
	for time.Now().Before(deadline) {
		if info, err := os.Stat(path); err == nil && !info.IsDir() {
			conn, err := net.DialUnix(
				"unixpacket",
				nil,
				&net.UnixAddr{Name: path, Net: "unixpacket"},
			)
			if err == nil {
				return conn
			}
			lastErr = err
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatalf("timed out dialing Surface host socket %s: %v", path, lastErr)
	return nil
}

func TestSurfaceHostSocketRequiresPacketRecordsAndMatchingPeer(t *testing.T) {
	path := filepath.Join(shortSocketDir(t), "host.sock")
	addr := net.UnixAddr{Name: path, Net: "unixpacket"}
	listener, err := net.ListenUnix(addr.Net, &addr)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = listener.Close() })
	if stream, err := net.Dial("unix", path); err == nil {
		_ = stream.Close()
		t.Fatal("packet listener accepted a stream connection")
	}
	client := dialSurfaceHostUnix(t, path)
	t.Cleanup(func() { _ = client.Close() })
	server, err := listener.AcceptUnix()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = server.Close() })
	if _, err := authenticateUnixPeer(server, uint32(os.Geteuid())^1); err == nil {
		t.Fatal("peer accepted for the wrong user")
	}
	if _, err := client.Write(make([]byte, requestHeaderSize+1)); err != nil {
		t.Fatal(err)
	}
	if _, err := ReadRequest(server); !errors.Is(err, ErrInvalidRecord) {
		t.Fatalf("read truncated record: got %v, want %v", err, ErrInvalidRecord)
	}
}
