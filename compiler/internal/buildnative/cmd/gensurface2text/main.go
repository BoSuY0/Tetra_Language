package main

import (
	"bytes"
	"crypto/sha256"
	"debug/elf"
	"fmt"
	"go/format"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
)

const (
	harfBuzzArchive = "harfbuzz-14.2.0.tar.xz"
	harfBuzzSHA256  = "94017020f96d025bb66ae91574e4cf334bcad23e8175a8a40565b3721bc2eaff"
	freeTypeArchive = "freetype-2.14.3.tar.xz"
	freeTypeSHA256  = "36bc4f1cc413335368ee656c42afca65c5a3987e8768cc28cf11ba775e785a5f"
	stbImageArchive = "stb_image-31c1ad37456438565541f4919958214b6e762fb4.h"
	stbImageSHA256  = "594c2fe35d49488b4382dbfaec8f98366defca819d916ac95becf3e75f4200b3"
	webPArchive     = "libwebp-1.6.0.tar.gz"
	webPSHA256      = "656ef54cc863800c8a06de7785f703a42102a32654bc36cc8832f5c90f953561"
	bridgePath      = "native/surface_v2_text_linux_x64.c"
	assetBridgePath = "native/surface_v2_assets.c"
	shimPath        = "native/surface_v2_text_libc_linux_x64.c"
	modulesPath     = "native/surface_v2_freetype_modules.h"
	fontsPath       = "native/surface_v2_builtin_fonts.h"
	linkerPath      = "native/surface_v2_text_linux_x64.ld"
	outputPath      = "surface_v2_text_object_generated.go"
	assetOutputPath = "surface_v2_assets_object_generated.go"
)

var publicExports = []string{
	"__tetra_surface_v2_allocation_snapshot",
	"__tetra_surface_v2_raster_glyph",
	"__tetra_surface_v2_register_font_pack",
	"__tetra_surface_v2_register_font",
	"__tetra_surface_v2_release_font",
	"__tetra_surface_v2_shape_utf8",
}

var assetPublicExports = []string{
	"__tetra_surface_v2_asset_capabilities",
	"__tetra_surface_v2_asset_decode",
	"__tetra_surface_v2_asset_probe",
	"__tetra_surface_v2_asset_sha256",
}

func main() {
	for _, tool := range []struct{ name, version string }{
		{"clang", "clang version 22.1.5"},
		{"clang++", "clang version 22.1.5"},
		{"cmake", "cmake version 4.2.1"},
		{"ld", "GNU ld (GNU Binutils) 2.46.0"},
		{"tar", "tar (GNU tar) 1.35"},
	} {
		failIf(verifyToolVersion(tool.name, tool.version))
	}

	sourceCache := os.Getenv("TETRA_SURFACE2_SOURCES")
	if sourceCache == "" {
		cacheRoot, err := os.UserCacheDir()
		failIf(err)
		sourceCache = filepath.Join(cacheRoot, "tetra-surface2-sources")
	}
	harfBuzzTar := filepath.Join(sourceCache, harfBuzzArchive)
	freeTypeTar := filepath.Join(sourceCache, freeTypeArchive)
	stbImageHeader := filepath.Join(sourceCache, stbImageArchive)
	webPTar := filepath.Join(sourceCache, webPArchive)
	failIf(verifyFileHash(harfBuzzTar, harfBuzzSHA256))
	failIf(verifyFileHash(freeTypeTar, freeTypeSHA256))
	failIf(verifyFileHash(stbImageHeader, stbImageSHA256))
	failIf(verifyFileHash(webPTar, webPSHA256))

	workRoot, err := os.MkdirTemp(sourceCache, "linux-text-generate-")
	failIf(err)
	defer os.RemoveAll(workRoot)
	sourceRoot := filepath.Join(workRoot, "src")
	buildRoot := filepath.Join(workRoot, "build")
	failIf(os.MkdirAll(sourceRoot, 0o755))
	failIf(os.MkdirAll(buildRoot, 0o755))
	failIf(run("", "tar", "-xf", freeTypeTar, "-C", sourceRoot))
	failIf(run("", "tar", "-xf", harfBuzzTar, "-C", sourceRoot))
	webPSource := filepath.Join(sourceRoot, "libwebp-1.6.0")
	failIf(os.MkdirAll(webPSource, 0o755))
	failIf(run("", "tar", "-xf", webPTar, "-C", webPSource))
	stbRaw, err := os.ReadFile(stbImageHeader)
	failIf(err)
	failIf(os.WriteFile(filepath.Join(webPSource, "stb_image.h"), stbRaw, 0o644))

	commonC := "-Oz -ffunction-sections -fdata-sections -fno-pic -fno-stack-protector -fno-ident -fno-builtin -fno-unwind-tables -fno-asynchronous-unwind-tables"
	freetypeSource := filepath.Join(sourceRoot, "freetype-2.14.3")
	freetypeBuild := filepath.Join(buildRoot, "freetype")
	failIf(run("", "cmake",
		"-S", freetypeSource, "-B", freetypeBuild, "-G", "Unix Makefiles",
		"-DCMAKE_C_COMPILER=clang", "-DCMAKE_BUILD_TYPE=MinSizeRel",
		"-DBUILD_SHARED_LIBS=OFF", "-DPKG_CONFIG_EXECUTABLE=/bin/false",
		"-DFT_DISABLE_ZLIB=TRUE", "-DFT_DISABLE_BZIP2=TRUE", "-DFT_DISABLE_PNG=TRUE",
		"-DFT_DISABLE_HARFBUZZ=TRUE", "-DFT_DISABLE_BROTLI=TRUE",
		"-DCMAKE_POSITION_INDEPENDENT_CODE=OFF", "-DCMAKE_C_FLAGS="+commonC,
	))
	// Static archive member order and the partial-link symbol table are part of
	// the pinned artifact identity.  Keep archive assembly serial; compiling the
	// single HarfBuzz translation unit and the small FreeType bundle remains
	// bounded, while repeated generations become byte-reproducible.
	failIf(run("", "cmake", "--build", freetypeBuild, "--parallel", "1"))

	harfBuzzSource := filepath.Join(sourceRoot, "harfbuzz-14.2.0")
	harfBuzzBuild := filepath.Join(buildRoot, "harfbuzz")
	hbDefines := strings.Join([]string{
		"-DHB_NO_OPEN", "-DHB_NO_GETENV", "-DHB_NO_MMAP", "-DHB_NO_ATEXIT", "-DHB_NO_MT",
		"-DHB_NO_VAR", "-DHB_NO_DRAW", "-DHB_NO_COLOR", "-DHB_NO_MATH", "-DHB_NO_METRICS",
		"-DHB_NO_STYLE", "-DHB_NO_NAME", "-DHB_NO_BITMAP", "-DHB_NO_AAT", "-DHB_NO_LEGACY",
		"-DHB_NO_BUFFER_SERIALIZE", "-DHB_NO_BUFFER_VERIFY", "-DHB_NO_FACE_COLLECT_UNICODES",
		"-DHB_NO_SETLOCALE", "-DHB_NO_VERTICAL", "-DHB_NO_HINTING",
	}, " ")
	failIf(run("", "cmake",
		"-S", harfBuzzSource, "-B", harfBuzzBuild, "-G", "Unix Makefiles",
		"-DCMAKE_C_COMPILER=clang", "-DCMAKE_CXX_COMPILER=clang++", "-DCMAKE_BUILD_TYPE=MinSizeRel",
		"-DBUILD_SHARED_LIBS=OFF", "-DPKG_CONFIG_EXECUTABLE=/bin/false",
		"-DHB_BUILD_UTILS=OFF", "-DHB_BUILD_SUBSET=OFF", "-DHB_BUILD_RASTER=OFF",
		"-DHB_BUILD_VECTOR=OFF", "-DHB_BUILD_GPU=OFF", "-DHB_HAVE_CAIRO=OFF",
		"-DHB_HAVE_FREETYPE=OFF", "-DHB_HAVE_GRAPHITE2=OFF", "-DHB_HAVE_GLIB=OFF",
		"-DHB_HAVE_ICU=OFF", "-DHB_HAVE_GOBJECT=OFF", "-DHAVE_MMAP=FALSE",
		"-DHAVE_MPROTECT=FALSE", "-DHAVE_SYSCONF=FALSE", "-DHAVE_GETPAGESIZE=FALSE",
		"-DHAVE_ISATTY=FALSE", "-DCMAKE_POSITION_INDEPENDENT_CODE=OFF",
		"-DCMAKE_C_FLAGS="+commonC,
		"-DCMAKE_CXX_FLAGS="+commonC+" -fno-exceptions -fno-rtti "+hbDefines,
	))
	failIf(run("", "cmake", "--build", harfBuzzBuild, "--target", "harfbuzz", "--parallel", "1"))

	webPBuild := filepath.Join(buildRoot, "libwebp")
	failIf(run("", "cmake",
		"-S", webPSource, "-B", webPBuild, "-G", "Unix Makefiles",
		"-DCMAKE_C_COMPILER=clang", "-DCMAKE_BUILD_TYPE=MinSizeRel",
		"-DBUILD_SHARED_LIBS=OFF", "-DWEBP_USE_THREAD=OFF",
		"-DWEBP_BUILD_ANIM_UTILS=OFF", "-DWEBP_BUILD_CWEBP=OFF",
		"-DWEBP_BUILD_DWEBP=OFF", "-DWEBP_BUILD_GIF2WEBP=OFF",
		"-DWEBP_BUILD_IMG2WEBP=OFF", "-DWEBP_BUILD_VWEBP=OFF",
		"-DWEBP_BUILD_WEBPINFO=OFF", "-DWEBP_BUILD_WEBPMUX=OFF",
		"-DWEBP_BUILD_EXTRAS=OFF", "-DWEBP_BUILD_LIBWEBPMUX=OFF",
		"-DWEBP_ENABLE_SIMD=OFF", "-DCMAKE_POSITION_INDEPENDENT_CODE=OFF",
		"-DCMAKE_C_FLAGS="+commonC+" -DNDEBUG",
	))
	failIf(run("", "cmake", "--build", webPBuild, "--target", "webpdecoder", "--parallel", "1"))

	compileC := func(source, output string, extra ...string) {
		args := []string{"-std=c11", "-Oz", "-ffunction-sections", "-fdata-sections", "-fno-pic",
			"-fno-stack-protector", "-fno-asynchronous-unwind-tables", "-fno-unwind-tables",
			"-fno-ident", "-fno-builtin"}
		args = append(args, extra...)
		args = append(args, "-c", source, "-o", output)
		failIf(run("", "clang", args...))
	}
	bridgeObject := filepath.Join(buildRoot, "bridge.o")
	shimObject := filepath.Join(buildRoot, "libc-shim.o")
	ftInitObject := filepath.Join(buildRoot, "ftinit-min.o")
	includes := []string{"-I" + harfBuzzSource + "/src", "-I" + freetypeSource + "/include", "-I" + freetypeBuild + "/include"}
	compileC(bridgePath, bridgeObject, includes...)
	compileC(shimPath, shimObject)
	ftExtra := append([]string{"-DFT2_BUILD_LIBRARY", `-DFT_CONFIG_MODULES_H="surface_v2_freetype_modules.h"`, "-I" + filepath.Dir(modulesPath)}, includes[1:]...)
	compileC(filepath.Join(freetypeSource, "src/base/ftinit.c"), ftInitObject, ftExtra...)

	groupResolved := filepath.Join(buildRoot, "surface-v2-text-groups.o")
	merged := filepath.Join(buildRoot, "surface-v2-text-merged.o")
	linkArgs := []string{"-r", "-T", linkerPath, "--gc-sections"}
	for _, name := range publicExports {
		linkArgs = append(linkArgs, "--undefined="+name)
	}
	linkArgs = append(linkArgs, bridgeObject, shimObject, ftInitObject,
		filepath.Join(harfBuzzBuild, "libharfbuzz.a"), filepath.Join(freetypeBuild, "libfreetype.a"), "-o", groupResolved)
	failIf(run("", "ld", linkArgs...))
	mergeArgs := []string{"-r", "-T", linkerPath, "--gc-sections"}
	for _, name := range publicExports {
		mergeArgs = append(mergeArgs, "--undefined="+name)
	}
	mergeArgs = append(mergeArgs, groupResolved, "-o", merged)
	failIf(run("", "ld", mergeArgs...))
	generatedObject := filepath.Join(buildRoot, "surface-v2-text.o")
	rawObject, err := os.ReadFile(merged)
	failIf(err)
	allowedGlobals := make(map[string]struct{}, len(publicExports))
	for _, name := range publicExports {
		allowedGlobals[name] = struct{}{}
	}
	canonicalObject, err := canonicalizeELFRelocatable(rawObject, allowedGlobals)
	failIf(err)
	failIf(os.WriteFile(generatedObject, canonicalObject, 0o644))
	failIf(validateGeneratedObject(generatedObject, "text", publicExports))

	assetBridgeObject := filepath.Join(buildRoot, "assets-bridge.o")
	compileC(assetBridgePath, assetBridgeObject, "-DNDEBUG", "-I"+webPSource, "-I"+filepath.Join(webPSource, "src"))
	assetGroupResolved := filepath.Join(buildRoot, "surface-v2-assets-groups.o")
	assetMerged := filepath.Join(buildRoot, "surface-v2-assets-merged.o")
	assetLinkArgs := []string{"-r", "-T", linkerPath, "--gc-sections"}
	for _, name := range assetPublicExports {
		assetLinkArgs = append(assetLinkArgs, "--undefined="+name)
	}
	assetLinkArgs = append(assetLinkArgs, assetBridgeObject, shimObject,
		filepath.Join(webPBuild, "libwebpdecoder.a"), "-o", assetGroupResolved)
	failIf(run("", "ld", assetLinkArgs...))
	assetMergeArgs := []string{"-r", "-T", linkerPath, "--gc-sections"}
	for _, name := range assetPublicExports {
		assetMergeArgs = append(assetMergeArgs, "--undefined="+name)
	}
	assetMergeArgs = append(assetMergeArgs, assetGroupResolved, "-o", assetMerged)
	failIf(run("", "ld", assetMergeArgs...))
	assetRawObject, err := os.ReadFile(assetMerged)
	failIf(err)
	assetAllowedGlobals := make(map[string]struct{}, len(assetPublicExports))
	for _, name := range assetPublicExports {
		assetAllowedGlobals[name] = struct{}{}
	}
	assetCanonicalObject, err := canonicalizeELFRelocatable(assetRawObject, assetAllowedGlobals)
	failIf(err)
	generatedAssetObject := filepath.Join(buildRoot, "surface-v2-assets.o")
	failIf(os.WriteFile(generatedAssetObject, assetCanonicalObject, 0o644))
	failIf(validateGeneratedObject(generatedAssetObject, "asset", assetPublicExports))

	object, err := os.ReadFile(generatedObject)
	failIf(err)
	hashes := map[string][32]byte{}
	for _, path := range []string{bridgePath, shimPath, modulesPath, fontsPath, linkerPath} {
		raw, err := os.ReadFile(path)
		failIf(err)
		hashes[path] = sha256.Sum256(raw)
	}
	objectHash := sha256.Sum256(object)
	var out bytes.Buffer
	fmt.Fprintln(&out, "// Code generated by go generate; DO NOT EDIT.")
	fmt.Fprintln(&out, "package buildnative")
	fmt.Fprintln(&out)
	fmt.Fprintf(&out, "const compilerOwnedSurfaceV2TextSourceSHA256 = %q\n", fmt.Sprintf("%x", hashes[bridgePath]))
	fmt.Fprintf(&out, "const compilerOwnedSurfaceV2TextShimSHA256 = %q\n", fmt.Sprintf("%x", hashes[shimPath]))
	fmt.Fprintf(&out, "const compilerOwnedSurfaceV2TextModulesSHA256 = %q\n", fmt.Sprintf("%x", hashes[modulesPath]))
	fmt.Fprintf(&out, "const compilerOwnedSurfaceV2BuiltinFontsSHA256 = %q\n", fmt.Sprintf("%x", hashes[fontsPath]))
	fmt.Fprintf(&out, "const compilerOwnedSurfaceV2TextLinkerSHA256 = %q\n", fmt.Sprintf("%x", hashes[linkerPath]))
	fmt.Fprintf(&out, "const compilerOwnedSurfaceV2TextObjectSHA256 = %q\n\n", fmt.Sprintf("%x", objectHash))
	fmt.Fprintln(&out, "var embeddedSurfaceV2TextLinuxX64Object = []byte{")
	for index, value := range object {
		if index%12 == 0 {
			fmt.Fprint(&out, "\t")
		}
		fmt.Fprintf(&out, "0x%02x,", value)
		if index%12 == 11 || index == len(object)-1 {
			fmt.Fprintln(&out)
		} else {
			fmt.Fprint(&out, " ")
		}
	}
	fmt.Fprintln(&out, "}")
	formatted, err := format.Source(out.Bytes())
	failIf(err)
	failIf(os.WriteFile(outputPath, formatted, 0o644))

	assetObject, err := os.ReadFile(generatedAssetObject)
	failIf(err)
	assetBridgeRaw, err := os.ReadFile(assetBridgePath)
	failIf(err)
	assetBridgeHash := sha256.Sum256(assetBridgeRaw)
	assetObjectHash := sha256.Sum256(assetObject)
	var assetOut bytes.Buffer
	fmt.Fprintln(&assetOut, "// Code generated by go generate; DO NOT EDIT.")
	fmt.Fprintln(&assetOut, "package buildnative")
	fmt.Fprintln(&assetOut)
	fmt.Fprintf(&assetOut, "const compilerOwnedSurfaceV2AssetsSourceSHA256 = %q\n", fmt.Sprintf("%x", assetBridgeHash))
	fmt.Fprintf(&assetOut, "const compilerOwnedSurfaceV2AssetsSTBSHA256 = %q\n", stbImageSHA256)
	fmt.Fprintf(&assetOut, "const compilerOwnedSurfaceV2AssetsWebPSHA256 = %q\n", webPSHA256)
	fmt.Fprintf(&assetOut, "const compilerOwnedSurfaceV2AssetsObjectSHA256 = %q\n\n", fmt.Sprintf("%x", assetObjectHash))
	fmt.Fprintln(&assetOut, "var embeddedSurfaceV2AssetsLinuxX64Object = []byte{")
	for index, value := range assetObject {
		if index%12 == 0 {
			fmt.Fprint(&assetOut, "\t")
		}
		fmt.Fprintf(&assetOut, "0x%02x,", value)
		if index%12 == 11 || index == len(assetObject)-1 {
			fmt.Fprintln(&assetOut)
		} else {
			fmt.Fprint(&assetOut, " ")
		}
	}
	fmt.Fprintln(&assetOut, "}")
	assetFormatted, err := format.Source(assetOut.Bytes())
	failIf(err)
	failIf(os.WriteFile(assetOutputPath, assetFormatted, 0o644))
}

func verifyToolVersion(name, want string) error {
	out, err := exec.Command(name, "--version").CombinedOutput()
	if err != nil {
		return fmt.Errorf("%s --version: %w", name, err)
	}
	first := strings.SplitN(strings.TrimSpace(string(out)), "\n", 2)[0]
	if first != want {
		return fmt.Errorf("%s version = %q, want %q", name, first, want)
	}
	return nil
}

func verifyFileHash(path, want string) error {
	raw, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	got := fmt.Sprintf("%x", sha256.Sum256(raw))
	if got != want {
		return fmt.Errorf("SHA-256 %s = %s, want %s", path, got, want)
	}
	return nil
}

func validateGeneratedObject(path, label string, exports []string) error {
	file, err := elf.Open(path)
	if err != nil {
		return err
	}
	defer file.Close()
	symbols, err := file.Symbols()
	if err != nil {
		return err
	}
	var globals, undefined []string
	for _, symbol := range symbols {
		if symbol.Section == elf.SHN_UNDEF && symbol.Name != "" {
			undefined = append(undefined, symbol.Name)
		}
		if elf.ST_BIND(symbol.Info) == elf.STB_GLOBAL && symbol.Section != elf.SHN_UNDEF && symbol.Section != elf.SHN_ABS {
			globals = append(globals, symbol.Name)
		}
	}
	sort.Strings(globals)
	sort.Strings(undefined)
	if len(undefined) != 0 {
		return fmt.Errorf("generated static %s object undefined symbols: %v", label, undefined)
	}
	want := append([]string(nil), exports...)
	sort.Strings(want)
	if strings.Join(globals, "\n") != strings.Join(want, "\n") {
		return fmt.Errorf("generated static %s object globals = %v, want %v", label, globals, want)
	}
	return nil
}

func run(dir, name string, args ...string) error {
	command := exec.Command(name, args...)
	command.Dir = dir
	command.Stdout = os.Stdout
	command.Stderr = os.Stderr
	command.Env = append(os.Environ(), "LC_ALL=C", "SOURCE_DATE_EPOCH=0", "ZERO_AR_DATE=1")
	return command.Run()
}

func failIf(err error) {
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
