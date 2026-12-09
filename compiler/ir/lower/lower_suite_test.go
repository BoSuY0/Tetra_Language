package lower

import (
	"testing"
	"tetra_language/compiler/ir/memorypipeline"
	"tetra_language/compiler/ir/model"
	"tetra_language/compiler/sema/semantics"
)

func lowerTestProgram(checked *semantics.CheckedProgram) (*ir.IRProgram, error) {
	return lowerTestProgramWithOptions(checked, Options{})
}

func lowerTestProgramWithOptions(
	checked *semantics.CheckedProgram,
	opt Options,
) (*ir.IRProgram, error) {
	state, err := memorypipeline.Build(
		checked,
		memorypipeline.Options{AllocPlan: allocationPlannerOptions(opt)},
	)
	if err != nil {
		return nil, err
	}
	result, err := LowerPlannedProgram(checked, state.Plan, opt)
	if err != nil {
		return nil, err
	}
	return result.Program, nil
}

func TestLowerShadowStackTokenInternalBuiltin(t *testing.T) {
	fn := lowerCallableFunc(t, `
func shadow_token() -> ptr
uses alloc, mem:
    unsafe:
        return core.__shadow_stack_token_internal(65536)

func main() -> Int:
    return 0
`, "shadow_token")
	if countInstrKind(fn, ir.IRShadowStackToken) != 1 {
		t.Fatalf("shadow token instructions = %#v", fn.Instrs)
	}
}

func TestLowerSurfaceInspectorBuildFeatureIsACompileTimeConstant(t *testing.T) {
	checked := checkCallableProgram(t, `
func inspector_feature() -> Bool:
    return core.surface_inspector_enabled()

func main() -> Int:
    return 0
`)
	for _, tc := range []struct {
		name    string
		enabled bool
		want    int32
	}{
		{name: "release", enabled: false, want: 0},
		{name: "devtools", enabled: true, want: 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			prog, err := lowerTestProgramWithOptions(
				checked,
				Options{SurfaceInspectorEnabled: tc.enabled},
			)
			if err != nil {
				t.Fatalf("Lower: %v", err)
			}
			featureFn := findIRFuncByName(t, prog.Funcs, "inspector_feature")
			if !containsConstI32(featureFn.Instrs, tc.want) {
				t.Fatalf(
					"feature instructions = %#v, want compile-time const %d",
					featureFn.Instrs,
					tc.want,
				)
			}
			if hasIRCallName(featureFn, "core.surface_inspector_enabled") ||
				hasIRCallName(featureFn, "__tetra_surface_inspector_enabled") {
				t.Fatalf("build feature lowered as runtime call: %#v", featureFn.Instrs)
			}
		})
	}
}

func TestLowerSurfaceInspectorBuildFeatureElidesDisabledBranchIR(t *testing.T) {
	checked := checkCallableProgram(t, `
func inspector_payload() -> String:
    if core.surface_inspector_enabled():
        return "inspector-only-payload"
    return "release-payload"

func main() -> Int:
    return 0
`)
	prog, err := lowerTestProgramWithOptions(checked, Options{SurfaceInspectorEnabled: false})
	if err != nil {
		t.Fatalf("Lower release feature branch: %v", err)
	}
	featureFn := findIRFuncByName(t, prog.Funcs, "inspector_payload")
	for _, instr := range featureFn.Instrs {
		if instr.Kind == ir.IRStrLit && string(instr.Str) == "inspector-only-payload" {
			t.Fatalf("release IR retained disabled Inspector payload: %#v", featureFn.Instrs)
		}
	}
}
