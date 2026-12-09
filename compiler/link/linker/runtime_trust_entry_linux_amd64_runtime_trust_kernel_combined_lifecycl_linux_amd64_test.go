package linker

import (
	"context"
	"encoding/binary"
	"errors"
	"os"
	"os/exec"
	"runtime"
	"syscall"
	"testing"
	"tetra_language/compiler/ir/format/tobj"
	"tetra_language/compiler/link/format/elf"
	"tetra_language/compiler/runtime/buildruntime"
	"tetra_language/compiler/runtime/buildruntime/memrt"
	"tetra_language/compiler/runtime/runtimeabi"
	"tetra_language/compiler/runtime/runtimeobjecttrust"
	"time"
)

func runtimeTrustKernelCombinedLifecycleFixtureV1(t *testing.T) (string, uint64) {
	t.Helper()
	profile, err := tobj.NewObjectRequirementProfileV1(
		"linux-x64",
		tobj.ObjectRequirementKernelMemrtV1,
	)
	if err != nil {
		t.Fatal(err)
	}
	mainObject := &tobj.Object{
		Target: "linux-x64", Module: "combined-post-root-retry",
		RequirementProfile: &profile,
		Code:               []byte{0x31, 0xc0, 0xc3},
		Symbols: []tobj.Symbol{{
			Name: "main", Section: tobj.SymbolSectionCodeV1,
			HasSignature: true, ReturnSlots: 1,
		}},
	}
	objects, err := buildruntime.SelectKernelMemrtBindingV1(
		"linux-x64",
		[]*tobj.Object{mainObject},
		nil,
	)
	if err != nil {
		t.Fatal(err)
	}
	image, err := LinkLinuxX64RuntimeTrustV1(
		objects,
		"main",
		runtimeobjecttrust.ProfileKernelCombined,
	)
	if err != nil {
		t.Fatal(err)
	}
	layout := elf.LinuxX64LayoutV8(len(image.Code), len(image.RData), len(image.Data), true)
	controlVAddr := uint64(elf.LinuxX64BaseVaddr + layout.LifecycleControlOffset)
	path := t.TempDir() + "/combined-post-root-retry"
	if err := elf.WriteELF64LinuxX64(path, image); err != nil {
		t.Fatal(err)
	}
	return path, controlVAddr
}

func runtimeTrustRunKernelCombinedPostRootFailuresV1(
	t *testing.T,
	path string,
	controlVAddr uint64,
	preFailureCount int,
	postFailureCount int,
	targetBytes uint64,
) runtimeTrustKernelCombinedPostRootResultV1 {
	t.Helper()
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	stderrPath := t.TempDir() + "/stderr"
	stderr, err := os.Create(stderrPath)
	if err != nil {
		t.Fatal(err)
	}
	process, err := os.StartProcess(path, []string{path}, &os.ProcAttr{
		Files: []*os.File{os.Stdin, os.Stdout, stderr},
		Sys:   &syscall.SysProcAttr{Ptrace: true},
	})
	if err != nil {
		_ = stderr.Close()
		t.Fatal(err)
	}
	finished := false
	timer := time.AfterFunc(10*time.Second, func() {
		_ = process.Kill()
	})
	defer func() {
		timer.Stop()
		if !finished {
			_ = process.Kill()
			var status syscall.WaitStatus
			_, _ = syscall.Wait4(process.Pid, &status, 0, nil)
		}
		_ = process.Release()
		_ = stderr.Close()
	}()

	var status syscall.WaitStatus
	if _, err := syscall.Wait4(process.Pid, &status, 0, nil); err != nil {
		t.Fatalf("combined post-root initial wait: %v", err)
	}
	if !status.Stopped() {
		t.Fatalf("combined post-root initial ptrace status = %v", status)
	}
	if err := syscall.PtraceSetOptions(process.Pid, syscall.PTRACE_O_TRACESYSGOOD); err != nil {
		t.Fatalf("combined post-root ptrace options: %v", err)
	}
	result := runtimeTrustKernelCombinedPostRootResultV1{exitCode: -1}
	atEntry := true
	munmapSyscall := false
	targetSyscall := false
	currentSyscall := uint64(0)
	signalToDeliver := 0
	for {
		if err := syscall.PtraceSyscall(process.Pid, signalToDeliver); err != nil {
			if errors.Is(err, syscall.ESRCH) {
				if _, waitErr := syscall.Wait4(process.Pid, &status, 0, nil); waitErr != nil {
					t.Fatalf(
						"combined post-root ptrace terminal wait after %v: %v",
						status,
						waitErr,
					)
				}
				if status.Exited() {
					result.exitCode = status.ExitStatus()
					finished = true
					break
				}
				if status.Signaled() {
					result.signal = status.Signal()
					finished = true
					break
				}
			}
			t.Fatalf("combined post-root ptrace resume after %v: %v", status, err)
		}
		signalToDeliver = 0
		if _, err := syscall.Wait4(process.Pid, &status, 0, nil); err != nil {
			t.Fatalf("combined post-root ptrace wait: %v", err)
		}
		if status.Exited() {
			result.exitCode = status.ExitStatus()
			finished = true
			break
		}
		if status.Signaled() {
			result.signal = status.Signal()
			finished = true
			break
		}
		if !status.Stopped() {
			t.Fatalf("combined post-root ptrace status = %v", status)
		}
		stopSignal := status.StopSignal()
		if int(stopSignal) == int(syscall.SIGTRAP)|0x80 {
			var registers syscall.PtraceRegs
			if err := syscall.PtraceGetRegs(process.Pid, &registers); err != nil {
				t.Fatalf("combined post-root ptrace get registers: %v", err)
			}
			if atEntry {
				currentSyscall = registers.Orig_rax
				munmapSyscall = currentSyscall == uint64(syscall.SYS_MUNMAP)
				targetSyscall = false
				if munmapSyscall {
					var control [8]byte
					count, peekErr := syscall.PtracePeekData(
						process.Pid,
						uintptr(controlVAddr),
						control[:],
					)
					if peekErr != nil || count != len(control) {
						t.Fatalf(
							"combined post-root control read = %d, %v",
							count,
							peekErr,
						)
					}
					const externalTeardownControlV1 = uint64(1<<16|1<<8) |
						uint64(runtimeabi.KernelMemrtLifecycleExternalTeardownV1)
					targetSyscall = binary.LittleEndian.Uint64(control[:]) ==
						externalTeardownControlV1 && registers.Rsi == targetBytes
				}
				if targetSyscall {
					result.targetAttempts++
				}
				atEntry = false
				continue
			}
			inject := false
			if targetSyscall && result.injected < postFailureCount {
				result.injected++
				inject = true
			} else if munmapSyscall && !targetSyscall && result.preInjected < preFailureCount {
				result.preInjected++
				inject = true
			}
			if inject {
				registers.Rax = ^uint64(syscall.EAGAIN - 1)
				if err := syscall.PtraceSetRegs(process.Pid, &registers); err != nil {
					t.Fatalf("combined post-root ptrace set registers: %v", err)
				}
			}
			atEntry = true
			continue
		}
		if stopSignal == syscall.SIGSTOP {
			result.sawEvidenceStop = true
			var authority [64]byte
			for offset := 0; offset < len(authority); offset += 8 {
				if count, err := syscall.PtracePeekData(
					process.Pid,
					uintptr(controlVAddr+176+uint64(offset)),
					authority[offset:offset+8],
				); err != nil || count != 8 {
					t.Fatalf("combined post-root authority read at %d = %d, %v", offset, count, err)
				}
			}
			result.externalCursor = binary.LittleEndian.Uint32(authority[0:4])
			result.externalState = binary.LittleEndian.Uint32(authority[4:8])
			result.externalLastErrno = binary.LittleEndian.Uint32(authority[8:12])
			result.externalUnmapCount = binary.LittleEndian.Uint32(authority[12:16])
			result.externalSequence = binary.LittleEndian.Uint64(authority[16:24])
			result.preRetryCount = binary.LittleEndian.Uint32(authority[24:28])
			result.preDeadline = binary.LittleEndian.Uint64(authority[32:40])
			result.postRetryCount = binary.LittleEndian.Uint32(authority[40:44])
			result.postDeadline = binary.LittleEndian.Uint64(authority[48:56])
			result.lastClock = binary.LittleEndian.Uint64(authority[56:64])
			continue
		}
		if stopSignal != syscall.SIGTRAP {
			signalToDeliver = int(stopSignal)
		}
	}
	if err := stderr.Close(); err != nil {
		t.Fatal(err)
	}
	stderrBytes, err := os.ReadFile(stderrPath)
	if err != nil {
		t.Fatal(err)
	}
	result.stderr = string(stderrBytes)
	return result
}

func TestRuntimeObjectManifestV1EntryRunsTrustedLifecycleAroundMainNative(t *testing.T) {
	provider, err := memrt.BuildLinuxX64V2FullObject()
	if err != nil {
		t.Fatal(err)
	}
	profile, err := tobj.NewObjectRequirementProfileV1(
		"linux-x64",
		tobj.ObjectRequirementUsesMemoryV1,
	)
	if err != nil {
		t.Fatal(err)
	}
	mainObject := &tobj.Object{
		Target: "linux-x64", Module: "trusted-lifecycle-entry-native",
		RequirementProfile: &profile,
		Code:               []byte{0xe8, 0, 0, 0, 0, 0xc3},
		Symbols: []tobj.Symbol{{
			Name: "main", Section: tobj.SymbolSectionCodeV1,
			HasSignature: true, ReturnSlots: 1,
		}},
		Relocs: []tobj.Reloc{{
			Kind: tobj.RelocCallRel32, At: 1,
			Name: runtimeabi.MemoryRuntimeTrimV2Symbol,
		}},
	}
	image, err := LinkLinuxX64RuntimeTrustV1(
		[]*tobj.Object{mainObject, provider},
		"main",
		runtimeobjecttrust.ProfileStandalone,
	)
	if err != nil {
		t.Fatal(err)
	}
	path := t.TempDir() + "/trusted-lifecycle-entry"
	if err := elf.WriteELF64LinuxX64(path, image); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	output, err := exec.CommandContext(ctx, path).CombinedOutput()
	if ctx.Err() != nil {
		t.Fatalf("trusted lifecycle entry timed out: %v", ctx.Err())
	}
	if err != nil {
		t.Fatalf("trusted lifecycle entry: %v, output %q", err, output)
	}
}
