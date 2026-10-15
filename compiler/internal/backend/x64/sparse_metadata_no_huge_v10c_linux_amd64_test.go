//go:build linux && amd64

package x64_test

import (
	"encoding/binary"
	"os"
	"path/filepath"
	"runtime"
	"syscall"
	"testing"
	"time"

	"tetra_language/compiler/internal/backend/x64"
)

func TestSparseMetadataNoHugePagesV10cNativeEdges(t *testing.T) {
	for _, row := range []struct {
		name                        string
		failMap, failAdvice         bool
		positiveAdvice, failCleanup bool
		wantAdvice, wantCleanup     int
		wantSignal                  syscall.Signal
	}{
		{name: "success", wantAdvice: 1},
		{name: "mmap error", failMap: true},
		{name: "advice error", failAdvice: true, wantAdvice: 1, wantCleanup: 1},
		{name: "positive advice", positiveAdvice: true, wantAdvice: 1,
			wantSignal: syscall.SIGILL},
		{name: "cleanup error", failAdvice: true, failCleanup: true,
			wantAdvice: 1, wantCleanup: 1, wantSignal: syscall.SIGILL},
	} {
		t.Run(row.name, func(t *testing.T) {
			runtime.LockOSThread()
			defer runtime.UnlockOSThread()
			e := &x64.Emitter{}
			e.MovEdiImm32(0)
			e.MovEsiImm32(8 * 1024 * 1024)
			e.MovEdxImm32(3)
			e.MovR10dImm32(34)
			e.Emit(0x49, 0xc7, 0xc0, 0xff, 0xff, 0xff, 0xff, 0x45, 0x31, 0xc9)
			e.MovEaxImm32(9)
			e.Syscall()
			e.SparseMetadataNoHugePagesV10c()
			if row.failMap || row.failAdvice {
				e.Emit(0x48, 0x3d, 0xea, 0xff, 0xff, 0xff) // cmp rax,-EINVAL
			} else {
				e.TestRaxRax()
			}
			ok := e.JzRel32()
			if !row.failMap && !row.failAdvice {
				ok = e.JgeRel32()
			}
			e.Emit(0x0f, 0x0b)
			if err := x64.PatchRel32(e.Buf, ok, len(e.Buf)); err != nil {
				t.Fatal(err)
			}
			e.MovEdiImm32(0)
			e.MovEaxImm32(231)
			e.Syscall()
			path := sparseMetadataFixtureV10c(t, e.Buf)
			process, err := os.StartProcess(path, []string{path}, &os.ProcAttr{
				Files: []*os.File{os.Stdin, os.Stdout, os.Stderr},
				Sys:   &syscall.SysProcAttr{Ptrace: true},
			})
			if err != nil {
				t.Fatal(err)
			}
			defer process.Release()
			defer func() {
				_ = process.Kill()
				var status syscall.WaitStatus
				_, _ = syscall.Wait4(process.Pid, &status, 0, nil)
			}()
			timer := time.AfterFunc(5*time.Second, func() { _ = process.Kill() })
			defer timer.Stop()
			var status syscall.WaitStatus
			if _, err := syscall.Wait4(process.Pid, &status, 0, nil); err != nil {
				t.Fatal(err)
			}
			if err := syscall.PtraceSetOptions(process.Pid, syscall.PTRACE_O_TRACESYSGOOD); err != nil {
				t.Fatal(err)
			}
			entry, signal := true, 0
			var mapping uint64
			advice, cleanup := 0, 0
			for {
				if err := syscall.PtraceSyscall(process.Pid, signal); err != nil {
					t.Fatal(err)
				}
				if _, err := syscall.Wait4(process.Pid, &status, 0, nil); err != nil {
					t.Fatal(err)
				}
				if status.Exited() || status.Signaled() {
					break
				}
				signal = 0
				if status.StopSignal() != syscall.SIGTRAP|0x80 {
					signal = int(status.StopSignal())
					continue
				}
				var regs syscall.PtraceRegs
				if err := syscall.PtraceGetRegs(process.Pid, &regs); err != nil {
					t.Fatal(err)
				}
				inject := false
				switch regs.Orig_rax {
				case syscall.SYS_MMAP:
					if entry && row.failMap {
						regs.R10, inject = ^uint64(0), true
					} else if !entry {
						mapping = regs.Rax
					}
				case syscall.SYS_MADVISE:
					if entry {
						advice++
						if regs.Rdi != mapping || regs.Rsi != 8*1024*1024 || regs.Rdx != 15 {
							t.Fatalf("advice range or policy changed: %+v", regs)
						}
					} else if row.failAdvice || row.positiveAdvice {
						regs.Rax, inject = ^uint64(21), true // -EINVAL
						if row.positiveAdvice {
							regs.Rax = 1
						}
					}
				case syscall.SYS_MUNMAP:
					if entry {
						cleanup++
						if regs.Rdi != mapping || regs.Rsi != 8*1024*1024 {
							t.Fatalf("cleanup changed the original range: %+v", regs)
						}
					} else if row.failCleanup {
						regs.Rax, inject = ^uint64(21), true
					}
				}
				if inject {
					if err := syscall.PtraceSetRegs(process.Pid, &regs); err != nil {
						t.Fatal(err)
					}
				}
				entry = !entry
			}
			if row.wantSignal != 0 {
				if !status.Signaled() || status.Signal() != row.wantSignal {
					t.Fatalf("fatal status=%v, want %v", status, row.wantSignal)
				}
			} else if !status.Exited() || status.ExitStatus() != 0 {
				t.Fatalf("native status=%v, want exit 0", status)
			}
			if advice != row.wantAdvice || cleanup != row.wantCleanup {
				t.Fatalf("advice=%d cleanup=%d, want %d/%d", advice, cleanup,
					row.wantAdvice, row.wantCleanup)
			}
		})
	}
}

func sparseMetadataFixtureV10c(t *testing.T, code []byte) string {
	t.Helper()
	data := make([]byte, 4096+len(code))
	copy(data, []byte{0x7f, 'E', 'L', 'F', 2, 1, 1})
	put16 := func(at int, value uint16) { binary.LittleEndian.PutUint16(data[at:], value) }
	put32 := func(at int, value uint32) { binary.LittleEndian.PutUint32(data[at:], value) }
	put64 := func(at int, value uint64) { binary.LittleEndian.PutUint64(data[at:], value) }
	put16(16, 2)
	put16(18, 62)
	put32(20, 1)
	put64(24, 0x401000)
	put64(32, 64)
	put16(52, 64)
	put16(54, 56)
	put16(56, 1)
	put32(64, 1)
	put32(68, 5)
	put64(80, 0x400000)
	put64(88, 0x400000)
	put64(96, uint64(len(data)))
	put64(104, uint64(len(data)))
	put64(112, 4096)
	copy(data[4096:], code)
	path := filepath.Join(t.TempDir(), "sparse-metadata-edges")
	if err := os.WriteFile(path, data, 0o755); err != nil {
		t.Fatal(err)
	}
	return path
}
