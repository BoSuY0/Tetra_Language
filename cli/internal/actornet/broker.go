package actornet

import (
	"context"
	"crypto/tls"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"sort"
	"sync"
	"syscall"
	"time"

	"tetra_language/compiler/actorwire"
)

// LegacyBrokerRoleV1 prevents the loopback oracle from becoming a product broker.
const LegacyBrokerRoleV1 = "GO_DIAGNOSTIC_ONLY"

type Config struct {
	Addr       string
	ReportPath string
	TLS        *BrokerTLS
}

type Report struct {
	Runtime             string    `json:"runtime"`
	Transport           string    `json:"transport"`
	ListenAddr          string    `json:"listen_addr"`
	StartedAt           time.Time `json:"started_at"`
	StoppedAt           time.Time `json:"stopped_at,omitempty"`
	ConnectedNodes      int       `json:"connected_nodes"`
	AcceptedConnections int64     `json:"accepted_connections"`
	RoutedFrames        int64     `json:"routed_frames"`
	DroppedFrames       int64     `json:"dropped_frames"`
	DecodeErrors        int64     `json:"decode_errors"`
	LastError           string    `json:"last_error,omitempty"`
}

type Broker struct {
	cfg      Config
	listener net.Listener

	mu     sync.Mutex
	nodes  map[uint16]*nodeConn
	epochs [actorwire.MaxNodeID + 1]uint16
	// conns holds every accepted connection, whether or not it has finished a
	// handshake. Close needs the whole set: a client that never said hello is
	// absent from nodes, and Wait would sit on its worker until the peer
	// happened to disconnect.
	conns  map[net.Conn]struct{}
	report Report
	closed bool
	done   chan struct{}
	wg     sync.WaitGroup

	closeOnce sync.Once
	closeErr  error
}

type nodeConn struct {
	conn    net.Conn
	epoch   uint16
	relay   bool
	ready   bool // guarded by Broker.mu
	expires time.Time
	writeMu sync.Mutex
}

type Member struct {
	NodeID uint16
	Epoch  uint16
}

func NewBroker(cfg Config) (*Broker, error) {
	if cfg.TLS == nil || cfg.TLS.config == nil {
		return nil, errors.New("actor broker requires TLS 1.3 mutual authentication")
	}
	if cfg.Addr == "" {
		cfg.Addr = "127.0.0.1:0"
	}
	listener, err := net.Listen("tcp", cfg.Addr)
	if err != nil {
		return nil, err
	}
	return &Broker{
		cfg:      cfg,
		listener: listener,
		nodes:    make(map[uint16]*nodeConn),
		conns:    make(map[net.Conn]struct{}),
		done:     make(chan struct{}),
		report: Report{
			Runtime:    "actornet",
			Transport:  "mtls-tls13",
			ListenAddr: listener.Addr().String(),
			StartedAt:  time.Now().UTC(),
		},
	}, nil
}

func (b *Broker) Addr() string {
	return b.listener.Addr().String()
}

// ProductionEligibleV1 is always false. Production uses the native Rust broker.
func (b *Broker) ProductionEligibleV1() bool {
	return false
}

func (b *Broker) Serve(ctx context.Context) error {
	if ctx == nil {
		ctx = context.Background()
	}
	go func() {
		select {
		case <-ctx.Done():
			_ = b.Close()
		case <-b.done:
		}
	}()

	for {
		conn, err := b.listener.Accept()
		if err != nil {
			if b.isClosed() {
				if ctx.Err() != nil {
					return ctx.Err()
				}
				return nil
			}
			b.recordError(err)
			return err
		}
		if !b.trackConnection(conn) {
			_ = conn.Close()
			return ctx.Err()
		}
		go func() {
			defer b.wg.Done()
			defer b.untrackConnection(conn)
			b.handleConn(conn)
		}()
	}
}

func (b *Broker) Close() error {
	b.closeOnce.Do(func() {
		b.mu.Lock()
		if b.closed {
			b.mu.Unlock()
			return
		}
		b.closed = true
		if b.done != nil {
			close(b.done)
		}
		conns := make([]net.Conn, 0, len(b.conns))
		for conn := range b.conns {
			conns = append(conns, conn)
		}
		b.mu.Unlock()

		if err := b.listener.Close(); err != nil && b.closeErr == nil &&
			!errors.Is(err, net.ErrClosed) {
			b.closeErr = err
		}
		for _, conn := range conns {
			_ = conn.Close()
		}
		b.wg.Wait()

		b.mu.Lock()
		b.report.StoppedAt = time.Now().UTC()
		b.report.ConnectedNodes = len(b.nodes)
		if b.cfg.ReportPath != "" {
			b.closeErr = b.writeReportLocked()
		}
		b.mu.Unlock()
	})
	return b.closeErr
}

func (b *Broker) Report() Report {
	b.mu.Lock()
	defer b.mu.Unlock()
	report := b.report
	report.ConnectedNodes = b.connectedNodesLocked()
	return report
}

// Members returns the registered sessions in node order.
func (b *Broker) Members() []Member {
	b.mu.Lock()
	defer b.mu.Unlock()
	members := make([]Member, 0, len(b.nodes))
	for id, node := range b.nodes {
		if node.ready {
			members = append(members, Member{NodeID: id, Epoch: node.epoch})
		}
	}
	sort.Slice(members, func(i, j int) bool {
		return members[i].NodeID < members[j].NodeID
	})
	return members
}

func (b *Broker) handleConn(raw net.Conn) {
	defer raw.Close()
	const setupTimeout = 5 * time.Second
	if err := raw.SetDeadline(time.Now().Add(setupTimeout)); err != nil {
		return
	}
	var certifiedNode uint16
	var sessionExpiry time.Time
	config := b.cfg.TLS.config.Clone()
	config.VerifyConnection = func(state tls.ConnectionState) error {
		var err error
		certifiedNode, sessionExpiry, err = b.cfg.TLS.verifyPeer(state)
		return err
	}
	conn := tls.Server(raw, config)
	if err := conn.Handshake(); err != nil {
		if !isClosedConnError(err) {
			b.recordError(fmt.Errorf("actor broker mTLS: %w", err))
		}
		return
	}

	registered := false
	defer func() {
		if registered {
			b.unregisterNode(certifiedNode, conn)
		}
	}()
	for {
		frame, err := readFrame(conn)
		if err != nil {
			if !isClosedConnError(err) {
				b.recordError(err)
			}
			return
		}

		if frame.SourceNodeID != certifiedNode ||
			(!registered && frame.Type != actorwire.FrameHello) ||
			(registered && !actorwire.IsPeerFrame(frame.Type)) {
			b.rejectFrame(conn, certifiedNode, frame, actorwire.StatusDecodeError)
			return
		}
		if !registered {
			if frame.DestNodeID != certifiedNode {
				b.rejectFrame(conn, certifiedNode, frame, actorwire.StatusDecodeError)
				return
			}
			if err := conn.SetDeadline(sessionExpiry); err != nil {
				return
			}
			node, ok := b.registerNode(certifiedNode, conn, frame.Tag == actorwire.RelayHelloTag,
				sessionExpiry)
			if !ok {
				return
			}
			registered = true
			if err := b.welcomeNode(certifiedNode, node, actorwire.Frame{
				Type:         actorwire.FrameHelloAck,
				SourceNodeID: certifiedNode,
				DestNodeID:   certifiedNode,
				SequenceID:   frame.SequenceID,
				Status:       actorwire.StatusOK,
				Payload:      []int32{int32(node.epoch)},
			}); err != nil {
				return
			}
			continue
		}

		if err := b.routeFrame(frame, conn); err != nil {
			b.recordError(err)
		}
	}
}

func (b *Broker) registerNode(
	nodeID uint16, conn net.Conn, relay bool, expiry time.Time,
) (*nodeConn, bool) {
	b.mu.Lock()
	if b.closed {
		b.mu.Unlock()
		return nil, false
	}
	if existing := b.nodes[nodeID]; existing != nil && existing.conn != conn {
		b.report.DroppedFrames++
		b.mu.Unlock()
		reject := &nodeConn{conn: conn}
		_ = reject.write(actorwire.Frame{
			Type:         actorwire.FrameError,
			SourceNodeID: nodeID,
			DestNodeID:   nodeID,
			Status:       actorwire.StatusDuplicateNode,
		})
		_ = conn.Close()
		return nil, false
	}
	if b.epochs[nodeID] == ^uint16(0) {
		b.report.DroppedFrames++
		b.mu.Unlock()
		return nil, false
	}
	b.epochs[nodeID]++
	node := &nodeConn{conn: conn, epoch: b.epochs[nodeID], relay: relay, expires: expiry}
	b.nodes[nodeID] = node
	b.mu.Unlock()
	return node, true
}

func (b *Broker) connectedNodesLocked() int {
	var count int
	for _, node := range b.nodes {
		if node.ready {
			count++
		}
	}
	return count
}

func (b *Broker) peersLocked(except uint16) map[uint16]*nodeConn {
	peers := make(map[uint16]*nodeConn, len(b.nodes)-1)
	for id, node := range b.nodes {
		if id != except && node.ready {
			peers[id] = node
		}
	}
	return peers
}

func (b *Broker) welcomeNode(id uint16, node *nodeConn, welcome actorwire.Frame) error {
	// The node is routable before the welcome is visible to its client, but
	// every other writer must wait for the welcome to finish.
	node.writeMu.Lock()
	b.mu.Lock()
	node.ready = true
	peers := b.peersLocked(id)
	b.mu.Unlock()
	err := node.writeLocked(welcome)
	node.writeMu.Unlock()
	if err != nil {
		return err
	}
	for peerID, peer := range peers {
		if !peer.relay || !node.relay {
			continue
		}
		writeMembership(node, id, peerID, peer.epoch, actorwire.FrameMemberUp)
		writeMembership(peer, peerID, id, node.epoch, actorwire.FrameMemberUp)
	}
	return nil
}

func writeMembership(node *nodeConn, dest, source, epoch uint16, kind actorwire.FrameType) {
	if node.relay {
		if err := node.write(actorwire.Frame{
			Type: kind, SourceNodeID: source, DestNodeID: dest, Payload: []int32{int32(epoch)},
		}); err != nil {
			_ = node.conn.Close()
		}
	}
}

func (b *Broker) rejectFrame(
	conn net.Conn,
	nodeID uint16,
	frame actorwire.Frame,
	status int32,
) {
	b.mu.Lock()
	b.report.DroppedFrames++
	b.mu.Unlock()

	reject := &nodeConn{conn: conn}
	_ = reject.write(actorwire.Frame{
		Type:         actorwire.FrameError,
		SourceNodeID: nodeID,
		DestNodeID:   nodeID,
		SequenceID:   frame.SequenceID,
		ActorID:      frame.ActorID,
		Status:       status,
	})
	_ = conn.Close()
}

func (b *Broker) unregisterNode(nodeID uint16, conn net.Conn) {
	b.mu.Lock()
	node := b.nodes[nodeID]
	if node == nil || node.conn != conn {
		b.mu.Unlock()
		return
	}
	var peers map[uint16]*nodeConn
	if node.relay && node.ready && !b.closed {
		peers = b.peersLocked(nodeID)
	}
	delete(b.nodes, nodeID)
	b.mu.Unlock()
	for id, peer := range peers {
		writeMembership(peer, id, nodeID, node.epoch, actorwire.FrameMemberDown)
	}
}

func (b *Broker) routeFrame(frame actorwire.Frame, session net.Conn) error {
	b.mu.Lock()
	dest := b.nodes[frame.DestNodeID]
	source := b.nodes[frame.SourceNodeID]
	if source == nil || !source.ready || source.conn != session {
		b.report.DroppedFrames++
		b.mu.Unlock()
		return errors.New("actor frame arrived after its session closed")
	}
	if actorwire.IsMonitor(frame.Type) && !source.relay {
		b.report.DroppedFrames++
		b.mu.Unlock()
		return errors.New("actor monitor requires a verified relay")
	}
	checkEpoch := source.relay && actorwire.BindsPeerEpoch(frame.Type)
	if dest == nil || !dest.ready || dest.relay != source.relay ||
		(checkEpoch && uint16(uint32(frame.Status)>>16) != dest.epoch) {
		b.report.DroppedFrames++
		b.mu.Unlock()
		if source != nil {
			var kind int32
			if source.relay {
				kind = int32(frame.Type)
			}
			err := source.write(actorwire.Frame{
				Type:         actorwire.FrameNodeDown,
				SourceNodeID: frame.DestNodeID,
				DestNodeID:   frame.SourceNodeID,
				SequenceID:   frame.SequenceID,
				ActorID:      frame.ActorID,
				Tag:          kind,
				Status:       actorwire.StatusNodeUnavailable,
			})
			if b.handleClosedRouteWrite(frame.SourceNodeID, source.conn, err, false) {
				return nil
			}
			return err
		}
		return fmt.Errorf("actornet: destination node %d unavailable", frame.DestNodeID)
	}
	b.report.RoutedFrames++
	b.mu.Unlock()
	if checkEpoch {
		// Replace the checked target epoch with the authenticated sender
		// epoch. The target actor's generation stays in the low half.
		frame.Status = int32(uint32(source.epoch)<<16 | uint32(frame.Status)&0xffff)
	}
	if dest.relay && frame.Type == actorwire.FrameSpawnAck && len(frame.Payload) == 2 {
		frame.Payload[1] = int32(source.epoch)
	}
	if err := dest.write(frame); err != nil {
		b.rollbackRoutedFrame()
		if b.handleClosedRouteWrite(frame.DestNodeID, dest.conn, err, true) {
			return nil
		}
		return err
	}
	return nil
}

func (b *Broker) rollbackRoutedFrame() {
	b.mu.Lock()
	if b.report.RoutedFrames > 0 {
		b.report.RoutedFrames--
	}
	b.mu.Unlock()
}

func (b *Broker) handleClosedRouteWrite(
	nodeID uint16,
	conn net.Conn,
	err error,
	countDrop bool,
) bool {
	if err == nil || !isClosedConnError(err) {
		return false
	}
	b.mu.Lock()
	if countDrop {
		b.report.DroppedFrames++
	}
	b.mu.Unlock()
	_ = conn.Close()
	b.unregisterNode(nodeID, conn)
	return true
}

// trackConnection admits a worker for an accepted connection, or reports that
// the broker is closing. It answers under the same lock that sets the closed
// flag, so a connection accepted in the race with Close is refused rather than
// counted.
func (b *Broker) trackConnection(conn net.Conn) bool {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.closed {
		return false
	}
	// Serialize Add with Close's closed flag before it can call Wait.
	b.wg.Add(1)
	b.conns[conn] = struct{}{}
	b.report.AcceptedConnections++
	return true
}

func (b *Broker) untrackConnection(conn net.Conn) {
	b.mu.Lock()
	delete(b.conns, conn)
	b.mu.Unlock()
}

func (b *Broker) recordError(err error) {
	b.mu.Lock()
	if errors.Is(err, actorwire.ErrBadMagic) ||
		errors.Is(err, actorwire.ErrUnsupportedVersion) ||
		errors.Is(err, actorwire.ErrInvalidFrameType) ||
		errors.Is(err, actorwire.ErrInvalidNodeID) ||
		errors.Is(err, actorwire.ErrInvalidSlotCount) ||
		errors.Is(err, actorwire.ErrShortFrame) {
		b.report.DecodeErrors++
	}
	b.report.LastError = err.Error()
	b.mu.Unlock()
}

func (b *Broker) isClosed() bool {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.closed
}

func (b *Broker) writeReportLocked() error {
	raw, err := json.MarshalIndent(b.report, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(b.cfg.ReportPath, append(raw, '\n'), 0o644)
}

func (node *nodeConn) write(frame actorwire.Frame) error {
	node.writeMu.Lock()
	defer node.writeMu.Unlock()
	return node.writeLocked(frame)
}

func (node *nodeConn) writeLocked(frame actorwire.Frame) error {
	deadline := time.Now().Add(2 * time.Second)
	if !node.expires.IsZero() && node.expires.Before(deadline) {
		deadline = node.expires
	}
	if err := node.conn.SetWriteDeadline(deadline); err != nil {
		return err
	}
	return writeFrame(node.conn, frame)
}

func writeFrame(conn io.Writer, frame actorwire.Frame) error {
	data, err := actorwire.EncodeFrame(frame)
	if err != nil {
		return err
	}
	for len(data) > 0 {
		n, err := conn.Write(data)
		if err != nil {
			return err
		}
		if n == 0 {
			return io.ErrShortWrite
		}
		data = data[n:]
	}
	return nil
}

func readFrame(conn net.Conn) (actorwire.Frame, error) {
	data := make([]byte, actorwire.FrameSize)
	n, err := io.ReadFull(conn, data)
	if err != nil {
		if errors.Is(err, io.ErrUnexpectedEOF) || (errors.Is(err, io.EOF) && n > 0) {
			return actorwire.Frame{}, fmt.Errorf(
				"%w: got %d bytes, want %d",
				actorwire.ErrShortFrame,
				n,
				actorwire.FrameSize,
			)
		}
		return actorwire.Frame{}, err
	}
	return actorwire.DecodeFrame(data)
}

func isClosedConnError(err error) bool {
	return errors.Is(err, io.EOF) ||
		errors.Is(err, net.ErrClosed) ||
		errors.Is(err, io.ErrClosedPipe) ||
		errors.Is(err, io.ErrUnexpectedEOF) ||
		errors.Is(err, syscall.ECONNRESET)
}
