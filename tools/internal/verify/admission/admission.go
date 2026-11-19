//go:build linux

// Package admission runs jobs in kernel-accounted user scopes.
package admission

import (
	"context"
	_ "embed"
	"errors"
	"fmt"
	"io"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	verifyexec "tetra_language/tools/internal/verify/exec"
)

//go:embed scope_keeper.py
var keeperSource []byte

const defaultLegacy = "/home/tetra/Desktop/Projects/Tetra_Language/.cache/" +
	"memory-w3-20261011/locks"

// Config names the machine-wide state and the legacy wave-3 locks. Every
// checkout sharing a machine must use the same directories.
type Config struct {
	StateDir    string
	LegacyDir   string
	HeavyPath   string
	ForceLegacy bool
	OnWait      func(Wait)
	OnStart     func(time.Time, []int) error
	Stdin       io.Reader
}

// Wait reports the resource blocking a request and the age of its ticket.
type Wait struct {
	Resource string
	Age      time.Duration
}

// Executor implements verify's execution contract. Limitation must be shown
// to the user when it is nonempty.
type Executor struct {
	cfg        Config
	cgroupBase string
	limitation string
	keeper     string
	memory     func() (uint64, error)
	pressure   func() (bool, error)
}

var _ verifyexec.Executor = (*Executor)(nil)

// ErrScopeUncertain means the caller must keep the slot busy: cgroup emptiness
// could not be verified.
var ErrScopeUncertain = errors.New("scope emptiness could not be verified")

// New selects the cgroup executor or the legacy guard if user systemd is
// unavailable. It creates no persistent systemd units.
func New(cfg Config) (*Executor, error) {
	if cfg.LegacyDir == "" {
		cfg.LegacyDir = defaultLegacy
	}
	if cfg.StateDir == "" {
		cfg.StateDir = filepath.Join(cfg.LegacyDir, "verify-admission")
	}
	if cfg.HeavyPath == "" {
		cfg.HeavyPath = "/home/tetra/Desktop/Projects/Tetra_Language/" +
			"tools/internal/verify/admission/legacy-heavy.sh"
	}
	for _, path := range []string{cfg.StateDir, cfg.LegacyDir, cfg.HeavyPath} {
		if !filepath.IsAbs(path) {
			return nil, fmt.Errorf("admission path must be absolute: %s", path)
		}
	}
	for _, path := range []string{cfg.StateDir, cfg.LegacyDir,
		filepath.Join(cfg.StateDir, "tickets"), filepath.Join(cfg.StateDir, "metrics"),
		filepath.Join(cfg.StateDir, "requests")} {
		if err := os.MkdirAll(path, 0o700); err != nil {
			return nil, err
		}
	}
	e := &Executor{cfg: cfg, memory: availableMemory, pressure: highMemoryPressure}
	if cfg.ForceLegacy {
		e.limitation = "legacy guard selected: descendants and live cgroups are not accounted"
		return e, nil
	}
	if _, err := exec.LookPath("systemd-run"); err != nil {
		e.limitation = "no user systemd: the legacy guard cannot account detached descendants"
		return e, nil
	}
	cmd := exec.Command("systemctl", "--user", "show", "--property=ControlGroup", "--value")
	output, err := cmd.Output()
	group := strings.TrimSpace(string(output))
	if err != nil || !strings.HasPrefix(group, "/") || strings.Contains(group, "..") {
		e.limitation = "no user systemd: the legacy guard cannot account detached descendants"
		return e, nil
	}
	e.cgroupBase = filepath.Join("/sys/fs/cgroup", strings.TrimPrefix(group, "/"),
		"tetraverify.slice")
	keeper, err := installKeeper(cfg.StateDir)
	if err != nil {
		return nil, err
	}
	e.keeper = keeper
	return e, nil
}

// Limitation explains when cgroup accounting is unavailable.
func (e *Executor) Limitation() string { return e.limitation }

// AvailableMemoryBytes returns the kernel's current MemAvailable value.
func AvailableMemoryBytes() (uint64, error) { return availableMemory() }

// Run queues and executes one named job. A normal nonzero command exit is an
// outcome; cancellation, incomplete accounting and infrastructure errors fail.
func (e *Executor) Run(ctx context.Context, j verifyexec.Job) (verifyexec.Outcome, error) {
	if j.ExactLane != "" {
		return verifyexec.Outcome{}, errors.New("admission: exact lane requires NewExact")
	}
	if err := validateJob(j); err != nil {
		return verifyexec.Outcome{}, err
	}
	if e.limitation != "" {
		if j.CPUBudgetSeconds != 0 {
			return verifyexec.Outcome{}, errors.New("legacy admission cannot enforce a CPU budget")
		}
		if len(j.InheritedFiles) != 0 {
			return verifyexec.Outcome{}, errors.New("legacy admission cannot pass inherited files")
		}
		if j.CompilerWeight == 0 {
			j.CompilerWeight = 1 // The legacy guard has no memory-only admission.
		}
		return e.runLegacy(ctx, j)
	}
	return e.runScope(ctx, j)
}

func validateJob(j verifyexec.Job) error {
	if j.CPUBudgetSeconds < 0 || math.IsNaN(j.CPUBudgetSeconds) ||
		math.IsInf(j.CPUBudgetSeconds, 0) {
		return errors.New("admission: CPU budget must be finite and nonnegative")
	}
	if len(j.Argv) == 0 || j.Argv[0] == "" {
		return errors.New("admission: empty command")
	}
	if len(j.InheritedFiles) > 4 {
		return errors.New("admission: too many inherited files")
	}
	for _, file := range j.InheritedFiles {
		if file == nil {
			return errors.New("admission: an inherited file is missing")
		}
	}
	if j.CompilerWeight < 0 || j.CompilerWeight > 4 || j.MemoryMiB < 0 ||
		uint64(j.MemoryMiB) > ^uint64(0)>>20 {
		return errors.New("admission: compiler weight must be 1..4 and memory nonnegative")
	}
	// A cold job that declares its memory may hold no compiler slot: a test
	// process measured below one compiler's memory. Memory alone admits it.
	if j.CompilerWeight == 0 && (j.Class != "cold" || j.MemoryMiB == 0 ||
		len(j.InheritedFiles) != 0) {
		return errors.New("admission: only a cold job with declared memory may hold no slot")
	}
	switch j.Class {
	case "interactive":
	case "merge", "cold":
		if j.CompilerWeight > 3 {
			return errors.New("admission: one compiler slot is reserved for interactive jobs")
		}
	default:
		return fmt.Errorf("admission: unknown class %q", j.Class)
	}
	return nil
}

func (e *Executor) runLegacy(ctx context.Context, j verifyexec.Job) (verifyexec.Outcome, error) {
	var out verifyexec.Outcome
	job := j
	if job.Env == nil {
		job.Env = os.Environ()
	}
	args, err := jobArgs(job)
	if err != nil {
		return out, err
	}
	readyR, readyW, err := os.Pipe()
	if err != nil {
		return out, err
	}
	defer readyR.Close()
	defer readyW.Close()
	args = append([]string{"/bin/sh", "-c", `printf x >&3; exec 3>&-; exec "$@"`, "guard"}, args...)
	cmd := exec.Command(e.cfg.HeavyPath, args...)
	cmd.Dir, cmd.Stdin, cmd.Stdout, cmd.Stderr = j.Dir, e.cfg.Stdin, j.Stdout, j.Stderr
	cmd.Env = append(os.Environ(), fmt.Sprintf("HEAVY_SLOTS=%d", j.CompilerWeight))
	cmd.ExtraFiles = []*os.File{readyW}
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	queued := time.Now()
	if err := cmd.Start(); err != nil {
		return out, err
	}
	readyW.Close()
	started := make(chan time.Time, 1)
	go func() {
		var one [1]byte
		if n, _ := readyR.Read(one[:]); n == 1 {
			started <- time.Now()
		} else {
			started <- time.Time{}
		}
	}()
	done := make(chan error, 1)
	go func() { done <- cmd.Wait() }()
	var runErr error
	select {
	case runErr = <-done:
		out.StartedAt = <-started
	case <-ctx.Done():
		_ = syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL)
		<-done
		out.EndedAt = time.Now()
		return out, errors.Join(ctx.Err(), ErrScopeUncertain)
	}
	out.EndedAt = time.Now()
	if out.StartedAt.IsZero() {
		return out, errors.New("legacy guard exited before starting the command")
	}
	out.QueueWait = out.StartedAt.Sub(queued)
	if cmd.ProcessState != nil {
		out.ExitCode = cmd.ProcessState.ExitCode()
	}
	var exit *exec.ExitError
	if runErr != nil && !errors.As(runErr, &exit) {
		return out, runErr
	}
	return out, nil
}
