package ir

import (
	"fmt"
	"testing"
)

func TestCopyBulkV1MatchesOnlyPrimitiveProofLoops(t *testing.T) {
	for _, shift := range []int32{0, 1, 2} {
		t.Run(fmt.Sprint(shift), func(t *testing.T) {
			op := IRBulkCopyV1{SourcePointerLocal: 0, SourceLengthLocal: 1,
				DestinationPointerLocal: 2, DestinationLengthLocal: 3,
				IndexLocal: 4, ValueLocal: 5, StartLabel: 10, EndLabel: 11,
				ElementShift: shift, ProofID: "proof:copy-loop:fixture"}
			fn := IRFunc{LocalSlots: 6, Instrs: op.ProofLoopV1()}
			got, ok := MatchCopyBulkV1(fn, 0)
			if !ok || got != op {
				t.Fatalf("match=%+v/%t, want %+v", got, ok, op)
			}
			for i := range fn.Instrs {
				changed := fn
				changed.Instrs = append([]IRInstr(nil), fn.Instrs...)
				changed.Instrs[i].HasOwnerToken = true
				if _, ok := MatchCopyBulkV1(changed, 0); ok {
					t.Fatalf("accepted owner annotation at %d", i)
				}
			}
		})
	}
}

func TestCopyBulkV1RefusesUnprovedOrObservedLoops(t *testing.T) {
	op := IRBulkCopyV1{SourcePointerLocal: 0, SourceLengthLocal: 1,
		DestinationPointerLocal: 2, DestinationLengthLocal: 3,
		IndexLocal: 4, ValueLocal: 5, StartLabel: 10, EndLabel: 11,
		ProofID: "proof:copy-loop:fixture"}
	for _, tc := range []struct {
		name string
		edit func(*IRFunc)
	}{
		{"budget", func(fn *IRFunc) { fn.Policy.HasBudget = true }},
		{"missing-proof", func(fn *IRFunc) { fn.Instrs[10].ProofID = "" }},
		{"wrong-proof", func(fn *IRFunc) { fn.Instrs[10].ProofID = "proof:while:fixture" }},
		{"collection", func(fn *IRFunc) { fn.Instrs[16].Kind = IRCollectionPutV1 }},
		{"changed-step", func(fn *IRFunc) { fn.Instrs[18].Imm = 2 }},
		{"changed-bound", func(fn *IRFunc) { fn.Instrs[4].Local = 3 }},
		{"negative-start-label", func(fn *IRFunc) {
			fn.Instrs[2].Label = -10
			fn.Instrs[21].Label = -10
		}},
		{"negative-end-label", func(fn *IRFunc) {
			fn.Instrs[6].Label = -11
			fn.Instrs[22].Label = -11
		}},
		{"observed-index", func(fn *IRFunc) {
			fn.Instrs = append(fn.Instrs, IRInstr{Kind: IRLoadLocal, Local: 4})
		}},
		{"exposed-value", func(fn *IRFunc) {
			fn.Instrs = append(fn.Instrs, IRInstr{Kind: IRLocalAddr, Local: 5})
		}},
		{"incoming-branch", func(fn *IRFunc) {
			fn.Instrs = append(fn.Instrs, IRInstr{Kind: IRJmp, Label: 10})
		}},
		{"owner-token-local", func(fn *IRFunc) {
			fn.Instrs = append(fn.Instrs, IRInstr{Kind: IRCall, OwnerTokenLocal: 4})
		}},
		{"collection-local", func(fn *IRFunc) {
			fn.Instrs = append(fn.Instrs, IRInstr{Kind: IRCollectionPutV1,
				CollectionValueLocals: []int{5}})
		}},
		{"stack-backing-range", func(fn *IRFunc) {
			fn.Instrs = append(fn.Instrs, IRInstr{Kind: IRStackSliceU8, Local: 2, ArgSlots: 4})
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			fn := IRFunc{LocalSlots: 6, Instrs: op.ProofLoopV1()}
			tc.edit(&fn)
			if _, ok := MatchCopyBulkV1(fn, 0); ok {
				t.Fatal("matched invalid bulk copy proof loop")
			}
		})
	}
}
