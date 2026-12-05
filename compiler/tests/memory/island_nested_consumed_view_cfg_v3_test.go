package memory_test

import (
	"fmt"
	"runtime"
	"testing"

	"tetra_language/compiler/internal/frontend"
	"tetra_language/compiler/internal/lower"
	"tetra_language/compiler/internal/memorypipeline"
	"tetra_language/compiler/internal/module"
	"tetra_language/compiler/internal/semantics"
)

// The checked callee creates two distinct views and reads the second view's
// written byte. Its four terminal routes are held-normal, held-throw, empty,
// and absent. Release mode's 1.5 GB owner exceeds the 4 GB live charge on a
// later call if either held route fails to release its consumed Island.
func TestIslandNestedConsumedViewCFGV3Native(t *testing.T) {
	t.Parallel()
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("linux/amd64 only")
	}
	for _, tc := range []struct{ name, cases string }{
		{"empty-first", "    case empty\n    case held(island, []u8)\n"},
		{"held-first", "    case held(island, []u8)\n    case empty\n"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			source := guardedConsumedViewNativeSourceV3(tc.cases)
			for _, debug := range []bool{false, true} {
				for _, optimize := range []bool{false, true} {
					t.Run(fmt.Sprintf("debug_%t/optimize_%t", debug, optimize),
						func(t *testing.T) {
							runNestedConsumedParamNativeV2(t, source, debug, optimize)
						})
				}
			}
		})
	}
}

func TestIslandNestedConsumedViewCFGV3CheckedSource(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct{ name, cases string }{
		{"empty-first", "    case empty\n    case held(island, []u8)\n"},
		{"held-first", "    case held(island, []u8)\n    case empty\n"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			file, err := frontend.ParseFile(
				[]byte(guardedConsumedViewNativeSourceV3(tc.cases)),
				"guarded-view-native-v3.tetra")
			if err != nil {
				t.Fatal(err)
			}
			world := &module.World{EntryModule: file.Module,
				Files:    []*frontend.FileAST{file},
				ByModule: map[string]*frontend.FileAST{file.Module: file}}
			checked, err := semantics.CheckWorldOpt(world, semantics.CheckOptions{
				RequireMain: true, CanonicalAggregateReleaseV1: true,
			})
			if err != nil {
				t.Fatal(err)
			}
			state, err := memorypipeline.Build(checked,
				memorypipeline.Options{Target: "linux-x64"})
			if err != nil {
				t.Fatal(err)
			}
			result, err := lower.LowerPlannedProgram(checked, state.Plan,
				lower.Options{Target: "linux-x64", CanonicalReleaseLowering: true,
					PhysicalOwnerTokenABI: true})
			if err != nil {
				for _, fn := range state.Plan.Functions {
					if fn.ReleaseUnsupported != nil {
						t.Logf("unsupported %s: %+v", fn.Name, *fn.ReleaseUnsupported)
					}
				}
				t.Fatal(err)
			}
			if len(state.Plan.GuardedConsumeViewCFGV3) != 1 ||
				len(result.Evidence.GuardedConsumeViewPhysicalV3) != 1 {
				t.Fatalf("native source checked/physical V3 rows=%d/%d",
					len(state.Plan.GuardedConsumeViewCFGV3),
					len(result.Evidence.GuardedConsumeViewPhysicalV3))
			}
			if err := state.ApplyLowering(result.Program, result.Evidence); err != nil {
				t.Fatalf("native source pre-output V3 proof: %v", err)
			}
		})
	}
}

func guardedConsumedViewNativeSourceV3(cases string) string {
	return `enum Inner:
` + cases + `enum Failure:
    case bad
func take(value: consume Inner?, fail: bool) -> Int throws Failure
uses alloc, islands, mem:
    unsafe:
        if let inner = value:
            match inner:
            case Inner.held(owner, heap):
                var first: []u8 = core.island_make_u8(owner, 1)
                var second: []u8 = core.island_make_u8(owner, 1)
                first[0] = 3
                second[0] = 4
                if fail:
                    throw Failure.bad
                return second[0]
            case Inner.empty:
                return 0
        return 0
func held(fail: bool) -> Int throws Failure
uses alloc, islands, mem:
    unsafe:
        let value: Inner? = Inner.held(core.island_new(1500000000), core.make_u8(3))
        let result: Int = try take(value, fail)
        return result
func absent() -> Int throws Failure
uses alloc, islands, mem:
    unsafe:
        let value: Inner? = none
        let result: Int = try take(value, false)
        return result
func empty() -> Int throws Failure
uses alloc, islands, mem:
    unsafe:
        let value: Inner? = Inner.empty
        let result: Int = try take(value, false)
        return result
func main() -> Int
uses alloc, islands, mem:
    var index: Int = 0
    while index < 6:
        let normal: Int = catch held(false):
            case Failure.bad:
                99
        if normal != 4:
            return 1
        let failure: Int = catch held(true):
            case Failure.bad:
                11
        if failure != 11:
            return 2
        let absentResult: Int = catch absent():
            case Failure.bad:
                99
        if absentResult != 0:
            return 3
        let emptyResult: Int = catch empty():
            case Failure.bad:
                99
        if emptyResult != 0:
            return 4
        index = index + 1
    return 0
`
}
