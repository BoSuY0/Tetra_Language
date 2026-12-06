package freestanding

import (
	"debug/elf"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"tetra_language/compiler"
)

func TestFreestandingKernelRejectsUserlandAndUnsafeInstructions(t *testing.T) {
	if _, err := exec.LookPath("as"); err != nil || runtime.GOOS != "linux" {
		t.Skip("requires the GNU assembler")
	}
	for _, tc := range []struct{ name, asm, operand, want string }{
		{"SIMD", "pxor xmm0, xmm0", "", "--no-sse"},
		{"stack alias", "mov rax, rsp", "", "cannot alias the stack"},
		{"userland syscall", "syscall", `, clobber_abi("C")`, "userland system calls"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			src := "module driver\n\n@export(\"entry\")\nfunc driver() -> void:\n" +
				"    unsafe:\n        asm(\"" + tc.asm + "\"" + tc.operand + ")\n"
			input := writeDriverFixture(t, src)
			output := filepath.Join(filepath.Dir(input), "driver.o")
			opt := compiler.BuildOptions{Emit: compiler.EmitNativeObject, CodeModel: "kernel"}
			_, err := compiler.BuildFileWithStatsOpt(input, output, "x86_64-freestanding", opt)
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("expected %q, got %v", tc.want, err)
			}
		})
	}
}

func TestFreestandingKernelReturnThunkRelocation(t *testing.T) {
	input := writeDriverFixture(t, `module driver

@export("entry")
func driver() -> i32:
    return 7
`)
	output := filepath.Join(filepath.Dir(input), "driver.o")
	opt := compiler.BuildOptions{
		Emit: compiler.EmitNativeObject, CodeModel: "kernel", KernelReturnThunk: true,
	}
	if _, err := compiler.BuildFileWithStatsOpt(
		input, output, "x86_64-freestanding", opt,
	); err != nil {
		t.Fatal(err)
	}
	obj, err := elf.Open(output)
	if err != nil {
		t.Fatal(err)
	}
	defer obj.Close()
	syms, err := obj.Symbols()
	if err != nil {
		t.Fatal(err)
	}
	var thunk uint32
	for i, sym := range syms {
		if sym.Name == "__x86_return_thunk" && sym.Section == elf.SHN_UNDEF {
			thunk = uint32(i + 1)
		}
	}
	if thunk == 0 {
		t.Fatal("expected Linux to supply the return thunk")
	}
	rela := obj.Section(".rela.text")
	if rela == nil {
		t.Fatal("missing kernel text relocations")
	}
	body, err := rela.Data()
	if err != nil {
		t.Fatal(err)
	}
	for at := 0; at < len(body); at += 24 {
		info := obj.ByteOrder.Uint64(body[at+8:])
		if uint32(info>>32) == thunk && elf.R_X86_64(uint32(info)) == elf.R_X86_64_PLT32 {
			return
		}
	}
	t.Fatal("missing direct jump relocation to the Linux return thunk")
}
