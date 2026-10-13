package plir

import (
	"strings"
	"testing"

	"tetra_language/compiler/internal/frontend"
	"tetra_language/compiler/internal/module"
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

func TestOwnedCollectionCallRejectsMissingResultDescriptorV1(t *testing.T) {
	checked := checkedCollectionResultProgramV1(t, `func produce() -> [][]u8 uses alloc, mem:
    var xs: [][]u8 = core.collection_new<[]u8>(1)
    let fresh: []u8 = core.make_u8(2)
    xs[0] = fresh
    return xs
func main() -> Int uses alloc, mem:
    let xs: [][]u8 = produce()
    let old: []u8 = xs[0]
    return old.len
`)
	if _, err := FromCheckedProgram(checked); err != nil {
		t.Fatalf("valid owned collection result: %v", err)
	}
	sig := checked.FuncSigs["produce"]
	if sig.ReturnReleaseDescriptor == nil {
		t.Fatal("fixture producer lacks a return release descriptor")
	}
	sig.ReturnReleaseDescriptor = nil
	checked.FuncSigs["produce"] = sig
	_, err := FromCheckedProgram(checked)
	if err == nil || !strings.Contains(
		err.Error(), "owned collection result lacks authenticated release descriptor",
	) {
		t.Fatalf("forged missing collection result descriptor: %v", err)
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
