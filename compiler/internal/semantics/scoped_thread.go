package semantics

import (
	"fmt"

	"tetra_language/compiler/internal/frontend"
	"tetra_language/compiler/internal/runtimeabi"
)

const (
	ScopedThreadStart = "core.start_thread"
	ScopedThreadJoin  = "core.join_thread"
	ScopedThreadType  = "NativeThread"
)

// A thread entry creates its own local values. Only plain scalar arguments
// cross this boundary; a scope token does not make an owned value shareable.
func checkScopedThreadStart(
	e *frontend.CallExpr, funcs map[string]FuncSig, state *regionState, effects *effectContext,
	check func(frontend.Expr) (string, error),
) (string, int, error) {
	pos := frontend.FormatPos(e.At)
	if state == nil || state.async || !state.explicitMemoryRuntimeV2 {
		return "", regionNone, fmt.Errorf(
			"%s: start_thread requires a synchronous function and explicit Memory runtime v2", pos,
		)
	}
	if len(e.Args) != 2 || len(e.TypeArgs) != 0 {
		return "", regionNone, fmt.Errorf("%s: start_thread expects a scope and a direct call", pos)
	}
	for _, label := range e.ArgLabels {
		if label != "" {
			return "", regionNone, fmt.Errorf("%s: start_thread takes positional arguments", pos)
		}
	}
	if err := effects.require(e.At, "tasks"); err != nil {
		return "", regionNone, err
	}
	if err := effects.require(e.At, "mem"); err != nil {
		return "", regionNone, err
	}
	scope, err := check(e.Args[0])
	if err != nil {
		return "", regionNone, err
	}
	if scope != "TaskScope" {
		return "", regionNone, fmt.Errorf("%s: start_thread expects a TaskScope", pos)
	}
	call, ok := e.Args[1].(*frontend.CallExpr)
	if !ok {
		return "", regionNone, fmt.Errorf("%s: start_thread expects a direct function call", pos)
	}
	if _, err := check(call); err != nil {
		return "", regionNone, err
	}
	sig, found := funcs[call.Name]
	if !found || !scopedThreadEntry(sig) {
		return "", regionNone, fmt.Errorf(
			("%s: start_thread needs a direct nonthrowing Memory function with plain " +
				"scalar arguments, an i32 result, and no shared mutable globals"), pos,
		)
	}
	e.ResolvedType = ScopedThreadType
	return e.ResolvedType, regionNone, nil
}

func scopedThreadEntry(sig FuncSig) bool {
	if sig.Async || sig.Extern != "" || sig.ThrowsType != "" || sig.TouchesMutableGlobals ||
		sig.ReturnType != "i32" || sig.ReturnSlots != 1 || sig.ReturnOwnership != "" ||
		sig.ParamSlots != len(sig.ParamTypes) || sig.ParamSlots > runtimeabi.MaxFutureSlots {
		return false
	}
	hasMemory := false
	for _, effect := range sig.Effects {
		switch effect {
		case "mem":
			hasMemory = true
		case "alloc", "capability", "io":
		default:
			return false
		}
	}
	for _, mode := range sig.ParamOwnership {
		if mode != "" {
			return false
		}
	}
	for _, name := range sig.ParamTypes {
		switch name {
		case "bool", "i32", "i64", "u8", "u16", "u32", "u64":
		default:
			return false
		}
	}
	return hasMemory
}
