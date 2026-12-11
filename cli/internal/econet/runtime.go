package econet

import (
	"context"
	"crypto/tls"
	"encoding/binary"
	"fmt"
	"io"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

type Node struct {
	Name                           string
	PID, Restarts, RSSKiB, PeakKiB int
	Healthy                        bool
	LatencyUS                      int64
	LastError                      string `json:",omitempty"`
}

type Runtime struct {
	localMu  sync.Mutex
	local    *channel
	plan     *Plan
	dir      string
	client   *tls.Config
	cancel   context.CancelFunc
	wg       sync.WaitGroup
	mu       sync.Mutex
	nodes    map[string]*Node
	events   []string
	queue    chan struct{}
	failures int
	retry    time.Time
}

func Start(parent context.Context, p *Plan, base string) (*Runtime, error) {
	dir, err := os.MkdirTemp(base, "mesh-")
	if err != nil {
		return nil, err
	}
	ctx, cancel := context.WithCancel(parent)
	r := &Runtime{plan: p, dir: dir, cancel: cancel,
		nodes: map[string]*Node{}, queue: make(chan struct{}, 8)}
	ready := false
	defer func() {
		if !ready {
			r.Close()
		}
	}()
	names := p.Nodes()
	if p.Topology == "cluster" {
		r.client, err = identities(dir, names)
	} else {
		err = os.Mkdir(filepath.Join(dir, p.Root), 0700)
	}
	if err != nil {
		return nil, err
	}
	var listeners []net.Listener
	defer func() {
		for _, l := range listeners {
			l.Close()
		}
	}()
	for _, name := range names {
		r.nodes[name] = &Node{Name: name}
		if p.Topology == "local" {
			continue
		}
		l, err := net.Listen("tcp4", "127.0.0.1:0")
		if err != nil {
			return nil, err
		}
		listeners = append(listeners, l)
		p.Ports[name] = l.Addr().(*net.TCPAddr).Port
	}
	for _, name := range names {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		if err := p.Build(name, filepath.Join(dir, name, "service")); err != nil {
			return nil, fmt.Errorf("build %s: %w", name, err)
		}
	}
	for i, name := range names {
		name := name
		if p.Topology == "cluster" {
			listeners[i].Close()
		}
		r.wg.Go(func() { r.supervise(ctx, name) })
	}
	if err := r.WaitReady(ctx, 8*time.Second); err != nil {
		return nil, err
	}
	r.wg.Go(func() {
		tick := time.NewTicker(3 * time.Second)
		defer tick.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-tick.C:
				r.Status(ctx)
			}
		}
	})
	ready = true
	return r, nil
}

func (r *Runtime) Close() {
	r.cancel()
	r.wg.Wait()
	os.RemoveAll(r.dir)
}

func (r *Runtime) record(format string, args ...any) {
	if len(r.events) == 128 {
		r.events = r.events[1:]
	}
	stamp := time.Now().UTC().Format(time.RFC3339Nano)
	r.events = append(r.events, stamp+" "+fmt.Sprintf(format, args...))
}

func (r *Runtime) Trace() []string {
	r.mu.Lock()
	defer r.mu.Unlock()
	return append([]string{}, r.events...)
}

func (r *Runtime) supervise(ctx context.Context, name string) {
	path := filepath.Join(r.dir, name)
	n := r.nodes[name]
	list, _ := methods(r.plan.Images[name].File)
	delay := 25 * time.Millisecond
	for ctx.Err() == nil {
		start := time.Now()
		cmd := exec.CommandContext(ctx, filepath.Join(path, "service"))
		cmd.Dir = path
		out, err := cmd.StdoutPipe()
		var pipe *channel
		if err == nil && r.plan.Topology == "local" {
			pipe = &channel{replies: make(chan [64]byte, 1)}
			pipe.in, err = cmd.StdinPipe()
		}
		if err == nil {
			err = cmd.Start()
		}
		if err == nil {
			r.mu.Lock()
			r.local = pipe
			n.PID = cmd.Process.Pid
			r.record("%s started pid=%d", name, n.PID)
			r.mu.Unlock()
			if pipe != nil {
				pipe.read(ctx, out)
			} else {
				var tag [4]byte
				for {
					if _, e := io.ReadFull(out, tag[:]); e != nil {
						break
					}
					for _, m := range list {
						if uint32(m.id) == binary.BigEndian.Uint32(tag[:]) {
							r.mu.Lock()
							r.record("%s.%s reply", name, m.fn.Name)
							r.mu.Unlock()
						}
					}
				}
			}
			err = cmd.Wait()
		}
		if ctx.Err() != nil {
			return
		}
		r.mu.Lock()
		r.local = nil
		n.PID, n.Healthy = 0, false
		n.Restarts++
		n.LastError = fmt.Sprint(err)
		r.record("%s exited: %v; restart=%d", name, err, n.Restarts)
		r.mu.Unlock()
		if time.Since(start) > 5*time.Second {
			delay = 25 * time.Millisecond
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(delay):
			if delay < time.Second {
				delay *= 2
			}
		}
	}
}

type channel struct {
	in      io.WriteCloser
	replies chan [64]byte
}

func (c *channel) read(ctx context.Context, out io.Reader) {
	defer close(c.replies)
	for {
		var frame [64]byte
		if _, err := io.ReadFull(out, frame[:]); err != nil {
			return
		}
		select {
		case c.replies <- frame:
		case <-ctx.Done():
			return
		}
	}
}

func (r *Runtime) exchange(ctx context.Context, name string, frame [64]byte) (int32, error) {
	if r.plan.Topology == "local" {
		r.localMu.Lock()
		defer r.localMu.Unlock()
		r.mu.Lock()
		pipe := r.local
		r.mu.Unlock()
		if pipe == nil {
			return 0, fmt.Errorf("channel unavailable")
		}
		if _, err := pipe.in.Write(frame[:]); err != nil {
			return 0, err
		}
		select {
		case reply, ok := <-pipe.replies:
			if !ok {
				return 0, io.ErrUnexpectedEOF
			}
			return result(name, frame, reply)
		case <-ctx.Done():
			pipe.in.Close()
			return 0, ctx.Err()
		case <-time.After(3 * time.Second):
			pipe.in.Close()
			return 0, fmt.Errorf("request timeout")
		}
	}
	cfg := r.client.Clone()
	cfg.ServerName = name + ".mesh"
	d := tls.Dialer{NetDialer: &net.Dialer{Timeout: 2 * time.Second}, Config: cfg}
	addr := fmt.Sprintf("127.0.0.1:%d", r.plan.Ports[name])
	conn, err := d.DialContext(ctx, "tcp4", addr)
	if err != nil {
		return 0, err
	}
	defer conn.Close()
	if err := conn.SetDeadline(time.Now().Add(3 * time.Second)); err != nil {
		return 0, err
	}
	if _, err := conn.Write(frame[:]); err != nil {
		return 0, err
	}
	var reply [64]byte
	if _, err := io.ReadFull(conn, reply[:]); err != nil {
		return 0, err
	}
	return result(name, frame, reply)
}

func result(name string, frame, reply [64]byte) (int32, error) {
	if [12]byte(reply[:12]) != [12]byte(frame[:12]) || binary.BigEndian.Uint32(reply[12:]) != 1 {
		return 0, fmt.Errorf("%s: invalid response", name)
	}
	return int32(binary.BigEndian.Uint32(reply[16:])), nil
}

func (r *Runtime) Call(ctx context.Context, methodName string, args ...int32) (int32, error) {
	name := r.plan.Root
	list, _ := methods(r.plan.Images[name].File)
	for _, m := range list {
		if m.fn.Name != methodName {
			continue
		}
		frame, err := m.frame(args)
		if err != nil {
			return 0, err
		}
		select {
		case r.queue <- struct{}{}:
			defer func() { <-r.queue }()
		default:
			return 0, fmt.Errorf("service busy: queue full")
		}
		r.mu.Lock()
		blocked := time.Now().Before(r.retry)
		r.mu.Unlock()
		if blocked {
			return 0, fmt.Errorf("service unavailable: circuit open")
		}
		start := time.Now()
		value, err := r.exchange(ctx, name, frame)
		r.mu.Lock()
		r.record("%s.%s latency_us=%d success=%t", name, methodName, time.Since(start).Microseconds(),
			err == nil)
		if err == nil {
			r.failures = 0
		} else {
			r.failures++
			if r.failures >= 3 {
				r.retry = time.Now().Add(2 * time.Second)
			}
		}
		r.mu.Unlock()
		return value, err
	}
	return 0, fmt.Errorf("%s: unknown method %s", name, methodName)
}

func (r *Runtime) Status(ctx context.Context) []Node {
	var nodes []Node
	probe, _ := (method{}).frame(nil)
	for _, name := range r.plan.Nodes() {
		start := time.Now()
		_, err := r.exchange(ctx, name, probe)
		r.mu.Lock()
		n := r.nodes[name]
		n.LatencyUS = time.Since(start).Microseconds()
		n.Healthy = err == nil && n.PID > 0
		if err != nil {
			n.LastError = err.Error()
		} else {
			n.LastError = ""
		}
		if n.PID > 0 {
			raw, _ := os.ReadFile(fmt.Sprintf("/proc/%d/status", n.PID))
			for _, line := range strings.Split(string(raw), "\n") {
				if s, ok := strings.CutPrefix(line, "VmRSS:"); ok {
					fmt.Sscan(s, &n.RSSKiB)
				}
				if s, ok := strings.CutPrefix(line, "VmHWM:"); ok {
					fmt.Sscan(s, &n.PeakKiB)
				}
			}
		}
		nodes = append(nodes, *n)
		r.mu.Unlock()
	}
	return nodes
}

func (r *Runtime) WaitReady(ctx context.Context, timeout time.Duration) error {
	end := time.Now().Add(timeout)
	tick := time.NewTicker(40 * time.Millisecond)
	defer tick.Stop()
	for {
		ready := true
		nodes := r.Status(ctx)
		for _, n := range nodes {
			ready = ready && n.Healthy
		}
		if ready {
			return nil
		}
		if time.Now().After(end) {
			return fmt.Errorf("mesh unavailable: %+v %v", nodes, r.Trace())
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-tick.C:
		}
	}
}
