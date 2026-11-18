//go:build linux

package admission

import (
	"bufio"
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync/atomic"
	"syscall"
	"testing"
	"time"
	"unsafe"

	verifyexec "tetra_language/tools/internal/verify/exec"
)

func integrationExecutor(t *testing.T) *Executor {
	t.Helper()
	if os.Getenv("TETRA_ADMISSION_INTEGRATION") != "1" {
		t.Skip("set TETRA_ADMISSION_INTEGRATION=1 for user-systemd scope tests")
	}
	e, err := New(Config{})
	if err != nil {
		t.Fatal(err)
	}
	if e.Limitation() != "" {
		t.Skip(e.Limitation())
	}
	return e
}

func TestAdmissionScopeOutcome(t *testing.T) {
	e := isolatedIntegrationExecutor(t)
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	var output bytes.Buffer
	job := verifyexec.Job{Class: "interactive", CompilerWeight: 1, MemoryMiB: 64,
		Argv: []string{"/bin/sh", "-c", "printf scope-output; exit 7"}, Stdout: &output}
	out, err := e.Run(ctx, job)
	if err != nil {
		t.Fatal(err)
	}
	if out.ExitCode != 7 || output.String() != "scope-output" || out.MemoryPeakBytes <= 0 ||
		out.StartedAt.IsZero() || out.EndedAt.Before(out.StartedAt) {
		t.Fatalf("scope result = %+v, output=%q", out, output.String())
	}
}

func TestAdmissionScopeNoSwap(t *testing.T) {
	e := isolatedIntegrationExecutor(t)
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	script := `cat "/sys/fs/cgroup$(sed -n 's/^0:://p' /proc/self/cgroup)/memory.swap.max"`
	for _, tc := range []struct {
		noSwap bool
		want   string
	}{{true, "0\n"}, {false, "max\n"}} {
		var output bytes.Buffer
		out, err := e.Run(ctx, verifyexec.Job{Class: "interactive", CompilerWeight: 1,
			MemoryMiB: 64, NoSwap: tc.noSwap, Argv: []string{"/bin/sh", "-c", script},
			Stdout: &output})
		if err != nil || out.ExitCode != 0 || output.String() != tc.want {
			t.Fatalf("NoSwap=%t: swap limit %q, want %q; out=%+v err=%v", tc.noSwap,
				output.String(), tc.want, out, err)
		}
	}
}

func TestAdmissionScopePreservesStdinAndArguments(t *testing.T) {
	e := isolatedIntegrationExecutor(t)
	e.cfg.Stdin = strings.NewReader("hello\n")
	var slots []int
	e.cfg.OnStart = func(_ time.Time, ids []int) error {
		slots = append(slots, ids...)
		return nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	var output bytes.Buffer
	out, err := e.Run(ctx, verifyexec.Job{Class: "interactive", CompilerWeight: 1, MemoryMiB: 64,
		Argv: []string{"/bin/sh", "-c", `read -r x; printf '%s/%s/%s' "$x" "$1" "$FOO"`,
			"sh", "$HOME"}, Env: []string{"PATH=/usr/bin:/bin", "FOO=$literal"}, Stdout: &output})
	if err != nil || out.ExitCode != 0 || output.String() != "hello/$HOME/$literal" ||
		len(slots) != 1 {
		t.Fatalf("out=%+v output=%q slots=%v err=%v", out, output.String(), slots, err)
	}
}

func TestAdmissionInheritedCapacity(t *testing.T) {
	_ = integrationExecutor(t)
	reservation, inherited, err := InheritedCapacity()
	if err != nil {
		t.Fatal(err)
	}
	if !inherited {
		t.Skip("run this test through the cgroup heavy client")
	}
	defer reservation.Close()
	if reservation.Weight != 1 || len(reservation.SlotIDs) != 1 {
		t.Fatalf("parent scope = %d, %v", reservation.Weight, reservation.SlotIDs)
	}
}

func TestAdmissionLowMemoryWait(t *testing.T) {
	e := integrationExecutor(t)
	var available atomic.Uint64
	e.memory = func() (uint64, error) { return available.Load(), nil }
	blocked := make(chan Wait, 1)
	e.cfg.OnWait = func(w Wait) {
		if w.Resource == "memory" {
			select {
			case blocked <- w:
			default:
			}
		}
	}
	marker := filepath.Join(t.TempDir(), "started")
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	result := make(chan error, 1)
	go func() {
		out, err := e.Run(ctx, verifyexec.Job{Class: "interactive", CompilerWeight: 1,
			MemoryMiB: 64, Argv: []string{"/bin/sh", "-c", `printf started > "$1"`, "sh", marker}})
		if err == nil && out.ExitCode != 0 {
			err = fmt.Errorf("command exit %d", out.ExitCode)
		}
		result <- err
	}()
	select {
	case w := <-blocked:
		if w.Age < 0 {
			t.Fatal("negative queue age")
		}
	case <-ctx.Done():
		t.Fatal(ctx.Err())
	}
	if _, err := os.Stat(marker); !os.IsNotExist(err) {
		t.Fatalf("job started with low memory: %v", err)
	}
	available.Store(64 << 30)
	id, err := randomID()
	if err != nil {
		t.Fatal(err)
	}
	wake := filepath.Join(e.cfg.StateDir, "tickets", ".test-wake-"+id)
	if err := os.WriteFile(wake, []byte("wake"), 0o600); err != nil {
		t.Fatal(err)
	}
	defer os.Remove(wake)
	select {
	case err := <-result:
		if err != nil {
			t.Fatal(err)
		}
	case <-ctx.Done():
		t.Fatal(ctx.Err())
	}
}

func TestAdmissionPressureWait(t *testing.T) {
	e := integrationExecutor(t)
	var high atomic.Bool
	high.Store(true)
	e.memory = func() (uint64, error) { return 64 << 30, nil }
	e.pressure = func() (bool, error) { return high.Load(), nil }
	blocked := make(chan Wait, 1)
	e.cfg.OnWait = func(w Wait) {
		if w.Resource == "memory pressure" {
			select {
			case blocked <- w:
			default:
			}
		}
	}
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	done := make(chan error, 1)
	go func() {
		_, err := e.Run(ctx, verifyexec.Job{Class: "interactive", CompilerWeight: 1,
			MemoryMiB: 64, Argv: []string{"/bin/true"}})
		done <- err
	}()
	select {
	case <-blocked:
	case <-ctx.Done():
		t.Fatal(ctx.Err())
	}
	high.Store(false)
	id, err := randomID()
	if err != nil {
		t.Fatal(err)
	}
	wake := filepath.Join(e.cfg.StateDir, "tickets", ".test-wake-"+id)
	if err := os.WriteFile(wake, []byte("wake"), 0o600); err != nil {
		t.Fatal(err)
	}
	defer os.Remove(wake)
	select {
	case err := <-done:
		if err != nil {
			t.Fatal(err)
		}
	case <-ctx.Done():
		t.Fatal(ctx.Err())
	}
}

func TestAdmissionWorkerDeathIsNotPass(t *testing.T) {
	e := integrationExecutor(t)
	dir := t.TempDir()
	ready, gate := fifo(t, dir, "ready"), fifo(t, dir, "gate")
	pidResult := readFIFO(ready)
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	type result struct {
		out verifyexec.Outcome
		err error
	}
	done := make(chan result, 1)
	go func() {
		out, err := e.Run(ctx, verifyexec.Job{Class: "interactive", CompilerWeight: 1,
			MemoryMiB: 64, Argv: []string{"/bin/sh", "-c",
				`printf '%s\n' "$$" > "$1"; read -r go < "$2"`, "sh", ready, gate}})
		done <- result{out, err}
	}()
	pid := fifoPID(t, ctx, pidResult)
	fd, _, errno := syscall.Syscall(sysPidfdOpen, uintptr(pid), 0, 0)
	if errno != 0 {
		t.Fatal(errno)
	}
	defer syscall.Close(int(fd))
	if err := syscall.Kill(pid, syscall.SIGKILL); err != nil {
		t.Fatal(err)
	}
	waitPID(t, ctx, int(fd))
	select {
	case got := <-done:
		if got.err != nil || got.out.ExitCode == 0 || got.out.MemoryPeakBytes <= 0 {
			t.Fatalf("worker death = %+v, %v", got.out, got.err)
		}
	case <-ctx.Done():
		t.Fatal(ctx.Err())
	}
}

func TestAdmissionCancellationWaitsForEmptyScope(t *testing.T) {
	e := integrationExecutor(t)
	dir := t.TempDir()
	ready, gate := fifo(t, dir, "ready"), fifo(t, dir, "gate")
	pidResult := readFIFO(ready)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	done := make(chan error, 1)
	go func() {
		_, err := e.Run(ctx, verifyexec.Job{Class: "interactive", CompilerWeight: 1,
			MemoryMiB: 64, Argv: []string{"/bin/sh", "-c",
				`printf '%s\n' "$$" > "$1"; read -r go < "$2"`, "sh", ready, gate}})
		done <- err
	}()
	deadline, stop := context.WithTimeout(context.Background(), 60*time.Second)
	defer stop()
	pid := fifoPID(t, deadline, pidResult)
	raw, err := os.ReadFile(fmt.Sprintf("/proc/%d/cgroup", pid))
	if err != nil {
		t.Fatal(err)
	}
	unit := filepath.Base(strings.TrimSpace(strings.TrimPrefix(string(raw), "0::")))
	if !scopeName.MatchString(unit) {
		t.Fatalf("unexpected scope: %q", unit)
	}
	defer e.killScope(unit)
	cancel()
	select {
	case err := <-done:
		if !errors.Is(err, context.Canceled) || errors.Is(err, ErrScopeUncertain) {
			t.Fatalf("canceled run = %v", err)
		}
	case <-deadline.Done():
		t.Fatal(deadline.Err())
	}
	populated, err := populated(filepath.Join(e.cgroupBase, unit))
	if errors.Is(err, errCgroupDying) {
		err = e.waitEmpty(deadline, unit)
	}
	if err != nil && !os.IsNotExist(err) || populated {
		t.Fatalf("scope remains populated after return: %v, %v", populated, err)
	}
}

func TestAdmissionOwnerDeathKeepsDescendantCounted(t *testing.T) {
	if os.Getenv("TETRA_ADMISSION_OWNER_CHILD") == "1" {
		ownerChild()
		return
	}
	e := integrationExecutor(t)
	dir := t.TempDir()
	workerReady := fifo(t, dir, "worker-ready")
	descReady := fifo(t, dir, "desc-ready")
	gate := fifo(t, dir, "gate")
	workerResult, descResult := readFIFO(workerReady), readFIFO(descReady)
	owner := exec.Command(os.Args[0], "-test.run=^TestAdmissionOwnerDeathKeepsDescendantCounted$")
	owner.Env = append(os.Environ(), "TETRA_ADMISSION_OWNER_CHILD=1",
		"TETRA_ADMISSION_WORKER_READY="+workerReady, "TETRA_ADMISSION_DESC_READY="+descReady,
		"TETRA_ADMISSION_GATE="+gate)
	if err := owner.Start(); err != nil {
		t.Fatal(err)
	}
	defer owner.Process.Kill()
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	worker := fifoPID(t, ctx, workerResult)
	desc := fifoPID(t, ctx, descResult)
	defer syscall.Kill(desc, syscall.SIGKILL)
	raw, err := os.ReadFile(fmt.Sprintf("/proc/%d/cgroup", desc))
	if err != nil {
		t.Fatal(err)
	}
	group := strings.TrimSpace(strings.TrimPrefix(string(raw), "0::"))
	unit := filepath.Base(group)
	if !scopeName.MatchString(unit) || filepath.Join("/sys/fs/cgroup", group) !=
		filepath.Join(e.cgroupBase, unit) {
		t.Fatalf("unexpected descendant scope %q", group)
	}
	defer e.killScope(unit)
	groupPath := filepath.Join(e.cgroupBase, unit)
	procs, err := os.ReadFile(filepath.Join(groupPath, "cgroup.procs"))
	if err != nil {
		t.Fatal(err)
	}
	var keepers []int
	for _, value := range strings.Fields(string(procs)) {
		pid, err := strconv.Atoi(value)
		if err != nil {
			t.Fatal(err)
		}
		cmdline, err := os.ReadFile(fmt.Sprintf("/proc/%d/cmdline", pid))
		if err == nil && bytes.Contains(cmdline, []byte("/keeper-")) {
			keepers = append(keepers, pid)
		}
	}
	if len(keepers) != 2 {
		t.Fatalf("want two scope keepers, got %v", keepers)
	}
	keeperFD, _, errno := syscall.Syscall(sysPidfdOpen, uintptr(keepers[0]), 0, 0)
	if errno != 0 {
		t.Fatal(errno)
	}
	defer syscall.Close(int(keeperFD))
	if err := syscall.Kill(keepers[0], syscall.SIGKILL); err != nil {
		t.Fatal(err)
	}
	waitPID(t, ctx, int(keeperFD))
	fd, _, errno := syscall.Syscall(sysPidfdOpen, uintptr(worker), 0, 0)
	if errno != 0 {
		t.Fatal(errno)
	}
	defer syscall.Close(int(fd))
	if err := owner.Process.Kill(); err != nil {
		t.Fatal(err)
	}
	_ = owner.Wait()
	if err := syscall.Kill(worker, syscall.SIGKILL); err != nil {
		t.Fatal(err)
	}
	waitPID(t, ctx, int(fd))
	live, _, err := e.scopes()
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, s := range live {
		found = found || s.path == filepath.Join(e.cgroupBase, unit)
	}
	if !found {
		t.Fatal("live descendant disappeared from capacity accounting")
	}
	keeperFiles, err := os.ReadDir(fmt.Sprintf("/proc/%d/fd", keepers[1]))
	if err != nil {
		t.Fatal(err)
	}
	legacyHeld := false
	for _, file := range keeperFiles {
		path, err := os.Readlink(fmt.Sprintf("/proc/%d/fd/%s", keepers[1], file.Name()))
		if err != nil || !strings.HasPrefix(path, filepath.Join(e.cfg.LegacyDir, "slot")) {
			continue
		}
		probe, err := os.OpenFile(path, os.O_RDWR, 0)
		if err != nil {
			t.Fatal(err)
		}
		err = syscall.Flock(int(probe.Fd()), syscall.LOCK_EX|syscall.LOCK_NB)
		if err == syscall.EAGAIN || err == syscall.EWOULDBLOCK {
			legacyHeld = true
		} else if err == nil {
			_ = syscall.Flock(int(probe.Fd()), syscall.LOCK_UN)
		}
		probe.Close()
	}
	if !legacyHeld {
		t.Fatal("surviving keeper did not retain a migration slot")
	}
	writeFIFO(t, ctx, gate)
	if err := e.waitEmpty(ctx, unit); err != nil {
		t.Fatal(err)
	}
}

func ownerChild() {
	e, err := New(Config{})
	if err != nil || e.Limitation() != "" {
		os.Exit(2)
	}
	const script = `
setsid /bin/sh -c '
  exec 0</dev/null 1>/dev/null 2>/dev/null
  exec 3>&- 4<&- 5>&- 6>&- 7>&- 8>&- 9>&-
  printf "%s\n" "$$" > "$1"
  read -r go < "$2"
' sh "$2" "$3" &
printf '%s\n' "$$" > "$1"
wait
`
	_, _ = e.Run(context.Background(), verifyexec.Job{Class: "interactive", CompilerWeight: 1,
		MemoryMiB: 64, Argv: []string{"/bin/sh", "-c", script, "sh",
			os.Getenv("TETRA_ADMISSION_WORKER_READY"), os.Getenv("TETRA_ADMISSION_DESC_READY"),
			os.Getenv("TETRA_ADMISSION_GATE")}})
	os.Exit(3)
}

func fifo(t *testing.T, dir, name string) string {
	t.Helper()
	path := filepath.Join(dir, name)
	if err := syscall.Mkfifo(path, 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

func readFIFO(path string) <-chan string {
	result := make(chan string, 1)
	go func() {
		f, err := os.Open(path)
		if err != nil {
			result <- ""
			return
		}
		defer f.Close()
		line, _ := bufio.NewReader(f).ReadString('\n')
		result <- strings.TrimSpace(line)
	}()
	return result
}

func fifoPID(t *testing.T, ctx context.Context, result <-chan string) int {
	t.Helper()
	select {
	case text := <-result:
		pid, err := strconv.Atoi(text)
		if err != nil || pid <= 0 {
			t.Fatalf("invalid process ID %q", text)
		}
		return pid
	case <-ctx.Done():
		t.Fatal(ctx.Err())
		return 0
	}
}

func writeFIFO(t *testing.T, ctx context.Context, path string) {
	t.Helper()
	done := make(chan error, 1)
	go func() {
		f, err := os.OpenFile(path, os.O_WRONLY, 0)
		if err == nil {
			_, err = f.WriteString("go\n")
			f.Close()
		}
		done <- err
	}()
	select {
	case err := <-done:
		if err != nil {
			t.Fatal(err)
		}
	case <-ctx.Done():
		t.Fatal(ctx.Err())
	}
}

func waitPID(t *testing.T, ctx context.Context, fd int) {
	t.Helper()
	ready := make(chan error, 1)
	go func() {
		p := pollFD{fd: int32(fd), events: pollIn}
		_, _, errno := syscall.Syscall(syscall.SYS_POLL, uintptr(unsafe.Pointer(&p)), 1, 60000)
		if errno != 0 {
			ready <- errno
		} else if p.revents&pollIn == 0 {
			ready <- fmt.Errorf("process death was not signaled")
		} else {
			ready <- nil
		}
	}()
	select {
	case err := <-ready:
		if err != nil {
			t.Fatal(err)
		}
	case <-ctx.Done():
		t.Fatal(ctx.Err())
	}
}
