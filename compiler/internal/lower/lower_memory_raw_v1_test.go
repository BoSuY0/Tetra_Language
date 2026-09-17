package lower

import (
	"strings"
	"testing"

	"tetra_language/compiler/internal/frontend"
	"tetra_language/compiler/internal/ir"
	"tetra_language/compiler/internal/semantics"
)

func TestMemoryRawV1IntrinsicsCannotBecomeGenericCalls(t *testing.T) {
	for _, name := range []string{
		"core.memrt_allocator", "core.allocate_raw", "core.borrow_raw", "core.free_raw",
	} {
		t.Run(name, func(t *testing.T) {
			l := &lowerer{}
			call := &frontend.CallExpr{
				Name: name,
				// The argument must not emit code before the unsupported boundary.
				Args: []frontend.Expr{&frontend.NumberExpr{Value: 123}},
			}
			slots, err := l.lowerCallExpr(call)
			if err == nil || !strings.Contains(err.Error(), memoryRawLoweringUnavailableV1) ||
				slots != 0 || len(l.instrs) != 0 {
				t.Fatalf("unsupported raw call emitted partial IR: slots=%d, err=%v", slots, err)
			}
		})
	}
}

func TestMemoryRawV1CheckedPreludeFailsClosedBeforeIR(t *testing.T) {
	parsed, err := frontend.Parse([]byte(`
func main() -> Int uses capability, mem:
    unsafe:
        let mem: cap.mem = core.cap_mem()
        let allocator: raw.Allocator = core.memrt_allocator(mem)
        drop(allocator)
    return 0
`))
	if err != nil {
		t.Fatal(err)
	}
	checked, err := semantics.Check(parsed)
	if err != nil {
		t.Fatal(err)
	}
	for _, target := range []string{"", "linux-x64", "wasm32-wasi"} {
		program, err := lowerTestProgramWithOptions(checked, Options{Target: target})
		if err == nil || !strings.Contains(err.Error(), memoryRawLoweringUnavailableV1) ||
			program != nil {
			t.Fatalf("target %q accepted executable raw prelude: %v", target, err)
		}
	}
}

func TestMemoryRawV1TypedFunctionsCannotUseOrdinaryABI(t *testing.T) {
	types := map[string]*semantics.TypeInfo{
		"Box": {
			Kind: semantics.TypeStruct,
			Fields: []semantics.FieldInfo{
				{Name: "allocation", TypeName: "raw.Allocation"},
			},
		},
	}
	fn := semantics.CheckedFunc{Name: "unsupported"}
	for _, sig := range []semantics.FuncSig{
		{ParamTypes: []string{"raw.Allocation"}},
		{ReturnType: "raw.FreeResult"},
		{ThrowsType: "raw.AllocateError"},
		{ParamTypes: []string{"Box"}},
	} {
		if err := rejectMemoryRawFunctionLoweringV1(fn, sig, types); err == nil {
			t.Fatal("raw-bearing function escaped the temporary ABI boundary")
		}
	}
	fn.Locals = map[string]semantics.LocalInfo{
		"callback": {FunctionValue: "core.borrow_raw"},
	}
	if err := rejectMemoryRawFunctionLoweringV1(fn, semantics.FuncSig{}, types); err == nil {
		t.Fatal("raw intrinsic alias escaped the temporary ABI boundary")
	}
}

func TestMemoryRawV1CalleesAndFunctionSymbolsFailClosed(t *testing.T) {
	funcs := map[string]semantics.FuncSig{
		"iface.raw": {ReturnType: "raw.Allocation"},
	}
	types := map[string]*semantics.TypeInfo{}

	l := &lowerer{funcs: funcs, types: types}
	slots, err := l.lowerCallExpr(&frontend.CallExpr{
		Name: "iface.raw",
		Args: []frontend.Expr{&frontend.NumberExpr{Value: 1}},
	})
	if err == nil || !strings.Contains(err.Error(), memoryRawLoweringUnavailableV1) ||
		slots != 0 || len(l.instrs) != 0 {
		t.Fatalf("raw interface callee escaped generic IRCall: slots=%d, err=%v", slots, err)
	}

	l = &lowerer{funcs: funcs, types: types}
	slots, err = l.lowerExpr(&frontend.IdentExpr{Name: "iface.raw"})
	if err == nil || !strings.Contains(err.Error(), memoryRawLoweringUnavailableV1) ||
		slots != 0 || len(l.instrs) != 0 {
		t.Fatalf("raw interface function symbol escaped value ABI: slots=%d, err=%v", slots, err)
	}
}

func TestMemoryRawV1CallableMetadataIsRecursiveAndFailClosed(t *testing.T) {
	types := map[string]*semantics.TypeInfo{
		"Nested": {
			Fields: []semantics.FieldInfo{{TypeName: "raw.Allocation"}},
		},
		"Wrapper": {
			Fields: []semantics.FieldInfo{{TypeName: "Nested"}},
		},
		"CallableBox": {
			Fields: []semantics.FieldInfo{{
				FunctionTypeValue:  true,
				FunctionParamTypes: []string{"raw.Allocator"},
			}},
		},
		"CallableEnum": {
			EnumCases: []semantics.EnumCaseInfo{{
				PayloadFunctionParams:  [][]string{{"i32"}},
				PayloadFunctionReturns: []string{"raw.FreeResult"},
			}},
		},
	}
	contract := &semantics.CallableValueContractV1{
		CallableTypeContractV1: semantics.CallableTypeContractV1{
			ParamTypes: []string{"raw.Layout"},
		},
		Captures: []semantics.ClosureCaptureContractV1{{Type: "raw.Allocation"}},
	}
	fn := semantics.CheckedFunc{Name: "caller", Locals: map[string]semantics.LocalInfo{
		"callback": {
			FunctionTypeValue:  true,
			FunctionParamTypes: []string{"i32"},
			FunctionReturnType: "i32",
			FunctionValue:      "iface.raw",
			CallableContract:   contract,
		},
	}}
	funcs := map[string]semantics.FuncSig{
		"iface.raw": {ReturnType: "raw.Allocation"},
	}
	for _, sig := range []semantics.FuncSig{
		{ParamTypes: []string{"Wrapper"}},
		{ParamTypes: []string{"CallableBox"}},
		{ParamTypes: []string{"CallableEnum"}},
		{ParamFunctionParams: [][]string{{"raw.Allocation"}}},
		{ReturnFunctionFields: map[string]semantics.FunctionFieldInfo{
			"run": {FunctionReturnType: "raw.FreeError"},
		}},
		{ReturnFunctionFields: map[string]semantics.FunctionFieldInfo{
			"run": {FunctionEscapeCaptures: []frontend.ClosureCapture{{
				Type: frontend.TypeRef{Name: "raw.Allocation"},
			}}},
		}},
		{ReturnFunctionCaptures: []frontend.ClosureCapture{{
			Type: frontend.TypeRef{Name: "raw.Allocation"},
		}}},
		{CallableContract: contract},
		{CallableContract: &semantics.CallableValueContractV1{
			Fields: map[string]semantics.FunctionFieldContractV1{
				"run": {EscapeCaptures: []semantics.ClosureCaptureContractV1{{
					Type: "raw.FreeResult",
				}}},
			},
		}},
	} {
		if err := rejectMemoryRawFunctionLoweringWithFuncsV1(fn, sig, types, funcs); err == nil {
			t.Fatalf("raw callable metadata escaped temporary ABI boundary: %#v", sig)
		}
	}
}

func TestMemoryRawV1CallableCapturesFailBeforeIR(t *testing.T) {
	funcs := map[string]semantics.FuncSig{
		"maker": {
			ReturnFunctionType:   true,
			ReturnFunctionReturn: "i32",
			ReturnFunctionCaptures: []frontend.ClosureCapture{{
				Type: frontend.TypeRef{Name: "raw.Allocation"},
			}},
		},
		"clean": {ReturnType: "i32", ReturnSlots: 1},
	}
	types := map[string]*semantics.TypeInfo{}

	l := &lowerer{funcs: funcs, types: types}
	slots, err := l.lowerExpr(&frontend.IdentExpr{Name: "maker"})
	if err == nil || !strings.Contains(err.Error(), memoryRawLoweringUnavailableV1) ||
		slots != 0 || len(l.instrs) != 0 {
		t.Fatalf("raw returned callable capture emitted IR: slots=%d, err=%v", slots, err)
	}

	l = &lowerer{
		funcs: funcs,
		types: types,
		locals: map[string]semantics.LocalInfo{
			"callback": {
				FunctionTypeValue:  true,
				FunctionValue:      "clean",
				FunctionParamTypes: []string{"i32"},
				FunctionReturnType: "i32",
				FunctionEscapeCaptures: []frontend.ClosureCapture{{
					Type: frontend.TypeRef{Name: "raw.Allocation"},
				}},
			},
		},
	}
	slots, err = l.lowerCallExpr(&frontend.CallExpr{
		Name: "callback",
		Args: []frontend.Expr{&frontend.NumberExpr{Value: 1}},
	})
	if err == nil || !strings.Contains(err.Error(), memoryRawLoweringUnavailableV1) ||
		slots != 0 || len(l.instrs) != 0 {
		t.Fatalf("raw local capture emitted argument IR: slots=%d, err=%v", slots, err)
	}
}

func TestMemoryRawV1IndirectCallableTargetFailsBeforeArgumentLowering(t *testing.T) {
	l := &lowerer{
		funcs: map[string]semantics.FuncSig{
			"imported.raw": {ReturnType: "raw.Allocation"},
		},
		types: map[string]*semantics.TypeInfo{},
		callableParamTargets: map[string][]string{
			"callback": {"imported.raw"},
		},
	}
	local := semantics.LocalInfo{
		FunctionTypeValue:  true,
		FunctionParamTypes: []string{"i32"},
		FunctionReturnType: "i32",
	}
	slots, err := l.lowerFunctionTypedParamCall(
		&frontend.CallExpr{Name: "callback", Args: []frontend.Expr{
			&frontend.NumberExpr{Value: 1},
		}},
		local,
	)
	if err == nil || !strings.Contains(err.Error(), memoryRawLoweringUnavailableV1) ||
		slots != 0 || len(l.instrs) != 0 {
		t.Fatalf("raw indirect callback reached argument/IR lowering: slots=%d, err=%v", slots, err)
	}
}

func TestMemoryRawV1TaskTargetCannotCrossNamedBoundary(t *testing.T) {
	l := &lowerer{
		funcs: map[string]semantics.FuncSig{
			"imported.raw": {ReturnType: "raw.Allocation", ReturnSlots: 1},
		},
		types: map[string]*semantics.TypeInfo{},
	}
	slots, err := l.lowerCallExpr(&frontend.CallExpr{
		Name: "core.task_spawn_i32",
		Args: []frontend.Expr{&frontend.StringLitExpr{Value: []byte("imported.raw")}},
	})
	for _, instr := range l.instrs {
		if instr.Kind == ir.IRCall && instr.Name == "__tetra_task_spawn_i32" {
			t.Fatalf("raw task target reached task runtime call: %#v", l.instrs)
		}
	}
	if err == nil || !strings.Contains(err.Error(), memoryRawLoweringUnavailableV1) || slots != 0 {
		t.Fatalf("raw named task target escaped boundary: slots=%d, err=%v", slots, err)
	}
}

func TestMemoryRawV1TaskGroupTargetFailsBeforeGroupIR(t *testing.T) {
	for _, tc := range []struct {
		name     string
		typeArgs []frontend.TypeRef
		types    map[string]*semantics.TypeInfo
		returns  int
	}{
		{
			name:    "core.task_spawn_group_i32",
			returns: 1,
		},
		{
			name:     "core.task_spawn_group_i32_typed",
			typeArgs: []frontend.TypeRef{{Name: "TaskError"}},
			types: map[string]*semantics.TypeInfo{
				"TaskError": {Kind: semantics.TypeEnum, SlotCount: 1},
				"task.i32":  {Kind: semantics.TypeStruct, SlotCount: 3},
			},
			returns: 3,
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			l := &lowerer{
				funcs: map[string]semantics.FuncSig{
					"imported.raw": {
						ReturnType:  "raw.Allocation",
						ReturnSlots: tc.returns,
					},
				},
				types: tc.types,
				locals: map[string]semantics.LocalInfo{
					"group": {TypeName: "task.group", SlotCount: 1},
				},
			}
			slots, err := l.lowerCallExpr(&frontend.CallExpr{
				Name:     tc.name,
				TypeArgs: tc.typeArgs,
				Args: []frontend.Expr{
					&frontend.IdentExpr{Name: "group"},
					&frontend.StringLitExpr{Value: []byte("imported.raw")},
				},
			})
			if err == nil || !strings.Contains(err.Error(), memoryRawLoweringUnavailableV1) ||
				slots != 0 || len(l.instrs) != 0 {
				t.Fatalf("raw task group emitted group IR: slots=%d, err=%v", slots, err)
			}
		})
	}
}

func TestMemoryRawV1StaleCallableTargetFailsBeforeArguments(t *testing.T) {
	l := &lowerer{
		funcs: map[string]semantics.FuncSig{
			"clean": {ReturnType: "i32", ReturnSlots: 1},
		},
		types: map[string]*semantics.TypeInfo{},
		callableParamTargets: map[string][]string{
			"callback": {"missing_callback_target"},
		},
	}
	local := semantics.LocalInfo{
		FunctionTypeValue:  true,
		FunctionParamTypes: []string{"i32"},
		FunctionReturnType: "i32",
	}
	slots, err := l.lowerFunctionTypedParamCall(
		&frontend.CallExpr{
			Name: "callback",
			Args: []frontend.Expr{&frontend.NumberExpr{Value: 1}},
		},
		local,
	)
	if err == nil || !strings.Contains(err.Error(), "unknown callback target") ||
		slots != 0 || len(l.instrs) != 0 {
		t.Fatalf("stale callback target emitted argument IR: slots=%d, err=%v", slots, err)
	}
}

func TestMemoryRawV1PreludeDoesNotBlockOrdinaryLowering(t *testing.T) {
	parsed, err := frontend.Parse([]byte("func main() -> Int:\n    return 7\n"))
	if err != nil {
		t.Fatal(err)
	}
	checked, err := semantics.Check(parsed)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := lowerTestProgram(checked); err != nil {
		t.Fatalf("unused raw prelude blocked ordinary source: %v", err)
	}
}
