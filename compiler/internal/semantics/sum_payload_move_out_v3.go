package semantics

import (
	"fmt"
	"strings"

	"tetra_language/compiler/internal/frontend"
	"tetra_language/compiler/internal/semantics/model"
)

type sumPayloadMoveFactsV3 struct {
	match              map[*frontend.MatchCase]*model.OwnedSumPayloadArmV3
	ifLet              map[*frontend.IfLetStmt]*model.OwnedSumPayloadArmV3
	active             []*model.OwnedSumPayloadArmV3
	ownedPayloadReturn bool
}

func (s *regionState) beginSumPayloadArmV3(
	pattern frontend.Expr, fallback, root, typeName string, types map[string]*TypeInfo,
) *model.OwnedSumPayloadArmV3 {
	if s == nil || !s.explicitMemoryRuntimeV2 || root == "" {
		return nil
	}
	info := types[typeName]
	if info == nil {
		return nil
	}
	fact := &model.OwnedSumPayloadArmV3{
		Scrutinee: root, BinderLeaves: map[string]string{}, WholeRootClaim: s.ownedAllocationSlices[root],
	}
	bind := func(name, payloadType, source string) {
		leaves, supported := OwnedReleaseGuardedLeavesV2(payloadType, types)
		if !supported {
			return
		}
		fact.ActiveLeafCount += len(leaves)
		if name == "" || name == "_" {
			return
		}
		for _, leaf := range leaves {
			binder := joinResourcePath(name, leaf.Path)
			path := joinResourcePath(source, leaf.Path)
			if s.ownedAllocationSlices[binder] || s.ownedAllocationSlices[path] ||
				s.ownedAllocationSlices[root] || leaf.TypeName == "island" &&
				s.ownershipAliases[name] != "" && s.paramOwnershipForName(root) == "consume" {
				fact.BinderLeaves[binder] = path
			}
		}
	}
	switch p := pattern.(type) {
	case nil:
		if info.Kind == TypeOptional {
			bind(fallback, info.ElemType, root+".value")
		}
	case *frontend.SomePatternExpr:
		if info.Kind == TypeOptional {
			bind(p.Name, info.ElemType, root+".value")
		}
	case *frontend.EnumCasePatternExpr:
		if info.Kind != TypeEnum {
			return nil
		}
		variant, found := info.CaseMap[p.CaseName]
		if !found || variant.Ordinal != p.EnumOrdinal {
			return nil
		}
		for index, name := range p.Bindings {
			if index < len(variant.PayloadTypes) {
				bind(name, variant.PayloadTypes[index], fmt.Sprintf("%s.%s.%d", root, variant.Name, index))
			}
		}
	}
	if len(fact.BinderLeaves) == 0 {
		return nil
	}
	if s.sumPayloadMovesV3 == nil {
		s.sumPayloadMovesV3 = &sumPayloadMoveFactsV3{}
	}
	s.sumPayloadMovesV3.active = append(s.sumPayloadMovesV3.active, fact)
	return fact
}

func (s *regionState) paramOwnershipForName(name string) string {
	for index, param := range s.paramNames {
		if param == name && index < len(s.paramOwnership) {
			return s.paramOwnership[index]
		}
	}
	return ""
}

func (s *regionState) finishSumPayloadArmV3(fact *model.OwnedSumPayloadArmV3) {
	if s == nil || fact == nil {
		return
	}
	for binder := range fact.BinderLeaves {
		source, _ := s.ownershipAliasSource(binder)
		_, binderConsumed := s.consumedVars[binder]
		_, sourceConsumed := s.consumedVars[source]
		fact.PartiallyConsumed = fact.PartiallyConsumed || binderConsumed || sourceConsumed
	}
	if s.sumPayloadMovesV3 != nil {
		active := s.sumPayloadMovesV3.active
		if len(active) != 0 && active[len(active)-1] == fact {
			s.sumPayloadMovesV3.active = active[:len(active)-1]
		}
	}
}

func (s *regionState) finishSumPayloadMatchV3(
	node *frontend.MatchCase, fact *model.OwnedSumPayloadArmV3,
) {
	if fact == nil {
		return
	}
	s.finishSumPayloadArmV3(fact)
	if s.sumPayloadMovesV3 == nil {
		s.sumPayloadMovesV3 = &sumPayloadMoveFactsV3{}
	}
	if s.sumPayloadMovesV3.match == nil {
		s.sumPayloadMovesV3.match = map[*frontend.MatchCase]*model.OwnedSumPayloadArmV3{}
	}
	s.sumPayloadMovesV3.match[node] = fact
}

func (s *regionState) finishSumPayloadIfLetV3(
	node *frontend.IfLetStmt, fact *model.OwnedSumPayloadArmV3,
) {
	if fact == nil {
		return
	}
	s.finishSumPayloadArmV3(fact)
	if s.sumPayloadMovesV3 == nil {
		s.sumPayloadMovesV3 = &sumPayloadMoveFactsV3{}
	}
	if s.sumPayloadMovesV3.ifLet == nil {
		s.sumPayloadMovesV3.ifLet = map[*frontend.IfLetStmt]*model.OwnedSumPayloadArmV3{}
	}
	s.sumPayloadMovesV3.ifLet[node] = fact
}

func sumMatchPayloadMovesV3(
	facts *sumPayloadMoveFactsV3,
) map[*frontend.MatchCase]*model.OwnedSumPayloadArmV3 {
	if facts == nil {
		return nil
	}
	return facts.match
}

func sumIfLetPayloadMovesV3(
	facts *sumPayloadMoveFactsV3,
) map[*frontend.IfLetStmt]*model.OwnedSumPayloadArmV3 {
	if facts == nil {
		return nil
	}
	return facts.ifLet
}

// An owned payload returned from a consumed sum transfers its allocation.
// Its parameter region must not turn that transfer into a borrowed return ABI.
func ownedSumPayloadReturnRegionV3(
	expr frontend.Expr, owned bool, state *regionState, region int,
) int {
	if !owned || state == nil || !state.explicitMemoryRuntimeV2 {
		return region
	}
	path, named := resourcePathForExpr(expr)
	if !named || !state.ownedAllocationSlices[path] {
		return region
	}
	source, aliased := state.ownershipAliasSource(path)
	if aliased && (strings.Contains(source, ".$case") || strings.Contains(source, ".$elem")) {
		if state.sumPayloadMovesV3 != nil {
			state.sumPayloadMovesV3.ownedPayloadReturn = true
			for _, fact := range state.sumPayloadMovesV3.active {
				if fact.BinderLeaves[path] != "" {
					fact.PartiallyConsumed = true
				}
			}
		}
		return regionNone
	}
	return region
}

func clearOwnedSumPayloadReturnRegionsV3(
	expr frontend.Expr, owned bool, state *regionState, tree map[string]int,
) {
	if !owned || state == nil || !state.explicitMemoryRuntimeV2 {
		return
	}
	path, named := resourcePathForExpr(expr)
	source, aliased := state.ownershipAliasSource(path)
	if !named || !aliased || !state.ownedAllocationSlices[path] ||
		!(strings.Contains(source, ".$case") || strings.Contains(source, ".$elem")) {
		return
	}
	ownedSumPayloadReturnRegionV3(expr, owned, state, regionNone)
	for key := range tree {
		delete(tree, key)
	}
}

func checkedOwnedSumReturnContractV3(
	fn *frontend.FuncDecl, sig FuncSig, state *regionState,
) FuncSig {
	if fn == nil || fn.ReturnOwnership == "borrow" || state == nil ||
		!state.explicitMemoryRuntimeV2 || !state.ownedSliceReturnSet || !state.ownedSliceReturn ||
		state.sumPayloadMovesV3 == nil || !state.sumPayloadMovesV3.ownedPayloadReturn {
		return sig
	}
	// Every return was checked as owned. A payload's parameter-origin region
	// describes where it came from, but must not select the borrow-return ABI.
	sig.ReturnOwnership = "owned"
	return sig
}

// A whole guarded root can transfer a single active allocation. Moving only
// part of a multi-allocation root needs a split claim, which is not proved by
// the predecessor root binding. Constructor-local independent claims remain
// supported; refusing here keeps the unmodelled sibling from leaking.
func rejectWholeSumPartialTransferV3(expr frontend.Expr, state *regionState) error {
	if expr == nil || state == nil || !state.explicitMemoryRuntimeV2 ||
		state.sumPayloadMovesV3 == nil {
		return nil
	}
	path, named := resourcePathForExpr(expr)
	if !named {
		return nil
	}
	for _, fact := range state.sumPayloadMovesV3.active {
		if fact.WholeRootClaim && fact.ActiveLeafCount > 1 && fact.BinderLeaves[path] != "" {
			return ownershipDiagnosticf(expr.Pos(),
				"owned sum payload move requires independent leaf claims for '%s'", fact.Scrutinee)
		}
	}
	return nil
}
