package buildnative

import (
	"tetra_language/compiler/internal/format/tobj"
	"tetra_language/compiler/internal/surfacebundle"
)

//go:generate go run ./cmd/gensurface2text

var compilerOwnedSurfaceV2TextSignatures = map[string]TrustedNativeSymbol{
	"__tetra_surface_v2_allocation_snapshot": {
		Name:        "__tetra_surface_v2_allocation_snapshot",
		ParamSlots:  2,
		ReturnSlots: 1,
	},
	"__tetra_surface_v2_register_font_pack": {
		Name:        "__tetra_surface_v2_register_font_pack",
		ParamSlots:  2,
		ReturnSlots: 1,
	},
	"__tetra_surface_v2_register_font": {
		Name:        "__tetra_surface_v2_register_font",
		ParamSlots:  5,
		ReturnSlots: 1,
	},
	"__tetra_surface_v2_release_font": {
		Name:        "__tetra_surface_v2_release_font",
		ParamSlots:  1,
		ReturnSlots: 1,
	},
	"__tetra_surface_v2_shape_utf8": {
		Name:        "__tetra_surface_v2_shape_utf8",
		ParamSlots:  8,
		ReturnSlots: 1,
	},
	"__tetra_surface_v2_raster_glyph": {
		Name:        "__tetra_surface_v2_raster_glyph",
		ParamSlots:  8,
		ReturnSlots: 1,
	},
}

func BuildCompilerOwnedSurfaceV2TextObject() (*tobj.Object, error) {
	return surfaceV2TextObject()
}

var surfaceV2TextObject = tobj.CacheObject(buildSurfaceV2TextObject)

func buildSurfaceV2TextObject() (*tobj.Object, error) {
	raw, err := verifiedSurfaceTextObject()
	if err != nil {
		return nil, err
	}
	allowedGlobals := make(map[string]struct{}, len(compilerOwnedSurfaceV2TextSignatures))
	for name := range compilerOwnedSurfaceV2TextSignatures {
		allowedGlobals[name] = struct{}{}
	}
	object, err := readTrustedELFObject(
		raw,
		CompilerOwnedSurfaceV2CoreBundleID,
		"text-linux-x64",
		compilerOwnedSurfaceV2TextSignatures,
		allowedGlobals,
		nil,
	)
	if err != nil {
		return nil, err
	}
	object.Module = "__surface_v2_text_rt"
	return object, nil
}

func verifiedSurfaceTextObject() ([]byte, error) {
	for _, input := range []struct{ name, digest string }{
		{"native/surface_v2_text_linux_x64.c", compilerOwnedSurfaceV2TextSourceSHA256},
		{"native/surface_v2_text_libc_linux_x64.c", compilerOwnedSurfaceV2TextShimSHA256},
		{"native/surface_v2_freetype_modules.h", compilerOwnedSurfaceV2TextModulesSHA256},
		{"native/surface_v2_builtin_fonts.h", compilerOwnedSurfaceV2BuiltinFontsSHA256},
		{"native/surface_v2_text_linux_x64.ld", compilerOwnedSurfaceV2TextLinkerSHA256},
	} {
		if _, err := surfacebundle.Read(input.name, input.digest); err != nil {
			return nil, err
		}
	}
	return surfacebundle.Read("objects/surface_v2_text_linux_x64.o",
		compilerOwnedSurfaceV2TextObjectSHA256)
}

func verifySurfaceV2TextInputs() error {
	_, err := verifiedSurfaceTextObject()
	return err
}
