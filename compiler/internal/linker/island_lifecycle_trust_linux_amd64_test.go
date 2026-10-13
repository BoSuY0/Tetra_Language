package linker

import (
	"bytes"
	"crypto/sha256"
	"encoding/binary"
	"fmt"
	"os"
	"runtime"
	"syscall"
	"testing"
	"time"

	"tetra_language/compiler/internal/backend/x64"
	"tetra_language/compiler/internal/buildruntime"
	"tetra_language/compiler/internal/format/elf"
	"tetra_language/compiler/internal/format/tobj"
	"tetra_language/compiler/internal/runtimeabi"
	"tetra_language/compiler/internal/runtimeobjecttrust"
)

// This fixture tests the native operations against the real combined entry,
// allocator, freeze, retained-backing teardown and external-owner teardown.
// The actual consumer/backing bytes receive private-root access only through
// the linker-authenticated closure. This does not enable source Island lowering.
func TestIslandLifecycleTrustedCombinedTeardownNative(t *testing.T) {
	batch := make([]bool, 257)
	for i := range batch {
		batch[i] = true
	}
	for _, test := range []struct {
		name  string
		debug []bool
	}{
		{"unused", nil}, {"normal", []bool{false}}, {"debug", []bool{true}},
		{"reuse-and-retain", []bool{false, true, true, false}}, {"batch-boundary", batch},
	} {
		t.Run(test.name, func(t *testing.T) {
			image, rootSlot := islandLifecycleTrustedImageForTest(t, test.debug)
			for _, fault := range [][2]int{{0, 0}, {2, 0}, {2, 1}} {
				t.Run(fmt.Sprintf("failures-%d-after-%d", fault[0], fault[1]), func(t *testing.T) {
					islandLifecycleRunTrustedImageForTest(t, image, rootSlot, test.debug, fault, false)
				})
			}
		})
	}
}

func islandLifecycleTrustedImageForTest(t *testing.T, debug []bool) (*elf.Image, uint64) {
	return islandLifecycleTrustedProfileImageForTest(
		t, debug, runtimeobjecttrust.ProfileKernelCombined, false,
	)
}

func TestIslandLifecycleTrustedStandaloneTeardownNative(t *testing.T) {
	batch := make([]bool, 257)
	for i := range batch {
		batch[i] = true
	}
	for _, test := range []struct {
		name  string
		debug []bool
	}{
		{"unused", nil}, {"normal", []bool{false}}, {"debug", []bool{true}},
		{"reuse-and-retain", []bool{false, true, true, false}}, {"batch-boundary", batch},
	} {
		t.Run(test.name, func(t *testing.T) {
			image, rootSlot := islandLifecycleTrustedProfileImageForTest(
				t, test.debug, runtimeobjecttrust.ProfileStandalone, false,
			)
			for _, fault := range [][2]int{{0, 0}, {2, 0}, {2, 1}} {
				t.Run(fmt.Sprintf("failures-%d-after-%d", fault[0], fault[1]), func(t *testing.T) {
					islandLifecycleRunTrustedImageForTest(t, image, rootSlot, test.debug, fault, false)
				})
			}
		})
	}
}

func TestIslandLifecycleTrustedStandaloneInheritedEntryNative(t *testing.T) {
	for _, debug := range []bool{false, true} {
		t.Run(fmt.Sprintf("debug-%t", debug), func(t *testing.T) {
			image, rootSlot := islandLifecycleTrustedProfileImageForTest(
				t, []bool{debug}, runtimeobjecttrust.ProfileStandalone, true,
			)
			islandLifecycleRunTrustedImageForTest(t, image, rootSlot, []bool{debug}, [2]int{}, true)
		})
	}
}

func islandLifecycleTrustedProfileImageForTest(
	t *testing.T, debug []bool, mode runtimeobjecttrust.ProfileV1, inherited bool,
) (*elf.Image, uint64) {
	t.Helper()
	bits := tobj.ObjectRequirementIslandBackingV1
	if mode == runtimeobjecttrust.ProfileKernelCombined {
		bits |= tobj.ObjectRequirementKernelMemrtV1
	}
	profile, err := tobj.NewObjectRequirementProfileV1("linux-x64", bits)
	if err != nil {
		t.Fatal(err)
	}
	e := &x64.Emitter{}
	e.Emit(0x53) // preserve rbx and align calls
	var badBinding []int
	if inherited {
		e.MovRaxImm64(runtimeabi.MemoryProcessRootDomainHandleV2)
		e.Emit(0x48, 0x39, 0xc7) // cmp rdi, rax
		badBinding = append(badBinding, e.JnzRel32())
		e.MovRaxImm64(runtimeabi.MemoryProcessRootAllocatorAuthorityV1)
		e.Emit(0x48, 0x39, 0xc6) // cmp rsi, rax
		badBinding = append(badBinding, e.JnzRel32())
	}
	var relocs []tobj.Reloc
	call := func(name string) {
		relocs = append(relocs, tobj.Reloc{Kind: tobj.RelocCallRel32,
			At: uint32(e.CallRel32()), Name: name})
	}
	for i, isDebug := range debug {
		e.MovRaxImm64(runtimeabi.MemoryProcessRootDomainHandleV2)
		e.MovRdiRax()
		e.MovRsiRax()
		e.MovEdxImm32(uint32(4097 + i))
		name := runtimeabi.MemoryRuntimeIslandNewV2Symbol
		if isDebug {
			name = runtimeabi.MemoryRuntimeIslandNewDebugV2Symbol
		}
		call(name)
		e.Emit(0x48, 0x89, 0xc3) // save capability in rbx
		e.MovRdiRax()
		e.MovEsiImm32(17)
		e.MovEdxImm32(1)
		call(runtimeabi.MemoryRuntimeIslandMakeV2Symbol)
		e.Emit(0xc6, 0x00, 0x5a) // write into the live allocation
		e.Emit(0x48, 0x89, 0xdf) // rdi = capability
		call(runtimeabi.MemoryRuntimeIslandResetV2Symbol)
		e.MovRdiRax()
		call(runtimeabi.MemoryRuntimeIslandDropV2Symbol)
	}
	e.MovEaxImm32(syscall.SYS_GETPID)
	e.Syscall()
	e.MovRdiRax()
	e.MovEsiImm32(uint32(syscall.SIGSTOP))
	e.MovEaxImm32(syscall.SYS_KILL)
	e.Syscall()
	e.Emit(0x31, 0xc0, 0x5b, 0xc3)
	if mode == runtimeobjecttrust.ProfileStandalone && len(debug) == 0 {
		// Keep the real dependency closure while the unused-owner main does no work.
		call(runtimeabi.MemoryRuntimeIslandNewV2Symbol)
	}
	failure := len(e.Buf)
	if inherited {
		e.MovEdiImm32(71)
		e.MovEaxImm32(syscall.SYS_EXIT)
		e.Syscall()
		for _, at := range badBinding {
			if err := x64.PatchRel32(e.Buf, at, failure); err != nil {
				t.Fatal(err)
			}
		}
	}
	main := &tobj.Object{Target: "linux-x64", Module: "fixture.island.lifecycle.main",
		Code: e.Buf, Relocs: relocs, RequirementProfile: &profile,
		Symbols: []tobj.Symbol{{Name: "main", Section: tobj.SymbolSectionCodeV1,
			HasSignature: true, ReturnSlots: 1}}}
	if inherited {
		main.Symbols = linuxX64MemoryEntryObjectForTest(t).Symbols
		main.Symbols[0].Section = tobj.SymbolSectionCodeV1
	}
	objects, err := buildruntime.SelectKernelMemrtBindingV1("linux-x64",
		[]*tobj.Object{main}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if mode == runtimeobjecttrust.ProfileStandalone {
		for _, object := range objects {
			if object.RequirementProfile.HasRequirement(tobj.ObjectRequirementKernelMemrtV1) {
				t.Fatal("standalone Island selection pulled in Kernel")
			}
		}
	}
	image, err := LinkLinuxX64RuntimeTrustAutoV1(objects, "main")
	if err != nil {
		t.Fatal(err)
	}
	configuration := image.RData[image.Lifecycle.ConfigurationRDataOffset:]
	if binary.LittleEndian.Uint32(configuration[432:]) != uint32(mode) {
		t.Fatal("automatic Island runtime selected the wrong lifecycle profile")
	}
	layout := elf.LinuxX64LayoutV8(len(image.Code), len(image.RData), len(image.Data), true)
	statusPath := []byte("/proc/self/status\x00")
	statusAt := bytes.Index(image.Data, statusPath)
	const statusOffset = runtimeabi.MemoryRuntimeProcessRootAlignmentV1 - 1 + 16_384
	if statusAt < statusOffset || bytes.Index(image.Data[statusAt+1:], statusPath) >= 0 {
		t.Fatal("fixture cannot identify the unique trusted provider root slot")
	}
	rootSlot := uint64(elf.LinuxX64BaseVaddr+layout.DataOffset) + uint64(statusAt-statusOffset)
	return image, rootSlot
}

func islandLifecycleRunTrustedImageForTest(
	t *testing.T, image *elf.Image, rootSlot uint64, debug []bool, fault [2]int, nonzeroFS bool,
) {
	t.Helper()
	path := t.TempDir() + "/native-island-trusted-teardown"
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
	var initial syscall.PtraceRegs
	if err := syscall.PtraceGetRegs(process.Pid, &initial); err != nil {
		t.Fatal(err)
	}
	if nonzeroFS {
		// The entry uses raw syscalls. A mapped stack address is a valid inert
		// incoming FS base and must survive CURRENT_MAIN attach/detach exactly.
		initial.Fs_base = initial.Rsp
		if err := syscall.PtraceSetRegs(process.Pid, &initial); err != nil {
			t.Fatal(err)
		}
	}
	stops := 0
	var retained [][]byte
	var ownerBase uint64
	var root uint64
	var remainingCount, remainingBytes uint64
	remaining := make(map[uint64]uint64)
	rootGone, atEntry, injected := false, true, 0
	successes := 0
	var unmapBase uint64
	inject := false
	configuration := image.RData[image.Lifecycle.ConfigurationRDataOffset:]
	standalone := binary.LittleEndian.Uint32(configuration[432:]) == 1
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
				unmapBase, inject = 0, false
				if standalone && regs.Orig_rax == syscall.SYS_EXIT && regs.Rdi == 0 && stops == 1 {
					if regs.Fs_base != initial.Fs_base {
						t.Fatal("standalone Island entry did not restore the incoming FS base")
					}
					islandLifecycleCheckTerminalForTest(t, process.Pid, image, retained, ownerBase, root)
					stops++
				}
				if regs.Orig_rax == syscall.SYS_MUNMAP && stops == 1 && !rootGone {
					unmapBase = regs.Rdi
					governor := runtimeTrustPtraceReadV1(t, process.Pid, root+13_056, 32)
					for i, want := range []uint64{remainingBytes, remainingCount, remainingBytes, remainingCount} {
						if got := binary.LittleEndian.Uint64(governor[i*8:]); got != want {
							t.Fatalf("retained governor word %d = %d, want %d before munmap", i, got, want)
						}
					}
					if injected < fault[0] && successes == fault[1] {
						inject = true
						regs.Orig_rax = ^uint64(0)
						if err := syscall.PtraceSetRegs(process.Pid, &regs); err != nil {
							t.Fatal(err)
						}
					}
				}
			} else if unmapBase != 0 {
				if inject {
					regs.Rax = ^uint64(syscall.EIO - 1)
					if err := syscall.PtraceSetRegs(process.Pid, &regs); err != nil {
						t.Fatal(err)
					}
					injected++
				} else if regs.Rax == 0 {
					successes++
					if length, ok := remaining[unmapBase]; ok {
						remainingCount--
						remainingBytes -= length
						delete(remaining, unmapBase)
					}
					rootGone = unmapBase == root
				}
			}
			atEntry = !atEntry
			continue
		}
		if !status.Stopped() || status.StopSignal() != syscall.SIGSTOP {
			t.Fatalf("unexpected native stop = %v", status)
		}
		stops++
		if stops == 1 {
			root = binary.LittleEndian.Uint64(runtimeTrustPtraceReadV1(t, process.Pid, rootSlot, 8))
			entry := runtimeTrustPtraceReadV1(t, process.Pid, root+12_288+128+2*96, 96)
			ownerBase = binary.LittleEndian.Uint64(entry[16:24]) - 4096
			header := runtimeTrustPtraceReadV1(t, process.Pid, ownerBase, 4096)
			wantRetained := 0
			for _, isDebug := range debug {
				if isDebug {
					wantRetained++
				}
			}
			if binary.LittleEndian.Uint32(header[36:40]) != 0 ||
				int(binary.LittleEndian.Uint32(header[40:44])) != wantRetained {
				t.Fatalf("native owner live/retained counts = %x", header[36:44])
			}
			for ordinal := uint32(0); ordinal < binary.LittleEndian.Uint32(header[20:24]); ordinal++ {
				row := runtimeTrustPtraceReadV1(t, process.Pid, ownerBase+4096+uint64(ordinal)*128, 128)
				if binary.LittleEndian.Uint32(row[:4]) == 5 {
					retained = append(retained, row)
					length := binary.LittleEndian.Uint64(row[112:120])
					remaining[binary.LittleEndian.Uint64(row[48:56])] = length
					remainingCount++
					remainingBytes += length
				}
			}
			if len(retained) != wantRetained {
				t.Fatalf("retained native rows = %d, want %d", len(retained), wantRetained)
			}
			continue
		}
		if stops != 2 {
			t.Fatalf("unexpected evidence stop count %d", stops)
		}
		islandLifecycleCheckTerminalForTest(t, process.Pid, image, retained, ownerBase, root)
	}
	contents, err := os.ReadFile(output.Name())
	if err != nil {
		t.Fatal(err)
	}
	if !status.Exited() || status.ExitStatus() != 0 || stops != 2 || len(contents) != 0 ||
		injected != fault[0] || !rootGone || remainingCount != 0 {
		t.Fatalf("native teardown status=%v stops=%d failures=%d rootGone=%t remaining=%d output=%q",
			status, stops, injected, rootGone, remainingCount, contents)
	}
}

func islandLifecycleCheckTerminalForTest(
	t *testing.T, pid int, image *elf.Image, retained [][]byte, ownerBase, root uint64,
) {
	t.Helper()
	layout := elf.LinuxX64LayoutV8(len(image.Code), len(image.RData), len(image.Data), true)
	planAddr := uint64(elf.LinuxX64BaseVaddr + layout.LifecyclePlanOffset)
	wire := runtimeTrustPtraceReadV1(t, pid, planAddr, runtimeabi.MemoryTeardownPlanBytesV5)
	configurationAt := image.Lifecycle.ConfigurationRDataOffset
	configuration := image.RData[configurationAt : configurationAt+512]
	configurationDigest := sha256.Sum256(configuration)
	if err := runtimeabi.ValidateMemoryTeardownPlanV5(wire, configurationDigest); err != nil {
		t.Fatal(err)
	}
	for i, row := range retained {
		entry := wire[64+i*128 : 64+(i+1)*128]
		capability := binary.LittleEndian.Uint64(row[16:24])<<16 |
			uint64(binary.LittleEndian.Uint32(row[4:8]))
		if binary.LittleEndian.Uint32(entry[8:12]) != 0 ||
			!bytes.Equal(entry[16:24], row[48:56]) || !bytes.Equal(entry[24:32], row[112:120]) ||
			!bytes.Equal(entry[32:40], row[8:16]) || !bytes.Equal(entry[112:120], row[104:112]) ||
			binary.LittleEndian.Uint64(entry[120:128]) != capability {
			t.Fatalf("retained plan entry %d does not match the native terminal row: %x", i, entry)
		}
		islandLifecycleRequireUnmappedForTest(t, pid, binary.LittleEndian.Uint64(row[48:56]))
	}
	islandLifecycleRequireUnmappedForTest(t, pid, ownerBase)
	islandLifecycleRequireUnmappedForTest(t, pid, root)
	control := runtimeTrustPtraceReadV1(t, pid,
		uint64(elf.LinuxX64BaseVaddr+layout.LifecycleControlOffset), 256)
	if binary.LittleEndian.Uint64(control) != 1<<16|12 {
		t.Fatal("Island lifecycle did not reach SEALED")
	}
}

func islandLifecycleRequireUnmappedForTest(t *testing.T, pid int, address uint64) {
	t.Helper()
	maps, err := os.ReadFile(fmt.Sprintf("/proc/%d/maps", pid))
	if err != nil {
		t.Fatal(err)
	}
	for _, line := range bytes.Split(maps, []byte{'\n'}) {
		var start, end uint64
		if _, err := fmt.Sscanf(string(line), "%x-%x", &start, &end); err == nil &&
			start <= address && address < end {
			t.Fatalf("terminal mapping %#x remains mapped: %s", address, line)
		}
	}
}
