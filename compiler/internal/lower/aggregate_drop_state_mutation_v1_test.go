package lower

import (
	"fmt"
	"runtime"
	"testing"

	"tetra_language/compiler/internal/frontend"
	"tetra_language/compiler/internal/ir"
)

func TestAggregateCleanupRetiresSharedGuardOnlyAfterSiblings(t *testing.T) {
	leaves := []canonicalReleaseLeaf{
		{guards: []canonicalReleaseLeafGuard{{stateLocal: 3, bitIndex: 63}}},
		{guards: []canonicalReleaseLeafGuard{{stateLocal: 3, bitIndex: 63}}},
	}
	l := &lowerer{localSlots: 4}
	for index := range leaves {
		if err := l.emitCanonicalLeafStateConsumedV1(leaves, index, frontend.Position{}); err != nil {
			t.Fatal(err)
		}
	}
	if len(l.instrs) != 0 {
		t.Fatal("shared initialized bit was cleared before sibling cleanup")
	}
	l.emitCanonicalCleanupStateConsumedV1(leaves, frontend.Position{})
	if len(l.instrs) != 3 || l.instrs[1].Kind != ir.IRClearBitI64 || l.instrs[1].Imm != 63 {
		t.Fatal("shared guard was not retired exactly once at group end")
	}
}

func TestAggregateClearBitVerifierRejectsInvalidImmediate(t *testing.T) {
	for _, bit := range []int32{-1, 64} {
		fn := ir.IRFunc{Name: "test", ParamSlots: 1, LocalSlots: 1, ReturnSlots: 1,
			Instrs: []ir.IRInstr{{Kind: ir.IRLoadLocal},
				{Kind: ir.IRClearBitI64, Imm: bit}, {Kind: ir.IRReturn}}}
		if err := VerifyFunc(fn); err == nil {
			t.Fatalf("invalid bit %d accepted", bit)
		}
	}
}

func TestAggregateClearBitNativePreservesEveryOtherBit(t *testing.T) {
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("native state mutation requires linux/amd64")
	}
	for _, value := range []uint64{0, ^uint64(0), 0x8123456789abcdef} {
		for _, cleared := range []int{0, 31, 32, 63} {
			t.Run(fmt.Sprintf("%016x/%d", value, cleared), func(t *testing.T) {
				instrs := []ir.IRInstr{
					{Kind: ir.IRConstU64, ImmU64: value},
					{Kind: ir.IRClearBitI64, Imm: int32(cleared)},
					{Kind: ir.IRStoreLocal}, {Kind: ir.IRConstI32, Imm: 1},
				}
				// Independent per-bit i32 expectations detect collateral truncation.
				for bit := 0; bit < 64; bit++ {
					expected := int32(value >> bit & 1)
					if bit == cleared {
						expected = 0
					}
					instrs = append(instrs, ir.IRInstr{Kind: ir.IRLoadLocal},
						ir.IRInstr{Kind: ir.IRTestBitI64, Imm: int32(bit)},
						ir.IRInstr{Kind: ir.IRConstI32, Imm: expected},
						ir.IRInstr{Kind: ir.IRCmpEqI32}, ir.IRInstr{Kind: ir.IRMulI32})
				}
				instrs = append(instrs, ir.IRInstr{Kind: ir.IRReturn})
				assertNativeAggregateProbeV1(t, []ir.IRFunc{{Name: "main",
					LocalSlots: 1, ReturnSlots: 1, Instrs: instrs}})
			})
		}
	}
}
