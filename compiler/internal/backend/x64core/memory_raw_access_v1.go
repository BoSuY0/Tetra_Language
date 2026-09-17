package x64core

import (
	"fmt"

	"tetra_language/compiler/internal/backend/x64"
	"tetra_language/compiler/internal/ir"
)

// The source-bound loan proof supplies an authenticated live owner's base and
// usable extent. This guard checks the individual access without a provider
// call or an assumed legacy allocation header. It does not admit foreign raw
// addresses or replace the owner/loan lifetime proof.
func emitRawScalarAccessV1(e *x64.Emitter, kind ir.IRInstrKind, depth *int) error {
	store := kind == ir.IRRawStoreI32V1 || kind == ir.IRRawStoreU8V1
	inputs, width := 4, int32(4)
	if store {
		inputs++
	}
	if kind == ir.IRRawLoadU8V1 || kind == ir.IRRawStoreU8V1 {
		width = 1
	}
	if !kind.IsRawScalarAccessV1() || depth == nil || *depth < inputs {
		return fmt.Errorf("x64 backend: missing raw scalar access operands")
	}
	e.PopRax()
	e.CmpRaxImm32(rawMemoryCapabilityV1) // Compare all 64 capability bits.
	invalid := []int{e.JnzRel32()}
	if store {
		e.PopR8()
	}
	e.PopRdi() // Lexical pointer; this first adapter admits only the exact base.
	e.PopRcx() // Authenticated owner's usable extent.
	e.PopRax() // Authenticated owner's base.
	e.TestRaxRax()
	invalid = append(invalid, e.JzRel32())
	e.Emit(0x48, 0x39, 0xF8) // cmp rax,rdi: compare every pointer bit.
	invalid = append(invalid, e.JnzRel32())
	e.CmpRaxImm32(-width) // Last accessed byte must not wrap the address space.
	invalid = append(invalid, e.JaRel32())
	e.CmpRcxImm32(width)
	valid := e.JaeRel32() // Unsigned usable extent must cover the full access.
	fatal := len(e.Buf)
	emitRawMemoryFatalV1(e)
	for _, jump := range invalid {
		if err := x64.PatchRel32(e.Buf, jump, fatal); err != nil {
			return err
		}
	}
	if err := x64.PatchRel32(e.Buf, valid, len(e.Buf)); err != nil {
		return err
	}
	// Clear every consumed evaluation word before reusing the top result slot.
	e.XorEaxEax()
	for offset := int32(8); offset <= int32(inputs*8); offset += 8 {
		e.MovMem64RspDispRax(-offset)
	}
	e.MovRaxRdi()
	switch kind {
	case ir.IRRawLoadI32V1:
		e.MovEaxFromRaxPtr()
	case ir.IRRawLoadU8V1:
		e.MovzxEaxBytePtrRax()
	case ir.IRRawStoreI32V1:
		e.MovMem32RdiDispR8d(0)
		e.Emit(0x44, 0x89, 0xC0) // mov eax,r8d: return the exact stored 32 bits.
	case ir.IRRawStoreU8V1:
		e.MovMem8RaxPtrR8b()
		e.Emit(0x41, 0x0F, 0xB6, 0xC0) // movzx eax,r8b: return the exact stored byte.
	}
	e.PushRax()
	*depth += 1 - inputs
	return nil
}
