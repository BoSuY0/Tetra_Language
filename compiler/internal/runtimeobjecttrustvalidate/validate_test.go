package runtimeobjecttrustvalidate_test

import (
	"bytes"
	"crypto/sha256"
	debugelf "debug/elf"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"tetra_language/compiler/internal/buildruntime"
	"tetra_language/compiler/internal/buildruntime/memrt"
	"tetra_language/compiler/internal/format/elf"
	"tetra_language/compiler/internal/format/tobj"
	"tetra_language/compiler/internal/linker"
	"tetra_language/compiler/internal/runtimeobjecttrust"
	"tetra_language/compiler/internal/runtimeobjecttrustvalidate"
	"tetra_language/internal/strictjson"
)

func TestRuntimeObjectManifestV1ValidatorRecomputesStandaloneELFFacts(t *testing.T) {
	root := validatorRepositoryRootV1(t)
	inventory, err := os.ReadFile(filepath.Join(
		root,
		"docs/contracts/runtime/runtime-object-trust-manifest.v1.json",
	))
	if err != nil {
		t.Fatalf("read inventory: %v", err)
	}
	binary := linkedRuntimeTrustELFV1(t, 0, runtimeobjecttrust.ProfileStandalone)
	evidence, err := runtimeobjecttrustvalidate.ValidateV1(
		runtimeobjecttrustvalidate.InputV1{
			InventoryBytes: inventory,
			BinaryBytes:    binary,
			Profile:        "standalone",
			Commit:         "0123456789abcdef0123456789abcdef01234567",
			Dirty:          true,
			RepositoryRoot: root,
			InventoryPath:  "docs/contracts/runtime/runtime-object-trust-manifest.v1.json",
			BinaryLabel:    "standalone-linked-binary",
			ValidatorSourceDigest: sha256.Sum256(
				[]byte("runtime-object-trust-validator-v1-test-source"),
			),
			ValidatorCommand: "validate-runtime-object-trust-manifest test",
		},
	)
	if err != nil {
		t.Fatalf("validate standalone ELF: %v", err)
	}
	canonical, err := strictjson.Canonicalize(evidence)
	if err != nil {
		t.Fatalf("canonicalize evidence: %v", err)
	}
	if len(evidence) == 0 || !bytes.Equal(evidence, canonical) {
		t.Fatalf("evidence is not strict canonical JSON: %q", evidence)
	}
	var decoded struct {
		Schema         string `json:"schema"`
		Status         string `json:"status"`
		Profile        string `json:"profile"`
		Selected       []any  `json:"selected_entries"`
		InjectionSites []any  `json:"injection_sites"`
		Output         struct {
			LifecycleSymbols int `json:"lifecycle_symbol_count"`
			VerifiedSites    int `json:"verified_site_count"`
		} `json:"output"`
	}
	if err := json.Unmarshal(evidence, &decoded); err != nil {
		t.Fatalf("decode evidence: %v", err)
	}
	if decoded.Schema != "tetra.runtime-object-trust-manifest.evidence.v1" ||
		decoded.Status != "pass" || decoded.Profile != "standalone" ||
		len(decoded.Selected) != 2 || len(decoded.InjectionSites) == 0 ||
		decoded.Output.LifecycleSymbols != 7 ||
		decoded.Output.VerifiedSites != len(decoded.InjectionSites) {
		t.Fatalf("evidence facts = %#v", decoded)
	}

	mutated := append([]byte(nil), binary...)
	file, err := debugelf.NewFile(bytes.NewReader(mutated))
	if err != nil {
		t.Fatalf("parse test ELF: %v", err)
	}
	profileSymbol := lifecycleSymbolV1(t, file, "__tetra_memrt_lifecycle_profile_v1")
	profileSection := file.Sections[profileSymbol.Section]
	profileFileOffset := int(profileSection.Offset + (profileSymbol.Value - profileSection.Addr))
	_ = file.Close()
	mutated[profileFileOffset+8] ^= 1
	input := runtimeobjecttrustvalidate.InputV1{
		InventoryBytes: inventory, BinaryBytes: mutated, Profile: "standalone",
		Commit: "0123456789abcdef0123456789abcdef01234567", Dirty: true,
		RepositoryRoot: root, InventoryPath: "docs/contracts/runtime/runtime-object-trust-manifest.v1.json",
		BinaryLabel: "standalone-linked-binary", ValidatorSourceDigest: sha256.Sum256([]byte("validator")),
		ValidatorCommand: "validate-runtime-object-trust-manifest test",
	}
	if _, err := runtimeobjecttrustvalidate.ValidateV1(input); err == nil {
		t.Fatal("validator accepted a profile-ID mutation")
	}
}

func TestRuntimeObjectManifestV1ValidatorRejectsNonCanonicalInventoryAndProfileSubstitution(
	t *testing.T,
) {
	root := validatorRepositoryRootV1(t)
	inventory, err := os.ReadFile(
		filepath.Join(root, "docs/contracts/runtime/runtime-object-trust-manifest.v1.json"),
	)
	if err != nil {
		t.Fatal(err)
	}
	binary := linkedRuntimeTrustELFV1(
		t,
		tobj.ObjectRequirementKernelMemrtV1,
		runtimeobjecttrust.ProfileKernelCombined,
	)
	base := runtimeobjecttrustvalidate.InputV1{
		InventoryBytes: inventory, BinaryBytes: binary, Profile: "kernel-combined",
		Commit: "0123456789abcdef0123456789abcdef01234567", Dirty: false,
		RepositoryRoot: root, InventoryPath: "docs/contracts/runtime/runtime-object-trust-manifest.v1.json",
		BinaryLabel: "kernel-combined-linked-binary", ValidatorSourceDigest: sha256.Sum256([]byte("validator")),
		ValidatorCommand: "validate-runtime-object-trust-manifest test",
	}
	if _, err := runtimeobjecttrustvalidate.ValidateV1(base); err != nil {
		t.Fatalf("validate kernel-combined ELF: %v", err)
	}
	base.Profile = "standalone"
	if _, err := runtimeobjecttrustvalidate.ValidateV1(base); err == nil {
		t.Fatal("validator accepted a kernel-combined binary as standalone")
	}
	base.Profile = "kernel-combined"
	base.InventoryBytes = append(
		[]byte(`{"schema":"tetra.runtime-object-trust-manifest.inventory.v1",`),
		inventory[1:]...,
	)
	if _, err := runtimeobjecttrustvalidate.ValidateV1(base); err == nil {
		t.Fatal("validator accepted duplicate inventory keys")
	}
}

func TestRuntimeObjectManifestV1ValidatorRejectsSelectedTrustedDataMutation(t *testing.T) {
	root := validatorRepositoryRootV1(t)
	inventory, err := os.ReadFile(filepath.Join(
		root,
		"docs/contracts/runtime/runtime-object-trust-manifest.v1.json",
	))
	if err != nil {
		t.Fatalf("read inventory: %v", err)
	}
	binary := linkedRuntimeTrustELFV1(t, 0, runtimeobjecttrust.ProfileStandalone)
	input := runtimeobjecttrustvalidate.InputV1{
		InventoryBytes: inventory,
		BinaryBytes:    binary,
		Profile:        "standalone",
		Commit:         "0123456789abcdef0123456789abcdef01234567",
		Dirty:          true,
		RepositoryRoot: root,
		InventoryPath:  "docs/contracts/runtime/runtime-object-trust-manifest.v1.json",
		BinaryLabel:    "standalone-linked-binary",
		ValidatorSourceDigest: sha256.Sum256(
			[]byte("runtime-object-trust-validator-v1-test-source"),
		),
		ValidatorCommand: "validate-runtime-object-trust-manifest test",
	}
	if _, err := runtimeobjecttrustvalidate.ValidateV1(input); err != nil {
		t.Fatalf("validate unmodified standalone ELF: %v", err)
	}

	mutated := append([]byte(nil), binary...)
	file, err := debugelf.NewFile(bytes.NewReader(mutated))
	if err != nil {
		t.Fatalf("parse test ELF: %v", err)
	}
	data := file.Section(".data")
	if data == nil || data.Size == 0 || data.Offset+data.Size > uint64(len(mutated)) {
		_ = file.Close()
		t.Fatal("test ELF has no bounded .data section")
	}
	mutationOffset := int(data.Offset + data.Size - 1)
	_ = file.Close()
	mutated[mutationOffset] ^= 1
	input.BinaryBytes = mutated
	if _, err := runtimeobjecttrustvalidate.ValidateV1(input); err == nil ||
		!strings.Contains(err.Error(), "RTM2112 selected entry 2 Data digest mismatch") {
		t.Fatalf("selected trusted Data mutation error = %v", err)
	}
}

func TestRuntimeObjectManifestV1WritesDisposableCLIProbeBinaries(t *testing.T) {
	directory := os.Getenv("TETRA_RTM_DISPOSABLE_PROBE_DIR")
	if directory == "" {
		t.Skip("set TETRA_RTM_DISPOSABLE_PROBE_DIR for an isolated CLI probe")
	}
	if !filepath.IsAbs(directory) {
		t.Fatal("TETRA_RTM_DISPOSABLE_PROBE_DIR must be absolute")
	}
	for _, fixture := range []struct {
		name         string
		requirements tobj.ObjectRequirementV1
		profile      runtimeobjecttrust.ProfileV1
	}{
		{"standalone", 0, runtimeobjecttrust.ProfileStandalone},
		{"kernel-combined", tobj.ObjectRequirementKernelMemrtV1, runtimeobjecttrust.ProfileKernelCombined},
	} {
		raw := linkedRuntimeTrustELFV1(t, fixture.requirements, fixture.profile)
		if err := os.WriteFile(filepath.Join(directory, fixture.name), raw, 0o755); err != nil {
			t.Fatalf("write disposable %s probe: %v", fixture.name, err)
		}
	}
}

func linkedRuntimeTrustELFV1(
	t *testing.T,
	requirements tobj.ObjectRequirementV1,
	profile runtimeobjecttrust.ProfileV1,
) []byte {
	t.Helper()
	contract, err := tobj.NewObjectRequirementProfileV1("linux-x64", requirements)
	if err != nil {
		t.Fatalf("object contract: %v", err)
	}
	object := &tobj.Object{
		Target: "linux-x64", Module: "validator.fixture", RequirementProfile: &contract,
		Code:    []byte{0x31, 0xc0, 0xc3},
		Symbols: []tobj.Symbol{{Name: "main", Section: tobj.SymbolSectionCodeV1}},
	}
	objects := []*tobj.Object{object}
	if profile == runtimeobjecttrust.ProfileKernelCombined {
		objects, err = buildruntime.SelectKernelMemrtBindingV1(
			"linux-x64",
			objects,
			nil,
		)
		if err != nil {
			t.Fatalf("select Kernel-to-memrt binding: %v", err)
		}
	} else {
		provider, providerErr := memrt.BuildLinuxX64V2FullObject()
		if providerErr != nil {
			t.Fatalf("build full Memory provider: %v", providerErr)
		}
		objects = append(objects, provider)
	}
	image, err := linker.LinkLinuxX64RuntimeTrustV1(
		objects,
		"main",
		profile,
	)
	if err != nil {
		t.Fatalf("link runtime trust fixture: %v", err)
	}
	path := filepath.Join(t.TempDir(), "runtime-trust")
	if err := elf.WriteELF64LinuxX64(path, image); err != nil {
		t.Fatalf("write runtime trust fixture: %v", err)
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read runtime trust fixture: %v", err)
	}
	return raw
}

func lifecycleSymbolV1(t *testing.T, file *debugelf.File, name string) debugelf.Symbol {
	t.Helper()
	symbols, err := file.Symbols()
	if err != nil {
		t.Fatalf("read static symbols: %v", err)
	}
	for _, symbol := range symbols {
		if symbol.Name == name {
			return symbol
		}
	}
	t.Fatalf("missing lifecycle symbol %q", name)
	return debugelf.Symbol{}
}

func validatorRepositoryRootV1(t *testing.T) string {
	t.Helper()
	root, err := filepath.Abs(filepath.Join("..", "..", ".."))
	if err != nil {
		t.Fatal(err)
	}
	return root
}
