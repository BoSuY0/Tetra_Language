package compiler_test

import (
	"bytes"
	"debug/elf"
	"debug/macho"
	"debug/pe"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"testing"

	"tetra_language/compiler"
	"tetra_language/compiler/tests/testkit"
)

func TestNativeObjectFormats(t *testing.T) {
	for _, target := range []string{"linux-x64", "windows-x64", "macos-x64"} {
		t.Run(target, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "module.o")
			buildNativeFixture(t, path, target, compiler.EmitNativeObject)
			switch target {
			case "linux-x64":
				checkELFRelocatable(t, path)
			case "windows-x64":
				file, err := pe.Open(path)
				if err != nil {
					t.Fatal(err)
				}
				defer file.Close()
				if file.Machine != pe.IMAGE_FILE_MACHINE_AMD64 || file.OptionalHeader != nil ||
					file.Section(".text") == nil || file.Section(".text").NumberOfRelocations == 0 ||
					!slices.ContainsFunc(file.Symbols, func(s *pe.Symbol) bool {
						return s.Name == "tetra_rotate_pair" && s.SectionNumber > 0
					}) {
					t.Fatal("not an AMD64 COFF object with a C export and text relocations")
				}
			case "macos-x64":
				file, err := macho.Open(path)
				if err != nil {
					t.Fatal(err)
				}
				defer file.Close()
				if file.Type != macho.TypeObj || file.Cpu != macho.CpuAmd64 ||
					file.Section("__text") == nil || len(file.Section("__text").Relocs) == 0 ||
					file.Symtab == nil || !slices.ContainsFunc(file.Symtab.Syms, func(s macho.Symbol) bool {
					return s.Name == "_tetra_rotate_pair" && s.Sect != 0
				}) {
					t.Fatal("not an AMD64 Mach-O object with a C export and text relocations")
				}
			}
		})
	}
}

func checkELFRelocatable(t *testing.T, path string) {
	t.Helper()
	file, err := elf.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer file.Close()
	if file.Type != elf.ET_REL || file.Machine != elf.EM_X86_64 || len(file.Progs) != 0 {
		t.Fatalf("expected an AMD64 ELF relocatable object, got %+v", file.FileHeader)
	}
	for _, section := range []string{
		".text", ".rodata", ".data", ".bss", ".rela.text", ".symtab", ".strtab", ".shstrtab",
	} {
		if file.Section(section) == nil {
			t.Fatalf("missing ELF section %s", section)
		}
	}
	symbols, err := file.Symbols()
	if err != nil || !slices.ContainsFunc(symbols, func(s elf.Symbol) bool {
		return s.Name == "tetra_rotate_pair" && elf.ST_BIND(s.Info) == elf.STB_GLOBAL &&
			elf.ST_VISIBILITY(s.Other) == elf.STV_DEFAULT && s.Section != elf.SHN_UNDEF
	}) {
		t.Fatalf("missing exported C symbol: %v", err)
	}
}

func TestNativeLibrariesLinkWithCC(t *testing.T) {
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("Linux AMD64 system compiler required")
	}
	cc, err := exec.LookPath("cc")
	if err != nil {
		t.Skip("system C compiler unavailable")
	}
	work := t.TempDir()
	program := testkit.RepoPath(t, "compiler", "testdata", "ffi", "library_client.c")
	for _, item := range []struct {
		emit  compiler.EmitMode
		name  string
		magic []byte
	}{
		{compiler.EmitStaticLib, "libcheck.a", []byte("!<arch>\n")},
		{compiler.EmitSharedLib, "libcheck.so", []byte("\x7fELF")},
	} {
		t.Run(item.name, func(t *testing.T) {
			library := filepath.Join(work, item.name)
			buildNativeFixture(t, library, "linux-x64", item.emit)
			raw, err := os.ReadFile(library)
			if err != nil || !bytes.HasPrefix(raw, item.magic) {
				t.Fatalf("invalid library %s: %v", item.name, err)
			}
			probe := filepath.Join(work, item.name+".client")
			cmd := exec.CommandContext(t.Context(), cc, "-o", probe, program, library)
			cmd.Env = append(cmd.Environ(), "TMPDIR="+work)
			if out, err := cmd.CombinedOutput(); err != nil {
				t.Fatalf("C link failed: %v\n%s", err, out)
			}
			run := exec.CommandContext(t.Context(), probe)
			if out, err := run.CombinedOutput(); err != nil {
				t.Fatalf("C client failed: %v\n%s", err, out)
			}
		})
	}
}

func TestLinuxExecutableDefaultsToPIE(t *testing.T) {
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("Linux AMD64 execution required")
	}
	input := testkit.RepoPath(t, "examples", "cli", "ffi", "c_boundary.tetra")
	for _, c := range []struct {
		noPIE bool
		want  elf.Type
	}{{false, elf.ET_DYN}, {true, elf.ET_EXEC}} {
		t.Run(c.want.String(), func(t *testing.T) {
			output := filepath.Join(t.TempDir(), "program")
			opt := compiler.BuildOptions{Jobs: 1, NoPIE: c.noPIE}
			if _, err := compiler.BuildFileWithStatsOpt(input, output, "linux-x64", opt); err != nil {
				t.Fatal(err)
			}
			file, err := elf.Open(output)
			if err != nil {
				t.Fatal(err)
			}
			file.Close()
			if file.Type != c.want {
				t.Fatalf("ELF type = %s, want %s", file.Type, c.want)
			}
			if result, err := exec.CommandContext(t.Context(), output).CombinedOutput(); err != nil {
				t.Fatalf("ELF entry failed: %v\n%s", err, result)
			}
		})
	}
}

func buildNativeFixture(t *testing.T, out, target string, mode compiler.EmitMode) {
	t.Helper()
	input := testkit.RepoPath(t, "examples", "cli", "ffi", "c_boundary.tetra")
	if _, err := compiler.BuildFileWithStatsOpt(input, out, target, compiler.BuildOptions{
		Jobs: 1, Emit: mode,
	}); err != nil {
		t.Fatal(err)
	}
}
