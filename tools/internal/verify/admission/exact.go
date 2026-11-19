//go:build linux

package admission

import (
	"bufio"
	"context"
	"crypto/rand"
	_ "embed"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"syscall"
	"time"

	verifyexec "tetra_language/tools/internal/verify/exec"
)

const exactCgroupRoot = "/sys/fs/cgroup"
const exactCleanupTimeout = 5 * time.Second

//go:embed exact_anchor.py
var exactAnchor string

// ErrExactUnavailable means a kernel control required by exact admission is unavailable.
var ErrExactUnavailable = errors.New("exact cgroup admission unavailable")

// Exact is one admission session for a closed set of trusted co-lanes. It confines
// scheduler affinity and swap, but is not a sandbox for code that can change
// user cgroups or delegate work outside the session. It does not count compilers.
type Exact struct {
	lanes   map[string]*exactLane
	root    string
	jobs    string
	unit    string
	anchor  *os.File
	done    <-chan error
	custody func() error
	mu      sync.Mutex
	failed  error
	closed  bool
}

var _ verifyexec.Executor = (*Exact)(nil)

// NewExact creates a transient user scope. Each lane may use only its given
// logical CPUs and reserves all their physical siblings against other lanes.
// The caller must enroll all co-lanes here and close the session after all jobs.
func NewExact(ctx context.Context, cpuByLane map[string]string) (*Exact, error) {
	lanes, err := exactLayout(hostCPU, cpuByLane)
	if err != nil {
		return nil, err
	}
	return newExact(ctx, lanes)
}

func newExact(ctx context.Context, lanes map[string]*exactLane) (*Exact, error) {
	e := &Exact{lanes: lanes, unit: "tetraverify-exact-" + rand.Text() + ".scope"}
	if err := e.start(ctx); err != nil {
		return nil, fmt.Errorf("%w: %w", ErrExactUnavailable, err)
	}
	return e, nil
}

func (e *Exact) start(ctx context.Context) (err error) {
	ctx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	if err := ctx.Err(); err != nil {
		return err
	}
	anchorRead, anchorWrite, err := os.Pipe()
	if err != nil {
		return err
	}
	defer anchorRead.Close()
	defer func() {
		if err != nil {
			anchorWrite.Close()
		}
	}()
	readyRead, readyWrite, err := os.Pipe()
	if err != nil {
		return err
	}
	defer readyRead.Close()
	defer readyWrite.Close()
	cmd := exec.Command("/usr/bin/systemd-run", "--user", "--scope", "--quiet",
		"--expand-environment=no", "--unit="+e.unit, "--property=Delegate=cpuset cpu memory",
		"--property=CPUAccounting=yes", "--property=MemoryAccounting=yes",
		"--", "/usr/bin/python3", "-I", "-c", exactAnchor, e.unit)
	cmd.Stdin, cmd.Stdout, cmd.Stderr = anchorRead, readyWrite, os.Stderr
	if err := cmd.Start(); err != nil {
		return err
	}
	readyWrite.Close()
	anchorRead.Close()
	done := make(chan error, 1)
	go func() { done <- cmd.Wait() }()
	defer func() {
		if err != nil {
			anchorWrite.Close()
			err = errors.Join(err, stopExactScope(e.unit, e.root, done))
		}
	}()
	ready := make(chan string, 1)
	go func() {
		line, _ := bufio.NewReader(readyRead).ReadString('\n')
		ready <- strings.TrimSpace(line)
	}()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case group := <-ready:
		if !filepath.IsAbs(group) || filepath.Clean(group) != group ||
			filepath.Base(group) != e.unit {
			return errors.New("transient exact scope did not report its own cgroup")
		}
		e.root = filepath.Join(exactCgroupRoot, strings.TrimPrefix(group, "/"))
		e.jobs = e.root
	}
	if err := writeControl(e.root, "cgroup.subtree_control", "+cpuset +cpu +memory"); err != nil {
		return err
	}
	if err := exactDelegatedLanes(e.root, e.lanes); err != nil {
		return err
	}
	e.anchor, e.done = anchorWrite, done
	return ctx.Err()
}

func exactDelegatedLanes(group string, lanes map[string]*exactLane) error {
	effective, err := readControl(group, "cpuset.cpus.effective")
	if err != nil {
		return err
	}
	available, err := exactCPUList(effective)
	if err != nil {
		return err
	}
	for name, lane := range lanes {
		reserved, _ := exactCPUList(lane.reserved)
		for _, cpu := range reserved {
			if !slices.Contains(available, cpu) {
				return fmt.Errorf("exact lane %q: physical sibling CPU %d is not delegated", name, cpu)
			}
		}
	}
	return nil
}

// Close releases the transient scope. It refuses to close with active jobs.
func (e *Exact) Close() error {
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.closed {
		return e.failed
	}
	for _, lane := range e.lanes {
		if lane.busy {
			return errors.New("exact scope still has an active job")
		}
	}
	e.closed = true
	if e.custody != nil {
		e.failed = errors.Join(e.failed, e.custody())
		return e.failed
	}
	e.failed = errors.Join(e.failed, e.anchor.Close(), stopExactScope(e.unit, e.root, e.done))
	return e.failed
}

func stopExactScope(unit, group string, done <-chan error) error {
	ctx, cancel := context.WithTimeout(context.Background(), exactCleanupTimeout)
	defer cancel()
	stop := exec.CommandContext(ctx, "/usr/bin/systemctl", "--user", "stop", unit)
	diagnostic, stopErr := stop.CombinedOutput()
	select {
	case err := <-done:
		if group == "" {
			return errors.Join(ErrScopeUncertain, err, stopErr)
		}
	case <-ctx.Done():
		return errors.Join(ErrScopeUncertain, ctx.Err())
	}
	ticker := time.NewTicker(10 * time.Millisecond)
	defer ticker.Stop()
	for {
		_, err := os.Stat(group)
		if errors.Is(err, os.ErrNotExist) {
			return nil
		}
		if err != nil {
			return errors.Join(ErrScopeUncertain, err)
		}
		select {
		case <-ctx.Done():
			return errors.Join(ErrScopeUncertain, ctx.Err(),
				fmt.Errorf("exact scope %s still present (stop: %v, %s)", unit, stopErr, diagnostic))
		case <-ticker.C:
		}
	}
}

// Run executes the job born in a fresh cgroup. It never falls back to affinity,
// moves a running workload, or returns a receipt while descendants are alive.
func (e *Exact) Run(ctx context.Context, j verifyexec.Job) (out verifyexec.Outcome, err error) {
	return e.run(ctx, j, 0)
}

func (e *Exact) run(ctx context.Context, j verifyexec.Job, cpuLimit uint64) (
	out verifyexec.Outcome, err error,
) {
	if len(j.Argv) == 0 || j.Argv[0] == "" {
		return out, errors.New("exact admission: empty command")
	}
	if j.CompilerWeight != 0 || j.CPUBudgetSeconds != 0 ||
		j.MemoryMiB != 0 || len(j.InheritedFiles) != 0 {
		return out, errors.New("exact admission: legacy weights, budgets or inherited files requested")
	}
	if err := ctx.Err(); err != nil {
		return out, err
	}
	e.mu.Lock()
	lane, ok := e.lanes[j.ExactLane]
	switch {
	case e.closed:
		err = errors.New("exact admission session already closed")
	case e.failed != nil:
		err = e.failed
	case !ok:
		err = fmt.Errorf("unknown exact lane %q", j.ExactLane)
	case lane.busy:
		err = fmt.Errorf("exact lane %q still has an active job", j.ExactLane)
	default:
		lane.busy = true
	}
	e.mu.Unlock()
	if err != nil {
		return out, err
	}
	defer func() {
		e.mu.Lock()
		defer e.mu.Unlock()
		lane.busy = false
		if err != nil {
			e.failed = errors.Join(e.failed, err)
		}
	}()
	group := filepath.Join(e.jobs, "job-"+rand.Text())
	if err := os.Mkdir(group, 0o700); err != nil {
		return out, fmt.Errorf("%w: creating exact job cgroup: %w", ErrExactUnavailable, err)
	}
	defer func() {
		if cleanup := os.Remove(group); cleanup != nil {
			out.Exact = nil
			err = errors.Join(err, ErrScopeUncertain, cleanup)
		} else if out.Exact != nil {
			out.Exact.Removed = true
		}
	}()
	for _, control := range [][2]string{
		{"cpuset.cpus", lane.mask}, {"memory.swap.max", "0"}, {"cgroup.max.descendants", "0"},
	} {
		if err := writeControl(group, control[0], control[1]); err != nil {
			return out, fmt.Errorf("%w: %w", ErrExactUnavailable, err)
		}
	}
	kill, err := os.OpenFile(filepath.Join(group, "cgroup.kill"), os.O_WRONLY, 0)
	if err != nil {
		return out, fmt.Errorf("%w: %w", ErrExactUnavailable, err)
	}
	kill.Close()
	if _, _, err := exactEvidence(group, lane, true); err != nil {
		return out, fmt.Errorf("%w: %w", ErrExactUnavailable, err)
	}
	fd, err := os.Open(group)
	if err != nil {
		return out, err
	}
	defer fd.Close()
	argv, err := jobArgs(j)
	if err != nil {
		return out, err
	}
	cmd := exec.Command(argv[0], argv[1:]...)
	cmd.Dir, cmd.Stdout, cmd.Stderr = j.Dir, j.Stdout, j.Stderr
	cmd.SysProcAttr = &syscall.SysProcAttr{UseCgroupFD: true, CgroupFD: int(fd.Fd())}
	ctx, cancel := context.WithCancelCause(ctx)
	defer cancel(nil)
	replay, err := registerExactReplayLeaf(ctx, j, group, fd)
	if err != nil {
		return out, err
	}
	if replay != nil {
		defer replay.invalidate()
	}
	if err := ctx.Err(); err != nil {
		return out, err
	}
	out.StartedAt = time.Now()
	if err := cmd.Start(); err != nil {
		return out, fmt.Errorf("%w: start %s in exact cgroup: %w", ErrExactUnavailable, j.Name, err)
	}
	if cpuLimit > 0 {
		watched := make(chan struct{})
		go func() {
			defer close(watched)
			watchExactJobCPU(ctx, group, cpuLimit, cancel)
		}()
		defer func() {
			cancel(nil)
			<-watched
		}()
	}
	wait := make(chan error, 1)
	go func() { wait <- cmd.Wait() }()
	var done <-chan error = wait
	var runErr error
	select {
	case runErr = <-done:
		done = nil
	case <-ctx.Done():
		runErr = context.Cause(ctx)
	}
	if runErr == nil || ctx.Err() == nil {
		var exit *exec.ExitError
		if runErr == nil || errors.As(runErr, &exit) {
			out.ExitCode = cmd.ProcessState.ExitCode()
			runErr = waitExactEmpty(ctx, group)
			if runErr != nil && ctx.Err() != nil {
				runErr = context.Cause(ctx)
			}
		}
	}
	replay.invalidate()
	if runErr != nil {
		cleanup := killExact(group, done)
		if cleanup != nil || !errors.Is(runErr, ErrExactCPUBudget) {
			return out, errors.Join(runErr, cleanup)
		}
	}
	evidence, metrics, err := exactEvidence(group, lane, false)
	if err != nil {
		return out, err
	}
	out.Exact = evidence
	out.Exact.CPUUsec = uint64(metrics.CPUUsec)
	out.MemoryPeakBytes, out.CPUSeconds = metrics.MemoryPeakBytes, float64(metrics.CPUUsec)/1e6
	out.SwapAccounted = true
	out.EndedAt = time.Now()
	if cpuLimit > 0 && out.Exact.CPUUsec > cpuLimit {
		out.CPUBudgetExceeded = true
		if runErr != nil {
			out.ExitCode = -1
		}
		return out, fmt.Errorf("%w: job used %d µs, limit %d µs",
			ErrExactCPUBudget, out.Exact.CPUUsec, cpuLimit)
	}
	if runErr != nil {
		return out, runErr
	}
	return out, nil
}

func watchExactJobCPU(ctx context.Context, group string, limit uint64,
	stop context.CancelCauseFunc,
) {
	ticker := time.NewTicker(20 * time.Millisecond)
	defer ticker.Stop()
	for {
		used, err := exactCPUUsec(group)
		if err != nil {
			stop(err)
			return
		}
		if used > limit {
			stop(fmt.Errorf("%w: job used %d µs, limit %d µs", ErrExactCPUBudget, used, limit))
			return
		}
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}

func exactCPUUsec(group string) (uint64, error) {
	stat, err := exactCounters(group, "cpu.stat", "usage_usec")
	return stat["usage_usec"], err
}

func waitExactEmpty(ctx context.Context, group string) error {
	t := time.NewTicker(10 * time.Millisecond)
	defer t.Stop()
	for {
		live, err := populated(group)
		if err != nil || !live {
			return err
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-t.C:
		}
	}
}

func killExact(group string, done <-chan error) error {
	ctx, cancel := context.WithTimeout(context.Background(), exactCleanupTimeout)
	defer cancel()
	if err := writeControl(group, "cgroup.kill", "1"); err != nil {
		return errors.Join(ErrScopeUncertain, err)
	}
	if done != nil {
		select {
		case <-done:
		case <-ctx.Done():
			return errors.Join(ErrScopeUncertain, ctx.Err())
		}
	}
	if err := waitExactEmpty(ctx, group); err != nil {
		return errors.Join(ErrScopeUncertain, err)
	}
	return nil
}

func writeControl(group, name, value string) error {
	path := filepath.Join(group, name)
	f, err := os.OpenFile(path, os.O_WRONLY, 0)
	if err != nil {
		return err
	}
	_, err = f.WriteString(value + "\n")
	return errors.Join(err, f.Close())
}
