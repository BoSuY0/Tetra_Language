package cmd

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"net"
	"os"
	"os/signal"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"

	"tetra_language/cli/internal/cmd/materialize"
	"tetra_language/cli/internal/cmd/workspace"
	"tetra_language/cli/internal/econet"
	"tetra_language/internal/strictjson"
)

type netReply struct {
	Error string `json:",omitempty"`
	Value any    `json:",omitempty"`
}

func (cli cliInvocation) runNet(args []string, stdout, stderr io.Writer) int {
	const usage = "usage: tetra net <up|status|trace|call|deploy> [--workspace dir] [--topology mode]"
	if len(args) == 0 {
		fmt.Fprintln(stderr, usage)
		return 2
	}
	switch args[0] {
	case "-h", "--help":
		fmt.Fprintln(stdout, usage)
		fmt.Fprintln(stdout, "Modes: local (default), cluster. Call: tetra net call METHOD [INT ...]")
		return 0
	case "up", "status", "trace", "deploy", "call":
	default:
		fmt.Fprintln(stderr, usage)
		return 2
	}
	flags := flag.NewFlagSet("net "+args[0], flag.ContinueOnError)
	flags.SetOutput(stderr)
	root := flags.String("workspace", ".", "workspace root")
	mode := "local"
	if args[0] == "up" {
		flags.StringVar(&mode, "topology", "local", "local or cluster")
	}
	if err := flags.Parse(args[1:]); err != nil {
		return 2
	}
	if args[0] != "call" && flags.NArg() != 0 {
		fmt.Fprintln(stderr, usage)
		return 2
	}
	w, err := workspace.Load(cli.path(*root))
	if err == nil {
		ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
		defer cancel()
		err = cli.netCommand(ctx, w.Root, mode, append([]string{args[0]}, flags.Args()...), stdout)
	}
	if err != nil {
		fmt.Fprintln(stderr, "net:", err)
		return 1
	}
	return 0
}

type meshControl struct {
	sync.RWMutex
	updating         sync.Mutex
	cli              cliInvocation
	root, mode, base string
	plan             *econet.Plan
	active           *econet.Runtime
}

func (c *meshControl) deploy(ctx context.Context) error {
	c.updating.Lock()
	defer c.updating.Unlock()
	key, err := materialize.SigningKey("")
	if err != nil {
		return err
	}
	images, err := c.cli.meshImages(ctx, c.root, key)
	if err != nil {
		return err
	}
	next, err := econet.NewPlan(images, c.mode)
	if err != nil {
		return err
	}
	if old := c.plan; old != nil {
		if len(old.Images) != len(images) || old.Root != next.Root {
			return fmt.Errorf("workspace membership change requires a new mesh")
		}
		for name, prev := range old.Images {
			candidate := images[name]
			if candidate == nil || candidate.Bundle.Signer() != prev.Bundle.Signer() {
				return fmt.Errorf("%s: unapproved service identity", name)
			}
			if diff, reject := econet.Diff(prev.Contract, candidate.Contract); reject {
				return fmt.Errorf("%s: %s", name, strings.Join(diff, ", "))
			}
		}
	}
	r, err := econet.Start(ctx, next, c.base)
	if err != nil {
		return err
	}
	c.Lock()
	prev := c.active
	c.active, c.plan = r, next
	c.Unlock()
	if prev != nil {
		prev.Close()
	}
	return nil
}

func (c *meshControl) command(ctx context.Context, args []string) (any, error) {
	if len(args) == 0 {
		return nil, fmt.Errorf("empty command")
	}
	if args[0] == "deploy" {
		return "deployed", c.deploy(ctx)
	}
	c.RLock()
	defer c.RUnlock()
	switch args[0] {
	case "status":
		return c.active.Status(ctx), nil
	case "trace":
		return c.active.Trace(), nil
	case "call":
		if len(args) < 2 {
			return nil, fmt.Errorf("expected method name")
		}
		var words []int32
		for _, arg := range args[2:] {
			value, err := strconv.ParseInt(arg, 10, 32)
			if err != nil {
				return nil, err
			}
			words = append(words, int32(value))
		}
		return c.active.Call(ctx, args[1], words...)
	}
	return nil, fmt.Errorf("unknown net operation")
}

func (cli cliInvocation) netCommand(ctx context.Context, root, mode string, args []string,
	out io.Writer) error {
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		return fmt.Errorf("service hosts require linux-x64")
	}
	base, err := materialize.CacheRoot()
	if err != nil {
		return err
	}
	base = filepath.Join(base, "net")
	if err := os.MkdirAll(base, 0700); err != nil {
		return err
	}
	// Hold the directory open so a long XDG path cannot overflow sockaddr_un.
	dir, err := os.Open(base)
	if err != nil {
		return err
	}
	defer dir.Close()
	addr := fmt.Sprintf("/proc/self/fd/%d/%s.sock", dir.Fd(), econet.Hash([]byte(root))[:20])
	if args[0] != "up" {
		conn, err := net.DialTimeout("unix", addr, 2*time.Second)
		if err != nil {
			return fmt.Errorf("start tetra net up first: %w", err)
		}
		defer conn.Close()
		conn.SetDeadline(time.Now().Add(time.Minute))
		if err := json.NewEncoder(conn).Encode(args); err != nil {
			return err
		}
		var reply netReply
		reader := strictjson.NewStream(io.LimitReader(conn, 1<<20), strictjson.DefaultLimits())
		if err := reader.Decode(&reply); err != nil {
			return err
		}
		if reply.Error != "" {
			return fmt.Errorf("%s", reply.Error)
		}
		return json.NewEncoder(out).Encode(reply.Value)
	}
	ln, err := net.Listen("unix", addr)
	if err != nil {
		return err
	}
	defer ln.Close()
	c := &meshControl{cli: cli, root: root, base: base, mode: mode}
	if err := c.deploy(ctx); err != nil {
		return err
	}
	defer func() { c.active.Close() }()
	stop := context.AfterFunc(ctx, func() { ln.Close() })
	defer stop()
	var requests sync.WaitGroup
	defer requests.Wait()
	fmt.Fprintf(out, "ready %s %s\n", mode, c.plan.Root)
	slots := make(chan struct{}, 16)
	for {
		conn, err := ln.Accept()
		if ctx.Err() != nil {
			return nil
		}
		if err != nil {
			return err
		}
		select {
		case slots <- struct{}{}:
		default:
			conn.Close()
			continue
		}
		requests.Go(func() {
			defer func() { <-slots; conn.Close() }()
			conn.SetDeadline(time.Now().Add(time.Minute))
			var args []string
			reader := strictjson.NewStream(io.LimitReader(conn, 4096), strictjson.DefaultLimits())
			err := reader.Decode(&args)
			var reply netReply
			if err == nil {
				reply.Value, err = c.command(ctx, args)
			}
			if err != nil {
				reply.Error = err.Error()
			}
			json.NewEncoder(conn).Encode(reply)
		})
	}
}
