package semantics

import (
	"fmt"
	"strings"

	"tetra_language/compiler/internal/frontend"
)

// Borrow inspection must observe a checked owning result instead of executing
// its consuming call again. This cache is limited to the current statement and
// to closed, non-borrowed SendResult values with no borrowed region leaves.
func checkCallExprWithEffects(
	e *frontend.CallExpr,
	locals map[string]LocalInfo,
	globals map[string]GlobalInfo,
	funcs map[string]FuncSig,
	types map[string]*TypeInfo,
	module string,
	imports map[string]string,
	state *regionState,
	effects *effectContext,
	analysis *functionAnalysisState,
) (string, int, error) {
	if state != nil {
		delete(state.checkedActorResultCalls, e)
	}
	typeName, region, err := checkCallExprWithEffectsCore(
		e, locals, globals, funcs, types, module, imports, state, effects, analysis,
	)
	if err != nil || state == nil || region != regionNone {
		return typeName, region, err
	}
	info := types[typeName]
	sig, known := funcs[e.Name]
	if !known || state.checkedActorResultCalls[e] != e.Name ||
		sig.ReturnOwnership == "borrow" || info == nil ||
		info.ActorResultName != "SendResult" || len(info.TypeArguments) != 1 {
		return typeName, region, nil
	}
	if e.ActorOperationV1 == 5 && strings.HasPrefix(e.Name, actorSendSymbolPrefixV1) &&
		!actorResultAllocationReturnProvenV1(e, typeName, funcs, types, module, imports, state) {
		return "", regionNone, fmt.Errorf(
			"%s: ACTV1012: send message lacks owned allocation authority",
			frontend.FormatPos(e.At))
	}
	if len(state.exprRegionTrees[e]) != 0 ||
		validateActorSendableTypeV1(info.TypeArguments[0], types, map[string]bool{}) != nil {
		return typeName, region, nil
	}
	if state.checkedOwnedSendResults == nil {
		state.checkedOwnedSendResults = map[*frontend.CallExpr]string{}
	}
	state.checkedOwnedSendResults[e] = typeName
	return typeName, region, nil
}
