package semantics

import (
	"fmt"
	"strings"

	"tetra_language/compiler/internal/frontend"
	"tetra_language/compiler/internal/runtimeabi"
)

const (
	ScopedThreadStart = "core.start_thread"
	ScopedThreadJoin  = "core.join_thread"
	ScopedThreadType  = "NativeThread"
)

// A thread entry creates its own local values. Only scalars and checked
// channel tickets cross this boundary.
func checkScopedThreadStart(
	e *frontend.CallExpr, funcs map[string]FuncSig, types map[string]*TypeInfo,
	state *regionState, effects *effectContext,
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
	if !found || !scopedThreadEntry(sig, types) {
		return "", regionNone, fmt.Errorf(
			("%s: start_thread needs a direct nonthrowing Memory function with plain scalar " +
				"arguments or scoped senders, an i32 result, and no shared mutable globals"), pos,
		)
	}
	e.ResolvedType = ScopedThreadType
	return e.ResolvedType, regionNone, nil
}

func scopedThreadEntry(sig FuncSig, types map[string]*TypeInfo) bool {
	if sig.Async || sig.Extern != "" || sig.ThrowsType != "" || sig.TouchesMutableGlobals ||
		sig.ReturnType != "i32" || sig.ReturnSlots != 1 || sig.ReturnOwnership != "" ||
		sig.ParamSlots > runtimeabi.MaxFutureSlots {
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
	slots := len(sig.ParamTypes)
	for _, name := range sig.ParamTypes {
		switch name {
		case "bool", "i32", "i64", "u8", "u16", "u32", "u64":
		default:
			if !scopedChannelSender(name, types[name]) {
				return false
			}
			slots++
		}
	}
	return hasMemory && sig.ParamSlots == slots
}

func scopedChannelSender(name string, info *TypeInfo) bool {
	// This record carries a ticket and the capacity reported to the sender.
	// The registry checks the ticket, scope, generation and element type.
	if !strings.HasPrefix(name, "lib.core.sync.mpsc.scoped.Sender__T_") ||
		info == nil || info.Kind != TypeStruct || info.SlotCount != 2 ||
		info.DropMethod != "" || info.Affine || len(info.Fields) != 2 {
		return false
	}
	ticket, capacity := info.Fields[0], info.Fields[1]
	return ticket.Name == "ticket" && ticket.Private && ticket.TypeName == "u64" &&
		capacity.Name == "capacity" && !capacity.Private && capacity.TypeName == "i32"
}
