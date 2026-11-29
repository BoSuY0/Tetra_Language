//go:build linux

package admission

import (
	"context"
	"encoding/json"
	"fmt"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"

	verifyexec "tetra_language/tools/internal/verify/exec"
)

func TestAdmissionRejectsUnsupportedCPUBudgets(t *testing.T) {
	for _, budget := range []float64{-1, math.NaN(), math.Inf(1)} {
		job := verifyexec.Job{Argv: []string{"/bin/true"}, Class: "interactive",
			CompilerWeight: 1, CPUBudgetSeconds: budget}
		if err := validateJob(job); err == nil {
			t.Fatalf("accepted budget %v", budget)
		}
	}
	e := &Executor{limitation: "legacy"}
	_, err := e.Run(context.Background(), verifyexec.Job{Argv: []string{"/bin/true"},
		Class: "interactive", CompilerWeight: 1, CPUBudgetSeconds: 1})
	if err == nil {
		t.Fatal("legacy admission accepted an unenforceable budget")
	}
}

func TestScopeRemovedAcceptsOnlyAGoneOrDyingCgroup(t *testing.T) {
	present := t.TempDir()
	gone := filepath.Join(present, "gone")
	cases := []struct {
		name string
		dir  string
		err  error
		want bool
	}{
		{"read succeeded", present, nil, false},
		{"dying cgroup", present, fmt.Errorf("open cpu.stat: %w", syscall.ENODEV), true},
		{"directory gone", gone, fmt.Errorf("open cpu.stat: %w", os.ErrNotExist), true},
		{"file missing from a live directory", present,
			fmt.Errorf("open cpu.stat: %w", os.ErrNotExist), false},
		{"permission failure", present, fmt.Errorf("open cpu.stat: %w", os.ErrPermission), false},
	}
	for _, c := range cases {
		if got := scopeRemoved(c.dir, c.err); got != c.want {
			t.Fatalf("%s: scopeRemoved = %v, want %v", c.name, got, c.want)
		}
	}
}

func TestScopeStats(t *testing.T) {
	dir := t.TempDir()
	for name, contents := range map[string]string{
		"cpu.stat":    "usage_usec 12345\nuser_usec 10000\n",
		"memory.stat": "pswpin 3\npswpout 4\n",
		"memory.peak": "8192\n",
	} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(contents), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	metric, err := readScopeCPU(dir)
	if err != nil {
		t.Fatal(err)
	}
	readScopeMemory(dir, &metric)
	if metric.CPUUsec != 12345 || metric.MemoryPeakBytes != 8192 ||
		!metric.SwapAccounted || metric.SwapInPages != 3 || metric.SwapOutPages != 4 {
		t.Fatalf("metric = %+v", metric)
	}
	if err := os.WriteFile(filepath.Join(dir, "cpu.stat"), []byte("broken\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := readScopeCPU(dir); err == nil {
		t.Fatal("malformed CPU accounting was accepted")
	}
}

func TestAdmissionBudgetStopsDetachedDescendant(t *testing.T) {
	e := integrationExecutor(t)
	dir := t.TempDir()
	pidFile := filepath.Join(dir, "descendant.pid")
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	job := verifyexec.Job{Class: "interactive", CompilerWeight: 1, MemoryMiB: 64,
		CPUBudgetSeconds: 0.3, Argv: []string{"/bin/sh", "-c",
			`setsid /bin/sh -c 'echo $$ > "$1"; while :; do :; done' child "$1" & wait`,
			"parent", pidFile}}
	out, err := e.Run(ctx, job)
	if err != nil || !out.CPUBudgetExceeded || out.CPUSeconds < job.CPUBudgetSeconds {
		t.Fatalf("out=%+v err=%v", out, err)
	}
	if _, err := os.ReadFile(pidFile); err != nil {
		t.Fatalf("descendant did not start: %v", err)
	}
}

func TestAdmissionBudgetContinuesAfterLeaderExit(t *testing.T) {
	e := integrationExecutor(t)
	dir := t.TempDir()
	pidFile := filepath.Join(dir, "descendant.pid")
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	job := verifyexec.Job{Class: "interactive", CompilerWeight: 1, MemoryMiB: 64,
		CPUBudgetSeconds: 0.3, Argv: []string{"/bin/sh", "-c",
			`setsid /bin/sh -c 'echo $$ > "$1"; while :; do :; done' child "$1" ` +
				`>/dev/null 2>&1 </dev/null &`, "parent", pidFile}}
	out, err := e.Run(ctx, job)
	if err != nil || !out.CPUBudgetExceeded || out.CPUSeconds < job.CPUBudgetSeconds {
		t.Fatalf("out=%+v err=%v", out, err)
	}
	if _, err := os.ReadFile(pidFile); err != nil {
		t.Fatalf("descendant did not start: %v", err)
	}
}

func TestAdmissionBudgetSurvivesOwnerDeath(t *testing.T) {
	if os.Getenv("TETRA_BUDGET_OWNER_CHILD") == "1" {
		e, err := New(Config{})
		if err != nil {
			t.Fatal(err)
		}
		_, err = e.Run(context.Background(), verifyexec.Job{Class: "interactive",
			CompilerWeight: 1, MemoryMiB: 64, CPUBudgetSeconds: 1.5,
			Argv: []string{"/bin/sh", "-c",
				`setsid /bin/sh -c 'printf "%s\n" "$$" > "$1"; while :; do :; done' ` +
					`child "$1" & wait`, "parent", os.Getenv("TETRA_BUDGET_READY")}})
		if err != nil {
			t.Fatal(err)
		}
		return
	}
	e := integrationExecutor(t)
	ready := fifo(t, t.TempDir(), "ready")
	pidResult := readFIFO(ready)
	owner := exec.Command(os.Args[0], "-test.run=^TestAdmissionBudgetSurvivesOwnerDeath$")
	owner.Env = append(os.Environ(), "TETRA_BUDGET_OWNER_CHILD=1", "TETRA_BUDGET_READY="+ready)
	if err := owner.Start(); err != nil {
		t.Fatal(err)
	}
	defer owner.Process.Kill()
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	pid := fifoPID(t, ctx, pidResult)
	fd, _, errno := syscall.Syscall(sysPidfdOpen, uintptr(pid), 0, 0)
	if errno != 0 {
		t.Fatal(errno)
	}
	defer syscall.Close(int(fd))
	raw, err := os.ReadFile(filepath.Join("/proc", fmt.Sprint(pid), "cgroup"))
	if err != nil {
		t.Fatal(err)
	}
	unit := filepath.Base(strings.TrimSpace(strings.TrimPrefix(string(raw), "0::")))
	if !scopeName.MatchString(unit) {
		t.Fatalf("unexpected scope: %s", unit)
	}
	defer e.killScope(unit)
	marker := filepath.Join(e.cfg.StateDir, "metrics", unit+".budget-exceeded.json")
	if _, err := os.Stat(marker); !os.IsNotExist(err) {
		t.Fatalf("budget fired before owner death: %v", err)
	}
	if err := owner.Process.Kill(); err != nil {
		t.Fatal(err)
	}
	_ = owner.Wait()
	waitPID(t, ctx, int(fd))
	if err := e.waitEmpty(ctx, unit); err != nil {
		t.Fatal(err)
	}
	raw, err = os.ReadFile(marker)
	if err != nil {
		t.Fatal(err)
	}
	var metric scopeMetric
	if err := json.Unmarshal(raw, &metric); err != nil || metric.CPUUsec <= 1_500_000 {
		t.Fatalf("budget marker=%+v err=%v", metric, err)
	}
}
