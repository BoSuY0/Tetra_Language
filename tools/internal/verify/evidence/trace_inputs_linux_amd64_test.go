//go:build linux && amd64

package evidence

import (
	"bytes"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"unsafe"

	"tetra_language/tools/internal/verify/maps"
)

func TestTraceExcludedAndWrittenInputs(t *testing.T) {
	binary, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	if os.Getenv("TETRA_TRACE_INPUT_PARENT") == "" {
		cmd := exec.Command(binary, "-test.run=^TestTraceExcludedAndWrittenInputs$")
		cmd.Env = append(os.Environ(), "TETRA_TRACE_INPUT_PARENT=1")
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("dedicated tracer: %v: %s", err, out)
		}
		return
	}
	root := t.TempDir()
	workingDir, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	scratch, err := os.MkdirTemp(filepath.Join(workingDir, "../../../..", ".cache"), "t3s-")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(scratch) })
	if err := os.WriteFile(filepath.Join(root, "fixture"), []byte("input"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(filepath.Join(root, "nested"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("/fixture", filepath.Join(root, "absolute-link")); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{".cache", ".tetra_cache"} {
		if err := os.Mkdir(filepath.Join(root, name), 0o700); err != nil {
			t.Fatal(err)
		}
	}
	t.Setenv("TETRA_TRACE_INPUT_ROOT", root)
	for _, tc := range []struct {
		name, mode, reason string
	}{
		{"excluded", "excluded", ""},
		{"unreadable directory lookup", "unreadable-directory", ""},
		{"write and read", "write-read", "read back a file it wrote outside scratch"},
		{"xattr", "xattr", "extended attributes are not fingerprinted"},
	} {
		for _, mode := range []struct {
			name  string
			plain bool
		}{{"ptrace", true}, {"seccomp", false}} {
			t.Run(tc.name+"/"+mode.name, func(t *testing.T) {
				caseScratch, err := os.MkdirTemp(scratch, "m-")
				if err != nil {
					t.Fatal(err)
				}
				outside := t.TempDir()
				if err := os.WriteFile(filepath.Join(outside, "value"), []byte("before"), 0o600); err != nil {
					t.Fatal(err)
				}
				if tc.mode == "unreadable-directory" {
					if err := os.Chmod(outside, 0o100); err != nil {
						t.Fatal(err)
					}
					t.Cleanup(func() { _ = os.Chmod(outside, 0o700) })
					if _, err := os.ReadDir(outside); err == nil {
						t.Skip("directory permissions do not prevent listing")
					}
				}
				t.Setenv("TETRA_TRACE_INPUT_SCRATCH", caseScratch)
				t.Setenv("TETRA_TRACE_INPUT_OUTSIDE", outside)
				t.Setenv("TETRA_TRACE_INPUT_MODE", tc.mode)
				var output bytes.Buffer
				report, err := TraceWithOptions([]string{binary, "-test.run=^TestTraceInputTarget$"},
					&output, &output, TraceOptions{ImageRoot: root, Plain: mode.plain})
				if err != nil || !report.Complete || report.ExitCode != 0 {
					t.Fatalf("trace: %+v, %v, %s", report, err, output.String())
				}
				reasons := strings.Join(report.InputReasons, "\n")
				if tc.reason == "" && (!report.InputsComplete || reasons != "") {
					t.Fatalf("excluded paths caused a refusal: %s", reasons)
				}
				if tc.reason != "" && (report.InputsComplete || !strings.Contains(reasons, tc.reason)) {
					t.Fatalf("missing refusal %q: %s", tc.reason, reasons)
				}
				for _, item := range report.Paths {
					if strings.HasPrefix(item.Path, root+string(os.PathSeparator)) && item.Snapshot != "" {
						t.Fatalf("sealed image path was snapshotted: %+v", item)
					}
				}
				if tc.mode == "unreadable-directory" {
					found := false
					for _, item := range report.Paths {
						if item.Path == outside && item.Operation == "lookup" {
							found = true
							input := maps.ObservedInput{Path: item.Path, Operation: item.Operation,
								Errno: item.Errno, Snapshot: item.Snapshot}
							if err := maps.CheckMutableInputs(root, []maps.ObservedInput{input}); err != nil {
								t.Fatalf("unlisted directory could not be rechecked: %v", err)
							}
						}
					}
					if !found {
						t.Fatal("directory lookup was not observed")
					}
				}
				if tc.mode == "excluded" {
					found := false
					for _, item := range report.Paths {
						if item.Path == filepath.Join(caseScratch, "d") ||
							strings.HasPrefix(item.Path, filepath.Join(caseScratch, "d")+"/") ||
							item.Path == filepath.Join(caseScratch, "c") ||
							strings.HasPrefix(item.Path, filepath.Join(caseScratch, "c")+"/") ||
							item.Path == filepath.Join(caseScratch, "renamed") ||
							item.Path == filepath.Join(outside, "new") {
							t.Fatalf("created path remained in the input list: %+v", item)
						}
						if item.Path == filepath.Join(root, "absolute-link") {
							found = true
						}
					}
					if !found {
						t.Fatal("openat2 did not record the absolute symlink inside its root")
					}
				}
			})
		}
	}
}

func TestTraceInputTarget(t *testing.T) {
	root := os.Getenv("TETRA_TRACE_INPUT_ROOT")
	if root == "" {
		return
	}
	scratch, outside := os.Getenv("TETRA_TRACE_INPUT_SCRATCH"), os.Getenv("TETRA_TRACE_INPUT_OUTSIDE")
	switch os.Getenv("TETRA_TRACE_INPUT_MODE") {
	case "child":
		dir := filepath.Join(scratch, "c")
		if err := os.Mkdir(dir, 0o700); err != nil {
			t.Fatal(err)
		}
		path := filepath.Join(dir, "f")
		if err := os.WriteFile(path, []byte("value"), 0o600); err != nil {
			t.Fatal(err)
		}
		if data, err := os.ReadFile(path); err != nil || string(data) != "value" {
			t.Fatalf("child read back %q: %v", data, err)
		}
	case "excluded":
		createdDir := filepath.Join(scratch, "d")
		if _, err := os.Stat(createdDir); !os.IsNotExist(err) {
			t.Fatalf("created directory was not absent: %v", err)
		}
		if err := os.Mkdir(createdDir, 0o700); err != nil {
			t.Fatal(err)
		}
		for _, dir := range []string{createdDir, filepath.Join(root, ".cache"),
			filepath.Join(root, ".tetra_cache")} {
			path := filepath.Join(dir, "value")
			if err := os.WriteFile(path, []byte("created"), 0o600); err != nil {
				t.Fatal(err)
			}
			if _, err := os.ReadFile(path); err != nil {
				t.Fatal(err)
			}
		}
		if _, err := os.ReadDir(createdDir); err != nil {
			t.Fatal(err)
		}
		err := os.Rename(filepath.Join(createdDir, "value"), filepath.Join(scratch, "renamed"))
		if err != nil {
			t.Fatal(err)
		}
		if _, err := os.ReadFile(filepath.Join(scratch, "renamed")); err != nil {
			t.Fatal(err)
		}
		createdFile := filepath.Join(outside, "new")
		f, err := os.OpenFile(createdFile, os.O_CREATE|os.O_RDWR, 0o600)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := f.WriteString("new"); err != nil {
			t.Fatal(err)
		}
		_ = f.Close()
		if _, err := os.ReadFile(createdFile); err != nil {
			t.Fatal(err)
		}
		childDir := filepath.Join(scratch, "c")
		if _, err := os.Stat(childDir); !os.IsNotExist(err) {
			t.Fatal("child directory was not initially absent")
		}
		// Host mkdir can probe SELinux via statfs. Exercise only the child's
		// create/write/read operations; keep refusing untracked filesystem probes.
		child := exec.Command(os.Args[0], "-test.run=^TestTraceInputTarget$")
		child.Env = append(os.Environ(), "TETRA_TRACE_INPUT_MODE=child")
		if output, err := child.CombinedOutput(); err != nil || string(output) != "PASS\n" {
			t.Fatalf("child-created inputs: %s, %v", output, err)
		}
		// A worktree's absolute path can exceed sockaddr_un.sun_path.
		cwd, err := os.Getwd()
		if err != nil {
			t.Fatal(err)
		}
		socket, err := filepath.Rel(cwd, filepath.Join(createdDir, "s"))
		if err != nil {
			t.Fatal(err)
		}
		listener, err := net.Listen("unix", socket)
		if err != nil {
			t.Fatal(err)
		}
		_ = listener.Close()
		dir, err := os.Open(root)
		if err != nil {
			t.Fatal(err)
		}
		defer dir.Close()
		name, _ := syscall.BytePtrFromString("fixture")
		how := struct{ flags, mode, resolve uint64 }{resolve: 0x08}
		fd, _, errno := syscall.Syscall6(traceOpenat2, dir.Fd(), uintptr(unsafe.Pointer(name)),
			uintptr(unsafe.Pointer(&how)), unsafe.Sizeof(how), 0, 0)
		if errno != 0 {
			t.Fatalf("openat2 with RESOLVE_BENEATH: %v", errno)
		}
		_ = syscall.Close(int(fd))
		name, _ = syscall.BytePtrFromString("/nested/../../absolute-link")
		how.resolve = 0x10 // RESOLVE_IN_ROOT
		fd, _, errno = syscall.Syscall6(traceOpenat2, dir.Fd(), uintptr(unsafe.Pointer(name)),
			uintptr(unsafe.Pointer(&how)), unsafe.Sizeof(how), 0, 0)
		if errno != 0 {
			t.Fatalf("openat2 with RESOLVE_IN_ROOT: %v", errno)
		}
		_ = syscall.Close(int(fd))
	case "unreadable-directory":
		if _, err := os.Stat(outside); err != nil {
			t.Fatalf("directory lookup: %v", err)
		}
	case "write-read":
		path := filepath.Join(outside, "value")
		if err := os.WriteFile(path, []byte("created"), 0o600); err != nil {
			t.Fatal(err)
		}
		if _, err := os.ReadFile(path); err != nil {
			t.Fatal(err)
		}
	case "xattr":
		_, _ = syscall.Getxattr(filepath.Join(root, "fixture"), "user.test", nil)
	}
}
