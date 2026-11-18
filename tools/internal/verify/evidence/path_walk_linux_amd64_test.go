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
	"unsafe"
)

func TestTraceWalkPathParentAfterSymlink(t *testing.T) {
	root := t.TempDir()
	base := filepath.Join(root, "base")
	target := filepath.Join(root, "target")
	for _, dir := range []string{base, filepath.Join(target, "deep")} {
		if err := os.MkdirAll(dir, 0o700); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.Symlink("../target/deep", filepath.Join(base, "link")); err != nil {
		t.Fatal(err)
	}
	want := filepath.Join(target, "file")
	if err := os.WriteFile(want, []byte("input"), 0o600); err != nil {
		t.Fatal(err)
	}
	path, links, err := traceWalkPath(base, "link/../file")
	if err != nil || path != want || len(links) != 1 || links[0] != filepath.Join(base, "link") {
		t.Fatalf("path %q, links %v, error %v", path, links, err)
	}
}

func TestTraceDescriptorPathsAndSockets(t *testing.T) {
	binary, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	if os.Getenv("TETRA_ADVANCED_TRACE_PARENT") == "" {
		cmd := exec.Command(binary, "-test.run=^TestTraceDescriptorPathsAndSockets$")
		cmd.Env = append(os.Environ(), "TETRA_ADVANCED_TRACE_PARENT=1")
		if output, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("dedicated tracer: %v: %s", err, output)
		}
		return
	}
	root := t.TempDir()
	socketRoot, err := os.MkdirTemp("/tmp", "tetra-trace-")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(socketRoot) })
	socketPath := filepath.Join(socketRoot, "socket")
	if err := os.Mkdir(filepath.Join(root, "child"), 0o700); err != nil {
		t.Fatal(err)
	}
	input := filepath.Join(root, "file")
	if err := os.WriteFile(input, []byte("content"), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("TETRA_ADVANCED_TRACE_ROOT", root)
	t.Setenv("TETRA_ADVANCED_TRACE_SOCKET", socketPath)
	var output bytes.Buffer
	report, err := Trace([]string{binary, "-test.run=^TestAdvancedPathTarget$"}, &output, &output)
	if err != nil || !report.Complete || report.ExitCode != 0 {
		t.Fatalf("trace: %+v, %v, %s", report, err, output.String())
	}
	found := false
	for _, item := range report.Paths {
		found = found || (item.Path == input && item.Operation == "open" && item.Errno == 0)
	}
	if !found {
		t.Error("descriptor-relative path with a parent component was not observed")
	}
	reasons := strings.Join(report.InputReasons, "\n")
	if !strings.Contains(reasons, "named Unix socket path was used: "+socketPath) {
		t.Errorf("missing named Unix socket refusal: %s", reasons)
	}
	for _, invalid := range []string{"empty syscall path", "socket connection was attempted"} {
		if strings.Contains(reasons, invalid) {
			t.Errorf("unexpected refusal %q: %s", invalid, reasons)
		}
	}
}

func TestAdvancedPathTarget(t *testing.T) {
	root := os.Getenv("TETRA_ADVANCED_TRACE_ROOT")
	if root == "" {
		return
	}
	dir, err := syscall.Open(filepath.Join(root, "child"), syscall.O_RDONLY|syscall.O_DIRECTORY, 0)
	if err != nil {
		t.Fatal(err)
	}
	defer syscall.Close(dir)
	fd, err := syscall.Openat(dir, "../file", syscall.O_RDONLY, 0)
	if err != nil {
		t.Fatal(err)
	}
	defer syscall.Close(fd)
	var stat syscall.Stat_t
	empty, _ := syscall.BytePtrFromString("")
	_, _, errno := syscall.Syscall6(syscall.SYS_NEWFSTATAT, uintptr(fd),
		uintptr(unsafe.Pointer(empty)), uintptr(unsafe.Pointer(&stat)), 0x1000, 0, 0)
	if errno != 0 {
		t.Fatal(errno)
	}
	pair, err := syscall.Socketpair(syscall.AF_UNIX, syscall.SOCK_STREAM, 0)
	if err != nil {
		t.Fatal(err)
	}
	_ = syscall.Close(pair[0])
	_ = syscall.Close(pair[1])
	socket, err := syscall.Socket(syscall.AF_UNIX, syscall.SOCK_STREAM, 0)
	if err != nil {
		t.Fatal(err)
	}
	defer syscall.Close(socket)
	if err := syscall.Bind(socket, &syscall.SockaddrUnix{
		Name: os.Getenv("TETRA_ADVANCED_TRACE_SOCKET")}); err != nil {
		t.Fatal(err)
	}
}
