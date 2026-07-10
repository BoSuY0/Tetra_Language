package lower

import (
	"fmt"
	"sort"
	"strconv"
	"strings"

	"tetra_language/compiler/internal/allocplan"
	"tetra_language/compiler/internal/frontend"
	"tetra_language/compiler/internal/ir"
	"tetra_language/compiler/internal/plir"
	"tetra_language/compiler/internal/releasecontract"
	"tetra_language/compiler/internal/semantics"
)

type canonicalReleaseProgram struct {
	functions map[string]*canonicalReleaseFunction
}

type canonicalReleaseFunction struct {
	name            string
	bindings        map[string]canonicalReleaseBinding
	expected        map[string]allocplan.ReleasePlanV1
	produceBySource map[string][]allocplan.ReleasePlanV1
	dropBySource    map[string][]allocplan.ReleasePlanV1
	cleanupBySource map[string][]allocplan.ReleasePlanV1
}

type canonicalReleaseBinding struct {
	binding   releasecontract.ReleaseBindingV1
	localName string
	local     int
	entry     bool
}

func buildCanonicalReleaseProgram(
	checked *semantics.CheckedProgram,
	prog *plir.Program,
	plan *allocplan.Plan,
) (*canonicalReleaseProgram, error) {
	result := &canonicalReleaseProgram{
		functions: make(map[string]*canonicalReleaseFunction, len(checked.Funcs)),
	}
	plirByName := make(map[string]plir.Function, len(prog.Funcs))
	for _, fn := range prog.Funcs {
		if _, duplicate := plirByName[fn.Name]; duplicate {
			return nil, fmt.Errorf("lower: duplicate PLIR function %q", fn.Name)
		}
		plirByName[fn.Name] = fn
	}
	plansByName := make(map[string]allocplan.FunctionPlan, len(plan.Functions))
	for _, fn := range plan.Functions {
		if _, duplicate := plansByName[fn.Name]; duplicate {
			return nil, fmt.Errorf("lower: duplicate allocation plan function %q", fn.Name)
		}
		plansByName[fn.Name] = fn
		if _, exists := plirByName[fn.Name]; !exists && fn.ReleaseUnsupported != nil {
			return nil, fmt.Errorf(
				"lower: %s release lifecycle marker exists only in allocation plan",
				fn.Name,
			)
		}
	}
	for _, fn := range prog.Funcs {
		planned := plansByName[fn.Name]
		if !releaseUnsupportedMarkersEqual(
			fn.ReleaseUnsupported,
			planned.ReleaseUnsupported,
		) {
			return nil, fmt.Errorf(
				"lower: %s PLIR/allocation-plan release lifecycle marker mismatch",
				fn.Name,
			)
		}
		if fn.ReleaseUnsupported == nil {
			continue
		}
		if err := plir.ValidateReleaseLifecycleUnsupportedV1(
			fn.ReleaseUnsupported,
		); err != nil {
			return nil, fmt.Errorf(
				"lower: %s invalid release lifecycle marker: %w",
				fn.Name,
				err,
			)
		}
		return nil, canonicalReleaseUnsupported(
			fn.Name,
			fn.ReleaseUnsupported.Reason,
		)
	}
	for _, descriptor := range plan.ReleaseDescriptorPool.Descriptors {
		if descriptor.OwnershipClass != releasecontract.ReleaseSemanticOwned ||
			descriptor.Layout.Kind != releasecontract.ReleaseLayoutIsland ||
			descriptor.Action.Kind != releasecontract.ReleaseActionIsland ||
			len(descriptor.Children) != 0 || len(descriptor.Guards) != 0 {
			return nil, canonicalReleaseUnsupported(
				"program",
				"non-island release descriptor contract",
			)
		}
		if !descriptor.EarlyReleaseSafe {
			return nil, canonicalReleaseUnsupported(
				"program",
				"early-release-unsafe island descriptor",
			)
		}
	}
	for _, fn := range checked.Funcs {
		plirFn, ok := plirByName[fn.Name]
		if !ok {
			return nil, fmt.Errorf(
				"lower: canonical release lowering missing PLIR function %q",
				fn.Name,
			)
		}
		planned, ok := plansByName[fn.Name]
		if !ok {
			planned = allocplan.FunctionPlan{Name: fn.Name}
		}
		releaseFn, err := buildCanonicalReleaseFunction(fn, plirFn, planned, plan)
		if err != nil {
			return nil, err
		}
		result.functions[fn.Name] = releaseFn
	}
	return result, nil
}

func releaseUnsupportedMarkersEqual(
	left *plir.ReleaseUnsupportedV1,
	right *plir.ReleaseUnsupportedV1,
) bool {
	if left == nil || right == nil {
		return left == nil && right == nil
	}
	return left.Schema == right.Schema &&
		left.Reason == right.Reason &&
		left.FunctionID == right.FunctionID &&
		left.ContractDigest == right.ContractDigest &&
		left.Digest == right.Digest
}

func buildCanonicalReleaseFunction(
	checked semantics.CheckedFunc,
	prog plir.Function,
	planned allocplan.FunctionPlan,
	plan *allocplan.Plan,
) (*canonicalReleaseFunction, error) {
	result := &canonicalReleaseFunction{
		name:            checked.Name,
		bindings:        make(map[string]canonicalReleaseBinding),
		expected:        make(map[string]allocplan.ReleasePlanV1),
		produceBySource: make(map[string][]allocplan.ReleasePlanV1),
		dropBySource:    make(map[string][]allocplan.ReleasePlanV1),
		cleanupBySource: make(map[string][]allocplan.ReleasePlanV1),
	}
	releaseRelevant := len(planned.ReleaseBindings) != 0 || len(planned.Releases) != 0
	if !releaseRelevant {
		for _, local := range checked.Locals {
			if local.TypeName == "island" {
				releaseRelevant = true
				break
			}
		}
	}
	if releaseRelevant && checked.Decl != nil {
		policy := runtimePolicyFromClauses(checked.Decl.SemanticClauses)
		if policy.hasBudget || policy.consentParam != "" {
			return nil, canonicalReleaseUnsupported(
				checked.Name,
				"synthetic policy failure edge",
			)
		}
	}
	if releaseRelevant && !plir.ReleaseLifecycleIsStraightLineV1(prog) {
		return nil, canonicalReleaseUnsupported(
			checked.Name,
			"CFG release lifecycle",
		)
	}
	if len(planned.ReleaseBindings) == 0 && len(planned.Releases) == 0 {
		return result, nil
	}
	if checked.ThrowsType != "" {
		return nil, canonicalReleaseUnsupported(checked.Name, "throwing function")
	}
	descriptors := make(
		map[string]releasecontract.ReleaseDescriptorV1,
		len(plan.ReleaseDescriptorPool.Descriptors),
	)
	for _, descriptor := range plan.ReleaseDescriptorPool.Descriptors {
		descriptors[descriptor.ID] = descriptor
	}
	for _, binding := range planned.ReleaseBindings {
		descriptor, ok := descriptors[binding.DescriptorID]
		if !ok {
			return nil, fmt.Errorf(
				"lower: canonical release lowering %s unknown descriptor %q",
				checked.Name,
				binding.DescriptorID,
			)
		}
		if descriptor.OwnershipClass != releasecontract.ReleaseSemanticOwned ||
			descriptor.Layout.Kind != releasecontract.ReleaseLayoutIsland ||
			descriptor.Action.Kind != releasecontract.ReleaseActionIsland ||
			len(descriptor.Children) != 0 || len(descriptor.Guards) != 0 {
			return nil, canonicalReleaseUnsupported(
				checked.Name,
				"non-leaf island descriptor",
			)
		}
		if !descriptor.EarlyReleaseSafe {
			return nil, canonicalReleaseUnsupported(
				checked.Name,
				"early-release-unsafe island descriptor",
			)
		}
		if len(binding.Tokens) != 0 {
			return nil, canonicalReleaseUnsupported(
				checked.Name,
				"release tokens",
			)
		}
		if len(binding.DropFlags) != 0 {
			return nil, canonicalReleaseUnsupported(
				checked.Name,
				"release drop flags",
			)
		}
		kind, name, ok := strings.Cut(binding.ValueID, ":")
		if !ok || (kind != "param" && kind != "local") || name == "" {
			return nil, canonicalReleaseUnsupported(
				checked.Name,
				"non-local release binding",
			)
		}
		local, ok := checked.Locals[name]
		if !ok || local.TypeName != "island" || local.SlotCount != 1 {
			return nil, canonicalReleaseUnsupported(
				checked.Name,
				"non-island local binding",
			)
		}
		entry := strings.HasPrefix(binding.BirthID, "entry:param:")
		if (kind == "param") != entry {
			return nil, canonicalReleaseUnsupported(
				checked.Name,
				"binding birth shape",
			)
		}
		result.bindings[binding.ID] = canonicalReleaseBinding{
			binding:   binding,
			localName: name,
			local:     local.Base,
			entry:     entry,
		}
	}

	opByID := make(map[string]plir.Operation, len(prog.Ops))
	for _, op := range prog.Ops {
		opByID[op.ID] = op
	}
	produceCounts := make(map[string]int)
	dropCounts := make(map[string]int)
	for _, release := range planned.Releases {
		binding, ok := result.bindings[release.BindingID]
		if !ok {
			return nil, fmt.Errorf(
				"lower: canonical release lowering %s unknown binding %q",
				checked.Name,
				release.BindingID,
			)
		}
		if len(release.GuardIDs) != 0 {
			return nil, canonicalReleaseUnsupported(
				checked.Name,
				"release guards",
			)
		}
		if len(release.Tokens) != 0 {
			return nil, canonicalReleaseUnsupported(
				checked.Name,
				"release tokens",
			)
		}
		if len(release.DropFlags) != 0 {
			return nil, canonicalReleaseUnsupported(
				checked.Name,
				"release drop flags",
			)
		}
		result.expected[release.ID] = release
		switch release.Role {
		case plir.ReleaseUseProduce:
			if binding.entry {
				return nil, canonicalReleaseUnsupported(
					checked.Name,
					"entry binding produce",
				)
			}
			op, ok := opByID[release.ActionID]
			if !ok || op.Kind != plir.OpCall ||
				op.CallTarget != "core.island_new" ||
				len(op.Outputs) != 1 || op.Outputs[0] != binding.binding.ValueID {
				return nil, canonicalReleaseUnsupported(
					checked.Name,
					"owned return or non-direct island birth",
				)
			}
			produceCounts[release.BindingID]++
			result.produceBySource[release.ActionSource] = append(
				result.produceBySource[release.ActionSource],
				release,
			)
		case plir.ReleaseUseDrop:
			dropCounts[release.BindingID]++
			if strings.HasPrefix(release.ActionID, "cleanup:") {
				result.cleanupBySource[release.ActionSource] = append(
					result.cleanupBySource[release.ActionSource],
					release,
				)
				continue
			}
			op, ok := opByID[release.ActionID]
			if !ok || op.Kind != plir.OpRelease {
				return nil, canonicalReleaseUnsupported(
					checked.Name,
					"non-release drop action",
				)
			}
			result.dropBySource[release.ActionSource] = append(
				result.dropBySource[release.ActionSource],
				release,
			)
		default:
			return nil, fmt.Errorf(
				"lower: canonical release lowering %s unsupported release role %q",
				checked.Name,
				release.Role,
			)
		}
	}
	for id, binding := range result.bindings {
		wantProduce := 1
		if binding.entry {
			wantProduce = 0
		}
		if produceCounts[id] != wantProduce || dropCounts[id] != 1 {
			return nil, canonicalReleaseUnsupported(
				checked.Name,
				"non-linear binding lifecycle",
			)
		}
	}
	for source := range result.cleanupBySource {
		sort.SliceStable(result.cleanupBySource[source], func(i, j int) bool {
			return cleanupReleaseOrder(result.cleanupBySource[source][i]) <
				cleanupReleaseOrder(result.cleanupBySource[source][j])
		})
	}
	return result, nil
}

func canonicalReleaseUnsupported(function string, feature string) error {
	return fmt.Errorf(
		"lower: canonical release lowering %s unsupported %s",
		function,
		feature,
	)
}

func cleanupReleaseOrder(release allocplan.ReleasePlanV1) int {
	value := strings.TrimPrefix(release.ActionID, "cleanup:")
	order, err := strconv.Atoi(value)
	if err != nil {
		return int(^uint(0) >> 1)
	}
	return order
}

func releasePlanIRRef(release allocplan.ReleasePlanV1) ir.IRReleasePlanRefV1 {
	return ir.IRReleasePlanRefV1{
		PlanID:           release.ID,
		PlanDigest:       release.Digest,
		ActionID:         release.ActionID,
		ActionSource:     release.ActionSource,
		Role:             string(release.Role),
		BindingID:        release.BindingID,
		BindingDigest:    release.BindingDigest,
		DescriptorID:     release.DescriptorID,
		DescriptorAction: string(release.DescriptorAction.Kind),
		EarlyReleaseSafe: release.EarlyReleaseSafe,
	}
}

func releaseSource(pos frontend.Position) string {
	if pos.File == "" && pos.Line == 0 && pos.Col == 0 {
		return ""
	}
	return frontend.FormatPos(pos)
}

func releaseCleanupSource(edge string, pos frontend.Position) string {
	source := strings.TrimSpace(edge)
	if formatted := releaseSource(pos); formatted != "" {
		source += "@" + formatted
	}
	return source
}

func (p *canonicalReleaseProgram) function(
	name string,
) *canonicalReleaseFunction {
	if p == nil {
		return nil
	}
	return p.functions[name]
}

func (f *canonicalReleaseFunction) takeProduce(
	pos frontend.Position,
) (ir.IRReleasePlanRefV1, error) {
	if f == nil {
		return ir.IRReleasePlanRefV1{}, nil
	}
	source := releaseSource(pos)
	releases := f.produceBySource[source]
	if len(releases) == 0 {
		return ir.IRReleasePlanRefV1{}, canonicalReleaseUnsupported(
			f.name,
			"unplanned island birth",
		)
	}
	release := releases[0]
	f.produceBySource[source] = releases[1:]
	return releasePlanIRRef(release), nil
}

func (f *canonicalReleaseFunction) takeExplicitDrop(
	owner string,
	pos frontend.Position,
) (ir.IRReleasePlanRefV1, error) {
	if f == nil {
		return ir.IRReleasePlanRefV1{}, nil
	}
	source := releaseSource(pos)
	releases := f.dropBySource[source]
	if len(releases) == 0 {
		return ir.IRReleasePlanRefV1{}, canonicalReleaseUnsupported(
			f.name,
			"unplanned drop",
		)
	}
	release := releases[0]
	binding := f.bindings[release.BindingID]
	if owner == "" || owner != binding.localName {
		return ir.IRReleasePlanRefV1{}, fmt.Errorf(
			"lower: canonical release lowering %s drop owner %q mismatches binding %q",
			f.name,
			owner,
			binding.localName,
		)
	}
	f.dropBySource[source] = releases[1:]
	return releasePlanIRRef(release), nil
}

func (f *canonicalReleaseFunction) cleanup(
	edge string,
	pos frontend.Position,
) []allocplan.ReleasePlanV1 {
	if f == nil {
		return nil
	}
	source := releaseCleanupSource(edge, pos)
	releases := f.cleanupBySource[source]
	delete(f.cleanupBySource, source)
	return releases
}

func (f *canonicalReleaseFunction) appendOwnedParams(
	out []ir.IROwnedParam,
) []ir.IROwnedParam {
	if f == nil {
		return out
	}
	bindings := make([]canonicalReleaseBinding, 0, len(f.bindings))
	for _, binding := range f.bindings {
		if binding.entry {
			bindings = append(bindings, binding)
		}
	}
	sort.Slice(bindings, func(i, j int) bool {
		return bindings[i].local < bindings[j].local
	})
	for _, binding := range bindings {
		out = append(out, ir.IROwnedParam{
			Local:           binding.local,
			LayoutID:        "layout:island:v1",
			OwnershipDomain: ir.IROwnershipDomainIsland,
			ReleaseKind:     ir.IRReleaseKindIslandMappingV1,
			ReleaseBinding: ir.IRReleaseBindingRefV1{
				BindingID:     binding.binding.ID,
				BindingDigest: binding.binding.Digest,
				DescriptorID:  binding.binding.DescriptorID,
			},
		})
	}
	return out
}

func (f *canonicalReleaseFunction) validateIR(fn ir.IRFunc) error {
	if f == nil {
		return nil
	}
	entryBindings := make(map[int]canonicalReleaseBinding)
	for _, binding := range f.bindings {
		if binding.entry {
			entryBindings[binding.local] = binding
		}
	}
	if len(fn.OwnedParams) != len(entryBindings) {
		return fmt.Errorf(
			"lower: canonical release lowering %s owned param count mismatch",
			fn.Name,
		)
	}
	for _, param := range fn.OwnedParams {
		binding, ok := entryBindings[param.Local]
		if !ok || param.LayoutID != "layout:island:v1" ||
			param.OwnershipDomain != ir.IROwnershipDomainIsland ||
			param.ReleaseKind != ir.IRReleaseKindIslandMappingV1 ||
			param.ReleaseBinding != (ir.IRReleaseBindingRefV1{
				BindingID:     binding.binding.ID,
				BindingDigest: binding.binding.Digest,
				DescriptorID:  binding.binding.DescriptorID,
			}) {
			return fmt.Errorf(
				"lower: canonical release lowering %s owned param binding mismatch",
				fn.Name,
			)
		}
	}
	type counts struct {
		produce int
		drop    int
		release int
	}
	actual := make(map[string]counts, len(f.expected))
	for index, instr := range fn.Instrs {
		ref := instr.ReleasePlan
		if ref == (ir.IRReleasePlanRefV1{}) {
			switch instr.Kind {
			case ir.IRIslandNew, ir.IRDropOwned, ir.IRIslandFree:
				return fmt.Errorf(
					"lower: canonical release lowering %s unannotated island IR at %d",
					fn.Name,
					index,
				)
			}
			continue
		}
		release, ok := f.expected[ref.PlanID]
		if !ok || ref != releasePlanIRRef(release) {
			return fmt.Errorf(
				"lower: canonical release lowering %s instr %d release ref mismatch",
				fn.Name,
				index,
			)
		}
		count := actual[ref.PlanID]
		switch release.Role {
		case plir.ReleaseUseProduce:
			if instr.Kind != ir.IRIslandNew {
				return fmt.Errorf(
					"lower: canonical release lowering %s produce is not island_new",
					fn.Name,
				)
			}
			binding := f.bindings[release.BindingID]
			if index+1 >= len(fn.Instrs) ||
				fn.Instrs[index+1].Kind != ir.IRStoreLocal ||
				fn.Instrs[index+1].Local != binding.local {
				return fmt.Errorf(
					"lower: canonical release lowering %s produce local mismatch",
					fn.Name,
				)
			}
			count.produce++
		case plir.ReleaseUseDrop:
			switch instr.Kind {
			case ir.IRDropOwned:
				binding := f.bindings[release.BindingID]
				if index == 0 || fn.Instrs[index-1].Kind != ir.IRLoadLocal ||
					fn.Instrs[index-1].Local != binding.local {
					return fmt.Errorf(
						"lower: canonical release lowering %s drop local mismatch",
						fn.Name,
					)
				}
				if index+1 >= len(fn.Instrs) ||
					fn.Instrs[index+1].Kind != ir.IRIslandFree ||
					fn.Instrs[index+1].ReleasePlan != ref {
					return fmt.Errorf(
						"lower: canonical release lowering %s drop pair mismatch",
						fn.Name,
					)
				}
				count.drop++
			case ir.IRIslandFree:
				if index == 0 || fn.Instrs[index-1].Kind != ir.IRDropOwned ||
					fn.Instrs[index-1].ReleasePlan != ref {
					return fmt.Errorf(
						"lower: canonical release lowering %s release pair mismatch",
						fn.Name,
					)
				}
				count.release++
			default:
				return fmt.Errorf(
					"lower: canonical release lowering %s drop ref on wrong IR kind",
					fn.Name,
				)
			}
		}
		actual[ref.PlanID] = count
	}
	expectedIDs := make([]string, 0, len(f.expected))
	for id := range f.expected {
		expectedIDs = append(expectedIDs, id)
	}
	sort.Strings(expectedIDs)
	for _, id := range expectedIDs {
		release := f.expected[id]
		count := actual[id]
		if release.Role == plir.ReleaseUseProduce && count.produce != 1 {
			return fmt.Errorf(
				"lower: canonical release lowering %s produce %q missing from IR",
				fn.Name,
				id,
			)
		}
		if release.Role == plir.ReleaseUseDrop &&
			(count.drop != 1 || count.release != 1) {
			return fmt.Errorf(
				"lower: canonical release lowering %s drop %q incomplete in IR",
				fn.Name,
				id,
			)
		}
	}
	return nil
}

func canonicalIslandReleaseInstr(
	kind ir.IRInstrKind,
	ref ir.IRReleasePlanRefV1,
	pos frontend.Position,
) ir.IRInstr {
	return ir.IRInstr{
		Kind:            kind,
		LayoutID:        "layout:island:v1",
		OwnershipDomain: ir.IROwnershipDomainIsland,
		ReleaseKind:     ir.IRReleaseKindIslandMappingV1,
		ReleasePlan:     ref,
		Pos:             pos,
	}
}

func (l *lowerer) emitCanonicalReleaseCleanup(
	edge string,
	pos frontend.Position,
) error {
	if l == nil || l.canonicalRelease == nil {
		return nil
	}
	for _, release := range l.canonicalRelease.cleanup(edge, pos) {
		binding, ok := l.canonicalRelease.bindings[release.BindingID]
		if !ok {
			return fmt.Errorf(
				"lower: canonical release lowering %s cleanup unknown binding %q",
				l.canonicalRelease.name,
				release.BindingID,
			)
		}
		ref := releasePlanIRRef(release)
		l.emit(ir.IRInstr{Kind: ir.IRLoadLocal, Local: binding.local, Pos: pos})
		l.emit(canonicalIslandReleaseInstr(ir.IRDropOwned, ref, pos))
		l.emit(canonicalIslandReleaseInstr(ir.IRIslandFree, ref, pos))
	}
	return nil
}
