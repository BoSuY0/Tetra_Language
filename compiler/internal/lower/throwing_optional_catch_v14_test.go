package lower

import (
	"strings"
	"testing"

	"tetra_language/compiler/internal/frontend"
	"tetra_language/compiler/internal/ir"
	"tetra_language/compiler/internal/memorypipeline"
	"tetra_language/compiler/internal/module"
	"tetra_language/compiler/internal/semantics"
)

func throwingOptionalCatchLowerSourceV14(cases, arms string) string {
	return strings.NewReplacer("CASES", cases, "ARMS", arms).Replace(`enum Failure:
CASES
func fill() -> []u8 uses alloc, mem:
    return core.make_u8(64)
func make(flag: Bool) -> []u8? throws Failure uses alloc, mem:
    if flag:
        throw Failure.stopped
    return fill()
func step(flag: Bool) -> Int uses alloc, mem:
    let value: []u8? = catch make(flag):
ARMS
    if let bytes = value:
        return bytes.len - 64
    return 0
func main() -> Int uses alloc, mem:
    return step(true) + step(false)
`)
}

type throwingOptionalCatchLoweredV14 struct {
	proof   *canonicalReleaseFunction
	fn      ir.IRFunc
	call    int
	binding canonicalReleaseBinding
}

func lowerThrowingOptionalCatchV14(t *testing.T, source string) throwingOptionalCatchLoweredV14 {
	t.Helper()
	file, err := frontend.ParseFile([]byte(source), "throwing-optional-catch-v14.tetra")
	if err != nil {
		t.Fatal(err)
	}
	checked, err := semantics.CheckWorldOpt(&module.World{
		EntryModule: file.Module, Files: []*frontend.FileAST{file},
		ByModule: map[string]*frontend.FileAST{file.Module: file},
	}, semantics.CheckOptions{
		RequireMain: true, CanonicalAggregateReleaseV1: true, ExplicitMemoryRuntimeV2: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	state, err := memorypipeline.Build(checked, memorypipeline.Options{Target: "linux-x64"})
	if err != nil {
		t.Fatal(err)
	}
	schedule, err := buildCanonicalReleaseProgram(checked, state.PLIR, state.Plan)
	if err != nil {
		t.Fatal(err)
	}
	result, err := lowerWithVerifiedPlan(checked, state.Plan, Options{
		Target: "linux-x64", CanonicalReleaseLowering: true, PhysicalOwnerTokenABI: true,
	}, schedule)
	if err != nil {
		t.Fatal(err)
	}
	if err := VerifyProgram(result.Program); err != nil {
		t.Fatal(err)
	}
	lowered := throwingOptionalCatchLoweredV14{call: -1}
	lowered.fn = findIRFuncByName(t, result.Program.Funcs, "step")
	lowered.proof = schedule.functions[lowered.fn.Name]
	if lowered.proof == nil {
		t.Fatal("step has no canonical release schedule")
	}
	for index, instr := range lowered.fn.Instrs {
		if instr.Kind == ir.IRCall && instr.Name == "make" {
			lowered.call = index
		}
	}
	matches := 0
	for _, binding := range lowered.proof.bindings {
		if binding.composite && strings.HasPrefix(binding.localName, "__catch_result") {
			lowered.binding = binding
			matches++
		}
	}
	if lowered.call < 0 || matches != 1 {
		t.Fatalf("call %d, catch result bindings %d", lowered.call, matches)
	}
	return lowered
}

// throwingOptionalCatchStoresV14 finds the stores into one catch binding
// local: the arm stores literal zero (a constant feeds the store), the
// success edge stores what the call returned. Each store pops the value the
// nearest unmatched push left, which a linear stack of sources tracks.
func throwingOptionalCatchStoresV14(
	lowered throwingOptionalCatchLoweredV14, local int, fromConst bool,
) []int {
	found := []int{}
	stack := []int{}
	for index := lowered.call + 1; index < len(lowered.fn.Instrs); index++ {
		instr := lowered.fn.Instrs[index]
		switch instr.Kind {
		case ir.IRConstI32, ir.IRLoadLocal:
			stack = append(stack, index)
			continue
		case ir.IRStoreLocal:
		default:
			stack = stack[:0]
			continue
		}
		if instr.HasOwnerToken || instr.ReleaseProducePlan != (ir.IRReleasePlanRefV1{}) {
			break
		}
		// A value left on the stack across a jump is a call result.
		isConst := false
		if len(stack) > 0 {
			isConst = lowered.fn.Instrs[stack[len(stack)-1]].Kind == ir.IRConstI32
			stack = stack[:len(stack)-1]
		}
		if instr.Local == local && isConst == fromConst {
			found = append(found, index)
		}
	}
	return found
}

func TestThrowingOptionalCatchStoredV14(t *testing.T) {
	for _, row := range []struct{ name, cases, arms string }{
		{"one case", "    case stopped",
			"    case Failure.stopped:\n        none"},
		{"two cases", "    case stopped\n    case busy",
			"    case Failure.stopped:\n        none\n    case Failure.busy:\n        none"},
		{"default arm", "    case stopped\n    case busy",
			"    case Failure.stopped:\n        none\n    case _:\n        none"},
	} {
		t.Run(row.name, func(t *testing.T) {
			lowered := lowerThrowingOptionalCatchV14(
				t, throwingOptionalCatchLowerSourceV14(row.cases, row.arms),
			)
			if !lowered.proof.throwingOptionalCatchStoredV14(
				lowered.fn, lowered.call, lowered.binding,
			) {
				t.Fatal("optional catch stores were not proved")
			}
			if err := lowered.proof.validateIR(lowered.fn); err != nil {
				t.Fatal(err)
			}
		})
	}
}

func TestThrowingOptionalCatchStoredTamperV14(t *testing.T) {
	lowered := lowerThrowingOptionalCatchV14(t, throwingOptionalCatchLowerSourceV14(
		"    case stopped\n    case busy",
		"    case Failure.stopped:\n        none\n    case Failure.busy:\n        none",
	))
	binding := lowered.binding
	token := binding.leaves[0].tokenLocal
	successToken := throwingOptionalCatchStoresV14(lowered, token, false)
	armToken := throwingOptionalCatchStoresV14(lowered, token, true)
	successValue := throwingOptionalCatchStoresV14(lowered, binding.local, false)
	armTag := throwingOptionalCatchStoresV14(lowered, binding.local+2, true)
	if len(successToken) != 1 || len(armToken) != 2 || len(successValue) != 1 ||
		len(armTag) != 2 {
		t.Fatalf("store sites: token %v/%v value %v tag %v",
			successToken, armToken, successValue, armTag)
	}
	for _, row := range []struct {
		name   string
		tamper func([]ir.IRInstr)
	}{
		{"missing success token store", func(instrs []ir.IRInstr) {
			instrs[successToken[0]].Local = instrs[successToken[0]-1].Local
		}},
		{"wrong success value slot", func(instrs []ir.IRInstr) {
			instrs[successValue[0]].Local = binding.local + 1
		}},
		{"nonzero none tag", func(instrs []ir.IRInstr) {
			instrs[armTag[1]-1].Imm = 1
		}},
		{"nonzero none token", func(instrs []ir.IRInstr) {
			instrs[armToken[0]-1].Imm = 7
		}},
		{"token stored on the error edge", func(instrs []ir.IRInstr) {
			instrs[armToken[1]-1] = instrs[successToken[0]-1]
		}},
		{"missing none tag store", func(instrs []ir.IRInstr) {
			instrs[armTag[0]].Local = binding.local + binding.slots + 8
		}},
		{"call consumes in the region", func(instrs []ir.IRInstr) {
			instrs[successToken[0]-1] = ir.IRInstr{Kind: ir.IRCall, Name: "fill"}
		}},
	} {
		t.Run(row.name, func(t *testing.T) {
			fn := lowered.fn
			fn.Instrs = append([]ir.IRInstr(nil), lowered.fn.Instrs...)
			row.tamper(fn.Instrs)
			if lowered.proof.throwingOptionalCatchStoredV14(fn, lowered.call, binding) {
				t.Fatal("tampered optional catch stores were proved")
			}
		})
	}
	t.Run("other binding", func(t *testing.T) {
		other := binding
		other.localName = "value"
		if lowered.proof.throwingOptionalCatchStoredV14(lowered.fn, lowered.call, other) {
			t.Fatal("a binding the checked catch does not name was proved")
		}
	})
}
