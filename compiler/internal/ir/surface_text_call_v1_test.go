package ir

import (
	"strings"
	"testing"

	"tetra_language/compiler/internal/runtimeabi"
)

func TestSurfaceTextSealedCallPlanV1(t *testing.T) {
	certificate := surfaceTextOpenCertificateForIRTestV1(t)
	call := IRInstr{
		Kind:                      IRCall,
		Name:                      runtimeabi.SurfaceTextPrivateCallSymbolV1,
		ArgSlots:                  certificate.ParamSlots,
		RetSlots:                  certificate.ReturnSlots,
		RequirementUses:           IRRequirementUsesMemoryV1 | IRRequirementOwnerSurfaceTextV1,
		SurfaceTextIntrinsicV1:    certificate,
		RequiresPrivacyContext:    true,
		PrivacyContextBaseLocal:   2,
		PrivacyContextDigest:      runtimeabi.SurfacePrivacyCallABIExtensionSHA256V1,
		HasPrivacyTemplateOrdinal: true,
	}
	if err := ValidateSurfaceTextCallV1(call); err != nil {
		t.Fatalf("ValidateSurfaceTextCallV1: %v", err)
	}
	for slot, want := range map[int]bool{0: true, 3: true, 5: false, 11: true} {
		if got := SurfaceTextArgumentSlotNoEscapeV1(call, slot); got != want {
			t.Fatalf("argument slot %d no-escape = %v, want %v", slot, got, want)
		}
	}

	for name, mutate := range map[string]func(*IRInstr){
		"source target": func(value *IRInstr) {
			value.Name = certificate.Function
		},
		"missing certificate": func(value *IRInstr) {
			value.SurfaceTextIntrinsicV1 = nil
		},
		"wrong slots": func(value *IRInstr) {
			value.ArgSlots++
		},
		"wrong requirements": func(value *IRInstr) {
			value.RequirementUses = IRRequirementUsesMemoryV1
		},
	} {
		t.Run(name, func(t *testing.T) {
			tampered := call
			mutate(&tampered)
			if ValidateSurfaceTextCallV1(tampered) == nil {
				t.Fatal("tampered sealed call was accepted")
			}
		})
	}
}

func TestSurfaceTextInoutAliasesAndUnavailableProviderV1(t *testing.T) {
	certificate := surfaceTextCopyCertificateForIRTestV1(t)
	call := IRInstr{
		Kind:                      IRCall,
		Name:                      runtimeabi.SurfaceTextPrivateCallSymbolV1,
		ArgSlots:                  certificate.ParamSlots,
		RetSlots:                  certificate.ReturnSlots + 2,
		RequirementUses:           IRRequirementUsesMemoryV1 | IRRequirementOwnerSurfaceTextV1,
		SurfaceTextIntrinsicV1:    certificate,
		RequiresPrivacyContext:    true,
		PrivacyContextBaseLocal:   2,
		PrivacyContextDigest:      runtimeabi.SurfacePrivacyCallABIExtensionSHA256V1,
		HasPrivacyTemplateOrdinal: true,
	}
	if source, ok := SurfaceTextInoutReturnSourceSlotV1(call, 3); !ok || source != 8 {
		t.Fatalf("first inout return source = %d/%v, want 8/true", source, ok)
	}
	if source, ok := SurfaceTextInoutReturnSourceSlotV1(call, 4); !ok || source != 9 {
		t.Fatalf("second inout return source = %d/%v, want 9/true", source, ok)
	}
	err := RejectSurfaceTextProviderUnavailableV1(
		"linux-x64",
		IRFunc{Name: "caller", Instrs: []IRInstr{call}},
	)
	if err == nil || !strings.Contains(err.Error(), "provider unavailable") ||
		!strings.Contains(err.Error(), "generic call emission is forbidden") {
		t.Fatalf("provider guard error = %v", err)
	}
}

func surfaceTextOpenCertificateForIRTestV1(
	t *testing.T,
) *runtimeabi.SurfaceTextIntrinsicCertificateV1 {
	t.Helper()
	return surfaceTextCertificateForIRTestV1(t, runtimeabi.SurfaceTextFunctionShapeV1{
		Function: runtimeabi.SurfaceTextIntrinsicModuleV1 + ".open",
		Registry: "core.surface_text_open_v1",
		Public:   true,
		ParamNames: []string{
			"window", "initial_utf8", "config", "accessibility_name",
		},
		ParamTypes: []string{
			"lib.core.surface.Surface", "[]u8",
			"lib.core.widgets.text_editor.TextEditorConfig", "str",
		},
		ParamOwnership: []string{"borrow", "borrow", "", "borrow"},
		ParamSlots:     []int{3, 2, 6, 2},
		ReturnType:     "lib.core.widgets.text_editor.TextOpenResult",
		ReturnSlots:    19,
		Effects:        []string{"alloc", "islands", "mem", "privacy"},
	})
}

func surfaceTextCopyCertificateForIRTestV1(
	t *testing.T,
) *runtimeabi.SurfaceTextIntrinsicCertificateV1 {
	t.Helper()
	return surfaceTextCertificateForIRTestV1(t, runtimeabi.SurfaceTextFunctionShapeV1{
		Function:   runtimeabi.SurfaceTextIntrinsicModuleV1 + ".copy_utf8",
		Registry:   "core.surface_text_copy_utf8_v1",
		Public:     true,
		ParamNames: []string{"editor", "selection", "out"},
		ParamTypes: []string{
			"text.editor", "lib.core.widgets.text_editor.TextSelection", "[]u8",
		},
		ParamOwnership: []string{"borrow", "", "inout"},
		ParamSlots:     []int{1, 7, 2},
		ReturnType:     "lib.core.widgets.text_editor.TextReadResult",
		ReturnSlots:    3,
		Effects:        []string{"alloc", "islands", "mem", "privacy"},
	})
}

func surfaceTextCertificateForIRTestV1(
	t *testing.T,
	shape runtimeabi.SurfaceTextFunctionShapeV1,
) *runtimeabi.SurfaceTextIntrinsicCertificateV1 {
	t.Helper()
	certificate, err := runtimeabi.BindSurfaceTextIntrinsicCertificateV1(shape)
	if err != nil {
		t.Fatal(err)
	}
	return certificate
}
