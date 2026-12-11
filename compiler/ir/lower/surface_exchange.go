package lower

import (
	"fmt"

	"tetra_language/compiler/frontend/syntax"
	"tetra_language/compiler/ir/hostcall"
	"tetra_language/compiler/ir/model"
	"tetra_language/compiler/runtime/runtimeabi"
)

func (l *lowerer) lowerSurfaceExchange(call *frontend.CallExpr) (int, error) {
	wait := call.Name == runtimeabi.SurfaceWaitBuiltin
	size := 6
	if wait {
		size = 2
	}
	if l.portableTodex {
		name := runtimeabi.SurfaceExchangeBuiltin
		if wait {
			name = runtimeabi.SurfaceWaitBuiltin
		}
		return l.lowerSurfaceRuntimeCall(call, name, size)
	}
	spans := make([]hostcall.Span, size/2)
	if len(call.Args) != len(spans) {
		return 0, fmt.Errorf("%s: invalid Surface exchange arguments", frontend.FormatPos(call.At))
	}
	base := l.allocScratchSlots(size)
	for i, arg := range call.Args {
		n, err := l.lowerExpr(arg)
		if err != nil {
			return 0, err
		}
		if n != 2 {
			return 0, fmt.Errorf("%s: Surface exchange requires a buffer", frontend.FormatPos(arg.Pos()))
		}
		span := hostcall.Span{Base: base + 2*i, Count: base + 2*i + 1}
		l.emit(ir.IRInstr{Kind: ir.IRStoreLocal, Local: span.Count, Pos: arg.Pos()})
		l.emit(ir.IRInstr{Kind: ir.IRStoreLocal, Local: span.Base, Pos: arg.Pos()})
		spans[i] = span
	}
	if err := hostcall.SurfaceExchange(l.target, spans, l.newLabel, l.emit); err != nil {
		return 0, fmt.Errorf("%s: %w", frontend.FormatPos(call.At), err)
	}
	return 1, nil
}
