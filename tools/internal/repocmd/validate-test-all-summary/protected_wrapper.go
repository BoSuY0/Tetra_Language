package command

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"slices"

	"tetra_language/internal/strictjson"
	"tetra_language/tools/internal/verify/testallplan"
)

func newProtectedWrapperExpected(identity protectedIdentity, startMS, cutoffMS int64,
	approvedCommit, approvedTree string, planBytes, contractBytes []byte,
) (protectedExpected, error) {
	if !gitObjectID.MatchString(approvedCommit) || !gitObjectID.MatchString(approvedTree) ||
		len(approvedCommit) != len(approvedTree) {
		return protectedExpected{}, fmt.Errorf("invalid independently approved Git identity")
	}
	if identity.PlanSHA256 != fmt.Sprintf("%x", sha256.Sum256(planBytes)) {
		return protectedExpected{}, fmt.Errorf("wrapper plan does not match the protected pin")
	}
	var plan testallplan.Plan
	if err := strictjson.Decode(planBytes, &plan, strictjson.DefaultLimits()); err != nil {
		return protectedExpected{}, fmt.Errorf("decode pinned wrapper plan: %w", err)
	}
	if plan.Schema != testallplan.SchemaV2 || plan.Identity != identity.shadowIdentity ||
		plan.Profile != testallplan.FullProfile || plan.Mode != "full" ||
		plan.Platform != testallplan.FullPlatform || plan.Platform != identity.Target ||
		plan.ContractSHA256 != identity.ContractSHA256 || !plan.HasFullStepIDs() {
		return protectedExpected{}, fmt.Errorf("pinned plan does not match the Linux full wrapper")
	}
	return newProtectedExpected(identity, startMS, cutoffMS, contractBytes,
		func(raw []byte, profile, target string) ([]protectedUnit, error) {
			var contract struct {
				Schema         string                   `json:"schema"`
				ApprovedCommit string                   `json:"approved_commit"`
				ApprovedTree   string                   `json:"approved_tree"`
				Profile        string                   `json:"profile"`
				Platform       string                   `json:"platform"`
				Obligations    []testallplan.Obligation `json:"obligations"`
			}
			err := strictjson.DecodeExtensible(raw, &contract, strictjson.DefaultLimits())
			if err != nil {
				return nil, fmt.Errorf("decode pinned wrapper contract: %w", err)
			}
			if contract.Schema != "tetra.verify.test-all-contract.v1" ||
				contract.ApprovedCommit != approvedCommit || contract.ApprovedTree != approvedTree ||
				contract.Profile != profile || contract.Platform != target ||
				!slices.Equal(contract.Obligations, testallplan.FullObligations()) {
				return nil, fmt.Errorf("pinned contract does not match approved wrapper obligations")
			}
			units := make([]protectedUnit, 0, len(contract.Obligations))
			for _, obligation := range contract.Obligations {
				revision, err := json.Marshal(obligation)
				if err != nil {
					return nil, err
				}
				unitTarget := obligation.Target
				if unitTarget == "" {
					unitTarget = target
				}
				units = append(units, protectedUnit{
					ID: obligation.ID, Kind: obligation.ResultMode, Target: unitTarget,
					ArtifactName: obligation.Artifact, InputSHA256: identity.ContractSHA256,
					RevisionSHA256: fmt.Sprintf("%x", sha256.Sum256(revision)),
				})
			}
			return units, nil
		})
}
