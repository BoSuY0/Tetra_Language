package semantics

import (
	"fmt"
	"strings"
	"testing"

	"tetra_language/compiler/internal/frontend"
	"tetra_language/compiler/internal/module"
)

func TestCollectionEnumResidueRefusalsV10(t *testing.T) {
	for _, test := range []struct{ name, source, diagnostic string }{
		{"struct_producer_payload", `struct Pair:
    left: []u8
    right: []u8
enum Packet:
    case pair(Pair)
    case empty
func makePair() -> Pair uses alloc, mem:
    return Pair{left: core.make_u8(8), right: core.make_u8(8)}
func main() -> Int uses alloc, mem:
    var xs: []Packet = core.collection_new<Packet>(2)
    let pair: Pair = makePair()
    xs[0] = Packet.pair(pair)
    return 0
`, "local struct literal owner"},
		{"direct_optional_payload", `enum Packet:
    case maybe([]u8?)
    case empty
func main() -> Int uses alloc, mem:
    var xs: []Packet = core.collection_new<Packet>(2)
    let payload: []u8? = core.make_u8(8)
    xs[0] = Packet.maybe(payload)
    return 0
`, "exact release claim"},
		{"borrowed_take", `enum Packet:
    case bytes([]u8)
    case empty
func take(xs: borrow []Packet) -> Int:
    let moved: Packet = xs[0]
    return 0
func main() -> Int uses alloc, mem:
    var xs: []Packet = core.collection_new<Packet>(2)
    return 0
`, "locally initialized stable slot"},
		{"enum_header_copy", `enum Packet:
    case bytes([]u8)
    case empty
func main() -> Int uses alloc, mem:
    var xs: []Packet = core.collection_new<Packet>(2)
    xs[0] = Packet.bytes(core.make_u8(8))
    let taken: Packet = xs[0]
    let alias: Packet = taken
    return 0
`, "checked nonthrowing owned producer"},
		{"duplicated_struct_owner", `struct Pair:
    left: []u8
    right: []u8
enum Packet:
    case pair(Pair)
    case empty
func main() -> Int uses alloc, mem:
    var xs: []Packet = core.collection_new<Packet>(2)
    let bytes: []u8 = core.make_u8(8)
    xs[0] = Packet.pair(Pair{left: bytes, right: bytes})
    return 0
`, "after consume"},
	} {
		t.Run(test.name, func(t *testing.T) {
			file, err := frontend.ParseFile([]byte(test.source), "enum-residue-v10.tetra")
			if err != nil {
				t.Fatal(err)
			}
			_, err = CheckWorldOpt(&module.World{
				EntryModule: file.Module, Files: []*frontend.FileAST{file},
				ByModule: map[string]*frontend.FileAST{file.Module: file},
			}, CheckOptions{
				RequireMain: true, CanonicalAggregateReleaseV1: true, ExplicitMemoryRuntimeV2: true,
			})
			if err == nil || !strings.Contains(err.Error(), test.diagnostic) {
				t.Fatalf("check = %v, want %q", err, test.diagnostic)
			}
		})
	}
}

func TestCollectionEnumInlinePutV10PreservesSumProofNodes(t *testing.T) {
	for _, count := range []int{1, 2, 3} {
		t.Run(fmt.Sprint(count), func(t *testing.T) {
			payloads, binders, drops := []string{}, []string{}, ""
			for i := 0; i < count; i++ {
				payloads = append(payloads, "[]u8")
				binders = append(binders, fmt.Sprintf("owner%d", i))
				if i > 0 {
					drops += fmt.Sprintf("            drop(owner%d)\n", i)
				}
			}
			params, setup, producer := "packet: consume Packet", "", ""
			if count > 1 {
				params = ""
				setup = "    let packet: Packet = make(true)\n"
				values := strings.TrimSuffix(strings.Repeat("fill(), ", count), ", ")
				producer = fmt.Sprintf(`func fill() -> []u8 uses alloc, mem:
    return core.make_u8(8)
func make(flag: Bool) -> Packet uses alloc, mem:
    if flag:
        return Packet.bytes(%s)
    return Packet.empty
`, values)
			}
			source := fmt.Sprintf(`enum Packet:
    case bytes(%s)
    case empty
%sfunc unpack(%s) -> []u8 uses alloc, mem:
%s    match packet:
        case Packet.bytes(%s):
%s            return owner0
        case Packet.empty:
            return core.make_u8(0)
func main() -> Int:
    return 0
`, strings.Join(payloads, ", "), producer, params, setup, strings.Join(binders, ", "), drops)
			file, err := frontend.ParseFile([]byte(source), "enum-proof-nodes-v10.tetra")
			if err != nil {
				t.Fatal(err)
			}
			checked, err := CheckWorldOpt(&module.World{
				EntryModule: file.Module, Files: []*frontend.FileAST{file},
				ByModule: map[string]*frontend.FileAST{file.Module: file},
			}, CheckOptions{
				RequireMain: true, CanonicalAggregateReleaseV1: true, ExplicitMemoryRuntimeV2: true,
			})
			if err != nil {
				t.Fatal(err)
			}
			found := false
			for _, fn := range checked.Funcs {
				if fn.Decl.Name != "unpack" {
					continue
				}
				found = true
				last := len(fn.Decl.Body) - 1
				match, ok := fn.Decl.Body[last].(*frontend.MatchStmt)
				if !ok || len(match.Cases) != 2 {
					t.Fatal("checked body lost its source match")
				}
				arm := &match.Cases[0]
				fact := fn.SumPayloadMatchMovesV3[arm]
				if fact == nil || fact.WholeRootClaim != (count == 1) || !fact.PartiallyConsumed ||
					fact.ActiveLeafCount != count || len(fact.BinderLeaves) != count {
					t.Fatalf("checked match arm lost its exact sum move proof: %+v", fact)
				}
				for i, binder := range binders {
					if fact.BinderLeaves[binder] != fmt.Sprintf("packet.bytes.%d", i) {
						t.Fatalf("binder %s lost its checked payload path", binder)
					}
				}
				prepareInlineEnumElementPutsV10(fn.Decl, checked.Types, fn.Module, fn.Imports)
				after, ok := fn.Decl.Body[last].(*frontend.MatchStmt)
				if !ok || after != match || &after.Cases[0] != arm ||
					fn.SumPayloadMatchMovesV3[&after.Cases[0]] != fact {
					t.Fatal("no-op inline put preparation replaced a proof-bearing match arm")
				}
			}
			if !found {
				t.Fatal("checked function unpack is absent")
			}
		})
	}
}
