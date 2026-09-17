package semantics

import (
	"reflect"
	"strings"
	"testing"

	"tetra_language/compiler/internal/frontend"
	"tetra_language/compiler/internal/module"
	"tetra_language/compiler/internal/releasecontract"
)

const aggregateResultSourceV1 = `
struct Pair:
    first: []u8
    second: []u8
func produce() -> Pair uses alloc, mem:
    let value = Pair(first: make_u8(19), second: make_u8(37))
    return value
func forward() -> Pair uses alloc, mem:
    return produce()
func dispose(value: consume Pair) -> Int uses mem:
    drop(value)
    return 0
func main() -> Int uses alloc, mem:
    let value = forward()
    return dispose(value)
`

func checkAggregateResultSourceV1(
	t *testing.T, source string, enabled bool,
) (*CheckedProgram, error) {
	t.Helper()
	file, err := frontend.ParseFile([]byte(source), "aggregate-result.tetra")
	if err != nil {
		t.Fatal(err)
	}
	return CheckWorldOpt(&module.World{
		EntryModule: file.Module, Files: []*frontend.FileAST{file},
		ByModule: map[string]*frontend.FileAST{file.Module: file},
	}, CheckOptions{RequireMain: true, CanonicalAggregateReleaseV1: enabled})
}

func TestAggregateResultReleaseV1OwnedSource(t *testing.T) {
	for _, element := range []string{"u8", "u16", "i32", "bool"} {
		t.Run(element, func(t *testing.T) {
			source := strings.ReplaceAll(strings.ReplaceAll(aggregateResultSourceV1,
				"[]u8", "[]"+element), "make_u8", "make_"+element)
			checked, err := checkAggregateResultSourceV1(t, source, true)
			if err != nil {
				t.Fatal(err)
			}
			for _, name := range []string{"produce", "forward"} {
				sig := checked.FuncSigs[name]
				if !AggregateAllocationReleaseReferenceMatchesV1(
					sig.ReturnType, checked.Types, sig.ReturnReleaseDescriptor,
				) {
					t.Fatalf("%s lacks exact aggregate result ownership", name)
				}
				found := false
				for _, descriptor := range checked.ReleaseDescriptors {
					found = found || descriptor.ID == sig.ReturnReleaseDescriptor.DescriptorID
				}
				if !found {
					t.Fatalf("%s result root is missing from the checked descriptor pool", name)
				}
			}
		})
	}
}

func TestAggregateResultReleaseV1SourceForms(t *testing.T) {
	for name, source := range map[string]string{
		"inline": strings.Replace(aggregateResultSourceV1,
			"    let value = Pair(first: make_u8(19), second: make_u8(37))\n    return value",
			"    return Pair(first: make_u8(19), second: make_u8(37))", 1),
		"named-call": strings.Replace(aggregateResultSourceV1, "    return produce()",
			"    let result = produce()\n    return result", 1),
		"alias": strings.Replace(aggregateResultSourceV1, "    return value",
			"    let alias = value\n    return alias", 1),
		"nested": strings.ReplaceAll(strings.Replace(aggregateResultSourceV1,
			"struct Pair:", "struct Box:\n    value: Pair\nstruct Pair:", 1),
			"    return produce()", "    let box = Box(value: produce())\n    return box.value"),
		"consume-entry": strings.Replace(aggregateResultSourceV1, "    return produce()",
			"    let result = produce()\n    return relay(result)\n"+
				"func relay(value: consume Pair) -> Pair uses mem:\n    return value", 1),
		"drop-result": strings.Replace(aggregateResultSourceV1, "    return dispose(value)",
			"    drop(value)\n    return 0", 1),
		"partial-cleanup": strings.Replace(aggregateResultSourceV1, "    return dispose(value)",
			"    drop(value.first)\n    return value.second.len", 1),
		"branches": strings.Replace(aggregateResultSourceV1, "    return produce()",
			"    if true:\n        return produce()\n    return produce()", 1),
	} {
		t.Run(name, func(t *testing.T) {
			if _, err := checkAggregateResultSourceV1(t, source, true); err != nil {
				t.Fatal(err)
			}
		})
	}
}

func TestAggregateResultReleaseV1RejectsMissingAuthority(t *testing.T) {
	for name, change := range map[string]struct{ old, replacement string }{
		"partial-return": {"    return value", "    drop(value.first)\n    return value"},
		"dropped-return": {"    return value", "    drop(value)\n    return value"},
		"consumed-return": {"    return value",
			"    let ignored = dispose(value)\n    return value"},
		"duplicate-leaves": {"    let value = Pair(first: make_u8(19), second: make_u8(37))",
			"    let bytes = make_u8(19)\n    let value = Pair(first: bytes, second: bytes)"},
		"borrowed-leaf": {"    let value = Pair(first: make_u8(19), second: make_u8(37))",
			"    let bytes = make_u8(19)\n" +
				"    let value = Pair(first: bytes.borrow(), second: make_u8(37))"},
		"caller-double-drop": {"    return dispose(value)",
			"    drop(value)\n    drop(value)\n    return 0"},
		"caller-moved-source": {"    return dispose(value)",
			"    let alias = value\n    drop(alias)\n    return dispose(value)"},
		"caller-partial-consume": {"    return dispose(value)",
			"    drop(value.first)\n    return dispose(value)"},
		"one-invalid-branch": {"    return value",
			"    if true:\n        drop(value.first)\n        return value\n    return value"},
	} {
		t.Run(name, func(t *testing.T) {
			source := strings.Replace(aggregateResultSourceV1, change.old, change.replacement, 1)
			_, err := checkAggregateResultSourceV1(t, source, true)
			if err == nil {
				t.Fatal("result contract invented allocation authority")
			}
			if !strings.Contains(err.Error(), "consum") &&
				!strings.Contains(err.Error(), "owned allocation") &&
				!strings.Contains(err.Error(), "borrow") &&
				!strings.Contains(err.Error(), "return region") {
				t.Fatalf("unexpected rejection: %v", err)
			}
		})
	}
}

func TestAggregateResultReleaseV1KeepsModeBoundary(t *testing.T) {
	source := aggregateResultSourceV1[:strings.Index(aggregateResultSourceV1, "func forward")]
	source += "func main() -> Int:\n    return 0\n"
	checked, err := checkAggregateResultSourceV1(t, source, false)
	if err != nil {
		t.Fatal(err)
	}
	if checked.FuncSigs["produce"].ReturnReleaseDescriptor != nil {
		t.Fatal("legacy mode received an allocation-record result contract")
	}
}

func TestAggregateResultReleaseV1KeepsUnplannedSourceQuarantined(t *testing.T) {
	for name, change := range map[string]struct{ old, replacement string }{
		"inline": {"    let value = Pair(first: make_u8(19), second: make_u8(37))\n    return value",
			"    return Pair(first: make_u8(19), second: make_u8(37))"},
		"alias":  {"    return value", "    let alias = value\n    return alias"},
		"branch": {"    return value", "    if true:\n        return value\n    return value"},
	} {
		t.Run(name, func(t *testing.T) {
			source := strings.Replace(aggregateResultSourceV1, change.old, change.replacement, 1)
			checked, err := checkAggregateResultSourceV1(t, source, true)
			if err != nil {
				t.Fatal(err)
			}
			for _, target := range []string{"produce", "forward", "main"} {
				if checked.FuncSigs[target].ReleaseLifecycleUnsupported == "" {
					t.Fatalf("%s outran an unplanned result lifecycle", target)
				}
			}
		})
	}
}

func TestAggregateResultReleaseV1AuthenticatesCallObservation(t *testing.T) {
	checked, err := checkAggregateResultSourceV1(t, aggregateResultSourceV1, true)
	if err != nil {
		t.Fatal(err)
	}
	sig := checked.FuncSigs["produce"]
	call := &frontend.CallExpr{Name: "produce"}
	state := newRegionState(nil)
	read := func() map[string]string {
		return ownedAllocationTreeFromExpr(call, sig.ReturnType, checked.FuncSigs,
			checked.Types, "", nil, state)
	}
	if len(read()) != 0 {
		t.Fatal("unchecked AST call gained ownership from its result type")
	}
	state.checkedActorResultCalls = map[*frontend.CallExpr]string{call: "produce"}
	if got := read(); !reflect.DeepEqual(got, map[string]string{"first": "", "second": ""}) {
		t.Fatalf("checked call did not bind both result leaves: %v", got)
	}
	for name, mutate := range map[string]func(*FuncSig){
		"imported": func(s *FuncSig) { s.ReleaseContractLocal = false },
		"borrow":   func(s *FuncSig) { s.ReturnOwnership = "borrow" },
		"async":    func(s *FuncSig) { s.Async = true },
		"generic":  func(s *FuncSig) { s.Generic = true },
		"throws":   func(s *FuncSig) { s.ThrowsType = "i32" },
		"missing":  func(s *FuncSig) { s.ReturnReleaseDescriptor = nil },
		"foreign-root": func(s *FuncSig) {
			s.ReturnReleaseDescriptor = &releasecontract.ReleaseDescriptorRefV1{
				Kind: releasecontract.DescriptorRefConcrete, DescriptorID: "foreign",
			}
		},
	} {
		t.Run(name, func(t *testing.T) {
			candidate := sig
			mutate(&candidate)
			checked.FuncSigs["produce"] = candidate
			if len(read()) != 0 {
				t.Fatal("invalid result contract gained allocation authority")
			}
			checked.FuncSigs["produce"] = sig
		})
	}
	state.checkedActorResultCalls = map[*frontend.CallExpr]string{
		&frontend.CallExpr{Name: "produce"}: "produce",
	}
	if len(read()) != 0 {
		t.Fatal("a different AST observation authorized the call")
	}
	state.checkedActorResultCalls = map[*frontend.CallExpr]string{call: "forward"}
	if len(read()) != 0 {
		t.Fatal("a different resolved target authorized the call")
	}
}
