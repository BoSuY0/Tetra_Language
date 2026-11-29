package semantics

import "testing"

const genericInoutOwnedFieldReplaceSourceV12 = `struct Box<T>:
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

func TestGenericInoutOwnedFieldReplaceProofV12(t *testing.T) {
	checked, _ := checkGenericOwnedInstanceV12(t, genericInoutOwnedFieldReplaceSourceV12)
	instance := checkedFunctionByNameV12(t, checked, "install__T_str")
	caller := checkedFunctionByNameV12(t, checked, "step")
	proof, exact := CheckedInstantiatedInoutOwnedFieldReplaceV12(
		instance,
		checked.FuncSigs,
		checked.Types,
		checked.ReleaseDescriptors,
	)
	if !exact || proof.FunctionName != instance.Name || proof.DestinationName != "box" ||
		proof.DestinationType != "Box__T_str" || proof.DestinationIndex != 0 ||
		proof.FieldPath != "value" || proof.FieldType != "str" ||
		proof.SourceName != "value" || proof.SourceIndex != 1 ||
		proof.DestinationDescriptorID == "" || proof.SourceDescriptorID == "" ||
		proof.DestinationDescriptorID == proof.SourceDescriptorID ||
		proof.AssignmentPosition.Line <= 0 || proof.ReturnPosition.Line <= 0 {
		t.Fatalf("inout owned field replacement proof = %#v", proof)
	}
	instanceSig := checked.FuncSigs[instance.Name]
	sources := instanceSig.InoutSliceOwnerSummary[0][proof.FieldPath]
	if instanceSig.ReleaseLifecycleUnsupported != "" ||
		len(instanceSig.ParamReleaseDescriptors) != 2 ||
		instanceSig.ParamReleaseDescriptors[0] == nil ||
		instanceSig.ParamReleaseDescriptors[1] == nil ||
		len(instanceSig.InoutSliceOwnerSummary) != 1 || len(sources) != 1 ||
		sources[0] != (ResourceProvenance{ParamIndex: proof.SourceIndex}) ||
		!InoutOwnedReleaseWritebackV1(instanceSig, proof.DestinationIndex) {
		t.Fatalf("inout owned field replacement signature = %#v", instanceSig)
	}
	if got := checked.FuncSigs[caller.Name].ReleaseLifecycleUnsupported; got != "" {
		t.Fatalf("inout owned field replacement caller quarantine = %q", got)
	}
	// The generic template is never lowered; it must carry no concrete
	// descriptor, so only the instance can claim the replacement.
	template := checked.FuncSigs["install"]
	if !template.Generic || len(template.ParamReleaseDescriptors) != 2 ||
		template.ParamReleaseDescriptors[0] != nil ||
		template.ParamReleaseDescriptors[1] != nil {
		t.Fatalf("inout owned field replacement template = %#v", template)
	}

	tamperedSigs := make(map[string]FuncSig, len(checked.FuncSigs))
	for name, sig := range checked.FuncSigs {
		tamperedSigs[name] = sig
	}
	tamperedSig := instanceSig
	tamperedSig.InoutSliceOwnerSummary = cloneInoutSliceOwnerSummary(
		instanceSig.InoutSliceOwnerSummary,
	)
	tamperedSig.InoutSliceOwnerSummary[0][proof.FieldPath][0].ParamIndex = SummaryParamNone
	tamperedSigs[instance.Name] = tamperedSig
	if _, proved := CheckedInstantiatedInoutOwnedFieldReplaceV12(
		instance, tamperedSigs, checked.Types, checked.ReleaseDescriptors,
	); proved {
		t.Fatal("inout owned field replacement accepted changed source provenance")
	}

	tamperedDescriptors := append(
		checked.ReleaseDescriptors[:0:0],
		checked.ReleaseDescriptors...,
	)
	changed := false
	for index := range tamperedDescriptors {
		if tamperedDescriptors[index].ID != proof.SourceDescriptorID {
			continue
		}
		tamperedDescriptors[index].EarlyReleaseSafe =
			!tamperedDescriptors[index].EarlyReleaseSafe
		changed = true
	}
	if !changed {
		t.Fatal("inout owned field replacement source descriptor is absent")
	}
	if _, proved := CheckedInstantiatedInoutOwnedFieldReplaceV12(
		instance, checked.FuncSigs, checked.Types, tamperedDescriptors,
	); proved {
		t.Fatal("inout owned field replacement accepted changed descriptor")
	}

	badInstance := instance
	badInstance.Locals = make(map[string]LocalInfo, len(instance.Locals))
	for name, local := range instance.Locals {
		badInstance.Locals[name] = local
	}
	local := badInstance.Locals[proof.DestinationName]
	local.Const = true
	badInstance.Locals[proof.DestinationName] = local
	if _, proved := CheckedInstantiatedInoutOwnedFieldReplaceV12(
		badInstance, checked.FuncSigs, checked.Types, checked.ReleaseDescriptors,
	); proved {
		t.Fatal("inout owned field replacement accepted changed destination local")
	}
}
