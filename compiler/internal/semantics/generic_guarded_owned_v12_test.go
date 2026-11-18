package semantics

import (
	"strings"
	"testing"

	"tetra_language/compiler/internal/frontend"
	"tetra_language/compiler/internal/module"
)

const genericGuardedDropSourceV12 = `enum TextPacket:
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

const genericGuardedConstructorSourceV12 = `enum TextPacket:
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

const genericEnumCollectionSingletonSourceV12 = `enum TextPacket:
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

func checkedFunctionByNameV12(
	t *testing.T,
	checked *CheckedProgram,
	name string,
) CheckedFunc {
	t.Helper()
	var matched CheckedFunc
	matches := 0
	for _, fn := range checked.Funcs {
		if fn.Name == name {
			matched, matches = fn, matches+1
		}
	}
	if matches != 1 {
		t.Fatalf("checked function %q matches = %d", name, matches)
	}
	return matched
}

func TestGenericGuardedAggregateDropProofV12(t *testing.T) {
	checked, _ := checkGenericOwnedInstanceV12(t, genericGuardedDropSourceV12)
	discard := checkedFunctionByNameV12(t, checked, "discard__T_TextPacket")
	step := checkedFunctionByNameV12(t, checked, "step")
	proof, exact := CheckedInstantiatedOwnedAggregateDropV12(
		discard,
		checked.FuncSigs,
		checked.Types,
		checked.ReleaseDescriptors,
	)
	if !exact || proof.ParameterName != "value" || proof.ParameterType != "TextPacket" ||
		proof.ParameterIndex != 0 || proof.ParameterDescriptorID == "" ||
		len(proof.Leaves) != 1 || proof.Leaves[0].Path != "text.0" ||
		proof.Leaves[0].TypeName != "str" || proof.Leaves[0].OwnerPath != "value.text.0" {
		t.Fatalf("guarded aggregate drop proof = %#v", proof)
	}
	if got := checked.FuncSigs[discard.Name].ReleaseLifecycleUnsupported; got != "" {
		t.Fatalf("guarded drop instance quarantine = %q", got)
	}
	if got := checked.FuncSigs[step.Name].ReleaseLifecycleUnsupported; got != "" {
		t.Fatalf("guarded drop caller quarantine = %q", got)
	}
	templateSig := checked.FuncSigs["discard"]
	if !templateSig.Generic || len(templateSig.ParamReleaseDescriptors) != 1 ||
		templateSig.ParamReleaseDescriptors[0] != nil {
		t.Fatalf("generic drop template descriptor = %#v", templateSig)
	}
	drop, ok := discard.Decl.Body[0].(*frontend.DropStmt)
	owners, recorded := discard.AggregateDropOwners[drop]
	if !ok || !recorded || owners == nil || len(owners) != 0 {
		t.Fatalf("guarded whole-root drop owners = %#v", owners)
	}
	bad := discard
	bad.AggregateDropOwners = make(
		map[*frontend.DropStmt][]string,
		len(discard.AggregateDropOwners),
	)
	for stmt, paths := range discard.AggregateDropOwners {
		bad.AggregateDropOwners[stmt] = paths
	}
	bad.AggregateDropOwners[drop] = nil
	if _, proved := CheckedInstantiatedOwnedAggregateDropV12(
		bad,
		checked.FuncSigs,
		checked.Types,
		checked.ReleaseDescriptors,
	); proved {
		t.Fatal("guarded aggregate drop accepted missing whole-root evidence")
	}
}

func TestGenericGuardedConstructorCallProofV12(t *testing.T) {
	checked, _ := checkGenericOwnedInstanceV12(t, genericGuardedConstructorSourceV12)
	constructor := checkedFunctionByNameV12(t, checked, "wrap__T_TextPacket")
	caller := checkedFunctionByNameV12(t, checked, "step")
	returnProof, returnExact := CheckedInstantiatedOwnedConstructorReturnV12(
		constructor,
		checked.FuncSigs,
		checked.Types,
		checked.ReleaseDescriptors,
	)
	callProof, callExact := CheckedInstantiatedOwnedConstructorCallV12(caller, checked)
	if !returnExact || !callExact || callProof.CalleeName != constructor.Name ||
		callProof.TargetName != "value" || callProof.CallPosition.Line <= 0 ||
		callProof.Return.ReturnDescriptorID != returnProof.ReturnDescriptorID ||
		len(returnProof.Leaves) != 1 {
		t.Fatalf("guarded constructor proofs = return %#v, call %#v",
			returnProof, callProof)
	}
	leaf := returnProof.Leaves[0]
	if leaf.ReturnPath != "value.text.0" || leaf.TypeName != "str" ||
		leaf.ParameterName != "value" || leaf.ParameterType != "TextPacket" ||
		leaf.ParameterPath != "text.0" || leaf.ParameterIndex != 0 ||
		leaf.ParameterDescriptorID == "" || leaf.LeafDescriptorID == "" ||
		leaf.ParameterDescriptorID == leaf.LeafDescriptorID {
		t.Fatalf("guarded constructor leaf = %#v", leaf)
	}
	if got := checked.FuncSigs[constructor.Name].ReleaseLifecycleUnsupported; got != "" {
		t.Fatalf("guarded constructor instance quarantine = %q", got)
	}
	if got := checked.FuncSigs[caller.Name].ReleaseLifecycleUnsupported; got != "" {
		t.Fatalf("guarded constructor caller quarantine = %q", got)
	}
	badCaller := caller
	badCaller.SumPayloadMatchMovesV3 = nil
	if _, proved := CheckedInstantiatedOwnedConstructorCallV12(badCaller, checked); proved {
		t.Fatal("guarded constructor call accepted missing payload-move evidence")
	}
}

func TestGenericEnumCollectionSingletonAdmissionV12(t *testing.T) {
	checked, _ := checkGenericOwnedInstanceV12(t, genericEnumCollectionSingletonSourceV12)
	instance := checkedFunctionByNameV12(t, checked, "singleton__T_TextPacket")
	caller := checkedFunctionByNameV12(t, checked, "step")
	proof, exact := CheckedInstantiatedEnumCollectionSingletonV12(
		instance, checked.FuncSigs, checked.Types, checked.ReleaseDescriptors,
	)
	if !exact || proof.FunctionName != instance.Name || proof.ParameterName != "value" ||
		proof.ParameterType != "TextPacket" || proof.ParameterIndex != 0 ||
		proof.CollectionName != "values" || proof.CollectionType != "[]TextPacket" ||
		proof.ParameterDescriptorID == "" ||
		proof.ParameterDescriptorID != proof.ElementDescriptorID ||
		proof.ReturnDescriptorID == "" || proof.ReturnDescriptorID == proof.ElementDescriptorID ||
		proof.PutPosition.Line <= 0 || proof.ReturnPosition.Line <= 0 ||
		instance.ReturnType != "[]TextPacket" ||
		checked.FuncSigs[instance.Name].ReleaseLifecycleUnsupported != "" ||
		checked.FuncSigs[caller.Name].ReleaseLifecycleUnsupported != "" {
		t.Fatalf("enum collection proof/signatures = %#v / %#v / %#v",
			proof, checked.FuncSigs[instance.Name], checked.FuncSigs[caller.Name])
	}
	template := checked.FuncSigs["singleton"]
	if !template.Generic || len(template.ParamReleaseDescriptors) != 1 ||
		template.ParamReleaseDescriptors[0] != nil || template.ReturnReleaseDescriptor != nil {
		t.Fatalf("enum collection template signature = %#v", template)
	}
	tampered := append(checked.ReleaseDescriptors[:0:0], checked.ReleaseDescriptors...)
	changed := false
	for index := range tampered {
		if tampered[index].ID == proof.ElementDescriptorID {
			tampered[index].EarlyReleaseSafe = !tampered[index].EarlyReleaseSafe
			changed = true
		}
	}
	if !changed {
		t.Fatal("enum collection element descriptor is absent")
	}
	if _, proved := CheckedInstantiatedEnumCollectionSingletonV12(
		instance, checked.FuncSigs, checked.Types, tampered,
	); proved {
		t.Fatal("enum collection proof accepted a changed element descriptor")
	}
	badInstance := instance
	badInstance.Locals = make(map[string]LocalInfo, len(instance.Locals))
	for name, local := range instance.Locals {
		badInstance.Locals[name] = local
	}
	local := badInstance.Locals[proof.CollectionName]
	local.Mutable = false
	badInstance.Locals[proof.CollectionName] = local
	if _, proved := CheckedInstantiatedEnumCollectionSingletonV12(
		badInstance, checked.FuncSigs, checked.Types, checked.ReleaseDescriptors,
	); proved {
		t.Fatal("enum collection proof accepted immutable checked storage")
	}
	nearMiss := strings.Replace(
		genericEnumCollectionSingletonSourceV12,
		"core.collection_new<T>(1)",
		"core.collection_new<T>(2)",
		1,
	)
	file, err := frontend.ParseFile([]byte(nearMiss), "generic-enum-collection-near-miss.tetra")
	if err != nil {
		t.Fatal(err)
	}
	_, err = CheckWorldOpt(&module.World{
		EntryModule: file.Module,
		Files:       []*frontend.FileAST{file},
		ByModule:    map[string]*frontend.FileAST{file.Module: file},
	}, CheckOptions{
		RequireMain: true, CanonicalAggregateReleaseV1: true,
		ExplicitMemoryRuntimeV2: true,
	})
	want := "enum collection put requires a named case local"
	if err == nil || !strings.Contains(err.Error(), want) {
		t.Fatalf("enum collection singleton near miss = %v", err)
	}
}
