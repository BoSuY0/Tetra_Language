package main

import (
	"bufio"
	"bytes"
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"

	"tetra_language/internal/evidencestop"
)

func TestBuildCommandActorClockRunsNative(t *testing.T) {
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("native Linux x64 timing")
	}
	realSource := `func main() -> Int
uses runtime:
    let started: Int = core.time_now_ms()
    let status: Int = core.sleep_ms(500)
    let elapsed: Int = core.time_now_ms() - started
    if status != 0 || elapsed < 500:
        return 1
    return 0
`
	virtualSource := `func main() -> Int
uses runtime:
    let started: Int = core.time_now_ms()
    let status: Int = core.sleep_ms(500)
    let elapsed: Int = core.time_now_ms() - started
    if status != 0 || started != 0 || elapsed != 500:
        return 1
    return 0
`
	for _, test := range []struct {
		name, source string
		virtual      bool
	}{
		{name: "monotonic", source: realSource},
		{name: "deterministic", source: virtualSource, virtual: true},
	} {
		t.Run(test.name, func(t *testing.T) {
			dir := t.TempDir()
			input, output := filepath.Join(dir, "main.tetra"), filepath.Join(dir, "program")
			if err := os.WriteFile(input, []byte(test.source), 0o600); err != nil {
				t.Fatal(err)
			}
			args := []string{"build", "--target=linux-x64"}
			if test.virtual {
				args = append(args, "--deterministic-clock")
			}
			args = append(args, "-o", output, input)
			var stdout, stderr bytes.Buffer
			if code := runCLI(args, &stdout, &stderr); code != 0 {
				t.Fatalf("build exit=%d stdout=%q stderr=%q", code, &stdout, &stderr)
			}
			ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
			defer cancel()
			start := time.Now()
			var result bytes.Buffer
			err := evidencestop.RunRetryLaunch(func() *exec.Cmd {
				command := exec.CommandContext(ctx, output)
				command.Stdout, command.Stderr = &result, &result
				return command
			})
			if err != nil {
				t.Fatalf("native result: %v, output %q", err, &result)
			}
			elapsed := time.Since(start)
			t.Logf("native sleep_ms(500) completed in %s", elapsed)
			if !test.virtual && (elapsed < 495*time.Millisecond || elapsed > 3*time.Second) {
				t.Fatalf("native sleep_ms(500) completed in %s, want about 500 ms", elapsed)
			}
		})
	}
}

func TestBuildCommandActorStackHasGuardPages(t *testing.T) {
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("native Linux x64 mappings")
	}
	dir := t.TempDir()
	input, output := filepath.Join(dir, "main.tetra"), filepath.Join(dir, "program")
	source := `func main() -> Int
uses io, runtime:
    print("ready\n")
    return core.sleep_ms(750)
`
	if err := os.WriteFile(input, []byte(source), 0o600); err != nil {
		t.Fatal(err)
	}
	var stdout, stderr bytes.Buffer
	if code := runCLI([]string{
		"build", "--target=linux-x64", "-o", output, input,
	}, &stdout, &stderr); code != 0 {
		t.Fatalf("build exit=%d stdout=%q stderr=%q", code, &stdout, &stderr)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	command := exec.CommandContext(ctx, output)
	read, err := command.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err := command.Start(); err != nil {
		t.Fatal(err)
	}
	stop := evidencestop.Continue(command)
	defer stop()
	defer func() {
		if command.ProcessState == nil {
			cancel()
			_ = command.Wait()
		}
	}()
	line, err := bufio.NewReader(read).ReadString('\n')
	if err != nil || strings.TrimSpace(line) != "ready" {
		t.Fatalf("native readiness: %q %v", line, err)
	}
	maps, err := os.ReadFile(fmt.Sprintf("/proc/%d/maps", command.Process.Pid))
	if err != nil {
		t.Fatal(err)
	}
	if !hasGuardedStack(string(maps), 128*1024) {
		t.Fatal("native image has no actor stack between inaccessible guard pages")
	}
	if !hasGuardedStack(string(maps), 64*1024) {
		t.Fatal("native image has no reactor stack between inaccessible guard pages")
	}
	threads, err := os.ReadDir(fmt.Sprintf("/proc/%d/task", command.Process.Pid))
	if err != nil {
		t.Fatal(err)
	}
	if len(threads) < 2 {
		t.Fatal("native clock has no reactor thread")
	}
	if err := command.Wait(); err != nil {
		t.Fatalf("native exit: %v", err)
	}
}

func hasGuardedStack(maps string, stackBytes uint64) bool {
	type extent struct {
		lo, hi uint64
		access string
	}
	var extents []extent
	for _, line := range strings.Split(maps, "\n") {
		fields := strings.Fields(line)
		if len(fields) < 2 {
			continue
		}
		lo, hi, ok := strings.Cut(fields[0], "-")
		start, startErr := strconv.ParseUint(lo, 16, 64)
		end, endErr := strconv.ParseUint(hi, 16, 64)
		if !ok || startErr != nil || endErr != nil || end <= start {
			return false
		}
		extents = append(extents, extent{start, end, fields[1]})
	}
	for i := 1; i+1 < len(extents); i++ {
		lower, stack, upper := extents[i-1], extents[i], extents[i+1]
		if stack.access == "rw-p" && stack.hi-stack.lo == stackBytes &&
			lower.access == "---p" && lower.hi-lower.lo >= 4096 && lower.hi == stack.lo &&
			upper.access == "---p" && upper.hi-upper.lo >= 4096 && upper.lo == stack.hi {
			return true
		}
	}
	return false
}

func TestBuildCommandActorReactorHandlesInterruptSignals(t *testing.T) {
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("native Linux x64 signalfd")
	}
	dir := t.TempDir()
	input, output := filepath.Join(dir, "main.tetra"), filepath.Join(dir, "program")
	source := `func main() -> Int
uses io, runtime:
    print("ready\n")
    return core.sleep_ms(5000)
`
	if err := os.WriteFile(input, []byte(source), 0o600); err != nil {
		t.Fatal(err)
	}
	var stdout, stderr bytes.Buffer
	if code := runCLI([]string{
		"build", "--target=linux-x64", "-o", output, input,
	}, &stdout, &stderr); code != 0 {
		t.Fatalf("build exit=%d stdout=%q stderr=%q", code, &stdout, &stderr)
	}
	for _, signal := range []syscall.Signal{syscall.SIGINT, syscall.SIGTERM} {
		t.Run(signal.String(), func(t *testing.T) {
			ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
			defer cancel()
			command := exec.CommandContext(ctx, output)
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
			if line, err := bufio.NewReader(pipe).ReadString('\n'); line != "ready\n" || err != nil {
				t.Fatalf("native readiness: %q %v", line, err)
			}
			if err := command.Process.Signal(signal); err != nil {
				t.Fatal(err)
			}
			err = command.Wait()
			exit, ok := err.(*exec.ExitError)
			if !ok || exit.ExitCode() != 128+int(signal) {
				t.Fatalf("native %s exit: %v, want handled status %d", signal, err, 128+int(signal))
			}
		})
	}
}

func TestBuildCommandActorStackOverflowReportsGuard(t *testing.T) {
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("native Linux x64 stack faults")
	}
	recursive := `func descend(depth: Int) -> Int:
    if depth == 0:
        return 0
    return depth + descend(depth - 1)

func main() -> Int
uses runtime:
    return descend(20000) + core.time_now_ms()
`
	secondary := `func descend(depth: Int) -> Int:
    if depth == 0:
        return 0
    return depth + descend(depth - 1)

func linux_id(number: i64) -> i64
uses io:
    var value: i64 = 0i64
    unsafe:
        asm("syscall", in("rax", number), lateout("rax", value),
            clobber_abi("C"), options(nostack, volatile))
    return value

func worker() -> Int
uses io:
    if linux_id(186i64) == linux_id(39i64):
        return 32
    return descend(20000)

func main() -> Int
uses actors, runtime:
    let _child = core.spawn("worker")
    let end = core.deadline_ms(1500)
    // Keep the primary worker occupied until the other worker faults.
    while core.time_now_ms() < end:
        let _now = core.time_now_ms()
    return 31
`
	const words = 18000
	largeFrame := fmt.Sprintf(`func allocate_frame(seed: Int) -> Int:
    var frame: [%d]Int = [%s0]
    frame[%d] = seed
    return frame[%d]

func main() -> Int
uses runtime:
    return allocate_frame(core.time_now_ms())
`, words, strings.Repeat("0,", words-1), words-1, words-1)
	for _, test := range []struct{ name, source string }{
		{"recursive", recursive},
		{"large_frame", largeFrame},
		{"secondary_worker", secondary},
	} {
		t.Run(test.name, func(t *testing.T) {
			if test.name == "secondary_worker" && runtime.NumCPU() < 2 {
				t.Skip("needs two Linux x64 CPUs")
			}
			runActorStackOverflow(t, test.source)
		})
	}
}

func runActorStackOverflow(t *testing.T, source string) {
	t.Helper()
	dir := t.TempDir()
	input, output := filepath.Join(dir, "main.tetra"), filepath.Join(dir, "program")
	if err := os.WriteFile(input, []byte(source), 0o600); err != nil {
		t.Fatal(err)
	}
	var stdout, stderr bytes.Buffer
	if code := runCLI([]string{
		"build", "--target=linux-x64", "-o", output, input,
	}, &stdout, &stderr); code != 0 {
		t.Fatalf("build exit=%d stdout=%q stderr=%q", code, &stdout, &stderr)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	command := exec.CommandContext(ctx, output)
	command.Stderr = &stderr
	err := evidencestop.Run(command)
	exit, ok := err.(*exec.ExitError)
	if !ok || exit.ExitCode() != 139 ||
		!strings.Contains(stderr.String(), "tetra: actor stack guard page fault") ||
		(!strings.Contains(stderr.String(), "at descend +0x") &&
			!strings.Contains(stderr.String(), "at allocate_frame +0x")) {
		t.Fatalf("native guard exit: %v stderr=%q", err, &stderr)
	}
}

func TestBuildCommandActorSlotsGrowInNativeImage(t *testing.T) {
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("native Linux x64 actors")
	}
	source := `func worker() -> Int
uses actors, io:
    let _value = core.recv()
    print("done\n")
    return 0

func main() -> Int
uses actors, alloc, mem:
    let expected: Int = %d
    var i: Int = 0
    while i < 10240:
        let worker_ref: actor = core.spawn("worker")
        var block: []u8 = core.make_u8(96)
        block[0] = (i & 255) as u8
        let value = block[0] as Int
        drop(block)
        if value != (i & 255):
            return 2
        let accepted: Int = core.send(worker_ref, value)
        if accepted != value:
            if i == expected && accepted == -1:
                return 0
            return 1
        i = i + 1
    return i - expected
`
	for _, test := range []struct {
		name         string
		budget       string
		wantAccepted int
	}{
		{name: "default", budget: "0", wantAccepted: 10240},
		{name: "backpressure", budget: "4096", wantAccepted: 42},
	} {
		t.Run(test.name, func(t *testing.T) {
			dir := t.TempDir()
			input, output := filepath.Join(dir, "main.tetra"), filepath.Join(dir, "program")
			program := fmt.Sprintf(source, test.wantAccepted)
			if err := os.WriteFile(input, []byte(program), 0o600); err != nil {
				t.Fatal(err)
			}
			var stdout, stderr bytes.Buffer
			arguments := []string{
				"build", "--target=linux-x64", "--actor-mailbox-bytes=" + test.budget,
			}
			if test.budget != "0" {
				// Hold all messages until the producer reaches the budget.
				arguments = append(arguments, "--actor-workers=1")
			}
			arguments = append(arguments, "-o", output, input)
			if code := runCLI(arguments, &stdout, &stderr); code != 0 {
				t.Fatalf("build exit=%d stdout=%q stderr=%q", code, &stdout, &stderr)
			}
			stdout.Reset()
			stderr.Reset()
			ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
			defer cancel()
			command := exec.CommandContext(ctx, output)
			command.Stdout, command.Stderr = &stdout, &stderr
			if err := evidencestop.Run(command); err != nil {
				t.Fatalf("native actor growth: %v stderr=%q", err, &stderr)
			}
			if stdout.String() != strings.Repeat("done\n", test.wantAccepted) {
				t.Fatalf("received from %d actors, want %d",
					strings.Count(stdout.String(), "done\n"), test.wantAccepted)
			}
		})
	}
}

func TestBuildCommandCanonicalRuntimeModesShareSchedulerAndAllocator(t *testing.T) {
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("native Linux x64 actors and allocator")
	}
	dir := t.TempDir()
	source := filepath.Join(dir, "main.tetra")
	if err := os.WriteFile(source, []byte(`
func worker() -> i32
uses actors:
    let value = core.recv()
    let _sent = core.send(core.sender(), value + 1)
    return 0

func main() -> i32
uses actors, alloc, mem:
    let child = core.spawn("worker")
    var bytes: []u8 = core.make_u8(96)
    bytes[0] = 41 as u8
    let message = bytes[0] as i32
    drop(bytes)
    let _sent = core.send(child, message)
    return core.recv()
`), 0o600); err != nil {
		t.Fatal(err)
	}
	var canonical []byte
	for _, mode := range []string{"auto", "builtin", "selfhost"} {
		output := filepath.Join(dir, mode)
		var stdout, stderr bytes.Buffer
		if code := runCLI([]string{
			"build", "--target=linux-x64", "--allocator=global", "--actor-workers=2", "-O2",
			"--runtime=" + mode, "-o", output, source,
		}, &stdout, &stderr); code != 0 {
			t.Fatalf("%s build: exit=%d stdout=%q stderr=%q", mode, code, &stdout, &stderr)
		}
		image, err := os.ReadFile(output)
		if err != nil {
			t.Fatal(err)
		}
		if canonical == nil {
			canonical = image
		} else if !bytes.Equal(canonical, image) {
			t.Fatalf("%s selected a different executable runtime", mode)
		}
		ctx, cancel := context.WithTimeout(t.Context(), 4*time.Second)
		err = evidencestop.Run(exec.CommandContext(ctx, output))
		cancel()
		if exit, ok := err.(*exec.ExitError); !ok || exit.ExitCode() != 42 {
			t.Fatalf("%s runtime result = %v, want status 42", mode, err)
		}
	}
}

func TestBuildCommandActorWorkersExecuteConcurrently(t *testing.T) {
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" || runtime.NumCPU() < 2 {
		t.Skip("needs at least two Linux x64 CPUs")
	}
	const source = `enum Event:
    case started(Int, Int, Int)
    case finished(Int)

func thread_id() -> Int
uses io:
    var value: i64 = 0i64
    unsafe:
        asm("syscall", in("rax", 186i64), lateout("rax", value),
            clobber_abi("C"), options(nostack, volatile))
    return value as Int

func worker() -> Int
uses actors, io, runtime:
    let payload = core.recv()
    let parent = core.sender()
    let tid = thread_id()
    if core.send_typed(parent, Event.started(tid, payload, payload ^ 91)) != 0:
        return 1
    let end = core.deadline_ms(500)
    // This loop does not yield. A second start requires another OS worker.
    while core.time_now_ms() < end:
        let _now = core.time_now_ms()
    return core.send_typed(parent, Event.finished(tid))

func main() -> Int
uses actors, alloc, mem:
    var bytes: []u8 = core.make_u8(128)
    bytes[0] = 1
    var id: Int = bytes[0] as Int
    drop(bytes)
    while id <= 6:
        let child = core.spawn("worker")
        if core.send(child, id) != id:
            return 2
        id = id + 1
    var received = 0
    var finished = 0
    var first_tid = 0
    var overlap = false
    var seen = 0
    while received < 12:
        match core.recv_typed<Event>():
        case Event.started(tid, tag, check):
            if tid <= 0 || tag < 1 || tag > 6 || check != (tag ^ 91):
                return 3
            if (seen & (1 << tag)) != 0:
                return 4
            seen = seen | (1 << tag)
            if first_tid == 0:
                first_tid = tid
            if finished == 0 && tid != first_tid:
                overlap = true
        case Event.finished(tid):
            if tid <= 0:
                return 5
            finished = finished + 1
        received = received + 1
    if !overlap || finished != 6 || seen != 126:
        return 6
    return 0
`
	dir := t.TempDir()
	input, output := filepath.Join(dir, "main.tetra"), filepath.Join(dir, "program")
	if err := os.WriteFile(input, []byte(source), 0o600); err != nil {
		t.Fatal(err)
	}
	var buildOut, buildErr bytes.Buffer
	if code := runCLI([]string{
		"build", "--target=linux-x64", "--actor-workers=4", "-o", output, input,
	}, &buildOut, &buildErr); code != 0 {
		t.Fatalf("build exit=%d stdout=%q stderr=%q", code, &buildOut, &buildErr)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	var result bytes.Buffer
	err := evidencestop.RunRetryLaunch(func() *exec.Cmd {
		command := exec.CommandContext(ctx, output)
		command.Stdout, command.Stderr = &result, &result
		return command
	})
	if err != nil {
		t.Fatalf("native worker overlap or typed messages: %v, output %q", err, &result)
	}
}

func TestBuildCommandActorStealsWhilePrimaryIsBusy(t *testing.T) {
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" || runtime.NumCPU() < 2 {
		t.Skip("needs at least two Linux x64 CPUs")
	}
	const source = `func worker() -> Int
uses actors, runtime:
    let value = core.recv()
    let parent = core.sender()
    let _elapsed = core.sleep_ms(50)
    return core.send(parent, value)

func main() -> Int
uses actors, runtime:
    let a = core.spawn("worker")
    let b = core.spawn("worker")
    if core.send(a, 1) != 1 || core.send(b, 2) != 2:
        return 1
    let end = core.deadline_ms(3000)
    var seen = 0
    // Slot two belongs to the primary queue. The primary actor never yields.
    while seen != 3 && core.time_now_ms() < end:
        let message = core.recv_poll()
        if message.error == 0:
            seen = seen | message.value
    if seen != 3:
        return 2
    let c = core.spawn("worker")
    if core.send(c, 4) != 4:
        return 3
    let before_expiry = core.recv_until(core.deadline_ms(30000))
    if before_expiry.error != 0 || before_expiry.value != 4:
        return 4
    // The abandoned receive deadline must not delay process shutdown.
    return 0
`
	dir := t.TempDir()
	input, output := filepath.Join(dir, "main.tetra"), filepath.Join(dir, "program")
	if err := os.WriteFile(input, []byte(source), 0o600); err != nil {
		t.Fatal(err)
	}
	var buildOut, buildErr bytes.Buffer
	if code := runCLI([]string{
		"build", "-O2", "--target=linux-x64", "--actor-workers=2", "-o", output, input,
	}, &buildOut, &buildErr); code != 0 {
		t.Fatalf("build exit=%d stdout=%q stderr=%q", code, &buildOut, &buildErr)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	var result bytes.Buffer
	command := exec.CommandContext(ctx, output)
	command.Stdout, command.Stderr = &result, &result
	if err := evidencestop.Run(command); err != nil {
		t.Fatalf("steal, timer wake, or shutdown failed: %v, output %q", err, &result)
	}
}
