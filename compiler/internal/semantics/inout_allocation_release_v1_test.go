package semantics

import (
	"reflect"
	"testing"

	"tetra_language/compiler/internal/frontend"
)

func checkedOwnedInoutForTestV1(t *testing.T) *CheckedProgram {
	t.Helper()
	parsed, err := frontend.Parse([]byte(`
struct Pair:
    left: []u8
    right: []u8
func move(src: consume Pair, out: inout Pair) -> Int:
    out = src
    return 0
func main() -> Int:
    return 0
`))
	if err != nil {
		t.Fatal(err)
	}
	checked, err := Check(parsed)
	if err != nil {
		t.Fatal(err)
	}
	return checked
}

func TestOwnedInoutTransferRetainsExactSourceSummary(t *testing.T) {
	checked := checkedOwnedInoutForTestV1(t)
	want := map[int]ReturnResourceSummary{1: {
		"left":  {{ParamIndex: 0, ParamPath: "left"}},
		"right": {{ParamIndex: 0, ParamPath: "right"}},
	}}
	if got := checked.FuncSigs["move"].InoutSliceOwnerSummary; !reflect.DeepEqual(got, want) {
		t.Fatalf("inout allocation transfer provenance: got=%+v want=%+v", got, want)
	}
	sig := checked.FuncSigs["move"]
	if len(sig.ParamReleaseDescriptors) != 2 || sig.ParamReleaseDescriptors[1] == nil ||
		!reflect.DeepEqual(sig.ParamReleaseDescriptors[0], sig.ParamReleaseDescriptors[1]) {
		t.Fatal("owned inout writeback lacks its canonical aggregate descriptor")
	}
}

func TestInoutAllocationSummaryRejectsMissingOrBorrowedAuthority(t *testing.T) {
	for _, mutation := range []string{"missing", "unknown", "borrowed", "duplicate", "type"} {
		t.Run(mutation, func(t *testing.T) {
			checked := checkedOwnedInoutForTestV1(t)
			sig := checked.FuncSigs["move"]
			summary := sig.InoutSliceOwnerSummary[1]
			switch mutation {
			case "missing":
				delete(summary, "left")
			case "unknown":
				summary["left"][0].ParamIndex = regionUnknown
			case "borrowed":
				sig.ParamOwnership[0] = "inout"
			case "duplicate":
				summary["right"][0].ParamPath = "left"
			case "type":
				copyInfo := *checked.Types["Pair"]
				copyInfo.Fields = append(copyInfo.Fields[:0:0], copyInfo.Fields...)
				copyInfo.Fields[0].TypeName = "[]u16"
				checked.Types["OtherPair"] = &copyInfo
				sig.ParamTypes[0] = "OtherPair"
			}
			if inoutAllocationSummaryOwnsEveryLeafV1(sig, "Pair", summary, checked.Types) {
				t.Fatal("summary minted outgoing allocation authority")
			}
		})
	}
}

func TestInoutAllocationInterfaceRequiresAuthenticatedRoot(t *testing.T) {
	checked := checkedOwnedInoutForTestV1(t)
	sig := checked.FuncSigs["move"]
	sig.ReleaseContractLocal = false
	sig.ParamReleaseDescriptors[1] = nil
	checked.FuncSigs["move"] = sig
	if err := populateInoutAllocationReleaseV1(checked); err == nil {
		t.Fatal("imported inout contract silently derived missing authority")
	}
}

func TestInoutAllocationRejectsDuplicatedWritebackAuthority(t *testing.T) {
	checked := checkedOwnedInoutForTestV1(t)
	sig := checked.FuncSigs["move"]
	sig.ParamTypes = append(sig.ParamTypes, "Pair")
	sig.ParamOwnership = append(sig.ParamOwnership, "inout")
	sig.InoutSliceOwnerSummary[2] = cloneReturnResourceSummary(sig.InoutSliceOwnerSummary[1])
	checked.FuncSigs["move"] = sig
	if err := populateInoutAllocationReleaseV1(checked); err == nil {
		t.Fatal("one source allocation was exported through two owning destinations")
	}
}

func TestInoutAllocationWritebackRetiresOnlyOwnedAliases(t *testing.T) {
	checked := checkedOwnedInoutForTestV1(t)
	state := newRegionState(nil)
	for _, path := range []string{"src.left", "src.right", "old", "out.left"} {
		state.ownedAllocationSlices[path] = true
	}
	state.bindOwnershipAlias("out.left", "old")
	state.bindOwnershipAlias("out.right", "view")
	state.bindOwnershipAlias("left_alias", "out.left")
	state.bindOwnershipAlias("right_alias", "out.right")
	pos := frontend.Position{Line: 12, Col: 5}
	call := &frontend.CallExpr{Name: "move", At: pos, Args: []frontend.Expr{
		&frontend.IdentExpr{Name: "src"}, &frontend.IdentExpr{Name: "out"},
	}}
	applyInoutAllocationAuthorityV1(call, checked.FuncSigs["move"], checked.FuncSigs,
		checked.Types, "", nil, state)
	for _, path := range []string{"old", "left_alias"} {
		if err := state.checkNotConsumed(path, pos); err == nil {
			t.Fatalf("old owned allocation alias remained usable: %s", path)
		}
	}
	for _, path := range []string{"view", "right_alias", "out.left", "out.right"} {
		if err := state.checkNotConsumed(path, pos); err != nil {
			t.Fatalf("borrowed or replacement allocation was consumed: %s: %v", path, err)
		}
		wantOwned := path == "out.left" || path == "out.right"
		if ownedAllocationPathHasAuthority(path, state) != wantOwned {
			t.Fatalf("incorrect allocation authority after writeback: %s", path)
		}
	}
	state.clearConsumedTree("old")
	state.ownedAllocationSlices["old"] = true
	if err := state.checkNotConsumed("left_alias", pos); err == nil {
		t.Fatal("rebinding the old source revived an alias to its freed allocation")
	}
}
