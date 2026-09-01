package runtimeobjecttrustgen

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"sort"

	"tetra_language/compiler/internal/runtimeobjecttrust"
	"tetra_language/internal/strictjson"
)

func RenderInventoryV1(bundle BundleV1) ([]byte, error) {
	if len(bundle.LinuxManifestBytes) == 0 || len(bundle.LinuxManifest.Entries) != 4 ||
		len(bundle.Declarations) != 4 || len(bundle.Units) != 4 {
		return nil, fmt.Errorf("runtime trust generator: incomplete inventory bundle")
	}
	entries := make([]any, len(bundle.LinuxManifest.Entries))
	declarations := make([]any, len(bundle.Declarations))
	for index, entry := range bundle.LinuxManifest.Entries {
		entries[index] = inventoryEntryV1(entry)
		declarations[index] = inventoryDeclarationV1(index, bundle, entry)
	}
	denials := make([]any, 0, 4)
	for _, target := range denialTargetOrderV1() {
		raw := bundle.DenialManifestBytes[target]
		denials = append(denials, map[string]any{
			"entry_count":     0,
			"manifest_bytes":  len(raw),
			"manifest_sha256": prefixedDigestV1(sha256.Sum256(raw)),
			"site_count":      0,
			"target":          runtimeobjecttrust.TargetNameV1(target),
			"target_id":       int(target),
		})
	}
	inventory := map[string]any{
		"declarations":     declarations,
		"denial_manifests": denials,
		"entries":          entries,
		"generator": map[string]any{
			"command":             "go run ./tools/cmd/generate-runtime-object-trust-manifest --target linux-x64 --out-go compiler/internal/runtimeobjecttrust/generated_linux_x64_v1.go --inventory docs/contracts/runtime/runtime-object-trust-manifest.v1.json",
			"name":                "generate-runtime-object-trust-manifest",
			"producer_set_sha256": prefixedDigestV1(bundle.LinuxManifest.ProducerSetDigest),
			"semantic_version":    "1.0.0",
			"source_sha256":       prefixedDigestV1(bundle.GeneratorSourceDigest),
		},
		"inputs":         inventoryInputsV1(bundle),
		"manifest_bytes": len(bundle.LinuxManifestBytes),
		"manifest_sha256": prefixedDigestV1(
			sha256.Sum256(bundle.LinuxManifestBytes),
		),
		"object_contract_registry_schema_sha256": prefixedDigestV1(
			bundle.LinuxManifest.ObjectContractRegistrySchemaDigest,
		),
		"producer_set_sha256": prefixedDigestV1(
			bundle.LinuxManifest.ProducerSetDigest,
		),
		"rtm_architecture_contract_sha256": prefixedDigestV1(
			bundle.LinuxManifest.ArchitectureContractDigest,
		),
		"schema":     "tetra.runtime-object-trust-manifest.inventory.v1",
		"site_count": len(bundle.LinuxManifest.Sites),
		"target":     "linux-x64",
		"target_id":  1,
		"toolchain_contract_sha256": prefixedDigestV1(
			bundle.LinuxManifest.ToolchainContractDigest,
		),
	}
	raw, err := json.Marshal(inventory)
	if err != nil {
		return nil, fmt.Errorf("runtime trust generator: marshal inventory: %w", err)
	}
	canonical, err := strictjson.Canonicalize(raw)
	if err != nil {
		return nil, fmt.Errorf("runtime trust generator: canonicalize inventory: %w", err)
	}
	return canonical, nil
}

func inventoryEntryV1(entry runtimeobjecttrust.ManifestEntryV1) map[string]any {
	return map[string]any{
		"allowed_target_count":         entry.AllowedTargetCount,
		"allowed_target_set_sha256":    prefixedDigestV1(entry.AllowedTargetSetDigest),
		"canonical_reloc_bytes":        entry.CanonicalRelocBytes,
		"code_bytes":                   entry.CodeBytes,
		"code_sha256":                  prefixedDigestV1(entry.CodeDigest),
		"data_bytes":                   entry.DataBytes,
		"data_sha256":                  prefixedDigestV1(entry.DataDigest),
		"declaration_sha256":           prefixedDigestV1(entry.DeclarationDigest),
		"evidence_stop_syscall_offset": entry.EvidenceStopSyscallOffset,
		"flags":                        0,
		"generator_version":            entry.GeneratorVersion,
		"module":                       entry.Module,
		"module_name_bytes":            len(entry.Module),
		"object_format_id":             runtimeobjecttrust.ObjectFormatIDV1,
		"object_table_image_bytes":     entry.ObjectTableImageBytes,
		"object_table_image_sha256":    prefixedDigestV1(entry.ObjectTableImageDigest),
		"ordinary_reloc_count":         entry.OrdinaryRelocCount,
		"ordinary_reloc_sha256":        prefixedDigestV1(entry.OrdinaryRelocDigest),
		"preinjection_wire_bytes":      entry.PreinjectionWireBytes,
		"preinjection_wire_sha256":     prefixedDigestV1(entry.PreinjectionWireDigest),
		"privileged_site_count":        entry.PrivilegedSiteCount,
		"privileged_site_first":        entry.PrivilegedSiteFirst,
		"privileged_site_sha256":       prefixedDigestV1(entry.PrivilegedSiteDigest),
		"profile":                      int(entry.Profile),
		"rdata_bytes":                  entry.RDataBytes,
		"rdata_sha256":                 prefixedDigestV1(entry.RDataDigest),
		"requirement_bits":             fmt.Sprintf("0x%016x", entry.RequirementBits),
		"role":                         int(entry.Role),
		"target_id":                    int(entry.Target),
		"transform_version":            entry.TransformVersion,
	}
}

func inventoryDeclarationV1(
	index int,
	bundle BundleV1,
	entry runtimeobjecttrust.ManifestEntryV1,
) map[string]any {
	declaration := bundle.Declarations[index]
	rows := make([]any, len(bundle.Units[index].Object.RequirementProfile.Rows))
	for rowIndex, row := range bundle.Units[index].Object.RequirementProfile.Rows {
		rows[rowIndex] = map[string]any{
			"digest": prefixedDigestV1(row.Digest),
			"flags":  0,
			"kind":   int(row.Kind),
		}
	}
	targets := make([]any, len(declaration.ClosedTargets))
	for targetIndex, target := range declaration.ClosedTargets {
		targets[targetIndex] = map[string]any{
			"call_abi_sha256": prefixedDigestV1(target.CallABIDigest),
			"contract_sha256": prefixedDigestV1(target.ContractDigest),
			"name":            target.Name,
			"namespace":       target.Namespace,
			"reloc_kind_mask": target.RelocKindMask,
			"use_mask":        target.UseMask,
		}
	}
	return map[string]any{
		"closed_targets":            targets,
		"declaration_sha256":        prefixedDigestV1(entry.DeclarationDigest),
		"entry_index":               index,
		"object_contract_rows":      rows,
		"object_table_image_sha256": prefixedDigestV1(entry.ObjectTableImageDigest),
		"requirement_bits":          fmt.Sprintf("0x%016x", entry.RequirementBits),
	}
}

func inventoryInputsV1(bundle BundleV1) []any {
	byPath := make(map[string]SourceRecordV1, len(bundle.ProducerRecords)+len(bundle.LinkerRecords))
	for _, record := range append(
		append([]SourceRecordV1(nil), bundle.ProducerRecords...),
		bundle.LinkerRecords...,
	) {
		byPath[record.Path] = record
	}
	paths := make([]string, 0, len(byPath))
	for path := range byPath {
		paths = append(paths, path)
	}
	sort.Slice(paths, func(i, j int) bool {
		return bytes.Compare([]byte(paths[i]), []byte(paths[j])) < 0
	})
	inputs := make([]any, len(paths))
	for index, path := range paths {
		inputs[index] = map[string]any{
			"class":  "Existing",
			"path":   path,
			"sha256": prefixedDigestV1(byPath[path].Digest),
		}
	}
	return inputs
}

func prefixedDigestV1(digest [32]byte) string {
	return "sha256:" + hex.EncodeToString(digest[:])
}
