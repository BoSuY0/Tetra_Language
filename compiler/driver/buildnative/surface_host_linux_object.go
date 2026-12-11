package buildnative

import (
	"tetra_language/compiler/frontend/surfacebundle"
	"tetra_language/compiler/ir/format/tobj"
	"tetra_language/compiler/runtime/runtimeabi"
)

var compilerOwnedSurfaceHostV2Signatures = map[string]TrustedNativeSymbol{
	"__tetra_surface_host_v2_abi_version": {
		Name: "__tetra_surface_host_v2_abi_version", ParamSlots: 0, ReturnSlots: 1,
	},
	"__tetra_surface_host_v2_window_create": {
		Name: "__tetra_surface_host_v2_window_create", ParamSlots: 3, ReturnSlots: 1,
	},
	"__tetra_surface_host_v2_window_destroy": {
		Name: "__tetra_surface_host_v2_window_destroy", ParamSlots: 1, ReturnSlots: 1,
	},
	"__tetra_surface_host_v2_acquire_frame": {
		Name: "__tetra_surface_host_v2_acquire_frame", ParamSlots: 4, ReturnSlots: 1,
	},
	"__tetra_surface_host_v2_frame_mapping": {
		Name: "__tetra_surface_host_v2_frame_mapping", ParamSlots: 2, ReturnSlots: 1,
	},
	"__tetra_surface_host_v2_cancel_frame": {
		Name: "__tetra_surface_host_v2_cancel_frame", ParamSlots: 2, ReturnSlots: 1,
	},
	"__tetra_surface_host_v2_present_damage": {
		Name: "__tetra_surface_host_v2_present_damage", ParamSlots: 3, ReturnSlots: 1,
	},
	"__tetra_surface_host_v2_present_scene": {
		Name: "__tetra_surface_host_v2_present_scene", ParamSlots: 5, ReturnSlots: 1,
	},
	"__tetra_surface_host_v2_release_swapchain": {
		Name: "__tetra_surface_host_v2_release_swapchain", ParamSlots: 1, ReturnSlots: 1,
	},
	"__tetra_surface_host_v2_wait_events": {
		Name: "__tetra_surface_host_v2_wait_events", ParamSlots: 4, ReturnSlots: 1,
	},
	"__tetra_surface_host_v2_resource_upload": {
		Name: "__tetra_surface_host_v2_resource_upload", ParamSlots: 6, ReturnSlots: 1,
	},
	"__tetra_surface_host_v2_resource_release": {
		Name: "__tetra_surface_host_v2_resource_release", ParamSlots: 2, ReturnSlots: 1,
	},
	"__tetra_surface_host_v2_set_cursor": {
		Name: "__tetra_surface_host_v2_set_cursor", ParamSlots: 2, ReturnSlots: 1,
	},
	"__tetra_surface_host_v2_clipboard": {
		Name: "__tetra_surface_host_v2_clipboard", ParamSlots: 5, ReturnSlots: 1,
	},
	"__tetra_surface_host_v2_settings": {
		Name: "__tetra_surface_host_v2_settings", ParamSlots: 7, ReturnSlots: 1,
	},
	"__tetra_surface_host_v2_ime": {
		Name: "__tetra_surface_host_v2_ime", ParamSlots: 6, ReturnSlots: 1,
	},
	"__tetra_surface_host_v2_accessibility": {
		Name: "__tetra_surface_host_v2_accessibility", ParamSlots: 4, ReturnSlots: 1,
	},
	"__tetra_surface_host_v2_metrics": {
		Name: "__tetra_surface_host_v2_metrics", ParamSlots: 4, ReturnSlots: 1,
	},
}

func BuildCompilerOwnedSurfaceHostV2LinuxObject() (*tobj.Object, error) {
	return surfaceHostV2LinuxObject()
}

var surfaceHostV2LinuxObject = tobj.CacheObject(buildSurfaceHostV2LinuxObject)

func buildSurfaceHostV2LinuxObject() (*tobj.Object, error) {
	if _, err := surfacebundle.Read("native/surface_host_v2_linux_x64.c",
		compilerOwnedSurfaceHostV2SourceSHA256); err != nil {
		return nil, err
	}
	raw, err := surfacebundle.Read("objects/surface_host_v2_linux_x64.o",
		compilerOwnedSurfaceHostV2ObjectSHA256)
	if err != nil {
		return nil, err
	}
	return readSurfaceHostObject(raw, "wayland-core", nil)
}

func readSurfaceHostObject(
	raw []byte, member string, imports map[string]string,
) (*tobj.Object, error) {
	allowed := make(map[string]struct{}, len(compilerOwnedSurfaceHostV2Signatures))
	for name := range compilerOwnedSurfaceHostV2Signatures {
		allowed[name] = struct{}{}
	}
	if imports != nil {
		allowed[runtimeabi.SurfaceLinuxDispatchSymbol] = struct{}{}
	}
	object, err := readTrustedELFObject(
		raw,
		"surface-host-v2-linux-x64",
		member,
		compilerOwnedSurfaceHostV2Signatures,
		allowed,
		imports,
	)
	if err != nil {
		return nil, err
	}
	for i := range object.Symbols {
		if object.Symbols[i].Name == runtimeabi.SurfaceLinuxDispatchSymbol {
			object.Symbols[i].NativeExport = true
			object.Symbols[i].HasSignature = true
			object.Symbols[i].ParamSlots = 6
			object.Symbols[i].ReturnSlots = 1
		}
	}
	object.Module = "__surface_host_v2_linux_rt"
	return object, nil
}
