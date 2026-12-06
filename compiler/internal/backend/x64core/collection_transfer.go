package x64core

import (
	"tetra_language/compiler/internal/backend/x64"
	"tetra_language/compiler/internal/backend/x64abi"
	"tetra_language/compiler/internal/backend/x64obj"
	"tetra_language/compiler/internal/ir"
)

func emitCollectionTransfer(
	e *x64.Emitter,
	instr ir.IRInstr,
	depth int,
	abi x64abi.ABI,
	imports *[]x64obj.ImportPatch,
) error {
	if err := validateFlatHeapCollectionLayout(instr); err != nil {
		return err
	}
	e.PopR10() // Count.
	e.PopRdx() // Source index.
	e.PopRcx() // Source length.
	e.PopRax() // Source data.
	e.PopR11() // Destination index.
	e.PopR8()  // Destination length.
	e.PopR9()  // Destination data.
	stride := instr.CollectionStride
	var fail []int
	checkBounds := func() {
		// Unsigned comparisons also reject negative indexes and counts.
		e.CmpEdxEcx()
		fail = append(fail, e.JaRel32())
		e.SubEcxEdx()
		e.CmpEcxR10d()
		fail = append(fail, e.JbRel32())
		e.ImulRdxImm32(stride)
		e.AddRaxRdx()
	}
	checkBounds()
	e.MovRsiRax()
	e.MovRdxR11()
	e.MovRcxR8()
	e.MovRaxR9()
	checkBounds()
	e.MovRdiRax()
	e.MovEcxR10d()
	e.TestEcxEcx()
	empty := e.JzRel32()

	// Ranges of equal size overlap if their bases are less than that size apart.
	e.ImulRcxImm32(stride)
	e.MovRaxRdi()
	e.SubRaxRsi()
	positive := e.JaeRel32()
	e.NegRax()
	if err := x64.PatchRel32(e.Buf, positive, len(e.Buf)); err != nil {
		return err
	}
	e.CmpRaxRcx()
	fail = append(fail, e.JbRel32())

	e.MovR8Rsi()
	e.MovR9Rdi()
	e.MovEcxR10d()
	scan := len(e.Buf)
	for _, offset := range instr.CollectionLiveOffsets {
		e.MovRaxFromRsiDisp(int32(offset))
		e.TestRaxRax()
		fail = append(fail, e.JzRel32())
		e.MovRaxFromRdiDisp(int32(offset))
		e.TestRaxRax()
		fail = append(fail, e.JnzRel32())
	}
	e.AddRsiImm32(int32(stride))
	e.AddRdiImm32(int32(stride))
	e.DecEcx()
	if err := x64.PatchRel32(e.Buf, e.JnzRel32(), scan); err != nil {
		return err
	}

	// No validation can fail after this point. Copy the release records and
	// clear the old records without calling user code or the allocator.
	e.MovRsiR8()
	e.MovRdiR9()
	e.MovEcxR10d()
	e.ImulRcxImm32(stride / 8)
	e.ClearDirectionFlag()
	e.RepMovsq()
	e.MovRdiR8()
	e.MovEcxR10d()
	e.ImulRcxImm32(stride / 8)
	e.XorEaxEax()
	e.RepStosq()
	done := e.JmpRel32()
	for _, branch := range fail {
		if err := x64.PatchRel32(e.Buf, branch, len(e.Buf)); err != nil {
			return err
		}
	}
	if err := abi.EmitExit(e, 1, depth, imports); err != nil {
		return err
	}
	if err := x64.PatchRel32(e.Buf, empty, len(e.Buf)); err != nil {
		return err
	}
	return x64.PatchRel32(e.Buf, done, len(e.Buf))
}
