package compiler_test

import (
	"bytes"
	"context"
	"debug/elf"
	"debug/macho"
	"debug/pe"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"testing"
	"time"

	"tetra_language/compiler"
	"tetra_language/compiler/internal/testkit"
)

func TestSharedCLIPlatformImages(t *testing.T) {
	src := testkit.RepoPath(t, "examples", "platforms", "shared_cli.t4")
	const success = "Tetra cross-platform CLI OK"
	for _, target := range []string{
		"linux-x64", "linux-arm64", "macos-arm64", "macos-x64", "windows-x64", "wasm32-wasi",
	} {
		t.Run(target, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "app")
			if target == "windows-x64" {
				path += ".exe"
			}
			if err := compiler.BuildFile(src, path, target); err != nil {
				t.Fatal(err)
			}
			switch target {
			case "linux-x64":
				assertELFMachine(t, path, elf.EM_X86_64)
				if runtime.GOOS == "linux" && runtime.GOARCH == "amd64" {
					assertOutput(t, success, path)
				}
			case "linux-arm64":
				assertELFMachine(t, path, elf.EM_AARCH64)
				if runtime.GOOS == "linux" && runtime.GOARCH == "arm64" {
					assertOutput(t, success, path)
				} else if emulator, err := exec.LookPath("qemu-aarch64"); err == nil {
					assertOutput(t, success, emulator, path)
				}
			case "macos-arm64", "macos-x64":
				checkPlatformMachO(t, target, path, success)
			case "windows-x64":
				f, err := pe.Open(path)
				if err != nil {
					t.Fatal(err)
				}
				defer f.Close()
				if f.Machine != pe.IMAGE_FILE_MACHINE_AMD64 || f.Section(".xdata") == nil ||
					f.Section(".pdata") == nil || f.Section(".reloc") == nil {
					t.Fatal("PE format, unwind or relocation data missing")
				}
				if runtime.GOOS == "windows" && runtime.GOARCH == "amd64" {
					assertOutput(t, success, path)
				}
			case "wasm32-wasi":
				raw, err := os.ReadFile(path)
				if err != nil || !bytes.HasPrefix(raw, []byte("\x00asm\x01\x00\x00\x00")) {
					t.Fatalf("missing core Wasm header: %v", err)
				}
				if node, err := exec.LookPath("node"); err == nil {
					helper := testkit.RepoPath(t, "scripts", "tools", "wasi_run_module.mjs")
					assertOutput(t, success, node, "--no-warnings", helper, path)
				}
			}
		})
	}
}

func checkPlatformMachO(t *testing.T, target, path, success string) {
	t.Helper()
	f, err := macho.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	cpu, arch := macho.CpuAmd64, "amd64"
	if target == "macos-arm64" {
		cpu, arch = macho.CpuArm64, "arm64"
	}
	libs, err := f.ImportedLibraries()
	if err != nil || f.Cpu != cpu || len(libs) != 1 || libs[0] != "/usr/lib/libSystem.B.dylib" ||
		f.Segment("__PAGEZERO") == nil || f.Symtab == nil || len(f.Symtab.Syms) == 0 {
		t.Fatalf("Mach-O ABI mismatch: CPU %v, imports %v, error %v", f.Cpu, libs, err)
	}
	if runtime.GOOS == "darwin" && runtime.GOARCH == arch {
		assertOutput(t, success, path)
	}
}

func TestFreestandingARM64PL011AndGIC(t *testing.T) {
	src := testkit.RepoPath(t, "examples", "drivers", "aarch64_uart_gic", "kernel.t4")
	path := filepath.Join(t.TempDir(), "kernel.elf")
	if err := compiler.BuildFile(src, path, "aarch64-freestanding"); err != nil {
		t.Fatal(err)
	}
	assertELFMachine(t, path, elf.EM_AARCH64)
	t.Run("QEMU", func(t *testing.T) {
		qemu, err := exec.LookPath("qemu-system-aarch64")
		if err != nil {
			t.Skip("qemu-system-aarch64 not installed; ELF image checked")
		}
		assertOutput(t, "Tetra ARM64 PL011 and GIC OK", qemu,
			"-M", "virt,gic-version=2", "-cpu", "cortex-a57", "-nographic",
			"-monitor", "none", "-serial", "stdio", "-kernel", path,
		)
	})
}

func TestWASIPreview1FilesProcessAndClock(t *testing.T) {
	src := testkit.RepoPath(t, "examples", "platforms", "wasi_commands.t4")
	work := t.TempDir()
	wasm := filepath.Join(work, "wasi-commands.wasm")
	if err := compiler.BuildFile(src, wasm, "wasm32-wasi"); err != nil {
		t.Fatal(err)
	}
	input := filepath.Join(work, "input.txt")
	if err := os.WriteFile(input, []byte("phase8-io\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	const success = "Tetra WASI files, args, env and clock OK"
	const env = "TETRA_WASI_SMOKE=known"
	if node, err := exec.LookPath("node"); err == nil {
		helper := testkit.RepoPath(t, "scripts", "tools", "wasi_run_module.mjs")
		assertOutput(t, success, node, "--no-warnings", helper,
			"--dir", work, "--env", env, wasm, "known-argument",
		)
		output, err := os.ReadFile(filepath.Join(work, "output.txt"))
		if err != nil || !bytes.Equal(output, []byte("phase8-ok\n")) {
			t.Fatalf("file written by WASI guest: %q, error %v", output, err)
		}
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		// Without a preopened directory the same binary must fail at open_read.
		cmd := exec.CommandContext(ctx, node, "--no-warnings", helper,
			"--env", env, wasm, "known-argument",
		)
		raw, err := cmd.CombinedOutput()
		if exit, ok := err.(*exec.ExitError); !ok || exit.ExitCode() != 5 {
			t.Fatalf("WASI open without a directory: %v, output %s", err, raw)
		}
	} else if wasmtime, err := exec.LookPath("wasmtime"); err == nil {
		assertOutput(t, success, wasmtime, "run", "--dir", work, "--env", env,
			wasm, "known-argument",
		)
	}
}

func TestWASIScalarTrapUsesTheStandardHost(t *testing.T) {
	work := t.TempDir()
	src := filepath.Join(work, "trap.t4")
	wasm := filepath.Join(work, "trap.wasm")
	program := "func divide(n: i32) -> i32:\n    return 6 / n\n\n" +
		"func main() -> i32:\n    return divide(0)\n"
	if err := os.WriteFile(src, []byte(program), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := compiler.BuildFile(src, wasm, "wasm32-wasi"); err != nil {
		t.Fatal(err)
	}
	if node, err := exec.LookPath("node"); err == nil {
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		helper := testkit.RepoPath(t, "scripts", "tools", "wasi_run_module.mjs")
		raw, err := exec.CommandContext(ctx, node, "--no-warnings", helper, wasm).CombinedOutput()
		if exit, ok := err.(*exec.ExitError); !ok || exit.ExitCode() != 70 ||
			!bytes.Contains(raw, []byte("tetra: fatal scalar INTEGER_DIVIDE_BY_ZERO\n")) {
			t.Fatalf("WASI scalar trap: %v, output %q", err, raw)
		}
	}
}

func assertELFMachine(t *testing.T, path string, machine elf.Machine) {
	t.Helper()
	f, err := elf.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	if f.Machine != machine || f.Class != elf.ELFCLASS64 || f.Entry == 0 {
		t.Fatalf("unexpected ELF header: %#v", f.FileHeader)
	}
}

func assertOutput(t *testing.T, want, command string, args ...string) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	out, err := exec.CommandContext(ctx, command, args...).CombinedOutput()
	if err != nil || !bytes.Contains(out, []byte(want)) {
		t.Fatalf("%s: %v, output %s", command, err, out)
	}
}
