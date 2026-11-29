package plir

import (
	"strings"
	"testing"

	"tetra_language/compiler/internal/semantics"
)

const genericGuardedDropLifecycleSourceV12 = `enum TextPacket:
    case text(String)
    case empty
func discard<T>(value: consume T) -> Int:
    drop(value)
    return 0
func step(i: Int) -> Int uses alloc, mem:
    let value: TextPacket = TextPacket.text("hello".copy())
    return discard(value)
func main() -> Int:
    return 0
`

const genericGuardedConstructorLifecycleSourceV12 = `enum TextPacket:
    case text(String)
    case empty
struct Box<T>:
    value: T
func wrap<T>(value: consume T) -> Box<T>:
    return Box<T>(value: value)
func step(i: Int) -> Int uses alloc, mem:
    let packet: TextPacket = TextPacket.text("hello".copy())
    let value: Box<TextPacket> = wrap(packet)
    match value.value:
    case TextPacket.text(text):
        return text.len - 5
    case TextPacket.empty:
        return 1
func main() -> Int:
    return 0
`

const genericEnumCollectionSingletonLifecycleSourceV12 = `enum TextPacket:
    case text(String)
    case empty
func singleton<T>(value: consume T) -> []T uses alloc, mem:
    var values: []T = core.collection_new<T>(1)
    values[0] = value
    return values
func step(i: Int) -> Int uses alloc, mem:
    let packet: TextPacket = TextPacket.text("hello".copy())
    let values: []TextPacket = singleton(packet)
    let item: TextPacket = values[0]
    match item:
    case TextPacket.text(text):
        return text.len - 5
    case TextPacket.empty:
        return 1
func main() -> Int:
    return 0
`

func plirFunctionByNameV12(
	t *testing.T,
	program *Program,
	name string,
) *Function {
	t.Helper()
	var matched *Function
	for index := range program.Funcs {
		if program.Funcs[index].Name != name {
			continue
		}
		if matched != nil {
			t.Fatalf("PLIR function %q is duplicated", name)
		}
		matched = &program.Funcs[index]
	}
	if matched == nil {
		t.Fatalf("PLIR function %q is absent", name)
	}
	return matched
}

func TestGenericGuardedAggregateDropLifecycleV12(t *testing.T) {
	checked, program := genericOwnedLifecycleProgramV12(
		t, genericGuardedDropLifecycleSourceV12,
	)
	var discard semantics.CheckedFunc
	matches := 0
	for _, fn := range checked.Funcs {
		if fn.Name == "discard__T_TextPacket" {
			discard, matches = fn, matches+1
		}
	}
	proof, exact := semantics.CheckedInstantiatedOwnedAggregateDropV12(
		discard,
		checked.FuncSigs,
		checked.Types,
		checked.ReleaseDescriptors,
	)
	if matches != 1 || !exact || len(proof.Leaves) != 1 {
		t.Fatalf("guarded aggregate drop proof = %#v", proof)
	}
	fn := plirFunctionByNameV12(t, program, discard.Name)
	if len(fn.ReleaseBindings) != 1 {
		t.Fatalf("guarded aggregate drop bindings = %#v", fn.ReleaseBindings)
	}
	binding := fn.ReleaseBindings[0]
	if binding.ValueID != "param:value" || binding.TypeName != proof.ParameterType ||
		binding.DescriptorID != proof.ParameterDescriptorID || len(binding.Tokens) != 1 ||
		strings.ReplaceAll(binding.Tokens[0].LeafPath, "/", ".") !=
			proof.Leaves[0].Path {
		t.Fatalf("guarded aggregate drop binding = %#v", binding)
	}
	dropIndex := -1
	for index := range fn.Ops {
		op := &fn.Ops[index]
		if op.Kind != OpRelease || op.Source != sourceString(proof.DropPosition) {
			continue
		}
		if dropIndex >= 0 || len(op.ReleaseUses) != 1 ||
			op.ReleaseUses[0].Role != ReleaseUseDrop ||
			op.ReleaseUses[0].BindingID != binding.ID ||
			op.ReleaseUses[0].DescriptorID != proof.ParameterDescriptorID ||
			len(op.ReleaseUses[0].GuardIDs) != 1 {
			t.Fatalf("guarded aggregate drop operation = %#v", op)
		}
		dropIndex = index
	}
	if dropIndex < 0 {
		t.Fatal("guarded aggregate drop operation is absent")
	}
	fn.Ops[dropIndex].ReleaseUses = nil
	if err := VerifyProgram(program); err == nil ||
		!strings.Contains(err.Error(), "missing terminal") {
		t.Fatalf("guarded aggregate drop tamper = %v", err)
	}
}

func TestGenericGuardedConstructorLifecycleV12(t *testing.T) {
	checked, program := genericOwnedLifecycleProgramV12(
		t, genericGuardedConstructorLifecycleSourceV12,
	)
	var caller semantics.CheckedFunc
	matches := 0
	for _, fn := range checked.Funcs {
		if fn.Name == "step" {
			caller, matches = fn, matches+1
		}
	}
	proof, exact := semantics.CheckedInstantiatedOwnedConstructorCallV12(
		caller, checked,
	)
	if matches != 1 || !exact || len(proof.Return.Leaves) != 1 {
		t.Fatalf("guarded constructor call proof = %#v", proof)
	}
	leaf := proof.Return.Leaves[0]
	fn := plirFunctionByNameV12(t, program, caller.Name)
	callIndex := -1
	var consume ReleaseUseV1
	var produce ReleaseUseV1
	for index := range fn.Ops {
		op := &fn.Ops[index]
		if op.Kind != OpCall || op.CallTarget != proof.CalleeName ||
			op.Source != sourceString(proof.CallPosition) {
			continue
		}
		if callIndex >= 0 || len(op.Outputs) != 2 ||
			op.Outputs[1] != "local:value.value.text.0" {
			t.Fatalf("guarded constructor call operation = %#v", op)
		}
		for _, use := range op.ReleaseUses {
			switch use.Role {
			case ReleaseUseConsume:
				consume = use
			case ReleaseUseProduce:
				produce = use
			}
		}
		if len(op.ReleaseUses) != 2 || consume.BindingID == "" ||
			produce.BindingID == "" || consume.BindingID == produce.BindingID ||
			consume.DescriptorID != leaf.LeafDescriptorID ||
			produce.DescriptorID != leaf.LeafDescriptorID {
			t.Fatalf("guarded constructor call uses = %#v", op.ReleaseUses)
		}
		callIndex = index
	}
	if callIndex < 0 {
		t.Fatal("guarded constructor call operation is absent")
	}
	resultBindings := 0
	for _, binding := range fn.ReleaseBindings {
		if binding.ID != produce.BindingID {
			continue
		}
		if binding.ValueID != "local:value.value.text.0" ||
			binding.TypeName != leaf.TypeName ||
			binding.DescriptorID != leaf.LeafDescriptorID ||
			len(binding.Tokens) != 1 || binding.Tokens[0].LeafPath != "" {
			t.Fatalf("guarded constructor result binding = %#v", binding)
		}
		resultBindings++
	}
	if resultBindings != 1 {
		t.Fatalf("guarded constructor result bindings = %d", resultBindings)
	}
	kept := fn.Ops[callIndex].ReleaseUses[:0]
	for _, use := range fn.Ops[callIndex].ReleaseUses {
		if use.Role != ReleaseUseProduce {
			kept = append(kept, use)
		}
	}
	fn.Ops[callIndex].ReleaseUses = kept
	if err := VerifyProgram(program); err == nil {
		t.Fatal("guarded constructor lifecycle accepted a missing result birth")
	}
}

func TestGenericEnumCollectionSingletonLifecycleV12(t *testing.T) {
	checked, program := genericOwnedLifecycleProgramV12(
		t, genericEnumCollectionSingletonLifecycleSourceV12,
	)
	var instance semantics.CheckedFunc
	matches := 0
	for _, fn := range checked.Funcs {
		if fn.Name == "singleton__T_TextPacket" {
			instance, matches = fn, matches+1
		}
	}
	proof, exact := semantics.CheckedInstantiatedEnumCollectionSingletonV12(
		instance, checked.FuncSigs, checked.Types, checked.ReleaseDescriptors,
	)
	if matches != 1 || !exact {
		t.Fatalf("enum collection singleton proof = %#v", proof)
	}
	callee := plirFunctionByNameV12(t, program, instance.Name)
	var parameterBinding, collectionBinding string
	for _, binding := range callee.ReleaseBindings {
		switch {
		case binding.ValueID == "param:"+proof.ParameterName &&
			binding.TypeName == proof.ParameterType &&
			binding.DescriptorID == proof.ElementDescriptorID && len(binding.Tokens) == 1:
			parameterBinding = binding.ID
		case binding.TypeName == proof.CollectionType &&
			binding.DescriptorID == proof.ReturnDescriptorID && len(binding.Tokens) == 1:
			collectionBinding = binding.ID
		}
	}
	if parameterBinding == "" || collectionBinding == "" ||
		parameterBinding == collectionBinding {
		t.Fatalf("enum collection singleton bindings = %#v", callee.ReleaseBindings)
	}
	putIndex, returnIndex := -1, -1
	for index := range callee.Ops {
		op := &callee.Ops[index]
		switch {
		case op.Kind == OpIndexStore && op.Source == sourceString(proof.PutPosition):
			if putIndex >= 0 || len(op.ReleaseUses) != 1 ||
				op.ReleaseUses[0].Role != ReleaseUseTransfer ||
				op.ReleaseUses[0].BindingID != parameterBinding ||
				op.ReleaseUses[0].DescriptorID != proof.ElementDescriptorID ||
				len(op.ReleaseUses[0].GuardIDs) != 1 {
				t.Fatalf("enum collection singleton put = %#v", op)
			}
			putIndex = index
		case op.Kind == OpReturn && op.Source == sourceString(proof.ReturnPosition):
			if returnIndex >= 0 || len(op.ReleaseUses) != 1 ||
				op.ReleaseUses[0].Role != ReleaseUseTransfer ||
				op.ReleaseUses[0].BindingID != collectionBinding ||
				op.ReleaseUses[0].DescriptorID != proof.ReturnDescriptorID {
				t.Fatalf("enum collection singleton return = %#v", op)
			}
			returnIndex = index
		}
	}
	if putIndex < 0 || returnIndex < 0 || putIndex >= returnIndex {
		t.Fatalf("enum collection singleton put/return = %d/%d", putIndex, returnIndex)
	}
	caller := plirFunctionByNameV12(t, program, "step")
	callIndex, takeIndex := -1, -1
	for index := range caller.Ops {
		op := &caller.Ops[index]
		if op.Kind == OpCall && op.CallTarget == instance.Name {
			consume, produce := 0, 0
			for _, use := range op.ReleaseUses {
				if use.Role == ReleaseUseConsume {
					consume++
				}
				if use.Role == ReleaseUseProduce &&
					use.DescriptorID == proof.ReturnDescriptorID {
					produce++
				}
			}
			if callIndex >= 0 || consume != 1 || produce != 1 {
				t.Fatalf("enum collection singleton call = %#v", op)
			}
			callIndex = index
		}
		if op.Kind == OpIndexLoad && len(op.ReleaseUses) == 1 &&
			op.ReleaseUses[0].Role == ReleaseUseProduce &&
			op.ReleaseUses[0].DescriptorID == proof.ElementDescriptorID {
			if takeIndex >= 0 || len(op.ReleaseUses[0].GuardIDs) != 1 {
				t.Fatalf("enum collection singleton take = %#v", op)
			}
			takeIndex = index
		}
	}
	if callIndex < 0 || takeIndex <= callIndex {
		t.Fatalf("enum collection singleton call/take = %d/%d", callIndex, takeIndex)
	}
	callee.Ops[putIndex].ReleaseUses = nil
	if err := VerifyProgram(program); err == nil {
		t.Fatal("enum collection singleton lifecycle accepted a missing element transfer")
	}
}
