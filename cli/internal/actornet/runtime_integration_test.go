//go:build linux

package actornet

import (
	"bufio"
	"bytes"
	"context"
	"crypto/tls"
	"errors"
	"io"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"syscall"
	"testing"
	"time"

	"tetra_language/compiler"
	"tetra_language/compiler/actorwire"
)

func combinedOutputContinuingEvidenceStops(command *exec.Cmd) ([]byte, error) {
	var output bytes.Buffer
	command.Stdout = &output
	command.Stderr = &output
	if err := command.Start(); err != nil {
		return nil, err
	}
	stop := make(chan struct{})
	done := make(chan struct{})
	go func() {
		defer close(done)
		ticker := time.NewTicker(5 * time.Millisecond)
		defer ticker.Stop()
		for {
			select {
			case <-ticker.C:
				_ = command.Process.Signal(syscall.SIGCONT)
			case <-stop:
				return
			}
		}
	}()
	err := command.Wait()
	close(stop)
	<-done
	return output.Bytes(), err
}

// The legacy native actor wire tests use a loopback-only adapter until the compiled runtime
// gains an authenticated node client. The broker itself never accepts plaintext.
func startNativeActorTestRelay(t *testing.T, brokerAddr string) string {
	t.Helper()
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	config := mustActorTestPKI(t).clientTLS(1)
	done := make(chan struct{})
	t.Cleanup(func() {
		_ = listener.Close()
		<-done
	})
	go func() {
		defer close(done)
		app, err := listener.Accept()
		if err != nil {
			return
		}
		defer app.Close()
		peer, err := tls.DialWithDialer(
			&net.Dialer{Timeout: time.Second}, "tcp", brokerAddr, config,
		)
		if err != nil {
			t.Errorf("connect test adapter to broker: %v", err)
			return
		}
		copied := make(chan struct{})
		go func() {
			defer close(copied)
			_, _ = io.Copy(app, peer)
			_ = app.Close()
		}()
		_, _ = io.Copy(peer, app)
		_ = peer.Close()
		<-copied
	}()
	return listener.Addr().String()
}

func TestNativeActorNodeAttachesThroughVerifiedPacketSocket(t *testing.T) {
	if runtime.GOARCH != "amd64" {
		t.Skip("linux/amd64 executable smoke only")
	}
	broker, stop := startTestBroker(t, Config{Addr: "127.0.0.1:0"})
	defer stop()
	pki := mustActorTestPKI(t)
	node, err := newNodeTLS(pki.clients[1], pki.roots, pki.crl, "127.0.0.1")
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	input, output := filepath.Join(dir, "main.tetra"), filepath.Join(dir, "node")
	if err := os.WriteFile(input, []byte(`
func main() -> Int
uses actors, io, runtime:
    if core.actor_node_connect(1, 0) != 0:
        return 17
    print("ready\n")
    let value = core.recv()
    let _response = core.send(core.sender(), value + 1)
    return 0
`), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := compiler.BuildFile(input, output, "linux-x64"); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 6*time.Second)
	defer cancel()
	result, err := combinedOutputContinuingEvidenceStops(exec.CommandContext(ctx, output))
	var exit *exec.ExitError
	if !errors.As(err, &exit) || exit.ExitCode() != 17 {
		t.Fatalf("expected rejection without the inherited socket: %v (%q)", err, result)
	}
	finished, diagnostics := startSecureNativeNode(t, ctx, output, node, broker)
	peer, err := newNodeTLS(pki.clients[2], pki.roots, pki.crl, "127.0.0.1")
	if err != nil {
		t.Fatal(err)
	}
	session, _, err := peer.dial(ctx, broker.Addr())
	if err != nil {
		t.Fatal(err)
	}
	defer session.Close()
	if err := session.SetDeadline(time.Now().Add(2 * time.Second)); err != nil {
		t.Fatal(err)
	}
	member, err := readFrame(session)
	if err != nil || member.Type != actorwire.FrameMemberUp || member.SourceNodeID != 1 ||
		len(member.Payload) != 1 || member.Payload[0] != 1 {
		t.Fatalf("broker membership = %#v (%v)", member, err)
	}
	if err := writeFrame(session, actorwire.Frame{
		Type: actorwire.FrameSendI32, SourceNodeID: 2, DestNodeID: 1, Payload: []int32{41},
		SequenceID: 1, Status: 0x10001,
	}); err != nil {
		t.Fatal(err)
	}
	reply, err := readFrame(session)
	if err != nil || reply.SourceNodeID != 1 || reply.DestNodeID != 2 ||
		reply.Type != actorwire.FrameSendI32 || len(reply.Payload) != 1 || reply.Payload[0] != 42 {
		t.Fatalf("native actor reply = %#v (%v)", reply, err)
	}
	if err := <-finished; err != nil {
		t.Fatalf("actor node: %v (%q)", err, diagnostics)
	}
	if got := broker.Report().AcceptedConnections; got != 2 {
		t.Fatalf("accepted broker sessions = %d, want 2", got)
	}
}

func TestNativeActorNodeObservesBrokerReconnect(t *testing.T) {
	if runtime.GOARCH != "amd64" {
		t.Skip("linux/amd64 executable smoke only")
	}
	broker, stop := startTestBroker(t, Config{Addr: "127.0.0.1:0"})
	defer stop()
	pki := mustActorTestPKI(t)
	node, err := newNodeTLS(pki.clients[1], pki.roots, pki.crl, "127.0.0.1")
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	input, output := filepath.Join(dir, "main.tetra"), filepath.Join(dir, "node")
	if err := os.WriteFile(input, []byte(`
func main() -> Int
uses actors, io, runtime:
    if core.actor_node_connect(1, 0) != 0:
        return 1
    print("ready\n")
    let deadline = core.deadline_ms(3000)
    var disconnected = false
    while core.time_now_ms() < deadline:
        let _slept = core.sleep_ms(10)
        let state = core.actor_node_status(1)
        if state == 1:
            disconnected = true
        if disconnected && state == 0:
            return 0
    return 2
`), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := compiler.BuildFile(input, output, "linux-x64"); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 6*time.Second)
	defer cancel()
	finished, diagnostics := startSecureNativeNode(t, ctx, output, node, broker)
	broker.mu.Lock()
	current := broker.nodes[1]
	broker.mu.Unlock()
	if current == nil {
		t.Fatal("authenticated node was not registered")
	}
	_ = current.conn.Close()
	if err := <-finished; err != nil {
		t.Fatalf("actor did not observe disconnection and reconnect: %v (%q)", err, diagnostics)
	}
	if got := broker.Report().AcceptedConnections; got != 2 {
		t.Fatalf("accepted broker sessions = %d, want one initial session and one reconnect", got)
	}
}

func TestNativeActorNodesSpawnExchangeAndObserveMembership(t *testing.T) {
	if runtime.GOARCH != "amd64" {
		t.Skip("linux/amd64 executable smoke only")
	}
	dir := t.TempDir()
	for _, name := range []string{"receiver", "sender"} {
		source := filepath.Join("..", "..", "..", "examples", "actors", "distributed", name+".tetra")
		if _, err := compiler.BuildFileWithStatsOpt(
			source, filepath.Join(dir, name), "linux-x64", compiler.BuildOptions{Jobs: 1},
		); err != nil {
			t.Fatalf("build %s: %v", name, err)
		}
	}
	broker, stop := startTestBroker(t, Config{Addr: "127.0.0.1:0"})
	defer stop()
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel()
	pki := mustActorTestPKI(t)
	start := func(id uint16, name string) (<-chan error, *bytes.Buffer) {
		node, err := newNodeTLS(pki.clients[id], pki.roots, pki.crl, "127.0.0.1")
		if err != nil {
			t.Fatal(err)
		}
		return startSecureNativeNode(t, ctx, filepath.Join(dir, name), node, broker)
	}
	received, receiverLog := start(2, "receiver")
	sent, senderLog := start(1, "sender")
	if err := <-sent; err != nil {
		t.Fatalf("sender: %v (%q)", err, senderLog)
	}
	if err := <-received; err != nil {
		t.Fatalf("receiver: %v (%q)", err, receiverLog)
	}
}

func startSecureNativeNode(
	t *testing.T, ctx context.Context, output string, node *NodeTLS, broker *Broker,
) (<-chan error, *bytes.Buffer) {
	t.Helper()
	child := exec.CommandContext(ctx, output)
	var diagnostics bytes.Buffer
	child.Stderr = &diagnostics
	stdout, err := child.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	finished := make(chan error, 1)
	go func() { finished <- RunNode(ctx, node, broker.Addr(), child) }()
	// RunNode can fail before Start, in which case it has no child to close stdout.
	ready := make(chan string, 1)
	go func() {
		line, _ := bufio.NewReader(stdout).ReadString('\n')
		ready <- line
	}()
	t.Cleanup(func() { _ = stdout.Close() })
	select {
	case line := <-ready:
		if line != "ready\n" {
			t.Fatalf("node readiness = %q", line)
		}
	case err := <-finished:
		t.Fatalf("node exited before readiness: %v (%q)", err, &diagnostics)
	case <-ctx.Done():
		t.Fatal(ctx.Err())
	}
	return finished, &diagnostics
}

func TestLinuxRuntimeConnectsToLoopbackBroker(t *testing.T) {
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("linux/amd64 executable smoke only")
	}

	broker, stop := startTestBroker(t, Config{Addr: "127.0.0.1:0"})
	defer stop()

	_, portRaw, err := net.SplitHostPort(startNativeActorTestRelay(t, broker.Addr()))
	if err != nil {
		t.Fatalf("split broker address: %v", err)
	}
	port, err := strconv.Atoi(portRaw)
	if err != nil {
		t.Fatalf("parse broker port: %v", err)
	}

	tmp := t.TempDir()
	srcPath := filepath.Join(tmp, "connect_broker.tetra")
	if err := os.WriteFile(srcPath, []byte(`
func main() -> Int
uses actors, runtime:
    let connected: Int = core.actor_node_connect(1, `+strconv.Itoa(port)+`)
    let status: Int = core.actor_node_status(1)
    return connected + status
`), 0o644); err != nil {
		t.Fatalf("write source: %v", err)
	}

	outPath := filepath.Join(tmp, "connect-broker")
	if _, err := compiler.BuildFileWithStatsOpt(
		srcPath,
		outPath,
		"linux-x64",
		compiler.BuildOptions{Jobs: 1},
	); err != nil {
		t.Fatalf("build linux runtime smoke: %v", err)
	}

	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, outPath)
	output, err := combinedOutputContinuingEvidenceStops(cmd)
	if ctx.Err() == context.DeadlineExceeded {
		t.Fatalf("runtime smoke timed out")
	}
	if err != nil {
		t.Fatalf("runtime smoke failed: %v output=%q", err, string(output))
	}
	if report := broker.Report(); report.AcceptedConnections != 1 {
		t.Fatalf("broker accepted connections = %d, want 1", report.AcceptedConnections)
	}
}

func TestLinuxRuntimeNodeConnectReturnsZeroWithRegisteredPeer(t *testing.T) {
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("linux/amd64 executable smoke only")
	}

	broker, stop := startTestBroker(t, Config{Addr: "127.0.0.1:0"})
	defer stop()

	_, portRaw, err := net.SplitHostPort(startNativeActorTestRelay(t, broker.Addr()))
	if err != nil {
		t.Fatalf("split broker address: %v", err)
	}
	port, err := strconv.Atoi(portRaw)
	if err != nil {
		t.Fatalf("parse broker port: %v", err)
	}

	peer := dialTestNode(t, broker.Addr(), 2)
	defer peer.Close()
	writeTestFrame(t, peer, actorwire.Frame{
		Type:         actorwire.FrameHello,
		SourceNodeID: 2,
		DestNodeID:   2,
	})
	if got := readTestFrame(t, peer); got.Type != actorwire.FrameHelloAck ||
		got.Status != actorwire.StatusOK {
		t.Fatalf("peer hello ack = %+v, want hello_ack ok", got)
	}

	tmp := t.TempDir()
	srcPath := filepath.Join(tmp, "connect_registered_peer.tetra")
	if err := os.WriteFile(srcPath, []byte(`
enum RemoteMsg:
    case ping(Int)

func worker() -> Int:
    return 0

func main() -> Int
uses actors, runtime:
    let connected: Int = core.actor_node_connect(1, `+strconv.Itoa(port)+`)
    return connected
`), 0o644); err != nil {
		t.Fatalf("write source: %v", err)
	}

	outPath := filepath.Join(tmp, "connect-registered-peer")
	if _, err := compiler.BuildFileWithStatsOpt(
		srcPath,
		outPath,
		"linux-x64",
		compiler.BuildOptions{Jobs: 1},
	); err != nil {
		t.Fatalf("build linux runtime smoke: %v", err)
	}

	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, outPath)
	output, err := combinedOutputContinuingEvidenceStops(cmd)
	if ctx.Err() == context.DeadlineExceeded {
		t.Fatalf("runtime smoke timed out")
	}
	if err != nil {
		t.Fatalf("runtime smoke failed: %v output=%q", err, string(output))
	}
}

func TestLinuxRuntimeConnectWritesHelloFrame(t *testing.T) {
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("linux/amd64 executable smoke only")
	}

	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen: %v", err)
	}
	defer listener.Close()

	_, portRaw, err := net.SplitHostPort(listener.Addr().String())
	if err != nil {
		t.Fatalf("split listener address: %v", err)
	}
	port, err := strconv.Atoi(portRaw)
	if err != nil {
		t.Fatalf("parse listener port: %v", err)
	}

	tmp := t.TempDir()
	srcPath := filepath.Join(tmp, "connect_raw.tetra")
	if err := os.WriteFile(srcPath, []byte(`
func main() -> Int
uses actors, runtime:
    return core.actor_node_connect(1, `+strconv.Itoa(port)+`)
`), 0o644); err != nil {
		t.Fatalf("write source: %v", err)
	}
	outPath := filepath.Join(tmp, "connect-raw")
	if _, err := compiler.BuildFileWithStatsOpt(
		srcPath,
		outPath,
		"linux-x64",
		compiler.BuildOptions{Jobs: 1},
	); err != nil {
		t.Fatalf("build linux runtime smoke: %v", err)
	}

	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, outPath)
	done := make(chan error, 1)
	go func() {
		output, err := combinedOutputContinuingEvidenceStops(cmd)
		if err != nil {
			done <- &runtimeSmokeError{err: err, output: string(output)}
			return
		}
		done <- nil
	}()

	conn, err := listener.Accept()
	if err != nil {
		t.Fatalf("accept: %v", err)
	}
	defer conn.Close()
	got := readTestFrame(t, conn)
	if got.Type != actorwire.FrameHello || got.SourceNodeID != 1 ||
		got.DestNodeID != 1 {
		t.Fatalf("hello frame = %+v, want hello from node 1", got)
	}
	writeTestFrame(t, conn, helloAckFrame(1))

	select {
	case err := <-done:
		if err != nil {
			t.Fatalf("runtime smoke failed: %v", err)
		}
	case <-ctx.Done():
		t.Fatalf("runtime smoke timed out")
	}
}

func TestLinuxRuntimeRoutesRemoteHandleSendToBroker(t *testing.T) {
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("linux/amd64 executable smoke only")
	}

	broker, stop := startTestBroker(t, Config{Addr: "127.0.0.1:0"})
	defer stop()

	_, portRaw, err := net.SplitHostPort(startNativeActorTestRelay(t, broker.Addr()))
	if err != nil {
		t.Fatalf("split broker address: %v", err)
	}
	port, err := strconv.Atoi(portRaw)
	if err != nil {
		t.Fatalf("parse broker port: %v", err)
	}
	peer := dialTestNode(t, broker.Addr(), 2)
	defer peer.Close()
	writeTestFrame(t, peer, actorwire.Frame{
		Type:         actorwire.FrameHello,
		SourceNodeID: 2,
		DestNodeID:   2,
	})
	if got := readTestFrame(t, peer); got.Type != actorwire.FrameHelloAck ||
		got.Status != actorwire.StatusOK {
		t.Fatalf("peer hello ack = %+v, want hello_ack ok", got)
	}

	tmp := t.TempDir()
	srcPath := filepath.Join(tmp, "remote_send_broker.tetra")
	if err := os.WriteFile(srcPath, []byte(`
func worker() -> Int:
    return 0

func main() -> Int
uses actors, runtime:
    let _connected: Int = core.actor_node_connect(1, `+strconv.Itoa(port)+`)
    let peer: actor = core.spawn_remote(2, "worker")
    let _sent: Int = core.send(peer, 7)
    let _tagged: Int = core.send_msg(peer, 8, 99)
    return 0
`), 0o644); err != nil {
		t.Fatalf("write source: %v", err)
	}

	outPath := filepath.Join(tmp, "remote-send-broker")
	if _, err := compiler.BuildFileWithStatsOpt(
		srcPath,
		outPath,
		"linux-x64",
		compiler.BuildOptions{Jobs: 1},
	); err != nil {
		t.Fatalf("build linux runtime smoke: %v", err)
	}

	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, outPath)
	done := make(chan error, 1)
	go func() {
		output, err := combinedOutputContinuingEvidenceStops(cmd)
		if err != nil {
			done <- &runtimeSmokeError{err: err, output: string(output)}
			return
		}
		done <- nil
	}()

	spawn := readTestFrame(t, peer)
	if spawn.Type != actorwire.FrameSpawnReq || spawn.SourceNodeID != 1 ||
		spawn.DestNodeID != 2 {
		t.Fatalf("spawn frame = %+v, want spawn_req from node 1 to node 2", spawn)
	}
	writeTestFrame(t, peer, spawnAckFrame(spawn, 3, 1, 1))

	sent := readTestFrame(t, peer)
	if sent.Type != actorwire.FrameSendI32 ||
		sent.SourceNodeID != 1 ||
		sent.DestNodeID != 2 ||
		sent.ActorID != 3 ||
		len(sent.Payload) != 1 ||
		sent.Payload[0] != 7 {
		t.Fatalf("send frame = %+v, want send_i32 7 to actor 3", sent)
	}
	tagged := readTestFrame(t, peer)
	if tagged.Type != actorwire.FrameSendMsg ||
		tagged.SourceNodeID != 1 ||
		tagged.DestNodeID != 2 ||
		tagged.ActorID != 3 ||
		tagged.Tag != 99 ||
		len(tagged.Payload) != 1 ||
		tagged.Payload[0] != 8 {
		t.Fatalf(
			"tagged frame = %+v, want send_msg tag 99 payload 8 to actor 3",
			tagged,
		)
	}

	select {
	case err := <-done:
		if err != nil {
			t.Fatalf("runtime smoke failed: %v", err)
		}
	case <-ctx.Done():
		t.Fatalf("runtime smoke timed out")
	}
	if report := broker.Report(); report.RoutedFrames < 3 {
		t.Fatalf("broker routed frames = %d, want at least 3", report.RoutedFrames)
	}
}

func TestLinuxRuntimeRoutesRemoteTypedSendToPeer(t *testing.T) {
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("linux/amd64 executable smoke only")
	}

	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen: %v", err)
	}
	defer listener.Close()

	_, portRaw, err := net.SplitHostPort(listener.Addr().String())
	if err != nil {
		t.Fatalf("split listener address: %v", err)
	}
	port, err := strconv.Atoi(portRaw)
	if err != nil {
		t.Fatalf("parse broker port: %v", err)
	}

	tmp := t.TempDir()
	srcPath := filepath.Join(tmp, "remote_typed_send_peer.tetra")
	if err := os.WriteFile(srcPath, []byte(`
enum RemoteMsg:
    case ping(Int)

func worker() -> Int:
    return 0

func main() -> Int
uses actors, runtime:
    let connected: Int = core.actor_node_connect(1, `+strconv.Itoa(port)+`)
    if connected != 0:
        return 10 + connected
    let peer: actor = core.spawn_remote(2, "worker")
    let typed: Int = core.send_typed(peer, RemoteMsg.ping(11))
    if typed == 0:
        return 0
    return 20 + typed
`), 0o644); err != nil {
		t.Fatalf("write source: %v", err)
	}

	outPath := filepath.Join(tmp, "remote-typed-send-peer")
	if _, err := compiler.BuildFileWithStatsOpt(
		srcPath,
		outPath,
		"linux-x64",
		compiler.BuildOptions{Jobs: 1},
	); err != nil {
		t.Fatalf("build linux runtime smoke: %v", err)
	}

	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, outPath)
	done := make(chan error, 1)
	go func() {
		output, err := combinedOutputContinuingEvidenceStops(cmd)
		if err != nil {
			done <- &runtimeSmokeError{err: err, output: string(output)}
			return
		}
		done <- nil
	}()

	conn, err := listener.Accept()
	if err != nil {
		t.Fatalf("accept: %v", err)
	}
	defer conn.Close()
	if got := readTestFrame(t, conn); got.Type != actorwire.FrameHello ||
		got.SourceNodeID != 1 {
		t.Fatalf("hello frame = %+v, want hello from node 1", got)
	}
	writeTestFrame(t, conn, helloAckFrame(1))
	spawn := readTestFrame(t, conn)
	if spawn.Type != actorwire.FrameSpawnReq || spawn.SourceNodeID != 1 ||
		spawn.DestNodeID != 2 {
		t.Fatalf("spawn frame = %+v, want spawn_req from node 1 to node 2", spawn)
	}
	writeTestFrame(t, conn, spawnAckFrame(spawn, 3, 1, 1))
	typed := readTestFrame(t, conn)
	if typed.Type != actorwire.FrameSendTyped ||
		typed.SourceNodeID != 1 ||
		typed.DestNodeID != 2 ||
		typed.ActorID == 0 ||
		typed.Tag != actorwire.TypedMessageTag("RemoteMsg", 0) ||
		len(typed.Payload) != 1 ||
		typed.Payload[0] != 11 {
		t.Fatalf("typed frame = %+v, want send_typed ping(11) to node 2", typed)
	}

	select {
	case err := <-done:
		if err != nil {
			t.Fatalf("runtime smoke failed: %v", err)
		}
	case <-ctx.Done():
		t.Fatalf("runtime smoke timed out")
	}
}

func TestLinuxRuntimePumpsRemoteSendIntoRecv(t *testing.T) {
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("linux/amd64 executable smoke only")
	}

	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen: %v", err)
	}
	defer listener.Close()

	_, portRaw, err := net.SplitHostPort(listener.Addr().String())
	if err != nil {
		t.Fatalf("split listener address: %v", err)
	}
	port, err := strconv.Atoi(portRaw)
	if err != nil {
		t.Fatalf("parse listener port: %v", err)
	}

	tmp := t.TempDir()
	srcPath := filepath.Join(tmp, "remote_recv.tetra")
	if err := os.WriteFile(srcPath, []byte(`
func main() -> Int
uses actors, runtime:
    let _connected: Int = core.actor_node_connect(1, `+strconv.Itoa(port)+`)
    let msg: Int = core.recv()
    if msg != 42:
        return 80 + msg
    return 42
`), 0o644); err != nil {
		t.Fatalf("write source: %v", err)
	}

	outPath := filepath.Join(tmp, "remote-recv")
	if _, err := compiler.BuildFileWithStatsOpt(
		srcPath,
		outPath,
		"linux-x64",
		compiler.BuildOptions{Jobs: 1},
	); err != nil {
		t.Fatalf("build linux runtime smoke: %v", err)
	}

	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, outPath)
	done := make(chan struct {
		exitCode int
		output   string
		err      error
	}, 1)
	go func() {
		output, err := combinedOutputContinuingEvidenceStops(cmd)
		result := struct {
			exitCode int
			output   string
			err      error
		}{output: string(output)}
		if err == nil {
			done <- result
			return
		}
		exitErr, ok := err.(*exec.ExitError)
		if !ok {
			result.err = err
			done <- result
			return
		}
		result.exitCode = exitErr.ExitCode()
		done <- result
	}()

	conn, err := listener.Accept()
	if err != nil {
		t.Fatalf("accept: %v", err)
	}
	defer conn.Close()
	if got := readTestFrame(t, conn); got.Type != actorwire.FrameHello ||
		got.SourceNodeID != 1 {
		t.Fatalf("hello frame = %+v, want hello from node 1", got)
	}
	writeTestFrames(t, conn,
		helloAckFrame(1),
		actorwire.Frame{
			Type:         actorwire.FrameSendI32,
			SourceNodeID: 2,
			DestNodeID:   1,
			SequenceID:   1,
			ActorID:      0,
			Payload:      []int32{42},
		},
	)

	select {
	case result := <-done:
		if result.err != nil {
			t.Fatalf("runtime smoke failed: %v output=%q", result.err, result.output)
		}
		if result.exitCode != 42 {
			t.Fatalf(
				"runtime smoke exit code = %d output=%q, want recv payload 42",
				result.exitCode,
				result.output,
			)
		}
	case <-ctx.Done():
		t.Fatalf("runtime smoke timed out")
	}
}

func TestLinuxRuntimePumpsRemoteTypedFrameIntoRecvMsg(t *testing.T) {
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("linux/amd64 executable smoke only")
	}

	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen: %v", err)
	}
	defer listener.Close()

	_, portRaw, err := net.SplitHostPort(listener.Addr().String())
	if err != nil {
		t.Fatalf("split listener address: %v", err)
	}
	port, err := strconv.Atoi(portRaw)
	if err != nil {
		t.Fatalf("parse listener port: %v", err)
	}

	tmp := t.TempDir()
	srcPath := filepath.Join(tmp, "remote_recv_typed_frame_msg.tetra")
	if err := os.WriteFile(srcPath, []byte(`
func main() -> Int
uses actors, runtime:
    let connected: Int = core.actor_node_connect(1, `+strconv.Itoa(port)+`)
    if connected != 0:
        return 10 + connected
    var raw: actor.msg = core.recv_msg()
    return raw.tag
`), 0o644); err != nil {
		t.Fatalf("write source: %v", err)
	}

	outPath := filepath.Join(tmp, "remote-recv-typed-frame-msg")
	if _, err := compiler.BuildFileWithStatsOpt(
		srcPath,
		outPath,
		"linux-x64",
		compiler.BuildOptions{Jobs: 1},
	); err != nil {
		t.Fatalf("build linux runtime smoke: %v", err)
	}

	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, outPath)
	done := make(chan struct {
		exitCode int
		output   string
		err      error
	}, 1)
	go func() {
		output, err := combinedOutputContinuingEvidenceStops(cmd)
		result := struct {
			exitCode int
			output   string
			err      error
		}{output: string(output)}
		if err == nil {
			done <- result
			return
		}
		exitErr, ok := err.(*exec.ExitError)
		if !ok {
			result.err = err
			done <- result
			return
		}
		result.exitCode = exitErr.ExitCode()
		done <- result
	}()

	conn, err := listener.Accept()
	if err != nil {
		t.Fatalf("accept: %v", err)
	}
	defer conn.Close()
	if got := readTestFrame(t, conn); got.Type != actorwire.FrameHello ||
		got.SourceNodeID != 1 {
		t.Fatalf("hello frame = %+v, want hello from node 1", got)
	}
	typedFrame := actorwire.Frame{
		Type:         actorwire.FrameSendTyped,
		SourceNodeID: 2,
		DestNodeID:   1,
		SequenceID:   1,
		ActorID:      0,
		Tag:          42,
		Payload:      []int32{7},
	}
	writeTestFrames(t, conn, helloAckFrame(1), typedFrame)

	select {
	case result := <-done:
		if result.err != nil {
			t.Fatalf("runtime smoke failed: %v output=%q", result.err, result.output)
		}
		if result.exitCode != 42 {
			t.Fatalf(
				"runtime smoke exit code = %d output=%q, want typed frame tag 42",
				result.exitCode,
				result.output,
			)
		}
	case <-ctx.Done():
		t.Fatalf("runtime smoke timed out")
	}
}

func TestLinuxRuntimePumpsRemoteTypedFrameIntoRecvTypedTagOnly(t *testing.T) {
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("linux/amd64 executable smoke only")
	}

	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen: %v", err)
	}
	defer listener.Close()

	_, portRaw, err := net.SplitHostPort(listener.Addr().String())
	if err != nil {
		t.Fatalf("split listener address: %v", err)
	}
	port, err := strconv.Atoi(portRaw)
	if err != nil {
		t.Fatalf("parse listener port: %v", err)
	}

	tmp := t.TempDir()
	srcPath := filepath.Join(tmp, "remote_recv_typed_frame_tag_only.tetra")
	if err := os.WriteFile(srcPath, []byte(`
enum RemoteMsg:
    case ping
    case reset

func main() -> Int
uses actors, runtime:
    let connected: Int = core.actor_node_connect(1, `+strconv.Itoa(port)+`)
    if connected != 0:
        return 10 + connected
    let msg: RemoteMsg = core.recv_typed<RemoteMsg>()
    match msg:
    case RemoteMsg.ping:
        return 42
    case RemoteMsg.reset:
        return 90
`), 0o644); err != nil {
		t.Fatalf("write source: %v", err)
	}

	outPath := filepath.Join(tmp, "remote-recv-typed-frame-tag-only")
	if _, err := compiler.BuildFileWithStatsOpt(
		srcPath,
		outPath,
		"linux-x64",
		compiler.BuildOptions{Jobs: 1},
	); err != nil {
		t.Fatalf("build linux runtime smoke: %v", err)
	}

	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, outPath)
	done := make(chan struct {
		exitCode int
		output   string
		err      error
	}, 1)
	go func() {
		output, err := combinedOutputContinuingEvidenceStops(cmd)
		result := struct {
			exitCode int
			output   string
			err      error
		}{output: string(output)}
		if err == nil {
			done <- result
			return
		}
		exitErr, ok := err.(*exec.ExitError)
		if !ok {
			result.err = err
			done <- result
			return
		}
		result.exitCode = exitErr.ExitCode()
		done <- result
	}()

	conn, err := listener.Accept()
	if err != nil {
		t.Fatalf("accept: %v", err)
	}
	defer conn.Close()
	if got := readTestFrame(t, conn); got.Type != actorwire.FrameHello ||
		got.SourceNodeID != 1 {
		t.Fatalf("hello frame = %+v, want hello from node 1", got)
	}
	writeTestFrames(t, conn,
		helloAckFrame(1),
		actorwire.Frame{
			Type:         actorwire.FrameSendTyped,
			SourceNodeID: 2,
			DestNodeID:   1,
			SequenceID:   1,
			ActorID:      0,
			Tag:          actorwire.TypedMessageTag("RemoteMsg", 0),
		},
	)

	select {
	case result := <-done:
		if result.err != nil {
			t.Fatalf("runtime smoke failed: %v output=%q", result.err, result.output)
		}
		if result.exitCode != 42 {
			t.Fatalf(
				"runtime smoke exit code = %d output=%q, want typed tag-only 42",
				result.exitCode,
				result.output,
			)
		}
	case <-ctx.Done():
		t.Fatalf("runtime smoke timed out")
	}
}

func TestLinuxRuntimePumpsRemoteTypedFrameIntoRecvTyped(t *testing.T) {
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("linux/amd64 executable smoke only")
	}

	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen: %v", err)
	}
	defer listener.Close()

	_, portRaw, err := net.SplitHostPort(listener.Addr().String())
	if err != nil {
		t.Fatalf("split listener address: %v", err)
	}
	port, err := strconv.Atoi(portRaw)
	if err != nil {
		t.Fatalf("parse listener port: %v", err)
	}

	tmp := t.TempDir()
	srcPath := filepath.Join(tmp, "remote_recv_typed_frame.tetra")
	if err := os.WriteFile(srcPath, []byte(`
enum RemoteMsg:
    case ping(Int, Int)
    case reset

func main() -> Int
uses actors, runtime:
    let connected: Int = core.actor_node_connect(1, `+strconv.Itoa(port)+`)
    if connected != 0:
        return 10 + connected
    let msg: RemoteMsg = core.recv_typed<RemoteMsg>()
    match msg:
    case RemoteMsg.ping(lhs, rhs):
        return lhs + rhs
    case RemoteMsg.reset:
        return 90
`), 0o644); err != nil {
		t.Fatalf("write source: %v", err)
	}

	outPath := filepath.Join(tmp, "remote-recv-typed-frame")
	if _, err := compiler.BuildFileWithStatsOpt(
		srcPath,
		outPath,
		"linux-x64",
		compiler.BuildOptions{Jobs: 1},
	); err != nil {
		t.Fatalf("build linux runtime smoke: %v", err)
	}

	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, outPath)
	done := make(chan struct {
		exitCode int
		output   string
		err      error
	}, 1)
	go func() {
		output, err := combinedOutputContinuingEvidenceStops(cmd)
		result := struct {
			exitCode int
			output   string
			err      error
		}{output: string(output)}
		if err == nil {
			done <- result
			return
		}
		exitErr, ok := err.(*exec.ExitError)
		if !ok {
			result.err = err
			done <- result
			return
		}
		result.exitCode = exitErr.ExitCode()
		done <- result
	}()

	conn, err := listener.Accept()
	if err != nil {
		t.Fatalf("accept: %v", err)
	}
	defer conn.Close()
	if got := readTestFrame(t, conn); got.Type != actorwire.FrameHello ||
		got.SourceNodeID != 1 {
		t.Fatalf("hello frame = %+v, want hello from node 1", got)
	}
	writeTestFrames(t, conn,
		helloAckFrame(1),
		actorwire.Frame{
			Type:         actorwire.FrameSendTyped,
			SourceNodeID: 2,
			DestNodeID:   1,
			SequenceID:   1,
			ActorID:      0,
			Tag:          actorwire.TypedMessageTag("RemoteMsg", 0),
			Payload:      []int32{20, 22},
		},
	)

	select {
	case result := <-done:
		if result.err != nil {
			t.Fatalf("runtime smoke failed: %v output=%q", result.err, result.output)
		}
		if result.exitCode != 42 {
			t.Fatalf(
				"runtime smoke exit code = %d output=%q, want typed payload sum 42",
				result.exitCode,
				result.output,
			)
		}
	case <-ctx.Done():
		t.Fatalf("runtime smoke timed out")
	}
}

func TestLinuxRuntimeRemoteReceivePreservesMailboxCount(t *testing.T) {
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("linux/amd64 executable smoke only")
	}

	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen: %v", err)
	}
	defer listener.Close()

	_, portRaw, err := net.SplitHostPort(listener.Addr().String())
	if err != nil {
		t.Fatalf("split listener address: %v", err)
	}
	port, err := strconv.Atoi(portRaw)
	if err != nil {
		t.Fatalf("parse listener port: %v", err)
	}

	tmp := t.TempDir()
	srcPath := filepath.Join(tmp, "remote_recv_preserves_mailbox_count.tetra")
	if err := os.WriteFile(srcPath, []byte(`
func main() -> Int
uses actors, runtime:
    let connected: Int = core.actor_node_connect(1, `+strconv.Itoa(port)+`)
    if connected != 0:
        return 10 + connected
    let msg: Int = core.recv()
    if msg != 42:
        return 20 + msg
    let ack: Int = core.send(core.self(), 7)
    if ack != 7:
        return 40
    let local: actor.recv_result_i32 = core.recv_poll()
    if local.error != 0:
        return 50 + local.error
    if local.value != 7:
        return 60 + local.value
    return 0
`), 0o644); err != nil {
		t.Fatalf("write source: %v", err)
	}

	outPath := filepath.Join(tmp, "remote-recv-preserves-mailbox-count")
	if _, err := compiler.BuildFileWithStatsOpt(
		srcPath,
		outPath,
		"linux-x64",
		compiler.BuildOptions{Jobs: 1},
	); err != nil {
		t.Fatalf("build linux runtime smoke: %v", err)
	}

	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, outPath)
	done := make(chan struct {
		exitCode int
		output   string
		err      error
	}, 1)
	go func() {
		output, err := combinedOutputContinuingEvidenceStops(cmd)
		result := struct {
			exitCode int
			output   string
			err      error
		}{output: string(output)}
		if err == nil {
			done <- result
			return
		}
		exitErr, ok := err.(*exec.ExitError)
		if !ok {
			result.err = err
			done <- result
			return
		}
		result.exitCode = exitErr.ExitCode()
		done <- result
	}()

	conn, err := listener.Accept()
	if err != nil {
		t.Fatalf("accept: %v", err)
	}
	defer conn.Close()
	if got := readTestFrame(t, conn); got.Type != actorwire.FrameHello ||
		got.SourceNodeID != 1 {
		t.Fatalf("hello frame = %+v, want hello from node 1", got)
	}
	writeTestFrames(t, conn,
		helloAckFrame(1),
		actorwire.Frame{
			Type:         actorwire.FrameSendI32,
			SourceNodeID: 2,
			DestNodeID:   1,
			SequenceID:   1,
			ActorID:      0,
			Payload:      []int32{42},
		},
	)

	select {
	case result := <-done:
		if result.err != nil {
			t.Fatalf("runtime smoke failed: %v output=%q", result.err, result.output)
		}
		if result.exitCode != 0 {
			t.Fatalf(
				"runtime smoke exit code = %d output=%q, want remote recv not to underflow mailbox count",
				result.exitCode,
				result.output,
			)
		}
	case <-ctx.Done():
		t.Fatalf("runtime smoke timed out")
	}
}

func TestLinuxRuntimeInboundOverflowSetsNodeDownStatus(t *testing.T) {
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("linux/amd64 executable smoke only")
	}

	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen: %v", err)
	}
	defer listener.Close()

	_, portRaw, err := net.SplitHostPort(listener.Addr().String())
	if err != nil {
		t.Fatalf("split listener address: %v", err)
	}
	port, err := strconv.Atoi(portRaw)
	if err != nil {
		t.Fatalf("parse listener port: %v", err)
	}

	tmp := t.TempDir()
	srcPath := filepath.Join(tmp, "remote_overflow_sets_node_down.tetra")
	if err := os.WriteFile(srcPath, []byte(`
val MAILBOX_CAPACITY: i32 = 256
val THIRD_ACTOR_LIVE_MESSAGES: i32 = 170

func sleeper() -> Int
uses runtime:
    let _sleep: Int = core.sleep_ms(100)
    return 0

func main() -> Int
uses actors, runtime:
    let connected: Int = core.actor_node_connect(1, `+strconv.Itoa(port)+`)
    if connected != 0:
        return 10 + connected
    let peer_a: actor = core.spawn("sleeper")
    let peer_b: actor = core.spawn("sleeper")
    let peer_c: actor = core.spawn("sleeper")

    var sent_a: Int = 0
    while sent_a < MAILBOX_CAPACITY:
        let ack_a: Int = core.send(peer_a, sent_a)
        if ack_a != sent_a:
            return 20
        sent_a = sent_a + 1

    var sent_b: Int = 0
    while sent_b < MAILBOX_CAPACITY:
        let ack_b: Int = core.send(peer_b, sent_b)
        if ack_b != sent_b:
            return 30
        sent_b = sent_b + 1

    var sent_c: Int = 0
    while sent_c < THIRD_ACTOR_LIVE_MESSAGES:
        let ack_c: Int = core.send(peer_c, sent_c)
        if ack_c != sent_c:
            return 40
        sent_c = sent_c + 1

    let result: actor.recv_result_i32 = core.recv_until(core.deadline_ms(1))
    if result.error != 2:
        return 50 + result.error
    let status: Int = core.actor_node_status(1)
    if status != 1:
        return 70 + status
    return 0
`), 0o644); err != nil {
		t.Fatalf("write source: %v", err)
	}

	outPath := filepath.Join(tmp, "remote-overflow-sets-node-down")
	if _, err := compiler.BuildFileWithStatsOpt(
		srcPath,
		outPath,
		"linux-x64",
		compiler.BuildOptions{Jobs: 1, ActorMailboxBytes: 64 * 1024, DeterministicClock: true},
	); err != nil {
		t.Fatalf("build linux runtime smoke: %v", err)
	}

	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, outPath)
	done := make(chan struct {
		exitCode int
		output   string
		err      error
	}, 1)
	go func() {
		output, err := combinedOutputContinuingEvidenceStops(cmd)
		result := struct {
			exitCode int
			output   string
			err      error
		}{output: string(output)}
		if err == nil {
			done <- result
			return
		}
		exitErr, ok := err.(*exec.ExitError)
		if !ok {
			result.err = err
			done <- result
			return
		}
		result.exitCode = exitErr.ExitCode()
		done <- result
	}()

	conn, err := listener.Accept()
	if err != nil {
		t.Fatalf("accept: %v", err)
	}
	defer conn.Close()
	if got := readTestFrame(t, conn); got.Type != actorwire.FrameHello ||
		got.SourceNodeID != 1 {
		t.Fatalf("hello frame = %+v, want hello from node 1", got)
	}
	writeTestFrames(t, conn,
		helloAckFrame(1),
		actorwire.Frame{
			Type:         actorwire.FrameSendI32,
			SourceNodeID: 2,
			DestNodeID:   1,
			SequenceID:   1,
			ActorID:      0,
			Payload:      []int32{42},
		},
	)

	select {
	case result := <-done:
		if result.err != nil {
			t.Fatalf("runtime smoke failed: %v output=%q", result.err, result.output)
		}
		if result.exitCode != 0 {
			t.Fatalf(
				"runtime smoke exit code = %d output=%q, want inbound overflow to surface as node-down status",
				result.exitCode,
				result.output,
			)
		}
	case <-ctx.Done():
		t.Fatalf("runtime smoke timed out")
	}
}

func TestLinuxRuntimePumpsNodeDownIntoNodeStatus(t *testing.T) {
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("linux/amd64 executable smoke only")
	}

	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen: %v", err)
	}
	defer listener.Close()

	_, portRaw, err := net.SplitHostPort(listener.Addr().String())
	if err != nil {
		t.Fatalf("split listener address: %v", err)
	}
	port, err := strconv.Atoi(portRaw)
	if err != nil {
		t.Fatalf("parse listener port: %v", err)
	}

	tmp := t.TempDir()
	srcPath := filepath.Join(tmp, "remote_node_down.tetra")
	if err := os.WriteFile(srcPath, []byte(`
func main() -> Int
uses actors, runtime:
    let connected: Int = core.actor_node_connect(1, `+strconv.Itoa(port)+`)
    if connected != 0:
        return 10 + connected
    let before: Int = core.actor_node_status(1)
    if before != 0:
        return 20 + before
    let msg: Int = core.recv()
    if msg != 7:
        return 40 + msg
    let _poll: actor.recv_result_i32 = core.recv_poll()
    let after: Int = core.actor_node_status(1)
    if after == 1:
        return 0
    return 30 + after
`), 0o644); err != nil {
		t.Fatalf("write source: %v", err)
	}

	outPath := filepath.Join(tmp, "remote-node-down")
	if _, err := compiler.BuildFileWithStatsOpt(
		srcPath,
		outPath,
		"linux-x64",
		compiler.BuildOptions{Jobs: 1},
	); err != nil {
		t.Fatalf("build linux runtime smoke: %v", err)
	}

	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, outPath)
	done := make(chan error, 1)
	go func() {
		output, err := combinedOutputContinuingEvidenceStops(cmd)
		if err != nil {
			done <- &runtimeSmokeError{err: err, output: string(output)}
			return
		}
		done <- nil
	}()

	conn, err := listener.Accept()
	if err != nil {
		t.Fatalf("accept: %v", err)
	}
	defer conn.Close()
	if got := readTestFrame(t, conn); got.Type != actorwire.FrameHello ||
		got.SourceNodeID != 1 {
		t.Fatalf("hello frame = %+v, want hello from node 1", got)
	}
	writeTestFrames(t, conn,
		helloAckFrame(1),
		actorwire.Frame{
			Type:         actorwire.FrameSendI32,
			SourceNodeID: 2,
			DestNodeID:   1,
			SequenceID:   1,
			Payload:      []int32{7},
		},
		actorwire.Frame{
			Type:         actorwire.FrameNodeDown,
			SourceNodeID: 2,
			DestNodeID:   1,
			SequenceID:   2,
			Status:       actorwire.StatusNodeUnavailable,
		},
	)

	select {
	case err := <-done:
		if err != nil {
			t.Fatalf("runtime smoke failed: %v", err)
		}
	case <-ctx.Done():
		t.Fatalf("runtime smoke timed out")
	}
}

type runtimeSmokeError struct {
	err    error
	output string
}

func (e *runtimeSmokeError) Error() string {
	return e.err.Error() + " output=" + strconv.Quote(e.output)
}

func helloAckFrame(nodeID uint16) actorwire.Frame {
	return actorwire.Frame{
		Type:         actorwire.FrameHelloAck,
		SourceNodeID: nodeID,
		DestNodeID:   nodeID,
		Status:       actorwire.StatusOK,
		Payload:      []int32{1},
	}
}

func spawnAckFrame(
	req actorwire.Frame,
	actorID, generation, nodeEpoch uint16,
) actorwire.Frame {
	return actorwire.Frame{
		Type:         actorwire.FrameSpawnAck,
		SourceNodeID: req.DestNodeID,
		DestNodeID:   req.SourceNodeID,
		SequenceID:   req.SequenceID,
		ActorID:      actorID,
		Status:       actorwire.StatusOK,
		Payload:      []int32{int32(generation), int32(nodeEpoch)},
	}
}

func writeTestFrames(t *testing.T, conn net.Conn, frames ...actorwire.Frame) {
	t.Helper()
	var data []byte
	for _, frame := range frames {
		encoded, err := actorwire.EncodeFrame(frame)
		if err != nil {
			t.Fatalf("encoding frame %+v: %v", frame, err)
		}
		data = append(data, encoded...)
	}
	if err := conn.SetWriteDeadline(time.Now().Add(2 * time.Second)); err != nil {
		t.Fatalf("setting write deadline: %v", err)
	}
	for len(data) > 0 {
		n, err := conn.Write(data)
		if err != nil {
			t.Fatalf("writing frames: %v", err)
		}
		data = data[n:]
	}
}
