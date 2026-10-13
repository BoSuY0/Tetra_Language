package fromplir

import (
	"fmt"
	"slices"
	"sort"

	"tetra_language/compiler/internal/plir"
	"tetra_language/compiler/internal/releasecontract"
)

const releaseContractValidatorV1 = "plir_release_contract_v1"

func addValidatedReleaseFact(graph *Graph, fact Fact) error {
	id, err := graph.AddFact(fact)
	if err != nil {
		return err
	}
	return graph.MarkValidated(id, releaseContractValidatorV1)
}

func addReleaseContractFacts(graph *Graph, prog *plir.Program) error {
	if !plir.ProgramHasReleaseMetadata(prog) {
		return nil
	}
	if err := plir.VerifyProgram(prog); err != nil {
		return fmt.Errorf("memoryfacts: invalid PLIR release contract: %w", err)
	}
	for _, fn := range prog.Funcs {
		if fn.ReleaseUnsupported == nil {
			continue
		}
		id, err := graph.AddFact(Fact{
			ID: FactID(fmt.Sprintf(
				"plir:%s:release-lifecycle-unsupported",
				fn.Name,
			)),
			FunctionID:      fn.Name,
			ContractSchema:  fn.ReleaseUnsupported.Schema,
			ContractDigest:  fn.ReleaseUnsupported.Digest,
			SiteID:          "release-lifecycle-unsupported:" + fn.Name,
			SourceStage:     StagePLIR,
			ProvenanceClass: ProvenanceSafeKnown,
			UnsafeClass:     UnsafeSafe,
			Claim:           ClaimReleaseLifecycleUnsupported,
			CostClass:       CostUnsupportedRejected,
			Reason:          fn.ReleaseUnsupported.Reason,
		})
		if err != nil {
			return err
		}
		if err := graph.MarkValidated(
			id,
			"plir_release_lifecycle_unsupported_v1",
		); err != nil {
			return err
		}
	}
	descriptors := releaseDescriptorsByID(prog)
	for _, descriptor := range prog.ReleaseDescriptorPool.Descriptors {
		if err := addReleaseDescriptorFacts(graph, prog, descriptor); err != nil {
			return err
		}
	}
	for _, fn := range prog.Funcs {
		for _, binding := range fn.ReleaseBindings {
			descriptor := descriptors[binding.DescriptorID]
			if err := addReleaseBindingFacts(
				graph,
				binding,
				descriptor,
				descriptors,
			); err != nil {
				return err
			}
		}
	}
	return nil
}

func releaseDescriptorsByID(
	prog *plir.Program,
) map[string]releasecontract.ReleaseDescriptorV1 {
	out := make(
		map[string]releasecontract.ReleaseDescriptorV1,
		len(prog.ReleaseDescriptorPool.Descriptors),
	)
	for _, descriptor := range prog.ReleaseDescriptorPool.Descriptors {
		out[descriptor.ID] = descriptor
	}
	return out
}

func addReleaseDescriptorFacts(
	graph *Graph,
	prog *plir.Program,
	descriptor releasecontract.ReleaseDescriptorV1,
) error {
	base := Fact{
		ID: FactID(fmt.Sprintf(
			"plir:release-descriptor:%s",
			descriptor.ID,
		)),
		ContractSchema:      prog.ReleaseABI,
		ContractDigest:      prog.ReleaseDescriptorPool.Digest,
		SiteID:              "release-descriptor:" + descriptor.ID,
		TypeName:            string(descriptor.Layout.Kind),
		SourceStage:         StagePLIR,
		ProvenanceClass:     ProvenanceSafeOwned,
		UnsafeClass:         UnsafeSafe,
		AliasState:          AliasUnique,
		ReleaseDescriptorID: descriptor.ID,
		ReleaseAction:       string(descriptor.Action.Kind),
		ReleaseGuardIDs:     releaseGuardIDs(descriptor),
		EarlyReleaseSafe:    descriptor.EarlyReleaseSafe,
		Claim:               ClaimReleaseDescriptor,
		Reason:              "PLIR v2 canonical release descriptor",
	}
	if err := addValidatedReleaseFact(graph, base); err != nil {
		return err
	}
	if !descriptor.EarlyReleaseSafe {
		return nil
	}
	base.ID = FactID(fmt.Sprintf(
		"plir:release-descriptor:%s:early-release-safe",
		descriptor.ID,
	))
	base.Claim = ClaimEarlyReleaseSafe
	base.Reason = "descriptor permits proven last-use release"
	return addValidatedReleaseFact(graph, base)
}

func addReleaseBindingFacts(
	graph *Graph,
	binding releasecontract.ReleaseBindingV1,
	descriptor releasecontract.ReleaseDescriptorV1,
	descriptors map[string]releasecontract.ReleaseDescriptorV1,
) error {
	base := Fact{
		ID: FactID(fmt.Sprintf(
			"plir:%s:release-binding:%s",
			binding.FunctionID,
			binding.ID,
		)),
		FunctionID:           binding.FunctionID,
		ContractSchema:       releasecontract.ReleaseBindingSchemaV1,
		ContractDigest:       binding.Digest,
		ValueID:              binding.ValueID,
		TypeName:             binding.TypeName,
		LifetimeBirth:        binding.BirthID,
		SiteID:               "release-binding:" + binding.ID,
		SourceStage:          StagePLIR,
		ProvenanceClass:      ProvenanceSafeOwned,
		UnsafeClass:          UnsafeSafe,
		AliasState:           AliasUnique,
		ReleaseDescriptorID:  binding.DescriptorID,
		ReleaseBindingID:     binding.ID,
		ReleaseBindingDigest: binding.Digest,
		ReleaseValueID:       binding.ValueID,
		ReleaseBirthID:       binding.BirthID,
		ReleaseAction:        string(descriptor.Action.Kind),
		ReleaseGuardIDs: scopedReleaseGuardIDs(
			binding.DescriptorID,
			descriptors,
		),
		EarlyReleaseSafe: descriptor.EarlyReleaseSafe,
		Claim:            ClaimReleaseBinding,
		Reason:           "PLIR v2 concrete release binding",
	}
	if err := addValidatedReleaseFact(graph, base); err != nil {
		return err
	}
	for _, token := range binding.Tokens {
		ordinal := token.TokenOrdinal
		fact := base
		fact.ID = FactID(fmt.Sprintf(
			"plir:%s:release-binding:%s:token:%d",
			binding.FunctionID,
			binding.ID,
			token.TokenOrdinal,
		))
		fact.ValueID = token.TokenValueID
		fact.SiteID = fmt.Sprintf(
			"release-binding:%s:token:%d",
			binding.ID,
			token.TokenOrdinal,
		)
		fact.ReleaseLeafPath = token.LeafPath
		fact.ReleaseTokenValueID = token.TokenValueID
		fact.ReleaseTokenOrdinal = &ordinal
		fact.ReleaseAllocationKind = string(token.Allocation.Kind)
		fact.ReleaseAllocationValueID = token.Allocation.AllocationValueID
		fact.Claim = ClaimReleaseTokenBinding
		fact.Reason = "release token is bound to an exact allocation leaf"
		if err := addValidatedReleaseFact(graph, fact); err != nil {
			return err
		}
	}
	for index, flag := range binding.DropFlags {
		word := flag.WordIndex
		bit := flag.BitIndex
		fact := base
		fact.ID = FactID(fmt.Sprintf(
			"plir:%s:release-binding:%s:drop-flag:%d",
			binding.FunctionID,
			binding.ID,
			index,
		))
		fact.ValueID = flag.StateValueID
		fact.SiteID = fmt.Sprintf(
			"release-binding:%s:drop-flag:%d",
			binding.ID,
			index,
		)
		fact.ReleaseLeafPath = flag.ValuePath
		fact.ReleaseDropFlagID = flag.FlagID
		fact.ReleaseDropFlagMode = string(flag.Mode)
		fact.ReleaseDropFlagStateValueID = flag.StateValueID
		if flag.Mode == releasecontract.ReleaseDropFlagBitset {
			fact.ReleaseDropFlagWordIndex = &word
			fact.ReleaseDropFlagBitIndex = &bit
		}
		fact.Claim = ClaimReleaseDropFlagBinding
		fact.Reason = "release guard is bound to concrete drop state"
		if err := addValidatedReleaseFact(graph, fact); err != nil {
			return err
		}
	}
	return nil
}

func releaseGuardIDs(descriptor releasecontract.ReleaseDescriptorV1) []string {
	ids := make([]string, 0, len(descriptor.Guards))
	for _, guard := range descriptor.Guards {
		ids = append(ids, guard.ID)
	}
	for _, child := range descriptor.Children {
		for _, guard := range child.Guards {
			ids = append(ids, guard.ID)
		}
	}
	sort.Strings(ids)
	// The payloads of one enum case share that case's tag guard.
	return slices.Compact(ids)
}

func scopedReleaseGuardIDs(
	descriptorID string,
	descriptors map[string]releasecontract.ReleaseDescriptorV1,
) []string {
	seenDescriptors := map[string]struct{}{}
	guardIDs := map[string]struct{}{}
	var visit func(string)
	visit = func(id string) {
		if _, seen := seenDescriptors[id]; seen {
			return
		}
		seenDescriptors[id] = struct{}{}
		descriptor, ok := descriptors[id]
		if !ok {
			return
		}
		for _, guard := range descriptor.Guards {
			guardIDs[guard.ID] = struct{}{}
		}
		for _, child := range descriptor.Children {
			for _, guard := range child.Guards {
				guardIDs[guard.ID] = struct{}{}
			}
			if child.DescriptorID != "" {
				visit(child.DescriptorID)
			}
		}
	}
	visit(descriptorID)
	out := make([]string, 0, len(guardIDs))
	for guardID := range guardIDs {
		out = append(out, guardID)
	}
	sort.Strings(out)
	return out
}

func addReleaseUseFacts(
	graph *Graph,
	fn plir.Function,
	descriptors map[string]releasecontract.ReleaseDescriptorV1,
) error {
	bindings := make(
		map[string]releasecontract.ReleaseBindingV1,
		len(fn.ReleaseBindings),
	)
	for _, binding := range fn.ReleaseBindings {
		bindings[binding.ID] = binding
	}
	for _, op := range fn.Ops {
		for index, use := range op.ReleaseUses {
			fact := releaseUseFact(
				fn.Name,
				op.ID,
				op.Source,
				index,
				use,
				bindings[use.BindingID],
				descriptors[use.DescriptorID],
			)
			if err := addValidatedReleaseFact(graph, fact); err != nil {
				return err
			}
		}
	}
	for index, action := range fn.CleanupPlan {
		if action.ReleaseBindingID == "" {
			continue
		}
		use := plir.ReleaseUseV1{
			Role:         plir.ReleaseUseDrop,
			BindingID:    action.ReleaseBindingID,
			DescriptorID: action.ReleaseDescriptorID,
			GuardIDs:     action.GuardIDs,
		}
		fact := releaseUseFact(
			fn.Name,
			fmt.Sprintf("cleanup:%d", action.Order),
			action.Source,
			index,
			use,
			bindings[use.BindingID],
			descriptors[use.DescriptorID],
		)
		if err := addValidatedReleaseFact(graph, fact); err != nil {
			return err
		}
	}
	return nil
}

func releaseUseFact(
	functionID string,
	actionID string,
	source string,
	index int,
	use plir.ReleaseUseV1,
	binding releasecontract.ReleaseBindingV1,
	descriptor releasecontract.ReleaseDescriptorV1,
) Fact {
	return Fact{
		ID: FactID(fmt.Sprintf(
			"plir:%s:release-use:%s:%d",
			functionID,
			actionID,
			index,
		)),
		FunctionID:           functionID,
		ContractSchema:       releasecontract.ReleaseBindingSchemaV1,
		ContractDigest:       binding.Digest,
		ValueID:              binding.ValueID,
		SiteID:               actionID,
		SourceSpan:           source,
		TypeName:             binding.TypeName,
		LifetimeBirth:        binding.BirthID,
		SourceStage:          StagePLIR,
		ProvenanceClass:      ProvenanceSafeOwned,
		UnsafeClass:          UnsafeSafe,
		AliasState:           AliasUnique,
		ReleaseDescriptorID:  use.DescriptorID,
		ReleaseBindingID:     use.BindingID,
		ReleaseBindingDigest: binding.Digest,
		ReleaseValueID:       binding.ValueID,
		ReleaseBirthID:       binding.BirthID,
		ReleaseAction:        string(descriptor.Action.Kind),
		ReleaseUseRole:       string(use.Role),
		ReleaseGuardIDs:      append([]string(nil), use.GuardIDs...),
		EarlyReleaseSafe:     descriptor.EarlyReleaseSafe,
		Claim:                ClaimReleaseUse,
		Reason:               "operation uses an exact PLIR v2 release binding",
	}
}
