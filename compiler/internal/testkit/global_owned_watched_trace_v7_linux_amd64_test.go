//go:build linux && amd64

package testkit

import (
	"encoding/binary"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"syscall"
	"testing"

	"tetra_language/compiler/internal/backend/x64"
	"tetra_language/compiler/internal/runtimeabi"
)

const (
	watchFixtureCodeV7  = 0x401000 // entry point
	watchFixtureRootV7  = 0x600000 // the writable process root
	watchFixtureSpareV7 = 0x800000 // a read-only copy of the root as the file holds it
)

// watchFixtureV7 writes the machine code of a subject for the release traces.
// The subject starts with an authentic process root in its image and changes
// the counters with plain instructions, as the provider does.
type watchFixtureV7 struct {
	t *testing.T
	e x64.Emitter
}

// call makes a syscall that takes no arguments.
func (f *watchFixtureV7) call(number uint32) {
	f.e.MovEaxImm32(number)
	f.e.Syscall()
}

// add adds by to one counter of the root with a single instruction.
func (f *watchFixtureV7) add(id runtimeabi.MemoryTelemetryV4CounterID, by int8) {
	var address [4]byte
	binary.LittleEndian.PutUint32(
		address[:], watchFixtureRootV7+uint32(globalNativeRootCounterOffsetV7(id)),
	)
	f.e.Emit(0x48, 0x83, 0x04, 0x25) // add qword [address],by
	f.e.Emit(address[:]...)
	f.e.Emit(byte(by))
}

// owner counts one owner as born, dropped and released. Between the two
// watched writes it reads the thread pointer into the stack calls times, a call
// that the filter of a watched trace lets run without a stop.
func (f *watchFixtureV7) owner(calls int) {
	f.add(runtimeabi.MemoryTelemetryV4CounterAllocSuccess, 1)
	f.add(runtimeabi.MemoryTelemetryV4CounterDropBegin, 1)
	for range calls {
		f.e.MovEdiImm32(0x1003)                // ARCH_GET_FS
		f.e.Emit(0x48, 0x8d, 0x74, 0x24, 0xf0) // lea rsi,[rsp-16]
		f.call(globalNativeArchPrctlV7)
	}
	f.add(runtimeabi.MemoryTelemetryV4CounterDropComplete, 1)
	f.add(runtimeabi.MemoryTelemetryV4CounterFreeComplete, 1)
}

// repeat runs body times times.
func (f *watchFixtureV7) repeat(times uint32, body func()) {
	f.e.Emit(0xbb) // mov ebx,times; a syscall keeps rbx
	f.e.Emit(binary.LittleEndian.AppendUint32(nil, times)...)
	start := len(f.e.Buf)
	body()
	f.e.Emit(0xff, 0xcb)             // dec ebx
	f.e.Emit(0x0f, 0x85, 0, 0, 0, 0) // jnz start
	if err := x64.PatchRel32(f.e.Buf, len(f.e.Buf)-4, start); err != nil {
		f.t.Fatal(err)
	}
}

// unmapRoot unmaps the root, as the provider does before the process exits.
func (f *watchFixtureV7) unmapRoot() {
	f.e.MovEdiImm32(watchFixtureRootV7)
	f.e.MovEsiImm32(16_384)
	f.call(syscall.SYS_MUNMAP)
}

// remapRoot maps fresh pages where the root was.
func (f *watchFixtureV7) remapRoot() {
	f.e.MovEdiImm32(watchFixtureRootV7)
	f.e.MovEsiImm32(16_384)
	f.e.MovEdxImm32(syscall.PROT_READ | syscall.PROT_WRITE)
	// mov r10d,flags
	f.e.Emit(0x41, 0xba, syscall.MAP_PRIVATE|syscall.MAP_ANONYMOUS|syscall.MAP_FIXED, 0, 0, 0)
	// mov r8,-1
	f.e.Emit(0x49, 0xc7, 0xc0, 0xff, 0xff, 0xff, 0xff)
	// xor r9d,r9d
	f.e.Emit(0x45, 0x31, 0xc9)
	f.call(syscall.SYS_MMAP)
}

// restoreRoot copies size bytes at offset from of the root the file holds
// into the pages of the root.
func (f *watchFixtureV7) restoreRoot(from, size uint32) {
	f.e.MovEsiImm32(watchFixtureSpareV7 + from)
	f.e.MovEdiImm32(watchFixtureRootV7 + from)
	f.e.Emit(0xb9) // mov ecx,size
	f.e.Emit(binary.LittleEndian.AppendUint32(nil, size)...)
	f.e.Emit(0xf3, 0xa4) // rep movsb
}

// exit ends the process with status.
func (f *watchFixtureV7) exit(status uint32) {
	f.e.MovEdiImm32(status)
	f.call(globalNativeExitGroupV7)
}

// write stores the subject as a static executable and returns its path. The
// image maps the code, then the root as writable pages, then the same file
// bytes of the root once more as read-only pages.
func (f *watchFixtureV7) write() string {
	f.t.Helper()
	rootAt := (4096 + len(f.e.Buf) + 4095) &^ 4095
	data := make([]byte, rootAt)
	copy(data, []byte{0x7f, 'E', 'L', 'F', 2, 1, 1})
	put16 := func(at int, value uint16) { binary.LittleEndian.PutUint16(data[at:], value) }
	put32 := func(at int, value uint32) { binary.LittleEndian.PutUint32(data[at:], value) }
	put64 := func(at int, value uint64) { binary.LittleEndian.PutUint64(data[at:], value) }
	put16(16, 2)  // ET_EXEC
	put16(18, 62) // EM_X86_64
	put32(20, 1)
	put64(24, watchFixtureCodeV7)
	put64(32, 64) // program headers follow the file header
	put16(52, 64)
	put16(54, 56)
	put16(56, 3)
	for index, segment := range []struct {
		flags                 uint32
		offset, address, size uint64
	}{
		{5, 0, watchFixtureCodeV7 - 4096, uint64(4096 + len(f.e.Buf))},
		{6, uint64(rootAt), watchFixtureRootV7, 16_384},
		{4, uint64(rootAt), watchFixtureSpareV7, 16_384},
	} {
		at := 64 + 56*index
		put32(at, 1) // PT_LOAD
		put32(at+4, segment.flags)
		put64(at+8, segment.offset)
		put64(at+16, segment.address)
		put64(at+24, segment.address)
		put64(at+32, segment.size)
		put64(at+40, segment.size)
		put64(at+48, 4096)
	}
	copy(data[4096:], f.e.Buf)
	data = append(data, authenticGlobalNativeRootV7()...)
	path := filepath.Join(f.t.TempDir(), "watched-subject")
	if err := os.WriteFile(path, data, 0o755); err != nil {
		f.t.Fatal(err)
	}
	return path
}

// watchFixtureProgramV7 builds a subject. Every subject first makes a call
// that both traces follow, so both find the root at the same stop.
func watchFixtureProgramV7(t *testing.T, body func(f *watchFixtureV7)) string {
	t.Helper()
	f := &watchFixtureV7{t: t}
	f.call(globalNativeGettidV7)
	body(f)
	return f.write()
}

// watchedTraceV7 runs the watched trace of path on a locked thread and skips
// the test on a host that refuses the trace.
func watchedTraceV7(t *testing.T, path string, wantRSS bool) (globalNativeTraceResultV7, string) {
	t.Helper()
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	result, declined := globalNativeWatchedTraceV7(t, path, wantRSS)
	if globalNativeWatchUnavailableV7.Load() {
		t.Skipf("this host refuses the watched trace: %s", declined)
	}
	return result, declined
}

func syscallTraceV7(t *testing.T, path string, wantRSS bool) globalNativeTraceResultV7 {
	t.Helper()
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	return globalNativeSyscallTraceV7(t, path, wantRSS)
}

// A run the watched trace accepts shows it the counters and the exit status
// that the syscall trace reads from the same subject.
func TestGlobalNativeWatchedTraceAgreesWithSyscallTraceV7(t *testing.T) {
	for _, row := range []struct {
		name    string
		owners  uint32
		wantRSS bool
		exit    uint32
		end     func(f *watchFixtureV7)
	}{
		// 9000 owners take the trace through two counts and two free runs.
		{"two_free_runs", 9000, false, 0, func(*watchFixtureV7) {}},
		{"resident_peak", 300, true, 0, func(*watchFixtureV7) {}},
		{"exit_status", 40, false, 3, func(*watchFixtureV7) {}},
		{"root_unmapped_while_counting", 1, false, 0, (*watchFixtureV7).unmapRoot},
		{"root_unmapped_in_a_free_run", 300, false, 0, (*watchFixtureV7).unmapRoot},
		{"root_unmapped_with_resident_peak", 300, true, 0, (*watchFixtureV7).unmapRoot},
	} {
		t.Run(row.name, func(t *testing.T) {
			path := watchFixtureProgramV7(t, func(f *watchFixtureV7) {
				f.repeat(row.owners, func() { f.owner(4) })
				row.end(f)
				f.call(globalNativeGettidV7)
				f.exit(row.exit)
			})
			watched, declined := watchedTraceV7(t, path, row.wantRSS)
			if declined != "" {
				t.Fatalf("watched trace declined: %s", declined)
			}
			traced := syscallTraceV7(t, path, row.wantRSS)
			if watched.last != traced.last || watched.seen != traced.seen || watched.exit != traced.exit {
				t.Fatalf("watched trace = %+v exit=%d, syscall trace = %+v exit=%d",
					watched.last, watched.exit, traced.last, traced.exit)
			}
			if !watched.balanced(int(row.exit), uint64(row.owners)) {
				t.Fatalf("watched trace = %+v exit=%d, want %d balanced owners and exit=%d",
					watched.last, watched.exit, row.owners, row.exit)
			}
			if got := watched.peakRSS > 0; got != row.wantRSS {
				t.Fatalf("watched trace peak RSS = %d KiB, measured=%t", watched.peakRSS, row.wantRSS)
			}
			if got := traced.peakRSS > 0; got != row.wantRSS {
				t.Fatalf("syscall trace peak RSS = %d KiB, measured=%t", traced.peakRSS, row.wantRSS)
			}
		})
	}
}

// The watched trace declines every run it does not follow in full, and the
// syscall trace still reads such a run as it always did.
func TestGlobalNativeWatchedTraceDeclinesV7(t *testing.T) {
	births := runtimeabi.MemoryTelemetryV4CounterAllocSuccess
	for _, row := range []struct {
		name, declined string
		wantRSS        bool
		owners         uint64
		body           func(f *watchFixtureV7)
	}{
		// The syscall trace never sees a counter fall and rise between two calls.
		{"decrease_between_two_calls", "a counter decreased", false, 1, func(f *watchFixtureV7) {
			f.add(births, 1)
			f.add(births, -1)
			f.owner(0)
		}},
		{"decrease_in_a_free_run", "a counter decreased", false, 301, func(f *watchFixtureV7) {
			f.repeat(300, func() { f.owner(4) })
			f.add(births, 1)
			f.add(births, -1)
			f.owner(4)
		}},
		{"unlisted_call", "the subject made a call outside the watched list", false, 1,
			func(f *watchFixtureV7) {
				f.owner(0)
				f.call(syscall.SYS_GETPID)
			}},
		{"unlisted_call_in_a_free_run", "the subject made a call outside the watched list", false, 300,
			func(f *watchFixtureV7) {
				f.repeat(300, func() { f.owner(4) })
				f.call(syscall.SYS_GETPID)
			}},
		// A subject that only writes counters stops as often watched as traced.
		{"no_gain", globalNativeWatchNoGainV7, false, 300, func(f *watchFixtureV7) {
			f.repeat(300, func() { f.owner(0) })
		}},
		// A trace that measures the resident set stops at every memory call.
		{"no_gain_with_resident_peak", globalNativeWatchNoGainV7, true, 300, func(f *watchFixtureV7) {
			f.repeat(300, func() {
				f.owner(0)
				f.e.MovEdiImm32(watchFixtureRootV7)
				f.e.MovEsiImm32(4096)
				f.e.MovEdxImm32(syscall.MADV_NORMAL)
				f.call(syscall.SYS_MADVISE)
			})
		}},
		// The header and the layout digest make a root authentic. Copying only
		// them leaves the counters unwritten.
		{"root_comes_back", "the root came back", false, 0, func(f *watchFixtureV7) {
			f.unmapRoot()
			f.remapRoot()
			f.restoreRoot(0, 128)
			f.restoreRoot(11_864, 32)
			f.call(globalNativeGettidV7)
		}},
		// The watches stay on the addresses of the counters after the root is gone.
		{"counters_written_after_unmap", "the subject stopped outside the watched list", false, 0,
			func(f *watchFixtureV7) {
				f.unmapRoot()
				f.remapRoot()
				f.restoreRoot(0, 16_384)
				f.call(globalNativeGettidV7)
			}},
	} {
		t.Run(row.name, func(t *testing.T) {
			path := watchFixtureProgramV7(t, func(f *watchFixtureV7) {
				row.body(f)
				f.exit(0)
			})
			if _, declined := watchedTraceV7(t, path, row.wantRSS); declined != row.declined {
				t.Fatalf("watched trace declined with %q, want %q", declined, row.declined)
			}
			traced := syscallTraceV7(t, path, row.wantRSS)
			if !traced.balanced(0, row.owners) {
				t.Fatalf("syscall trace = %+v exit=%d, want %d balanced owners",
					traced.last, traced.exit, row.owners)
			}
		})
	}
	t.Run("unlisted_first_call", func(t *testing.T) {
		f := &watchFixtureV7{t: t}
		f.call(syscall.SYS_GETPID)
		f.exit(0)
		const want = "the subject made a call outside the watched list"
		if _, declined := watchedTraceV7(t, f.write(), false); declined != want {
			t.Fatalf("watched trace declined with %q, want %q", declined, want)
		}
	})
}

// A run that fails is failed by the syscall trace, in its words, after the
// watched trace has declined it.
func TestGlobalNativeWatchedTraceLeavesFailuresToSyscallTraceV7(t *testing.T) {
	const probe = "TETRA_GLOBAL_WATCHED_TRACE_FAILURE_V7"
	if owners := os.Getenv(probe); owners != "" {
		want, err := strconv.ParseUint(owners, 10, 64)
		if err != nil {
			t.Fatal(err)
		}
		RequireGlobalOwnedNativeReleaseV7(t, os.Args[len(os.Args)-1], 0, want)
		t.Fatal("the release trace accepted a failing subject")
	}
	births := runtimeabi.MemoryTelemetryV4CounterAllocSuccess
	for _, row := range []struct {
		name, declined, failure string
		owners                  int
		body                    func(f *watchFixtureV7)
	}{
		{"decrease_across_a_call", "a counter decreased",
			"provider process counters decreased during the trace", 1, func(f *watchFixtureV7) {
				f.add(births, 2)
				f.call(globalNativeGettidV7)
				f.add(births, -1)
				f.call(globalNativeGettidV7)
				f.exit(0)
			}},
		{"owner_not_released", "the watched run did not pass",
			"want 2 balanced owners", 2, func(f *watchFixtureV7) {
				f.owner(4)
				f.add(births, 1)
				f.exit(0)
			}},
		{"wrong_exit_status", "the watched run did not pass",
			"global native result exit=3 stdout=\"\" stderr=\"\", want exit=0", 1, func(f *watchFixtureV7) {
				f.owner(4)
				f.exit(3)
			}},
	} {
		t.Run(row.name, func(t *testing.T) {
			path := watchFixtureProgramV7(t, row.body)
			watched, declined := watchedTraceV7(t, path, false)
			if declined == "" && !watched.balanced(0, uint64(row.owners)) {
				declined = "the watched run did not pass"
			}
			if declined != row.declined {
				t.Fatalf("watched trace declined with %q, want %q", declined, row.declined)
			}
			command := exec.Command(os.Args[0],
				"-test.run=^TestGlobalNativeWatchedTraceLeavesFailuresToSyscallTraceV7$", "-test.v", "--", path)
			command.Env = append(os.Environ(), probe+"="+strconv.Itoa(row.owners))
			output, err := command.CombinedOutput()
			for _, want := range []string{
				"watched release trace declined (" + row.declined + "); the syscall trace decides",
				row.failure,
			} {
				if err == nil || !strings.Contains(string(output), want) {
					t.Fatalf("release trace output lacks %q: %v\n%s", want, err, output)
				}
			}
			if strings.Contains(string(output), "the release trace accepted a failing subject") {
				t.Fatalf("release trace accepted a failing subject:\n%s", output)
			}
		})
	}
}

// The public checks pass a subject that the watched trace accepts.
func TestGlobalOwnedNativeReleasePassesWatchedSubjectV7(t *testing.T) {
	path := watchFixtureProgramV7(t, func(f *watchFixtureV7) {
		f.repeat(300, func() { f.owner(4) })
		f.exit(0)
	})
	if _, declined := watchedTraceV7(t, path, false); declined != "" {
		t.Fatalf("watched trace declined: %s", declined)
	}
	RequireGlobalOwnedNativeReleaseV7(t, path, 0, 300)
	if peak := RequireGlobalOwnedNativePeakRSSV8(t, path, 300); peak <= 0 {
		t.Fatalf("peak RSS = %d KiB", peak)
	}
}

// The filter of a watched trace reports every call to the tracer except the
// few whose arguments prove that they leave the memory below the floor alone.
func TestGlobalNativeWatchFilterV7(t *testing.T) {
	const (
		report = 0x7ff00000
		allow  = 0x7fff0000
		native = 0xc000003e
		floor  = globalNativeWatchFloorV7
		wide   = uint64(1) << 32
	)
	// verdict runs a filter program on one call as the kernel does.
	verdict := func(t *testing.T, program []byte, arch, number uint32, arguments []uint64) uint32 {
		t.Helper()
		var call [64]byte
		binary.LittleEndian.PutUint32(call[:], number)
		binary.LittleEndian.PutUint32(call[4:], arch)
		for index, argument := range arguments {
			binary.LittleEndian.PutUint64(call[16+8*index:], argument)
		}
		if len(program)%8 != 0 {
			t.Fatalf("filter program has %d bytes", len(program))
		}
		var loaded uint32
		for at := 0; at < len(program); at += 8 {
			code := binary.LittleEndian.Uint16(program[at:])
			pass, fail := int(program[at+2]), int(program[at+3])
			value := binary.LittleEndian.Uint32(program[at+4:])
			switch code {
			case 0x20: // load a word of the call
				if value%4 != 0 || int(value) > len(call)-4 {
					t.Fatalf("filter loads word %d", value)
				}
				loaded = binary.LittleEndian.Uint32(call[value:])
			case 0x15, 0x35: // jump if equal, jump if not below
				taken := loaded == value
				if code == 0x35 {
					taken = loaded >= value
				}
				if taken {
					at += 8 * pass
				} else {
					at += 8 * fail
				}
			case 0x06:
				return value
			default:
				t.Fatalf("filter uses instruction %#x", code)
			}
		}
		t.Fatal("filter program ends without a verdict")
		return 0
	}
	for _, row := range []struct {
		name      string
		arch      uint32
		number    uint32
		arguments []uint64
		// allowed tells whether a trace that does not measure the resident set
		// lets the call run. measured tells the same for a trace that does.
		allowed, measured bool
	}{
		{"thread_pointer_read", native, globalNativeArchPrctlV7, []uint64{0x1003, floor}, true, true},
		{"thread_pointer_read_below_floor", native, globalNativeArchPrctlV7,
			[]uint64{0x1003, floor - 1}, false, false},
		{"thread_pointer_write", native, globalNativeArchPrctlV7, []uint64{0x1002, floor}, false, false},
		{"thread_pointer_wide_code", native, globalNativeArchPrctlV7,
			[]uint64{wide | 0x1003, floor}, false, false},
		{"protect_above_floor", native, syscall.SYS_MPROTECT, []uint64{floor, 4096, 3}, true, false},
		{"protect_below_floor", native, syscall.SYS_MPROTECT,
			[]uint64{watchFixtureRootV7, 4096, 1}, false, false},
		{"protect_just_below_floor", native, syscall.SYS_MPROTECT,
			[]uint64{floor - 4096, 4096, 1}, false, false},
		{"protect_wide_length", native, syscall.SYS_MPROTECT, []uint64{floor, wide, 1}, false, false},
		{"unmap_above_floor", native, syscall.SYS_MUNMAP, []uint64{floor, 4096}, true, false},
		{"unmap_below_floor", native, syscall.SYS_MUNMAP,
			[]uint64{watchFixtureRootV7, 16_384}, false, false},
		{"unmap_wide_length", native, syscall.SYS_MUNMAP, []uint64{floor, wide}, false, false},
		{"release_pages_above_floor", native, syscall.SYS_MADVISE,
			[]uint64{floor, 4096, syscall.MADV_DONTNEED}, true, false},
		{"release_pages_below_floor", native, syscall.SYS_MADVISE,
			[]uint64{watchFixtureRootV7, 4096, syscall.MADV_DONTNEED}, false, false},
		{"other_advice", native, syscall.SYS_MADVISE, []uint64{floor, 4096, 8}, false, false},
		{"wide_advice", native, syscall.SYS_MADVISE,
			[]uint64{floor, 4096, wide | syscall.MADV_DONTNEED}, false, false},
		{"wide_advice_length", native, syscall.SYS_MADVISE,
			[]uint64{floor, wide, syscall.MADV_DONTNEED}, false, false},
		{"private_anonymous_map", native, syscall.SYS_MMAP,
			[]uint64{0, 4096, 3, syscall.MAP_PRIVATE | syscall.MAP_ANONYMOUS}, true, false},
		{"fixed_map", native, syscall.SYS_MMAP,
			[]uint64{0, 4096, 3, syscall.MAP_PRIVATE | syscall.MAP_ANONYMOUS | syscall.MAP_FIXED},
			false, false},
		{"shared_map", native, syscall.SYS_MMAP,
			[]uint64{0, 4096, 3, syscall.MAP_SHARED | syscall.MAP_ANONYMOUS}, false, false},
		{"file_map", native, syscall.SYS_MMAP, []uint64{0, 4096, 3, syscall.MAP_PRIVATE}, false, false},
		{"wide_map_flags", native, syscall.SYS_MMAP,
			[]uint64{0, 4096, 3, wide | syscall.MAP_PRIVATE | syscall.MAP_ANONYMOUS}, false, false},
		{"thread_id", native, globalNativeGettidV7, nil, false, false},
		{"clock", native, globalNativeClockGetV7, nil, false, false},
		{"exit", native, syscall.SYS_EXIT, nil, false, false},
		{"exit_group", native, globalNativeExitGroupV7, nil, false, false},
		{"write", native, syscall.SYS_WRITE, []uint64{1, floor, 1}, false, false},
		{"clone", native, syscall.SYS_CLONE, nil, false, false},
		{"exec", native, syscall.SYS_EXECVE, nil, false, false},
		// The 32-bit number of munmap is 91, and 11 there is execve.
		{"other_architecture", 0x40000003, syscall.SYS_MUNMAP, []uint64{floor, 4096}, false, false},
	} {
		t.Run(row.name, func(t *testing.T) {
			for _, flavor := range []struct {
				wantRSS bool
				allowed bool
			}{{false, row.allowed}, {true, row.measured}} {
				want := uint32(report)
				if flavor.allowed {
					want = allow
				}
				got := verdict(
					t, globalNativeWatchFilterV7(flavor.wantRSS), row.arch, row.number, row.arguments,
				)
				if got != want {
					t.Fatalf("filter with resident set %t returns %#x, want %#x", flavor.wantRSS, got, want)
				}
			}
		})
	}
}

// A trace that measures the resident set lets one call run without a stop.
// The syscall trace must take no sample at that call and keep its state there,
// or a watched run would miss a measurement.
func TestGlobalNativeWatchFilterAllowsNoMeasuredCallV7(t *testing.T) {
	if nativeRSSMemorySyscallV10c(globalNativeArchPrctlV7) {
		t.Fatal("the read of the thread pointer is a resident set checkpoint")
	}
	trace := &globalNativeTraceStateV7{t: t, pid: os.Getpid(), wantRSS: true, simpleImage: true}
	defer trace.resident.close()
	trace.sampleSyscallRSS(syscall.PtraceRegs{
		Orig_rax: globalNativeArchPrctlV7, Rdi: 0x1003, Rsi: globalNativeWatchFloorV7,
	}, false)
	if !trace.simpleImage || trace.result.peakRSS != 0 || trace.result.peakPSS != 0 {
		t.Fatalf("the read of the thread pointer was measured: simple=%t peak RSS=%d PSS=%d",
			trace.simpleImage, trace.result.peakRSS, trace.result.peakPSS)
	}
}
