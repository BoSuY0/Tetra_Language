package runtimeobjecttrustvalidate

import (
	"crypto/sha256"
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
	"tetra_language/internal/strictjson"
)

type detachedFixtureV1 struct {
	inventory []byte
	evidence  []byte
	binary    []byte
	profile   string
}

func TestRuntimeObjectManifestV1DetachedValidatorClosesExactSuppliedBytes(t *testing.T) {
	for _, profile := range []string{"standalone", "kernel-combined"} {
		t.Run(profile, func(t *testing.T) {
			fixture := detachedRuntimeTrustFixtureV1(t, profile)
			closure, err := ValidateDetachedV1(
				fixture.inventory,
				fixture.evidence,
				fixture.binary,
			)
			if err != nil {
				t.Fatalf("validate detached closure: %v", err)
			}
			if closure.InventorySHA256 != sha256.Sum256(fixture.inventory) ||
				closure.EvidenceSHA256 != sha256.Sum256(fixture.evidence) ||
				closure.BinarySHA256 != sha256.Sum256(fixture.binary) ||
				closure.ManifestSHA256 == ([32]byte{}) ||
				closure.Profile != profile ||
				closure.Commit != "0123456789abcdef0123456789abcdef01234567" {
				t.Fatalf("detached closure = %#v", closure)
			}
		})
	}
}

func TestRuntimeObjectManifestV1DetachedValidatorRejectsSubstitution(t *testing.T) {
	baseline := detachedRuntimeTrustFixtureV1(t, "standalone")
	mutations := map[string]func(detachedFixtureV1) detachedFixtureV1{
		"inventory": func(input detachedFixtureV1) detachedFixtureV1 {
			input.inventory = append(append([]byte(nil), input.inventory...), ' ')
			return input
		},
		"binary": func(input detachedFixtureV1) detachedFixtureV1 {
			input.binary = append([]byte(nil), input.binary...)
			input.binary[len(input.binary)-1] ^= 1
			return input
		},
		"dirty": func(input detachedFixtureV1) detachedFixtureV1 {
			input.evidence = mutateDetachedEvidenceV1(t, input.evidence, func(root map[string]any) {
				root["dirty"] = true
			})
			return input
		},
		"status": func(input detachedFixtureV1) detachedFixtureV1 {
			input.evidence = mutateDetachedEvidenceV1(t, input.evidence, func(root map[string]any) {
				root["status"] = "fail"
			})
			return input
		},
		"manifest-root": func(input detachedFixtureV1) detachedFixtureV1 {
			input.evidence = mutateDetachedEvidenceV1(t, input.evidence, func(root map[string]any) {
				root["manifest_sha256"] = "sha256:" + strings.Repeat("0", 64)
			})
			return input
		},
		"selected-entry": func(input detachedFixtureV1) detachedFixtureV1 {
			input.evidence = mutateDetachedEvidenceV1(t, input.evidence, func(root map[string]any) {
				selected := root["selected_entries"].([]any)
				selected[0].(map[string]any)["origin"] = "self-reported"
			})
			return input
		},
		"binary-input-row": func(input detachedFixtureV1) detachedFixtureV1 {
			input.evidence = mutateDetachedEvidenceV1(t, input.evidence, func(root map[string]any) {
				rows := root["inputs"].([]any)
				kept := make([]any, 0, len(rows)-1)
				for _, value := range rows {
					row := value.(map[string]any)
					if row["class"] != "External" {
						kept = append(kept, row)
					}
				}
				root["inputs"] = kept
			})
			return input
		},
		"validator-shape": func(input detachedFixtureV1) detachedFixtureV1 {
			input.evidence = mutateDetachedEvidenceV1(t, input.evidence, func(root map[string]any) {
				root["validator"].(map[string]any)["undeclared"] = true
			})
			return input
		},
		"noncanonical": func(input detachedFixtureV1) detachedFixtureV1 {
			input.evidence = append(append([]byte(nil), input.evidence...), '\n')
			return input
		},
	}
	for name, mutate := range mutations {
		t.Run(name, func(t *testing.T) {
			input := mutate(baseline)
			if _, err := ValidateDetachedV1(
				input.inventory,
				input.evidence,
				input.binary,
			); err == nil {
				t.Fatal("detached validator accepted substituted input")
			}
		})
	}
}

func detachedRuntimeTrustFixtureV1(t *testing.T, profile string) detachedFixtureV1 {
	t.Helper()
	root, err := filepath.Abs(filepath.Join("..", "..", ".."))
	if err != nil {
		t.Fatal(err)
	}
	inventoryRaw, err := os.ReadFile(filepath.Join(
		root,
		"docs/contracts/runtime/runtime-object-trust-manifest.v1.json",
	))
	if err != nil {
		t.Fatal(err)
	}
	inventory, bundle, err := validateInventoryV1(inventoryRaw, "")
	if err != nil {
		t.Fatal(err)
	}
	profileID := runtimeobjecttrust.ProfileStandalone
	requirements := tobj.ObjectRequirementV1(0)
	if profile == "kernel-combined" {
		profileID = runtimeobjecttrust.ProfileKernelCombined
		requirements = tobj.ObjectRequirementKernelMemrtV1
	}
	binary := linkedDetachedRuntimeTrustELFV1(t, requirements, profileID)
	preimages, err := detachedTrustedPreimagesV1(bundle)
	if err != nil {
		t.Fatal(err)
	}
	facts, err := validateELFV1(binary, profile, bundle, preimages)
	if err != nil {
		t.Fatal(err)
	}
	inventoryPath := "docs/contracts/runtime/runtime-object-trust-manifest.v1.json"
	binaryLabel := profile + "-linked-binary"
	inputs := append([]EvidenceInputV1(nil), inventory.Inputs...)
	inputs = append(inputs,
		EvidenceInputV1{
			Path: inventoryPath, Class: "Generated",
			SHA256: digestStringV1(sha256.Sum256(inventoryRaw)),
		},
		EvidenceInputV1{
			Path: binaryLabel, Class: "External",
			SHA256: digestStringV1(sha256.Sum256(binary)),
		},
	)
	inputs, err = sortedEvidenceInputsV1(inputs)
	if err != nil {
		t.Fatal(err)
	}
	evidence := map[string]any{
		"cache_lto": map[string]any{
			"cache_key_manifest_sha256":                      inventory.ManifestSHA256,
			"capability_union_byte_equal":                    true,
			"declaration_roots_registered_before_dead_strip": true,
			"declarations_in_requirement_lfp":                true,
			"ordinary_lto_completed_before_origin":           true,
			"ordinary_sections_frozen_before_origin":         true,
			"origin_registry_closed":                         true,
			"post_lto_preimage_revalidated":                  true,
			"trusted_units_cached":                           false,
			"trusted_units_in_lto":                           false,
		},
		"capability_union_sha256":                digestStringV1(facts.CapabilityUnion),
		"commit":                                 "0123456789abcdef0123456789abcdef01234567",
		"dirty":                                  false,
		"injection_sites":                        facts.InjectionSites,
		"inputs":                                 inputs,
		"invalidation":                           []any{},
		"manifest_bytes":                         inventory.ManifestBytes,
		"manifest_sha256":                        inventory.ManifestSHA256,
		"object_contract_registry_schema_sha256": inventory.ObjectContractRegistrySchemaSHA256,
		"ordinary_transform_version":             1,
		"output":                                 facts.Output,
		"producer": map[string]any{
			"command":          "linker.LinkLinuxX64RuntimeTrustV1",
			"exit_code":        0,
			"name":             "tetra-linux-x64-runtime-trust-linker",
			"semantic_version": "1.0.0",
			"source_sha256":    inventory.ProducerSetSHA256,
		},
		"producer_set_sha256":              inventory.ProducerSetSHA256,
		"profile":                          profile,
		"resolved_closed_targets":          facts.ResolvedClosedTargets,
		"rtm_architecture_contract_sha256": inventory.RTMArchitectureContractSHA256,
		"schema":                           "tetra.runtime-object-trust-manifest.evidence.v1",
		"selected_entries":                 facts.SelectedEntries,
		"status":                           "pass",
		"target":                           "linux-x64",
		"target_id":                        1,
		"toolchain_contract_sha256":        inventory.ToolchainContractSHA256,
		"validator": map[string]any{
			"command":          detachedValidatorCommandV1(profile),
			"exit_code":        0,
			"name":             "validate-runtime-object-trust-manifest",
			"semantic_version": "1.0.0",
			"source_sha256":    digestStringV1(sha256.Sum256([]byte("detached-validator-source-v1"))),
		},
	}
	evidenceRaw, err := canonicalJSONV1(evidence)
	if err != nil {
		t.Fatal(err)
	}
	return detachedFixtureV1{
		inventory: inventoryRaw,
		evidence:  evidenceRaw,
		binary:    binary,
		profile:   profile,
	}
}

func linkedDetachedRuntimeTrustELFV1(
	t *testing.T,
	requirements tobj.ObjectRequirementV1,
	profile runtimeobjecttrust.ProfileV1,
) []byte {
	t.Helper()
	contract, err := tobj.NewObjectRequirementProfileV1("linux-x64", requirements)
	if err != nil {
		t.Fatal(err)
	}
	object := &tobj.Object{
		Target: "linux-x64", Module: "detached.validator.fixture",
		RequirementProfile: &contract,
		Code:               []byte{0x31, 0xc0, 0xc3},
		Symbols:            []tobj.Symbol{{Name: "main", Section: tobj.SymbolSectionCodeV1}},
	}
	objects := []*tobj.Object{object}
	if profile == runtimeobjecttrust.ProfileKernelCombined {
		objects, err = buildruntime.SelectKernelMemrtBindingV1("linux-x64", objects, nil)
		if err != nil {
			t.Fatal(err)
		}
	} else {
		provider, providerErr := memrt.BuildLinuxX64V2FullObject()
		if providerErr != nil {
			t.Fatal(providerErr)
		}
		objects = append(objects, provider)
	}
	image, err := linker.LinkLinuxX64RuntimeTrustV1(objects, "main", profile)
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "runtime-trust")
	if err := elf.WriteELF64LinuxX64(path, image); err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return raw
}

func mutateDetachedEvidenceV1(
	t *testing.T,
	raw []byte,
	mutate func(map[string]any),
) []byte {
	t.Helper()
	var root map[string]any
	if err := json.Unmarshal(raw, &root); err != nil {
		t.Fatal(err)
	}
	mutate(root)
	result, err := json.Marshal(root)
	if err != nil {
		t.Fatal(err)
	}
	canonical, err := strictjson.Canonicalize(result)
	if err != nil {
		t.Fatal(err)
	}
	return canonical
}
