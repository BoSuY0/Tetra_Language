package lower

import (
	"encoding/json"
	"os"
	"strings"
	"testing"

	"tetra_language/compiler/internal/frontend"
	"tetra_language/compiler/internal/ir"
	"tetra_language/compiler/internal/memorypipeline"
	"tetra_language/compiler/internal/module"
	"tetra_language/compiler/internal/plir"
	"tetra_language/compiler/internal/releasecontract"
	"tetra_language/compiler/internal/semantics"
)

func TestClosureAggregateV10PlannedLowering(t *testing.T) {
	for _, tc := range []struct{ name, source, want string }{
		{"field-drop", `struct Holder:
    cb: fn() -> Int
func main() -> Int uses alloc, mem:
    let data: []u8 = core.make_u8(4)
    let f: fn() -> Int = fn() -> Int:
        return data.len
    let holder: Holder = Holder { cb: f }
    let result: Int = holder.cb() + holder.cb()
    drop(holder)
    return result
`, ""},
		{"field-scope", `struct Holder:
    cb: fn() -> Int
func main() -> Int uses alloc, mem:
    let data: []u8 = core.make_u8(4)
    let holder: Holder = Holder { cb: fn() -> Int:
        return data.len
    }
    return holder.cb() + holder.cb()
`, ""},
		{"returned-struct", `struct Holder:
    cb: fn() -> Int
func make(data: consume []u8) -> Holder:
    let f: fn() -> Int = fn() -> Int:
        return data.len
    return Holder { cb: f }
func main() -> Int uses alloc, mem:
    let data: []u8 = core.make_u8(4)
    let holder: Holder = make(data)
    let result: Int = holder.cb() + holder.cb()
    drop(holder)
    return result
`, ""},
		{"field-replace", `struct Holder:
    cb: fn() -> Int
func main() -> Int uses alloc, mem:
    let data: []u8 = core.make_u8(4)
    let f: fn() -> Int = fn() -> Int:
        return data.len
    var holder: Holder = Holder { cb: f }
    let more: []u8 = core.make_u8(7)
    let g: fn() -> Int = fn() -> Int:
        return more.len
    holder = Holder { cb: g }
    let result: Int = holder.cb() + holder.cb()
    drop(holder)
    return result
`, ""},
		{"collection", `struct Holder:
    cb: fn() -> Int
func main() -> Int uses alloc, mem:
    let data: []u8 = core.make_u8(4)
    let f: fn() -> Int = fn() -> Int:
        return data.len
    let holder: Holder = Holder { cb: f }
    var boxes: []Holder = core.collection_new<Holder>(1)
    boxes[0] = holder
    drop(boxes)
    return 0
`, "guarded struct-field element"},
		{"mixed-consume", closureMixedConsumeSourceV10, ""},
		{"mixed-consume-scalar-companion", strings.Replace(strings.Replace(
			closureMixedConsumeSourceV10, "func use(cb: consume fn() -> Int)",
			"func use(extra: Int, cb: consume fn() -> Int)", 1),
			"return use(f)", "return use(7, f)", 1), ""},
		{"mixed-two-consumers", strings.Replace(strings.Replace(strings.Replace(
			closureMixedConsumeSourceV10, "func use(cb: consume fn() -> Int)",
			"func use(cb: consume fn() -> Int, other: consume fn() -> Int)", 1),
			"return cb() + cb()", "return cb() + other()", 1), "    return use(f)",
			"    let more: []u8 = core.make_u8(9)\n"+
				"    let last: []u8 = core.make_u8(11)\n"+
				"    let g: fn() -> Int = make(more, last, 0)\n    return use(f, g)", 1), ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			file, err := frontend.ParseFile([]byte(tc.source), "closure_aggregate_v10.tetra")
			if err != nil {
				t.Fatal(err)
			}
			checked, err := semantics.CheckWorldOpt(&module.World{Files: []*frontend.FileAST{file},
				ByModule: map[string]*frontend.FileAST{file.Module: file}}, semantics.CheckOptions{
				RequireMain: true, CanonicalAggregateReleaseV1: true, ExplicitMemoryRuntimeV2: true,
			})
			if err != nil {
				if tc.want != "" && strings.Contains(err.Error(), tc.want) {
					return
				}
				t.Fatal(err)
			}
			if tc.want != "" {
				t.Fatalf("unsupported source was admitted; want %q", tc.want)
			}
			state, err := memorypipeline.Build(checked, memorypipeline.Options{Target: "linux-x64"})
			if err != nil {
				t.Fatal(err)
			}
			if dump := os.Getenv("CLOSURE_V10_DUMP"); dump != "" {
				raw, _ := json.MarshalIndent(state.PLIR, "", "  ")
				_ = os.WriteFile(dump, raw, 0o600)
			}
			_, err = LowerPlannedProgram(checked, state.Plan, Options{
				Target: "linux-x64", CanonicalReleaseLowering: true, PhysicalOwnerTokenABI: true,
			})
			if err != nil {
				t.Fatal(err)
			}
		})
	}
}

const closureMixedConsumeSourceV10 = `func use(cb: consume fn() -> Int) -> Int:
    return cb() + cb()
func make(first: consume []u8, second: consume []u8, which: Int) -> fn() -> Int:
    if which == 0:
        return fn() -> Int:
            return first.len
    return fn() -> Int:
        return second.len + 1
func main() -> Int uses alloc, mem:
    let first: []u8 = core.make_u8(4)
    let second: []u8 = core.make_u8(7)
    let f: fn() -> Int = make(first, second, 1)
    return use(f)
`

func TestClosureAggregateV10WholeCallTransportMutations(t *testing.T) {
	for _, tc := range []struct {
		name string
		edit func(*ir.IRFunc, int)
		want bool
	}{
		{"valid", nil, true},
		{"digest", func(fn *ir.IRFunc, i int) { fn.Instrs[i].CallABIDigest += "0" }, false},
		{"slot-count", func(fn *ir.IRFunc, i int) { fn.Instrs[i].ArgSlots++ }, false},
		{"missing-load", func(fn *ir.IRFunc, i int) { fn.Instrs[i-1].Kind = ir.IRConstI32 }, false},
		{"wrong-token", func(fn *ir.IRFunc, i int) { fn.Instrs[i-1].Local++ }, false},
		{"swapped-tokens", func(fn *ir.IRFunc, i int) {
			fn.Instrs[i-1].Local, fn.Instrs[i-2].Local = fn.Instrs[i-2].Local, fn.Instrs[i-1].Local
		}, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			file, err := frontend.ParseFile([]byte(closureMixedConsumeSourceV10), "closure_call_v10.tetra")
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
			result, err := LowerPlannedProgram(checked, state.Plan, Options{
				Target: "linux-x64", CanonicalReleaseLowering: true, PhysicalOwnerTokenABI: true,
			})
			if err != nil {
				t.Fatal(err)
			}
			var fn ir.IRFunc
			for _, candidate := range result.Program.Funcs {
				if candidate.Name == "main" {
					fn = candidate
				}
			}
			index := -1
			for i, instr := range fn.Instrs {
				if instr.Kind == ir.IRCall && instr.Name == "use" {
					index = i
				}
			}
			if index < 0 {
				t.Fatal("fixture has no consuming call")
			}
			ref := fn.Instrs[index].ReleaseConsumePlan
			var binding releasecontract.ReleaseBindingV1
			var operation plir.Operation
			for _, candidate := range state.PLIR.Funcs {
				if candidate.Name != "main" {
					continue
				}
				for _, value := range candidate.ReleaseBindings {
					if value.ID == ref.BindingID {
						binding = value
					}
				}
				for _, value := range candidate.Ops {
					if value.ID == ref.ActionID {
						operation = value
					}
				}
			}
			abi, err := deriveLinuxX64OwnerTokenLoweringABI("use", checked.FuncSigs["use"],
				checked.Types, checked.ReleaseDescriptors, "linux-x64", true)
			if err != nil || abi == nil {
				t.Fatalf("physical ABI: %v", err)
			}
			root := canonicalReleaseBinding{binding: binding, composite: true,
				localName: strings.TrimPrefix(binding.ValueID, "local:")}
			for i, token := range abi.contract.ParamTokenSlots {
				root.leaves = append(root.leaves, canonicalReleaseLeaf{
					path:       strings.ReplaceAll(token.Lane.LeafPath, "/", "."),
					tokenLocal: fn.Instrs[index-len(abi.contract.ParamTokenSlots)+i].Local,
				})
			}
			f := &canonicalReleaseFunction{name: "main",
				sourceCheckedProgramV1: checked, types: checked.Types,
				bindings:   map[string]canonicalReleaseBinding{ref.BindingID: root},
				operations: map[string]plir.Operation{ref.ActionID: operation}}
			if tc.edit != nil {
				tc.edit(&fn, index)
			}
			whole, valid := f.erasedClosureWholeCallTokensV10(fn, index, ref)
			if !whole || valid != tc.want {
				t.Fatalf("whole=%v valid=%v, want %v", whole, valid, tc.want)
			}
		})
	}
}

func TestClosureAggregateV10ResultProofMutations(t *testing.T) {
	for _, tc := range []struct {
		name string
		edit func(*semantics.CheckedFunc, *plir.Function, *releasecontract.ReleaseBindingV1,
			*releasecontract.ReleaseDescriptorV1, *semantics.CheckedProgram)
		want bool
	}{
		{"valid", nil, true},
		{"implicit-lane", func(f *semantics.CheckedFunc, _ *plir.Function,
			_ *releasecontract.ReleaseBindingV1, _ *releasecontract.ReleaseDescriptorV1,
			_ *semantics.CheckedProgram) {
			f.ExplicitMemoryRuntimeV2 = false
		}, false},
		{"descriptor-hash", func(_ *semantics.CheckedFunc, _ *plir.Function,
			_ *releasecontract.ReleaseBindingV1, d *releasecontract.ReleaseDescriptorV1,
			_ *semantics.CheckedProgram) {
			d.ID += "0"
		}, false},
		{"missing-token", func(_ *semantics.CheckedFunc, _ *plir.Function,
			b *releasecontract.ReleaseBindingV1, _ *releasecontract.ReleaseDescriptorV1,
			_ *semantics.CheckedProgram) {
			b.Tokens = nil
		}, false},
		{"token-path", func(_ *semantics.CheckedFunc, _ *plir.Function,
			b *releasecontract.ReleaseBindingV1, _ *releasecontract.ReleaseDescriptorV1,
			_ *semantics.CheckedProgram) {
			b.Tokens[0].LeafPath = "missing.0"
		}, false},
		{"birth", func(_ *semantics.CheckedFunc, _ *plir.Function,
			b *releasecontract.ReleaseBindingV1, _ *releasecontract.ReleaseDescriptorV1,
			_ *semantics.CheckedProgram) {
			b.BirthID += ":other"
		}, false},
		{"producer-ownership", func(_ *semantics.CheckedFunc, _ *plir.Function,
			_ *releasecontract.ReleaseBindingV1, _ *releasecontract.ReleaseDescriptorV1,
			p *semantics.CheckedProgram) {
			sig := p.FuncSigs["make"]
			sig.ReturnOwnership = "borrow"
			p.FuncSigs["make"] = sig
		}, false},
		{"producer-descriptor", func(_ *semantics.CheckedFunc, _ *plir.Function,
			_ *releasecontract.ReleaseBindingV1, _ *releasecontract.ReleaseDescriptorV1,
			p *semantics.CheckedProgram) {
			sig := p.FuncSigs["make"]
			sig.ReturnReleaseDescriptor = nil
			p.FuncSigs["make"] = sig
		}, false},
		{"missing-produce", func(_ *semantics.CheckedFunc, fn *plir.Function,
			_ *releasecontract.ReleaseBindingV1, _ *releasecontract.ReleaseDescriptorV1,
			_ *semantics.CheckedProgram) {
			for i := range fn.Ops {
				if fn.Ops[i].CallTarget == "make" {
					fn.Ops[i].ReleaseUses = nil
				}
			}
		}, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			file, err := frontend.ParseFile([]byte(`struct Holder:
    cb: fn() -> Int
func make(data: consume []u8) -> Holder:
    let f: fn() -> Int = fn() -> Int:
        return data.len
    return Holder { cb: f }
func main() -> Int uses alloc, mem:
    let data: []u8 = core.make_u8(4)
    let holder: Holder = make(data)
    let result: Int = holder.cb()
    drop(holder)
    return result
`), "closure_aggregate_proof_v10.tetra")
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
			var fn semantics.CheckedFunc
			var planned plir.Function
			for _, candidate := range checked.Funcs {
				if candidate.Name == "main" {
					fn = candidate
				}
			}
			for _, candidate := range state.PLIR.Funcs {
				if candidate.Name == "main" {
					planned = candidate
				}
			}
			var binding releasecontract.ReleaseBindingV1
			for _, candidate := range planned.ReleaseBindings {
				if candidate.ValueID == "local:holder" {
					binding = candidate
				}
			}
			var descriptor releasecontract.ReleaseDescriptorV1
			for _, candidate := range checked.ReleaseDescriptors {
				if candidate.ID == binding.DescriptorID {
					descriptor = candidate
				}
			}
			if binding.ID == "" {
				t.Fatal("fixture has no returned closure aggregate claim")
			}
			if tc.edit != nil {
				tc.edit(&fn, &planned, &binding, &descriptor, checked)
			}
			got := checkedClosureAggregateResultV10(fn, planned, binding, descriptor, checked)
			if got != tc.want {
				t.Fatalf("proof=%v, want %v", got, tc.want)
			}
		})
	}
}

func TestClosureAggregateV10BorrowResourcePathMutations(t *testing.T) {
	for _, tc := range []struct {
		name, path string
		want       bool
	}{
		{"valid", "f.$case0.payload0", true},
		{"negative-case", "f.$case-1.payload0", false},
		{"missing-case", "f.$case99.payload0", false},
		{"scalar-padding", "f.$case1.payload0", false},
		{"negative-payload", "f.$case0.payload-1", false},
		{"missing-payload", "f.$case0.payload99", false},
		{"unknown-root", "other.$case0.payload0", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			_, _, _, source := erasedConsumeFixtureV8(t)
			var main semantics.CheckedFunc
			for _, fn := range source.Funcs {
				if fn.Name == "main" {
					main = fn
				}
			}
			typ := source.Types[main.Locals["f"].TypeName]
			if typ == nil || len(typ.EnumCases) != 2 {
				t.Fatal("fixture has no two-case carrier")
			}
			l := &lowerer{types: source.Types, locals: main.Locals,
				islandSliceOwnerTokens: map[string]int{"f." + typ.EnumCases[0].Name + ".0": 7},
				canonicalRelease: &canonicalReleaseFunction{
					name: "main", sourceCheckedProgramV1: source,
				}}
			token, found := l.erasedClosureBorrowTokenV10(tc.path)
			if found != tc.want || found && token != 7 {
				t.Fatalf("token=%d found=%v", token, found)
			}
		})
	}
}
