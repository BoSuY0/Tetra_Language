package compiler_test

import (
	"bytes"
	"debug/elf"
	"encoding/binary"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"tetra_language/compiler"
	"tetra_language/compiler/internal/testkit"
)

func TestSystemCABIRecordRoundTrips(t *testing.T) {
	cc := cCompilerForABI(t)
	for _, target := range []string{"linux-x64", "windows-x64"} {
		t.Run(target, func(t *testing.T) {
			dir := t.TempDir()
			tetra, client := recordRoundTripSources()
			source := writeABIFixture(t, dir, "records.tetra", tetra)
			cFile := writeABIFixture(t, dir, "client.c", client)
			object := buildABIObject(t, dir, source, target)
			runCABIClient(t, cc, dir, object, cFile, target)
		})
	}
}

func recordRoundTripSources() (string, string) {
	var source, client strings.Builder
	client.WriteString(`
#include <stdint.h>
#if TETRA_TEST_WIN64
#define C_ABI __attribute__((ms_abi))
#else
#define C_ABI
#endif
`)
	for size := 1; size <= 64; size++ {
		fmt.Fprintf(&source, "repr(C) struct Bytes%d:\n", size)
		for field := 0; field < size; field++ {
			fmt.Fprintf(&source, "    byte_%d: u8\n", field)
		}
	}
	source.WriteString("\nextern \"C\":\n")
	for size := 1; size <= 64; size++ {
		fmt.Fprintf(&source, "    func c_bytes_%d(value: Bytes%d, marker: u8) -> Bytes%d\n",
			size, size, size)
	}
	for size := 1; size <= 64; size++ {
		fmt.Fprintf(&source, `
@export("tetra_bytes_%[1]d")
func round_trip_%[1]d(value: Bytes%[1]d, marker: u8) -> Bytes%[1]d uses link:
    unsafe:
        return c_bytes_%[1]d(value, marker)
`, size)
		fmt.Fprintf(&client, `
typedef struct { uint8_t bytes[%[1]d]; } Bytes%[1]d;
_Static_assert(sizeof(Bytes%[1]d) == %[1]d, "record layout");
extern Bytes%[1]d C_ABI tetra_bytes_%[1]d(Bytes%[1]d, uint8_t);
Bytes%[1]d C_ABI c_bytes_%[1]d(Bytes%[1]d x, uint8_t marker) {
    for (unsigned i = 0; i < %[1]d; i++) x.bytes[i] ^= (uint8_t)(marker + i);
    return x;
}
static int check_%[1]d(void) {
    Bytes%[1]d x;
    for (unsigned i = 0; i < %[1]d; i++) x.bytes[i] = (uint8_t)(17 + 3*i);
    Bytes%[1]d got = tetra_bytes_%[1]d(x, %[1]d + 40);
    for (unsigned i = 0; i < %[1]d; i++) {
        if (got.bytes[i] != (uint8_t)(x.bytes[i] ^ (%[1]d + 40 + i))) return %[1]d;
    }
    return 0;
}
`, size)
	}
	client.WriteString("\nint main(void) {\n    int failed;\n")
	for size := 1; size <= 64; size++ {
		fmt.Fprintf(&client, "    if ((failed = check_%d()) != 0) return failed;\n", size)
	}
	client.WriteString("    return 0;\n}\n")
	return source.String(), client.String()
}

func TestSystemCABIValuesAndVariadics(t *testing.T) {
	cc := cCompilerForABI(t)
	for _, target := range []string{"linux-x64", "windows-x64"} {
		t.Run(target, func(t *testing.T) {
			driver := cc
			if target == "windows-x64" {
				// Clang uses the same indirect aggregate varargs on Linux
				// as on Windows. GCC's Linux ms_abi va_arg reads them inline.
				var err error
				driver, err = exec.LookPath("clang")
				if err != nil {
					t.Skip("Clang is needed for the Win64 variadic probe on Linux")
				}
			}
			dir := t.TempDir()
			source := testkit.RepoPath(t, "compiler", "testdata", "ffi", "abi_values.tetra")
			client := testkit.RepoPath(t, "compiler", "testdata", "ffi", "abi_values.c")
			object := buildABIObject(t, dir, source, target)
			runCABIClient(t, driver, dir, object, client, target)
		})
	}
}

func cCompilerForABI(t *testing.T) string {
	t.Helper()
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("Linux AMD64 system compiler required")
	}
	cc, err := exec.LookPath("cc")
	if err != nil {
		t.Skip("system C compiler unavailable")
	}
	return cc
}

func writeABIFixture(t *testing.T, dir, name, content string) string {
	t.Helper()
	path := filepath.Join(dir, name)
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

func buildABIObject(t *testing.T, dir, source, target string) string {
	t.Helper()
	path := filepath.Join(dir, "tetra.o")
	var converter string
	if target == "windows-x64" {
		var err error
		converter, err = exec.LookPath("objcopy")
		if err != nil {
			t.Skip("GNU objcopy is needed for a Win64 ABI probe on Linux")
		}
		path += "bj"
	}
	if _, err := compiler.BuildFileWithStatsOpt(source, path, target, compiler.BuildOptions{
		Emit: compiler.EmitNativeObject, Jobs: 1,
	}); err != nil {
		t.Fatal(err)
	}
	if converter != "" {
		elfPath := filepath.Join(dir, "win64.o")
		run := exec.CommandContext(t.Context(), converter, "-I", "pe-x86-64",
			"-O", "elf64-x86-64", path, elfPath)
		if out, err := run.CombinedOutput(); err != nil {
			t.Fatalf("convert COFF for the Linux test runner: %v\n%s", err, out)
		}
		fixCOFFProbeAddends(t, elfPath)
		return elfPath
	}
	return path
}

// GNU objcopy changes the object container but preserves the Windows machine
// code. COFF REL32 is relative to the end of the field; ELF PC32 needs -4.
func fixCOFFProbeAddends(t *testing.T, path string) {
	t.Helper()
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	file, err := elf.NewFile(bytes.NewReader(raw))
	if err != nil {
		t.Fatal(err)
	}
	defer file.Close()
	for _, section := range file.Sections {
		if section.Type != elf.SHT_RELA {
			continue
		}
		data := raw[section.Offset : section.Offset+section.Size]
		for i := 0; i+24 <= len(data); i += 24 {
			op := elf.R_X86_64(uint32(binary.LittleEndian.Uint64(data[i+8:])))
			if op == elf.R_X86_64_PC32 || op == elf.R_X86_64_PLT32 {
				addend := binary.LittleEndian.Uint64(data[i+16:])
				if addend == 0 {
					binary.LittleEndian.PutUint64(data[i+16:], ^uint64(3))
				} else if addend != ^uint64(3) {
					t.Fatalf("unexpected converted relocation addend: %d", int64(addend))
				}
			}
		}
	}
	if err := os.WriteFile(path, raw, 0o600); err != nil {
		t.Fatal(err)
	}
}

func runCABIClient(t *testing.T, cc, dir, object, client, target string) {
	t.Helper()
	out := filepath.Join(dir, "client")
	args := []string{"-O2", "-Wl,-z,noexecstack", "-o", out, client, object}
	if target == "windows-x64" {
		args = append(args, "-DTETRA_TEST_WIN64=1")
	}
	cmd := exec.CommandContext(t.Context(), cc, args...)
	cmd.Env = append(cmd.Environ(), "TMPDIR="+dir)
	if output, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("build system C client: %v\n%s", err, output)
	}
	if output, err := exec.CommandContext(t.Context(), out).CombinedOutput(); err != nil {
		t.Fatalf("system C client returned %v\n%s", err, output)
	}
}
