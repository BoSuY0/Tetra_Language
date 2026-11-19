package plir

import (
	"slices"
	"strings"
	"testing"

	"tetra_language/compiler/internal/frontend"
	"tetra_language/compiler/internal/module"
	"tetra_language/compiler/internal/releasecontract"
	"tetra_language/compiler/internal/semantics"
)

func checkedCollectionResultProgramV1(t *testing.T, source string) *semantics.CheckedProgram {
	t.Helper()
	file, err := frontend.ParseFile([]byte(source), "collection_result.tetra")
	if err != nil {
		t.Fatal(err)
	}
	checked, err := semantics.CheckWorldOpt(&module.World{
		EntryModule: file.Module,
		Files:       []*frontend.FileAST{file},
		ByModule:    map[string]*frontend.FileAST{file.Module: file},
	}, semantics.CheckOptions{
		RequireMain: true, CanonicalAggregateReleaseV1: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	return checked
}

func buildCollectionResultFuncV1(
	t *testing.T, checked *semantics.CheckedProgram, name string,
) (Function, error) {
	t.Helper()
	context, err := newCanonicalBuilderContextV1(checked)
	if err != nil {
		t.Fatal(err)
	}
	for _, fn := range checked.Funcs {
		if fn.Name == name {
			return context.buildFunctionV1(fn, semantics.LoopCurrentOwnerCandidateV1{}, false)
		}
	}
	t.Fatalf("function %q not found", name)
	panic("unreachable")
}

func TestOwnedCollectionCallRejectsMissingResultDescriptorV1(t *testing.T) {
	checked := checkedCollectionResultProgramV1(t, collectionOwnedProducerV1+`
func main() -> Int uses alloc, mem:
    let xs: [][]u8 = produce()
    let old: []u8 = xs[0]
    return old.len
`)
	prog, err := FromCheckedProgram(checked)
	if err != nil {
		t.Fatalf("valid owned collection result: %v", err)
	}
	if err := VerifyProgram(prog); err != nil {
		t.Fatalf("verify valid owned collection result: %v", err)
	}
	sig := checked.FuncSigs["produce"]
	if sig.ReturnReleaseDescriptor == nil {
		t.Fatal("fixture producer lacks a return release descriptor")
	}
	element := checked.FuncSigs["core.make_u8"].ReturnReleaseDescriptor
	if element == nil || element.DescriptorID == sig.ReturnReleaseDescriptor.DescriptorID {
		t.Fatal("fixture lacks a distinct authenticated element descriptor")
	}
	index := 0
	for _, test := range []struct {
		name string
		ref  *releasecontract.ReleaseDescriptorRefV1
		want string
	}{
		{"missing", nil, "owned collection result lacks authenticated release descriptor"},
		{"foreign", element, "owned collection result has a noncanonical release descriptor"},
		{"ambiguous", &releasecontract.ReleaseDescriptorRefV1{
			Kind:           releasecontract.DescriptorRefConcrete,
			DescriptorID:   sig.ReturnReleaseDescriptor.DescriptorID,
			TypeParamIndex: &index,
		}, "owned collection result has a noncanonical release descriptor"},
	} {
		t.Run(test.name, func(t *testing.T) {
			sig.ReturnReleaseDescriptor = test.ref
			checked.FuncSigs["produce"] = sig
			_, err := buildCollectionResultFuncV1(t, checked, "main")
			if err == nil || !strings.Contains(err.Error(), test.want) {
				t.Fatalf("collection result: got %v, want %q", err, test.want)
			}
			if _, err := FromCheckedProgram(checked); err == nil {
				t.Fatal("whole-program materialization accepted the invalid descriptor")
			}
		})
	}
}

const collectionOwnedProducerV1 = `func produce() -> [][]u8 uses alloc, mem:
    var xs: [][]u8 = core.collection_new<[]u8>(1)
    let fresh: []u8 = core.make_u8(2)
    xs[0] = fresh
    return xs
`

func TestOwnedCollectionFieldResultRequiresElementReleaseContractV1(t *testing.T) {
	const source = `struct Packet:
    data: [][]u8
` + collectionOwnedProducerV1 + `
func pack() -> Packet uses alloc, mem:
    var items: [][]u8 = produce()
    let result: Packet = Packet(data: items)
    return result
`
	const want = "owned collection field result Packet.data lacks an element release contract"
	checked := checkedCollectionResultProgramV1(t, source+`
func main() -> Int uses alloc, mem:
    let result: Packet = pack()
    return result.data[0].len
`)
	pack, err := buildCollectionResultFuncV1(t, checked, "pack")
	if err != nil {
		t.Fatal(err)
	}
	if len(pack.Ops) == 0 || len(pack.ReleaseBindings) != 1 || len(pack.CleanupPlan) != 0 {
		t.Fatalf("callee does not have one backing owner and no exit drop: %+v", pack)
	}
	binding := pack.ReleaseBindings[0]
	birth := pack.Ops[0]
	exit := pack.Ops[len(pack.Ops)-1]
	backing := checked.FuncSigs["produce"].ReturnReleaseDescriptor
	if backing == nil || binding.DescriptorID != backing.DescriptorID ||
		binding.ValueID != "local:items" ||
		birth.Kind != OpCall || birth.CallTarget != "produce" || len(birth.ReleaseUses) != 1 ||
		birth.ReleaseUses[0].Role != ReleaseUseProduce ||
		birth.ReleaseUses[0].BindingID != binding.ID ||
		!slices.ContainsFunc(pack.Values, func(value Value) bool {
			return value.ID == "view:result.data" && value.Lifetime.Owner == binding.ValueID
		}) ||
		exit.Kind != OpReturn ||
		!equalStrings(exit.Inputs, []string{"result", binding.ValueID}) ||
		len(exit.ReleaseUses) != 1 || exit.ReleaseUses[0].Role != ReleaseUseTransfer ||
		exit.ReleaseUses[0].BindingID != binding.ID ||
		exit.ReleaseUses[0].DescriptorID != binding.DescriptorID {
		t.Fatalf("callee did not retire the exact source binding: %+v, %+v", binding, exit)
	}
	sig := checked.FuncSigs["pack"]
	if sig.ReturnReleaseDescriptor != nil {
		t.Fatal("fixture already exports an aggregate release descriptor")
	}
	if _, err := FromCheckedProgram(checked); err == nil || !strings.Contains(err.Error(), want) {
		t.Fatalf("descriptorless aggregate call: got %v, want %q", err, want)
	}
	sig.ReturnReleaseDescriptor = backing
	checked.FuncSigs["pack"] = sig
	if _, err := FromCheckedProgram(checked); err == nil || !strings.Contains(err.Error(), want) {
		t.Fatalf("backing descriptor substituted for aggregate: got %v, want %q", err, want)
	}
	for _, test := range []struct{ name, source string }{
		{"discarded", source + `
func main() -> Int uses alloc, mem:
    pack()
    return 0
`},
		{"another_owner", strings.Replace(source, "    return result\n",
			"    let other: []u8 = core.make_u8(5)\n    return result\n", 1) + `
func main() -> Int uses alloc, mem:
    let result: Packet = pack()
    return result.data[0].len
`},
	} {
		t.Run(test.name, func(t *testing.T) {
			checked := checkedCollectionResultProgramV1(t, test.source)
			_, err := FromCheckedProgram(checked)
			if err == nil || !strings.Contains(err.Error(), want) {
				t.Fatalf("aggregate call: got %v, want %q", err, want)
			}
		})
	}
}

func TestBorrowedCollectionFieldResultNeedsNoElementReleaseContractV1(t *testing.T) {
	checked := checkedCollectionResultProgramV1(t, `struct Packet:
    data: [][]u8
func view(value: borrow Packet) -> borrow Packet:
    return value
func inspect(value: borrow Packet) -> Int:
    let alias: Packet = view(value)
    return alias.data[0].len
func main() -> Int:
    return 0
`)
	if _, err := FromCheckedProgram(checked); err != nil {
		t.Fatalf("borrowed aggregate result: %v", err)
	}
}

func TestBorrowedCollectionCallNeedsNoResultDescriptorV1(t *testing.T) {
	checked := checkedCollectionResultProgramV1(t, `func view(xs: borrow [][]u8) -> borrow [][]u8:
    return xs
func inspect(xs: borrow [][]u8) -> Int:
    let ys: [][]u8 = view(xs)
    return ys[0].len
func main() -> Int:
    return 0
`)
	if checked.FuncSigs["view"].ReturnReleaseDescriptor != nil {
		t.Fatal("borrowed collection result unexpectedly owns a release descriptor")
	}
	if _, err := FromCheckedProgram(checked); err != nil {
		t.Fatalf("borrowed collection result: %v", err)
	}
}
