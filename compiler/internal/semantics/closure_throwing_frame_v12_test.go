package semantics

import (
	"testing"

	"tetra_language/compiler/internal/frontend"
	"tetra_language/compiler/internal/module"
	"tetra_language/compiler/internal/releasecontract"
)

const closureThrowingFrameSourceV12 = `enum Failure:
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
    return holder.cb()
func main() -> Int:
    return 0
`

const closureThrowingStringFrameSourceV12 = `enum Failure:
    case failed
struct Holder:
    cb: fn() -> Int
func make(fail: Bool) -> Holder throws Failure uses alloc, mem:
    let text: String = "abcdef".copy()
    let callback: fn() -> Int = fn() -> Int:
        return text.len
    let holder: Holder = Holder(cb: callback)
    if fail:
        throw Failure.failed
    return holder
func work(fail: Bool) -> Int throws Failure uses alloc, mem:
    let holder: Holder = try make(fail)
    return holder.cb()
func main() -> Int:
    return 0
`

func checkClosureThrowingFrameSourceV12(
	t *testing.T,
	source string,
) *CheckedProgram {
	t.Helper()
	file, err := frontend.ParseFile(
		[]byte(source),
		"closure-throwing-frame-v12.tetra",
	)
	if err != nil {
		t.Fatal(err)
	}
	checked, err := CheckWorldOpt(&module.World{
		EntryModule: file.Module,
		Files:       []*frontend.FileAST{file},
		ByModule:    map[string]*frontend.FileAST{file.Module: file},
	}, CheckOptions{
		RequireMain: true, CanonicalAggregateReleaseV1: true,
		ExplicitMemoryRuntimeV2: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	return checked
}

func TestThrowingClosureFrameProducerV12(t *testing.T) {
	checked := checkClosureThrowingFrameSourceV12(t, closureThrowingFrameSourceV12)
	sig := checked.FuncSigs["make"]
	if !ThrowingClosureFrameProducerV12(sig, checked.Types) {
		leaves, supported := ClosureAggregateLeavesV10(sig.ReturnType, checked.Types)
		t.Fatalf(
			"throwing closure producer was not proved: sig=%+v leaves=%+v supported=%v canonical=%v",
			sig,
			leaves,
			supported,
			canonicalNestedThrowingResultDescriptorV2(
				sig.ReturnType,
				sig.ReturnReleaseDescriptor,
				checked.Types,
			),
		)
	}
	workSig := checked.FuncSigs["work"]
	callerProved := false
	for _, function := range checked.Funcs {
		if function.Name == "work" {
			callerProved = ThrowingClosureFrameCallerV12(function, checked)
		}
	}
	if !callerProved {
		t.Fatal("throwing closure caller was not proved")
	}
	if workSig.ThrowsType != sig.ThrowsType || workSig.ReleaseLifecycleUnsupported != "" {
		t.Fatalf("throwing closure caller signature = %+v", workSig)
	}
	for _, function := range checked.Funcs {
		if function.Name == "work" && !function.ExplicitMemoryRuntimeV2 {
			t.Fatal("throwing closure caller lost explicit V2 authority")
		}
	}
}

func TestThrowingClosureFrameStringV12(t *testing.T) {
	checked := checkClosureThrowingFrameSourceV12(
		t,
		closureThrowingStringFrameSourceV12,
	)
	producer := checked.FuncSigs["make"]
	if !ThrowingClosureFrameProducerV12(producer, checked.Types) {
		t.Fatal("owned String closure producer was not proved")
	}
	proved := false
	for _, function := range checked.Funcs {
		if function.Name == "work" {
			proved = ThrowingClosureFrameCallerV12(function, checked)
		}
	}
	if !proved || checked.FuncSigs["work"].ReleaseLifecycleUnsupported != "" {
		t.Fatal("owned String closure caller was not admitted")
	}
}

func TestThrowingClosureFrameProducerRefusesNearMissesV12(t *testing.T) {
	checked := checkClosureThrowingFrameSourceV12(t, closureThrowingFrameSourceV12)
	base := checked.FuncSigs["make"]
	ownedError := *checked.Types["Failure"]
	ownedError.SlotCount = 3
	ownedError.EnumCases = append([]EnumCaseInfo(nil), ownedError.EnumCases...)
	ownedError.EnumCases[0].PayloadTypes = []string{"[]u8"}
	ownedError.EnumCases[0].PayloadSlots = []int{2}
	ownedErrorTypes := make(map[string]*TypeInfo, len(checked.Types))
	for name, info := range checked.Types {
		ownedErrorTypes[name] = info
	}
	ownedErrorTypes["Failure"] = &ownedError

	ownerParam := base
	ownerParam.ParamTypes = []string{"[]u8"}
	ownerParam.ParamOwnership = []string{"consume"}
	ownerParam.ParamReleaseDescriptors = []*releasecontract.ReleaseDescriptorRefV1{
		base.ReturnReleaseDescriptor,
	}
	async := base
	async.Async = true
	generic := base
	generic.Generic = true
	missingDescriptor := base
	missingDescriptor.ReturnReleaseDescriptor = nil
	rows := []struct {
		name  string
		sig   FuncSig
		types map[string]*TypeInfo
	}{
		{name: "async", sig: async, types: checked.Types},
		{name: "generic", sig: generic, types: checked.Types},
		{name: "owned-error", sig: base, types: ownedErrorTypes},
		{name: "owner-parameter", sig: ownerParam, types: checked.Types},
		{name: "missing-result-descriptor", sig: missingDescriptor, types: checked.Types},
	}
	for _, row := range rows {
		t.Run(row.name, func(t *testing.T) {
			if ThrowingClosureFrameProducerV12(row.sig, row.types) {
				t.Fatal("near-miss producer was admitted")
			}
		})
	}
}
