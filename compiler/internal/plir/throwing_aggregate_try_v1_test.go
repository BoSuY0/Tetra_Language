package plir

import (
	"strings"
	"testing"

	"tetra_language/compiler/internal/frontend"
	"tetra_language/compiler/internal/module"
	"tetra_language/compiler/internal/semantics"
)

const throwingAggregateTryPLIRSourceV1 = `enum Failure:
    case failed
struct Pair:
    first: []u8
    second: []i32
func make(fail: Bool) -> Pair throws Failure uses alloc, mem:
    let first: []u8 = core.make_u8(2)
    let second: []i32 = core.make_i32(2)
    if fail:
        throw Failure.failed
    return Pair(first: first, second: second)
func inspect(fail: Bool) -> Int throws Failure uses alloc, mem:
    let guard: []u8 = core.make_u8(3)
    let pair: Pair = try make(fail)
    return pair.first.len + pair.second.len + guard.len - 7
func main() -> Int:
    return 0
`

func TestThrowingAggregateTryMaterializesBothReleaseEdgesV1(t *testing.T) {
	program := cleanupPlanCanonicalProgram(t, throwingAggregateTryPLIRSourceV1)
	fn := findFunction(t, program, "inspect")
	if fn.ReleaseUnsupported != nil {
		t.Fatalf("try is quarantined: %#v", fn.ReleaseUnsupported)
	}
	var errorBlock, successBlock BasicBlock
	for _, block := range fn.Blocks {
		switch block.Kind {
		case "try_error":
			errorBlock = block
		case "try_success":
			successBlock = block
		}
	}
	if errorBlock.ID == "" || successBlock.ID == "" ||
		len(errorBlock.Preds) != 1 || len(successBlock.Preds) != 1 ||
		errorBlock.Preds[0] != successBlock.Preds[0] {
		t.Fatalf("try outcome blocks: error=%#v success=%#v", errorBlock, successBlock)
	}
	guardCleanup := false
	for _, action := range fn.CleanupPlan {
		if action.OwnerPath == "guard" && strings.HasPrefix(action.Source, "try_error@") &&
			action.Block == errorBlock.ID {
			guardCleanup = true
		}
		if strings.HasPrefix(action.OwnerPath, "pair.") && action.Block == errorBlock.ID {
			t.Fatalf("failed call has a result owner: %#v", action)
		}
	}
	if !guardCleanup {
		t.Fatalf("preexisting owner has no propagation cleanup: %#v", fn.CleanupPlan)
	}
}

func TestThrowingAggregateTryRejectsMissingResultDescriptorV1(t *testing.T) {
	file, err := frontend.ParseFile(
		[]byte(throwingAggregateTryPLIRSourceV1), "try_descriptor.tetra",
	)
	if err != nil {
		t.Fatal(err)
	}
	world := &module.World{
		EntryModule: file.Module,
		Files:       []*frontend.FileAST{file},
		ByModule:    map[string]*frontend.FileAST{file.Module: file},
	}
	checked, err := semantics.CheckWorldOpt(world, semantics.CheckOptions{
		RequireMain: true, CanonicalAggregateReleaseV1: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	sig := checked.FuncSigs["make"]
	if sig.ReturnReleaseDescriptor == nil {
		t.Fatal("fixture has no authenticated result descriptor")
	}
	sig.ReturnReleaseDescriptor = nil
	checked.FuncSigs["make"] = sig
	_, err = FromCheckedProgram(checked)
	if err == nil || !strings.Contains(
		err.Error(), "throwing aggregate try lacks authenticated result descriptor",
	) {
		t.Fatalf("FromCheckedProgram = %v, want missing descriptor refusal", err)
	}
}

func TestThrowingAggregateTryRejectsForgedOutcomeEdgesV1(t *testing.T) {
	program := cleanupPlanCanonicalProgram(t, throwingAggregateTryPLIRSourceV1)
	baseline := findFunction(t, program, "inspect")
	descriptors := releaseDescriptorsInPool(program.ReleaseDescriptorPool)
	for _, test := range []struct {
		name   string
		mutate func(*testing.T, *Function)
	}{
		{
			name: "erased success edge",
			mutate: func(t *testing.T, fn *Function) {
				call, _, success := tryOutcomeBlocksV1(t, fn)
				fn.Blocks[call].Succs = []string{fn.Blocks[call].Succs[0]}
				fn.Blocks[success].Preds = nil
			},
		},
		{
			name: "duplicated error edge",
			mutate: func(t *testing.T, fn *Function) {
				call, failure, _ := tryOutcomeBlocksV1(t, fn)
				fn.Blocks[call].Succs = append(fn.Blocks[call].Succs, fn.Blocks[failure].ID)
			},
		},
		{
			name: "retargeted error edge",
			mutate: func(t *testing.T, fn *Function) {
				call, failure, success := tryOutcomeBlocksV1(t, fn)
				fn.Blocks[call].Succs[0] = fn.Blocks[success].ID
				fn.Blocks[failure].Preds = nil
			},
		},
		{
			name: "forged result birth on error",
			mutate: func(t *testing.T, fn *Function) {
				call, failure, _ := tryOutcomeBlocksV1(t, fn)
				callID := fn.Blocks[call].Ops[len(fn.Blocks[call].Ops)-1]
				throwID := fn.Blocks[failure].Ops[0]
				var birth ReleaseUseV1
				for _, op := range fn.Ops {
					if op.ID != callID {
						continue
					}
					for _, use := range op.ReleaseUses {
						if use.Role == ReleaseUseProduce {
							birth = use
						}
					}
				}
				if birth.BindingID == "" {
					t.Fatal("call has no result birth")
				}
				for index := range fn.Ops {
					if fn.Ops[index].ID == throwID {
						fn.Ops[index].ReleaseUses = append(fn.Ops[index].ReleaseUses, birth)
					}
				}
			},
		},
		{
			name: "error path reads success result",
			mutate: func(t *testing.T, fn *Function) {
				_, failure, _ := tryOutcomeBlocksV1(t, fn)
				throwID := fn.Blocks[failure].Ops[0]
				for index := range fn.Ops {
					if fn.Ops[index].ID == throwID {
						fn.Ops[index].Inputs = append(fn.Ops[index].Inputs, "pair.first")
					}
				}
			},
		},
		{
			name: "missing preexisting owner cleanup on error",
			mutate: func(t *testing.T, fn *Function) {
				kept := make([]CleanupAction, 0, len(fn.CleanupPlan))
				for _, action := range fn.CleanupPlan {
					if action.OwnerPath != "guard" ||
						!strings.HasPrefix(action.Source, "try_error@") {
						kept = append(kept, action)
					}
				}
				if len(kept) == len(fn.CleanupPlan) {
					t.Fatal("no guard cleanup to remove")
				}
				fn.CleanupPlan = kept
			},
		},
		{
			name: "nonthrowing call cannot own try edges",
			mutate: func(t *testing.T, fn *Function) {
				call, _, _ := tryOutcomeBlocksV1(t, fn)
				callID := fn.Blocks[call].Ops[len(fn.Blocks[call].Ops)-1]
				for index := range fn.Ops {
					if fn.Ops[index].ID == callID {
						fn.Ops[index].CallNoUnwind = true
					}
				}
			},
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			fn := baseline
			fn.Blocks = append([]BasicBlock(nil), baseline.Blocks...)
			for index := range fn.Blocks {
				fn.Blocks[index].Preds = append([]string(nil), baseline.Blocks[index].Preds...)
				fn.Blocks[index].Succs = append([]string(nil), baseline.Blocks[index].Succs...)
				fn.Blocks[index].Ops = append([]string(nil), baseline.Blocks[index].Ops...)
			}
			fn.Ops = append([]Operation(nil), baseline.Ops...)
			fn.CleanupPlan = append([]CleanupAction(nil), baseline.CleanupPlan...)
			for index := range fn.Ops {
				fn.Ops[index].ReleaseUses = append(
					[]ReleaseUseV1(nil), baseline.Ops[index].ReleaseUses...,
				)
			}
			test.mutate(t, &fn)
			if err := verifyCanonicalReleaseLifecycleWithDescriptorsV1(
				fn, descriptors,
			); err == nil {
				t.Fatal("forged try CFG passed release verification")
			}
		})
	}
}

func tryOutcomeBlocksV1(t *testing.T, fn *Function) (int, int, int) {
	t.Helper()
	call, failure, success := -1, -1, -1
	for index, block := range fn.Blocks {
		switch block.Kind {
		case "try_error":
			failure = index
		case "try_success":
			success = index
		}
	}
	if failure < 0 || success < 0 || len(fn.Blocks[failure].Preds) != 1 {
		t.Fatal("missing try outcome blocks")
	}
	for index, block := range fn.Blocks {
		if block.ID == fn.Blocks[failure].Preds[0] {
			call = index
		}
	}
	if call < 0 {
		t.Fatal("missing try call block")
	}
	return call, failure, success
}
