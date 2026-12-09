package runtimeabi

import "fmt"

type IslandSanitizerMode string

const (
	IslandSanitizerModeDebug   IslandSanitizerMode = "debug"
	IslandSanitizerModeRelease IslandSanitizerMode = "release"
)

type IslandSanitizerTrapCode string

const (
	IslandSanitizerTrapInvalidABI         IslandSanitizerTrapCode = "invalid_abi"
	IslandSanitizerTrapWrongIslandID      IslandSanitizerTrapCode = "wrong_island_id"
	IslandSanitizerTrapCrossIslandPointer IslandSanitizerTrapCode = "cross_island_pointer"
	IslandSanitizerTrapStaleEpoch         IslandSanitizerTrapCode = "stale_epoch"
	IslandSanitizerTrapBounds             IslandSanitizerTrapCode = "bounds"
	IslandSanitizerTrapUseAfterFree       IslandSanitizerTrapCode = "use_after_free"
	IslandSanitizerTrapUseAfterReset      IslandSanitizerTrapCode = "use_after_reset"
	IslandSanitizerTrapQuota              IslandSanitizerTrapCode = "quota"
	IslandSanitizerTrapProofMismatch      IslandSanitizerTrapCode = "proof_mismatch"
	IslandSanitizerTrapStorageMismatch    IslandSanitizerTrapCode = "storage_mismatch"
	IslandSanitizerTrapMissingProof       IslandSanitizerTrapCode = "missing_proof"
)

type IslandRuntimeCheckDecision string

const (
	IslandRuntimeCheckKeep  IslandRuntimeCheckDecision = "keep_runtime_check"
	IslandRuntimeCheckErase IslandRuntimeCheckDecision = "erase_runtime_check"
	IslandRuntimeCheckTrap  IslandRuntimeCheckDecision = "trap"
)

type IslandSanitizerPolicy struct {
	Mode                         IslandSanitizerMode       `json:"mode"`
	Enabled                      bool                      `json:"enabled"`
	EraseRequiresValidatedProof  bool                      `json:"erase_requires_validated_proof"`
	RequiredTraps                []IslandSanitizerTrapCode `json:"required_traps"`
	SupportedMetadataSchema      string                    `json:"supported_metadata_schema"`
	SupportedMetadataTarget      string                    `json:"supported_metadata_target"`
	StorageMismatchTrapSupported bool                      `json:"storage_mismatch_trap_supported"`
}

type IslandSanitizerAccess struct {
	ExpectedIslandID string `json:"expected_island_id"`
	PointerIslandID  string `json:"pointer_island_id"`
	Epoch            uint64 `json:"epoch"`
	OffsetBytes      int64  `json:"offset_bytes"`
	AccessWidthBytes int64  `json:"access_width_bytes"`
}

type IslandRuntimeProof struct {
	ProofID   string `json:"proof_id"`
	Kind      string `json:"kind"`
	IslandID  string `json:"island_id"`
	Epoch     uint64 `json:"epoch"`
	BaseID    string `json:"base_id"`
	Validated bool   `json:"validated"`
}

type IslandStorageOperation struct {
	IslandID     string `json:"island_id"`
	Epoch        uint64 `json:"epoch"`
	BaseID       string `json:"base_id"`
	StorageClass string `json:"storage_class"`
	Target       string `json:"target"`
}

type IslandStorageProof struct {
	ProofID      string `json:"proof_id"`
	IslandID     string `json:"island_id"`
	Epoch        uint64 `json:"epoch"`
	BaseID       string `json:"base_id"`
	StorageClass string `json:"storage_class"`
	ProofTarget  string `json:"proof_target"`
	Validated    bool   `json:"validated"`
}

type IslandRuntimeCheckResult struct {
	Decision IslandRuntimeCheckDecision `json:"decision"`
	Trap     IslandSanitizerTrapCode    `json:"trap,omitempty"`
	IslandID string                     `json:"island_id,omitempty"`
	Reason   string                     `json:"reason,omitempty"`
}

func RuntimeIslandSanitizerPolicy(mode IslandSanitizerMode) IslandSanitizerPolicy {
	if mode == "" {
		mode = IslandSanitizerModeDebug
	}
	return IslandSanitizerPolicy{
		Mode:                        mode,
		Enabled:                     true,
		EraseRequiresValidatedProof: true,
		RequiredTraps: []IslandSanitizerTrapCode{
			IslandSanitizerTrapWrongIslandID,
			IslandSanitizerTrapStaleEpoch,
			IslandSanitizerTrapUseAfterReset,
			IslandSanitizerTrapCrossIslandPointer,
			IslandSanitizerTrapProofMismatch,
			IslandSanitizerTrapStorageMismatch,
		},
		SupportedMetadataSchema:      IslandMetadataSchemaV1,
		SupportedMetadataTarget:      IslandMetadataTargetLinuxX64,
		StorageMismatchTrapSupported: true,
	}
}

func SanitizeIslandAccess(abi IslandMetadataABI, policy IslandSanitizerPolicy, row IslandMetadataRow, access IslandSanitizerAccess) IslandRuntimeCheckResult {
	if !policy.Enabled {
		return keepIslandRuntimeCheck(row.IslandID, "island sanitizer policy is disabled")
	}
	if err := ValidateRuntimeIslandMetadataABI(abi); err != nil {
		return trapIslandRuntimeCheck(row.IslandID, IslandSanitizerTrapInvalidABI, err.Error())
	}
	if policy.SupportedMetadataSchema != "" && policy.SupportedMetadataSchema != abi.Schema {
		return trapIslandRuntimeCheck(row.IslandID, IslandSanitizerTrapInvalidABI, "sanitizer policy metadata schema mismatch")
	}
	if policy.SupportedMetadataTarget != "" && policy.SupportedMetadataTarget != abi.Target {
		return trapIslandRuntimeCheck(row.IslandID, IslandSanitizerTrapInvalidABI, "sanitizer policy metadata target mismatch")
	}
	if check := ValidateIslandMetadataRow(abi, row); !check.OK() {
		return trapFromMetadataCheck(check)
	}
	if access.PointerIslandID != "" && access.ExpectedIslandID != "" && access.PointerIslandID != access.ExpectedIslandID {
		return trapIslandRuntimeCheck(row.IslandID, IslandSanitizerTrapCrossIslandPointer, "pointer island_id does not match expected island_id")
	}
	if access.ExpectedIslandID == "" || access.PointerIslandID == "" ||
		access.ExpectedIslandID != row.IslandID || access.PointerIslandID != row.IslandID {
		return trapIslandRuntimeCheck(row.IslandID, IslandSanitizerTrapWrongIslandID, "access island_id does not match metadata row")
	}
	if row.LiveState == IslandLiveStateReset {
		return trapIslandRuntimeCheck(row.IslandID, IslandSanitizerTrapUseAfterReset, "island access after reset")
	}
	if row.LiveState == IslandLiveStateDead {
		return trapIslandRuntimeCheck(row.IslandID, IslandSanitizerTrapUseAfterFree, "island access after free")
	}
	if access.Epoch != row.Epoch {
		return trapIslandRuntimeCheck(row.IslandID, IslandSanitizerTrapStaleEpoch, "access epoch does not match metadata row")
	}
	if access.AccessWidthBytes <= 0 {
		return trapIslandRuntimeCheck(row.IslandID, IslandSanitizerTrapBounds, "access width must be positive")
	}
	if access.OffsetBytes < 0 || access.OffsetBytes > row.CapacityBytes-access.AccessWidthBytes {
		return trapIslandRuntimeCheck(row.IslandID, IslandSanitizerTrapBounds, "access exceeds island bounds")
	}
	return keepIslandRuntimeCheck(row.IslandID, "debug/sanitize mode keeps runtime check active")
}

func DecideIslandRuntimeCheckErasure(abi IslandMetadataABI, policy IslandSanitizerPolicy, row IslandMetadataRow, access IslandSanitizerAccess, proof IslandRuntimeProof) IslandRuntimeCheckResult {
	check := SanitizeIslandAccess(abi, policy, row, access)
	if check.Decision == IslandRuntimeCheckTrap {
		return check
	}
	if policy.Mode != IslandSanitizerModeRelease {
		return keepIslandRuntimeCheck(row.IslandID, "runtime check erasure is release-only")
	}
	if !proof.Validated || proof.ProofID == "" {
		return keepIslandRuntimeCheck(row.IslandID, "validated proof is required before runtime check erasure")
	}
	if proof.Kind != "bounds" || proof.IslandID != row.IslandID || proof.IslandID != access.ExpectedIslandID ||
		proof.Epoch != row.Epoch || proof.Epoch != access.Epoch || proof.BaseID != row.BaseID {
		return IslandRuntimeCheckResult{
			Decision: IslandRuntimeCheckKeep,
			Trap:     IslandSanitizerTrapProofMismatch,
			IslandID: row.IslandID,
			Reason:   fmt.Sprintf("proof %s does not match island metadata/access", proof.ProofID),
		}
	}
	return IslandRuntimeCheckResult{
		Decision: IslandRuntimeCheckErase,
		IslandID: row.IslandID,
		Reason:   "validated bounds proof matches island id, epoch, and base",
	}
}

func SanitizeIslandStorageProof(abi IslandMetadataABI, policy IslandSanitizerPolicy, row IslandMetadataRow, op IslandStorageOperation, proof IslandStorageProof) IslandRuntimeCheckResult {
	if !policy.Enabled {
		return keepIslandRuntimeCheck(row.IslandID, "island sanitizer policy is disabled")
	}
	if err := ValidateRuntimeIslandMetadataABI(abi); err != nil {
		return trapIslandRuntimeCheck(row.IslandID, IslandSanitizerTrapInvalidABI, err.Error())
	}
	if check := ValidateIslandMetadataRow(abi, row); !check.OK() {
		return trapFromMetadataCheck(check)
	}
	if !proof.Validated || proof.ProofID == "" {
		return trapIslandRuntimeCheck(row.IslandID, IslandSanitizerTrapMissingProof, "validated storage proof is required")
	}
	if op.IslandID != row.IslandID || proof.IslandID != row.IslandID {
		return trapIslandRuntimeCheck(row.IslandID, IslandSanitizerTrapWrongIslandID, "storage proof island_id does not match metadata row")
	}
	if op.Epoch != row.Epoch || proof.Epoch != row.Epoch {
		return trapIslandRuntimeCheck(row.IslandID, IslandSanitizerTrapStaleEpoch, "storage proof epoch does not match metadata row")
	}
	if op.BaseID != row.BaseID || proof.BaseID != row.BaseID ||
		op.StorageClass == "" || proof.StorageClass == "" ||
		op.StorageClass != proof.StorageClass || op.Target != proof.ProofTarget {
		return trapIslandRuntimeCheck(row.IslandID, IslandSanitizerTrapStorageMismatch, "storage proof does not match operation storage class, base, or target")
	}
	return keepIslandRuntimeCheck(row.IslandID, "validated storage proof matches island metadata")
}

func trapFromMetadataCheck(check IslandMetadataCheck) IslandRuntimeCheckResult {
	switch check.Trap {
	case IslandMetadataTrapInvalidABI:
		return trapIslandRuntimeCheck(check.IslandID, IslandSanitizerTrapInvalidABI, check.Reason)
	case IslandMetadataTrapIslandID:
		return trapIslandRuntimeCheck(check.IslandID, IslandSanitizerTrapWrongIslandID, check.Reason)
	case IslandMetadataTrapEpoch:
		return trapIslandRuntimeCheck(check.IslandID, IslandSanitizerTrapStaleEpoch, check.Reason)
	case IslandMetadataTrapBounds:
		return trapIslandRuntimeCheck(check.IslandID, IslandSanitizerTrapBounds, check.Reason)
	case IslandMetadataTrapQuota:
		return trapIslandRuntimeCheck(check.IslandID, IslandSanitizerTrapQuota, check.Reason)
	case IslandMetadataTrapLiveState:
		return trapIslandRuntimeCheck(check.IslandID, IslandSanitizerTrapUseAfterFree, check.Reason)
	default:
		return trapIslandRuntimeCheck(check.IslandID, IslandSanitizerTrapInvalidABI, check.Reason)
	}
}

func keepIslandRuntimeCheck(islandID string, reason string) IslandRuntimeCheckResult {
	return IslandRuntimeCheckResult{
		Decision: IslandRuntimeCheckKeep,
		IslandID: islandID,
		Reason:   reason,
	}
}

func trapIslandRuntimeCheck(islandID string, trap IslandSanitizerTrapCode, reason string) IslandRuntimeCheckResult {
	return IslandRuntimeCheckResult{
		Decision: IslandRuntimeCheckTrap,
		Trap:     trap,
		IslandID: islandID,
		Reason:   reason,
	}
}
