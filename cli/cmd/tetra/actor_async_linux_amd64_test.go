package main

import (
	"bytes"
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"tetra_language/internal/evidencestop"
)

func TestBuildCommandActorStackfulAwait(t *testing.T) {
	const source = `struct Sample:
    first: Int
    middle: Int
    last: Int

func peer() -> Int
uses io:
    print("peer\n")
    return 0

async func compute(a: Int, b: Int, c: Int, d: Int, e: Int, f: Int, g: Int) -> Sample
uses io, runtime:
    print("body\n")
    let _slept = core.sleep_ms(5)
    return Sample(first: a * 100 + b, middle: c * 100 + d * 10 + e, last: f * 10 + g)

async func main() -> Int
uses actors, io, runtime:
    print("before\n")
    let _peer = core.spawn("peer")
    let result = await compute(1, 2, 3, 4, 5, 6, 7)
    if result.first != 102 || result.middle != 345 || result.last != 67:
        return 1
    print("after\n")
    return 0
`
	for _, mode := range []string{"-O0", "-O2"} {
		t.Run(mode, func(t *testing.T) {
			result := runActorAsyncNative(t, source, mode, "--actor-workers=1")
			if result != "before\npeer\nbody\nafter\n" {
				t.Fatalf("stackful await output = %q", result)
			}
		})
	}
}

func TestBuildCommandScopedFuture(t *testing.T) {
	const source = `struct Sample:
    first: i64
    middle: Int
    last: Int

func through(value: Future<Sample>) -> Future<Sample>:
    return value

async func compute(a: i64, b: Int, c: Int, d: Int, e: Int, f: Int, g: Int) -> Sample
uses runtime:
    let _wait = core.sleep_ms(g)
    return Sample(first: a + b as i64, middle: c * 100 + d * 10 + e, last: f + g)

async func main() -> Int
uses runtime, tasks:
    let scope = core.task_scope_open(-1)
    let task = core.start_async(scope, compute(4294967296i64, 2, 3, 4, 5, 6, 7))
    let result = await through(task)
    match result:
    case FutureResult<Sample>.ready(value):
        if value.first != 4294967298i64 || value.middle != 345 || value.last != 13:
            return 1
    case _:
        return 2
    if core.task_scope_close(scope) != 0:
        return 3
    let later = core.task_scope_open(-1)
    let second = core.start_async(later, compute(4294967296i64, 2, 3, 4, 5, 6, 1000))
    let stale = await task
    match stale:
    case FutureResult<Sample>.unavailable:
        let _cancel = core.task_scope_cancel(later)
    case _:
        return 4
    let canceled = await second
    match canceled:
    case FutureResult<Sample>.canceled:
        let drain_start = core.time_now_ms()
        if core.task_scope_close(later) != 0:
            return 5
        if core.time_now_ms() - drain_start >= 500:
            return 8
    case _:
        return 6
    let expires = core.task_scope_open(core.deadline_ms(80))
    let slow = core.start_async(expires, compute(1i64, 2, 3, 4, 5, 6, 1000))
    let timed = await slow
    match timed:
    case FutureResult<Sample>.timed_out:
        let drain_time = core.time_now_ms()
        if core.task_scope_close(expires) != 0:
            return 9
        if core.time_now_ms() - drain_time >= 500:
            return 10
        return 0
    case _:
        return 7
`
	for _, options := range [][]string{
		{"-O0", "--actor-workers=1"},
		{"-O2", "--actor-workers=2"},
		{"-O2", "--deterministic-clock"},
	} {
		t.Run(options[1], func(t *testing.T) {
			if result := runActorAsyncNative(t, source, options...); result != "" {
				t.Fatalf("scoped future output = %q", result)
			}
		})
	}
}

func TestBuildCommandScopedWorkerWithOwnedParent(t *testing.T) {
	const source = `module main

import lib.core.wire as wire
import lib.sys.linux as linux

async func worker(output: Int) -> Int
uses io:
    var message = wire.allocate(4)
    defer:
        wire.close(message)
    if message.status != 0:
        return 1
    wire.put_u32be(message, 0, linux.syscall0(186u64) as u32)
    unsafe:
        let address = wire.read_ptr(message, 0, 4)
        return 4 - linux.syscall3(1u64, output as u64, address as u64, 4u64) as Int

func run_worker() -> Int
uses io, tasks:
    var scratch = wire.allocate(8)
    defer:
        wire.close(scratch)
    if scratch.status != 0:
        return 2
    unsafe:
        let descriptors = wire.write_ptr(scratch, 0, 8) as *mut Int
        if linux.syscall2(293u64, descriptors as u64, linux.O_CLOEXEC as u64) != 0i64:
            return 3
        let input = descriptors.read()
        let output = descriptors.offset(1isize).read()
        defer:
            linux.syscall1(3u64, input as u64)
            linux.syscall1(3u64, output as u64)
        let parent = linux.syscall0(186u64)
        let scope = core.task_scope_open(-1)
        let started = core.start_async(scope, worker(output))
        // This blocks the current kernel thread. A different worker must write the reply.
        if linux.syscall3(0u64, input as u64, descriptors as u64, 4u64) != 4i64:
            return 4
        let child = wire.u32be_at(scratch, 0)
        if child <= 0i64 || child == parent || core.task_scope_close(scope) != 0:
            return 5
    return 0

func main() -> Int
uses alloc, io, mem, tasks:
    let owned = "root".copy()
    return run_worker() + owned.len - 4
`
	t.Run("separate worker", func(t *testing.T) {
		if runtime.NumCPU() < 2 {
			t.Skip("the worker pool needs two available CPUs for concurrent turns")
		}
		output := runActorNativeFixture(t, source, "--memory-runtime-v2", "--actor-workers=2")
		if output != "" {
			t.Fatalf("scoped worker output = %q", output)
		}
	})
	t.Run("refuse managed worker", func(t *testing.T) {
		input := filepath.Join(t.TempDir(), "main.tetra")
		denied := strings.Replace(source, "uses io:\n", "uses io, mem:\n", 1)
		denied = strings.Replace(denied, "uses io, tasks:\n", "uses io, mem, tasks:\n", 1)
		if err := os.WriteFile(input, []byte(denied), 0o600); err != nil {
			t.Fatal(err)
		}
		var stdout, stderr bytes.Buffer
		args := []string{"build", "--target=linux-x64", "--memory-runtime-v2", input}
		if code := runCLI(args, &stdout, &stderr); code == 0 ||
			!strings.Contains(stderr.String(), "async target cannot cross the task boundary") {
			t.Fatalf("build exit %d: %s%s", code, &stdout, &stderr)
		}
	})
}

func runActorAsyncNative(t *testing.T, source string, options ...string) string {
	t.Helper()
	options = append([]string{"--allocator=global"}, options...)
	return runActorNativeFixture(t, source, options...)
}

func runActorNativeFixture(t *testing.T, source string, options ...string) string {
	t.Helper()
	dir := t.TempDir()
	input, output := filepath.Join(dir, "main.tetra"), filepath.Join(dir, "program")
	if err := os.WriteFile(input, []byte(source), 0o600); err != nil {
		t.Fatal(err)
	}
	args := []string{"build", "--target=linux-x64"}
	args = append(args, options...)
	args = append(args, "-o", output, input)
	var buildOut, buildErr bytes.Buffer
	if code := runCLI(args, &buildOut, &buildErr); code != 0 {
		t.Fatalf("build exit=%d stdout=%q stderr=%q", code, &buildOut, &buildErr)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	var result bytes.Buffer
	err := evidencestop.RunRetryLaunch(func() *exec.Cmd {
		command := exec.CommandContext(ctx, output)
		command.Stdout, command.Stderr = &result, &result
		return command
	})
	if err != nil {
		t.Fatalf("native execution failed: %v, output %q", err, &result)
	}
	return result.String()
}

func TestBuildCommandFutureSelectAndJoinAll(t *testing.T) {
	const source = `async func job(value: Int, delay: Int) -> Int
uses runtime:
    let _slept = core.sleep_ms(delay)
    return value

func ready_value(result: FutureResult<Int>) -> Int:
    match result:
    case FutureResult<Int>.ready(value):
        return value
    case _:
        return -1

async func main() -> Int
uses runtime, tasks:
    let scope = core.task_scope_open(core.deadline_ms(2000))
    let slow = core.start_async(scope, job(32, 200))
    let fast = core.start_async(scope, job(10, 2))
    if core.select(slow, fast) != 1:
        return 1
    let results = core.join_all(slow, fast)
    if ready_value(results.0) != 32 || ready_value(results.1) != 10:
        return 2
    if core.select(slow, fast) != 0:
        return 3
    return core.task_scope_close(scope)
`
	for _, option := range []string{"--deterministic-clock", "--actor-workers=2"} {
		t.Run(option, func(t *testing.T) {
			if result := runActorAsyncNative(t, source, "-O2", option); result != "" {
				t.Fatalf("future composition output = %q", result)
			}
		})
	}
}

func TestBuildCommandStoppedActorDrainsFutureScope(t *testing.T) {
	const source = `module main

import lib.core.actors as actors

async func child(parent: actor) -> Int
uses actors, runtime, tasks:
    let _started = core.send(parent, 17)
    let _pending = core.recv()
    if core.task_is_canceled() == 1:
        let _canceled = core.send(parent, 18)
    return 0

func owner() -> Int
uses actors, runtime, tasks:
    let _start = core.recv()
    let parent = core.sender()
    let scope = core.task_scope_open(-1)
    let _future = core.start_async(scope, child(parent))
    return core.recv()

func main() -> Int
uses actors, runtime:
    let stopped = core.spawn("owner")
    let deadline = core.deadline_ms(1000)
    if core.send(stopped, 1) != 1:
        return 40
    let started = core.recv_until(deadline)
    if started.error != 0:
        return 10 + started.error
    if started.value != 17:
        return 1
    let _stop = actors.stop(stopped, actors.ExitReason.shutdown(73))
    let reaped = actors.wait_until(stopped, deadline)
    match reaped:
    case actors.WaitResult.exited(_):
        let canceled = core.recv_poll()
        if canceled.error == 0 && canceled.value == 18:
            return 0
        return 2
    case _:
        return 3
`
	for _, options := range [][]string{{"-O2", "--actor-workers=1"}, {"-O2", "--actor-workers=2"}} {
		t.Run(options[1], func(t *testing.T) {
			if result := runActorAsyncNative(t, source, options...); result != "" {
				t.Fatalf("scope drain output = %q", result)
			}
		})
	}
}

func TestBuildCommandFutureScopeReusesTheOnlyChildSlot(t *testing.T) {
	const source = `async func identity(value: Int) -> Int:
    return value

async func main() -> Int
uses tasks:
    var counter = 0
    while counter < 64:
        let scope = core.task_scope_open(-1)
        let result = await core.start_async(scope, identity(counter))
        match result:
        case FutureResult<Int>.ready(value):
            if value != counter:
                return 1
        case _:
            return 2
        if core.task_scope_close(scope) != 0:
            return 3
        counter = counter + 1
    return 0
`
	if result := runActorAsyncNative(t, source, "-O2", "--actor-limit=2"); result != "" {
		t.Fatalf("scope reuse output = %q", result)
	}
}
