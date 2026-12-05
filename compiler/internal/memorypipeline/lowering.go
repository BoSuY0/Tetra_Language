package memorypipeline

import (
	"fmt"
	"strings"

	"tetra_language/compiler/internal/allocplan"
	"tetra_language/compiler/internal/ir"
	"tetra_language/compiler/internal/loweringevidence"
	"tetra_language/compiler/internal/memoryfacts"
	"tetra_language/compiler/internal/memoryfacts/fromlowering"
)

func (s *State) ApplyLowering(
	program *ir.IRProgram,
	evidence loweringevidence.Evidence,
) error {
	// A checked Build latch is the normal source of this route. Public rows
	// and evidence can only force the checked candidate path to refuse; they
	// cannot authorize it without that private Build seal.
	loopCandidate := len(evidence.LoopCurrentOwnerPhysicalV1) != 0
	if s != nil {
		loopCandidate = loopCandidate || s.loopCurrentOwnerPhiV1 ||
			s.loopCurrentOwnerBuildSealV1 != nil ||
			s.loopCurrentOwnerSealV1 != nil ||
			programHasLoopCurrentOwnerPhiV1(s.PLIR) ||
			s.Plan != nil && (len(s.Plan.LoopCurrentOwnerPhisV1) != 0 ||
				len(s.Plan.LoopCurrentOwnerPhysicalV1) != 0)
	}
	return s.applyLoweringWithLoopCandidateV1(program, evidence, loopCandidate)
}

// ApplyLoopCurrentOwnerCandidateLoweringV1 stages a private physical-loop
// candidate after complete source and IR replay. Public ApplyLowering uses
// the same checked path; facade and final output remain quarantined.
func (s *State) ApplyLoopCurrentOwnerCandidateLoweringV1(
	program *ir.IRProgram,
	evidence loweringevidence.Evidence,
) error {
	return s.applyLoweringWithLoopCandidateV1(program, evidence, true)
}

func (s *State) applyLoweringWithLoopCandidateV1(
	program *ir.IRProgram,
	evidence loweringevidence.Evidence,
	loopCandidate bool,
) error {
	if s == nil {
		return fmt.Errorf("memorypipeline: nil state")
	}
	if s.Phase != PhasePlanned {
		return fmt.Errorf("memorypipeline: lowering requires planned phase, got %q", s.Phase)
	}
	if loopCandidate {
		if err := s.loopCurrentOwnerBuildSealV1.verify(s); err != nil {
			return err
		}
		if len(evidence.LoopCurrentOwnerPhysicalV1) == 0 {
			return fmt.Errorf("memorypipeline: loop current owner candidate has no physical row")
		}
	} else {
		if err := s.RefuseLoopCurrentOwnerPhysicalV1(); err != nil {
			return err
		}
	}
	if s.Plan == nil {
		return fmt.Errorf("memorypipeline: missing allocation plan")
	}
	if program == nil {
		return fmt.Errorf("memorypipeline: missing lowering result")
	}
	if s.Graph == nil {
		return fmt.Errorf("memorypipeline: missing memory fact graph")
	}
	if len(s.Plan.GuardedConsumeViewCFGV3) != 0 {
		if err := allocplan.VerifyReleasePlanForProgram(s.Plan, s.PLIR); err != nil {
			return fmt.Errorf("memorypipeline: V3 checked source replay: %w", err)
		}
	}
	// Guarded physical rows come from canonical lower before optimization.
	// Check their complete source and IR linkage before changing the graph,
	// plan, or phase. A later IR mutation must compare with this retained copy.
	candidatePlan := allocplan.ClonePlan(s.Plan)
	if err := s.CheckCollectionFieldCleanupPlanV1(); err != nil {
		return err
	}
	if err := candidatePlan.BindCollectionFieldCleanupLocalsV1(
		evidence.CollectionFieldCleanupsV1,
	); err != nil {
		return err
	}
	if err := allocplan.VerifyCollectionFieldCleanupIRV1(candidatePlan, program); err != nil {
		return err
	}
	if err := s.CheckFlatOptionalCapturePlanV4(); err != nil {
		return err
	}
	if err := candidatePlan.BindFlatOptionalCaptureLocalsV4(evidence.FlatOptionalCapturesV4); err !=
		nil {
		return err
	}
	if err := allocplan.VerifyFlatOptionalCaptureIRV4(candidatePlan, program); err != nil {
		return err
	}
	candidatePlan.GuardedConsumePhysicalV2 = make(
		[]allocplan.GuardedConsumePhysicalV2,
		len(evidence.GuardedConsumePhysicalV2),
	)
	for index, row := range evidence.GuardedConsumePhysicalV2 {
		candidatePlan.GuardedConsumePhysicalV2[index] =
			allocplan.CloneGuardedConsumePhysicalV2(row)
	}
	if len(evidence.GuardedConsumeViewPhysicalV3) != 0 {
		candidatePlan.GuardedConsumeViewPhysicalV3 = make(
			[]allocplan.GuardedConsumeViewPhysicalV3,
			len(evidence.GuardedConsumeViewPhysicalV3),
		)
		for index, row := range evidence.GuardedConsumeViewPhysicalV3 {
			candidatePlan.GuardedConsumeViewPhysicalV3[index] =
				allocplan.CloneGuardedConsumeViewPhysicalV3(row)
		}
	}
	if len(evidence.LoopCurrentOwnerPhysicalV1) != 0 {
		candidatePlan.LoopCurrentOwnerPhysicalV1 = make(
			[]allocplan.LoopCurrentOwnerPhysicalV1,
			len(evidence.LoopCurrentOwnerPhysicalV1),
		)
		for index, row := range evidence.LoopCurrentOwnerPhysicalV1 {
			candidatePlan.LoopCurrentOwnerPhysicalV1[index] =
				allocplan.CloneLoopCurrentOwnerPhysicalV1(row)
		}
	}
	if err := allocplan.VerifyGuardedConsumePhysicalIRV2(candidatePlan, program); err != nil {
		return fmt.Errorf("memorypipeline: %w", err)
	}
	if err := allocplan.VerifyGuardedConsumeViewPhysicalIRV3(candidatePlan, program); err != nil {
		return fmt.Errorf("memorypipeline: %w", err)
	}
	if err := allocplan.VerifyLoopCurrentOwnerPhysicalIRV1(candidatePlan, program); err != nil {
		return fmt.Errorf("memorypipeline: %w", err)
	}
	rows := map[string]loweringevidence.Allocation{}
	for _, row := range evidence.Allocations {
		rows[loweringKey(row.Function, row.AllocationID)] = row
	}
	for fnIndex := range candidatePlan.Functions {
		fn := &candidatePlan.Functions[fnIndex]
		for allocIndex := range fn.Allocations {
			alloc := &fn.Allocations[allocIndex]
			row, ok := rows[loweringKey(fn.Name, alloc.ID)]
			if !ok {
				return fmt.Errorf(
					"memorypipeline: missing lowering evidence for %s/%s",
					fn.Name,
					alloc.ID,
				)
			}
			alloc.ActualLoweringStorage = row.ActualStorage
			alloc.LoweredArtifactID = row.ArtifactID
			alloc.LoweringStatus = loweringStatus(*alloc, row)
			alloc.ValidationStatus = loweringValidationStatus(*alloc, row)
			alloc.RuntimePath = ""
			alloc.DecisionCode = row.DecisionCode
			allocplan.ApplyLoweredAllocationReportHooksWithOptions(
				alloc,
				s.allocOptions,
			)
		}
	}
	if err := allocplan.VerifyLowered(candidatePlan); err != nil {
		return err
	}
	candidateGraph := s.Graph.Clone()
	if candidateGraph == nil {
		return fmt.Errorf("memorypipeline: missing memory fact graph clone")
	}
	if err := fromlowering.AddFacts(candidateGraph, evidence); err != nil {
		return err
	}
	if err := attachLoweringToPlanFacts(candidateGraph, candidatePlan, rows); err != nil {
		return err
	}
	if err := candidateGraph.Validate(); err != nil {
		return err
	}
	var guardedViewSeal *guardedConsumeViewSealV3
	if len(candidatePlan.GuardedConsumeViewCFGV3) != 0 {
		seal, err := newGuardedConsumeViewSealV3(
			candidatePlan, s.PLIR, candidateGraph, program,
		)
		if err != nil {
			return err
		}
		guardedViewSeal = seal
	}
	var loopSeal *loopCurrentOwnerSealV1
	if loopCandidate {
		seal, err := newLoopCurrentOwnerSealV1(
			s, candidatePlan, candidateGraph, program,
		)
		if err != nil {
			return err
		}
		loopSeal = seal
	}
	s.Plan = candidatePlan
	s.Graph = candidateGraph
	s.guardedViewSealV3 = guardedViewSeal
	s.loopCurrentOwnerSealV1 = loopSeal
	s.Phase = PhaseLowered
	return nil
}

func (s *State) ApplyOptimization(delta memoryfacts.Delta) error {
	if s == nil {
		return fmt.Errorf("memorypipeline: nil state")
	}
	if s.guardedViewSealV3 != nil || s.Plan != nil && len(s.Plan.GuardedConsumeViewCFGV3) != 0 {
		return fmt.Errorf("memorypipeline: V3 guarded view needs checked optimizer ticket")
	}
	if s.loopCurrentOwnerPhiV1 || s.loopCurrentOwnerSealV1 != nil ||
		s.Plan != nil && (len(s.Plan.LoopCurrentOwnerPhisV1) != 0 ||
			len(s.Plan.LoopCurrentOwnerPhysicalV1) != 0) {
		return fmt.Errorf("memorypipeline: loop current owner needs checked optimizer ticket")
	}
	if s.Phase == PhaseOptimized {
		return nil
	}
	if err := s.requirePhaseAtLeast(PhaseLowered); err != nil {
		return err
	}
	if s.Graph == nil {
		return fmt.Errorf("memorypipeline: missing graph")
	}
	if delta.Stage == "" {
		delta.Stage = memoryfacts.StageOptimization
	}
	if err := s.Graph.Apply(delta); err != nil {
		return err
	}
	s.Phase = PhaseOptimized
	return nil
}

func (s *State) SkipOptimization() error {
	return s.ApplyOptimization(memoryfacts.Delta{Stage: memoryfacts.StageOptimization})
}

func loweringKey(function, allocationID string) string {
	return function + "\x00" + allocationID
}

func attachLoweringToPlanFacts(
	graph *memoryfacts.Graph,
	plan *allocplan.Plan,
	rows map[string]loweringevidence.Allocation,
) error {
	for _, fn := range plan.Functions {
		for _, alloc := range fn.Allocations {
			row, ok := rows[loweringKey(fn.Name, alloc.ID)]
			if !ok {
				continue
			}
			factIDs := append(
				[]memoryfacts.FactID{
					memoryfacts.FactID("allocplan:" + fn.Name + ":" + alloc.ID),
				},
				allocationSourceFactIDs(alloc.SourceFactIDs)...,
			)
			seen := map[memoryfacts.FactID]struct{}{}
			for _, factID := range factIDs {
				if _, ok := seen[factID]; ok {
					continue
				}
				seen[factID] = struct{}{}
				if err := attachLoweringToFact(graph, factID, alloc, row); err != nil {
					return err
				}
			}
		}
	}
	return graph.Validate()
}

func attachLoweringToFact(
	graph *memoryfacts.Graph,
	factID memoryfacts.FactID,
	alloc allocplan.Allocation,
	row loweringevidence.Allocation,
) error {
	fact, ok := graph.Fact(factID)
	if !ok {
		return nil
	}
	if !allocationFactCarriesLowering(fact) {
		return nil
	}
	if err := graph.AttachLoweringStorage(
		factID,
		memoryfacts.StorageClass(alloc.PlannedStorage),
		memoryfacts.StorageClass(row.ActualStorage),
		row.ArtifactID,
	); err != nil {
		return err
	}
	if allocationFactValidationPasses(fact, alloc) {
		if err := graph.MarkValidated(factID, "allocation_lowering_validator"); err != nil {
			return err
		}
	}
	return nil
}

func allocationSourceFactIDs(ids []string) []memoryfacts.FactID {
	out := make([]memoryfacts.FactID, 0, len(ids))
	for _, id := range ids {
		if strings.TrimSpace(id) == "" {
			continue
		}
		out = append(out, memoryfacts.FactID(id))
	}
	return out
}

func allocationFactCarriesLowering(fact memoryfacts.Fact) bool {
	switch fact.Claim {
	case memoryfacts.ClaimAllocationBaseMetadata,
		memoryfacts.ClaimUnsafeVerifiedRootAllocationBase,
		memoryfacts.ClaimTrustedStorage,
		memoryfacts.ClaimStorageLowering:
		return true
	default:
		return false
	}
}

func allocationFactValidationPasses(
	fact memoryfacts.Fact,
	alloc allocplan.Allocation,
) bool {
	if !strings.HasPrefix(alloc.ValidationStatus, "validated") {
		return false
	}
	if memoryfacts.RuntimeProofRequiredStorage(
		string(alloc.PlannedStorage),
		string(alloc.ActualLoweringStorage),
	) {
		return false
	}
	if memoryfacts.ValidatedTrustedStorageHeapFallback(
		string(alloc.PlannedStorage),
		string(alloc.ActualLoweringStorage),
	) {
		return false
	}
	if memoryfacts.UnsafeExternalRootTrustedStorage(
		string(fact.ProvenanceClass),
		string(fact.UnsafeClass),
		string(alloc.PlannedStorage),
		string(alloc.ActualLoweringStorage),
	) {
		return false
	}
	return true
}

func loweringStatus(
	alloc allocplan.Allocation,
	row loweringevidence.Allocation,
) string {
	planned := alloc.PlannedStorage
	if planned == "" {
		planned = alloc.Storage
	}
	if row.ActualStorage == planned {
		switch row.ActualStorage {
		case allocplan.StorageEliminated:
			return "eliminated_lowering"
		case allocplan.StorageRegister:
			return "register_lowering"
		case allocplan.StorageStack:
			return "stack_lowering"
		case allocplan.StorageRegion:
			return "region_lowering"
		case allocplan.StorageFunctionTempRegion:
			return "function_temp_region_lowering"
		case allocplan.StorageExplicitIsland:
			return "explicit_island_lowering"
		case allocplan.StorageTaskRegion:
			return "task_region_lowering"
		case allocplan.StorageActorMoveRegion:
			return "actor_move_region_lowering"
		case allocplan.StorageHeap:
			return "heap_lowering"
		case allocplan.StorageLargeMmap:
			return "large_mmap_lowering"
		case allocplan.StorageExternal:
			return "external_lowering"
		default:
			return "lowered"
		}
	}
	if row.ActualStorage == allocplan.StorageUnknownConservative {
		return "lowered_missing_artifact"
	}
	return "lowered_fallback"
}

func loweringValidationStatus(
	alloc allocplan.Allocation,
	row loweringevidence.Allocation,
) string {
	switch row.ActualStorage {
	case allocplan.StorageEliminated, allocplan.StorageRegister, allocplan.StorageStack:
		return "validated_no_escape"
	case allocplan.StorageRegion:
		return "validated_region_scope"
	case allocplan.StorageFunctionTempRegion:
		return "validated_function_temp_region_scope"
	case allocplan.StorageExplicitIsland:
		if alloc.LengthStatus == allocplan.LengthStatusValidEmpty {
			return "validated_empty_no_backing"
		}
		return "validated_explicit_island_scope"
	case allocplan.StorageTaskRegion:
		return "validated_task_region_scope"
	case allocplan.StorageActorMoveRegion:
		return "validated_actor_move_region_scope"
	case allocplan.StorageHeap, allocplan.StorageLargeMmap, allocplan.StorageExternal:
		return "validated_heap_fallback"
	default:
		return "lowering_unvalidated"
	}
}
