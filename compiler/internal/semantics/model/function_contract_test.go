package model

import (
	"reflect"
	"strings"
	"testing"

	"tetra_language/compiler/internal/frontend"
)

func TestFunctionContractProjectDigestDeterministic(t *testing.T) {
	sig := sampleFunctionContractSig()
	var firstDigest string
	for i := 0; i < 100; i++ {
		contract, err := ProjectFunctionContractV1("pkg.make", sig)
		if err != nil {
			t.Fatalf(
				"ProjectFunctionContractV1 iteration %d returned error: %v",
				i,
				err,
			)
		}
		if contract.Schema != FunctionContractSchemaV3 {
			t.Fatalf("Schema = %q, want %q", contract.Schema, FunctionContractSchemaV3)
		}
		if !strings.HasPrefix(contract.Digest, "sha256:") ||
			len(contract.Digest) != len("sha256:")+64 {
			t.Fatalf("Digest = %q, want sha256:<64 hex>", contract.Digest)
		}
		if contract.Result.Ownership != "owned" {
			t.Fatalf("Result.Ownership = %q, want owned", contract.Result.Ownership)
		}
		if !reflect.DeepEqual(contract.Effects, []string{"alloc", "io"}) {
			t.Fatalf("Effects = %#v, want sorted alloc/io", contract.Effects)
		}
		if got := contract.Result.ResourceSummary[""][0]; got !=
			(ResourceProvenance{
				ParamIndex: 0,
				ParamPath:  "",
			}) {
			t.Fatalf("first sorted resource provenance = %#v", got)
		}
		if contract.Params[1].Callable == nil ||
			!reflect.DeepEqual(
				contract.Params[1].Callable.Effects,
				[]string{"mem", "privacy"},
			) {
			t.Fatalf("param callable contract = %#v", contract.Params[1].Callable)
		}
		if contract.Result.Callable == nil || !contract.Result.Callable.HandleValue ||
			contract.Result.Callable.EscapeKind != string(CallableEscapeHeap) ||
			contract.Result.Callable.Symbol != "pkg.closure" {
			t.Fatalf("result callable contract = %#v", contract.Result.Callable)
		}
		if contract.Result.Callable.Fields["field"].ReturnSnapshotAlias != true {
			t.Fatalf(
				"callable field contract did not preserve return snapshot alias: %#v",
				contract.Result.Callable.Fields["field"],
			)
		}
		if contract.Throws == nil ||
			contract.Throws.ResourceSummary["err"][0] !=
				(ResourceProvenance{
					ParamIndex: 0,
					ParamPath:  "err",
				}) {
			t.Fatalf("throws/resource contract = %#v", contract.Throws)
		}
		if !contract.Policy.NoAlloc || !contract.Policy.NoBlock ||
			!contract.Policy.Realtime ||
			!contract.Policy.HasBudget ||
			contract.Policy.Budget != 10 {
			t.Fatalf("policy contract = %#v", contract.Policy)
		}
		digest, err := FunctionContractDigest("pkg.make", sig)
		if err != nil {
			t.Fatalf("FunctionContractDigest returned error: %v", err)
		}
		if digest != contract.Digest {
			t.Fatalf(
				"FunctionContractDigest = %q, projected digest = %q",
				digest,
				contract.Digest,
			)
		}
		if firstDigest == "" {
			firstDigest = contract.Digest
		} else if contract.Digest != firstDigest {
			t.Fatalf("digest iteration %d = %q, first %q", i, contract.Digest, firstDigest)
		}
	}

	reordered := sampleFunctionContractSig()
	reordered.Effects = []string{"io", "alloc"}
	reordered.ReturnRegionSummary = ReturnRegionSummary{"tail": 1, "": 0}
	reordered.ReturnResourceSummary = ReturnResourceSummary{
		"leaf": {{ParamIndex: 1, ParamPath: "tail"}},
		"": {
			{ParamIndex: 1, ParamPath: "tail"},
			{ParamIndex: 0, ParamPath: ""},
		},
	}
	reorderedDigest, err := FunctionContractDigest("pkg.make", reordered)
	if err != nil {
		t.Fatalf("FunctionContractDigest reordered returned error: %v", err)
	}
	if reorderedDigest != firstDigest {
		t.Fatalf(
			"digest changed for map/provenance order: %q vs %q",
			reorderedDigest,
			firstDigest,
		)
	}
}

func TestFunctionContractRejectsStaleV1SchemaBeforeDigest(t *testing.T) {
	contract, err := ProjectFunctionContractV1("pkg.scalar", FuncSig{
		ReturnType:          "i32",
		ReturnSlots:         1,
		ReturnRegionParam:   SummaryParamNone,
		ReturnResourceParam: SummaryParamNone,
	})
	if err != nil {
		t.Fatalf("ProjectFunctionContractV1: %v", err)
	}
	contract.Schema = FunctionContractSchemaV1
	err = ValidateFunctionContractV1(contract)
	if err == nil || !strings.Contains(err.Error(), FunctionContractSchemaV3) {
		t.Fatalf("ValidateFunctionContractV1 error = %v, want v3 schema rejection", err)
	}
}

func TestFunctionContractV3BindsActorTaskSourceAndTypedStateIdentities(t *testing.T) {
	types := map[string]*TypeInfo{
		"i32": {Name: "i32", Kind: TypeI32, SlotCount: 1},
	}
	typeDigest, err := ActorStateTypeDigestV1("i32", types)
	if err != nil {
		t.Fatalf("ActorStateTypeDigestV1: %v", err)
	}
	descriptor, err := NewActorStateDescriptorV1("pkg.Worker", []ActorStateDescriptorFieldV1{{
		Name: "count", TypeName: "i32", TypeDigest: typeDigest,
		Slot: 0, Slots: 1, Mutable: true,
	}})
	if err != nil {
		t.Fatalf("NewActorStateDescriptorV1: %v", err)
	}
	sig := FuncSig{
		ParamNames:           []string{"peer"},
		ParamTypes:           []string{"ActorRef<i32>"},
		ParamOwnership:       []string{"borrow"},
		ParamSlots:           2,
		ReturnType:           "i32",
		ReturnSlots:          1,
		ReturnRegionParam:    SummaryParamNone,
		ReturnResourceParam:  SummaryParamNone,
		ActorStateDescriptor: &descriptor,
	}
	if err := ValidateFuncSigContract("pkg.Worker.run", sig, nil); err == nil ||
		!strings.Contains(err.Error(), "Actor/Task source schema") {
		t.Fatalf("missing Actor/Task identity error = %v", err)
	}
	BindFuncSigActorTaskIdentityV1(&sig)
	contract, err := ProjectFunctionContractV1("pkg.Worker.run", sig)
	if err != nil {
		t.Fatalf("ProjectFunctionContractV1: %v", err)
	}
	if contract.Schema != FunctionContractSchemaV3 || contract.ActorTask == nil {
		t.Fatalf("Actor/Task contract = %#v", contract)
	}
	if contract.ActorTask.SourceAPISchema != ActorTaskSourceAPISchemaV1 ||
		contract.ActorTask.SourceAPIDigest != ActorTaskSourceAPIDigestV1 ||
		contract.ActorTask.StateDescriptor == nil ||
		contract.ActorTask.StateDescriptor.Digest != descriptor.Digest {
		t.Fatalf("Actor/Task identity = %#v", contract.ActorTask)
	}

	withoutState := CloneFuncSig(sig)
	withoutState.ActorStateDescriptor = nil
	withoutStateContract, err := ProjectFunctionContractV1("pkg.Worker.run", withoutState)
	if err != nil {
		t.Fatalf("ProjectFunctionContractV1 without state: %v", err)
	}
	if withoutStateContract.Digest == contract.Digest {
		t.Fatalf("typed state descriptor did not change logical function identity")
	}

	tamperedSource := contract
	tamperedSource.ActorTask = &ActorTaskFunctionContractV1{
		SourceAPISchema: contract.ActorTask.SourceAPISchema,
		SourceAPIDigest: strings.Repeat("0", 64),
		StateDescriptor: CloneActorStateDescriptorV1(contract.ActorTask.StateDescriptor),
	}
	if err := ValidateFunctionContractV1(tamperedSource); err == nil ||
		!strings.Contains(err.Error(), "Actor/Task source digest") {
		t.Fatalf("tampered source identity error = %v", err)
	}

	tamperedState := contract
	tamperedState.ActorTask = &ActorTaskFunctionContractV1{
		SourceAPISchema: contract.ActorTask.SourceAPISchema,
		SourceAPIDigest: contract.ActorTask.SourceAPIDigest,
		StateDescriptor: CloneActorStateDescriptorV1(contract.ActorTask.StateDescriptor),
	}
	tamperedState.ActorTask.StateDescriptor.Fields[0].TypeDigest =
		"sha256:" + strings.Repeat("0", 64)
	if err := ValidateFunctionContractV1(tamperedState); err == nil ||
		!strings.Contains(err.Error(), "actor state descriptor digest mismatch") {
		t.Fatalf("tampered state identity error = %v", err)
	}
}

func TestCloneFuncSigDeepCopiesContractState(t *testing.T) {
	original := sampleFunctionContractSig()
	clone := CloneFuncSig(original)

	clone.ParamNames[0] = "mutated"
	clone.ParamFunctionParams[1][0] = "mutated"
	clone.ParamFunctionEffects[1][0] = "mutated"
	clone.ReturnFunctionCaptures[0].Name = "mutated"
	clone.ReturnFunctionFields["field"] = FunctionFieldInfo{
		FunctionParamTypes: []string{"mutated"},
	}
	clone.ReturnEnumPayloadFunctions["0:0"] = FunctionFieldInfo{
		FunctionParamTypes: []string{"mutated"},
	}
	clone.ReturnRegionSummary[""] = 9
	clone.ReturnResourceSummary[""][0].ParamIndex = 9
	clone.ThrowResourceSummary["err"][0].ParamPath = "mutated"
	clone.Effects[0] = "mutated"

	if original.ParamNames[0] != "value" {
		t.Fatalf("ParamNames alias changed original: %#v", original.ParamNames)
	}
	if original.ParamFunctionParams[1][0] != "i32" {
		t.Fatalf(
			"ParamFunctionParams alias changed original: %#v",
			original.ParamFunctionParams,
		)
	}
	if original.ParamFunctionEffects[1][0] != "privacy" {
		t.Fatalf(
			"ParamFunctionEffects alias changed original: %#v",
			original.ParamFunctionEffects,
		)
	}
	if original.ReturnFunctionCaptures[0].Name != "cap" {
		t.Fatalf(
			"ReturnFunctionCaptures alias changed original: %#v",
			original.ReturnFunctionCaptures,
		)
	}
	if original.ReturnFunctionFields["field"].FunctionParamTypes[0] != "i32" {
		t.Fatalf(
			"ReturnFunctionFields alias changed original: %#v",
			original.ReturnFunctionFields,
		)
	}
	if original.ReturnEnumPayloadFunctions["0:0"].FunctionParamTypes[0] != "i32" {
		t.Fatalf(
			"ReturnEnumPayloadFunctions alias changed original: %#v",
			original.ReturnEnumPayloadFunctions,
		)
	}
	if original.ReturnRegionSummary[""] != 0 {
		t.Fatalf(
			"ReturnRegionSummary alias changed original: %#v",
			original.ReturnRegionSummary,
		)
	}
	if original.ReturnResourceSummary[""][0].ParamIndex != 1 {
		t.Fatalf(
			"ReturnResourceSummary alias changed original: %#v",
			original.ReturnResourceSummary,
		)
	}
	if original.ThrowResourceSummary["err"][0].ParamPath != "err" {
		t.Fatalf(
			"ThrowResourceSummary alias changed original: %#v",
			original.ThrowResourceSummary,
		)
	}
	if original.Effects[0] != "io" {
		t.Fatalf("Effects alias changed original: %#v", original.Effects)
	}
}

func TestFunctionContractDigestAuthenticatesInoutSliceOwnerSummary(t *testing.T) {
	base := sampleFunctionContractSig()
	base.ParamOwnership[1] = "inout"
	base.InoutSliceOwnerSummary = map[int]ReturnResourceSummary{
		1: {
			"": {
				{ParamIndex: 0},
				{ParamIndex: 1},
			},
		},
	}
	baseDigest, err := FunctionContractDigest("pkg.make", base)
	if err != nil {
		t.Fatalf("FunctionContractDigest base returned error: %v", err)
	}

	changed := CloneFuncSig(base)
	changed.InoutSliceOwnerSummary[1][""] = []ResourceProvenance{{ParamIndex: 0}}
	changedDigest, err := FunctionContractDigest("pkg.make", changed)
	if err != nil {
		t.Fatalf("FunctionContractDigest changed returned error: %v", err)
	}
	if changedDigest == baseDigest {
		t.Fatalf(
			"inout slice owner summary did not affect digest: %q",
			baseDigest,
		)
	}

	reordered := CloneFuncSig(base)
	reordered.InoutSliceOwnerSummary[1][""] = []ResourceProvenance{
		{ParamIndex: 1},
		{ParamIndex: 0},
	}
	reorderedContract, err := ProjectFunctionContractV1("pkg.make", reordered)
	if err != nil {
		t.Fatalf("ProjectFunctionContractV1 reordered returned error: %v", err)
	}
	if reorderedContract.Digest != baseDigest {
		t.Fatalf(
			"inout owner set order changed digest: %q vs %q",
			reorderedContract.Digest,
			baseDigest,
		)
	}
	got := reorderedContract.InoutSliceOwnerSummary[1][""]
	if len(got) != 2 || got[0].ParamIndex != 0 || got[1].ParamIndex != 1 {
		t.Fatalf("projected inout owner set is not canonical: %#v", got)
	}
}

func TestFunctionContractDigestAuthenticatesReturnOwnerSummary(t *testing.T) {
	base := sampleFunctionContractSig()
	base.ReturnOwnerSummary = ReturnResourceSummary{
		"left": {
			{ParamIndex: 0, ParamPath: "right"},
			{ParamIndex: 1, ParamPath: "left"},
		},
	}
	baseDigest, err := FunctionContractDigest("pkg.make", base)
	if err != nil {
		t.Fatalf("FunctionContractDigest base returned error: %v", err)
	}

	changed := CloneFuncSig(base)
	changed.ReturnOwnerSummary["left"][0].ParamPath = "left"
	changedDigest, err := FunctionContractDigest("pkg.make", changed)
	if err != nil {
		t.Fatalf("FunctionContractDigest changed returned error: %v", err)
	}
	if changedDigest == baseDigest {
		t.Fatalf("return owner source path did not affect digest: %q", baseDigest)
	}

	reordered := CloneFuncSig(base)
	reordered.ReturnOwnerSummary["left"] = []ResourceProvenance{
		{ParamIndex: 1, ParamPath: "left"},
		{ParamIndex: 0, ParamPath: "right"},
	}
	reorderedContract, err := ProjectFunctionContractV1("pkg.make", reordered)
	if err != nil {
		t.Fatalf("ProjectFunctionContractV1 reordered returned error: %v", err)
	}
	if reorderedContract.Digest != baseDigest {
		t.Fatalf(
			"return owner source order changed digest: %q vs %q",
			reorderedContract.Digest,
			baseDigest,
		)
	}
}

func TestValidateFuncSigContractRejectsInvalidInvariants(t *testing.T) {
	tests := []struct {
		name string
		edit func(*FuncSig)
	}{
		{
			name: "inconsistent param array lengths",
			edit: func(sig *FuncSig) {
				sig.ParamNames = sig.ParamNames[:1]
			},
		},
		{
			name: "invalid ownership",
			edit: func(sig *FuncSig) {
				sig.ParamOwnership[0] = "lease"
			},
		},
		{
			name: "duplicate effect",
			edit: func(sig *FuncSig) {
				sig.Effects = []string{"io", "io"}
			},
		},
		{
			name: "invalid region param index",
			edit: func(sig *FuncSig) {
				sig.ReturnRegionSummary[""] = 7
			},
		},
		{
			name: "invalid resource param index",
			edit: func(sig *FuncSig) {
				sig.ReturnResourceSummary[""] = []ResourceProvenance{
					{ParamIndex: SummaryParamUnknown, ParamPath: ""},
				}
			},
		},
		{
			name: "forged unknown return owner provenance",
			edit: func(sig *FuncSig) {
				sig.ReturnOwnerSummary = ReturnResourceSummary{
					"": {{ParamIndex: SummaryParamUnknown}},
				}
			},
		},
		{
			name: "duplicate resource provenance",
			edit: func(sig *FuncSig) {
				sig.ReturnResourceSummary[""] = []ResourceProvenance{
					{ParamIndex: 0, ParamPath: ""},
					{ParamIndex: 0, ParamPath: ""},
				}
			},
		},
		{
			name: "unsupported callable escape kind",
			edit: func(sig *FuncSig) {
				sig.ReturnFunctionEscapeKind = CallableEscapeKind("stack")
			},
		},
		{
			name: "handle return wrong slot count",
			edit: func(sig *FuncSig) {
				sig.ReturnSlots = FnPtrSlotCount
			},
		},
		{
			name: "throws summary without throws type",
			edit: func(sig *FuncSig) {
				sig.ThrowsType = ""
			},
		},
		{
			name: "negative budget",
			edit: func(sig *FuncSig) {
				sig.Budget = -1
			},
		},
		{
			name: "realtime without noalloc/noblock",
			edit: func(sig *FuncSig) {
				sig.HasNoAlloc = false
			},
		},
		{
			name: "noncanonical summary path",
			edit: func(sig *FuncSig) {
				sig.ReturnRegionSummary["bad..path"] = 0
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			sig := sampleFunctionContractSig()
			tt.edit(&sig)
			if err := ValidateFuncSigContract("pkg.make", sig, nil); err == nil {
				t.Fatalf("ValidateFuncSigContract accepted invalid signature")
			}
		})
	}
}

func TestFunctionContractPreservesCapsulePermissionMarkers(t *testing.T) {
	sig := sampleFunctionContractSig()
	sig.Effects = []string{"mem", "capsule.io", "io", "capsule.mem"}

	contract, err := ProjectFunctionContractV1("pkg.make", sig)
	if err != nil {
		t.Fatalf("ProjectFunctionContractV1 returned error: %v", err)
	}
	want := []string{"capsule.io", "capsule.mem", "io", "mem"}
	if !reflect.DeepEqual(contract.Effects, want) {
		t.Fatalf("Effects = %#v, want distinct permission markers %#v", contract.Effects, want)
	}

	sig.Effects = []string{"capsule.unknown"}
	err = ValidateFuncSigContract("pkg.make", sig, nil)
	if err == nil || !strings.Contains(err.Error(), `non-canonical effect "capsule.unknown"`) {
		t.Fatalf("ValidateFuncSigContract error = %v, want unknown marker rejection", err)
	}
}

func sampleFunctionContractSig() FuncSig {
	field := FunctionFieldInfo{
		FunctionValue:     "pkg.field",
		FunctionParamName: "fieldParam",
		FunctionCaptures: []frontend.ClosureCapture{
			{Name: "fieldCap", Type: frontend.TypeRef{Name: "i32"}},
		},
		FunctionEscapeCaptures: []frontend.ClosureCapture{
			{Name: "fieldEsc", Type: frontend.TypeRef{Name: "i32"}},
		},
		FunctionTouchesMutableGlobals: true,
		FunctionReturnSnapshotAlias:   true,
		FunctionDirectSnapshotAlias:   true,
		FunctionEscapeKind:            CallableEscapeGlobal,
		FunctionHandleValue:           true,
		FunctionParamTypes:            []string{"i32"},
		FunctionParamOwnership:        []string{""},
		FunctionReturnType:            "i32",
		FunctionReturnOwnership:       "",
		FunctionThrowsType:            "err",
		FunctionEffects:               []string{"runtime"},
	}
	return FuncSig{
		Public:                        true,
		HasNoAlloc:                    true,
		HasNoBlock:                    true,
		HasRealtime:                   true,
		HasBudget:                     true,
		Budget:                        10,
		ParamNames:                    []string{"value", "callback"},
		ParamTypes:                    []string{"i32", "fn"},
		ParamFunctionTypes:            []bool{false, true},
		ParamFunctionParams:           [][]string{nil, {"i32"}},
		ParamFunctionOwnership:        [][]string{nil, {""}},
		ParamFunctionReturns:          []string{"", "i32"},
		ParamFunctionReturnOwnership:  []string{"", ""},
		ParamFunctionThrows:           []string{"", "err"},
		ParamFunctionEffects:          [][]string{nil, {"privacy", "mem"}},
		ParamOwnership:                []string{"", "borrow"},
		ParamSlots:                    2,
		ReturnType:                    "fn",
		ReturnFunctionType:            true,
		ReturnFunctionParams:          []string{"i32"},
		ReturnFunctionParamOwnership:  []string{""},
		ReturnFunctionReturn:          "i32",
		ReturnFunctionReturnOwnership: "",
		ReturnFunctionThrows:          "err",
		ReturnFunctionEffects:         []string{"io"},
		ReturnFunctionSymbol:          "pkg.closure",
		ReturnFunctionParamName:       "cb",
		ReturnFunctionCaptures: []frontend.ClosureCapture{
			{Name: "cap", Type: frontend.TypeRef{Name: "i32"}},
		},
		ReturnFunctionTouchesMutableGlobals: true,
		ReturnFunctionEscapeKind:            CallableEscapeHeap,
		ReturnFunctionHandleValue:           true,
		ReturnFunctionFields: map[string]FunctionFieldInfo{
			"field": field,
		},
		ReturnEnumPayloadFunctions: map[string]FunctionFieldInfo{"0:0": field},
		ReturnEnumPayloadFields:    map[string]FunctionFieldInfo{"1:0": field},
		ThrowsType:                 "err",
		Async:                      true,
		ReturnSlots:                CallableHandleSlotCount,
		ReturnRegionParam:          SummaryParamUnknown,
		ReturnRegionSummary:        ReturnRegionSummary{"": 0, "tail": 1},
		ReturnResourceParam:        SummaryParamUnknown,
		ReturnResourceSummary: ReturnResourceSummary{
			"": {
				{ParamIndex: 1, ParamPath: "tail"},
				{ParamIndex: 0, ParamPath: ""},
			},
			"leaf": {{ParamIndex: 1, ParamPath: "tail"}},
		},
		ThrowResourceSummary: ReturnResourceSummary{
			"err": {{ParamIndex: 0, ParamPath: "err"}},
		},
		Effects:               []string{"io", "alloc"},
		TouchesMutableGlobals: true,
	}
}
