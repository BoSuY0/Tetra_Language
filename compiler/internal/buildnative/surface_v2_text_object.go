package buildnative

import (
	"crypto/sha256"
	_ "embed"
	"encoding/hex"
	"fmt"
	"sync"

	"tetra_language/compiler/internal/format/tobj"
)

//go:generate go run ./cmd/gensurface2text

//go:embed native/surface_v2_text_linux_x64.c
var embeddedSurfaceV2TextLinuxX64Source []byte

//go:embed native/surface_v2_text_libc_linux_x64.c
var embeddedSurfaceV2TextLinuxX64Shim []byte

//go:embed native/surface_v2_freetype_modules.h
var embeddedSurfaceV2TextFreeTypeModules []byte

//go:embed native/surface_v2_builtin_fonts.h
var embeddedSurfaceV2BuiltinFonts []byte

//go:embed native/surface_v2_text_linux_x64.ld
var embeddedSurfaceV2TextLinuxX64Linker []byte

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
	if err := verifyEmbeddedSurfaceV2TextInputs(); err != nil {
		return nil, err
	}
	allowedGlobals := make(map[string]struct{}, len(compilerOwnedSurfaceV2TextSignatures))
	for name := range compilerOwnedSurfaceV2TextSignatures {
		allowedGlobals[name] = struct{}{}
	}
	object, err := readTrustedELFObject(
		embeddedSurfaceV2TextLinuxX64Object,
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

var verifyEmbeddedSurfaceV2TextInputs = sync.OnceValue(checkEmbeddedSurfaceV2TextInputs)

func checkEmbeddedSurfaceV2TextInputs() error {
	sourceHash := sha256.Sum256(embeddedSurfaceV2TextLinuxX64Source)
	if hex.EncodeToString(sourceHash[:]) != compilerOwnedSurfaceV2TextSourceSHA256 {
		return fmt.Errorf("compiler-owned Surface v2 text source sha256 mismatch")
	}
	for label, input := range map[string]struct {
		raw  []byte
		want string
	}{
		"shim":    {embeddedSurfaceV2TextLinuxX64Shim, compilerOwnedSurfaceV2TextShimSHA256},
		"modules": {embeddedSurfaceV2TextFreeTypeModules, compilerOwnedSurfaceV2TextModulesSHA256},
		"fonts":   {embeddedSurfaceV2BuiltinFonts, compilerOwnedSurfaceV2BuiltinFontsSHA256},
		"linker":  {embeddedSurfaceV2TextLinuxX64Linker, compilerOwnedSurfaceV2TextLinkerSHA256},
	} {
		hash := sha256.Sum256(input.raw)
		if hex.EncodeToString(hash[:]) != input.want {
			return fmt.Errorf("compiler-owned Surface v2 text %s sha256 mismatch", label)
		}
	}
	objectHash := sha256.Sum256(embeddedSurfaceV2TextLinuxX64Object)
	if hex.EncodeToString(objectHash[:]) != compilerOwnedSurfaceV2TextObjectSHA256 {
		return fmt.Errorf("compiler-owned Surface v2 text object sha256 mismatch")
	}
	return nil
}
