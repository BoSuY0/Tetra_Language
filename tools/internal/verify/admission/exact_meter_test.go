//go:build linux

package admission

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sync/atomic"
	"testing"
	"time"

	verifyexec "tetra_language/tools/internal/verify/exec"
)

type fakeExactBackend struct {
	cpu atomic.Uint64
	job func(context.Context, verifyexec.Job, uint64) (verifyexec.Outcome, error)
}

func (b *fakeExactBackend) run(ctx context.Context, j verifyexec.Job, limit uint64) (
	verifyexec.Outcome, error,
) {
	return b.job(ctx, j, limit)
}

func (b *fakeExactBackend) cpuUsec() (uint64, error) { return b.cpu.Load(), nil }
func (b *fakeExactBackend) Close() error             { return nil }

func meterSpec(cpus ...string) ExactMeterSpec {
	return ExactMeterSpec{
		Lanes: []ExactLaneSpec{
			{"prep", cpus[0], ExactWork}, {"side", cpus[1], ExactWork},
			{"q1", cpus[0], ExactQuiet}, {"q2", cpus[1], ExactQuiet}, {"q3", cpus[2], ExactQuiet},
		},
		MaxJobs: 2, MaxWeight: 2, MemoryHintLimitBytes: 2 << 20,
		MemoryReserveBytes: 1 << 20, MaxMemoryPSIAvg10: 10,
	}
}

func meterFixture(t *testing.T) (string, ExactMeterSpec) {
	t.Helper()
	root := t.TempDir()
	for i, mask := range []string{"0-1", "0-1", "2-3", "2-3", "4-5", "4-5"} {
		p := filepath.Join(root, fmt.Sprintf("cpu%d", i), "topology")
		if err := os.MkdirAll(p, 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(p, "thread_siblings_list"),
			[]byte(mask+"\n"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(filepath.Join(root, "online"), []byte("0-5\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	return root, meterSpec("0", "2", "4")
}

func TestExactMeterInfeasibleLayout(t *testing.T) {
	root, spec := meterFixture(t)
	if _, _, err := prepareExactMeter(root, spec); err != nil {
		t.Fatal(err)
	}
	spec.Lanes[1].CPUs = "1"
	if _, _, err := prepareExactMeter(root, spec); err == nil {
		t.Fatal("accepted overlapping work lanes")
	}
	spec.Lanes[1].CPUs = "2"
	spec.Lanes[4].CPUs = "4,2"
	if _, _, err := prepareExactMeter(root, spec); err == nil {
		t.Fatal("accepted overlapping quiet lanes")
	}
	spec.Lanes = spec.Lanes[:4]
	if _, _, err := prepareExactMeter(root, spec); err == nil {
		t.Fatal("accepted fewer than three quiet cores")
	}
}

func TestExactMeterSharedReservationsAndQuietDrain(t *testing.T) {
	root, spec := meterFixture(t)
	m, layout, err := prepareExactMeter(root, spec)
	if err != nil {
		t.Fatal(err)
	}
	m.summary.PayloadCgroup = "/test/payload"
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	first := make(chan struct{})
	started := make(chan string, 3)
	var b fakeExactBackend
	b.job = func(ctx context.Context, j verifyexec.Job, limit uint64) (verifyexec.Outcome, error) {
		if j.MemoryMiB != 0 || j.CompilerWeight != 0 || j.CPUBudgetSeconds != 0 || limit != 1_000 {
			return verifyexec.Outcome{}, fmt.Errorf("request was not correctly consumed: %+v", j)
		}
		started <- j.Name
		if j.Name == "first" {
			select {
			case <-first:
			case <-ctx.Done():
				return verifyexec.Outcome{}, ctx.Err()
			}
		}
		b.cpu.Add(100)
		lane := layout[j.ExactLane]
		return verifyexec.Outcome{SwapAccounted: true, Exact: &verifyexec.ExactScope{
			Cgroup: "/test/payload/" + j.Name, CPUUsec: 100, Removed: true,
			EffectiveCPUs: lane.mask, ReservedCPUs: lane.reserved,
			SwapEvents: map[string]uint64{"high": 0, "max": 0, "fail": 0},
		}}, nil
	}
	m.start(ctx, &b, func() (uint64, float64, error) { return 8 << 20, 2, nil })
	type result struct {
		out verifyexec.Outcome
		err error
	}
	run := func(name, lane string, weight, mib int) result {
		out, err := m.Run(ctx, verifyexec.Job{ExactLane: lane, Name: name,
			Argv: []string{"fixture"}, CompilerWeight: weight, MemoryMiB: mib, CPUBudgetSeconds: .001})
		return result{out, err}
	}
	results := make(chan result, 3)
	go func() { results <- run("first", "prep", 2, 2) }()
	select {
	case <-started:
	case <-ctx.Done():
		t.Fatal(ctx.Err())
	}
	if r := run("early-quiet", "q1", 0, 1); r.err == nil {
		t.Fatal("early quiet job admitted")
	}
	go func() { results <- run("second", "side", 1, 1) }()
	waitMeter(t, ctx, m, func() bool { return m.pending == 2 })
	barrier := make(chan error, 1)
	go func() { barrier <- m.BeginQuiet(ctx) }()
	waitMeter(t, ctx, m, func() bool { return m.draining })
	if r := run("late-work", "prep", 0, 1); r.err == nil {
		t.Fatal("late work entered a draining phase")
	}
	select {
	case name := <-started:
		t.Fatalf("reservation overlap allowed %s", name)
	default:
	}
	close(first)
	var outcomes []verifyexec.Outcome
	for i := 0; i < 2; i++ {
		r := <-results
		if r.err != nil {
			t.Fatal(r.err)
		}
		outcomes = append(outcomes, r.out)
	}
	if err := <-barrier; err != nil {
		t.Fatal(err)
	}
	quiet := run("quiet", "q1", 0, 1)
	if quiet.err != nil {
		t.Fatal(quiet.err)
	}
	outcomes = append(outcomes, quiet.out)
	summary, err := m.Close()
	if err != nil || summary.Jobs != 3 || summary.PeakWeight != 2 || summary.TotalCPUUsec != 300 {
		t.Fatalf("summary=%+v err=%v", summary, err)
	}
	if err := verifyExactMeter(root, spec, summary, outcomes); err != nil {
		t.Fatal(err)
	}
	outcomes[2].ExactMeter.Admitted = summary.QuietBarrier
	if err := verifyExactMeter(root, spec, summary, outcomes); err == nil {
		t.Fatal("verifier accepted forged quiet evidence")
	}
}

func waitMeter(t *testing.T, ctx context.Context, m *ExactMeter, ready func() bool) {
	t.Helper()
	tick := time.NewTicker(time.Millisecond)
	defer tick.Stop()
	for {
		m.mu.Lock()
		ok := ready()
		m.mu.Unlock()
		if ok {
			return
		}
		select {
		case <-ctx.Done():
			t.Fatal(ctx.Err())
		case <-tick.C:
		}
	}
}

func TestExactMeterRejectsPressureAndMissingScope(t *testing.T) {
	root, spec := meterFixture(t)
	spec.TotalCPUBudgetSeconds = .0001
	cases := []struct {
		name      string
		available uint64
		pressure  float64
		used      uint64
		launch    bool
	}{
		{"below reserve", 0, 0, 0, false},
		{"unavailable hint headroom", 1 << 20, 0, 0, false},
		{"host pressure", 8 << 20, 11, 0, false},
		{"missing scope", 8 << 20, 0, 0, true},
		{"aggregate CPU cap", 8 << 20, 0, 200, true},
	}
	for _, tt := range cases {
		t.Run(tt.name, func(t *testing.T) {
			m, _, err := prepareExactMeter(root, spec)
			if err != nil {
				t.Fatal(err)
			}
			ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
			defer cancel()
			launched := false
			var b fakeExactBackend
			b.job = func(ctx context.Context, _ verifyexec.Job, _ uint64) (
				verifyexec.Outcome, error,
			) {
				launched = true
				if tt.used == 0 {
					return verifyexec.Outcome{}, nil
				}
				b.cpu.Store(tt.used)
				<-ctx.Done()
				return verifyexec.Outcome{}, context.Cause(ctx)
			}
			m.start(ctx, &b, func() (uint64, float64, error) { return tt.available, tt.pressure, nil })
			_, err = m.Run(ctx, verifyexec.Job{
				Name: "job", Argv: []string{"fixture"}, ExactLane: "prep", MemoryMiB: 1,
			})
			if err == nil || launched != tt.launch || tt.used > 0 && !errors.Is(err, ErrExactCPUBudget) {
				t.Fatalf("launched=%v error=%v", launched, err)
			}
			if _, err := m.Close(); err == nil {
				t.Fatal("meter finalized after a failed job")
			}
		})
	}
}

func TestExactMeterKernelControl(t *testing.T) {
	a, b := os.Getenv("TETRA_EXACT_CONTROL_CPU"), os.Getenv("TETRA_EXACT_CONTROL_OTHER_CPU")
	c := os.Getenv("TETRA_EXACT_CONTROL_QUIET_CPU")
	if a == "" && b == "" && c == "" {
		t.Skip("explicit meter host control: provide three CPUs on distinct physical cores")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	spec := meterSpec(a, b, c)
	spec.TotalCPUBudgetSeconds = 3
	m, err := NewExactMeter(ctx, spec)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if !m.closed {
			_, _ = m.Close()
		}
	})
	var outcomes []verifyexec.Outcome
	for _, lane := range []string{"prep", "side", "q1"} {
		if lane == "q1" {
			if err := m.BeginQuiet(ctx); err != nil {
				t.Fatal(err)
			}
		}
		out, err := m.Run(ctx, verifyexec.Job{ExactLane: lane, Name: lane,
			Argv: []string{"/bin/true"}, CPUBudgetSeconds: 1, CompilerWeight: 1, MemoryMiB: 1})
		if err != nil || out.ExitCode != 0 {
			t.Fatalf("lane=%s out=%+v err=%v", lane, out, err)
		}
		outcomes = append(outcomes, out)
	}
	summary, err := m.Close()
	if err != nil {
		t.Fatal(err)
	}
	if err := VerifyExactMeter(spec, summary, outcomes); err != nil {
		t.Fatal(err)
	}
}

func TestExactMeterKernelCPUCap(t *testing.T) {
	a, b := os.Getenv("TETRA_EXACT_CONTROL_CPU"), os.Getenv("TETRA_EXACT_CONTROL_OTHER_CPU")
	c := os.Getenv("TETRA_EXACT_CONTROL_QUIET_CPU")
	if a == "" && b == "" && c == "" {
		t.Skip("explicit CPU cap control: provide three CPUs on distinct physical cores")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	spec := meterSpec(a, b, c)
	spec.MemoryHintLimitBytes = 32 << 20
	m, err := NewExactMeter(ctx, spec)
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		if _, err := m.Close(); !errors.Is(err, ErrExactCPUBudget) ||
			errors.Is(err, ErrScopeUncertain) {
			t.Errorf("CPU refusal or scope cleanup not retained: %v", err)
		}
	}()
	marker := filepath.Join(t.TempDir(), "descendant")
	out, err := m.Run(ctx, verifyexec.Job{
		ExactLane: "prep", Name: "cumulative CPU cap", MemoryMiB: 16, CPUBudgetSeconds: .080,
		Argv: []string{"/usr/bin/python3", "-I", "-c", `
import os, pathlib, sys
if os.fork() == 0:
    os.close(1)
    os.close(2)
    pathlib.Path(sys.argv[1]).touch()
    while True:
        pass
`, marker},
	})
	if !errors.Is(err, ErrExactCPUBudget) || !out.CPUBudgetExceeded ||
		out.Exact == nil || !out.Exact.Removed || out.Exact.CPUUsec <= 80_000 {
		t.Fatalf("CPU cap did not kill and account for the owned scope: out=%+v err=%v", out, err)
	}
	if _, err := os.Stat(marker); err != nil {
		t.Fatalf("CPU-burning descendant never entered controlled scope: %v", err)
	}
	if _, err := os.Stat(exactCgroupRoot + out.Exact.Cgroup); !os.IsNotExist(err) {
		t.Fatalf("CPU-capped cgroup still present: %v", err)
	}
}
