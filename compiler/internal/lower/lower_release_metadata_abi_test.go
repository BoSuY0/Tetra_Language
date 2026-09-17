package lower

import (
	"strings"
	"testing"

	"tetra_language/compiler/internal/callabi"
	"tetra_language/compiler/internal/frontend"
	"tetra_language/compiler/internal/ir"
	"tetra_language/compiler/internal/releasecontract"
	"tetra_language/compiler/internal/semantics"
)

func TestInstallLinuxX64EntryMetadataLocalsMatchesPathsAndWords(t *testing.T) {
	abi := compositeEntryMetadataABI(t, true)
	binding := compositeEntryMetadataBinding()
	releaseFn := compositeEntryReleaseFunction(binding)
	l := &lowerer{islandSliceOwnerTokens: map[string]int{}}
	fn := compositeEntryCheckedFunc()

	if err := releaseFn.installLinuxX64EntryMetadataLocals(fn, abi, l); err != nil {
		t.Fatalf("installLinuxX64EntryMetadataLocals: %v", err)
	}
	wantTokens := map[string]int{}
	wantDropState := -1
	for _, slot := range abi.contract.ParamTokenSlots {
		switch slot.Lane.Kind {
		case callabi.OwnerTokenLaneAuthorityV1:
			wantTokens[slot.Lane.LeafPath] = slot.Slot
		case callabi.OwnerTokenLaneDropStateV1:
			wantDropState = slot.Slot
		}
	}
	for _, token := range binding.Tokens {
		if got := releaseFn.tokenLocals[token.TokenValueID]; got != wantTokens[token.LeafPath] {
			t.Fatalf("token %q local = %d, want %d", token.TokenValueID, got, wantTokens[token.LeafPath])
		}
	}
	if got := releaseFn.dropStateLocals["drop-state:param:0:0"]; got != wantDropState {
		t.Fatalf("drop-state local = %d, want %d", got, wantDropState)
	}
	if _, flattened := l.islandSliceOwnerTokens["value"]; flattened {
		t.Fatal("composite metadata was flattened to a single owner token")
	}
}

func TestInstallLinuxX64EntryMetadataLocalsRejectsMissingLeafLane(t *testing.T) {
	binding := compositeEntryMetadataBinding()
	releaseFn := compositeEntryReleaseFunction(binding)
	err := releaseFn.installLinuxX64EntryMetadataLocals(
		compositeEntryCheckedFunc(),
		compositeEntryMetadataABI(t, false),
		&lowerer{islandSliceOwnerTokens: map[string]int{}},
	)
	if err == nil || !strings.Contains(err.Error(), "missing physical leaf authority lane") {
		t.Fatalf("missing leaf lane error = %v", err)
	}
}

func TestInstallLinuxX64InoutMetadataMatchesDeclaredSite(t *testing.T) {
	for _, declaredInout := range []bool{false, true} {
		for _, laneInout := range []bool{false, true} {
			binding := compositeEntryMetadataBinding()
			releaseFn := compositeEntryReleaseFunction(binding)
			fn := compositeEntryCheckedFunc()
			if declaredInout {
				fn.Decl.Params[0].Ownership = "inout"
			}
			abi := compositeEntryMetadataABI(t, true, laneInout)
			err := releaseFn.installLinuxX64EntryMetadataLocals(fn, abi,
				&lowerer{islandSliceOwnerTokens: map[string]int{}})
			if (err == nil) != (declaredInout == laneInout) {
				t.Fatalf("declaration inout=%t metadata inout=%t: %v", declaredInout, laneInout, err)
			}
			if err == nil && (len(releaseFn.tokenLocals) != 2 || len(releaseFn.dropStateLocals) != 1) {
				t.Fatal("entry metadata did not bind each token and state word")
			}
		}
	}
}

func TestVerifyFuncRejectsOutOfRangeReleaseGuardBit(t *testing.T) {
	for _, bit := range []int32{-1, 64} {
		fn := ir.IRFunc{
			Name:        "guard_bit",
			ReturnSlots: 1,
			Instrs: []ir.IRInstr{
				{Kind: ir.IRConstI32, Imm: 1},
				{Kind: ir.IRTestBitI64, Imm: bit},
				{Kind: ir.IRReturn},
			},
		}
		if err := VerifyFunc(fn); err == nil ||
			!strings.Contains(err.Error(), "out of range [0,63]") {
			t.Fatalf("bit %d verifier error = %v", bit, err)
		}
	}
}

func compositeEntryMetadataABI(
	t *testing.T,
	includeSecond bool,
	inout ...bool,
) *linuxX64OwnerTokenLoweringABI {
	t.Helper()
	lanes := []callabi.OwnerTokenLaneV1{
		{
			Site:       callabi.OwnerTokenLaneSiteParamV1,
			ParamIndex: 0,
			LeafPath:   "first",
			Kind:       callabi.OwnerTokenLaneAuthorityV1,
		},
		{
			Site:       callabi.OwnerTokenLaneSiteParamV1,
			ParamIndex: 0,
			Kind:       callabi.OwnerTokenLaneDropStateV1,
		},
	}
	if includeSecond {
		lanes = append(lanes, callabi.OwnerTokenLaneV1{
			Site:       callabi.OwnerTokenLaneSiteParamV1,
			ParamIndex: 0,
			LeafPath:   "second",
			Kind:       callabi.OwnerTokenLaneAuthorityV1,
		})
	}
	layout := callabi.LinuxX64ParamLayoutV2{
		Mode: callabi.LinuxX64ParamInputV2, InputValueSlots: 4,
	}
	if len(inout) != 0 && inout[0] {
		layout.Mode = callabi.LinuxX64ParamInoutV2
		layout.InoutValueSlots = 4
		for i := range lanes {
			lanes[i].Site = callabi.OwnerTokenLaneSiteInoutV1
		}
	}
	contract, err := callabi.NewOwnerTokenABIContractV1(lanes)
	if err != nil {
		t.Fatalf("NewOwnerTokenABIContractV1: %v", err)
	}
	abi, err := callabi.DeriveLinuxX64CallABIV2(
		callabi.LinuxX64CallABIRequestV2{
			ParamLayouts:    []callabi.LinuxX64ParamLayoutV2{layout},
			ParamValueSlots: 4,
			InoutValueSlots: layout.InoutValueSlots,
			OwnerTokens:     contract,
		},
	)
	if err != nil {
		t.Fatalf("DeriveLinuxX64CallABIV2: %v", err)
	}
	return &linuxX64OwnerTokenLoweringABI{contract: abi}
}

func compositeEntryMetadataBinding() releasecontract.ReleaseBindingV1 {
	return releasecontract.ReleaseBindingV1{
		ID:         "binding:dispose:param:0",
		FunctionID: "dispose",
		ValueID:    "param:value",
		BirthID:    "entry:param:value",
		Tokens: []releasecontract.ReleaseTokenBindingV1{
			{LeafPath: "second", TokenValueID: "token.second"},
			{LeafPath: "first", TokenValueID: "token.first"},
		},
		DropFlags: []releasecontract.ReleaseDropFlagBindingV1{
			{
				ValuePath:    "first",
				Mode:         releasecontract.ReleaseDropFlagBitset,
				StateValueID: "drop-state:param:0:0",
			},
			{
				ValuePath:    "second",
				Mode:         releasecontract.ReleaseDropFlagBitset,
				StateValueID: "drop-state:param:0:0",
				BitIndex:     1,
			},
		},
	}
}

func compositeEntryReleaseFunction(
	binding releasecontract.ReleaseBindingV1,
) *canonicalReleaseFunction {
	return &canonicalReleaseFunction{
		name: "dispose",
		bindings: map[string]canonicalReleaseBinding{
			binding.ID: {
				binding:   binding,
				localName: "value",
				entry:     true,
			},
		},
		tokenLocals:     map[string]int{},
		dropStateLocals: map[string]int{},
	}
}

func compositeEntryCheckedFunc() semantics.CheckedFunc {
	return semantics.CheckedFunc{
		Name: "dispose",
		Decl: &frontend.FuncDecl{
			Name: "dispose",
			Params: []frontend.ParamDecl{{
				Name:      "value",
				Ownership: "consume",
			}},
		},
	}
}
