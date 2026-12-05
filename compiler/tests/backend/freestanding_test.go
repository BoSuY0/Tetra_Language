package compiler_test

import (
	"debug/elf"
	"os"
	"path/filepath"
	"testing"

	"tetra_language/compiler"
)

func TestFreestandingRelocatableEntry(t *testing.T) {
	src := `module kernel

var divisor: i32 = 5

@export("kernel_main")
func entry() -> i32:
    return 35 / divisor
`
	dir := t.TempDir()
	input, output := filepath.Join(dir, "kernel.t4"), filepath.Join(dir, "kernel.o")
	if err := os.WriteFile(input, []byte(src), 0o600); err != nil {
		t.Fatal(err)
	}
	for triple, class := range map[string]elf.Class{
		"x86_64-freestanding": elf.ELFCLASS64,
		"i386-freestanding":   elf.ELFCLASS32,
	} {
		t.Run(triple, func(t *testing.T) {
			opt := compiler.BuildOptions{Emit: compiler.EmitNativeObject, NoSSE: true, NoRedZone: true}
			if _, err := compiler.BuildFileWithStatsOpt(input, output, triple, opt); err != nil {
				t.Fatal(err)
			}
			obj, err := elf.Open(output)
			if err != nil {
				t.Fatal(err)
			}
			defer obj.Close()
			if obj.Type != elf.ET_REL || obj.Class != class || len(obj.Progs) != 0 {
				t.Fatalf("wrong relocatable format: %+v", obj.FileHeader)
			}
			symbols, err := obj.Symbols()
			if err != nil {
				t.Fatal(err)
			}
			found := false
			for _, s := range symbols {
				if s.Section == elf.SHN_UNDEF || s.Name == "_start" {
					t.Errorf("unexpected symbol %q (%s)", s.Name, s.Section)
				}
				if s.Name == "kernel_main" && elf.ST_BIND(s.Info) == elf.STB_GLOBAL {
					found = true
				}
			}
			if !found {
				t.Error("missing exported kernel_main")
			}
		})
	}
}
