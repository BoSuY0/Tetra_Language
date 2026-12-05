package buildnative

import (
	"crypto/sha256"
	_ "embed"
	"encoding/hex"
	"fmt"

	"tetra_language/compiler/internal/format/tobj"
)

// The asset object is generated together with the text object so both use the
// same pinned compiler/linker/canonical-ELF toolchain.

//go:embed native/surface_v2_assets.c
var embeddedSurfaceV2AssetsLinuxX64Source []byte

var compilerOwnedSurfaceV2AssetsSignatures = map[string]TrustedNativeSymbol{
	"__tetra_surface_v2_asset_capabilities": {
		Name:        "__tetra_surface_v2_asset_capabilities",
		ParamSlots:  0,
		ReturnSlots: 1,
	},
	"__tetra_surface_v2_asset_sha256": {
		Name:        "__tetra_surface_v2_asset_sha256",
		ParamSlots:  4,
		ReturnSlots: 1,
	},
	"__tetra_surface_v2_asset_probe": {
		Name:        "__tetra_surface_v2_asset_probe",
		ParamSlots:  10,
		ReturnSlots: 1,
	},
	"__tetra_surface_v2_asset_decode": {
		Name:        "__tetra_surface_v2_asset_decode",
		ParamSlots:  14,
		ReturnSlots: 1,
	},
}

func BuildCompilerOwnedSurfaceV2AssetsObject() (*tobj.Object, error) {
	return surfaceV2AssetsObject()
}

var surfaceV2AssetsObject = tobj.CacheObject(buildSurfaceV2AssetsObject)

func buildSurfaceV2AssetsObject() (*tobj.Object, error) {
	if err := verifyEmbeddedSurfaceV2AssetsInputs(); err != nil {
		return nil, err
	}
	allowedGlobals := make(map[string]struct{}, len(compilerOwnedSurfaceV2AssetsSignatures))
	for name := range compilerOwnedSurfaceV2AssetsSignatures {
		allowedGlobals[name] = struct{}{}
	}
	object, err := readTrustedELFObject(
		embeddedSurfaceV2AssetsLinuxX64Object,
		CompilerOwnedSurfaceV2CoreBundleID,
		"assets-linux-x64",
		compilerOwnedSurfaceV2AssetsSignatures,
		allowedGlobals,
		nil,
	)
	if err != nil {
		return nil, err
	}
	object.Module = "__surface_v2_assets_rt"
	return object, nil
}

func verifyEmbeddedSurfaceV2AssetsInputs() error {
	sourceHash := sha256.Sum256(embeddedSurfaceV2AssetsLinuxX64Source)
	if hex.EncodeToString(sourceHash[:]) != compilerOwnedSurfaceV2AssetsSourceSHA256 {
		return fmt.Errorf("compiler-owned Surface v2 assets source sha256 mismatch")
	}
	objectHash := sha256.Sum256(embeddedSurfaceV2AssetsLinuxX64Object)
	if hex.EncodeToString(objectHash[:]) != compilerOwnedSurfaceV2AssetsObjectSHA256 {
		return fmt.Errorf("compiler-owned Surface v2 assets object sha256 mismatch")
	}
	if compilerOwnedSurfaceV2AssetsSTBSHA256 != "594c2fe35d49488b4382dbfaec8f98366defca819d916ac95becf3e75f4200b3" ||
		compilerOwnedSurfaceV2AssetsWebPSHA256 != "656ef54cc863800c8a06de7785f703a42102a32654bc36cc8832f5c90f953561" {
		return fmt.Errorf("compiler-owned Surface v2 asset codec dependency pin mismatch")
	}
	return nil
}
