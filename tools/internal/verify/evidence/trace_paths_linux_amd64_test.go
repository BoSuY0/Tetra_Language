//go:build linux && amd64

package evidence

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
)

func TestTracePathOperations(t *testing.T) {
	binary, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	if os.Getenv("TETRA_TRACE_PATH_PARENT") == "" {
		cmd := exec.Command(binary, "-test.run=^TestTracePathOperations$")
		cmd.Env = append(os.Environ(), "TETRA_TRACE_PATH_PARENT=1")
		if output, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("dedicated tracer: %v: %s", err, output)
		}
		return
	}
	root := t.TempDir()
	for _, name := range []string{"file", "relative", "stat", "child", "gochild"} {
		if err := os.WriteFile(filepath.Join(root, name), []byte(name), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.Mkdir(filepath.Join(root, "listing"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(filepath.Join(root, ".tetra_cache"), 0o700); err != nil {
		t.Fatal(err)
	}
	object := filepath.Join(root, ".tetra_cache", "object")
	if err := os.WriteFile(object, []byte("object"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("file", filepath.Join(root, "link")); err != nil {
		t.Fatal(err)
	}
	t.Setenv("TETRA_TRACE_PATH_ROOT", root)
	var output bytes.Buffer
	report, err := Trace([]string{binary, "-test.run=^TestTracePathTarget$"}, &output, &output)
	if err != nil || !report.Complete || report.ExitCode != 0 {
		t.Fatalf("trace: %+v; %v; %s", report, err, output.String())
	}
	for _, tc := range []struct {
		operation string
		name      string
		errno     int
	}{
		{"open", "file", 0},
		{"open", "relative", 0},
		{"lookup", "link", 0},
		{"lookup", "stat", 0},
		{"lookup", "missing", int(syscall.ENOENT)},
		{"listing", "listing", 0},
		{"open", "child", 0},
		{"open", "gochild", 0},
	} {
		path := filepath.Join(root, tc.name)
		found := false
		for _, item := range report.Paths {
			if item.Operation == tc.operation && item.Path == path && item.Errno == tc.errno {
				if tc.name == "link" && item.Resolved != filepath.Join(root, "file") {
					t.Fatalf("link target = %q", item.Resolved)
				}
				found = true
				break
			}
		}
		if !found {
			t.Errorf("missing %s of %s (errno %d)", tc.operation, tc.name, tc.errno)
		}
	}
	if report.InputsComplete || len(report.InputReasons) == 0 {
		t.Fatal("a diagnostic path trace must not attest complete inputs")
	}
	for _, reason := range []string{"io_uring was used", "open_by_handle_at was used"} {
		if !strings.Contains(strings.Join(report.InputReasons, "\n"), reason) {
			t.Errorf("missing refusal %q: %v", reason, report.InputReasons)
		}
	}
}

func TestTracePathTarget(t *testing.T) {
	root := os.Getenv("TETRA_TRACE_PATH_ROOT")
	if root == "" {
		return
	}
	if os.Getenv("TETRA_TRACE_PATH_GO_CHILD") != "" {
		if _, err := os.ReadFile(filepath.Join(root, "gochild")); err != nil {
			t.Fatal(err)
		}
		return
	}
	_, _, _ = syscall.RawSyscall(syscall.SYS_CONNECT, ^uintptr(0), 0, 0)
	_, _, _ = syscall.RawSyscall(425, 0, 0, 0)
	_, _, _ = syscall.RawSyscall(304, ^uintptr(0), 0, 0)
	if err := os.WriteFile(filepath.Join(root, "written"), []byte("output"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := os.ReadFile(filepath.Join(root, "file")); err != nil {
		t.Fatal(err)
	}
	if _, err := os.ReadFile(filepath.Join(root, "link")); err != nil {
		t.Fatal(err)
	}
	if _, err := os.ReadFile(filepath.Join(root, ".tetra_cache", "object")); err != nil {
		t.Fatal(err)
	}
	dir, err := syscall.Open(root, syscall.O_RDONLY|syscall.O_DIRECTORY, 0)
	if err != nil {
		t.Fatal(err)
	}
	defer syscall.Close(dir)
	fd, err := syscall.Openat(dir, "relative", syscall.O_RDONLY, 0)
	if err != nil {
		t.Fatal(err)
	}
	data, err := syscall.Mmap(fd, 0, len("relative"), syscall.PROT_READ, syscall.MAP_PRIVATE)
	if err != nil {
		t.Fatal(err)
	}
	if string(data) != "relative" {
		t.Fatal("mapped data differs")
	}
	_ = syscall.Munmap(data)
	_ = syscall.Close(fd)
	if _, err := os.Stat(filepath.Join(root, "stat")); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(root, "missing")); !os.IsNotExist(err) {
		t.Fatalf("missing file: %v", err)
	}
	if _, err := os.ReadDir(filepath.Join(root, "listing")); err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command("/bin/sh", "-c", "cat \"$1\"", "sh", filepath.Join(root, "child"))
	if output, err := cmd.CombinedOutput(); err != nil || string(output) != "child" {
		t.Fatalf("shell child: %s, %v", output, err)
	}
	binary, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	goChild := exec.Command(binary, "-test.run=^TestTracePathTarget$")
	goChild.Env = append(os.Environ(), "TETRA_TRACE_PATH_GO_CHILD=1")
	if output, err := goChild.CombinedOutput(); err != nil {
		t.Fatalf("Go child: %s, %v", output, err)
	}
}
