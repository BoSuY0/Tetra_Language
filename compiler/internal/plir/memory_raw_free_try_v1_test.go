package plir

import (
	"strings"
	"testing"
)

func rawFreeTrySourceV1(drop bool) string {
	freed := "        let result = core.free_raw(first, mem)\n"
	if drop {
		freed += "        drop(result)\n"
	}
	return strings.Replace(rawTrySequenceSourceV1, "        let second =",
		freed+"        let second =", 1)
}

func TestRawFreeTryV1RetainsConditionalWrapperOnLaterFailure(t *testing.T) {
	for _, drop := range []bool{false, true} {
		program, index := rawTryProgramV1(t, rawFreeTrySourceV1(drop))
		fn := program.Funcs[index]
		for _, op := range fn.Ops {
			if op.CallOutcome == nil || !strings.Contains(strings.Join(op.Outputs, " "), "second") {
				continue
			}
			var got []string
			for _, action := range fn.CleanupPlan {
				if action.Source == "try@"+op.CallOutcome.TrySource {
					got = append(got, action.OwnerPath)
				}
			}
			want := "result,allocator"
			if drop {
				want = "allocator"
			}
			if strings.Join(got, ",") != want {
				t.Fatalf("later failure cleanup=%v, want %s", got, want)
			}
		}
	}
}

func TestRawFreeTryV1RejectsForgedConsumeAndWrapper(t *testing.T) {
	for _, mutation := range []string{"no-consume", "duplicate-consume", "no-produce",
		"wrong-input", "owner-as-capability", "wrong-dispatch", "wrong-call", "wrong-type",
		"wrong-descriptor", "allocation-after-free", "wrapper-escape", "missing-cleanup"} {
		t.Run(mutation, func(t *testing.T) {
			program, index := rawTryProgramV1(t, rawFreeTrySourceV1(false))
			fn := &program.Funcs[index]
			var free *Operation
			for i := range fn.Ops {
				if fn.Ops[i].Kind == OpCall && fn.Ops[i].CallTarget == "core.free_raw" {
					free = &fn.Ops[i]
				}
			}
			if free == nil || len(free.ReleaseUses) != 2 {
				t.Fatal("missing free lifecycle")
			}
			consume, produce := -1, -1
			for i, use := range free.ReleaseUses {
				if use.Role == ReleaseUseConsume {
					consume = i
				} else if use.Role == ReleaseUseProduce {
					produce = i
				}
			}
			if consume < 0 || produce < 0 {
				t.Fatal("missing free input or output authority")
			}
			switch mutation {
			case "no-consume":
				free.ReleaseUses = append(free.ReleaseUses[:consume], free.ReleaseUses[consume+1:]...)
			case "duplicate-consume":
				free.ReleaseUses = append(free.ReleaseUses, free.ReleaseUses[consume])
			case "no-produce":
				free.ReleaseUses = append(free.ReleaseUses[:produce], free.ReleaseUses[produce+1:]...)
			case "wrong-input":
				free.Inputs[0] = "second"
			case "owner-as-capability":
				free.Inputs[1] = free.Inputs[0]
			case "wrong-dispatch":
				free.CallDispatch = CallDispatchExternal
			case "wrong-call":
				free.CallTarget = "foreign_free"
			case "wrong-type":
				for i := range fn.ReleaseBindings {
					if fn.ReleaseBindings[i].ID == free.ReleaseUses[produce].BindingID {
						fn.ReleaseBindings[i].TypeName = "raw.Allocation"
					}
				}
			case "wrong-descriptor":
				free.ReleaseUses[produce].DescriptorID = free.ReleaseUses[consume].DescriptorID
			case "allocation-after-free", "wrapper-escape":
				for i := range fn.Ops {
					if fn.Ops[i].Kind == OpReturn {
						value := "first"
						if mutation == "wrapper-escape" {
							value = "result"
						}
						fn.Ops[i].Inputs = []string{value}
					}
				}
			case "missing-cleanup":
				for i, action := range fn.CleanupPlan {
					if action.OwnerPath == "result" {
						fn.CleanupPlan = append(fn.CleanupPlan[:i], fn.CleanupPlan[i+1:]...)
						for j := range fn.CleanupPlan {
							fn.CleanupPlan[j].Order = j
						}
						break
					}
				}
			}
			if err := verifyCanonicalRawTryReleaseV1(*fn, program.ReleaseDescriptorPool); err == nil {
				t.Fatal("forged free lifecycle passed the independent ownership proof")
			}
			if err := VerifyProgram(program); err == nil {
				t.Fatal("forged free lifecycle passed program validation")
			}
		})
	}
}
