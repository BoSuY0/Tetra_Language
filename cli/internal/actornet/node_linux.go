package actornet

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"os/exec"
	"sync"
	"syscall"
	"time"

	"tetra_language/compiler/actorwire"
	"tetra_language/internal/evidencestop"
)

// RunNode gives an executable an authenticated broker connection on descriptor 3.
// The executable's adoption call verifies the socket and its parent credentials.
func RunNode(ctx context.Context, node *NodeTLS, address string, child *exec.Cmd) error {
	if node == nil || child == nil || child.Process != nil || len(child.ExtraFiles) != 0 {
		return errors.New("actor node requires credentials and an unstarted executable")
	}
	session, welcome, err := node.dial(ctx, address)
	if err != nil {
		return fmt.Errorf("register actor node: %w", err)
	}
	defer session.Close()
	pair, err := syscall.Socketpair(syscall.AF_UNIX, syscall.SOCK_SEQPACKET|syscall.SOCK_CLOEXEC, 0)
	if err != nil {
		return fmt.Errorf("create actor node socket pair: %w", err)
	}
	parent := os.NewFile(uintptr(pair[0]), "actor relay")
	defer parent.Close()
	program := os.NewFile(uintptr(pair[1]), "actor runtime")
	defer program.Close()
	stream, err := net.FileConn(parent)
	if err != nil {
		return err
	}
	defer stream.Close()
	socket, ok := stream.(*net.UnixConn)
	if !ok {
		return errors.New("actor socket pair did not produce a Unix connection")
	}
	relay := &nodeRelay{socket: socket, configuration: node, address: address, session: session}
	if err := relay.writeLocal(welcome); err != nil {
		return fmt.Errorf("send actor welcome: %w", err)
	}
	child.ExtraFiles = []*os.File{program}
	if err := child.Start(); err != nil {
		return err
	}
	_ = program.Close()
	keepRunning := evidencestop.Continue(child)
	defer keepRunning()

	ctx, cancel := context.WithCancel(ctx)
	type relayResult struct {
		sending bool
		err     error
	}
	workers := make(chan relayResult, 2)
	go func() { workers <- relayResult{err: relay.receive(ctx, session)} }()
	go func() { workers <- relayResult{sending: true, err: relay.send(ctx)} }()
	finished := make(chan error, 1)
	go func() { finished <- child.Wait() }()
	remaining := 2
	stopRelay := func() {
		cancel()
		_ = socket.Close()
		relay.closeSession()
		for remaining > 0 {
			<-workers
			remaining--
		}
	}
	defer stopRelay()
	sent := false
	for {
		select {
		case err := <-finished:
			// The child has closed its end of the packet socket. Flush the
			// packets already queued there before closing the broker session.
			timer := time.NewTimer(2 * time.Second)
			defer timer.Stop()
			for !sent {
				select {
				case result := <-workers:
					remaining--
					sent = result.sending
					if err == nil && result.err != nil {
						err = result.err
					}
				case <-timer.C:
					if err == nil {
						err = errors.New("actor relay did not drain before shutdown")
					}
					return err
				case <-ctx.Done():
					return ctx.Err()
				}
			}
			return err
		case result := <-workers:
			remaining--
			sent = sent || result.sending
			err := result.err
			if err != nil && ctx.Err() == nil {
				select {
				case result := <-finished:
					return result
				default:
				}
				_ = child.Process.Kill()
				<-finished
				return err
			}
		case <-ctx.Done():
			_ = child.Process.Kill()
			<-finished
			return ctx.Err()
		}
	}
}

type nodeRelay struct {
	socket        *net.UnixConn
	configuration *NodeTLS
	address       string
	localWrite    sync.Mutex
	mu            sync.Mutex
	session       *nodeSession
}

func (relay *nodeRelay) closeSession() {
	relay.mu.Lock()
	session := relay.session
	relay.session = nil
	relay.mu.Unlock()
	if session != nil {
		_ = session.Close()
	}
}

func (relay *nodeRelay) writeLocal(frame actorwire.Frame) error {
	data, err := actorwire.EncodeFrame(frame)
	if err != nil {
		return err
	}
	relay.localWrite.Lock()
	defer relay.localWrite.Unlock()
	if err := relay.socket.SetWriteDeadline(time.Now().Add(2 * time.Second)); err != nil {
		return err
	}
	count, err := relay.socket.Write(data)
	if err == nil && count != len(data) {
		return io.ErrShortWrite
	}
	return err
}

func (relay *nodeRelay) send(ctx context.Context) error {
	var data [actorwire.FrameSize]byte
	var ancillary [1]byte
	for ctx.Err() == nil {
		count, control, flags, _, err := relay.socket.ReadMsgUnix(data[:], ancillary[:])
		if err != nil {
			if isClosedConnError(err) || ctx.Err() != nil {
				return nil
			}
			return err
		}
		if count == 0 && control == 0 {
			return nil
		}
		if count != len(data) || control != 0 || flags&(syscall.MSG_TRUNC|syscall.MSG_CTRUNC) != 0 {
			return errors.New("invalid actor packet")
		}
		frame, err := actorwire.DecodeFrame(data[:])
		if err != nil || frame.SourceNodeID != relay.configuration.id ||
			!actorwire.IsPeerFrame(frame.Type) {
			return errors.New("invalid outbound actor frame")
		}
		relay.mu.Lock()
		session := relay.session
		relay.mu.Unlock()
		if session != nil {
			deadline := time.Now().Add(2 * time.Second)
			if session.expires.Before(deadline) {
				deadline = session.expires
			}
			if err := session.SetWriteDeadline(deadline); err == nil {
				if err = writeFrame(session, frame); err == nil {
					continue
				}
			}
			_ = session.Close()
		}
		// Report failure. An ambiguous delivery is never replayed.
		if err := relay.writeLocal(actorwire.Frame{
			Type: actorwire.FrameNodeDown, Status: actorwire.StatusNodeUnavailable,
			SourceNodeID: frame.DestNodeID, DestNodeID: relay.configuration.id,
			SequenceID: frame.SequenceID, ActorID: frame.ActorID, Tag: int32(frame.Type),
		}); err != nil && !isClosedConnError(err) {
			return err
		}
	}
	return nil
}

func (relay *nodeRelay) receive(ctx context.Context, active *nodeSession) error {
	defer relay.closeSession()
	for ctx.Err() == nil {
		for ctx.Err() == nil {
			frame, err := readFrame(active)
			if err != nil {
				break
			}
			if frame.DestNodeID != relay.configuration.id {
				return errors.New("actor broker sent a frame for another node")
			}
			if err := relay.writeLocal(frame); err != nil {
				if isClosedConnError(err) {
					return nil
				}
				return err
			}
		}
		relay.closeSession()
		if ctx.Err() != nil {
			return nil
		}
		id := relay.configuration.id
		if err := relay.writeLocal(actorwire.Frame{
			Type: actorwire.FrameNodeDown, Status: actorwire.StatusNodeUnavailable,
			SourceNodeID: id, DestNodeID: id,
		}); err != nil {
			if isClosedConnError(err) {
				return nil
			}
			return err
		}
		delay := 100 * time.Millisecond
		for {
			timer := time.NewTimer(delay)
			select {
			case <-ctx.Done():
				timer.Stop()
				return nil
			case <-timer.C:
			}
			next, welcome, err := relay.configuration.dial(ctx, relay.address)
			if err != nil {
				delay *= 2
				if delay > 5*time.Second {
					delay = 5 * time.Second
				}
				continue
			}
			if next.epoch <= active.epoch {
				_ = next.Close()
				return errors.New("actor broker session epoch did not advance; restart the node")
			}
			relay.mu.Lock()
			err = relay.writeLocal(welcome)
			if err == nil {
				relay.session = next
			}
			relay.mu.Unlock()
			if err != nil {
				_ = next.Close()
				if isClosedConnError(err) {
					return nil
				}
				return err
			}
			active = next
			break
		}
	}
	return nil
}
