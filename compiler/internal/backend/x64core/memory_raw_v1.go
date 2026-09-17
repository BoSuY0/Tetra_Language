package x64core

import (
	"fmt"

	"tetra_language/compiler/internal/backend/x64"
	"tetra_language/compiler/internal/backend/x64obj"
	"tetra_language/compiler/internal/ir"
	"tetra_language/compiler/internal/runtimeabi"
)

const rawMemoryCapabilityV1 = 0xC11

// These instructions implement the frozen native raw protocol. Source admission
// still requires a canonical ownership plan and exceptional-edge cleanup proof.
func emitRawMemoryV1(
	e *x64.Emitter, kind ir.IRInstrKind, depth *int, patches *[]x64obj.CallPatch,
) error {
	if kind.IsRawScalarAccessV1() {
		return emitRawScalarAccessV1(e, kind, depth)
	}
	inputs := 5
	if kind == ir.IRRawFreeV1 {
		inputs = 6
	} else if kind == ir.IRRawAllocatorV1 {
		inputs = 1
	} else if kind == ir.IRRawAllocatorDropV1 {
		inputs = 2
	}
	if depth == nil || patches == nil || *depth < inputs {
		return fmt.Errorf("x64 backend: missing operands for raw memory v1")
	}
	switch kind {
	case ir.IRRawAllocatorV1:
		e.PopRax()
		e.CmpRaxImm32(rawMemoryCapabilityV1)
		ok := e.JzRel32()
		emitRawMemoryFatalV1(e)
		if err := x64.PatchRel32(e.Buf, ok, len(e.Buf)); err != nil {
			return err
		}
		e.MovRaxFromRbpDisp(-8)
		e.PushRax()
		e.MovRaxFromRbpDisp(-16)
		e.PushRax()
		*depth++
		return nil
	case ir.IRRawAllocatorDropV1:
		e.XorEaxEax()
		e.MovMem64RspDispRax(0)
		e.MovMem64RspDispRax(8)
		e.AddRspImm32(16)
		*depth -= 2
		return nil
	case ir.IRRawAllocateV1:
		return emitRawAllocateV1(e, depth, patches)
	case ir.IRRawDropV1:
		return emitRawDropV1(e, depth, patches)
	case ir.IRRawFreeV1:
		e.PopRax()
		*depth--
		e.CmpRaxImm32(rawMemoryCapabilityV1)
		rejected := e.JnzRel32()
		base := *depth - 5
		if err := emitRawDropV1(e, depth, patches); err != nil {
			return err
		}
		e.XorEaxEax()
		for i := 0; i < 6; i++ {
			e.PushRax()
		}
		done := e.JmpRel32()
		if err := x64.PatchRel32(e.Buf, rejected, len(e.Buf)); err != nil {
			return err
		}
		// No provider call precedes this branch. Return every owner bit unchanged.
		e.PopR11()
		e.PopR10()
		e.PopR9()
		e.PopR8()
		e.PopRax()
		e.MovRdxImm64(uint64(1)<<32 | 1)
		e.PushRdx()
		e.PushRax()
		e.PushR8()
		e.PushR9()
		e.PushR10()
		e.PushR11()
		*depth = base + 6
		return x64.PatchRel32(e.Buf, done, len(e.Buf))
	default:
		return fmt.Errorf("x64 backend: unknown raw memory v1 instruction")
	}
}

func emitRawMemoryFatalV1(e *x64.Emitter) {
	// Linux exit_group, not the thread-only SysV EmitExit operation.
	e.MovEdiImm32(uint32(runtimeabi.MemoryRuntimeV2FatalExitCode))
	e.MovEaxImm32(231)
	e.Syscall()
	e.Emit(0x0F, 0x0B) // ud2: a forbidden syscall return cannot resume cleanup.
}

func emitRawProviderCallV1(e *x64.Emitter, symbol string, depth int, patches *[]x64obj.CallPatch) {
	if depth%2 != 0 {
		e.SubRspImm32(8)
	}
	*patches = append(*patches, x64obj.CallPatch{At: e.CallRel32(), Name: symbol})
	if depth%2 != 0 {
		e.AddRspImm32(8)
	}
}

func emitRawDropV1(e *x64.Emitter, depth *int, patches *[]x64obj.CallPatch) error {
	// Keep the immutable five-word record on the evaluation stack across both
	// calls. Provider calls may clobber every caller-saved register.
	for _, symbol := range []string{
		runtimeabi.MemoryRuntimeDropBeginV2Symbol,
		runtimeabi.MemoryRuntimeDropFinishV2Symbol,
	} {
		e.MovRaxFromRspDisp(32)
		e.MovRdiRax()
		e.MovRsiFromRspDisp(24)
		e.MovRdxFromRspDisp(8)
		e.MovRcxFromRspDisp(0)
		emitRawProviderCallV1(e, symbol, *depth, patches)
		e.TestRaxRax()
		ok := e.JzRel32()
		emitRawMemoryFatalV1(e)
		if err := x64.PatchRel32(e.Buf, ok, len(e.Buf)); err != nil {
			return err
		}
		if symbol == runtimeabi.MemoryRuntimeDropBeginV2Symbol {
			e.MovRaxFromRspDisp(32)
			e.MovRdiRax()
			e.MovRcxFromRspDisp(16)
			e.XorEaxEax()
			e.Emit(0xFC, 0xF3, 0xAA) // cld; rep stosb: full usable extent.
		}
	}
	e.XorEaxEax()
	for offset := int32(0); offset < 40; offset += 8 {
		e.MovMem64RspDispRax(offset)
	}
	e.AddRspImm32(40)
	*depth -= 5
	return nil
}

func emitRawAllocateV1(e *x64.Emitter, depth *int, patches *[]x64obj.CallPatch) error {
	e.PopRax()
	e.CmpRaxImm32(rawMemoryCapabilityV1)
	capOK := e.JzRel32()
	emitRawMemoryFatalV1(e)
	if err := x64.PatchRel32(e.Buf, capOK, len(e.Buf)); err != nil {
		return err
	}
	e.PopRcx() // exact borrowed authority
	e.PopRdx() // exact borrowed domain
	e.PopRsi() // source alignment
	e.PopRdi() // source bytes
	*depth -= 5
	// The first 40 bytes belong exclusively to the provider. The last 24 bytes
	// hold the logical source error and status, outside the provider's result.
	e.SubRspImm32(64)
	*depth += 8
	e.XorEaxEax()
	for offset := int32(0); offset < 64; offset += 8 {
		e.MovMem64RspDispRax(offset)
	}
	var invalid []int
	e.MovRaxRdi()
	e.CmpRaxImm32(1)
	invalid = append(invalid, e.JlRel32())
	e.CmpRaxImm32(1<<31 - 1)
	invalid = append(invalid, e.JgRel32())
	e.MovRaxRsi()
	e.CmpRaxImm32(1)
	invalid = append(invalid, e.JlRel32())
	e.CmpRaxImm32(16)
	invalid = append(invalid, e.JgRel32())
	e.AddRaxImm32(-1)
	e.Emit(0x48, 0x85, 0xF0) // test rax,rsi: alignment & (alignment-1)
	invalid = append(invalid, e.JnzRel32())
	e.LeaR8RspDisp(0)
	emitRawProviderCallV1(e, runtimeabi.MemoryRuntimeAllocateV2Symbol, *depth, patches)
	e.TestRaxRax()
	var done []int
	done = append(done, e.JzRel32())
	// Only bounded resource failures are recoverable after a valid layout.
	// Invalid bindings and malformed statuses remain terminal, without an
	// authorization oracle. Non-OS status words must have zero detail bits.
	e.CmpRaxImm32(int32(runtimeabi.MemoryRuntimeV2StatusResourceExhausted))
	resource := []int{e.JzRel32()}
	e.CmpRaxImm32(int32(runtimeabi.MemoryRuntimeV2StatusBudgetExceeded))
	resource = append(resource, e.JzRel32())
	e.CmpEaxImm32(int32(runtimeabi.MemoryRuntimeV2StatusOSError))
	osError := e.JzRel32()
	emitRawMemoryFatalV1(e)
	resourceOffset := len(e.Buf)
	e.MovEaxImm32(1) // raw.AllocateError.resource_exhausted
	e.MovMem64RspDispRax(40)
	e.MovMem64RspDispRax(56)
	done = append(done, e.JmpRel32())
	osOffset := len(e.Buf)
	e.Emit(0x48, 0xC1, 0xE8, 0x20) // shr rax,32: stable positive Int detail
	e.CmpRaxImm32(1)
	fatal := []int{e.JlRel32()}
	e.CmpRaxImm32(1<<31 - 1)
	fatal = append(fatal, e.JgRel32())
	e.MovMem64RspDispRax(48)
	e.MovEaxImm32(2) // raw.AllocateError.os_error
	e.MovMem64RspDispRax(40)
	e.MovEaxImm32(1)
	e.MovMem64RspDispRax(56)
	done = append(done, e.JmpRel32())
	invalidOffset := len(e.Buf)
	e.MovEaxImm32(1) // invalid_layout is tag zero, with no owner or detail.
	e.MovMem64RspDispRax(56)
	done = append(done, e.JmpRel32())
	fatalOffset := len(e.Buf)
	emitRawMemoryFatalV1(e)
	doneOffset := len(e.Buf)
	// Convert ascending ABI result memory to the descending evaluation stack.
	for offset := int32(0); offset < 32; offset += 8 {
		e.MovRaxFromRspDisp(offset)
		e.MovRdxFromRspDisp(56 - offset)
		e.MovMem64RspDispRax(56 - offset)
		e.MovRaxRdx()
		e.MovMem64RspDispRax(offset)
	}
	for target, jumps := range map[int][]int{
		invalidOffset: invalid, resourceOffset: resource, osOffset: {osError},
		fatalOffset: fatal, doneOffset: done,
	} {
		for _, jump := range jumps {
			if err := x64.PatchRel32(e.Buf, jump, target); err != nil {
				return err
			}
		}
	}
	return nil
}
