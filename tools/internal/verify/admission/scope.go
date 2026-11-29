//go:build linux

package admission

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"tetra_language/internal/strictjson"
	verifyexec "tetra_language/tools/internal/verify/exec"
)

const scopeWrapper = `
keep="$5"
for path in /proc/self/fd/*; do
  fd="${path##*/}"
  if [[ "$fd" =~ ^[0-9]+$ ]] && (( fd > 4 + keep )); then
    eval "exec ${fd}>&-"
  fi
done
/usr/bin/python3 "$1" "$2" "$3" "$4" "$6" &
shift 6
exec 3>&-
if ! IFS= read -r admitted <&4; then exit 125; fi
exec 4<&-
if [ "$admitted" != go ]; then exit 125; fi
exec "$@"
`

type scopeMetric struct {
	MemoryPeakBytes int64  `json:"memory_peak_bytes"`
	CPUUsec         int64  `json:"cpu_usec"`
	SwapAccounted   bool   `json:"swap_accounted"`
	SwapInPages     uint64 `json:"swap_in_pages"`
	SwapOutPages    uint64 `json:"swap_out_pages"`
}

func (e *Executor) runScope(ctx context.Context,
	j verifyexec.Job) (out verifyexec.Outcome, err error) {
	argv, err := jobArgs(j)
	if err != nil {
		return out, err
	}
	queuedAt := time.Now()
	t, err := e.enqueue(j.Class)
	if err != nil {
		return out, err
	}
	defer func() {
		if cleanup := e.removeTicket(t.Path); cleanup != nil && err == nil {
			err = cleanup
		}
	}()
	lastReason := ""
	var lastReport time.Time
	for {
		if err := ctx.Err(); err != nil {
			return out, err
		}
		w, err := e.watch()
		if err != nil {
			return out, err
		}
		lock, err := lockState(e.cfg.StateDir)
		if err != nil {
			w.close()
			return out, err
		}
		waiters, err := e.tickets()
		var live []scope
		var used int
		if err == nil {
			live, used, err = e.scopes()
		}
		if err != nil {
			lock.Close()
			w.close()
			return out, err
		}
		reason := ""
		if !atHead(waiters, t.ID, j.CompilerWeight == 0) {
			reason = "queue"
		} else {
			limit := 4
			if j.Class != "interactive" {
				limit = 3
			}
			if used+j.CompilerWeight > limit {
				reason = "compiler slots"
			} else {
				required, memErr := e.requiredMemory(j.Class, j.CompilerWeight, j.MemoryMiB, len(live) == 0)
				available, availErr := e.memory()
				if memErr != nil {
					err = memErr
				} else if availErr != nil {
					err = availErr
				} else if available < required || available-required < 2<<30 {
					reason = "memory"
				} else {
					var high bool
					high, err = e.pressure()
					if high {
						reason = "memory pressure"
					}
				}
			}
		}
		var slots []*os.File
		if err == nil && reason == "" && j.CompilerWeight != 0 {
			slots, err = e.trySlots(j.CompilerWeight)
			if err == nil && len(slots) == 0 {
				reason = "legacy compiler slots"
			}
		}
		if err != nil {
			closeFiles(slots)
			lock.Close()
			w.close()
			return out, err
		}
		if reason == "" {
			unit := fmt.Sprintf("tetraverify-%s-w%d-%s.scope", j.Class[:1], j.CompilerWeight, t.ID)
			cmd, done, gate, launchErr := e.launch(ctx, j, argv, unit, slots)
			closeFiles(slots)
			if launchErr == nil {
				launchErr = removeTicket(t.Path)
			}
			if launchErr != nil && cmd != nil {
				if gate != nil {
					gate.Close()
				}
				_ = removeTicket(t.Path)
			}
			lock.Close()
			w.close()
			if launchErr != nil {
				if cmd != nil {
					launchErr = e.abortScope(unit, done, launchErr)
				}
				return out, launchErr
			}
			started := time.Now()
			startErr := ctx.Err()
			if startErr == nil && e.cfg.OnStart != nil {
				var ids []int
				ids, startErr = slotIDs(slots)
				if startErr == nil {
					startErr = e.cfg.OnStart(started, ids)
				}
			}
			if startErr == nil {
				startErr = ctx.Err()
			}
			if startErr == nil {
				_, startErr = gate.WriteString("go\n")
			}
			gate.Close()
			if startErr != nil {
				return out, e.abortScope(unit, done, startErr)
			}
			out.StartedAt, out.QueueWait = started, started.Sub(queuedAt)
			return e.finish(ctx, cmd, done, unit, out, j.CPUBudgetSeconds)
		}
		if err = w.add(live, waiters); err != nil && !errors.Is(err, errWake) {
			lock.Close()
			w.close()
			return out, err
		}
		lock.Close()
		if reason != lastReason || time.Since(lastReport) >= 30*time.Second {
			e.reportWait(j, reason, time.Since(queuedAt))
			lastReason, lastReport = reason, time.Now()
		}
		if errors.Is(err, errWake) {
			w.close()
			continue
		}
		err = w.wait(ctx)
		w.close()
		if err != nil {
			return out, err
		}
	}
}

// atHead reports whether the ticket may be admitted now. The queue is strict
// within the order of classes, with one exception: a job that holds no slot
// may pass cold jobs ahead of it, because they wait for slots it does not use.
// It never passes an interactive or merge job.
func atHead(waiters []ticket, id string, slotless bool) bool {
	for _, waiter := range waiters {
		if waiter.ID == id {
			return true
		}
		if !slotless || waiter.Class != "cold" {
			return false
		}
	}
	return false
}

func (e *Executor) reportWait(j verifyexec.Job, resource string, age time.Duration) {
	if e.cfg.OnWait != nil {
		e.cfg.OnWait(Wait{Resource: resource, Age: age})
	} else {
		output := j.Stderr
		if output == nil {
			output = os.Stderr
		}
		fmt.Fprintf(output, "[verify] waiting for %s (%s)\n", resource, age.Round(time.Second))
	}
}

func jobArgs(j verifyexec.Job) ([]string, error) {
	args := append([]string(nil), j.Argv...)
	if !strings.ContainsRune(args[0], '/') {
		var path string
		var err error
		if j.Env == nil {
			path, err = exec.LookPath(args[0])
		} else {
			path, err = jobExecutable(args[0], j.Env)
		}
		if err != nil {
			return nil, err
		}
		args[0] = path
	}
	if j.Env != nil {
		args = append(append([]string{"/usr/bin/env", "-i"}, j.Env...), args...)
	}
	return args, nil
}

func jobExecutable(name string, env []string) (string, error) {
	var path string
	for _, item := range env {
		if value, ok := strings.CutPrefix(item, "PATH="); ok {
			path = value
		}
	}
	if path == "" {
		return "", errors.New("admission: job PATH is empty")
	}
	dirs := filepath.SplitList(path)
	for _, dir := range dirs {
		if !filepath.IsAbs(dir) {
			return "", errors.New("admission: job PATH must contain absolute directories")
		}
	}
	for _, dir := range dirs {
		candidate := filepath.Join(dir, name)
		info, err := os.Stat(candidate)
		if os.IsNotExist(err) {
			continue
		}
		if err != nil {
			return "", err
		}
		if info.Mode().IsRegular() && info.Mode()&0o111 != 0 {
			return candidate, nil
		}
	}
	return "", fmt.Errorf("admission: %s not found in job PATH", name)
}

func (e *Executor) launch(ctx context.Context, j verifyexec.Job, argv []string,
	unit string, slots []*os.File) (*exec.Cmd, <-chan error, *os.File, error) {
	readyR, readyW, err := os.Pipe()
	if err != nil {
		return nil, nil, nil, err
	}
	defer readyR.Close()
	defer readyW.Close()
	gateR, gateW, err := os.Pipe()
	if err != nil {
		return nil, nil, nil, err
	}
	defer gateR.Close()
	keepGate := false
	defer func() {
		if !keepGate {
			gateW.Close()
		}
	}()
	args := []string{"--user", "--scope", "--quiet", "--expand-environment=no",
		"--slice=tetraverify.slice", "--unit=" + unit}
	if j.NoSwap {
		args = append(args, "--property=MemorySwapMax=0")
	}
	args = append(args, "--", "/bin/bash", "-c",
		scopeWrapper, "verify-scope",
		e.keeper, e.cfg.StateDir, unit, j.Class,
		strconv.Itoa(j.CompilerWeight+len(j.InheritedFiles)),
		strconv.FormatFloat(j.CPUBudgetSeconds, 'g', -1, 64))
	args = append(args, argv...)
	cmd := exec.Command("systemd-run", args...)
	cmd.Dir, cmd.Stdin, cmd.Stdout, cmd.Stderr = j.Dir, e.cfg.Stdin, j.Stdout, j.Stderr
	cmd.ExtraFiles = append([]*os.File{readyW, gateR}, slots...)
	cmd.ExtraFiles = append(cmd.ExtraFiles, j.InheritedFiles...)
	if err := cmd.Start(); err != nil {
		return nil, nil, nil, err
	}
	readyW.Close()
	gateR.Close()
	done := make(chan error, 1)
	go func() { done <- cmd.Wait() }()
	ready := make(chan string, 1)
	go func() {
		line, _ := bufio.NewReader(readyR).ReadString('\n')
		ready <- line
	}()
	timer := time.NewTimer(15 * time.Second)
	defer timer.Stop()
	select {
	case line := <-ready:
		if line != "READY\n" {
			return cmd, done, nil, errors.New("scope keeper did not become ready")
		}
	case <-ctx.Done():
		return cmd, done, nil, ctx.Err()
	case <-timer.C:
		return cmd, done, nil, errors.New("scope creation timed out")
	}
	keepGate = true
	return cmd, done, gateW, nil
}

func slotIDs(slots []*os.File) ([]int, error) {
	ids := make([]int, 0, len(slots))
	for _, f := range slots {
		id, err := strconv.Atoi(strings.TrimPrefix(filepath.Base(f.Name()), "slot"))
		if err != nil || id < 1 || id > 4 {
			return nil, errors.New("invalid legacy slot identity")
		}
		ids = append(ids, id)
	}
	return ids, nil
}

func (e *Executor) abortScope(unit string, done <-chan error, cause error) error {
	e.killScope(unit)
	<-done
	if err := e.waitEmpty(context.Background(), unit); err != nil {
		return errors.Join(cause, ErrScopeUncertain, err)
	}
	return cause
}

func (e *Executor) finish(ctx context.Context, cmd *exec.Cmd, done <-chan error, unit string,
	out verifyexec.Outcome, cpuBudget float64) (verifyexec.Outcome, error) {
	waitCtx, cancelWait := context.WithCancel(ctx)
	defer cancelWait()
	monitorCtx, stopMonitor := context.WithCancel(context.Background())
	defer stopMonitor()
	alerts := make(chan budgetAlert, 1)
	monitorDone := make(chan struct{})
	if cpuBudget > 0 {
		go func() {
			defer close(monitorDone)
			e.watchBudget(monitorCtx, unit, cpuBudget, alerts, cancelWait)
		}()
	} else {
		close(monitorDone)
	}
	var runErr error
	var alert *budgetAlert
	select {
	case runErr = <-done:
	case a := <-alerts:
		alert = &a
		e.killScope(unit)
		runErr = <-done
	case <-ctx.Done():
		e.killScope(unit)
		<-done
		if err := e.waitEmpty(context.Background(), unit); err != nil {
			return out, errors.Join(ctx.Err(), ErrScopeUncertain, err)
		}
		out.EndedAt = time.Now()
		return out, ctx.Err()
	}
	emptyCtx := waitCtx
	if alert != nil {
		emptyCtx = context.Background()
	}
	if err := e.waitEmpty(emptyCtx, unit); err != nil {
		if ctx.Err() != nil {
			e.killScope(unit)
			if emptyErr := e.waitEmpty(context.Background(), unit); emptyErr != nil {
				return out, errors.Join(ctx.Err(), ErrScopeUncertain, emptyErr)
			}
			return out, ctx.Err()
		}
		select {
		case a := <-alerts:
			alert = &a
			e.killScope(unit)
			if emptyErr := e.waitEmpty(context.Background(), unit); emptyErr != nil {
				return out, errors.Join(a.err, ErrScopeUncertain, emptyErr)
			}
		default:
			return out, errors.Join(ErrScopeUncertain, err)
		}
	}
	stopMonitor()
	<-monitorDone
	if alert == nil {
		select {
		case a := <-alerts:
			alert = &a
		default:
		}
	}
	out.EndedAt = time.Now()
	if alert != nil {
		if alert.err != nil {
			return out, fmt.Errorf("CPU budget monitoring failed: %w", alert.err)
		}
		out.ExitCode = -1
		out.CPUBudgetExceeded = true
		out.CPUSeconds = float64(alert.metric.CPUUsec) / 1e6
		out.MemoryPeakBytes = alert.metric.MemoryPeakBytes
		out.SwapAccounted = alert.metric.SwapAccounted
		out.SwapInPages, out.SwapOutPages = alert.metric.SwapInPages, alert.metric.SwapOutPages
		return out, nil
	}
	if cpuBudget > 0 {
		path := filepath.Join(e.cfg.StateDir, "metrics", unit+".budget-exceeded.json")
		if raw, err := os.ReadFile(path); err == nil {
			var metric scopeMetric
			if strictjson.DecodeExtensible(raw, &metric, strictjson.UnlimitedLimits()) != nil ||
				metric.MemoryPeakBytes <= 0 ||
				float64(metric.CPUUsec)/1e6 <= cpuBudget {
				return out, errors.New("CPU budget accounting is invalid")
			}
			out.ExitCode = -1
			out.CPUBudgetExceeded = true
			out.CPUSeconds = float64(metric.CPUUsec) / 1e6
			out.MemoryPeakBytes = metric.MemoryPeakBytes
			out.SwapAccounted = metric.SwapAccounted
			out.SwapInPages, out.SwapOutPages = metric.SwapInPages, metric.SwapOutPages
			return out, nil
		} else if !errors.Is(err, os.ErrNotExist) {
			return out, fmt.Errorf("CPU budget accounting unavailable: %w", err)
		}
	}
	if cmd.ProcessState != nil {
		out.ExitCode = cmd.ProcessState.ExitCode()
	}
	var exit *exec.ExitError
	if runErr != nil && !errors.As(runErr, &exit) {
		return out, runErr
	}
	raw, err := os.ReadFile(filepath.Join(e.cfg.StateDir, "metrics", unit+".json"))
	if err != nil {
		return out, fmt.Errorf("scope accounting incomplete: %w", err)
	}
	var metric scopeMetric
	if err := strictjson.DecodeExtensible(raw, &metric, strictjson.UnlimitedLimits()); err != nil ||
		metric.MemoryPeakBytes <= 0 || metric.CPUUsec < 0 {
		return out, errors.New("scope accounting is invalid or incomplete")
	}
	out.MemoryPeakBytes = metric.MemoryPeakBytes
	out.CPUSeconds = float64(metric.CPUUsec) / 1e6
	out.CPUBudgetExceeded = cpuBudget > 0 && out.CPUSeconds > cpuBudget
	out.SwapAccounted = metric.SwapAccounted
	out.SwapInPages, out.SwapOutPages = metric.SwapInPages, metric.SwapOutPages
	return out, nil
}

func (e *Executor) waitEmpty(ctx context.Context, unit string) error {
	path := filepath.Join(e.cgroupBase, unit)
	for {
		w, err := e.watch()
		if err != nil {
			return err
		}
		live, err := populated(path)
		if errors.Is(err, os.ErrNotExist) || err == nil && !live {
			w.close()
			return nil
		}
		if errors.Is(err, errCgroupDying) {
			err = w.wait(ctx)
			w.close()
			if err != nil {
				return err
			}
			continue
		}
		if err != nil {
			w.close()
			return err
		}
		err = w.add([]scope{{path: path}}, nil)
		if errors.Is(err, errWake) {
			w.close()
			continue
		}
		if err == nil {
			err = w.wait(ctx)
		}
		w.close()
		if err != nil {
			return err
		}
	}
}

func (e *Executor) killScope(unit string) {
	cmd := exec.Command("systemctl", "--user", "kill", "--kill-whom=all", "--signal=SIGKILL", unit)
	_ = cmd.Run()
}
