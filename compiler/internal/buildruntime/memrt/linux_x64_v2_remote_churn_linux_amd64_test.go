//go:build linux && amd64

package memrt

import (
	"bytes"
	"errors"
	"os"
	"os/exec"
	"strconv"
	"syscall"
	"testing"
	"time"

	"tetra_language/compiler/internal/backend/x64"
	"tetra_language/compiler/internal/format/tobj"
	"tetra_language/compiler/internal/runtimeabi"
)

// This exercises the executable V2 provider, not the successor binding ABI.
// Four persistent OS workers transfer every allocation to the next worker.
// The two monotonically increasing barriers protect record publication and
// consumption. Each worker uses a different small, medium or direct size.
func TestLinuxX64RemoteChurnFourPersistentWorkers(t *testing.T) {
	rounds := uint32(64)
	timeout := 15 * time.Second
	if value := os.Getenv("TETRA_MEMRT_REMOTE_CHURN_ROUNDS"); value != "" {
		parsed, err := strconv.ParseUint(value, 10, 32)
		if err != nil || parsed == 0 || parsed > 1_000_000 {
			t.Fatal("TETRA_MEMRT_REMOTE_CHURN_ROUNDS must be in 1..1000000")
		}
		rounds = uint32(parsed)
		timeout = 10 * time.Minute
	}
	// Every worker reclaims its own remote lane through the public maintenance
	// entry before it detaches, so the binary links the maintenance object and
	// resolves the root without a candidate probe.
	path := linkRemoteMaintenanceRootProbeBinaryForTest(
		t,
		func(rootProbe maintenanceRootProbeForTest) *tobj.Object {
			return remoteChurnObjectForTest(rounds, rootProbe)
		},
		"remote-persistent-churn",
	)
	output, runErr := runRemoteChurnBinaryForTest(t, path, timeout)
	if runErr != nil {
		t.Fatalf("remote churn: %v; output=%q", runErr, output)
	}
	t.Logf("four distinct OS workers: %d allocations and %d churn provider operations",
		4*uint64(rounds), 12*uint64(rounds))
}

func TestLinuxX64RemoteChurnFailureOracle(t *testing.T) {
	for _, row := range []struct {
		name string
		code int
	}{
		{"parent_before_shared_mapping", 91},
		{"child_nonzero_exit", 93},
		{"child_signal", int(syscall.SIGILL)},
	} {
		t.Run(row.name, func(t *testing.T) {
			path := linkRemoteMaintenanceRootProbeBinaryForTest(t,
				func(rootProbe maintenanceRootProbeForTest) *tobj.Object {
					return remoteChurnObjectWithFaultForTest(2, row.name, rootProbe)
				},
				"remote-oracle-"+row.name)
			output, err := runRemoteChurnBinaryForTest(t, path, 15*time.Second)
			var exitError *exec.ExitError
			if !errors.As(err, &exitError) || exitError.ExitCode() != row.code {
				t.Fatalf("fault %q: %v; output=%q; want exit %d", row.name, err, output, row.code)
			}
		})
	}
}

func runRemoteChurnBinaryForTest(
	t *testing.T, path string, timeout time.Duration,
) (string, error) {
	t.Helper()
	var output bytes.Buffer
	command := exec.Command(path)
	command.Stdout, command.Stderr = &output, &output
	command.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	if err := command.Start(); err != nil {
		t.Fatal(err)
	}
	// These CLONE_VM children have separate thread groups. Kill the entire
	// process group on every exit path, including a parent-only failure.
	defer syscall.Kill(-command.Process.Pid, syscall.SIGKILL)
	done := make(chan error, 1)
	go func() { done <- command.Wait() }()
	timer := time.NewTimer(timeout)
	defer timer.Stop()
	select {
	case err := <-done:
		return output.String(), err
	case <-timer.C:
		_ = syscall.Kill(-command.Process.Pid, syscall.SIGKILL)
		<-done
		t.Fatal("remote churn exceeded its native timeout")
	}
	return "", nil // t.Fatal above does not return.
}

func remoteChurnObjectForTest(
	rounds uint32,
	rootProbe maintenanceRootProbeForTest,
) *tobj.Object {
	return remoteChurnObjectWithFaultForTest(rounds, "", rootProbe)
}

func remoteChurnObjectWithFaultForTest(
	rounds uint32,
	fault string,
	rootProbe maintenanceRootProbeForTest,
) *tobj.Object {
	e := &x64.Emitter{}
	relocs := []tobj.Reloc{}
	failures := []int{}
	children := []int{}
	emitWorkerTestPrologue(e)
	e.SubRspImm32(48)
	if fault == "child_signal" {
		// The deliberate SIGILL oracle must not create a core dump. This limit
		// applies only to the generated probe and its inherited child processes.
		e.XorEaxEax()
		e.MovMem64RspDispRax(0)
		e.MovMem64RspDispRax(8)
		e.MovEdiImm32(4)         // RLIMIT_CORE
		e.Emit(0x48, 0x89, 0xe6) // mov rsi, rsp: {soft=0, hard=0}
		e.MovEaxImm32(160)       // setrlimit
		e.Syscall()
		e.TestRaxRax()
		set := e.JzRel32()
		e.MovEaxImm32(94)
		failures = append(failures, e.JmpRel32())
		patchMemoryRuntimeJump(e, set, len(e.Buf))
	}
	if fault == "parent_before_shared_mapping" {
		e.MovEaxImm32(91)
		failures = append(failures, e.JmpRel32())
	}
	emitMaintenanceLoadExactRootForTest(e, &relocs, rootProbe)
	e.Emit(0x49, 0x89, 0xc4) // root -> r12
	emitInitCallForTest(e, &relocs)
	emitLifecycleStatusCheckForTest(e, runtimeabi.MemoryRuntimeV2StatusOK, 1, &failures)
	emitWorkerAttachForTest(e, &relocs, 4101, 0x5101, 0, 1)
	emitLifecycleStatusCheckForTest(e, runtimeabi.MemoryRuntimeV2StatusOK, 2, &failures)
	e.Emit(0x48, 0x89, 0xd3) // TLS -> rbx
	emitLifecycleMmapForTest(e, lifecycleSharedBytes)
	emitLifecycleMmapCheckForTest(e, 3, &failures)
	e.MovR15Rax()
	e.Emit(0x48, 0x89, 0xd8) // mov rax, rbx
	emitRemoteChurnStoreSharedForTest(e, 128)
	for index := 1; index < 4; index++ {
		emitWorkerAttachForTest(e, &relocs, uint32(4101+index),
			uint32(0x5101+index), 0, 2)
		emitLifecycleStatusCheckForTest(e, runtimeabi.MemoryRuntimeV2StatusOK, 4, &failures)
		e.MovRaxRdx()
		emitRemoteChurnStoreSharedForTest(e, uint32(128+index*8))
		e.Emit(0x49, 0x89, 0xd5) // prepared TLS -> r13
		emitLifecycleMmapForTest(e, lifecycleChildStackBytes)
		emitLifecycleMmapCheckForTest(e, 5, &failures)
		emitRemoteChurnStoreSharedForTest(e, uint32(192+(index-1)*8))
		e.Emit(0x49, 0x89, 0xc6) // stack -> r14
		children = append(children, emitWorkerCloneSetTLSForTest(e, 6, &failures))
	}
	emitRemoteChurnWorkerForTest(e, &relocs, 0, rounds)
	for index := 0; index < 3; index++ {
		emitRemoteWaitChildForTest(e, 7, &failures)
	}
	// Allocation drains the main worker's final remote item. Release the probe
	// locally, then trim while the main worker remains attached.
	emitDirectAllocateForTest(e, &relocs, 17, 16)
	emitLifecycleStatusCheckForTest(e, runtimeabi.MemoryRuntimeV2StatusOK, 8, &failures)
	e.Emit(0x4c, 0x8b, 0x2c, 0x24, 0x4c, 0x8b, 0x74, 0x24, 0x08)
	for _, symbol := range []string{
		runtimeabi.MemoryRuntimeDropBeginV2Symbol, runtimeabi.MemoryRuntimeDropFinishV2Symbol,
	} {
		emitDirectDropCallForTest(e, &relocs, symbol)
		emitLifecycleStatusCheckForTest(e, runtimeabi.MemoryRuntimeV2StatusOK, 9, &failures)
	}
	emitTrimCallForTest(e, &relocs, true)
	emitLifecycleStatusCheckForTest(e, runtimeabi.MemoryRuntimeV2StatusOK, 10, &failures)
	for _, offset := range []int{
		linuxX64MemoryRootLiveCountOffset, linuxX64MemoryRootRemoteCountOffset,
	} {
		emitDirectRootQwordCheckForTest(e, uint32(offset), 0, 11, &failures)
	}
	emitDirectDetachAndShutdownForTest(e, &relocs, 12, &failures, rootProbe)
	for index := 0; index < 3; index++ {
		emitRemoteChurnLoadSharedForTest(e, uint32(192+index*8))
		e.MovRdiRax()
		e.MovEsiImm32(lifecycleChildStackBytes)
		e.MovEaxImm32(linuxSysMunmap)
		e.Syscall()
	}
	e.MovRdiR15()
	e.MovEsiImm32(lifecycleSharedBytes)
	e.MovEaxImm32(linuxSysMunmap)
	e.Syscall()
	e.XorEaxEax()
	// Failure jumps land after both cleanup and success zeroing. R15 can be
	// uninitialized on early failures, and a child's nonzero status must survive.
	for _, at := range failures {
		patchMemoryRuntimeJump(e, at, len(e.Buf))
	}
	e.AddRspImm32(48)
	emitWorkerTestRestoreAndReturn(e)
	for index, at := range children {
		patchMemoryRuntimeJump(e, at, len(e.Buf))
		e.SubRspImm32(48)
		emitWorkerAttachForTest(e, &relocs, uint32(4102+index),
			uint32(0x5102+index), 13, 3)
		emitWorkerChildStatusOrExitForTest(e, runtimeabi.MemoryRuntimeV2StatusOK, 20)
		emitWorkerFSSelfCheckForChildForTest(e, 21)
		e.Emit(0x4c, 0x89, 0xeb) // installed TLS -> rbx
		emitRemoteChurnWorkerForTest(e, &relocs, index+1, rounds)
		emitRemoteChurnDrainOwnRouteForTest(e, &relocs)
		e.Emit(0x48, 0x89, 0xdf) // mov rdi, rbx
		e.MovEsiImm32(uint32(runtimeabi.MemoryWorkerDetachCurrentV2))
		emitRuntimeCallForTest(e, &relocs, runtimeabi.MemoryRuntimeWorkerDetachV2Symbol)
		emitWorkerChildStatusOrExitForTest(e, runtimeabi.MemoryRuntimeV2StatusOK, 22)
		if index == 0 && fault == "child_nonzero_exit" {
			emitWorkerChildExitForTest(e, 93)
		}
		if index == 0 && fault == "child_signal" {
			e.Emit(0x0f, 0x0b) // ud2: parent must preserve SIGILL as a failure.
		}
		emitWorkerChildExitForTest(e, 0)
	}
	return memoryRuntimeMainObjectForTest(e.Buf, relocs)
}

// emitRemoteChurnDrainOwnRouteForTest empties this worker's own remote lane
// through the public maintenance entry. Every peer freed this worker's blocks
// remotely, and detach never drains: it proves the route's counters zero, so
// the owner must reclaim its pending work first. The progress word carries the
// drained count in its low half and MORE in bit 32, so the loop runs until
// MORE is clear.
func emitRemoteChurnDrainOwnRouteForTest(e *x64.Emitter, relocs *[]tobj.Reloc) {
	loop := len(e.Buf)
	e.Emit(0x48, 0x89, 0xdf) // mov rdi, rbx
	e.MovEsiImm32(64)
	e.MovEdxImm32(1)
	emitRuntimeCallForTest(
		e, relocs, runtimeabi.MemoryRuntimeWorkerMaintenanceV1Symbol,
	)
	e.Emit(0x49, 0x89, 0xd6) // mov r14, rdx (progress)
	emitWorkerChildStatusOrExitForTest(e, runtimeabi.MemoryRuntimeV2StatusOK, 23)
	e.Emit(0x49, 0xc1, 0xee, 0x20) // shr r14, 32
	e.Emit(0x4d, 0x85, 0xf6)       // test r14, r14
	more := e.JnzRel32()
	patchMemoryRuntimeJump(e, more, loop)
}

func emitRemoteChurnWorkerForTest(
	e *x64.Emitter, relocs *[]tobj.Reloc, index int, rounds uint32,
) {
	e.MovEaxImm32(186) // gettid
	e.Syscall()
	emitRemoteChurnStoreSharedForTest(e, uint32(160+index*8))
	e.MovEaxImm32(1)
	emitRemoteChurnBarrierForTest(e, index)
	if index == 0 {
		// Both kernel identities and installed/prepared TLS bases must differ.
		for _, base := range []uint32{128, 160} {
			for left := uint32(0); left < 4; left++ {
				emitRemoteChurnLoadSharedForTest(e, base+left*8)
				e.TestRaxRax()
				emitRemoteChurnRequireForTest(e, e.JnzRel32(), 30)
				for right := left + 1; right < 4; right++ {
					e.Emit(0x49, 0x3b, 0x87) // cmp rax, [r15+disp32]
					emitWorkerUint32ForTest(e, base+right*8)
					emitRemoteChurnRequireForTest(e, e.JnzRel32(), 31)
				}
			}
		}
	}
	e.MovEaxImm32(2)
	emitRemoteChurnBarrierForTest(e, index)
	e.MovEaxImm32(1)
	e.MovMem64RspDispRax(40)
	loop := len(e.Buf)
	requested := []uint32{17, 513, 4097, 32769}[index]
	emitDirectAllocateForTest(e, relocs, requested, 16)
	emitWorkerChildStatusOrExitForTest(e, runtimeabi.MemoryRuntimeV2StatusOK, 32)
	for word := uint32(0); word < 3; word++ {
		e.MovRaxFromRspDisp(int32(word * 8))
		emitRemoteChurnStoreSharedForTest(e, uint32(index*24)+word*8)
	}
	emitRemoteChurnScanForTest(e, index, 0, 33)
	emitRemoteChurnFillForTest(e, index, 0xa5)
	e.MovRaxFromRspDisp(40)
	e.Emit(0x48, 0x8d, 0x44, 0x00, 0x01) // phase = round*2+1
	emitRemoteChurnBarrierForTest(e, index)
	peer := (index + 3) % 4
	emitRemoteChurnScanForTest(e, peer, 0xa5, 34)
	emitRemoteChurnLoadSharedForTest(e, uint32(peer*24))
	e.Emit(0x49, 0x89, 0xc5) // pointer -> r13
	emitRemoteChurnLoadSharedForTest(e, uint32(peer*24+8))
	e.Emit(0x49, 0x89, 0xc6) // token -> r14
	emitDirectDropCallForTest(e, relocs, runtimeabi.MemoryRuntimeDropBeginV2Symbol)
	emitWorkerChildStatusOrExitForTest(e, runtimeabi.MemoryRuntimeV2StatusOK, 35)
	emitRemoteChurnFillForTest(e, peer, 0)
	emitDirectDropCallForTest(e, relocs, runtimeabi.MemoryRuntimeDropFinishV2Symbol)
	emitWorkerChildStatusOrExitForTest(e, runtimeabi.MemoryRuntimeV2StatusOK, 36)
	e.MovRaxFromRspDisp(40)
	e.Emit(0x48, 0x8d, 0x44, 0x00, 0x02) // phase = round*2+2
	emitRemoteChurnBarrierForTest(e, index)
	e.MovRaxFromRspDisp(40)
	e.AddRaxImm32(1)
	e.MovMem64RspDispRax(40)
	e.CmpRaxImm32(int32(rounds))
	finished := e.JgRel32()
	at := e.JmpRel32()
	patchMemoryRuntimeJump(e, at, loop)
	patchMemoryRuntimeJump(e, finished, len(e.Buf))
}

func emitRemoteChurnBarrierForTest(e *x64.Emitter, index int) {
	emitRemoteChurnStoreSharedForTest(e, uint32(256+index*64))
	for peer := 0; peer < 4; peer++ {
		wait := len(e.Buf)
		e.Emit(0x49, 0x39, 0x87) // cmp [r15+peer_phase], rax
		emitWorkerUint32ForTest(e, uint32(256+peer*64))
		ready := e.JgeRel32()
		e.Emit(0xf3, 0x90)
		at := e.JmpRel32()
		patchMemoryRuntimeJump(e, at, wait)
		patchMemoryRuntimeJump(e, ready, len(e.Buf))
	}
}

func emitRemoteChurnScanForTest(e *x64.Emitter, index int, value byte, code uint32) {
	emitRemoteChurnLoadSharedForTest(e, uint32(index*24))
	e.MovRdiRax()
	emitRemoteChurnLoadSharedForTest(e, uint32(index*24+16))
	e.MovRcxRax()
	e.MovEaxImm32(uint32(value))
	e.Emit(0xfc, 0xf3, 0xae) // cld; repe scasb
	emitRemoteChurnRequireForTest(e, e.JzRel32(), code)
}

func emitRemoteChurnFillForTest(e *x64.Emitter, index int, value byte) {
	emitRemoteChurnLoadSharedForTest(e, uint32(index*24))
	e.MovRdiRax()
	emitRemoteChurnLoadSharedForTest(e, uint32(index*24+16))
	e.MovRcxRax()
	e.MovEaxImm32(uint32(value))
	e.Emit(0xfc, 0xf3, 0xaa) // cld; rep stosb
}

func emitRemoteChurnRequireForTest(e *x64.Emitter, jump int, code uint32) {
	emitWorkerChildExitForTest(e, code)
	patchMemoryRuntimeJump(e, jump, len(e.Buf))
}

func emitRemoteChurnStoreSharedForTest(e *x64.Emitter, offset uint32) {
	e.Emit(0x49, 0x89, 0x87) // mov [r15+disp32], rax
	emitWorkerUint32ForTest(e, offset)
}

func emitRemoteChurnLoadSharedForTest(e *x64.Emitter, offset uint32) {
	e.Emit(0x49, 0x8b, 0x87) // mov rax, [r15+disp32]
	emitWorkerUint32ForTest(e, offset)
}
