package main

import (
	"bufio"
	"bytes"
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"
	"unsafe"

	"tetra_language/internal/evidencestop"
)

func TestBuildCommandActorStackExhaustionReturnsBackpressure(t *testing.T) {
	const source = `func worker() -> Int:
    return 0

func main() -> Int
uses actors, io, runtime:
    print("ready\n")
    let _first_wait = core.sleep_ms(1500)
    var attempt: Int = 0
    while attempt < 2:
        let refused: actor = core.spawn("worker")
        if core.send(refused, 7) != -3:
            return 1
        attempt = attempt + 1
    print("refused\n")
    let _second_wait = core.sleep_ms(1500)
    let admitted: actor = core.spawn("worker")
    if core.send(admitted, 7) != 7:
        return 2
    return 0
`
	dir := t.TempDir()
	input, output := filepath.Join(dir, "main.tetra"), filepath.Join(dir, "program")
	if err := os.WriteFile(input, []byte(source), 0o600); err != nil {
		t.Fatal(err)
	}
	var stdout, stderr bytes.Buffer
	if code := runCLI([]string{
		"build", "--target=linux-x64", "--actor-limit=2", "-o", output, input,
	}, &stdout, &stderr); code != 0 {
		t.Fatalf("build exit=%d stdout=%q stderr=%q", code, &stdout, &stderr)
	}
	stderr.Reset()
	ctx, cancel := context.WithTimeout(context.Background(), 9*time.Second)
	defer cancel()
	command := exec.CommandContext(ctx, output)
	command.Stderr = &stderr
	pipe, err := command.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err := command.Start(); err != nil {
		t.Fatal(err)
	}
	defer evidencestop.Continue(command)()
	defer func() {
		if command.ProcessState == nil {
			cancel()
			_ = command.Wait()
		}
	}()
	pid := command.Process.Pid
	reader := bufio.NewReader(pipe)
	requireActorTestLine(t, reader, "ready\n")
	before := actorTestVirtualBytes(t, pid)
	var previous syscall.Rlimit
	// Permit a new guarded normal stack. The shadow stack reservation must
	// fail after the normal stack was mapped, so this exercises rollback.
	limit := syscall.Rlimit{Cur: before + 136*1024, Max: ^uint64(0)}
	requireActorTestLimit(t, pid, nil, &previous)
	limit.Max = previous.Max
	requireActorTestLimit(t, pid, &limit, nil)
	requireActorTestLine(t, reader, "refused\n")
	if after := actorTestVirtualBytes(t, pid); after != before {
		t.Fatalf("failed spawn left %d bytes mapped", int64(after)-int64(before))
	}
	requireActorTestLimit(t, pid, &previous, nil)
	if err := command.Wait(); err != nil {
		t.Fatalf("native recovery: %v, stderr=%q", err, &stderr)
	}
}

func requireActorTestLine(t *testing.T, reader *bufio.Reader, want string) {
	t.Helper()
	if line, err := reader.ReadString('\n'); line != want || err != nil {
		t.Fatalf("native output=%q, want %q; read error: %v", line, want, err)
	}
}

func actorTestVirtualBytes(t *testing.T, pid int) uint64 {
	t.Helper()
	status, err := os.ReadFile(fmt.Sprintf("/proc/%d/status", pid))
	if err != nil {
		t.Fatal(err)
	}
	for _, line := range strings.Split(string(status), "\n") {
		if value, ok := strings.CutPrefix(line, "VmSize:"); ok {
			fields := strings.Fields(value)
			if len(fields) == 2 && fields[1] == "kB" {
				n, err := strconv.ParseUint(fields[0], 10, 64)
				if err != nil {
					t.Fatal(err)
				}
				return n * 1024
			}
		}
	}
	t.Fatal("kernel did not report the native address space size")
	return 0
}

func requireActorTestLimit(t *testing.T, pid int, set, get *syscall.Rlimit) {
	t.Helper()
	_, _, errno := syscall.Syscall6(syscall.SYS_PRLIMIT64, uintptr(pid), syscall.RLIMIT_AS,
		uintptr(unsafe.Pointer(set)), uintptr(unsafe.Pointer(get)), 0, 0)
	if errno != 0 {
		t.Fatalf("native child address space limit: %v", errno)
	}
}
