package buildnative

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"slices"
)

const (
	CompilerOwnedSurfaceV2CoreBundleID = "surface-v2-core"
	compilerOwnedSurfaceV2InputsSchema = "tetra.surface.trusted-native-inputs.v1"
	compilerOwnedSurfaceV2PolicySHA256 = "61f71852ba9e1d83c95cb6f184b8ed1e5369730921000e61829e7a027d9f604c"
	compilerOwnedRootLicenseSHA256     = "c71d239df91726fc519c6eb72d318ec65820627232b2f796219e87dcf35d0ab4"
)

type compilerOwnedSurfaceV2Inputs struct {
	Schema       string                    `json:"schema"`
	ABI          string                    `json:"abi"`
	BuildProfile TrustedNativeBuildSpec    `json:"build_profile"`
	Boundary     TrustedNativeBoundary     `json:"boundary"`
	License      compilerOwnedInputPin     `json:"license"`
	Source       compilerOwnedInputPin     `json:"source"`
	TextBridge   compilerOwnedInputPin     `json:"text_bridge"`
	FontManifest compilerOwnedInputPin     `json:"font_manifest"`
	FontHeader   compilerOwnedInputPin     `json:"font_header"`
	TextObject   string                    `json:"text_object_sha256"`
	AssetBridge  compilerOwnedInputPin     `json:"asset_bridge"`
	AssetObject  string                    `json:"asset_object_sha256"`
	Dependencies []TrustedNativeDependency `json:"dependencies"`
	Excluded     []compilerOwnedExcluded   `json:"excluded"`
	SBOM         TrustedNativeSBOM         `json:"sbom"`
}

type compilerOwnedInputPin struct {
	Path   string `json:"path"`
	SHA256 string `json:"sha256"`
}

type compilerOwnedExcluded struct {
	Name   string `json:"name"`
	Status string `json:"status"`
}

// ValidateCompilerOwnedSurfaceV2Inputs authenticates the policy that is embedded
// into the compiler together with the compiler-owned Surface v2 source. It does
// not authorize filesystem artifacts; those use the explicitly unsafe test hook.
func ValidateCompilerOwnedSurfaceV2Inputs(policyRaw, sourceRaw []byte) error {
	if err := verifyTrustedSHA256(
		"compiler-owned Surface v2 policy",
		policyRaw,
		compilerOwnedSurfaceV2PolicySHA256,
	); err != nil {
		return err
	}
	var input compilerOwnedSurfaceV2Inputs
	decoder := json.NewDecoder(bytes.NewReader(policyRaw))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&input); err != nil {
		return fmt.Errorf("decode compiler-owned Surface v2 inputs: %w", err)
	}
	var trailing any
	if err := decoder.Decode(&trailing); err != io.EOF {
		if err == nil {
			return fmt.Errorf("compiler-owned Surface v2 inputs contain trailing JSON value")
		}
		return fmt.Errorf("decode compiler-owned Surface v2 trailing data: %w", err)
	}
	if input.Schema != compilerOwnedSurfaceV2InputsSchema || input.ABI != "tetra.surface.runtime.v2" {
		return fmt.Errorf("compiler-owned Surface v2 input identity mismatch")
	}
	wantFlags := []string{
		"clang:22.1.5", "clang++:22.1.5", "cmake:4.2.1", "gnu-ld:2.46.0",
		"tar:1.35", "two-pass-static-partial-link", "canonical-et-rel",
		"no-pkg-config", "no-libc-syscall-shim",
	}
	if input.BuildProfile.Toolchain != "hermetic-static-linux-x64" ||
		!slices.Equal(input.BuildProfile.Flags, wantFlags) {
		return fmt.Errorf("compiler-owned Surface v2 build profile mismatch")
	}
	if input.Boundary != (TrustedNativeBoundary{
		PointerOwnership: "caller-owned",
		BorrowDuration:   "until-return",
		Callbacks:        "forbidden",
		Thread:           "ui-thread-only",
	}) {
		return fmt.Errorf("compiler-owned Surface v2 boundary mismatch")
	}
	if input.License.Path != "LICENSE" || input.License.SHA256 != compilerOwnedRootLicenseSHA256 {
		return fmt.Errorf("compiler-owned Surface v2 license pin mismatch")
	}
	if input.Source.Path != "selfhostrt/surface_v2_linux_x64.tetra" {
		return fmt.Errorf("compiler-owned Surface v2 source path mismatch")
	}
	if err := verifyTrustedSHA256("compiler-owned Surface v2 source", sourceRaw, input.Source.SHA256); err != nil {
		return err
	}
	if input.TextBridge.Path != "internal/buildnative/native/surface_v2_text_linux_x64.c" ||
		input.TextBridge.SHA256 != compilerOwnedSurfaceV2TextSourceSHA256 ||
		input.TextObject != compilerOwnedSurfaceV2TextObjectSHA256 {
		return fmt.Errorf("compiler-owned Surface v2 text bridge/object pin mismatch")
	}
	if input.FontManifest.Path != "assets/surface/fonts/manifest.json" ||
		input.FontManifest.SHA256 != "1fd11f53e8bcb0bec9201f2f72d985ea6e288e0d94066eb44b581a5e4eb6984c" ||
		input.FontHeader.Path != "internal/buildnative/native/surface_v2_builtin_fonts.h" ||
		input.FontHeader.SHA256 != compilerOwnedSurfaceV2BuiltinFontsSHA256 {
		return fmt.Errorf("compiler-owned Surface v2 font pack pin mismatch")
	}
	if input.AssetBridge.Path != "internal/buildnative/native/surface_v2_assets.c" ||
		input.AssetBridge.SHA256 != compilerOwnedSurfaceV2AssetsSourceSHA256 ||
		input.AssetObject != compilerOwnedSurfaceV2AssetsObjectSHA256 {
		return fmt.Errorf("compiler-owned Surface v2 asset bridge/object pin mismatch")
	}
	if err := verifyEmbeddedSurfaceV2TextInputs(); err != nil {
		return err
	}
	if err := validateCompilerOwnedSurfaceV2Dependencies(input.Dependencies); err != nil {
		return err
	}
	if len(input.SBOM.Components) != 4 || input.SBOM.Format != "spdx-2.3-json-input" ||
		input.SBOM.Namespace == "" {
		return fmt.Errorf("compiler-owned Surface v2 dependency/SBOM policy mismatch")
	}
	components := make(map[string]TrustedNativeSBOMComponent, len(input.SBOM.Components))
	for _, component := range input.SBOM.Components {
		components[component.Name] = component
	}
	for _, dependency := range input.Dependencies {
		component, ok := components[dependency.Name]
		if !ok || component.Version != dependency.Version ||
			component.SHA256 != dependency.SourceSHA256 || component.License != dependency.License {
			return fmt.Errorf("compiler-owned Surface v2 SBOM mismatch for %s", dependency.Name)
		}
	}
	excluded := make(map[string]string, len(input.Excluded))
	for _, item := range input.Excluded {
		if _, exists := excluded[item.Name]; exists {
			return fmt.Errorf("compiler-owned Surface v2 duplicate exclusion %q", item.Name)
		}
		excluded[item.Name] = item.Status
	}
	if len(excluded) != 0 {
		return fmt.Errorf("compiler-owned Surface v2 exclusion policy mismatch")
	}
	return nil
}

func validateCompilerOwnedSurfaceV2Dependencies(dependencies []TrustedNativeDependency) error {
	want := map[string]TrustedNativeDependency{
		"HarfBuzz": {
			Name: "HarfBuzz", Version: "14.2.0",
			SourcePath:   "https://github.com/harfbuzz/harfbuzz/releases/download/14.2.0/harfbuzz-14.2.0.tar.xz",
			SourceSHA256: "94017020f96d025bb66ae91574e4cf334bcad23e8175a8a40565b3721bc2eaff",
			License:      "MIT", LicensePath: "licenses/HARFBUZZ-COPYING",
			LicenseSHA256: "ba8f810f2455c2f08e2d56bb49b72f37fcf68f1f4fade38977cfd7372050ad64",
			Build: TrustedNativeBuildSpec{
				Toolchain: "cmake-static-two-pass-gnu-ld",
				Flags:     []string{"feature-minimal", "no-system-dependencies", "no-pkg-config"},
			},
		},
		"FreeType": {
			Name: "FreeType", Version: "2.14.3",
			SourcePath:   "https://download.savannah.gnu.org/releases/freetype/freetype-2.14.3.tar.xz",
			SourceSHA256: "36bc4f1cc413335368ee656c42afca65c5a3987e8768cc28cf11ba775e785a5f",
			License:      "FTL", LicensePath: "licenses/FREETYPE-FTL.TXT",
			LicenseSHA256: "5a5ee54c5001bbad1cdc1a57cc3dd4c42199b2da09d39c7ee41fab002d02967f",
			Build: TrustedNativeBuildSpec{
				Toolchain: "cmake-static-two-pass-gnu-ld",
				Flags:     []string{"truetype", "sfnt", "smooth", "no-system-dependencies", "no-pkg-config"},
			},
		},
		"stb_image": {
			Name: "stb_image", Version: "31c1ad37456438565541f4919958214b6e762fb4",
			SourcePath:   "https://raw.githubusercontent.com/nothings/stb/31c1ad37456438565541f4919958214b6e762fb4/stb_image.h",
			SourceSHA256: "594c2fe35d49488b4382dbfaec8f98366defca819d916ac95becf3e75f4200b3",
			License:      "MIT", LicensePath: "licenses/STB-LICENSE",
			LicenseSHA256: "bebfe904b14301657e4e5d655c811d51fd31b97c455b9cc2d8600d6bac6cff63",
			Build: TrustedNativeBuildSpec{
				Toolchain: "clang-static-two-pass-gnu-ld",
				Flags:     []string{"png-jpeg-only", "no-stdio", "no-thread-locals", "no-system-dependencies"},
			},
		},
		"libwebp": {
			Name: "libwebp", Version: "1.6.0",
			SourcePath:   "https://chromium.googlesource.com/webm/libwebp/+archive/refs/tags/v1.6.0.tar.gz",
			SourceSHA256: "656ef54cc863800c8a06de7785f703a42102a32654bc36cc8832f5c90f953561",
			License:      "BSD-3-Clause", LicensePath: "licenses/LIBWEBP-COPYING",
			LicenseSHA256: "e293d1dddc9785200b1f58a4f5293543cf8566d9e0b8a3c02fad955035b19f42",
			Build: TrustedNativeBuildSpec{
				Toolchain: "cmake-static-two-pass-gnu-ld",
				Flags:     []string{"decoder-only", "no-thread", "no-simd", "no-system-dependencies"},
			},
		},
	}
	if len(dependencies) != len(want) {
		return fmt.Errorf("compiler-owned Surface v2 dependency set is incomplete")
	}
	seen := make(map[string]struct{}, len(dependencies))
	for _, dependency := range dependencies {
		expected, ok := want[dependency.Name]
		if !ok {
			return fmt.Errorf("compiler-owned Surface v2 dependency %q is not allowlisted", dependency.Name)
		}
		if _, duplicate := seen[dependency.Name]; duplicate {
			return fmt.Errorf("compiler-owned Surface v2 dependency %q is duplicated", dependency.Name)
		}
		seen[dependency.Name] = struct{}{}
		if dependency.Name != expected.Name || dependency.Version != expected.Version ||
			dependency.SourcePath != expected.SourcePath || dependency.SourceSHA256 != expected.SourceSHA256 ||
			dependency.License != expected.License || dependency.LicensePath != expected.LicensePath ||
			dependency.LicenseSHA256 != expected.LicenseSHA256 ||
			dependency.Build.Toolchain != expected.Build.Toolchain ||
			!slices.Equal(dependency.Build.Flags, expected.Build.Flags) {
			return fmt.Errorf("compiler-owned Surface v2 dependency %q pin mismatch", dependency.Name)
		}
	}
	return nil
}
