package plir

import (
	"strings"
	"testing"

	"tetra_language/compiler/internal/semantics"
)

const genericInoutReplaceLifecycleSourceV12 = `struct Box<T>:
    value: T
func install<T>(box: inout Box<T>, value: consume T) -> Int:
    box.value = value
    return 0
func step(i: Int) -> Int uses alloc, mem:
    var box: Box<String> = Box<String>(value: "old".copy())
    let replacement: String = "newer".copy()
    let status: Int = install(box, replacement)
    return status + box.value.len - 5
func main() -> Int:
    return 0
`

func TestGenericInoutOwnedFieldReplaceLifecycleV12(t *testing.T) {
	checked, program := genericOwnedLifecycleProgramV12(
		t,
		genericInoutReplaceLifecycleSourceV12,
	)
	var instance semantics.CheckedFunc
	instanceMatches := 0
	for _, fn := range checked.Funcs {
		if fn.Name == "install__T_str" {
			instance, instanceMatches = fn, instanceMatches+1
		}
	}
	proof, exact := semantics.CheckedInstantiatedInoutOwnedFieldReplaceV12(
		instance,
		checked.FuncSigs,
		checked.Types,
		checked.ReleaseDescriptors,
	)
	if instanceMatches != 1 || !exact {
		t.Fatalf("inout owned field replacement proof = %#v", proof)
	}
	instanceIndex, callerIndex := -1, -1
	for index := range program.Funcs {
		switch program.Funcs[index].Name {
		case instance.Name:
			instanceIndex = index
		case "step":
			callerIndex = index
		}
	}
	if instanceIndex < 0 || callerIndex < 0 {
		t.Fatalf("inout owned field replacement functions = %d/%d",
			instanceIndex, callerIndex)
	}
	instancePLIR := &program.Funcs[instanceIndex]
	bindings := make(map[string]ReleaseBindingV1, len(instancePLIR.ReleaseBindings))
	for _, binding := range instancePLIR.ReleaseBindings {
		bindings[binding.ID] = binding
	}
	dropIndex, assignIndex, returnIndex := -1, -1, -1
	for index := range instancePLIR.Ops {
		op := &instancePLIR.Ops[index]
		switch op.Kind {
		case OpRelease:
			if len(op.ReleaseUses) == 1 && op.ReleaseUses[0].Role == ReleaseUseDrop &&
				bindings[op.ReleaseUses[0].BindingID].ValueID == "param:box.value" {
				dropIndex = index
			}
		case OpAssign:
			transfer, produce := 0, 0
			for _, use := range op.ReleaseUses {
				switch {
				case use.Role == ReleaseUseTransfer &&
					bindings[use.BindingID].ValueID == "param:value":
					transfer++
				case use.Role == ReleaseUseProduce &&
					bindings[use.BindingID].ValueID == "local:box.value":
					produce++
				}
			}
			if transfer == 1 && produce == 1 && len(op.ReleaseUses) == 2 {
				assignIndex = index
			}
		case OpReturn:
			if len(op.ReleaseUses) == 1 &&
				op.ReleaseUses[0].Role == ReleaseUseTransfer &&
				bindings[op.ReleaseUses[0].BindingID].ValueID == "local:box.value" {
				returnIndex = index
			}
		}
	}
	if dropIndex < 0 || assignIndex < 0 || returnIndex < 0 ||
		dropIndex >= assignIndex || assignIndex >= returnIndex {
		t.Fatalf("inout owned field replacement lifecycle = %d/%d/%d",
			dropIndex, assignIndex, returnIndex)
	}
	callIndex := -1
	for index := range program.Funcs[callerIndex].Ops {
		op := &program.Funcs[callerIndex].Ops[index]
		if op.Kind != OpCall || op.CallTarget != instance.Name {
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
		if consume != 2 || produce != 1 || len(op.ReleaseUses) != 3 {
			t.Fatalf("inout owned field replacement call uses = %#v", op.ReleaseUses)
		}
		callIndex = index
	}
	if callIndex < 0 {
		t.Fatal("inout owned field replacement call is absent")
	}

	instancePLIR.Ops[dropIndex].ReleaseUses = nil
	if err := VerifyProgram(program); err == nil ||
		!strings.Contains(err.Error(), "missing terminal") {
		t.Fatalf("inout owned field replacement lifecycle tamper = %v", err)
	}
}
