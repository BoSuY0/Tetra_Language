package plir

import (
	"strings"
	"testing"

	"tetra_language/compiler/internal/semantics"
)

// nestedClaimProgramV1 is a frame that hands its claim back one struct deeper
// than the plan can name: graph_init returns a Graph whose single owned field
// is a Tree, and the allocation is inside that Tree.
const nestedClaimProgramV1 = `
struct Tree:
    storage: []i32
    len: Int

struct Graph:
    tree: Tree
    schema_version: Int

func tree_init(capacity: Int) -> Tree
uses alloc, mem:
    let storage: []i32 = core.make_i32(capacity)
    return Tree(storage: storage, len: 0)

func graph_init(capacity: Int) -> Graph
uses alloc, mem:
    return Graph(tree: tree_init(capacity), schema_version: 1)

func step() -> Int
uses alloc, mem:
    let graph: Graph = graph_init(4)
    return graph.tree.storage.len - 4

func main() -> Int
uses alloc, mem:
    return step()
`

// TestOwnedAllocationSliceTypeNamesEveryAllocatedSliceV1 pins the predicate to
// the four types core.make_* produces. It is read by two refusals that decide
// whether a claim may travel without release metadata, so a type missing from
// it is a claim nobody checks rather than a shape nobody writes.
func TestOwnedAllocationSliceTypeNamesEveryAllocatedSliceV1(t *testing.T) {
	for _, typeName := range []string{"[]u8", "[]u16", "[]i32", "[]bool"} {
		if !plirOwnedAllocationSliceType(typeName) {
			t.Errorf("plirOwnedAllocationSliceType(%q) = false, want true", typeName)
		}
	}
	for _, typeName := range []string{"[]i64", "Tree", "i32", "borrow []u8", ""} {
		if plirOwnedAllocationSliceType(typeName) {
			t.Errorf("plirOwnedAllocationSliceType(%q) = true, want false", typeName)
		}
	}
}

// TestVerifyFunctionRejectsEveryOwnedSliceThrowWithoutContractV1 walks the same
// four types through the throw refusal. []bool used to pass this check while
// the other three were refused.
func TestVerifyFunctionRejectsEveryOwnedSliceThrowWithoutContractV1(t *testing.T) {
	for _, typeName := range []string{"[]u8", "[]u16", "[]i32", "[]bool"} {
		summary, err := FunctionSummaryFromFuncSig("fail", semantics.FuncSig{
			ReturnType:          "i32",
			ThrowsType:          typeName,
			ReturnRegionParam:   semantics.SummaryParamNone,
			ReturnResourceParam: semantics.SummaryParamNone,
		})
		if err != nil {
			t.Fatalf("FunctionSummaryFromFuncSig %s: %v", typeName, err)
		}
		err = VerifyFunction(Function{Name: "fail", Summary: summary})
		if err == nil || !strings.Contains(
			err.Error(),
			"owned allocation slice throw is missing authenticated release metadata",
		) {
			t.Errorf("VerifyFunction %s error = %v, want throw rejection", typeName, err)
		}
	}
}

// TestCallResultRefusesAClaimItCannotAnchorV1 states the refusal the run-time
// evidence asked for. A frame whose returned aggregate carries its allocation
// inside a second aggregate has no name the plan can hang a release on, and
// building the call anyway produced a program that ran to completion and then
// died at exit with MEMRT2011, the teardown freeze refusing a root whose live
// counters were not zero.
func TestCallResultRefusesAClaimItCannotAnchorV1(t *testing.T) {
	checked := checkedProgram(t, nestedClaimProgramV1)
	treeInit := checked.FuncSigs["tree_init"]
	if treeInit.ReturnReleaseDescriptor == nil {
		t.Fatal("tree_init advertises no claim, so the fixture proves nothing")
	}
	// No proof gives a forwarder a claim today, so the fixture says by hand
	// what a future one would say: graph_init hands a release back.
	graphInit := checked.FuncSigs["graph_init"]
	graphInit.ReleaseLifecycleUnsupported = ""
	graphInit.ReturnReleaseDescriptor = treeInit.ReturnReleaseDescriptor
	checked.FuncSigs["graph_init"] = graphInit
	step := checked.FuncSigs["step"]
	step.ReleaseLifecycleUnsupported = ""
	checked.FuncSigs["step"] = step

	_, err := FromCheckedProgram(checked)
	if err == nil || !strings.Contains(
		err.Error(),
		"which the release plan cannot anchor an allocation on",
	) {
		t.Fatalf("FromCheckedProgram error = %v, want an unanchorable claim rejection", err)
	}
}

// TestCallResultAdoptsAClaimItCanAnchorV1 is the control. The same fixture,
// with the caller taking the Tree straight from tree_init, keeps its binding:
// the refusal above is about the shape of the claim and not about the fixture.
func TestCallResultAdoptsAClaimItCanAnchorV1(t *testing.T) {
	prog := releaseLifecycleProgram(t, `
struct Tree:
    storage: []i32
    len: Int

func tree_init(capacity: Int) -> Tree
uses alloc, mem:
    let storage: []i32 = core.make_i32(capacity)
    return Tree(storage: storage, len: 0)

func main() -> Int
uses alloc, mem:
    let tree: Tree = tree_init(4)
    return tree.storage.len - 4
`)
	fn := findPLIRFunction(t, prog, "main")
	binding := releaseBindingForValue(t, fn, valueID(ValueLocal, "tree.storage"))
	if binding.TypeName != "[]i32" {
		t.Fatalf("adopted binding = %#v, want the allocated slice", binding)
	}
	if err := VerifyProgram(prog); err != nil {
		t.Fatalf("VerifyProgram: %v", err)
	}
}
