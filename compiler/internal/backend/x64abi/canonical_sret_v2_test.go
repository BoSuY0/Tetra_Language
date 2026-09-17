package x64abi

import (
	"testing"

	"tetra_language/compiler/internal/backend/x64"
	"tetra_language/compiler/internal/backend/x64obj"
	"tetra_language/compiler/internal/ir"
)

func TestCanonicalSRetRejectsInvalidSlotsAndPlatformsBeforeEmission(t *testing.T) {
	for _, tc := range []struct {
		name            string
		abi             ABI
		params, results int
	}{
		{"register-return", LinuxSysV(), 0, 10},
		{"negative", LinuxSysV(), -1, 11},
		{"large-result", LinuxSysV(), 0, 65536},
		{"large-total", LinuxSysV(), 65525, 11},
		{"mac", MacSysV(), 0, 11},
		{"x32", LinuxX32SysV(), 0, 11},
		{"windows", NewWin64(), 0, 11},
	} {
		t.Run(tc.name, func(t *testing.T) {
			e := &x64.Emitter{}
			depth := 65536
			var patches []x64obj.CallPatch
			err := tc.abi.EmitCall(e, ir.IRInstr{Kind: ir.IRCall, Name: "invalid",
				ArgSlots: tc.params, RetSlots: tc.results, UsesCanonicalSRetV2: true}, &depth, &patches)
			if err == nil || len(e.Buf) != 0 || len(patches) != 0 || depth != 65536 {
				t.Fatalf("invalid SRet mutated emission: depth=%d error=%v", depth, err)
			}
		})
	}
}
