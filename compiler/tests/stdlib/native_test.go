package stdlib_test

import (
	"bytes"
	"context"
	"debug/macho"
	"debug/pe"
	"errors"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"syscall"
	"testing"
	"time"

	"tetra_language/compiler"
	"tetra_language/compiler/tests/testkit"
)

func TestNativeCommandLineTools(t *testing.T) {
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("the examples use Linux x86-64 syscalls")
	}
	dir := t.TempDir()
	root := filepath.Join(dir, "tree with spaces")
	child := filepath.Join(root, "nested")
	if err := os.MkdirAll(child, 0o700); err != nil {
		t.Fatal(err)
	}
	keep := filepath.Join(child, "keep.txt")
	if err := os.WriteFile(keep, []byte("quiet\nsome ABABAC here\nlast ababac"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "keep.txt"), []byte("other\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(root, filepath.Join(child, "loop")); err != nil {
		t.Fatal(err)
	}
	find := build(t, "examples/cli/stdlib/tfind.tetra")
	grep := build(t, "examples/cli/stdlib/tgrep.tetra")

	stdout, stderr := run(t, find, 0, "", "--", root, "keep.txt")
	got := strings.Split(strings.TrimSuffix(stdout, "\n"), "\n")
	want := []string{filepath.Join(root, "keep.txt"), keep}
	slices.Sort(got)
	if stderr != "" || !slices.Equal(got, want) {
		t.Fatalf("recursive matches = %q, stderr = %q; want %q", got, stderr, want)
	}
	stdout, stderr = run(t, find, 2, "", filepath.Join(dir, "absent"))
	if stdout != "" || !strings.Contains(stderr, "cannot open root") {
		t.Fatalf("missing root: stdout = %q, stderr = %q", stdout, stderr)
	}

	stdout, stderr = run(t, grep, 0, "", "--ignore-case", "ababac", keep)
	if stdout != "some ABABAC here\nlast ababac" || stderr != "" {
		t.Fatalf("file matches: stdout = %q, stderr = %q", stdout, stderr)
	}
	stdout, stderr = run(t, grep, 0, "empty argument\n\n", "")
	if stdout != "empty argument\n\n" || stderr != "" {
		t.Fatalf("empty pattern: stdout = %q, stderr = %q", stdout, stderr)
	}
	stdout, stderr = run(t, grep, 0, "-flag\nother\n", "--", "-flag")
	if stdout != "-flag\n" || stderr != "" {
		t.Fatalf("literal dash: stdout = %q, stderr = %q", stdout, stderr)
	}
	stdout, stderr = run(t, grep, 1, "one\ntwo\n", "missing")
	if stdout != "" || stderr != "" {
		t.Fatalf("no match: stdout = %q, stderr = %q", stdout, stderr)
	}
	stdout, stderr = run(t, grep, 2, "", "--unknown")
	if stdout != "" || !strings.Contains(stderr, "unknown flag") {
		t.Fatalf("unknown option: stdout = %q, stderr = %q", stdout, stderr)
	}
}

func TestNativeStandardLibraryData(t *testing.T) {
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("native data fixtures require Linux x86-64")
	}
	for _, path := range []string{
		"examples/cli/stdlib/data.tetra",
		"examples/cli/stdlib/math_real.tetra",
		"examples/cli/stdlib/collections.tetra",
		"examples/cli/stdlib/json_wire.tetra",
		"examples/cli/stdlib/http_message.tetra",
		"examples/cli/stdlib/sha256.tetra",
	} {
		program := build(t, path)
		run(t, program, 0, "")
	}
}

func TestNativeTCPSockets(t *testing.T) {
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("socket fixture uses Linux x86-64 syscalls")
	}
	program := build(t, "examples/cli/stdlib/tcp.tetra")
	t.Run("IPv4", func(t *testing.T) { run(t, program, 0, "4") })
	t.Run("IPv6", func(t *testing.T) {
		probe, err := net.Listen("tcp6", "[::1]:0")
		if errors.Is(err, syscall.EAFNOSUPPORT) || errors.Is(err, syscall.EADDRNOTAVAIL) {
			t.Skip("IPv6 loopback is unavailable")
		}
		if err != nil {
			t.Fatal(err)
		}
		if err := probe.Close(); err != nil {
			t.Fatal(err)
		}
		run(t, program, 0, "6")
	})
}

func TestNativeDatagramAndUnixSockets(t *testing.T) {
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("socket fixture uses Linux x86-64 syscalls")
	}
	program := build(t, "examples/cli/stdlib/datagram_unix.tetra")
	t.Run("UDP4", func(t *testing.T) { run(t, program, 0, "4") })
	t.Run("UDP6", func(t *testing.T) {
		probe, err := net.ListenPacket("udp6", "[::1]:0")
		if errors.Is(err, syscall.EAFNOSUPPORT) || errors.Is(err, syscall.EADDRNOTAVAIL) {
			t.Skip("IPv6 loopback is unavailable")
		}
		if err != nil {
			t.Fatal(err)
		}
		if err := probe.Close(); err != nil {
			t.Fatal(err)
		}
		run(t, program, 0, "6")
	})
	t.Run("Unix", func(t *testing.T) {
		dir := t.TempDir()
		existing := filepath.Join(dir, "existing")
		if err := os.WriteFile(existing, []byte("keep"), 0o600); err != nil {
			t.Fatal(err)
		}
		runFrom(t, dir, program, 0, "u")
		content, err := os.ReadFile(existing)
		if err != nil || string(content) != "keep" {
			t.Fatalf("Unix bind changed an existing file: %q, %v", content, err)
		}
		info, err := os.Lstat(filepath.Join(dir, "local.sock"))
		if err != nil || info.Mode()&os.ModeSocket == 0 {
			t.Fatalf("closing the listener changed its pathname: %v", err)
		}
	})
}

func TestNativeFiles(t *testing.T) {
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("filesystem fixture uses Linux x86-64 syscalls")
	}
	program := build(t, "examples/cli/stdlib/files.tetra")
	runFrom(t, t.TempDir(), program, 0, "")
}

func TestNativeFormatting(t *testing.T) {
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("format fixture uses native owned-string collection storage")
	}
	entry := testkit.RepoPath(t, "examples", "cli", "stdlib", "format.tetra")
	output := filepath.Join(t.TempDir(), "format")
	options := compiler.BuildOptions{Jobs: 1, MemoryRuntimeV2: true}
	if _, err := compiler.BuildFileWithStatsOpt(entry, output, "linux-x64", options); err != nil {
		t.Fatal(err)
	}
	run(t, output, 0, "")
}

func TestCoreTimeCrossTargetObjects(t *testing.T) {
	fixture := testkit.RepoPath(t, "examples", "cli", "core", "platform", "core_time_smoke.tetra")
	for _, target := range []string{"macos-x64", "windows-x64"} {
		t.Run(target, func(t *testing.T) {
			output := filepath.Join(t.TempDir(), "time.o")
			options := compiler.BuildOptions{Jobs: 1, Emit: compiler.EmitNativeObject}
			if _, err := compiler.BuildFileWithStatsOpt(fixture, output, target, options); err != nil {
				t.Fatal(err)
			}
			requireX64Object(t, output, target)
		})
	}
}

func requireX64Object(t *testing.T, path string, target string) {
	t.Helper()
	if target == "macos-x64" {
		object, err := macho.Open(path)
		if err != nil {
			t.Fatal(err)
		}
		defer object.Close()
		if object.Cpu != macho.CpuAmd64 || object.Type != macho.TypeObj {
			t.Fatalf("Mac object: %+v", object.FileHeader)
		}
		return
	}
	object, err := pe.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer object.Close()
	if object.Machine != pe.IMAGE_FILE_MACHINE_AMD64 || object.OptionalHeader != nil {
		t.Fatalf("Windows object: %+v", object.FileHeader)
	}
}

func build(t *testing.T, path string) string {
	t.Helper()
	entry := filepath.Join(testkit.RepoRoot(t), filepath.FromSlash(path))
	output := filepath.Join(t.TempDir(), "program")
	options := compiler.BuildOptions{Jobs: 1}
	if _, err := compiler.BuildFileWithStatsOpt(entry, output, "linux-x64", options); err != nil {
		t.Fatal(err)
	}
	return output
}

func run(t *testing.T, path string, status int, input string, argv ...string) (string, string) {
	t.Helper()
	return runFrom(t, "", path, status, input, argv...)
}

func runFrom(
	t *testing.T, dir, path string, status int, input string, argv ...string,
) (string, string) {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), 15*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, path, argv...)
	cmd.Dir = dir
	cmd.Stdin = strings.NewReader(input)
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	stdout, err := cmd.Output()
	var failed *exec.ExitError
	if (status == 0 && err != nil) ||
		(status != 0 && (!errors.As(err, &failed) || failed.ExitCode() != status)) {
		t.Fatalf("%s %q: %v; want exit %d; stderr: %s", path, argv, err, status, &stderr)
	}
	return string(stdout), stderr.String()
}
