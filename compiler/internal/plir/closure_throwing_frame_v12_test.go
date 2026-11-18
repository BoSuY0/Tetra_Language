package plir

import (
	"encoding/json"
	"strings"
	"testing"

	"tetra_language/compiler/internal/frontend"
	"tetra_language/compiler/internal/module"
	"tetra_language/compiler/internal/releasecontract"
	"tetra_language/compiler/internal/semantics"
)

const closureThrowingFrameSourceV12 = `enum Failure:
    case failed
struct Holder:
    cb: fn() -> Int
func make(fail: Bool) -> Holder throws Failure uses alloc, mem:
    let data: []u8 = core.make_u8(64)
    let callback: fn() -> Int = fn() -> Int:
        return data[0]
    let holder: Holder = Holder(cb: callback)
    if fail:
        throw Failure.failed
    return holder
func work(fail: Bool) -> Int throws Failure uses alloc, mem:
    let holder: Holder = try make(fail)
    return holder.cb()
func main() -> Int:
    return 0
`

const closureThrowingStringFrameSourceV12 = `enum Failure:
    case failed
struct Holder:
    cb: fn() -> Int
func make(fail: Bool) -> Holder throws Failure uses alloc, mem:
    let text: String = "abcdef".copy()
    let callback: fn() -> Int = fn() -> Int:
        return text.len
    let holder: Holder = Holder(cb: callback)
    if fail:
        throw Failure.failed
    return holder
func work(fail: Bool) -> Int throws Failure uses alloc, mem:
    let holder: Holder = try make(fail)
    return holder.cb()
func main() -> Int:
    return 0
`

func checkedClosureThrowingFrameV12(
	t *testing.T,
	source string,
) *semantics.CheckedProgram {
	t.Helper()
	file, err := frontend.ParseFile(
		[]byte(source),
		"closure-throwing-frame-v12.tetra",
	)
	if err != nil {
		t.Fatal(err)
	}
	checked, err := semantics.CheckWorldOpt(&module.World{
		EntryModule: file.Module,
		Files:       []*frontend.FileAST{file},
		ByModule:    map[string]*frontend.FileAST{file.Module: file},
	}, semantics.CheckOptions{
		RequireMain: true, CanonicalAggregateReleaseV1: true,
		ExplicitMemoryRuntimeV2: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	return checked
}

func TestThrowingClosureFramePLIRV12(t *testing.T) {
	for _, row := range []struct {
		name   string
		source string
	}{
		{name: "slice-scope-exit", source: closureThrowingFrameSourceV12},
		{name: "string-scope-exit", source: closureThrowingStringFrameSourceV12},
	} {
		t.Run(row.name, func(t *testing.T) {
			verifyClosureThrowingFramePLIRV12(t, checkedClosureThrowingFrameV12(t, row.source))
		})
	}
}

func verifyClosureThrowingFramePLIRV12(
	t *testing.T,
	checked *semantics.CheckedProgram,
) {
	t.Helper()
	program, err := FromCheckedProgram(checked)
	if err != nil {
		t.Fatal(err)
	}
	if err := VerifyProgram(program); err != nil {
		t.Fatal(err)
	}
	var makeFn, workFn *Function
	for index := range program.Funcs {
		if program.Funcs[index].Name == "work" {
			workFn = &program.Funcs[index]
		}
	}
	producerName := ""
	if workFn != nil {
		for _, op := range workFn.Ops {
			if op.Kind == OpCall && op.CallDispatch == CallDispatchDirect &&
				!op.CallNoUnwind && len(op.Outputs) == 2 {
				producerName = op.CallTarget
			}
		}
	}
	for index := range program.Funcs {
		if program.Funcs[index].Name == producerName {
			makeFn = &program.Funcs[index]
		}
	}
	if makeFn == nil || workFn == nil || producerName == "" {
		t.Fatalf("missing functions make=%v work=%v", makeFn != nil, workFn != nil)
	}
	callerBinding := ""
	for _, binding := range workFn.ReleaseBindings {
		if strings.HasPrefix(binding.ValueID, "local:holder.") &&
			strings.Contains(binding.TypeName, "__v7_closure_erased_") &&
			len(binding.Tokens) != 0 {
			callerBinding = binding.ID
		}
	}
	if callerBinding == "" {
		encoded, _ := json.MarshalIndent(workFn, "", "  ")
		t.Fatalf("throwing result lacks closure aggregate binding:\n%s", encoded)
	}
	producerBinding := ""
	for _, binding := range makeFn.ReleaseBindings {
		if (binding.TypeName == "[]u8" || binding.TypeName == "str") &&
			len(binding.Tokens) == 1 {
			producerBinding = binding.ID
		}
	}
	producerReturn, producerThrowCleanup := false, false
	for _, op := range makeFn.Ops {
		for _, use := range op.ReleaseUses {
			producerReturn = producerReturn || op.Kind == OpReturn &&
				use.Role == ReleaseUseTransfer && use.BindingID == producerBinding
		}
	}
	for _, cleanup := range makeFn.CleanupPlan {
		producerThrowCleanup = producerThrowCleanup ||
			cleanup.ReleaseBindingID == producerBinding && cleanup.Block == "if_then:0"
	}
	if producerBinding == "" || !producerReturn || !producerThrowCleanup {
		encoded, _ := json.MarshalIndent(makeFn, "", "  ")
		t.Fatalf("producer closure transfer or throw cleanup is incomplete:\n%s", encoded)
	}
	errorBlocks, successBlocks := map[string]bool{}, map[string]bool{}
	for _, block := range workFn.Blocks {
		errorBlocks[block.ID] = block.Kind == "try_error"
		successBlocks[block.ID] = block.Kind == "try_success"
	}
	callProduce, errorThrow, successReturn := false, false, false
	terminalReleases := 0
	for _, op := range workFn.Ops {
		for _, use := range op.ReleaseUses {
			callProduce = callProduce || op.Kind == OpCall && op.CallTarget == makeFn.Name &&
				use.Role == ReleaseUseProduce && use.BindingID == callerBinding
			if use.BindingID == callerBinding &&
				(use.Role == ReleaseUseDrop || use.Role == ReleaseUseTransfer) {
				terminalReleases++
			}
		}
		errorThrow = errorThrow || op.Kind == OpThrow && errorBlocks[op.Block]
		successReturn = successReturn || op.Kind == OpReturn && successBlocks[op.Block]
	}
	cleanupCount := 0
	for _, cleanup := range workFn.CleanupPlan {
		if cleanup.ReleaseBindingID == callerBinding {
			cleanupCount++
		}
	}
	terminalReleases += cleanupCount
	if !callProduce || !errorThrow || !successReturn || terminalReleases != 1 {
		encoded, _ := json.MarshalIndent(workFn, "", "  ")
		t.Fatalf("throwing closure success/error CFG is incomplete:\n%s", encoded)
	}
}

func TestThrowingClosureFrameRejectsForgedCFGV12(t *testing.T) {
	checked := checkedClosureThrowingFrameV12(t, closureThrowingFrameSourceV12)
	program, err := FromCheckedProgram(checked)
	if err != nil {
		t.Fatal(err)
	}
	descriptors := map[string]releasecontract.ReleaseDescriptorV1{}
	for _, descriptor := range program.ReleaseDescriptorPool.Descriptors {
		descriptors[descriptor.ID] = descriptor
	}
	var fn Function
	for _, candidate := range program.Funcs {
		if candidate.Name == "work" {
			fn = candidate
		}
	}
	if len(fn.ReleaseBindings) != 1 {
		t.Fatalf("work release bindings=%d, want 1", len(fn.ReleaseBindings))
	}
	binding := fn.ReleaseBindings[0]
	descriptor := descriptors[binding.DescriptorID]
	if descriptor.Layout.Kind != releasecontract.ReleaseLayoutEnum ||
		descriptor.Action.Kind != releasecontract.ReleaseActionChildren {
		t.Fatalf("throwing closure field descriptor = %+v", descriptor)
	}
	if err := verifyCanonicalReleaseLifecycleWithDescriptorsV1(fn, descriptors); err != nil {
		t.Fatalf("valid throwing closure lifecycle: %v", err)
	}
	rows := []struct {
		name   string
		mutate func(*Function)
	}{
		{name: "unwinding-disabled", mutate: func(fn *Function) {
			for index := range fn.Ops {
				if fn.Ops[index].Kind == OpCall && fn.Ops[index].CallTarget == "make" {
					fn.Ops[index].CallNoUnwind = true
				}
			}
		}},
		{name: "error-block-without-throw", mutate: func(fn *Function) {
			for index := range fn.Blocks {
				if fn.Blocks[index].Kind == "try_error" {
					fn.Blocks[index].Ops = nil
				}
			}
		}},
		{name: "forged-error-value", mutate: func(fn *Function) {
			for index := range fn.Ops {
				if fn.Ops[index].Kind == OpThrow {
					fn.Ops[index].Inputs = []string{"forged"}
				}
			}
		}},
	}
	for _, row := range rows {
		t.Run(row.name, func(t *testing.T) {
			forged := fn
			forged.Ops = append([]Operation(nil), fn.Ops...)
			forged.Blocks = append([]BasicBlock(nil), fn.Blocks...)
			row.mutate(&forged)
			if err := verifyCanonicalReleaseLifecycleWithDescriptorsV1(
				forged,
				descriptors,
			); err == nil {
				t.Fatal("forged throwing closure CFG was verified")
			}
		})
	}
}
