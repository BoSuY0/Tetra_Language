package linker

import (
	"bufio"
	"bytes"
	"encoding/binary"
	"fmt"
	"os"
	"runtime"
	"strings"
	"syscall"
	"testing"
	"time"

	"tetra_language/compiler/internal/format/elf"
	"tetra_language/compiler/internal/runtimeabi"
	"tetra_language/compiler/internal/runtimeobjecttrust"
)

// The Island owner arena is one 4,096-byte header plus 65,536 rows of 128
// bytes. Both lifecycle profiles must map it once with the exact extent,
// publish that geometry, and unmap exactly that extent once at teardown.
const islandOwnerArenaExtentRowsV1 = 65_536

type islandOwnerArenaSyscallV1 struct {
	number, addr, length, prot, flags, advice uint64
	result                                    int64
}

// islandOwnerArenaCountsV1 holds the exact-extent syscalls: mmap, MADV_NOHUGEPAGE,
// the teardown freeze to PROT_READ, and munmap. Anything else that touches
// the extent after its mapping is failed.
type islandOwnerArenaCountsV1 struct {
	mapped, advised, frozen, unmapped int
	failed                            []islandOwnerArenaSyscallV1
}

type islandOwnerArenaTraceV1 struct {
	base            uint64
	rowsUsed        uint32
	counts          islandOwnerArenaCountsV1
	terminalChecked bool
}

func TestIslandOwnerArenaExtentV1(t *testing.T) {
	const want = runtimeabi.MemoryTypedOwnerIslandMappingBytesV2
	owner, ok := runtimeabi.MemoryTypedOwnerArenaDescriptorForClassV2(
		runtimeabi.MemoryTypedOwnerResolverIslandV2, 1,
	)
	if !ok || owner.RowCount != islandOwnerArenaExtentRowsV1 || owner.RowBytes != 128 ||
		owner.ArenaBytes != owner.RowCount*owner.RowBytes || 4096+owner.ArenaBytes != want ||
		uint64(want) != 8_392_704 {
		t.Fatalf("Island owner descriptor %+v does not fill %d bytes", owner, want)
	}
	for _, profile := range []struct {
		name string
		mode runtimeobjecttrust.ProfileV1
	}{
		{"standalone", runtimeobjecttrust.ProfileStandalone},
		{"combined", runtimeobjecttrust.ProfileKernelCombined},
	} {
		for _, test := range []struct {
			name  string
			debug []bool
		}{
			{"unused", nil}, {"normal", []bool{false}}, {"debug", []bool{true}},
			{"reuse-and-retain", []bool{false, true, true, false}},
		} {
			t.Run(profile.name+"/"+test.name, func(t *testing.T) {
				image, rootSlot := islandLifecycleTrustedProfileImageForTest(
					t, test.debug, profile.mode, false,
				)
				trace := islandOwnerArenaRunV1(t, image, rootSlot)
				counts := trace.counts
				if counts.mapped != 1 || counts.advised != 1 || counts.frozen != 1 ||
					counts.unmapped != 1 || len(counts.failed) != 0 || !trace.terminalChecked {
					t.Fatalf("owner arena trace = %+v", trace)
				}
				t.Logf("profile=%s base=%#x bytes=%d rows=%dx128 used=%d mmap=%d "+
					"madvise=%d freeze=%d munmap=%d", profile.name, trace.base, want,
					islandOwnerArenaExtentRowsV1, trace.rowsUsed, counts.mapped,
					counts.advised, counts.frozen, counts.unmapped)
			})
		}
	}
}

func islandOwnerArenaRunV1(
	t *testing.T, image *elf.Image, rootSlot uint64,
) islandOwnerArenaTraceV1 {
	t.Helper()
	const extent = uint64(runtimeabi.MemoryTypedOwnerIslandMappingBytesV2)
	path := t.TempDir() + "/native-island-owner-arena-extent"
	if err := elf.WriteELF64LinuxX64(path, image); err != nil {
		t.Fatal(err)
	}
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	output, err := os.Create(t.TempDir() + "/output")
	if err != nil {
		t.Fatal(err)
	}
	defer output.Close()
	process, err := os.StartProcess(path, []string{path}, &os.ProcAttr{
		Files: []*os.File{os.Stdin, output, output}, Sys: &syscall.SysProcAttr{Ptrace: true}})
	if err != nil {
		t.Fatal(err)
	}
	finished := false
	timer := time.AfterFunc(10*time.Second, func() { _ = process.Kill() })
	defer func() {
		timer.Stop()
		if !finished {
			_ = process.Kill()
			var status syscall.WaitStatus
			_, _ = syscall.Wait4(process.Pid, &status, 0, nil)
		}
		_ = process.Release()
	}()
	var status syscall.WaitStatus
	if _, err := syscall.Wait4(process.Pid, &status, 0, nil); err != nil || !status.Stopped() {
		t.Fatalf("initial native wait = %v, %v", status, err)
	}
	if err := syscall.PtraceSetOptions(process.Pid, syscall.PTRACE_O_TRACESYSGOOD); err != nil {
		t.Fatal(err)
	}
	configuration := image.RData[image.Lifecycle.ConfigurationRDataOffset:]
	standalone := binary.LittleEndian.Uint32(configuration[432:]) == 1
	var calls []islandOwnerArenaSyscallV1
	var pending islandOwnerArenaSyscallV1
	var trace islandOwnerArenaTraceV1
	atEntry, stops := true, 0
	for {
		if err := syscall.PtraceSyscall(process.Pid, 0); err != nil {
			t.Fatal(err)
		}
		if _, err := syscall.Wait4(process.Pid, &status, 0, nil); err != nil {
			t.Fatal(err)
		}
		if status.Exited() || status.Signaled() {
			finished = true
			break
		}
		if status.Stopped() && status.StopSignal() == syscall.Signal(int(syscall.SIGTRAP)|0x80) {
			var regs syscall.PtraceRegs
			if err := syscall.PtraceGetRegs(process.Pid, &regs); err != nil {
				t.Fatal(err)
			}
			if atEntry {
				pending = islandOwnerArenaSyscallV1{number: regs.Orig_rax, addr: regs.Rdi,
					length: regs.Rsi, prot: regs.Rdx, flags: regs.R10, advice: regs.Rdx}
				if standalone && regs.Orig_rax == syscall.SYS_EXIT && stops == 1 {
					islandOwnerArenaTerminalV1(t, process.Pid, &trace, calls)
				}
			} else {
				pending.result = int64(regs.Rax)
				calls = append(calls, pending)
			}
			atEntry = !atEntry
			continue
		}
		if !status.Stopped() || status.StopSignal() != syscall.SIGSTOP {
			t.Fatalf("unexpected native stop = %v", status)
		}
		stops++
		switch stops {
		case 1:
			islandOwnerArenaLiveV1(t, process.Pid, rootSlot, &trace, calls)
		case 2:
			if standalone {
				t.Fatal("standalone Island entry stopped twice")
			}
			islandOwnerArenaTerminalV1(t, process.Pid, &trace, calls)
		default:
			t.Fatalf("unexpected evidence stop count %d", stops)
		}
	}
	contents, err := os.ReadFile(output.Name())
	if err != nil {
		t.Fatal(err)
	}
	if !status.Exited() || status.ExitStatus() != 0 || stops != 2-btoiV1(standalone) ||
		len(contents) != 0 {
		t.Fatalf("native owner arena status=%v stops=%d output=%q", status, stops, contents)
	}
	// Re-count over the whole run, including syscalls after the terminal check.
	if counts := islandOwnerArenaCountV1(calls, trace.base, extent); counts.mapped !=
		trace.counts.mapped || counts.advised != trace.counts.advised ||
		counts.frozen != trace.counts.frozen || counts.unmapped != trace.counts.unmapped ||
		len(counts.failed) != len(trace.counts.failed) {
		t.Fatalf("owner arena syscalls changed after the terminal check: %+v", counts)
	}
	return trace
}

func btoiV1(value bool) int {
	if value {
		return 1
	}
	return 0
}

func islandOwnerArenaLiveV1(
	t *testing.T, pid int, rootSlot uint64, trace *islandOwnerArenaTraceV1,
	calls []islandOwnerArenaSyscallV1,
) {
	t.Helper()
	const extent = uint64(runtimeabi.MemoryTypedOwnerIslandMappingBytesV2)
	root := binary.LittleEndian.Uint64(runtimeTrustPtraceReadV1(t, pid, rootSlot, 8))
	entry := runtimeTrustPtraceReadV1(t, pid, root+
		runtimeabi.MemoryTypedOwnerDirectoryRootOffsetV2+
		runtimeabi.MemoryTypedOwnerDirectoryHeaderBytesV2+
		2*runtimeabi.MemoryTypedOwnerDirectoryEntryBytesV2,
		runtimeabi.MemoryTypedOwnerDirectoryEntryBytesV2)
	rows := binary.LittleEndian.Uint64(entry[16:24])
	island := uint32(runtimeabi.MemoryTypedOwnerResolverIslandV2)
	if binary.LittleEndian.Uint32(entry[8:12]) != island ||
		binary.LittleEndian.Uint32(entry[12:16]) != 0x10 ||
		binary.LittleEndian.Uint32(entry[32:36]) != islandOwnerArenaExtentRowsV1*128 ||
		binary.LittleEndian.Uint32(entry[36:40]) != 128 ||
		binary.LittleEndian.Uint32(entry[40:44]) != islandOwnerArenaExtentRowsV1 ||
		rows%4096 != 0 || rows < 4096 {
		t.Fatalf("Island directory entry geometry = %x", entry[:64])
	}
	base := rows - 4096
	header := runtimeTrustPtraceReadV1(t, pid, base, 64)
	if binary.LittleEndian.Uint32(header[0:4]) != 1 ||
		binary.LittleEndian.Uint32(header[4:8]) != 4096 ||
		binary.LittleEndian.Uint32(header[8:12]) != island ||
		binary.LittleEndian.Uint32(header[12:16]) != 128 ||
		binary.LittleEndian.Uint32(header[16:20]) != islandOwnerArenaExtentRowsV1 ||
		binary.LittleEndian.Uint32(header[36:40]) != 0 {
		t.Fatalf("Island owner arena header = %x", header)
	}
	used := binary.LittleEndian.Uint32(header[20:24])
	if used > islandOwnerArenaExtentRowsV1 {
		t.Fatalf("Island owner arena used rows = %d", used)
	}
	for ordinal := uint32(0); ordinal < used; ordinal++ {
		if row := rows + uint64(ordinal)*128; row%64 != 0 || row+128 > base+extent {
			t.Fatalf("Island owner row %d at %#x leaves the 64-byte aligned extent", ordinal, row)
		}
	}
	// The last row must be readable: the mapping covers every row.
	runtimeTrustPtraceReadV1(t, pid, base+extent-128, 128)
	counts := islandOwnerArenaCountV1(calls, base, extent)
	if counts.mapped != 1 || counts.advised != 1 || counts.frozen != 0 ||
		counts.unmapped != 0 || len(counts.failed) != 0 {
		t.Fatalf("live owner arena syscalls = %+v", counts)
	}
	vmas := islandOwnerArenaVMAsV1(t, pid, base, base+extent)
	covered := base
	for _, vma := range vmas {
		if vma.start > covered || !strings.HasPrefix(vma.perms, "rw-p") ||
			!strings.Contains(" "+vma.flags+" ", " nh ") {
			t.Fatalf("Island owner arena VMA %#x-%#x %s [%s] does not cover %#x",
				vma.start, vma.end, vma.perms, vma.flags, covered)
		}
		covered = vma.end
	}
	if covered < base+extent {
		t.Fatalf("Island owner arena mapped only to %#x of %#x", covered, base+extent)
	}
	*trace = islandOwnerArenaTraceV1{base: base, rowsUsed: used, counts: counts}
}

func islandOwnerArenaTerminalV1(
	t *testing.T, pid int, trace *islandOwnerArenaTraceV1, calls []islandOwnerArenaSyscallV1,
) {
	t.Helper()
	const extent = uint64(runtimeabi.MemoryTypedOwnerIslandMappingBytesV2)
	if trace.base == 0 || trace.terminalChecked {
		t.Fatal("Island owner arena terminal check without one live check")
	}
	counts := islandOwnerArenaCountV1(calls, trace.base, extent)
	if vmas := islandOwnerArenaVMAsV1(t, pid, trace.base, trace.base+extent); len(vmas) != 0 {
		t.Fatalf("Island owner arena remains mapped at teardown: %#x-%#x",
			vmas[0].start, vmas[0].end)
	}
	trace.counts = counts
	for _, call := range counts.failed {
		t.Errorf("unexpected owner arena syscall %+v", call)
	}
	trace.terminalChecked = true
}

// islandOwnerArenaCountV1 counts the syscalls that touch [base, base+extent)
// from the arena mapping on. Any other mapping operation on the extent, such
// as a partial, early or second unmap, counts as failed.
func islandOwnerArenaCountV1(
	calls []islandOwnerArenaSyscallV1, base, extent uint64,
) (counts islandOwnerArenaCountsV1) {
	overlaps := func(addr, length uint64) bool {
		return addr < base+extent && base < addr+length
	}
	for _, call := range calls {
		if call.number == syscall.SYS_MMAP && uint64(call.result) == base {
			// The memrt domain arena has the same 8,392,704-byte size, so
			// only the mapping that returned the arena base identifies it.
			if call.length == extent && call.addr == 0 && call.prot == 3 &&
				call.flags == 0x22 {
				counts.mapped++
			} else {
				counts.failed = append(counts.failed, call)
			}
			continue
		}
		if counts.mapped == 0 {
			continue // earlier unrelated mappings may have used the same addresses
		}
		switch call.number {
		case syscall.SYS_MMAP:
			if call.result > 0 && overlaps(uint64(call.result), call.length) {
				counts.failed = append(counts.failed, call)
			}
		case syscall.SYS_MADVISE:
			if call.addr == base && call.length == extent && call.advice == 15 &&
				call.result == 0 {
				counts.advised++
			} else if overlaps(call.addr, call.length) {
				counts.failed = append(counts.failed, call)
			}
		case syscall.SYS_MUNMAP:
			if call.addr == base && call.length == extent && call.result == 0 &&
				counts.frozen == 1 && counts.unmapped == 0 {
				counts.unmapped++
			} else if overlaps(call.addr, call.length) {
				counts.failed = append(counts.failed, call)
			}
		case syscall.SYS_MPROTECT:
			// Teardown freezes the exact extent read-only once before unmap.
			if call.addr == base && call.length == extent && call.prot == 1 &&
				call.result == 0 && counts.frozen == 0 && counts.unmapped == 0 {
				counts.frozen++
			} else if overlaps(call.addr, call.length) {
				counts.failed = append(counts.failed, call)
			}
		case syscall.SYS_MREMAP:
			if overlaps(call.addr, call.length) {
				counts.failed = append(counts.failed, call)
			}
		}
	}
	return counts
}

type islandOwnerArenaVMAV1 struct {
	start, end   uint64
	perms, flags string
}

func islandOwnerArenaVMAsV1(t *testing.T, pid int, start, end uint64) []islandOwnerArenaVMAV1 {
	t.Helper()
	smaps, err := os.ReadFile(fmt.Sprintf("/proc/%d/smaps", pid))
	if err != nil {
		t.Fatal(err)
	}
	var result []islandOwnerArenaVMAV1
	current := -1
	scanner := bufio.NewScanner(bytes.NewReader(smaps))
	for scanner.Scan() {
		line := scanner.Text()
		var low, high uint64
		var perms string
		if _, err := fmt.Sscanf(line, "%x-%x %s", &low, &high, &perms); err == nil &&
			strings.Contains(strings.Fields(line)[0], "-") {
			current = -1
			if low < end && start < high {
				result = append(result, islandOwnerArenaVMAV1{start: low, end: high, perms: perms})
				current = len(result) - 1
			}
			continue
		}
		if current >= 0 && strings.HasPrefix(line, "VmFlags:") {
			result[current].flags = strings.TrimSpace(strings.TrimPrefix(line, "VmFlags:"))
		}
	}
	if err := scanner.Err(); err != nil {
		t.Fatal(err)
	}
	return result
}

// The counter must reject a second, partial, early or unfrozen unmap of the
// owner extent, so the native test cannot pass on a double release.
func TestIslandOwnerArenaExtentCountRejectsBadUnmapsV1(t *testing.T) {
	const base, extent = uint64(0x7f00_0000_0000), uint64(8_392_704)
	mmap := islandOwnerArenaSyscallV1{number: syscall.SYS_MMAP, length: extent, prot: 3,
		flags: 0x22, result: int64(base)}
	advise := islandOwnerArenaSyscallV1{number: syscall.SYS_MADVISE, addr: base,
		length: extent, advice: 15}
	freeze := islandOwnerArenaSyscallV1{number: syscall.SYS_MPROTECT, addr: base,
		length: extent, prot: 1}
	unmap := islandOwnerArenaSyscallV1{number: syscall.SYS_MUNMAP, addr: base, length: extent}
	partial := unmap
	partial.length = 4096
	for _, test := range []struct {
		name   string
		calls  []islandOwnerArenaSyscallV1
		failed int
	}{
		{"exact", []islandOwnerArenaSyscallV1{mmap, advise, freeze, unmap}, 0},
		{"double", []islandOwnerArenaSyscallV1{mmap, advise, freeze, unmap, unmap}, 1},
		{"partial", []islandOwnerArenaSyscallV1{mmap, advise, freeze, partial, unmap}, 1},
		{"unfrozen", []islandOwnerArenaSyscallV1{mmap, advise, unmap}, 1},
		{"refrozen", []islandOwnerArenaSyscallV1{mmap, advise, freeze, freeze, unmap}, 1},
	} {
		counts := islandOwnerArenaCountV1(test.calls, base, extent)
		if len(counts.failed) != test.failed || counts.mapped != 1 || counts.advised != 1 {
			t.Fatalf("%s: counts = %+v", test.name, counts)
		}
	}
}
