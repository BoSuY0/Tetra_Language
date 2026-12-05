package linker

import (
	debugelf "debug/elf"
	"os/exec"
	"path/filepath"
	"runtime"
	"testing"

	"tetra_language/compiler/internal/debuginfo"
	"tetra_language/compiler/internal/format/elf"
	"tetra_language/compiler/internal/format/tobj"
)

func TestLinuxPIERebasesPointersInWritableData(t *testing.T) {
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("needs Linux x64")
	}
	for _, name := range []string{"static", "dynamic", "dynamic_debug"} {
		t.Run(name, func(t *testing.T) {
			obj := &tobj.Object{
				Target: "linux-x64", Module: "pointer_rebase",
				Code: []byte{
					0x48, 0x8b, 0x15, 0, 0, 0, 0, // mov rdx, [rip + saved_pointer]
					0x8b, 0x02, // mov eax, [rdx]
					0xc3, // ret
				},
				Data: []byte{0, 0, 0, 0, 0, 0, 0, 0, 23, 0, 0, 0},
				Symbols: []tobj.Symbol{{
					Name: "entry", Section: tobj.SymbolSectionCodeV1,
					HasSignature: true, ReturnSlots: 1,
				}},
				Relocs: []tobj.Reloc{
					{Kind: tobj.RelocDataDisp32, At: 3},
					{Kind: tobj.RelocDataDataAbs64, At: 0, Addend: 8},
				},
			}
			if name != "static" {
				// Call getpid before reading the pointer. This exercises
				// the system loader as well as the executable's rebase code.
				obj.Code = append([]byte{
					0x48, 0x83, 0xec, 8, // sub rsp, 8
					0xe8, 0, 0, 0, 0, // call getpid
					0x48, 0x83, 0xc4, 8, // add rsp, 8
				}, obj.Code...)
				obj.Relocs[0].At += 13
				obj.Relocs = append(obj.Relocs, tobj.Reloc{
					Kind: tobj.RelocImportCallRel32, At: 5, Name: "libc.so.6:getpid",
				})
			}
			if name == "dynamic_debug" {
				obj.DebugFunctions = []debuginfo.Function{{Name: "entry", Size: len(obj.Code)}}
			}
			inputs := []*tobj.Object{obj}
			prepareLinkerObjectsV8ForTest(t, inputs)
			image, err := LinkLinuxX64Userland(inputs, "entry", true)
			if err != nil {
				t.Fatal(err)
			}
			program := filepath.Join(t.TempDir(), "pie")
			if err := elf.WriteELF64LinuxX64(program, image); err != nil {
				t.Fatal(err)
			}
			file, err := debugelf.Open(program)
			if err != nil {
				t.Fatal(err)
			}
			defer file.Close()
			if file.Type != debugelf.ET_DYN {
				t.Fatalf("ELF type = %s, want ET_DYN", file.Type)
			}
			if name == "dynamic_debug" {
				imports, err := file.DynamicSymbols()
				if err != nil || len(imports) != 1 || imports[0].Name != "getpid" {
					t.Fatalf("debug ELF lost dynamic imports: %v, %v", imports, err)
				}
				if syms, err := file.Symbols(); err != nil || len(syms) < 2 {
					t.Fatalf("debug ELF lost text symbols: %v, %v", syms, err)
				}
			}
			out, err := exec.CommandContext(t.Context(), program).CombinedOutput()
			exit, ok := err.(*exec.ExitError)
			if !ok || exit.ExitCode() != 23 {
				t.Fatalf("PIE pointer read: err=%v output=%q", err, out)
			}
		})
	}
}
