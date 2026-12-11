package lower

import (
	"testing"

	"tetra_language/compiler/ir/releasecontract"
	"tetra_language/compiler/sema/semantics"
)

func TestWebInstanceMemoryPreservesCallAuthorityGuards(t *testing.T) {
	bridge := map[string]semantics.FuncSig{
		"lib.platform.web.host.tetra_surface_web": {
			Extern: "tetra_surface_web", ParamSlots: 6, ReturnSlots: 1,
		},
	}
	memory := semantics.FuncSig{Effects: []string{"mem"}}
	privacy := semantics.FuncSig{Effects: []string{"mem", "privacy"}}
	owner := semantics.FuncSig{ReturnReleaseDescriptor: &releasecontract.ReleaseDescriptorRefV1{}}
	for _, tc := range []struct {
		name, target string
		signature    semantics.FuncSig
		program      map[string]semantics.FuncSig
		ownerABI     bool
		allowed      bool
	}{
		{"browser instance", "wasm32-web", memory, bridge, false, true},
		{"without browser host", "wasm32-web", memory, nil, false, false},
		{"WASI", "wasm32-wasi", memory, bridge, false, false},
		{"privacy", "wasm32-web", privacy, bridge, false, false},
		{"owner token", "wasm32-web", owner, bridge, true, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			abi, err := deriveProgramCallABI(
				"frame", tc.signature, nil, nil, tc.target, tc.ownerABI, tc.program,
			)
			if abi != nil || (err == nil) != tc.allowed {
				t.Fatalf("call binding=%v error=%v; allowed=%v", abi, err, tc.allowed)
			}
		})
	}
}
