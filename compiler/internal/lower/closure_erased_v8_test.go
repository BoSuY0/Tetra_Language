package lower

import (
	"testing"

	"tetra_language/compiler/internal/frontend"
	"tetra_language/compiler/internal/memorypipeline"
	"tetra_language/compiler/internal/module"
	"tetra_language/compiler/internal/releasecontract"
	"tetra_language/compiler/internal/semantics"
)

func erasedConsumeFixtureV8(t *testing.T) (
	semantics.CheckedFunc, releasecontract.ReleaseBindingV1,
	releasecontract.ReleaseDescriptorV1, *semantics.CheckedProgram,
) {
	t.Helper()
	file, err := frontend.ParseFile([]byte(`func use(cb: consume fn() -> Int) -> Int:
    return cb() + cb()
func main() -> Int uses alloc, mem:
    let first: []u8 = core.make_u8(4)
    let second: []u8 = core.make_u8(7)
    let f: fn() -> Int = fn() -> Int:
        return first.len
    let g: fn() -> Int = fn() -> Int:
        return second.len
    return use(f) + use(g)
`), "closure_erased_consume_v8.tetra")
	if err != nil {
		t.Fatal(err)
	}
	checked, err := semantics.CheckWorldOpt(&module.World{Files: []*frontend.FileAST{file},
		ByModule: map[string]*frontend.FileAST{file.Module: file}}, semantics.CheckOptions{
		RequireMain: true, CanonicalAggregateReleaseV1: true, ExplicitMemoryRuntimeV2: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	state, err := memorypipeline.Build(checked, memorypipeline.Options{Target: "linux-x64"})
	if err != nil {
		t.Fatal(err)
	}
	for _, fn := range checked.Funcs {
		if fn.Name != "use" {
			continue
		}
		var bindings []releasecontract.ReleaseBindingV1
		for _, planned := range state.PLIR.Funcs {
			if planned.Name == fn.Name {
				bindings = planned.ReleaseBindings
			}
		}
		for _, binding := range bindings {
			if binding.ValueID != "param:cb" {
				continue
			}
			for _, descriptor := range checked.ReleaseDescriptors {
				if descriptor.ID == binding.DescriptorID {
					return fn, binding, descriptor, checked
				}
			}
		}
	}
	t.Fatal("fixture has no canonical consumed carrier binding")
	return semantics.CheckedFunc{}, releasecontract.ReleaseBindingV1{},
		releasecontract.ReleaseDescriptorV1{}, nil
}

func TestClosureErasedV8ConsumeEntryProofMutations(t *testing.T) {
	for _, tc := range []struct {
		name   string
		mutate func(*semantics.CheckedFunc, *releasecontract.ReleaseBindingV1,
			*releasecontract.ReleaseDescriptorV1, *semantics.CheckedProgram)
		want bool
	}{
		{"valid", func(*semantics.CheckedFunc, *releasecontract.ReleaseBindingV1,
			*releasecontract.ReleaseDescriptorV1, *semantics.CheckedProgram) {
		}, true},
		{"implicit-lane", func(f *semantics.CheckedFunc, _ *releasecontract.ReleaseBindingV1,
			_ *releasecontract.ReleaseDescriptorV1, _ *semantics.CheckedProgram) {
			f.ExplicitMemoryRuntimeV2 = false
		}, false},
		{"birth", func(_ *semantics.CheckedFunc, b *releasecontract.ReleaseBindingV1,
			_ *releasecontract.ReleaseDescriptorV1, _ *semantics.CheckedProgram) {
			b.BirthID = "entry:param:other"
		}, false},
		{"missing-token", func(_ *semantics.CheckedFunc, b *releasecontract.ReleaseBindingV1,
			_ *releasecontract.ReleaseDescriptorV1, _ *semantics.CheckedProgram) {
			b.Tokens = b.Tokens[:1]
		}, false},
		{"duplicate-token", func(_ *semantics.CheckedFunc, b *releasecontract.ReleaseBindingV1,
			_ *releasecontract.ReleaseDescriptorV1, _ *semantics.CheckedProgram) {
			b.Tokens[1].TokenValueID = b.Tokens[0].TokenValueID
		}, false},
		{"duplicate-leaf", func(_ *semantics.CheckedFunc, b *releasecontract.ReleaseBindingV1,
			_ *releasecontract.ReleaseDescriptorV1, _ *semantics.CheckedProgram) {
			b.Tokens[1].LeafPath = b.Tokens[0].LeafPath
		}, false},
		{"descriptor-id", func(_ *semantics.CheckedFunc, _ *releasecontract.ReleaseBindingV1,
			d *releasecontract.ReleaseDescriptorV1, _ *semantics.CheckedProgram) {
			d.ID += "0"
		}, false},
		{"param-mode", func(f *semantics.CheckedFunc, _ *releasecontract.ReleaseBindingV1,
			_ *releasecontract.ReleaseDescriptorV1, _ *semantics.CheckedProgram) {
			f.Decl.Params[0].Ownership = "borrow"
		}, false},
		{"opaque-copy", func(f *semantics.CheckedFunc, _ *releasecontract.ReleaseBindingV1,
			_ *releasecontract.ReleaseDescriptorV1, _ *semantics.CheckedProgram) {
			f.Decl.Body = []frontend.Stmt{&frontend.ReturnStmt{Value: &frontend.IdentExpr{Name: "cb"}}}
		}, false},
		{"non-generated-dispatch", func(_ *semantics.CheckedFunc, b *releasecontract.ReleaseBindingV1,
			_ *releasecontract.ReleaseDescriptorV1, p *semantics.CheckedProgram) {
			for _, fn := range p.Funcs {
				if fn.Name == b.TypeName+"_dispatch" {
					fn.Decl.Synthetic = false
				}
			}
		}, false},
		{"dispatch-mode", func(_ *semantics.CheckedFunc, b *releasecontract.ReleaseBindingV1,
			_ *releasecontract.ReleaseDescriptorV1, p *semantics.CheckedProgram) {
			sig := p.FuncSigs[b.TypeName+"_dispatch"]
			sig.ParamOwnership[0] = "consume"
			p.FuncSigs[b.TypeName+"_dispatch"] = sig
		}, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			fn, binding, descriptor, source := erasedConsumeFixtureV8(t)
			tc.mutate(&fn, &binding, &descriptor, source)
			if got := checkedErasedClosureConsumeEntryV8(fn, binding, descriptor, source); got != tc.want {
				t.Fatalf("entry proof=%v, want %v", got, tc.want)
			}
		})
	}
}

func TestClosureErasedV8InactiveTokenProofMutations(t *testing.T) {
	for _, tc := range []struct {
		name string
		edit func(*frontend.LetStmt, *semantics.CheckedFunc, *string)
		want bool
	}{
		{"inactive-case", func(*frontend.LetStmt, *semantics.CheckedFunc, *string) {}, true},
		{"mutable-carrier", func(s *frontend.LetStmt, _ *semantics.CheckedFunc, _ *string) {
			s.Mutable = true
		}, false},
		{"implicit-lane", func(_ *frontend.LetStmt, f *semantics.CheckedFunc, _ *string) {
			f.ExplicitMemoryRuntimeV2 = false
		}, false},
		{"unknown-leaf", func(_ *frontend.LetStmt, _ *semantics.CheckedFunc, path *string) {
			*path = "unknown.0"
		}, false},
		{"unknown-birth", func(s *frontend.LetStmt, _ *semantics.CheckedFunc, _ *string) {
			s.Value = &frontend.CallExpr{Name: "opaque"}
		}, false},
		{"constructor-arity", func(s *frontend.LetStmt, _ *semantics.CheckedFunc, _ *string) {
			s.Value.(*frontend.CallExpr).Args = nil
		}, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			_, _, _, source := erasedConsumeFixtureV8(t)
			var caller *semantics.CheckedFunc
			for i := range source.Funcs {
				if source.Funcs[i].Name == "main" {
					caller = &source.Funcs[i]
				}
			}
			if caller == nil {
				t.Fatal("no checked caller")
			}
			binding := caller.Decl.Body[2].(*frontend.LetStmt)
			rootType := caller.Locals["f"].TypeName
			leaves, supported := semantics.OwnedReleaseSumLeavesV2(rootType, source.Types)
			if !supported || len(leaves) != 2 {
				t.Fatal("no two-case resource carrier")
			}
			path := leaves[1].Path
			tc.edit(binding, caller, &path)
			l := &lowerer{types: source.Types, canonicalRelease: &canonicalReleaseFunction{
				name: "main", sourceCheckedProgramV1: source, sourceBody: caller.Decl.Body}}
			got := l.erasedClosureInactiveTokenV8(&frontend.IdentExpr{Name: "f"}, rootType, path)
			if got != tc.want {
				t.Fatalf("inactive proof=%v, want %v", got, tc.want)
			}
			if tc.name == "inactive-case" &&
				l.erasedClosureInactiveTokenV8(&frontend.IdentExpr{Name: "f"}, rootType, leaves[0].Path) {
				t.Fatal("active case was assigned a zero owner token")
			}
		})
	}
}
