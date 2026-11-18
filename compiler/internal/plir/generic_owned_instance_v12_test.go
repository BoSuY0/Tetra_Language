package plir

import (
	"strings"
	"testing"

	"tetra_language/compiler/internal/frontend"
	"tetra_language/compiler/internal/module"
	"tetra_language/compiler/internal/semantics"
)

func genericOwnedLifecycleProgramV12(
	t *testing.T,
	source string,
) (*semantics.CheckedProgram, *Program) {
	t.Helper()
	file, err := frontend.ParseFile([]byte(source), "generic-owned-lifecycle-v12.tetra")
	if err != nil {
		t.Fatal(err)
	}
	checked, err := semantics.CheckWorldOpt(&module.World{
		EntryModule: file.Module,
		Files:       []*frontend.FileAST{file},
		ByModule:    map[string]*frontend.FileAST{file.Module: file},
	}, semantics.CheckOptions{
		RequireMain:                 true,
		CanonicalAggregateReleaseV1: true,
		ExplicitMemoryRuntimeV2:     true,
	})
	if err != nil {
		t.Fatal(err)
	}
	program, err := FromCheckedProgram(checked)
	if err != nil {
		t.Fatal(err)
	}
	if err := VerifyProgram(program); err != nil {
		t.Fatal(err)
	}
	return checked, program
}

const genericOwnedConstructorLifecycleSourceV12 = `struct Pair<A, B>:
    first: A
    second: B
enum TextPacket:
    case text(String)
    case empty
func make_pair<A, B>(first: consume A, second: consume B) -> Pair<A, B>:
    return Pair<A, B>(first: first, second: second)
func make_packet<T>(value: consume T) -> TextPacket:
    return TextPacket.text(value)
func step() -> Int uses alloc, mem:
    let pair_source: String = "pair".copy()
    let scalar: Int = 4
    let pair: Pair<String, Int> = make_pair(pair_source, scalar)
    let packet_source: String = "packet".copy()
    let packet: TextPacket = make_packet(packet_source)
    return pair.first.len - pair.second
func main() -> Int:
    return 0
`

func TestGenericOwnedConstructorLifecycleV12(t *testing.T) {
	checked, program := genericOwnedLifecycleProgramV12(
		t, genericOwnedConstructorLifecycleSourceV12,
	)
	proved := map[string]bool{}
	for _, fn := range checked.Funcs {
		if _, exact := semantics.CheckedInstantiatedOwnedConstructorReturnV12(
			fn, checked.FuncSigs, checked.Types, checked.ReleaseDescriptors,
		); exact {
			proved[fn.Name] = true
		}
	}
	if len(proved) != 2 {
		t.Fatalf("proved constructors = %v, want two", proved)
	}
	stepIndex := -1
	calls := 0
	for index := range program.Funcs {
		if program.Funcs[index].Name == "step" {
			stepIndex = index
		}
	}
	if stepIndex < 0 {
		t.Fatal("step PLIR function is absent")
	}
	for _, op := range program.Funcs[stepIndex].Ops {
		if op.Kind != OpCall || !proved[op.CallTarget] {
			continue
		}
		consume, produce := 0, 0
		for _, use := range op.ReleaseUses {
			switch use.Role {
			case ReleaseUseConsume:
				consume++
			case ReleaseUseProduce:
				produce++
			}
		}
		if consume != 1 || produce != 1 {
			t.Fatalf("constructor call uses = %#v", op.ReleaseUses)
		}
		calls++
	}
	if calls != 2 {
		t.Fatalf("constructor calls = %d, want 2", calls)
	}

	changed := false
	for index := range program.Funcs[stepIndex].Ops {
		op := &program.Funcs[stepIndex].Ops[index]
		if op.Kind != OpCall || !proved[op.CallTarget] {
			continue
		}
		kept := op.ReleaseUses[:0]
		for _, use := range op.ReleaseUses {
			if !changed && use.Role == ReleaseUseConsume {
				changed = true
				continue
			}
			kept = append(kept, use)
		}
		op.ReleaseUses = kept
		if changed {
			break
		}
	}
	if !changed {
		t.Fatal("constructor consume use was not found")
	}
	if err := VerifyProgram(program); err == nil ||
		!strings.Contains(err.Error(), "missing terminal") {
		t.Fatalf("constructor lifecycle tamper = %v", err)
	}
}

const genericOptionalPayloadLifecycleSourceV12 = `struct TextBox:
    value: String
func make_option<T>(value: consume T) -> T?:
    return value
func choose<T>(value: consume T, keep: Bool) -> T?:
    if keep:
        return value
    drop(value)
    return none
func step() -> Int uses alloc, mem:
    let box_source: TextBox = TextBox(value: "box".copy())
    let box: TextBox? = make_option(box_source)
    let bytes_source: []u8 = core.make_u8(8)
    let bytes: []u8? = choose(bytes_source, true)
    return 0
func main() -> Int:
    return 0
`

func TestGenericOptionalPayloadLifecycleV12(t *testing.T) {
	checked, program := genericOwnedLifecycleProgramV12(
		t, genericOptionalPayloadLifecycleSourceV12,
	)
	proofs := map[string]semantics.OptionalPayloadReturnProofV12{}
	for _, fn := range checked.Funcs {
		proof, exact := semantics.CheckedOptionalPayloadReturnV12(
			fn, checked.FuncSigs, checked.Types, checked.ReleaseDescriptors,
		)
		if exact {
			proofs[fn.Name] = proof
		}
	}
	if len(proofs) != 2 {
		t.Fatalf("optional payload proofs = %v, want two", proofs)
	}
	returns := 0
	changed := false
	for functionIndex := range program.Funcs {
		fn := &program.Funcs[functionIndex]
		proof, proved := proofs[fn.Name]
		if !proved {
			continue
		}
		for opIndex := range fn.Ops {
			op := &fn.Ops[opIndex]
			if op.Kind != OpReturn || len(op.ReleaseUses) == 0 {
				continue
			}
			leaves, supported := semantics.OwnedReleaseGuardedLeavesV2(
				proof.ParameterType, checked.Types,
			)
			if !supported || len(leaves) != 1 {
				t.Fatalf("optional payload leaves = %#v", leaves)
			}
			descriptorID, err := semantics.OwnedAllocationDescriptorIDV1(
				leaves[0].TypeName,
			)
			if err != nil {
				t.Fatal(err)
			}
			if len(op.ReleaseUses) != 1 ||
				op.ReleaseUses[0].Role != ReleaseUseTransfer ||
				op.ReleaseUses[0].DescriptorID != descriptorID {
				t.Fatalf("optional return uses = %#v", op.ReleaseUses)
			}
			returns++
			if !changed {
				op.ReleaseUses = nil
				changed = true
			}
		}
	}
	if returns != 2 || !changed {
		t.Fatalf("optional payload returns = %d, tampered = %t", returns, changed)
	}
	err := VerifyProgram(program)
	if err == nil || !(strings.Contains(err.Error(), "missing terminal") ||
		strings.Contains(err.Error(), "is not released on every path")) {
		t.Fatalf("optional payload lifecycle tamper = %v", err)
	}
}
