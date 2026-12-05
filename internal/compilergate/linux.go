//go:build linux && amd64

package compilergate

import (
	"context"
	"crypto/rand"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"sort"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"
	"unsafe"

	"tetra_language/internal/strictjson"
)

const (
	peerPIDFD   = 77
	wireTimeout = 3 * time.Second
)

type message struct {
	Kind  string `json:"kind"`
	Token string `json:"token,omitempty"`
	Hook  string `json:"hook,omitempty"`
}

type session struct {
	event          Event
	pidfd          int
	replayLifetime *os.File
}

type Broker struct {
	listener        *net.UnixListener
	binding         string
	token           string
	authorize       func(Peer, string) (string, error)
	authorizeReplay ReplayAuthorizer
	reconcile       func(Ledger) error
	slots           chan struct{}
	stopped         chan struct{}

	mu        sync.Mutex
	closing   bool
	conns     map[*net.UnixConn]struct{}
	live      map[int]session
	replayIDs map[string]bool
	next      int
	ledger    Ledger
	wg        sync.WaitGroup
	once      sync.Once
}

func New(cfg Config) (*Broker, error) {
	if cfg.Limit < 1 || cfg.Limit > MaxActive || cfg.Authorize == nil || cfg.Reconcile == nil {
		return nil, errors.New("compiler gate needs 1–4 permits, authorization and reconciliation")
	}
	var random [48]byte
	if _, err := rand.Read(random[:]); err != nil {
		return nil, err
	}
	run, token := hex.EncodeToString(random[:16]), hex.EncodeToString(random[16:])
	listener, err := net.ListenUnix("unix", &net.UnixAddr{Name: address(run), Net: "unix"})
	if err != nil {
		return nil, err
	}
	b := &Broker{
		listener: listener, token: token, authorize: cfg.Authorize,
		authorizeReplay: cfg.AuthorizeReplay,
		reconcile:       cfg.Reconcile,
		binding:         fmt.Sprintf("%d:%s:%s", os.Getpid(), run, token),
		slots:           make(chan struct{}, cfg.Limit), stopped: make(chan struct{}),
		conns: make(map[*net.UnixConn]struct{}), live: make(map[int]session),
		replayIDs: make(map[string]bool),
		ledger:    Ledger{Schema: Schema, Run: run, Limit: cfg.Limit, Events: []Event{}},
	}
	b.wg.Add(1)
	go b.serve()
	return b, nil
}

func address(run string) string { return "@tetra-compiler-gate-" + run }

func (b *Broker) Binding() string { return b.binding }

func (b *Broker) serve() {
	defer b.wg.Done()
	for {
		conn, err := b.listener.AcceptUnix()
		b.mu.Lock()
		if err != nil {
			if !b.closing {
				b.faultLocked("accept failed")
			}
			b.mu.Unlock()
			return
		}
		if b.closing {
			b.mu.Unlock()
			_ = conn.Close()
			return
		}
		b.conns[conn] = struct{}{}
		b.wg.Add(1)
		b.mu.Unlock()
		go func() {
			defer b.wg.Done()
			defer conn.Close()
			b.handle(conn)
			b.mu.Lock()
			delete(b.conns, conn)
			b.mu.Unlock()
		}()
	}
}

func decoder(conn *net.UnixConn) *strictjson.Stream {
	return strictjson.NewStream(io.LimitReader(conn, 4096), strictjson.Limits{MaxInputBytes: 4096})
}

func send(conn *net.UnixConn, m message) error {
	if err := conn.SetWriteDeadline(time.Now().Add(wireTimeout)); err != nil {
		return err
	}
	return json.NewEncoder(conn).Encode(m)
}

func (b *Broker) handle(conn *net.UnixConn) {
	_ = conn.SetReadDeadline(time.Now().Add(wireTimeout))
	d := decoder(conn)
	var hello message
	if d.Decode(&hello) != nil ||
		subtle.ConstantTimeCompare([]byte(hello.Token), []byte(b.token)) != 1 {
		return
	}
	cred, fd, err := credentials(conn, true)
	if fd >= 0 {
		defer func() {
			if fd >= 0 {
				_ = syscall.Close(fd)
			}
		}()
	}
	if err != nil || cred.Pid <= 0 || cred.Uid != uint32(os.Geteuid()) ||
		hello.Kind != "begin" || !identifier(hello.Hook) {
		b.fault("could not authenticate compiler peer")
		return
	}
	participant, err := b.authorize(Peer{PID: int(cred.Pid), UID: cred.Uid}, hello.Hook)
	dead, proofErr := exited(fd)
	if err != nil || !identifier(participant) || proofErr != nil || dead {
		b.fault("compiler participant not authorized or not live")
		return
	}
	_ = conn.SetReadDeadline(time.Time{})
	terminal := make(chan message, 1)
	go func() {
		var m message
		if d.Decode(&m) != nil || m.Token != "" || m.Hook != "" {
			m.Kind = ""
		}
		terminal <- m
	}()
	select {
	case <-b.stopped:
		return
	case m := <-terminal:
		if m.Kind == "cancel" {
			_ = send(conn, message{Kind: "canceled"})
		} else {
			b.fault("compiler request lost before grant")
		}
		return
	case b.slots <- struct{}{}:
	}
	b.mu.Lock()
	if b.closing || b.ledger.Fault != "" {
		<-b.slots
		b.mu.Unlock()
		return
	}
	b.next++
	id := b.next
	e := Event{Lease: id, PID: int(cred.Pid), Participant: participant, Hook: hello.Hook}
	b.live[id] = session{event: e, pidfd: fd}
	if len(b.live) > b.ledger.HighWater {
		b.ledger.HighWater = len(b.live)
	}
	b.recordLocked(e, "begin", "")
	b.mu.Unlock()

	_ = send(conn, message{Kind: "granted"})
	switch (<-terminal).Kind {
	case "end":
		b.mu.Lock()
		b.releaseLocked(id, "end", "")
		b.mu.Unlock()
		if err := send(conn, message{Kind: "done"}); err != nil {
			b.fault("compiler completion acknowledgement failed")
		}
	case "cancel":
		b.mu.Lock()
		b.releaseLocked(id, "abort", "canceled-before-work")
		b.mu.Unlock()
		_ = send(conn, message{Kind: "canceled"})
	case "abort":
		b.mu.Lock()
		b.releaseLocked(id, "abort", "compiler-aborted")
		b.faultLocked("compiler transaction aborted")
		b.mu.Unlock()
		_ = send(conn, message{Kind: "done"})
	default:
		b.mu.Lock()
		b.faultLocked("active compiler disconnected without completion")
		if dead, err := exited(fd); err == nil && dead {
			b.releaseLocked(id, "abort", "peer-exited")
		} else {
			fd = -1
		}
		b.mu.Unlock()
	}
}

func identifier(s string) bool {
	if len(s) == 0 || len(s) > 100 {
		return false
	}
	for _, c := range s {
		if !(c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' ||
			c >= '0' && c <= '9' || c == '.' || c == '_' || c == '-') {
			return false
		}
	}
	return true
}

func (b *Broker) recordLocked(e Event, kind, reason string) {
	b.ledger.Active = len(b.live)
	e.Kind, e.Sequence, e.Active = kind, len(b.ledger.Events)+1, b.ledger.Active
	e.Reason = reason
	b.ledger.Events = append(b.ledger.Events, e)
}

func (b *Broker) releaseLocked(id int, kind, reason string) {
	live := b.live[id]
	delete(b.live, id)
	if live.replayLifetime != nil {
		_ = live.replayLifetime.Close()
	}
	<-b.slots
	b.recordLocked(live.event, kind, reason)
}

func (b *Broker) fault(reason string) {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.faultLocked(reason)
}

func (b *Broker) faultLocked(reason string) {
	if b.ledger.Fault == "" {
		b.ledger.Fault = reason
		if !b.closing {
			close(b.stopped)
		}
	}
}

func (b *Broker) Close() (Ledger, error) {
	b.once.Do(func() {
		b.mu.Lock()
		b.closing = true
		if b.ledger.Fault == "" {
			close(b.stopped)
		}
		if len(b.live) != 0 {
			b.faultLocked("compiler transactions still active at close")
		}
		_ = b.listener.Close()
		for conn := range b.conns {
			_ = conn.Close()
		}
		b.mu.Unlock()
		b.wg.Wait()
		ids := make([]int, 0, len(b.live))
		for id := range b.live {
			ids = append(ids, id)
		}
		sort.Ints(ids)
		for _, id := range ids {
			live := b.live[id]
			if dead, err := exited(live.pidfd); err == nil && dead {
				b.releaseLocked(id, "abort", "peer-exited")
			}
			if live.replayLifetime == nil {
				_ = syscall.Close(live.pidfd)
			} else if _, active := b.live[id]; active {
				_ = live.replayLifetime.Close()
			}
		}
		if b.ledger.Fault == "" {
			snapshot := b.ledger
			snapshot.Events = append([]Event{}, b.ledger.Events...)
			if len(snapshot.Events) == 0 || b.reconcile(snapshot) != nil {
				b.faultLocked("compiler transaction coverage not reconciled")
			} else {
				b.ledger.Reconciled = true
			}
		}
	})
	ledger := b.ledger
	ledger.Events = append([]Event{}, ledger.Events...)
	if ledger.Fault != "" || ledger.Active != 0 {
		return ledger, fmt.Errorf("compiler gate not clean: %s (%d live)", ledger.Fault, ledger.Active)
	}
	return ledger, nil
}

func acquire(ctx context.Context, binding, hook string) (*Lease, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	parts := strings.SplitN(binding, ":", 4)
	if len(parts) != 3 || !hexSize(parts[1], 16) || !hexSize(parts[2], 32) || !identifier(hook) {
		return nil, errors.New("invalid compiler gate binding or hook")
	}
	pid, err := strconv.Atoi(parts[0])
	if err != nil || pid < 1 {
		return nil, errors.New("invalid compiler gate broker PID")
	}
	dialCtx, stop := context.WithTimeout(ctx, wireTimeout)
	defer stop()
	connRaw, err := (&net.Dialer{}).DialContext(dialCtx, "unix", address(parts[1]))
	if err != nil {
		return nil, errors.New("compiler gate broker unavailable")
	}
	conn := connRaw.(*net.UnixConn)
	keep := false
	defer func() {
		if !keep {
			_ = conn.Close()
		}
	}()
	cred, _, err := credentials(conn, false)
	if err != nil || int(cred.Pid) != pid || cred.Uid != uint32(os.Geteuid()) {
		return nil, errors.New("compiler gate broker identity mismatch")
	}
	if err := send(conn, message{Kind: "begin", Hook: hook, Token: parts[2]}); err != nil {
		return nil, errors.New("compiler gate could not send request")
	}
	d := decoder(conn)
	replies := make(chan message, 1)
	go func() {
		var m message
		if d.Decode(&m) != nil {
			m.Kind = ""
		}
		replies <- m
	}()
	select {
	case <-ctx.Done():
		_ = conn.SetReadDeadline(time.Now().Add(wireTimeout))
		if send(conn, message{Kind: "cancel"}) == nil {
			m := <-replies
			if m.Kind == "granted" && d.Decode(&m) != nil {
				m.Kind = ""
			}
			if m.Kind == "canceled" {
				return nil, ctx.Err()
			}
		}
		return nil, errors.New("compiler gate did not acknowledge cancellation")
	case m := <-replies:
		if m.Kind != "granted" {
			return nil, errors.New("compiler gate refused admission")
		}
	}
	keep = true
	return &Lease{finish: func(kind string) error {
		defer conn.Close()
		_ = conn.SetReadDeadline(time.Now().Add(wireTimeout))
		var ack message
		if send(conn, message{Kind: kind}) != nil || d.Decode(&ack) != nil || ack.Kind != "done" {
			return errors.New("compiler gate did not acknowledge completion")
		}
		return nil
	}}, nil
}

func hexSize(s string, n int) bool {
	if len(s) != n*2 {
		return false
	}
	_, err := hex.DecodeString(s)
	return err == nil
}

func credentials(conn *net.UnixConn, pin bool) (*syscall.Ucred, int, error) {
	fd := -1
	raw, err := conn.SyscallConn()
	if err != nil {
		return nil, fd, err
	}
	var cred *syscall.Ucred
	var inner error
	err = raw.Control(func(rawFD uintptr) {
		cred, inner = syscall.GetsockoptUcred(int(rawFD), syscall.SOL_SOCKET, syscall.SO_PEERCRED)
		if inner != nil || !pin {
			return
		}
		var n uint32 = 4
		var pidfd int32
		_, _, errno := syscall.Syscall6(syscall.SYS_GETSOCKOPT, rawFD, syscall.SOL_SOCKET, peerPIDFD,
			uintptr(unsafe.Pointer(&pidfd)), uintptr(unsafe.Pointer(&n)), 0)
		if errno != 0 {
			inner = errno
			return
		}
		fd = int(pidfd)
		if n != 4 || fd < 0 {
			inner = errUnsupported
		}
	})
	return cred, fd, errors.Join(err, inner)
}

func exited(fd int) (bool, error) {
	ep, err := syscall.EpollCreate1(syscall.EPOLL_CLOEXEC)
	if err != nil {
		return false, err
	}
	defer syscall.Close(ep)
	if err := syscall.EpollCtl(ep, syscall.EPOLL_CTL_ADD, fd,
		&syscall.EpollEvent{Events: syscall.EPOLLIN}); err != nil {
		return false, err
	}
	var result [1]syscall.EpollEvent
	for {
		n, err := syscall.EpollWait(ep, result[:], 0)
		if err != syscall.EINTR {
			return n == 1 && result[0].Events&syscall.EPOLLIN != 0, err
		}
	}
}
