package fromplir

import (
	"fmt"

	"tetra_language/compiler/internal/plir"
)

func Build(programID string, prog *plir.Program) (*Graph, error) {
	graph := NewGraph(programID)
	if err := addRepresentationMetadataFact(graph); err != nil {
		return nil, err
	}
	if prog != nil {
		if err := validatePLIRFunctionSummaryCompleteness(prog); err != nil {
			return nil, err
		}
		if err := addReleaseContractFacts(graph, prog); err != nil {
			return nil, err
		}
		if err := addPLIRFacts(graph, prog); err != nil {
			return nil, err
		}
	}
	if err := graph.Validate(); err != nil {
		return nil, err
	}
	return graph, nil
}

func validatePLIRFunctionSummaryCompleteness(prog *plir.Program) error {
	for _, fn := range prog.Funcs {
		if err := plir.VerifyFunctionSummaryCompleteness(fn); err != nil {
			return err
		}
		if fn.Summary == nil {
			continue
		}
		if fn.Summary.ContractSchema == "" {
			return fmt.Errorf(
				"memoryfacts: plir function %s summary missing contract schema",
				fn.Name,
			)
		}
		if fn.Summary.ContractDigest == "" {
			return fmt.Errorf(
				"memoryfacts: plir function %s summary missing contract digest",
				fn.Name,
			)
		}
	}
	return nil
}

func plirFactRequiresValue(kind plir.FactKind) bool {
	switch kind {
	case plir.FactLenStable, plir.FactIndexInRange, plir.FactRegionAlive,
		plir.FactNoEscape, plir.FactNoAlias, plir.FactNonNull,
		plir.FactMaybeNull, plir.FactAligned, plir.FactProvenanceKnown,
		plir.FactProvenanceUnknown, plir.FactOwned, plir.FactBorrowedImm,
		plir.FactBorrowedMut, plir.FactMoved, plir.FactDerivedWindow:
		return true
	default:
		return false
	}
}

func suppressRawVerifiedRootGenericFact(fact plir.Fact, value plir.Value) bool {
	if value.Alloc == nil || value.Alloc.Builtin != "core.__alloc_bytes_internal" {
		return false
	}
	switch fact.Kind {
	case plir.FactProvenanceKnown, plir.FactRegionAlive:
		return true
	default:
		return false
	}
}

func addRepresentationMetadataFact(graph *Graph) error {
	id, err := graph.AddFact(Fact{
		ID:              "semantics:representation-metadata:not-user-assignable",
		SiteID:          "semantics:representation-metadata",
		SourceStage:     StageSemantics,
		ProvenanceClass: ProvenanceSafeKnown,
		UnsafeClass:     UnsafeSafe,
		Claim:           "safe_representation_metadata: not_user_assignable",
		Reason:          "slice/String representation metadata is not user-assignable state",
	})
	if err != nil {
		return err
	}
	return graph.MarkValidated(id, "representation_namespace_validator")
}

func addPLIRFacts(graph *Graph, prog *plir.Program) error {
	callSummaries := buildAllocationReadOnlyCallSummaries(prog)
	releaseDescriptors := releaseDescriptorsByID(prog)
	for _, fn := range prog.Funcs {
		values := map[string]plir.Value{}
		for _, value := range fn.Values {
			values[value.ID] = value
		}
		opsByOutput := map[string]plir.Operation{}
		for _, op := range fn.Ops {
			for _, output := range op.Outputs {
				if _, exists := opsByOutput[output]; !exists {
					opsByOutput[output] = op
				}
			}
		}
		factIDs := map[plirFactKey]FactID{}
		factIDsByPLIRID := map[string]FactID{}
		for _, pf := range fn.Facts {
			value, ok := values[pf.ValueID]
			if !ok && (pf.ValueID != "" || plirFactRequiresValue(pf.Kind)) {
				return fmt.Errorf(
					"memoryfacts: plir function %s fact %q references missing value_id %q",
					fn.Name,
					pf.ID,
					pf.ValueID,
				)
			}
			if suppressRawVerifiedRootGenericFact(pf, value) {
				continue
			}
			fact := Fact{
				ID:         FactID(fmt.Sprintf("plir:%s:%s", fn.Name, pf.ID)),
				FunctionID: fn.Name,
				ValueID:    pf.ValueID,
				IslandID:   islandIDForPLIRFact(pf, value),
				Epoch:      epochForPLIRFact(pf, value),
				BaseID:     baseIDForPLIRFact(pf, value),
				SiteID: nonEmpty(
					pf.Source,
					fmt.Sprintf("%s:%s", fn.Name, pf.ID),
				),
				SourceSpan:       pf.Source,
				TypeName:         value.Type,
				SourceStage:      StagePLIR,
				ProvenanceClass:  provenanceClassForPLIRFact(pf, value),
				UnsafeClass:      unsafeClassForPLIRFact(pf, value),
				RegionID:         nonEmpty(pf.Region, value.Region),
				OwnerID:          ownerForPLIRValue(value),
				BorrowState:      borrowStateForPLIRFact(pf),
				EscapeState:      escapeStateForPLIRFact(pf, value),
				AliasState:       aliasStateForPLIRFact(pf),
				AllocationSiteID: allocationSiteIDForPLIRValue(value),
				Claim:            claimForPLIRFact(pf),
				Reason:           pf.Reason,
			}
			id, err := graph.AddFact(fact)
			if err != nil {
				return err
			}
			factIDs[plirFactKey{kind: pf.Kind, valueID: pf.ValueID}] = id
			factIDsByPLIRID[pf.ID] = id
		}
		for _, pf := range fn.Facts {
			value := values[pf.ValueID]
			parentID := factIDsByPLIRID[pf.ID]
			parent, ok := graph.Fact(parentID)
			if !ok {
				continue
			}
			switch pf.Kind {
			case plir.FactBorrowedImm, plir.FactBorrowedMut:
				if err := addBorrowMetadataFacts(graph, parent, value, opsByOutput[pf.ValueID]); err != nil {
					return err
				}
				if err := addBorrowAggregateV0Facts(graph, parent, value, opsByOutput[pf.ValueID]); err != nil {
					return err
				}
			case plir.FactOwned:
				if isCopyAllocationValue(value) {
					if err := addCopyMetadataFacts(
						graph,
						parent,
						value,
						opsByOutput[pf.ValueID],
						factIDs,
						values,
					); err != nil {
						return err
					}
				}
			case plir.FactNoAlias:
				if err := addNoAliasMetadataFacts(graph, parent, value); err != nil {
					return err
				}
			case plir.FactDerivedWindow:
				if err := addSliceViewBoundsCheckFact(
					graph,
					parent,
					value,
					opsByOutput[pf.ValueID],
				); err != nil {
					return err
				}
			}
		}
		if err := addAllocationIntentSummaryFacts(graph, fn, values, callSummaries); err != nil {
			return err
		}
		if err := addFunctionSummaryFacts(
			graph,
			fn,
			values,
			factIDs,
			releaseDescriptors,
		); err != nil {
			return err
		}
		if err := addReleaseUseFacts(graph, fn, releaseDescriptors); err != nil {
			return err
		}
		for _, op := range fn.Ops {
			if isCopyIntoOperation(op) {
				if err := addCopyIntoFacts(graph, fn.Name, op, values); err != nil {
					return err
				}
			}
			if op.Kind != plir.OpUnsafe {
				continue
			}
			if isSafeWrapperPromotionOperation(op) {
				if err := addSafeWrapperPromotionRejectionFact(
					graph,
					fn.Name,
					op,
					values,
					factIDs,
				); err != nil {
					return err
				}
				continue
			}
			claim, provenance, unsafeClass, ok := unsafeOperationClaim(op)
			if !ok {
				continue
			}
			valueID := ""
			if len(op.Outputs) > 0 {
				valueID = op.Outputs[0]
			}
			costClass := costClassForUnsafeOperationClaim(
				claim,
				provenance,
				unsafeClass,
			)
			fact := Fact{
				ID: FactID(
					fmt.Sprintf("plir:%s:%s:unsafe", fn.Name, op.ID),
				),
				FunctionID: fn.Name,
				ValueID:    valueID,
				SiteID: nonEmpty(
					op.Source,
					fmt.Sprintf("%s:%s", fn.Name, op.ID),
				),
				SourceSpan:       op.Source,
				SourceStage:      StagePLIR,
				ProvenanceClass:  provenance,
				UnsafeClass:      unsafeClass,
				Claim:            claim,
				CostClass:        costClass,
				NormalBuildCheck: costClass == CostDynamicCheckRequired,
				Reason:           op.Note,
			}
			if claim == "unsafe_contract_static_untrusted" {
				fact.AliasState = AliasInvalidatedByCall
				fact.ValidatorName = "unsafe_static_contract_validator"
			}
			if claim == "unsafe_contract_runtime_checkable" {
				fact.ValidatorName = "unsafe_runtime_contract_validator"
			}
			id, err := graph.AddFact(fact)
			if err != nil {
				return err
			}
			if err := finalizeUnsafeOperationFact(graph, id, claim, provenance, unsafeClass); err != nil {
				return err
			}
		}
	}
	return nil
}
