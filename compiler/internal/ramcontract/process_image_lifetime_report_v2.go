package ramcontract

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"

	"tetra_language/compiler/internal/runtimeabi"
	"tetra_language/internal/strictjson"
)

// This separate report describes escaped addresses with process-image lifetime.
// It cannot represent a V1 grade, function NoEscape, a runtime permit or semantic
// validation. Only the concrete native finalizer can issue the source proof.
type ProcessImageLifetimeReportV2 struct {
	SchemaVersion              string                      `json:"schema_version"`
	Target                     string                      `json:"target"`
	SourceKind                 uint32                      `json:"source_kind"`
	SourceIndex                uint32                      `json:"source_index"`
	OrdinaryObjectCount        uint32                      `json:"ordinary_object_count"`
	LogicalBytes               uint64                      `json:"logical_bytes"`
	PhysicalBytes              uint64                      `json:"physical_bytes"`
	ZeroTailBytes              uint64                      `json:"zero_tail_bytes"`
	Alignment                  uint64                      `json:"alignment"`
	BSSImageOffset             uint64                      `json:"bss_image_offset"`
	BSSVirtualAddress          uint64                      `json:"bss_virtual_address"`
	ContractDigest             [32]byte                    `json:"contract_digest"`
	ResourcePolicyDigest       [32]byte                    `json:"resource_policy_digest"`
	NativeOriginContractDigest [32]byte                    `json:"native_origin_contract_digest"`
	SourceConstructorDigest    [32]byte                    `json:"source_constructor_digest"`
	SourceWireDigest           [32]byte                    `json:"source_wire_digest"`
	FinalCodeDigest            [32]byte                    `json:"final_code_digest"`
	FinalELFDigest             [32]byte                    `json:"final_elf_digest"`
	ClosedOriginProofDigest    [32]byte                    `json:"closed_origin_proof_digest"`
	AddressUseProofDigest      [32]byte                    `json:"address_use_proof_digest"`
	LifetimeProofDigest        [32]byte                    `json:"lifetime_proof_digest"`
	Flows                      []ProcessImageAddressFlowV2 `json:"flows"`
}

type ProcessImageAddressFlowKindV2 string

const (
	ProcessImageAddressProduceV2       ProcessImageAddressFlowKindV2 = "produce"
	ProcessImageAddressReadV2          ProcessImageAddressFlowKindV2 = "read"
	ProcessImageAddressWriteV2         ProcessImageAddressFlowKindV2 = "write"
	ProcessImageAddressReturnV2        ProcessImageAddressFlowKindV2 = "return"
	ProcessImageAddressRetainSourceV2  ProcessImageAddressFlowKindV2 = "retain_source_data"
	ProcessImageAddressReturnSourceV2  ProcessImageAddressFlowKindV2 = "return_source_data"
	ProcessImageAddressStackSpillV2    ProcessImageAddressFlowKindV2 = "stack_spill"
	ProcessImageAddressStackRestoreV2  ProcessImageAddressFlowKindV2 = "stack_restore"
	ProcessImageAddressCallTransferV2  ProcessImageAddressFlowKindV2 = "call_transfer"
	ProcessImageAddressSyscallBorrowV2 ProcessImageAddressFlowKindV2 = "syscall_borrow"
)

// A flow is detached audit metadata, not a caller binding or a proof input.
// OwnerOffset/OwnerBytes describe the referenced BSS interval. For a source
// retention, RetainedDataOffset names the actual pointer field in reactor Data.
// Code extent/digest and instruction offsets must be replayed by the semantic
// issuer. Checking these copied values alone cannot prove a machine use.
type ProcessImageAddressFlowV2 struct {
	Kind               ProcessImageAddressFlowKindV2 `json:"kind"`
	SourceKind         uint32                        `json:"source_kind"`
	SourceIndex        uint32                        `json:"source_index"`
	SourceCodeBytes    uint32                        `json:"source_code_bytes"`
	SourceCodeDigest   [32]byte                      `json:"source_code_digest"`
	InstructionOffset  uint32                        `json:"instruction_offset"`
	InstructionBytes   uint32                        `json:"instruction_bytes"`
	OwnerOffset        uint64                        `json:"owner_offset"`
	OwnerBytes         uint64                        `json:"owner_bytes"`
	RetainedDataOffset uint32                        `json:"retained_data_offset"`
}

const (
	processImageBaseVaddrV2          = uint64(0x400000)
	processImageUserVaddrLimitV2     = uint64(0x0000800000000000)
	processImageRegistrationOffsetV2 = uint64(4194304)
)

// ValidateProcessImageLifetimeReportShapeV2 checks descriptive syntax and
// internal consistency only. A caller can construct a shape-valid report.
// This function does not authenticate sources, decode Code, issue semantic
// validation or authorize getter arming. Nonzero digests are comparison data.
func ValidateProcessImageLifetimeReportShapeV2(report ProcessImageLifetimeReportV2) error {
	if report.SchemaVersion != runtimeabi.RuntimeProcessImageLifetimeReportSchemaV2 ||
		report.Target != "linux-x64" ||
		uint64(report.SourceKind) != runtimeabi.RuntimeProcessImageResourceLocationKindV2 ||
		uint64(report.SourceIndex) != runtimeabi.RuntimeProcessImageResourceReactorIndexV2 ||
		report.OrdinaryObjectCount <= report.SourceIndex {
		return fmt.Errorf("process-image report v2: fixed schema, target or source location differs")
	}
	if report.LogicalBytes != runtimeabi.RuntimeProcessImageResourceLogicalBytesV2 ||
		report.PhysicalBytes != runtimeabi.RuntimeProcessImageResourcePhysicalBytesV2 ||
		report.ZeroTailBytes != runtimeabi.RuntimeProcessImageResourceZeroTailBytesV2 ||
		report.Alignment != runtimeabi.RuntimeProcessImageResourceAlignmentV2 ||
		report.LogicalBytes > report.PhysicalBytes ||
		report.PhysicalBytes-report.LogicalBytes != report.ZeroTailBytes ||
		report.PhysicalBytes%report.Alignment != 0 {
		return fmt.Errorf("process-image report v2: physical, logical, zero-tail or alignment differs")
	}
	if report.BSSImageOffset == 0 || report.BSSImageOffset%report.Alignment != 0 ||
		report.BSSImageOffset > processImageUserVaddrLimitV2-processImageBaseVaddrV2 ||
		report.BSSVirtualAddress != processImageBaseVaddrV2+report.BSSImageOffset ||
		report.BSSVirtualAddress >= processImageUserVaddrLimitV2 ||
		report.PhysicalBytes > processImageUserVaddrLimitV2-report.BSSVirtualAddress {
		return fmt.Errorf("process-image report v2: aligned canonical image interval differs")
	}
	if report.ContractDigest != runtimeabi.RuntimeProcessImageLifetimeReportContractDigestV2() ||
		report.ResourcePolicyDigest != runtimeabi.RuntimeProcessImageResourcePolicyDigestV2() ||
		report.NativeOriginContractDigest !=
			runtimeabi.RuntimeProcessImageResourceNativeOriginDigestV2() {
		return fmt.Errorf(
			"process-image report v2: exact report, resource policy or native-origin identity differs",
		)
	}
	for _, digest := range [][32]byte{
		report.SourceConstructorDigest,
		report.SourceWireDigest,
		report.FinalCodeDigest,
		report.FinalELFDigest,
		report.ClosedOriginProofDigest,
		report.AddressUseProofDigest,
		report.LifetimeProofDigest,
	} {
		if digest == ([32]byte{}) {
			return fmt.Errorf("process-image report v2: descriptive source or proof identity is absent")
		}
	}
	if len(report.Flows) == 0 {
		return fmt.Errorf("process-image report v2: finite address-flow inventory is absent")
	}
	var retention [2]bool
	var produce, read, write, returned, returnedSource bool
	for index, flow := range report.Flows {
		if err := validateProcessImageAddressFlowShapeV2(report, flow); err != nil {
			return fmt.Errorf("process-image report v2: flow %d: %w", index, err)
		}
		if index != 0 {
			previous := report.Flows[index-1]
			if !processImageFlowBeforeV2(previous, flow) {
				return fmt.Errorf("process-image report v2: flow order or uniqueness differs")
			}
			if previous.SourceKind == flow.SourceKind && previous.SourceIndex == flow.SourceIndex {
				if previous.SourceCodeBytes != flow.SourceCodeBytes ||
					previous.SourceCodeDigest != flow.SourceCodeDigest {
					return fmt.Errorf("process-image report v2: one source has different copied Code identities")
				}
				if previous.InstructionOffset == flow.InstructionOffset {
					if previous.InstructionBytes != flow.InstructionBytes {
						return fmt.Errorf("process-image report v2: one instruction has different lengths")
					}
				} else if uint64(
					previous.InstructionOffset,
				)+uint64(previous.InstructionBytes) > uint64(flow.InstructionOffset) {
					return fmt.Errorf("process-image report v2: distinct reported instructions overlap")
				}
			}
		}
		switch flow.Kind {
		case ProcessImageAddressProduceV2:
			produce = true
		case ProcessImageAddressReadV2:
			read = true
		case ProcessImageAddressWriteV2:
			write = true
		case ProcessImageAddressReturnV2:
			returned = true
		case ProcessImageAddressReturnSourceV2:
			returnedSource = true
		case ProcessImageAddressRetainSourceV2:
			slot := (flow.RetainedDataOffset - 96) / 8
			if retention[slot] {
				return fmt.Errorf("process-image report v2: retained pointer field is described more than once")
			}
			retention[slot] = true
		}
	}
	if !produce || !read || !write || !returned || !returnedSource || !retention[0] || !retention[1] {
		return fmt.Errorf(
			"process-image report v2: real producer, consumer, return or source retention is omitted",
		)
	}
	return nil
}

func validateProcessImageAddressFlowShapeV2(
	report ProcessImageLifetimeReportV2,
	flow ProcessImageAddressFlowV2,
) error {
	switch flow.SourceKind {
	case 1:
		if flow.SourceIndex != 1 && flow.SourceIndex != 3 {
			return fmt.Errorf("trusted source is not an exact KernelCombined slot")
		}
	case 2:
		if flow.SourceIndex >= report.OrdinaryObjectCount {
			return fmt.Errorf("ordinary source lies outside the described inventory")
		}
	default:
		return fmt.Errorf("unknown source location kind")
	}
	if flow.SourceCodeBytes == 0 || flow.SourceCodeDigest == ([32]byte{}) ||
		flow.InstructionBytes == 0 ||
		flow.InstructionBytes > 15 ||
		uint64(flow.InstructionOffset)+uint64(flow.InstructionBytes) > uint64(flow.SourceCodeBytes) {
		return fmt.Errorf("reported instruction lies outside its described Code extent")
	}
	if flow.OwnerBytes == 0 || flow.OwnerOffset >= report.PhysicalBytes ||
		flow.OwnerBytes > report.PhysicalBytes-flow.OwnerOffset {
		return fmt.Errorf("referenced interval lies outside the single physical owner")
	}
	switch flow.Kind {
	case ProcessImageAddressProduceV2, ProcessImageAddressReadV2, ProcessImageAddressWriteV2,
		ProcessImageAddressStackSpillV2,
		ProcessImageAddressStackRestoreV2,
		ProcessImageAddressCallTransferV2,
		ProcessImageAddressSyscallBorrowV2:
		if flow.RetainedDataOffset != 0 {
			return fmt.Errorf("non-retention flow has a Data field")
		}
	case ProcessImageAddressReturnV2, ProcessImageAddressReturnSourceV2:
		if flow.SourceKind != report.SourceKind || flow.SourceIndex != report.SourceIndex ||
			flow.RetainedDataOffset != 0 {
			return fmt.Errorf("address return does not name the exact reactor source")
		}
	case ProcessImageAddressRetainSourceV2:
		if flow.SourceKind != report.SourceKind || flow.SourceIndex != report.SourceIndex ||
			(flow.RetainedDataOffset != 96 && flow.RetainedDataOffset != 104) ||
			(flow.RetainedDataOffset == 96 && flow.OwnerOffset != 0) ||
			(flow.RetainedDataOffset == 104 && flow.OwnerOffset != processImageRegistrationOffsetV2) {
			return fmt.Errorf("retention does not name the two actual reactor pointer fields")
		}
	default:
		return fmt.Errorf("unknown or indirect address flow")
	}
	return nil
}

func processImageFlowBeforeV2(left, right ProcessImageAddressFlowV2) bool {
	if left.SourceKind != right.SourceKind {
		return left.SourceKind < right.SourceKind
	}
	if left.SourceIndex != right.SourceIndex {
		return left.SourceIndex < right.SourceIndex
	}
	if left.InstructionOffset != right.InstructionOffset {
		return left.InstructionOffset < right.InstructionOffset
	}
	if left.Kind != right.Kind {
		return left.Kind < right.Kind
	}
	if left.OwnerOffset != right.OwnerOffset {
		return left.OwnerOffset < right.OwnerOffset
	}
	return left.RetainedDataOffset < right.RetainedDataOffset
}

// Parsing and serialization grant no authority. Strict parsing rejects hidden
// V1 grade/NoEscape/Validated fields, duplicates and trailing values.
func ParseProcessImageLifetimeReportV2(raw []byte) (ProcessImageLifetimeReportV2, error) {
	var report ProcessImageLifetimeReportV2
	if err := strictjson.Decode(raw, &report, strictjson.DefaultLimits()); err != nil {
		return ProcessImageLifetimeReportV2{}, err
	}
	if err := ValidateProcessImageLifetimeReportShapeV2(report); err != nil {
		return ProcessImageLifetimeReportV2{}, err
	}
	return report, nil
}

func MarshalProcessImageLifetimeReportV2(report ProcessImageLifetimeReportV2) ([]byte, error) {
	if err := ValidateProcessImageLifetimeReportShapeV2(report); err != nil {
		return nil, err
	}
	wire, err := json.Marshal(report)
	if err != nil {
		return nil, err
	}
	return strictjson.Canonicalize(wire)
}

// This digest authenticates only the canonical descriptive document. It is
// not an issuer and is never accepted as an alternative to concrete replay.
func ProcessImageLifetimeReportDigestV2(report ProcessImageLifetimeReportV2) ([32]byte, error) {
	wire, err := MarshalProcessImageLifetimeReportV2(report)
	if err != nil {
		return [32]byte{}, err
	}
	return sha256.Sum256(wire), nil
}
