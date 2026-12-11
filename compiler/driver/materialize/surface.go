package materialize

import (
	"fmt"

	"tetra_language/compiler/ir/hostcall"
	"tetra_language/compiler/ir/model"
	"tetra_language/compiler/ir/tsir"
	"tetra_language/compiler/runtime/runtimeabi"
)

func (b *stackBuilder) surfaceExchange(in ir.IRInstr) error {
	op, size := tsir.SurfaceExchange, 6
	if in.Name == runtimeabi.SurfaceWaitBuiltin {
		op, size = tsir.SurfaceWait, 2
	}
	if in.ArgSlots != size || in.RetSlots != 1 || in.CABI != nil || in.CAddress ||
		in.RequiresMemDomain || in.RequiresPrivacyContext || in.HasAsyncSuspendPoint {
		return fmt.Errorf("invalid portable Surface exchange")
	}
	args, err := b.pop(size)
	if err != nil {
		return err
	}
	// Source slices are base/count pairs. Only the signed buffer definition
	// supplies the physical bounds used by the host call.
	refs := make([]tsir.Ref, size/2)
	for i := range refs {
		refs[i] = args[2*i]
	}
	ref := b.emit(tsir.Instr{Op: op, Args: refs}, tsir.I32)
	b.stack = append(b.stack, ref)
	return nil
}

func emitSurfaceExchange(
	in tsir.Instr, homes []valueHome, target string, newLabel func() int, emit func(ir.IRInstr),
) error {
	spans := make([]hostcall.Span, len(in.Args))
	for i, r := range in.Args {
		value := homes[r-1]
		spans[i] = hostcall.Span{Base: value.base, Count: value.bound}
	}
	return hostcall.SurfaceExchange(target, spans, newLabel, emit)
}

func usesSurface(p tsir.Program) bool {
	if p.Allow&tsir.SurfaceLibrary != 0 {
		return true
	}
	for _, f := range p.Functions {
		if f.Uses&tsir.Surface != 0 {
			for _, block := range f.Blocks {
				for _, in := range block.Code {
					if in.Op == tsir.SurfaceExchange || in.Op == tsir.SurfaceWait {
						return true
					}
				}
			}
		}
	}
	return false
}
