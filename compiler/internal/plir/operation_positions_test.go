package plir

import (
	"fmt"
	"maps"
	"strings"
	"testing"

	"tetra_language/compiler/internal/releasecontract"
	"tetra_language/compiler/internal/semantics"
	"tetra_language/compiler/internal/semantics/model"
)

// The verifiers below walk the operations of a function by position. Each
// test puts two plain operations before the one under check, so a walk that
// reads a neighbour instead either misses a violation or reports a plain
// operation.

func plainOperationsBeforeV1(last ...Operation) []Operation {
	ops := []Operation{{ID: "first", Kind: OpAssign}, {ID: "second", Kind: OpAssign}}
	return append(ops, last...)
}

type operationRejectionV1 struct {
	last Operation
	want string
}

func checkOperationRejectionsV1(
	t *testing.T, verify func(last Operation) error, rows []operationRejectionV1,
) {
	t.Helper()
	for _, row := range rows {
		err := verify(row.last)
		if err == nil || err.Error() != "plir verifier: "+row.want {
			t.Fatalf("operation %q: error = %v, want %q", row.last.ID, err, row.want)
		}
	}
}

func TestGuardedConsumeCallArgOriginsCheckTheLastOperation(t *testing.T) {
	verify := func(last Operation) error {
		return verifyGuardedConsumeCallArgOriginsV2(&Program{Funcs: []Function{
			{Name: "callee", Summary: &FunctionSummary{ParamTypes: []string{"i32"}}},
			{Name: "caller", Ops: plainOperationsBeforeV1(last)},
		}})
	}
	call := Operation{
		ID: "call", Kind: OpCall, CallDispatch: CallDispatchDirect, CallTarget: "callee",
		CallArgDirectLocalsV2: []string{"value"},
	}
	if err := verify(call); err != nil {
		t.Fatalf("a direct call with one named argument: %v", err)
	}
	absent, indirect, dotted := call, call, call
	absent.CallTarget = "absent"
	indirect.CallDispatch = CallDispatchIndirect
	dotted.CallArgDirectLocalsV2 = []string{"value.field"}
	const arity = `caller call "call" guarded argument origins have wrong target or arity`
	checkOperationRejectionsV1(t, verify, []operationRejectionV1{
		{Operation{ID: "call", Kind: OpCall, GuardedCallExplicitV2: true},
			`caller explicit guarded call "call" lacks source arguments`},
		{absent, arity},
		{indirect, arity},
		{dotted, `caller call "call" malformed direct argument name`},
	})
}

func TestVerifyFunctionChecksTheLastOperation(t *testing.T) {
	summary, err := FunctionSummaryFromFuncSig("callback", semantics.FuncSig{
		ReturnType:          "i32",
		ReturnRegionParam:   semantics.SummaryParamNone,
		ReturnResourceParam: semantics.SummaryParamNone,
	})
	if err != nil {
		t.Fatalf("FunctionSummaryFromFuncSig: %v", err)
	}
	err = VerifyFunction(Function{
		Name:    "callback",
		Summary: summary,
		Values:  []Value{{ID: "result", Kind: ValueLocal, Type: "[]u8"}},
		Ops: plainOperationsBeforeV1(Operation{
			ID: "call.dynamic", Kind: OpCall, CallDispatch: CallDispatchIndirect,
			Outputs: []string{"result"},
		}),
	})
	if err == nil ||
		!strings.Contains(err.Error(), "without authenticated function-type release ABI") {
		t.Fatalf("VerifyFunction error = %v, want indirect return rejection", err)
	}
}

func TestRuntimeCallbackTransfersCheckTheLastOperation(t *testing.T) {
	verify := func(last Operation) error {
		return verifyRuntimeCallbackTransfersV12(
			Function{Name: "caller", Ops: plainOperationsBeforeV1(last)}, nil,
		)
	}
	direct := Operation{
		ID: "call", Kind: OpCall, CallDispatch: CallDispatchDirect,
		ReleaseUses: []ReleaseUseV1{{Role: ReleaseUseConsume}},
	}
	if err := verify(direct); err != nil {
		t.Fatalf("a direct consume call: %v", err)
	}
	indirect := direct
	indirect.CallDispatch = CallDispatchIndirect
	checkOperationRejectionsV1(t, verify, []operationRejectionV1{
		{indirect, `caller indirect consume "call" lacks runtime callback proof`},
	})
}

func deferredExitSnapshotFunctionV1(stage, exit Operation, storage Value) Function {
	return Function{
		Name:   "exits",
		Values: []Value{{ID: "local:other", Kind: ValueLocal, Type: "i32"}, storage},
		Ops:    plainOperationsBeforeV1(stage, exit),
	}
}

func TestDeferredExitSnapshotsReadTheirOwnOperations(t *testing.T) {
	const slot = "local:$deferred_exit_v2_0"
	stage := Operation{
		ID: "stage", Kind: OpAssign, Note: deferredExitSnapshotPrefixV2 + string(OpReturn),
		Inputs: []string{"local:other"}, Outputs: []string{slot},
	}
	exit := Operation{ID: "exit", Kind: OpReturn, Inputs: []string{slot}}
	storage := Value{
		ID: slot, Kind: ValueLocal, Type: "i32", Lifetime: Lifetime{Birth: "stage", Owner: slot},
	}
	if err := verifyDeferredReleaseExitSnapshotsV2(
		deferredExitSnapshotFunctionV1(stage, exit, storage),
	); err != nil {
		t.Fatalf("one snapshot read by one return: %v", err)
	}

	twoInputs, text, thrown := stage, storage, exit
	twoInputs.Inputs = []string{"local:other", "local:other"}
	text.Type = "String"
	thrown.Kind = OpThrow
	for _, row := range []struct {
		fn   Function
		want string
	}{
		{deferredExitSnapshotFunctionV1(twoInputs, exit, storage), "invalid deferred exit snapshot"},
		{deferredExitSnapshotFunctionV1(stage, exit, text),
			"deferred exit snapshot lacks scalar storage"},
		{deferredExitSnapshotFunctionV1(stage, thrown, storage), "orphan deferred exit snapshot"},
	} {
		err := verifyDeferredReleaseExitSnapshotsV2(row.fn)
		if err == nil || err.Error() != "plir verifier: exits "+row.want {
			t.Fatalf("error = %v, want %q", err, row.want)
		}
	}
}

func TestDeferredReleaseReplayIsFoundOnTheLastOperation(t *testing.T) {
	plain := Function{Ops: plainOperationsBeforeV1(Operation{ID: "third", Kind: OpAssign})}
	if hasDeferredReleaseReplayV2(plain) {
		t.Fatal("plain operations replay a deferred release")
	}
	replay := Function{Ops: plainOperationsBeforeV1(
		Operation{ID: "third", Kind: OpAssign, DeferredReleaseReplayV2: true},
	)}
	if !hasDeferredReleaseReplayV2(replay) {
		t.Fatal("the replay on the last operation is missed")
	}
}

func TestConsumeArgTemporaryCallsCheckTheLastOperation(t *testing.T) {
	const temporary = "$consume_arg_v2_0"
	verify := func(last Operation) error {
		return verifyConsumeArgTemporaryCallsV2(&Program{Funcs: []Function{
			{Name: "callee", Summary: &FunctionSummary{
				ParamTypes: []string{"Box"}, ParamOwnership: []string{"consume"},
			}},
			{
				Name: "caller",
				Values: []Value{
					{ID: "local:" + temporary, Kind: ValueLocal, Type: "Box"},
					{ID: "local:$consume_arg_v2_1", Kind: ValueLocal, Type: "Other"},
				},
				Ops: plainOperationsBeforeV1(last),
			},
		}})
	}
	call := Operation{
		ID: "call", Kind: OpCall, CallDispatch: CallDispatchDirect, CallTarget: "callee",
		Inputs: []string{"local:" + temporary}, ConsumeArgTemporariesV2: []string{temporary},
	}
	if err := verify(call); err != nil {
		t.Fatalf("a direct call that consumes one temporary: %v", err)
	}
	absent, unnamed, otherType, none := call, call, call, call
	absent.CallTarget = "absent"
	unnamed.ConsumeArgTemporariesV2 = []string{"plain"}
	otherType.Inputs = []string{"local:$consume_arg_v2_1"}
	otherType.ConsumeArgTemporariesV2 = []string{"$consume_arg_v2_1"}
	none.ConsumeArgTemporariesV2 = []string{""}
	checkOperationRejectionsV1(t, verify, []operationRejectionV1{
		{absent, "caller invalid consume argument temporary call"},
		{unnamed, "caller invalid consume argument temporary input"},
		{otherType, "caller consume argument temporary type mismatch"},
		{none, "caller consume argument temporary call has no owners"},
	})
}

func TestSendTypedOwnedOperationsCheckTheLastOperation(t *testing.T) {
	descriptor := releasecontract.ReleaseDescriptorV1{ID: "descriptor"}
	descriptor.Layout.Kind = releasecontract.ReleaseLayoutEnum
	verify := func(last Operation) error {
		return verifySendTypedOwnedOperationsV2(&Program{
			ReleaseDescriptorPool: ReleaseDescriptorPoolV1{
				Descriptors: []releasecontract.ReleaseDescriptorV1{descriptor},
			},
			Funcs: []Function{{
				Name:   "receiver",
				Values: []Value{{ID: "local:message", Kind: ValueLocal, Type: "Message"}},
				Ops:    plainOperationsBeforeV1(last),
			}},
		})
	}
	birth := func(kind string) Operation {
		return Operation{
			ID: "receive", Kind: OpCall, CallDispatch: CallDispatchDirect,
			CallTarget: "core.recv_typed", Outputs: []string{"local:message"},
			ReleaseUses: []ReleaseUseV1{{Role: ReleaseUseProduce, DescriptorID: "descriptor"}},
			SendTypedOwnedV2: &SendTypedOwnedOperationV2{
				ExplicitV2: true,
				Fact: model.SendTypedOwnedV2{
					Kind: kind, TypeName: "Message", DescriptorID: "descriptor",
				},
			},
		}
	}
	if err := verify(birth("recv_typed owned birth")); err != nil {
		t.Fatalf("one typed mailbox birth: %v", err)
	}
	checkOperationRejectionsV1(t, verify, []operationRejectionV1{
		{birth("unknown"), "receiver invalid explicit-v2 process-root typed mailbox proof"},
	})
}

func TestHeapStructCatchResultsCheckTheLastOperation(t *testing.T) {
	verify := func(last Operation) error {
		return verifyHeapStructCatchResultsV4(
			&Program{}, Function{Name: "catcher", Ops: plainOperationsBeforeV1(last)}, nil,
		)
	}
	if err := verify(Operation{ID: "third", Kind: OpAssign}); err != nil {
		t.Fatalf("plain operations: %v", err)
	}
	checkOperationRejectionsV1(t, verify, []operationRejectionV1{
		{Operation{ID: "result", Kind: OpHeapStructCatchResultV4},
			"catcher heap struct catch result lacks one exact result leaf birth"},
	})
}

func TestProgramReleaseContractsCheckUsesOfLateOperations(t *testing.T) {
	for _, row := range []struct {
		function string
		position int
	}{{"origin", 2}, {"main", 2}} {
		prog := releaseLifecycleProgram(t, straightLineIslandLifecycleSource)
		if err := VerifyProgram(prog); err != nil {
			t.Fatalf("the unchanged program: %v", err)
		}
		op := &prog.Funcs[findPLIRFunctionIndex(t, prog, row.function)].Ops[row.position]
		if len(op.ReleaseUses) == 0 {
			t.Fatalf("%s operation %s has no release uses", row.function, op.ID)
		}
		uses := append([]ReleaseUseV1(nil), op.ReleaseUses...)
		uses[len(uses)-1].GuardIDs = []string{"guard", "guard"}
		op.ReleaseUses = uses
		want := fmt.Sprintf(
			"plir verifier: %s operation %s duplicates release guard %q",
			row.function, op.ID, "guard",
		)
		if err := VerifyProgram(prog); err == nil || err.Error() != want {
			t.Fatalf("VerifyProgram error = %v, want %q", err, want)
		}
	}
}

func TestReleaseDataflowReadAliasesFollowTheLastOperation(t *testing.T) {
	fn := Function{
		ReleaseBindings: []ReleaseBindingV1{
			{ID: "binding", ValueID: "local:owner"},
			{ID: "other", ValueID: "local:other"},
		},
		Ops: plainOperationsBeforeV1(Operation{
			ID: "window", Kind: OpSliceWindow,
			Inputs: []string{"local:owner"}, Outputs: []string{"window", "local:named"},
		}),
	}
	got := releaseDataflowReadAliasesV1(fn, map[string]bool{"binding": true})
	want := map[string]bool{"local:owner": true, "view:window": true, "local:named": true}
	if !maps.Equal(got, want) {
		t.Fatalf("aliases = %v, want %v", got, want)
	}
	got = releaseDataflowReadAliasesV1(fn, map[string]bool{"other": true})
	if want = map[string]bool{"local:other": true}; !maps.Equal(got, want) {
		t.Fatalf("aliases of the unread binding = %v, want %v", got, want)
	}
}

func TestReleaseOptimizationInvalidationReadsTheLastOperation(t *testing.T) {
	facts := func() []Fact {
		return []Fact{
			{ID: "pure", Kind: FactPureCall},
			{ID: "kept", Kind: FactNoEscape},
			{ID: "quiet", Kind: FactNoMemWrite},
		}
	}
	function := func(name string, last Operation) Function {
		return Function{Name: name, Facts: facts(), Ops: plainOperationsBeforeV1(last)}
	}
	call := func(dispatch CallDispatch, target string) Operation {
		return Operation{ID: "call", Kind: OpCall, CallDispatch: dispatch, CallTarget: target}
	}
	prog := &Program{Funcs: []Function{
		function("plain", Operation{ID: "third", Kind: OpAssign}),
		function("calls_plain", call(CallDispatchDirect, "plain")),
		function("noted", Operation{ID: "call", Kind: OpCall, Note: "plain direct"}),
		function("releases", Operation{ID: "release", Kind: OpRelease}),
		function("indirect", call(CallDispatchIndirect, "")),
		function("external", call(CallDispatchExternal, "plain")),
		function("unknown", call(CallDispatchDirect, "absent")),
		function("calls_releases", call(CallDispatchDirect, "releases")),
		function("calls_calls_releases", call(CallDispatchDirect, "calls_releases")),
	}}
	propagateReleaseOptimizationInvalidation(prog)
	for index, fn := range prog.Funcs {
		want := "kept"
		if index < 3 {
			want = "pure kept quiet"
		}
		var ids []string
		for _, fact := range fn.Facts {
			ids = append(ids, fact.ID)
		}
		if got := strings.Join(ids, " "); got != want {
			t.Fatalf("%s facts = %q, want %q", fn.Name, got, want)
		}
	}
}
