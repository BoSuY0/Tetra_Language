package x64core

import (
	"encoding/binary"
	"testing"

	"tetra_language/compiler/internal/backend/x64"
	"tetra_language/compiler/internal/backend/x64abi"
	"tetra_language/compiler/internal/backend/x64obj"
	"tetra_language/compiler/internal/ir"
	"tetra_language/compiler/internal/runtimeabi"
)

func TestSurfaceTextCallV1UsesOnlyClosedNativeAdapter(t *testing.T) {
	certificate := surfaceTextOpenCertificateForX64TestV1(t)
	instr := ir.IRInstr{
		Kind:                      ir.IRCall,
		Name:                      runtimeabi.SurfaceTextPrivateCallSymbolV1,
		ArgSlots:                  certificate.ParamSlots,
		RetSlots:                  certificate.ReturnSlots,
		RequirementUses:           ir.IRRequirementUsesMemoryV1 | ir.IRRequirementOwnerSurfaceTextV1,
		SurfaceTextIntrinsicV1:    certificate,
		RequiresPrivacyContext:    true,
		PrivacyContextBaseLocal:   2,
		PrivacyContextDigest:      runtimeabi.SurfacePrivacyCallABIExtensionSHA256V1,
		PrivacyTemplateOrdinal:    3,
		HasPrivacyTemplateOrdinal: true,
	}
	e := &x64.Emitter{}
	depth := instr.ArgSlots
	var calls []x64obj.CallPatch
	handled, err := emitSurfaceTextCallV1(
		e,
		x64abi.LinuxSysV(),
		x64.CodegenOptions{},
		ir.IRFunc{Name: "caller", LocalSlots: 10},
		instr,
		&depth,
		&calls,
	)
	if err != nil || !handled {
		t.Fatalf("emitSurfaceTextCallV1 = %v, handled=%v", err, handled)
	}
	if depth != instr.RetSlots {
		t.Fatalf("stack depth = %d, want %d", depth, instr.RetSlots)
	}
	if len(calls) != 1 || calls[0].Name != runtimeabi.SurfaceTextProviderAdapterSymbolV1 ||
		calls[0].At == 0 || e.Buf[calls[0].At-1] != 0xe8 {
		t.Fatalf("Surface Text adapter calls = %#v", calls)
	}
	wantIdentity := uint64(3)<<32 | uint64(certificate.CallKind)
	foundIdentity := false
	for index := 0; index+10 <= len(e.Buf); index++ {
		if e.Buf[index] == 0x48 && e.Buf[index+1] == 0xb8 &&
			binary.LittleEndian.Uint64(e.Buf[index+2:index+10]) == wantIdentity {
			foundIdentity = true
			break
		}
	}
	if !foundIdentity {
		t.Fatalf("emission does not bind call kind and privacy ordinal: %x", e.Buf)
	}
}

func TestSurfaceTextCallV1RejectsContextOutsideFrame(t *testing.T) {
	certificate := surfaceTextOpenCertificateForX64TestV1(t)
	instr := ir.IRInstr{
		Kind:                      ir.IRCall,
		Name:                      runtimeabi.SurfaceTextPrivateCallSymbolV1,
		ArgSlots:                  certificate.ParamSlots,
		RetSlots:                  certificate.ReturnSlots,
		RequirementUses:           ir.IRRequirementUsesMemoryV1 | ir.IRRequirementOwnerSurfaceTextV1,
		SurfaceTextIntrinsicV1:    certificate,
		RequiresPrivacyContext:    true,
		PrivacyContextBaseLocal:   2,
		PrivacyContextDigest:      runtimeabi.SurfacePrivacyCallABIExtensionSHA256V1,
		HasPrivacyTemplateOrdinal: true,
	}
	e := &x64.Emitter{}
	depth := instr.ArgSlots
	var calls []x64obj.CallPatch
	handled, err := emitSurfaceTextCallV1(
		e,
		x64abi.LinuxSysV(),
		x64.CodegenOptions{},
		ir.IRFunc{Name: "caller", LocalSlots: 9},
		instr,
		&depth,
		&calls,
	)
	if err == nil || !handled || len(e.Buf) != 0 || len(calls) != 0 ||
		depth != instr.ArgSlots {
		t.Fatalf("invalid context changed emission: %v, handled=%v", err, handled)
	}
}

func surfaceTextOpenCertificateForX64TestV1(
	t *testing.T,
) *runtimeabi.SurfaceTextIntrinsicCertificateV1 {
	t.Helper()
	certificate, err := runtimeabi.BindSurfaceTextIntrinsicCertificateV1(
		runtimeabi.SurfaceTextFunctionShapeV1{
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
		},
	)
	if err != nil {
		t.Fatal(err)
	}
	return certificate
}
