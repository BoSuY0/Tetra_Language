package tobj

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"reflect"

	"tetra_language/compiler/internal/runtimeabi"
)

const ActorTaskMemoryIdentityCandidateSchemaV2 = "tetra.tobj.actor-task-memory-identity-" +
	"candidate.v2"

// This is a comparison row, not an ObjectRequirementRowIdentityV1. It cannot
// be passed to the object writer or selected by a V1 requirement profile.
type ActorTaskMemoryIdentityCandidateRowV2 struct {
	Kind            ObjectContractKindV1
	ParentDigest    [32]byte
	SuccessorDigest [32]byte
	SuccessorLeaf   runtimeabi.ActorTaskMemoryIdentityIDV2
}

// The candidate retains a validated full current parent. It neither edits
// that parent nor supplies an object, linker permit, or runtime authority.
type ActorTaskMemoryIdentityCandidateV2 struct {
	parent   ObjectRequirementProfileV1
	identity *runtimeabi.ActorTaskMemoryIdentityCatalogV2
	rows     []ActorTaskMemoryIdentityCandidateRowV2
	digest   [32]byte
}

func BuildActorTaskMemoryIdentityCandidateV2(
	parent ObjectRequirementProfileV1,
	identity *runtimeabi.ActorTaskMemoryIdentityCatalogV2,
) (*ActorTaskMemoryIdentityCandidateV2, error) {
	if err := identity.VerifyV2(); err != nil {
		return nil, err
	}
	if parent.Target != "linux-x64" || !parent.HasRequirement(ObjectRequirementOwnerActorTaskV1) {
		return nil, fmt.Errorf("Actor identity candidate v2: full Linux-x64 Actor parent required")
	}
	if err := ValidateObjectRequirementProfileV1(parent); err != nil {
		return nil, err
	}
	entryCount := 0
	for _, row := range parent.Rows {
		if row.Kind != ObjectContractActorEntryABIV1 {
			continue
		}
		entryCount++
		if hex.EncodeToString(row.Digest[:]) != runtimeabi.ActorTaskMemoryCurrentEntryDigestHexV2 {
			return nil, fmt.Errorf("Actor identity candidate v2: current kind31 byte identity differs")
		}
	}
	if entryCount != 1 {
		return nil, fmt.Errorf("Actor identity candidate v2: current kind31 absent or duplicated")
	}
	// Rebuild retained inputs so no caller-owned catalog state or row slice is
	// used as later proof. Only the exact thirteen authored leaves are copied.
	sources := make(
		[]runtimeabi.ActorTaskMemoryIdentitySourceV2,
		0,
		runtimeabi.ActorTaskMemoryIdentityCountV2,
	)
	for _, spec := range runtimeabi.ActorTaskMemoryIdentitySourcesV2() {
		leaf, ok := identity.LeafV2(spec.ID)
		if !ok {
			return nil, fmt.Errorf("Actor identity candidate v2: source leaf absent")
		}
		sources = append(
			sources,
			runtimeabi.ActorTaskMemoryIdentitySourceV2{ID: spec.ID, AuthoredPreimage: leaf.AuthoredPreimage},
		)
	}
	retained, err := runtimeabi.BuildActorTaskMemoryIdentityCatalogV2(sources)
	if err != nil {
		return nil, err
	}
	candidate := &ActorTaskMemoryIdentityCandidateV2{
		parent: CloneObjectRequirementProfileV1(parent), identity: retained,
	}
	for _, row := range parent.Rows {
		comparison := ActorTaskMemoryIdentityCandidateRowV2{
			Kind: row.Kind, ParentDigest: row.Digest, SuccessorDigest: row.Digest,
		}
		switch row.Kind {
		case ObjectContractActorDistributionV1:
			comparison.SuccessorLeaf = runtimeabi.ActorTaskMemoryDistributionV2
		case ObjectContractSupervisorFactoryV1:
			comparison.SuccessorLeaf = runtimeabi.ActorTaskMemoryFactoryV2
		case ObjectContractActorStructuredScopeV1:
			comparison.SuccessorLeaf = runtimeabi.ActorTaskMemoryScopeV2
		case ObjectContractActorRuntimeIntegratedV1:
			comparison.SuccessorLeaf = runtimeabi.ActorTaskMemoryIntegratedV2
		}
		if comparison.SuccessorLeaf != 0 {
			leaf, ok := retained.LeafV2(comparison.SuccessorLeaf)
			if !ok || hex.EncodeToString(row.Digest[:]) != leaf.Source.ParentSHA256 {
				return nil, fmt.Errorf(
					"Actor identity candidate v2: kind %d is not the exact source parent",
					row.Kind,
				)
			}
			comparison.SuccessorDigest = leaf.SuccessorDigest
		}
		candidate.rows = append(candidate.rows, comparison)
	}
	wire, err := json.Marshal(struct {
		Schema                string
		ProofScope            string
		Parent                ObjectRequirementProfileV1
		IdentityCatalogDigest [32]byte
		Rows                  []ActorTaskMemoryIdentityCandidateRowV2
	}{ActorTaskMemoryIdentityCandidateSchemaV2, runtimeabi.ActorTaskMemoryIdentityProofScopeV2,
		candidate.parent, retained.DigestV2(), candidate.rows})
	if err != nil {
		return nil, err
	}
	candidate.digest = sha256.Sum256(
		append([]byte(ActorTaskMemoryIdentityCandidateSchemaV2+"\x00"), wire...),
	)
	return candidate, nil
}

func (candidate *ActorTaskMemoryIdentityCandidateV2) VerifyV2() error {
	if candidate == nil {
		return fmt.Errorf("Actor identity candidate v2: candidate absent")
	}
	replayed, err := BuildActorTaskMemoryIdentityCandidateV2(candidate.parent, candidate.identity)
	if err != nil {
		return err
	}
	if candidate.digest != replayed.digest || !reflect.DeepEqual(candidate.rows, replayed.rows) {
		return fmt.Errorf("Actor identity candidate v2: retained comparison differs from exact replay")
	}
	return nil
}

func (candidate *ActorTaskMemoryIdentityCandidateV2) DigestV2() [32]byte {
	if candidate == nil {
		return [32]byte{}
	}
	return candidate.digest
}

func (
	candidate *ActorTaskMemoryIdentityCandidateV2,
) RowsV2() []ActorTaskMemoryIdentityCandidateRowV2 {
	if candidate == nil {
		return nil
	}
	return append([]ActorTaskMemoryIdentityCandidateRowV2(nil), candidate.rows...)
}
