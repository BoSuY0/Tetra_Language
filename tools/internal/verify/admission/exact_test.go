//go:build linux

package admission

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	verifyexec "tetra_language/tools/internal/verify/exec"
)

func TestExactLayoutUsesPhysicalSiblings(t *testing.T) {
	root := t.TempDir()
	fixture := map[string]string{
		"online": "0-3", "cpu0/topology/thread_siblings_list": "0,2",
		"cpu2/topology/thread_siblings_list": "0,2", "cpu1/topology/thread_siblings_list": "1,3",
		"cpu3/topology/thread_siblings_list": "1,3",
	}
	for name, value := range fixture {
		path := filepath.Join(root, name)
		if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(value+"\n"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	lanes, err := exactLayout(root, map[string]string{"native": "0", "other": "1,3"})
	if err != nil {
		t.Fatal(err)
	}
	if lanes["native"].mask != "0" || lanes["native"].reserved != "0,2" ||
		lanes["other"].mask != "1,3" || lanes["other"].reserved != "1,3" {
		t.Fatalf("native: %+v, other: %+v", lanes["native"], lanes["other"])
	}
	for _, plan := range []map[string]string{
		{"native": "0", "other": "2"}, {"native": "0,0"}, {"native": "4"},
		{"native": "2-1"}, {"native": ""}, {"native": "0, 2"},
	} {
		if _, err := exactLayout(root, plan); err == nil {
			t.Fatalf("accepted invalid layout %v", plan)
		}
	}
	if err := os.WriteFile(filepath.Join(root, "cpu2/topology/thread_siblings_list"),
		[]byte("2\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := exactLayout(root, map[string]string{"native": "0"}); err == nil {
		t.Fatal("accepted asymmetric sibling topology")
	}
}

func TestExactAccountingFailsClosed(t *testing.T) {
	group := t.TempDir()
	files := map[string]string{
		"cgroup.events": "populated 0\nfrozen 0", "cgroup.type": "domain",
		"cgroup.max.descendants": "0", "cpuset.cpus": "1-2", "cpuset.cpus.effective": "1,2",
		"memory.swap.max": "0", "memory.swap.current": "0", "memory.swap.peak": "0",
		"memory.swap.events": "high 0\nmax 0\nfail 0",
		"memory.stat":        "pswpin 0\npswpout 0",
		"cpu.stat":           "usage_usec 31", "memory.peak": "4096",
	}
	write := func(name, value string) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(group, name), []byte(value+"\n"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	for name, value := range files {
		write(name, value)
	}
	lane := &exactLane{mask: "1,2", reserved: "1,2,5,6"}
	proof, metric, err := exactEvidence(group, lane, false)
	if err != nil || proof.EffectiveCPUs != lane.mask || proof.ReservedCPUs != lane.reserved ||
		proof.SwapEvents["fail"] != 0 || metric.MemoryPeakBytes != 4096 || metric.CPUUsec != 31 {
		t.Fatalf("evidence=%+v metrics=%+v error=%v", proof, metric, err)
	}
	if _, _, err := exactEvidence(group, lane, true); err == nil {
		t.Fatal("accepted a reused cgroup as a fresh baseline")
	}
	bad := [][2]string{
		{"cpuset.cpus.effective", "1"}, {"cpuset.cpus", ""},
		{"cgroup.events", "populated 1"}, {"cgroup.max.descendants", "max"},
		{"memory.swap.max", "max"}, {"memory.swap.current", "4096"}, {"memory.swap.peak", "4096"},
		{"memory.swap.events", "high 0\nmax 0"}, {"memory.swap.events", "high 0\nmax 0\nfail 1"},
		{"memory.swap.events", "high 0\nmax 0\nfail 0\nfail 0"},
		{"memory.stat", "pswpout 0"}, {"memory.stat", "pswpin 1\npswpout 0"},
	}
	for _, tc := range bad {
		write(tc[0], tc[1])
		if proof, _, err := exactEvidence(group, lane, false); err == nil || proof != nil {
			t.Errorf("emitted proof with %s=%q: %+v, %v", tc[0], tc[1], proof, err)
		}
		write(tc[0], files[tc[0]])
	}
	write("memory.peak", "0")
	write("cpu.stat", "usage_usec 0")
	if _, _, err := exactEvidence(group, lane, true); err != nil {
		t.Fatalf("refused a fresh accounting baseline: %v", err)
	}
	if err := os.Remove(filepath.Join(group, "memory.swap.peak")); err != nil {
		t.Fatal(err)
	}
	if _, _, err := exactEvidence(group, lane, true); err == nil {
		t.Fatal("accepted absent swap peak")
	}
}

func TestExactLaneCannotFallBack(t *testing.T) {
	job := verifyexec.Job{ExactLane: "native", Argv: []string{"/bin/true"}}
	for _, executor := range []verifyexec.Executor{verifyexec.Direct{}, &Executor{}} {
		out, err := executor.Run(context.Background(), job)
		if err == nil || !out.StartedAt.IsZero() || out.Exact != nil {
			t.Fatalf("%T: out=%+v error=%v", executor, out, err)
		}
	}
}

func TestExactScopeKernelControl(t *testing.T) {
	cpu := os.Getenv("TETRA_EXACT_CONTROL_CPU")
	other := os.Getenv("TETRA_EXACT_CONTROL_OTHER_CPU")
	if cpu == "" && other == "" {
		t.Skip("explicit host control: set TETRA_EXACT_CONTROL_CPU and TETRA_EXACT_CONTROL_OTHER_CPU")
	}
	for _, raw := range []string{cpu, other} {
		value, err := strconv.Atoi(raw)
		if value < 0 || err != nil || strconv.Itoa(value) != raw {
			t.Fatalf("invalid test CPU %q", raw)
		}
	}
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	session, err := NewExact(ctx, map[string]string{"native": cpu, "other": other})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := session.Close(); err != nil &&
			(!errors.Is(err, context.Canceled) || errors.Is(err, ErrScopeUncertain)) {
			t.Error(err)
		}
	})
	forbidden := other
	for _, sibling := range strings.Split(session.lanes["native"].reserved, ",") {
		if sibling != cpu {
			forbidden += "," + sibling
		}
	}
	script := `
import errno, os, pathlib, sys, time
inside, outside = int(sys.argv[1]), set(map(int, sys.argv[2].split(",")))
group = pathlib.Path("/sys/fs/cgroup", pathlib.Path("/proc/self/cgroup")
    .read_text().strip().removeprefix("0::/"))
assert (group / "memory.swap.max").read_text().strip() == "0"
pid = os.fork()
if pid == 0:
    try:
        os.sched_setaffinity(0, outside)
    except OSError as err:
        assert err.errno == errno.EINVAL, err
    else:
        raise RuntimeError("descendant ran outside the exact lane")
    os.sched_setaffinity(0, {inside} | outside)
    assert os.sched_getaffinity(0) == {inside}
    data = bytearray(8 * 1024 * 1024)
    for i in range(0, len(data), 4096):
        data[i] = 1
    print(f"{group.name}", flush=True)
    os.close(1)
    os.close(2)
    time.sleep(0.1)
    pathlib.Path(sys.argv[3]).write_text("drained")
    os._exit(0)
`
	marker := filepath.Join(t.TempDir(), "descendant")
	var output bytes.Buffer
	out, err := session.Run(ctx, verifyexec.Job{ExactLane: "native", Name: "scoped descendant",
		Argv:   []string{"/usr/bin/python3", "-I", "-c", script, cpu, forbidden, marker},
		Stdout: &output, Stderr: os.Stderr})
	if err != nil || out.ExitCode != 0 || out.Exact == nil || !out.SwapAccounted ||
		out.MemoryPeakBytes < 8<<20 || out.CPUSeconds <= 0 || out.Exact.EffectiveCPUs != cpu ||
		filepath.Base(out.Exact.Cgroup) != strings.TrimSpace(output.String()) {
		t.Fatalf("scope proof=%+v outcome=%+v error=%v", out.Exact, out, err)
	}
	if raw, err := os.ReadFile(marker); err != nil || string(raw) != "drained" {
		t.Fatalf("returned before child drained: %q, %v", raw, err)
	}
	if _, err := os.Stat(session.root + "/" + filepath.Base(out.Exact.Cgroup)); !os.IsNotExist(err) {
		t.Fatalf("job cgroup left behind: %v", err)
	}
	canceled := filepath.Join(t.TempDir(), "canceled")
	jobCtx, cancelJob := context.WithCancel(ctx)
	defer cancelJob()
	jobDone := make(chan error, 1)
	go func() {
		out, err := session.Run(jobCtx, verifyexec.Job{ExactLane: "other", Name: "cancel control",
			Argv: []string{"/bin/sh", "-c", `touch "$1"; exec sleep 60`, "control", canceled}})
		if out.Exact != nil {
			err = errors.Join(err, fmt.Errorf("unexpected receipt for canceled job: %+v", out.Exact))
		}
		jobDone <- err
	}()
	for {
		if _, err := os.Stat(canceled); err == nil {
			break
		}
		select {
		case err := <-jobDone:
			t.Fatalf("cancel control exited before it was started: %v", err)
		case <-ctx.Done():
			t.Fatal(ctx.Err())
		case <-time.After(10 * time.Millisecond):
		}
	}
	cancelJob()
	if err := <-jobDone; !errors.Is(err, context.Canceled) || errors.Is(err, ErrScopeUncertain) {
		t.Fatalf("cancellation or cgroup teardown failed: %v", err)
	}
	entries, err := os.ReadDir(session.root)
	if err != nil {
		t.Fatal(err)
	}
	for _, entry := range entries {
		if entry.IsDir() && entry.Name() != "anchor" {
			t.Fatalf("leftover job cgroup after cancel: %s", entry.Name())
		}
	}
}
