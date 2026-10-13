package allocplan

import (
	"fmt"
	"slices"
	"sort"
	"strconv"
	"strings"

	"tetra_language/compiler/internal/memoryfacts"
	"tetra_language/compiler/internal/plir"
	"tetra_language/compiler/internal/releasecontract"
)

func initializeReleaseContractPlan(prog *plir.Program) (*Plan, error) {
	plan := &Plan{}
	if !plir.ProgramHasReleaseMetadata(prog) {
		return plan, nil
	}
	if prog.ReleaseABI != releasecontract.ReleaseABIV1 {
		return nil, fmt.Errorf(
			"allocplan: release ABI %q, want %q",
			prog.ReleaseABI,
			releasecontract.ReleaseABIV1,
		)
	}
	pool := releasecontract.CanonicalReleaseDescriptorPoolV1(
		prog.ReleaseDescriptorPool,
	)
	if err := releasecontract.ValidateReleaseDescriptorPoolV1(pool); err != nil {
		return nil, fmt.Errorf("allocplan: invalid release descriptor pool: %w", err)
	}
	plan.ReleaseABI = prog.ReleaseABI
	plan.ReleaseDescriptorPool = pool
	return plan, nil
}

func functionHasReleaseContract(fn plir.Function) bool {
	if fn.ReleaseUnsupported != nil || len(fn.ReleaseBindings) != 0 {
		return true
	}
	for _, op := range fn.Ops {
		if len(op.ReleaseUses) != 0 {
			return true
		}
	}
	for _, action := range fn.CleanupPlan {
		if action.ReleaseBindingID != "" || action.ReleaseDescriptorID != "" ||
			len(action.GuardIDs) != 0 {
			return true
		}
	}
	return false
}

func populateReleaseContractPlans(
	plan *Plan,
	functions []plir.Function,
	snapshot memoryfacts.Snapshot,
) error {
	if plan == nil || plan.ReleaseABI == "" {
		return nil
	}
	facts := snapshot.Facts()
	if err := validateReleaseDescriptorEvidence(
		plan.ReleaseABI,
		plan.ReleaseDescriptorPool,
		facts,
	); err != nil {
		return err
	}
	unsupportedEvidence := make(map[string][]memoryfacts.Fact)
	for _, fact := range facts {
		if fact.Claim == memoryfacts.ClaimReleaseLifecycleUnsupported {
			unsupportedEvidence[fact.FunctionID] = append(
				unsupportedEvidence[fact.FunctionID],
				fact,
			)
		}
	}
	byFunction := make(map[string]plir.Function, len(functions))
	for _, fn := range functions {
		byFunction[fn.Name] = fn
	}
	for index := range plan.Functions {
		row := &plan.Functions[index]
		fn, exists := byFunction[row.Name]
		if !exists {
			return fmt.Errorf("allocplan: missing PLIR function %q", row.Name)
		}
		unsupported, err := releaseUnsupportedFromEvidence(
			fn,
			unsupportedEvidence[fn.Name],
		)
		if err != nil {
			return err
		}
		row.ReleaseUnsupported = unsupported
		bindings, evidence, err := releaseBindingsFromEvidence(
			fn,
			plan.ReleaseDescriptorPool,
			snapshot,
		)
		if err != nil {
			return err
		}
		row.ReleaseBindings = bindings
		releases, err := releaseActionsFromEvidence(
			fn,
			row.Allocations,
			plan.ReleaseDescriptorPool,
			bindings,
			evidence,
			snapshot,
		)
		if err != nil {
			return err
		}
		row.Releases = releases
	}
	return nil
}

func releaseUnsupportedFromEvidence(
	fn plir.Function,
	facts []memoryfacts.Fact,
) (*releaseBlock, error) {
	if fn.ReleaseUnsupported == nil {
		if len(facts) != 0 {
			return nil, fmt.Errorf(
				"allocplan: %s has unsupported release evidence without PLIR marker",
				fn.Name,
			)
		}
		return nil, nil
	}
	if err := plir.ValidateReleaseLifecycleUnsupportedV1(
		fn.ReleaseUnsupported,
	); err != nil {
		return nil, fmt.Errorf(
			"allocplan: %s invalid PLIR release lifecycle marker: %w",
			fn.Name,
			err,
		)
	}
	if len(facts) != 1 {
		return nil, fmt.Errorf(
			"allocplan: %s release lifecycle marker evidence count %d, want 1",
			fn.Name,
			len(facts),
		)
	}
	fact := facts[0]
	if fact.ContractSchema != fn.ReleaseUnsupported.Schema ||
		fact.ContractDigest != fn.ReleaseUnsupported.Digest ||
		fact.Reason != fn.ReleaseUnsupported.Reason ||
		fact.ValidationState != memoryfacts.ValidationPass {
		return nil, fmt.Errorf(
			"allocplan: %s release lifecycle marker evidence mismatch",
			fn.Name,
		)
	}
	out := *fn.ReleaseUnsupported
	return &out, nil
}

func validateReleaseDescriptorEvidence(
	releaseABI string,
	pool releasecontract.ReleaseDescriptorPoolV1,
	facts []memoryfacts.Fact,
) error {
	descriptors := releaseDescriptorIndex(pool)
	evidence := make(map[string]memoryfacts.Fact, len(descriptors))
	for _, fact := range facts {
		if fact.Claim != memoryfacts.ClaimReleaseDescriptor {
			continue
		}
		if _, known := descriptors[fact.ReleaseDescriptorID]; !known {
			return fmt.Errorf(
				"allocplan: release descriptor evidence names unknown descriptor %q",
				fact.ReleaseDescriptorID,
			)
		}
		if prior, duplicate := evidence[fact.ReleaseDescriptorID]; duplicate {
			return fmt.Errorf(
				"allocplan: duplicate release descriptor evidence %q and %q",
				prior.ID,
				fact.ID,
			)
		}
		evidence[fact.ReleaseDescriptorID] = fact
	}
	for _, descriptor := range pool.Descriptors {
		fact, exists := evidence[descriptor.ID]
		if !exists {
			return fmt.Errorf(
				"allocplan: missing release descriptor evidence for %q",
				descriptor.ID,
			)
		}
		if fact.ContractSchema != releaseABI ||
			fact.ContractDigest != pool.Digest ||
			fact.TypeName != string(descriptor.Layout.Kind) ||
			fact.ReleaseAction != string(descriptor.Action.Kind) ||
			fact.EarlyReleaseSafe != descriptor.EarlyReleaseSafe ||
			fact.ValidationState != memoryfacts.ValidationPass ||
			strings.TrimSpace(fact.ValidatorName) == "" ||
			!sameCanonicalStrings(
				fact.ReleaseGuardIDs,
				releaseDescriptorDirectGuardIDs(descriptor),
			) {
			return fmt.Errorf(
				"allocplan: release descriptor evidence %q mismatches descriptor %q",
				fact.ID,
				descriptor.ID,
			)
		}
	}
	return nil
}

func releaseDescriptorDirectGuardIDs(
	descriptor releasecontract.ReleaseDescriptorV1,
) []string {
	var out []string
	for _, guard := range descriptor.Guards {
		out = append(out, guard.ID)
	}
	for _, child := range descriptor.Children {
		for _, guard := range child.Guards {
			out = append(out, guard.ID)
		}
	}
	// The payloads of one enum case share that case's tag guard.
	return slices.Compact(canonicalStrings(out))
}

func releaseBindingsFromEvidence(
	fn plir.Function,
	pool releasecontract.ReleaseDescriptorPoolV1,
	snapshot memoryfacts.Snapshot,
) ([]releasecontract.ReleaseBindingV1, map[string]memoryfacts.ReleaseEvidence, error) {
	declared := append(
		[]releasecontract.ReleaseBindingV1(nil),
		fn.ReleaseBindings...,
	)
	sort.Slice(declared, func(i, j int) bool {
		return declared[i].ID < declared[j].ID
	})
	out := make([]releasecontract.ReleaseBindingV1, 0, len(declared))
	evidenceByID := make(map[string]memoryfacts.ReleaseEvidence, len(declared))
	descriptors := releaseDescriptorIndex(pool)
	seen := map[string]struct{}{}
	for _, binding := range declared {
		binding = releasecontract.CanonicalReleaseBindingV1(binding)
		if _, duplicate := seen[binding.ID]; duplicate {
			return nil, nil, fmt.Errorf(
				"allocplan: %s duplicate release binding %q",
				fn.Name,
				binding.ID,
			)
		}
		seen[binding.ID] = struct{}{}
		if binding.FunctionID != fn.Name {
			return nil, nil, fmt.Errorf(
				"allocplan: %s release binding %q names function %q",
				fn.Name,
				binding.ID,
				binding.FunctionID,
			)
		}
		if err := releasecontract.ValidateReleaseBindingV1(binding, pool); err != nil {
			return nil, nil, fmt.Errorf(
				"allocplan: %s invalid release binding %q: %w",
				fn.Name,
				binding.ID,
				err,
			)
		}
		evidence, err := snapshot.ResolveRelease(memoryfacts.ReleaseBindingKey{
			FunctionID: fn.Name,
			BindingID:  binding.ID,
		})
		if err != nil {
			return nil, nil, fmt.Errorf(
				"allocplan: release evidence for %s/%s: %w",
				fn.Name,
				binding.ID,
				err,
			)
		}
		descriptor := descriptors[binding.DescriptorID]
		if err := validateReleaseBindingEvidence(
			fn.Name,
			binding.ID,
			evidence,
			descriptor,
			descriptors,
		); err != nil {
			return nil, nil, err
		}
		projected := releaseBindingFromEvidence(evidence)
		if err := releasecontract.ValidateReleaseBindingV1(projected, pool); err != nil {
			return nil, nil, fmt.Errorf(
				"allocplan: invalid release evidence for %s/%s: %w",
				fn.Name,
				binding.ID,
				err,
			)
		}
		if projected.Digest != binding.Digest {
			return nil, nil, fmt.Errorf(
				"allocplan: release evidence mismatch for %s/%s: digest %q != %q",
				fn.Name,
				binding.ID,
				projected.Digest,
				binding.Digest,
			)
		}
		out = append(out, projected)
		evidenceByID[binding.ID] = evidence
	}
	return out, evidenceByID, nil
}

func validateReleaseBindingEvidence(
	functionID string,
	bindingID string,
	evidence memoryfacts.ReleaseEvidence,
	descriptor releasecontract.ReleaseDescriptorV1,
	descriptors map[string]releasecontract.ReleaseDescriptorV1,
) error {
	if evidence.Action != string(descriptor.Action.Kind) ||
		evidence.EarlyReleaseSafe != descriptor.EarlyReleaseSafe {
		return fmt.Errorf(
			"allocplan: release evidence for %s/%s mismatches descriptor action",
			functionID,
			bindingID,
		)
	}
	expectedGuards := scopedReleaseDescriptorGuardIDs(
		descriptor.ID,
		descriptors,
	)
	if !sameCanonicalStrings(evidence.GuardIDs, expectedGuards) {
		return fmt.Errorf(
			"allocplan: release evidence for %s/%s mismatches descriptor guards",
			functionID,
			bindingID,
		)
	}
	for _, flag := range evidence.DropFlags {
		mode := releasecontract.ReleaseDropFlagMode(flag.Mode)
		if mode == releasecontract.ReleaseDropFlagBitset && !flag.HasBitState {
			return fmt.Errorf(
				"allocplan: release evidence for %s/%s lacks bitset state for %q",
				functionID,
				bindingID,
				flag.FlagID,
			)
		}
		if mode != releasecontract.ReleaseDropFlagBitset && flag.HasBitState {
			return fmt.Errorf(
				"allocplan: release evidence for %s/%s fabricates bitset state for %q",
				functionID,
				bindingID,
				flag.FlagID,
			)
		}
	}
	if len(evidence.SourceFactIDs) == 0 {
		return fmt.Errorf(
			"allocplan: release evidence for %s/%s has no source facts",
			functionID,
			bindingID,
		)
	}
	return nil
}

func releaseBindingFromEvidence(
	evidence memoryfacts.ReleaseEvidence,
) releasecontract.ReleaseBindingV1 {
	binding := releasecontract.ReleaseBindingV1{
		Schema:       releasecontract.ReleaseBindingSchemaV1,
		ID:           evidence.BindingID,
		Digest:       evidence.BindingDigest,
		FunctionID:   evidence.FunctionID,
		ValueID:      evidence.ValueID,
		BirthID:      evidence.BirthID,
		TypeName:     evidence.TypeName,
		DescriptorID: evidence.DescriptorID,
		Tokens: make(
			[]releasecontract.ReleaseTokenBindingV1,
			0,
			len(evidence.Tokens),
		),
		DropFlags: make(
			[]releasecontract.ReleaseDropFlagBindingV1,
			0,
			len(evidence.DropFlags),
		),
	}
	for _, token := range evidence.Tokens {
		binding.Tokens = append(binding.Tokens, releasecontract.ReleaseTokenBindingV1{
			LeafPath:     token.LeafPath,
			TokenOrdinal: token.Ordinal,
			TokenValueID: token.TokenValueID,
			Allocation: releasecontract.ReleaseAllocationRefV1{
				Kind: releasecontract.ReleaseAllocationRefKind(
					token.AllocationKind,
				),
				AllocationValueID: token.AllocationValueID,
			},
		})
	}
	for _, flag := range evidence.DropFlags {
		binding.DropFlags = append(
			binding.DropFlags,
			releasecontract.ReleaseDropFlagBindingV1{
				ValuePath: flag.ValuePath,
				FlagID:    flag.FlagID,
				Mode: releasecontract.ReleaseDropFlagMode(
					flag.Mode,
				),
				StateValueID: flag.StateValueID,
				WordIndex:    flag.WordIndex,
				BitIndex:     flag.BitIndex,
			},
		)
	}
	return releasecontract.CanonicalReleaseBindingV1(binding)
}

type releaseActionSpec struct {
	id       string
	source   string
	useIndex int
	factID   memoryfacts.FactID
	use      plir.ReleaseUseV1
}

func releaseActionsFromEvidence(
	fn plir.Function,
	allocations []Allocation,
	pool releasecontract.ReleaseDescriptorPoolV1,
	bindings []releasecontract.ReleaseBindingV1,
	evidenceByID map[string]memoryfacts.ReleaseEvidence,
	snapshot memoryfacts.Snapshot,
) ([]ReleasePlanV1, error) {
	descriptors := releaseDescriptorIndex(pool)
	bindingByID := make(map[string]releasecontract.ReleaseBindingV1, len(bindings))
	for _, binding := range bindings {
		bindingByID[binding.ID] = binding
	}
	allocationByValue := make(map[string]Allocation, len(allocations))
	for _, allocation := range allocations {
		allocationByValue[allocation.ValueID] = allocation
	}
	specs := releaseActionSpecs(fn)
	sort.Slice(specs, func(i, j int) bool {
		if specs[i].id != specs[j].id {
			return specs[i].id < specs[j].id
		}
		return specs[i].useIndex < specs[j].useIndex
	})
	out := make([]ReleasePlanV1, 0, len(specs))
	for _, spec := range specs {
		binding, exists := bindingByID[spec.use.BindingID]
		if !exists {
			return nil, fmt.Errorf(
				"allocplan: %s release action %s references unknown binding %q",
				fn.Name,
				spec.id,
				spec.use.BindingID,
			)
		}
		if spec.use.DescriptorID != binding.DescriptorID {
			return nil, fmt.Errorf(
				"allocplan: %s release action %s descriptor %q mismatches binding %q",
				fn.Name,
				spec.id,
				spec.use.DescriptorID,
				binding.DescriptorID,
			)
		}
		descriptor, exists := descriptors[spec.use.DescriptorID]
		if !exists {
			return nil, fmt.Errorf(
				"allocplan: %s release action %s references unknown descriptor %q",
				fn.Name,
				spec.id,
				spec.use.DescriptorID,
			)
		}
		evidence := evidenceByID[binding.ID]
		actionFact, ok := snapshot.Fact(spec.factID)
		if !ok {
			return nil, fmt.Errorf(
				"allocplan: %s release action %s lacks exact evidence fact %q",
				fn.Name,
				spec.id,
				spec.factID,
			)
		}
		if err := validateReleaseActionFact(
			fn.Name,
			spec,
			actionFact,
			binding,
			descriptor,
		); err != nil {
			return nil, err
		}
		tokens, err := releaseTokenPlans(evidence, allocationByValue)
		if err != nil {
			return nil, fmt.Errorf(
				"allocplan: release tokens for %s/%s: %w",
				fn.Name,
				binding.ID,
				err,
			)
		}
		release, err := FinalizeReleasePlanV1(ReleasePlanV1{
			Schema:           ReleasePlanSchemaV1,
			ID:               releasePlanID(fn.Name, spec),
			FunctionID:       fn.Name,
			ActionID:         spec.id,
			ActionSource:     spec.source,
			Role:             spec.use.Role,
			BindingID:        binding.ID,
			BindingDigest:    binding.Digest,
			DescriptorID:     descriptor.ID,
			DescriptorAction: descriptor.Action,
			EarlyReleaseSafe: evidence.EarlyReleaseSafe,
			GuardIDs:         spec.use.GuardIDs,
			Tokens:           tokens,
			DropFlags:        binding.DropFlags,
			ActionFactIDs:    []string{string(actionFact.ID)},
			SourceReleaseFacts: factIDsToStrings(
				evidence.SourceFactIDs,
			),
		})
		if err != nil {
			return nil, fmt.Errorf(
				"allocplan: finalize release action %s/%s: %w",
				fn.Name,
				spec.id,
				err,
			)
		}
		out = append(out, release)
	}
	return out, nil
}

func releaseActionSpecs(fn plir.Function) []releaseActionSpec {
	var out []releaseActionSpec
	for _, op := range fn.Ops {
		for index, use := range op.ReleaseUses {
			out = append(out, releaseActionSpec{
				id:       op.ID,
				source:   op.Source,
				useIndex: index,
				factID: memoryfacts.FactID(fmt.Sprintf(
					"plir:%s:release-use:%s:%d",
					fn.Name,
					op.ID,
					index,
				)),
				use: use,
			})
		}
	}
	for index, action := range fn.CleanupPlan {
		if action.ReleaseBindingID == "" && action.ReleaseDescriptorID == "" &&
			len(action.GuardIDs) == 0 {
			continue
		}
		actionID := "cleanup:" + strconv.Itoa(action.Order)
		out = append(out, releaseActionSpec{
			id:       actionID,
			source:   action.Source,
			useIndex: index,
			factID: memoryfacts.FactID(fmt.Sprintf(
				"plir:%s:release-use:%s:%d",
				fn.Name,
				actionID,
				index,
			)),
			use: plir.ReleaseUseV1{
				Role:         plir.ReleaseUseDrop,
				BindingID:    action.ReleaseBindingID,
				DescriptorID: action.ReleaseDescriptorID,
				GuardIDs:     action.GuardIDs,
			},
		})
	}
	return out
}

func validateReleaseActionFact(
	functionID string,
	spec releaseActionSpec,
	fact memoryfacts.Fact,
	binding releasecontract.ReleaseBindingV1,
	descriptor releasecontract.ReleaseDescriptorV1,
) error {
	if fact.Claim != memoryfacts.ClaimReleaseUse || fact.FunctionID != functionID ||
		fact.SiteID != spec.id || fact.SourceSpan != spec.source ||
		fact.ReleaseBindingID != binding.ID ||
		fact.ReleaseBindingDigest != binding.Digest ||
		fact.ReleaseDescriptorID != descriptor.ID ||
		fact.ReleaseUseRole != string(spec.use.Role) ||
		fact.ReleaseAction != string(descriptor.Action.Kind) ||
		fact.EarlyReleaseSafe != descriptor.EarlyReleaseSafe ||
		!sameCanonicalStrings(fact.ReleaseGuardIDs, spec.use.GuardIDs) {
		return fmt.Errorf(
			"allocplan: %s release action %s has mismatched evidence fact %q",
			functionID,
			spec.id,
			fact.ID,
		)
	}
	return nil
}

func releaseTokenPlans(
	evidence memoryfacts.ReleaseEvidence,
	allocationByValue map[string]Allocation,
) ([]ReleaseTokenPlanV1, error) {
	out := make([]ReleaseTokenPlanV1, 0, len(evidence.Tokens))
	for _, token := range evidence.Tokens {
		kind := releasecontract.ReleaseAllocationRefKind(token.AllocationKind)
		planned := ReleaseTokenPlanV1{
			LeafPath:       token.LeafPath,
			TokenOrdinal:   token.Ordinal,
			TokenValueID:   token.TokenValueID,
			AllocationKind: kind,
		}
		switch kind {
		case releasecontract.ReleaseAllocationIntent:
			allocation, exists := allocationByValue[token.AllocationValueID]
			if !exists {
				return nil, fmt.Errorf(
					"token %d references unplanned allocation %q",
					token.Ordinal,
					token.AllocationValueID,
				)
			}
			planned.Allocation = &ReleaseAllocationLinkV1{
				ValueID:    allocation.ValueID,
				PlanID:     allocation.ID,
				SiteID:     allocation.SiteID,
				PlanDigest: allocation.PlanDigest,
			}
		case releasecontract.ReleaseAllocationInherited:
			if token.AllocationValueID != "" {
				return nil, fmt.Errorf(
					"inherited token %d names allocation %q",
					token.Ordinal,
					token.AllocationValueID,
				)
			}
		default:
			return nil, fmt.Errorf(
				"token %d has unknown allocation kind %q",
				token.Ordinal,
				token.AllocationKind,
			)
		}
		out = append(out, planned)
	}
	return out, nil
}

func releaseDescriptorIndex(
	pool releasecontract.ReleaseDescriptorPoolV1,
) map[string]releasecontract.ReleaseDescriptorV1 {
	out := make(
		map[string]releasecontract.ReleaseDescriptorV1,
		len(pool.Descriptors),
	)
	for _, descriptor := range pool.Descriptors {
		out[descriptor.ID] = descriptor
	}
	return out
}

func releasePlanID(functionID string, spec releaseActionSpec) string {
	return fmt.Sprintf(
		"release:%s:%s:%d:%s",
		functionID,
		spec.id,
		spec.useIndex,
		spec.use.BindingID,
	)
}

func sameCanonicalStrings(left, right []string) bool {
	left = canonicalStrings(left)
	right = canonicalStrings(right)
	if len(left) != len(right) {
		return false
	}
	for index := range left {
		if left[index] != right[index] {
			return false
		}
	}
	return true
}
