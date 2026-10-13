package semantics

import (
	"fmt"
	"strings"
	"testing"

	"tetra_language/compiler/internal/frontend"
	"tetra_language/compiler/internal/module"
	semanticsflow "tetra_language/compiler/internal/semantics/flow"
)

const loopCurrentOwnerSourceV1 = `enum Inner:
    case empty
    case held(island)
func step(limit: Int) -> Int
uses alloc, islands, mem:
    unsafe:
        var value: Inner? = Inner.held(core.island_new(64))
        var index: Int = 0
        while index < limit:
            value = Inner.held(core.island_new(128))
            index = index + 1
        return index
func main() -> Int
uses alloc, islands, mem:
    return step(0)
`

func checkLoopCurrentOwnerSourceV1(
	t *testing.T,
	source string,
	canonical bool,
) (*CheckedProgram, error) {
	t.Helper()
	file, err := frontend.ParseFile([]byte(source), "loop-current-owner.tetra")
	if err != nil {
		t.Fatal(err)
	}
	world := &module.World{EntryModule: file.Module, Files: []*frontend.FileAST{file},
		ByModule: map[string]*frontend.FileAST{file.Module: file}}
	return CheckWorldOpt(
		world,
		CheckOptions{RequireMain: true, CanonicalAggregateReleaseV1: canonical},
	)
}

func TestLoopCurrentOwnerCandidateV1(t *testing.T) {
	for _, heldFirst := range []bool{false, true} {
		source := loopCurrentOwnerSourceV1
		name := "held-last"
		if heldFirst {
			name = "held-first"
			source = strings.Replace(source,
				"    case empty\n    case held(island)",
				"    case held(island)\n    case empty", 1)
		}
		t.Run(name, func(t *testing.T) {
			checked, err := checkLoopCurrentOwnerSourceV1(t, source, true)
			if err != nil {
				t.Fatal(err)
			}
			var step CheckedFunc
			for _, fn := range checked.Funcs {
				if fn.Name == "step" {
					step = fn
				}
			}
			candidate, ok := CheckedLoopCurrentOwnerCandidateV1(step, checked.Types)
			if !ok || candidate.Initial == nil || candidate.While == nil ||
				candidate.Replacement == nil || candidate.Exit == nil ||
				candidate.RootName != "value" || candidate.IndexName != "index" {
				t.Fatalf("checked candidate = %+v, ok=%v", candidate, ok)
			}
			if candidate.HeldOrdinal != 0 && candidate.HeldOrdinal != 1 {
				t.Fatalf("held ordinal = %d", candidate.HeldOrdinal)
			}
		})
	}
}

func TestLoopCurrentOwnerCandidateV1RejectsUnprovedSource(t *testing.T) {
	for _, tc := range []struct{ name, old, next string }{
		{
			"different-root",
			"value = Inner.held(core.island_new(128))",
			"other = Inner.held(core.island_new(128))",
		},
		{"called-rhs", "Inner.held(core.island_new(128))", "make()"},
		{
			"body-branch",
			"index = index + 1",
			"if index == 1:\n                return index\n            index = index + 1",
		},
		{
			"live-view",
			"index = index + 1",
			"let bytes: []u8 = core.island_make_u8(value, 1)\n            index = index + 1",
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			source := strings.Replace(loopCurrentOwnerSourceV1, tc.old, tc.next, 1)
			checked, err := checkLoopCurrentOwnerSourceV1(t, source, true)
			if err != nil {
				return // The checked source itself refused this form.
			}
			for _, fn := range checked.Funcs {
				if fn.Name == "step" {
					if candidate, ok := CheckedLoopCurrentOwnerCandidateV1(fn, checked.Types); ok {
						t.Fatalf("unproved source admitted: %+v", candidate)
					}
					return
				}
			}
			t.Fatal("missing checked step")
		})
	}
}

func TestLoopCurrentOwnerCandidateV1NoncanonicalRefuses(t *testing.T) {
	checked, err := checkLoopCurrentOwnerSourceV1(t, loopCurrentOwnerSourceV1, false)
	if err != nil {
		return // An early checker refusal is also fail-closed.
	}
	for _, fn := range checked.Funcs {
		if fn.Name != "step" {
			continue
		}
		if _, ok := CheckedLoopCurrentOwnerCandidateV1(fn, checked.Types); ok {
			t.Fatal("noncanonical source became a phi candidate")
		}
		if !CheckedLoopCurrentOwnerRefusalShapeV1(fn, checked.Types) {
			t.Fatal("noncanonical exact source evaded refusal-only shape")
		}
		canonical := fn
		canonical.CanonicalAggregateReleaseV1 = true
		if _, ok := CheckedLoopCurrentOwnerCandidateV1(canonical, checked.Types); !ok {
			t.Fatal("canonical flag alone did not enable the exact candidate shape")
		}
		return
	}
	t.Fatal("missing checked step")
}

// This test isolates the actual checker join operation used by the While
// fixed point. A direct island_new in the body mints a fresh resource ID on
// every analysis pass. The current join allocator then gives the differing
// entry/body pair another fresh ID instead of a stable loop-current identity.
func TestLoopCurrentOwnerFixedPointIdentityDiagnosticV1(t *testing.T) {
	const leaf = "value.some.held.0"
	state := &regionState{nextResourceID: 3}
	entry := semanticsflow.NewReachableState()
	entry.ResourceIdentities[leaf] = semanticsflow.ResourceIdentity{ID: 1}
	previous := 0
	for iteration := 0; iteration < 4; iteration++ {
		body := semanticsflow.NewReachableState()
		body.ResourceIdentities[leaf] = semanticsflow.ResourceIdentity{ID: state.allocateResourceID()}
		joined := semanticsflow.Join(entry, body, flowJoinOptions(state))
		current := joined.ResourceIdentities[leaf]
		if !current.Unknown || current.ID == previous || current.ID == 1 {
			t.Fatalf("iteration %d: resource identity = %+v, previous = %d", iteration, current, previous)
		}
		t.Logf("iteration %d: body=%d header=%d unknown=%v", iteration,
			body.ResourceIdentities[leaf].ID, current.ID, current.Unknown)
		previous = current.ID
	}
}

func TestLiteralIslandLoopCheckedSourceV2(t *testing.T) {
	for _, root := range []struct{ name, decl, value string }{
		{"bare", "island", "core.island_new(64)"},
		{"sum", "Inner?", "Inner.held(core.island_new(64))"},
	} {
		for _, count := range []int{1, 2} {
			source := "enum Inner:\n    case empty\n    case held(island)\n" +
				"func main() -> Int\nuses alloc, islands, mem:\n    unsafe:\n" +
				"        var owner: " + root.decl + " = " + root.value + "\n" +
				"        var index: Int = 0\n        while index < 1000:\n" +
				strings.Repeat("            owner = "+root.value+"\n", count) +
				"            index = index + 1\n        return 0\n"
			t.Run(fmt.Sprintf("%s/%d", root.name, count), func(t *testing.T) {
				file, err := frontend.ParseFile([]byte(source), "literal-loop.tetra")
				if err != nil {
					t.Fatal(err)
				}
				checked, err := CheckWorldOpt(&module.World{EntryModule: file.Module,
					Files: []*frontend.FileAST{file}, ByModule: map[string]*frontend.FileAST{file.Module: file}},
					CheckOptions{
						RequireMain: true, CanonicalAggregateReleaseV1: true, ExplicitMemoryRuntimeV2: true})
				if err != nil {
					t.Fatal(err)
				}
				fn := checked.Funcs[0]
				candidate, ok := CheckedLoopCurrentOwnerCandidateV1(fn, checked.Types)
				if !ok || candidate.LiteralV2 == nil || candidate.LiteralV2.Limit != 1000 ||
					len(candidate.LiteralV2.Replacements) != count {
					t.Fatalf("candidate=%+v ok=%t", candidate, ok)
				}
				for _, mutate := range []struct {
					name   string
					change func(*CheckedFunc)
				}{
					{"policy", func(fn *CheckedFunc) { fn.ExplicitMemoryRuntimeV2 = false }},
					{"canonical", func(fn *CheckedFunc) { fn.CanonicalAggregateReleaseV1 = false }},
					{"throws", func(fn *CheckedFunc) { fn.ThrowsType = "Error" }},
					{"async", func(fn *CheckedFunc) { fn.Async = true }},
				} {
					t.Run(mutate.name, func(t *testing.T) {
						copy := fn
						mutate.change(&copy)
						if _, ok := CheckedLoopCurrentOwnerCandidateV1(copy, checked.Types); ok {
							t.Fatal("mutated source admitted")
						}
					})
				}
			})
		}
	}
}
