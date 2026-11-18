package ir

import (
	"fmt"

	"tetra_language/compiler/internal/runtimeabi"
)

type IRSurfaceTextIntrinsicV1 = runtimeabi.SurfaceTextIntrinsicCertificateV1

func ValidateSurfaceTextCallV1(instr IRInstr) error {
	return ValidateSurfaceTextCallAtV1(&instr)
}

// ValidateSurfaceTextCallAtV1 is ValidateSurfaceTextCallV1 for a caller that
// already holds the instruction in a function body. It reads the instruction
// in place: verifiers ask this for every instruction, and an IRInstr is larger
// than 1.6 KB.
func ValidateSurfaceTextCallAtV1(instr *IRInstr) error {
	certificate := instr.SurfaceTextIntrinsicV1
	sealedTarget := instr.Name == runtimeabi.SurfaceTextPrivateCallSymbolV1
	sealedSource := runtimeabi.IsSurfaceTextIntrinsicFunctionV1(instr.Name)
	abortTarget := instr.Name == runtimeabi.SurfaceTextResultAbortSymbolV1
	if certificate == nil {
		if sealedTarget || sealedSource || abortTarget {
			return fmt.Errorf("Surface Text call target %q lacks a sealed intrinsic certificate", instr.Name)
		}
		return nil
	}
	if instr.Kind != IRCall || !sealedTarget {
		return fmt.Errorf("Surface Text certificate is valid only on the private sealed call")
	}
	if err := runtimeabi.ValidateSurfaceTextIntrinsicCertificateV1(*certificate); err != nil {
		return err
	}
	if certificate.PrivateEntry != instr.Name {
		return fmt.Errorf("Surface Text certificate private entry does not match call target")
	}
	writes := 0
	for _, span := range certificate.Params {
		if span.Ownership == "inout" {
			writes += span.Slots
		}
	}
	if instr.ArgSlots != certificate.ParamSlots ||
		instr.RetSlots != certificate.ReturnSlots+writes {
		return fmt.Errorf(
			"Surface Text sealed call source ABI mismatch args=%d/%d returns=%d/%d",
			instr.ArgSlots,
			certificate.ParamSlots,
			instr.RetSlots,
			certificate.ReturnSlots+writes,
		)
	}
	requirements := IRRequirementUsesMemoryV1 | IRRequirementOwnerSurfaceTextV1
	if instr.RequirementUses != requirements {
		return fmt.Errorf("Surface Text sealed call has invalid Memory requirement identity")
	}
	if instr.RequiresMemDomain || instr.ReacquiresProcessRootMemoryBinding ||
		instr.CallABIDigest != "" || instr.LogicalCallABIDigest != "" {
		return fmt.Errorf("Surface Text sealed call must use its private stack-local Memory pair")
	}
	if !instr.RequiresPrivacyContext || instr.PrivacyContextBaseLocal < 0 ||
		instr.PrivacyContextDigest != runtimeabi.SurfacePrivacyCallABIExtensionSHA256V1 ||
		!instr.HasPrivacyTemplateOrdinal ||
		instr.PrivacyTemplateOrdinal >= runtimeabi.SurfacePrivacyRegistryEntriesMaxV1 {
		return fmt.Errorf("Surface Text sealed call has invalid privacy context identity")
	}
	return nil
}

func CloneSurfaceTextIntrinsicV1(
	certificate *IRSurfaceTextIntrinsicV1,
) *IRSurfaceTextIntrinsicV1 {
	return runtimeabi.CloneSurfaceTextIntrinsicCertificateV1(certificate)
}

func SurfaceTextArgumentSlotNoEscapeV1(instr IRInstr, slot int) bool {
	if ValidateSurfaceTextCallV1(instr) != nil || slot < 0 || slot >= instr.ArgSlots {
		return false
	}
	for _, span := range instr.SurfaceTextIntrinsicV1.Params {
		if slot < span.Base || slot >= span.Base+span.Slots {
			continue
		}
		return span.Ownership == "borrow" || span.Ownership == "inout"
	}
	return false
}

func SurfaceTextInoutReturnSourceSlotV1(instr IRInstr, returnSlot int) (int, bool) {
	if ValidateSurfaceTextCallV1(instr) != nil ||
		returnSlot < instr.SurfaceTextIntrinsicV1.ReturnSlots ||
		returnSlot >= instr.RetSlots {
		return 0, false
	}
	offset := returnSlot - instr.SurfaceTextIntrinsicV1.ReturnSlots
	for _, span := range instr.SurfaceTextIntrinsicV1.Params {
		if span.Ownership != "inout" {
			continue
		}
		if offset < span.Slots {
			return span.Base + offset, true
		}
		offset -= span.Slots
	}
	return 0, false
}

func RejectSurfaceTextProviderUnavailableV1(target string, fn IRFunc) error {
	for index, instr := range fn.Instrs {
		if instr.SurfaceTextIntrinsicV1 == nil &&
			instr.Name != runtimeabi.SurfaceTextPrivateCallSymbolV1 &&
			!runtimeabi.IsSurfaceTextIntrinsicFunctionV1(instr.Name) {
			continue
		}
		if err := ValidateSurfaceTextCallV1(instr); err != nil {
			return fmt.Errorf("Surface Text call in %q instruction %d: %w", fn.Name, index, err)
		}
		return fmt.Errorf(
			("Surface Text provider unavailable for %s: copied TextSourceCallV1 " +
				"adapter for %q is absent; generic call emission is forbidden"),
			target,
			instr.SurfaceTextIntrinsicV1.Function,
		)
	}
	return nil
}
