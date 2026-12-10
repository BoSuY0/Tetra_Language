package x64core

import (
	"tetra_language/compiler/codegen/backend/x64"
	"tetra_language/compiler/codegen/backend/x64obj"
	"tetra_language/compiler/ir/model"
)

func emitStaticBlob(
	e *x64.Emitter, instr *ir.IRInstr, dataBlobs *[][]byte, leaPatches *[]x64obj.LeaPatch,
) {
	if len(instr.Str) == 0 {
		e.MovEaxImm32(0)
		e.PushRax()
		e.PushRax()
		return
	}
	leaPos := e.LeaRaxRipDisp()
	e.PushRax()
	e.MovEaxImm32(uint32(len(instr.Str)))
	e.PushRax()
	patch := x64obj.LeaPatch{At: leaPos, DataIndex: len(*dataBlobs)}
	if instr.BlobStorage == ir.IRBlobStorageMutableV1 {
		patch.Mutable = true
		patch.SharedData = instr.Name
	}
	*leaPatches = append(*leaPatches, patch)
	*dataBlobs = append(*dataBlobs, instr.Str)
}
