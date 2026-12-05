package runtimeobjecttrustgen

import (
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"tetra_language/compiler/internal/runtimeobjecttrust"
)

func TestStandaloneStaticV2ClosureBindsActualWorkspaceAndDecoderSource(t *testing.T) {
	root := repositoryRootForGeneratorTest(t)
	standaloneStaticSourceViewTestV2(t, root)
	closure, err := CollectStandaloneStaticClosureV2(root)
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]bool{
		"repo/compiler/cmd/generate-runtime-object-trust-standalone-static-v2-internal/main.go": false,
		"repo/scripts/dev/generate-runtime-object-trust-standalone-static-v2.sh":                false,
		"repo/compiler/runtimeobjecttrustgen/standalone_static_v2.go":                           false,
		"repo/compiler/internal/buildruntime/trustedunits/memrt_provider_pc_rewrite_v2.go":      false,
		"repo/compiler/internal/linker/linkcore/p68_final_rx_static_v3.go":                      false,
		"repo/compiler/compiler_facade.go":                                                      false,
		"repo/compiler/internal/buildnative/runtime_trust_source_bound_v1.go":                   false,
		"repo/cli/cmd/tetra/tetra_core.go":                                                      false,
		"repo/compiler/cmd/validate-standalone-static-host-v2/main.go":                          false,
		"module/golang.org/x/arch@v0.31.0/x86/x86asm/inst.go":                                   false,
		"module/golang.org/x/arch@v0.31.0/go.mod":                                               false,
		"repo/go.work":         false,
		"repo/go.work.sum":     false,
		"repo/compiler/go.mod": false,
		"repo/compiler/go.sum": false,
		"repo/tools/go.mod":    false,
	}
	for _, set := range [][]SourceRecordV1{
		closure.ProducerRecords,
		closure.LinkerRecords,
		closure.ModuleRecords,
	} {
		for _, record := range set {
			if record.Path == "repo/scripts/dev/bootstrap-standalone-static-v2.sh" {
				t.Fatal("host pair-pinning script creates a digest cycle in the V2 preimage")
			}
			if _, ok := want[record.Path]; ok {
				want[record.Path] = true
			}
		}
	}
	for name, found := range want {
		if !found {
			t.Errorf("closure omitted %s", name)
		}
	}
	embeddedObjects := map[string]bool{
		"surface_host_v2_linux_x64.o":   false,
		"surface_v2_assets_linux_x64.o": false,
		"surface_v2_text_linux_x64.o":   false,
		"surface_v2_vulkan_linux_x64.o": false,
	}
	for _, record := range closure.LinkerRecords {
		const prefix = "repo/compiler/internal/buildnative/embedded/"
		name, ok := strings.CutPrefix(record.Path, prefix)
		if _, expected := embeddedObjects[name]; ok && expected {
			embeddedObjects[name] = record.Kind == 3 && record.Bytes > 0 &&
				record.Digest != ([32]byte{})
		}
	}
	for name, found := range embeddedObjects {
		if !found {
			t.Errorf("linker closure omitted embedded object %s", name)
		}
	}
	if closure.BuildRecord.Digest == ([32]byte{}) || len(closure.ModuleRecords) < 100 {
		t.Fatal("module graph or build settings were not captured")
	}
	changedSource := append([]SourceRecordV1(nil), closure.ProducerRecords...)
	for index := range changedSource {
		if strings.HasPrefix(changedSource[index].Path, "module/golang.org/x/arch@v0.31.0/x86/x86asm/") {
			changedSource[index].Digest[0] ^= 1
			break
		}
	}
	if err := standaloneStaticCheckDecoderV2(changedSource); err == nil {
		t.Fatal("changed actual decoder source bytes were accepted")
	}
	var externalMetadata []SourceRecordV1
	historicalNames := make(map[string]bool, len(standaloneStaticHistoricalModuleGoModsV2))
	for _, id := range standaloneStaticHistoricalModuleGoModsV2 {
		historicalNames[id] = true
	}
	for _, record := range closure.ModuleRecords {
		if strings.HasPrefix(record.Path, "module/") && !historicalNames[record.Path] {
			externalMetadata = append(externalMetadata, record)
		}
	}
	if err := standaloneStaticRequireRecordPinV2(
		externalMetadata,
		165,
		standaloneStaticModuleFilesSHA256V2,
	); err != nil {
		t.Fatal(err)
	}
	externalMetadata[0].Digest[0] ^= 1
	if err := standaloneStaticRequireRecordPinV2(
		externalMetadata,
		165,
		standaloneStaticModuleFilesSHA256V2,
	); err == nil {
		t.Fatal("changed external module metadata was accepted")
	}
	historical := make([]SourceRecordV1, 0, len(standaloneStaticHistoricalModuleGoModsV2))
	for _, id := range standaloneStaticHistoricalModuleGoModsV2 {
		found := false
		for _, record := range closure.ModuleRecords {
			if record.Path == id {
				historical = append(historical, record)
				found = true
				break
			}
		}
		if !found {
			t.Fatalf("closure omitted consulted historical module %s", id)
		}
	}
	if err := standaloneStaticRequireRecordPinV2(
		historical,
		22,
		standaloneStaticHistoricalModuleFilesSHA256V2,
	); err != nil {
		t.Fatal(err)
	}
	historical[0].Digest[0] ^= 1
	if err := standaloneStaticRequireRecordPinV2(
		historical,
		22,
		standaloneStaticHistoricalModuleFilesSHA256V2,
	); err == nil {
		t.Fatal("changed historical graph metadata was accepted")
	}
	for _, item := range []struct {
		kind  uint16
		count int
		pin   string
	}{
		{8, 165, standaloneStaticInfoFilesSHA256V2},
		{9, 165, standaloneStaticListFilesSHA256V2},
		{10, 1, standaloneStaticZipFilesSHA256V2},
		{11, 1, standaloneStaticZipHashFilesSHA256V2},
	} {
		var records []SourceRecordV1
		for _, record := range closure.ModuleRecords {
			if record.Kind == item.kind {
				records = append(records, record)
			}
		}
		if err := standaloneStaticRequireRecordPinV2(records, item.count, item.pin); err != nil {
			t.Fatal(err)
		}
		records[0].Digest[0] ^= 1
		if err := standaloneStaticRequireRecordPinV2(records, item.count, item.pin); err == nil {
			t.Fatal("changed module-cache input was accepted")
		}
	}
}

func TestStandaloneStaticV2BundleAndRenderStayCandidateOnly(t *testing.T) {
	root := repositoryRootForGeneratorTest(t)
	standaloneStaticSourceViewTestV2(t, root)
	bundle, err := BuildStandaloneStaticBundleV2(root)
	if err != nil {
		t.Fatal(err)
	}
	manifest, err := runtimeobjecttrust.ParseManifestV1(bundle.Bundle.LinuxManifestBytes)
	if err != nil {
		t.Fatal(err)
	}
	if len(manifest.Entries) != 4 || manifest.Entries[0].GeneratorVersion != 2 ||
		manifest.Entries[1].GeneratorVersion != 1 || manifest.Entries[2].GeneratorVersion != 1 ||
		manifest.Entries[3].GeneratorVersion != 1 {
		t.Fatal("candidate changed the RTM role inventory")
	}
	goBytes, err := RenderLinuxStandaloneStaticGoV2(bundle)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Contains(goBytes, []byte("embeddedLinuxX64StandaloneStaticManifestBytesV2")) ||
		bytes.Contains(goBytes, []byte("embeddedDenialManifestBytesV1")) {
		t.Fatal("generated candidate selected a V1 or denial symbol")
	}
	inventory, err := RenderStandaloneStaticInventoryV2(bundle)
	if err != nil {
		t.Fatal(err)
	}
	var decoded map[string]any
	if err := json.Unmarshal(inventory, &decoded); err != nil {
		t.Fatal(err)
	}
	if decoded["schema"] != "tetra.runtime-object-trust-manifest.standalone-static.v2" ||
		int(decoded["site_count"].(float64)) != len(manifest.Sites) {
		t.Fatal("candidate inventory is incomplete")
	}
	if command := decoded["generator"].(map[string]any)["command"]; command !=
		"/usr/bin/bash scripts/dev/generate-runtime-object-trust-standalone-static-v2.sh" {
		t.Fatalf("inventory lacks the isolated-workspace outer command: %v", command)
	}
	if got, err := RenderLinuxStandaloneStaticGoV2(bundle); err != nil || !bytes.Equal(got, goBytes) {
		t.Fatal("generated Go is not deterministic")
	}
	if got, err := RenderStandaloneStaticInventoryV2(
		bundle,
	); err != nil ||
		!bytes.Equal(got, inventory) {
		t.Fatal("inventory is not deterministic")
	}
}

func TestStandaloneStaticV2ModuleGraphRejectsReplacementDuplicateAndWrongMain(t *testing.T) {
	root := t.TempDir()
	dirs := map[string]string{"tetra_language": root}
	main := goListModuleV2{
		Path:  "tetra_language",
		Main:  true,
		Dir:   root,
		GoMod: filepath.Join(root, "go.mod"),
	}
	xarch := goListModuleV2{
		Path:    standaloneStaticModulePathV2,
		Version: standaloneStaticModuleVersionV2,
		GoMod:   "/cache/download/golang.org/x/arch/@v/v0.31.0.mod",
	}
	encode := func(values ...goListModuleV2) []byte {
		t.Helper()
		var raw []byte
		for _, value := range values {
			line, err := json.Marshal(value)
			if err != nil {
				t.Fatal(err)
			}
			raw = append(append(raw, line...), '\n')
		}
		return raw
	}
	if _, err := decodeStandaloneStaticModulesV2(encode(main, xarch), dirs); err != nil {
		t.Fatal(err)
	}
	for name, candidate := range map[string][]goListModuleV2{
		"wrong-main": {
			{Path: "tetra_language", Main: true, Dir: root + "-alias", GoMod: filepath.Join(root, "go.mod")},
			xarch,
		},
		"duplicate-path": {main, xarch, {Path: xarch.Path, Version: "v0.30.0", GoMod: xarch.GoMod}},
		"replacement": {
			main,
			{
				Path:    xarch.Path,
				Version: xarch.Version,
				GoMod:   xarch.GoMod,
				Replace: rawJSONV2(`{"Path":"local"}`),
			},
		},
		"missing-main": {xarch},
	} {
		t.Run(name, func(t *testing.T) {
			if _, err := decodeStandaloneStaticModulesV2(encode(candidate...), dirs); err == nil {
				t.Fatal("changed module graph was accepted")
			}
		})
	}
	if _, err := decodeStandaloneStaticModulesV2(
		append(encode(main, xarch), []byte(`{"Path":`)...),
		dirs,
	); err == nil {
		t.Fatal("truncated module graph tail was accepted")
	}
}

func TestStandaloneStaticV2RejectsChangedMetadataSymlinkAndConfig(t *testing.T) {
	root := t.TempDir()
	directory := standaloneStaticFixtureDirectoryV5(t, root)
	standaloneStaticClosedEnvironmentV5(t, directory)
	t.Setenv("GOWORK", filepath.Join(root, "go.work"))
	if err := os.WriteFile(filepath.Join(root, "go.work"), []byte("original\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := standaloneStaticBuildEnvironmentV2(root); err != nil {
		t.Fatalf("unchanged build environment refused before config mutation: %v", err)
	}
	record, err := standaloneStaticReadFileV2(root, "go.work", "repo/go.work", 5, false)
	if err != nil {
		t.Fatal(err)
	}
	if record.Digest != sha256.Sum256([]byte("original\n")) {
		t.Fatal("metadata content was not bound")
	}
	if err := os.WriteFile(filepath.Join(root, "go.work"), []byte("changed\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := verifyStandaloneStaticMetadataV2(root, []SourceRecordV1{record}); err == nil {
		t.Fatal("changed workspace metadata was accepted")
	}
	if err := os.Symlink("go.work", filepath.Join(root, "alias.work")); err != nil {
		t.Fatal(err)
	}
	if _, err := standaloneStaticReadFileV2(
		root,
		"alias.work",
		"repo/alias.work",
		5,
		false,
	); err == nil {
		t.Fatal("symlink alias was accepted")
	}
	if _, err := standaloneStaticEscapeModuleV2("golang.org/../x/arch"); err == nil {
		t.Fatal("module traversal was accepted")
	}
	t.Setenv("GOFLAGS", "-tags=forged")
	if err := standaloneStaticBuildEnvironmentV2(
		root,
	); err == nil ||
		!strings.Contains(err.Error(), "GOFLAGS") {
		t.Fatalf("changed build setting was accepted: %v", err)
	}
}

func TestStandaloneStaticV2RejectsAlternateWorkspaceSelection(t *testing.T) {
	root := repositoryRootForGeneratorTest(t)
	work := filepath.Join(t.TempDir(), "go.work")
	if err := os.WriteFile(work, []byte("go 1.26.0\nuse /foreign/module\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := standaloneStaticCheckOuterWorkspaceV2(root, work); err == nil {
		t.Fatal("alternate module selection was accepted")
	}
}

func TestStandaloneStaticV2GeneratorRequiresIsolatedOuterWorkspace(t *testing.T) {
	root := repositoryRootForGeneratorTest(t)
	standaloneStaticSourceViewTestV2(t, root)
	if err := RequireStandaloneStaticOuterWorkspaceV2(root); err != nil {
		t.Fatal(err)
	}
	t.Setenv("GOWORK", filepath.Join(root, "go.work"))
	if err := RequireStandaloneStaticOuterWorkspaceV2(root); err == nil {
		t.Fatal("live workspace was accepted for generator build")
	}
}

func TestStandaloneStaticV2SourceViewRejectsMutationAndSuppressesPriorInit(t *testing.T) {
	root := repositoryRootForGeneratorTest(t)
	directory := standaloneStaticSourceViewTestV2(t, root)
	overlay, err := standaloneStaticOuterSourceViewV2(root)
	if err != nil {
		t.Fatal(err)
	}
	stub := filepath.Join(directory, "source-view", "inert_generated.go")
	if err := os.WriteFile(
		stub,
		[]byte("package runtimeobjecttrust\nfunc init(){panic(\"forged\")}\n"),
		0o600,
	); err != nil {
		t.Fatal(err)
	}
	if _, err := standaloneStaticOuterSourceViewV2(root); err == nil {
		t.Fatal("changed inert source was accepted")
	}
	if err := os.WriteFile(stub, []byte(standaloneStaticSourceViewStubV2), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(
		overlay,
		[]byte(`{"Replace":{"/foreign/generated.go":"/foreign/stub.go"}}`+"\n"),
		0o600,
	); err != nil {
		t.Fatal(err)
	}
	if _, err := standaloneStaticOuterSourceViewV2(root); err == nil {
		t.Fatal("foreign overlay mapping was accepted")
	}

	// Use a separate local module so an adversarial prior generated file can
	// contain both an init panic and a foreign import without touching output.
	fixture := filepath.Join(directory, "overlay-fixture")
	for _, relative := range []string{"runtimeobjecttrust", "poison", "cmd"} {
		if err := os.MkdirAll(filepath.Join(fixture, relative), 0o700); err != nil {
			t.Fatal(err)
		}
	}
	for relative, body := range map[string]string{
		"go.mod": "module fixture\n\ngo 1.26.0\n",
		"runtimeobjecttrust/base." +
			"go": "package runtimeobjecttrust\ntype embeddedDeclarationRecordV1 struct{}\nfunc Value() " +
			"int { return 7 }\n",
		"runtimeobjecttrust/generated." +
			"go": "package runtimeobjecttrust\nimport _ \"fixture/poison\"\nfunc init(){panic(\"old " +
			"generated output ran\")}\n",
		"poison/poison.go": "package poison\nfunc init(){panic(\"foreign import ran\")}\n",
		"cmd/main." +
			"go": "package main\nimport (\"fmt\"; \"fixture/runtimeobjecttrust\")\nfunc " +
			"main(){fmt.Println(runtimeobjecttrust.Value())}\n",
	} {
		if err := os.WriteFile(filepath.Join(fixture, relative), []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	fixtureStub := filepath.Join(directory, "source-view", "fixture_inert.go")
	if err := os.WriteFile(fixtureStub, []byte(standaloneStaticSourceViewStubV2), 0o600); err != nil {
		t.Fatal(err)
	}
	fixtureOverlay := filepath.Join(directory, "source-view", "fixture_overlay.json")
	view, err := json.Marshal(struct {
		Replace map[string]string `json:"Replace"`
	}{
		Replace: map[string]string{
			filepath.Join(fixture, "runtimeobjecttrust", "generated.go"): fixtureStub,
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(fixtureOverlay, append(view, '\n'), 0o600); err != nil {
		t.Fatal(err)
	}
	for _, check := range []struct {
		args []string
		want string
	}{
		{[]string{"list", "-overlay=" + fixtureOverlay, "-deps", "./cmd"}, "fixture/runtimeobjecttrust"},
		{[]string{"run", "-overlay=" + fixtureOverlay, "./cmd"}, "7\n"},
	} {
		command := exec.Command(filepath.Join(runtime.GOROOT(), "bin", "go"), check.args...)
		command.Dir = fixture
		command.Env = []string{
			"PATH=/usr/bin:/bin", "GOENV=off", "GOWORK=off", "GO111MODULE=on",
			"GOTOOLCHAIN=local", "GOEXPERIMENT=nodwarf5", "GOFLAGS=-p=1",
			"GOPROXY=off", "GOSUMDB=off", "CGO_ENABLED=0",
			"GOCACHE=" + filepath.Join(directory, "fixture-gocache"),
			"GOTMPDIR=" + filepath.Join(directory, "fixture-gotmp"),
			"GOMODCACHE=" + filepath.Join(directory, "fixture-gomodcache"),
			"GOPATH=" + filepath.Join(directory, "fixture-gopath"),
			"TMPDIR=" + filepath.Join(directory, "fixture-tmp"),
		}
		for _, name := range []string{
			"fixture-gocache",
			"fixture-gotmp",
			"fixture-gomodcache",
			"fixture-gopath",
			"fixture-tmp",
		} {
			if err := os.MkdirAll(filepath.Join(directory, name), 0o700); err != nil {
				t.Fatal(err)
			}
		}
		output, err := command.CombinedOutput()
		if err != nil || !bytes.Contains(output, []byte(check.want)) ||
			bytes.Contains(output, []byte("fixture/poison")) {
			t.Fatalf("inert overlay failed %v: %s: %v", check.args, output, err)
		}
	}
}

func standaloneStaticSourceViewTestV2(t *testing.T, root string) string {
	t.Helper()
	seed := standaloneStaticFixtureSeedV5(t)
	directory := standaloneStaticFixtureDirectoryV5(t, root)
	if err := os.MkdirAll(filepath.Join(directory, "workspace"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(directory, "source-view"), 0o700); err != nil {
		t.Fatal(err)
	}
	work := filepath.Join(directory, "workspace", "go.work")
	var content strings.Builder
	content.WriteString("go 1.26.0\n\nuse (\n")
	for _, path := range []string{
		root,
		filepath.Join(root, "compiler"),
		filepath.Join(root, "cli"),
		filepath.Join(root, "tools"),
	} {
		content.WriteString("\t" + path + "\n")
	}
	content.WriteString(")\n")
	if err := os.WriteFile(work, []byte(content.String()), 0o600); err != nil {
		t.Fatal(err)
	}
	sum, err := os.ReadFile(filepath.Join(root, "go.work.sum"))
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(
		filepath.Join(directory, "workspace", "go.work.sum"), sum, 0o600,
	); err != nil {
		t.Fatal(err)
	}
	stub := filepath.Join(directory, "source-view", "inert_generated.go")
	if err := os.WriteFile(stub, []byte(standaloneStaticSourceViewStubV2), 0o600); err != nil {
		t.Fatal(err)
	}
	raw, err := json.Marshal(struct {
		Replace map[string]string `json:"Replace"`
	}{Replace: map[string]string{filepath.Join(root, standaloneStaticGeneratedGoV2): stub}})
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(
		filepath.Join(directory, "source-view", "overlay.json"),
		append(raw, '\n'),
		0o600,
	); err != nil {
		t.Fatal(err)
	}
	t.Setenv("GOWORK", work)
	standaloneStaticClosedEnvironmentV5(t, directory)
	if err := standaloneStaticBuildEnvironmentV2(root); err != nil {
		t.Fatalf("generator fixture did not establish the closed environment: %v", err)
	}
	standaloneStaticPrefillFixtureV5(t, root, work,
		filepath.Join(directory, "source-view", "overlay.json"), seed)
	return directory
}

func TestStandaloneStaticV2CachedModuleSetRejectsMissingExtraAndMutation(t *testing.T) {
	makeCache := func(t *testing.T) (string, SourceRecordV1, string) {
		t.Helper()
		cache := t.TempDir()
		path := filepath.Join(cache, "cache", "download", "golang.org", "x", "arch", "@v", "v0.31.0.mod")
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte("module golang.org/x/arch\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		record, err := standaloneStaticReadAbsoluteV2(path, "module/golang.org/x/arch@v0.31.0/go.mod", 5)
		if err != nil {
			t.Fatal(err)
		}
		return cache, record, path
	}
	t.Run("exact", func(t *testing.T) {
		cache, record, _ := makeCache(t)
		if err := standaloneStaticCheckModuleCacheRecordsV2(cache, []SourceRecordV1{record}); err != nil {
			t.Fatal(err)
		}
	})
	t.Run("missing", func(t *testing.T) {
		cache, record, path := makeCache(t)
		if err := os.Remove(path); err != nil {
			t.Fatal(err)
		}
		if err := standaloneStaticCheckModuleCacheRecordsV2(cache, []SourceRecordV1{record}); err == nil {
			t.Fatal("missing cached module was accepted")
		}
	})
	t.Run("extra", func(t *testing.T) {
		cache, record, path := makeCache(t)
		extra := filepath.Join(filepath.Dir(path), "v0.30.0.mod")
		if err := os.WriteFile(extra, []byte("module golang.org/x/arch\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		if err := standaloneStaticCheckModuleCacheRecordsV2(cache, []SourceRecordV1{record}); err == nil {
			t.Fatal("extra cached module was accepted")
		}
	})
	t.Run("changed bytes", func(t *testing.T) {
		cache, record, path := makeCache(t)
		if err := os.WriteFile(path, []byte("module forged.example/x\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		if err := standaloneStaticCheckModuleCacheRecordsV2(cache, []SourceRecordV1{record}); err == nil {
			t.Fatal("changed cached module bytes were accepted")
		}
	})
	t.Run("symlink", func(t *testing.T) {
		cache, record, path := makeCache(t)
		if err := os.Remove(path); err != nil {
			t.Fatal(err)
		}
		if err := os.Symlink("v0.30.0.mod", path); err != nil {
			t.Fatal(err)
		}
		if err := standaloneStaticCheckModuleCacheRecordsV2(cache, []SourceRecordV1{record}); err == nil {
			t.Fatal("symlink cached module was accepted")
		}
	})
}

func TestStandaloneStaticV2CachedVersionMetadataAndZipAreExact(t *testing.T) {
	cache := t.TempDir()
	download := filepath.Join(cache, "cache", "download")
	var records []SourceRecordV1
	for _, item := range []struct {
		relative string
		kind     uint16
		body     string
	}{
		{"golang.org/x/arch/@v/v0.31.0.mod", 5, "module golang.org/x/arch\n"},
		{"golang.org/x/arch/@v/v0.31.0.info", 8, `{"Version":"v0.31.0"}`},
		{"golang.org/x/arch/@v/list", 9, "v0.31.0\n"},
		{"golang.org/x/arch/@v/v0.31.0.zip", 10, "pinned zip bytes"},
		{"golang.org/x/arch/@v/v0.31.0.ziphash", 11, "h1:pinned\n"},
	} {
		absolute := filepath.Join(download, filepath.FromSlash(item.relative))
		if err := os.MkdirAll(filepath.Dir(absolute), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(absolute, []byte(item.body), 0o600); err != nil {
			t.Fatal(err)
		}
		id := "module-cache/" + item.relative
		if item.kind == 5 {
			id = "module/golang.org/x/arch@v0.31.0/go.mod"
		}
		record, err := standaloneStaticReadAbsoluteV2(absolute, id, item.kind)
		if err != nil {
			t.Fatal(err)
		}
		records = append(records, record)
	}
	lock := filepath.Join(download, "golang.org", "x", "arch", "@v", "v0.31.0.lock")
	if err := os.WriteFile(lock, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := standaloneStaticCheckModuleCacheRecordsV2(cache, records); err != nil {
		t.Fatal(err)
	}
	for _, record := range records {
		if record.Kind == 5 {
			continue
		}
		t.Run(record.Path, func(t *testing.T) {
			copyRecords := append([]SourceRecordV1(nil), records...)
			for index := range copyRecords {
				if copyRecords[index].Path == record.Path {
					copyRecords[index].Digest[0] ^= 1
				}
			}
			if err := standaloneStaticCheckModuleCacheRecordsV2(cache, copyRecords); err == nil {
				t.Fatal("changed downloaded metadata or ZIP was accepted")
			}
		})
	}
	extra := filepath.Join(download, "golang.org", "x", "arch", "@v", "unexpected.lock")
	if err := os.WriteFile(extra, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := standaloneStaticCheckModuleCacheRecordsV2(cache, records); err == nil {
		t.Fatal("extra cache coordination file was accepted")
	}
}

func rawJSONV2(text string) *json.RawMessage {
	raw := json.RawMessage(text)
	return &raw
}
