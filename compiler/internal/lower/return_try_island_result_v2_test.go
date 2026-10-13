package lower

import (
	"strings"
	"testing"
)

func TestReturnTryIslandResultV2(t *testing.T) {
	source := strings.Replace(throwingIslandResultSourceV2, "try make(fail)", "try relay(fail)", 1)
	source += `
func relay(fail: Bool) -> Box throws Int
uses alloc, islands, mem:
    unsafe:
        let guard: island = core.island_new(64)
        let heap: []u8 = core.make_u8(3)
        return try make(fail)
`
	for _, shape := range []string{"compact", "bare", "mixed", "heap", "branch", "failure-only"} {
		t.Run(shape, func(t *testing.T) {
			input := source
			switch shape {
			case "bare":
				input = strings.NewReplacer("-> Box", "-> island", "box: Box", "box: island",
					"Box(owner: core.island_new(64))", "core.island_new(64)", "box.owner", "box").Replace(input)
			case "mixed":
				input = strings.ReplaceAll(input, "    owner: island",
					"    owner: island\n    bytes: []u8\n    second: island")
				input = strings.ReplaceAll(input, "Box(owner: core.island_new(64))",
					"Box(owner: core.island_new(64), bytes: core.make_u8(3), second: core.island_new(64))")
			case "heap":
				input = strings.NewReplacer("owner: island", "owner: []u8", "core.island_new(64)",
					"core.make_u8(3)", "guard: island", "guard: []u8",
					"core.island_make_u8(box.owner, 1)", "box.owner").Replace(input)
			case "branch":
				input = strings.Replace(input, "        return try make(fail)",
					"        if fail:\n            return try make(true)\n        return try make(false)", 1)
			case "failure-only":
				input = strings.Replace(input, "        return box", "        throw 2", 1)
			}
			checked, state := aggregateDataflowCheckedStateV1(t, input, true)
			if reason := checked.FuncSigs["relay"].ReleaseLifecycleUnsupported; reason != "" {
				t.Fatalf("return try is quarantined: %s", reason)
			}
			result, err := LowerPlannedProgram(checked, state.Plan, memoryRuntimeV2LowerOptions())
			if err != nil {
				t.Fatal(err)
			}
			if err := VerifyProgram(result.Program); err != nil {
				t.Fatal(err)
			}
			if err := state.ApplyLowering(result.Program, result.Evidence); err != nil {
				t.Fatal(err)
			}
		})
	}
}
