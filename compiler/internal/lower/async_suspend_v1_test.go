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

func TestAsyncOwnedCleanupFramesLowerPhysicalAuthorityV1(t *testing.T) {
	for _, test := range []struct {
		name, source, function, target, role string
	}{
		{
			name: "adopt_owned_result",
			source: `
async func make_async() -> []u8 uses alloc, mem:
    return make_u8(2)
async func exercise() -> Int uses alloc, mem:
    let xs: []u8 = await make_async()
    return xs.len - 2
func main() -> Int:
    return 0
`,
			function: "exercise",
			target:   "make_async",
			role:     ir.IRAsyncFrameBindingAdoptV1,
		},
		{
			name: "capture_live_owner",
			source: `
async func step() -> Int:
    return 0
async func work() -> Int uses alloc, mem:
    let xs: []u8 = make_u8(2)
    let n: Int = await step()
    return xs.len - 2 + n
func main() -> Int:
    return 0
`,
			function: "work",
			target:   "step",
			role:     ir.IRAsyncFrameBindingCaptureV1,
		},
		{
			name: "transfer_consume_argument",
			source: `
async func sink(xs: consume []u8) -> Int uses alloc, mem:
    return xs.len - 2
async func exercise() -> Int uses alloc, mem:
    let xs: []u8 = make_u8(2)
    return await sink(xs)
func main() -> Int:
    return 0
`,
			function: "exercise",
			target:   "sink",
			role:     ir.IRAsyncFrameBindingTransferV1,
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			checked, state := aggregateDataflowCheckedStateV1(t, test.source, true)
			result, err := LowerPlannedProgram(checked, state.Plan, Options{
				Target: "linux-x64", CanonicalReleaseLowering: true,
				PhysicalOwnerTokenABI: true,
			})
			if err != nil {
				t.Fatalf("LowerPlannedProgram: %v", err)
			}
			fn := findIRFuncByName(t, result.Program.Funcs, test.function)
			found := false
			for index := range fn.Instrs {
				call := &fn.Instrs[index]
				if call.Kind != ir.IRCall || call.Name != test.target ||
					!call.HasAsyncSuspendPoint {
					continue
				}
				point := call.AsyncSuspendPoint
				if point.LogicalFrameLayoutDigest == "" ||
					point.PhysicalFrameLayoutDigest == "" ||
					point.TerminalPolicy != ir.IRAsyncFrameTerminalPolicyV1 {
					t.Fatalf("physical async frame = %#v", point)
				}
				for _, binding := range point.ReleaseBindings {
					if binding.Role == test.role && len(binding.TokenLocals) != 0 &&
						(binding.TokenIsLiveState || len(binding.LiveStateLocals) != 0) {
						found = true
					}
				}
				call.AsyncSuspendPoint.PhysicalFrameLayoutDigest = "async-ir-frame:sha256:bad"
				if err := VerifyProgram(result.Program); err == nil ||
					!strings.Contains(err.Error(), "stale physical frame layout") {
					t.Fatalf("tampered physical frame error = %v", err)
				}
			}
			if !found {
				t.Fatalf("missing lowered async frame role %q", test.role)
			}
		})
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
