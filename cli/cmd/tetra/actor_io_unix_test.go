//go:build amd64 && (linux || darwin)

package main

import (
	"bufio"
	"bytes"
	"context"
	"debug/macho"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"syscall"
	"testing"
	"time"

	"tetra_language/internal/evidencestop"
)

func TestBuildCommandActorReactorWaitsForNonblockingIO(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("requires the Linux epoll reactor")
	}
	t.Run("one_worker", func(t *testing.T) {
		verifyActorReactorIO(t, buildActorReactorProgram(t, "linux-x64", "--actor-workers=1"))
	})
	t.Run("two_workers", func(t *testing.T) {
		verifyActorReactorIO(t, buildActorReactorProgram(t, "linux-x64", "--actor-workers=2"))
	})
}

func TestBuildCommandActorKqueueWaitsForNonblockingIO(t *testing.T) {
	if runtime.GOOS == "darwin" {
		verifyActorReactorIO(t, buildActorReactorProgram(t, "macos-x64"))
		return
	}
	t.Skip("requires the native macOS x64 kqueue reactor")
}

func TestBuildCommandActorReactorEmitsDarwinExecutable(t *testing.T) {
	output := buildActorReactorProgram(t, "macos-x64")
	file, err := macho.Open(output)
	if err != nil {
		t.Fatal(err)
	}
	defer file.Close()
	if file.Cpu != macho.CpuAmd64 || file.Type != macho.TypeExec {
		t.Fatalf("expected a Darwin x64 executable, got %s %s", file.Cpu, file.Type)
	}
}

func buildActorReactorProgram(t *testing.T, target string, flags ...string) string {
	t.Helper()
	const source = `func tick() -> Int
uses io, runtime:
    let _slept = core.sleep_ms(30)
    print("other actor ran\n")
    return 0

async func child() -> Int
uses io, runtime:
    let _slept = core.sleep_ms(5)
    return 42

async func probe(io_cap: cap.io) -> Int
uses actors, io, runtime, tasks:
    let _worker = core.spawn("tick")
    let ready = core.wait_fd(3, 1, core.deadline_ms(3000), io_cap)
    if ready <= 0 || (ready & 1) == 0:
        return 1
    let ready_again = core.wait_fd(3, 1, core.deadline_ms(1000), io_cap)
    if ready_again <= 0 || (ready_again & 1) == 0:
        return 5
    let timeout = core.wait_fd(4, 1, core.deadline_ms(50), io_cap)
    if timeout != -110:
        return 2
    let rejected = core.wait_fd(3, 8, -1, io_cap)
    if rejected != -22:
        return 3
    let blocking = core.wait_fd(5, 1, core.deadline_ms(1000), io_cap)
    if blocking != -22:
        return 4
    let hangup = core.wait_fd(6, 1, core.deadline_ms(1000), io_cap)
    if hangup <= 0 || (hangup & 16) == 0:
        return 6
    let scope = core.task_scope_open(-1)
    let future = core.start_async(scope, child())
    let result = await future
    if core.task_scope_close(scope) != 0:
        return 7
    match result:
    case FutureResult<Int>.ready(value):
        return value - 42
    case _:
        return 8

async func main() -> Int
uses actors, capability, io, runtime, tasks:
    unsafe:
        return await probe(core.cap_io())
`
	dir := t.TempDir()
	input, output := filepath.Join(dir, "main.tetra"), filepath.Join(dir, "program")
	if err := os.WriteFile(input, []byte(source), 0o600); err != nil {
		t.Fatal(err)
	}
	var buildOut, buildErr bytes.Buffer
	args := append([]string{"build", "--target=" + target}, flags...)
	args = append(args, "-o", output, input)
	if code := runCLI(args, &buildOut, &buildErr); code != 0 {
		t.Fatalf("build exit=%d stdout=%q stderr=%q", code, &buildOut, &buildErr)
	}
	return output
}

func verifyActorReactorIO(t *testing.T, output string) {
	t.Helper()
	readReady, writeReady := actorTestPipe(t, true)
	readTimeout, _ := actorTestPipe(t, true)
	readBlocking, _ := actorTestPipe(t, false)
	readHangup, writeHangup := actorTestPipe(t, true)
	if err := writeHangup.Close(); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel()
	command := exec.CommandContext(ctx, output)
	command.ExtraFiles = []*os.File{readReady, readTimeout, readBlocking, readHangup}
	var stderr bytes.Buffer
	command.Stderr = &stderr
	stdout, err := command.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err := command.Start(); err != nil {
		t.Fatal(err)
	}
	continueChild := evidencestop.Continue(command)
	defer continueChild()
	line, readErr := bufio.NewReader(stdout).ReadString('\n')
	if readErr != nil || line != "other actor ran\n" {
		_ = command.Process.Kill()
		_ = command.Wait()
		t.Fatalf("the other actor must run before I/O: %q (%v)", line, readErr)
	}
	if _, err := writeReady.Write([]byte{1}); err != nil {
		_ = command.Process.Kill()
		_ = command.Wait()
		t.Fatal(err)
	}
	if err := command.Wait(); err != nil {
		t.Fatalf("I/O readiness, timeout, or input validation failed: %v, stderr=%q", err, &stderr)
	}
}

func actorTestPipe(t *testing.T, nonblocking bool) (*os.File, *os.File) {
	t.Helper()
	var pipe [2]int
	syscall.ForkLock.RLock()
	err := syscall.Pipe(pipe[:])
	if err == nil {
		syscall.CloseOnExec(pipe[0])
		syscall.CloseOnExec(pipe[1])
	}
	syscall.ForkLock.RUnlock()
	if err != nil {
		t.Fatal(err)
	}
	read := os.NewFile(uintptr(pipe[0]), "actor-read")
	write := os.NewFile(uintptr(pipe[1]), "actor-write")
	t.Cleanup(func() { _ = read.Close(); _ = write.Close() })
	if nonblocking {
		if err := syscall.SetNonblock(pipe[0], true); err != nil {
			t.Fatal(err)
		}
	}
	return read, write
}
