package runtimeabi

import (
	"reflect"
	"testing"
)

func TestRequiredSurfaceV2SymbolsHaveDeterministicScalarSignatures(t *testing.T) {
	want := []string{
		"__tetra_surface_v2_abi_version",
		"__tetra_surface_v2_text_capabilities",
	}
	if got := RequiredSurfaceV2Symbols(); !reflect.DeepEqual(got, want) {
		t.Fatalf("RequiredSurfaceV2Symbols() = %#v, want %#v", got, want)
	}

	for _, name := range want {
		sig, ok := SignatureForSymbol(name)
		if !ok {
			t.Fatalf("SignatureForSymbol(%q) missing", name)
		}
		if sig.ParamSlots != 0 || sig.ReturnSlots != 1 {
			t.Fatalf(
				"SignatureForSymbol(%q) = (%d, %d), want (0, 1)",
				name,
				sig.ParamSlots,
				sig.ReturnSlots,
			)
		}
	}
}

func TestSurfaceV2TextSymbolsHaveVersionedStatusSignatures(t *testing.T) {
	want := []string{
		"__tetra_surface_v2_allocation_snapshot",
		"__tetra_surface_v2_register_font_pack",
		"__tetra_surface_v2_register_font",
		"__tetra_surface_v2_release_font",
		"__tetra_surface_v2_shape_utf8",
		"__tetra_surface_v2_raster_glyph",
	}
	if got := SurfaceV2TextSymbols(); !reflect.DeepEqual(got, want) {
		t.Fatalf("SurfaceV2TextSymbols() = %#v, want %#v", got, want)
	}
	wantSlots := map[string]int{
		"__tetra_surface_v2_allocation_snapshot": 2,
		"__tetra_surface_v2_register_font_pack":  2,
		"__tetra_surface_v2_register_font":       5,
		"__tetra_surface_v2_release_font":        1,
		"__tetra_surface_v2_shape_utf8":          8,
		"__tetra_surface_v2_raster_glyph":        8,
	}
	for _, name := range want {
		sig, ok := SignatureForSymbol(name)
		if !ok || sig.ParamSlots != wantSlots[name] || sig.ReturnSlots != 1 {
			t.Fatalf(
				"SignatureForSymbol(%q) = (%d,%d,%v), want (%d,1,true)",
				name,
				sig.ParamSlots,
				sig.ReturnSlots,
				ok,
				wantSlots[name],
			)
		}
	}
}

func TestSurfaceV2TextStatusAndStyleWordContract(t *testing.T) {
	if SurfaceV2TextStatusOK != 0 || SurfaceV2TextStatusInvalidArgument != 1 ||
		SurfaceV2TextStatusInvalidUTF8 != 2 || SurfaceV2TextStatusInvalidDirection != 3 ||
		SurfaceV2TextStatusInsufficientCapacity != 4 || SurfaceV2TextStatusInvalidFontHandle != 5 ||
		SurfaceV2TextStatusFontLimit != 6 || SurfaceV2TextStatusBackendFailure != 7 {
		t.Fatalf("Surface v2 text status values changed")
	}

	style, err := PackSurfaceV2TextStyle(16*64, SurfaceV2TextDirectionRTL)
	if err != nil {
		t.Fatalf("PackSurfaceV2TextStyle: %v", err)
	}
	size, direction, err := UnpackSurfaceV2TextStyle(style)
	if err != nil || size != 16*64 || direction != SurfaceV2TextDirectionRTL {
		t.Fatalf("UnpackSurfaceV2TextStyle(%d) = (%d,%d,%v)", style, size, direction, err)
	}
	if _, err := PackSurfaceV2TextStyle(0, SurfaceV2TextDirectionAuto); err == nil {
		t.Fatal("zero text size was accepted")
	}
	if _, _, err := UnpackSurfaceV2TextStyle(1 << 22); err == nil {
		t.Fatal("reserved style bits were accepted")
	}
}

func TestSurfaceV2AssetSymbolsHaveBoundedStatusSignatures(t *testing.T) {
	want := []string{
		"__tetra_surface_v2_asset_capabilities",
		"__tetra_surface_v2_asset_sha256",
		"__tetra_surface_v2_asset_probe",
		"__tetra_surface_v2_asset_decode",
	}
	if got := SurfaceV2AssetSymbols(); !reflect.DeepEqual(got, want) {
		t.Fatalf("SurfaceV2AssetSymbols() = %#v, want %#v", got, want)
	}
	wantSlots := map[string]int{
		"__tetra_surface_v2_asset_capabilities": 0,
		"__tetra_surface_v2_asset_sha256":       4,
		"__tetra_surface_v2_asset_probe":        10,
		"__tetra_surface_v2_asset_decode":       14,
	}
	for _, name := range want {
		signature, ok := SignatureForSymbol(name)
		if !ok || signature.ParamSlots != wantSlots[name] || signature.ReturnSlots != 1 {
			t.Fatalf("SignatureForSymbol(%q) = %#v/%v", name, signature, ok)
		}
	}
}
