package semantics

import (
	"maps"
	"testing"

	"tetra_language/compiler/internal/frontend"
)

func TestThrowingIslandAggregateTryUsesDataflowV2(t *testing.T) {
	program, err := frontend.Parse([]byte(`
struct Box:
    owner: island
func make(fail: Bool) -> Box throws Int
uses alloc, islands, mem:
    unsafe:
        let box: Box = Box(owner: core.island_new(64))
        if fail:
            throw 1
        return box
func inspect(fail: Bool) -> Int throws Int
uses alloc, islands, mem:
    unsafe:
        let guard: island = core.island_new(64)
        let box: Box = try make(fail)
        let bytes: []u8 = core.island_make_u8(box.owner, 1)
        return bytes[0]
func relay(fail: Bool) -> Box throws Int
uses alloc, islands, mem:
    return try make(fail)
func main() -> Int:
    return 0
`))
	if err != nil {
		t.Fatal(err)
	}
	checked, err := checkReleaseDataflowLaneV1(program, true)
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"make", "inspect", "relay"} {
		if reason := checked.FuncSigs[name].ReleaseLifecycleUnsupported; reason != "" {
			t.Fatalf("%s quarantined: %s", name, reason)
		}
	}
	remote := maps.Clone(checked.FuncSigs)
	sig := remote["make"]
	sig.ReleaseContractLocal = false
	sig.ReturnReleaseDescriptor = nil
	remote["make"] = sig
	for _, fn := range checked.Funcs {
		if (fn.Name == "inspect" || fn.Name == "relay") &&
			CheckedFunctionCanUseReleaseDataflowV1(fn, remote, checked.Types) {
			t.Fatal("remote Island result without local descriptor entered dataflow")
		}
	}
}
