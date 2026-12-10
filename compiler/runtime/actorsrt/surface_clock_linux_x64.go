package actorsrt

import (
	"tetra_language/compiler/codegen/backend/x64"
	"tetra_language/compiler/ir/format/tobj"
	"tetra_language/compiler/runtime/runtimeabi"
)

// BuildLinuxX64SurfaceClock supplies the monotonic clock without starting a scheduler.
func BuildLinuxX64SurfaceClock() (*tobj.Object, error) {
	const target = "linux-x64"
	var e x64.Emitter
	if err := emitSurfaceMonotonicNowMS(&e); err != nil {
		return nil, err
	}
	profile, err := tobj.NewObjectRequirementProfileV1(target, 0)
	if err != nil {
		return nil, err
	}
	return &tobj.Object{
		Target: target,
		Module: "__surface_clock",
		Code:   e.Buf,
		Symbols: []tobj.Symbol{{
			Name:         runtimeabi.SurfaceNowMSSymbol,
			Section:      tobj.SymbolSectionCodeV1,
			HasSignature: true,
			ReturnSlots:  1,
		}},
		RequirementProfile: &profile,
	}, nil
}
