package buildnative

import (
	"fmt"

	"tetra_language/compiler/internal/format/tobj"
	"tetra_language/compiler/internal/surfacebundle"
)

// The asset object is generated together with the text object so both use the
// same pinned compiler/linker/canonical-ELF toolchain.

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
	raw, err := verifiedSurfaceAssetObject()
	if err != nil {
		return nil, err
	}
	allowedGlobals := make(map[string]struct{}, len(compilerOwnedSurfaceV2AssetsSignatures))
	for name := range compilerOwnedSurfaceV2AssetsSignatures {
		allowedGlobals[name] = struct{}{}
	}
	object, err := readTrustedELFObject(
		raw,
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

func verifiedSurfaceAssetObject() ([]byte, error) {
	if _, err := surfacebundle.Read("native/surface_v2_assets.c",
		compilerOwnedSurfaceV2AssetsSourceSHA256); err != nil {
		return nil, err
	}
	const stb = "594c2fe35d49488b4382dbfaec8f98366defca819d916ac95becf3e75f4200b3"
	const webp = "656ef54cc863800c8a06de7785f703a42102a32654bc36cc8832f5c90f953561"
	if compilerOwnedSurfaceV2AssetsSTBSHA256 != stb || compilerOwnedSurfaceV2AssetsWebPSHA256 != webp {
		return nil, fmt.Errorf("compiler-owned Surface v2 asset codec dependency pin mismatch")
	}
	return surfacebundle.Read("objects/surface_v2_assets_linux_x64.o",
		compilerOwnedSurfaceV2AssetsObjectSHA256)
}

func verifyEmbeddedSurfaceV2AssetsInputs() error {
	_, err := verifiedSurfaceAssetObject()
	return err
}
