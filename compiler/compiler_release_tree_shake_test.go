package compiler

import (
	"reflect"
	"testing"

	"tetra_language/compiler/internal/ir"
)

func TestPruneReleaseExecutableFunctionsKeepsOnlyDirectAndRuntimeReachability(t *testing.T) {
	t.Parallel()
	program := &ir.IRProgram{
		MainIndex: 2,
		MainName:  "app.main",
		Funcs: []ir.IRFunc{
			{Name: "dead.inspector"},
			{Name: "app.helper", Instrs: []ir.IRInstr{{Kind: ir.IRSymAddr, Name: "app.symbol_target"}}},
			{Name: "app.main", Instrs: []ir.IRInstr{{Kind: ir.IRCall, Name: "app.helper"}, {Kind: ir.IRStrLit, Str: []byte("app.runtime_target")}}},
			{Name: "app.symbol_target"},
			{Name: "app.runtime_target"},
			{Name: "app.exported", ExportName: "tetra_export"},
			{Name: "dead.other"},
		},
	}

	pruneReleaseExecutableFunctions(program)
	got := make([]string, 0, len(program.Funcs))
	for _, fn := range program.Funcs {
		got = append(got, fn.Name)
	}
	want := []string{"app.helper", "app.main", "app.symbol_target", "app.runtime_target", "app.exported"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("kept functions = %v, want %v", got, want)
	}
	if program.MainIndex != 1 {
		t.Fatalf("main index = %d, want 1", program.MainIndex)
	}
}
