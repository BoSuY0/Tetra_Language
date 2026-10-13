package semantics

import (
	"maps"
	"testing"

	"tetra_language/compiler/internal/frontend"
)

const nestedMixedThrowingSemanticSourceV2 = `enum Inner:
    case empty
    case held(island, []u8)
    case bytes([]u8)
enum Failure:
    case failed
func fill() -> []u8 uses alloc, mem:
    return core.make_u8(65536)
func make(which: Int, fail: Bool) -> Inner? throws Failure
uses alloc, islands, mem:
    unsafe:
        if fail && which == 0:
            throw Failure.failed
        if fail:
            let owner: island = core.island_new(64)
            let bytes: []u8 = fill()
            throw Failure.failed
        if which == 0:
            return none
        if which == 1:
            return Inner.empty
        if which == 2:
            return Inner.held(core.island_new(64), fill())
        return Inner.bytes(fill())
func inspect(which: Int, fail: Bool) -> Int throws Failure
uses alloc, islands, mem:
    unsafe:
        let prior: island = core.island_new(32)
        let value: Inner? = try make(which, fail)
        drop(value)
        drop(prior)
        return 0
func main() -> Int:
    return 0
`

func TestNestedMixedThrowingIslandResultUsesDataflowV2(t *testing.T) {
	program, err := frontend.Parse([]byte(nestedMixedThrowingSemanticSourceV2))
	if err != nil {
		t.Fatal(err)
	}
	checked, err := checkReleaseDataflowLaneV1(program, true)
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"make", "inspect"} {
		sig := checked.FuncSigs[name]
		if sig.ReleaseLifecycleUnsupported != "" || sig.ReturnReleaseDescriptor == nil && name == "make" {
			t.Fatalf("%s nested throwing ownership = %+v", name, sig)
		}
	}
	remote := maps.Clone(checked.FuncSigs)
	sig := remote["make"]
	sig.ReturnReleaseDescriptor = nil
	remote["make"] = sig
	for _, fn := range checked.Funcs {
		if (fn.Name == "make" || fn.Name == "inspect") &&
			CheckedFunctionCanUseReleaseDataflowV1(fn, remote, checked.Types) {
			t.Fatalf("%s accepted a missing throwing result descriptor", fn.Name)
		}
	}
	remote = maps.Clone(checked.FuncSigs)
	sig = remote["make"]
	forged := *sig.ReturnReleaseDescriptor
	forged.DescriptorID = "forged-result-descriptor"
	sig.ReturnReleaseDescriptor = &forged
	remote["make"] = sig
	for _, fn := range checked.Funcs {
		if (fn.Name == "make" || fn.Name == "inspect") &&
			CheckedFunctionCanUseReleaseDataflowV1(fn, remote, checked.Types) {
			t.Fatalf("%s accepted a forged throwing result descriptor", fn.Name)
		}
	}
}
