package linker

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"testing"

	"tetra_language/compiler/internal/backend/x64"
	"tetra_language/compiler/internal/format/elf"
	"tetra_language/compiler/internal/format/nativeobj"
	"tetra_language/compiler/internal/format/tobj"
	"tetra_language/compiler/internal/runtimeabi"
)

func TestLinuxProcessEntryPreservesArguments(t *testing.T) {
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("Linux x64 required")
	}
	for _, mode := range []string{"pie", "fixed", "crt", "no-crt"} {
		t.Run(mode, func(t *testing.T) {
			obj := processArgumentsProbe(t)
			dir := t.TempDir()
			program := filepath.Join(dir, "entry")
			switch mode {
			case "pie", "fixed":
				image, err := LinkLinuxX64Userland([]*tobj.Object{obj}, "probe", mode == "pie")
				if err != nil {
					t.Fatal(err)
				}
				if err := elf.WriteELF64LinuxX64(program, image); err != nil {
					t.Fatal(err)
				}
			case "crt", "no-crt":
				linkProcessArgumentsProbe(t, dir, program, obj, mode == "crt")
			}
			run := exec.CommandContext(t.Context(), program, "alpha", "beta")
			run.Env = []string{"ENTRY_CHECK=yes"}
			if out, err := run.CombinedOutput(); err != nil {
				t.Fatalf("entry argument probe: %v\n%s", err, out)
			}
		})
	}
}

func linkProcessArgumentsProbe(t *testing.T, dir, program string, obj *tobj.Object, crt bool) {
	t.Helper()
	cc, err := exec.LookPath("cc")
	if err != nil {
		t.Skip("system C compiler not available")
	}
	var entry *tobj.Object
	if crt {
		entry, err = LinuxCRTEntryObject("probe")
	} else {
		entry, err = LinuxRawEntryObject("linux-x64", "probe")
	}
	if err != nil {
		t.Fatal(err)
	}
	raw, err := nativeobj.MarshalUnits("linux-x64", []*tobj.Object{obj, entry})
	if err != nil {
		t.Fatal(err)
	}
	unit := filepath.Join(dir, "entry.o")
	if err := os.WriteFile(unit, raw, 0o600); err != nil {
		t.Fatal(err)
	}
	args := []string{"-pie", "-o", program, unit}
	if !crt {
		args = append(args, "-nostdlib")
	}
	link := exec.CommandContext(t.Context(), cc, args...)
	link.Env = append(link.Environ(), "TMPDIR="+dir)
	if out, err := link.CombinedOutput(); err != nil {
		t.Fatalf("link C startup probe: %v\n%s", err, out)
	}
}

func processArgumentsProbe(t *testing.T) *tobj.Object {
	t.Helper()
	e := &x64.Emitter{}
	address := e.LeaRaxRipDisp()
	var failed []int
	check := func(code ...byte) {
		e.Emit(code...)
		failed = append(failed, e.JnzRel32())
	}
	check(0x48, 0x83, 0x38, 3) // cmp qword [rax], argc=3
	e.Emit(0x48, 0x8b, 0x48, runtimeabi.LinuxProcessArgvOffset)
	e.Emit(0x48, 0x8b, 0x51, 8)    // mov rdx, [argv+8]
	check(0x80, 0x3a, 'a')         // argv[1][0]
	e.Emit(0x48, 0x8b, 0x51, 16)   // mov rdx, [argv+16]
	check(0x80, 0x3a, 'b')         // argv[2][0]
	check(0x48, 0x83, 0x79, 24, 0) // argv[3] == NULL
	e.Emit(0x48, 0x8b, 0x48, runtimeabi.LinuxProcessEnvpOffset)
	e.Emit(0x48, 0x8b, 0x11) // mov rdx, [envp]
	check(0x81, 0x3a, 'E', 'N', 'T', 'R')
	check(0x48, 0x83, 0x79, 8, 0) // envp[1] == NULL
	e.XorEaxEax()
	e.Ret()
	fail := len(e.Buf)
	e.MovEaxImm32(1)
	e.Ret()
	for _, at := range failed {
		if err := x64.PatchRel32(e.Buf, at, fail); err != nil {
			t.Fatal(err)
		}
	}
	obj := &tobj.Object{
		Target: "linux-x64", Module: "entry_probe", Code: e.Buf,
		Symbols: []tobj.Symbol{{
			Name: "probe", Section: tobj.SymbolSectionCodeV1,
			HasSignature: true, ReturnSlots: 1,
		}},
		Relocs: []tobj.Reloc{{
			Name: runtimeabi.LinuxProcessArgumentsSymbol,
			Kind: tobj.RelocDataDisp32,
			At:   uint32(address),
		}},
	}
	prepareLinkerObjectsV8ForTest(t, []*tobj.Object{obj})
	return obj
}
