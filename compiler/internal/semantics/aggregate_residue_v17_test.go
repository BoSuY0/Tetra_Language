package semantics

import (
	"strings"
	"testing"

	"tetra_language/compiler/internal/frontend"
	"tetra_language/compiler/internal/module"
)

const aggregateResidueNamedV17 = `struct Named:
    data: []u8
    id: Int
`

const aggregateResidueStepV17 = `func step(i: Int) -> Int uses alloc, mem:
    var src: []u8 = core.make_u8(64)
    let rec: Named = make(i % 2, src)
    return rec.id + rec.data.len - 64
func main() -> Int uses alloc, mem:
    return step(0)
`

func aggregateResidueCheckV17(t *testing.T, source string) (*CheckedProgram, error) {
	t.Helper()
	file, err := frontend.ParseFile([]byte(source), "main.tetra")
	if err != nil {
		t.Fatal(err)
	}
	return CheckWorldOpt(&module.World{
		EntryModule: file.Module, Files: []*frontend.FileAST{file},
		ByModule: map[string]*frontend.FileAST{file.Module: file},
	}, CheckOptions{RequireMain: true, CanonicalAggregateReleaseV1: true,
		ExplicitMemoryRuntimeV2: true})
}

func aggregateResidueSigV17(t *testing.T, checked *CheckedProgram, name string) FuncSig {
	t.Helper()
	for qualified, sig := range checked.FuncSigs {
		if qualified == name || strings.HasSuffix(qualified, "."+name) {
			return sig
		}
	}
	t.Fatalf("%s not checked", name)
	return FuncSig{}
}

// A producer whose every return builds the slice leaf from a fresh copy
// gives the caller the only owner of that leaf, although a parameter of the
// same slice type exists. A return that aliases the parameter, a leaf read
// through a local and a leaf that another field copies from keep the
// refusal: the producer is quarantined or the caller keeps the ambiguous
// return leaf diagnostic.
func TestAggregateResidueV17FreshCopyLeaf(t *testing.T) {
	leaf := OwnedAllocationLeafV1{Path: "data", TypeName: "[]u8"}
	for _, row := range []struct {
		name, producer, want string
		fresh                bool
	}{
		{"two_copy_returns", `func make(n: Int, src: []u8) -> Named uses alloc, mem:
    if n == 0:
        return Named(data: src.copy(), id: 0)
    return Named(data: src.copy(), id: 1)
`, "", true},
		{"make_and_copy", `func make(n: Int, src: []u8) -> Named uses alloc, mem:
    if n == 0:
        return Named(data: core.make_u8(64), id: 0)
    return Named(data: src.copy(), id: 1)
`, "", true},
		{"copy_and_alias", `func make(n: Int, src: []u8) -> Named uses alloc, mem:
    if n == 0:
        return Named(data: src.copy(), id: 0)
    return Named(data: src, id: 1)
`, "aggregate transfer", false},
		{"copy_through_local", `func make(n: Int, src: []u8) -> Named uses alloc, mem:
    let copied: []u8 = src.copy()
    return Named(data: copied, id: n)
`, "aggregate transfer", false},
	} {
		t.Run(row.name, func(t *testing.T) {
			checked, err := aggregateResidueCheckV17(t,
				aggregateResidueNamedV17+row.producer+aggregateResidueStepV17)
			if err != nil {
				t.Fatal(err)
			}
			producer := aggregateResidueSigV17(t, checked, "make")
			got := AggregateReturnLeafProvenFreshV17(producer, leaf, checked.Types)
			if got != row.fresh {
				t.Fatalf("proven fresh = %v, want %v (unsupported %q)", got, row.fresh,
					producer.ReleaseLifecycleUnsupported)
			}
			step := aggregateResidueSigV17(t, checked, "step")
			reasons := step.ReleaseLifecycleUnsupported + producer.ReleaseLifecycleUnsupported
			if row.want == "" && reasons != "" {
				t.Fatalf("release lifecycle unsupported: %s", reasons)
			}
			if !strings.Contains(reasons, row.want) {
				t.Fatalf("release lifecycle unsupported = %q, want %q", reasons, row.want)
			}
		})
	}
}

// The fresh contract needs a local, non-generic struct result with no
// summarized provenance and a by-value parameter of the leaf's slice type.
func TestAggregateResidueV17ContractClass(t *testing.T) {
	checked, err := aggregateResidueCheckV17(t, aggregateResidueNamedV17+
		`func make(n: Int, src: []u8) -> Named uses alloc, mem:
    return Named(data: src.copy(), id: n)
`+aggregateResidueStepV17)
	if err != nil {
		t.Fatal(err)
	}
	types := checked.Types
	base := aggregateResidueSigV17(t, checked, "make")
	leaf := OwnedAllocationLeafV1{Path: "data", TypeName: "[]u8"}
	if !aggregateResidueFreshContractV17(base, leaf, types) {
		t.Fatal("fresh contract refused")
	}
	for _, row := range []struct {
		name   string
		mutate func(*FuncSig, *OwnedAllocationLeafV1)
	}{
		{"generic", func(s *FuncSig, _ *OwnedAllocationLeafV1) { s.Generic = true }},
		{"async", func(s *FuncSig, _ *OwnedAllocationLeafV1) { s.Async = true }},
		{"throws", func(s *FuncSig, _ *OwnedAllocationLeafV1) { s.ThrowsType = "Err" }},
		{"borrowed_result", func(s *FuncSig, _ *OwnedAllocationLeafV1) {
			s.ReturnOwnership = "borrow"
		}},
		{"region_summary", func(s *FuncSig, l *OwnedAllocationLeafV1) {
			s.ReturnRegionSummary = map[string]int{l.Path: 1}
		}},
		{"region_param", func(s *FuncSig, _ *OwnedAllocationLeafV1) { s.ReturnRegionParam = 1 }},
		{"consumed_param", func(s *FuncSig, _ *OwnedAllocationLeafV1) {
			s.ParamOwnership = []string{"", "consume"}
		}},
		{"unknown_leaf", func(_ *FuncSig, l *OwnedAllocationLeafV1) { l.Path = "other" }},
		{"no_leaf", func(_ *FuncSig, l *OwnedAllocationLeafV1) { l.Path = "" }},
		{"not_local", func(s *FuncSig, _ *OwnedAllocationLeafV1) { s.ReleaseContractLocal = false }},
	} {
		t.Run(row.name, func(t *testing.T) {
			sig, probe := base, leaf
			sig.ReturnRegionSummary = nil
			row.mutate(&sig, &probe)
			if aggregateResidueFreshContractV17(sig, probe, types) {
				t.Fatal("fresh contract accepted")
			}
		})
	}
}

// Every return of the body is collected, nested ones included.
func TestAggregateResidueV17CollectsNestedReturns(t *testing.T) {
	file, err := frontend.ParseFile([]byte(aggregateResidueNamedV17+
		`func make(n: Int, src: []u8) -> Named uses alloc, mem:
    var k: Int = 0
    while k < n:
        if k == 3:
            return Named(data: core.make_u8(8), id: k)
        k = k + 1
    if n == 0:
        return Named(data: core.make_u8(4), id: 0)
    else:
        k = 1
    return Named(data: src, id: k)
`), "main.tetra")
	if err != nil {
		t.Fatal(err)
	}
	var returns []*frontend.ReturnStmt
	aggregateResidueCollectReturnsV17(file.Funcs[0].Body, &returns)
	if len(returns) != 3 {
		t.Fatalf("returns = %d, want 3", len(returns))
	}
	if aggregateResidueReturnsFreshV17(returns, "data") ||
		!aggregateResidueAnyReturnFreshV17(returns, "data") ||
		!aggregateResidueReturnsFreshV17(returns[:2], "data") {
		t.Fatal("return freshness misread")
	}
	if aggregateResidueReturnsFreshV17(nil, "data") {
		t.Fatal("a body without returns is fresh")
	}
}
