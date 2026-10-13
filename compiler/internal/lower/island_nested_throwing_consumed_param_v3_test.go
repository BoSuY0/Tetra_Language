package lower

import (
	"strings"
	"testing"

	"tetra_language/compiler/internal/allocplan"
	"tetra_language/compiler/internal/frontend"
	"tetra_language/compiler/internal/ir"
)

func nestedThrowingConsumedLowerSourceV3(cases string) string {
	callee := strings.Replace(guardedViewTwoExitSourceV3,
		"    case empty\n    case held(island, []u8)\n", cases, 1)
	callee = strings.TrimSuffix(callee, "func main() -> Int:\n    return 0\n")
	return callee + `func held(fail: bool) -> Int throws Failure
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
}

func TestNestedThrowingConsumedParamScalarTryLowerV3(t *testing.T) {
	for _, tc := range []struct{ name, cases string }{
		{"empty-first", "    case empty\n    case held(island, []u8)\n"},
		{"held-first", "    case held(island, []u8)\n    case empty\n"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			checked, state, result, _ := guardedConsumePhysicalLowerSourceV2(t,
				nestedThrowingConsumedLowerSourceV3(tc.cases))
			if len(state.Plan.GuardedConsumeViewCFGV3) != 1 ||
				len(result.Evidence.GuardedConsumeViewPhysicalV3) != 1 ||
				len(result.Evidence.GuardedConsumePhysicalV2) != 3 {
				t.Fatalf("checked callee/caller physical rows=%d/%d/%d",
					len(state.Plan.GuardedConsumeViewCFGV3),
					len(result.Evidence.GuardedConsumeViewPhysicalV3),
					len(result.Evidence.GuardedConsumePhysicalV2))
			}
			if err := state.ApplyLowering(result.Program, result.Evidence); err != nil {
				t.Fatal(err)
			}
			if err := allocplan.VerifyGuardedConsumeViewPhysicalIRV3(state.Plan,
				result.Program); err != nil {
				t.Fatal(err)
			}
			if err := allocplan.VerifyGuardedConsumePhysicalIRV2(state.Plan,
				result.Program); err != nil {
				t.Fatal(err)
			}
			for _, caller := range []string{"held", "absent", "empty"} {
				found := false
				for _, sourceFn := range checked.Funcs {
					if sourceFn.Name != caller {
						continue
					}
					found = true
					if sourceFn.Decl == nil || len(sourceFn.Decl.Body) != 1 {
						t.Fatalf("%s lost checked caller body", caller)
					}
					unsafe, ok := sourceFn.Decl.Body[0].(*frontend.UnsafeStmt)
					if !ok || len(unsafe.Body) != 3 {
						t.Fatalf("%s lost exact scalar try body", caller)
					}
					resultLet, ok := unsafe.Body[1].(*frontend.LetStmt)
					if !ok {
						t.Fatalf("%s lost scalar result let", caller)
					}
					tried, ok := resultLet.Value.(*frontend.TryExpr)
					if !ok {
						t.Fatalf("%s lost checked try", caller)
					}
					call, ok := tried.X.(*frontend.CallExpr)
					if !ok || len(call.Args) != 2 {
						t.Fatalf("%s lost direct consumed call", caller)
					}
					l := &lowerer{types: checked.Types,
						canonicalRelease: &canonicalReleaseFunction{sourceBody: sourceFn.Decl.Body}}
					zeroable := caller != "held"
					if got := l.nestedConsumedParamInactiveTokenV2(call, call.Args[0],
						"Inner?", "value/held.1"); got != zeroable {
						t.Fatalf("%s inactive heap token proof=%t, want %t", caller, got, zeroable)
					}
					if l.nestedConsumedParamInactiveTokenV2(call, call.Args[0],
						"Inner?", "value/held.0") ||
						l.nestedConsumedParamInactiveTokenV2(call, call.Args[0],
							"Inner?", "value/other.1") {
						t.Fatalf("%s wrong lane gained zero-token authority", caller)
					}
					wrongCall := *call
					if l.nestedConsumedParamInactiveTokenV2(&wrongCall, call.Args[0],
						"Inner?", "value/held.1") {
						t.Fatalf("%s unrelated call gained zero-token authority", caller)
					}
				}
				if !found {
					t.Fatalf("missing checked %s caller", caller)
				}
			}
			for _, caller := range []string{"held", "absent", "empty"} {
				var fn *ir.IRFunc
				for index := range result.Program.Funcs {
					if result.Program.Funcs[index].Name == caller {
						fn = &result.Program.Funcs[index]
					}
				}
				if fn == nil {
					t.Fatalf("missing %s caller", caller)
				}
				calls, splits, returns := 0, 0, 0
				for index, instr := range fn.Instrs {
					if instr.Kind == ir.IRCall && instr.Name == "take" {
						calls++
						if !instr.HasGuardedConsumeTransportV2 ||
							!ir.VerifyGuardedConsumeTransportV2(*fn, index,
								instr.GuardedConsumeTransportV2) {
							t.Fatalf("%s call lacks root/token transport", caller)
						}
					}
					if instr.Kind == ir.IRJmpIfZero {
						splits++
					}
					if instr.Kind == ir.IRReturn {
						returns++
					}
				}
				if calls != 1 || splits < 1 || returns != 2 {
					t.Fatalf("%s has calls/splits/returns=%d/%d/%d",
						caller, calls, splits, returns)
				}
			}
		})
	}
}
