package x64core

import (
	"fmt"

	"tetra_language/compiler/internal/backend/x64"
	"tetra_language/compiler/internal/backend/x64abi"
	"tetra_language/compiler/internal/backend/x64obj"
	"tetra_language/compiler/internal/ir"
)

func emitCExport(
	e *x64.Emitter, abi x64abi.ABI, opt x64.CodegenOptions, fn ir.IRFunc,
	patches *[]x64obj.CallPatch,
) error {
	shape := fn.ExportABI
	if shape == nil || shape.Variadic || shape.Indirect {
		return fmt.Errorf("invalid C entry shape for %q", fn.Name)
	}
	if err := shape.CheckSlots(fn.ParamSlots, fn.ReturnSlots); err != nil {
		return err
	}
	plan, err := cABIPlan(abi, opt, shape)
	if err != nil {
		return err
	}

	// Private multi-slot returns may use nonvolatile integer registers.
	// Save the entire C nonvolatile set used by the Tetra backend.
	savedGP := []byte{3, 12, 13, 14, 15}
	win := plan.Win64ShadowSpaceBytes != 0
	if win {
		savedGP = append(savedGP, 6, 7)
	}
	size := len(savedGP) * 8
	xmmBase := cAlign(size, 16)
	if win {
		size = xmmBase + 10*16
	}
	sretPtr := size
	if plan.Return.Indirect {
		size += 8
	}
	params := make([]int, len(plan.Params))
	for i, loc := range plan.Params {
		params[i] = size
		if loc.Indirect || loc.StackSlotBytes == 0 {
			size += cAlign(loc.SizeBytes, 8)
		}
	}
	ret := size
	size += cAlign(plan.Return.SizeBytes, 8)
	frame := cAlign(size, 16)
	if frame > 8<<20 {
		return fmt.Errorf("C entry frame exceeds 8 MiB")
	}
	e.PushDebugFrame()
	cAdjustStack(e, -frame)
	for i, reg := range savedGP {
		cStore(e, reg, cRegSP, i*8, 8)
		e.NoteDebugSave(reg, i*8-frame)
	}
	if win {
		cSaveWinVectorRegisters(e, xmmBase, true)
	}
	if plan.Return.Indirect {
		cStore(e, cGPRegisters[plan.Return.Register], cRegSP, sretPtr, 8)
	}
	for i, loc := range plan.Params {
		if loc.StackSlotBytes != 0 {
			continue
		}
		if loc.Indirect {
			cStore(e, cGPRegisters[loc.Register], cRegSP, params[i], 8)
		} else {
			cStoreRegisters(e, loc, params[i])
		}
	}
	cZero(e, ret, cAlign(plan.Return.SizeBytes, 8))

	for i, loc := range plan.Params {
		offset := params[i] - frame
		base := byte(cRegBP)
		if loc.StackSlotBytes != 0 {
			// The saved rbp and return address occupy the first two words.
			offset = 16 + plan.Win64ShadowSpaceBytes + loc.StackOffsetBytes
		}
		if loc.Indirect {
			cLoad(e, cRegR11, base, offset, 8, false)
			base, offset = cRegR11, 0
		}
		for _, leaf := range shape.Params[i].Leaves {
			cLoadLeaf(e, base, offset+leaf.Offset, leaf)
			e.PushRax()
		}
	}
	depth := fn.ParamSlots
	if err := abi.EmitCall(e, ir.IRInstr{
		Kind: ir.IRCall, Name: fn.CExportTarget, ArgSlots: fn.ParamSlots, RetSlots: fn.ReturnSlots,
	}, &depth, patches); err != nil {
		return err
	}
	for i := len(shape.Return.Leaves) - 1; i >= 0; i-- {
		leaf := shape.Return.Leaves[i]
		e.PopRax()
		cStore(e, cRegAX, cRegBP, ret-frame+leaf.Offset, leaf.Size)
	}
	if plan.Return.Indirect {
		cLoad(e, cRegR11, cRegSP, sretPtr, 8, false)
		cCopyToIndirectResult(e, ret, plan.Return.SizeBytes)
		cLoad(e, cRegAX, cRegSP, sretPtr, 8, false)
	} else {
		cLoadRegisters(e, plan.Return, ret)
	}
	if win {
		cSaveWinVectorRegisters(e, xmmBase, false)
	}
	for i, reg := range savedGP {
		cLoad(e, reg, cRegSP, i*8, 8, false)
	}
	e.ReturnDebugFrame()
	return nil
}

func cSaveWinVectorRegisters(e *x64.Emitter, at int, save bool) {
	opcode := byte(0x6f)
	if save {
		opcode = 0x7f
	}
	for reg := byte(6); reg <= 15; reg++ {
		cMem(e, reg, cRegSP, at+16*int(reg-6), 0xf3, false, 0x0f, opcode)
	}
}

func cCopyToIndirectResult(e *x64.Emitter, source, size int) {
	offset := 0
	for _, width := range []int{8, 4, 2, 1} {
		for offset+width <= size {
			cLoad(e, cRegAX, cRegSP, source+offset, width, false)
			cStore(e, cRegAX, cRegR11, offset, width)
			offset += width
		}
	}
}
