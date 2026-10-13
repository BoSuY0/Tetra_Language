package semantics

import (
	"testing"

	"tetra_language/compiler/internal/frontend"
	"tetra_language/compiler/internal/module"
)

func TestNestedConsumedParamCheckedViewUseV2(t *testing.T) {
	const source = `enum Inner:
    case empty
    case held(island)
func take(value: consume Inner?) -> Int
uses alloc, islands, mem:
    unsafe:
        if let inner = value:
            match inner:
            case Inner.held(owner):
                let bytes: []u8 = core.island_make_u8(owner, 1)
                return bytes.len - 1
            case Inner.empty:
                return 0
        return 0
func main() -> Int
uses alloc, islands, mem:
    unsafe:
        let value: Inner? = Inner.held(core.island_new(64))
        return take(value)
`
	file, err := frontend.ParseFile([]byte(source), "nested-consume-view.tetra")
	if err != nil {
		t.Fatal(err)
	}
	world := &module.World{EntryModule: file.Module, Files: []*frontend.FileAST{file},
		ByModule: map[string]*frontend.FileAST{file.Module: file}}
	checked, err := CheckWorldOpt(world, CheckOptions{
		RequireMain: true, CanonicalAggregateReleaseV1: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	for _, fn := range checked.Funcs {
		if fn.Name == "take" &&
			checked.FuncSigs[fn.Name].ReleaseLifecycleUnsupported != "" {
			t.Fatalf("valid consumed guarded view was quarantined: %s",
				checked.FuncSigs[fn.Name].ReleaseLifecycleUnsupported)
		}
	}
}
