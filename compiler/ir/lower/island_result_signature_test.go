package lower

import (
	"strings"
	"testing"
)

func TestAlwaysThrowingIslandResultV2(t *testing.T) {
	source := strings.Replace(throwingIslandResultSourceV2,
		"        let box: Box = Box(owner: core.island_new(64))\n"+
			"        if fail:\n            throw 1\n        return box",
		"        throw 1", 1)
	checked, state := aggregateDataflowCheckedStateV1(t, source, true)
	result, err := LowerPlannedProgram(checked, state.Plan, memoryRuntimeV2LowerOptions())
	if err != nil {
		t.Fatal(err)
	}
	if err := state.ApplyLowering(result.Program, result.Evidence); err != nil {
		t.Fatal(err)
	}
}
