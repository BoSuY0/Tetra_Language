package x86assembly

import (
	"os/exec"
	"strings"
	"testing"

	"tetra_language/compiler/internal/ir"
	"tetra_language/compiler/internal/scalar"
)

func TestAssemblyFixedRegisterLifetimes(t *testing.T) {
	ops := []ir.AssemblyOperand{
		{Mode: "in", Register: "rax", Kind: scalar.U64},
		{Mode: "out", Register: "eax", Kind: scalar.U32},
	}
	if _, err := allocate(ops, 64); err == nil {
		t.Fatal("an early output must overlap every input lifetime")
	}
	ops[1].Mode = "lateout"
	regs, err := allocate(ops, 64)
	if err != nil {
		t.Fatal(err)
	}
	if regs[0].reg != regs[1].reg {
		t.Fatal("a fixed late output must reuse the specified physical register")
	}
}

func TestAssemblyChecksOptionsAndControlFlow(t *testing.T) {
	if _, err := exec.LookPath("as"); err != nil {
		t.Skip("requires the GNU assembler")
	}
	operand := ir.AssemblyOperand{Mode: "out", Register: "rax", Kind: scalar.U64}
	for _, tc := range []struct{ code, want string }{
		{"mov rax, [rdi]", "nomem"},
		{"add rax, 1", "preserves_flags"},
		{"mov rdx, 1", "undeclared register"},
		{"ret", "changes control flow"},
		{"jmp rax", "cannot branch"},
		{"lea rax, [rsp]", "nostack"},
		{".byte 0xc3", "assembler directives"},
	} {
		t.Run(tc.want, func(t *testing.T) {
			asm := ir.InlineAssembly{
				Template: tc.code, Operands: []ir.AssemblyOperand{operand},
				NoMem: true, PreservesFlags: true, NoStack: true,
			}
			_, err := Inline(&asm, 64)
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("want %q, got %v", tc.want, err)
			}
		})
	}
}
