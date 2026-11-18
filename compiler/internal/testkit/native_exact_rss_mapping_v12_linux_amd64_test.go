//go:build linux && amd64

package testkit

import (
	"fmt"
	"syscall"
	"testing"
	"time"

	"tetra_language/compiler/internal/backend/x64"
)

const nativeRSSTransientBytesV12 = 16 * 1024 * 1024

func patchNativeRSSJumpV12(t *testing.T, e *x64.Emitter, at int) {
	t.Helper()
	if err := x64.PatchRel32(e.Buf, at, len(e.Buf)); err != nil {
		t.Fatal(err)
	}
}

func emitNativeRSSSuccessfulZeroV12(t *testing.T, e *x64.Emitter) {
	t.Helper()
	e.TestRaxRax()
	ok := e.JzRel32()
	e.Emit(0x0f, 0x0b)
	patchNativeRSSJumpV12(t, e, ok)
}

func emitNativeRSSSuccessfulAddressV12(t *testing.T, e *x64.Emitter) {
	t.Helper()
	e.TestRaxRax()
	ok := e.JgeRel32()
	e.Emit(0x0f, 0x0b)
	patchNativeRSSJumpV12(t, e, ok)
}

func emitNativeRSSExitV12(e *x64.Emitter) {
	e.MovEdiImm32(0)
	e.MovEaxImm32(syscall.SYS_EXIT_GROUP)
	e.Syscall()
}

func emitNativeRSSMmapV12(t *testing.T, e *x64.Emitter, flags uint32) {
	t.Helper()
	e.MovEdiImm32(0)
	e.MovEsiImm32(nativeRSSTransientBytesV12)
	e.MovEdxImm32(syscall.PROT_READ | syscall.PROT_WRITE)
	e.MovR10dImm32(flags)
	e.Emit(0x49, 0xc7, 0xc0, 0xff, 0xff, 0xff, 0xff) // mov r8,-1
	e.MovR9dImm32(0)
	e.MovEaxImm32(syscall.SYS_MMAP)
	e.Syscall()
	emitNativeRSSSuccessfulAddressV12(t, e)
	e.MovR8Rax()
}

func emitNativeRSSTouchV12(e *x64.Emitter) {
	e.MovRdiR8()
	e.MovRaxImm64(0x0101010101010101)
	e.MovEcxImm32(nativeRSSTransientBytesV12 / 8)
	e.RepStosq()
}

func emitNativeRSSMunmapV12(t *testing.T, e *x64.Emitter, bytes uint32) {
	t.Helper()
	e.MovRdiR8()
	e.MovEsiImm32(bytes)
	e.MovEaxImm32(syscall.SYS_MUNMAP)
	e.Syscall()
	emitNativeRSSSuccessfulZeroV12(t, e)
}

func nativeRSSDiscardCodeV12(t *testing.T, operation string) []byte {
	t.Helper()
	e := &x64.Emitter{}
	flags := uint32(syscall.MAP_PRIVATE | syscall.MAP_ANON)
	if operation == "madvise-remove" {
		flags = syscall.MAP_SHARED | syscall.MAP_ANON
	}
	emitNativeRSSMmapV12(t, e, flags)
	emitNativeRSSTouchV12(e)
	switch operation {
	case "munmap":
		emitNativeRSSMunmapV12(t, e, nativeRSSTransientBytesV12)
	case "mremap":
		e.MovRdiR8()
		e.MovEsiImm32(nativeRSSTransientBytesV12)
		e.MovEdxImm32(4096)
		e.MovR10dImm32(0)
		e.MovR8dImm32(0)
		e.MovEaxImm32(syscall.SYS_MREMAP)
		e.Syscall()
		emitNativeRSSSuccessfulAddressV12(t, e)
		e.MovR8Rax()
		emitNativeRSSMunmapV12(t, e, 4096)
	case "madvise-dontneed", "madvise-free", "madvise-remove":
		advice := uint32(syscall.MADV_DONTNEED)
		if operation == "madvise-free" {
			advice = 8
		} else if operation == "madvise-remove" {
			advice = syscall.MADV_REMOVE
		}
		e.MovRdiR8()
		e.MovEsiImm32(nativeRSSTransientBytesV12)
		e.MovEdxImm32(advice)
		e.MovEaxImm32(syscall.SYS_MADVISE)
		e.Syscall()
		emitNativeRSSSuccessfulZeroV12(t, e)
		emitNativeRSSMunmapV12(t, e, nativeRSSTransientBytesV12)
	default:
		t.Fatalf("unknown mapping operation %q", operation)
	}
	emitNativeRSSExitV12(e)
	return e.Buf
}

func nativeRSSBrkCodeV12(t *testing.T) []byte {
	t.Helper()
	e := &x64.Emitter{}
	e.MovEdiImm32(0)
	e.MovEaxImm32(syscall.SYS_BRK)
	e.Syscall()
	emitNativeRSSSuccessfulAddressV12(t, e)
	e.Emit(0x49, 0x89, 0xc4) // mov r12,rax: original break
	e.AddRaxImm32(nativeRSSTransientBytesV12)
	e.Emit(0x49, 0x89, 0xc5) // mov r13,rax: grown break
	e.MovRdiRax()
	e.MovEaxImm32(syscall.SYS_BRK)
	e.Syscall()
	e.Emit(0x4c, 0x39, 0xe8) // cmp rax,r13
	ok := e.JzRel32()
	e.Emit(0x0f, 0x0b)
	patchNativeRSSJumpV12(t, e, ok)
	e.Emit(0x4c, 0x89, 0xe7) // mov rdi,r12
	e.MovRaxImm64(0x0101010101010101)
	e.MovEcxImm32(nativeRSSTransientBytesV12 / 8)
	e.RepStosq()
	e.Emit(0x4c, 0x89, 0xe7) // mov rdi,r12
	e.MovEaxImm32(syscall.SYS_BRK)
	e.Syscall()
	e.Emit(0x4c, 0x39, 0xe0) // cmp rax,r12
	ok = e.JzRel32()
	e.Emit(0x0f, 0x0b)
	patchNativeRSSJumpV12(t, e, ok)
	emitNativeRSSExitV12(e)
	return e.Buf
}

func nativeRSSSysVCodeV12(t *testing.T) []byte {
	t.Helper()
	e := &x64.Emitter{}
	e.MovEdiImm32(0)
	e.MovEsiImm32(nativeRSSTransientBytesV12)
	e.MovEdxImm32(0o1000 | 0o600)
	e.MovEaxImm32(syscall.SYS_SHMGET)
	e.Syscall()
	emitNativeRSSSuccessfulAddressV12(t, e)
	e.MovR9Rax()
	e.MovRdiRax()
	e.MovEsiImm32(0)
	e.MovEdxImm32(0)
	e.MovEaxImm32(syscall.SYS_SHMAT)
	e.Syscall()
	emitNativeRSSSuccessfulAddressV12(t, e)
	e.MovR8Rax()
	emitNativeRSSTouchV12(e)
	e.MovRdiR8()
	e.MovEaxImm32(syscall.SYS_SHMDT)
	e.Syscall()
	emitNativeRSSSuccessfulZeroV12(t, e)
	e.MovRaxR9()
	e.MovRdiRax()
	e.MovEsiImm32(0)
	e.MovEdxImm32(0)
	e.MovEaxImm32(syscall.SYS_SHMCTL)
	e.Syscall()
	emitNativeRSSSuccessfulZeroV12(t, e)
	emitNativeRSSExitV12(e)
	return e.Buf
}

func requireNativeRSSMappingPeakV12(t *testing.T, code []byte, minimumSamples int) {
	t.Helper()
	path := writeNativeRSSFixtureV10c(t, code)
	for _, filtered := range []bool{true, false} {
		t.Run(fmt.Sprintf("filtered=%t", filtered), func(t *testing.T) {
			peak, observed := requireNativeExactRSSV10c(t, path, 128*1024,
				30*time.Second, filtered)
			if !observed {
				if filtered {
					t.Skip("kernel cannot install the optional observation filter")
				}
				t.Fatal("direct native RSS observer did not run")
			}
			if peak.RSS < nativeRSSTransientBytesV12/2048 {
				t.Fatalf("transient 16 MiB mapping was not observed: %+v", peak)
			}
			if peak.Samples < minimumSamples {
				t.Fatalf("mapping edges produced %d samples, want at least %d",
					peak.Samples, minimumSamples)
			}
		})
	}
}

func TestNativeRSSCheckpointSyscallInventoryV12(t *testing.T) {
	for name, number := range map[string]uint64{
		"mmap": syscall.SYS_MMAP, "munmap": syscall.SYS_MUNMAP,
		"mprotect": syscall.SYS_MPROTECT, "madvise": syscall.SYS_MADVISE,
		"mremap": syscall.SYS_MREMAP, "brk": syscall.SYS_BRK,
		"shmat": syscall.SYS_SHMAT, "shmdt": syscall.SYS_SHMDT,
	} {
		t.Run(name, func(t *testing.T) {
			if !nativeRSSMemorySyscallV10c(number) {
				t.Fatalf("mapping syscall %d has no RSS checkpoint", number)
			}
		})
	}
}

func TestNativeExactRSSV12ObservesSysVResidentInterval(t *testing.T) {
	// This is s03's 16 MiB reproducer with the assertion inverted. Six samples
	// require both shmat and shmdt edges in this single-syscall-thread fixture.
	requireNativeRSSMappingPeakV12(t, nativeRSSSysVCodeV12(t), 6)
}

func TestNativeExactRSSV12ObservesDestructiveMappingEdges(t *testing.T) {
	for _, row := range []struct {
		name string
		code func(*testing.T) []byte
	}{
		{"munmap", func(t *testing.T) []byte { return nativeRSSDiscardCodeV12(t, "munmap") }},
		{"mremap", func(t *testing.T) []byte { return nativeRSSDiscardCodeV12(t, "mremap") }},
		{"brk", nativeRSSBrkCodeV12},
		{"madvise-dontneed", func(t *testing.T) []byte {
			return nativeRSSDiscardCodeV12(t, "madvise-dontneed")
		}},
		{"madvise-remove", func(t *testing.T) []byte {
			return nativeRSSDiscardCodeV12(t, "madvise-remove")
		}},
	} {
		t.Run(row.name, func(t *testing.T) {
			requireNativeRSSMappingPeakV12(t, row.code(t), 2)
		})
	}
}

func TestNativeExactRSSV12ObservesMadviseFreeCheckpoint(t *testing.T) {
	// MADV_FREE can retain resident pages until pressure reclaims them. Count
	// stopped edges as well as the peak so a later munmap cannot hide omission.
	requireNativeRSSMappingPeakV12(t,
		nativeRSSDiscardCodeV12(t, "madvise-free"), 5)
}
