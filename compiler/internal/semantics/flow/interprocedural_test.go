package flow

import (
	"reflect"
	"testing"

	"tetra_language/compiler/internal/frontend"
	"tetra_language/compiler/internal/semantics/model"
)

func TestInterproceduralDirectIdentity(t *testing.T) {
	result := mustComputeInterprocedural(t, []InterproceduralNode{{
		Name:     "pkg.identity",
		BodyKind: InterproceduralBodySource,
		Signature: funcSig(
			params("x"),
			ownership("borrow"),
			func(sig *model.FuncSig) {
				sig.ReturnOwnership = "borrow"
				sig.ReturnRegionParam = 0
			},
		),
	}})

	got := result.Signatures["pkg.identity"]
	if got.ReturnRegionParam != 0 {
		t.Fatalf("ReturnRegionParam = %d, want 0", got.ReturnRegionParam)
	}
}

func TestInterproceduralTwoHopBorrowReturn(t *testing.T) {
	result := mustComputeInterprocedural(t, []InterproceduralNode{
		{
			Name:     "pkg.top",
			BodyKind: InterproceduralBodySource,
			Signature: funcSig(
				params("x"),
				ownership("borrow"),
				func(sig *model.FuncSig) {
					sig.ReturnOwnership = "borrow"
				},
			),
			ReturnCalls: []InterproceduralCall{returnCall("pkg.mid", 0)},
		},
		{
			Name:     "pkg.mid",
			BodyKind: InterproceduralBodySource,
			Signature: funcSig(
				params("x"),
				ownership("borrow"),
				func(sig *model.FuncSig) {
					sig.ReturnOwnership = "borrow"
				},
			),
			ReturnCalls: []InterproceduralCall{returnCall("pkg.leaf", 0)},
		},
		{
			Name:     "pkg.leaf",
			BodyKind: InterproceduralBodySource,
			Signature: funcSig(
				params("x"),
				ownership("borrow"),
				func(sig *model.FuncSig) {
					sig.ReturnOwnership = "borrow"
					sig.ReturnRegionParam = 0
				},
			),
		},
	})

	got := result.Signatures["pkg.top"]
	if got.ReturnRegionParam != 0 {
		t.Fatalf("top ReturnRegionParam = %d, want 0", got.ReturnRegionParam)
	}
	if result.SourceChainDepth < 3 {
		t.Fatalf("SourceChainDepth = %d, want >= 3", result.SourceChainDepth)
	}
}

func TestInterproceduralTwoHopResourceReturn(t *testing.T) {
	result := mustComputeInterprocedural(t, []InterproceduralNode{
		{
			Name:                "pkg.topResource",
			BodyKind:            InterproceduralBodySource,
			NeedsReturnResource: true,
			Signature:           funcSig(params("h"), ownership("consume")),
			ReturnCalls: []InterproceduralCall{
				returnCall("pkg.midResource", 0),
			},
		},
		{
			Name:                "pkg.midResource",
			BodyKind:            InterproceduralBodySource,
			NeedsReturnResource: true,
			Signature:           funcSig(params("h"), ownership("consume")),
			ReturnCalls: []InterproceduralCall{
				returnCall("pkg.leafResource", 0),
			},
		},
		{
			Name:                "pkg.leafResource",
			BodyKind:            InterproceduralBodySource,
			NeedsReturnResource: true,
			Signature: funcSig(
				params("h"),
				ownership("consume"),
				func(sig *model.FuncSig) {
					sig.ReturnResourceParam = 0
					sig.ReturnResourceSummary = model.ReturnResourceSummary{
						"": {{ParamIndex: 0, ParamPath: "handle"}},
					}
				},
			),
		},
	})

	got := result.Signatures["pkg.topResource"]
	if got.ReturnResourceParam != 0 {
		t.Fatalf("top ReturnResourceParam = %d, want 0", got.ReturnResourceParam)
	}
	want := model.ReturnResourceSummary{"": {{ParamIndex: 0, ParamPath: "handle"}}}
	if !ReturnResourceSummariesEqual(got.ReturnResourceSummary, want) {
		t.Fatalf(
			"top ReturnResourceSummary = %#v, want %#v",
			got.ReturnResourceSummary,
			want,
		)
	}
}

func TestInterproceduralTwoHopReturnOwnerSummary(t *testing.T) {
	result := mustComputeInterprocedural(t, []InterproceduralNode{
		{
			Name:      "pkg.topOwner",
			BodyKind:  InterproceduralBodySource,
			Signature: funcSig(params("pair"), ownership("borrow"), returnBorrow()),
			ReturnCalls: []InterproceduralCall{
				returnCall("pkg.midOwner", 0),
			},
		},
		{
			Name:      "pkg.midOwner",
			BodyKind:  InterproceduralBodySource,
			Signature: funcSig(params("pair"), ownership("borrow"), returnBorrow()),
			ReturnCalls: []InterproceduralCall{
				returnCall("pkg.leafOwner", 0),
			},
		},
		{
			Name:     "pkg.leafOwner",
			BodyKind: InterproceduralBodySource,
			Signature: funcSig(
				params("pair"),
				ownership("borrow"),
				returnBorrow(),
				func(sig *model.FuncSig) {
					sig.ReturnOwnerSummary = model.ReturnResourceSummary{
						"left": {{ParamIndex: 0, ParamPath: "right"}},
					}
				},
			),
		},
	})
	want := model.ReturnResourceSummary{
		"left": {{ParamIndex: 0, ParamPath: "right"}},
	}
	got := result.Signatures["pkg.topOwner"].ReturnOwnerSummary
	if !ReturnResourceSummariesEqual(got, want) {
		t.Fatalf("top ReturnOwnerSummary = %#v, want %#v", got, want)
	}
}

func TestInterproceduralThreeFunctionChain(t *testing.T) {
	result := mustComputeInterprocedural(t, []InterproceduralNode{
		{
			Name:      "pkg.a",
			BodyKind:  InterproceduralBodySource,
			Signature: funcSig(params("x"), ownership("borrow"), returnBorrow()),
			DirectCalls: []string{
				"pkg.b",
			},
			ReturnCalls: []InterproceduralCall{returnCall("pkg.b", 0)},
		},
		{
			Name:        "pkg.b",
			BodyKind:    InterproceduralBodySource,
			Signature:   funcSig(params("x"), ownership("borrow"), returnBorrow()),
			DirectCalls: []string{"pkg.c"},
			ReturnCalls: []InterproceduralCall{returnCall("pkg.c", 0)},
		},
		{
			Name:      "pkg.c",
			BodyKind:  InterproceduralBodySource,
			Signature: funcSig(params("x"), ownership("borrow"), returnBorrowParam(0)),
		},
	})

	if got := result.SourceChainDepth; got < 3 {
		t.Fatalf("SourceChainDepth = %d, want >= 3", got)
	}
	if got := result.Signatures["pkg.a"].ReturnRegionParam; got != 0 {
		t.Fatalf("pkg.a ReturnRegionParam = %d, want 0", got)
	}
}

func TestInterproceduralMutualRecursionWithNoReturnAlias(t *testing.T) {
	result := mustComputeInterprocedural(t, []InterproceduralNode{
		{
			Name:        "pkg.left",
			BodyKind:    InterproceduralBodySource,
			Signature:   funcSig(params("x"), ownership("")),
			DirectCalls: []string{"pkg.right"},
		},
		{
			Name:        "pkg.right",
			BodyKind:    InterproceduralBodySource,
			Signature:   funcSig(params("x"), ownership("")),
			DirectCalls: []string{"pkg.left"},
		},
	})

	for _, name := range []string{"pkg.left", "pkg.right"} {
		sig := result.Signatures[name]
		if sig.ReturnRegionParam != model.SummaryParamNone {
			t.Fatalf(
				"%s ReturnRegionParam = %d, want none",
				name,
				sig.ReturnRegionParam,
			)
		}
		if sig.ReturnResourceParam != model.SummaryParamNone {
			t.Fatalf(
				"%s ReturnResourceParam = %d, want none",
				name,
				sig.ReturnResourceParam,
			)
		}
	}
}

func TestInterproceduralRecursionWithConservativeUnknown(t *testing.T) {
	result := mustComputeInterprocedural(t, []InterproceduralNode{{
		Name:              "pkg.recurBorrow",
		BodyKind:          InterproceduralBodySource,
		NeedsReturnRegion: true,
		Signature:         funcSig(params("x"), ownership("borrow"), returnBorrow()),
		DirectCalls:       []string{"pkg.recurBorrow"},
		ReturnCalls:       []InterproceduralCall{returnCall("pkg.recurBorrow", 0)},
	}})

	got := result.Signatures["pkg.recurBorrow"]
	if got.ReturnRegionParam != model.SummaryParamUnknown {
		t.Fatalf("ReturnRegionParam = %d, want unknown", got.ReturnRegionParam)
	}
}

func TestInterproceduralTypedErrorRethrowChain(t *testing.T) {
	result := mustComputeInterprocedural(t, []InterproceduralNode{
		{
			Name:               "pkg.topThrow",
			BodyKind:           InterproceduralBodySource,
			NeedsThrowResource: true,
			Signature: funcSig(
				params("err"),
				ownership("consume"),
				throws("Error"),
			),
			ThrowCalls: []InterproceduralCall{returnCall("pkg.midThrow", 0)},
		},
		{
			Name:               "pkg.midThrow",
			BodyKind:           InterproceduralBodySource,
			NeedsThrowResource: true,
			Signature: funcSig(
				params("err"),
				ownership("consume"),
				throws("Error"),
			),
			ThrowCalls: []InterproceduralCall{returnCall("pkg.leafThrow", 0)},
		},
		{
			Name:               "pkg.leafThrow",
			BodyKind:           InterproceduralBodySource,
			NeedsThrowResource: true,
			Signature: funcSig(
				params("err"),
				ownership("consume"),
				throws("Error"),
				func(sig *model.FuncSig) {
					sig.ThrowResourceSummary = model.ReturnResourceSummary{
						"payload": {{ParamIndex: 0, ParamPath: "inner"}},
					}
				},
			),
		},
	})

	want := model.ReturnResourceSummary{
		"payload": {{ParamIndex: 0, ParamPath: "inner"}},
	}
	got := result.Signatures["pkg.topThrow"].ThrowResourceSummary
	if !ReturnResourceSummariesEqual(got, want) {
		t.Fatalf("top ThrowResourceSummary = %#v, want %#v", got, want)
	}
}

func TestInterproceduralCallableReturnChain(t *testing.T) {
	leafCallable := callableReturnSig()
	result := mustComputeInterprocedural(t, []InterproceduralNode{
		{
			Name:        "pkg.topCallable",
			BodyKind:    InterproceduralBodySource,
			Signature:   callableParamSig(),
			ReturnCalls: []InterproceduralCall{returnCall("pkg.midCallable", 0)},
		},
		{
			Name:        "pkg.midCallable",
			BodyKind:    InterproceduralBodySource,
			Signature:   callableParamSig(),
			ReturnCalls: []InterproceduralCall{returnCall("pkg.leafCallable", 0)},
		},
		{
			Name:      "pkg.leafCallable",
			BodyKind:  InterproceduralBodySource,
			Signature: leafCallable,
		},
	})

	got := result.Signatures["pkg.topCallable"]
	if got.ReturnFunctionSymbol != "pkg.callback" {
		t.Fatalf(
			"ReturnFunctionSymbol = %q, want pkg.callback",
			got.ReturnFunctionSymbol,
		)
	}
	if got.ReturnFunctionParamName != "cb" {
		t.Fatalf("ReturnFunctionParamName = %q, want cb", got.ReturnFunctionParamName)
	}
	if !reflect.DeepEqual(
		got.ReturnFunctionCaptures,
		leafCallable.ReturnFunctionCaptures,
	) {
		t.Fatalf(
			"ReturnFunctionCaptures = %#v, want %#v",
			got.ReturnFunctionCaptures,
			leafCallable.ReturnFunctionCaptures,
		)
	}
	if !got.ReturnFunctionHandleValue ||
		got.ReturnFunctionEscapeKind != model.CallableEscapeHeap {
		t.Fatalf(
			"callable escape/handle = %q/%v, want heap/true",
			got.ReturnFunctionEscapeKind,
			got.ReturnFunctionHandleValue,
		)
	}
	if !reflect.DeepEqual(got.ReturnFunctionFields, leafCallable.ReturnFunctionFields) {
		t.Fatalf(
			"ReturnFunctionFields = %#v, want %#v",
			got.ReturnFunctionFields,
			leafCallable.ReturnFunctionFields,
		)
	}
	if !reflect.DeepEqual(
		got.ReturnEnumPayloadFunctions,
		leafCallable.ReturnEnumPayloadFunctions,
	) {
		t.Fatalf(
			"ReturnEnumPayloadFunctions = %#v, want %#v",
			got.ReturnEnumPayloadFunctions,
			leafCallable.ReturnEnumPayloadFunctions,
		)
	}
	if !reflect.DeepEqual(
		got.ReturnEnumPayloadFields,
		leafCallable.ReturnEnumPayloadFields,
	) {
		t.Fatalf(
			"ReturnEnumPayloadFields = %#v, want %#v",
			got.ReturnEnumPayloadFields,
			leafCallable.ReturnEnumPayloadFields,
		)
	}
}

func TestInterproceduralMutableGlobalTouchChain(t *testing.T) {
	result := mustComputeInterprocedural(t, []InterproceduralNode{
		{
			Name:        "pkg.top",
			BodyKind:    InterproceduralBodySource,
			Signature:   funcSig(),
			DirectCalls: []string{"pkg.mid"},
		},
		{
			Name:        "pkg.mid",
			BodyKind:    InterproceduralBodySource,
			Signature:   funcSig(),
			DirectCalls: []string{"pkg.leaf"},
		},
		{
			Name:     "pkg.leaf",
			BodyKind: InterproceduralBodySource,
			Signature: funcSig(func(sig *model.FuncSig) {
				sig.TouchesMutableGlobals = true
			}),
		},
	})

	for _, name := range []string{"pkg.top", "pkg.mid", "pkg.leaf"} {
		if !result.Signatures[name].TouchesMutableGlobals {
			t.Fatalf("%s TouchesMutableGlobals = false, want true", name)
		}
	}
}

func TestInterproceduralGenericSpecializationChain(t *testing.T) {
	result := mustComputeInterprocedural(t, []InterproceduralNode{
		{
			Name:        "pkg.usePtr",
			BodyKind:    InterproceduralBodySource,
			Signature:   funcSig(params("x"), ownership("borrow"), returnBorrow()),
			ReturnCalls: []InterproceduralCall{returnCall("pkg.id[ptr]", 0)},
		},
		{
			Name:     "pkg.id[i32]",
			BodyKind: InterproceduralBodySource,
			Signature: funcSig(
				params("x"),
				ownership(""),
				returnBorrowParam(model.SummaryParamNone),
			),
		},
		{
			Name:      "pkg.id[ptr]",
			BodyKind:  InterproceduralBodySource,
			Signature: funcSig(params("x"), ownership("borrow"), returnBorrowParam(0)),
		},
	})

	if got := result.Signatures["pkg.usePtr"].ReturnRegionParam; got != 0 {
		t.Fatalf("pkg.usePtr ReturnRegionParam = %d, want 0", got)
	}
	if got := result.Signatures["pkg.id[i32]"].ReturnRegionParam; got != model.SummaryParamNone {
		t.Fatalf("pkg.id[i32] ReturnRegionParam = %d, want none", got)
	}
}

func TestInterproceduralSourceImportedInterfaceParity(t *testing.T) {
	source := InterproceduralNode{
		Name:     "pkg.sourceIdentity",
		BodyKind: InterproceduralBodySource,
		Signature: funcSig(params("x"), ownership("borrow"), func(sig *model.FuncSig) {
			sig.ReturnOwnership = "borrow"
			sig.ReturnRegionSummary = model.ReturnRegionSummary{"field": 0}
		}),
	}
	imported := InterproceduralNode{
		Name:             "iface.sourceIdentity",
		BodyKind:         InterproceduralBodyInterface,
		ExplicitContract: true,
		Signature:        source.Signature,
	}
	result := mustComputeInterprocedural(t, []InterproceduralNode{imported, source})

	gotSource := result.Signatures[source.Name]
	gotImported := result.Signatures[imported.Name]
	if !ReturnRegionSummariesEqual(
		gotSource.ReturnRegionSummary,
		gotImported.ReturnRegionSummary,
	) {
		t.Fatalf(
			"source/imported ReturnRegionSummary mismatch: %#v vs %#v",
			gotSource.ReturnRegionSummary,
			gotImported.ReturnRegionSummary,
		)
	}
}

func TestInterproceduralDeterministicSCCOrder(t *testing.T) {
	nodes := []InterproceduralNode{
		{
			Name:        "pkg.z",
			BodyKind:    InterproceduralBodySource,
			Signature:   funcSig(),
			DirectCalls: []string{"pkg.b"},
		},
		{
			Name:        "pkg.b",
			BodyKind:    InterproceduralBodySource,
			Signature:   funcSig(),
			DirectCalls: []string{"pkg.a"},
		},
		{
			Name:        "pkg.a",
			BodyKind:    InterproceduralBodySource,
			Signature:   funcSig(),
			DirectCalls: []string{"pkg.b"},
		},
		{Name: "pkg.c", BodyKind: InterproceduralBodySource, Signature: funcSig()},
	}
	want := [][]string{{"pkg.a", "pkg.b"}, {"pkg.c"}, {"pkg.z"}}

	for i := 0; i < 20; i++ {
		rotated := append([]InterproceduralNode(nil), nodes[i%len(nodes):]...)
		rotated = append(rotated, nodes[:i%len(nodes)]...)
		result := mustComputeInterprocedural(t, rotated)
		if !reflect.DeepEqual(result.SCCs, want) {
			t.Fatalf("iteration %d SCCs = %#v, want %#v", i, result.SCCs, want)
		}
	}
}

func TestInterproceduralConservativeUnknownForImplicitExternal(t *testing.T) {
	result := mustComputeInterprocedural(t, []InterproceduralNode{
		{
			Name:              "pkg.useExternal",
			BodyKind:          InterproceduralBodySource,
			NeedsReturnRegion: true,
			Signature: funcSig(
				params("x"),
				ownership("borrow"),
				returnBorrow(),
			),
			ReturnCalls: []InterproceduralCall{returnCall("ffi.borrow", 0)},
		},
		{
			Name:      "ffi.borrow",
			BodyKind:  InterproceduralBodyExternal,
			Signature: funcSig(params("x"), ownership("borrow"), returnBorrow()),
		},
	})

	got := result.Signatures["pkg.useExternal"]
	if got.ReturnRegionParam != model.SummaryParamUnknown {
		t.Fatalf("ReturnRegionParam = %d, want unknown", got.ReturnRegionParam)
	}
}

func TestInterproceduralRequiredDeclaredEffectsValidation(t *testing.T) {
	_, err := ComputeInterproceduralFixedPoint([]InterproceduralNode{
		{
			Name:            "pkg.caller",
			BodyKind:        InterproceduralBodySource,
			Signature:       funcSig(),
			RequiredEffects: []string{"io"},
		},
	}, InterproceduralOptions{})
	if err == nil {
		t.Fatalf("ComputeInterproceduralFixedPoint accepted missing declared effect")
	}
}

func mustComputeInterprocedural(
	t *testing.T,
	nodes []InterproceduralNode,
) InterproceduralResult {
	t.Helper()
	result, err := ComputeInterproceduralFixedPoint(nodes, InterproceduralOptions{})
	if err != nil {
		t.Fatalf("ComputeInterproceduralFixedPoint: %v", err)
	}
	return result
}

func returnCall(target string, mapParams ...int) InterproceduralCall {
	return InterproceduralCall{
		Target:                   target,
		CalleeParamToCallerParam: append([]int(nil), mapParams...),
	}
}

type sigEdit func(*model.FuncSig)

func funcSig(edits ...sigEdit) model.FuncSig {
	sig := model.FuncSig{
		ParamNames:          nil,
		ParamTypes:          nil,
		ParamOwnership:      nil,
		ReturnType:          "i32",
		ReturnRegionParam:   model.SummaryParamNone,
		ReturnResourceParam: model.SummaryParamNone,
		ReturnSlots:         1,
	}
	for _, edit := range edits {
		edit(&sig)
	}
	return sig
}

func params(names ...string) sigEdit {
	return func(sig *model.FuncSig) {
		sig.ParamNames = append([]string(nil), names...)
		sig.ParamTypes = make([]string, len(names))
		for i := range sig.ParamTypes {
			sig.ParamTypes[i] = "i32"
		}
	}
}

func ownership(values ...string) sigEdit {
	return func(sig *model.FuncSig) {
		sig.ParamOwnership = append([]string(nil), values...)
	}
}

func returnBorrow() sigEdit {
	return func(sig *model.FuncSig) {
		sig.ReturnOwnership = "borrow"
	}
}

func returnBorrowParam(param int) sigEdit {
	return func(sig *model.FuncSig) {
		sig.ReturnOwnership = "borrow"
		sig.ReturnRegionParam = param
	}
}

func throws(typeName string) sigEdit {
	return func(sig *model.FuncSig) {
		sig.ThrowsType = typeName
	}
}

func callableParamSig() model.FuncSig {
	return funcSig(
		params("cb"),
		func(sig *model.FuncSig) {
			sig.ParamFunctionTypes = []bool{true}
			sig.ParamFunctionParams = [][]string{{"i32"}}
			sig.ParamFunctionOwnership = [][]string{{""}}
			sig.ParamFunctionReturns = []string{"i32"}
			sig.ParamFunctionReturnOwnership = []string{""}
			sig.ParamFunctionThrows = []string{""}
			sig.ParamFunctionEffects = [][]string{{"io"}}
			sig.ReturnFunctionType = true
			sig.ReturnFunctionParams = []string{"i32"}
			sig.ReturnFunctionParamOwnership = []string{""}
			sig.ReturnFunctionReturn = "i32"
			sig.ReturnFunctionEffects = []string{"io"}
		},
	)
}

func callableReturnSig() model.FuncSig {
	sig := callableParamSig()
	sig.ReturnFunctionSymbol = "pkg.callback"
	sig.ReturnFunctionParamName = "cb"
	sig.ReturnFunctionCaptures = []frontend.ClosureCapture{{
		Name: "env",
		Type: frontend.TypeRef{Name: "i32"},
	}}
	sig.ReturnFunctionTouchesMutableGlobals = true
	sig.ReturnFunctionEscapeKind = model.CallableEscapeHeap
	sig.ReturnFunctionHandleValue = true
	sig.ReturnSlots = model.CallableHandleSlotCount
	sig.ReturnFunctionFields = map[string]model.FunctionFieldInfo{
		"field": {
			FunctionValue:       "pkg.callback",
			FunctionParamTypes:  []string{"i32"},
			FunctionReturnType:  "i32",
			FunctionEffects:     []string{"io"},
			FunctionEscapeKind:  model.CallableEscapeHeap,
			FunctionHandleValue: true,
		},
	}
	sig.ReturnEnumPayloadFunctions = map[string]model.FunctionFieldInfo{
		"0:0": {
			FunctionValue:      "pkg.payloadCallback",
			FunctionParamTypes: []string{"i32"},
			FunctionReturnType: "i32",
		},
	}
	sig.ReturnEnumPayloadFields = map[string]model.FunctionFieldInfo{
		"0:1": {
			FunctionParamName:  "cb",
			FunctionParamTypes: []string{"i32"},
			FunctionReturnType: "i32",
		},
	}
	return sig
}
