package lower

import (
	"testing"

	"tetra_language/compiler/internal/frontend"
	"tetra_language/compiler/internal/ir"
	"tetra_language/compiler/internal/releasecontract"
)

func TestCanonicalReleaseGuardPhysicalPredicatesV1(t *testing.T) {
	for _, test := range []struct {
		name   string
		guards []canonicalReleaseLeafGuard
		raw    bool
	}{
		{"enum", []canonicalReleaseLeafGuard{{
			kind: releasecontract.ReleaseGuardEnumTagEq, valueLocal: 2,
			expectedOrdinal: 1,
		}}, false},
		{"optional", []canonicalReleaseLeafGuard{{
			kind: releasecontract.ReleaseGuardOptionalPresent, valueLocal: 3,
		}}, false},
		{"bitset", []canonicalReleaseLeafGuard{{
			kind: releasecontract.ReleaseGuardDropFlagSet, stateLocal: 4, bitIndex: 63,
		}}, false},
		{"nested", []canonicalReleaseLeafGuard{
			{kind: releasecontract.ReleaseGuardEnumTagEq, valueLocal: 2, expectedOrdinal: 1},
			{kind: releasecontract.ReleaseGuardOptionalPresent, valueLocal: 3},
			{kind: releasecontract.ReleaseGuardDropFlagSet, stateLocal: 4, bitIndex: 7},
		}, false},
		{"raw", []canonicalReleaseLeafGuard{{
			kind: releasecontract.ReleaseGuardEnumTagEq, valueLocal: 2,
			expectedOrdinal: 1,
		}}, true},
	} {
		t.Run(test.name, func(t *testing.T) {
			leaf := canonicalReleaseLeaf{local: 5, slots: 1, guards: test.guards}
			if test.raw {
				leaf.slots = 5
			}
			l := &lowerer{localSlots: 12}
			if err := l.emitCanonicalReleaseLeafGuards(leaf, 9, frontend.Position{}); err != nil {
				t.Fatal(err)
			}
			guardEnd := len(l.instrs)
			for i := 0; i < leaf.slots; i++ {
				l.instrs = append(l.instrs, ir.IRInstr{Kind: ir.IRLoadLocal, Local: leaf.local + i})
			}
			drop := len(l.instrs)
			if test.raw {
				l.instrs = append(l.instrs, ir.IRInstr{Kind: ir.IRMemoryRawDropV1})
			} else {
				l.instrs = append(l.instrs, ir.IRInstr{Kind: ir.IRDropOwned},
					ir.IRInstr{Kind: ir.IRReleaseAllocation})
			}
			l.instrs = append(l.instrs, ir.IRInstr{Kind: ir.IRLabel, Label: 9})
			fn := ir.IRFunc{LocalSlots: 12, Instrs: l.instrs}
			if !canonicalReleaseLeafGuardedAtV1(fn, drop, leaf) {
				t.Fatal("canonical guard rejected")
			}
			for i, instr := range fn.Instrs[:guardEnd] {
				bad := fn
				bad.Instrs = append([]ir.IRInstr(nil), fn.Instrs...)
				switch instr.Kind {
				case ir.IRLoadLocal:
					bad.Instrs[i].Local++
				case ir.IRConstI32, ir.IRTestBitI64:
					bad.Instrs[i].Imm++
				case ir.IRJmpIfZero:
					bad.Instrs[i].Label++
				case ir.IRCmpEqI32:
					bad.Instrs[i].Kind = ir.IRConstI32
				default:
					t.Fatalf("uncovered guard instruction %v", instr.Kind)
				}
				if canonicalReleaseLeafGuardedAtV1(bad, drop, leaf) {
					t.Errorf("accepted mutated predicate instruction %d (%v)", i, instr.Kind)
				}
				bad.Instrs = append([]ir.IRInstr(nil), fn.Instrs...)
				bad.Instrs[i] = ir.IRInstr{Kind: ir.IRLabel, Label: 10}
				if canonicalReleaseLeafGuardedAtV1(bad, drop, leaf) {
					t.Errorf("accepted entry label inside guard at %d", i)
				}
			}
			bad := fn
			bad.Instrs = append(append([]ir.IRInstr(nil), fn.Instrs...),
				ir.IRInstr{Kind: ir.IRLabel, Label: 9})
			if canonicalReleaseLeafGuardedAtV1(bad, drop, leaf) {
				t.Error("accepted ambiguous skip label")
			}
			bad.Instrs = fn.Instrs[:len(fn.Instrs)-1]
			if canonicalReleaseLeafGuardedAtV1(bad, drop, leaf) {
				t.Error("accepted missing skip label")
			}
			bad.Instrs = append([]ir.IRInstr(nil), fn.Instrs...)
			bad.Instrs[len(bad.Instrs)-1].Label++
			if canonicalReleaseLeafGuardedAtV1(bad, drop, leaf) {
				t.Error("accepted displaced skip target")
			}
			bad.Instrs = fn.Instrs[guardEnd:]
			if canonicalReleaseLeafGuardedAtV1(bad, drop-guardEnd, leaf) {
				t.Error("accepted missing guard prefix")
			}
		})
	}
}
