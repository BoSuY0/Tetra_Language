package lower

import (
	"strings"
	"testing"
	"tetra_language/compiler/frontend/syntax"
	"tetra_language/compiler/ir/model"
	"tetra_language/compiler/ir/scalar"
	"tetra_language/compiler/runtime/runtimeabi"
	"tetra_language/compiler/sema/semantics"
)

func TestVerifyProgramAcceptsLoweredControlFlow(t *testing.T) {
	src := []byte(`
func maybe(flag: Bool) -> Int?:
    if flag:
        return 42
    else:
        return none

func main() -> Int:
    var total: Int = 0
    for i in 0..<6:
        if i == 1:
            continue
        if i == 5:
            break
        total = total + i
    let value: Int? = maybe(true)
    match value:
    case some(x):
        return total + x
    case none:
        return total
`)
	prog, err := frontend.Parse(src)
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	checked, err := semantics.Check(prog)
	if err != nil {
		t.Fatalf("Check: %v", err)
	}
	irProg, err := lowerTestProgram(checked)
	if err != nil {
		t.Fatalf("Lower: %v", err)
	}
	if err := VerifyProgram(irProg); err != nil {
		t.Fatalf("VerifyProgram: %v", err)
	}
}

func TestLowerImplicitOptionalCallArgumentUsesCalleeParamSlots(t *testing.T) {
	src := []byte(`
func unwrap(value: Int?) -> Int:
    if let some(x) = value:
        return x
    else:
        return 0

func main() -> Int:
    return unwrap(41)
`)
	prog, err := frontend.Parse(src)
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	checked, err := semantics.Check(prog)
	if err != nil {
		t.Fatalf("Check: %v", err)
	}
	irProg, err := lowerTestProgram(checked)
	if err != nil {
		t.Fatalf("Lower: %v", err)
	}
	mainFn := irProg.Funcs[irProg.MainIndex]
	for _, instr := range mainFn.Instrs {
		if instr.Kind == ir.IRCall && instr.Name == "unwrap" {
			if instr.ArgSlots != 2 || instr.RetSlots != 1 {
				t.Fatalf(
					"unwrap call ABI = args %d rets %d, want args 2 rets 1",
					instr.ArgSlots,
					instr.RetSlots,
				)
			}
			return
		}
	}
	t.Fatalf("main did not lower an unwrap call: %#v", mainFn.Instrs)
}

func TestVerifyFuncRejectsUnbalancedReturnStack(t *testing.T) {
	fn := ir.IRFunc{
		Name:        "bad_return",
		ReturnSlots: 1,
		Instrs: []ir.IRInstr{
			{Kind: ir.IRReturn},
		},
	}
	err := VerifyFunc(fn)
	if err == nil {
		t.Fatalf("expected verifier error")
	}
	if !strings.Contains(err.Error(), "return expects 1 stack slots") {
		t.Fatalf("error = %v", err)
	}
}

func TestVerifyFuncRejectsEmptyReturningFunction(t *testing.T) {
	fn := ir.IRFunc{Name: "empty", ReturnSlots: 1}
	err := VerifyFunc(fn)
	if err == nil {
		t.Fatalf("expected verifier error")
	}
	if !strings.Contains(err.Error(), "empty body cannot produce 1 return slots") {
		t.Fatalf("error = %v", err)
	}
}

func TestVerifyProgramRejectsInvalidMainMetadata(t *testing.T) {
	prog := &ir.IRProgram{
		MainIndex: 1,
		MainName:  "main",
		Funcs: []ir.IRFunc{
			{Name: "main", Instrs: []ir.IRInstr{{Kind: ir.IRReturn}}},
		},
	}
	err := VerifyProgram(prog)
	if err == nil {
		t.Fatalf("expected verifier error")
	}
	if !strings.Contains(err.Error(), "main index 1 out of bounds") {
		t.Fatalf("error = %v", err)
	}
	diag, ok := frontend.DiagnosticForError(err)
	if !ok {
		t.Fatalf("expected diagnostic error, got %T", err)
	}
	if diag.Code != DiagnosticCodeIRVerifier || diag.Severity != "error" {
		t.Fatalf("diagnostic = %#v", diag)
	}
}

func TestVerifyProgramAllowsLibraryProgramWithoutMainMetadata(t *testing.T) {
	prog := &ir.IRProgram{
		MainIndex: -1,
		Funcs: []ir.IRFunc{
			{
				Name:        "ffi_identity",
				LocalSlots:  1,
				ParamSlots:  1,
				ReturnSlots: 1,
				Instrs: []ir.IRInstr{
					{Kind: ir.IRLoadLocal, Local: 0},
					{Kind: ir.IRReturn},
				},
			},
		},
	}
	if err := VerifyProgram(prog); err != nil {
		t.Fatalf("VerifyProgram: %v", err)
	}
}

func TestVerifyProgramRejectsDuplicateFunctionNames(t *testing.T) {
	prog := &ir.IRProgram{
		MainIndex: 0,
		MainName:  "main",
		Funcs: []ir.IRFunc{
			{Name: "main", Instrs: []ir.IRInstr{{Kind: ir.IRReturn}}},
			{Name: "main", Instrs: []ir.IRInstr{{Kind: ir.IRReturn}}},
		},
	}
	err := VerifyProgram(prog)
	if err == nil {
		t.Fatalf("expected verifier error")
	}
	if !strings.Contains(err.Error(), `duplicate function name "main"`) {
		t.Fatalf("error = %v", err)
	}
}

func TestVerifyProgramRejectsKnownFunctionCallSignatureMismatch(t *testing.T) {
	prog := &ir.IRProgram{
		MainIndex: 0,
		MainName:  "main",
		Funcs: []ir.IRFunc{
			{
				Name:        "main",
				ReturnSlots: 1,
				Instrs: []ir.IRInstr{
					{Kind: ir.IRCall, Name: "helper", ArgSlots: 0, RetSlots: 1},
					{Kind: ir.IRReturn},
				},
			},
			{
				Name:        "helper",
				ParamSlots:  1,
				LocalSlots:  1,
				ReturnSlots: 1,
				Instrs: []ir.IRInstr{
					{Kind: ir.IRLoadLocal, Local: 0},
					{Kind: ir.IRReturn},
				},
			},
		},
	}
	err := VerifyProgram(prog)
	if err == nil {
		t.Fatalf("expected verifier error")
	}
	if !strings.Contains(err.Error(), `call "helper" ABI mismatch`) {
		t.Fatalf("error = %v", err)
	}
}

func TestVerifyFuncRejectsInvalidSlotMetadata(t *testing.T) {
	tests := []struct {
		name string
		fn   ir.IRFunc
		want string
	}{
		{
			name: "negative_param_slots",
			fn:   ir.IRFunc{Name: "bad_param", ParamSlots: -1},
			want: "negative slot metadata",
		},
		{
			name: "negative_return_slots",
			fn:   ir.IRFunc{Name: "bad_return_slots", ReturnSlots: -1},
			want: "negative slot metadata",
		},
		{
			name: "params_exceed_locals",
			fn:   ir.IRFunc{Name: "bad_locals", ParamSlots: 2, LocalSlots: 1},
			want: "param slots 2 exceed locals 1",
		},
		{
			name: "owned_param_local_out_of_range",
			fn: ir.IRFunc{
				Name:       "bad_owned_param",
				LocalSlots: 1,
				OwnedParams: []ir.IROwnedParam{
					{
						Local:           1,
						LayoutID:        "layout:consume_param:bad_owned_param:raw",
						OwnershipDomain: ir.IROwnershipDomainHeap,
						ReleaseKind:     ir.IRReleaseKindLinuxMmap,
					},
				},
			},
			want: "owned param local 1 out of range",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := VerifyFunc(tt.fn)
			if err == nil {
				t.Fatalf("expected verifier error")
			}
			if !strings.Contains(err.Error(), tt.want) {
				t.Fatalf("error = %v, want substring %q", err, tt.want)
			}
		})
	}
}

func TestVerifyFuncRejectsUnknownBranchLabel(t *testing.T) {
	fn := ir.IRFunc{
		Name: "bad_label",
		Instrs: []ir.IRInstr{
			{Kind: ir.IRJmp, Label: 99},
		},
	}
	err := VerifyFunc(fn)
	if err == nil {
		t.Fatalf("expected verifier error")
	}
	if !strings.Contains(err.Error(), "unknown label 99") {
		t.Fatalf("error = %v", err)
	}
}

func TestVerifyFuncRejectsNegativeBranchLabel(t *testing.T) {
	fn := ir.IRFunc{
		Name: "bad_negative_label",
		Instrs: []ir.IRInstr{
			{Kind: ir.IRJmp, Label: -1},
			{Kind: ir.IRLabel, Label: -1},
			{Kind: ir.IRReturn},
		},
	}
	err := VerifyFunc(fn)
	if err == nil {
		t.Fatalf("expected verifier error")
	}
	if !strings.Contains(err.Error(), "negative label -1") {
		t.Fatalf("error = %v", err)
	}
}

func TestVerifyFuncRejectsLocalSlotOutOfBounds(t *testing.T) {
	pos := frontend.Position{File: "bad_lower.t4", Line: 7, Col: 5}
	fn := ir.IRFunc{
		Name:       "bad_local",
		LocalSlots: 1,
		Instrs: []ir.IRInstr{
			{Kind: ir.IRLoadLocal, Local: 1, Pos: pos},
			{Kind: ir.IRReturn},
		},
	}
	err := VerifyFunc(fn)
	if err == nil {
		t.Fatalf("expected verifier error")
	}
	if !strings.Contains(err.Error(), "local slot 1 out of bounds") {
		t.Fatalf("error = %v", err)
	}
	diag, ok := frontend.DiagnosticForError(err)
	if !ok {
		t.Fatalf("expected diagnostic error, got %T", err)
	}
	if diag.Code != DiagnosticCodeIRVerifier || diag.File != "bad_lower.t4" ||
		diag.Line != 7 ||
		diag.Column != 5 {
		t.Fatalf("diagnostic = %#v", diag)
	}
}

func TestVerifyFuncRejectsNegativeGlobalSlotOperands(t *testing.T) {
	tests := []struct {
		name string
		fn   ir.IRFunc
	}{
		{
			name: "load_global",
			fn: ir.IRFunc{
				Name:        "bad_load_global",
				ReturnSlots: 1,
				Instrs: []ir.IRInstr{
					{Kind: ir.IRLoadGlobal, Local: -1},
					{Kind: ir.IRReturn},
				},
			},
		},
		{
			name: "store_global",
			fn: ir.IRFunc{
				Name: "bad_store_global",
				Instrs: []ir.IRInstr{
					{Kind: ir.IRConstI32, Imm: 7},
					{Kind: ir.IRStoreGlobal, Local: -1},
					{Kind: ir.IRReturn},
				},
			},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := VerifyFunc(tt.fn)
			if err == nil {
				t.Fatalf("expected verifier error")
			}
			if !strings.Contains(err.Error(), "global slot -1 out of bounds") {
				t.Fatalf("error = %v", err)
			}
		})
	}
}

func TestLowerRunsProgramLevelVerifier(t *testing.T) {
	prog, err := frontend.Parse([]byte("func main() -> Int:\n    return 0\n"))
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	checked, err := semantics.Check(prog)
	if err != nil {
		t.Fatalf("Check: %v", err)
	}
	checked.MainIndex = len(checked.Funcs) + 1

	_, err = lowerTestProgram(checked)
	if err == nil {
		t.Fatalf("expected program verifier error")
	}
	diag, ok := frontend.DiagnosticForError(err)
	if !ok {
		t.Fatalf("expected diagnostic error, got %T", err)
	}
	if diag.Code != DiagnosticCodeIRVerifier {
		t.Fatalf("diagnostic = %#v", diag)
	}
	if !strings.Contains(diag.Message, "main index") {
		t.Fatalf("message = %q", diag.Message)
	}
}

func TestVerifyFuncRejectsCallStackUnderflow(t *testing.T) {
	fn := ir.IRFunc{
		Name: "bad_call",
		Instrs: []ir.IRInstr{
			{Kind: ir.IRCall, Name: "callee", ArgSlots: 2, RetSlots: 0},
			{Kind: ir.IRReturn},
		},
	}
	err := VerifyFunc(fn)
	if err == nil {
		t.Fatalf("expected verifier error")
	}
	if !strings.Contains(err.Error(), "stack underflow") {
		t.Fatalf("error = %v", err)
	}
}

func TestVerifyFuncRejectsInconsistentBranchStack(t *testing.T) {
	fn := ir.IRFunc{
		Name:        "bad_join",
		ReturnSlots: 1,
		Instrs: []ir.IRInstr{
			{Kind: ir.IRConstI32},
			{Kind: ir.IRJmpIfZero, Label: 1},
			{Kind: ir.IRConstI32},
			{Kind: ir.IRJmp, Label: 2},
			{Kind: ir.IRLabel, Label: 1},
			{Kind: ir.IRConstI32},
			{Kind: ir.IRConstI32},
			{Kind: ir.IRLabel, Label: 2},
			{Kind: ir.IRReturn},
		},
	}
	err := VerifyFunc(fn)
	if err == nil {
		t.Fatalf("expected verifier error")
	}
	if !strings.Contains(err.Error(), "inconsistent stack height") {
		t.Fatalf("error = %v", err)
	}
}

func TestVerifyFuncRejectsUnknownInstructionKind(t *testing.T) {
	fn := ir.IRFunc{
		Name: "bad_kind",
		Instrs: []ir.IRInstr{
			{Kind: ir.IRInstrKind(999)},
		},
	}
	err := VerifyFunc(fn)
	if err == nil {
		t.Fatalf("expected verifier error")
	}
	if !strings.Contains(err.Error(), "unknown instruction kind 999") {
		t.Fatalf("error = %v", err)
	}
}

func TestVerifyFuncRejectsNegativeCallABISlots(t *testing.T) {
	fn := ir.IRFunc{
		Name: "bad_call_abi",
		Instrs: []ir.IRInstr{
			{Kind: ir.IRCall, Name: "callee", ArgSlots: -1, RetSlots: 0},
		},
	}
	err := VerifyFunc(fn)
	if err == nil {
		t.Fatalf("expected verifier error")
	}
	if !strings.Contains(err.Error(), `call "callee" has negative ABI slots`) {
		t.Fatalf("error = %v", err)
	}
}

func TestVerifyFuncRejectsMissingOrMalformedPhysicalCallABIDigest(t *testing.T) {
	base := ir.IRFunc{
		Name:                  "owner_token_relay",
		ParamSlots:            0,
		LocalSlots:            0,
		ReturnSlots:           1,
		RequiresCallABIDigest: true,
		Instrs: []ir.IRInstr{
			{Kind: ir.IRConstI32, Imm: 0},
			{Kind: ir.IRReturn},
		},
	}
	if err := VerifyFunc(base); err == nil ||
		!strings.Contains(err.Error(), "missing required call ABI digest") {
		t.Fatalf("missing call ABI digest error = %v", err)
	}
	base.CallABIDigest = "sha256:not-a-digest"
	if err := VerifyFunc(base); err == nil ||
		!strings.Contains(err.Error(), "malformed call ABI digest") {
		t.Fatalf("malformed call ABI digest error = %v", err)
	}
}

func TestVerifyFuncRejectsKnownRuntimeCallSignatureMismatch(t *testing.T) {
	fn := ir.IRFunc{
		Name:        "bad_runtime_call",
		ReturnSlots: 1,
		Instrs: []ir.IRInstr{
			{Kind: ir.IRConstI32},
			{Kind: ir.IRCall, Name: "__tetra_actor_spawn", ArgSlots: 0, RetSlots: 0},
			{Kind: ir.IRReturn},
		},
	}
	err := VerifyFunc(fn)
	if err == nil {
		t.Fatalf("expected verifier error")
	}
	if !strings.Contains(
		err.Error(),
		`runtime call "__tetra_actor_spawn" ABI mismatch`,
	) {
		t.Fatalf("error = %v", err)
	}
}

func TestVerifyFuncRejectsTypedTaskRuntimeCallSignatureMismatch(t *testing.T) {
	fn := ir.IRFunc{
		Name:        "bad_typed_task_runtime_call",
		ReturnSlots: 5,
		Instrs: []ir.IRInstr{
			{Kind: ir.IRConstI32},
			{Kind: ir.IRConstI32},
			{Kind: ir.IRConstI32},
			{Kind: ir.IRConstI32},
			{Kind: ir.IRConstI32},
			{
				Kind:     ir.IRCall,
				Name:     "__tetra_task_join_typed_5",
				ArgSlots: 5,
				RetSlots: 5,
			},
			{Kind: ir.IRReturn},
		},
	}
	err := VerifyFunc(fn)
	if err == nil {
		t.Fatalf("expected verifier error")
	}
	if !strings.Contains(
		err.Error(),
		`runtime call "__tetra_task_join_typed_5" ABI mismatch`,
	) {
		t.Fatalf("error = %v", err)
	}
}

func TestVerifyFuncAcceptsKnownRuntimeCallSignature(t *testing.T) {
	actorSlots := runtimeabi.ActorHandleABI().RefSlots
	fn := ir.IRFunc{
		Name:        "runtime_call",
		ReturnSlots: actorSlots,
		Instrs: []ir.IRInstr{
			{Kind: ir.IRConstI32},
			{
				Kind:     ir.IRCall,
				Name:     "__tetra_actor_spawn",
				ArgSlots: 1,
				RetSlots: actorSlots,
			},
			{Kind: ir.IRReturn},
		},
	}
	if err := VerifyFunc(fn); err != nil {
		t.Fatalf("VerifyFunc: %v", err)
	}
}

func TestVerifyFuncRejectsMissingNamedOperands(t *testing.T) {
	tests := []struct {
		name string
		fn   ir.IRFunc
		want string
	}{
		{
			name: "call",
			fn: ir.IRFunc{
				Name: "bad_call_name",
				Instrs: []ir.IRInstr{
					{Kind: ir.IRCall, ArgSlots: 0, RetSlots: 0},
					{Kind: ir.IRReturn},
				},
			},
			want: "call is missing target name",
		},
		{
			name: "symbol_address",
			fn: ir.IRFunc{
				Name:        "bad_symbol_name",
				ReturnSlots: 1,
				Instrs: []ir.IRInstr{
					{Kind: ir.IRSymAddr},
					{Kind: ir.IRReturn},
				},
			},
			want: "symbol address is missing name",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := VerifyFunc(tt.fn)
			if err == nil {
				t.Fatalf("expected verifier error")
			}
			if !strings.Contains(err.Error(), tt.want) {
				t.Fatalf("error = %v, want substring %q", err, tt.want)
			}
		})
	}
}

func TestVerifyFuncRejectsInvalidRawSliceElementShift(t *testing.T) {
	for _, shift := range []int32{-1, 3} {
		fn := ir.IRFunc{
			Name:        "bad_raw_slice_shift",
			ReturnSlots: 2,
			Instrs: []ir.IRInstr{
				{Kind: ir.IRConstI32, Imm: 0},
				{Kind: ir.IRConstI32, Imm: 1},
				{Kind: ir.IRCapMem},
				{Kind: ir.IRRawSliceFromParts, Imm: shift},
				{Kind: ir.IRReturn},
			},
		}
		err := VerifyFunc(fn)
		if err == nil {
			t.Fatalf("shift %d: expected verifier error", shift)
		}
		if !strings.Contains(err.Error(), "raw slice element-size shift") {
			t.Fatalf(
				"shift %d: error = %v, want raw slice element-size shift",
				shift,
				err,
			)
		}
	}
}

func TestVerifyFuncAcceptsPolicyGuardShape(t *testing.T) {
	fn := ir.IRFunc{
		Name:        "guarded",
		ParamSlots:  4,
		LocalSlots:  6,
		ReturnSlots: 1,
		Policy: ir.IRPolicy{
			HasBudget:    true,
			Budget:       3,
			BudgetLocal:  4,
			FailLabel:    1,
			HasConsent:   true,
			ConsentLocal: 0,
		},
		Instrs: []ir.IRInstr{
			{Kind: ir.IRConstI32, Imm: 3},
			{Kind: ir.IRStoreLocal, Local: 4},
			{Kind: ir.IRLoadLocal, Local: 0},
			{Kind: ir.IRLoadLocal, Local: 1},
			{Kind: ir.IRLoadLocal, Local: 2},
			{Kind: ir.IRLoadLocal, Local: 3},
			{
				Kind:     ir.IRCall,
				Name:     runtimeabi.PrivacyTokenConsumeSymbolV1,
				ArgSlots: 4,
				RetSlots: 1,
			},
			{Kind: ir.IRStoreLocal, Local: 5},
			{Kind: ir.IRLoadLocal, Local: 5},
			{Kind: ir.IRConstI32, Imm: 0},
			{Kind: ir.IRCmpEqI32},
			{Kind: ir.IRJmpIfZero, Label: 2},
			{Kind: ir.IRLoadLocal, Local: 4},
			{Kind: ir.IRConstI32, Imm: 1},
			{Kind: ir.IRSubI32},
			{Kind: ir.IRStoreLocal, Local: 4},
			{Kind: ir.IRLoadLocal, Local: 4},
			{Kind: ir.IRConstI32, Imm: 0},
			{Kind: ir.IRCmpGeI32},
			{Kind: ir.IRJmpIfZero, Label: 1},
			{Kind: ir.IRCall, Name: "callee", ArgSlots: 0, RetSlots: 1},
			{Kind: ir.IRReturn},
			{Kind: ir.IRLabel, Label: 1},
			{Kind: ir.IRConstI32, Imm: 0},
			{Kind: ir.IRReturn},
			{Kind: ir.IRLabel, Label: 2},
			{Kind: ir.IRLoadLocal, Local: 5},
			{Kind: ir.IRCall, Name: runtimeabi.ScalarTrapSymbolV1, ArgSlots: 1, RetSlots: 0},
			{Kind: ir.IRJmp, Label: 2},
		},
	}
	if err := VerifyFunc(fn); err != nil {
		t.Fatalf("VerifyFunc: %v", err)
	}
}

func TestVerifyFuncRejectsMissingBudgetGuardBeforeChargedInstruction(t *testing.T) {
	fn := ir.IRFunc{
		Name:        "bad_budget_guard",
		LocalSlots:  1,
		ReturnSlots: 1,
		Policy: ir.IRPolicy{
			HasBudget:   true,
			Budget:      1,
			BudgetLocal: 0,
			FailLabel:   1,
		},
		Instrs: []ir.IRInstr{
			{Kind: ir.IRConstI32, Imm: 1},
			{Kind: ir.IRStoreLocal, Local: 0},
			{Kind: ir.IRCall, Name: "callee", ArgSlots: 0, RetSlots: 1},
			{Kind: ir.IRReturn},
			{Kind: ir.IRLabel, Label: 1},
			{Kind: ir.IRConstI32, Imm: 0},
			{Kind: ir.IRReturn},
		},
	}
	err := VerifyFunc(fn)
	if err == nil {
		t.Fatalf("expected verifier error")
	}
	if !strings.Contains(err.Error(), "missing budget guard") {
		t.Fatalf("error = %v", err)
	}
}

func TestVerifyFuncRejectsUnboundStoreBounds(t *testing.T) {
	for _, ins := range []ir.IRInstr{
		{Kind: ir.IRIndexStoreI32, BoundsProven: true},
		{Kind: ir.IRConstI32, ProofID: "proof:store", BoundsProven: true},
	} {
		fn := ir.IRFunc{
			Name: "bad_store_proof", ReturnSlots: 1,
			Instrs: []ir.IRInstr{ins, {Kind: ir.IRReturn}},
		}
		err := VerifyFunc(fn)
		if err == nil || !strings.Contains(err.Error(), "validated store bounds") {
			t.Fatalf("verifier accepted invalid bounds metadata on %d: %v", ins.Kind, err)
		}
	}
}

func TestStackEffectCoversEveryIRInstrKind(t *testing.T) {
	for kind := ir.IRWrite; kind < ir.IRInstrKindCount; kind++ {
		instr := ir.IRInstr{Kind: kind, ArgSlots: 1, RetSlots: 1}
		if kind == ir.IRScalar {
			instr = ir.ScalarInstruction(ir.ScalarNeg, scalar.F32, scalar.Invalid, frontend.Position{})
		}
		if kind == ir.IRVectorBinary {
			instr = ir.VectorBinaryInstruction(ir.ScalarAdd, scalar.F32, 4, frontend.Position{})
		}
		if kind == ir.IRInlineAssembly {
			instr.Assembly = &ir.InlineAssembly{}
		}
		if kind == ir.IRDeviceOperation {
			instr.Imm64 = uint64(ir.DeviceFenceCompiler)
		}
		_, _, known := stackEffect(instr)
		if !known {
			t.Fatalf("missing stack effect for IR kind %d", kind)
		}
	}
}

func TestAtomicPointerExchangeAndFenceStackEffects(t *testing.T) {
	if pop, push, known := stackEffect(ir.IRInstr{Kind: ir.IRAtomicLoadPtr}); !known ||
		pop != 2 ||
		push != 1 {
		t.Fatalf(
			"IRAtomicLoadPtr stack effect pop=%d push=%d known=%v, want pop2 push1",
			pop,
			push,
			known,
		)
	}
	if pop, push, known := stackEffect(ir.IRInstr{Kind: ir.IRAtomicStorePtr}); !known ||
		pop != 3 ||
		push != 1 {
		t.Fatalf(
			"IRAtomicStorePtr stack effect pop=%d push=%d known=%v, want pop3 push1",
			pop,
			push,
			known,
		)
	}
	if pop, push, known := stackEffect(ir.IRInstr{Kind: ir.IRAtomicExchangePtr}); !known ||
		pop != 3 ||
		push != 1 {
		t.Fatalf(
			"IRAtomicExchangePtr stack effect pop=%d push=%d known=%v, want pop3 push1",
			pop,
			push,
			known,
		)
	}
	if pop, push, known := stackEffect(ir.IRInstr{Kind: ir.IRAtomicFetchAddPtr}); !known ||
		pop != 3 ||
		push != 1 {
		t.Fatalf(
			"IRAtomicFetchAddPtr stack effect pop=%d push=%d known=%v, want pop3 push1",
			pop,
			push,
			known,
		)
	}
	if pop, push, known := stackEffect(ir.IRInstr{Kind: ir.IRAtomicFetchSubPtr}); !known ||
		pop != 3 ||
		push != 1 {
		t.Fatalf(
			"IRAtomicFetchSubPtr stack effect pop=%d push=%d known=%v, want pop3 push1",
			pop,
			push,
			known,
		)
	}
	if pop, push, known := stackEffect(ir.IRInstr{Kind: ir.IRAtomicFetchAndPtr}); !known ||
		pop != 3 ||
		push != 1 {
		t.Fatalf(
			"IRAtomicFetchAndPtr stack effect pop=%d push=%d known=%v, want pop3 push1",
			pop,
			push,
			known,
		)
	}
	if pop, push, known := stackEffect(ir.IRInstr{Kind: ir.IRAtomicFetchOrPtr}); !known ||
		pop != 3 ||
		push != 1 {
		t.Fatalf(
			"IRAtomicFetchOrPtr stack effect pop=%d push=%d known=%v, want pop3 push1",
			pop,
			push,
			known,
		)
	}
	if pop, push, known := stackEffect(ir.IRInstr{Kind: ir.IRAtomicFetchXorPtr}); !known ||
		pop != 3 ||
		push != 1 {
		t.Fatalf(
			"IRAtomicFetchXorPtr stack effect pop=%d push=%d known=%v, want pop3 push1",
			pop,
			push,
			known,
		)
	}
	if pop, push, known := stackEffect(ir.IRInstr{Kind: ir.IRAtomicCompareExchangePtr}); !known ||
		pop != 4 ||
		push != 1 {
		t.Fatalf(
			"IRAtomicCompareExchangePtr stack effect pop=%d push=%d known=%v, want pop4 push1",
			pop,
			push,
			known,
		)
	}
	if pop, push, known := stackEffect(ir.IRInstr{Kind: ir.IRAtomicFenceSeqCst}); !known ||
		pop != 0 ||
		push != 0 {
		t.Fatalf(
			"IRAtomicFenceSeqCst stack effect pop=%d push=%d known=%v, want pop0 push0",
			pop,
			push,
			known,
		)
	}
	for _, kind := range []ir.IRInstrKind{
		ir.IRAtomicFenceRelaxed,
		ir.IRAtomicFenceAcquire,
		ir.IRAtomicFenceRelease,
		ir.IRAtomicFenceAcqRel,
	} {
		if pop, push, known := stackEffect(ir.IRInstr{Kind: kind}); !known ||
			pop != 0 ||
			push != 0 {
			t.Fatalf(
				"%v stack effect pop=%d push=%d known=%v, want pop0 push0",
				kind,
				pop,
				push,
				known,
			)
		}
	}
	if pop, push, known := stackEffect(ir.IRInstr{Kind: ir.IRAtomicLoadI32}); !known ||
		pop != 2 ||
		push != 1 {
		t.Fatalf(
			"IRAtomicLoadI32 stack effect pop=%d push=%d known=%v, want pop2 push1",
			pop,
			push,
			known,
		)
	}
	for _, kind := range []ir.IRInstrKind{
		ir.IRAtomicStoreI32,
		ir.IRAtomicExchangeI32,
		ir.IRAtomicFetchAddI32,
		ir.IRAtomicFetchSubI32,
		ir.IRAtomicFetchAndI32,
		ir.IRAtomicFetchOrI32,
		ir.IRAtomicFetchXorI32,
	} {
		if pop, push, known := stackEffect(ir.IRInstr{Kind: kind}); !known ||
			pop != 3 ||
			push != 1 {
			t.Fatalf(
				"%v stack effect pop=%d push=%d known=%v, want pop3 push1",
				kind,
				pop,
				push,
				known,
			)
		}
	}
	if pop, push, known := stackEffect(ir.IRInstr{Kind: ir.IRAtomicCompareExchangeI32}); !known ||
		pop != 4 ||
		push != 1 {
		t.Fatalf(
			"IRAtomicCompareExchangeI32 stack effect pop=%d push=%d known=%v, want pop4 push1",
			pop,
			push,
			known,
		)
	}
	if pop, push, known := stackEffect(ir.IRInstr{Kind: ir.IRAtomicLoadI64}); !known ||
		pop != 2 ||
		push != 1 {
		t.Fatalf(
			"IRAtomicLoadI64 stack effect pop=%d push=%d known=%v, want pop2 push1",
			pop,
			push,
			known,
		)
	}
	for _, kind := range []ir.IRInstrKind{
		ir.IRAtomicStoreI64,
		ir.IRAtomicExchangeI64,
		ir.IRAtomicFetchAddI64,
		ir.IRAtomicFetchSubI64,
		ir.IRAtomicFetchAndI64,
		ir.IRAtomicFetchOrI64,
		ir.IRAtomicFetchXorI64,
	} {
		if pop, push, known := stackEffect(ir.IRInstr{Kind: kind}); !known ||
			pop != 3 ||
			push != 1 {
			t.Fatalf(
				"%v stack effect pop=%d push=%d known=%v, want pop3 push1",
				kind,
				pop,
				push,
				known,
			)
		}
	}
	if pop, push, known := stackEffect(ir.IRInstr{Kind: ir.IRAtomicCompareExchangeI64}); !known ||
		pop != 4 ||
		push != 1 {
		t.Fatalf(
			"IRAtomicCompareExchangeI64 stack effect pop=%d push=%d known=%v, want pop4 push1",
			pop,
			push,
			known,
		)
	}
	for _, tc := range []struct {
		load ir.IRInstrKind
		cas  ir.IRInstrKind
		ops  []ir.IRInstrKind
	}{
		{
			load: ir.IRAtomicLoadI8,
			cas:  ir.IRAtomicCompareExchangeI8,
			ops: []ir.IRInstrKind{
				ir.IRAtomicStoreI8,
				ir.IRAtomicExchangeI8,
				ir.IRAtomicFetchAddI8,
				ir.IRAtomicFetchSubI8,
				ir.IRAtomicFetchAndI8,
				ir.IRAtomicFetchOrI8,
				ir.IRAtomicFetchXorI8,
			},
		},
		{
			load: ir.IRAtomicLoadI16,
			cas:  ir.IRAtomicCompareExchangeI16,
			ops: []ir.IRInstrKind{
				ir.IRAtomicStoreI16,
				ir.IRAtomicExchangeI16,
				ir.IRAtomicFetchAddI16,
				ir.IRAtomicFetchSubI16,
				ir.IRAtomicFetchAndI16,
				ir.IRAtomicFetchOrI16,
				ir.IRAtomicFetchXorI16,
			},
		},
	} {
		if pop, push, known := stackEffect(ir.IRInstr{Kind: tc.load}); !known ||
			pop != 2 ||
			push != 1 {
			t.Fatalf(
				"%v stack effect pop=%d push=%d known=%v, want pop2 push1",
				tc.load,
				pop,
				push,
				known,
			)
		}
		for _, kind := range tc.ops {
			if pop, push, known := stackEffect(ir.IRInstr{Kind: kind}); !known ||
				pop != 3 ||
				push != 1 {
				t.Fatalf(
					"%v stack effect pop=%d push=%d known=%v, want pop3 push1",
					kind,
					pop,
					push,
					known,
				)
			}
		}
		if pop, push, known := stackEffect(ir.IRInstr{Kind: tc.cas}); !known ||
			pop != 4 ||
			push != 1 {
			t.Fatalf(
				"%v stack effect pop=%d push=%d known=%v, want pop4 push1",
				tc.cas,
				pop,
				push,
				known,
			)
		}
	}
}

func TestBudgetChargeModelIsExplicit(t *testing.T) {
	charged := map[ir.IRInstrKind]int32{
		ir.IRRawLoad:                  1,
		ir.IRRawStore:                 1,
		ir.IRDeviceOperation:          1,
		ir.IRRawCopy:                  1,
		ir.IRZeroize:                  1,
		ir.IRWrite:                    1,
		ir.IRCall:                     1,
		ir.IRAllocBytes:               1,
		ir.IRScopedBufferAlloc:        1,
		ir.IRMakeSliceU8:              1,
		ir.IRMakeSliceU16:             1,
		ir.IRMakeSliceI32:             1,
		ir.IRCollectionMakeV1:         1,
		ir.IRStackSliceU8:             1,
		ir.IRStackSliceU16:            1,
		ir.IRStackSliceI32:            1,
		ir.IRRegionEnter:              1,
		ir.IRRegionMakeSliceU8:        1,
		ir.IRRegionMakeSliceU16:       1,
		ir.IRRegionMakeSliceI32:       1,
		ir.IRRegionReset:              1,
		ir.IRRawSliceFromParts:        1,
		ir.IRSliceWindow:              1,
		ir.IRSlicePrefix:              1,
		ir.IRSliceSuffix:              1,
		ir.IRIndexLoadI32:             1,
		ir.IRIndexLoadI32Unchecked:    1,
		ir.IRIndexStoreI32:            1,
		ir.IRIndexLoadU8:              1,
		ir.IRIndexLoadU8Unchecked:     1,
		ir.IRIndexStoreU8:             1,
		ir.IRIndexLoadU16:             1,
		ir.IRIndexLoadU16Unchecked:    1,
		ir.IRIndexStoreU16:            1,
		ir.IRCollectionLoadV1:         1,
		ir.IRCollectionTakeV1:         1,
		ir.IRCollectionPutV1:          1,
		ir.IRCollectionSwap:           1,
		ir.IRCollectionTransfer:       1,
		ir.IRCollectionDropPrefix:     1,
		ir.IRCollectionSlotLive:       1,
		ir.IRIslandNew:                1,
		ir.IRIslandMakeSliceU8:        1,
		ir.IRIslandMakeSliceU16:       1,
		ir.IRIslandMakeSliceI32:       1,
		ir.IRIslandReset:              1,
		ir.IRCapIO:                    1,
		ir.IRCapMem:                   1,
		ir.IRMemReadI32:               1,
		ir.IRMemWriteI32:              1,
		ir.IRMemReadU8:                1,
		ir.IRMemWriteU8:               1,
		ir.IRMemReadPtr:               1,
		ir.IRMemWritePtr:              1,
		ir.IRMemWriteArchPtr:          1,
		ir.IRMemReadI32Offset:         1,
		ir.IRMemWriteI32Offset:        1,
		ir.IRMemReadU8Offset:          1,
		ir.IRMemWriteU8Offset:         1,
		ir.IRMemReadPtrOffset:         1,
		ir.IRMemWritePtrOffset:        1,
		ir.IRMemWriteArchPtrOffset:    1,
		ir.IRPtrAdd:                   1,
		ir.IRMmioReadI32:              1,
		ir.IRMmioWriteI32:             1,
		ir.IRSymAddr:                  1,
		ir.IRCtxSwitch:                1,
		ir.IRShadowStackToken:         1,
		ir.IRAtomicLoadPtr:            1,
		ir.IRAtomicStorePtr:           1,
		ir.IRAtomicExchangePtr:        1,
		ir.IRAtomicFetchAddPtr:        1,
		ir.IRAtomicFetchSubPtr:        1,
		ir.IRAtomicFetchAndPtr:        1,
		ir.IRAtomicFetchOrPtr:         1,
		ir.IRAtomicFetchXorPtr:        1,
		ir.IRAtomicCompareExchangePtr: 1,
		ir.IRAtomicFenceSeqCst:        1,
		ir.IRAtomicFenceRelaxed:       1,
		ir.IRAtomicFenceAcquire:       1,
		ir.IRAtomicFenceRelease:       1,
		ir.IRAtomicFenceAcqRel:        1,
		// The generated memory runtime entry pays for the process binding it
		// materializes, exactly like the ordinary calls around it.
		ir.IRMemoryV2Init:             1,
		ir.IRMemoryV2ProcessBinding:   1,
		ir.IRAtomicLoadI32:            1,
		ir.IRAtomicStoreI32:           1,
		ir.IRAtomicExchangeI32:        1,
		ir.IRAtomicCompareExchangeI32: 1,
		ir.IRAtomicFetchAddI32:        1,
		ir.IRAtomicFetchSubI32:        1,
		ir.IRAtomicFetchAndI32:        1,
		ir.IRAtomicFetchOrI32:         1,
		ir.IRAtomicFetchXorI32:        1,
		ir.IRAtomicLoadI64:            1,
		ir.IRAtomicStoreI64:           1,
		ir.IRAtomicExchangeI64:        1,
		ir.IRAtomicCompareExchangeI64: 1,
		ir.IRAtomicFetchAddI64:        1,
		ir.IRAtomicFetchSubI64:        1,
		ir.IRAtomicFetchAndI64:        1,
		ir.IRAtomicFetchOrI64:         1,
		ir.IRAtomicFetchXorI64:        1,
		ir.IRAtomicLoadI8:             1,
		ir.IRAtomicStoreI8:            1,
		ir.IRAtomicExchangeI8:         1,
		ir.IRAtomicCompareExchangeI8:  1,
		ir.IRAtomicFetchAddI8:         1,
		ir.IRAtomicFetchSubI8:         1,
		ir.IRAtomicFetchAndI8:         1,
		ir.IRAtomicFetchOrI8:          1,
		ir.IRAtomicFetchXorI8:         1,
		ir.IRAtomicLoadI16:            1,
		ir.IRAtomicStoreI16:           1,
		ir.IRAtomicExchangeI16:        1,
		ir.IRAtomicCompareExchangeI16: 1,
		ir.IRAtomicFetchAddI16:        1,
		ir.IRAtomicFetchSubI16:        1,
		ir.IRAtomicFetchAndI16:        1,
		ir.IRAtomicFetchOrI16:         1,
		ir.IRAtomicFetchXorI16:        1,
		ir.IRMemoryRawAllocateV1:      1,
	}
	for kind, want := range charged {
		got, ok := budgetChargeForInstr(kind)
		if !ok {
			t.Fatalf("kind %v missing from budget charge model", kind)
		}
		if got != want {
			t.Fatalf("kind %v cost = %d, want %d", kind, got, want)
		}
	}

	uncharged := []ir.IRInstrKind{
		ir.IRScalar,
		ir.IRColumnVectorPrefix,
		ir.IRVectorBinary,
		ir.IRStrLit,
		ir.IRConstI32,
		ir.IRLoadLocal,
		ir.IRStoreLocal,
		ir.IRLoadGlobal,
		ir.IRStoreGlobal,
		ir.IRAddI32,
		ir.IRSubI32,
		ir.IRNegI32,
		ir.IRCmpEqI32,
		ir.IRCmpEqI64,
		ir.IRTestBitI64,
		ir.IRConstI64,
		ir.IRConstU32,
		ir.IRAddI64,
		ir.IRSubI64,
		ir.IRNegI64,
		ir.IRMulI64,
		ir.IRDivI64,
		ir.IRModI64,
		ir.IRCmpLtI64,
		ir.IRCmpGtI64,
		ir.IRCmpGeI64,
		ir.IRCmpLeI64,
		ir.IRCmpNeI64,
		ir.IRAddU32,
		ir.IRSubU32,
		ir.IRMulU32,
		ir.IRDivU32,
		ir.IRModU32,
		ir.IRCmpEqU32,
		ir.IRCmpLtU32,
		ir.IRCmpGtU32,
		ir.IRCmpGeU32,
		ir.IRCmpLeU32,
		ir.IRCmpNeU32,
		ir.IRI64FromI32,
		ir.IRI64FromU32,
		ir.IRI32FromI64Optional,
		ir.IRI32FromU32Optional,
		ir.IRU32FromI32Optional,
		ir.IRU32FromI64Optional,
		ir.IRCmpLtI32,
		ir.IRMulI32,
		ir.IRDivI32,
		ir.IRModI32,
		ir.IRCmpGtI32,
		ir.IRCmpGeI32,
		ir.IRCmpLeI32,
		ir.IRCmpNeI32,
		ir.IRLabel,
		ir.IRJmp,
		ir.IRJmpIfZero,
		ir.IRReturn,
		ir.IRTrap,
		ir.IRInlineAssembly,
		ir.IRIslandFree,
		ir.IRDropOwned,
		ir.IRReleaseAllocation,
		ir.IRScopedBufferDrop,
		ir.IRLocalAddr,
		ir.IRMemoryRawAllocatorV1,
		ir.IRMemoryRawAllocatorDropV1,
		ir.IRMemoryRawBorrowV1,
		ir.IRMemorySliceU8BorrowV1,
		ir.IRMemoryRawFreeV1,
		ir.IRMemoryRawFreeErrorV1,
		ir.IRMemoryRawDropV1,
	}
	classified := make(map[ir.IRInstrKind]string, len(charged)+len(uncharged))
	for kind := range charged {
		classified[kind] = "charged"
	}
	for _, kind := range uncharged {
		if previous, exists := classified[kind]; exists {
			t.Fatalf("kind %d classified as both %s and uncharged", kind, previous)
		}
		classified[kind] = "uncharged"
		if got, ok := budgetChargeForInstr(kind); ok {
			t.Fatalf("kind %v unexpectedly charged with cost %d", kind, got)
		}
	}
	for kind := ir.IRWrite; kind < ir.IRInstrKindCount; kind++ {
		if _, ok := classified[kind]; !ok {
			t.Fatalf("missing budget charge classification for IR kind %d", kind)
		}
	}
}

func TestVerifyCollectionInstructionV1(t *testing.T) {
	ownedLayout := ir.IRInstr{
		ArgSlots:                2,
		CollectionStride:        32,
		CollectionSlotOffsets:   []uint32{0, 8},
		CollectionValueOffsets:  []uint32{0},
		CollectionTokenOffsets:  []uint32{16},
		CollectionLiveOffsets:   []uint32{24},
		CollectionTokenLocals:   []int{2},
		CollectionValueLocals:   []int{0, 1},
		CollectionAddressLocal:  3,
		MemoryDomainLocal:       4,
		AllocatorAuthorityLocal: 5,
		RequiresMemDomain:       true,
	}
	tests := []struct {
		name  string
		instr ir.IRInstr
		want  string
	}{
		{
			name: "make_stride",
			instr: ir.IRInstr{
				Kind: ir.IRCollectionMakeV1, CollectionStride: 4,
			},
			want: "invalid collection element stride",
		},
		{
			name: "take_token_local",
			instr: func() ir.IRInstr {
				instr := ownedLayout
				instr.Kind = ir.IRCollectionTakeV1
				instr.CollectionTokenLocals = []int{6}
				return instr
			}(),
			want: "collection take token local is out of range",
		},
		{
			name: "put_authority",
			instr: func() ir.IRInstr {
				instr := ownedLayout
				instr.Kind = ir.IRCollectionPutV1
				instr.RequiresMemDomain = false
				return instr
			}(),
			want: "collection put lacks Memory authority",
		},
		{
			name: "slot_live_layout",
			instr: func() ir.IRInstr {
				instr := ownedLayout
				instr.Kind = ir.IRCollectionSlotLive
				instr.CollectionLiveOffsets = nil
				return instr
			}(),
			want: "slot live check requires a flat heap-owned record",
		},
		{
			name: "slot_live_authority",
			instr: func() ir.IRInstr {
				instr := ownedLayout
				instr.Kind = ir.IRCollectionSlotLive
				return instr
			}(),
			want: "slot live check lacks Memory authority",
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			err := verifyCollectionInstructionV1(
				ir.IRFunc{
					Name: "bad_collection", LocalSlots: 6,
					Instrs: []ir.IRInstr{test.instr},
				},
				0,
				&test.instr,
			)
			if err == nil || !strings.Contains(err.Error(), test.want) {
				t.Fatalf("verify = %v, want %q", err, test.want)
			}
		})
	}
}

func TestVerifyFuncRejectsMissingBudgetGuardBeforeIndexedAccess(t *testing.T) {
	fn := ir.IRFunc{
		Name:        "bad_index_budget_guard",
		LocalSlots:  1,
		ReturnSlots: 1,
		Policy: ir.IRPolicy{
			HasBudget:   true,
			Budget:      1,
			BudgetLocal: 0,
			FailLabel:   1,
		},
		Instrs: []ir.IRInstr{
			{Kind: ir.IRConstI32, Imm: 1},
			{Kind: ir.IRStoreLocal, Local: 0},
			{Kind: ir.IRConstI32, Imm: 100},
			{Kind: ir.IRConstI32, Imm: 4},
			{Kind: ir.IRConstI32, Imm: 0},
			{Kind: ir.IRIndexLoadI32},
			{Kind: ir.IRReturn},
			{Kind: ir.IRLabel, Label: 1},
			{Kind: ir.IRConstI32, Imm: 0},
			{Kind: ir.IRReturn},
		},
	}
	err := VerifyFunc(fn)
	if err == nil {
		t.Fatalf("expected verifier error")
	}
	if !strings.Contains(err.Error(), "missing budget guard") {
		t.Fatalf("error = %v", err)
	}
}

func TestVerifyFuncRejectsMalformedConsentGuardShape(t *testing.T) {
	fn := ir.IRFunc{
		Name:        "bad_consent_guard",
		ParamSlots:  4,
		LocalSlots:  5,
		ReturnSlots: 1,
		Policy: ir.IRPolicy{
			HasConsent:   true,
			ConsentLocal: 0,
			FailLabel:    1,
		},
		Instrs: []ir.IRInstr{
			{Kind: ir.IRLoadLocal, Local: 0},
			{Kind: ir.IRConstI32, Imm: 0},
			{Kind: ir.IRCmpNeI32},
			{Kind: ir.IRJmpIfZero, Label: 1},
			{Kind: ir.IRConstI32, Imm: 1},
			{Kind: ir.IRReturn},
			{Kind: ir.IRLabel, Label: 1},
			{Kind: ir.IRLoadLocal, Local: 4},
			{Kind: ir.IRCall, Name: runtimeabi.ScalarTrapSymbolV1, ArgSlots: 1, RetSlots: 0},
			{Kind: ir.IRJmp, Label: 1},
		},
	}
	err := VerifyFunc(fn)
	if err == nil {
		t.Fatalf("expected verifier error")
	}
	if !strings.Contains(err.Error(), "malformed consent guard") {
		t.Fatalf("error = %v", err)
	}
}

func TestVerifyFuncRejectsUnreachableUnknownInstructionKind(t *testing.T) {
	fn := ir.IRFunc{
		Name: "bad_unreachable_kind",
		Instrs: []ir.IRInstr{
			{Kind: ir.IRJmp, Label: 1},
			{Kind: ir.IRInstrKind(999)},
			{Kind: ir.IRLabel, Label: 1},
			{Kind: ir.IRReturn},
		},
	}
	err := VerifyFunc(fn)
	if err == nil {
		t.Fatalf("expected verifier error")
	}
	if !strings.Contains(err.Error(), "instr 1: unknown instruction kind 999") {
		t.Fatalf("error = %v", err)
	}
}

func TestVerifyFuncRejectsUnreachableLinearStackUnderflow(t *testing.T) {
	fn := ir.IRFunc{
		Name: "bad_unreachable_stack",
		Instrs: []ir.IRInstr{
			{Kind: ir.IRJmp, Label: 1},
			{Kind: ir.IRAddI32},
			{Kind: ir.IRLabel, Label: 1},
			{Kind: ir.IRReturn},
		},
	}
	err := VerifyFunc(fn)
	if err == nil {
		t.Fatalf("expected verifier error")
	}
	if !strings.Contains(err.Error(), "linear stack underflow") {
		t.Fatalf("error = %v", err)
	}
}

func TestVerifyFuncRejectsDuplicateBranchLabelsWithStableDiagnostic(t *testing.T) {
	pos := frontend.Position{File: "duplicate_label.t4", Line: 4, Col: 9}
	fn := ir.IRFunc{
		Name: "bad_duplicate_label",
		Instrs: []ir.IRInstr{
			{Kind: ir.IRLabel, Label: 1},
			{Kind: ir.IRLabel, Label: 1, Pos: pos},
			{Kind: ir.IRReturn},
		},
	}
	err := VerifyFunc(fn)
	if err == nil {
		t.Fatalf("expected duplicate label verifier error")
	}
	if !strings.Contains(err.Error(), "duplicate label 1") {
		t.Fatalf("error = %v", err)
	}
	diag, ok := frontend.DiagnosticForError(err)
	if !ok {
		t.Fatalf("expected diagnostic error, got %T", err)
	}
	if diag.Code != DiagnosticCodeIRVerifier || diag.File != "duplicate_label.t4" ||
		diag.Line != 4 ||
		diag.Column != 9 ||
		diag.Hint == "" {
		t.Fatalf("diagnostic = %#v", diag)
	}
}

func TestVerifyProgramAcceptsRepresentativeLoweringFamilies(t *testing.T) {
	tests := []struct {
		name string
		src  string
	}{
		{
			name: "typed_errors",
			src: `
enum E:
    case bad

func fail(flag: Bool) -> Int throws E:
    if flag:
        return 7
    throw E.bad

func caller(flag: Bool) -> Int throws E:
    return try fail(flag)

func main() -> Int:
    return 0
`,
		},
		{
			name: "tasks",
			src: `
func worker() -> Int:
    return 3

func main() -> Int
uses runtime:
    let task: task.i32 = core.task_spawn_i32("worker")
    return core.task_join_i32(task)
`,
		},
		{
			name: "actors",
			src: `
func worker() -> Int:
    return 0

func main() -> Int
uses actors:
    let peer: actor = core.spawn("worker")
    let _: Int = core.send(peer, 1)
    return 0
`,
		},
		{
			name: "unsafe_budget_guards",
			src: `
func main() -> Int
uses alloc, budget, capability, mem
budget(32):
    unsafe:
        let mem: cap.mem = core.cap_mem()
        let p: ptr = core.__alloc_bytes_internal(4)
        let _: Int = core.store_i32(p, 9, mem)
        return core.load_i32(p, mem)
    return 0
`,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			prog, err := frontend.Parse([]byte(tt.src))
			if err != nil {
				t.Fatalf("Parse: %v", err)
			}
			checked, err := semantics.Check(prog)
			if err != nil {
				t.Fatalf("Check: %v", err)
			}
			irProg, err := lowerTestProgram(checked)
			if err != nil {
				t.Fatalf("Lower: %v", err)
			}
			if err := VerifyProgram(irProg); err != nil {
				t.Fatalf("VerifyProgram: %v", err)
			}
		})
	}
}
