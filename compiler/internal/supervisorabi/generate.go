// Command supervisorabi generates the TD-005-SF supervisor ABI, dispatch
// model, and canonical registry schema.
//
//go:generate go run ./generate.go
package main

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"go/format"
	"os"
	"path/filepath"
	"strings"

	"tetra_language/internal/strictjson"
)

const (
	supervisorSelectorV1       = "schema=tetra.supervisor.factory-registry.v1"
	supervisorRegistrySchemaV1 = "tetra.supervisor.factory-registry.v1"

	supervisorAuthoredSHA256V1 = "8ff9f22028681c83e0d140c18ad15fa" +
		"505b896076856b9069c424d55acca64dc"
	supervisorActiveSHA256V1 = "b09a3bf59ada83c5637203ffdf2ce57c" +
		"7a6a7e95720850d156d4269d7541e136"
	supervisorRuntimeOwnerSHA256V1 = "9dccbce10806628db20111380ab7e425e" +
		"67cdfa80c9df67c9b357195cbafbe06"
	actorRelationsSHA256V1 = "2f6799bd477f351a531f97122f986914" +
		"1313a87db690dd0ed9e73e201cf7aee4"
	memoryCallABISHA256V1 = "b20981d996e1cae64c91e0fdb9a17f7" +
		"aadcb07addae7e01eccc4990eaee9075e"

	supervisorAuthorityPathV1 = "docs/architecture/supervisor_factory_registry_v1.md"
	supervisorSuccessorPathV1 = "docs/architecture/" +
		"shared_runtime_digest_cascade_authority_successor_v1.md"
)

type supervisorAuthorityInputsV1 struct {
	Factory   []byte
	Successor []byte
}

type fieldSpecV1 struct {
	Name   string `json:"name"`
	Offset uint64 `json:"offset_bytes"`
	Size   uint64 `json:"size_bytes"`
	Type   string `json:"type"`
}

type recordSpecV1 struct {
	Align  uint64        `json:"align_bytes"`
	Count  uint64        `json:"count"`
	Fields []fieldSpecV1 `json:"fields"`
	Name   string        `json:"name"`
	Size   uint64        `json:"size_bytes"`
}

type supervisorArtifactsV1 struct {
	RuntimeABI []byte
	Dispatch   []byte
	Schema     []byte
}

var supervisorRecordSpecsV1 = []recordSpecV1{
	{
		Name: "SupervisorFactoryRegistryHeaderV1", Size: 192, Align: 64, Count: 1,
		Fields: []fieldSpecV1{
			{"abi_version", 0, 4, "u32=1"},
			{"header_bytes", 4, 4, "u32=192"},
			{"row_bytes", 8, 4, "u32=384"},
			{"row_count", 12, 4, "u32<=4096"},
			{"rows_rdata_offset", 16, 8, "u64"},
			{"rows_bytes", 24, 8, "u64"},
			{"config_region_offset", 32, 8, "u64"},
			{"config_region_bytes", 40, 8, "u64"},
			{"registry_digest", 48, 32, "sha256"},
			{"dispatch_logical_digest", 80, 32, "sha256"},
			{"call_abi_digest", 112, 32, "sha256"},
			{"object_format_digest", 144, 32, "sha256"},
			{"reserved_zero", 176, 16, "bytes16=0"},
		},
	},
	{
		Name: "SupervisorFactoryRegistryRowV1", Size: 384, Align: 64, Count: 4_096,
		Fields: []fieldSpecV1{
			{"factory_id", 0, 4, "u32"}, {"flags", 4, 4, "u32=0"},
			{"config_rdata_offset", 8, 8, "u64"},
			{"config_bytes", 16, 4, "u32<=65536"},
			{"state_align", 20, 4, "u32"}, {"state_bytes", 24, 8, "u64"},
			{"state_max_bytes", 32, 8, "u64"},
			{"state_descriptor_rdata_offset", 40, 8, "u64"},
			{"result_min_bytes", 48, 8, "u64=256"},
			{"reserved_zero_u64", 56, 8, "u64=0"},
			{"initializer_logical_digest", 64, 32, "sha256"},
			{"entry_logical_digest", 96, 32, "sha256"},
			{"state_descriptor_digest", 128, 32, "sha256"},
			{"message_descriptor_digest", 160, 32, "sha256"},
			{"packaged_config_digest", 192, 32, "sha256"},
			{"factory_digest", 224, 32, "sha256"},
			{"dispatch_case_digest", 256, 32, "sha256"},
			{"call_abi_digest", 288, 32, "sha256"},
			{"factory_key_digest", 320, 32, "sha256"},
			{"reserved_zero", 352, 32, "bytes32=0"},
		},
	},
	{
		Name: "SupervisorFactoryInvocationV1", Size: 384, Align: 64, Count: 1,
		Fields: []fieldSpecV1{
			{"abi_version", 0, 4, "u32=1"}, {"struct_bytes", 4, 4, "u32=384"},
			{"operation", 8, 4, "u32"}, {"reserved_zero_u32", 12, 4, "u32=0"},
			{"factory_registry_id", 16, 4, "u32"}, {"state_align", 20, 4, "u32"},
			{"call_sequence", 24, 8, "u64"}, {"supervisor_ref", 32, 16, "ActorRefV1"},
			{"provisional_child_ref", 48, 16, "ActorRefV1"},
			{"child_binding", 64, 16, "MemoryDomainBindingV1"},
			{"config_rdata_ptr", 80, 8, "u64"}, {"config_bytes", 88, 8, "u64"},
			{"result_ptr", 96, 8, "u64"}, {"result_capacity", 104, 8, "u64"},
			{"owned_region_ptr", 112, 8, "u64"}, {"owned_region_bytes", 120, 8, "u64=256"},
			{"root_allocation", 128, 40, "MemoryRawAllocationV1"},
			{"expected_factory_digest", 168, 32, "sha256"},
			{"expected_config_digest", 200, 32, "sha256"},
			{"expected_state_descriptor_digest", 232, 32, "sha256"},
			{"expected_call_abi_digest", 264, 32, "sha256"},
			{"invocation_digest", 296, 32, "sha256"},
			{"reserved_zero", 328, 56, "bytes56=0"},
		},
	},
	{
		Name: "SupervisorFactoryResultV1", Size: 256, Align: 64, Count: 1,
		Fields: []fieldSpecV1{
			{"abi_version", 0, 4, "u32=1"}, {"struct_bytes", 4, 4, "u32=256"},
			{"outcome", 8, 4, "u32"}, {"detail", 12, 4, "u32"},
			{"factory_registry_id", 16, 4, "u32"}, {"state_align", 20, 4, "u32"},
			{"call_sequence", 24, 8, "u64"}, {"state_bytes", 32, 8, "u64"},
			{"root_allocation", 40, 40, "MemoryRawAllocationV1"},
			{"reserved_zero", 80, 16, "bytes16=0"},
			{"factory_digest", 96, 32, "sha256"}, {"config_digest", 128, 32, "sha256"},
			{"state_descriptor_digest", 160, 32, "sha256"},
			{"call_abi_digest", 192, 32, "sha256"}, {"result_digest", 224, 32, "sha256"},
		},
	},
	{
		Name: "SupervisorSpecHeaderV1", Size: 128, Align: 64, Count: 1,
		Fields: []fieldSpecV1{
			{"spec_digest", 0, 32, "sha256"}, {"application_id_digest", 32, 32, "sha256"},
			{"strategy", 64, 4, "u32"}, {"child_count", 68, 4, "u32<=64"},
			{"tree_depth", 72, 4, "u32<=32"}, {"flags", 76, 4, "u32=0"},
			{"child_specs_image_offset", 80, 8, "u64"},
			{"child_specs_bytes", 88, 8, "u64"}, {"root_name_digest", 96, 32, "sha256"},
		},
	},
	{
		Name: "SupervisorChildSpecV1", Size: 384, Align: 64, Count: 64,
		Fields: []fieldSpecV1{
			{"child_id_digest", 0, 32, "sha256"}, {"factory_digest", 32, 32, "sha256"},
			{"entry_digest", 64, 32, "sha256"}, {"state_descriptor_digest", 96, 32, "sha256"},
			{"message_descriptor_digest", 128, 32, "sha256"},
			{"packaged_config_digest", 160, 32, "sha256"},
			{"registry_name_digest", 192, 32, "sha256"},
			{"ordinal", 224, 4, "u32"}, {"restart_policy", 228, 4, "u32"},
			{"shutdown_timeout_ms", 232, 4, "u32=5000"}, {"flags", 236, 4, "u32"},
			{"max_state_bytes", 240, 8, "u64"}, {"max_mailbox_bytes", 248, 8, "u64"},
			{"registry_name_len", 256, 4, "u32<=63"},
			{"factory_registry_id", 260, 4, "u32"},
			{"registry_name_bytes", 264, 64, "bytes64"}, {"reserved_zero", 328, 56, "bytes56=0"},
		},
	},
	{
		Name: "SupervisorRuntimeV1", Size: 256, Align: 64, Count: 1_024,
		Fields: []fieldSpecV1{
			{"lifecycle", 0, 8, "u64"}, {"supervisor_ref", 8, 16, "ActorRefV1"},
			{"parent_ref", 24, 16, "ActorRefV1"}, {"spec_digest", 40, 32, "sha256"},
			{"strategy", 72, 4, "u32"}, {"child_count", 76, 4, "u32"},
			{"current_ordinal", 80, 4, "u32"}, {"restart_count", 84, 4, "u32"},
			{"restart_timestamps_ns", 88, 40, "u64[5]"},
			{"stable_since_ns", 128, 8, "u64"}, {"restart_sequence", 136, 8, "u64"},
			{"backoff_ticket", 144, 8, "u64"}, {"child_live_bitmap", 152, 8, "u64"},
			{"child_restart_bitmap", 160, 8, "u64"}, {"child_runtime_page", 168, 8, "u64"},
			{"generation", 176, 8, "u64"}, {"diagnostic_state", 184, 8, "u64"},
			{"batch_epoch", 192, 8, "u64"}, {"pending_failure_bitmap", 200, 8, "u64"},
			{"stopping_bitmap", 208, 8, "u64"}, {"waiting_bitmap", 216, 8, "u64"},
			{"restarted_bitmap", 224, 8, "u64"}, {"child_retired_bitmap", 232, 8, "u64"},
			{"batch_drain_position", 240, 8, "u64"}, {"factory_call_sequence", 248, 8, "u64"},
		},
	},
	{
		Name: "SupervisorChildRuntimeSlotV1", Size: 32, Align: 8, Count: 64,
		Fields: []fieldSpecV1{
			{"child_ref", 0, 16, "ActorRefV1"},
			{"monitor_handle", 16, 8, "RelationHandleV1"},
			{"incarnation", 24, 8, "u64"},
		},
	},
	{
		Name: "SupervisorFailStopDiagnosticV1", Size: 128, Align: 64, Count: 1,
		Fields: []fieldSpecV1{
			{"magic", 0, 4, "u32=0x31534654"}, {"version", 4, 4, "u32=1"},
			{"reason", 8, 4, "u32"}, {"affected_ordinal", 12, 4, "u32"},
			{"supervisor_ref", 16, 16, "ActorRefV1"}, {"child_ref", 32, 16, "ActorRefV1"},
			{"deadline_ns", 48, 8, "u64"}, {"observed_ns", 56, 8, "u64"},
			{"spec_digest", 64, 32, "sha256"}, {"actor_runtime_physical_abi_digest", 96, 32, "sha256"},
		},
	},
}

func loadSupervisorAuthorityV1(root string) (supervisorAuthorityInputsV1, error) {
	read := func(path string) ([]byte, error) {
		return os.ReadFile(filepath.Join(root, filepath.FromSlash(path)))
	}
	factory, err := read(supervisorAuthorityPathV1)
	if err != nil {
		return supervisorAuthorityInputsV1{}, err
	}
	successor, err := read(supervisorSuccessorPathV1)
	if err != nil {
		return supervisorAuthorityInputsV1{}, err
	}
	return supervisorAuthorityInputsV1{Factory: factory, Successor: successor}, nil
}

func generateSupervisorArtifactsV1(
	input supervisorAuthorityInputsV1,
) (supervisorArtifactsV1, error) {
	preimage, err := validateSupervisorAuthorityV1(input)
	if err != nil {
		return supervisorArtifactsV1{}, err
	}
	runtimeABI, err := format.Source([]byte(supervisorRuntimeABISourceV1))
	if err != nil {
		return supervisorArtifactsV1{}, fmt.Errorf("supervisorabi: format runtime ABI: %w", err)
	}
	dispatch, err := format.Source([]byte(supervisorDispatchSourceV1))
	if err != nil {
		return supervisorArtifactsV1{}, fmt.Errorf("supervisorabi: format dispatch: %w", err)
	}
	contract := map[string]any{
		"schema":                              supervisorRegistrySchemaV1,
		"version":                             1,
		"target":                              "linux-x64-sysv",
		"authority_path":                      supervisorAuthorityPathV1,
		"successor_path":                      supervisorSuccessorPathV1,
		"authored_preimage_sha256":            supervisorAuthoredSHA256V1,
		"active_physical_abi_sha256":          supervisorActiveSHA256V1,
		"runtime_owner_contract_sha256":       supervisorRuntimeOwnerSHA256V1,
		"actor_relations_physical_abi_sha256": actorRelationsSHA256V1,
		"memory_call_abi_sha256":              memoryCallABISHA256V1,
		"canonical_preimage_bytes_u64":        fmt.Sprintf("%d", len(preimage)),
		"dispatch_symbols": []string{
			"__tetra_supervisor_factory_dispatch_v1",
			"__tetra_supervisor_factory_drop_v1",
		},
		"limits": map[string]uint64{
			"factory_rows": 4_096, "config_bytes_per_row": 65_536,
			"state_bytes": 8_388_608, "state_align": 16,
			"supervisor_children": 64, "supervisor_rows": 1_024,
			"registry_names": 4_096, "tree_depth": 32,
			"shutdown_timeout_ms": 5_000,
		},
		"records": supervisorRecordSpecsV1,
	}
	encoded, err := json.Marshal(contract)
	if err != nil {
		return supervisorArtifactsV1{}, err
	}
	schema, err := strictjson.Canonicalize(encoded)
	if err != nil {
		return supervisorArtifactsV1{}, err
	}
	return supervisorArtifactsV1{RuntimeABI: runtimeABI, Dispatch: dispatch, Schema: schema}, nil
}

func validateSupervisorAuthorityV1(input supervisorAuthorityInputsV1) ([]byte, error) {
	preimage, err := extractSupervisorPreimageV1(input.Factory, supervisorSelectorV1)
	if err != nil {
		return nil, err
	}
	if err := verifySupervisorDigestV1(preimage, supervisorAuthoredSHA256V1); err != nil {
		return nil, err
	}
	row := "| Supervisor factory | `" + supervisorAuthoredSHA256V1 + "` | `" +
		supervisorActiveSHA256V1 + "` |"
	if bytes.Count(input.Successor, []byte(row)) != 1 {
		return nil, errors.New("supervisorabi: active successor row is absent or duplicated")
	}
	for _, snippet := range []string{
		"registry_header|size=192|align=64",
		"registry_row|size=384|align=64",
		"factory_invocation|size=384|align=64",
		"factory_result|size=256|align=64",
		"dispatch_symbol|init=__tetra_supervisor_factory_dispatch_v1",
		"dispatch_tree|interval=half_open",
		"factory_zero_state|logical_bytes=0|provider_request=1",
		"ownership|composite_union_is_sole_owner",
	} {
		if !bytes.Contains(preimage, []byte(snippet)) {
			return nil, fmt.Errorf("supervisorabi: missing authority row %q", snippet)
		}
	}
	return preimage, nil
}

func extractSupervisorPreimageV1(document []byte, selector string) ([]byte, error) {
	marker := []byte("```text\n" + selector + "\n")
	start := bytes.Index(document, marker)
	if start < 0 || bytes.Index(document[start+len(marker):], marker) >= 0 {
		return nil, fmt.Errorf("supervisorabi: canonical block %q is absent or duplicated", selector)
	}
	start += len("```text\n")
	end := bytes.Index(document[start:], []byte("```\n"))
	if end < 0 {
		return nil, fmt.Errorf("supervisorabi: canonical block %q is unterminated", selector)
	}
	preimage := append([]byte(nil), document[start:start+end]...)
	if len(preimage) == 0 || preimage[len(preimage)-1] != '\n' ||
		bytes.Contains(preimage, []byte("\r")) {
		return nil, errors.New("supervisorabi: canonical preimage is not LF terminated")
	}
	return preimage, nil
}

func verifySupervisorDigestV1(raw []byte, want string) error {
	digest := sha256.Sum256(raw)
	if got := hex.EncodeToString(digest[:]); got != want {
		return fmt.Errorf("supervisorabi: authority digest %s, want %s", got, want)
	}
	return nil
}

func main() {
	root := flag.String("root", "../../..", "repository root")
	goOut := flag.String(
		"go-out",
		"../runtimeabi/supervisor_factory_registry_v1.go",
		"generated runtime ABI output",
	)
	dispatchOut := flag.String(
		"dispatch-out",
		"../buildruntime/actors/supervisor_factory_dispatch_linux_x64.go",
		"generated dispatch output",
	)
	jsonOut := flag.String(
		"json-out",
		"../../../docs/contracts/actors/supervisor-factory-registry.v1.json",
		"generated schema output",
	)
	flag.Parse()
	if strings.TrimSpace(*goOut) == "" || strings.TrimSpace(*dispatchOut) == "" ||
		strings.TrimSpace(*jsonOut) == "" {
		fmt.Fprintln(os.Stderr, "supervisorabi: output paths must be nonempty")
		os.Exit(2)
	}
	inputs, err := loadSupervisorAuthorityV1(*root)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	artifacts, err := generateSupervisorArtifactsV1(inputs)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	for _, output := range []struct {
		path string
		raw  []byte
	}{
		{*goOut, artifacts.RuntimeABI},
		{*dispatchOut, artifacts.Dispatch},
		{*jsonOut, artifacts.Schema},
	} {
		if err := os.MkdirAll(filepath.Dir(output.path), 0o755); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		if err := os.WriteFile(output.path, output.raw, 0o644); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
	}
}

const supervisorRuntimeABISourceV1 = `
// Code generated by compiler/internal/supervisorabi/generate.go; DO NOT EDIT.
package runtimeabi

import "unsafe"

const (
	SupervisorFactoryRegistrySchemaV1 = "tetra.supervisor.factory-registry.v1"
	SupervisorFactoryRegistryAuthoredSHA256V1 = "8ff9f22028681c83e0d140c18ad15fa" +
		"505b896076856b9069c424d55acca64dc"
	SupervisorFactoryRegistryPhysicalSHA256V1 = "b09a3bf59ada83c5637203ffdf2ce57c" +
		"7a6a7e95720850d156d4269d7541e136"
	SupervisorFactoryRuntimeOwnerSHA256V1 = "9dccbce10806628db20111380ab7e425e" +
		"67cdfa80c9df67c9b357195cbafbe06"
	SupervisorFactoryActorRelationsSHA256V1 = "2f6799bd477f351a531f97122f986914" +
		"1313a87db690dd0ed9e73e201cf7aee4"
	SupervisorFactoryMemoryCallABISHA256V1 = "b20981d996e1cae64c91e0fdb9a17f7" +
		"aadcb07addae7e01eccc4990eaee9075e"

	SupervisorFactoryRegistryHeaderBytesV1 = 192
	SupervisorFactoryRegistryRowBytesV1 = 384
	SupervisorFactoryInvocationBytesV1 = 384
	SupervisorFactoryResultBytesV1 = 256
	SupervisorSpecHeaderBytesV1 = 128
	SupervisorChildSpecBytesV1 = 384
	SupervisorRuntimeBytesV1 = 256
	SupervisorChildRuntimeSlotBytesV1 = 32
	SupervisorFailStopDiagnosticBytesV1 = 128

	SupervisorFactoryMaxRowsV1 = 4_096
	SupervisorFactoryFirstIDV1 = 0x1000
	SupervisorFactoryLastIDV1 = 0x1fff
	SupervisorFactoryMaxConfigBytesV1 = 65_536
	SupervisorFactoryMaxStateBytesV1 = 8_388_608
	SupervisorFactoryMaxStateAlignV1 = 16
	SupervisorFactoryMaxRegistryImageBytesV1 = 270_008_512
	SupervisorMaxChildrenV1 = 64
	SupervisorMaxRuntimeRowsV1 = 1_024
	SupervisorMaxRegistryNamesV1 = 4_096
	SupervisorShutdownTimeoutMillisV1 = 5_000
)

type SupervisorStrategyV1 uint32
const (
	SupervisorStrategyOneForOneV1 SupervisorStrategyV1 = iota + 1
	SupervisorStrategyRestForOneV1
)

type SupervisorRestartPolicyV1 uint32
const (
	SupervisorRestartPermanentV1 SupervisorRestartPolicyV1 = iota + 1
	SupervisorRestartTransientV1
	SupervisorRestartTemporaryV1
)

type SupervisorLifecycleV1 uint64
const (
	SupervisorLifecycleFreeV1 SupervisorLifecycleV1 = iota
	SupervisorLifecycleStartingV1
	SupervisorLifecycleRunningV1
	SupervisorLifecycleStoppingChildrenV1
	SupervisorLifecycleWaitingChildrenV1
	SupervisorLifecycleBackingOffV1
	SupervisorLifecycleRestartingV1
	SupervisorLifecycleEscalatingV1
	SupervisorLifecycleClosedV1
	SupervisorLifecycleRetiredV1
)

type SupervisorFactoryOperationV1 uint32
const (
	SupervisorFactoryOperationInitV1 SupervisorFactoryOperationV1 = iota + 1
	SupervisorFactoryOperationDropV1
)

type SupervisorFactoryOutcomeV1 uint32
const (
	SupervisorFactorySuccessV1 SupervisorFactoryOutcomeV1 = iota
	SupervisorFactoryResourceExhaustedV1
)

const (
	SupervisorChildFlagHasRegistryNameV1 uint32 = 1
	SupervisorChildFlagIsSupervisorV1 uint32 = 2
	SupervisorFailStopMagicV1 uint32 = 0x31534654
	SupervisorFailStopChildTimeoutV1 uint32 = 1
	SupervisorFailStopRestartIntensityV1 uint32 = 2
	SupervisorFailStopRootEscalationV1 uint32 = 3
)

type SupervisorFactoryRegistryHeaderV1 struct {
	ABIVersion uint32
	HeaderBytes uint32
	RowBytes uint32
	RowCount uint32
	RowsRDataOffset uint64
	RowsBytes uint64
	ConfigRegionOffset uint64
	ConfigRegionBytes uint64
	RegistryDigest [32]byte
	DispatchLogicalDigest [32]byte
	CallABIDigest [32]byte
	ObjectFormatDigest [32]byte
	ReservedZero [16]byte
}

type SupervisorFactoryRegistryRowV1 struct {
	FactoryID uint32
	Flags uint32
	ConfigRDataOffset uint64
	ConfigBytes uint32
	StateAlign uint32
	StateBytes uint64
	StateMaxBytes uint64
	StateDescriptorRDataOffset uint64
	ResultMinBytes uint64
	ReservedZeroU64 uint64
	InitializerLogicalDigest [32]byte
	EntryLogicalDigest [32]byte
	StateDescriptorDigest [32]byte
	MessageDescriptorDigest [32]byte
	PackagedConfigDigest [32]byte
	FactoryDigest [32]byte
	DispatchCaseDigest [32]byte
	CallABIDigest [32]byte
	FactoryKeyDigest [32]byte
	ReservedZero [32]byte
}

type SupervisorFactoryInvocationV1 struct {
	ABIVersion uint32
	StructBytes uint32
	Operation uint32
	ReservedZeroU32 uint32
	FactoryRegistryID uint32
	StateAlign uint32
	CallSequence uint64
	SupervisorRef ActorRefV1
	ProvisionalChildRef ActorRefV1
	ChildBinding MemoryDomainBindingV1
	ConfigRDataPtr uint64
	ConfigBytes uint64
	ResultPtr uint64
	ResultCapacity uint64
	OwnedRegionPtr uint64
	OwnedRegionBytes uint64
	RootAllocation MemoryRawAllocationV1
	ExpectedFactoryDigest [32]byte
	ExpectedConfigDigest [32]byte
	ExpectedStateDescriptorDigest [32]byte
	ExpectedCallABIDigest [32]byte
	InvocationDigest [32]byte
	ReservedZero [56]byte
}

type SupervisorFactoryResultV1 struct {
	ABIVersion uint32
	StructBytes uint32
	Outcome uint32
	Detail uint32
	FactoryRegistryID uint32
	StateAlign uint32
	CallSequence uint64
	StateBytes uint64
	RootAllocation MemoryRawAllocationV1
	ReservedZero [16]byte
	FactoryDigest [32]byte
	ConfigDigest [32]byte
	StateDescriptorDigest [32]byte
	CallABIDigest [32]byte
	ResultDigest [32]byte
}

type SupervisorSpecHeaderV1 struct {
	SpecDigest [32]byte
	ApplicationIDDigest [32]byte
	Strategy uint32
	ChildCount uint32
	TreeDepth uint32
	Flags uint32
	ChildSpecsImageOffset uint64
	ChildSpecsBytes uint64
	RootNameDigest [32]byte
}

type SupervisorChildSpecV1 struct {
	ChildIDDigest [32]byte
	FactoryDigest [32]byte
	EntryDigest [32]byte
	StateDescriptorDigest [32]byte
	MessageDescriptorDigest [32]byte
	PackagedConfigDigest [32]byte
	RegistryNameDigest [32]byte
	Ordinal uint32
	RestartPolicy uint32
	ShutdownTimeoutMillis uint32
	Flags uint32
	MaxStateBytes uint64
	MaxMailboxBytes uint64
	RegistryNameLength uint32
	FactoryRegistryID uint32
	RegistryNameBytes [64]byte
	ReservedZero [56]byte
}

type SupervisorRuntimeV1 struct {
	Lifecycle uint64
	SupervisorRef ActorRefV1
	ParentRef ActorRefV1
	SpecDigest [32]byte
	Strategy uint32
	ChildCount uint32
	CurrentOrdinal uint32
	RestartCount uint32
	RestartTimestampsNS [5]uint64
	StableSinceNS uint64
	RestartSequence uint64
	BackoffTicket uint64
	ChildLiveBitmap uint64
	ChildRestartBitmap uint64
	ChildRuntimePage uint64
	Generation uint64
	DiagnosticState uint64
	BatchEpoch uint64
	PendingFailureBitmap uint64
	StoppingBitmap uint64
	WaitingBitmap uint64
	RestartedBitmap uint64
	ChildRetiredBitmap uint64
	BatchDrainPosition uint64
	FactoryCallSequence uint64
}

type SupervisorChildRuntimeSlotV1 struct {
	ChildRef ActorRefV1
	MonitorHandle RelationHandleV1
	Incarnation uint64
}

type SupervisorFailStopDiagnosticV1 struct {
	Magic uint32
	Version uint32
	Reason uint32
	AffectedOrdinal uint32
	SupervisorRef ActorRefV1
	ChildRef ActorRefV1
	DeadlineNS uint64
	ObservedNS uint64
	SpecDigest [32]byte
	ActorRuntimePhysicalABIDigest [32]byte
}

var (
	_ [SupervisorFactoryRegistryHeaderBytesV1 -
		int(unsafe.Sizeof(SupervisorFactoryRegistryHeaderV1{}))]byte
	_ [int(unsafe.Sizeof(SupervisorFactoryRegistryHeaderV1{})) -
		SupervisorFactoryRegistryHeaderBytesV1]byte
	_ [SupervisorFactoryRegistryRowBytesV1-int(unsafe.Sizeof(SupervisorFactoryRegistryRowV1{}))]byte
	_ [int(unsafe.Sizeof(SupervisorFactoryRegistryRowV1{}))-SupervisorFactoryRegistryRowBytesV1]byte
	_ [SupervisorFactoryInvocationBytesV1-int(unsafe.Sizeof(SupervisorFactoryInvocationV1{}))]byte
	_ [int(unsafe.Sizeof(SupervisorFactoryInvocationV1{}))-SupervisorFactoryInvocationBytesV1]byte
	_ [SupervisorFactoryResultBytesV1-int(unsafe.Sizeof(SupervisorFactoryResultV1{}))]byte
	_ [int(unsafe.Sizeof(SupervisorFactoryResultV1{}))-SupervisorFactoryResultBytesV1]byte
	_ [SupervisorSpecHeaderBytesV1-int(unsafe.Sizeof(SupervisorSpecHeaderV1{}))]byte
	_ [int(unsafe.Sizeof(SupervisorSpecHeaderV1{}))-SupervisorSpecHeaderBytesV1]byte
	_ [SupervisorChildSpecBytesV1-int(unsafe.Sizeof(SupervisorChildSpecV1{}))]byte
	_ [int(unsafe.Sizeof(SupervisorChildSpecV1{}))-SupervisorChildSpecBytesV1]byte
	_ [SupervisorRuntimeBytesV1-int(unsafe.Sizeof(SupervisorRuntimeV1{}))]byte
	_ [int(unsafe.Sizeof(SupervisorRuntimeV1{}))-SupervisorRuntimeBytesV1]byte
	_ [SupervisorChildRuntimeSlotBytesV1-int(unsafe.Sizeof(SupervisorChildRuntimeSlotV1{}))]byte
	_ [int(unsafe.Sizeof(SupervisorChildRuntimeSlotV1{}))-SupervisorChildRuntimeSlotBytesV1]byte
	_ [SupervisorFailStopDiagnosticBytesV1-int(unsafe.Sizeof(SupervisorFailStopDiagnosticV1{}))]byte
	_ [int(unsafe.Sizeof(SupervisorFailStopDiagnosticV1{}))-SupervisorFailStopDiagnosticBytesV1]byte
)
`

const supervisorDispatchSourceV1 = `
// Code generated by compiler/internal/supervisorabi/generate.go; DO NOT EDIT.
package actors

import (
	"crypto/sha256"
	"encoding/binary"
	"fmt"
)

const (
	SupervisorFactoryDispatchSymbolV1 = "__tetra_supervisor_factory_dispatch_v1"
	SupervisorFactoryDropSymbolV1 = "__tetra_supervisor_factory_drop_v1"
)

type SupervisorFactoryDispatchCaseV1 struct {
	FactoryID uint32
	CaseDigest [32]byte
}

type SupervisorFactoryDispatchProgramV1 struct {
	InitSymbol string
	DropSymbol string
	RootFactoryID uint32
	MaxEqualityComparisons uint32
	DirectRel32 bool
	HasIndirectTarget bool
	LogicalDigest [32]byte
}

func BuildSupervisorFactoryDispatchProgramV1(
	cases []SupervisorFactoryDispatchCaseV1,
) (SupervisorFactoryDispatchProgramV1, error) {
	if len(cases) > 4096 {
		return SupervisorFactoryDispatchProgramV1{}, fmt.Errorf(
			"supervisor factory dispatch has more than 4,096 cases",
		)
	}
	for index, item := range cases {
		if item.FactoryID != uint32(0x1000+index) || item.CaseDigest == ([32]byte{}) {
			return SupervisorFactoryDispatchProgramV1{}, fmt.Errorf(
				"supervisor factory dispatch cases are not dense and authenticated",
			)
		}
	}
	tree, root, depth := supervisorFactoryDispatchTreeV1(cases, 0, len(cases))
	preimage := make([]byte, 0, len("tetra.supervisor.factory-switches.v1\x00")+4+len(tree))
	preimage = append(preimage, []byte("tetra.supervisor.factory-switches.v1\x00")...)
	var count [4]byte
	binary.LittleEndian.PutUint32(count[:], uint32(len(cases)))
	preimage = append(preimage, count[:]...)
	preimage = append(preimage, tree...)
	return SupervisorFactoryDispatchProgramV1{
		InitSymbol: SupervisorFactoryDispatchSymbolV1,
		DropSymbol: SupervisorFactoryDropSymbolV1,
		RootFactoryID: root,
		MaxEqualityComparisons: depth,
		DirectRel32: true,
		HasIndirectTarget: false,
		LogicalDigest: sha256.Sum256(preimage),
	}, nil
}

func supervisorFactoryDispatchTreeV1(
	cases []SupervisorFactoryDispatchCaseV1,
	lo int,
	hi int,
) ([]byte, uint32, uint32) {
	if lo == hi {
		return []byte{0}, 0, 0
	}
	mid := lo + (hi-lo)/2
	left, _, leftDepth := supervisorFactoryDispatchTreeV1(cases, lo, mid)
	right, _, rightDepth := supervisorFactoryDispatchTreeV1(cases, mid+1, hi)
	item := cases[mid]
	out := make([]byte, 1+4+32, 1+4+32+len(left)+len(right))
	out[0] = 1
	binary.LittleEndian.PutUint32(out[1:5], item.FactoryID)
	copy(out[5:37], item.CaseDigest[:])
	out = append(out, left...)
	out = append(out, right...)
	if rightDepth > leftDepth {
		leftDepth = rightDepth
	}
	return out, item.FactoryID, leftDepth + 1
}
`
