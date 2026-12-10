package semantics

import (
	"fmt"

	"tetra_language/compiler/frontend/syntax"
	"tetra_language/compiler/runtime/runtimeabi"
)

func FutureResultName(name string) string {
	base, args, ok := splitGenericTypeNameV1(name)
	if !ok || base != "Future" || len(args) != 1 {
		return ""
	}
	return "FutureResult<" + args[0] + ">"
}

// A fixed array stores copyable tickets. It owns no tasks or results.
func makeFutureArrayType(name, elem string, n int) *TypeInfo {
	info := makeArrayTypeInfo(name, elem, n)
	info.CollectionElement = collectionWideScalarElementLayoutV12()
	return info
}

func IsFutureCombinator(name string) bool {
	return name == "core.select" || name == "core.join_all"
}

func futureCompositionType(
	e *frontend.CallExpr, types map[string]*TypeInfo, check func(frontend.Expr) (string, error),
) (string, error) {
	count := len(e.Args)
	if count < 1 || count > runtimeabi.MaxFutureSlots || len(e.TypeArgs) != 0 {
		return "", fmt.Errorf("%s: %s needs 1 to %d future operands",
			frontend.FormatPos(e.At), e.Name, runtimeabi.MaxFutureSlots)
	}
	for _, label := range e.ArgLabels {
		if label != "" {
			return "", fmt.Errorf("%s: %s takes positional arguments", frontend.FormatPos(e.At), e.Name)
		}
	}
	var results []string
	slots := 0
	for _, arg := range e.Args {
		name, err := check(arg)
		if err != nil {
			return "", err
		}
		row := FutureResultName(name)
		if row == "" {
			return "", fmt.Errorf("%s: %s expects Future operands", frontend.FormatPos(arg.Pos()), e.Name)
		}
		if e.Name == "core.join_all" {
			info, err := ensureTypeInfo(row, types)
			if err != nil {
				return "", err
			}
			slots += info.SlotCount
			if slots > runtimeabi.MaxFutureSlots {
				return "", fmt.Errorf("%s: join_all result exceeds %d slots",
					frontend.FormatPos(e.At), runtimeabi.MaxFutureSlots)
			}
			results = append(results, row)
		}
	}
	if e.Name == "core.select" {
		return "i32", nil
	}
	name := frontend.TupleTypeName(results)
	_, err := ensureTypeInfo(name, types)
	return name, err
}

func checkFutureComposition(
	e *frontend.CallExpr, types map[string]*TypeInfo, state *regionState, effects *effectContext,
	check func(frontend.Expr) (string, error),
) (string, error) {
	if state == nil || !state.async {
		return "", fmt.Errorf("%s: %s requires an async function", frontend.FormatPos(e.At), e.Name)
	}
	if err := effects.require(e.At, "tasks"); err != nil {
		return "", err
	}
	name, err := futureCompositionType(e, types, check)
	if err == nil {
		e.ResolvedType = name
	}
	return name, err
}

func checkFutureAwait(
	name string, pos frontend.Position, types map[string]*TypeInfo, effects *effectContext,
) (string, error) {
	result := FutureResultName(name)
	if result == "" {
		return "", fmt.Errorf("%s: await expects an async call or Future", frontend.FormatPos(pos))
	}
	if err := effects.require(pos, "tasks"); err != nil {
		return "", err
	}
	_, err := ensureTypeInfo(result, types)
	return result, err
}

func checkFutureStart(
	e *frontend.CallExpr, funcs map[string]FuncSig, types map[string]*TypeInfo,
	state *regionState, effects *effectContext, check func(frontend.Expr) (string, error),
) (string, int, error) {
	pos := frontend.FormatPos(e.At)
	if state == nil {
		return "", regionNone, fmt.Errorf("%s: start_async requires an executing function", pos)
	}
	if len(e.Args) != 2 || len(e.TypeArgs) != 0 {
		return "", regionNone, fmt.Errorf("%s: start_async expects a scope and an async call", pos)
	}
	for _, label := range e.ArgLabels {
		if label != "" {
			return "", regionNone, fmt.Errorf("%s: start_async takes positional arguments", pos)
		}
	}
	if err := effects.require(e.At, "tasks"); err != nil {
		return "", regionNone, err
	}
	scope, err := check(e.Args[0])
	if err != nil {
		return "", regionNone, err
	}
	if scope != "TaskScope" {
		return "", regionNone, fmt.Errorf("%s: start_async expects a TaskScope", pos)
	}
	call, ok := e.Args[1].(*frontend.CallExpr)
	if !ok {
		return "", regionNone, fmt.Errorf("%s: start_async expects a direct async call", pos)
	}
	previous := state.allowFutureStartCall
	state.allowFutureStartCall = call
	result, err := check(call)
	state.allowFutureStartCall = previous
	if err != nil {
		return "", regionNone, err
	}
	sig, found := funcs[call.Name]
	if !found || !sig.Async || sig.Extern != "" || sig.ThrowsType != "" {
		return "", regionNone, fmt.Errorf("%s: start_async expects a nonthrowing async function", pos)
	}
	if sig.TouchesMutableGlobals || actorTaskWorkerBoundaryEffect(sig) != "" {
		return "", regionNone, fmt.Errorf("%s: async target cannot cross the task boundary", pos)
	}
	if sig.ParamSlots > runtimeabi.MaxFutureSlots || sig.ReturnSlots > runtimeabi.MaxFutureSlots ||
		sig.ReturnSlots == 0 || sig.ReturnOwnership != "" ||
		!funcSigActorTaskTransferSafe(sig, types) {
		return "", regionNone, fmt.Errorf("%s: async target needs sendable value slots", pos)
	}
	for _, ownership := range sig.ParamOwnership {
		if ownership != "" {
			return "", regionNone, fmt.Errorf("%s: async target cannot capture ownership", pos)
		}
	}
	name := "Future<" + result + ">"
	if _, err := ensureTypeInfo(name, types); err != nil {
		return "", regionNone, err
	}
	e.ResolvedType = name
	return name, regionNone, nil
}
