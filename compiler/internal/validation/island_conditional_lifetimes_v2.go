package validation

import (
	"fmt"
	"slices"

	"tetra_language/compiler/internal/ir"
)

type islandConditionalLifetimesV2 struct {
	active    map[string]bool
	summaries map[string][]islandConditionalReturnV2
	layouts   map[string][]ir.IRIslandResultPlanV2
}

type islandConditionalReturnV2 struct {
	tags   []string
	active map[int]int
}

type islandConditionalCallOutcomeV2 struct {
	tags  []string
	freed map[string]bool
}

func newIslandConditionalLifetimesV2() *islandConditionalLifetimesV2 {
	return &islandConditionalLifetimesV2{
		active: map[string]bool{}, summaries: map[string][]islandConditionalReturnV2{},
		layouts: map[string][]ir.IRIslandResultPlanV2{},
	}
}

func (c islandCallLifetimesV2) applyConditionalIslandCallV2(
	fn ir.IRFunc, index int, popped, stack, locals []string, freed map[string]bool,
) ([]islandConditionalCallOutcomeV2, bool, error) {
	if !fn.NativeIslandCapabilityV2 {
		return nil, false, nil
	}
	instr := fn.Instrs[index]
	callee, found := c.functions[instr.Name]
	layout, conditional, err := conditionalIslandResultLayoutV2(callee)
	if !conditional && !hasConditionalIslandResultsV2(instr) {
		return nil, false, nil
	}
	fail := func(reason string) ([]islandConditionalCallOutcomeV2, bool, error) {
		return nil, true, conditionalIslandErrorV2(fn, fmt.Sprintf("call %q: %s", instr.Name, reason))
	}
	if !found || !validIslandCalleeV2(instr, callee) {
		return fail("callee or physical CallABI mismatch")
	}
	if !conditional && err == nil {
		// A producer can return only empty cases, with no transfer plan.
		// Treat the caller's layout as a proof obligation: without matching
		// callee transfer authority, every reachable outcome must be inactive.
		layout, conditional, err = conditionalIslandResultLayoutV2(ir.IRFunc{
			Name: callee.Name, ReturnSlots: callee.ReturnSlots,
			Instrs: []ir.IRInstr{{Kind: ir.IRReturn, IslandResultPlansV2: instr.IslandResultPlansV2}},
		})
	}
	if err != nil || !conditional || len(layout) != len(instr.IslandResultPlansV2) ||
		!c.conditionalIslandReferencesV2(fn, instr, "produce") {
		return fail("result shape or release plan mismatch")
	}
	bindings := make([]ir.IRIslandResultPlanV2, len(layout))
	used := map[int]bool{}
	for i, shape := range layout {
		matched := false
		for j, result := range instr.IslandResultPlansV2 {
			if !used[j] && sameConditionalIslandShapeV2(shape, result) {
				bindings[i], used[j], matched = result, true, true
				break
			}
		}
		if !matched {
			return fail("caller and callee result predicates differ")
		}
	}
	returns, err := c.inferConditionalIslandReturnsV2(callee, layout)
	if err != nil {
		return nil, true, err
	}
	consumed := cloneBoolMap(freed)
	if reason := c.consumeIslandCallArgumentsV2(
		fn,
		callee,
		instr,
		popped,
		stack,
		locals,
		consumed,
	); reason != "" {
		return fail(reason)
	}
	var outcomes []islandConditionalCallOutcomeV2
	for _, returned := range returns {
		outcome := islandConditionalCallOutcomeV2{
			tags: slices.Clone(returned.tags), freed: cloneBoolMap(consumed),
		}
		for slot, shape := range returned.active {
			outcome.tags[slot] = islandBoundResultTagV2(fn.Name, index, bindings[shape])
			delete(outcome.freed, outcome.tags[slot])
		}
		outcomes = append(outcomes, outcome)
	}
	return outcomes, true, nil
}

// Infer discriminator/owner correlations from physical return operands. This
// is additional to the function's normal allocation and borrow validation.
// Calls cannot invent an unobserved enum case or a successful owner lifetime.
func (c islandCallLifetimesV2) inferConditionalIslandReturnsV2(
	fn ir.IRFunc, layout []ir.IRIslandResultPlanV2,
) ([]islandConditionalReturnV2, error) {
	if c.guarded == nil {
		return nil, conditionalIslandErrorV2(fn, "missing conditional proof context")
	}
	if cached, found := c.guarded.summaries[fn.Name]; found &&
		ir.EqualIslandResultPlansV2(c.guarded.layouts[fn.Name], layout) {
		return cached, nil
	}
	if c.guarded.active[fn.Name] {
		return nil, conditionalIslandErrorV2(fn, "recursive result proof is not established")
	}
	c.guarded.active[fn.Name] = true
	defer delete(c.guarded.active, fn.Name)
	if len(fn.Instrs) == 0 || fn.LocalSlots < fn.ParamSlots || fn.ParamSlots < 0 {
		return nil, conditionalIslandErrorV2(fn, "invalid function frame")
	}
	labels := map[int]int{}
	for i, instr := range fn.Instrs {
		if instr.Kind == ir.IRLocalAddr {
			return nil, conditionalIslandErrorV2(fn, "addressable result locals need an alias proof")
		}
		if instr.Kind == ir.IRLabel {
			if _, duplicate := labels[instr.Label]; duplicate {
				return nil, conditionalIslandErrorV2(fn, "duplicate branch label")
			}
			labels[instr.Label] = i
		}
		if (instr.Kind == ir.IRLoadLocal || instr.Kind == ir.IRStoreLocal) &&
			(instr.Local < 0 || instr.Local >= fn.LocalSlots) {
			return nil, conditionalIslandErrorV2(fn, "invalid local slot")
		}
	}
	for _, instr := range fn.Instrs {
		if instr.Kind == ir.IRJmp || instr.Kind == ir.IRJmpIfZero {
			if _, found := labels[instr.Label]; !found {
				return nil, conditionalIslandErrorV2(fn, "missing branch label")
			}
		}
	}
	locals := make([]string, fn.LocalSlots)
	for _, param := range fn.OwnedParams {
		if param.OwnershipDomain != ir.IROwnershipDomainIsland {
			continue
		}
		if param.Local < 0 || param.Local >= fn.ParamSlots ||
			!c.islandBinding(fn.Name, param.ReleaseBinding) {
			return nil, conditionalIslandErrorV2(fn, "invalid entry owner")
		}
		locals[param.Local] = islandParamTag(param.Local)
	}
	work := []islandLifetimeState{{locals: locals, freed: map[string]bool{}}}
	liveScalars := conditionalIslandScalarLivenessV2(fn, labels)
	seen := map[string]bool{}
	statesPerInstruction := map[int]int{}
	var returns []islandConditionalReturnV2
	for len(work) != 0 {
		cur := work[len(work)-1]
		work = work[:len(work)-1]
		if cur.idx < 0 || cur.idx >= len(fn.Instrs) {
			return nil, conditionalIslandErrorV2(fn, "reachable function fallthrough")
		}
		pruneConditionalIslandScalarsV2(&cur, liveScalars[cur.idx])
		key := islandLifetimeStateKey(cur)
		if seen[key] {
			continue
		}
		// Refuse excessive proof work; never merge different owner/tag
		// correlations into an unconditional lifetime to meet this bound.
		statesPerInstruction[cur.idx]++
		if statesPerInstruction[cur.idx] > 256 || len(seen) >= 65536 {
			return nil, conditionalIslandErrorV2(fn, "conditional proof state limit exceeded")
		}
		seen[key] = true
		instr := fn.Instrs[cur.idx]
		pop, _, known := validationStackEffect(instr)
		if !known || pop < 0 || pop > len(cur.stack) {
			return nil, conditionalIslandErrorV2(fn, "invalid instruction stack")
		}
		if instr.Kind == ir.IRReturn {
			active, err := c.validateConditionalIslandReturnV2(fn, instr, cur.stack, layout)
			if err != nil {
				return nil, err
			}
			if firstFreedIslandUse(cur.stack, cur.freed) != "" {
				return nil, conditionalIslandErrorV2(fn, "returned owner is no longer live")
			}
			result := islandConditionalReturnV2{tags: make([]string, len(cur.stack)), active: active}
			for slot, tag := range cur.stack {
				if _, known := islandI32ConstValue(tag); known {
					result.tags[slot] = tag
				}
			}
			duplicate := false
			for _, prior := range returns {
				// Active shapes are determined by these exact discriminators.
				duplicate = duplicate || slices.Equal(prior.tags, result.tags)
			}
			if !duplicate {
				returns = append(returns, result)
			}
			continue
		}
		next, err := stepExplicitIslandLifetimeState(fn, cur, labels, nil, nil, c)
		if err != nil {
			return nil, err
		}
		work = append(work, next...)
	}
	if len(returns) == 0 {
		return nil, conditionalIslandErrorV2(fn, "no proved return outcome")
	}
	c.guarded.summaries[fn.Name] = returns
	c.guarded.layouts[fn.Name] = ir.CloneIslandResultPlansV2(layout)
	return returns, nil
}
