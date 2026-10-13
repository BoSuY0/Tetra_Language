package x64core

import (
	"fmt"

	"tetra_language/compiler/internal/backend/islandv2"
	"tetra_language/compiler/internal/backend/x64"
	"tetra_language/compiler/internal/backend/x64abi"
	"tetra_language/compiler/internal/backend/x64obj"
	"tetra_language/compiler/internal/ir"
	"tetra_language/compiler/internal/runtimeabi"
)

func usesNativeIslandCapabilityV2(abi x64abi.ABI, opt x64.CodegenOptions) bool {
	sysv, ok := abi.(*x64abi.SysVUnix)
	return ok && sysv.SysExit == 60 && sysv.SysMmap == 9 &&
		opt.EffectivePointerWidthBits() == 64 && opt.EffectiveRegisterWidthBits() == 64
}

func hasIslandCapabilityOperationsV2(fn ir.IRFunc) bool {
	for _, instr := range fn.Instrs {
		if islandv2.IsIslandInstruction(instr.Kind) {
			return true
		}
	}
	return false
}

// Linux x64 source admission requires the native Memory v2 lane.
// This physical adapter never treats a capability as a pointer. Every native
// operation resolves its exact epoch through the authenticated consumer.
func emitIslandCapabilityV2(
	e *x64.Emitter, fn ir.IRFunc, instr ir.IRInstr, depth *int,
	patches *[]x64obj.CallPatch, debug bool,
) error {
	if e == nil || depth == nil || patches == nil {
		return fmt.Errorf("x64 backend: missing Island capability emission state")
	}
	inputs := 1
	if instr.Kind == ir.IRIslandMakeSliceU8 || instr.Kind == ir.IRIslandMakeSliceU16 ||
		instr.Kind == ir.IRIslandMakeSliceI32 {
		inputs = 2
	}
	if *depth < inputs {
		return fmt.Errorf("x64 backend: stack underflow in Island capability operation")
	}
	call := func(name string) {
		pad := *depth%2 != 0
		if pad {
			e.SubRspImm32(8)
		}
		*patches = append(*patches, x64obj.CallPatch{At: e.CallRel32(), Name: name})
		if pad {
			e.AddRspImm32(8)
		}
	}
	switch instr.Kind {
	case ir.IRIslandNew:
		if !fn.RequiresMemDomain || !instr.RequiresMemDomain ||
			instr.MemoryDomainLocal != fn.MemoryDomainLocal ||
			instr.AllocatorAuthorityLocal != fn.AllocatorAuthorityLocal ||
			instr.MemoryDomainLocal < 0 || instr.MemoryDomainLocal >= fn.LocalSlots ||
			instr.AllocatorAuthorityLocal < 0 || instr.AllocatorAuthorityLocal >= fn.LocalSlots ||
			instr.MemoryDomainLocal > (1<<31-1)/8-1 ||
			instr.AllocatorAuthorityLocal > (1<<31-1)/8-1 ||
			instr.MemoryDomainLocal == instr.AllocatorAuthorityLocal {
			return fmt.Errorf("x64 backend: Island creation lacks the exact hidden Memory binding")
		}
		e.PopRdx()
		*depth--
		e.MovRdiFromRbpDisp(-int32((instr.MemoryDomainLocal + 1) * 8))
		e.MovRaxFromRbpDisp(-int32((instr.AllocatorAuthorityLocal + 1) * 8))
		e.MovRsiRax()
		name := runtimeabi.MemoryRuntimeIslandNewV2Symbol
		if debug {
			name = runtimeabi.MemoryRuntimeIslandNewDebugV2Symbol
		}
		call(name)
		e.PushRax()
		*depth++
	case ir.IRIslandMakeSliceU8, ir.IRIslandMakeSliceU16, ir.IRIslandMakeSliceI32:
		stride := int32(1)
		if instr.Kind == ir.IRIslandMakeSliceU16 {
			stride = 2
		} else if instr.Kind == ir.IRIslandMakeSliceI32 {
			stride = 4
		}
		e.PopRax() // source length, retained across the private call
		e.PopRdi() // opaque capability
		*depth -= 2
		e.PushRax()
		*depth++
		e.CmpRaxImm32((1<<31 - 1) / stride)
		invalid := e.JaRel32()
		e.MovRsiRax()
		if stride == 2 {
			e.ShlRsiImm8(1)
		} else if stride == 4 {
			e.ShlRsiImm8(2)
		}
		valid := e.JmpRel32()
		if err := x64.PatchRel32(e.Buf, invalid, len(e.Buf)); err != nil {
			return err
		}
		// Negative or overflowing lengths reach the consumer's stable resource
		// diagnostic without wrapping the multiplication or allocating bytes.
		e.MovRaxImm64(^uint64(0))
		e.MovRsiRax()
		if err := x64.PatchRel32(e.Buf, valid, len(e.Buf)); err != nil {
			return err
		}
		e.MovEdxImm32(uint32(stride))
		call(runtimeabi.MemoryRuntimeIslandMakeV2Symbol)
		e.PopRcx()
		e.PushRax()
		e.PushRcx()
		*depth++
	case ir.IRIslandReset, ir.IRIslandFree:
		if instr.Kind == ir.IRIslandFree {
			if err := validateAnnotatedIslandRelease(instr); err != nil {
				return err
			}
		}
		e.PopRdi()
		*depth--
		name := runtimeabi.MemoryRuntimeIslandResetV2Symbol
		if instr.Kind == ir.IRIslandFree {
			name = runtimeabi.MemoryRuntimeIslandDropV2Symbol
		}
		call(name)
		if instr.Kind == ir.IRIslandReset {
			e.PushRax()
			*depth++
		}
	default:
		return fmt.Errorf("x64 backend: unsupported Island capability operation")
	}
	return nil
}
