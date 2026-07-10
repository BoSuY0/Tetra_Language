package plir

import (
	"testing"

	"tetra_language/compiler/internal/releasecontract"
)

func TestFromCheckedProgramMaterializesExactIslandReleaseBinding(t *testing.T) {
	checked := checkedProgram(t, `
func dispose(value: consume island) -> Int:
    drop(value)
    return 0

func observe(value: borrow island) -> Int:
    return 0

func raw(value: consume ptr) -> ptr:
    return value

func main() -> Int:
    return 0
`)
	prog, err := FromCheckedProgram(checked)
	if err != nil {
		t.Fatalf("FromCheckedProgram: %v", err)
	}
	if prog.ReleaseABI != releasecontract.ReleaseABIV1 ||
		len(prog.ReleaseDescriptorPool.Descriptors) != 1 {
		t.Fatalf("program release contract = %#v", prog)
	}
	dispose := findPLIRFunction(t, prog, "dispose")
	if len(dispose.ReleaseBindings) != 1 {
		t.Fatalf("dispose release bindings = %#v", dispose.ReleaseBindings)
	}
	binding := dispose.ReleaseBindings[0]
	if binding.ValueID != valueID(ValueParam, "value") ||
		binding.BirthID != "entry:param:value" || len(binding.Tokens) != 0 {
		t.Fatalf("dispose release binding = %#v", binding)
	}
	releaseFound := false
	for _, op := range dispose.Ops {
		if op.Kind != OpRelease {
			continue
		}
		if len(op.ReleaseUses) != 1 ||
			op.ReleaseUses[0].Role != ReleaseUseDrop ||
			op.ReleaseUses[0].BindingID != binding.ID ||
			op.ReleaseUses[0].DescriptorID != binding.DescriptorID {
			t.Fatalf("drop release use = %#v", op)
		}
		releaseFound = true
	}
	if !releaseFound {
		t.Fatalf("dispose has no release operation: %#v", dispose.Ops)
	}
	observe := findPLIRFunction(t, prog, "observe")
	if len(observe.ReleaseBindings) != 0 {
		t.Fatalf("borrowed parameter received bindings %#v", observe.ReleaseBindings)
	}
	raw := findPLIRFunction(t, prog, "raw")
	if len(raw.ReleaseBindings) != 0 ||
		raw.Summary.ReturnReleaseDescriptor != nil {
		t.Fatalf("raw pointer received release contract %#v", raw)
	}
}
