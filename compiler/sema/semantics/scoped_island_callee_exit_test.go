package semantics

import (
	"testing"

	"tetra_language/compiler/frontend/module"
	"tetra_language/compiler/frontend/syntax"
	"tetra_language/compiler/ir/releasecontract"
)

const scopedIslandCalleeEarlyReturnSemanticsSourceV12 = `
func exercise() -> Int
uses alloc, islands, mem:
    island(64) as isl:
        var bytes: []u8 = core.island_make_u8(isl, 1)
        bytes[0] = 7
        if bytes[0] == 7:
            return 42
    return 1

func main() -> Int
uses alloc, islands, mem:
    return exercise() - 42
`

func TestScopedIslandCalleeEarlyReturnSemanticsV12(t *testing.T) {
	file, err := frontend.ParseFile(
		[]byte(scopedIslandCalleeEarlyReturnSemanticsSourceV12),
		"scoped-island-callee-exit-v12.tetra",
	)
	if err != nil {
		t.Fatal(err)
	}
	world := &module.World{
		EntryModule: file.Module,
		Files:       []*frontend.FileAST{file},
		ByModule:    map[string]*frontend.FileAST{file.Module: file},
	}
	checked, err := CheckWorldOpt(world, CheckOptions{
		RequireMain:                 true,
		CanonicalAggregateReleaseV1: true,
		ExplicitMemoryRuntimeV2:     true,
	})
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]struct {
		marker     string
		control    bool
		lifecycle  bool
		dataflow   bool
		quarantine bool
	}{
		"exercise": {
			marker:     ReleaseLifecycleUnsupportedControlFlowV1,
			control:    true,
			lifecycle:  true,
			dataflow:   false,
			quarantine: true,
		},
		"main": {
			dataflow: true,
		},
	}
	for _, fn := range checked.Funcs {
		expected, found := want[fn.Name]
		if !found {
			continue
		}
		sig := checked.FuncSigs[fn.Name]
		control := releaseQuarantineStmtsContainControlFlow(fn.Decl.Body)
		lifecycle := releaseQuarantineStmtsMaterializeLifecycle(
			fn.Decl.Body,
			checked.FuncSigs,
			fn.Module,
			fn.Imports,
		)
		dataflow := CheckedFunctionCanUseReleaseDataflowV1(
			fn,
			checked.FuncSigs,
			checked.Types,
		)
		quarantine := functionNeedsControlFlowReleaseQuarantine(
			fn.Decl,
			sig,
			checked.FuncSigs,
			checked.Types,
			fn.Module,
			fn.Imports,
			true,
			true,
		)
		if sig.ReleaseLifecycleUnsupported != expected.marker ||
			control != expected.control || lifecycle != expected.lifecycle ||
			dataflow != expected.dataflow || quarantine != expected.quarantine {
			t.Fatalf(
				"%s proof = marker %q control=%v lifecycle=%v dataflow=%v quarantine=%v",
				fn.Name,
				sig.ReleaseLifecycleUnsupported,
				control,
				lifecycle,
				dataflow,
				quarantine,
			)
		}
		delete(want, fn.Name)
	}
	if len(want) != 0 {
		t.Fatalf("missing checked functions: %v", want)
	}
}

func TestScopedIslandScalarCallBoundaryNearMissesV12(t *testing.T) {
	base := FuncSig{
		ReleaseContractLocal:        true,
		HasScopedIsland:             true,
		ReleaseLifecycleUnsupported: ReleaseLifecycleUnsupportedControlFlowV1,
		ReturnType:                  "i32",
		ReturnSlots:                 1,
		Effects:                     []string{"alloc", "islands", "mem"},
	}
	call := &frontend.CallExpr{Name: "exercise"}
	if !scopedIslandCallBoundary(base, call) {
		t.Fatal("exact scoped-Island scalar boundary was not recognized")
	}
	if scopedIslandCallBoundary(base, nil) {
		t.Fatal("nil call acquired scoped-Island scalar authority")
	}
	for _, test := range []struct {
		name   string
		change func(*FuncSig, *frontend.CallExpr)
	}{
		{"argument", func(_ *FuncSig, call *frontend.CallExpr) {
			call.Args = []frontend.Expr{&frontend.NumberExpr{}}
		}},
		{"foreign_contract", func(sig *FuncSig, _ *frontend.CallExpr) {
			sig.ReleaseContractLocal = false
		}},
		{"no_lexical_scope", func(sig *FuncSig, _ *frontend.CallExpr) {
			sig.HasScopedIsland = false
		}},
		{"wrong_marker", func(sig *FuncSig, _ *frontend.CallExpr) {
			sig.ReleaseLifecycleUnsupported = ReleaseLifecycleUnsupportedCleanupFrameV1
		}},
		{"generic", func(sig *FuncSig, _ *frontend.CallExpr) { sig.Generic = true }},
		{"async", func(sig *FuncSig, _ *frontend.CallExpr) { sig.Async = true }},
		{"budget", func(sig *FuncSig, _ *frontend.CallExpr) { sig.HasBudget = true }},
		{"mutable_global", func(sig *FuncSig, _ *frontend.CallExpr) {
			sig.TouchesMutableGlobals = true
		}},
		{"parameter", func(sig *FuncSig, _ *frontend.CallExpr) {
			sig.ParamTypes = []string{"i32"}
			sig.ParamSlots = 1
		}},
		{"parameter_ownership", func(sig *FuncSig, _ *frontend.CallExpr) {
			sig.ParamOwnership = []string{"borrow"}
		}},
		{"parameter_release", func(sig *FuncSig, _ *frontend.CallExpr) {
			sig.ParamReleaseDescriptors = []*releasecontract.ReleaseDescriptorRefV1{{}}
		}},
		{"owned_return", func(sig *FuncSig, _ *frontend.CallExpr) {
			sig.ReturnType = "[]u8"
		}},
		{"wrong_return_width", func(sig *FuncSig, _ *frontend.CallExpr) {
			sig.ReturnSlots = 2
		}},
		{"return_release", func(sig *FuncSig, _ *frontend.CallExpr) {
			sig.ReturnReleaseDescriptor = &releasecontract.ReleaseDescriptorRefV1{}
		}},
		{"throwing", func(sig *FuncSig, _ *frontend.CallExpr) {
			sig.ThrowsType = "Failure"
		}},
		{"throw_release", func(sig *FuncSig, _ *frontend.CallExpr) {
			sig.ThrowReleaseDescriptor = &releasecontract.ReleaseDescriptorRefV1{}
		}},
		{"no_island_effect", func(sig *FuncSig, _ *frontend.CallExpr) {
			sig.Effects = []string{"alloc", "mem"}
		}},
		{"unrelated_effect", func(sig *FuncSig, _ *frontend.CallExpr) {
			sig.Effects = append(sig.Effects, "actors")
		}},
	} {
		t.Run(test.name, func(t *testing.T) {
			sig := base
			candidate := *call
			test.change(&sig, &candidate)
			if scopedIslandCallBoundary(sig, &candidate) {
				t.Fatal("near-miss call acquired scoped-Island scalar authority")
			}
		})
	}
}

func TestScopedIslandCallBoundaryAcceptsBorrowsOnly(t *testing.T) {
	base := FuncSig{
		ReleaseContractLocal:        true,
		HasScopedIsland:             true,
		ReleaseLifecycleUnsupported: ReleaseLifecycleUnsupportedControlFlowV1,
		ParamTypes:                  []string{"i32", "[]u8"},
		ReturnType:                  "i32",
		ParamSlots:                  3,
		ReturnSlots:                 1,
		Effects:                     []string{"alloc", "islands", "mem", "surface"},
	}
	call := &frontend.CallExpr{
		Name: "present",
		Args: []frontend.Expr{&frontend.NumberExpr{}, &frontend.IdentExpr{Name: "packet"}},
	}
	for _, ownership := range []string{"borrow", "", "consume", "inout"} {
		sig := base
		sig.ParamOwnership = []string{"", ownership}
		if got, want := scopedIslandCallBoundary(sig, call), ownership == "borrow"; got != want {
			t.Errorf("scoped Island slice parameter %q: got %v, want %v", ownership, got, want)
		}
	}
}
