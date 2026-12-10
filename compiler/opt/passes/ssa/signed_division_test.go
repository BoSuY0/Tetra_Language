package ssa

import (
	"math"
	"testing"

	"tetra_language/compiler/ir/model"
	"tetra_language/compiler/opt/optlevel"
)

func TestSignedPowerOfTwoDivisionRoundsTowardZero(t *testing.T) {
	for _, test := range []struct {
		name     string
		width    int
		division ir.IRInstrKind
		min, max int64
	}{
		{"32 bit", 32, ir.IRDivI32, math.MinInt32, math.MaxInt32},
		{"64 bit", 64, ir.IRDivI64, math.MinInt64, math.MaxInt64},
	} {
		t.Run(test.name, func(t *testing.T) {
			for _, divisor := range []int64{1, 2, 8, 1 << (test.width - 2)} {
				inputs := []int64{test.min, test.min + 1, -17, -8, -1, 0, 1, 17, test.max}
				checkSignedDivision(t, test.division, test.width, divisor, inputs)
			}
		})
	}
}

func checkSignedDivision(
	t *testing.T, division ir.IRInstrKind, width int, divisor int64, inputs []int64,
) {
	t.Helper()
	fn := ir.IRFunc{
		Name: "quotient", ParamSlots: 1, LocalSlots: 1, ReturnSlots: 1,
		Instrs: []ir.IRInstr{
			{Kind: ir.IRLoadLocal}, {Kind: ir.IRConstI64, Imm64: uint64(divisor)},
			{Kind: division}, {Kind: ir.IRReturn},
		},
	}
	program := optimizeForTest(t, fn, Options{Level: optlevel.O3})
	for _, input := range inputs {
		values := make([]uint64, len(program.Types))
		for _, op := range program.Blocks[0].Instructions {
			in := program.Encoding(&op)
			switch in.Kind {
			case ir.IRLoadLocal:
				values[op.Defs[0]] = truncate(uint64(input), width)
			case ir.IRReturn:
				if got := signed(values[op.Uses[0]], width); got != input/divisor {
					t.Fatalf("%d / %d: got %d, want %d", input, divisor, got, input/divisor)
				}
			case division:
				t.Fatal("kept a division by a positive power of two")
			default:
				var args [2]uint64
				for i, value := range op.Uses {
					args[i] = values[value]
				}
				result, ok := evaluateInteger(in, args[0], args[1])
				if !ok {
					t.Fatalf("cannot evaluate integer instruction %v", in.Kind)
				}
				values[op.Defs[0]] = result
			}
		}
	}
}
