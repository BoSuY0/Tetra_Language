package buildnative

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"tetra_language/compiler/ir/format/tobj"
	selfhostrt "tetra_language/runtime/selfhost"
)

func TestLoadTrustedNativeBundleReadsVerifiedELFObjectAndArchive(t *testing.T) {
	cc, err := exec.LookPath("cc")
	if err != nil {
		t.Skip("cc is required for native object integration coverage")
	}
	ar, err := exec.LookPath("ar")
	if err != nil {
		t.Skip("ar is required for native archive integration coverage")
	}

	dir := t.TempDir()
	source := filepath.Join(dir, "surface_v2.c")
	object := filepath.Join(dir, "surface_v2.o")
	archive := filepath.Join(dir, "libsurface_v2.a")
	license := filepath.Join(dir, "LICENSE")
	sourceRaw := []byte(strings.Join([]string{
		"int __tetra_surface_v2_abi_version(void) { return 2; }",
		"int __tetra_surface_v2_text_capabilities(void) { return 0; }",
		"",
	}, "\n"))
	licenseRaw := []byte("Apache-2.0 test fixture\n")
	if err := os.WriteFile(source, sourceRaw, 0o644); err != nil {
		t.Fatalf("write C source: %v", err)
	}
	if err := os.WriteFile(license, licenseRaw, 0o644); err != nil {
		t.Fatalf("write license: %v", err)
	}
	cmd := exec.Command(
		cc,
		"-c",
		"-O2",
		"-ffreestanding",
		"-fno-pic",
		"-fno-stack-protector",
		"-o",
		object,
		source,
	)
	if output, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("compile trusted object: %v\n%s", err, output)
	}
	cmd = exec.Command(ar, "rcs", archive, object)
	if output, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("archive trusted object: %v\n%s", err, output)
	}

	for _, tc := range []struct {
		name         string
		kind         string
		artifactPath string
	}{
		{name: "elf object", kind: "elf-object", artifactPath: object},
		{name: "ar archive", kind: "ar-archive", artifactPath: archive},
	} {
		t.Run(tc.name, func(t *testing.T) {
			manifestPath := writeTrustedNativeManifest(
				t,
				dir,
				tc.kind,
				tc.artifactPath,
				source,
				license,
			)
			bundle, err := LoadTrustedNativeBundle(manifestPath, "linux-x64")
			if err != nil {
				t.Fatalf("LoadTrustedNativeBundle: %v", err)
			}
			if bundle.Manifest.ABI != "tetra.surface.runtime.v2" || len(bundle.Objects) != 1 {
				t.Fatalf("bundle = %+v, objects=%d", bundle.Manifest, len(bundle.Objects))
			}
			obj := bundle.Objects[0]
			if obj.Target != "linux-x64" || obj.Module == "" {
				t.Fatalf("native object identity = target %q module %q", obj.Target, obj.Module)
			}
			for _, want := range []string{
				"__tetra_surface_v2_abi_version",
				"__tetra_surface_v2_text_capabilities",
			} {
				if !nativeObjectHasSignature(obj, want, 0, 1) {
					t.Fatalf("native object missing %s(0)->1: %#v", want, obj.Symbols)
				}
			}
		})
	}
}

func TestLoadTrustedNativeBundleFailsClosedOnTrustBoundary(t *testing.T) {
	dir := t.TempDir()
	artifact := filepath.Join(dir, "bundle.o")
	license := filepath.Join(dir, "LICENSE")
	source := filepath.Join(dir, "source.c")
	for path, raw := range map[string][]byte{
		artifact: {0x7f, 'E', 'L', 'F'},
		license:  []byte("license\n"),
		source:   []byte("source\n"),
	} {
		if err := os.WriteFile(path, raw, 0o644); err != nil {
			t.Fatalf("write fixture: %v", err)
		}
	}
	manifestPath := writeTrustedNativeManifest(
		t,
		dir,
		"elf-object",
		artifact,
		source,
		license,
	)

	raw, err := os.ReadFile(manifestPath)
	if err != nil {
		t.Fatal(err)
	}
	var manifest map[string]any
	if err := json.Unmarshal(raw, &manifest); err != nil {
		t.Fatal(err)
	}
	manifest["boundary"].(map[string]any)["callbacks"] = "allowed"
	raw, err = json.Marshal(manifest)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(manifestPath, raw, 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := LoadTrustedNativeBundle(manifestPath, "linux-x64"); err == nil ||
		!strings.Contains(err.Error(), "callbacks") {
		t.Fatalf("boundary error = %v", err)
	}
}

func TestLoadTrustedNativeBundleRejectsUnallowlistedCodeAndFilesystemIndirection(t *testing.T) {
	cc, err := exec.LookPath("cc")
	if err != nil {
		t.Skip("cc is required for native object negative coverage")
	}
	for _, tc := range []struct {
		name       string
		sourceBody string
		want       string
	}{
		{
			name: "extra global function",
			sourceBody: strings.Join([]string{
				"int __tetra_surface_v2_abi_version(void) { return 2; }",
				"int __tetra_surface_v2_text_capabilities(void) { return 0; }",
				"int unallowlisted_export(void) { return 7; }",
				"",
			}, "\n"),
			want: "unallowlisted global function",
		},
		{
			name: "external call relocation",
			sourceBody: strings.Join([]string{
				"extern int forbidden_external(void);",
				"int __tetra_surface_v2_abi_version(void) { return forbidden_external(); }",
				"int __tetra_surface_v2_text_capabilities(void) { return 0; }",
				"",
			}, "\n"),
			want: "unresolved external relocation",
		},
		{
			name: "extra executable section",
			sourceBody: strings.Join([]string{
				"__asm__(\".section .evil,\\\"ax\\\",@progbits\\n.byte 0xc3\\n.previous\");",
				"int __tetra_surface_v2_abi_version(void) { return 2; }",
				"int __tetra_surface_v2_text_capabilities(void) { return 0; }",
				"",
			}, "\n"),
			want: "unsupported executable section",
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			source := filepath.Join(dir, "surface_v2.c")
			object := filepath.Join(dir, "surface_v2.o")
			license := filepath.Join(dir, "LICENSE")
			if err := os.WriteFile(source, []byte(tc.sourceBody), 0o644); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(license, []byte("Apache-2.0 fixture\n"), 0o644); err != nil {
				t.Fatal(err)
			}
			cmd := exec.Command(cc, "-c", "-O2", "-ffreestanding", "-fno-pic", "-fno-stack-protector", "-o", object, source)
			if output, err := cmd.CombinedOutput(); err != nil {
				t.Fatalf("compile negative fixture: %v\n%s", err, output)
			}
			manifestPath := writeTrustedNativeManifest(t, dir, "elf-object", object, source, license)
			if _, err := LoadTrustedNativeBundle(manifestPath, "linux-x64"); err == nil ||
				!strings.Contains(err.Error(), tc.want) {
				t.Fatalf("negative bundle error = %v, want %q", err, tc.want)
			}
		})
	}

	t.Run("symlink artifact", func(t *testing.T) {
		dir := t.TempDir()
		source := filepath.Join(dir, "surface_v2.c")
		object := filepath.Join(dir, "surface_v2.o")
		link := filepath.Join(dir, "surface_v2_link.o")
		license := filepath.Join(dir, "LICENSE")
		sourceRaw := []byte("int __tetra_surface_v2_abi_version(void){return 2;}\nint __tetra_surface_v2_text_capabilities(void){return 0;}\n")
		if err := os.WriteFile(source, sourceRaw, 0o644); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(license, []byte("Apache-2.0 fixture\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		cmd := exec.Command(cc, "-c", "-O2", "-ffreestanding", "-fno-pic", "-fno-stack-protector", "-o", object, source)
		if output, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("compile symlink fixture: %v\n%s", err, output)
		}
		if err := os.Symlink(filepath.Base(object), link); err != nil {
			t.Fatal(err)
		}
		manifestPath := writeTrustedNativeManifest(t, dir, "elf-object", link, source, license)
		if _, err := LoadTrustedNativeBundle(manifestPath, "linux-x64"); err == nil ||
			!strings.Contains(err.Error(), "symbolic link") {
			t.Fatalf("symlink artifact error = %v", err)
		}
	})
}

func TestReadCompilerOwnedELFObjectWithInternalLinksKeepsStaticClosure(t *testing.T) {
	cc, err := exec.LookPath("cc")
	if err != nil {
		t.Skip("cc is required for compiler-owned native object coverage")
	}
	dir := t.TempDir()
	source := filepath.Join(dir, "companion.c")
	objectPath := filepath.Join(dir, "companion.o")
	sourceRaw := []byte(strings.Join([]string{
		"extern unsigned long __tetra_exec_v1_dispatch(void);",
		"unsigned long __tetra_exec_surface_v1_submit(void) {",
		"  return __tetra_exec_v1_dispatch();",
		"}",
		"",
	}, "\n"))
	if err := os.WriteFile(source, sourceRaw, 0o644); err != nil {
		t.Fatal(err)
	}
	command := exec.Command(
		cc,
		"-c",
		"-O2",
		"-ffreestanding",
		"-fno-pic",
		"-fno-stack-protector",
		"-o",
		objectPath,
		source,
	)
	if output, err := command.CombinedOutput(); err != nil {
		t.Fatalf("compile compiler-owned fixture: %v\n%s", err, output)
	}
	raw, err := os.ReadFile(objectPath)
	if err != nil {
		t.Fatal(err)
	}
	signatures := map[string]TrustedNativeSymbol{
		"__tetra_exec_surface_v1_submit": {
			Name: "__tetra_exec_surface_v1_submit", ParamSlots: 0, ReturnSlots: 1,
		},
	}
	allowedGlobals := map[string]struct{}{
		"__tetra_exec_surface_v1_submit": {},
	}
	allowedInternal := map[string]struct{}{
		"__tetra_exec_v1_dispatch": {},
	}
	object, err := ReadCompilerOwnedELFObjectWithInternalLinksV1(
		raw,
		"surface-companion-test",
		"object",
		signatures,
		allowedGlobals,
		allowedInternal,
	)
	if err != nil {
		t.Fatalf("ReadCompilerOwnedELFObjectWithInternalLinksV1: %v", err)
	}
	found := false
	for _, relocation := range object.Relocs {
		if relocation.Name == "__tetra_exec_v1_dispatch" {
			if relocation.Kind != tobj.RelocCallRel32 {
				t.Fatalf("internal relocation kind = %d, want static call", relocation.Kind)
			}
			found = true
		}
	}
	if !found {
		t.Fatal("compiler-owned internal call was not preserved")
	}
	if _, err := ReadCompilerOwnedELFObjectWithInternalLinksV1(
		raw,
		"surface-companion-test",
		"object",
		signatures,
		allowedGlobals,
		nil,
	); err == nil || !strings.Contains(err.Error(), "unresolved external relocation") {
		t.Fatalf("unallowlisted internal target error = %v", err)
	}
}

func TestReadTrustedRegularFileRejectsOversizedInputBeforeAllocation(t *testing.T) {
	path := filepath.Join(t.TempDir(), "oversized.bin")
	if err := os.WriteFile(path, nil, 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Truncate(path, maxTrustedManifestBytes+1); err != nil {
		t.Fatal(err)
	}
	if _, err := readTrustedRegularFile(path, maxTrustedManifestBytes); err == nil ||
		!strings.Contains(err.Error(), "exceeds") {
		t.Fatalf("oversized regular-file error = %v", err)
	}
}

func TestLoadTrustedNativeBundleRequiresExactDependencySBOMBijection(t *testing.T) {
	dir := t.TempDir()
	artifact := filepath.Join(dir, "bundle.o")
	license := filepath.Join(dir, "LICENSE")
	source := filepath.Join(dir, "source.c")
	for path, raw := range map[string][]byte{
		artifact: {0x7f, 'E', 'L', 'F'},
		license:  []byte("license\n"),
		source:   []byte("source\n"),
	} {
		if err := os.WriteFile(path, raw, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	manifestPath := writeTrustedNativeManifest(t, dir, "elf-object", artifact, source, license)
	raw, err := os.ReadFile(manifestPath)
	if err != nil {
		t.Fatal(err)
	}
	var manifest map[string]any
	if err := json.Unmarshal(raw, &manifest); err != nil {
		t.Fatal(err)
	}
	sbom := manifest["sbom"].(map[string]any)
	sbom["components"] = append(sbom["components"].([]any), map[string]any{
		"name": "untracked", "version": "1", "sha256": strings.Repeat("0", 64), "license": "NOASSERTION",
	})
	raw, err = json.Marshal(manifest)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(manifestPath, raw, 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := LoadTrustedNativeBundle(manifestPath, "linux-x64"); err == nil ||
		!strings.Contains(err.Error(), "exactly match") {
		t.Fatalf("dependency/SBOM bijection error = %v", err)
	}
}

func TestReadTrustedARArchiveRejectsInvalidOddMemberPadding(t *testing.T) {
	header := bytes.Repeat([]byte{' '}, 60)
	copy(header[:16], []byte("fixture.o/"))
	copy(header[48:58], []byte("1         "))
	copy(header[58:60], []byte("`\n"))
	raw := append([]byte("!<arch>\n"), header...)
	raw = append(raw, 'x', 'X')
	if _, err := readTrustedARArchive(raw); err == nil || !strings.Contains(err.Error(), "padding") {
		t.Fatalf("invalid ar padding error = %v", err)
	}
}

func TestSurfaceV2TrustedNativeInputsPinBuildLicenseAndSBOM(t *testing.T) {
	path := filepath.Join("..", "..", "runtime", "surface_v2", "trusted-native-inputs.json")
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read checked-in trusted native inputs: %v", err)
	}
	var input struct {
		Schema       string                 `json:"schema"`
		ABI          string                 `json:"abi"`
		BuildProfile TrustedNativeBuildSpec `json:"build_profile"`
		Boundary     TrustedNativeBoundary  `json:"boundary"`
		License      struct {
			Path   string `json:"path"`
			SHA256 string `json:"sha256"`
		} `json:"license"`
		Source struct {
			Path   string `json:"path"`
			SHA256 string `json:"sha256"`
		} `json:"source"`
		TextBridge struct {
			Path   string `json:"path"`
			SHA256 string `json:"sha256"`
		} `json:"text_bridge"`
		FontManifest struct {
			Path   string `json:"path"`
			SHA256 string `json:"sha256"`
		} `json:"font_manifest"`
		FontHeader struct {
			Path   string `json:"path"`
			SHA256 string `json:"sha256"`
		} `json:"font_header"`
		TextObject  string `json:"text_object_sha256"`
		AssetBridge struct {
			Path   string `json:"path"`
			SHA256 string `json:"sha256"`
		} `json:"asset_bridge"`
		AssetObject  string                    `json:"asset_object_sha256"`
		Dependencies []TrustedNativeDependency `json:"dependencies"`
		Excluded     []struct {
			Name   string `json:"name"`
			Status string `json:"status"`
		} `json:"excluded"`
		SBOM TrustedNativeSBOM `json:"sbom"`
	}
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&input); err != nil {
		t.Fatalf("decode checked-in trusted native inputs: %v", err)
	}
	if input.Schema != "tetra.surface.trusted-native-inputs.v1" ||
		input.ABI != "tetra.surface.runtime.v2" {
		t.Fatalf("checked-in trusted native identity = schema %q ABI %q", input.Schema, input.ABI)
	}
	if input.BuildProfile.Toolchain != "hermetic-static-linux-x64" || len(input.BuildProfile.Flags) == 0 {
		t.Fatalf("checked-in native build profile is not pinned: %+v", input.BuildProfile)
	}
	if input.Boundary != (TrustedNativeBoundary{
		PointerOwnership: "caller-owned",
		BorrowDuration:   "until-return",
		Callbacks:        "forbidden",
		Thread:           "ui-thread-only",
	}) {
		t.Fatalf("checked-in native boundary = %+v", input.Boundary)
	}
	for label, file := range map[string]struct {
		path string
		hash string
	}{
		"license": {
			path: filepath.Join("..", "..", "..", filepath.FromSlash(input.License.Path)),
			hash: input.License.SHA256,
		},
		"source": {
			// The pinned policy still uses the logical selfhostrt/ prefix.
			path: filepath.Join("..", "..", "..", "runtime", "selfhost",
				filepath.Base(input.Source.Path)),
			hash: input.Source.SHA256,
		},
		"text bridge": {
			path: filepath.Join("..", "..", filepath.FromSlash(input.TextBridge.Path)),
			hash: input.TextBridge.SHA256,
		},
		"font manifest": {
			path: filepath.Join("..", "..", "..", filepath.FromSlash(input.FontManifest.Path)),
			hash: input.FontManifest.SHA256,
		},
		"font header": {
			path: filepath.Join("..", "..", filepath.FromSlash(input.FontHeader.Path)),
			hash: input.FontHeader.SHA256,
		},
		"asset bridge": {
			path: filepath.Join("..", "..", filepath.FromSlash(input.AssetBridge.Path)),
			hash: input.AssetBridge.SHA256,
		},
	} {
		fileRaw, err := os.ReadFile(file.path)
		if err != nil {
			t.Fatalf("read pinned %s: %v", label, err)
		}
		if got := sha256Hex(fileRaw); got != file.hash {
			t.Fatalf("pinned %s hash = %s, want %s", label, file.hash, got)
		}
	}
	if input.TextObject != compilerOwnedSurfaceV2TextObjectSHA256 {
		t.Fatalf("text object pin = %q, want generated object hash", input.TextObject)
	}
	if input.AssetObject != compilerOwnedSurfaceV2AssetsObjectSHA256 {
		t.Fatalf("asset object pin = %q, want generated object hash", input.AssetObject)
	}
	if len(input.Dependencies) != 4 || len(input.SBOM.Components) != 4 {
		t.Fatalf("linked dependencies=%d SBOM components=%d, want 4/4", len(input.Dependencies), len(input.SBOM.Components))
	}
	for _, dependency := range input.Dependencies {
		licensePath := filepath.Join("..", "..", "runtime", "surface_v2", filepath.FromSlash(dependency.LicensePath))
		licenseRaw, err := os.ReadFile(licensePath)
		if err != nil {
			t.Fatalf("read %s license: %v", dependency.Name, err)
		}
		if got := sha256Hex(licenseRaw); got != dependency.LicenseSHA256 {
			t.Fatalf("%s license hash = %s, want %s", dependency.Name, got, dependency.LicenseSHA256)
		}
	}
	sourceRaw := selfhostrt.SurfaceV2LinuxX64()
	if err := ValidateCompilerOwnedSurfaceV2Inputs(raw, sourceRaw); err != nil {
		t.Fatalf("validate compiler-owned Surface v2 inputs: %v", err)
	}
	mutatedPolicy := append([]byte(nil), raw...)
	mutatedPolicy[len(mutatedPolicy)-2] ^= 1
	if err := ValidateCompilerOwnedSurfaceV2Inputs(mutatedPolicy, sourceRaw); err == nil ||
		!strings.Contains(err.Error(), "policy sha256 mismatch") {
		t.Fatalf("mutated compiler-owned policy error = %v", err)
	}
	if len(input.Excluded) != 0 {
		t.Fatalf("linked Surface v2 dependencies must not remain excluded: %#v", input.Excluded)
	}
}

func writeTrustedNativeManifest(
	t *testing.T,
	dir string,
	kind string,
	artifactPath string,
	sourcePath string,
	licensePath string,
) string {
	t.Helper()
	artifactRaw, err := os.ReadFile(artifactPath)
	if err != nil {
		t.Fatal(err)
	}
	sourceRaw, err := os.ReadFile(sourcePath)
	if err != nil {
		t.Fatal(err)
	}
	licenseRaw, err := os.ReadFile(licensePath)
	if err != nil {
		t.Fatal(err)
	}
	manifest := map[string]any{
		"schema": "tetra.trusted-native-runtime.v1",
		"id":     "surface-v2-test",
		"target": "linux-x64",
		"abi":    "tetra.surface.runtime.v2",
		"artifact": map[string]any{
			"kind":   kind,
			"path":   filepath.Base(artifactPath),
			"sha256": sha256Hex(artifactRaw),
		},
		"boundary": map[string]any{
			"pointer_ownership": "caller-owned",
			"borrow_duration":   "until-return",
			"callbacks":         "forbidden",
			"thread":            "ui-thread-only",
		},
		"symbols": []map[string]any{
			{"name": "__tetra_surface_v2_abi_version", "param_slots": 0, "return_slots": 1},
			{"name": "__tetra_surface_v2_text_capabilities", "param_slots": 0, "return_slots": 1},
		},
		"dependencies": []map[string]any{{
			"name":           "surface-v2-test",
			"version":        "1.0.0",
			"source_path":    filepath.Base(sourcePath),
			"source_sha256":  sha256Hex(sourceRaw),
			"license":        "Apache-2.0",
			"license_path":   filepath.Base(licensePath),
			"license_sha256": sha256Hex(licenseRaw),
			"build": map[string]any{
				"toolchain": "cc",
				"flags": []string{
					"-O2",
					"-ffreestanding",
					"-fno-pic",
					"-fno-stack-protector",
				},
			},
		}},
		"sbom": map[string]any{
			"format":    "spdx-2.3-json-input",
			"namespace": "https://tetra.dev/sbom/surface-v2-test/1.0.0",
			"components": []map[string]any{{
				"name":    "surface-v2-test",
				"version": "1.0.0",
				"sha256":  sha256Hex(sourceRaw),
				"license": "Apache-2.0",
			}},
		},
	}
	raw, err := json.MarshalIndent(manifest, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, "trusted-native-"+strings.ReplaceAll(kind, "-", "_")+".json")
	if err := os.WriteFile(path, append(raw, '\n'), 0o644); err != nil {
		t.Fatal(err)
	}
	return path
}

func nativeObjectHasSignature(obj *tobj.Object, name string, params int, returns int) bool {
	for _, symbol := range obj.Symbols {
		if symbol.Name == name && symbol.HasSignature && symbol.ParamSlots == params &&
			symbol.ReturnSlots == returns {
			return true
		}
	}
	return false
}

func sha256Hex(raw []byte) string {
	sum := sha256.Sum256(raw)
	return hex.EncodeToString(sum[:])
}
