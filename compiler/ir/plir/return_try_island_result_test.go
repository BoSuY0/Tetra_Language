package plir

import (
	"strings"
	"testing"
)

func TestReturnTryIslandReleaseEdgesV2(t *testing.T) {
	source := strings.Replace(throwingIslandTryPLIRSourceV2,
		"func inspect(fail: Bool) -> Int", "func inspect(fail: Bool) -> Box", 1)
	source = strings.Replace(source,
		"        let box: Box = try make(fail)\n"+
			"        let bytes: []u8 = core.island_make_u8(box.owner, 1)\n        return bytes[0]",
		"        return try make(fail)", 1)
	for _, mutation := range []string{
		"none", "missing-transfer", "error-birth", "error-read", "error-cleanup", "success-cleanup",
	} {
		t.Run(mutation, func(t *testing.T) {
			program := cleanupPlanCanonicalProgram(t, source)
			fn := findFunction(t, program, "inspect")
			if fn.ReleaseUnsupported != nil {
				t.Fatalf("return try is quarantined: %+v", fn.ReleaseUnsupported)
			}
			call, failure, _ := tryOutcomeBlocksV1(t, &fn)
			callID := fn.Blocks[call].Ops[len(fn.Blocks[call].Ops)-1]
			var birth ReleaseUseV1
			for _, op := range fn.Ops {
				if op.ID == callID {
					for _, use := range op.ReleaseUses {
						if use.Role == ReleaseUseProduce {
							birth = use
						}
					}
				}
			}
			if birth.BindingID == "" {
				t.Fatal("return try has no success result birth")
			}
			transfers := 0
			returnSource := ""
			for index := range fn.Ops {
				op := &fn.Ops[index]
				if op.Kind == OpReturn {
					returnSource = op.Source
					for _, use := range op.ReleaseUses {
						if use.Role == ReleaseUseTransfer && use.BindingID == birth.BindingID {
							transfers++
						}
					}
					if mutation == "missing-transfer" {
						op.ReleaseUses = nil
					}
				}
				if op.Kind == OpThrow && op.Block == fn.Blocks[failure].ID {
					if mutation == "error-birth" {
						op.ReleaseUses = append(op.ReleaseUses, birth)
					}
					if mutation == "error-read" {
						op.Inputs = append(op.Inputs, "$return.owner")
					}
				}
			}
			if transfers != 1 {
				t.Fatalf("success result transfers = %d, want 1", transfers)
			}
			for _, edge := range []struct {
				name, source string
			}{{"error-cleanup", ""}, {"success-cleanup", "return@" + returnSource}} {
				found := false
				for index, action := range fn.CleanupPlan {
					matches := action.Block == fn.Blocks[failure].ID
					if edge.source != "" {
						matches = action.Source == edge.source
					}
					if action.OwnerPath != "guard" || !matches {
						continue
					}
					found = true
					if mutation == edge.name {
						fn.CleanupPlan = append(fn.CleanupPlan[:index], fn.CleanupPlan[index+1:]...)
					}
					break
				}
				if !found {
					t.Fatalf("missing %s", edge.name)
				}
			}
			err := verifyCanonicalReleaseLifecycleWithDescriptorsV1(fn,
				releaseDescriptorsInPool(program.ReleaseDescriptorPool))
			if mutation == "none" && err != nil || mutation != "none" && err == nil {
				t.Fatalf("return try release verification: %v", err)
			}
		})
	}
}
