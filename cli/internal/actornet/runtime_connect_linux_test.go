package actornet

import (
	"net"
	"strconv"
	"syscall"
	"testing"
	"time"
)

func TestLinuxRuntimeConnectToFullAcceptQueueIsBounded(t *testing.T) {
	fd, err := syscall.Socket(syscall.AF_INET, syscall.SOCK_STREAM|syscall.SOCK_CLOEXEC, 0)
	if err != nil {
		t.Fatal(err)
	}
	defer syscall.Close(fd)
	if err := syscall.Bind(fd, &syscall.SockaddrInet4{Addr: [4]byte{127, 0, 0, 1}}); err != nil {
		t.Fatal(err)
	}
	if err := syscall.Listen(fd, 0); err != nil {
		t.Fatal(err)
	}
	addr, err := syscall.Getsockname(fd)
	if err != nil {
		t.Fatal(err)
	}
	port := addr.(*syscall.SockaddrInet4).Port
	// Linux admits one connection at backlog zero. Leave it unaccepted so that
	// the next connect cannot rely on an actively draining accept queue.
	endpoint := net.JoinHostPort("127.0.0.1", strconv.Itoa(port))
	queued, err := net.DialTimeout("tcp", endpoint, time.Second)
	if err != nil {
		t.Fatal(err)
	}
	defer queued.Close()
	body := "    let replacement: Int = core.actor_node_connect(1, " + strconv.Itoa(port) + ")\n" +
		"    if replacement != 1:\n        return 92\n" +
		"    if core.actor_node_status(1) != 0:\n        return 93\n" +
		"    return 42\n"
	got := runNativeTransportTest(t, body, func(conn net.Conn) {
		writeTestFrame(t, conn, helloAckFrame(1))
	})
	if got != 42 {
		t.Fatalf("full accept queue: exit=%d, want bounded failure preserving old connection (42)", got)
	}
}
