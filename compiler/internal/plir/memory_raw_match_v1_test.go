package plir

import (
	"strings"
	"testing"

	"tetra_language/compiler/internal/frontend"
	"tetra_language/compiler/internal/semantics"
)

const rawMatchSourceV1 = `
func worker() -> Int throws raw.AllocateError uses capability, mem:
    unsafe:
        let mem = core.cap_mem()
        let allocator = core.memrt_allocator(mem)
        let layout = raw.Layout{bytes: 19, alignment: 8}
        let allocation = try core.allocate_raw(layout, allocator, mem)
        let result = core.free_raw(allocation, mem)
        match result:
            case raw.FreeResult.freed:
                return 0
            case raw.FreeResult.rejected(returned, error):
                let retry = core.free_raw(returned, mem)
                match retry:
                    case raw.FreeResult.freed:
                        return 0
                    case raw.FreeResult.rejected(returned_again, error_again):
                        drop(returned_again)
                        return 0
func main() -> Int:
    return 0
`

func TestRawMatchV1NestedRetryHasPathLocalOwners(t *testing.T) {
	program, index := rawTryProgramV1(t, rawMatchSourceV1)
	fn := program.Funcs[index]
	matches := 0
	for _, op := range fn.Ops {
		if op.Kind == OpRawMatch {
			matches++
		}
	}
	if matches != 2 || len(fn.ReleaseBindings) != 6 || len(fn.CleanupPlan) != 4 {
		t.Fatalf("incomplete retry lifecycle: matches=%d bindings=%d cleanup=%d",
			matches, len(fn.ReleaseBindings), len(fn.CleanupPlan))
	}
	for _, action := range fn.CleanupPlan {
		if action.OwnerPath != "allocator" {
			t.Fatalf("matched or consumed owner reached cleanup: %+v", action)
		}
	}
}

func TestRawMatchV1SourceShapeRequiresTerminalExhaustiveCases(t *testing.T) {
	for _, mutation := range []string{
		"guard", "default", "missing-case", "nonterminal", "payload-width",
	} {
		t.Run(mutation, func(t *testing.T) {
			checked := checkedProgram(t, rawMatchSourceV1)
			for _, fn := range checked.Funcs {
				if fn.Name != "worker" {
					continue
				}
				body := fn.Decl.Body[0].(*frontend.UnsafeStmt).Body
				stmt := body[len(body)-1].(*frontend.MatchStmt)
				switch mutation {
				case "guard":
					stmt.Cases[0].Guard = &frontend.BoolLitExpr{Value: true}
				case "default":
					stmt.Cases[0].Default = true
				case "missing-case":
					stmt.Cases = stmt.Cases[:1]
				case "nonterminal":
					stmt.Cases[0].Body = nil
				case "payload-width":
					stmt.Cases[1].Pattern.(*frontend.EnumCasePatternExpr).PayloadSlots[0] = 4
				}
				if semantics.HasCanonicalRawTryReleaseV1(fn.Decl, checked.FuncSigs[fn.Name]) {
					t.Fatal("unproved source branch obtained raw lifecycle admission")
				}
				return
			}
			t.Fatal("missing worker")
		})
	}
}

func TestRawMatchV1CleanupOnRejectedFailureAndSiblingPaths(t *testing.T) {
	for _, explicit := range []bool{false, true} {
		source := strings.Replace(rawMatchSourceV1, "                let retry =",
			"                let second = try core.allocate_raw(layout, allocator, mem)\n"+
				"                let retry =", 1)
		if explicit {
			source = strings.Replace(source, "                return 0",
				"                drop(allocator)\n                return 0", 1)
		}
		program, index := rawTryProgramV1(t, source)
		fn := program.Funcs[index]
		found := false
		for _, op := range fn.Ops {
			if op.CallOutcome == nil || len(op.Outputs) != 1 || op.Outputs[0] != "local:second" {
				continue
			}
			found = true
			var cleanup []string
			for _, action := range fn.CleanupPlan {
				if action.Source == "try@"+op.CallOutcome.TrySource {
					cleanup = append(cleanup, action.OwnerPath)
				}
			}
			if strings.Join(cleanup, ",") != "returned,allocator" {
				t.Fatalf("rejected failure lost its payload or inherited owner: %v", cleanup)
			}
		}
		if !found {
			t.Fatal("missing rejected allocation attempt")
		}
	}
}

func TestRawMatchV1RejectsForgedConditionalOwnership(t *testing.T) {
	for _, mutation := range []string{"no-consume", "no-produce", "duplicate-consume",
		"duplicate-produce", "wrong-parent", "wrong-output", "wrong-error", "owner-as-error",
		"wrong-descriptor", "no-metadata", "wrong-kind", "call-metadata", "same-edge", "swapped-edges",
		"missing-edge", "extra-predecessor",
		"parent-after-match", "payload-on-freed", "omit-payload-drop", "omit-allocator-cleanup"} {
		t.Run(mutation, func(t *testing.T) {
			program, index := rawTryProgramV1(t, rawMatchSourceV1)
			fn := &program.Funcs[index]
			var match *Operation
			for i := range fn.Ops {
				if fn.Ops[i].Kind == OpRawMatch {
					match = &fn.Ops[i]
					break
				}
			}
			if match == nil {
				t.Fatal("missing raw match")
			}
			switch mutation {
			case "no-consume":
				match.ReleaseUses = match.ReleaseUses[1:]
			case "no-produce":
				match.ReleaseUses = match.ReleaseUses[:1]
			case "duplicate-consume":
				match.ReleaseUses = append(match.ReleaseUses, match.ReleaseUses[0])
			case "duplicate-produce":
				match.ReleaseUses = append(match.ReleaseUses, match.ReleaseUses[1])
			case "wrong-parent":
				match.Inputs[0] = "allocation"
			case "wrong-output":
				match.Outputs[0] = "local:returned_again"
			case "wrong-error":
				match.Outputs[1] = "local:mem"
			case "owner-as-error":
				match.Outputs[1] = match.Outputs[0]
			case "wrong-descriptor":
				match.ReleaseUses[1].DescriptorID = match.ReleaseUses[0].DescriptorID
			case "no-metadata":
				match.RawMatch = nil
			case "wrong-kind":
				match.Kind = OpAssign
			case "call-metadata":
				match.CallTarget = "core.free_raw"
			case "same-edge":
				match.RawMatch.FreedBlock = match.RawMatch.RejectedBlock
			case "swapped-edges":
				match.RawMatch.FreedBlock, match.RawMatch.RejectedBlock =
					match.RawMatch.RejectedBlock, match.RawMatch.FreedBlock
			case "missing-edge":
				match.RawMatch.RejectedBlock = "missing"
			case "extra-predecessor":
				for i := range fn.Blocks {
					if fn.Blocks[i].ID == match.RawMatch.RejectedBlock {
						fn.Blocks[i].Preds = append(fn.Blocks[i].Preds, match.RawMatch.FreedBlock)
					}
				}
			case "parent-after-match", "payload-on-freed":
				for i := range fn.Ops {
					if fn.Ops[i].Block == match.RawMatch.FreedBlock && fn.Ops[i].Kind == OpReturn {
						value := match.Inputs[0]
						if mutation == "payload-on-freed" {
							value = match.Outputs[0]
						}
						fn.Ops[i].Inputs = []string{value}
					}
				}
			case "omit-payload-drop":
				for i := range fn.Ops {
					if fn.Ops[i].Kind == OpRelease {
						fn.Ops[i].Kind, fn.Ops[i].Inputs, fn.Ops[i].ReleaseUses = OpAssign, nil, nil
					}
				}
			case "omit-allocator-cleanup":
				fn.CleanupPlan = fn.CleanupPlan[:len(fn.CleanupPlan)-1]
			}
			var err error
			fn.CleanupDigest, err = CleanupPlanDigest(fn.CleanupPlan)
			if err != nil {
				t.Fatal(err)
			}
			if verifyCanonicalRawTryReleaseV1(*fn, program.ReleaseDescriptorPool) == nil {
				t.Fatal("forged conditional ownership passed independent proof")
			}
			if err := VerifyProgram(program); err == nil {
				t.Fatal("forged conditional ownership passed program validation")
			}
		})
	}
}
