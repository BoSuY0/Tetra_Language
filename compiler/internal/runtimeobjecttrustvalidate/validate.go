// Package runtimeobjecttrustvalidate independently validates the compiled RTM
// inventory and a final Linux ELF image before emitting non-authorizing link
// evidence. It never constructs a trusted-unit permit or invokes the linker.
package runtimeobjecttrustvalidate

import (
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"regexp"

	"tetra_language/compiler/internal/format/tobj"
	"tetra_language/compiler/internal/runtimeobjecttrust"
	"tetra_language/compiler/runtimeobjecttrustgen"
	"tetra_language/internal/strictjson"
)

var commitPatternV1 = regexp.MustCompile(`^[0-9a-f]{40}$`)

func ValidateV1(input InputV1) ([]byte, error) {
	if !commitPatternV1.MatchString(input.Commit) {
		return nil, fmt.Errorf("RTM2201 commit identity is invalid")
	}
	if input.Profile != "standalone" && input.Profile != "kernel-combined" {
		return nil, fmt.Errorf("RTM2202 profile %q is invalid", input.Profile)
	}
	if input.RepositoryRoot == "" || input.InventoryPath == "" ||
		input.BinaryLabel == "" || input.ValidatorCommand == "" ||
		input.ValidatorSourceDigest == ([32]byte{}) {
		return nil, fmt.Errorf("RTM2203 validator context is incomplete")
	}
	inventory, bundle, err := validateInventoryV1(input.InventoryBytes, input.RepositoryRoot)
	if err != nil {
		return nil, err
	}
	preimages, err := regenerateTrustedPreimagesV1(input.RepositoryRoot, bundle)
	if err != nil {
		return nil, err
	}
	facts, err := validateELFV1(input.BinaryBytes, input.Profile, bundle, preimages)
	if err != nil {
		return nil, err
	}

	inputs := append([]EvidenceInputV1(nil), inventory.Inputs...)
	inputs = append(inputs,
		EvidenceInputV1{
			Path: input.InventoryPath, Class: "Generated",
			SHA256: digestStringV1(sha256.Sum256(input.InventoryBytes)),
		},
		EvidenceInputV1{
			Path: input.BinaryLabel, Class: "External",
			SHA256: digestStringV1(sha256.Sum256(input.BinaryBytes)),
		},
	)
	inputs = append(inputs, input.ValidatorInputs...)
	inputs, err = deduplicateAndSortInputsV1(inputs)
	if err != nil {
		return nil, err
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
		"commit":                                 input.Commit,
		"dirty":                                  input.Dirty,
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
		"profile":                          input.Profile,
		"resolved_closed_targets":          facts.ResolvedClosedTargets,
		"rtm_architecture_contract_sha256": inventory.RTMArchitectureContractSHA256,
		"schema":                           "tetra.runtime-object-trust-manifest.evidence.v1",
		"selected_entries":                 facts.SelectedEntries,
		"status":                           "pass",
		"target":                           "linux-x64",
		"target_id":                        1,
		"toolchain_contract_sha256":        inventory.ToolchainContractSHA256,
		"validator": map[string]any{
			"command":          input.ValidatorCommand,
			"exit_code":        0,
			"name":             "validate-runtime-object-trust-manifest",
			"semantic_version": "1.0.0",
			"source_sha256":    digestStringV1(input.ValidatorSourceDigest),
		},
	}
	return canonicalJSONV1(evidence)
}

func regenerateTrustedPreimagesV1(
	root string,
	embedded runtimeobjecttrust.EmbeddedBundleV1,
) ([]*tobj.Object, error) {
	fresh, err := runtimeobjecttrustgen.BuildBundleV1(root)
	if err != nil {
		return nil, fmt.Errorf("RTM2010 regenerate trusted preimages: %w", err)
	}
	if !bytes.Equal(fresh.LinuxManifestBytes, embedded.ManifestBytes) ||
		len(fresh.Units) != len(embedded.Manifest.Entries) ||
		len(fresh.DeclarationBytes) != len(embedded.Declarations) {
		return nil, fmt.Errorf("RTM2010 source-regenerated Linux trust root mismatch")
	}
	firstDenialTarget := runtimeobjecttrust.TargetMacOSX64
	lastDenialTarget := runtimeobjecttrust.TargetWasm32Web
	for target := firstDenialTarget; target <= lastDenialTarget; target++ {
		denial, denialErr := runtimeobjecttrust.EmbeddedBundleForTargetV1(target)
		if denialErr != nil {
			return nil, denialErr
		}
		if !bytes.Equal(fresh.DenialManifestBytes[target], denial.ManifestBytes) {
			return nil, fmt.Errorf(
				"RTM2010 source-regenerated denial trust root mismatch for target %d",
				target,
			)
		}
	}

	objects := make([]*tobj.Object, len(fresh.Units))
	for index, unit := range fresh.Units {
		if unit.Object == nil {
			return nil, fmt.Errorf("RTM2010 source-regenerated entry %d is absent", index)
		}
		declaration, declarationErr := runtimeobjecttrust.MarshalDeclarationV1(
			embedded.Declarations[index],
		)
		if declarationErr != nil || !bytes.Equal(declaration, fresh.DeclarationBytes[index]) {
			return nil, fmt.Errorf("RTM2010 source-regenerated declaration %d mismatch", index)
		}
		wire, wireErr := tobj.MarshalObject(unit.Object)
		if wireErr != nil ||
			sha256.Sum256(wire) != embedded.Manifest.Entries[index].PreinjectionWireDigest {
			return nil, fmt.Errorf(
				"RTM2010 source-regenerated preinjection entry %d mismatch",
				index,
			)
		}
		objects[index] = unit.Object
	}
	return objects, nil
}

func deduplicateAndSortInputsV1(inputs []EvidenceInputV1) ([]EvidenceInputV1, error) {
	byPath := make(map[string]EvidenceInputV1, len(inputs))
	for _, input := range inputs {
		if previous, exists := byPath[input.Path]; exists {
			if previous != input {
				return nil, fmt.Errorf("RTM2204 conflicting evidence input %q", input.Path)
			}
			continue
		}
		byPath[input.Path] = input
	}
	unique := make([]EvidenceInputV1, 0, len(byPath))
	for _, input := range byPath {
		unique = append(unique, input)
	}
	return sortedEvidenceInputsV1(unique)
}

func canonicalJSONV1(value any) ([]byte, error) {
	raw, err := json.Marshal(value)
	if err != nil {
		return nil, fmt.Errorf("RTM2205 marshal evidence: %w", err)
	}
	var generic any
	if err := strictjson.DecodeUseNumber(raw, &generic, strictjson.DefaultLimits()); err != nil {
		return nil, fmt.Errorf("RTM2205 canonicalize evidence: %w", err)
	}
	canonical, err := json.Marshal(generic)
	if err != nil {
		return nil, fmt.Errorf("RTM2205 marshal canonical evidence: %w", err)
	}
	return append(canonical, '\n'), nil
}
