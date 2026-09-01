package cache

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"

	"tetra_language/compiler/internal/format/tobj"
)

type StructuredScopeCacheIdentityV1 struct {
	RequirementBits uint64
	ObjectTableHash string
	Kind26Digest    string
}

func BuildStructuredScopeCacheIdentityV1(
	profile tobj.ObjectRequirementProfileV1,
) (StructuredScopeCacheIdentityV1, error) {
	if err := tobj.ValidateStructuredScopeRequirementProfileV1(profile); err != nil {
		return StructuredScopeCacheIdentityV1{}, fmt.Errorf(
			"structured scope cache identity: %w",
			err,
		)
	}
	raw, err := tobj.ObjectContractTableBytesV1(profile)
	if err != nil {
		return StructuredScopeCacheIdentityV1{}, err
	}
	digest := sha256.Sum256(raw)
	return StructuredScopeCacheIdentityV1{
		RequirementBits: uint64(profile.Requirements),
		ObjectTableHash: "sha256:" + hex.EncodeToString(digest[:]),
		Kind26Digest:    "sha256:" + tobj.StructuredScopeObjectDigestV1,
	}, nil
}

func ValidateStructuredScopeIncrementalSummaryV1(
	summary IncrementalModuleSummary,
) error {
	if summary.ObjectRequirementSchema != tobj.ObjectRequirementProfileSchemaV1 {
		return fmt.Errorf("structured scope incremental summary: stale requirement schema")
	}
	if summary.ObjectRequirementBits&uint64(tobj.ObjectRequirementStructuredScopeV1) == 0 {
		return fmt.Errorf("structured scope incremental summary: requirement bit 14 is missing")
	}
	want := "sha256:" + tobj.StructuredScopeObjectDigestV1
	for _, row := range summary.ObjectContractRows {
		if row.Kind == uint32(tobj.ObjectContractActorStructuredScopeV1) {
			if row.Digest != want {
				return fmt.Errorf("structured scope incremental summary: kind 26 digest is stale")
			}
			return nil
		}
	}
	return fmt.Errorf("structured scope incremental summary: kind 26 row is missing")
}
