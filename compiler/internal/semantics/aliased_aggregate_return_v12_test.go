package semantics

import (
	"strings"
	"testing"

	"tetra_language/compiler/internal/frontend"
	"tetra_language/compiler/internal/module"
)

const aliasedAggregateReturnTestSourceV12 = `
module main

struct SharedBuffer:
    storage: []u8
    empty_view: []u8

func pack(storage: []u8) -> SharedBuffer:
    return SharedBuffer(storage: storage, empty_view: storage.prefix(0))

func main() -> Int:
    return 0
`

func checkedAliasedAggregateReturnV12(
	t *testing.T,
	source string,
) (*CheckedProgram, CheckedFunc, frontend.Expr) {
	t.Helper()
	file, err := frontend.ParseFile([]byte(source), "aliased_aggregate_return_v12.tetra")
	if err != nil {
		t.Fatal(err)
	}
	checked, err := CheckWorldOpt(&module.World{
		EntryModule: file.Module,
		Files:       []*frontend.FileAST{file},
		ByModule:    map[string]*frontend.FileAST{file.Module: file},
	}, CheckOptions{
		RequireMain:                 true,
		CanonicalAggregateReleaseV1: true,
		ExplicitMemoryRuntimeV2:     true,
	})
	if err != nil {
		t.Fatal(err)
	}
	for _, fn := range checked.Funcs {
		if fn.Decl == nil || fn.Decl.Name != "pack" {
			continue
		}
		for _, stmt := range fn.Decl.Body {
			if result, ok := stmt.(*frontend.ReturnStmt); ok {
				return checked, fn, result.Value
			}
		}
	}
	t.Fatal("checked pack return is missing")
	return nil, CheckedFunc{}, nil
}

func TestAliasedAggregateReturnProofV12AdmitsEmptyPrefixView(t *testing.T) {
	checked, fn, expr := checkedAliasedAggregateReturnV12(
		t,
		aliasedAggregateReturnTestSourceV12,
	)
	proof, applicable, err := ProveAliasedAggregateReturnV12(
		fn,
		checked.FuncSigs[fn.Name],
		expr,
		checked.Types,
	)
	if err != nil {
		t.Fatal(err)
	}
	if !applicable || len(proof.Groups) != 1 || len(proof.Leaves) != 2 {
		t.Fatalf("proof = %#v, applicable = %t", proof, applicable)
	}
	group := proof.Groups[0]
	if group.OwnerPath != "storage" ||
		len(group.LeafPaths) != 2 ||
		proof.Leaves[0].Kind != AliasedAggregateReturnDirectOwnerV12 ||
		proof.Leaves[1].Kind != AliasedAggregateReturnEmptyViewV12 {
		t.Fatalf("unexpected alias proof: %#v", proof)
	}
}

func TestAliasedAggregateReturnProofV12AdmitsNonemptyPrefixView(t *testing.T) {
	source := strings.Replace(
		aliasedAggregateReturnTestSourceV12,
		"empty_view: storage.prefix(0)",
		"empty_view: storage.prefix(3)",
		1,
	)
	checked, fn, expr := checkedAliasedAggregateReturnV12(t, source)
	proof, applicable, err := ProveAliasedAggregateReturnV12(
		fn,
		checked.FuncSigs[fn.Name],
		expr,
		checked.Types,
	)
	if err != nil {
		t.Fatal(err)
	}
	if !applicable || len(proof.Leaves) != 2 ||
		proof.Leaves[0].Kind != AliasedAggregateReturnDirectOwnerV12 ||
		proof.Leaves[1].Kind != AliasedAggregateReturnNonemptyViewV12 {
		t.Fatalf("unexpected nonempty alias proof: %#v", proof)
	}
}

func TestAliasedAggregateReturnProofV12AdmitsSharedImmutableDirectAlias(t *testing.T) {
	source := strings.Replace(
		aliasedAggregateReturnTestSourceV12,
		"empty_view: storage.prefix(0)",
		"empty_view: storage",
		1,
	)
	checked, fn, expr := checkedAliasedAggregateReturnV12(t, source)
	proof, applicable, err := ProveAliasedAggregateReturnV12(
		fn,
		checked.FuncSigs[fn.Name],
		expr,
		checked.Types,
	)
	if err != nil {
		t.Fatal(err)
	}
	if !applicable || len(proof.Leaves) != 2 ||
		proof.Leaves[0].Kind != AliasedAggregateReturnDirectOwnerV12 ||
		proof.Leaves[1].Kind != AliasedAggregateReturnSharedImmutableV12 {
		t.Fatalf("unexpected shared alias proof: %#v", proof)
	}
}

func TestAliasedAggregateReturnProofV12AdmitsPriorMutableCarrier(t *testing.T) {
	for _, test := range []struct {
		name, replacement string
		kind              AliasedAggregateReturnLeafKindV12
	}{
		{
			name: "direct",
			replacement: "    var alias: []u8 = storage\n" +
				"    return SharedBuffer(storage: storage, empty_view: alias)",
			kind: AliasedAggregateReturnSharedImmutableV12,
		},
		{
			name: "reassigned-before-frozen-alias",
			replacement: "    var alias: []u8 = storage.prefix(0)\n" +
				"    alias = storage.prefix(3)\n" +
				"    let frozen: []u8 = alias\n" +
				"    return SharedBuffer(storage: storage, empty_view: frozen)",
			kind: AliasedAggregateReturnNonemptyViewV12,
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			source := strings.Replace(
				aliasedAggregateReturnTestSourceV12,
				"    return SharedBuffer(storage: storage, "+
					"empty_view: storage.prefix(0))",
				test.replacement,
				1,
			)
			checked, fn, expr := checkedAliasedAggregateReturnV12(t, source)
			proof, applicable, err := ProveAliasedAggregateReturnV12(
				fn,
				checked.FuncSigs[fn.Name],
				expr,
				checked.Types,
			)
			if err != nil {
				t.Fatal(err)
			}
			if !applicable || len(proof.Leaves) != 2 ||
				proof.Leaves[1].Kind != test.kind {
				t.Fatalf("unexpected mutable carrier proof: %#v", proof)
			}
		})
	}
}

func TestAliasedAggregateReturnProofV12RequiresExplicitV2CheckedFact(t *testing.T) {
	checked, fn, expr := checkedAliasedAggregateReturnV12(
		t,
		aliasedAggregateReturnTestSourceV12,
	)
	fn.ExplicitMemoryRuntimeV2 = false
	proof, applicable, err := ProveAliasedAggregateReturnV12(
		fn,
		checked.FuncSigs[fn.Name],
		expr,
		checked.Types,
	)
	if err != nil || applicable || len(proof.Leaves) != 0 {
		t.Fatalf("proof = %#v, applicable = %t, error = %v", proof, applicable, err)
	}
}

func TestAliasedAggregateReturnProofV12KeepsPreciseRefusals(t *testing.T) {
	for _, test := range []struct {
		name, old, replacement, want string
	}{
		{
			name: "mutation-after-frozen-alias",
			old: "    return SharedBuffer(storage: storage, " +
				"empty_view: storage.prefix(0))",
			replacement: "    var carrier: []u8 = storage\n" +
				"    let alias: []u8 = carrier\n" +
				"    carrier = storage.prefix(0)\n" +
				"    return SharedBuffer(storage: storage, empty_view: alias)",
			want: "changes after alias leaf",
		},
		{
			name: "control-flow-mutation-before-alias",
			old: "    return SharedBuffer(storage: storage, " +
				"empty_view: storage.prefix(0))",
			replacement: "    var carrier: []u8 = storage\n" +
				"    if storage.len > 0:\n" +
				"        carrier = storage.prefix(1)\n" +
				"    let alias: []u8 = carrier\n" +
				"    return SharedBuffer(storage: storage, empty_view: alias)",
			want: "has an unproved mutation before alias leaf",
		},
		{
			name: "dynamic-prefix",
			old: "    return SharedBuffer(storage: storage, " +
				"empty_view: storage.prefix(0))",
			replacement: "    let count: Int = 1\n" +
				"    return SharedBuffer(storage: storage, " +
				"empty_view: storage.prefix(count))",
			want: "must use a literal prefix length",
		},
		{
			name:        "unproved-suffix-view",
			old:         "empty_view: storage.prefix(0)",
			replacement: "empty_view: storage.suffix(0)",
			want:        "must be a direct owner or literal prefix view",
		},
		{
			name: "no-direct-owner",
			old:  "storage: storage, empty_view: storage.prefix(0)",
			replacement: "storage: storage.prefix(0), " +
				"empty_view: storage.prefix(0)",
			want: "has no direct owner leaf",
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			source := strings.Replace(
				aliasedAggregateReturnTestSourceV12,
				test.old,
				test.replacement,
				1,
			)
			checked, fn, expr := checkedAliasedAggregateReturnV12(t, source)
			_, applicable, err := ProveAliasedAggregateReturnV12(
				fn,
				checked.FuncSigs[fn.Name],
				expr,
				checked.Types,
			)
			if !applicable || err == nil || !strings.Contains(err.Error(), test.want) {
				t.Fatalf("proof error = %v, applicable = %t, want %q", err, applicable, test.want)
			}
		})
	}
}
