package linker

import (
	"errors"
	"os/exec"
	"strings"
	"testing"

	"tetra_language/compiler/internal/format/elf"
	"tetra_language/compiler/internal/format/tobj"
)

func TestLinuxX64DynamicImportExecutesThroughPinnedSONAME(t *testing.T) {
	// int main(void) { write(1, message, 25); return 42; }
	code := []byte{
		0x48, 0x83, 0xec, 0x08,
		0xbf, 1, 0, 0, 0,
		0x48, 0x8d, 0x35, 0, 0, 0, 0,
		0xba, 25, 0, 0, 0,
		0xe8, 0, 0, 0, 0,
		0x48, 0x83, 0xc4, 0x08,
		0xb8, 42, 0, 0, 0,
		0xc3,
	}
	obj := &tobj.Object{
		Target: "linux-x64",
		Module: "dynamic.import.probe",
		Code:   code,
		Data:   []byte("surface-dynamic-import-ok"),
		Symbols: []tobj.Symbol{{
			Name:         "dynamic.import.probe.main",
			Offset:       0,
			HasSignature: true,
			ParamSlots:   0,
			ReturnSlots:  1,
		}},
		Relocs: []tobj.Reloc{
			{Kind: tobj.RelocDataDisp32, At: 12, Addend: 0},
			{
				Kind: tobj.RelocImportCallRel32,
				At:   22,
				Name: "libc.so.6:write",
			},
		},
	}

	image, err := linkELFV8ForTest(
		t,
		LinkLinuxX64,
		[]*tobj.Object{obj},
		"dynamic.import.probe.main",
	)
	if err != nil {
		t.Fatalf("link dynamic import probe: %v", err)
	}
	if len(image.DynamicImports) != 1 || image.DynamicImports[0].Library != "libc.so.6" ||
		image.DynamicImports[0].Symbol != "write" {
		t.Fatalf("dynamic imports = %#v", image.DynamicImports)
	}

	path := t.TempDir() + "/dynamic-import-probe"
	if err := elf.WriteELF64LinuxX64(path, image); err != nil {
		t.Fatalf("write dynamic ELF: %v", err)
	}
	cmd := exec.Command(path)
	output, err := cmd.CombinedOutput()
	var exitErr *exec.ExitError
	if !errors.As(err, &exitErr) || exitErr.ExitCode() != 42 {
		t.Fatalf("run dynamic ELF: err=%v output=%q", err, output)
	}
	if strings.TrimSpace(string(output)) != "surface-dynamic-import-ok" {
		t.Fatalf("dynamic ELF output = %q", output)
	}
}

func TestLinuxX64DynamicImportKeepsDataFunctionRelocationsInDynamicCodeLayout(t *testing.T) {
	// Force a dynamic ELF through getpid, then resolve a caller-owned
	// data-to-function displacement and call the target. Trusted native jump
	// tables use this exact relocation shape.
	code := []byte{
		0x48, 0x83, 0xec, 0x08,
		0xe8, 0, 0, 0, 0,
		0x48, 0x8d, 0x05, 0, 0, 0, 0,
		0x48, 0x63, 0x08,
		0x48, 0x8d, 0x44, 0x08, 0x04,
		0xff, 0xd0,
		0x48, 0x83, 0xc4, 0x08,
		0xc3,
		0xb8, 42, 0, 0, 0,
		0xc3,
	}
	obj := &tobj.Object{
		Target: "linux-x64",
		Module: "dynamic.data.function.probe",
		Code:   code,
		Data:   make([]byte, 4),
		Symbols: []tobj.Symbol{
			{
				Name:         "dynamic.data.function.probe.main",
				Offset:       0,
				HasSignature: true,
				ReturnSlots:  1,
			},
			{
				Name:         "dynamic.data.function.probe.target",
				Offset:       31,
				HasSignature: true,
				ReturnSlots:  1,
			},
		},
		Relocs: []tobj.Reloc{
			{Kind: tobj.RelocImportCallRel32, At: 5, Name: "libc.so.6:getpid"},
			{Kind: tobj.RelocDataDisp32, At: 12, Addend: 0},
			{Kind: tobj.RelocDataFuncDisp32, At: 0, Addend: 31},
		},
	}
	image, err := linkELFV8ForTest(
		t,
		LinkLinuxX64,
		[]*tobj.Object{obj},
		"dynamic.data.function.probe.main",
	)
	if err != nil {
		t.Fatalf("link dynamic data-function probe: %v", err)
	}
	path := t.TempDir() + "/dynamic-data-function-probe"
	if err := elf.WriteELF64LinuxX64(path, image); err != nil {
		t.Fatalf("write dynamic data-function ELF: %v", err)
	}
	cmd := exec.Command(path)
	output, err := cmd.CombinedOutput()
	var exitErr *exec.ExitError
	if !errors.As(err, &exitErr) || exitErr.ExitCode() != 42 {
		t.Fatalf("run dynamic data-function ELF: %v output=%q", err, output)
	}
}

func TestLinuxX64DynamicImportRejectsUnversionedOrMalformedIdentity(t *testing.T) {
	for _, name := range []string{"puts", "libc.so:puts", "libc.so.6:", ":puts", "libc.so.6:put:s"} {
		t.Run(name, func(t *testing.T) {
			obj := &tobj.Object{
				Target:  "linux-x64",
				Module:  "bad.import." + strings.NewReplacer(".", "_", ":", "_").Replace(name),
				Code:    []byte{0xe8, 0, 0, 0, 0, 0x31, 0xc0, 0xc3},
				Symbols: []tobj.Symbol{{Name: "main", Offset: 0}},
				Relocs: []tobj.Reloc{{
					Kind: tobj.RelocImportCallRel32,
					At:   1,
					Name: name,
				}},
			}
			_, err := linkELFV8ForTest(t, LinkLinuxX64, []*tobj.Object{obj}, "main")
			if err == nil || !strings.Contains(err.Error(), "dynamic import") {
				t.Fatalf("error = %v, want dynamic import rejection", err)
			}
		})
	}
}
