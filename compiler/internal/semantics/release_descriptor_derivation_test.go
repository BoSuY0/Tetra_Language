package semantics

import (
	"testing"

	"tetra_language/compiler/internal/frontend"
	"tetra_language/compiler/internal/releasecontract"
)

func TestCheckDerivesIslandReleaseDescriptorAndSignatureRoots(t *testing.T) {
	prog, err := frontend.Parse([]byte(`
func dispose(value: consume island) -> Int:
    drop(value)
    return 0

func observe(value: borrow island) -> Int:
    return 0

func make_owned() -> island
uses alloc, islands, mem:
    unsafe:
        return core.island_new(64)

func raw(value: consume ptr) -> ptr:
    return value

func main() -> Int:
    return 0
`))
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	checked, err := Check(prog)
	if err != nil {
		t.Fatalf("Check: %v", err)
	}
	if checked.ReleaseABI != releasecontract.ReleaseABIV1 {
		t.Fatalf("release ABI = %q", checked.ReleaseABI)
	}
	if len(checked.ReleaseDescriptors) != 1 {
		t.Fatalf("release descriptors = %#v", checked.ReleaseDescriptors)
	}
	descriptor := checked.ReleaseDescriptors[0]
	if descriptor.Layout.Kind != releasecontract.ReleaseLayoutIsland ||
		descriptor.Action.Kind != releasecontract.ReleaseActionIsland ||
		!descriptor.EarlyReleaseSafe {
		t.Fatalf("island release descriptor = %#v", descriptor)
	}

	dispose := checked.FuncSigs["dispose"]
	if len(dispose.ParamReleaseDescriptors) != 1 ||
		dispose.ParamReleaseDescriptors[0] == nil ||
		dispose.ParamReleaseDescriptors[0].DescriptorID != descriptor.ID {
		t.Fatalf("dispose release roots = %#v", dispose.ParamReleaseDescriptors)
	}
	observe := checked.FuncSigs["observe"]
	if len(observe.ParamReleaseDescriptors) != 1 ||
		observe.ParamReleaseDescriptors[0] != nil {
		t.Fatalf("borrowed release roots = %#v", observe.ParamReleaseDescriptors)
	}
	owned := checked.FuncSigs["make_owned"]
	if owned.ReturnReleaseDescriptor == nil ||
		owned.ReturnReleaseDescriptor.DescriptorID != descriptor.ID {
		t.Fatalf("owned return release root = %#v", owned.ReturnReleaseDescriptor)
	}
	raw := checked.FuncSigs["raw"]
	if raw.ReturnReleaseDescriptor != nil {
		t.Fatalf("raw pointer received release root %#v", raw.ReturnReleaseDescriptor)
	}
}
