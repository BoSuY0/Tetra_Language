package validation

import (
	"strings"
	"testing"

	"tetra_language/compiler/internal/callabi"
	"tetra_language/compiler/internal/ir"
	"tetra_language/compiler/internal/runtimeabi"
)

func TestValidateAllocationLoweringAuthenticatesSurfaceTextCopyNoEscape(t *testing.T) {
	certificate, err := runtimeabi.BindSurfaceTextIntrinsicCertificateV1(
		runtimeabi.SurfaceTextFunctionShapeV1{
			Function: runtimeabi.SurfaceTextIntrinsicModuleV1 + ".copy_utf8",
			Registry: "core.surface_text_copy_utf8_v1",
			Public:   true,
			ParamNames: []string{
				"editor", "selection", "out",
			},
			ParamTypes: []string{
				"text.editor", "lib.core.widgets.text_editor.TextSelection", "[]u8",
			},
			ParamOwnership: []string{"borrow", "", "inout"},
			ParamSlots:     []int{1, 7, 2},
			ReturnType:     "lib.core.widgets.text_editor.TextReadResult",
			ReturnSlots:    3,
			Effects:        []string{"alloc", "islands", "mem", "privacy"},
		},
	)
	if err != nil {
		t.Fatal(err)
	}
	call := ir.IRInstr{
		Kind:                      ir.IRCall,
		Name:                      runtimeabi.SurfaceTextPrivateCallSymbolV1,
		ArgSlots:                  certificate.ParamSlots,
		RetSlots:                  certificate.ReturnSlots + 2,
		RequirementUses:           ir.IRRequirementUsesMemoryV1 | ir.IRRequirementOwnerSurfaceTextV1,
		SurfaceTextIntrinsicV1:    certificate,
		RequiresPrivacyContext:    true,
		PrivacyContextBaseLocal:   0,
		PrivacyContextDigest:      callabi.PrivacyCallABIContractDigestV1,
		HasPrivacyTemplateOrdinal: true,
	}
	// The privacy context occupies the first hidden parameter slots, so every
	// source-visible local starts after it.
	const base = callabi.LinuxX64PrivacyContextSlotCountV3
	programForCall := func(call ir.IRInstr) *ir.IRProgram {
		instructions := make([]ir.IRInstr, 0, 16)
		for range 8 {
			instructions = append(instructions, ir.IRInstr{Kind: ir.IRConstI32})
		}
		instructions = append(
			instructions,
			ir.IRInstr{Kind: ir.IRConstI32, Imm: 4},
			ir.IRInstr{Kind: ir.IRStackSliceU8, Local: base, ArgSlots: 4, Imm: 4, Name: "xs"},
			call,
		)
		for local := base + 4; local < base+9; local++ {
			instructions = append(instructions, ir.IRInstr{Kind: ir.IRStoreLocal, Local: local})
		}
		instructions = append(instructions, ir.IRInstr{Kind: ir.IRReturn})
		return &ir.IRProgram{Funcs: []ir.IRFunc{{
			Name:                    "main",
			ParamSlots:              base,
			LocalSlots:              base + 9,
			RequiresCallABIDigest:   true,
			CallABIDigest:           "sha256:" + strings.Repeat("a", 64),
			LogicalCallABIDigest:    "sha256:" + strings.Repeat("b", 64),
			MemoryDomainLocal:       -1,
			AllocatorAuthorityLocal: -1,
			RequiresPrivacyContext:  true,
			PrivacyContextDigest:    callabi.PrivacyCallABIContractDigestV1,
			SourceValueBaseLocal:    base,
			Instrs:                  instructions,
		}}}
	}

	plan := stackU8ValidationPlan("main")
	if err := ValidateAllocationLowering(plan, programForCall(call)); err != nil {
		t.Fatalf("authenticated Surface Text copy rejected stack destination: %v", err)
	}

	for name, mutate := range map[string]func(*ir.IRInstr){
		"missing certificate": func(value *ir.IRInstr) {
			value.SurfaceTextIntrinsicV1 = nil
		},
		"tampered certificate": func(value *ir.IRInstr) {
			value.SurfaceTextIntrinsicV1 = runtimeabi.CloneSurfaceTextIntrinsicCertificateV1(
				value.SurfaceTextIntrinsicV1,
			)
			value.SurfaceTextIntrinsicV1.Digest = "tampered"
		},
	} {
		t.Run(name, func(t *testing.T) {
			tampered := call
			mutate(&tampered)
			err := ValidateAllocationLowering(plan, programForCall(tampered))
			if err == nil || !strings.Contains(err.Error(), "Surface Text") {
				t.Fatalf("ValidateAllocationLowering error = %v, want sealed-call rejection", err)
			}
		})
	}
}
