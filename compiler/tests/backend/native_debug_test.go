package compiler_test

import (
	"debug/dwarf"
	"debug/elf"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"testing"

	"tetra_language/compiler"
)

func TestNativeDebugSourceAndFrame(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "reading.t4")
	err := os.WriteFile(path, []byte(`module reading

struct Reading:
    low: Int
    high: i64

func measure(sample: Reading, adjustment: Int) -> Int:
    let measured: Int = sample.low + adjustment
    return measured + 1

func main() -> Int:
    let sample: Reading = Reading{low: 37, high: 120i64}
    let answer: Int = measure(sample, 4)
    return answer
`), 0o600)
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name  string
		debug bool
		fixed bool
		level compiler.OptimizationLevel
	}{
		{"pie", true, false, compiler.OptimizeNone},
		{"optimized_fixed", true, true, compiler.OptimizeRelease},
		{"stripped", false, false, compiler.OptimizeNone},
	} {
		t.Run(tc.name, func(t *testing.T) {
			output := filepath.Join(dir, tc.name)
			_, err := compiler.BuildFileWithStatsOpt(path, output, "linux-x64", compiler.BuildOptions{
				Emit: compiler.EmitExe, DebugInfo: tc.debug, NoPIE: tc.fixed, Optimization: tc.level,
			})
			if err != nil {
				t.Fatal(err)
			}
			binary, err := elf.Open(output)
			if err != nil {
				t.Fatal(err)
			}
			defer binary.Close()
			if tc.debug {
				checkNativeDebugImage(t, binary)
			} else if binary.Section(".debug_info") != nil || binary.Section(".symtab") != nil {
				t.Fatal("a build without debug info carries optional debug sections")
			}
			if runtime.GOOS == "linux" && runtime.GOARCH == "amd64" {
				out, err := exec.CommandContext(t.Context(), output).CombinedOutput()
				if exit, ok := err.(*exec.ExitError); !ok || exit.ExitCode() != 42 {
					t.Fatalf("debug executable result: %v, %s", err, out)
				}
			}
		})
	}
}

func checkNativeDebugImage(t *testing.T, file *elf.File) {
	t.Helper()
	for _, name := range []string{
		".symtab", ".strtab", ".eh_frame", ".debug_info", ".debug_abbrev", ".debug_line",
	} {
		if section := file.Section(name); section == nil || section.Size == 0 {
			t.Fatalf("missing populated %s", name)
		}
	}
	frame := file.Section(".eh_frame")
	var mapped bool
	for _, p := range file.Progs {
		if p.Type == elf.PT_LOAD && p.Flags == elf.PF_R && frame.Addr >= p.Vaddr &&
			frame.Addr+frame.Size <= p.Vaddr+p.Filesz {
			mapped = true
		}
	}
	if !mapped {
		t.Fatal("CFI is outside the read-only load segment")
	}
	syms, err := file.Symbols()
	if err != nil {
		t.Fatal(err)
	}
	found := map[string]bool{}
	for _, sym := range syms {
		if elf.ST_TYPE(sym.Info) == elf.STT_FUNC && sym.Value > 0 && sym.Size > 0 {
			found[sym.Name] = true
		}
	}
	if !found["main"] || !found["_start"] {
		t.Fatalf("missing entry symbols: %v", found)
	}
	data, err := file.DWARF()
	if err != nil {
		t.Fatal(err)
	}
	r := data.Reader()
	cu, err := r.Next()
	if err != nil || cu == nil || cu.Tag != dwarf.TagCompileUnit {
		t.Fatalf("missing debug compile unit: %v", err)
	}
	lines, err := data.LineReader(cu)
	if err != nil || lines == nil {
		t.Fatalf("missing debug line table: %v", err)
	}
	var row dwarf.LineEntry
	var lineFound bool
	for err := lines.Next(&row); err != io.EOF; err = lines.Next(&row) {
		if err != nil {
			t.Fatal(err)
		}
		if row.File != nil && filepath.Base(row.File.Name) == "reading.t4" && row.Line == 9 {
			lineFound = true
		}
	}
	if !lineFound {
		t.Fatal("no executable address for reading.t4:9")
	}
	names := map[string]dwarf.Tag{
		"measure": dwarf.TagSubprogram, "adjustment": dwarf.TagFormalParameter,
		"measured": dwarf.TagVariable, "reading.Reading": dwarf.TagStructType, "i32": dwarf.TagBaseType,
	}
	for entry, err := r.Next(); entry != nil || err != nil; entry, err = r.Next() {
		if err != nil {
			t.Fatal(err)
		}
		name, _ := entry.Val(dwarf.AttrName).(string)
		if names[name] == entry.Tag {
			delete(names, name)
		}
	}
	if len(names) != 0 {
		t.Fatalf("missing source debug entries: %v", names)
	}
}
