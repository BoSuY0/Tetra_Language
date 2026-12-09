//go:build linux && amd64

package testkit

import (
	"encoding/binary"
	"fmt"
	"os"
	"runtime"
	"syscall"
	"testing"
	"time"
	"unsafe"

	"tetra_language/internal/evidencestop"
)

type islandTraceBirthV2 struct {
	base, mapped, capability, generation uint64
	debug                                bool
	releases, drains                     int
}

type islandTraceBirthsV2 struct {
	all        []*islandTraceBirthV2
	unbalanced int // Births whose release count is not exactly one.
}

func (births *islandTraceBirthsV2) add(birth *islandTraceBirthV2) {
	births.all = append(births.all, birth)
	births.unbalanced++
}

func (births *islandTraceBirthsV2) release(birth *islandTraceBirthV2) {
	birth.releases++
	switch birth.releases {
	case 1:
		births.unbalanced--
	case 2:
		births.unbalanced++
	}
}

func (births *islandTraceBirthsV2) canDrain() bool {
	return births.unbalanced == 0
}

const islandTraceFatalMessageV2 = "island_resource_exhausted\n"

type islandTraceFatalV2 struct {
	writes, birthsAfter int
	writeComplete       bool
	exitGroup           bool
}

// RequireIslandNativeReleaseV2 checks the result and every authenticated Island
// backing birth. A debug shutdown drain does not count as a second release.
func RequireIslandNativeReleaseV2(
	t *testing.T, path string, wantExit int, wantStderr string,
) {
	t.Helper()
	requireIslandNativeResultV2(t, path, wantExit, wantStderr, nil)
}

// RequireIslandNativeFatalV2 accepts only the selected allocation fatal trap.
// Process teardown reclaims live Islands; explicit closes must not repeat.
func RequireIslandNativeFatalV2(t *testing.T, path string) {
	t.Helper()
	requireIslandNativeResultV2(t, path, 70, islandTraceFatalMessageV2, &islandTraceFatalV2{})
}

func requireIslandNativeResultV2(
	t *testing.T, path string, wantExit int, wantStderr string, fatal *islandTraceFatalV2,
) {
	t.Helper()
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	dir := t.TempDir()
	stdout, err := os.CreateTemp(dir, "stdout-")
	if err != nil {
		t.Fatal(err)
	}
	defer stdout.Close()
	stderr, err := os.CreateTemp(dir, "stderr-")
	if err != nil {
		t.Fatal(err)
	}
	defer stderr.Close()
	process, err := evidencestop.RetryLaunch(func() (*os.Process, error) {
		return os.StartProcess(path, []string{path}, &os.ProcAttr{
			Env: os.Environ(), Files: []*os.File{os.Stdin, stdout, stderr},
			Sys: &syscall.SysProcAttr{Ptrace: true},
		})
	})
	if err != nil {
		t.Fatal(err)
	}
	defer process.Release()
	finished := false
	defer func() {
		if !finished {
			_ = process.Kill()
			var status syscall.WaitStatus
			_, _ = syscall.Wait4(process.Pid, &status, 0, nil)
		}
	}()
	timer := time.AfterFunc(30*time.Second, func() { _ = process.Kill() })
	defer timer.Stop()
	var status syscall.WaitStatus
	if _, err := syscall.Wait4(process.Pid, &status, 0, nil); err != nil {
		t.Fatal(err)
	}
	if !status.Stopped() || status.StopSignal() != syscall.SIGTRAP {
		t.Fatalf("Island trace did not stop at exec: %v", status)
	}
	limit := syscall.Rlimit{Cur: 1_600_000 * 1024, Max: 1_600_000 * 1024}
	_, _, errno := syscall.Syscall6(syscall.SYS_PRLIMIT64, uintptr(process.Pid),
		syscall.RLIMIT_AS, uintptr(unsafe.Pointer(&limit)), 0, 0, 0)
	if errno != 0 {
		t.Fatal(errno)
	}
	if err := syscall.PtraceSetOptions(process.Pid, syscall.PTRACE_O_TRACESYSGOOD); err != nil {
		t.Fatal(err)
	}
	state := newIslandTraceStateV2(fatal)
	signal := 0
	exit := -1
	for {
		if err := syscall.PtraceSyscall(process.Pid, signal); err != nil {
			t.Fatal(err)
		}
		if _, err := syscall.Wait4(process.Pid, &status, 0, nil); err != nil {
			t.Fatal(err)
		}
		if status.Exited() || status.Signaled() {
			finished = true
			exit = status.ExitStatus()
			if status.Signaled() {
				exit = -int(status.Signal())
			}
			break
		}
		signal = 0
		if status.StopSignal() != syscall.Signal(int(syscall.SIGTRAP)|0x80) {
			if status.StopSignal() != syscall.SIGSTOP && status.StopSignal() != syscall.SIGTRAP {
				signal = int(status.StopSignal())
			}
			continue
		}
		var registers syscall.PtraceRegs
		if err := syscall.PtraceGetRegs(process.Pid, &registers); err != nil {
			t.Fatal(err)
		}
		state.observe(t, process.Pid, registers)
	}
	out, err := readNativeOutput(stdout)
	if err != nil {
		t.Fatal(err)
	}
	errorOut, err := readNativeOutput(stderr)
	if err != nil {
		t.Fatal(err)
	}
	state.requireResult(t, exit, out, errorOut, wantExit, wantStderr)
}

// islandTraceStateV2 observes one stopped subject. The combined release and
// RSS check uses the same birth, close, and drain checks as the Island trace.
type islandTraceStateV2 struct {
	births            islandTraceBirthsV2
	latest            map[uint64]*islandTraceBirthV2
	pendingMaps       map[uint64]uint64
	entry             bool
	drainStarted      bool
	pending           syscall.PtraceRegs
	pendingFatalWrite bool
	fatal             *islandTraceFatalV2
}

func newIslandTraceStateV2(fatal *islandTraceFatalV2) *islandTraceStateV2 {
	return &islandTraceStateV2{
		latest: make(map[uint64]*islandTraceBirthV2), pendingMaps: make(map[uint64]uint64),
		entry: true, fatal: fatal,
	}
}

func (state *islandTraceStateV2) observe(t *testing.T, pid int, registers syscall.PtraceRegs) {
	t.Helper()
	if state.entry {
		for base, mapped := range state.pendingMaps {
			var header [32]byte
			count, err := syscall.PtracePeekData(pid, uintptr(base), header[:])
			if err != nil || count != len(header) ||
				binary.LittleEndian.Uint64(header[:8]) != 0x00324c5349544554 {
				continue
			}
			bytes := binary.LittleEndian.Uint32(header[24:28])
			flags := binary.LittleEndian.Uint32(header[28:32])
			if !(bytes == 32 && flags == 0 || bytes == 4096 && flags == 1) {
				t.Fatal("Island trace saw an unknown header profile")
			}
			if old := state.latest[base]; old != nil && old.releases != 1 {
				t.Fatal("Island backing address reused before release")
			}
			if state.drainStarted {
				t.Fatal("Island birth followed retained shutdown drain")
			}
			if state.fatal != nil && state.fatal.writes != 0 {
				state.fatal.birthsAfter++
				t.Fatal("Island birth followed fatal check")
			}
			birth := &islandTraceBirthV2{
				base: base, mapped: mapped, debug: flags == 1,
				capability: binary.LittleEndian.Uint64(header[8:16]),
				generation: binary.LittleEndian.Uint64(header[16:24]),
			}
			state.latest[base] = birth
			state.births.add(birth)
			delete(state.pendingMaps, base)
		}
		state.pendingFatalWrite = false
		if state.fatal != nil {
			if state.fatal.writes != 0 {
				if registers.Orig_rax != syscall.SYS_EXIT_GROUP || registers.Rdi != 70 {
					t.Fatal("Island fatal diagnostic was not followed by exit_group(70)")
				}
				state.fatal.exitGroup = true
			} else if registers.Orig_rax == syscall.SYS_WRITE && registers.Rdi == 2 &&
				registers.Rdx == uint64(len(islandTraceFatalMessageV2)) {
				message := make([]byte, len(islandTraceFatalMessageV2))
				count, err := syscall.PtracePeekData(pid, uintptr(registers.Rsi), message)
				if err != nil || count != len(message) {
					t.Fatal("Island fatal diagnostic buffer could not be read")
				}
				if string(message) == islandTraceFatalMessageV2 {
					state.fatal.writes++
					state.pendingFatalWrite = true
				}
			}
		}
		state.pending = registers
	} else {
		if state.pendingFatalWrite {
			if registers.Rax != uint64(len(islandTraceFatalMessageV2)) {
				t.Fatal("Island fatal diagnostic write was incomplete")
			}
			state.fatal.writeComplete = true
		}
		if state.pending.Orig_rax == syscall.SYS_MMAP && int64(registers.Rax) >= 0 &&
			state.pending.Rdx == 3 && state.pending.R10 == 34 {
			state.pendingMaps[registers.Rax] = state.pending.Rsi
		}
		if registers.Rax == 0 {
			birth := state.latest[state.pending.Rdi]
			close := state.pending.Orig_rax == syscall.SYS_MUNMAP ||
				state.pending.Orig_rax == syscall.SYS_MPROTECT && state.pending.Rdx == 0
			if birth != nil && close {
				if state.pending.Rsi != birth.mapped {
					t.Fatal("Island close did not match birth geometry")
				}
				if birth.debug && state.pending.Orig_rax == syscall.SYS_MUNMAP {
					if !state.births.canDrain() {
						t.Fatal("retained drain preceded an Island release")
					}
					state.drainStarted = true
					birth.drains++
				} else {
					if (state.pending.Orig_rax == syscall.SYS_MPROTECT) != birth.debug {
						t.Fatal("Island close profile did not match birth")
					}
					state.births.release(birth)
				}
			}
			if state.pending.Orig_rax == syscall.SYS_MUNMAP {
				delete(state.pendingMaps, state.pending.Rdi)
			}
		}
	}
	state.entry = !state.entry
}

func (state *islandTraceStateV2) requireResult(t *testing.T, exit int, out, errorOut []byte,
	wantExit int, wantStderr string,
) {
	t.Helper()
	if err := validateIslandNativeTraceV2(state.births.all, exit, out, errorOut,
		wantExit, wantStderr, state.fatal); err != nil {
		t.Fatal(err)
	}
	if state.fatal != nil {
		t.Logf("Island fatal exit=70 births=%d births_after_fatal=0 repeated_releases=0 exit_group=70",
			len(state.births.all))
		return
	}
	t.Logf("Island native exit=%d births=%d released_once=%d",
		exit, len(state.births.all), len(state.births.all))
}

func validateIslandNativeTraceV2(
	births []*islandTraceBirthV2, exit int, out, errorOut []byte,
	wantExit int, wantStderr string, fatal *islandTraceFatalV2,
) error {
	if exit != wantExit {
		return fmt.Errorf("Island native exit=%d, want %d", exit, wantExit)
	}
	if len(out) != 0 || string(errorOut) != wantStderr {
		return fmt.Errorf("Island native stdout=%q stderr=%q, want empty stdout and %q",
			out, errorOut, wantStderr)
	}
	if len(births) == 0 {
		return fmt.Errorf("Island native execution had no authenticated birth")
	}
	if fatal != nil {
		if wantExit != 70 || wantStderr != islandTraceFatalMessageV2 || fatal.writes != 1 ||
			!fatal.writeComplete || !fatal.exitGroup || fatal.birthsAfter != 0 {
			return fmt.Errorf("Island fatal trace lacks the exact terminal checkpoint")
		}
	}
	for index, birth := range births {
		invalid := birth.releases != 1 || birth.drains > 1 || birth.debug && birth.drains != 1
		if fatal != nil {
			invalid = birth.releases < 0 || birth.releases > 1 || birth.drains < 0 || birth.drains > 1
		}
		if invalid {
			return fmt.Errorf("Island birth %d cap=%d generation=%d releases=%d drains=%d",
				index, birth.capability, birth.generation, birth.releases, birth.drains)
		}
	}
	return nil
}
