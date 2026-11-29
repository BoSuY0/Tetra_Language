//go:build linux && amd64

package testkit

import (
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"syscall"
	"testing"
	"time"

	"tetra_language/compiler/internal/backend/x64"
)

func TestNativeSmapsResidentTotalsV10c(t *testing.T) {
	header := "1000-2000 rw-p 00000000 00:00 0\n"
	valid := header + "Rss: 8 kB\nPss: 4 kB\nAnonHugePages: 0 kB\n"
	for _, row := range []struct {
		name, input string
		want        NativeResidentV10c
		bad         bool
	}{
		{"exact", valid, NativeResidentV10c{RSS: 8, PSS: 4}, false},
		{"sum", valid + strings.Replace(valid, "1000-2000", "2000-3000", 1),
			NativeResidentV10c{RSS: 16, PSS: 8}, false},
		{"kernel rollup", strings.Replace(valid, "1000-2000", "1000-9000", 1),
			NativeResidentV10c{RSS: 8, PSS: 4}, false},
		{"ignore approximate", valid + "VmHWM: 999999 kB\nVmRSS: 888888 kB\n",
			NativeResidentV10c{RSS: 8, PSS: 4}, false},
		{"ignore Pss subfields", valid + "Pss_Anon: 4 kB\nPss_Dirty: 4 kB\n",
			NativeResidentV10c{RSS: 8, PSS: 4}, false},
		{"ASCII whitespace", strings.ReplaceAll(valid, " ", "\t\v\f\r "),
			NativeResidentV10c{RSS: 8, PSS: 4}, false},
		{"Unicode whitespace", strings.ReplaceAll(valid, " ", "\u2003"),
			NativeResidentV10c{RSS: 8, PSS: 4}, false},
		{"Unicode field boundary", header + "\u2003Rss: 8 kB\nPss:\u00a04 kB\n",
			NativeResidentV10c{RSS: 8, PSS: 4}, false},
		{"ignored field noise", valid + "Pss_Dirty: \xff\u2003\nVmHWM: 9223372036854775808 kB\n",
			NativeResidentV10c{RSS: 8, PSS: 4}, false},
		{"huge", strings.Replace(valid, "AnonHugePages: 0", "AnonHugePages: 2048", 1),
			NativeResidentV10c{RSS: 8, PSS: 4, AnonHuge: 2048}, false},
		{"empty", "", NativeResidentV10c{}, true},
		{"no header", "Rss: 8 kB\nPss: 4 kB\n", NativeResidentV10c{}, true},
		{"bad range", "2000-1000 rw-p 0 00:00 0\n" + valid,
			NativeResidentV10c{}, true},
		{"malformed mapping token", "bad-range rw-p 0 00:00 0\n" + valid,
			NativeResidentV10c{}, true},
		{"upper-case alias does not supply Rss", strings.Replace(valid, "Rss:", "RSS:", 1),
			NativeResidentV10c{}, true},
		{"missing Rss", header + "Pss: 4 kB\n", NativeResidentV10c{}, true},
		{"missing Pss", header + "Rss: 8 kB\n", NativeResidentV10c{}, true},
		{"incomplete earlier mapping", header + valid, NativeResidentV10c{}, true},
		{"duplicate Rss", valid + "Rss: 8 kB\n", NativeResidentV10c{}, true},
		{"duplicate mapping", valid + valid, NativeResidentV10c{}, true},
		{"duplicate Pss", valid + "Pss: 4 kB\n", NativeResidentV10c{}, true},
		{"duplicate huge", valid + "AnonHugePages: 0 kB\n", NativeResidentV10c{}, true},
		{"negative", strings.Replace(valid, "Rss: 8", "Rss: -8", 1),
			NativeResidentV10c{}, true},
		{"units", strings.Replace(valid, "Pss: 4 kB", "Pss: 4 MB", 1),
			NativeResidentV10c{}, true},
		{"extra", strings.Replace(valid, "Rss: 8 kB", "Rss: 8 kB extra", 1),
			NativeResidentV10c{}, true},
		{"invalid", strings.Replace(valid, "Rss: 8", "Rss: no", 1),
			NativeResidentV10c{}, true},
		{"overflow", header + "Rss: 9223372036854775807 kB\nPss: 0 kB\n" +
			strings.Replace(valid, "1000-2000", "2000-3000", 1),
			NativeResidentV10c{}, true},
	} {
		t.Run(row.name, func(t *testing.T) {
			got, err := parseNativeSmapsV10c(row.input)
			if (err != nil) != row.bad || (!row.bad && got != row.want) {
				t.Fatalf("totals=%+v, error=%v; want %+v, bad=%t", got, err, row.want, row.bad)
			}
		})
	}
}

func TestNativeRSSCheckpointTableMatchesFilter(t *testing.T) {
	want := make(map[uint64]bool)
	for _, n := range nativeRSSCheckpointSyscallsV12 {
		want[uint64(n)] = true
	}
	for n := uint64(0); n <= uint64(len(nativeRSSCheckpointTableV12)); n++ {
		if nativeRSSMemorySyscallV10c(n) != want[n] {
			t.Fatalf("checkpoint selection differs from the filter at syscall %d", n)
		}
	}
	if nativeRSSMemorySyscallV10c(1<<32+uint64(syscall.SYS_MMAP)) ||
		nativeRSSMemorySyscallV10c(^uint64(0)) {
		t.Fatal("an out-of-range syscall matched the checkpoint table")
	}
}

func TestNativeResidentReaderV10cRefreshesSamples(t *testing.T) {
	path := filepath.Join(t.TempDir(), "resident-fields")
	if err := os.WriteFile(path, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	file, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	reader := nativeResidentReaderV10c{files: map[int]nativeResidentFileV10c{1: {file: file}}}
	defer reader.close()
	for _, row := range []struct {
		name, source string
		want         NativeResidentV10c
	}{
		{"small", "Rss: 8 kB\nPss: 4 kB\n", NativeResidentV10c{RSS: 8, PSS: 4}},
		{"grown", "Rss: 4096 kB\nPss: 2048 kB\n" + strings.Repeat("Ignored: 0 kB\n", 800),
			NativeResidentV10c{RSS: 4096, PSS: 2048}},
		{"discarded", "Rss: 4 kB\nPss: 2 kB\n", NativeResidentV10c{RSS: 4, PSS: 2}},
	} {
		t.Run(row.name, func(t *testing.T) {
			data := "1000-2000 rw-p 00000000 00:00 0\n" + row.source
			if err := os.WriteFile(path, []byte(data), 0o600); err != nil {
				t.Fatal(err)
			}
			if got := reader.snapshot(t, 1); got != row.want {
				t.Fatalf("resident totals=%+v, want %+v", got, row.want)
			}
		})
	}
	reader.forget(1)
	if len(reader.files) != 0 {
		t.Fatal("terminal thread retains its proc file")
	}
	if _, err := file.Stat(); !errors.Is(err, os.ErrClosed) {
		t.Fatalf("terminal proc file is not closed: %v", err)
	}
}

func TestNativeRSSNonGrowingExitEvidenceV10c(t *testing.T) {
	regs := syscall.PtraceRegs{Orig_rax: syscall.SYS_MUNMAP}
	info := nativeRSSSyscallInfoV10c{Op: 2, Arch: 0xc000003e}
	mmap := func(r *syscall.PtraceRegs, i *nativeRSSSyscallInfoV10c) {
		r.Orig_rax, r.Rax, r.Rdx = syscall.SYS_MMAP, 0x10000, syscall.PROT_READ|syscall.PROT_WRITE
		r.R10, r.R8 = 0x22, ^uint64(0)
		i.Data[0] = r.Rax
	}
	for _, row := range []struct {
		name       string
		mutate     func(*syscall.PtraceRegs, *nativeRSSSyscallInfoV10c, *uintptr, *bool)
		wantElided bool
	}{
		{"munmap exit", nil, true},
		{"decommit exit", func(r *syscall.PtraceRegs, _ *nativeRSSSyscallInfoV10c,
			_ *uintptr, _ *bool) {
			r.Orig_rax, r.Rdx = syscall.SYS_MADVISE, syscall.MADV_DONTNEED
		}, true},
		{"protection removal", func(r *syscall.PtraceRegs, _ *nativeRSSSyscallInfoV10c,
			_ *uintptr, _ *bool) {
			r.Orig_rax = syscall.SYS_MPROTECT
		}, true},
		{"permission enable without locks", func(r *syscall.PtraceRegs,
			_ *nativeRSSSyscallInfoV10c, _ *uintptr, _ *bool) {
			r.Orig_rax, r.Rdx = syscall.SYS_MPROTECT, syscall.PROT_READ|syscall.PROT_WRITE
		}, true},
		{"anonymous map", func(r *syscall.PtraceRegs, i *nativeRSSSyscallInfoV10c,
			_ *uintptr, _ *bool) {
			mmap(r, i)
		}, true},
		{"anonymous fixed map", func(r *syscall.PtraceRegs, i *nativeRSSSyscallInfoV10c,
			_ *uintptr, _ *bool) {
			mmap(r, i)
			r.R10 = 0x32
		}, true},
		{"populated map", func(r *syscall.PtraceRegs, i *nativeRSSSyscallInfoV10c,
			_ *uintptr, _ *bool) {
			mmap(r, i)
			r.R10 |= 0x8000
		}, false},
		{"locked map", func(r *syscall.PtraceRegs, i *nativeRSSSyscallInfoV10c,
			_ *uintptr, _ *bool) {
			mmap(r, i)
			r.R10 |= 0x2000
		}, false},
		{"huge map", func(r *syscall.PtraceRegs, i *nativeRSSSyscallInfoV10c,
			_ *uintptr, _ *bool) {
			mmap(r, i)
			r.R10 |= 0x40000
		}, false},
		{"unmatched descriptor", func(r *syscall.PtraceRegs, i *nativeRSSSyscallInfoV10c,
			_ *uintptr, _ *bool) {
			mmap(r, i)
			r.R8 = 0
		}, false},
		{"unmatched offset", func(r *syscall.PtraceRegs, i *nativeRSSSyscallInfoV10c,
			_ *uintptr, _ *bool) {
			mmap(r, i)
			r.R9 = 4096
		}, false},
		{"unmatched protection", func(r *syscall.PtraceRegs, i *nativeRSSSyscallInfoV10c,
			_ *uintptr, _ *bool) {
			mmap(r, i)
			r.Rdx = syscall.PROT_EXEC
		}, false},
		{"unmatched map result", func(r *syscall.PtraceRegs, i *nativeRSSSyscallInfoV10c,
			_ *uintptr, _ *bool) {
			mmap(r, i)
			i.Data[0] ^= 1
		}, false},
		{"entry stop", func(_ *syscall.PtraceRegs, i *nativeRSSSyscallInfoV10c,
			_ *uintptr, _ *bool) {
			i.Op = 1
		}, false},
		{"unknown stop", func(_ *syscall.PtraceRegs, i *nativeRSSSyscallInfoV10c,
			_ *uintptr, _ *bool) {
			i.Op = 0
		}, false},
		{"other architecture", func(_ *syscall.PtraceRegs, i *nativeRSSSyscallInfoV10c,
			_ *uintptr, _ *bool) {
			i.Arch ^= 1
		}, false},
		{"short exit", func(_ *syscall.PtraceRegs, _ *nativeRSSSyscallInfoV10c,
			s *uintptr, _ *bool) {
			*s = 32
		}, false},
		{"register failure", func(r *syscall.PtraceRegs, _ *nativeRSSSyscallInfoV10c,
			_ *uintptr, _ *bool) {
			r.Rax = 1
		}, false},
		{"payload failure", func(_ *syscall.PtraceRegs, i *nativeRSSSyscallInfoV10c,
			_ *uintptr, _ *bool) {
			i.Data[0] = 1
		}, false},
		{"error flag", func(_ *syscall.PtraceRegs, i *nativeRSSSyscallInfoV10c,
			_ *uintptr, _ *bool) {
			i.Data[1] = 1
		}, false},
		{"mapping call", func(r *syscall.PtraceRegs, _ *nativeRSSSyscallInfoV10c,
			_ *uintptr, _ *bool) {
			r.Orig_rax = syscall.SYS_MMAP
		}, false},
		{"other advice", func(r *syscall.PtraceRegs, _ *nativeRSSSyscallInfoV10c,
			_ *uintptr, _ *bool) {
			r.Orig_rax = syscall.SYS_MADVISE
		}, false},
		{"possible sharer or future lock", func(_ *syscall.PtraceRegs,
			_ *nativeRSSSyscallInfoV10c, _ *uintptr, simple *bool) {
			*simple = false
		}, false},
	} {
		t.Run(row.name, func(t *testing.T) {
			r, i, size, simple := regs, info, uintptr(33), true
			if row.mutate != nil {
				row.mutate(&r, &i, &size, &simple)
			}
			if got := nativeRSSProvenNonGrowingExitV10c(r, i, size, simple); got != row.wantElided {
				t.Fatalf("elided=%t, want %t", got, row.wantElided)
			}
		})
	}
}

func TestNativeRSSResidentNeutralEntryEvidenceV10c(t *testing.T) {
	regs := syscall.PtraceRegs{Orig_rax: syscall.SYS_MMAP, Rsi: 4096,
		Rdx: syscall.PROT_READ | syscall.PROT_WRITE, R10: 0x22, R8: ^uint64(0)}
	info := nativeRSSSyscallInfoV10c{Op: 1, Arch: 0xc000003e,
		Data: [8]uint64{regs.Orig_rax, regs.Rdi, regs.Rsi, regs.Rdx, regs.R10, regs.R8, regs.R9}}
	for _, row := range []struct {
		name   string
		mutate func(*syscall.PtraceRegs, *nativeRSSSyscallInfoV10c, *uintptr, *bool)
		elided bool
	}{
		{"non-fixed anonymous map", nil, true},
		{"permission removal", func(r *syscall.PtraceRegs, i *nativeRSSSyscallInfoV10c,
			_ *uintptr, _ *bool) {
			r.Orig_rax, r.Rdx = syscall.SYS_MPROTECT, syscall.PROT_NONE
			i.Data[0], i.Data[3] = r.Orig_rax, r.Rdx
		}, true},
		{"fixed map", func(r *syscall.PtraceRegs, i *nativeRSSSyscallInfoV10c,
			_ *uintptr, _ *bool) {
			r.R10, i.Data[4] = 0x32, 0x32
		}, false},
		{"discard", func(r *syscall.PtraceRegs, i *nativeRSSSyscallInfoV10c,
			_ *uintptr, _ *bool) {
			r.Orig_rax, i.Data[0] = syscall.SYS_MUNMAP, syscall.SYS_MUNMAP
		},
			false},
		{"short entry", func(_ *syscall.PtraceRegs, _ *nativeRSSSyscallInfoV10c,
			n *uintptr, _ *bool) {
			*n = 79
		}, false},
		{"exit", func(_ *syscall.PtraceRegs, i *nativeRSSSyscallInfoV10c,
			_ *uintptr, _ *bool) {
			i.Op = 2
		}, false},
		{"architecture", func(_ *syscall.PtraceRegs, i *nativeRSSSyscallInfoV10c,
			_ *uintptr, _ *bool) {
			i.Arch ^= 1
		}, false},
		{"unproven image", func(_ *syscall.PtraceRegs, _ *nativeRSSSyscallInfoV10c,
			_ *uintptr, simple *bool) {
			*simple = false
		}, false},
	} {
		t.Run(row.name, func(t *testing.T) {
			r, i, size, simple := regs, info, uintptr(80), true
			if row.mutate != nil {
				row.mutate(&r, &i, &size, &simple)
			}
			if got := nativeRSSProvenResidentNeutralEntryV10c(r, i, size, simple); got != row.elided {
				t.Fatalf("elided=%t, want %t", got, row.elided)
			}
		})
	}
	for at := 0; at < 7; at++ {
		t.Run(fmt.Sprintf("mutated_entry_field_%d", at), func(t *testing.T) {
			i := info
			i.Data[at] ^= 1
			if nativeRSSProvenResidentNeutralEntryV10c(regs, i, 80, true) {
				t.Fatal("unmatched kernel argument skipped its snapshot")
			}
		})
	}
}

func TestNativeExactRSSV10cCapturesTransientBeforeDiscard(t *testing.T) {
	for _, row := range []struct {
		name                  string
		threaded, protectNone bool
	}{
		{"leader", false, false}, {"worker", true, false},
		{"leader protected", false, true}, {"worker protected", true, true},
	} {
		t.Run(row.name, func(t *testing.T) {
			code := transientRSSCodeV10c(t, row.threaded, row.protectNone)
			path := writeNativeRSSFixtureV10c(t, code)
			peak := RequireNativeExactRSSV10c(t, path, 64*1024, 30*time.Second)
			if peak.RSS < 4096 || peak.PSS < 4096 || peak.AnonHuge != 0 {
				t.Fatalf("transient mapping was missed or became huge: %+v", peak)
			}
		})
	}
}

func TestNativeResidentReaderV10cMatchesFreshReadAtEachStop(t *testing.T) {
	path := writeNativeRSSFixtureV10c(t, transientRSSCodeV10c(t, false, true))
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	process, err := os.StartProcess(path, []string{path}, &os.ProcAttr{
		Sys: &syscall.SysProcAttr{Ptrace: true},
	})
	if err != nil {
		t.Fatal(err)
	}
	defer process.Release()
	finished := false
	defer func() {
		if finished {
			return
		}
		_ = process.Kill()
		for {
			var status syscall.WaitStatus
			_, err := syscall.Wait4(process.Pid, &status, 0, nil)
			if err == syscall.EINTR {
				continue
			}
			if err != nil || !status.Stopped() {
				break
			}
			_ = syscall.PtraceCont(process.Pid, int(syscall.SIGKILL))
		}
	}()
	var reader nativeResidentReaderV10c
	defer reader.close()
	var growing, discarded bool
	for {
		var status syscall.WaitStatus
		_, err := syscall.Wait4(process.Pid, &status, 0, nil)
		if err == syscall.EINTR {
			continue
		}
		if err != nil {
			t.Fatal(err)
		}
		if status.Exited() || status.Signaled() {
			finished = true
			if status.Exited() && status.ExitStatus() == 0 {
				break
			}
		}
		if !status.Stopped() || status.StopSignal() != syscall.SIGTRAP {
			t.Fatalf("unexpected tracee status %v", status)
		}
		got := reader.snapshot(t, process.Pid)
		if want := NativeResidentSnapshotV10c(t, process.Pid); got != want {
			t.Fatalf("reused and fresh reads disagree at the same stop: got %+v, want %+v", got, want)
		}
		if got.RSS >= 4096 && got.PSS >= 4096 {
			growing = true
		}
		if growing && got.RSS < 4096 && got.PSS < 4096 {
			discarded = true
		}
		if err := syscall.PtraceSyscall(process.Pid, 0); err != nil {
			t.Fatal(err)
		}
	}
	if !growing || !discarded {
		t.Fatal("the fixture did not expose both the resident interval and its discard")
	}
}

func TestNativeRSSFilteredAndDirectAgreeV10c(t *testing.T) {
	path := writeNativeRSSFixtureV10c(t, transientRSSCodeV10c(t, false, true))
	filtered, observed := requireNativeExactRSSV10c(t, path, 64*1024, 30*time.Second, true)
	if !observed {
		t.Skip("kernel cannot install the optional observation filter")
	}
	direct, observed := requireNativeExactRSSV10c(t, path, 64*1024, 30*time.Second, false)
	if !observed || filtered.RSS < 4096 || direct.RSS < 4096 ||
		filtered.RSS-direct.RSS > 512 || direct.RSS-filtered.RSS > 512 {
		t.Fatalf("filtered=%+v direct=%+v observed=%t", filtered, direct, observed)
	}
}

func TestNativeRSSForkedGroupExitKeepsParentMeasuredV10c(t *testing.T) {
	e := &x64.Emitter{}
	e.MovEaxImm32(syscall.SYS_FORK)
	e.Syscall()
	e.TestRaxRax()
	child := e.JzRel32()
	e.MovRdiRax()
	e.MovEsiImm32(0)
	e.MovEdxImm32(0)
	e.MovR10dImm32(0)
	e.MovEaxImm32(syscall.SYS_WAIT4)
	e.Syscall()
	e.Buf = append(e.Buf, transientRSSCodeV10c(t, false, true)...)
	if err := x64.PatchRel32(e.Buf, child, len(e.Buf)); err != nil {
		t.Fatal(err)
	}
	e.MovEdiImm32(0)
	e.MovEaxImm32(syscall.SYS_EXIT_GROUP)
	e.Syscall()
	peak := RequireNativeExactRSSV10c(t, writeNativeRSSFixtureV10c(t, e.Buf),
		64*1024, 30*time.Second)
	if peak.RSS < 4096 {
		t.Fatalf("parent growth after child exit_group was missed: %+v", peak)
	}
}

func TestNativeRSSFilterSubjectFailureV10c(t *testing.T) {
	const probe = "TETRA_RSS_SUBJECT_FAILURE_V10C"
	if mode := os.Getenv(probe); mode != "" {
		limit := 30 * time.Second
		if mode == "deadline" {
			limit = 50 * time.Millisecond
		}
		RequireNativeExactRSSV10c(t, os.Args[len(os.Args)-1], 64*1024, limit)
		t.Fatal("observer accepted a failed native subject")
	}
	e := &x64.Emitter{}
	e.MovEdiImm32(2)
	e.Emit(0x48, 0x8d, 0x35, 0, 0, 0, 0) // lea rsi,[rip+message]
	at := len(e.Buf) - 4
	e.MovEdxImm32(uint32(len(nativeRSSFilterUnavailableV10c)))
	e.MovEaxImm32(syscall.SYS_WRITE)
	e.Syscall()
	e.MovEdiImm32(125)
	e.MovEaxImm32(syscall.SYS_EXIT_GROUP)
	e.Syscall()
	if err := x64.PatchRel32(e.Buf, at, len(e.Buf)); err != nil {
		t.Fatal(err)
	}
	e.Buf = append(e.Buf, []byte(nativeRSSFilterUnavailableV10c)...)
	path := writeNativeRSSFixtureV10c(t, e.Buf)
	blocked := &x64.Emitter{}
	blocked.MovEaxImm32(syscall.SYS_FORK)
	blocked.Syscall()
	blocked.TestRaxRax()
	child := blocked.JzRel32()
	blocked.MovEdiImm32(0)
	blocked.MovEaxImm32(syscall.SYS_EXIT_GROUP)
	blocked.Syscall()
	if err := x64.PatchRel32(blocked.Buf, child, len(blocked.Buf)); err != nil {
		t.Fatal(err)
	}
	wait := len(blocked.Buf)
	blocked.MovEaxImm32(syscall.SYS_PAUSE)
	blocked.Syscall()
	if err := x64.PatchRel32(blocked.Buf, blocked.JmpRel32(), wait); err != nil {
		t.Fatal(err)
	}
	blockedPath := writeNativeRSSFixtureV10c(t, blocked.Buf)
	for _, row := range []struct{ name, path, message string }{
		{"subject", path, "isolated native run: exit=125"},
		{"deadline", blockedPath, "native RSS deadline expired"},
	} {
		t.Run(row.name, func(t *testing.T) {
			ctx := context.Background()
			args := []string{"-test.run=^TestNativeRSSFilterSubjectFailureV10c$", "-test.v"}
			if deadline, ok := t.Deadline(); ok {
				var cancel context.CancelFunc
				ctx, cancel = context.WithDeadline(ctx, deadline)
				t.Cleanup(cancel)
				args = append(args, "-test.timeout="+time.Until(deadline).String())
			}
			args = append(args, "--", row.path)
			command := exec.CommandContext(ctx, os.Args[0], args...)
			command.Env = append(os.Environ(), probe+"="+row.name)
			output, err := command.CombinedOutput()
			if err == nil || !strings.Contains(string(output), row.message) ||
				strings.Contains(string(output), "using the complete per-syscall observer") {
				t.Fatalf("failed subject was hidden by setup fallback: %v\n%s", err, output)
			}
		})
	}
}

func transientRSSCodeV10c(t *testing.T, threaded, protectNone bool) []byte {
	t.Helper()
	e := &x64.Emitter{}
	patch := func(at, target int) {
		if err := x64.PatchRel32(e.Buf, at, target); err != nil {
			t.Fatal(err)
		}
	}
	if threaded {
		e.MovEdiImm32(0)
		e.MovEsiImm32(4096)
		e.MovEdxImm32(3)
		e.MovR10dImm32(34)
		e.Emit(0x49, 0xc7, 0xc0, 0xff, 0xff, 0xff, 0xff)
		e.MovEaxImm32(9)
		e.Syscall()
		e.Emit(0x49, 0x89, 0xc4) // mov r12,rax: shared completion word
		e.MovEdiImm32(0x10900)   // CLONE_THREAD | CLONE_VM | CLONE_SIGHAND
		e.MovEsiImm32(0)
		e.MovEdxImm32(0)
		e.MovR10dImm32(0)
		e.MovEaxImm32(56)
		e.Syscall()
		e.TestRaxRax()
		child := e.JzRel32()
		wait := len(e.Buf)
		e.Emit(0x41, 0x83, 0x3c, 0x24, 1) // cmp dword [r12],1
		done := e.JzRel32()
		e.Emit(0x4c, 0x89, 0xe7) // mov rdi,r12
		e.MovEsiImm32(0)         // FUTEX_WAIT
		e.MovEdxImm32(0)
		e.MovR10dImm32(0)
		e.MovEaxImm32(202)
		e.Syscall()
		patch(e.JmpRel32(), wait)
		patch(done, len(e.Buf))
		e.MovEdiImm32(0)
		e.MovEaxImm32(231)
		e.Syscall()
		patch(child, len(e.Buf))
	}
	e.MovEdiImm32(0)
	e.MovEsiImm32(4 * 1024 * 1024)
	e.MovEdxImm32(3)
	e.MovR10dImm32(34)
	e.Emit(0x49, 0xc7, 0xc0, 0xff, 0xff, 0xff, 0xff) // mov r8,-1
	e.MovEaxImm32(9)
	e.Syscall()
	e.SparseMetadataNoHugePagesV10c()
	e.TestRaxRax()
	ok := e.JgeRel32()
	e.Emit(0x0f, 0x0b)
	if err := x64.PatchRel32(e.Buf, ok, len(e.Buf)); err != nil {
		t.Fatal(err)
	}
	e.MovRdiRax()
	e.MovRdxRax()
	e.Emit(0x48, 0x81, 0xc2, 0, 0, 0x40, 0) // add rdx,4 MiB
	loop := len(e.Buf)
	e.Emit(0xc6, 0x00, 1) // mov byte [rax],1
	e.AddRaxImm32(4096)
	e.Emit(0x48, 0x39, 0xd0) // cmp rax,rdx
	if err := x64.PatchRel32(e.Buf, e.JlRel32(), loop); err != nil {
		t.Fatal(err)
	}
	if protectNone {
		e.MovEdxImm32(syscall.PROT_NONE)
		e.MovEaxImm32(syscall.SYS_MPROTECT)
		e.Syscall()
	}
	e.MovEdxImm32(4) // MADV_DONTNEED: discard before any timer poll is needed
	e.MovEaxImm32(28)
	e.Syscall()
	e.MovEaxImm32(11)
	e.Syscall()
	if threaded {
		e.Emit(0x41, 0xc7, 0x04, 0x24, 1, 0, 0, 0) // mov dword [r12],1
		e.Emit(0x4c, 0x89, 0xe7)                   // mov rdi,r12
		e.MovEsiImm32(1)                           // FUTEX_WAKE
		e.MovEdxImm32(1)
		e.MovEaxImm32(202)
		e.Syscall()
	}
	e.MovEdiImm32(0)
	e.MovEaxImm32(231)
	if threaded {
		e.MovEaxImm32(60) // exit only the worker; the leader observes completion
	}
	e.Syscall()
	return e.Buf
}

func writeNativeRSSFixtureV10c(t *testing.T, code []byte) string {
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
	path := filepath.Join(t.TempDir(), "transient-rss")
	if err := os.WriteFile(path, data, 0o755); err != nil {
		t.Fatal(err)
	}
	return path
}
