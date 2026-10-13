package memorypipeline

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"sort"
	"strings"

	"tetra_language/compiler/internal/allocplan"
	"tetra_language/compiler/internal/memoryfacts"
	"tetra_language/compiler/internal/plir"
	"tetra_language/compiler/internal/releasecontract"
)

const memoryPipelineSchemaVersion = "tetra.memory-core-v2.state.v1"

func programIDForPLIR(
	target string,
	opt allocplan.Options,
	prog *plir.Program,
) (string, error) {
	if prog == nil {
		return "", fmt.Errorf("memorypipeline: missing PLIR program")
	}
	digests, err := incrementalPLIRFunctionDigests(prog, nil, nil)
	if err != nil {
		return "", err
	}
	return programIDForFunctionDigests(target, opt, digests)
}

type canonicalFunctionDigest struct {
	Name   string `json:"name"`
	Digest string `json:"digest"`
}

func programIDForFunctionDigests(target string, opt allocplan.Options, digests map[string]string) (string, error) {
	functions := make([]canonicalFunctionDigest, 0, len(digests))
	for name, digest := range digests {
		functions = append(functions, canonicalFunctionDigest{Name: name, Digest: digest})
	}
	sort.Slice(functions, func(i, j int) bool { return functions[i].Name < functions[j].Name })
	payload := struct {
		Schema    string                    `json:"schema"`
		Target    string                    `json:"target"`
		AllocPlan allocplan.Options         `json:"alloc_plan"`
		Functions []canonicalFunctionDigest `json:"functions"`
	}{memoryPipelineSchemaVersion, target, opt, functions}
	sum, err := digestPayload(payload)
	if err != nil {
		return "", err
	}
	return "program:sha256:" + sum, nil
}

func incrementalPLIRFunctionDigests(prog *plir.Program, previous *State, changedModules map[string]bool) (map[string]string, error) {
	if prog == nil {
		return nil, fmt.Errorf("memorypipeline: missing PLIR program")
	}
	previousLoopFunctions := make(map[string]bool)
	if previous != nil && previous.PLIR != nil {
		for _, fn := range previous.PLIR.Funcs {
			if len(fn.LoopCurrentOwnerPhisV1) != 0 {
				previousLoopFunctions[functionKey(fn)] = true
			}
		}
	}
	out := make(map[string]string, len(prog.Funcs))
	for _, fn := range prog.Funcs {
		name := functionKey(fn)
		// A row-bearing function must be re-minted from the current PLIR even
		// when an incremental caller marks its module unchanged.
		if previous != nil && !previous.loopCurrentOwnerPhiV1 && !changedModules[fn.Module] &&
			len(fn.LoopCurrentOwnerPhisV1) == 0 && !previousLoopFunctions[name] {
			if digest, ok := previous.functionDigests[name]; ok {
				out[name] = digest
				continue
			}
		}
		normalized := cloneFunction(fn)
		normalizeFunction(&normalized)
		digest, err := digestPayload(normalized)
		if err != nil {
			return nil, err
		}
		out[name] = digest
	}
	return out, nil
}

func (s *State) ModulePlanDigest(module string) (string, error) {
	digests, err := s.ModulePlanDigests([]string{module})
	if err != nil {
		return "", err
	}
	return digests[module], nil
}

// ModulePlanDigests computes content identities for a closed module set while
// taking one canonical snapshot of the program, plan, and fact graph.
func (s *State) ModulePlanDigests(modules []string) (map[string]string, error) {
	if s == nil {
		return nil, fmt.Errorf("memorypipeline: nil state")
	}
	if err := s.requirePhaseAtLeast(PhasePlanned); err != nil {
		return nil, err
	}
	if s.PLIR == nil {
		return nil, fmt.Errorf("memorypipeline: missing PLIR")
	}
	if s.Plan == nil {
		return nil, fmt.Errorf("memorypipeline: missing allocation plan")
	}
	if s.loopCurrentOwnerPhiV1 {
		switch s.Phase {
		case PhasePlanned:
			if err := s.loopCurrentOwnerBuildSealV1.verify(s); err != nil {
				return nil, err
			}
		case PhaseLowered, PhaseOptimized:
			if err := s.loopCurrentOwnerSealV1.verifyState(s, s.Phase); err != nil {
				return nil, err
			}
		default:
			return nil, fmt.Errorf("memorypipeline: loop current owner cache phase %q is unproved", s.Phase)
		}
	}
	if err := verifyPlanForDigest(s.Phase, s.Plan); err != nil {
		return nil, fmt.Errorf("memorypipeline: invalid allocation plan: %w", err)
	}
	if s.loopCurrentOwnerPhiV1 &&
		(len(s.Plan.LoopCurrentOwnerPhisV1) == 0 || !programHasLoopCurrentOwnerPhiV1(s.PLIR)) {
		return nil, fmt.Errorf("memorypipeline: checked loop current owner row was removed")
	}
	if len(s.Plan.LoopCurrentOwnerPhisV1) != 0 || programHasLoopCurrentOwnerPhiV1(s.PLIR) {
		if err := allocplan.VerifyLoopCurrentOwnerPhiForPLIRV1(s.Plan, s.PLIR); err != nil {
			return nil, err
		}
	}
	normalized := normalizePLIR(s.PLIR)
	functionsByModule, namesByModule := indexModuleFunctions(normalized)
	functionPlansByName, err := canonicalFunctionPlansByName(s.Plan)
	if err != nil {
		return nil, err
	}
	snapshot, err := s.Snapshot()
	if err != nil {
		return nil, err
	}
	factIDsByFunction := sourceFactIDsByFunction(snapshot.Facts())
	out := make(map[string]string, len(modules))
	for _, module := range modules {
		names := namesByModule[module]
		payload := modulePlanDigestPayload{
			Schema:                memoryPipelineSchemaVersion,
			Target:                s.Target,
			AllocPlan:             s.allocOptions,
			Module:                module,
			PLIRReleaseABI:        normalized.ReleaseABI,
			PLIRReleasePoolDigest: normalized.ReleaseDescriptorPool.Digest,
			PlanReleaseABI:        s.Plan.ReleaseABI,
			PlanReleasePoolDigest: s.Plan.ReleaseDescriptorPool.Digest,
			Functions:             functionsByModule[module],
			FunctionPlans: moduleFunctionPlansFromIndex(
				functionPlansByName,
				names,
			),
			GuardedConsumeSourcesV2: moduleGuardedConsumeSourcesV2(
				s.Plan.GuardedConsumeSourcesV2, names,
			),
			GuardedConsumePhysicalV2: moduleGuardedConsumePhysicalV2(
				s.Plan.GuardedConsumePhysicalV2, names,
			),
			GuardedConsumeViewCFGV3: moduleGuardedConsumeViewCFGV3(
				s.Plan.GuardedConsumeViewCFGV3, names,
			),
			GuardedConsumeViewPhysicalV3: moduleGuardedConsumeViewPhysicalV3(
				s.Plan.GuardedConsumeViewPhysicalV3, names,
			),
			LoopCurrentOwnerPhisV1: moduleLoopCurrentOwnerPhisV1(
				s.Plan.LoopCurrentOwnerPhisV1, module, names,
			),
			LoopCurrentOwnerPhysicalV1: moduleLoopCurrentOwnerPhysicalV1(
				s.Plan.LoopCurrentOwnerPhysicalV1, module, names,
			),
			SourceFactIDs: moduleSourceFactIDsFromIndex(
				factIDsByFunction,
				names,
			),
		}
		sum, err := digestPayload(payload)
		if err != nil {
			return nil, err
		}
		out[module] = "memory-plan:sha256:" + sum
	}
	return out, nil
}

type modulePlanDigestPayload struct {
	Schema                string                   `json:"schema"`
	Target                string                   `json:"target"`
	AllocPlan             allocplan.Options        `json:"alloc_plan"`
	Module                string                   `json:"module"`
	PLIRReleaseABI        string                   `json:"plir_release_abi"`
	PLIRReleasePoolDigest string                   `json:"plir_release_pool_digest"`
	PlanReleaseABI        string                   `json:"plan_release_abi"`
	PlanReleasePoolDigest string                   `json:"plan_release_pool_digest"`
	Functions             []plir.Function          `json:"functions"`
	FunctionPlans         []allocplan.FunctionPlan `json:"function_plans"`
	// line-length: ignore-next-line
	GuardedConsumeSourcesV2 []allocplan.GuardedConsumeSourceV2 `json:"guarded_consume_sources_v2,omitempty"`
	// line-length: ignore-next-line
	GuardedConsumePhysicalV2 []allocplan.GuardedConsumePhysicalV2 `json:"guarded_consume_physical_v2,omitempty"`
	// line-length: ignore-next-line
	GuardedConsumeViewCFGV3 []allocplan.GuardedConsumeViewCFGV3 `json:"guarded_consume_view_cfg_v3,omitempty"`
	// line-length: ignore-next-line
	GuardedConsumeViewPhysicalV3 []allocplan.GuardedConsumeViewPhysicalV3 `json:"guarded_consume_view_physical_v3,omitempty"`
	// line-length: ignore-next-line
	LoopCurrentOwnerPhisV1 []allocplan.LoopCurrentOwnerPhiPlanV1 `json:"loop_current_owner_phis_v1,omitempty"`
	// line-length: ignore-next-line
	LoopCurrentOwnerPhysicalV1 []allocplan.LoopCurrentOwnerPhysicalV1 `json:"loop_current_owner_physical_v1,omitempty"`
	SourceFactIDs              []string                               `json:"source_fact_ids"`
}

func verifyPlanForDigest(phase Phase, plan *allocplan.Plan) error {
	if phase == PhasePlanned {
		return allocplan.VerifyPlanned(plan)
	}
	return allocplan.VerifyLowered(plan)
}

func digestPayload(value any) (string, error) {
	raw, err := json.Marshal(value)
	if err != nil {
		return "", err
	}
	sum := sha256.Sum256(raw)
	return hex.EncodeToString(sum[:]), nil
}

func normalizePLIR(prog *plir.Program) plir.Program {
	if prog == nil {
		return plir.Program{}
	}
	out := plir.Program{
		Schema:     prog.Schema,
		ReleaseABI: prog.ReleaseABI,
		ReleaseDescriptorPool: releasecontract.CanonicalReleaseDescriptorPoolV1(
			prog.ReleaseDescriptorPool,
		),
		Funcs: make([]plir.Function, len(prog.Funcs)),
	}
	for i, fn := range prog.Funcs {
		out.Funcs[i] = cloneFunction(fn)
	}
	sort.Slice(out.Funcs, func(i, j int) bool {
		return functionKey(out.Funcs[i]) < functionKey(out.Funcs[j])
	})
	for i := range out.Funcs {
		normalizeFunction(&out.Funcs[i])
	}
	return out
}

func cloneFunction(fn plir.Function) plir.Function {
	out := fn
	out.Summary = cloneSummary(fn.Summary)
	if fn.LoopCurrentOwnerPhisV1 != nil {
		out.LoopCurrentOwnerPhisV1 = make([]plir.LoopCurrentOwnerPhiV1, len(fn.LoopCurrentOwnerPhisV1))
		for index, row := range fn.LoopCurrentOwnerPhisV1 {
			out.LoopCurrentOwnerPhisV1[index] = plir.CloneLoopCurrentOwnerPhiV1(row)
		}
	}
	out.ReleaseBindings = make([]releasecontract.ReleaseBindingV1, len(fn.ReleaseBindings))
	out.GuardedViewPatternAliasesV3 = append(
		[]plir.GuardedViewPatternAliasV3(nil), fn.GuardedViewPatternAliasesV3...,
	)
	for i := range fn.ReleaseBindings {
		out.ReleaseBindings[i] = releasecontract.CanonicalReleaseBindingV1(
			fn.ReleaseBindings[i],
		)
	}
	out.CleanupPlan = make([]plir.CleanupAction, len(fn.CleanupPlan))
	for i, action := range fn.CleanupPlan {
		out.CleanupPlan[i] = action
		out.CleanupPlan[i].GuardIDs = append([]string(nil), action.GuardIDs...)
	}
	out.Values = append([]plir.Value(nil), fn.Values...)
	out.Ops = make([]plir.Operation, len(fn.Ops))
	for i, op := range fn.Ops {
		out.Ops[i] = op
		if op.GuardedThrowCaseV3 != nil {
			caseCopy := *op.GuardedThrowCaseV3
			out.Ops[i].GuardedThrowCaseV3 = &caseCopy
		}
		out.Ops[i].Inputs = append([]string(nil), op.Inputs...)
		out.Ops[i].CallArgDirectLocalsV2 = append(
			[]string(nil), op.CallArgDirectLocalsV2...,
		)
		out.Ops[i].Outputs = append([]string(nil), op.Outputs...)
		out.Ops[i].ReleaseUses = make([]plir.ReleaseUseV1, len(op.ReleaseUses))
		for j, use := range op.ReleaseUses {
			out.Ops[i].ReleaseUses[j] = use
			out.Ops[i].ReleaseUses[j].GuardIDs = append([]string(nil), use.GuardIDs...)
		}
	}
	out.Facts = make([]plir.Fact, len(fn.Facts))
	for i, fact := range fn.Facts {
		out.Facts[i] = fact
		out.Facts[i].Uses = append([]string(nil), fact.Uses...)
	}
	out.Blocks = make([]plir.BasicBlock, len(fn.Blocks))
	for i, block := range fn.Blocks {
		out.Blocks[i] = block
		out.Blocks[i].Preds = append([]string(nil), block.Preds...)
		out.Blocks[i].Succs = append([]string(nil), block.Succs...)
		out.Blocks[i].Ops = append([]string(nil), block.Ops...)
	}
	out.Dominators = make([]plir.DominatorRow, len(fn.Dominators))
	for i, row := range fn.Dominators {
		out.Dominators[i] = row
		out.Dominators[i].Dominators = append([]string(nil), row.Dominators...)
	}
	out.ProofGuards = make([]plir.ProofGuard, len(fn.ProofGuards))
	for i, guard := range fn.ProofGuards {
		out.ProofGuards[i] = guard
		out.ProofGuards[i].Dominates = append([]plir.ProofUse(nil), guard.Dominates...)
	}
	out.ProofUses = append([]plir.ProofUse(nil), fn.ProofUses...)
	out.ProofTerms = make([]plir.ProofTerm, len(fn.ProofTerms))
	for i, term := range fn.ProofTerms {
		out.ProofTerms[i] = term
		out.ProofTerms[i].FactsUsed = append([]string(nil), term.FactsUsed...)
	}
	out.RangeFacts = make([]plir.RangeFact, len(fn.RangeFacts))
	for i, fact := range fn.RangeFacts {
		out.RangeFacts[i] = fact
		out.RangeFacts[i].Derivation = append([]string(nil), fact.Derivation...)
	}
	return out
}

func cloneSummary(summary *plir.FunctionSummary) *plir.FunctionSummary {
	if summary == nil {
		return nil
	}
	out := *summary
	out.ParamNames = append([]string(nil), summary.ParamNames...)
	out.ParamTypes = append([]string(nil), summary.ParamTypes...)
	out.ParamOwnership = append([]string(nil), summary.ParamOwnership...)
	out.Effects = append([]string(nil), summary.Effects...)
	out.ReturnRegionSummary = cloneStringIntMap(summary.ReturnRegionSummary)
	out.ReturnResourceSummary = cloneResourceSummary(summary.ReturnResourceSummary)
	out.ReturnOwnerSummary = cloneResourceSummary(summary.ReturnOwnerSummary)
	out.ThrowResourceSummary = cloneResourceSummary(summary.ThrowResourceSummary)
	out.InoutSliceOwnerSummary = cloneInoutSliceOwnerSummary(
		summary.InoutSliceOwnerSummary,
	)
	out.ParamReleaseDescriptors = cloneReleaseDescriptorRefs(
		summary.ParamReleaseDescriptors,
	)
	out.ReturnReleaseDescriptor = cloneReleaseDescriptorRef(
		summary.ReturnReleaseDescriptor,
	)
	out.ThrowReleaseDescriptor = cloneReleaseDescriptorRef(
		summary.ThrowReleaseDescriptor,
	)
	return &out
}

func cloneReleaseDescriptorRef(
	ref *releasecontract.ReleaseDescriptorRefV1,
) *releasecontract.ReleaseDescriptorRefV1 {
	if ref == nil {
		return nil
	}
	out := *ref
	if ref.TypeParamIndex != nil {
		index := *ref.TypeParamIndex
		out.TypeParamIndex = &index
	}
	return &out
}

func cloneReleaseDescriptorRefs(
	refs []*releasecontract.ReleaseDescriptorRefV1,
) []*releasecontract.ReleaseDescriptorRefV1 {
	if refs == nil {
		return nil
	}
	out := make([]*releasecontract.ReleaseDescriptorRefV1, len(refs))
	for i := range refs {
		out[i] = cloneReleaseDescriptorRef(refs[i])
	}
	return out
}

func cloneStringIntMap(values map[string]int) map[string]int {
	if values == nil {
		return nil
	}
	out := make(map[string]int, len(values))
	for key, value := range values {
		out[key] = value
	}
	return out
}

func cloneResourceSummary(
	values map[string][]plir.ResourceProvenance,
) map[string][]plir.ResourceProvenance {
	if values == nil {
		return nil
	}
	out := make(map[string][]plir.ResourceProvenance, len(values))
	for key, value := range values {
		out[key] = append([]plir.ResourceProvenance(nil), value...)
	}
	return out
}

func cloneInoutSliceOwnerSummary(
	values plir.InoutSliceOwnerSummary,
) plir.InoutSliceOwnerSummary {
	if values == nil {
		return nil
	}
	out := make(plir.InoutSliceOwnerSummary, len(values))
	for destination, summary := range values {
		out[destination] = cloneResourceSummary(summary)
	}
	return out
}

func normalizeFunction(fn *plir.Function) {
	if fn == nil {
		return
	}
	normalizeSummary(fn.Summary)
	for i := range fn.ReleaseBindings {
		fn.ReleaseBindings[i] = releasecontract.CanonicalReleaseBindingV1(
			fn.ReleaseBindings[i],
		)
	}
	sort.Slice(fn.ReleaseBindings, func(i, j int) bool {
		return fn.ReleaseBindings[i].ID < fn.ReleaseBindings[j].ID
	})
	for i := range fn.CleanupPlan {
		sort.Strings(fn.CleanupPlan[i].GuardIDs)
	}
	if digest, err := plir.CleanupPlanDigest(fn.CleanupPlan); err == nil {
		fn.CleanupDigest = digest
	}
	sort.Slice(fn.Values, func(i, j int) bool {
		return fn.Values[i].ID < fn.Values[j].ID
	})
	sort.Slice(fn.Ops, func(i, j int) bool {
		return operationLess(fn.Ops[i], fn.Ops[j])
	})
	for i := range fn.Ops {
		for j := range fn.Ops[i].ReleaseUses {
			sort.Strings(fn.Ops[i].ReleaseUses[j].GuardIDs)
		}
	}
	sort.Slice(fn.Facts, func(i, j int) bool {
		return factLess(fn.Facts[i], fn.Facts[j])
	})
	for i := range fn.Facts {
		sort.Strings(fn.Facts[i].Uses)
	}
	sort.Slice(fn.Blocks, func(i, j int) bool {
		return fn.Blocks[i].ID < fn.Blocks[j].ID
	})
	for i := range fn.Blocks {
		sort.Strings(fn.Blocks[i].Preds)
		sort.Strings(fn.Blocks[i].Succs)
		sort.Strings(fn.Blocks[i].Ops)
	}
	sort.Slice(fn.Dominators, func(i, j int) bool {
		return fn.Dominators[i].Block < fn.Dominators[j].Block
	})
	for i := range fn.Dominators {
		sort.Strings(fn.Dominators[i].Dominators)
	}
	sort.Slice(fn.ProofGuards, func(i, j int) bool {
		return proofGuardLess(fn.ProofGuards[i], fn.ProofGuards[j])
	})
	for i := range fn.ProofGuards {
		sort.Slice(fn.ProofGuards[i].Dominates, func(a, b int) bool {
			return proofUseLess(
				fn.ProofGuards[i].Dominates[a],
				fn.ProofGuards[i].Dominates[b],
			)
		})
	}
	sort.Slice(fn.ProofUses, func(i, j int) bool {
		return proofUseLess(fn.ProofUses[i], fn.ProofUses[j])
	})
	sort.Slice(fn.ProofTerms, func(i, j int) bool {
		return proofTermKey(fn.ProofTerms[i]) < proofTermKey(fn.ProofTerms[j])
	})
	for i := range fn.ProofTerms {
		sort.Strings(fn.ProofTerms[i].FactsUsed)
	}
	for i := range fn.RangeFacts {
		sort.Strings(fn.RangeFacts[i].Derivation)
	}
	sortRangeFacts(fn.RangeFacts)
}

func normalizeSummary(summary *plir.FunctionSummary) {
	if summary == nil {
		return
	}
	sort.Strings(summary.Effects)
	normalizeResourceSummary(summary.ReturnResourceSummary)
	normalizeResourceSummary(summary.ReturnOwnerSummary)
	normalizeResourceSummary(summary.ThrowResourceSummary)
	for _, resourceSummary := range summary.InoutSliceOwnerSummary {
		normalizeResourceSummary(resourceSummary)
	}
}

func normalizeResourceSummary(values map[string][]plir.ResourceProvenance) {
	for key := range values {
		sort.Slice(values[key], func(i, j int) bool {
			if values[key][i].ParamIndex != values[key][j].ParamIndex {
				return values[key][i].ParamIndex < values[key][j].ParamIndex
			}
			return values[key][i].ParamPath < values[key][j].ParamPath
		})
	}
}

func indexModuleFunctions(
	prog plir.Program,
) (map[string][]plir.Function, map[string]map[string]struct{}) {
	functionsByModule := map[string][]plir.Function{}
	namesByModule := map[string]map[string]struct{}{}
	for _, fn := range prog.Funcs {
		functionsByModule[fn.Module] = append(functionsByModule[fn.Module], fn)
		if namesByModule[fn.Module] == nil {
			namesByModule[fn.Module] = map[string]struct{}{}
		}
		namesByModule[fn.Module][fn.Name] = struct{}{}
	}
	return functionsByModule, namesByModule
}

func canonicalFunctionPlansByName(
	plan *allocplan.Plan,
) (map[string][]allocplan.FunctionPlan, error) {
	out := map[string][]allocplan.FunctionPlan{}
	if plan == nil {
		return out, nil
	}
	cloned := allocplan.ClonePlan(plan)
	for _, fn := range cloned.Functions {
		row := allocplan.FunctionPlan{
			Name:            fn.Name,
			Allocations:     append([]allocplan.Allocation(nil), fn.Allocations...),
			ReleaseBindings: make([]releasecontract.ReleaseBindingV1, len(fn.ReleaseBindings)),
			Releases:        make([]allocplan.ReleasePlanV1, len(fn.Releases)),
		}
		for index, binding := range fn.ReleaseBindings {
			row.ReleaseBindings[index] = releasecontract.CanonicalReleaseBindingV1(
				binding,
			)
		}
		for index, release := range fn.Releases {
			canonical, err := allocplan.FinalizeReleasePlanV1(release)
			if err != nil {
				return nil, fmt.Errorf(
					"memorypipeline: canonical release plan %q: %w",
					release.ID,
					err,
				)
			}
			row.Releases[index] = canonical
		}
		sort.Slice(row.Allocations, func(i, j int) bool {
			return allocationLess(row.Allocations[i], row.Allocations[j])
		})
		sort.Slice(row.ReleaseBindings, func(i, j int) bool {
			return row.ReleaseBindings[i].ID < row.ReleaseBindings[j].ID
		})
		sort.Slice(row.Releases, func(i, j int) bool {
			return row.Releases[i].ID < row.Releases[j].ID
		})
		out[fn.Name] = append(out[fn.Name], row)
	}
	return out, nil
}

func moduleFunctionPlansFromIndex(
	plansByName map[string][]allocplan.FunctionPlan,
	functions map[string]struct{},
) []allocplan.FunctionPlan {
	var out []allocplan.FunctionPlan
	for name := range functions {
		out = append(out, plansByName[name]...)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out
}

func moduleGuardedConsumeSourcesV2(
	rows []allocplan.GuardedConsumeSourceV2, names map[string]struct{},
) []allocplan.GuardedConsumeSourceV2 {
	var out []allocplan.GuardedConsumeSourceV2
	for _, row := range rows {
		if _, ok := names[row.Caller]; ok {
			out = append(out, row)
		}
	}
	return out
}

func moduleGuardedConsumePhysicalV2(
	rows []allocplan.GuardedConsumePhysicalV2, names map[string]struct{},
) []allocplan.GuardedConsumePhysicalV2 {
	var out []allocplan.GuardedConsumePhysicalV2
	for _, row := range rows {
		if _, ok := names[row.Caller]; ok {
			out = append(out, allocplan.CloneGuardedConsumePhysicalV2(row))
		}
	}
	return out
}

func moduleGuardedConsumeViewCFGV3(
	rows []allocplan.GuardedConsumeViewCFGV3, names map[string]struct{},
) []allocplan.GuardedConsumeViewCFGV3 {
	var out []allocplan.GuardedConsumeViewCFGV3
	for _, row := range rows {
		if _, ok := names[row.Source.Function]; ok {
			out = append(out, allocplan.CloneGuardedConsumeViewCFGV3(row))
		}
	}
	return out
}

func moduleGuardedConsumeViewPhysicalV3(
	rows []allocplan.GuardedConsumeViewPhysicalV3, names map[string]struct{},
) []allocplan.GuardedConsumeViewPhysicalV3 {
	var out []allocplan.GuardedConsumeViewPhysicalV3
	for _, row := range rows {
		if _, ok := names[row.Function]; ok {
			out = append(out, allocplan.CloneGuardedConsumeViewPhysicalV3(row))
		}
	}
	return out
}

func moduleLoopCurrentOwnerPhisV1(
	rows []allocplan.LoopCurrentOwnerPhiPlanV1,
	module string,
	names map[string]struct{},
) []allocplan.LoopCurrentOwnerPhiPlanV1 {
	var out []allocplan.LoopCurrentOwnerPhiPlanV1
	for _, row := range rows {
		if row.Source.Module != module {
			continue
		}
		if _, ok := names[row.Source.FunctionID]; ok {
			out = append(out, allocplan.CloneLoopCurrentOwnerPhiPlanV1(row))
		}
	}
	return out
}

func moduleLoopCurrentOwnerPhysicalV1(
	rows []allocplan.LoopCurrentOwnerPhysicalV1,
	module string,
	names map[string]struct{},
) []allocplan.LoopCurrentOwnerPhysicalV1 {
	var out []allocplan.LoopCurrentOwnerPhysicalV1
	for _, row := range rows {
		if row.Module != module {
			continue
		}
		if _, ok := names[row.Function]; ok {
			out = append(out, allocplan.CloneLoopCurrentOwnerPhysicalV1(row))
		}
	}
	return out
}

func sourceFactIDsByFunction(facts []memoryfacts.Fact) map[string][]string {
	sets := map[string]map[string]struct{}{}
	for _, fact := range facts {
		id := string(fact.ID)
		if id == "" {
			continue
		}
		if sets[fact.FunctionID] == nil {
			sets[fact.FunctionID] = map[string]struct{}{}
		}
		sets[fact.FunctionID][id] = struct{}{}
	}
	out := make(map[string][]string, len(sets))
	for function, ids := range sets {
		for id := range ids {
			out[function] = append(out[function], id)
		}
		sort.Strings(out[function])
	}
	return out
}

func moduleSourceFactIDsFromIndex(
	factIDsByFunction map[string][]string,
	functions map[string]struct{},
) []string {
	var ids []string
	seen := map[string]struct{}{}
	for function := range functions {
		for _, id := range factIDsByFunction[function] {
			if _, exists := seen[id]; exists {
				continue
			}
			seen[id] = struct{}{}
			ids = append(ids, id)
		}
	}
	sort.Strings(ids)
	return ids
}

func functionKey(fn plir.Function) string {
	return strings.Join([]string{fn.Module, fn.Name}, "\x00")
}

func operationLess(left plir.Operation, right plir.Operation) bool {
	if left.ID != right.ID {
		return left.ID < right.ID
	}
	if left.Kind != right.Kind {
		return left.Kind < right.Kind
	}
	if left.Block != right.Block {
		return left.Block < right.Block
	}
	return left.Source < right.Source
}

func factLess(left plir.Fact, right plir.Fact) bool {
	leftKind := left.Kind.String()
	rightKind := right.Kind.String()
	if leftKind != rightKind {
		return leftKind < rightKind
	}
	if left.ValueID != right.ValueID {
		return left.ValueID < right.ValueID
	}
	if left.Source != right.Source {
		return left.Source < right.Source
	}
	return left.ID < right.ID
}

func proofGuardLess(left plir.ProofGuard, right plir.ProofGuard) bool {
	if left.ID != right.ID {
		return left.ID < right.ID
	}
	if left.OpID != right.OpID {
		return left.OpID < right.OpID
	}
	if left.Kind != right.Kind {
		return left.Kind < right.Kind
	}
	if left.Block != right.Block {
		return left.Block < right.Block
	}
	if left.Condition != right.Condition {
		return left.Condition < right.Condition
	}
	return left.Reason < right.Reason
}

func proofUseLess(left plir.ProofUse, right plir.ProofUse) bool {
	if left.ProofID != right.ProofID {
		return left.ProofID < right.ProofID
	}
	if left.OpID != right.OpID {
		return left.OpID < right.OpID
	}
	if left.Block != right.Block {
		return left.Block < right.Block
	}
	if left.UseKind != right.UseKind {
		return left.UseKind < right.UseKind
	}
	return left.Source < right.Source
}

func proofTermKey(term plir.ProofTerm) string {
	return strings.Join([]string{
		term.ID,
		term.Operation,
		term.Kind,
		term.SubjectBaseID,
		term.IndexValueID,
		term.Range,
		term.IslandID,
		fmt.Sprintf("%d", term.Epoch),
		term.BaseID,
		term.Source,
	}, "\x00")
}

func rangeFactKey(fact plir.RangeFact) string {
	raw, _ := json.Marshal(fact)
	return string(raw)
}

func sortRangeFacts(facts []plir.RangeFact) {
	type keyedRangeFact struct {
		fact plir.RangeFact
		key  string
	}
	keyed := make([]keyedRangeFact, len(facts))
	for index, fact := range facts {
		keyed[index] = keyedRangeFact{fact: fact, key: rangeFactKey(fact)}
	}
	sort.Slice(keyed, func(i, j int) bool {
		return keyed[i].key < keyed[j].key
	})
	for index := range keyed {
		facts[index] = keyed[index].fact
	}
}

func allocationLess(left allocplan.Allocation, right allocplan.Allocation) bool {
	if left.ID != right.ID {
		return left.ID < right.ID
	}
	if left.SiteID != right.SiteID {
		return left.SiteID < right.SiteID
	}
	if left.ValueID != right.ValueID {
		return left.ValueID < right.ValueID
	}
	if left.Source != right.Source {
		return left.Source < right.Source
	}
	return left.Builtin < right.Builtin
}
