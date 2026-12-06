package x64core

import (
	"fmt"

	"tetra_language/compiler/internal/backend/x64"
	"tetra_language/compiler/internal/backend/x64abi"
	"tetra_language/compiler/internal/backend/x64obj"
	"tetra_language/compiler/internal/ir"
	"tetra_language/compiler/internal/runtimeabi"
)

func validateStackfulAwait(abi x64abi.ABI, opt x64.CodegenOptions, fn ir.IRFunc) error {
	unix, sysv := abi.(*x64abi.SysVUnix)
	if !sysv || !unix.StackfulAwait || opt.Freestanding || opt.LargeCodeModel {
		return ir.RejectSynchronousAsyncFallbackV1("x64", fn)
	}
	for _, in := range fn.Instrs {
		if !in.HasAsyncSuspendPoint {
			continue
		}
		point := in.AsyncSuspendPoint
		if in.Kind != ir.IRCall || in.CABI != nil || in.SurfaceTextIntrinsicV1 != nil ||
			point.Schema != ir.IRAsyncSuspendPointSchemaV1 ||
			point.ResumeOwnerSource != ir.IRAsyncResumeOwnerSourceV1 || point.FrameStoresMemoryBinding {
			return fmt.Errorf("x64: invalid stackful await in %q at call to %q", fn.Name, in.Name)
		}
		if len(point.ReleaseBindings) != 0 || point.ResumeReacquiresMemoryBinding ||
			in.RequiresMemDomain || in.HasReleaseAuthorityV1() || in.OwnsErrorSlot {
			return fmt.Errorf("ASYNCV1001 async ownership at call to %q is not bound to a Task",
				in.Name)
		}
	}
	return nil
}

func stackfulAwaitNeedsTurn(in ir.IRInstr) bool {
	return in.HasAsyncSuspendPoint && in.Name != runtimeabi.ActorFutureWaitSymbol &&
		in.Name != runtimeabi.ActorFutureSelectSymbol
}

// The caller enters this local continuation with the callee's normal ABI.
// The scheduler saves the actor stack, then resumes it on the same worker.
// The final tail transfer leaves stack arguments and caller return storage intact.
func bindStackfulAwait(
	e *x64.Emitter, in ir.IRInstr, patches *[]x64obj.CallPatch, start int,
) error {
	if len(*patches) != start+1 {
		return fmt.Errorf("x64: await of %q did not emit one call", in.Name)
	}
	call := (*patches)[start]
	if call.Name != in.Name || call.Kind != x64obj.PatchCallRel32 {
		return fmt.Errorf("x64: await of %q did not emit a private call", in.Name)
	}
	skip := e.JmpRel32()
	if err := x64.PatchRel32(e.Buf, call.At, len(e.Buf)); err != nil {
		return err
	}

	// Keep the private actor ABI's scratch registers as well as the SysV
	// register arguments. The padding aligns the nested runtime call.
	e.PushRbx()
	e.PushR12()
	e.PushR13()
	e.PushRax()
	e.PushRdi()
	e.PushRsi()
	e.PushRdx()
	e.PushRcx()
	e.PushR8()
	e.PushR9()
	e.SubRspImm32(8)
	(*patches)[start] = x64obj.CallPatch{
		At: e.CallSymbol(), Name: runtimeabi.ActorAwaitTurnSymbol,
	}
	e.AddRspImm32(8)
	e.PopR9()
	e.PopR8()
	e.PopRcx()
	e.PopRdx()
	e.PopRsi()
	e.PopRdi()
	e.PopRax()
	e.PopR13()
	e.PopR12()
	e.PopRbx()
	call.At = e.JmpRel32()
	*patches = append(*patches, call)
	return x64.PatchRel32(e.Buf, skip, len(e.Buf))
}
