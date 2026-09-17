package x64obj

import (
	"strings"
	"testing"

	"tetra_language/compiler/internal/backend/x64"
	"tetra_language/compiler/internal/ir"
)

func TestObjectCanonicalSRetSymbolCountsImplicitPointer(t *testing.T) {
	for _, canonical := range []bool{false, true} {
		fn := ir.IRFunc{Name: "module.replace", ExportName: "replace",
			ParamSlots: 28, LocalSlots: 28, ReturnSlots: 15, UsesCanonicalSRetV2: canonical}
		obj, err := BuildObject([]ir.IRFunc{fn}, emitReturnOnlyForTest,
			x64.CodegenOptions{}, Options{})
		if err != nil {
			t.Fatal(err)
		}
		want := 28
		if canonical {
			want++
		}
		if len(obj.Symbols) != 2 {
			t.Fatal("missing internal or exported symbol")
		}
		for _, sym := range obj.Symbols {
			if sym.ParamSlots != want || sym.ReturnSlots != 15 {
				t.Fatalf("canonical=%t symbol=%+v, want %d physical params", canonical, sym, want)
			}
		}
	}
}

func TestObjectCanonicalSRetRejectsMismatchedLocalCallTransport(t *testing.T) {
	for _, callee := range []bool{false, true} {
		fn := ir.IRFunc{Name: "replace", ReturnSlots: 15, UsesCanonicalSRetV2: callee}
		caller := ir.IRFunc{Name: "caller", Instrs: []ir.IRInstr{{
			Kind: ir.IRCall, Name: "replace", RetSlots: 15, UsesCanonicalSRetV2: !callee,
		}}}
		_, err := BuildObject([]ir.IRFunc{caller, fn}, emitReturnOnlyForTest,
			x64.CodegenOptions{}, Options{})
		if err == nil || !strings.Contains(err.Error(), "return transport") {
			t.Fatalf("local call transport mismatch accepted: %v", err)
		}
	}
}
