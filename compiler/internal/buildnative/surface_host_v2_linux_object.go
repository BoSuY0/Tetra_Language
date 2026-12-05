package buildnative

import (
	"crypto/sha256"
	_ "embed"
	"encoding/hex"
	"fmt"

	"tetra_language/compiler/internal/format/tobj"
)

//go:embed native/surface_host_v2_linux_x64.c
var embeddedSurfaceHostV2LinuxX64Source []byte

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
	sourceHash := sha256.Sum256(embeddedSurfaceHostV2LinuxX64Source)
	if hex.EncodeToString(sourceHash[:]) != compilerOwnedSurfaceHostV2SourceSHA256 {
		return nil, fmt.Errorf("compiler-owned Surface Host v2 source sha256 mismatch")
	}
	objectHash := sha256.Sum256(embeddedSurfaceHostV2LinuxX64Object)
	if hex.EncodeToString(objectHash[:]) != compilerOwnedSurfaceHostV2ObjectSHA256 {
		return nil, fmt.Errorf("compiler-owned Surface Host v2 object sha256 mismatch")
	}
	allowed := make(map[string]struct{}, len(compilerOwnedSurfaceHostV2Signatures))
	for name := range compilerOwnedSurfaceHostV2Signatures {
		allowed[name] = struct{}{}
	}
	object, err := readTrustedELFObject(
		embeddedSurfaceHostV2LinuxX64Object,
		"surface-host-v2-linux-x64",
		"wayland-core",
		compilerOwnedSurfaceHostV2Signatures,
		allowed,
		nil,
	)
	if err != nil {
		return nil, err
	}
	object.Module = "__surface_host_v2_linux_rt"
	return object, nil
}
