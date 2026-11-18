package cache

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"io"
	"sort"
	"strings"

	"tetra_language/compiler/internal/callabi"
	"tetra_language/compiler/internal/format/tobj"
	"tetra_language/internal/strictjson"
)

const IncrementalModuleSummarySchemaVersion = "tetra.incremental.module_summary.v4"

type IncrementalModuleSummaryInput struct {
	Module             string
	Target             string
	BuildTag           string
	Source             []byte
	DependencyHash     [32]byte
	PublicAPIHash      string
	ExternalCallees    []string
	ExternalTypeDeps   []string
	RequirementProfile tobj.ObjectRequirementProfileV1
}

type IncrementalObjectContractRowV1 struct {
	Kind   uint32 `json:"kind"`
	Digest string `json:"digest"`
}

type IncrementalModuleSummary struct {
	SchemaVersion                 string                           `json:"schema_version"`
	MemoryCallABI                 string                           `json:"memory_call_abi"`
	PrivacyCallABI                string                           `json:"privacy_call_abi"`
	Module                        string                           `json:"module"`
	Target                        string                           `json:"target"`
	BuildTag                      string                           `json:"build_tag,omitempty"`
	SourceHash                    string                           `json:"source_hash"`
	DependencyHash                string                           `json:"dependency_hash"`
	PublicAPIHash                 string                           `json:"public_api_hash"`
	ExternalCallees               []string                         `json:"external_callees,omitempty"`
	ExternalTypeDeps              []string                         `json:"external_type_deps,omitempty"`
	ObjectFormat                  string                           `json:"object_format"`
	ObjectRequirementSchema       string                           `json:"object_requirement_schema"`
	ObjectRequirementBits         uint64                           `json:"object_requirement_bits"`
	ObjectContractTableHash       string                           `json:"object_contract_table_sha256"`
	ObjectContractRows            []IncrementalObjectContractRowV1 `json:"object_contract_rows"`
	RuntimeObjectManifestHash     string                           `json:"runtime_object_manifest_sha256"`
	RuntimeObjectProducerSetHash  string                           `json:"runtime_object_producer_set_sha256"`
	RuntimeObjectArchitectureHash string                           `json:"runtime_object_architecture_sha256"`
	RuntimeObjectRegistryHash     string                           `json:"runtime_object_registry_sha256"`
	RuntimeObjectTargetID         uint32                           `json:"runtime_object_target_id"`
	RuntimeObjectTransformVersion uint32                           `json:"runtime_object_transform_version"`
	ValidationRows                []string                         `json:"validation_rows"`
	CodegenConsumer               bool                             `json:"codegen_consumer"`
	LinkerConsumer                bool                             `json:"linker_consumer"`
}

func BuildIncrementalModuleSummary(
	input IncrementalModuleSummaryInput,
) (IncrementalModuleSummary, error) {
	profile := tobj.CloneObjectRequirementProfileV1(input.RequirementProfile)
	if err := tobj.ValidateObjectRequirementProfileV1(profile); err != nil {
		return IncrementalModuleSummary{}, fmt.Errorf(
			"incremental module summary: invalid object requirement profile: %w",
			err,
		)
	}
	if profile.Target != input.Target {
		return IncrementalModuleSummary{}, fmt.Errorf(
			"incremental module summary: requirement target %q does not match %q",
			profile.Target,
			input.Target,
		)
	}
	tableDigest, err := tobj.ObjectContractTableDigestV1(profile)
	if err != nil {
		return IncrementalModuleSummary{}, fmt.Errorf(
			"incremental module summary: object contract table: %w",
			err,
		)
	}
	contractRows := make(
		[]IncrementalObjectContractRowV1,
		len(profile.Rows),
	)
	for index, row := range profile.Rows {
		contractRows[index] = IncrementalObjectContractRowV1{
			Kind: uint32(row.Kind), Digest: tobj.FormatContractDigest(row.Digest),
		}
	}
	runtimeTrust, err := currentRuntimeTrustCacheIdentityV1(input.Target)
	if err != nil {
		return IncrementalModuleSummary{}, fmt.Errorf(
			"incremental module summary: runtime object trust: %w",
			err,
		)
	}
	sourceHash := sha256.Sum256(input.Source)
	summary := IncrementalModuleSummary{
		SchemaVersion:                 IncrementalModuleSummarySchemaVersion,
		MemoryCallABI:                 callabi.MemoryCallABIContractDigestV3,
		PrivacyCallABI:                callabi.PrivacyCallABIContractDigestV1,
		Module:                        input.Module,
		Target:                        input.Target,
		BuildTag:                      input.BuildTag,
		SourceHash:                    formatSummaryHash(sourceHash),
		DependencyHash:                formatSummaryHash(input.DependencyHash),
		PublicAPIHash:                 input.PublicAPIHash,
		ExternalCallees:               append([]string(nil), input.ExternalCallees...),
		ExternalTypeDeps:              append([]string(nil), input.ExternalTypeDeps...),
		ObjectFormat:                  tobj.ObjectFormatIdentityV9,
		ObjectRequirementSchema:       tobj.ObjectRequirementProfileSchemaV1,
		ObjectRequirementBits:         uint64(profile.Requirements),
		ObjectContractTableHash:       formatSummaryHash(tableDigest),
		ObjectContractRows:            contractRows,
		RuntimeObjectManifestHash:     formatSummaryHash(runtimeTrust.ManifestDigest),
		RuntimeObjectProducerSetHash:  formatSummaryHash(runtimeTrust.ProducerSetDigest),
		RuntimeObjectArchitectureHash: formatSummaryHash(runtimeTrust.ArchitectureDigest),
		RuntimeObjectRegistryHash:     formatSummaryHash(runtimeTrust.RegistrySchemaDigest),
		RuntimeObjectTargetID:         runtimeTrust.TargetID,
		RuntimeObjectTransformVersion: runtimeTrust.TransformVersion,
		ValidationRows: []string{
			"source_hash",
			"dependency_hash_contract",
			"public_api_hash",
			"cross_module_signature_inputs",
			"memory_call_abi_v3",
			"privacy_call_abi_v1",
			"tobj_v8_requirement_bits",
			"object_contract_dependency_rows",
			"object_contract_table_digest",
			"runtime_object_manifest_digest",
			"runtime_object_producer_set_digest",
			"runtime_object_architecture_digest",
			"runtime_object_registry_digest",
			"runtime_object_target_transform",
			"non_consumer_boundary",
		},
		CodegenConsumer: false,
		LinkerConsumer:  false,
	}
	summary = canonicalIncrementalModuleSummary(summary)
	if err := ValidateIncrementalModuleSummary(summary); err != nil {
		return IncrementalModuleSummary{}, err
	}
	return summary, nil
}

func MarshalIncrementalModuleSummary(summary IncrementalModuleSummary) ([]byte, error) {
	summary = canonicalIncrementalModuleSummary(summary)
	if err := ValidateIncrementalModuleSummary(summary); err != nil {
		return nil, err
	}
	out, err := json.Marshal(summary)
	if err != nil {
		return nil, fmt.Errorf("incremental module summary: marshal: %w", err)
	}
	return out, nil
}

func ParseIncrementalModuleSummary(raw []byte) (IncrementalModuleSummary, error) {
	dec := strictjson.NewDecoder(raw, strictjson.DefaultLimits())
	var summary IncrementalModuleSummary
	if err := dec.Decode(&summary); err != nil {
		return IncrementalModuleSummary{}, fmt.Errorf(
			"incremental module summary: decode: %w",
			err,
		)
	}
	if err := dec.Decode(&struct{}{}); err != io.EOF {
		if err == nil {
			return IncrementalModuleSummary{}, fmt.Errorf(
				"incremental module summary: trailing JSON value",
			)
		}
		return IncrementalModuleSummary{}, fmt.Errorf(
			"incremental module summary: trailing JSON: %w",
			err,
		)
	}
	summary = canonicalIncrementalModuleSummary(summary)
	if err := ValidateIncrementalModuleSummary(summary); err != nil {
		return IncrementalModuleSummary{}, err
	}
	return summary, nil
}

func ValidateIncrementalModuleSummary(summary IncrementalModuleSummary) error {
	if summary.SchemaVersion != IncrementalModuleSummarySchemaVersion {
		return fmt.Errorf(
			"incremental module summary: schema_version = %q, want %q",
			summary.SchemaVersion,
			IncrementalModuleSummarySchemaVersion,
		)
	}
	if summary.MemoryCallABI != callabi.MemoryCallABIContractDigestV3 {
		return fmt.Errorf(
			"incremental module summary: memory_call_abi = %q, want %q",
			summary.MemoryCallABI,
			callabi.MemoryCallABIContractDigestV3,
		)
	}
	if summary.PrivacyCallABI != callabi.PrivacyCallABIContractDigestV1 {
		return fmt.Errorf(
			"incremental module summary: privacy_call_abi = %q, want %q",
			summary.PrivacyCallABI,
			callabi.PrivacyCallABIContractDigestV1,
		)
	}
	if summary.ObjectFormat != tobj.ObjectFormatIdentityV9 {
		return fmt.Errorf(
			"incremental module summary: object_format = %q, want %q",
			summary.ObjectFormat,
			tobj.ObjectFormatIdentityV9,
		)
	}
	if summary.ObjectRequirementSchema != tobj.ObjectRequirementProfileSchemaV1 {
		return fmt.Errorf(
			"incremental module summary: object_requirement_schema = %q, want %q",
			summary.ObjectRequirementSchema,
			tobj.ObjectRequirementProfileSchemaV1,
		)
	}
	if strings.TrimSpace(summary.Module) == "" {
		return fmt.Errorf("incremental module summary: missing module")
	}
	if strings.TrimSpace(summary.Target) == "" {
		return fmt.Errorf("incremental module summary: missing target")
	}
	for name, value := range map[string]string{
		"source_hash":     summary.SourceHash,
		"dependency_hash": summary.DependencyHash,
		"public_api_hash": summary.PublicAPIHash,
	} {
		if strings.TrimSpace(value) == "" {
			return fmt.Errorf("incremental module summary: missing %s", name)
		}
		if !strings.HasPrefix(value, "sha256:") {
			return fmt.Errorf(
				"incremental module summary: %s must use sha256: prefix",
				name,
			)
		}
	}
	for _, name := range summary.ExternalCallees {
		if strings.TrimSpace(name) == "" {
			return fmt.Errorf("incremental module summary: empty external callee")
		}
	}
	for _, name := range summary.ExternalTypeDeps {
		if strings.TrimSpace(name) == "" {
			return fmt.Errorf(
				"incremental module summary: empty external type dependency",
			)
		}
	}
	profile := tobj.ObjectRequirementProfileV1{
		Schema:       summary.ObjectRequirementSchema,
		Target:       summary.Target,
		Requirements: tobj.ObjectRequirementV1(summary.ObjectRequirementBits),
		Rows: make(
			[]tobj.ObjectRequirementRowIdentityV1,
			len(summary.ObjectContractRows),
		),
	}
	for index, row := range summary.ObjectContractRows {
		digest, err := tobj.ParseContractDigest(row.Digest)
		if err != nil {
			return fmt.Errorf(
				"incremental module summary: object contract row %d: %w",
				index,
				err,
			)
		}
		profile.Rows[index] = tobj.ObjectRequirementRowIdentityV1{
			Kind: tobj.ObjectContractKindV1(row.Kind), Digest: digest,
		}
	}
	if err := tobj.ValidateObjectRequirementProfileV1(profile); err != nil {
		return fmt.Errorf(
			"incremental module summary: invalid object contract dependency rows: %w",
			err,
		)
	}
	tableDigest, err := tobj.ObjectContractTableDigestV1(profile)
	if err != nil {
		return fmt.Errorf(
			"incremental module summary: object contract table: %w",
			err,
		)
	}
	if summary.ObjectContractTableHash != formatSummaryHash(tableDigest) {
		return fmt.Errorf(
			"incremental module summary: object contract table digest mismatch",
		)
	}
	runtimeTrust, err := currentRuntimeTrustCacheIdentityV1(summary.Target)
	if err != nil {
		return fmt.Errorf("incremental module summary: runtime object trust: %w", err)
	}
	if summary.RuntimeObjectManifestHash != formatSummaryHash(runtimeTrust.ManifestDigest) ||
		summary.RuntimeObjectProducerSetHash != formatSummaryHash(runtimeTrust.ProducerSetDigest) ||
		summary.RuntimeObjectArchitectureHash != formatSummaryHash(runtimeTrust.ArchitectureDigest) ||
		summary.RuntimeObjectRegistryHash != formatSummaryHash(runtimeTrust.RegistrySchemaDigest) ||
		summary.RuntimeObjectTargetID != runtimeTrust.TargetID ||
		summary.RuntimeObjectTransformVersion != runtimeTrust.TransformVersion {
		return fmt.Errorf("incremental module summary: runtime object trust identity mismatch")
	}
	for _, row := range []string{
		"source_hash",
		"dependency_hash_contract",
		"public_api_hash",
		"cross_module_signature_inputs",
		"memory_call_abi_v3",
		"tobj_v8_requirement_bits",
		"object_contract_dependency_rows",
		"object_contract_table_digest",
		"runtime_object_manifest_digest",
		"runtime_object_producer_set_digest",
		"runtime_object_architecture_digest",
		"runtime_object_registry_digest",
		"runtime_object_target_transform",
		"non_consumer_boundary",
	} {
		if !summaryHasString(summary.ValidationRows, row) {
			return fmt.Errorf(
				"incremental module summary: missing validation row %q",
				row,
			)
		}
	}
	if summary.CodegenConsumer {
		return fmt.Errorf(
			"incremental module summary: codegen consumer is not supported for evidence-only summary",
		)
	}
	if summary.LinkerConsumer {
		return fmt.Errorf(
			"incremental module summary: linker consumer is not supported for evidence-only summary",
		)
	}
	return nil
}

func canonicalIncrementalModuleSummary(
	summary IncrementalModuleSummary,
) IncrementalModuleSummary {
	summary.ExternalCallees = canonicalSummaryStrings(summary.ExternalCallees)
	summary.ExternalTypeDeps = canonicalSummaryStrings(summary.ExternalTypeDeps)
	summary.ValidationRows = canonicalSummaryStrings(summary.ValidationRows)
	return summary
}

func canonicalSummaryStrings(values []string) []string {
	out := make([]string, 0, len(values))
	seen := map[string]bool{}
	for _, value := range values {
		trimmed := strings.TrimSpace(value)
		if trimmed == "" || seen[trimmed] {
			continue
		}
		seen[trimmed] = true
		out = append(out, trimmed)
	}
	sort.Strings(out)
	return out
}

func summaryHasString(values []string, want string) bool {
	for _, value := range values {
		if value == want {
			return true
		}
	}
	return false
}

func formatSummaryHash(hash [32]byte) string {
	return fmt.Sprintf("sha256:%x", hash)
}
