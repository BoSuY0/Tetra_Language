package plir

import (
	"strings"
	"testing"
)

const rawTrySequenceSourceV1 = `
func worker() -> Int throws raw.AllocateError uses capability, mem:
    unsafe:
        let mem = core.cap_mem()
        let allocator = core.memrt_allocator(mem)
        let layout = raw.Layout{bytes: 19, alignment: 8}
        let first = try core.allocate_raw(layout, allocator, mem)
        let second = try core.allocate_raw(layout, allocator, mem)
    return 0
func main() -> Int:
    return 0
`

func rawTryProgramV1(t *testing.T, source string) (*Program, int) {
	t.Helper()
	program, err := FromCheckedProgram(checkedProgram(t, source))
	if err != nil {
		t.Fatal(err)
	}
	if err := VerifyProgram(program); err != nil {
		t.Fatal(err)
	}
	for index, fn := range program.Funcs {
		if fn.Name == "worker" {
			if !ReleaseLifecycleHasCanonicalRawTryV1(fn, program.ReleaseDescriptorPool) {
				t.Fatal("source has no canonical raw try proof")
			}
			return program, index
		}
	}
	t.Fatal("missing worker")
	return nil, 0
}

func TestRawTryReleaseV1SequentialConditionalBirthAndScopeCleanup(t *testing.T) {
	for _, returnInside := range []bool{false, true} {
		source := rawTrySequenceSourceV1
		if returnInside {
			source = strings.Replace(source, "    return 0\nfunc main", "        return 0\nfunc main", 1)
		}
		program, index := rawTryProgramV1(t, source)
		fn := program.Funcs[index]
		if fn.HasFact(FactNoHeapAllocation) {
			t.Fatal("raw allocation function falsely claims no heap allocation")
		}
		if len(fn.Blocks) != 5 || len(fn.ReleaseBindings) != 3 || len(fn.CleanupPlan) != 6 {
			t.Fatalf("incomplete exceptional graph: blocks=%d bindings=%d cleanups=%d",
				len(fn.Blocks), len(fn.ReleaseBindings), len(fn.CleanupPlan))
		}
		types := map[string]string{}
		for _, binding := range fn.ReleaseBindings {
			types[binding.ID] = binding.TypeName
		}
		// First failure: allocator. Second failure: first allocation, allocator.
		// Successful scope/return: second allocation, first allocation, allocator.
		want := []string{"raw.Allocator", "raw.Allocation", "raw.Allocator",
			"raw.Allocation", "raw.Allocation", "raw.Allocator"}
		for i, action := range fn.CleanupPlan {
			if types[action.ReleaseBindingID] != want[i] {
				t.Fatalf("cleanup %d published an inactive owner: %+v", i, action)
			}
		}
	}
}

func TestRawTryReleaseV1RetiresOwnersBeforeLaterFailure(t *testing.T) {
	for name, source := range map[string]string{
		"explicit-drop": strings.Replace(rawTrySequenceSourceV1,
			"        let second =", "        drop(first)\n        let second =", 1),
		"nested-scope": strings.Replace(rawTrySequenceSourceV1,
			"        let first =", "        unsafe:\n            let first =", 1),
	} {
		t.Run(name, func(t *testing.T) {
			program, index := rawTryProgramV1(t, source)
			fn := program.Funcs[index]
			for _, op := range fn.Ops {
				if op.CallOutcome == nil || !strings.Contains(strings.Join(op.Outputs, " "), "second") {
					continue
				}
				count := 0
				for _, action := range fn.CleanupPlan {
					if action.Source != "try@"+op.CallOutcome.TrySource {
						continue
					}
					count++
					if action.OwnerPath != "allocator" {
						t.Fatalf("later failure releases a retired owner: %+v", action)
					}
				}
				if count != 1 {
					t.Fatalf("later failure cleanup count: %d", count)
				}
			}
		})
	}
}

func TestRawTryReleaseV1KeepsUnprovedBranchQuarantined(t *testing.T) {
	source := strings.Replace(rawTrySequenceSourceV1,
		"        let second = try core.allocate_raw(layout, allocator, mem)",
		"        if true:\n            drop(first)", 1)
	program, err := FromCheckedProgram(checkedProgram(t, source))
	if err != nil {
		t.Fatal(err)
	}
	if err := VerifyProgram(program); err != nil {
		t.Fatal(err)
	}
	worker := findPLIRFunction(t, program, "worker")
	if worker.ReleaseUnsupported == nil || len(worker.ReleaseBindings) != 0 ||
		hasRawTryMetadataV1(worker) {
		t.Fatal("unproved branch obtained exceptional ownership admission")
	}
}

func TestRawTryReleaseV1RejectsForgedOutcomeAndLifetime(t *testing.T) {
	for name, mutate := range map[string]func(*Function){
		"omit-failure-cleanup": func(fn *Function) { fn.CleanupPlan = fn.CleanupPlan[1:] },
		"duplicate-failure-cleanup": func(fn *Function) {
			fn.CleanupPlan = append(fn.CleanupPlan[:1], fn.CleanupPlan...)
		},
		"failure-publishes-result": func(fn *Function) {
			fn.CleanupPlan[0].ReleaseBindingID = fn.CleanupPlan[1].ReleaseBindingID
			fn.CleanupPlan[0].ReleaseDescriptorID = fn.CleanupPlan[1].ReleaseDescriptorID
			fn.CleanupPlan[0].OwnerPath = fn.CleanupPlan[1].OwnerPath
		},
		"cleanup-order": func(fn *Function) {
			fn.CleanupPlan[1], fn.CleanupPlan[2] = fn.CleanupPlan[2], fn.CleanupPlan[1]
		},
		"no-outcome": func(fn *Function) { rawTryCallV1(t, fn).CallOutcome = nil },
		"same-outcome": func(fn *Function) {
			outcome := rawTryCallV1(t, fn).CallOutcome
			outcome.SuccessBlock = outcome.FailureBlock
		},
		"wrong-success-block": func(fn *Function) {
			outcome := rawTryCallV1(t, fn).CallOutcome
			outcome.SuccessBlock = "missing"
		},
		"wrong-try-source": func(fn *Function) {
			rawTryCallV1(t, fn).CallOutcome.TrySource = "forged"
		},
		"omit-produce": func(fn *Function) { rawTryCallV1(t, fn).ReleaseUses = nil },
		"owner-transfer": func(fn *Function) {
			rawTryCallV1(t, fn).ReleaseUses[0].Role = ReleaseUseTransfer
		},
		"wrong-call-target": func(fn *Function) { rawTryCallV1(t, fn).CallTarget = "untrusted" },
		"failure-falls-through": func(fn *Function) {
			id := rawTryCallV1(t, fn).CallOutcome.FailureBlock
			for i := range fn.Blocks {
				if fn.Blocks[i].ID == id {
					fn.Blocks[i].Exit = false
				}
			}
		},
		"failure-backedge": func(fn *Function) {
			id := rawTryCallV1(t, fn).CallOutcome.FailureBlock
			for i := range fn.Blocks {
				if fn.Blocks[i].ID == id {
					fn.Blocks[i].Succs = []string{"entry"}
				}
			}
		},
		"read-owner-after-scope": func(fn *Function) {
			for i := range fn.Ops {
				if fn.Ops[i].Kind == OpReturn {
					fn.Ops[i].Inputs = []string{fn.ReleaseBindings[0].ValueID}
				}
			}
		},
		"read-owner-field-after-scope": func(fn *Function) {
			for i := range fn.Ops {
				if fn.Ops[i].Kind == OpReturn {
					fn.Ops[i].Inputs = []string{fn.ReleaseBindings[0].ValueID + ".field + 1"}
				}
			}
		},
	} {
		t.Run(name, func(t *testing.T) {
			program, index := rawTryProgramV1(t, rawTrySequenceSourceV1)
			fn := &program.Funcs[index]
			mutate(fn)
			// Recompute outer cleanup metadata so the lifetime proof is exercised.
			for i := range fn.CleanupPlan {
				fn.CleanupPlan[i].Order = i
			}
			var err error
			fn.CleanupDigest, err = CleanupPlanDigest(fn.CleanupPlan)
			if err != nil {
				t.Fatal(err)
			}
			if ReleaseLifecycleHasCanonicalRawTryV1(*fn, program.ReleaseDescriptorPool) {
				t.Fatal("lifetime verifier accepted a forged exception path")
			}
			if err := VerifyProgram(program); err == nil {
				t.Fatal("program verifier accepted a forged exception path")
			}
		})
	}
}

func rawTryCallV1(t *testing.T, fn *Function) *Operation {
	t.Helper()
	for i := range fn.Ops {
		if fn.Ops[i].CallOutcome != nil {
			return &fn.Ops[i]
		}
	}
	t.Fatal("missing throwing call")
	return nil
}

func TestRawTryReleaseV1CannotDowngradeToUnconditionalBirth(t *testing.T) {
	program, index := rawTryProgramV1(t, rawTrySequenceSourceV1)
	fn := &program.Funcs[index]
	var ops []Operation
	var ids []string
	for _, op := range fn.Ops {
		if op.Kind == OpTryFailure || op.Kind == OpScopeExit {
			continue
		}
		op.CallOutcome = nil
		op.Block = "entry"
		ops = append(ops, op)
		ids = append(ids, op.ID)
	}
	fn.Ops = ops
	fn.Blocks = []BasicBlock{{ID: "entry", Kind: "entry", Entry: true, Exit: true, Ops: ids}}
	fn.Dominators = DominatorRows(*fn)
	// Keep only successful cleanup and rebind its source to the return, making
	// this otherwise resemble a valid straight-line produce/cleanup lifecycle.
	fn.CleanupPlan = fn.CleanupPlan[3:]
	for i := range fn.CleanupPlan {
		fn.CleanupPlan[i].Order = i
		fn.CleanupPlan[i].Source = "return@" + ops[len(ops)-1].Source
	}
	var err error
	fn.CleanupDigest, err = CleanupPlanDigest(fn.CleanupPlan)
	if err != nil {
		t.Fatal(err)
	}
	if ReleaseLifecycleIsStraightLineV1(*fn) || !ProgramHasReleaseMetadata(program) {
		t.Fatal("allocation outcome metadata can be erased to obtain a weaker proof")
	}
	if err := VerifyProgram(program); err == nil {
		t.Fatal("program accepted unconditional publication of throwing allocation results")
	}
}
