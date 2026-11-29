// Command verify-admit is the compatibility client for the heavy guard.
package main

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"time"

	"tetra_language/tools/internal/verify/admission"
	verifyexec "tetra_language/tools/internal/verify/exec"
)

const root = "/home/tetra/Desktop/Projects/Tetra_Language"

var legacy = filepath.Join(root, "tools/internal/verify/admission/legacy-heavy.sh")
var locks = filepath.Join(root, ".cache/memory-w3-20261011/locks")

type event struct {
	Schema               string    `json:"schema"`
	Event                string    `json:"event"`
	ID                   string    `json:"id"`
	Time                 time.Time `json:"time"`
	Session              string    `json:"session"`
	Slots                int       `json:"slots"`
	SlotIDs              []int     `json:"slot_ids,omitempty"`
	AgeSeconds           float64   `json:"age_seconds"`
	BlockedResource      string    `json:"blocked_resource,omitempty"`
	AvailableKiB         *uint64   `json:"available_kib,omitempty"`
	ExitCode             *int      `json:"exit_code,omitempty"`
	V1InputStatus        string    `json:"v1_input_status,omitempty"`
	DoomedStaleTrust     *bool     `json:"doomed_stale_trust,omitempty"`
	MemoryBelowThreshold *bool     `json:"memory_below_threshold,omitempty"`
	Argv                 []string  `json:"argv,omitempty"`
}

func main() { os.Exit(run(os.Args[1:])) }

func run(args []string) int {
	weight, err := parseSlots(os.Getenv("HEAVY_SLOTS"))
	if err != nil {
		fmt.Fprintln(os.Stderr, "heavy: HEAVY_SLOTS must be 1..4")
		return 2
	}
	if len(args) == 0 || os.Getenv("TETRA_VERIFY_ADMISSION") == "legacy" {
		return runFallback("legacy guard selected", args)
	}
	var nonce [16]byte
	if _, err := rand.Read(nonce[:]); err != nil {
		fmt.Fprintln(os.Stderr, "heavy: request ID:", err)
		return 125
	}
	id := hex.EncodeToString(nonce[:])
	session := os.Getenv("W3_SESSION")
	if session == "" {
		session = "?"
	}
	queued := time.Now()
	base := event{Schema: "tetra.heavy.event.v1", ID: id, Session: session, Slots: weight}
	var ledgerErr error
	config := admission.Config{Stdin: os.Stdin}
	config.OnWait = func(w admission.Wait) {
		fmt.Fprintf(os.Stderr, "[heavy] waiting for %s (%s)\n", w.Resource, w.Age.Round(time.Second))
		e := base
		e.Event, e.Time, e.AgeSeconds, e.BlockedResource = "wait", time.Now().UTC(),
			w.Age.Seconds(), w.Resource
		if err := appendEvent(locks, e); err != nil && ledgerErr == nil {
			ledgerErr = err
		}
	}
	config.OnStart = func(at time.Time, ids []int) error {
		if ledgerErr != nil {
			return ledgerErr
		}
		e := base
		e.Event, e.Time, e.AgeSeconds, e.Argv, e.SlotIDs = "start", at.UTC(), at.Sub(queued).Seconds(),
			append([]string(nil), args...), ids
		e.V1InputStatus = trustStatus()
		if available, err := admission.AvailableMemoryBytes(); err == nil {
			kib := available / 1024
			below := available < uint64(weight)*2<<30
			e.AvailableKiB, e.MemoryBelowThreshold = &kib, &below
		}
		if os.Getenv("HEAVY_REQUIRES_TRUST") == "1" && e.V1InputStatus != "unknown" {
			doomed := e.V1InputStatus == "stale"
			e.DoomedStaleTrust = &doomed
		}
		if err := appendEvent(locks, e); err != nil {
			return err
		}
		writeLegacyLog(at, ids, session, args)
		return nil
	}
	reservation, inherited, err := admission.InheritedCapacity()
	if err != nil {
		fmt.Fprintln(os.Stderr, "heavy: parent scope:", err)
		return 125
	}
	if inherited {
		defer reservation.Close()
		if weight > reservation.Weight {
			fmt.Fprintf(os.Stderr, "heavy: nested request needs %d slots; parent reserved %d\n",
				weight, reservation.Weight)
			return 2
		}
		return runNested(args, base, queued, reservation.SlotIDs, config.OnStart)
	}
	executor, err := admission.New(config)
	if err != nil {
		fmt.Fprintln(os.Stderr, "heavy: admission:", err)
		return 125
	}
	if executor.Limitation() != "" {
		return runFallback(executor.Limitation(), args)
	}
	enqueue := base
	enqueue.Event, enqueue.Time = "enqueue", queued.UTC()
	if err := appendEvent(locks, enqueue); err != nil {
		fmt.Fprintln(os.Stderr, "heavy: ledger:", err)
		return 125
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	signals := make(chan os.Signal, 1)
	signal.Notify(signals, syscall.SIGINT, syscall.SIGTERM, syscall.SIGHUP)
	defer signal.Stop(signals)
	received := make(chan os.Signal, 1)
	go func() {
		select {
		case sig := <-signals:
			received <- sig
			cancel()
		case <-ctx.Done():
		}
	}()
	command := append([]string{"/bin/bash", "-c", `"$@"`, "heavy-job"}, args...)
	out, runErr := executor.Run(ctx, verifyexec.Job{Class: "interactive", CompilerWeight: weight,
		Argv: command, Stdout: os.Stdout, Stderr: os.Stderr})
	code := out.ExitCode
	if runErr != nil || code < 0 || ledgerErr != nil {
		code = 125
		if runErr != nil && !errors.Is(runErr, context.Canceled) {
			fmt.Fprintln(os.Stderr, "heavy: admission:", runErr)
		}
		if ledgerErr != nil {
			fmt.Fprintln(os.Stderr, "heavy: ledger:", ledgerErr)
		}
	}
	select {
	case sig := <-received:
		if n, ok := sig.(syscall.Signal); ok {
			code = 128 + int(n)
		}
	default:
	}
	end := base
	end.Event, end.Time, end.AgeSeconds, end.ExitCode = "end", time.Now().UTC(),
		time.Since(queued).Seconds(), &code
	if err := appendEvent(locks, end); err != nil {
		fmt.Fprintln(os.Stderr, "heavy: ledger:", err)
		return 125
	}
	return code
}

// A nested command remains in the verified parent's cgroup and uses the
// parent's reservation. Its parent must include nested concurrency in weight.
func runNested(args []string, base event, queued time.Time, ids []int,
	onStart func(time.Time, []int) error) int {
	enqueue := base
	enqueue.Event, enqueue.Time = "enqueue", queued.UTC()
	if err := appendEvent(locks, enqueue); err != nil {
		fmt.Fprintln(os.Stderr, "heavy: ledger:", err)
		return 125
	}
	started := time.Now()
	if err := onStart(started, ids); err != nil {
		fmt.Fprintln(os.Stderr, "heavy: ledger:", err)
		return 125
	}
	command := append([]string{"-c", `"$@"`, "heavy-nested"}, args...)
	cmd := exec.Command("/bin/bash", command...)
	cmd.Stdin, cmd.Stdout, cmd.Stderr = os.Stdin, os.Stdout, os.Stderr
	var code int
	if err := cmd.Start(); err != nil {
		fmt.Fprintln(os.Stderr, "heavy: command:", err)
		code = 125
	} else {
		signals := make(chan os.Signal, 1)
		signal.Notify(signals, syscall.SIGINT, syscall.SIGTERM, syscall.SIGHUP)
		done := make(chan error, 1)
		go func() { done <- cmd.Wait() }()
		var runErr error
		select {
		case runErr = <-done:
		case sig := <-signals:
			_ = cmd.Process.Signal(sig)
			runErr = <-done
			if n, ok := sig.(syscall.Signal); ok {
				code = 128 + int(n)
			}
		}
		signal.Stop(signals)
		if code == 0 && cmd.ProcessState != nil {
			code = cmd.ProcessState.ExitCode()
		}
		var exit *exec.ExitError
		if runErr != nil && !errors.As(runErr, &exit) || code < 0 {
			code = 125
		}
	}
	end := base
	end.Event, end.Time, end.AgeSeconds, end.ExitCode = "end", time.Now().UTC(),
		time.Since(queued).Seconds(), &code
	if err := appendEvent(locks, end); err != nil {
		fmt.Fprintln(os.Stderr, "heavy: ledger:", err)
		return 125
	}
	return code
}

func parseSlots(value string) (int, error) {
	if value == "" {
		return 1, nil
	}
	n, err := strconv.Atoi(value)
	if err != nil || n < 1 || n > 4 {
		return 0, errors.New("invalid compiler weight")
	}
	return n, nil
}

func runFallback(reason string, args []string) int {
	fmt.Fprintln(os.Stderr, "[heavy]", reason)
	if err := syscall.Exec(legacy, append([]string{legacy}, args...), os.Environ()); err != nil {
		fmt.Fprintln(os.Stderr, "heavy: legacy guard:", err)
		return 125
	}
	return 125
}

func appendEvent(dir string, e event) error {
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	f, err := os.OpenFile(filepath.Join(dir, "heavy.events.jsonl"),
		os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o600)
	if err != nil {
		return err
	}
	defer f.Close()
	if err := syscall.Flock(int(f.Fd()), syscall.LOCK_EX); err != nil {
		return err
	}
	defer syscall.Flock(int(f.Fd()), syscall.LOCK_UN)
	raw, err := json.Marshal(e)
	if err != nil {
		return err
	}
	if _, err := f.Write(append(raw, '\n')); err != nil {
		return err
	}
	return f.Sync()
}

func trustStatus() string {
	path := filepath.Join(root, "tools/internal/verify/admission/runtime_trust_status.py")
	raw, err := exec.Command("/usr/bin/python3", path, root).Output()
	if err != nil {
		return "unknown"
	}
	status := strings.TrimSpace(string(raw))
	if status != "fresh" && status != "stale" {
		return "unknown"
	}
	return status
}

func writeLegacyLog(at time.Time, ids []int, session string, args []string) {
	f, err := os.OpenFile(filepath.Join(locks, "heavy.log"),
		os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o600)
	if err != nil {
		fmt.Fprintln(os.Stderr, "[heavy] warning: legacy log:", err)
		return
	}
	defer f.Close()
	parts := make([]string, len(ids))
	for i, id := range ids {
		parts[i] = strconv.Itoa(id)
	}
	_, _ = fmt.Fprintf(f, "%s slots=%s %s %s\n", at.Local().Format("2006-01-02T15:04:05"),
		strings.Join(parts, " "), session, strings.Join(args, " "))
}
