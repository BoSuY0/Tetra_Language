package buildwasm

import (
	"testing"

	"tetra_language/compiler/internal/ir"
)

func TestTrustedSurfacePresenterAloneMayUseBoundedHostMappingIR(t *testing.T) {
	trustedInstructions := []ir.IRInstr{
		{Kind: ir.IRCapMem},
		{Kind: ir.IRPtrAdd},
		{Kind: ir.IRMemReadPtr},
		{Kind: ir.IRMemReadPtrOffset},
		{Kind: ir.IRRawSliceFromParts},
	}
	trusted := []ir.IRFunc{{
		Name:   "lib.core.surface_presenter_v2.render_and_present_cpu",
		Instrs: trustedInstructions,
	}, {
		Name:   "lib.core.surface_presenter_v2.render_and_present_cpu_cached",
		Instrs: trustedInstructions,
	}}
	if _, policy, blocked := FirstBlockedIRPolicy("wasm32-web", trusted); blocked {
		t.Fatalf("trusted scoped presenter blocked by %s", policy.Builtin)
	}
	untrusted := []ir.IRFunc{{Name: "app.main.render_and_present_cpu_cached", Instrs: trustedInstructions}}
	if _, policy, blocked := FirstBlockedIRPolicy("wasm32-web", untrusted); !blocked || policy.Builtin != "core.cap_mem" {
		t.Fatalf("untrusted raw mapping policy = %#v blocked=%v", policy, blocked)
	}
	autoPresenter := []ir.IRFunc{{
		Name:   "lib.core.surface_presenter_vulkan_v2.render_and_present_auto",
		Instrs: trustedInstructions,
	}}
	if _, policy, blocked := FirstBlockedIRPolicy("wasm32-web", autoPresenter); blocked {
		t.Fatalf("compiler-owned auto presenter blocked by %s", policy.Builtin)
	}
	legacyLinuxOnly := []ir.IRFunc{{
		Name:   "lib.core.surface_presenter_vulkan_v2.render_and_present_vulkan",
		Instrs: trustedInstructions,
	}}
	if _, policy, blocked := FirstBlockedIRPolicy("wasm32-web", legacyLinuxOnly); !blocked || policy.Builtin != "core.cap_mem" {
		t.Fatalf("legacy Linux-only Vulkan presenter Web policy = %#v blocked=%v", policy, blocked)
	}
}
