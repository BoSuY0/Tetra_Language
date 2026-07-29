package buildruntime

import (
	"strings"
	"testing"

	"tetra_language/compiler/internal/format/tobj"
	"tetra_language/compiler/internal/runtimeabi"
)

func TestValidateSurfaceV2RuntimeObjectFailsClosed(t *testing.T) {
	good := &tobj.Object{Target: "linux-x64", Symbols: []tobj.Symbol{
		{
			Name:         "__tetra_surface_v2_abi_version",
			HasSignature: true,
			ParamSlots:   0,
			ReturnSlots:  1,
		},
		{
			Name:         "__tetra_surface_v2_text_capabilities",
			HasSignature: true,
			ParamSlots:   0,
			ReturnSlots:  1,
		},
	}}
	if err := ValidateSurfaceV2RuntimeObject(good); err != nil {
		t.Fatalf("ValidateSurfaceV2RuntimeObject(good): %v", err)
	}
	if err := ValidateSurfaceV2RuntimeObjectForTarget(good, "linux-x64"); err != nil {
		t.Fatalf("ValidateSurfaceV2RuntimeObjectForTarget(good): %v", err)
	}
	wrongTarget := *good
	wrongTarget.Target = "wasm32-web"
	if err := ValidateSurfaceV2RuntimeObjectForTarget(&wrongTarget, "linux-x64"); err == nil ||
		!strings.Contains(err.Error(), "target mismatch") {
		t.Fatalf("target-mismatch error = %v", err)
	}
	missingTarget := *good
	missingTarget.Target = ""
	if err := ValidateSurfaceV2RuntimeObjectForTarget(&missingTarget, "linux-x64"); err == nil ||
		!strings.Contains(err.Error(), "has no target") {
		t.Fatalf("missing-target error = %v", err)
	}

	missing := &tobj.Object{Symbols: good.Symbols[:1]}
	if err := ValidateSurfaceV2RuntimeObject(missing); err == nil ||
		!strings.Contains(err.Error(), "__tetra_surface_v2_text_capabilities") {
		t.Fatalf("missing-symbol error = %v", err)
	}

	mismatch := &tobj.Object{Symbols: append([]tobj.Symbol(nil), good.Symbols...)}
	mismatch.Symbols[1].ParamSlots = 1
	if err := ValidateSurfaceV2RuntimeObject(mismatch); err == nil ||
		!strings.Contains(err.Error(), "signature mismatch") {
		t.Fatalf("signature-mismatch error = %v", err)
	}

	unsigned := &tobj.Object{Symbols: append([]tobj.Symbol(nil), good.Symbols...)}
	unsigned.Symbols[0].HasSignature = false
	if err := ValidateSurfaceV2RuntimeObject(unsigned); err == nil ||
		!strings.Contains(err.Error(), "missing exact signature") {
		t.Fatalf("missing-signature error = %v", err)
	}
}

func TestSurfaceHostV2UsesSeparateTrustedRuntimePlan(t *testing.T) {
	if !isSurfaceHostV2RuntimeBuiltin("core.surface_host_v2_present_damage") {
		t.Fatal("Host v2 builtin was not classified as trusted host runtime usage")
	}
	if isSurfaceV2RuntimeBuiltin("core.surface_host_v2_present_damage") {
		t.Fatal("Host v2 builtin was folded into the text/asset runtime bundle")
	}
	decision := DecideRuntimeObjectPlan(
		"linux-x64",
		false,
		CapabilitiesForTarget("linux-x64"),
		RuntimeObjectPlanUsage{SurfaceHostV2RuntimeUsed: true},
	)
	if !decision.RuntimeUsed || decision.CoreRuntimeUsed || decision.SurfaceV2Runtime || !decision.SurfaceHostV2Runtime {
		t.Fatalf("Host v2 plan = %+v, want separate trusted host runtime", decision)
	}
}

func TestValidateSurfaceHostV2RuntimeObjectRequiresEveryExactSymbol(t *testing.T) {
	symbols := runtimeabi.SurfaceHostV2Symbols()
	object := &tobj.Object{Target: "linux-x64"}
	for _, name := range symbols {
		signature, ok := runtimeabi.SignatureForSymbol(name)
		if !ok {
			t.Fatalf("missing signature for %s", name)
		}
		object.Symbols = append(object.Symbols, tobj.Symbol{
			Name: name, HasSignature: true,
			ParamSlots: signature.ParamSlots, ReturnSlots: signature.ReturnSlots,
		})
	}
	if err := ValidateSurfaceHostV2RuntimeObjectForTarget(object, "linux-x64"); err != nil {
		t.Fatalf("ValidateSurfaceHostV2RuntimeObjectForTarget: %v", err)
	}
	missing := *object
	missing.Symbols = append([]tobj.Symbol(nil), object.Symbols[:len(object.Symbols)-1]...)
	if err := ValidateSurfaceHostV2RuntimeObjectForTarget(&missing, "linux-x64"); err == nil ||
		!strings.Contains(err.Error(), symbols[len(symbols)-1]) {
		t.Fatalf("missing Host v2 symbol error = %v", err)
	}
}

func TestDecideRuntimeObjectPlanSelectsSurfaceV2BundleOnlyOnUsage(t *testing.T) {
	unused := DecideRuntimeObjectPlan(
		"linux-x64",
		false,
		CapabilitiesForTarget("linux-x64"),
		RuntimeObjectPlanUsage{},
	)
	if unused.SurfaceV2Runtime || unused.CoreRuntimeUsed || unused.RuntimeUsed {
		t.Fatalf("unused plan = %+v, want no runtime", unused)
	}

	used := DecideRuntimeObjectPlan(
		"linux-x64",
		false,
		CapabilitiesForTarget("linux-x64"),
		RuntimeObjectPlanUsage{SurfaceV2RuntimeUsed: true},
	)
	if !used.SurfaceV2Runtime || used.CoreRuntimeUsed || !used.RuntimeUsed {
		t.Fatalf("Surface v2 plan = %+v, want separate trusted bundle only", used)
	}
}
