package compilergate

import (
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"path"
	"strconv"
	"strings"
	"syscall"
	"time"
)

const (
	replayPassPIDFD = 76
	replaySCMPIDFD  = 4
)

func (b *Broker) PrepareReplay(expected ReplayRequest) (*ReplayCapability, error) {
	if b.authorizeReplay == nil || expected.Policy != ReplayPolicy ||
		!identifier(expected.ID) || !identifier(expected.Job) ||
		!strings.HasPrefix(expected.Cgroup, "/") || expected.Cgroup == "/" ||
		path.Clean(expected.Cgroup) != expected.Cgroup ||
		strings.ContainsAny(expected.Cgroup, "\n\x00") ||
		!hexSize(expected.ExecutableSHA256, 32) || !hexSize(expected.LauncherSHA256, 32) ||
		!hexSize(expected.ImageSHA256, 32) || !hexSize(expected.TraceSHA256, 32) ||
		replayHook(expected.Hook) == 0 {
		return nil, fmt.Errorf("%w: isolated replay plan is incomplete", ErrAdmission)
	}
	fds, err := syscall.Socketpair(syscall.AF_UNIX, syscall.SOCK_SEQPACKET|syscall.SOCK_CLOEXEC, 0)
	if err != nil {
		return nil, err
	}
	server := os.NewFile(uintptr(fds[0]), "compiler-replay-broker")
	defer server.Close()
	client := os.NewFile(uintptr(fds[1]), "compiler-replay-capability")
	keep := false
	defer func() {
		if !keep {
			_ = client.Close()
		}
	}()
	for _, option := range []int{syscall.SO_PASSCRED, replayPassPIDFD} {
		if err := syscall.SetsockoptInt(fds[0], syscall.SOL_SOCKET, option, 1); err != nil {
			return nil, fmt.Errorf("%w: replay packet identity unavailable", ErrAdmission)
		}
	}
	c, err := net.FileConn(server)
	if err != nil {
		return nil, err
	}
	conn, ok := c.(*net.UnixConn)
	if !ok {
		_ = c.Close()
		return nil, ErrAdmission
	}
	b.mu.Lock()
	if b.closing || b.ledger.Fault != "" || b.replayIDs[expected.ID] {
		b.mu.Unlock()
		_ = conn.Close()
		return nil, fmt.Errorf("%w: isolated replay launch not available", ErrAdmission)
	}
	b.replayIDs[expected.ID] = true
	b.conns[conn] = struct{}{}
	b.wg.Add(1)
	b.mu.Unlock()
	go func() {
		defer b.wg.Done()
		defer conn.Close()
		b.serveReplay(conn, expected)
		b.mu.Lock()
		delete(b.conns, conn)
		b.mu.Unlock()
	}()
	keep = true
	return &ReplayCapability{file: client, request: expected}, nil
}

type replayPacket struct {
	frame replayFrame
	peer  Peer
	pidfd int
	err   error
}

func receiveReplay(conn *net.UnixConn) replayPacket {
	size := syscall.CmsgSpace(syscall.SizeofUcred) + syscall.CmsgSpace(4) + syscall.CmsgSpace(4)
	oob := make([]byte, size)
	data := make([]byte, len(replayFrame{})+1)
	var n, oobn, flags int
	p := replayPacket{pidfd: -1}
	raw, err := conn.SyscallConn()
	if err != nil {
		p.err = err
		return p
	}
	var readErr error
	err = raw.Read(func(fd uintptr) bool {
		for {
			n, oobn, flags, _, readErr = syscall.Recvmsg(
				int(fd), data, oob, syscall.MSG_CMSG_CLOEXEC)
			if readErr != syscall.EINTR {
				return readErr != syscall.EAGAIN
			}
		}
	})
	if oobn < 0 {
		oobn = 0
	}
	messages, parseErr := syscall.ParseSocketControlMessage(oob[:oobn])
	if err != nil || readErr != nil || parseErr != nil || n != len(p.frame) ||
		flags&(syscall.MSG_TRUNC|syscall.MSG_CTRUNC) != 0 {
		p.err = ErrAdmission
	}
	for _, m := range messages {
		if m.Header.Level != syscall.SOL_SOCKET {
			p.err = ErrAdmission
			continue
		}
		switch m.Header.Type {
		case syscall.SCM_CREDENTIALS:
			cred, e := syscall.ParseUnixCredentials(&m)
			if e != nil || cred.Pid <= 0 || p.peer.PID != 0 {
				p.err = ErrAdmission
			} else {
				p.peer = Peer{PID: int(cred.Pid), UID: cred.Uid}
			}
		case replaySCMPIDFD:
			if len(m.Data) != 4 {
				p.err = ErrAdmission
				continue
			}
			fd := int(int32(binary.LittleEndian.Uint32(m.Data)))
			if fd < 0 || p.pidfd >= 0 {
				p.err = ErrAdmission
				if fd >= 0 {
					_ = syscall.Close(fd)
				}
			} else {
				p.pidfd = fd
			}
		case syscall.SCM_RIGHTS:
			fds, _ := syscall.ParseUnixRights(&m)
			for _, fd := range fds {
				_ = syscall.Close(fd)
			}
			p.err = ErrAdmission
		default:
			p.err = ErrAdmission
		}
	}
	if p.pidfd < 0 || p.peer.PID == 0 || p.peer.UID != uint32(os.Geteuid()) ||
		!replayPIDFDMatches(p.pidfd, p.peer.PID) {
		p.err = ErrAdmission
	}
	if p.err != nil && p.pidfd >= 0 {
		_ = syscall.Close(p.pidfd)
		p.pidfd = -1
	}
	if n == len(p.frame) {
		copy(p.frame[:], data[:n])
	}
	return p
}

func replayPIDFDMatches(fd, pid int) bool {
	raw, err := os.ReadFile("/proc/self/fdinfo/" + strconv.Itoa(fd))
	if err != nil {
		return false
	}
	for _, line := range strings.Split(string(raw), "\n") {
		if value, ok := strings.CutPrefix(line, "Pid:\t"); ok {
			return value == strconv.Itoa(pid)
		}
	}
	return false
}

func replayIdentity(peer Peer, expected ReplayRequest, previous os.FileInfo) os.FileInfo {
	base := "/proc/" + strconv.Itoa(peer.PID)
	group, err := os.ReadFile(base + "/cgroup")
	if err != nil || string(group) != "0::"+expected.Cgroup+"\n" {
		return nil
	}
	f, err := os.Open(base + "/exe")
	if err != nil {
		return nil
	}
	defer f.Close()
	st, err := f.Stat()
	if err != nil || !st.Mode().IsRegular() {
		return nil
	}
	if previous != nil {
		if os.SameFile(st, previous) && st.Size() == previous.Size() &&
			st.ModTime().Equal(previous.ModTime()) {
			return st
		}
		return nil
	}
	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil ||
		hex.EncodeToString(h.Sum(nil)) != expected.ExecutableSHA256 {
		return nil
	}
	return st
}

func (b *Broker) serveReplay(conn *net.UnixConn, expected ReplayRequest) {
	first := receiveReplay(conn)
	fd := first.pidfd
	defer func() {
		if fd >= 0 {
			_ = syscall.Close(fd)
		}
	}()
	hook := replayHook(expected.Hook)
	if first.err != nil || first.frame != replayMessage(replayBegin, hook) {
		b.fault("replay begin lacks authenticated worker")
		return
	}
	st := replayIdentity(first.peer, expected, nil)
	dead, err := exited(fd)
	if st == nil || err != nil || dead {
		b.fault("replay worker scope or executable not attested")
		return
	}

	term := make(chan replayPacket)
	stop := make(chan struct{})
	defer close(stop)
	go func() {
		last := receiveReplay(conn)
		select {
		case term <- last:
		case <-stop:
			if last.pidfd >= 0 {
				_ = syscall.Close(last.pidfd)
			}
		}
	}()
	select {
	case <-b.stopped:
		return
	case early := <-term:
		if early.pidfd >= 0 {
			_ = syscall.Close(early.pidfd)
		}
		b.fault("replay worker disconnected or sent a terminal before grant")
		return
	case b.slots <- struct{}{}:
	}
	participant, authErr := b.authorizeReplay(ReplayPeer{Peer: first.peer, PIDFD: fd}, expected)
	dead, err = exited(fd)
	if authErr != nil || !identifier(participant) || err != nil || dead ||
		replayIdentity(first.peer, expected, st) == nil {
		<-b.slots
		b.fault("replay worker identity changed before grant")
		return
	}
	b.mu.Lock()
	if b.closing || b.ledger.Fault != "" {
		<-b.slots
		b.mu.Unlock()
		return
	}
	b.next++
	id := b.next
	ev := Event{Lease: id, PID: first.peer.PID, Participant: participant,
		Hook: expected.Hook, Replay: expected.ID}
	b.live[id] = session{event: ev, pidfd: fd}
	if len(b.live) > b.ledger.HighWater {
		b.ledger.HighWater = len(b.live)
	}
	b.recordLocked(ev, "begin", "")
	b.mu.Unlock()

	_ = conn.SetWriteDeadline(time.Now().Add(wireTimeout))
	grant := replayMessage(replayGrant, hook)
	if _, err := conn.Write(grant[:]); err != nil {
		b.replayLost(id, &fd)
		return
	}
	last := <-term
	if last.pidfd >= 0 {
		defer syscall.Close(last.pidfd)
	}
	dead, err = exited(fd)
	if last.err != nil || last.peer != first.peer || err != nil || dead ||
		replayIdentity(first.peer, expected, st) == nil {
		b.replayLost(id, &fd)
		return
	}
	b.mu.Lock()
	switch last.frame {
	case replayMessage(replayEnd, hook):
		b.releaseLocked(id, "end", "")
	case replayMessage(replayAbort, hook):
		b.releaseLocked(id, "abort", "compiler-aborted")
		b.faultLocked("replay compiler transaction aborted")
	default:
		b.mu.Unlock()
		b.replayLost(id, &fd)
		return
	}
	b.mu.Unlock()
	_ = conn.SetWriteDeadline(time.Now().Add(wireTimeout))
	done := replayMessage(replayDone, hook)
	if _, err := conn.Write(done[:]); err != nil {
		b.fault("replay completion acknowledgement failed")
	}
}

func (b *Broker) replayLost(id int, fd *int) {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.faultLocked("replay lease lost without authenticated completion")
	if dead, err := exited(*fd); err == nil && dead {
		b.releaseLocked(id, "abort", "peer-exited")
	} else {
		*fd = -1
	}
}

func EnterReplay(hook string) (*Lease, error) {
	tag := replayHook(hook)
	if !required || tag == 0 {
		return nil, ErrAdmission
	}
	if err := replayWrite(replayBegin, tag); err != nil {
		return nil, err
	}
	if err := replayRead(replayGrant, tag); err != nil {
		return nil, err
	}
	return &Lease{finish: func(kind string) error {
		terminal := byte(replayEnd)
		if kind == "abort" {
			terminal = replayAbort
		}
		if err := replayWrite(terminal, tag); err != nil {
			return err
		}
		return replayRead(replayDone, tag)
	}}, nil
}

//go:noinline
func replayWrite(kind, tag byte) error {
	frame := replayMessage(kind, tag)
	for {
		n, err := syscall.Write(ReplayFD, frame[:])
		if errors.Is(err, syscall.EINTR) {
			continue
		}
		if err != nil || n != len(frame) {
			return ErrAdmission
		}
		return nil
	}
}

//go:noinline
func replayRead(kind, tag byte) error {
	expect := replayMessage(kind, tag)
	var buf [5]byte
	for {
		n, err := syscall.Read(ReplayFD, buf[:])
		if errors.Is(err, syscall.EINTR) {
			continue
		}
		if err != nil || n != len(expect) || replayFrame(buf[:len(expect)]) != expect {
			return ErrAdmission
		}
		return nil
	}
}
