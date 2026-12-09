package runtimeabi

import (
	"reflect"
	"testing"
)

func TestSurfaceHostV2SymbolsHaveVersionedCallerOwnedSignatures(t *testing.T) {
	want := []string{
		"__tetra_surface_host_v2_abi_version",
		"__tetra_surface_host_v2_window_create",
		"__tetra_surface_host_v2_window_destroy",
		"__tetra_surface_host_v2_wait_events",
		"__tetra_surface_host_v2_acquire_frame",
		"__tetra_surface_host_v2_frame_mapping",
		"__tetra_surface_host_v2_cancel_frame",
		"__tetra_surface_host_v2_resource_upload",
		"__tetra_surface_host_v2_resource_release",
		"__tetra_surface_host_v2_present_damage",
		"__tetra_surface_host_v2_present_scene",
		"__tetra_surface_host_v2_release_swapchain",
		"__tetra_surface_host_v2_set_cursor",
		"__tetra_surface_host_v2_clipboard",
		"__tetra_surface_host_v2_settings",
		"__tetra_surface_host_v2_ime",
		"__tetra_surface_host_v2_accessibility",
		"__tetra_surface_host_v2_metrics",
	}
	if got := SurfaceHostV2Symbols(); !reflect.DeepEqual(got, want) {
		t.Fatalf("SurfaceHostV2Symbols() = %#v, want %#v", got, want)
	}
	wantSignatures := map[string]Signature{
		"__tetra_surface_host_v2_abi_version":       {ParamSlots: 0, ReturnSlots: 1},
		"__tetra_surface_host_v2_window_create":     {ParamSlots: 3, ReturnSlots: 1},
		"__tetra_surface_host_v2_window_destroy":    {ParamSlots: 1, ReturnSlots: 1},
		"__tetra_surface_host_v2_wait_events":       {ParamSlots: 4, ReturnSlots: 1},
		"__tetra_surface_host_v2_acquire_frame":     {ParamSlots: 4, ReturnSlots: 1},
		"__tetra_surface_host_v2_frame_mapping":     {ParamSlots: 2, ReturnSlots: 1},
		"__tetra_surface_host_v2_cancel_frame":      {ParamSlots: 2, ReturnSlots: 1},
		"__tetra_surface_host_v2_resource_upload":   {ParamSlots: 6, ReturnSlots: 1},
		"__tetra_surface_host_v2_resource_release":  {ParamSlots: 2, ReturnSlots: 1},
		"__tetra_surface_host_v2_present_damage":    {ParamSlots: 3, ReturnSlots: 1},
		"__tetra_surface_host_v2_present_scene":     {ParamSlots: 5, ReturnSlots: 1},
		"__tetra_surface_host_v2_release_swapchain": {ParamSlots: 1, ReturnSlots: 1},
		"__tetra_surface_host_v2_set_cursor":        {ParamSlots: 2, ReturnSlots: 1},
		"__tetra_surface_host_v2_clipboard":         {ParamSlots: 5, ReturnSlots: 1},
		"__tetra_surface_host_v2_settings":          {ParamSlots: 7, ReturnSlots: 1},
		"__tetra_surface_host_v2_ime":               {ParamSlots: 6, ReturnSlots: 1},
		"__tetra_surface_host_v2_accessibility":     {ParamSlots: 4, ReturnSlots: 1},
		"__tetra_surface_host_v2_metrics":           {ParamSlots: 4, ReturnSlots: 1},
	}
	for _, symbol := range want {
		got, ok := SignatureForSymbol(symbol)
		if !ok || got != wantSignatures[symbol] {
			t.Fatalf("Lookup(%q) = %#v, %v; want %#v", symbol, got, ok, wantSignatures[symbol])
		}
	}
}
