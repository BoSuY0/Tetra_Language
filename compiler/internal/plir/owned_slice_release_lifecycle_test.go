package plir

import (
	"strings"
	"testing"

	"tetra_language/compiler/internal/frontend"
	"tetra_language/compiler/internal/releasecontract"
	"tetra_language/compiler/internal/semantics"
)

func TestOwnedSliceAllocationLifecycleUsesExactAllocationTokens(t *testing.T) {
	prog := releaseLifecycleProgram(t, `
func origin() -> []u8
uses alloc, mem:
    let value: []u8 = core.make_u8(4)
    return value

func relay(value: consume []u8) -> []u8:
    return value

func sink(value: consume []u8) -> Int:
    drop(value)
    return 0

func copy_words(source: borrow []u16) -> Int
uses alloc, mem:
    let copied: []u16 = core.slice_copy_u16(source)
    drop(copied)
    return 0

func main() -> Int
uses alloc, mem:
    let born: []u8 = origin()
    let moved: []u8 = relay(born)
    return sink(moved)
`)

	origin := findPLIRFunction(t, prog, "origin")
	originBinding := releaseBindingForValue(t, origin, valueID(ValueAllocIntent, "value"))
	requireAllocationIntentToken(t, originBinding, valueID(ValueAllocIntent, "value"))
	requireReleaseRoleForBinding(t, origin, originBinding.ID, ReleaseUseProduce)
	requireReleaseRoleForBinding(t, origin, originBinding.ID, ReleaseUseTransfer)

	copyWords := findPLIRFunction(t, prog, "copy_words")
	copyBinding := releaseBindingForValue(
		t,
		copyWords,
		valueID(ValueAllocIntent, "copied"),
	)
	requireAllocationIntentToken(
		t,
		copyBinding,
		valueID(ValueAllocIntent, "copied"),
	)
	requireReleaseRoleForBinding(t, copyWords, copyBinding.ID, ReleaseUseDrop)

	for _, name := range []string{"relay", "sink", "copy_words"} {
		fn := findPLIRFunction(t, prog, name)
		if fn.ReleaseUnsupported != nil {
			t.Fatalf(
				"%s exact slice release marker = %#v, want canonical lifecycle",
				name,
				fn.ReleaseUnsupported,
			)
		}
	}

	mainFn := findPLIRFunction(t, prog, "main")
	born := releaseBindingForValue(t, mainFn, valueID(ValueLocal, "born"))
	if len(born.Tokens) != 1 ||
		born.Tokens[0].Allocation.Kind != releasecontract.ReleaseAllocationInherited ||
		born.Tokens[0].Allocation.AllocationValueID != "" {
		t.Fatalf("user-call owned return token = %#v, want inherited", born.Tokens)
	}
	if err := VerifyProgram(prog); err != nil {
		t.Fatalf("VerifyProgram: %v", err)
	}
}

func TestOwnedSliceLocalMovePreservesExactAllocationRef(t *testing.T) {
	prog := releaseLifecycleProgram(t, `
func main() -> Int
uses alloc, mem:
    let first: []i32 = core.make_i32(4)
    let moved: []i32 = first
    drop(moved)
    return 0
`)
	fn := findPLIRFunction(t, prog, "main")
	first := releaseBindingForValue(t, fn, valueID(ValueAllocIntent, "first"))
	moved := releaseBindingForValue(t, fn, valueID(ValueLocal, "moved"))
	requireAllocationIntentToken(t, first, valueID(ValueAllocIntent, "first"))
	requireAllocationIntentToken(t, moved, valueID(ValueAllocIntent, "first"))
	requireReleaseRoleForBinding(t, fn, first.ID, ReleaseUseTransfer)
	requireReleaseRoleForBinding(t, fn, moved.ID, ReleaseUseDrop)
	if err := VerifyProgram(prog); err != nil {
		t.Fatalf("VerifyProgram: %v", err)
	}
}

func TestOwnedSliceOverwriteEvaluatesThenDropsThenInstalls(t *testing.T) {
	prog := releaseLifecycleProgram(t, `
func main() -> Int
uses alloc, mem:
    var value: []u8 = core.make_u8(1)
    value = core.make_u8(2)
    drop(value)
    return 0
`)
	fn := findPLIRFunction(t, prog, "main")
	if len(fn.ReleaseBindings) != 3 {
		t.Fatalf("overwrite bindings = %#v, want old/temp/installed", fn.ReleaseBindings)
	}
	secondAllocation := -1
	overwriteDrop := -1
	install := -1
	for index, op := range fn.Ops {
		switch {
		case op.Kind == OpAllocIntent && strings.Contains(op.Outputs[0], "$overwrite"):
			secondAllocation = index
		case op.Kind == OpRelease && strings.Contains(op.Note, "overwrite drops"):
			overwriteDrop = index
		case op.Kind == OpAssign && strings.Contains(op.Inputs[0], "$overwrite"):
			install = index
		}
	}
	if secondAllocation < 0 || overwriteDrop <= secondAllocation || install <= overwriteDrop {
		t.Fatalf(
			"overwrite operation order allocation/drop/install = %d/%d/%d: %#v",
			secondAllocation,
			overwriteDrop,
			install,
			fn.Ops,
		)
	}
	if err := VerifyProgram(prog); err != nil {
		t.Fatalf("VerifyProgram: %v", err)
	}
}

func TestOwnedSliceIdentifierOverwriteMovesNewGenerationAfterOldDrop(t *testing.T) {
	prog := releaseLifecycleProgram(t, `
func main() -> Int
uses alloc, mem:
    var target: []u8 = core.make_u8(1)
    let source: []u8 = core.make_u8(2)
    target = source
    drop(target)
    return 0
`)
	fn := findPLIRFunction(t, prog, "main")
	source := releaseBindingForValue(t, fn, valueID(ValueAllocIntent, "source"))
	targets := releaseBindingsForValue(fn, valueID(ValueLocal, "target"))
	if len(targets) != 1 {
		t.Fatalf("installed target bindings = %#v, want one moved generation", targets)
	}
	requireAllocationIntentToken(t, targets[0], source.Tokens[0].Allocation.AllocationValueID)
	requireReleaseRoleForBinding(t, fn, source.ID, ReleaseUseTransfer)
	requireReleaseRoleForBinding(t, fn, targets[0].ID, ReleaseUseDrop)
	if err := VerifyProgram(prog); err != nil {
		t.Fatalf("VerifyProgram: %v", err)
	}
}

func TestOwnedSliceSelfConsumeReturnOverwriteUsesRHSTerminal(t *testing.T) {
	prog := releaseLifecycleProgram(t, `
func pass(value: consume []u8) -> []u8:
    return value

func main() -> Int
uses alloc, mem:
    var value: []u8 = core.make_u8(1)
    value = pass(value)
    drop(value)
    return 0
`)
	fn := findPLIRFunction(t, prog, "main")
	consumeCount := 0
	consumeBindingID := ""
	for _, op := range fn.Ops {
		if op.Kind == OpRelease && strings.Contains(op.Note, "overwrite drops") {
			t.Fatalf("self-consume overwrite emitted duplicate old drop: %#v", op)
		}
		for _, use := range op.ReleaseUses {
			if use.Role != ReleaseUseConsume {
				continue
			}
			consumeCount++
			consumeBindingID = use.BindingID
			if op.Kind != OpCall ||
				!releaseOperationValuesContain("value", op.Inputs) {
				t.Fatalf("self-consume overwrite consume is not on RHS call: %#v", op)
			}
		}
	}
	if consumeCount != 1 || consumeBindingID == "" {
		t.Fatalf(
			"self-consume overwrite consumes = %d/%q, want one exact binding",
			consumeCount,
			consumeBindingID,
		)
	}
	requireReleaseRoleForBinding(t, fn, consumeBindingID, ReleaseUseConsume)
	if err := VerifyProgram(prog); err != nil {
		t.Fatalf("VerifyProgram: %v", err)
	}
}

func TestOwnedSliceSelfConsumeOverwriteFailsClosedWithoutOwnedReplacement(
	t *testing.T,
) {
	checked := checkedProgram(t, `
func pass(value: consume []u8) -> []u8:
    return value

func discard(value: consume []u8) -> Int:
    drop(value)
    return 0

func main() -> Int
uses alloc, mem:
    var value: []u8 = core.make_u8(1)
    value = pass(value)
    drop(value)
    return 0
`)
	var assignment *frontend.AssignStmt
	for _, fn := range checked.Funcs {
		if fn.Name != "main" {
			continue
		}
		for _, stmt := range fn.Decl.Body {
			if candidate, ok := stmt.(*frontend.AssignStmt); ok {
				assignment = candidate
				break
			}
		}
	}
	if assignment == nil {
		t.Fatal("checked fixture has no self-consume assignment")
	}
	call, ok := assignment.Value.(*frontend.CallExpr)
	if !ok {
		t.Fatalf("assignment RHS = %T, want call", assignment.Value)
	}
	call.Name = "discard"
	call.ResolvedType = "Int"
	_, err := FromCheckedProgram(checked)
	if err == nil || !strings.Contains(
		err.Error(),
		"consumed its previous release binding without an owned replacement",
	) {
		t.Fatalf(
			"FromCheckedProgram tampered overwrite error = %v, want replacement failure",
			err,
		)
	}
}

func TestVerifyProgramRejectsMissingSelfOverwriteRHSConsume(t *testing.T) {
	prog := releaseLifecycleProgram(t, `
func pass(value: consume []u8) -> []u8:
    return value

func main() -> Int
uses alloc, mem:
    var value: []u8 = core.make_u8(1)
    value = pass(value)
    drop(value)
    return 0
`)
	index := findPLIRFunctionIndex(t, prog, "main")
	removed := false
	for opIndex := range prog.Funcs[index].Ops {
		op := &prog.Funcs[index].Ops[opIndex]
		uses := op.ReleaseUses[:0]
		for _, use := range op.ReleaseUses {
			if !removed && use.Role == ReleaseUseConsume {
				removed = true
				continue
			}
			uses = append(uses, use)
		}
		op.ReleaseUses = uses
	}
	if !removed {
		t.Fatal("self-consume fixture has no RHS consume to tamper")
	}
	err := VerifyProgram(prog)
	if err == nil || !strings.Contains(err.Error(), "is missing terminal") {
		t.Fatalf("VerifyProgram tampered consume error = %v", err)
	}
}

func TestOwnedSliceRvalueDropUsesExactAllocationBirth(t *testing.T) {
	prog := releaseLifecycleProgram(t, `
func main() -> Int
uses alloc, mem:
    let source: []u8 = core.make_u8(1)
    drop(core.make_u8(0))
    drop(core.slice_copy_u8(source))
    drop(source)
    return 0
`)
	fn := findPLIRFunction(t, prog, "main")
	rvalueBindings := 0
	for _, binding := range fn.ReleaseBindings {
		if !strings.Contains(binding.ValueID, ":alloc_") &&
			!strings.Contains(binding.ValueID, ":copy_") {
			continue
		}
		rvalueBindings++
		requireAllocationIntentToken(t, binding, binding.ValueID)
		requireReleaseRoleForBinding(t, fn, binding.ID, ReleaseUseProduce)
		requireReleaseRoleForBinding(t, fn, binding.ID, ReleaseUseDrop)
	}
	if rvalueBindings != 2 {
		t.Fatalf("rvalue release bindings = %#v, want make and copy", fn.ReleaseBindings)
	}
	if len(authenticatedCleanupActions(fn)) != 0 {
		t.Fatalf("fully dropped rvalues received cleanup: %#v", fn.CleanupPlan)
	}
	if err := VerifyProgram(prog); err != nil {
		t.Fatalf("VerifyProgram: %v", err)
	}
}

func TestOwnedSliceTryAwaitCleanupFramesAreQuarantined(t *testing.T) {
	prog := releaseLifecycleProgram(t, `
enum Failure:
    case failed

func throwing_bytes() -> []u8 throws Failure
uses alloc, mem:
    return core.make_u8(1)

func try_local() -> Int throws Failure
uses alloc, mem:
    let value: []u8 = try throwing_bytes()
    drop(value)
    return 0

func try_rvalue() -> Int throws Failure
uses alloc, mem:
    drop(try throwing_bytes())
    return 0

func try_return() -> []u8 throws Failure
uses alloc, mem:
    return try throwing_bytes()

async func async_bytes() -> []u8
uses alloc, mem:
    return core.make_u8(1)

async func await_local() -> Int
uses alloc, mem:
    let value: []u8 = await async_bytes()
    drop(value)
    return 0

async func await_rvalue() -> Int
uses alloc, mem:
    drop(await async_bytes())
    return 0

async func await_return() -> []u8
uses alloc, mem:
    return await async_bytes()

func main() -> Int:
    return 0
`)
	for _, name := range []string{
		"throwing_bytes",
		"try_local",
		"try_rvalue",
		"try_return",
		"async_bytes",
		"await_local",
		"await_rvalue",
		"await_return",
	} {
		fn := findPLIRFunction(t, prog, name)
		if fn.ReleaseUnsupported == nil ||
			fn.ReleaseUnsupported.Reason !=
				ReleaseLifecycleUnsupportedCleanupFrameReasonV1 {
			t.Fatalf("%s cleanup-frame marker = %#v", name, fn.ReleaseUnsupported)
		}
		if fn.Summary == nil ||
			fn.Summary.ReleaseLifecycleUnsupported !=
				ReleaseLifecycleUnsupportedCleanupFrameReasonV1 ||
			fn.ReleaseUnsupported.FunctionID != fn.Name ||
			fn.ReleaseUnsupported.ContractDigest != fn.Summary.ContractDigest {
			t.Fatalf("%s unauthenticated cleanup-frame marker: %#v", name, fn)
		}
		if len(fn.ReleaseBindings) != 0 || len(fn.CleanupPlan) != 0 ||
			fn.CleanupDigest != "" {
			t.Fatalf("%s exposed quarantined lifecycle: %#v", name, fn)
		}
	}
	if err := VerifyProgram(prog); err != nil {
		t.Fatalf("VerifyProgram: %v", err)
	}
}

func TestBuilderRejectsUnmarkedMaterializedControlFlowLifecycle(t *testing.T) {
	checked := checkedProgram(t, `
func branch(flag: Bool) -> Int
uses alloc, mem:
    let bytes: []u8 = core.make_u8(1)
    if flag:
        drop(bytes)
    return 0

func main() -> Int:
    return 0
`)
	sig := checked.FuncSigs["branch"]
	sig.ReleaseLifecycleUnsupported = ""
	checked.FuncSigs["branch"] = sig
	_, err := FromCheckedProgram(checked)
	if err == nil || !strings.Contains(
		err.Error(),
		"materialized control-flow release lifecycle lacks semantic quarantine",
	) {
		t.Fatalf("FromCheckedProgram error = %v, want missing quarantine rejection", err)
	}
}

func TestVerifierRejectsUnboundLocalReleaseMarker(t *testing.T) {
	marker, err := NewReleaseLifecycleUnsupportedControlFlowV1()
	if err != nil {
		t.Fatalf("NewReleaseLifecycleUnsupportedControlFlowV1: %v", err)
	}
	summary, err := FunctionSummaryFromFuncSig("branch", semantics.FuncSig{
		ReturnType:          "i32",
		ReturnRegionParam:   semantics.SummaryParamNone,
		ReturnResourceParam: semantics.SummaryParamNone,
	})
	if err != nil {
		t.Fatalf("FunctionSummaryFromFuncSig: %v", err)
	}
	err = VerifyFunction(Function{
		Name:               "branch",
		Summary:            summary,
		ReleaseUnsupported: marker,
		Blocks: []BasicBlock{
			{
				ID:    "entry",
				Entry: true,
				Succs: []string{"then", "join"},
			},
			{ID: "then", Preds: []string{"entry"}, Succs: []string{"join"}},
			{ID: "join", Exit: true, Preds: []string{"entry", "then"}},
		},
	})
	if err == nil || !strings.Contains(
		err.Error(),
		"release lifecycle marker is not authenticated by the function summary",
	) {
		t.Fatalf("VerifyFunction error = %v, want unbound marker rejection", err)
	}
}

func TestVerifyProgramRejectsAssignBirthWithoutExactTransfer(t *testing.T) {
	prog := releaseLifecycleProgram(t, `
func main() -> Int
uses alloc, mem:
    let source: []u8 = core.make_u8(1)
    let moved: []u8 = source
    drop(moved)
    return 0
`)
	fnIndex := findPLIRFunctionIndex(t, prog, "main")
	fn := &prog.Funcs[fnIndex]
	for opIndex := range fn.Ops {
		if fn.Ops[opIndex].Kind != OpAssign {
			continue
		}
		uses := fn.Ops[opIndex].ReleaseUses[:0]
		for _, use := range fn.Ops[opIndex].ReleaseUses {
			if use.Role != ReleaseUseTransfer {
				uses = append(uses, use)
			}
		}
		fn.Ops[opIndex].ReleaseUses = uses
	}
	fn.Blocks = append(fn.Blocks, BasicBlock{ID: "tampered", Kind: "tampered"})
	err := VerifyProgram(prog)
	if err == nil || !strings.Contains(err.Error(), "exactly one source transfer") {
		t.Fatalf("VerifyProgram error = %v, want missing assignment transfer rejection", err)
	}
}

func TestVerifyProgramRejectsAllocationTransferOnlyAssign(t *testing.T) {
	prog := releaseLifecycleProgram(t, `
func main() -> Int
uses alloc, mem:
    let source: []u8 = core.make_u8(1)
    let moved: []u8 = source
    drop(moved)
    return 0
`)
	fnIndex := findPLIRFunctionIndex(t, prog, "main")
	fn := &prog.Funcs[fnIndex]
	targetBindingID := ""
	for opIndex := range fn.Ops {
		if fn.Ops[opIndex].Kind != OpAssign {
			continue
		}
		uses := fn.Ops[opIndex].ReleaseUses[:0]
		for _, use := range fn.Ops[opIndex].ReleaseUses {
			if use.Role == ReleaseUseProduce {
				targetBindingID = use.BindingID
				continue
			}
			uses = append(uses, use)
		}
		fn.Ops[opIndex].ReleaseUses = uses
	}
	bindings := fn.ReleaseBindings[:0]
	for _, binding := range fn.ReleaseBindings {
		if binding.ID != targetBindingID {
			bindings = append(bindings, binding)
		}
	}
	fn.ReleaseBindings = bindings
	for opIndex := range fn.Ops {
		uses := fn.Ops[opIndex].ReleaseUses[:0]
		for _, use := range fn.Ops[opIndex].ReleaseUses {
			if use.BindingID != targetBindingID {
				uses = append(uses, use)
			}
		}
		fn.Ops[opIndex].ReleaseUses = uses
	}
	fn.Blocks = append(fn.Blocks, BasicBlock{ID: "tampered", Kind: "tampered"})
	err := VerifyProgram(prog)
	if err == nil || !strings.Contains(err.Error(), "allocation transfer-only assignment") {
		t.Fatalf("VerifyProgram error = %v, want forged transfer-only assignment rejection", err)
	}
}

func TestVerifyProgramRejectsDuplicateAssignReleaseRoles(t *testing.T) {
	for _, role := range []ReleaseUseRole{ReleaseUseTransfer, ReleaseUseProduce} {
		t.Run(string(role), func(t *testing.T) {
			prog := releaseLifecycleProgram(t, `
func main() -> Int
uses alloc, mem:
    let source: []u8 = core.make_u8(1)
    let moved: []u8 = source
    drop(moved)
    return 0
`)
			fnIndex := findPLIRFunctionIndex(t, prog, "main")
			fn := &prog.Funcs[fnIndex]
			for opIndex := range fn.Ops {
				if fn.Ops[opIndex].Kind != OpAssign {
					continue
				}
				for _, use := range fn.Ops[opIndex].ReleaseUses {
					if use.Role == role {
						fn.Ops[opIndex].ReleaseUses = append(
							fn.Ops[opIndex].ReleaseUses,
							use,
						)
						break
					}
				}
			}
			fn.Blocks = append(
				fn.Blocks,
				BasicBlock{ID: "tampered", Kind: "tampered"},
			)
			err := VerifyProgram(prog)
			want := "exactly one source transfer"
			if role == ReleaseUseProduce {
				want = "exactly one target produce"
			}
			if err == nil || !strings.Contains(err.Error(), want) {
				t.Fatalf("VerifyProgram error = %v, want %q", err, want)
			}
		})
	}
}

func TestSummaryReturnRejectsStaleHistoricalOwnedGeneration(t *testing.T) {
	prog := releaseLifecycleProgram(t, `
func stale(source: borrow []u8) -> borrow []u8
uses alloc, mem:
    var value: []u8 = core.make_u8(1)
    drop(value)
    return core.slice_borrow_u8(source)

func main() -> Int:
    return 0
`)
	fnIndex := findPLIRFunctionIndex(t, prog, "stale")
	fn := &prog.Funcs[fnIndex]
	if len(fn.ReleaseBindings) != 1 {
		t.Fatalf("stale function bindings = %#v, want historical owned generation", fn.ReleaseBindings)
	}
	for index := range fn.Ops {
		if fn.Ops[index].Kind == OpReturn {
			fn.Ops[index].Inputs = []string{fn.ReleaseBindings[0].ValueID}
			fn.Ops[index].ReleaseUses = nil
		}
	}
	fn.Summary.ReturnOwnership = ""
	err := VerifyProgram(prog)
	if err == nil || !strings.Contains(err.Error(), "requires return_ownership borrow") {
		t.Fatalf("VerifyProgram error = %v, want stale generation return rejection", err)
	}
}

func TestOwnedSliceDirectReturnUsesAllocationIntentOutputIdentity(t *testing.T) {
	prog := releaseLifecycleProgram(t, `
func empty() -> []u8
uses alloc, mem:
    return core.make_u8(0)

func main() -> Int:
    return 0
`)
	fn := findPLIRFunction(t, prog, "empty")
	binding := releaseBindingForValue(t, fn, valueID(ValueAllocIntent, "$return"))
	requireAllocationIntentToken(t, binding, valueID(ValueAllocIntent, "$return"))
	requireReleaseRoleForBinding(t, fn, binding.ID, ReleaseUseProduce)
	requireReleaseRoleForBinding(t, fn, binding.ID, ReleaseUseTransfer)
	for _, op := range fn.Ops {
		for _, use := range op.ReleaseUses {
			if use.BindingID == binding.ID && use.Role == ReleaseUseTransfer {
				if len(op.Inputs) != 1 || op.Inputs[0] != binding.ValueID {
					t.Fatalf("direct return inputs = %#v, want %q", op.Inputs, binding.ValueID)
				}
			}
		}
	}
	if err := VerifyProgram(prog); err != nil {
		t.Fatalf("VerifyProgram: %v", err)
	}
}

func TestOwnedSliceLoopLocalAllocationDropHasCFGProof(t *testing.T) {
	prog := releaseLifecycleProgram(t, `
func loop(count: Int) -> Int
uses alloc, mem:
    var index: Int = 0
    while index < count:
        let bytes: []u8 = core.make_u8(8)
        drop(bytes)
        index = index + 1
    return index

func main() -> Int
uses alloc, mem:
    return loop(3)
`)
	fn := findPLIRFunction(t, prog, "loop")
	if fn.ReleaseUnsupported != nil {
		t.Fatalf("loop release unsupported marker = %#v", fn.ReleaseUnsupported)
	}
	if len(fn.ReleaseBindings) != 1 {
		t.Fatalf("loop release bindings = %#v", fn.ReleaseBindings)
	}
	binding := fn.ReleaseBindings[0]
	requireReleaseRoleForBinding(t, fn, binding.ID, ReleaseUseProduce)
	requireReleaseRoleForBinding(t, fn, binding.ID, ReleaseUseDrop)
	if err := VerifyProgram(prog); err != nil {
		t.Fatalf("VerifyProgram: %v", err)
	}
}

func TestVerifyProgramRejectsLoopLocalAllocationDropLifecycleMutations(t *testing.T) {
	source := `
func loop(count: Int) -> Int
uses alloc, mem:
    var index: Int = 0
    while index < count:
        let bytes: []u8 = core.make_u8(8)
        drop(bytes)
        index = index + 1
    return index

func main() -> Int
uses alloc, mem:
    return loop(3)
`
	for _, mutation := range []struct {
		name  string
		apply func(*Program, int, string)
	}{
		{
			name: "missing drop",
			apply: func(prog *Program, index int, bindingID string) {
				for opIndex := range prog.Funcs[index].Ops {
					uses := prog.Funcs[index].Ops[opIndex].ReleaseUses[:0]
					for _, use := range prog.Funcs[index].Ops[opIndex].ReleaseUses {
						if use.BindingID == bindingID && use.Role == ReleaseUseDrop {
							continue
						}
						uses = append(uses, use)
					}
					prog.Funcs[index].Ops[opIndex].ReleaseUses = uses
				}
			},
		},
		{
			name: "drop moved to header",
			apply: func(prog *Program, index int, bindingID string) {
				headerID := ""
				for _, block := range prog.Funcs[index].Blocks {
					if block.Kind == "while_header" {
						headerID = block.ID
						break
					}
				}
				for opIndex := range prog.Funcs[index].Ops {
					for useIndex := range prog.Funcs[index].Ops[opIndex].ReleaseUses {
						use := &prog.Funcs[index].Ops[opIndex].ReleaseUses[useIndex]
						if use.BindingID == bindingID && use.Role == ReleaseUseDrop {
							prog.Funcs[index].Ops[opIndex].Block = headerID
							return
						}
					}
				}
			},
		},
		{
			name: "duplicate drop",
			apply: func(prog *Program, index int, bindingID string) {
				for opIndex := range prog.Funcs[index].Ops {
					for _, use := range prog.Funcs[index].Ops[opIndex].ReleaseUses {
						if use.BindingID == bindingID && use.Role == ReleaseUseDrop {
							prog.Funcs[index].Ops[opIndex].ReleaseUses = append(
								prog.Funcs[index].Ops[opIndex].ReleaseUses,
								use,
							)
							return
						}
					}
				}
			},
		},
		{
			name: "missing entry edge",
			apply: func(prog *Program, index int, _ string) {
				for blockIndex := range prog.Funcs[index].Blocks {
					if prog.Funcs[index].Blocks[blockIndex].Entry {
						prog.Funcs[index].Blocks[blockIndex].Succs = nil
					}
				}
			},
		},
		{
			name: "duplicate entry edge",
			apply: func(prog *Program, index int, _ string) {
				for blockIndex := range prog.Funcs[index].Blocks {
					block := &prog.Funcs[index].Blocks[blockIndex]
					if block.Entry {
						block.Succs = append(block.Succs, block.Succs[0])
					}
				}
			},
		},
		{
			name: "extra entry",
			apply: func(prog *Program, index int, _ string) {
				for blockIndex := range prog.Funcs[index].Blocks {
					if prog.Funcs[index].Blocks[blockIndex].Kind == "while_after" {
						prog.Funcs[index].Blocks[blockIndex].Entry = true
					}
				}
			},
		},
		{
			name: "exit backedge",
			apply: func(prog *Program, index int, _ string) {
				var headerID string
				for _, block := range prog.Funcs[index].Blocks {
					if block.Kind == "while_header" {
						headerID = block.ID
					}
				}
				for blockIndex := range prog.Funcs[index].Blocks {
					if prog.Funcs[index].Blocks[blockIndex].Kind == "while_after" {
						prog.Funcs[index].Blocks[blockIndex].Succs = []string{headerID}
					}
				}
			},
		},
		{
			name: "duplicate operation membership",
			apply: func(prog *Program, index int, _ string) {
				var bodyOp string
				for _, block := range prog.Funcs[index].Blocks {
					if block.Kind == "while_body" {
						bodyOp = block.Ops[0]
					}
				}
				for blockIndex := range prog.Funcs[index].Blocks {
					if prog.Funcs[index].Blocks[blockIndex].Kind == "while_header" {
						prog.Funcs[index].Blocks[blockIndex].Ops = append(
							prog.Funcs[index].Blocks[blockIndex].Ops, bodyOp,
						)
					}
				}
			},
		},
		{
			name: "owner escape",
			apply: func(prog *Program, index int, bindingID string) {
				valueID := prog.Funcs[index].ReleaseBindings[0].ValueID
				for valueIndex := range prog.Funcs[index].Values {
					if prog.Funcs[index].Values[valueIndex].ID == valueID {
						prog.Funcs[index].Values[valueIndex].Escape = EscapeClosure
					}
				}
				_ = bindingID
			},
		},
		{
			name: "owner alias input",
			apply: func(prog *Program, index int, _ string) {
				valueID := prog.Funcs[index].ReleaseBindings[0].ValueID
				for opIndex := range prog.Funcs[index].Ops {
					if prog.Funcs[index].Ops[opIndex].Kind == OpGuard {
						prog.Funcs[index].Ops[opIndex].Inputs = append(
							prog.Funcs[index].Ops[opIndex].Inputs, valueID,
						)
						return
					}
				}
			},
		},
		{
			name: "owner borrow",
			apply: func(prog *Program, index int, _ string) {
				valueID := prog.Funcs[index].ReleaseBindings[0].ValueID
				for valueIndex := range prog.Funcs[index].Values {
					if prog.Funcs[index].Values[valueIndex].ID == valueID {
						prog.Funcs[index].Values[valueIndex].Borrow = BorrowImm
					}
				}
			},
		},
		{
			name: "return in loop body",
			apply: func(prog *Program, index int, _ string) {
				bodyID := ""
				for _, block := range prog.Funcs[index].Blocks {
					if block.Kind == "while_body" {
						bodyID = block.ID
					}
				}
				for opIndex := range prog.Funcs[index].Ops {
					op := &prog.Funcs[index].Ops[opIndex]
					if op.Block == bodyID && len(op.ReleaseUses) == 0 {
						op.Kind = OpReturn
						return
					}
				}
			},
		},
		{
			name: "missing header guard",
			apply: func(prog *Program, index int, _ string) {
				for opIndex := range prog.Funcs[index].Ops {
					if prog.Funcs[index].Ops[opIndex].Kind == OpGuard {
						prog.Funcs[index].Ops[opIndex].Kind = OpPrint
					}
				}
			},
		},
	} {
		t.Run(mutation.name, func(t *testing.T) {
			prog := releaseLifecycleProgram(t, source)
			index := findPLIRFunctionIndex(t, prog, "loop")
			bindingID := prog.Funcs[index].ReleaseBindings[0].ID
			mutation.apply(prog, index, bindingID)
			if err := VerifyProgram(prog); err == nil {
				t.Fatal("VerifyProgram accepted mutated loop lifecycle")
			}
		})
	}
}

func TestOwnedSliceAutomaticCleanupIsLIFOAndCFGIsFailClosed(t *testing.T) {
	straight := releaseLifecycleProgram(t, `
func cleanup() -> Int
uses alloc, mem:
    let first: []u8 = core.make_u8(1)
    let second: []i32 = core.make_i32(1)
    return 0

func main() -> Int:
    return 0
`)
	cleanup := findPLIRFunction(t, straight, "cleanup")
	first := releaseBindingForValue(t, cleanup, valueID(ValueAllocIntent, "first"))
	second := releaseBindingForValue(t, cleanup, valueID(ValueAllocIntent, "second"))
	requireAuthenticatedCleanup(t, cleanup, []string{second.ID, first.ID})

	branched := releaseLifecycleProgram(t, `
func branch(flag: Bool) -> Int
uses alloc, mem:
    let value: []u8 = core.make_u8(1)
    if flag:
        drop(value)
    return 0

func main() -> Int:
    return 0
`)
	branch := findPLIRFunction(t, branched, "branch")
	if releaseLifecycleIsStraightLine(branch) {
		t.Fatalf("branch lifecycle classified straight-line: %#v", branch)
	}
	if len(branch.ReleaseBindings) != 0 || len(authenticatedCleanupActions(branch)) != 0 {
		t.Fatalf("branch exposed partial release lifecycle: %#v", branch)
	}
	if branch.ReleaseUnsupported == nil ||
		branch.ReleaseUnsupported.Reason !=
			ReleaseLifecycleUnsupportedControlFlowReasonV1 {
		t.Fatalf("branch release unsupported marker = %#v", branch.ReleaseUnsupported)
	}
	if err := ValidateReleaseLifecycleUnsupportedV1(
		branch.ReleaseUnsupported,
	); err != nil {
		t.Fatalf("ValidateReleaseLifecycleUnsupportedV1: %v", err)
	}
	for _, op := range branch.Ops {
		if len(op.ReleaseUses) != 0 {
			t.Fatalf("branch operation exposed release uses: %#v", op)
		}
	}
	if err := VerifyProgram(branched); err != nil {
		t.Fatalf("VerifyProgram branched marker: %v", err)
	}
}

func TestOwnedSliceShortCircuitReleaseLifecycleIsQuarantined(t *testing.T) {
	prog := releaseLifecycleProgram(t, `
func dispose(value: consume []u8) -> Bool
uses mem:
    drop(value)
    return true

func and_skipped() -> Int
uses alloc, mem:
    let bytes: []u8 = core.make_u8(1)
    let released: Bool = false && dispose(bytes)
    return 0

func and_taken() -> Int
uses alloc, mem:
    let bytes: []u8 = core.make_u8(1)
    let released: Bool = true && dispose(bytes)
    return 0

func or_skipped() -> Int
uses alloc, mem:
    let bytes: []u8 = core.make_u8(1)
    let released: Bool = true || dispose(bytes)
    return 0

func or_taken() -> Int
uses alloc, mem:
    let bytes: []u8 = core.make_u8(1)
    let released: Bool = false || dispose(bytes)
    return 0

func scalar(flag: Bool) -> Bool:
    let conjunction: Bool = flag && true
    return conjunction || false

func main() -> Int:
    return 0
`)
	for _, name := range []string{
		"and_skipped",
		"and_taken",
		"or_skipped",
		"or_taken",
	} {
		fn := findPLIRFunction(t, prog, name)
		if fn.ReleaseUnsupported == nil ||
			fn.ReleaseUnsupported.Reason !=
				ReleaseLifecycleUnsupportedControlFlowReasonV1 {
			t.Fatalf(
				"%s short-circuit release marker = %#v",
				name,
				fn.ReleaseUnsupported,
			)
		}
		if fn.Summary == nil ||
			fn.Summary.ReleaseLifecycleUnsupported !=
				ReleaseLifecycleUnsupportedControlFlowReasonV1 {
			t.Fatalf("%s short-circuit summary = %#v", name, fn.Summary)
		}
		if len(fn.ReleaseBindings) != 0 || len(fn.CleanupPlan) != 0 ||
			fn.CleanupDigest != "" {
			t.Fatalf("%s exposed quarantined lifecycle: %#v", name, fn)
		}
		for _, op := range fn.Ops {
			if len(op.ReleaseUses) != 0 {
				t.Fatalf("%s exposed release uses: %#v", name, op)
			}
		}
	}
	scalar := findPLIRFunction(t, prog, "scalar")
	if scalar.ReleaseUnsupported != nil {
		t.Fatalf("scalar short-circuit release marker = %#v", scalar.ReleaseUnsupported)
	}
	if err := VerifyProgram(prog); err != nil {
		t.Fatalf("VerifyProgram short-circuit quarantine: %v", err)
	}
}

func TestAggregateTransferQuarantineClearsWholeReleaseLifecycle(t *testing.T) {
	prog := releaseLifecycleProgram(t, `
struct Box:
    bytes: []u8

struct Outer:
    inner: Box

enum MaybeBytes:
    case some([]u8)
    case empty

func struct_transfer() -> Int
uses alloc, mem:
    let source: []u8 = core.make_u8(1)
    let box: Box = Box(bytes: source)
    return source.len + box.bytes.len - 2

func optional_transfer() -> Int
uses alloc, mem:
    let source: []u8 = core.make_u8(1)
    let maybe: []u8? = source
    return source.len - 1

func enum_transfer() -> Int
uses alloc, mem:
    let source: []u8 = core.make_u8(1)
    let maybe: MaybeBytes = MaybeBytes.some(source)
    return source.len - 1

func nested_transfer(inner: Box) -> Outer:
    return Outer(inner: inner)

func observe(box: Box) -> Int:
    return box.bytes.len

func consume_branch(outer: consume Outer, flag: Bool) -> Int:
    if flag:
        return outer.inner.bytes.len
    return 0

func store_unknown(box: inout Box, buffer: []u8) -> Int:
    box.bytes = buffer
    return 0

func call_store_unknown(box: inout Box) -> Int
uses alloc, mem:
    let buffer: []u8 = core.make_u8(1)
    let status: Int = store_unknown(box, buffer)
    return status + buffer.len - 1

func local_overwrite() -> Int
uses alloc, mem:
    let initial: []u8 = core.make_u8(1)
    var box: Box = Box(bytes: initial)
    let replacement: []u8 = core.make_u8(2)
    box.bytes = replacement
    return box.bytes.len - 2

func local_overwrite_only() -> Int
uses alloc, mem:
    let initial: []u8 = core.make_u8(1)
    var box: Box = Box(bytes: initial.borrow())
    let replacement: []u8 = core.make_u8(2)
    box.bytes = replacement
    return initial.len + box.bytes.len - 3

func main() -> Int:
    return 0
`)
	for _, name := range []string{
		"struct_transfer",
		"optional_transfer",
		"enum_transfer",
		"nested_transfer",
		"observe",
		"consume_branch",
		"store_unknown",
		"call_store_unknown",
		"local_overwrite",
		"local_overwrite_only",
	} {
		fn := findPLIRFunction(t, prog, name)
		if fn.ReleaseUnsupported == nil ||
			fn.ReleaseUnsupported.Reason !=
				ReleaseLifecycleUnsupportedAggregateTransferReasonV1 {
			t.Fatalf("%s release marker = %#v", name, fn.ReleaseUnsupported)
		}
		if fn.Summary == nil ||
			fn.Summary.ReleaseLifecycleUnsupported !=
				ReleaseLifecycleUnsupportedAggregateTransferReasonV1 {
			t.Fatalf("%s release summary = %#v", name, fn.Summary)
		}
		if len(fn.ReleaseBindings) != 0 || len(fn.CleanupPlan) != 0 ||
			fn.CleanupDigest != "" {
			t.Fatalf("%s exposed quarantined release lifecycle: %#v", name, fn)
		}
		for _, op := range fn.Ops {
			if len(op.ReleaseUses) != 0 {
				t.Fatalf("%s operation exposed release uses: %#v", name, op)
			}
		}
		for _, value := range fn.Values {
			if value.Kind == ValueOwnerToken || value.Kind == ValueDropState {
				t.Fatalf("%s retained hidden release value: %#v", name, value)
			}
		}
	}
	if err := VerifyProgram(prog); err != nil {
		t.Fatalf("VerifyProgram aggregate quarantine: %v", err)
	}
}

func TestVerifyProgramRejectsForgedOrMixedAggregateTransferMarker(t *testing.T) {
	prog := releaseLifecycleProgram(t, `
struct Box:
    bytes: []u8

func aggregate() -> Int
uses alloc, mem:
    let source: []u8 = core.make_u8(1)
    let box: Box = Box(bytes: source)
    return box.bytes.len - 1

func plain() -> Int
uses alloc, mem:
    let source: []u8 = core.make_u8(1)
    drop(source)
    return 0

func main() -> Int:
    return 0
`)
	aggregateIndex := findPLIRFunctionIndex(t, prog, "aggregate")
	plain := findPLIRFunction(t, prog, "plain")
	if len(plain.ReleaseBindings) == 0 {
		t.Fatal("plain function has no release binding for coexistence tamper")
	}

	mixed := *prog
	mixed.Funcs = append([]Function(nil), prog.Funcs...)
	mixed.Funcs[aggregateIndex].ReleaseBindings = []ReleaseBindingV1{
		plain.ReleaseBindings[0],
	}
	err := VerifyFunction(mixed.Funcs[aggregateIndex])
	if err == nil || !strings.Contains(err.Error(), "cannot coexist with release bindings") {
		t.Fatalf("VerifyProgram mixed marker error = %v", err)
	}

	forged := *prog
	forged.Funcs = append([]Function(nil), prog.Funcs...)
	forgedSummary := *prog.Funcs[aggregateIndex].Summary
	forged.Funcs[aggregateIndex].Summary = &forgedSummary
	forged.Funcs[aggregateIndex].Summary.ReleaseLifecycleUnsupported = ""
	err = VerifyProgram(&forged)
	if err == nil || !strings.Contains(
		err.Error(),
		"release lifecycle marker is not authenticated by the function summary",
	) {
		t.Fatalf("VerifyProgram forged marker error = %v", err)
	}

	removed := *prog
	removed.Funcs = append([]Function(nil), prog.Funcs...)
	removedSummary := *prog.Funcs[aggregateIndex].Summary
	removed.Funcs[aggregateIndex].Summary = &removedSummary
	removed.Funcs[aggregateIndex].ReleaseUnsupported = nil
	removed.Funcs[aggregateIndex].Summary.ReleaseLifecycleUnsupported = ""
	err = VerifyProgram(&removed)
	if err == nil || !strings.Contains(
		err.Error(),
		"does not match its authenticated semantic contract",
	) {
		t.Fatalf(
			"VerifyProgram simultaneous marker/summary removal error = %v",
			err,
		)
	}

	withoutSummary := *prog
	withoutSummary.Funcs = append([]Function(nil), prog.Funcs...)
	withoutSummary.Funcs[aggregateIndex].ReleaseUnsupported = nil
	withoutSummary.Funcs[aggregateIndex].Summary = nil
	err = VerifyProgram(&withoutSummary)
	if err == nil || !strings.Contains(
		err.Error(),
		"is missing authenticated function summary",
	) {
		t.Fatalf("VerifyProgram whole summary removal error = %v", err)
	}
}

func TestSemanticControlFlowQuarantineClearsStraightLineCallerLifecycle(
	t *testing.T,
) {
	prog := releaseLifecycleProgram(t, `
func branch(flag: Bool) -> Int
uses alloc, mem:
    let source: []u8 = core.make_u8(1)
    if flag:
        drop(source)
    return 0

func caller(flag: Bool) -> Int
uses alloc, mem:
    let source: []u8 = core.make_u8(1)
    return branch(flag) + source.len - 1

func make_island() -> island
uses alloc, islands, mem:
    unsafe:
        return core.island_new(64)

func island_branch(value: inout island, flag: Bool) -> Int:
    if flag:
        return 1
    return 0

func island_wrapper(flag: Bool) -> Int
uses alloc, islands, mem:
    let value: island = make_island()
    if flag:
        return 1
    return 0

func main() -> Int:
    return 0
`)
	for _, name := range []string{
		"branch",
		"caller",
		"island_branch",
		"island_wrapper",
	} {
		fn := findPLIRFunction(t, prog, name)
		if fn.ReleaseUnsupported == nil ||
			fn.ReleaseUnsupported.Reason !=
				ReleaseLifecycleUnsupportedControlFlowReasonV1 {
			t.Fatalf("%s control-flow release marker = %#v", name, fn.ReleaseUnsupported)
		}
		if fn.Summary == nil ||
			fn.Summary.ReleaseLifecycleUnsupported !=
				ReleaseLifecycleUnsupportedControlFlowReasonV1 {
			t.Fatalf("%s control-flow summary = %#v", name, fn.Summary)
		}
		if len(fn.ReleaseBindings) != 0 || len(fn.CleanupPlan) != 0 ||
			fn.CleanupDigest != "" {
			t.Fatalf("%s exposed quarantined release lifecycle: %#v", name, fn)
		}
	}
	if err := VerifyProgram(prog); err != nil {
		t.Fatalf("VerifyProgram semantic control-flow quarantine: %v", err)
	}
}

func TestVerifyProgramRejectsTamperedReleaseUnsupportedMarker(t *testing.T) {
	prog := releaseLifecycleProgram(t, `
func branch(flag: Bool) -> Int
uses alloc, mem:
    let value: []u8 = core.make_u8(1)
    if flag:
        drop(value)
    return 0

func main() -> Int:
    return 0
`)
	fnIndex := findPLIRFunctionIndex(t, prog, "branch")
	prog.Funcs[fnIndex].ReleaseUnsupported.Digest += "forged"
	err := VerifyProgram(prog)
	if err == nil || !strings.Contains(
		err.Error(),
		"invalid release lifecycle marker",
	) {
		t.Fatalf("VerifyProgram error = %v, want marker digest rejection", err)
	}
}

func TestVerifyFunctionRejectsIndirectOwnedSliceReturnWithoutContract(
	t *testing.T,
) {
	summary, err := FunctionSummaryFromFuncSig("callback", semantics.FuncSig{
		ReturnType:          "i32",
		ReturnRegionParam:   semantics.SummaryParamNone,
		ReturnResourceParam: semantics.SummaryParamNone,
	})
	if err != nil {
		t.Fatalf("FunctionSummaryFromFuncSig: %v", err)
	}
	err = VerifyFunction(Function{
		Name:    "callback",
		Summary: summary,
		Values: []Value{{
			ID:   "result",
			Kind: ValueLocal,
			Type: "[]u8",
		}},
		Ops: []Operation{{
			ID:           "call.dynamic",
			Kind:         OpCall,
			CallDispatch: CallDispatchIndirect,
			Outputs:      []string{"result"},
		}},
	})
	if err == nil || !strings.Contains(
		err.Error(),
		"without authenticated function-type release ABI",
	) {
		t.Fatalf("VerifyFunction error = %v, want indirect return rejection", err)
	}
}

func TestIndirectBorrowedSliceReturnCarriesBorrowEvidence(t *testing.T) {
	prog := releaseLifecycleProgram(t, `
func view(value: borrow []u8) -> borrow []u8:
    return value.borrow()

func caller(value: borrow []u8) -> Int:
    let callback: fn(borrow []u8) -> borrow []u8 = view
    let borrowed: []u8 = callback(value)
    return borrowed.len

func main() -> Int:
    return 0
`)
	index := findPLIRFunctionIndex(t, prog, "caller")
	output := ""
	for _, op := range prog.Funcs[index].Ops {
		if op.Kind == OpCall && op.CallDispatch == CallDispatchIndirect &&
			len(op.Outputs) == 1 {
			output = op.Outputs[0]
			break
		}
	}
	if output == "" {
		t.Fatal("caller has no indirect borrowed return output")
	}
	valueIndex := -1
	for i := range prog.Funcs[index].Values {
		if prog.Funcs[index].Values[i].ID == output {
			valueIndex = i
			break
		}
	}
	if valueIndex < 0 || prog.Funcs[index].Values[valueIndex].Borrow != BorrowImm {
		t.Fatalf("indirect borrowed output = %#v", prog.Funcs[index].Values)
	}
	if err := VerifyProgram(prog); err != nil {
		t.Fatalf("VerifyProgram borrowed indirect return: %v", err)
	}
	prog.Funcs[index].Values[valueIndex].Borrow = BorrowNone
	err := VerifyFunction(prog.Funcs[index])
	if err == nil || !strings.Contains(
		err.Error(),
		"without authenticated function-type release ABI",
	) {
		t.Fatalf("VerifyFunction error = %v, want borrow-evidence rejection", err)
	}
}

func TestVerifyFunctionRejectsOwnedSliceThrowWithoutContract(t *testing.T) {
	summary, err := FunctionSummaryFromFuncSig("fail", semantics.FuncSig{
		ReturnType:          "i32",
		ThrowsType:          "[]u8",
		ReturnRegionParam:   semantics.SummaryParamNone,
		ReturnResourceParam: semantics.SummaryParamNone,
	})
	if err != nil {
		t.Fatalf("FunctionSummaryFromFuncSig: %v", err)
	}
	err = VerifyFunction(Function{
		Name:    "fail",
		Summary: summary,
	})
	if err == nil || !strings.Contains(
		err.Error(),
		"owned allocation slice throws require authenticated throw release ABI",
	) {
		t.Fatalf("VerifyFunction error = %v, want owned-slice throw rejection", err)
	}
}

func TestVerifyProgramRejectsAllocationTokenPointingAtDifferentBirth(t *testing.T) {
	prog := releaseLifecycleProgram(t, `
func main() -> Int
uses alloc, mem:
    let first: []u8 = core.make_u8(1)
    let second: []u8 = core.make_u8(2)
    drop(second)
    drop(first)
    return 0
`)
	fnIndex := findPLIRFunctionIndex(t, prog, "main")
	fn := &prog.Funcs[fnIndex]
	first := releaseBindingForValue(t, *fn, valueID(ValueAllocIntent, "first"))
	second := releaseBindingForValue(t, *fn, valueID(ValueAllocIntent, "second"))
	for index := range fn.ReleaseBindings {
		if fn.ReleaseBindings[index].ID != first.ID {
			continue
		}
		fn.ReleaseBindings[index].Tokens[0].Allocation.AllocationValueID =
			second.Tokens[0].Allocation.AllocationValueID
		finalized, err := releasecontract.FinalizeReleaseBindingV1(
			fn.ReleaseBindings[index],
			prog.ReleaseDescriptorPool,
		)
		if err != nil {
			t.Fatalf("FinalizeReleaseBindingV1: %v", err)
		}
		fn.ReleaseBindings[index] = finalized
	}
	err := VerifyProgram(prog)
	if err == nil || !strings.Contains(err.Error(), "exact allocation birth") {
		t.Fatalf("VerifyProgram error = %v, want exact allocation birth rejection", err)
	}
}

func TestVerifyProgramRejectsForgedOwnerTokenLifetime(t *testing.T) {
	for _, field := range []string{"birth", "owner"} {
		t.Run(field, func(t *testing.T) {
			prog := releaseLifecycleProgram(t, `
func main() -> Int
uses alloc, mem:
    let value: []u8 = core.make_u8(1)
    drop(value)
    return 0
`)
			fnIndex := findPLIRFunctionIndex(t, prog, "main")
			fn := &prog.Funcs[fnIndex]
			binding := releaseBindingForValue(
				t,
				*fn,
				valueID(ValueAllocIntent, "value"),
			)
			tokenValueID := binding.Tokens[0].TokenValueID
			for index := range fn.Values {
				if fn.Values[index].ID != tokenValueID {
					continue
				}
				if field == "birth" {
					fn.Values[index].Lifetime.Birth = "forged:birth"
				} else {
					fn.Values[index].Lifetime.Owner = "forged:owner"
				}
			}
			err := VerifyProgram(prog)
			if err == nil || !strings.Contains(err.Error(), "lifetime "+field) {
				t.Fatalf("VerifyProgram error = %v, want token lifetime %s rejection", err, field)
			}
		})
	}
}

func TestVerifyProgramRejectsOwnerTokenValueReusedAcrossMoveGenerations(t *testing.T) {
	prog := releaseLifecycleProgram(t, `
func main() -> Int
uses alloc, mem:
    let source: []u8 = core.make_u8(1)
    let moved: []u8 = source
    drop(moved)
    return 0
`)
	fnIndex := findPLIRFunctionIndex(t, prog, "main")
	fn := &prog.Funcs[fnIndex]
	source := releaseBindingForValue(t, *fn, valueID(ValueAllocIntent, "source"))
	moved := releaseBindingForValue(t, *fn, valueID(ValueLocal, "moved"))
	for index := range fn.ReleaseBindings {
		if fn.ReleaseBindings[index].ID != moved.ID {
			continue
		}
		fn.ReleaseBindings[index].Tokens[0].TokenValueID =
			source.Tokens[0].TokenValueID
		finalized, err := releasecontract.FinalizeReleaseBindingV1(
			fn.ReleaseBindings[index],
			prog.ReleaseDescriptorPool,
		)
		if err != nil {
			t.Fatalf("FinalizeReleaseBindingV1: %v", err)
		}
		fn.ReleaseBindings[index] = finalized
	}
	err := VerifyProgram(prog)
	if err == nil || !strings.Contains(err.Error(), "owner token value") ||
		!strings.Contains(err.Error(), "is reused") {
		t.Fatalf("VerifyProgram error = %v, want duplicate token value rejection", err)
	}
}

func TestVerifyProgramRejectsOwnedAllocationAggregateBirth(t *testing.T) {
	prog := releaseLifecycleProgram(t, `
func main() -> Int
uses alloc, mem:
    let value: []u8 = core.make_u8(1)
    drop(value)
    return 0
`)
	fnIndex := findPLIRFunctionIndex(t, prog, "main")
	fn := &prog.Funcs[fnIndex]
	for index := range fn.Ops {
		if fn.Ops[index].Kind == OpAllocIntent {
			fn.Ops[index].Kind = OpAggregate
			break
		}
	}
	err := VerifyProgram(prog)
	if err == nil || !strings.Contains(
		err.Error(),
		"owned allocation aggregate birth is unsupported",
	) {
		t.Fatalf("VerifyProgram error = %v, want aggregate allocation rejection", err)
	}
}

func TestVerifyProgramRejectsUserCallReturnForgedAsLocalAllocationBirth(t *testing.T) {
	prog := releaseLifecycleProgram(t, `
func origin() -> []u8
uses alloc, mem:
    return core.make_u8(1)

func main() -> Int
uses alloc, mem:
    let local: []u8 = core.make_u8(2)
    let returned: []u8 = origin()
    drop(returned)
    drop(local)
    return 0
`)
	fnIndex := findPLIRFunctionIndex(t, prog, "main")
	fn := &prog.Funcs[fnIndex]
	local := releaseBindingForValue(t, *fn, valueID(ValueAllocIntent, "local"))
	returned := releaseBindingForValue(t, *fn, valueID(ValueLocal, "returned"))
	for index := range fn.ReleaseBindings {
		if fn.ReleaseBindings[index].ID != returned.ID {
			continue
		}
		fn.ReleaseBindings[index].Tokens[0].Allocation =
			releasecontract.ReleaseAllocationRefV1{
				Kind:              releasecontract.ReleaseAllocationIntent,
				AllocationValueID: local.Tokens[0].Allocation.AllocationValueID,
			}
		finalized, err := releasecontract.FinalizeReleaseBindingV1(
			fn.ReleaseBindings[index],
			prog.ReleaseDescriptorPool,
		)
		if err != nil {
			t.Fatalf("FinalizeReleaseBindingV1: %v", err)
		}
		fn.ReleaseBindings[index] = finalized
	}
	err := VerifyProgram(prog)
	if err == nil || !strings.Contains(err.Error(), "forged local allocation authority") {
		t.Fatalf("VerifyProgram error = %v, want forged local allocation rejection", err)
	}
}

func requireAllocationIntentToken(
	t *testing.T,
	binding ReleaseBindingV1,
	allocationValueID string,
) {
	t.Helper()
	if len(binding.Tokens) != 1 ||
		binding.Tokens[0].Allocation.Kind != releasecontract.ReleaseAllocationIntent ||
		binding.Tokens[0].Allocation.AllocationValueID != allocationValueID {
		t.Fatalf(
			"binding %q tokens = %#v, want alloc_intent %q",
			binding.ID,
			binding.Tokens,
			allocationValueID,
		)
	}
}
