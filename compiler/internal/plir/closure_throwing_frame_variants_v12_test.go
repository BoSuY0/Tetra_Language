package plir

import (
	"testing"

	"tetra_language/compiler/internal/releasecontract"
	"tetra_language/compiler/internal/semantics"
)

const closureThrowingMultiFieldSourceV12 = `enum Failure:
    case failed
struct Holder:
    cb: fn() -> Int
    marker: Int
func make(fail: Bool) -> Holder throws Failure uses alloc, mem:
    let data: []u8 = core.make_u8(64)
    let callback: fn() -> Int = fn() -> Int:
        return data[0]
    let holder: Holder = Holder(cb: callback, marker: 1)
    if fail:
        throw Failure.failed
    return holder
func work(fail: Bool) -> Int throws Failure uses alloc, mem:
    let holder: Holder = try make(fail)
    return holder.cb()
func main() -> Int:
    return 0
`

const closureThrowingOwnerInputSourceV12 = `enum Failure:
    case failed
struct Holder:
    cb: fn() -> Int
func make(data: consume []u8, fail: Bool) -> Holder throws Failure uses alloc, mem:
    let callback: fn() -> Int = fn() -> Int:
        return data[0]
    let holder: Holder = Holder(cb: callback)
    if fail:
        throw Failure.failed
    return holder
func work(fail: Bool) -> Int throws Failure uses alloc, mem:
    let data: []u8 = core.make_u8(64)
    let holder: Holder = try make(data, fail)
    return holder.cb()
func main() -> Int:
    return 0
`

const closureThrowingSecondObservationSourceV12 = `enum Failure:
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
    let first: Int = holder.cb()
    let second: Int = holder.cb()
    return first + second
func main() -> Int:
    return 0
`

const closureThrowingGenericSourceV12 = `enum Failure:
    case failed
struct Holder:
    cb: fn() -> Int
func make<T>(tag: T, fail: Bool) -> Holder throws Failure uses alloc, mem:
    let data: []u8 = core.make_u8(64)
    let callback: fn() -> Int = fn() -> Int:
        return data[0]
    let holder: Holder = Holder(cb: callback)
    if fail:
        throw Failure.failed
    return holder
func work(fail: Bool) -> Int throws Failure uses alloc, mem:
    let holder: Holder = try make(0, fail)
    return holder.cb()
func main() -> Int:
    return 0
`

func TestThrowingClosureFrameMultiFieldPLIRV12(t *testing.T) {
	verifyClosureThrowingFramePLIRV12(
		t,
		checkedClosureThrowingFrameV12(t, closureThrowingMultiFieldSourceV12),
	)
}

func TestThrowingClosureFrameOwnerInputPLIRV12(t *testing.T) {
	checked := checkedClosureThrowingFrameV12(t, closureThrowingOwnerInputSourceV12)
	producer := checked.FuncSigs["make"]
	if !semantics.ThrowingClosureFrameProducerV12(producer, checked.Types) {
		leaves, supported := semantics.ClosureAggregateLeavesV10(
			producer.ReturnType,
			checked.Types,
		)
		var source semantics.ResourceProvenance
		var exact bool
		if len(leaves) == 1 {
			leaf := leaves[0].OwnedAllocationLeafV1
			leaf.Path = leaves[0].ResourcePath
			source, exact = semantics.OwnedAllocationReturnSourceV1(
				producer,
				leaf,
				checked.Types,
			)
		}
		t.Fatalf(
			"owner-input producer proof is absent: sig=%#v leaves=%#v supported=%v source=%#v exact=%v",
			producer,
			leaves,
			supported,
			source,
			exact,
		)
	}
	caller := false
	for _, function := range checked.Funcs {
		if function.Name == "work" {
			caller = semantics.ThrowingClosureFrameCallerV12(function, checked)
		}
	}
	if !caller {
		t.Fatalf("owner-input caller proof is absent: %#v", checked.FuncSigs["work"])
	}
	verifyClosureThrowingFramePLIRV12(
		t,
		checked,
	)
}

func TestThrowingClosureFrameSecondObservationPLIRV12(t *testing.T) {
	verifyClosureThrowingFramePLIRV12(
		t,
		checkedClosureThrowingFrameV12(t, closureThrowingSecondObservationSourceV12),
	)
}

func TestThrowingClosureFrameGenericInstancePLIRV12(t *testing.T) {
	verifyClosureThrowingFramePLIRV12(
		t,
		checkedClosureThrowingFrameV12(t, closureThrowingGenericSourceV12),
	)
}

func TestThrowingClosureFrameOwnerInputRejectsForgedPLIRV12(t *testing.T) {
	checked := checkedClosureThrowingFrameV12(t, closureThrowingOwnerInputSourceV12)
	program, err := FromCheckedProgram(checked)
	if err != nil {
		t.Fatal(err)
	}
	descriptors := map[string]releasecontract.ReleaseDescriptorV1{}
	for _, descriptor := range program.ReleaseDescriptorPool.Descriptors {
		descriptors[descriptor.ID] = descriptor
	}
	var original Function
	callIndex := -1
	for _, function := range program.Funcs {
		if function.Name != "work" {
			continue
		}
		original = function
		for index, op := range function.Ops {
			if op.Kind == OpCall && op.CallTarget == "make" {
				callIndex = index
			}
		}
	}
	if callIndex < 0 ||
		!verifiedThrowingClosureFrameOwnerInputV12(
			original,
			original.Ops[callIndex],
			descriptors,
		) {
		t.Fatal("valid owner-input frame lacks its exact PLIR proof")
	}
	rows := []struct {
		name   string
		mutate func(*Function, int)
	}{
		{name: "marker", mutate: func(fn *Function, index int) {
			fn.Ops[index].GuardedCallExplicitV2 = false
		}},
		{name: "entry-owner", mutate: func(fn *Function, index int) {
			consumeID := fn.Ops[index].ReleaseUses[0].BindingID
			for bindingIndex := range fn.ReleaseBindings {
				if fn.ReleaseBindings[bindingIndex].ID == consumeID {
					fn.ReleaseBindings[bindingIndex].BirthID = "entry:param:data"
				}
			}
		}},
		{name: "owner-origin", mutate: func(fn *Function, index int) {
			fn.Ops[index].CallArgDirectLocalsV2[0] = "fail"
			fn.Ops[index].Inputs[0] = "fail"
		}},
		{name: "carrier-output", mutate: func(fn *Function, index int) {
			fn.Ops[index].Outputs[1] = fn.Ops[index].Outputs[0]
		}},
	}
	for _, row := range rows {
		t.Run(row.name, func(t *testing.T) {
			forged := cloneThrowingClosureFrameFunctionV12(original)
			row.mutate(&forged, callIndex)
			if verifiedThrowingClosureFrameOwnerInputV12(
				forged,
				forged.Ops[callIndex],
				descriptors,
			) {
				t.Fatal("forged owner-input frame retained PLIR authority")
			}
			if err := verifyCanonicalReleaseLifecycleWithDescriptorsV1(
				forged,
				descriptors,
			); err == nil {
				t.Fatal("canonical lifecycle accepted forged owner-input frame")
			}
		})
	}
}

func cloneThrowingClosureFrameFunctionV12(fn Function) Function {
	clone := fn
	clone.ReleaseBindings = append([]ReleaseBindingV1(nil), fn.ReleaseBindings...)
	for index := range clone.ReleaseBindings {
		clone.ReleaseBindings[index].Tokens = append(
			[]releasecontract.ReleaseTokenBindingV1(nil),
			fn.ReleaseBindings[index].Tokens...,
		)
		clone.ReleaseBindings[index].DropFlags = append(
			[]releasecontract.ReleaseDropFlagBindingV1(nil),
			fn.ReleaseBindings[index].DropFlags...,
		)
	}
	clone.Ops = append([]Operation(nil), fn.Ops...)
	for index := range clone.Ops {
		clone.Ops[index].Inputs = append([]string(nil), fn.Ops[index].Inputs...)
		clone.Ops[index].Outputs = append([]string(nil), fn.Ops[index].Outputs...)
		clone.Ops[index].CallArgDirectLocalsV2 = append(
			[]string(nil),
			fn.Ops[index].CallArgDirectLocalsV2...,
		)
		clone.Ops[index].ReleaseUses = append(
			[]ReleaseUseV1(nil),
			fn.Ops[index].ReleaseUses...,
		)
	}
	return clone
}
