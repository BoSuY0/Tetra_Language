package plir

import (
	"strings"
	"testing"

	"tetra_language/compiler/internal/releasecontract"
	"tetra_language/compiler/internal/releasederive"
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

func TestFromCheckedProgramMaterializesCompositeParamDropState(t *testing.T) {
	checked := checkedProgram(t, `
struct Pair:
    first: []u8
    second: []u8

func dispose(value: consume Pair) -> Int:
    return 0

func main() -> Int:
    return 0
`)
	guard := func(path string) releasecontract.ReleaseGuardV1 {
		return releasecontract.ReleaseGuardV1{
			ID:        path + ".initialized",
			Kind:      releasecontract.ReleaseGuardDropFlagSet,
			ValuePath: path,
			FlagID:    path + ".flag",
		}
	}
	result, err := releasederive.DeriveReleaseDescriptorV1(
		releasederive.OwnershipTree{
			Kind:             releasederive.NodeStruct,
			ShapeKey:         "Pair.v1",
			EarlyReleaseSafe: true,
			Children: []releasederive.OwnershipChild{
				{
					Path: "first",
					Tree: releasederive.OwnershipTree{
						Kind:             releasederive.NodeOwnedAllocation,
						ShapeKey:         "[]u8.v1",
						EarlyReleaseSafe: true,
					},
					Guards: []releasecontract.ReleaseGuardV1{guard("first")},
				},
				{
					Path: "second",
					Tree: releasederive.OwnershipTree{
						Kind:             releasederive.NodeOwnedAllocation,
						ShapeKey:         "[]u8.v1",
						EarlyReleaseSafe: true,
					},
					Guards: []releasecontract.ReleaseGuardV1{guard("second")},
				},
			},
		},
	)
	if err != nil {
		t.Fatalf("derive composite descriptor: %v", err)
	}
	checked.ReleaseDescriptors = result.Pool.Descriptors
	sig := checked.FuncSigs["dispose"]
	sig.ReleaseLifecycleUnsupported = ""
	sig.ParamReleaseDescriptors = []*releasecontract.ReleaseDescriptorRefV1{
		result.Root,
	}
	checked.FuncSigs["dispose"] = sig

	program, err := FromCheckedProgram(checked)
	if err != nil {
		t.Fatalf("FromCheckedProgram: %v", err)
	}
	if err := VerifyProgram(program); err != nil {
		t.Fatalf("VerifyProgram: %v", err)
	}
	fn := findPLIRFunction(t, program, "dispose")
	if len(fn.ReleaseBindings) != 1 {
		t.Fatalf("composite param bindings = %#v", fn.ReleaseBindings)
	}
	binding := fn.ReleaseBindings[0]
	if len(binding.Tokens) != 2 || len(binding.DropFlags) != 2 {
		t.Fatalf("composite param binding = %#v", binding)
	}
	stateID := binding.DropFlags[0].StateValueID
	for index, flag := range binding.DropFlags {
		if flag.Mode != releasecontract.ReleaseDropFlagBitset ||
			flag.StateValueID != stateID || flag.WordIndex != 0 ||
			flag.BitIndex != uint8(index) {
			t.Fatalf("composite drop flag %d = %#v", index, flag)
		}
	}
	if stateID == "" {
		t.Fatal("composite drop flags have no state value")
	}
	stateIndex := -1
	for index, value := range fn.Values {
		if value.ID == stateID && value.Kind == ValueDropState &&
			value.Type == "u64" && value.Lifetime.Birth == "entry:param:value" {
			stateIndex = index
			break
		}
	}
	if stateIndex < 0 {
		t.Fatalf("missing composite drop-state value %q in %#v", stateID, fn.Values)
	}
	for index := range program.Funcs {
		if program.Funcs[index].Name != "dispose" {
			continue
		}
		program.Funcs[index].Values[stateIndex].Lifetime.Owner = "forged"
		break
	}
	if err := VerifyProgram(program); err == nil ||
		!strings.Contains(err.Error(), "lifetime owner") {
		t.Fatalf("forged drop-state lifetime error = %v", err)
	}
}

func TestReleaseIncomingDropFlagsUsesBoundedCanonicalWords(t *testing.T) {
	result, err := releasederive.DeriveReleaseDescriptorV1(
		releasederive.OwnershipTree{
			Kind:             releasederive.NodeArray,
			ShapeKey:         "[65][]u8.v1",
			ArrayLength:      65,
			EarlyReleaseSafe: true,
			Children: []releasederive.OwnershipChild{{
				Path: "element",
				Tree: releasederive.OwnershipTree{
					Kind:             releasederive.NodeOwnedAllocation,
					ShapeKey:         "[]u8.v1",
					EarlyReleaseSafe: true,
				},
				Guards: []releasecontract.ReleaseGuardV1{{
					ID:        "element.initialized",
					Kind:      releasecontract.ReleaseGuardDropFlagSet,
					ValuePath: "element",
					FlagID:    "element.flag",
				}},
			}},
		},
	)
	if err != nil {
		t.Fatalf("derive array descriptor: %v", err)
	}
	flags := releaseIncomingDropFlags(
		result.Pool,
		result.Root.DescriptorID,
		"drop-state:param:0",
	)
	if len(flags) != 65 {
		t.Fatalf("drop flags = %d, want 65", len(flags))
	}
	for index, flag := range flags {
		if flag.Mode != releasecontract.ReleaseDropFlagBitset ||
			flag.WordIndex != uint32(index/64) ||
			flag.BitIndex != uint8(index%64) {
			t.Fatalf("drop flag %d = %#v", index, flag)
		}
		wantState := "drop-state:param:0:0"
		if index >= 64 {
			wantState = "drop-state:param:0:1"
		}
		if flag.StateValueID != wantState {
			t.Fatalf("drop flag %d state = %q, want %q", index, flag.StateValueID, wantState)
		}
	}
}
