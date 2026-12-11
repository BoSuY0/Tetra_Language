package main

import (
	"crypto/sha256"
	"fmt"
	"go/format"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

const (
	harfBuzzArchive    = "harfbuzz-14.2.0.tar.xz"
	harfBuzzSHA256     = "94017020f96d025bb66ae91574e4cf334bcad23e8175a8a40565b3721bc2eaff"
	freeTypeArchive    = "freetype-2.14.3.tar.xz"
	freeTypeSHA256     = "36bc4f1cc413335368ee656c42afca65c5a3987e8768cc28cf11ba775e785a5f"
	stbImageArchive    = "stb_image-31c1ad37456438565541f4919958214b6e762fb4.h"
	stbImageSHA256     = "594c2fe35d49488b4382dbfaec8f98366defca819d916ac95becf3e75f4200b3"
	webPArchive        = "libwebp-1.6.0.tar.gz"
	webPSHA256         = "656ef54cc863800c8a06de7785f703a42102a32654bc36cc8832f5c90f953561"
	packagePath        = "../../../packages/tetra-surface/"
	bridgePath         = packagePath + "web/native/surface_v2_text_web.c"
	assetBridgePath    = packagePath + "native/surface_v2_assets.c"
	wasmPath           = packagePath + "web/surface_v2_text_web.wasm"
	metadataPath       = "runtime_generated.go"
	defaultWASISysroot = "/usr/share/wasi-sysroot"
)

func main() {
	verifyToolVersion("clang", "clang version 22.1.5")
	verifyToolVersion("clang++", "clang version 22.1.5")
	verifyToolVersion("cmake", "cmake version 4.2.1")
	verifyToolVersion("tar", "tar (GNU tar) 1.35")
	wasiSysroot := os.Getenv("TETRA_SURFACE2_WASI_SYSROOT")
	if wasiSysroot == "" {
		wasiSysroot = defaultWASISysroot
	}
	if info, err := os.Stat(wasiSysroot); err != nil || !info.IsDir() {
		fail(fmt.Errorf("Surface v2 Web text generator requires WASI sysroot %s", wasiSysroot))
	}

	sourceCache := os.Getenv("TETRA_SURFACE2_SOURCES")
	if sourceCache == "" {
		cacheRoot, err := os.UserCacheDir()
		failIf(err)
		sourceCache = filepath.Join(cacheRoot, "tetra-surface2-sources")
	}
	harfbuzzTar := filepath.Join(sourceCache, harfBuzzArchive)
	freetypeTar := filepath.Join(sourceCache, freeTypeArchive)
	stbImageHeader := filepath.Join(sourceCache, stbImageArchive)
	webPTar := filepath.Join(sourceCache, webPArchive)
	verifyFileHash(harfbuzzTar, harfBuzzSHA256)
	verifyFileHash(freetypeTar, freeTypeSHA256)
	verifyFileHash(stbImageHeader, stbImageSHA256)
	verifyFileHash(webPTar, webPSHA256)

	workRoot, err := os.MkdirTemp(sourceCache, "web-text-generate-")
	failIf(err)
	defer os.RemoveAll(workRoot)
	sourceRoot := filepath.Join(workRoot, "src")
	buildRoot := filepath.Join(workRoot, "build")
	failIf(os.MkdirAll(sourceRoot, 0o755))
	failIf(os.MkdirAll(buildRoot, 0o755))
	run("", "tar", "-xf", freetypeTar, "-C", sourceRoot)
	run("", "tar", "-xf", harfbuzzTar, "-C", sourceRoot)
	webPSource := filepath.Join(sourceRoot, "libwebp-1.6.0")
	failIf(os.MkdirAll(webPSource, 0o755))
	run("", "tar", "-xf", webPTar, "-C", webPSource)
	stbRaw, err := os.ReadFile(stbImageHeader)
	failIf(err)
	failIf(os.WriteFile(filepath.Join(webPSource, "stb_image.h"), stbRaw, 0o644))

	freetypeSource := filepath.Join(sourceRoot, "freetype-2.14.3")
	freetypeBuild := filepath.Join(buildRoot, "freetype")
	run("", "cmake",
		"-S", freetypeSource, "-B", freetypeBuild,
		"-DCMAKE_SYSTEM_NAME=Generic",
		"-DCMAKE_C_COMPILER=clang",
		"-DCMAKE_C_COMPILER_TARGET=wasm32-wasip1",
		"-DCMAKE_SYSROOT="+wasiSysroot,
		"-DCMAKE_BUILD_TYPE=MinSizeRel",
		"-DCMAKE_TRY_COMPILE_TARGET_TYPE=STATIC_LIBRARY",
		"-DBUILD_SHARED_LIBS=OFF",
		"-DFT_DISABLE_ZLIB=TRUE", "-DFT_DISABLE_BZIP2=TRUE", "-DFT_DISABLE_PNG=TRUE",
		"-DFT_DISABLE_HARFBUZZ=TRUE", "-DFT_DISABLE_BROTLI=TRUE",
		"-DCMAKE_POSITION_INDEPENDENT_CODE=OFF",
		"-DCMAKE_C_FLAGS=-Oz -ffunction-sections -fdata-sections -fno-ident -fno-unwind-tables -fno-asynchronous-unwind-tables -mllvm -wasm-enable-sjlj",
	)
	run("", "cmake", "--build", freetypeBuild, "--parallel", "4")

	harfbuzzSource := filepath.Join(sourceRoot, "harfbuzz-14.2.0")
	harfbuzzBuild := filepath.Join(buildRoot, "harfbuzz")
	run("", "cmake",
		"-S", harfbuzzSource, "-B", harfbuzzBuild,
		"-DCMAKE_SYSTEM_NAME=Generic",
		"-DCMAKE_C_COMPILER=clang", "-DCMAKE_CXX_COMPILER=clang++",
		"-DCMAKE_C_COMPILER_TARGET=wasm32-wasip1", "-DCMAKE_CXX_COMPILER_TARGET=wasm32-wasip1",
		"-DCMAKE_SYSROOT="+wasiSysroot,
		"-DCMAKE_BUILD_TYPE=MinSizeRel",
		"-DCMAKE_TRY_COMPILE_TARGET_TYPE=STATIC_LIBRARY",
		"-DBUILD_SHARED_LIBS=OFF", "-DHB_BUILD_UTILS=OFF", "-DHB_BUILD_SUBSET=OFF",
		"-DHB_BUILD_RASTER=OFF", "-DHB_BUILD_VECTOR=OFF", "-DHB_BUILD_GPU=OFF",
		"-DHB_HAVE_CAIRO=OFF", "-DHB_HAVE_FREETYPE=OFF", "-DHB_HAVE_GRAPHITE2=OFF",
		"-DHB_HAVE_GLIB=OFF", "-DHB_HAVE_ICU=OFF", "-DHB_HAVE_GOBJECT=OFF",
		"-DHAVE_MMAP=FALSE", "-DHAVE_MPROTECT=FALSE", "-DHAVE_SYSCONF=FALSE",
		"-DHAVE_GETPAGESIZE=FALSE", "-DHAVE_ISATTY=FALSE",
		"-DCMAKE_POSITION_INDEPENDENT_CODE=OFF",
		"-DCMAKE_C_FLAGS=-Oz -ffunction-sections -fdata-sections -fno-ident -fno-unwind-tables -fno-asynchronous-unwind-tables",
		"-DCMAKE_CXX_FLAGS=-Oz -ffunction-sections -fdata-sections -fno-ident -fno-exceptions -fno-rtti -fno-unwind-tables -fno-asynchronous-unwind-tables -DHB_NO_OPEN -DHB_NO_GETENV -DHB_NO_MMAP -DHB_NO_ATEXIT -DHB_NO_MT",
	)
	run("", "cmake", "--build", harfbuzzBuild, "--target", "harfbuzz", "--parallel", "4")

	webPBuild := filepath.Join(buildRoot, "libwebp")
	run("", "cmake",
		"-S", webPSource, "-B", webPBuild,
		"-DCMAKE_SYSTEM_NAME=Generic", "-DCMAKE_C_COMPILER=clang",
		"-DCMAKE_C_COMPILER_TARGET=wasm32-wasip1", "-DCMAKE_SYSROOT="+wasiSysroot,
		"-DCMAKE_BUILD_TYPE=MinSizeRel", "-DCMAKE_TRY_COMPILE_TARGET_TYPE=STATIC_LIBRARY",
		"-DBUILD_SHARED_LIBS=OFF", "-DWEBP_USE_THREAD=OFF", "-DWEBP_ENABLE_SIMD=OFF",
		"-DWEBP_BUILD_ANIM_UTILS=OFF", "-DWEBP_BUILD_CWEBP=OFF", "-DWEBP_BUILD_DWEBP=OFF",
		"-DWEBP_BUILD_GIF2WEBP=OFF", "-DWEBP_BUILD_IMG2WEBP=OFF", "-DWEBP_BUILD_VWEBP=OFF",
		"-DWEBP_BUILD_WEBPINFO=OFF", "-DWEBP_BUILD_WEBPMUX=OFF", "-DWEBP_BUILD_EXTRAS=OFF",
		"-DWEBP_BUILD_LIBWEBPMUX=OFF", "-DCMAKE_POSITION_INDEPENDENT_CODE=OFF",
		"-DCMAKE_C_FLAGS=-Oz -ffunction-sections -fdata-sections -fno-ident -fno-unwind-tables -fno-asynchronous-unwind-tables -DNDEBUG",
	)
	run("", "cmake", "--build", webPBuild, "--target", "webpdecoder", "--parallel", "4")

	bridgeObject := filepath.Join(buildRoot, "surface_v2_text_web.o")
	run("", "clang",
		"--target=wasm32-wasip1", "--sysroot="+wasiSysroot, "-std=c11", "-Oz",
		"-ffunction-sections", "-fdata-sections", "-fno-ident", "-fno-unwind-tables",
		"-fno-asynchronous-unwind-tables", "-mllvm", "-wasm-enable-sjlj",
		"-I"+filepath.Join(harfbuzzSource, "src"),
		"-I"+filepath.Join(freetypeSource, "include"),
		"-I"+filepath.Join(freetypeBuild, "include"),
		"-I"+packagePath+"native",
		"-c", bridgePath, "-o", bridgeObject,
	)
	assetBridgeObject := filepath.Join(buildRoot, "surface_v2_assets_web.o")
	run("", "clang",
		"--target=wasm32-wasip1", "--sysroot="+wasiSysroot, "-std=c11", "-Oz", "-DNDEBUG",
		"-ffunction-sections", "-fdata-sections", "-fno-ident", "-fno-unwind-tables",
		"-fno-asynchronous-unwind-tables", "-I"+webPSource, "-I"+filepath.Join(webPSource, "src"),
		"-c", assetBridgePath, "-o", assetBridgeObject,
	)
	generatedWASM := filepath.Join(buildRoot, "surface_v2_text_web.wasm")
	run("", "clang++",
		"--target=wasm32-wasip1", "--sysroot="+wasiSysroot, "-Oz", "-nostartfiles",
		"-Wl,--no-entry", "-Wl,--export-memory",
		"-Wl,--export=__tetra_surface_v2_text_capabilities",
		"-Wl,--export=__tetra_surface_v2_allocation_snapshot",
		"-Wl,--export=__tetra_surface_v2_text_alloc",
		"-Wl,--export=__tetra_surface_v2_text_free",
		"-Wl,--export=__tetra_surface_v2_register_font_pack",
		"-Wl,--export=__tetra_surface_v2_register_font",
		"-Wl,--export=__tetra_surface_v2_release_font",
		"-Wl,--export=__tetra_surface_v2_shape_utf8",
		"-Wl,--export=__tetra_surface_v2_raster_glyph",
		"-Wl,--export=__tetra_surface_v2_asset_capabilities",
		"-Wl,--export=__tetra_surface_v2_asset_sha256",
		"-Wl,--export=__tetra_surface_v2_asset_probe",
		"-Wl,--export=__tetra_surface_v2_asset_decode",
		"-Wl,--max-memory=67108864",
		"-Wl,--wrap=malloc", "-Wl,--wrap=calloc", "-Wl,--wrap=realloc", "-Wl,--wrap=free",
		"-Wl,--gc-sections", "-Wl,--strip-all",
		bridgeObject,
		assetBridgeObject,
		filepath.Join(harfbuzzBuild, "libharfbuzz.a"),
		filepath.Join(freetypeBuild, "libfreetype.a"),
		filepath.Join(webPBuild, "libwebpdecoder.a"),
		"-lsetjmp", "-o", generatedWASM,
	)

	bridge, err := os.ReadFile(bridgePath)
	failIf(err)
	wasm, err := os.ReadFile(generatedWASM)
	failIf(err)
	bridgeHash := sha256.Sum256(bridge)
	assetBridge, err := os.ReadFile(assetBridgePath)
	failIf(err)
	assetBridgeHash := sha256.Sum256(assetBridge)
	wasmHash := sha256.Sum256(wasm)
	failIf(os.WriteFile(wasmPath, wasm, 0o644))
	generated := fmt.Sprintf(`// Code generated by go generate; DO NOT EDIT.

package surfacev2runtime

const (
	WebTextSourceSHA256 = %q
	WebAssetSourceSHA256 = %q
	WebTextWASMSHA256   = %q
)
`, fmt.Sprintf("%x", bridgeHash), fmt.Sprintf("%x", assetBridgeHash), fmt.Sprintf("%x", wasmHash))
	formatted, err := format.Source([]byte(generated))
	failIf(err)
	failIf(os.WriteFile(metadataPath, formatted, 0o644))
}

func verifyToolVersion(name, wantFirstLine string) {
	out, err := exec.Command(name, "--version").CombinedOutput()
	failIf(err)
	first := strings.SplitN(strings.TrimSpace(string(out)), "\n", 2)[0]
	if first != wantFirstLine {
		fail(fmt.Errorf("%s version = %q, want %q", name, first, wantFirstLine))
	}
}

func verifyFileHash(path, want string) {
	raw, err := os.ReadFile(path)
	failIf(err)
	got := fmt.Sprintf("%x", sha256.Sum256(raw))
	if got != want {
		fail(fmt.Errorf("SHA-256 %s = %s, want %s", path, got, want))
	}
}

func run(dir, name string, args ...string) {
	command := exec.Command(name, args...)
	command.Dir = dir
	command.Stdout = os.Stdout
	command.Stderr = os.Stderr
	command.Env = append(os.Environ(), "LC_ALL=C", "SOURCE_DATE_EPOCH=0", "ZERO_AR_DATE=1")
	failIf(command.Run())
}

func failIf(err error) {
	if err != nil {
		fail(err)
	}
}

func fail(err error) {
	fmt.Fprintln(os.Stderr, err)
	os.Exit(1)
}
