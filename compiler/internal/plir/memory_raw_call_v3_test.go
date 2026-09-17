package plir

import (
	"testing"

	"tetra_language/compiler/internal/semantics"
)

const rawOwnerCallSourceV3 = `
func accept(v: consume raw.Allocation, a: consume raw.Allocator, m: cap.mem) -> Int uses mem:
    unsafe:
        let result = core.free_raw(v, m)
        drop(result)
    return 0
func worker() -> Int throws raw.AllocateError uses capability, mem:
    unsafe:
        let m = core.cap_mem()
        let a = core.memrt_allocator(m)
        let v = try core.allocate_raw(raw.Layout{bytes: 19, alignment: 8}, a, m)
        let answer = accept(v, a, m)
        return answer
func main() -> Int:
    return 0
`

func TestRawOwnerCallV3SourceHasBoundCalleeAndConsumeEvents(t *testing.T) {
	checked := checkedProgram(t, rawOwnerCallSourceV3)
	contract, contractErr := semantics.ProjectFunctionContractV1("accept", checked.FuncSigs["accept"])
	if !semantics.MemoryRawOwnerCallContractV3(contract, false) {
		t.Fatalf("callee contract rejected: %+v; err=%v; local=%v", contract, contractErr,
			checked.FuncSigs["accept"].ReleaseContractLocal)
	}
	program, err := FromCheckedProgram(checked)
	if err != nil {
		t.Fatal(err)
	}
	fn := findPLIRFunction(t, program, "worker")
	if err := verifyCanonicalRawTryReleaseV1(fn, program.ReleaseDescriptorPool); err != nil {
		t.Fatal(err)
	}
	if err := VerifyProgram(program); err != nil {
		t.Fatal(err)
	}
	for _, op := range fn.Ops {
		if op.CallTarget != "accept" {
			continue
		}
		if op.RawCall == nil || op.RawCall.Summary == nil || len(op.ReleaseUses) != 2 {
			t.Fatal("source call lost its callee contract or ownership events")
		}
		return
	}
	t.Fatal("missing source owner call")
}

func TestRawOwnerCallV3RejectsForgedCallProof(t *testing.T) {
	for _, mutation := range []string{"no-metadata", "no-summary", "no-contract", "wrong-target",
		"wrong-root", "wrong-ownership", "wrong-input", "missing-input", "extra-input",
		"wrong-output", "missing-consume", "extra-consume", "swapped-consumes", "wrong-role",
		"guarded-consume", "read-after-call", "missing-callee", "callee-without-lifecycle"} {
		t.Run(mutation, func(t *testing.T) {
			program, index := rawTryProgramV1(t, rawOwnerCallSourceV3)
			fn := &program.Funcs[index]
			var call *Operation
			for i := range fn.Ops {
				if fn.Ops[i].RawCall != nil {
					call = &fn.Ops[i]
				}
			}
			if call == nil {
				t.Fatal("missing owner call")
			}
			switch mutation {
			case "no-metadata":
				call.RawCall = nil
			case "no-summary":
				call.RawCall.Summary = nil
			case "no-contract":
				call.RawCall.Summary.SemanticContract = nil
			case "wrong-target":
				call.CallTarget = "foreign"
			case "wrong-root":
				call.RawCall.Summary.ParamReleaseDescriptors[0] = nil
			case "wrong-ownership":
				call.RawCall.Summary.ParamOwnership[0] = "borrow"
			case "wrong-input":
				call.Inputs[0] = "a"
			case "missing-input":
				call.Inputs = call.Inputs[:2]
			case "extra-input":
				call.Inputs = append(call.Inputs, "v")
			case "wrong-output":
				call.Outputs[0] = "local:v"
			case "missing-consume":
				call.ReleaseUses = call.ReleaseUses[:1]
			case "extra-consume":
				call.ReleaseUses = append(call.ReleaseUses, call.ReleaseUses[0])
			case "swapped-consumes":
				call.ReleaseUses[0], call.ReleaseUses[1] = call.ReleaseUses[1], call.ReleaseUses[0]
			case "wrong-role":
				call.ReleaseUses[0].Role = ReleaseUseDrop
			case "guarded-consume":
				call.ReleaseUses[0].GuardIDs = []string{"forged"}
			case "read-after-call":
				for i := range fn.Ops {
					if fn.Ops[i].Kind == OpReturn {
						fn.Ops[i].Inputs = []string{"v"}
					}
				}
			case "missing-callee":
				for i := range program.Funcs {
					if program.Funcs[i].Name == "accept" {
						program.Funcs = append(program.Funcs[:i], program.Funcs[i+1:]...)
						break
					}
				}
			case "callee-without-lifecycle":
				for i := range program.Funcs {
					if program.Funcs[i].Name == "accept" {
						program.Funcs[i].ReleaseBindings = nil
					}
				}
			}
			if err := VerifyProgram(program); err == nil {
				t.Fatal("forged ownership call passed program verification")
			}
		})
	}
}

func TestRawOwnerCallV3RejectsBorrowedAliasOfConsumedArgument(t *testing.T) {
	const source = `
func accept(a: consume raw.Allocator, b: borrow raw.Allocator) -> Int uses mem:
    return 0
func worker() -> Int uses capability, mem:
    unsafe:
        let m = core.cap_mem()
        let a = core.memrt_allocator(m)
        let b = core.memrt_allocator(m)
        let answer = accept(a, b)
        return answer
func main() -> Int:
    return 0
`
	program, index := rawTryProgramV1(t, source)
	fn := &program.Funcs[index]
	for i := range fn.Ops {
		if fn.Ops[i].RawCall != nil {
			fn.Ops[i].Inputs[1] = fn.Ops[i].Inputs[0]
		}
	}
	if ReleaseLifecycleHasCanonicalRawTryV1(*fn, program.ReleaseDescriptorPool) {
		t.Fatal("consume and borrow aliases crossed the same call")
	}
	if err := VerifyProgram(program); err == nil {
		t.Fatal("program accepted aliased raw owner transport")
	}
}

func TestRawOwnerCallV3CannotEraseForwarderContract(t *testing.T) {
	const source = `
func accept(a: consume raw.Allocator) -> Int uses mem:
    return 0
func worker(a: consume raw.Allocator) -> Int uses mem:
    let answer = accept(a)
    return answer
func main() -> Int:
    return 0
`
	program, index := rawTryProgramV1(t, source)
	for i := range program.Funcs[index].Ops {
		program.Funcs[index].Ops[i].RawCall = nil
	}
	if err := verifyRawOwnerCallTargetsV3(program); err == nil {
		t.Fatal("a forwarder erased its binding to the actual callee")
	}
	if err := VerifyProgram(program); err == nil {
		t.Fatal("program accepted an unbound forwarding call")
	}
}

func TestRawOwnerCallV3AuthenticatesBorrowedEntry(t *testing.T) {
	const source = `
func accept(v: consume raw.Allocation, a: borrow raw.Allocator, m: cap.mem) -> Int uses mem:
    unsafe:
        let result = core.free_raw(v, m)
        drop(result)
    return 0
func worker(v: consume raw.Allocation, a: borrow raw.Allocator, m: cap.mem) -> Int uses mem:
    let answer = accept(v, a, m)
    return answer
func main() -> Int:
    return 0
`
	program, index := rawTryProgramV1(t, source)
	fn := &program.Funcs[index]
	for i := range fn.Values {
		if fn.Values[i].ID == "param:a" {
			fn.Values[i].ID = "local:forged"
		}
	}
	for i := range fn.Ops {
		if fn.Ops[i].RawCall != nil {
			fn.Ops[i].Inputs[1] = "forged"
		}
	}
	if ReleaseLifecycleHasCanonicalRawTryV1(*fn, program.ReleaseDescriptorPool) {
		t.Fatal("an unbound allocator replaced the borrowed parameter")
	}
	if err := VerifyProgram(program); err == nil {
		t.Fatal("program accepted an unauthenticated borrowed allocator")
	}
}

func TestRawOwnerCallV3RejectsTransferOfRecoveredSameFrameOwner(t *testing.T) {
	source := rawMatchSourceV1 + `
func take(value: consume raw.Allocation) -> Int uses mem:
    drop(value)
    return 0
`
	program, index := rawTryProgramV1(t, source)
	fn := &program.Funcs[index]
	callee := findPLIRFunction(t, program, "take")
	fn.Values = append(fn.Values, Value{ID: "local:answer", Type: "i32", Kind: ValueLocal})
	found := false
	for i := range fn.Ops {
		op := &fn.Ops[i]
		if op.Kind != OpRelease || len(op.Inputs) != 1 || op.Inputs[0] != "returned_again" {
			continue
		}
		found = true
		op.Kind, op.CallDispatch, op.CallTarget = OpCall, CallDispatchDirect, "take"
		op.RawCall = &RawCallV3{Summary: callee.Summary}
		op.Outputs = []string{"local:answer"}
		op.ReleaseUses[0].Role = ReleaseUseConsume
	}
	if !found {
		t.Fatal("missing recovered owner drop")
	}
	if ReleaseLifecycleHasCanonicalRawTryV1(*fn, program.ReleaseDescriptorPool) {
		t.Fatal("rejected owner escaped its originating frame through a forged raw call")
	}
}
