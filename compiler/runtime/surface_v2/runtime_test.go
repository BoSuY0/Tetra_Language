package surfacev2runtime

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"os"
	"testing"
)

type webTextInputPin struct {
	Path   string `json:"path"`
	SHA256 string `json:"sha256"`
}

type webTextDependencyPin struct {
	Name          string `json:"name"`
	Version       string `json:"version"`
	Source        string `json:"source"`
	SHA256        string `json:"sha256"`
	License       string `json:"license"`
	LicensePath   string `json:"license_path"`
	LicenseSHA256 string `json:"license_sha256"`
}

type webTextInputs struct {
	Schema   string `json:"schema"`
	ABI      string `json:"abi"`
	Target   string `json:"target"`
	Boundary struct {
		PointerOwnership string `json:"pointer_ownership"`
		BorrowDuration   string `json:"borrow_duration"`
		Callbacks        string `json:"callbacks"`
		Thread           string `json:"thread"`
		Bridge           string `json:"bridge"`
		AllocationLife   string `json:"allocation_lifecycle"`
		FontCacheLife    string `json:"font_cache_lifecycle"`
		RuntimeMemoryMax int    `json:"runtime_memory_max_bytes"`
		BridgeCopyBudget int    `json:"bridge_copy_budget_bytes"`
		FontCacheMax     int    `json:"font_cache_max_bytes"`
		FontRequestMax   int    `json:"font_request_max_bytes"`
		TextRequestMax   int    `json:"text_request_max_bytes"`
		OutputRequestMax int    `json:"output_request_max_bytes"`
	} `json:"boundary"`
	Toolchain struct {
		Clang   string `json:"clang"`
		CMake   string `json:"cmake"`
		Tar     string `json:"tar"`
		Target  string `json:"target"`
		Sysroot string `json:"sysroot"`
	} `json:"toolchain"`
	Generator    webTextInputPin        `json:"generator"`
	Bridge       webTextInputPin        `json:"bridge"`
	FontManifest webTextInputPin        `json:"font_manifest"`
	FontHeader   webTextInputPin        `json:"font_header"`
	AssetBridge  webTextInputPin        `json:"asset_bridge"`
	Artifact     webTextInputPin        `json:"artifact"`
	Dependencies []webTextDependencyPin `json:"dependencies"`
	Features     struct {
		HarfBuzzShape    bool   `json:"harfbuzz_shape"`
		FreeTypeRaster   bool   `json:"freetype_gray_raster"`
		FilesystemFonts  bool   `json:"filesystem_fonts"`
		FontCache        bool   `json:"font_cache"`
		BuiltinFontPacks bool   `json:"builtin_font_packs"`
		SHA256           bool   `json:"sha256"`
		PNGDecode        bool   `json:"png_decode"`
		JPEGDecode       bool   `json:"jpeg_decode"`
		WebPDecode       bool   `json:"webp_decode"`
		RuntimeCallbacks bool   `json:"runtime_callbacks"`
		LazyLoad         string `json:"lazy_load"`
	} `json:"features"`
}

func TestWebTextRuntimeProvenanceMatchesExactInputs(t *testing.T) {
	raw, err := os.ReadFile("web-text-inputs.json")
	if err != nil {
		t.Fatalf("read Web text provenance: %v", err)
	}
	var input webTextInputs
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&input); err != nil {
		t.Fatalf("decode Web text provenance: %v", err)
	}
	if input.Schema != "tetra.surface.web-text-inputs.v1" ||
		input.ABI != "tetra.surface.runtime.v2" || input.Target != "wasm32-web" {
		t.Fatalf("Web text provenance identity = %#v", input)
	}
	if input.Boundary.PointerOwnership != "caller-owned" || input.Boundary.BorrowDuration != "until-return" ||
		input.Boundary.Callbacks != "forbidden" || input.Boundary.Thread != "ui-thread-only" ||
		input.Boundary.Bridge != "bounded-copy-between-wasm-memories" ||
		input.Boundary.AllocationLife != "per-call-copy-freed-on-return;allocation-snapshot-copy-persistent-for-loader-lifetime" ||
		input.Boundary.FontCacheLife != "register-until-release-with-generation-handles" ||
		input.Boundary.RuntimeMemoryMax != 64*1024*1024 || input.Boundary.BridgeCopyBudget != 40*1024*1024 ||
		input.Boundary.FontCacheMax != 16*1024*1024 ||
		input.Boundary.FontRequestMax != 6*1024*1024 || input.Boundary.TextRequestMax != 1024*1024 ||
		input.Boundary.OutputRequestMax != 1024*1024 {
		t.Fatalf("Web text provenance boundary = %#v", input.Boundary)
	}
	if input.Toolchain.Clang != "22.1.5" || input.Toolchain.CMake != "4.2.1" || input.Toolchain.Tar != "1.35" ||
		input.Toolchain.Target != "wasm32-wasip1" || input.Toolchain.Sysroot != "/usr/share/wasi-sysroot" {
		t.Fatalf("Web text provenance toolchain = %#v", input.Toolchain)
	}
	for _, pin := range []webTextInputPin{input.Generator, input.Bridge, input.FontManifest, input.FontHeader, input.AssetBridge, input.Artifact} {
		assertPinnedFile(t, pin)
	}
	if input.Bridge.SHA256 != WebTextSourceSHA256 || input.AssetBridge.SHA256 != WebAssetSourceSHA256 || input.Artifact.SHA256 != WebTextWASMSHA256 {
		t.Fatalf("Web text generated pins do not match runtime constants")
	}
	if len(input.Dependencies) != 4 || input.Dependencies[0].Name != "HarfBuzz" ||
		input.Dependencies[0].Version != "14.2.0" || input.Dependencies[1].Name != "FreeType" ||
		input.Dependencies[1].Version != "2.14.3" || input.Dependencies[2].Name != "stb_image" ||
		input.Dependencies[3].Name != "libwebp" || input.Dependencies[3].Version != "1.6.0" {
		t.Fatalf("Web text dependency pins = %#v", input.Dependencies)
	}
	if input.Dependencies[0].Source != "https://github.com/harfbuzz/harfbuzz/releases/download/14.2.0/harfbuzz-14.2.0.tar.xz" ||
		input.Dependencies[0].SHA256 != "94017020f96d025bb66ae91574e4cf334bcad23e8175a8a40565b3721bc2eaff" ||
		input.Dependencies[0].License != "MIT" ||
		input.Dependencies[1].Source != "https://download.savannah.gnu.org/releases/freetype/freetype-2.14.3.tar.xz" ||
		input.Dependencies[1].SHA256 != "36bc4f1cc413335368ee656c42afca65c5a3987e8768cc28cf11ba775e785a5f" ||
		input.Dependencies[1].License != "FTL" ||
		input.Dependencies[2].SHA256 != "594c2fe35d49488b4382dbfaec8f98366defca819d916ac95becf3e75f4200b3" ||
		input.Dependencies[2].License != "MIT" ||
		input.Dependencies[3].SHA256 != "656ef54cc863800c8a06de7785f703a42102a32654bc36cc8832f5c90f953561" ||
		input.Dependencies[3].License != "BSD-3-Clause" {
		t.Fatalf("Web text dependency source pins = %#v", input.Dependencies)
	}
	for _, dependency := range input.Dependencies {
		assertPinnedFile(t, webTextInputPin{Path: dependency.LicensePath, SHA256: dependency.LicenseSHA256})
	}
	if !input.Features.HarfBuzzShape || !input.Features.FreeTypeRaster || input.Features.FilesystemFonts || !input.Features.FontCache || !input.Features.BuiltinFontPacks ||
		!input.Features.SHA256 || !input.Features.PNGDecode || !input.Features.JPEGDecode || !input.Features.WebPDecode ||
		input.Features.RuntimeCallbacks || input.Features.LazyLoad != "only-when-reachable-text-or-asset-abi-imported" {
		t.Fatalf("Web text provenance features = %#v", input.Features)
	}
}

func TestWebTextWASMReturnsIndependentCompilerOwnedBytes(t *testing.T) {
	first := WebTextWASM()
	second := WebTextWASM()
	if len(first) == 0 || !bytes.Equal(first, second) {
		t.Fatalf("Web text WASM is empty or nondeterministic")
	}
	first[0] ^= 0xff
	if bytes.Equal(first, WebTextWASM()) {
		t.Fatalf("caller mutated compiler-owned Web text WASM")
	}
}

func assertPinnedFile(t *testing.T, pin webTextInputPin) {
	t.Helper()
	raw, err := os.ReadFile(pin.Path)
	if err != nil {
		t.Fatalf("read pinned file %s: %v", pin.Path, err)
	}
	digest := sha256.Sum256(raw)
	if got := hex.EncodeToString(digest[:]); got != pin.SHA256 {
		t.Fatalf("SHA-256 %s = %s, want %s", pin.Path, got, pin.SHA256)
	}
}
