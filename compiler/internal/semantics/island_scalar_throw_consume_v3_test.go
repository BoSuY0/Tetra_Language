package semantics

import (
	"strings"
	"testing"

	"tetra_language/compiler/internal/frontend"
	"tetra_language/compiler/internal/module"
)

const scalarThrowConsumeSourceV3 = `enum Inner:
    case empty
    case held(island, []u8)
enum Failure:
    case bad
func take(value: consume Inner?, fail: bool) -> Int throws Failure
uses alloc, islands, mem:
    if fail:
        throw Failure.bad
    return 7
func held(fail: bool) -> Int throws Failure
uses alloc, islands, mem:
    unsafe:
        let value: Inner? = Inner.held(core.island_new(64), core.make_u8(3))
        let result: Int = try take(value, fail)
        return result
func absent() -> Int throws Failure
uses alloc, islands, mem:
    unsafe:
        let value: Inner? = none
        let result: Int = try take(value, false)
        return result
func empty() -> Int throws Failure
uses alloc, islands, mem:
    unsafe:
        let value: Inner? = Inner.empty
        let result: Int = try take(value, false)
        return result
func main() -> Int:
    return 0
`

func checkedScalarThrowConsumeV3(t *testing.T, source string) *CheckedProgram {
	t.Helper()
	file, err := frontend.ParseFile([]byte(source), "scalar-throw-consume-v3.tetra")
	if err != nil {
		t.Fatal(err)
	}
	world := &module.World{EntryModule: file.Module, Files: []*frontend.FileAST{file},
		ByModule: map[string]*frontend.FileAST{file.Module: file}}
	checked, err := CheckWorldOpt(world, CheckOptions{
		RequireMain: true, CanonicalAggregateReleaseV1: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	return checked
}

func scalarThrowConsumeCheckedFuncV3(
	t *testing.T,
	checked *CheckedProgram,
	name string,
) CheckedFunc {
	t.Helper()
	for _, fn := range checked.Funcs {
		if fn.Name == name {
			return fn
		}
	}
	t.Fatalf("missing checked function %s", name)
	return CheckedFunc{}
}

func TestScalarThrowConsumeCheckedSourceV3(t *testing.T) {
	for _, order := range []struct{ name, source string }{
		{"empty_first", scalarThrowConsumeSourceV3},
		{"held_first", strings.Replace(scalarThrowConsumeSourceV3,
			"    case empty\n    case held(island, []u8)",
			"    case held(island, []u8)\n    case empty", 1)},
	} {
		t.Run(order.name, func(t *testing.T) {
			checked := checkedScalarThrowConsumeV3(t, order.source)
			roots, _, err := deriveSemanticAggregateDescriptorsV1(checked.Types, true)
			if err != nil {
				t.Fatal(err)
			}
			ref := checked.FuncSigs["take"].ParamReleaseDescriptors[0]
			if root := roots["Inner?"]; root == nil || ref == nil ||
				ref.Kind != root.Kind || ref.DescriptorID != root.DescriptorID {
				t.Fatalf("checked callee descriptor differs from canonical root: got=%+v want=%+v", ref, root)
			}
			for _, name := range []string{"held", "absent", "empty"} {
				t.Run(name, func(t *testing.T) {
					fn := scalarThrowConsumeCheckedFuncV3(t, checked, name)
					if got := directScalarThrowConsumeTryV3(fn.Decl, checked.FuncSigs[name],
						checked.FuncSigs, checked.Types, fn.Module, fn.Imports); got == nil {
						t.Fatal("exact direct scalar try was not recognized")
					}
					if !CheckedFunctionCanUseReleaseDataflowV1(fn, checked.FuncSigs, checked.Types) {
						t.Fatal("checked direct scalar try remained outside dataflow")
					}
					if reason := checked.FuncSigs[name].ReleaseLifecycleUnsupported; reason != "" {
						t.Fatalf("checked direct scalar try remained quarantined: %q", reason)
					}
					if functionCanUseReleaseDataflowV1(fn.Decl, checked.FuncSigs[name],
						checked.FuncSigs, checked.Types, fn.Module, fn.Imports, false) {
						t.Fatal("legacy dataflow accepted the versioned scalar try")
					}
				})
			}
		})
	}
}

func TestScalarThrowConsumeMutableSourceQuarantinedV3(t *testing.T) {
	source := strings.Replace(scalarThrowConsumeSourceV3,
		"        let value: Inner? = Inner.held", "        var value: Inner? = Inner.held", 1)
	if source == scalarThrowConsumeSourceV3 {
		t.Fatal("fixture did not change")
	}
	checked := checkedScalarThrowConsumeV3(t, source)
	fn := scalarThrowConsumeCheckedFuncV3(t, checked, "held")
	if CheckedFunctionCanUseReleaseDataflowV1(fn, checked.FuncSigs, checked.Types) {
		t.Fatal("mutable root gained direct scalar try dataflow")
	}
	if checked.FuncSigs["held"].ReleaseLifecycleUnsupported == "" {
		t.Fatal("mutable root escaped aggregate-transfer quarantine")
	}
}

func TestScalarThrowConsumeNearMissesV3(t *testing.T) {
	for _, test := range []struct {
		name   string
		change func(*CheckedFunc, map[string]FuncSig)
	}{
		{"mutable_root", func(fn *CheckedFunc, _ map[string]FuncSig) {
			fn.Decl.Body[0].(*frontend.UnsafeStmt).Body[0].(*frontend.LetStmt).Mutable = true
		}},
		{"forwarded_root", func(fn *CheckedFunc, _ map[string]FuncSig) {
			fn.Decl.Body[0].(*frontend.UnsafeStmt).Body[0].(*frontend.LetStmt).Value =
				&frontend.IdentExpr{Name: "other"}
		}},
		{"aliased_argument", func(fn *CheckedFunc, _ map[string]FuncSig) {
			tried :=
				fn.Decl.Body[0].(*frontend.UnsafeStmt).Body[1].(*frontend.LetStmt).Value.(*frontend.TryExpr)
			tried.X.(*frontend.CallExpr).Args[0] = &frontend.IdentExpr{Name: "alias"}
		}},
		{"nested_try", func(fn *CheckedFunc, _ map[string]FuncSig) {
			let := fn.Decl.Body[0].(*frontend.UnsafeStmt).Body[1].(*frontend.LetStmt)
			let.Value = &frontend.TryExpr{X: let.Value}
		}},
		{"extra_statement", func(fn *CheckedFunc, _ map[string]FuncSig) {
			body := fn.Decl.Body[0].(*frontend.UnsafeStmt).Body
			fn.Decl.Body[0].(*frontend.UnsafeStmt).Body = append(body, body[2])
		}},
		{"root_reuse", func(fn *CheckedFunc, _ map[string]FuncSig) {
			ret := fn.Decl.Body[0].(*frontend.UnsafeStmt).Body[2].(*frontend.ReturnStmt)
			ret.Value = &frontend.IdentExpr{Name: "value"}
		}},
		{"wrong_consume", func(_ *CheckedFunc, funcs map[string]FuncSig) {
			sig := funcs["take"]
			sig.ParamOwnership[0] = "borrow"
			funcs["take"] = sig
		}},
		{"second_consume", func(_ *CheckedFunc, funcs map[string]FuncSig) {
			sig := funcs["take"]
			sig.ParamOwnership[1] = "consume"
			funcs["take"] = sig
		}},
		{"missing_descriptor", func(_ *CheckedFunc, funcs map[string]FuncSig) {
			sig := funcs["take"]
			sig.ParamReleaseDescriptors[0] = nil
			funcs["take"] = sig
		}},
		{"wrong_descriptor", func(_ *CheckedFunc, funcs map[string]FuncSig) {
			sig := funcs["take"]
			sig.ParamReleaseDescriptors[0].DescriptorID = "release:sha256:wrong"
			funcs["take"] = sig
		}},
		{"foreign_contract", func(_ *CheckedFunc, funcs map[string]FuncSig) {
			sig := funcs["take"]
			sig.ReleaseContractLocal = false
			funcs["take"] = sig
		}},
		{"owned_result", func(_ *CheckedFunc, funcs map[string]FuncSig) {
			sig := funcs["take"]
			sig.ReturnType = "[]u8"
			funcs["take"] = sig
		}},
	} {
		t.Run(test.name, func(t *testing.T) {
			checked := checkedScalarThrowConsumeV3(t, scalarThrowConsumeSourceV3)
			fn := scalarThrowConsumeCheckedFuncV3(t, checked, "held")
			test.change(&fn, checked.FuncSigs)
			if got := directScalarThrowConsumeTryV3(fn.Decl, checked.FuncSigs["held"],
				checked.FuncSigs, checked.Types, fn.Module, fn.Imports); got != nil {
				t.Fatal("near-miss source or contract acquired scalar try eligibility")
			}
		})
	}
}
