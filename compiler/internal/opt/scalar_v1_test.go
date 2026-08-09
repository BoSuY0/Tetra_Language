package opt

import (
	"reflect"
	"testing"

	"tetra_language/compiler/internal/ir"
)

func TestScalarV1ConstantFoldingMatchesModularAndTrapSemantics(t *testing.T) {
	tests := []struct {
		name string
		in   []ir.IRInstr
		want []ir.IRInstr
	}{
		{
			name: "i32 wraps",
			in: []ir.IRInstr{
				{Kind: ir.IRConstI32, Imm: 1<<31 - 1},
				{Kind: ir.IRConstI32, Imm: 1},
				{Kind: ir.IRAddI32},
			},
			want: []ir.IRInstr{{Kind: ir.IRConstI32, Imm: -1 << 31}},
		},
		{
			name: "i32 minimum divide minus one",
			in: []ir.IRInstr{
				{Kind: ir.IRConstI32, Imm: -1 << 31},
				{Kind: ir.IRConstI32, Imm: -1},
				{Kind: ir.IRDivI32},
			},
			want: []ir.IRInstr{{Kind: ir.IRConstI32, Imm: -1 << 31}},
		},
		{
			name: "i32 minimum remainder minus one",
			in: []ir.IRInstr{
				{Kind: ir.IRConstI32, Imm: -1 << 31},
				{Kind: ir.IRConstI32, Imm: -1},
				{Kind: ir.IRModI32},
			},
			want: []ir.IRInstr{{Kind: ir.IRConstI32, Imm: 0}},
		},
		{
			name: "i64 wraps",
			in: []ir.IRInstr{
				{Kind: ir.IRConstI64, Imm64: 1<<63 - 1},
				{Kind: ir.IRConstI64, Imm64: 1},
				{Kind: ir.IRAddI64},
			},
			want: []ir.IRInstr{{Kind: ir.IRConstI64, Imm64: 1 << 63}},
		},
		{
			name: "i64 minimum divide minus one",
			in: []ir.IRInstr{
				{Kind: ir.IRConstI64, Imm64: 1 << 63},
				{Kind: ir.IRConstI64, Imm64: ^uint64(0)},
				{Kind: ir.IRDivI64},
			},
			want: []ir.IRInstr{{Kind: ir.IRConstI64, Imm64: 1 << 63}},
		},
		{
			name: "u32 wraps",
			in: []ir.IRInstr{
				{Kind: ir.IRConstU32, Imm64: uint64(^uint32(0))},
				{Kind: ir.IRConstU32, Imm64: 1},
				{Kind: ir.IRAddU32},
			},
			want: []ir.IRInstr{{Kind: ir.IRConstU32, Imm64: 0}},
		},
		{
			name: "u32 comparison is unsigned",
			in: []ir.IRInstr{
				{Kind: ir.IRConstU32, Imm64: uint64(^uint32(0))},
				{Kind: ir.IRConstU32, Imm64: 0},
				{Kind: ir.IRCmpGtU32},
			},
			want: []ir.IRInstr{{Kind: ir.IRConstI32, Imm: 1}},
		},
		{
			name: "fallible narrowing canonical none",
			in: []ir.IRInstr{
				{Kind: ir.IRConstI64, Imm64: 1 << 31},
				{Kind: ir.IRI32FromI64Optional},
			},
			want: []ir.IRInstr{
				{Kind: ir.IRConstI32, Imm: 0},
				{Kind: ir.IRConstI32, Imm: 0},
			},
		},
		{
			name: "infallible unsigned widening preserves value",
			in: []ir.IRInstr{
				{Kind: ir.IRConstU32, Imm64: uint64(^uint32(0))},
				{Kind: ir.IRI64FromU32},
			},
			want: []ir.IRInstr{{Kind: ir.IRConstI64, Imm64: uint64(^uint32(0))}},
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got, changed := foldConstantsAndAlgebra(tc.in)
			if !changed {
				t.Fatalf("scalar v1 expression was not folded: %#v", tc.in)
			}
			if !reflect.DeepEqual(got, tc.want) {
				t.Fatalf("folded instructions = %#v, want %#v", got, tc.want)
			}
		})
	}
}

func TestScalarV1ConstantFoldingPreservesDivideByZeroTrap(t *testing.T) {
	for _, kind := range []ir.IRInstrKind{
		ir.IRDivI32,
		ir.IRModI32,
		ir.IRDivI64,
		ir.IRModI64,
		ir.IRDivU32,
		ir.IRModU32,
	} {
		constKind := ir.IRConstI32
		left := ir.IRInstr{Kind: constKind, Imm: 7}
		right := ir.IRInstr{Kind: constKind, Imm: 0}
		if kind == ir.IRDivI64 || kind == ir.IRModI64 {
			left = ir.IRInstr{Kind: ir.IRConstI64, Imm64: 7}
			right = ir.IRInstr{Kind: ir.IRConstI64, Imm64: 0}
		} else if kind == ir.IRDivU32 || kind == ir.IRModU32 {
			left = ir.IRInstr{Kind: ir.IRConstU32, Imm64: 7}
			right = ir.IRInstr{Kind: ir.IRConstU32, Imm64: 0}
		}
		in := []ir.IRInstr{left, right, ir.IRInstr{Kind: kind}}
		got, changed := foldConstantsAndAlgebra(in)
		if changed || !reflect.DeepEqual(got, in) {
			t.Fatalf("kind %d erased divide-by-zero trap: %#v", kind, got)
		}
	}
}
