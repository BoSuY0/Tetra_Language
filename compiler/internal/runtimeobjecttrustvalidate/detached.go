package runtimeobjecttrustvalidate

import (
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"path/filepath"
	"strings"

	"tetra_language/compiler/internal/buildruntime"
	"tetra_language/compiler/internal/format/tobj"
	"tetra_language/compiler/internal/runtimeobjecttrust"
	"tetra_language/internal/strictjson"
)

const detachedEvidenceByteLimitV1 = 32 << 20

var detachedEvidenceKeysV1 = []string{
	"schema",
	"status",
	"target",
	"target_id",
	"profile",
	"commit",
	"dirty",
	"manifest_bytes",
	"manifest_sha256",
	"toolchain_contract_sha256",
	"rtm_architecture_contract_sha256",
	"object_contract_registry_schema_sha256",
	"capability_union_sha256",
	"producer_set_sha256",
	"ordinary_transform_version",
	"selected_entries",
	"resolved_closed_targets",
	"injection_sites",
	"cache_lto",
	"output",
	"inputs",
	"producer",
	"validator",
	"invalidation",
}

// DetachedValidationV1 is the path-free closure of one exact inventory,
// link-evidence document, and final ELF image. It contains only facts derived
// from the supplied byte strings and startup-verified compiler trust roots.
type DetachedValidationV1 struct {
	InventorySHA256 [32]byte
	EvidenceSHA256  [32]byte
	BinarySHA256    [32]byte
	ManifestSHA256  [32]byte
	Profile         string
	Commit          string
}

type detachedEvidenceV1 struct {
	Schema                             string          `json:"schema"`
	Status                             string          `json:"status"`
	Target                             string          `json:"target"`
	TargetID                           int             `json:"target_id"`
	Profile                            string          `json:"profile"`
	Commit                             string          `json:"commit"`
	Dirty                              bool            `json:"dirty"`
	ManifestBytes                      int             `json:"manifest_bytes"`
	ManifestSHA256                     string          `json:"manifest_sha256"`
	ToolchainContractSHA256            string          `json:"toolchain_contract_sha256"`
	RTMArchitectureContractSHA256      string          `json:"rtm_architecture_contract_sha256"`
	ObjectContractRegistrySchemaSHA256 string          `json:"object_contract_registry_schema_sha256"`
	CapabilityUnionSHA256              string          `json:"capability_union_sha256"`
	ProducerSetSHA256                  string          `json:"producer_set_sha256"`
	OrdinaryTransformVersion           int             `json:"ordinary_transform_version"`
	SelectedEntries                    json.RawMessage `json:"selected_entries"`
	ResolvedClosedTargets              json.RawMessage `json:"resolved_closed_targets"`
	InjectionSites                     json.RawMessage `json:"injection_sites"`
	CacheLTO                           json.RawMessage `json:"cache_lto"`
	Output                             json.RawMessage `json:"output"`
	Inputs                             json.RawMessage `json:"inputs"`
	Producer                           json.RawMessage `json:"producer"`
	Validator                          json.RawMessage `json:"validator"`
	Invalidation                       json.RawMessage `json:"invalidation"`
}

type detachedToolV1 struct {
	Name            string `json:"name"`
	SemanticVersion string `json:"semantic_version"`
	SourceSHA256    string `json:"source_sha256"`
	Command         string `json:"command"`
	ExitCode        int    `json:"exit_code"`
}

// ValidateDetachedV1 validates one closed runtime-object-trust transaction.
// It does not accept or discover a repository root, path, environment value,
// external provider, or network input.
func ValidateDetachedV1(
	inventoryRaw []byte,
	evidenceRaw []byte,
	binaryRaw []byte,
) (DetachedValidationV1, error) {
	var result DetachedValidationV1
	inventory, bundle, err := validateInventoryV1(inventoryRaw, "")
	if err != nil {
		return result, fmt.Errorf("RTM2301 detached inventory: %w", err)
	}
	evidence, err := decodeDetachedEvidenceV1(evidenceRaw)
	if err != nil {
		return result, err
	}
	preimages, err := detachedTrustedPreimagesV1(bundle)
	if err != nil {
		return result, err
	}
	facts, err := validateELFV1(binaryRaw, evidence.Profile, bundle, preimages)
	if err != nil {
		return result, fmt.Errorf("RTM2304 detached ELF: %w", err)
	}
	if err := validateDetachedEvidenceV1(
		inventory,
		bundle,
		evidence,
		facts,
		inventoryRaw,
		binaryRaw,
	); err != nil {
		return result, err
	}
	return DetachedValidationV1{
		InventorySHA256: sha256.Sum256(inventoryRaw),
		EvidenceSHA256:  sha256.Sum256(evidenceRaw),
		BinarySHA256:    sha256.Sum256(binaryRaw),
		ManifestSHA256:  bundle.ManifestDigest,
		Profile:         evidence.Profile,
		Commit:          evidence.Commit,
	}, nil
}

func decodeDetachedEvidenceV1(raw []byte) (detachedEvidenceV1, error) {
	var evidence detachedEvidenceV1
	if len(raw) == 0 || len(raw) > detachedEvidenceByteLimitV1 {
		return evidence, fmt.Errorf("RTM2302 detached evidence extent is invalid")
	}
	var generic any
	if err := strictjson.DecodeUseNumber(raw, &generic, strictjson.DefaultLimits()); err != nil {
		return evidence, fmt.Errorf("RTM2302 detached evidence strict decode: %w", err)
	}
	canonical, err := json.Marshal(generic)
	if err != nil {
		return evidence, fmt.Errorf("RTM2302 detached evidence canonical marshal: %w", err)
	}
	canonical = append(canonical, '\n')
	if !bytes.Equal(raw, canonical) {
		return evidence, fmt.Errorf("RTM2302 detached evidence is not canonical JSON")
	}
	var root map[string]json.RawMessage
	if err := strictjson.Decode(raw, &root, strictjson.DefaultLimits()); err != nil {
		return evidence, fmt.Errorf("RTM2302 detached evidence object decode: %w", err)
	}
	if !detachedExactKeysV1(root, detachedEvidenceKeysV1) {
		return evidence, fmt.Errorf("RTM2302 detached evidence top-level closure mismatch")
	}
	if err := strictjson.Decode(raw, &evidence, strictjson.DefaultLimits()); err != nil {
		return evidence, fmt.Errorf("RTM2302 detached evidence typed decode: %w", err)
	}
	return evidence, nil
}

func detachedTrustedPreimagesV1(
	bundle runtimeobjecttrust.EmbeddedBundleV1,
) ([]*tobj.Object, error) {
	units, err := buildruntime.BuildRuntimeTrustedUnitsV1()
	if err != nil {
		return nil, fmt.Errorf("RTM2303 rebuild trusted units: %w", err)
	}
	if len(units) != len(bundle.Manifest.Entries) ||
		len(units) != len(bundle.Declarations) {
		return nil, fmt.Errorf("RTM2303 trusted-unit cardinality mismatch")
	}
	objects := make([]*tobj.Object, len(units))
	for index, unit := range units {
		entry := bundle.Manifest.Entries[index]
		if unit.Object == nil || unit.Role != uint32(entry.Role) ||
			unit.Profile != uint32(entry.Profile) ||
			unit.Target != uint32(entry.Target) ||
			unit.GeneratorVersion != entry.GeneratorVersion ||
			unit.EvidenceStopSyscallOffset != entry.EvidenceStopSyscallOffset {
			return nil, fmt.Errorf("RTM2303 trusted-unit identity %d mismatch", index)
		}
		wire, err := tobj.MarshalObject(unit.Object)
		if err != nil {
			return nil, fmt.Errorf("RTM2303 trusted-unit wire %d: %w", index, err)
		}
		first := int(entry.PrivilegedSiteFirst)
		last := first + int(entry.PrivilegedSiteCount)
		if first < 0 || last < first || last > len(bundle.Manifest.Sites) {
			return nil, fmt.Errorf("RTM2303 trusted-unit site range %d is invalid", index)
		}
		verified, err := runtimeobjecttrust.VerifyPreinjectionV1(
			wire,
			bundle.Declarations[index],
			entry,
			bundle.Manifest.Sites[first:last],
		)
		if err != nil {
			return nil, fmt.Errorf("RTM2303 trusted-unit preimage %d: %w", index, err)
		}
		objects[index] = verified.Object
	}
	return objects, nil
}

func validateDetachedEvidenceV1(
	inventory inventoryV1,
	bundle runtimeobjecttrust.EmbeddedBundleV1,
	evidence detachedEvidenceV1,
	facts elfFactsV1,
	inventoryRaw []byte,
	binaryRaw []byte,
) error {
	if evidence.Schema != "tetra.runtime-object-trust-manifest.evidence.v1" ||
		evidence.Status != "pass" || evidence.Target != "linux-x64" ||
		evidence.TargetID != 1 ||
		(evidence.Profile != "standalone" && evidence.Profile != "kernel-combined") ||
		!commitPatternV1.MatchString(evidence.Commit) || evidence.Dirty ||
		evidence.ManifestBytes != inventory.ManifestBytes ||
		evidence.OrdinaryTransformVersion != 1 {
		return fmt.Errorf("RTM2305 detached evidence fixed identity mismatch")
	}
	for _, row := range []struct {
		name string
		got  string
		want string
	}{
		{"manifest", evidence.ManifestSHA256, inventory.ManifestSHA256},
		{"toolchain contract", evidence.ToolchainContractSHA256, inventory.ToolchainContractSHA256},
		{"RTM architecture contract", evidence.RTMArchitectureContractSHA256, inventory.RTMArchitectureContractSHA256},
		{"object-contract registry schema", evidence.ObjectContractRegistrySchemaSHA256, inventory.ObjectContractRegistrySchemaSHA256},
		{"producer set", evidence.ProducerSetSHA256, inventory.ProducerSetSHA256},
		{"capability union", evidence.CapabilityUnionSHA256, digestStringV1(facts.CapabilityUnion)},
	} {
		if row.got != row.want {
			return fmt.Errorf("RTM2305 detached evidence %s mismatch", row.name)
		}
	}
	if err := detachedRequireJSONEqualV1(
		"selected entries",
		evidence.SelectedEntries,
		facts.SelectedEntries,
	); err != nil {
		return err
	}
	if err := detachedRequireJSONEqualV1(
		"resolved closed targets",
		evidence.ResolvedClosedTargets,
		facts.ResolvedClosedTargets,
	); err != nil {
		return err
	}
	if err := detachedRequireJSONEqualV1(
		"injection sites",
		evidence.InjectionSites,
		facts.InjectionSites,
	); err != nil {
		return err
	}
	if err := detachedRequireJSONEqualV1("output", evidence.Output, facts.Output); err != nil {
		return err
	}
	cache := map[string]any{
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
	}
	if err := detachedRequireJSONEqualV1("cache/LTO", evidence.CacheLTO, cache); err != nil {
		return err
	}
	producer := map[string]any{
		"command":          "linker.LinkLinuxX64RuntimeTrustV1",
		"exit_code":        0,
		"name":             "tetra-linux-x64-runtime-trust-linker",
		"semantic_version": "1.0.0",
		"source_sha256":    inventory.ProducerSetSHA256,
	}
	if err := detachedRequireJSONEqualV1("producer", evidence.Producer, producer); err != nil {
		return err
	}
	if err := validateDetachedValidatorToolV1(evidence.Validator, evidence.Profile); err != nil {
		return err
	}
	if err := validateDetachedEvidenceInputsV1(
		evidence.Inputs,
		inventory,
		sha256.Sum256(inventoryRaw),
		sha256.Sum256(binaryRaw),
		evidence.Profile,
	); err != nil {
		return err
	}
	if err := detachedRequireJSONEqualV1("invalidation", evidence.Invalidation, []any{}); err != nil {
		return err
	}
	if bundle.ManifestDigest != sha256.Sum256(bundle.ManifestBytes) {
		return fmt.Errorf("RTM2305 startup-verified manifest digest drifted")
	}
	return nil
}

func validateDetachedValidatorToolV1(raw json.RawMessage, profile string) error {
	var root map[string]json.RawMessage
	if err := strictjson.Decode(raw, &root, strictjson.DefaultLimits()); err != nil ||
		!detachedExactKeysV1(
			root,
			[]string{"name", "semantic_version", "source_sha256", "command", "exit_code"},
		) {
		return fmt.Errorf("RTM2306 detached validator identity is not closed")
	}
	var tool detachedToolV1
	if err := strictjson.Decode(raw, &tool, strictjson.DefaultLimits()); err != nil {
		return fmt.Errorf("RTM2306 detached validator identity: %w", err)
	}
	digest, digestErr := parseDigestStringV1(tool.SourceSHA256)
	if tool.Name != "validate-runtime-object-trust-manifest" ||
		tool.SemanticVersion != "1.0.0" || tool.ExitCode != 0 ||
		tool.Command != detachedValidatorCommandV1(profile) ||
		digestErr != nil || digest == ([32]byte{}) {
		return fmt.Errorf("RTM2306 detached validator identity mismatch")
	}
	return nil
}

func validateDetachedEvidenceInputsV1(
	raw json.RawMessage,
	inventory inventoryV1,
	inventorySHA256 [32]byte,
	binarySHA256 [32]byte,
	profile string,
) error {
	var inputs []EvidenceInputV1
	if err := strictjson.Decode(raw, &inputs, strictjson.DefaultLimits()); err != nil {
		return fmt.Errorf("RTM2307 detached evidence inputs: %w", err)
	}
	sorted, err := sortedEvidenceInputsV1(inputs)
	if err != nil || len(sorted) != len(inputs) {
		return fmt.Errorf("RTM2307 detached evidence input closure is invalid")
	}
	byPath := make(map[string]EvidenceInputV1, len(inputs))
	generatedCount := 0
	externalCount := 0
	for index, input := range inputs {
		if input != sorted[index] || filepath.IsAbs(input.Path) ||
			strings.Contains(input.Path, "\\") {
			return fmt.Errorf("RTM2307 detached evidence input %d order/path mismatch", index)
		}
		clean := filepath.ToSlash(filepath.Clean(input.Path))
		if clean != input.Path || clean == "." || clean == ".." ||
			strings.HasPrefix(clean, "../") {
			return fmt.Errorf("RTM2307 detached evidence input %d path escapes closure", index)
		}
		switch input.Class {
		case "Existing":
		case "Generated":
			generatedCount++
		case "External":
			externalCount++
		default:
			return fmt.Errorf("RTM2307 detached evidence input %d class mismatch", index)
		}
		byPath[input.Path] = input
	}
	for _, want := range inventory.Inputs {
		if byPath[want.Path] != want {
			return fmt.Errorf("RTM2307 detached evidence omits inventory input %q", want.Path)
		}
	}
	inventoryPath := "docs/contracts/runtime/runtime-object-trust-manifest.v1.json"
	binaryPath := profile + "-linked-binary"
	if generatedCount != 1 || externalCount != 1 ||
		byPath[inventoryPath] != (EvidenceInputV1{
			Path: inventoryPath, Class: "Generated", SHA256: digestStringV1(inventorySHA256),
		}) ||
		byPath[binaryPath] != (EvidenceInputV1{
			Path: binaryPath, Class: "External", SHA256: digestStringV1(binarySHA256),
		}) {
		return fmt.Errorf("RTM2307 detached inventory/binary input binding mismatch")
	}
	return nil
}

func detachedValidatorCommandV1(profile string) string {
	binding := "${TETRA_STANDALONE_OUTPUT}"
	evidence := "docs/contracts/runtime/rtm-link-standalone-v1.json"
	if profile == "kernel-combined" {
		binding = "${TETRA_COMBINED_OUTPUT}"
		evidence = "docs/contracts/runtime/rtm-link-combined-v1.json"
	}
	return "go run ./tools/cmd/validate-runtime-object-trust-manifest --inventory " +
		"docs/contracts/runtime/runtime-object-trust-manifest.v1.json --binary " + binding +
		" --target linux-x64 --profile " + profile + " --evidence " + evidence
}

func detachedRequireJSONEqualV1(name string, raw json.RawMessage, want any) error {
	expected, err := canonicalJSONV1(want)
	if err != nil {
		return fmt.Errorf("RTM2305 encode expected %s: %w", name, err)
	}
	expected = expected[:len(expected)-1]
	if !bytes.Equal(raw, expected) {
		return fmt.Errorf("RTM2305 detached evidence %s mismatch", name)
	}
	return nil
}

func detachedExactKeysV1[T any](root map[string]T, want []string) bool {
	if len(root) != len(want) {
		return false
	}
	for _, name := range want {
		if _, ok := root[name]; !ok {
			return false
		}
	}
	return true
}
