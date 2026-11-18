//go:build linux && amd64

package evidence

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"syscall"
	"testing"
	"time"
)

func TestTraceDetachedChildren(t *testing.T) {
	dir := t.TempDir()
	source := filepath.Join(dir, "helper.go")
	helper := filepath.Join(dir, "helper")
	helperSource := `package main
import ("os"; "syscall")
func main() {
    if len(os.Args) > 1 && os.Args[1] == "--pause" { _ = syscall.Pause(); return }
    if len(os.Args) > 1 {
        if err := os.WriteFile(os.Args[1], []byte("child file"), 0600); err != nil { panic(err) }
    }
    println("helper passed")
}`
	if err := os.WriteFile(source, []byte(helperSource), 0o600); err != nil {
		t.Fatal(err)
	}
	if out, err := exec.Command("go", "build", "-o", helper, source).CombinedOutput(); err != nil {
		t.Fatalf("build helper: %v: %s", err, out)
	}
	binary, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name, reason string
	}{
		{"created", ""},
		{"child-file", ""},
		{"child-file-tmpdir", ""},
		{"child-file-external", ""},
		{"child-file-excluded", "detached child may have written an input in excluded scratch"},
		{"child-file-excluded-created", ""},
		{"fork-during-free", ""},
		{"after-exit", ""},
		{"second-created", ""},
		{"second-external", "detached child ran a program the test did not build"},
		{"filtered", ""},
		{"test-binary", ""},
		{"external", "detached child ran a program the test did not build"},
		{"nonexclusive", ""},
		{"nonexclusive-external", "detached child ran a program the test did not build"},
		{"unknown", "detached child program is unknown"},
		{"outlived", "detached child outlived the traced tree"},
		{"root-traceme", "root or thread requested PTRACE_TRACEME"},
		{"attach", "PTRACE_ATTACH is not allowed"},
		{"seize", "PTRACE_SEIZE is not allowed"},
		{"unrecorded-request", "target is not a detached child"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			cmd := exec.Command(binary, "-test.run=^TestTraceDetachedCase$")
			cmd.Env = append(os.Environ(), "TETRA_DETACHED_CASE="+tc.name,
				"TETRA_DETACHED_HELPER="+helper, "TETRA_DETACHED_REASON="+tc.reason)
			if out, err := cmd.CombinedOutput(); err != nil {
				t.Fatalf("dedicated tracer: %v: %s", err, out)
			}
		})
	}
}

func TestTraceDetachedCase(t *testing.T) {
	mode := os.Getenv("TETRA_DETACHED_CASE")
	if mode == "" {
		return
	}
	binary, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	var output bytes.Buffer
	options := TraceOptions{Plain: true}
	if mode == "filtered" {
		options.Plain = false
	}
	if mode == "child-file-excluded" || mode == "child-file-excluded-created" {
		scratch := t.TempDir()
		t.Setenv("TETRA_DETACHED_SCRATCH", scratch)
		options.ExcludedRoots = []string{scratch}
	}
	if mode == "child-file-external" || mode == "nonexclusive-external" {
		t.Setenv("TETRA_DETACHED_EXTERNAL", t.TempDir())
	}
	if mode == "after-exit" {
		dir := t.TempDir()
		t.Setenv("TETRA_DETACHED_EXTERNAL", dir)
		if err := os.WriteFile(filepath.Join(dir, "after-exit"), []byte("input"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	report, err := TraceWithOptions([]string{binary, "-test.run=^TestTraceDetachedTarget$"},
		&output, &output, options)
	reason := strings.Join(report.InputReasons, "\n")
	if err != nil {
		reason += "\n" + err.Error()
	}
	if mode == "filtered" && report.Mode == "seccomp" {
		if !strings.Contains(reason, "detached child cannot inherit a seccomp trace filter") {
			t.Fatalf("filtered child was not refused: %+v, %v", report, err)
		}
		return
	}
	if want := os.Getenv("TETRA_DETACHED_REASON"); want != "" {
		if !strings.Contains(reason, want) || report.InputsComplete ||
			report.InputsCompleteExceptDetached {
			t.Fatalf("missing refusal %q: %+v, %v, %s", want, report, err, output.String())
		}
		if mode == "second-external" && len(report.DetachedChildren) != 2 {
			t.Fatalf("second child was not identified: %+v", report.DetachedChildren)
		}
		return
	}
	wantChildren := 1
	if mode == "second-created" {
		wantChildren = 2
	}
	if err != nil || report.ExitCode != 0 || report.Complete || !report.CompleteExceptDetached ||
		report.InputsComplete || !report.InputsCompleteExceptDetached ||
		len(report.DetachedChildren) != wantChildren {
		t.Fatalf("detached trace = %+v, %v, %s", report, err, output.String())
	}
	child := report.DetachedChildren[0]
	if child.Path == "" || len(child.Digest) != 64 || !strings.Contains(output.String(), "PASS") {
		t.Fatalf("missing helper identity or assertion: %+v, %s", child, output.String())
	}
	if mode == "created" && !strings.Contains(output.String(), "helper passed") {
		t.Fatalf("helper did not run: %s", output.String())
	}
	if mode == "created" || mode == "fork-during-free" || mode == "after-exit" ||
		mode == "second-created" {
		if report.FreeRunIntervals == 0 {
			t.Fatal("the tracer did not report a free-run interval")
		}
	}
	if mode == "fork-during-free" {
		found := false
		for _, execution := range report.Executions {
			found = found || filepath.Base(execution.Path) == "true"
		}
		if !found || report.FreeRunIntervals < 2 {
			t.Fatalf("fork was not observed or syscall stops did not resume: %+v", report)
		}
	}
	if mode == "after-exit" {
		found := false
		for _, item := range report.Paths {
			found = found || (filepath.Base(item.Path) == "after-exit" &&
				item.Operation == "open" && item.Snapshot != "")
		}
		if !found {
			t.Fatal("file opened after the detached child exited was not observed")
		}
	}
	if mode == "child-file" || mode == "child-file-tmpdir" || mode == "child-file-external" {
		found := false
		for _, item := range report.Paths {
			if filepath.Base(item.Path) == "child-output" && item.Operation == "open" &&
				item.Snapshot != "" {
				found = true
			}
		}
		if found != (mode == "child-file-external") {
			t.Fatalf("unexpected child output observation: found=%v, paths=%+v", found, report.Paths)
		}
	}
}

func TestTraceDetachedTarget(t *testing.T) {
	mode := os.Getenv("TETRA_DETACHED_CASE")
	if mode == "" {
		return
	}
	switch mode {
	case "root-traceme":
		_, _, _ = syscall.RawSyscall(syscall.SYS_PTRACE, syscall.PTRACE_TRACEME, 0, 0)
		t.Fatal("root traceme was allowed")
	case "attach", "seize", "unrecorded-request":
		request := uintptr(syscall.PTRACE_ATTACH)
		if mode == "seize" {
			request = ptraceSeize
		} else if mode == "unrecorded-request" {
			request = syscall.PTRACE_PEEKDATA
		}
		_, _, _ = syscall.RawSyscall(syscall.SYS_PTRACE, request, uintptr(os.Getpid()), 0)
		t.Fatal("attach or seize was allowed")
	}

	program := "/bin/true"
	var args []string
	var childOutput string
	if mode == "created" || mode == "filtered" || mode == "child-file" ||
		mode == "child-file-tmpdir" || mode == "child-file-external" ||
		mode == "child-file-excluded" || mode == "child-file-excluded-created" ||
		mode == "fork-during-free" || mode == "after-exit" ||
		mode == "second-created" || mode == "second-external" ||
		mode == "unknown" || mode == "outlived" ||
		mode == "nonexclusive" || mode == "nonexclusive-external" {
		data, err := os.ReadFile(os.Getenv("TETRA_DETACHED_HELPER"))
		if err != nil {
			t.Fatal(err)
		}
		dir := os.Getenv("TETRA_DETACHED_SCRATCH")
		if mode == "nonexclusive-external" {
			dir = os.Getenv("TETRA_DETACHED_EXTERNAL")
		}
		if mode == "child-file-excluded-created" {
			dir, err = os.MkdirTemp(dir, "trace-detached-")
			if err != nil {
				t.Fatal(err)
			}
		}
		if mode == "child-file-tmpdir" {
			dir, err = os.MkdirTemp(os.Getenv("TMPDIR"), "trace-detached-")
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() { _ = os.RemoveAll(dir) })
		}
		if dir == "" {
			dir = t.TempDir()
		}
		program = filepath.Join(dir, "built-helper")
		flags := os.O_WRONLY | os.O_CREATE
		if mode != "nonexclusive" && mode != "nonexclusive-external" {
			flags |= os.O_EXCL
		}
		file, err := os.OpenFile(program, flags, 0o700)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := file.Write(data); err != nil {
			t.Fatal(err)
		}
		if err := file.Close(); err != nil {
			t.Fatal(err)
		}
		if mode == "child-file" || mode == "child-file-tmpdir" || mode == "child-file-excluded" ||
			mode == "child-file-excluded-created" || mode == "child-file-external" {
			childOutput = filepath.Join(dir, "child-output")
			if mode == "child-file-external" {
				childOutput = filepath.Join(os.Getenv("TETRA_DETACHED_EXTERNAL"), "child-output")
			}
			args = []string{childOutput}
		} else if mode == "outlived" {
			args = []string{"--pause"}
		}
	} else if mode == "test-binary" {
		var err error
		program, err = os.Executable()
		if err != nil {
			t.Fatal(err)
		}
		args = []string{"-test.run=^TestTraceDetachedHelper$"}
	}
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	cmd := exec.Command(program, args...)
	cmd.Stdout, cmd.Stderr = os.Stdout, os.Stderr
	cmd.SysProcAttr = &syscall.SysProcAttr{Ptrace: true}
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	defer cmd.Process.Release()
	pid := cmd.Process.Pid
	var status syscall.WaitStatus
	if _, err := syscall.Wait4(pid, &status, 0, nil); err != nil ||
		!status.Stopped() || status.StopSignal() != syscall.SIGTRAP {
		t.Fatalf("initial helper stop: %#x, %v", status, err)
	}
	if mode == "outlived" {
		return
	}
	if mode == "unknown" {
		if err := syscall.Kill(pid, syscall.SIGKILL); err != nil {
			t.Fatal(err)
		}
	} else {
		if err := syscall.PtraceSetOptions(pid, syscall.PTRACE_O_TRACEEXIT); err != nil {
			t.Fatal(err)
		}
		if mode == "fork-during-free" {
			if err := exec.Command("/bin/true").Run(); err != nil {
				t.Fatalf("fork during free run: %v", err)
			}
		}
		if err := syscall.PtraceCont(pid, 0); err != nil {
			t.Fatal(err)
		}
	}
	for {
		if _, err := syscall.Wait4(pid, &status, 0, nil); err != nil {
			t.Fatal(err)
		}
		if status.Exited() || status.Signaled() {
			if mode != "unknown" && (!status.Exited() || status.ExitStatus() != 0) {
				t.Fatalf("helper failed: %#x", status)
			}
			break
		}
		if err := syscall.PtraceCont(pid, 0); err != nil {
			t.Fatal(err)
		}
	}
	if mode == "after-exit" {
		time.Sleep(100 * time.Millisecond)
		path := filepath.Join(os.Getenv("TETRA_DETACHED_EXTERNAL"), "after-exit")
		if data, err := os.ReadFile(path); err != nil || string(data) != "input" {
			t.Fatalf("read after child exit: %q, %v", data, err)
		}
	}
	if mode == "second-created" || mode == "second-external" {
		secondProgram := program
		if mode == "second-external" {
			secondProgram = "/bin/true"
		}
		second := exec.Command(secondProgram)
		second.SysProcAttr = &syscall.SysProcAttr{Ptrace: true}
		if err := second.Start(); err != nil {
			t.Fatal(err)
		}
		defer second.Process.Release()
		secondPID := second.Process.Pid
		if _, err := syscall.Wait4(secondPID, &status, 0, nil); err != nil || !status.Stopped() {
			t.Fatalf("second helper stop: %#x, %v", status, err)
		}
		if err := syscall.PtraceCont(secondPID, 0); err != nil {
			t.Fatal(err)
		}
		for {
			if _, err := syscall.Wait4(secondPID, &status, 0, nil); err != nil {
				t.Fatal(err)
			}
			if status.Exited() || status.Signaled() {
				if !status.Exited() || status.ExitStatus() != 0 {
					t.Fatalf("second helper exit: %#x", status)
				}
				break
			}
			if err := syscall.PtraceCont(secondPID, 0); err != nil {
				t.Fatal(err)
			}
		}
	}
	if childOutput != "" {
		if mode == "child-file-external" || mode == "child-file-excluded" {
			// The child can exit just before the pidfd wakes the tracer.
			time.Sleep(100 * time.Millisecond)
		}
		if data, err := os.ReadFile(childOutput); err != nil || string(data) != "child file" {
			t.Fatalf("child output: %q, %v", data, err)
		}
	}
}

func TestTraceDetachedHelper(t *testing.T) {}

func TestDetachedIdentityPins(t *testing.T) {
	t.Run("process exit", func(t *testing.T) {
		read, write, err := os.Pipe()
		if err != nil {
			t.Fatal(err)
		}
		defer read.Close()
		defer write.Close()
		cmd := exec.Command("/bin/cat")
		cmd.Stdin = read
		if err := cmd.Start(); err != nil {
			t.Fatal(err)
		}
		_ = read.Close()
		child, err := newDetachedChild(cmd.Process.Pid)
		if err != nil {
			t.Fatal(err)
		}
		defer child.pidfd.Close()
		if !detachedAlive(child) {
			t.Fatal("running process was marked expired")
		}
		_ = write.Close()
		if err := cmd.Wait(); err != nil {
			t.Fatal(err)
		}
		if detachedAlive(child) {
			t.Fatal("exited process was marked alive")
		}
	})
	t.Run("created inode", func(t *testing.T) {
		path := filepath.Join(t.TempDir(), "created")
		file, err := os.Create(path)
		if err != nil {
			t.Fatal(err)
		}
		defer file.Close()
		info, pin := pinCreatedFile(os.Getpid(), int64(file.Fd()), path)
		if pin == nil || info == nil {
			t.Fatal("could not pin the created file")
		}
		defer pin.Close()
		if err := os.Remove(path); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte("replacement"), 0o600); err != nil {
			t.Fatal(err)
		}
		replacement, err := os.Stat(path)
		if err != nil || os.SameFile(info, replacement) {
			t.Fatalf("replacement reused the pinned inode: %v", err)
		}
	})
}
