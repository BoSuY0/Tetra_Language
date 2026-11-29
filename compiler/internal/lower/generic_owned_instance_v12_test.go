package lower

import (
	"reflect"
	"strings"
	"testing"

	"tetra_language/compiler/internal/frontend"
	"tetra_language/compiler/internal/ir"
	"tetra_language/compiler/internal/memorypipeline"
	"tetra_language/compiler/internal/module"
	"tetra_language/compiler/internal/semantics"
)

func TestGenericOwnedInstancesLowerConcreteThrowingResultsV12(t *testing.T) {
	for _, row := range []struct {
		name   string
		source string
	}{
		{
			name: "optional owned pair",
			source: `struct ThrowPair:
    data: []u8
    text: String
enum Failure:
    case failed
func fill() -> []u8 uses alloc, mem:
    return core.make_u8(8)
func make<T>(tag: T, fail: Bool) -> ThrowPair? throws Failure uses alloc, mem:
    let pair: ThrowPair = ThrowPair(data: fill(), text: "abc".copy())
    if fail:
        throw Failure.failed
    let result: ThrowPair? = pair
    return result
func work(fail: Bool) -> Int throws Failure uses alloc, mem:
    let value: ThrowPair? = try make(0, fail)
    if let pair = value:
        return pair.data.len + pair.text.len - 11
    return 1
func main() -> Int:
    return 0
`,
		},
		{
			name: "heap enum",
			source: `enum Failure:
    case failed
enum Packet:
    case pair([]u8, []u8)
    case empty
func fill() -> []u8 uses alloc, mem:
    return core.make_u8(8)
func make<T>(tag: T, fail: Bool) -> Packet throws Failure uses alloc, mem:
    let left: []u8 = fill()
    let right: []u8 = fill()
    if fail:
        throw Failure.failed
    return Packet.pair(left, right)
func work(fail: Bool) -> Int throws Failure uses alloc, mem:
    let value: Packet = try make(0, fail)
    match value:
    case Packet.pair(left, right):
        return left.len + right.len - 16
    case Packet.empty:
        return 1
func main() -> Int:
    return 0
`,
		},
	} {
		t.Run(row.name, func(t *testing.T) {
			work := lowerThrowingHeapSumFrameV12(t, row.source)
			callIndex := -1
			for index, instr := range work.Instrs {
				if instr.Kind != ir.IRCall || instr.RetSlots != 9 {
					continue
				}
				if callIndex >= 0 {
					t.Fatal("more than one structural aggregate-result call")
				}
				callIndex = index
			}
			if callIndex < 0 {
				t.Fatal("aggregate-result call is absent")
			}
			dropTokens := map[int]bool{}
			for _, instr := range work.Instrs[callIndex+1:] {
				if instr.Kind == ir.IRDropOwned && instr.HasOwnerToken {
					dropTokens[instr.OwnerTokenLocal] = true
				}
			}
			if len(dropTokens) != 2 {
				t.Fatalf("result drop tokens = %v, want two", dropTokens)
			}
		})
	}
}

const genericOwnedReturnLoweringSourceV12 = `struct Pair<A, B>:
    first: A
    second: B
struct TextBox:
    value: String
func make_pair<A, B>(first: consume A, second: consume B) -> Pair<A, B>:
    return Pair<A, B>(first: first, second: second)
func make_option<T>(value: consume T) -> T?:
    return value
func choose<T>(value: consume T, keep: Bool) -> T?:
    if keep:
        return value
    drop(value)
    return none
func step() -> Int uses alloc, mem:
    let pair_source: String = "pair".copy()
    let scalar: Int = 4
    let pair: Pair<String, Int> = make_pair(pair_source, scalar)
    let box_source: TextBox = TextBox(value: "box".copy())
    let box: TextBox? = make_option(box_source)
    let bytes_source: []u8 = core.make_u8(8)
    let bytes: []u8? = choose(bytes_source, true)
    return pair.first.len - pair.second
func main() -> Int:
    return 0
`

func lowerGenericOwnedReturnsV12(
	t *testing.T,
) (*semantics.CheckedProgram, *canonicalReleaseProgram, *ir.IRProgram) {
	t.Helper()
	return lowerGenericOwnedProgramV12(
		t,
		genericOwnedReturnLoweringSourceV12,
		"generic-owned-return-lowering-v12.tetra",
	)
}

func lowerGenericOwnedProgramV12(
	t *testing.T,
	source string,
	fileName string,
) (*semantics.CheckedProgram, *canonicalReleaseProgram, *ir.IRProgram) {
	t.Helper()
	file, err := frontend.ParseFile(
		[]byte(source),
		fileName,
	)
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
	state, err := memorypipeline.Build(checked, memorypipeline.Options{Target: "linux-x64"})
	if err != nil {
		t.Fatal(err)
	}
	schedule, err := buildCanonicalReleaseProgram(checked, state.PLIR, state.Plan)
	if err != nil {
		t.Fatal(err)
	}
	result, err := lowerWithVerifiedPlan(checked, state.Plan, Options{
		Target:                   "linux-x64",
		CanonicalReleaseLowering: true,
		PhysicalOwnerTokenABI:    true,
	}, schedule)
	if err != nil {
		t.Fatal(err)
	}
	if err := VerifyProgram(result.Program); err != nil {
		t.Fatal(err)
	}
	return checked, schedule, result.Program
}

func requireGenericReturnTokenTamperV12(
	t *testing.T,
	schedule *canonicalReleaseFunction,
	fn ir.IRFunc,
	token int,
	position frontend.Position,
) {
	t.Helper()
	returnIndex := -1
	for index, instr := range fn.Instrs {
		if instr.Kind == ir.IRReturn &&
			releaseSource(instr.Pos) == releaseSource(position) {
			returnIndex = index
			break
		}
	}
	if returnIndex < 0 {
		t.Fatalf("proved return at %v is absent", position)
	}
	loadIndex := -1
	for index := returnIndex - 1; index >= 0; index-- {
		if fn.Instrs[index].Kind == ir.IRLoadLocal && fn.Instrs[index].Local == token {
			loadIndex = index
			break
		}
	}
	if loadIndex < 0 {
		t.Fatalf("return token local %d is not loaded", token)
	}
	fn.Instrs = append(fn.Instrs[:0:0], fn.Instrs...)
	if token == 0 {
		t.Fatal("owned return token unexpectedly aliases the first value slot")
	}
	fn.Instrs[loadIndex].Local = 0
	fn.Instrs[returnIndex].HasOwnerToken = false
	fn.Instrs[returnIndex].OwnerTokenLocal = 0
	if err := schedule.validateIR(fn); err == nil ||
		!strings.Contains(err.Error(), "return transfer token mismatch") {
		t.Fatalf("%s return token %d tamper = %v", fn.Name, token, err)
	}
}

func TestGenericOwnedReturnTokensLowerV12(t *testing.T) {
	checked, schedule, program := lowerGenericOwnedReturnsV12(t)
	constructors, optionals := 0, 0
	for _, checkedFn := range checked.Funcs {
		if proof, proved := semantics.CheckedInstantiatedOwnedConstructorReturnV12(
			checkedFn, checked.FuncSigs, checked.Types, checked.ReleaseDescriptors,
		); proved {
			constructors++
			functionSchedule := schedule.functions[checkedFn.Name]
			if functionSchedule == nil || len(proof.Leaves) != 1 {
				t.Fatalf("constructor lowering proof = %#v", proof)
			}
			_, token, exact := instantiatedOwnedConstructorLeafBindingV12(
				functionSchedule, checkedFn, proof.Leaves[0],
			)
			if !exact {
				t.Fatalf("constructor token is absent: %#v", proof.Leaves[0])
			}
			fn := findIRFuncByName(t, program.Funcs, checkedFn.Name)
			requireGenericReturnTokenTamperV12(
				t, functionSchedule, fn, token, proof.ReturnPosition,
			)
		}
		proof, proved := semantics.CheckedOptionalPayloadReturnV12(
			checkedFn, checked.FuncSigs, checked.Types, checked.ReleaseDescriptors,
		)
		if !proved {
			continue
		}
		optionals++
		functionSchedule := schedule.functions[checkedFn.Name]
		leaves, supported := semantics.OwnedReleaseGuardedLeavesV2(
			proof.ParameterType, checked.Types,
		)
		if functionSchedule == nil || !supported || len(leaves) != 1 {
			t.Fatalf("optional lowering proof = %#v, leaves = %#v", proof, leaves)
		}
		_, token, exact := optionalPayloadEntryLeafV12(
			functionSchedule, checkedFn, proof, leaves[0].Path,
		)
		if !exact {
			t.Fatalf("optional payload token is absent: %#v", proof)
		}
		fn := findIRFuncByName(t, program.Funcs, checkedFn.Name)
		requireGenericReturnTokenTamperV12(
			t, functionSchedule, fn, token, proof.PayloadReturnPositions[0],
		)
	}
	if constructors != 1 || optionals != 2 {
		t.Fatalf("lowered constructor/optional proofs = %d/%d, want 1/2",
			constructors, optionals)
	}
}

const genericOwnedGuardedConstructorLoweringSourceV12 = `enum TextPacket:
    case text(String)
    case empty
struct Box<T>:
    value: T
func wrap<T>(value: consume T) -> Box<T>:
    return Box<T>(value: value)
func step() -> Int uses alloc, mem:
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

func TestGenericGuardedConstructorTokensLowerV12(t *testing.T) {
	checked, schedule, program := lowerGenericOwnedProgramV12(
		t,
		genericOwnedGuardedConstructorLoweringSourceV12,
		"generic-owned-guarded-constructor-lowering-v12.tetra",
	)
	var constructor semantics.CheckedFunc
	var caller semantics.CheckedFunc
	constructorMatches, callerMatches := 0, 0
	for _, fn := range checked.Funcs {
		if fn.Name == "wrap__T_TextPacket" {
			constructor, constructorMatches = fn, constructorMatches+1
		}
		if fn.Name == "step" {
			caller, callerMatches = fn, callerMatches+1
		}
	}
	callProof, callExact := semantics.CheckedInstantiatedOwnedConstructorCallV12(
		caller, checked,
	)
	returnProof, returnExact := semantics.CheckedInstantiatedOwnedConstructorReturnV12(
		constructor,
		checked.FuncSigs,
		checked.Types,
		checked.ReleaseDescriptors,
	)
	if constructorMatches != 1 || callerMatches != 1 || !callExact || !returnExact ||
		callProof.CalleeName != constructor.Name || len(returnProof.Leaves) != 1 ||
		returnProof.Leaves[0].ParameterPath != "text.0" {
		t.Fatalf("guarded constructor proofs = call %#v, return %#v",
			callProof, returnProof)
	}
	constructorSchedule := schedule.functions[constructor.Name]
	binding, returnToken, tokenExact := instantiatedOwnedConstructorLeafBindingV12(
		constructorSchedule, constructor, returnProof.Leaves[0],
	)
	if !tokenExact || !binding.composite || returnToken < 0 {
		t.Fatalf("guarded constructor return token = %d, binding %#v",
			returnToken, binding)
	}
	constructorIR := findIRFuncByName(t, program.Funcs, constructor.Name)
	requireGenericReturnTokenTamperV12(
		t,
		constructorSchedule,
		constructorIR,
		returnToken,
		returnProof.ReturnPosition,
	)
	callerSchedule := schedule.functions[caller.Name]
	if callerSchedule == nil {
		t.Fatal("guarded constructor caller schedule is absent")
	}
	resultToken, resultMatches := 0, 0
	for _, candidate := range callerSchedule.bindings {
		if candidate.localName != "value.value.text.0" || candidate.entry ||
			candidate.composite || candidate.binding.DescriptorID !=
			returnProof.Leaves[0].LeafDescriptorID || candidate.tokenValueID == "" {
			continue
		}
		var present bool
		resultToken, present = callerSchedule.tokenLocals[candidate.tokenValueID]
		if !present || resultToken < 0 {
			t.Fatal("guarded constructor caller token has no physical local")
		}
		resultMatches++
	}
	if resultMatches != 1 {
		t.Fatalf("guarded constructor caller result bindings = %d", resultMatches)
	}
	callerIR := findIRFuncByName(t, program.Funcs, caller.Name)
	callIndex, drops := -1, 0
	for index, instr := range callerIR.Instrs {
		if instr.Kind == ir.IRCall && instr.Name == constructor.Name {
			callIndex = index
		}
		if callIndex >= 0 && index > callIndex && instr.Kind == ir.IRDropOwned &&
			instr.HasOwnerToken && instr.OwnerTokenLocal == resultToken {
			drops++
		}
	}
	if callIndex < 0 {
		t.Fatal("guarded constructor call is absent")
	}
	if callIndex+1 >= len(callerIR.Instrs) ||
		!callerIR.Instrs[callIndex].HasOwnerToken ||
		callerIR.Instrs[callIndex].OwnerTokenLocal != resultToken ||
		callerIR.Instrs[callIndex+1].Kind != ir.IRStoreLocal ||
		callerIR.Instrs[callIndex+1].Local != resultToken || drops == 0 {
		t.Fatalf("guarded constructor call/capture/drop = %d/%#v/%d",
			callIndex, callerIR.Instrs[callIndex], drops)
	}
}

const genericEnumCollectionSingletonLoweringSourceV12 = `enum TextPacket:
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

func TestGenericEnumCollectionSingletonLowerV12(t *testing.T) {
	checked, schedule, program := lowerGenericOwnedProgramV12(
		t,
		genericEnumCollectionSingletonLoweringSourceV12,
		"generic-enum-collection-singleton-lowering-v12.tetra",
	)
	var instance semantics.CheckedFunc
	instanceMatches := 0
	for _, fn := range checked.Funcs {
		if fn.Name == "singleton__T_TextPacket" {
			instance, instanceMatches = fn, instanceMatches+1
		}
	}
	proof, exact := semantics.CheckedInstantiatedEnumCollectionSingletonV12(
		instance, checked.FuncSigs, checked.Types, checked.ReleaseDescriptors,
	)
	if instanceMatches != 1 || !exact {
		t.Fatalf("enum collection singleton proof = %#v", proof)
	}
	instanceSchedule := schedule.functions[instance.Name]
	if instanceSchedule == nil {
		t.Fatal("enum collection singleton schedule is absent")
	}
	parameterBinding := canonicalReleaseBinding{}
	collectionBinding := canonicalReleaseBinding{}
	parameterMatches, collectionMatches := 0, 0
	for _, binding := range instanceSchedule.bindings {
		switch {
		case binding.localName == proof.ParameterName && binding.entry && binding.composite &&
			binding.binding.DescriptorID == proof.ElementDescriptorID:
			parameterBinding, parameterMatches = binding, parameterMatches+1
		case binding.localName == proof.CollectionName && !binding.entry && !binding.composite &&
			binding.binding.DescriptorID == proof.ReturnDescriptorID:
			collectionBinding, collectionMatches = binding, collectionMatches+1
		}
	}
	parameterTokens, parameterExact := instanceSchedule.collectionEnumBindingV7(
		parameterBinding, checked.Types[proof.ParameterType].CollectionValue,
	)
	collectionToken, collectionTokenExact :=
		instanceSchedule.tokenLocals[collectionBinding.tokenValueID]
	if parameterMatches != 1 || collectionMatches != 1 || !parameterExact ||
		len(parameterTokens) != 1 || !collectionTokenExact || collectionToken < 0 {
		t.Fatalf("enum collection singleton physical bindings = %#v / %#v",
			parameterBinding, collectionBinding)
	}
	instanceIR := findIRFuncByName(t, program.Funcs, instance.Name)
	putIndex, returnIndex := -1, -1
	for index := range instanceIR.Instrs {
		instr := &instanceIR.Instrs[index]
		switch {
		case instr.Kind == ir.IRCollectionPutV1 &&
			releaseSource(instr.Pos) == releaseSource(proof.PutPosition):
			if putIndex >= 0 || instr.CollectionEnumV7 == nil ||
				instr.ReleaseTransferPlan.BindingID != parameterBinding.binding.ID ||
				!reflect.DeepEqual(instr.CollectionTokenLocals, parameterTokens) {
				t.Fatalf("enum collection singleton put = %#v", instr)
			}
			putIndex = index
		case instr.Kind == ir.IRReturn &&
			releaseSource(instr.Pos) == releaseSource(proof.ReturnPosition):
			if returnIndex >= 0 || !instr.HasOwnerToken ||
				instr.OwnerTokenLocal != collectionToken ||
				instr.ReleaseTransferPlan.BindingID != collectionBinding.binding.ID {
				t.Fatalf("enum collection singleton return = %#v", instr)
			}
			returnIndex = index
		}
	}
	if putIndex < 0 || returnIndex < 0 || putIndex >= returnIndex {
		t.Fatalf("enum collection singleton put/return = %d/%d", putIndex, returnIndex)
	}
	tamperedInstance := instanceIR
	tamperedInstance.Instrs = append(tamperedInstance.Instrs[:0:0], instanceIR.Instrs...)
	tamperedInstance.Instrs[putIndex].CollectionTokenLocals = append(
		[]int(nil), tamperedInstance.Instrs[putIndex].CollectionTokenLocals...,
	)
	tamperedInstance.Instrs[putIndex].CollectionTokenLocals[0]++
	if err := instanceSchedule.validateIR(tamperedInstance); err == nil {
		t.Fatal("enum collection singleton lowering accepted a changed put token")
	}
	callerSchedule := schedule.functions["step"]
	if callerSchedule == nil {
		t.Fatal("enum collection singleton caller schedule is absent")
	}
	callerCollection := canonicalReleaseBinding{}
	callerElement := canonicalReleaseBinding{}
	callerCollectionMatches, callerElementMatches := 0, 0
	for _, binding := range callerSchedule.bindings {
		switch {
		case binding.localName == "values" && !binding.composite &&
			binding.binding.DescriptorID == proof.ReturnDescriptorID:
			callerCollection, callerCollectionMatches = binding, callerCollectionMatches+1
		case binding.localName == "item" && binding.composite &&
			binding.binding.DescriptorID == proof.ElementDescriptorID:
			callerElement, callerElementMatches = binding, callerElementMatches+1
		}
	}
	callerCollectionToken, callerCollectionTokenExact :=
		callerSchedule.tokenLocals[callerCollection.tokenValueID]
	callerElementTokens, callerElementExact := callerSchedule.collectionEnumBindingV7(
		callerElement, checked.Types[proof.ParameterType].CollectionValue,
	)
	if callerCollectionMatches != 1 || callerElementMatches != 1 ||
		!callerCollectionTokenExact || callerCollectionToken < 0 ||
		!callerElementExact || len(callerElementTokens) != 1 {
		t.Fatalf("enum collection caller bindings = %#v / %#v",
			callerCollection, callerElement)
	}
	callerIR := findIRFuncByName(t, program.Funcs, "step")
	callIndex, takeIndex, collectionDrops := -1, -1, 0
	for index := range callerIR.Instrs {
		instr := &callerIR.Instrs[index]
		if instr.Kind == ir.IRCall && instr.Name == instance.Name {
			if callIndex >= 0 || !instr.HasOwnerToken ||
				instr.OwnerTokenLocal != callerCollectionToken {
				t.Fatalf("enum collection singleton call = %#v", instr)
			}
			callIndex = index
		}
		if instr.Kind == ir.IRCollectionTakeV1 && instr.CollectionEnumV7 != nil &&
			instr.ReleaseProducePlan.BindingID == callerElement.binding.ID {
			if takeIndex >= 0 ||
				!reflect.DeepEqual(instr.CollectionTokenLocals, callerElementTokens) {
				t.Fatalf("enum collection singleton take = %#v", instr)
			}
			takeIndex = index
		}
		if instr.Kind == ir.IRDropOwned && instr.HasOwnerToken &&
			instr.OwnerTokenLocal == callerCollectionToken {
			collectionDrops++
		}
	}
	if callIndex < 0 || callIndex+1 >= len(callerIR.Instrs) ||
		callerIR.Instrs[callIndex+1].Kind != ir.IRStoreLocal ||
		callerIR.Instrs[callIndex+1].Local != callerCollectionToken ||
		takeIndex <= callIndex || collectionDrops == 0 {
		t.Fatalf("enum collection call/capture/take/drops = %d/%d/%d",
			callIndex, takeIndex, collectionDrops)
	}
}
