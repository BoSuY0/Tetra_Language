package opt

import (
	"reflect"
	"testing"

	"tetra_language/compiler/internal/ir"
)

func TestBasicScalarPassConvergesForWideStackCopies(t *testing.T) {
	const slots = 66
	fn := ir.IRFunc{Name: "main", ParamSlots: slots, LocalSlots: 2 * slots, ReturnSlots: 1}
	for i := 0; i < slots; i++ {
		fn.Instrs = append(fn.Instrs, ir.IRInstr{Kind: ir.IRLoadLocal, Local: i})
	}
	for i := slots - 1; i >= 0; i-- {
		fn.Instrs = append(fn.Instrs, ir.IRInstr{Kind: ir.IRStoreLocal, Local: slots + i})
	}
	fn.Instrs = append(fn.Instrs, ir.IRInstr{Kind: ir.IRLoadLocal, Local: slots},
		ir.IRInstr{Kind: ir.IRReturn})
	program := &ir.IRProgram{MainName: "main", Funcs: []ir.IRFunc{fn}}
	if _, err := NewManager().Run(program, BasicScalarPass()); err != nil {
		t.Fatal(err)
	}
	want := []ir.IRInstr{{Kind: ir.IRLoadLocal, Local: 0}, {Kind: ir.IRReturn}}
	if !reflect.DeepEqual(program.Funcs[0].Instrs, want) {
		t.Fatalf("wide copy did not reach the fixed point: %+v", program.Funcs[0].Instrs)
	}
}
