package lower

import (
	"strings"
	"testing"

	"tetra_language/compiler/internal/ir"
)

func TestAsyncAwaitLowersToAuthenticatedSuspendResumePoint(t *testing.T) {
	checked := checkCallableProgram(t, `
async func worker(value: Int) -> Int
uses mem:
    return value

async func caller(value: Int) -> Int
uses mem:
    return await worker(value)

func main() -> Int:
    return 0
`)
	prog, err := lowerTestProgramWithOptions(checked, Options{Target: "linux-x64"})
	if err != nil {
		t.Fatalf("lower async suspend/resume: %v", err)
	}
	caller := findIRFuncByName(t, prog.Funcs, "caller")
	found := false
	for _, instr := range caller.Instrs {
		if instr.Kind != ir.IRCall || instr.Name != "worker" {
			continue
		}
		found = true
		point := instr.AsyncSuspendPoint
		if !instr.HasAsyncSuspendPoint || point.Schema != ir.IRAsyncSuspendPointSchemaV1 ||
			point.FrameStoresMemoryBinding || !point.ResumeReacquiresMemoryBinding ||
			point.MemoryProviderDigest == ([32]byte{}) ||
			point.CallerLogicalCallABIDigest != caller.LogicalCallABIDigest ||
			point.CallerPhysicalCallABIDigest != caller.CallABIDigest ||
			instr.RequirementUses&ir.IRRequirementTaskResultV1 == 0 {
			t.Fatalf("async suspend point = %#v; call=%#v; caller=%#v", point, instr, caller)
		}
	}
	if !found {
		t.Fatalf("caller has no awaited worker call: %#v", caller.Instrs)
	}
	if err := VerifyProgram(prog); err != nil {
		t.Fatalf("VerifyProgram: %v", err)
	}

	tampered := *prog
	tampered.Funcs = append([]ir.IRFunc(nil), prog.Funcs...)
	for function := range tampered.Funcs {
		if tampered.Funcs[function].Name != "caller" {
			continue
		}
		tampered.Funcs[function].Instrs = append([]ir.IRInstr(nil), tampered.Funcs[function].Instrs...)
		for index := range tampered.Funcs[function].Instrs {
			call := &tampered.Funcs[function].Instrs[index]
			if call.HasAsyncSuspendPoint {
				call.AsyncSuspendPoint.FrameStoresMemoryBinding = true
			}
		}
	}
	if err := VerifyProgram(&tampered); err == nil || !strings.Contains(err.Error(), "async suspend") {
		t.Fatalf("forgeable async frame verifier error = %v", err)
	}
}

func TestAsyncAwaitMarksEveryIndirectCallableTargetAsASuspendPoint(t *testing.T) {
	checked := checkCallableProgram(t, `
async func first(value: Int) -> Int
uses mem:
    return value

async func second(value: Int) -> Int
uses mem:
    return value

async func invoke(value: Int, cb: fn(Int) -> Int uses mem) -> Int
uses mem:
    return await cb(value)

async func call_first(value: Int) -> Int
uses mem:
    return await invoke(value, first)

async func call_second(value: Int) -> Int
uses mem:
    return await invoke(value, second)

func main() -> Int:
    return 0
`)
	prog, err := lowerTestProgramWithOptions(checked, Options{Target: "linux-x64"})
	if err != nil {
		t.Fatalf("lower indirect async suspend/resume: %v", err)
	}
	invoke := findIRFuncByName(t, prog.Funcs, "invoke")
	targets := map[string]bool{"first": false, "second": false}
	for _, instr := range invoke.Instrs {
		if _, ok := targets[instr.Name]; !ok || instr.Kind != ir.IRCall {
			continue
		}
		if !instr.HasAsyncSuspendPoint ||
			instr.RequirementUses&ir.IRRequirementTaskResultV1 == 0 {
			t.Fatalf("indirect target %q has no async suspend proof: %#v", instr.Name, instr)
		}
		targets[instr.Name] = true
	}
	for target, found := range targets {
		if !found {
			t.Fatalf("indirect async target %q was not lowered", target)
		}
	}
	if err := VerifyProgram(prog); err != nil {
		t.Fatalf("VerifyProgram: %v", err)
	}
}
