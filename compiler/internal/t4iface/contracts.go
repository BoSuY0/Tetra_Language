package t4iface

import (
	"bytes"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"sort"
	"strings"
	"tetra_language/internal/strictjson"

	"tetra_language/compiler/internal/callabi"
	"tetra_language/compiler/internal/releasecontract"
	"tetra_language/compiler/internal/runtimeabi"
	"tetra_language/compiler/internal/semantics/model"
)

const (
	InterfaceContractsSchemaV1   = "tetra.interface.function-contracts.v1"
	InterfaceContractsSchemaV2   = "tetra.interface.function-contracts.v2"
	InterfaceContractsSchemaV3   = "tetra.interface.function-contracts.v3"
	InterfaceContractsSchemaV4   = "tetra.interface.function-contracts.v4"
	InterfaceContractsSchemaV5   = "tetra.interface.function-contracts.v5"
	InterfaceContractsSchemaV6   = "tetra.interface.function-contracts.v6"
	LegacyContractBlockBeginV1   = "// tetra-interface-contracts-v1-begin"
	LegacyContractBlockEndV1     = "// tetra-interface-contracts-v1-end"
	ContractBlockBeginV2         = "// tetra-interface-contracts-v2-begin"
	ContractBlockEndV2           = "// tetra-interface-contracts-v2-end"
	LegacyContractBlockBeginV2   = ContractBlockBeginV2
	LegacyContractBlockEndV2     = ContractBlockEndV2
	ContractBlockBeginV3         = "// tetra-interface-contracts-v3-begin"
	ContractBlockEndV3           = "// tetra-interface-contracts-v3-end"
	ContractBlockBeginV4         = "// tetra-interface-contracts-v4-begin"
	ContractBlockEndV4           = "// tetra-interface-contracts-v4-end"
	ContractBlockBeginV5         = "// tetra-interface-contracts-v5-begin"
	ContractBlockEndV5           = "// tetra-interface-contracts-v5-end"
	ContractBlockBeginV6         = "// tetra-interface-contracts-v6-begin"
	ContractBlockEndV6           = "// tetra-interface-contracts-v6-end"
	ContractBlockBegin           = ContractBlockBeginV6
	ContractBlockEnd             = ContractBlockEndV6
	ContractBlockLineLength      = 76
	MaxDecodedContractBlockBytes = 4 * 1024 * 1024
)

var ErrContractBlockMissing = errors.New("missing function-contract block")

type ReleaseDescriptorPoolV1 = releasecontract.ReleaseDescriptorPoolV1

type InterfaceFunctionContractsV1 struct {
	Schema                   string `json:"schema"`
	Module                   string `json:"module"`
	ReleaseABI               string `json:"release_abi,omitempty"`
	OwnerTokenABI            string `json:"owner_token_abi,omitempty"`
	MemoryCallABI            string `json:"memory_call_abi"`
	PrivacyCallABI           string `json:"privacy_call_abi,omitempty"`
	ActorRelationsABI        string `json:"actor_relations_abi"`
	ActorRelationsSourceAPI  string `json:"actor_relations_source_api"`
	ActorSystemMessageSchema string `json:"actor_system_message_schema"`

	SupervisorFactoryRegistry     string     `json:"supervisor_factory_registry,omitempty"`
	SupervisorFactoryRuntimeOwner string     `json:"supervisor_factory_runtime_owner,omitempty"`
	StructuredScope               *scopeIDV1 `json:"structured_scope,omitempty"`

	ReleaseDescriptorPool *ReleaseDescriptorPoolV1      `json:"release_descriptor_pool,omitempty"`
	Functions             []InterfaceFunctionContractV1 `json:"functions"`
}

type InterfaceFunctionContractV1 struct {
	Name                   string                   `json:"name"`
	Digest                 string                   `json:"digest"`
	RequiresMemDomain      bool                     `json:"requires_mem_domain"`
	RequiresPrivacyContext bool                     `json:"requires_privacy_context,omitempty"`
	PrivacyCallABIContract string                   `json:"privacy_call_abi_contract,omitempty"`
	LogicalCallABIDigest   string                   `json:"logical_call_abi_digest,omitempty"`
	Contract               model.FunctionContractV1 `json:"contract"`
}

func EncodeInterfaceContractBlock(report InterfaceFunctionContractsV1) ([]byte, error) {
	report = canonicalInterfaceContractReport(report)
	bindCurrentActorRelationsMetadataV1(&report)
	if err := ValidateInterfaceContractBlock(report); err != nil {
		return nil, err
	}
	payload, err := json.Marshal(report)
	if err != nil {
		return nil, err
	}
	encoded := base64.RawURLEncoding.EncodeToString(payload)
	begin, end := interfaceContractBlockMarkers(report.Schema)
	var out bytes.Buffer
	out.WriteString(begin)
	out.WriteByte('\n')
	for len(encoded) > ContractBlockLineLength {
		out.WriteString("// ")
		out.WriteString(encoded[:ContractBlockLineLength])
		out.WriteByte('\n')
		encoded = encoded[ContractBlockLineLength:]
	}
	if encoded != "" {
		out.WriteString("// ")
		out.WriteString(encoded)
		out.WriteByte('\n')
	}
	out.WriteString(end)
	out.WriteByte('\n')
	return out.Bytes(), nil
}

func DecodeInterfaceContractBlock(raw []byte) (InterfaceFunctionContractsV1, error) {
	payload, markerSchema, err := extractInterfaceContractPayload(raw)
	if err != nil {
		return InterfaceFunctionContractsV1{}, err
	}
	decoded, err := base64.RawURLEncoding.DecodeString(payload)
	if err != nil {
		return InterfaceFunctionContractsV1{}, fmt.Errorf(
			"invalid interface contract block base64: %w",
			err,
		)
	}
	if len(decoded) > MaxDecodedContractBlockBytes {
		return InterfaceFunctionContractsV1{}, fmt.Errorf(
			"decoded interface contract block exceeds %d bytes",
			MaxDecodedContractBlockBytes,
		)
	}
	var report InterfaceFunctionContractsV1
	if err := strictjson.DecodeExtensible(
		decoded,
		&report,
		strictjson.DefaultLimits(),
	); err != nil {
		return InterfaceFunctionContractsV1{}, fmt.Errorf(
			"decode interface contract JSON: %w",
			err,
		)
	}
	if report.Schema != markerSchema {
		return InterfaceFunctionContractsV1{}, fmt.Errorf(
			"interface contract block markers for %q do not match report schema %q",
			markerSchema,
			report.Schema,
		)
	}
	if err := ValidateInterfaceContractBlock(report); err != nil {
		return InterfaceFunctionContractsV1{}, err
	}
	if err := validateActorRelationsMetadataV1(report, true); err != nil {
		return InterfaceFunctionContractsV1{}, err
	}
	if err := validateSupervisorFactoryMetadataV1(report, false); err != nil {
		return InterfaceFunctionContractsV1{}, err
	}
	report = canonicalInterfaceContractReport(report)
	return report, nil
}

func ValidateInterfaceContractBlock(
	report InterfaceFunctionContractsV1,
	expectedModule ...string,
) error {
	if report.Schema == InterfaceContractsSchemaV2 ||
		report.Schema == InterfaceContractsSchemaV3 ||
		report.Schema == InterfaceContractsSchemaV4 ||
		report.Schema == InterfaceContractsSchemaV5 {
		return fmt.Errorf(
			"interface contract schema %s is stale; regenerate for v6",
			strings.TrimPrefix(report.Schema, "tetra.interface.function-contracts."),
		)
	}
	if report.Schema != InterfaceContractsSchemaV6 {
		return fmt.Errorf("interface contract schema %q, want %q",
			report.Schema,
			InterfaceContractsSchemaV6,
		)
	}
	if report.OwnerTokenABI != callabi.OwnerTokenABIContractSchemaV1 {
		return fmt.Errorf(
			"interface owner token ABI %q, want %q",
			report.OwnerTokenABI,
			callabi.OwnerTokenABIContractSchemaV1,
		)
	}
	if report.MemoryCallABI != callabi.MemoryCallABIContractDigestV3 {
		return fmt.Errorf(
			"interface memory CallABI %q, want %q",
			report.MemoryCallABI,
			callabi.MemoryCallABIContractDigestV3,
		)
	}
	if err := validateActorRelationsMetadataV1(report, false); err != nil {
		return err
	}
	if err := validateSupervisorFactoryMetadataV1(report, false); err != nil {
		return err
	}
	if err := ValidateStructuredScopeInterfaceIdentityV1(report.StructuredScope); err != nil {
		return err
	}
	if strings.TrimSpace(report.Module) == "" {
		return fmt.Errorf("interface contract module is empty")
	}
	if len(expectedModule) > 0 && expectedModule[0] != "" &&
		report.Module != expectedModule[0] {
		return fmt.Errorf("interface contract module %q does not match %q",
			report.Module,
			expectedModule[0],
		)
	}
	seen := map[string]struct{}{}
	requiresPrivacyReport := false
	for _, fn := range report.Functions {
		if strings.TrimSpace(fn.Name) == "" {
			return fmt.Errorf("interface contract function name is empty")
		}
		if _, ok := seen[fn.Name]; ok {
			return fmt.Errorf("duplicate interface contract function %q", fn.Name)
		}
		seen[fn.Name] = struct{}{}
		if err := validateDigestFormat(fn.Digest); err != nil {
			return err
		}
		if fn.Contract.Name != fn.Name {
			return fmt.Errorf("interface contract entry %q embeds contract for %q",
				fn.Name,
				fn.Contract.Name,
			)
		}
		if fn.Contract.Digest != fn.Digest {
			return fmt.Errorf(
				"interface contract %q digest field %q, contract digest %q",
				fn.Name,
				fn.Digest,
				fn.Contract.Digest,
			)
		}
		if err := model.ValidateFunctionContractV1(fn.Contract); err != nil {
			return fmt.Errorf("interface contract %q: %w", fn.Name, err)
		}
		requiresMemDomain := functionContractRequiresMemoryDomain(fn.Contract)
		requiresPrivacyContext := functionContractRequiresPrivacyContext(fn.Contract)
		if fn.RequiresMemDomain != requiresMemDomain {
			return fmt.Errorf(
				"interface contract %q requires_mem_domain = %t, want %t from normalized effects",
				fn.Name,
				fn.RequiresMemDomain,
				requiresMemDomain,
			)
		}
		if fn.RequiresPrivacyContext != requiresPrivacyContext {
			return fmt.Errorf(
				("interface contract %q requires_privacy_context = %t, want %t " +
					"from normalized effects"),
				fn.Name,
				fn.RequiresPrivacyContext,
				requiresPrivacyContext,
			)
		}
		if requiresPrivacyContext {
			requiresPrivacyReport = true
			if fn.PrivacyCallABIContract != callabi.PrivacyCallABIContractDigestV1 {
				return fmt.Errorf(
					"interface contract %q privacy CallABI contract %q, want %q",
					fn.Name,
					fn.PrivacyCallABIContract,
					callabi.PrivacyCallABIContractDigestV1,
				)
			}
		} else if fn.PrivacyCallABIContract != "" {
			return fmt.Errorf(
				"interface contract %q carries privacy CallABI metadata without privacy",
				fn.Name,
			)
		}
		if requiresMemDomain || requiresPrivacyContext {
			expected, err := callabi.DeriveLogicalCallABIDigestV3(
				callabi.LogicalCallABIRequestV3{
					FunctionContractDigest: fn.Digest,
					RequiresMemDomain:      requiresMemDomain,
					RequiresPrivacyContext: requiresPrivacyContext,
				},
			)
			if err != nil {
				return fmt.Errorf("interface contract %q logical CallABI: %w", fn.Name, err)
			}
			if fn.LogicalCallABIDigest != expected {
				return fmt.Errorf(
					"interface contract %q logical CallABI digest %q, want %q",
					fn.Name,
					fn.LogicalCallABIDigest,
					expected,
				)
			}
		} else if fn.LogicalCallABIDigest != "" {
			return fmt.Errorf(
				("interface contract %q carries logical CallABI digest without normalized " +
					"'mem' or 'privacy' effect"),
				fn.Name,
			)
		}
	}
	if requiresPrivacyReport {
		if report.PrivacyCallABI != callabi.PrivacyCallABIContractDigestV1 {
			return fmt.Errorf(
				"interface privacy CallABI %q, want %q",
				report.PrivacyCallABI,
				callabi.PrivacyCallABIContractDigestV1,
			)
		}
	} else if report.PrivacyCallABI != "" {
		return fmt.Errorf("interface carries privacy CallABI without a privacy function")
	}
	return validateInterfaceReleaseContract(report)
}

func bindCurrentActorRelationsMetadataV1(report *InterfaceFunctionContractsV1) {
	if report.ActorRelationsABI == "" && report.ActorRelationsSourceAPI == "" &&
		report.ActorSystemMessageSchema == "" {
		report.ActorRelationsABI = runtimeabi.ActorRelationsPhysicalABISHA256V1
		report.ActorRelationsSourceAPI = runtimeabi.ActorRelationsSourceAPISHA256V1
		report.ActorSystemMessageSchema = runtimeabi.ActorRelationsSystemMessageSchemaV1
	}
}

func validateActorRelationsMetadataV1(
	report InterfaceFunctionContractsV1,
	required bool,
) error {
	allEmpty := report.ActorRelationsABI == "" && report.ActorRelationsSourceAPI == "" &&
		report.ActorSystemMessageSchema == ""
	if allEmpty && !required {
		return nil
	}
	if report.ActorRelationsABI != runtimeabi.ActorRelationsPhysicalABISHA256V1 {
		return fmt.Errorf(
			"interface Actor relations ABI %q, want %q",
			report.ActorRelationsABI,
			runtimeabi.ActorRelationsPhysicalABISHA256V1,
		)
	}
	if report.ActorRelationsSourceAPI != runtimeabi.ActorRelationsSourceAPISHA256V1 {
		return fmt.Errorf(
			"interface Actor relations source API %q, want %q",
			report.ActorRelationsSourceAPI,
			runtimeabi.ActorRelationsSourceAPISHA256V1,
		)
	}
	if report.ActorSystemMessageSchema != runtimeabi.ActorRelationsSystemMessageSchemaV1 {
		return fmt.Errorf(
			"interface Actor system-message schema %q, want %q",
			report.ActorSystemMessageSchema,
			runtimeabi.ActorRelationsSystemMessageSchemaV1,
		)
	}
	return nil
}

// BindSupervisorFactoryMetadataV1 marks an interface that declares restart
// factories or supervisor application specifications. Ordinary interfaces do
// not gain this requirement.
func BindSupervisorFactoryMetadataV1(report *InterfaceFunctionContractsV1) {
	if report == nil {
		return
	}
	report.SupervisorFactoryRegistry = runtimeabi.SupervisorFactoryRegistryPhysicalSHA256V1
	report.SupervisorFactoryRuntimeOwner = runtimeabi.SupervisorFactoryRuntimeOwnerSHA256V1
}

func validateSupervisorFactoryMetadataV1(
	report InterfaceFunctionContractsV1,
	required bool,
) error {
	allEmpty := report.SupervisorFactoryRegistry == "" && report.SupervisorFactoryRuntimeOwner == ""
	if allEmpty && !required {
		return nil
	}
	if report.SupervisorFactoryRegistry != runtimeabi.SupervisorFactoryRegistryPhysicalSHA256V1 {
		return fmt.Errorf(
			"interface Supervisor factory registry %q, want %q",
			report.SupervisorFactoryRegistry,
			runtimeabi.SupervisorFactoryRegistryPhysicalSHA256V1,
		)
	}
	if report.SupervisorFactoryRuntimeOwner != runtimeabi.SupervisorFactoryRuntimeOwnerSHA256V1 {
		return fmt.Errorf(
			"interface Supervisor factory Runtime owner %q, want %q",
			report.SupervisorFactoryRuntimeOwner,
			runtimeabi.SupervisorFactoryRuntimeOwnerSHA256V1,
		)
	}
	return nil
}

func HasInterfaceContractBlock(raw []byte) bool {
	return bytes.Contains(raw, []byte(ContractBlockBegin)) ||
		bytes.Contains(raw, []byte(ContractBlockEnd)) ||
		bytes.Contains(raw, []byte(ContractBlockBeginV5)) ||
		bytes.Contains(raw, []byte(ContractBlockEndV5)) ||
		bytes.Contains(raw, []byte(ContractBlockBeginV4)) ||
		bytes.Contains(raw, []byte(ContractBlockEndV4)) ||
		bytes.Contains(raw, []byte(ContractBlockBeginV3)) ||
		bytes.Contains(raw, []byte(ContractBlockEndV3)) ||
		bytes.Contains(raw, []byte(LegacyContractBlockBeginV2)) ||
		bytes.Contains(raw, []byte(LegacyContractBlockEndV2)) ||
		bytes.Contains(raw, []byte(LegacyContractBlockBeginV1)) ||
		bytes.Contains(raw, []byte(LegacyContractBlockEndV1))
}

func canonicalInterfaceContractReport(
	report InterfaceFunctionContractsV1,
) InterfaceFunctionContractsV1 {
	out := InterfaceFunctionContractsV1{
		Schema:                        strings.TrimSpace(report.Schema),
		Module:                        strings.TrimSpace(report.Module),
		ReleaseABI:                    strings.TrimSpace(report.ReleaseABI),
		OwnerTokenABI:                 strings.TrimSpace(report.OwnerTokenABI),
		MemoryCallABI:                 strings.TrimSpace(report.MemoryCallABI),
		PrivacyCallABI:                strings.TrimSpace(report.PrivacyCallABI),
		ActorRelationsABI:             strings.TrimSpace(report.ActorRelationsABI),
		ActorRelationsSourceAPI:       strings.TrimSpace(report.ActorRelationsSourceAPI),
		ActorSystemMessageSchema:      strings.TrimSpace(report.ActorSystemMessageSchema),
		SupervisorFactoryRegistry:     strings.TrimSpace(report.SupervisorFactoryRegistry),
		SupervisorFactoryRuntimeOwner: strings.TrimSpace(report.SupervisorFactoryRuntimeOwner),
		StructuredScope:               CloneStructuredScopeInterfaceIdentityV1(report.StructuredScope),
		Functions:                     append([]InterfaceFunctionContractV1(nil), report.Functions...),
	}
	if report.ReleaseDescriptorPool != nil {
		pool := releasecontract.CanonicalReleaseDescriptorPoolV1(
			*report.ReleaseDescriptorPool,
		)
		out.ReleaseDescriptorPool = &pool
	}
	sort.SliceStable(out.Functions, func(i, j int) bool {
		return out.Functions[i].Name < out.Functions[j].Name
	})
	return out
}

func extractInterfaceContractPayload(raw []byte) (string, string, error) {
	text := string(raw)
	if strings.Contains(text, LegacyContractBlockBeginV1) ||
		strings.Contains(text, LegacyContractBlockEndV1) {
		return "", "", fmt.Errorf(
			"interface contract block schema v1 is stale; regenerate for v6",
		)
	}
	type markerPair struct {
		begin  string
		end    string
		schema string
	}
	pairs := []markerPair{
		{
			begin:  ContractBlockBeginV6,
			end:    ContractBlockEndV6,
			schema: InterfaceContractsSchemaV6,
		},
		{
			begin:  ContractBlockBeginV5,
			end:    ContractBlockEndV5,
			schema: InterfaceContractsSchemaV5,
		},
		{
			begin:  ContractBlockBeginV4,
			end:    ContractBlockEndV4,
			schema: InterfaceContractsSchemaV4,
		},
		{
			begin:  ContractBlockBeginV3,
			end:    ContractBlockEndV3,
			schema: InterfaceContractsSchemaV3,
		},
		{
			begin:  ContractBlockBeginV2,
			end:    ContractBlockEndV2,
			schema: InterfaceContractsSchemaV2,
		},
	}
	matched := markerPair{}
	matchedCount := 0
	for _, pair := range pairs {
		beginCount := strings.Count(text, pair.begin)
		endCount := strings.Count(text, pair.end)
		if beginCount == 0 && endCount == 0 {
			continue
		}
		if beginCount != 1 || endCount != 1 {
			return "", "", fmt.Errorf(
				"duplicate or malformed interface contract block",
			)
		}
		matched = pair
		matchedCount++
	}
	if matchedCount == 0 {
		return "", "", ErrContractBlockMissing
	}
	if matchedCount != 1 {
		return "", "", fmt.Errorf("duplicate or malformed interface contract block")
	}
	begin := strings.Index(text, matched.begin)
	end := strings.Index(text, matched.end)
	if begin < 0 || end < 0 || end < begin {
		return "", "", fmt.Errorf("malformed interface contract block")
	}
	body := text[begin+len(matched.begin) : end]
	var payload strings.Builder
	for _, line := range strings.Split(body, "\n") {
		line = strings.TrimSpace(strings.TrimSuffix(line, "\r"))
		if line == "" {
			continue
		}
		if !strings.HasPrefix(line, "// ") {
			return "", "", fmt.Errorf(
				"interface contract block line must be a comment",
			)
		}
		chunk := strings.TrimPrefix(line, "// ")
		if len(chunk) > ContractBlockLineLength {
			return "", "", fmt.Errorf(
				"interface contract block line length %d exceeds %d",
				len(chunk),
				ContractBlockLineLength,
			)
		}
		payload.WriteString(chunk)
	}
	if payload.Len() == 0 {
		return "", "", fmt.Errorf("interface contract block payload is empty")
	}
	return payload.String(), matched.schema, nil
}

func interfaceContractBlockMarkers(schema string) (string, string) {
	if schema == InterfaceContractsSchemaV6 {
		return ContractBlockBeginV6, ContractBlockEndV6
	}
	if schema == InterfaceContractsSchemaV5 {
		return ContractBlockBeginV5, ContractBlockEndV5
	}
	if schema == InterfaceContractsSchemaV4 {
		return ContractBlockBeginV4, ContractBlockEndV4
	}
	if schema == InterfaceContractsSchemaV3 {
		return ContractBlockBeginV3, ContractBlockEndV3
	}
	return ContractBlockBeginV2, ContractBlockEndV2
}

func functionContractRequiresMemoryDomain(contract model.FunctionContractV1) bool {
	for _, effect := range contract.Effects {
		if effect == "mem" {
			return true
		}
	}
	return false
}

func functionContractRequiresPrivacyContext(contract model.FunctionContractV1) bool {
	for _, effect := range contract.Effects {
		if effect == "privacy" {
			return true
		}
	}
	return false
}

func validateDigestFormat(digest string) error {
	if !strings.HasPrefix(digest, "sha256:") || len(digest) != len("sha256:")+64 {
		return fmt.Errorf("invalid interface contract digest %q", digest)
	}
	if _, err := hex.DecodeString(strings.TrimPrefix(digest, "sha256:")); err != nil {
		return fmt.Errorf("invalid interface contract digest %q: %w", digest, err)
	}
	return nil
}
