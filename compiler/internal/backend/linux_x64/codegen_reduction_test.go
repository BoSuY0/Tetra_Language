package linux_x64

import (
	"bytes"
	"runtime"
	"testing"

	"tetra_language/compiler/internal/backend/x64"
	"tetra_language/compiler/internal/ir"
	"tetra_language/compiler/internal/optlevel"
)

func TestNativeReductionKeepsScalarTailAndBoundsTrap(t *testing.T) {
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("linux/amd64 only")
	}
	dot := ir.IRFunc{
		Name: "reduce", ParamSlots: 5, LocalSlots: 7, ReturnSlots: 1,
		Instrs: []ir.IRInstr{
			{Kind: ir.IRLabel, Label: 1},
			{Kind: ir.IRLoadLocal, Local: 5}, {Kind: ir.IRLoadLocal, Local: 4},
			{Kind: ir.IRCmpLtI32}, {Kind: ir.IRJmpIfZero, Label: 2},
			{Kind: ir.IRLoadLocal, Local: 6},
			{Kind: ir.IRLoadLocal, Local: 0}, {Kind: ir.IRLoadLocal, Local: 1},
			{Kind: ir.IRLoadLocal, Local: 5}, {Kind: ir.IRConstI32, Imm: 1},
			{Kind: ir.IRAddI32}, {Kind: ir.IRIndexLoadI32},
			{Kind: ir.IRLoadLocal, Local: 2}, {Kind: ir.IRLoadLocal, Local: 3},
			{Kind: ir.IRLoadLocal, Local: 5}, {Kind: ir.IRIndexLoadI32},
			{Kind: ir.IRMulI32}, {Kind: ir.IRAddI32}, {Kind: ir.IRStoreLocal, Local: 6},
			{Kind: ir.IRLoadLocal, Local: 5}, {Kind: ir.IRConstI32, Imm: 1},
			{Kind: ir.IRAddI32}, {Kind: ir.IRStoreLocal, Local: 5}, {Kind: ir.IRJmp, Label: 1},
			{Kind: ir.IRLabel, Label: 2}, {Kind: ir.IRLoadLocal, Local: 6}, {Kind: ir.IRReturn},
		},
	}
	opt := x64.CodegenOptions{Optimization: optlevel.O2}
	obj, err := CodegenObjectLinuxX64WithOptions([]ir.IRFunc{dot}, opt)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Contains(obj.Code, []byte{0x66, 0x0f, 0xf4, 0xc1}) {
		t.Fatal("expected an SSE2 vector loop before the scalar reduction")
	}
	for _, tc := range []struct {
		name  string
		count int32
		want  int
	}{{"tail", 7, 42}, {"short_view", 8, 1}} {
		t.Run(tc.name, func(t *testing.T) {
			main := ir.IRFunc{Name: "main", LocalSlots: 12, ReturnSlots: 1}
			for stream := range 2 {
				main.Instrs = append(main.Instrs,
					ir.IRInstr{Kind: ir.IRConstI32, Imm: 8},
					ir.IRInstr{Kind: ir.IRStackSliceI32, ArgSlots: 4, Local: 4 + 4*stream},
					ir.IRInstr{Kind: ir.IRStoreLocal, Local: 2*stream + 1},
					ir.IRInstr{Kind: ir.IRStoreLocal, Local: 2 * stream},
				)
				for i := range 8 {
					main.Instrs = append(main.Instrs,
						ir.IRInstr{Kind: ir.IRLoadLocal, Local: 2 * stream},
						ir.IRInstr{Kind: ir.IRLoadLocal, Local: 2*stream + 1},
						ir.IRInstr{Kind: ir.IRConstI32, Imm: int32(i)},
						ir.IRInstr{Kind: ir.IRConstI32, Imm: -2 - int32(stream)},
						ir.IRInstr{Kind: ir.IRIndexStoreI32},
					)
				}
			}
			for i := range 4 {
				main.Instrs = append(main.Instrs, ir.IRInstr{Kind: ir.IRLoadLocal, Local: i})
			}
			main.Instrs = append(main.Instrs, ir.IRInstr{Kind: ir.IRConstI32, Imm: tc.count},
				ir.IRInstr{Kind: ir.IRCall, Name: "reduce", ArgSlots: 5, RetSlots: 1},
				ir.IRInstr{Kind: ir.IRReturn})
			got := buildLinkRunLinuxX64(t, []ir.IRFunc{dot, main}, opt, tc.name)
			if got != tc.want {
				t.Fatalf("exit = %d, want %d", got, tc.want)
			}
		})
	}
}
