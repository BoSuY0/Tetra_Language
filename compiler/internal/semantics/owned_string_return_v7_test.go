package semantics

import (
	"strings"
	"testing"

	"tetra_language/compiler/internal/frontend"
)

// ownedStringReturnEnumTypesV7 builds the String-carrier enum shape used by the
// se_named_payload_return probe: an enum Msg with one payload-less case ("empty")
// and one owned-leaf case ("named" -> Named{name: str}). stringAggregateContainsV7
// walks Msg -> named -> Named.name -> str, so Msg is an owned String carrier.
func ownedStringReturnEnumTypesV7(t *testing.T) map[string]*TypeInfo {
	t.Helper()
	types := map[string]*TypeInfo{
		"str": {Name: "str", Kind: TypeStruct, OwnedStringAggregateV7: true},
		"Named": {
			Name:     "Named",
			Kind:     TypeStruct,
			Fields:   []FieldInfo{{Name: "name", TypeName: "str"}},
			FieldMap: map[string]FieldInfo{"name": {Name: "name", TypeName: "str"}},
		},
		"Msg": {
			Name: "Msg",
			Kind: TypeEnum,
			EnumCases: []EnumCaseInfo{
				{Name: "empty"},
				{Name: "named", PayloadTypes: []string{"Named"}},
			},
			CaseMap: map[string]EnumCaseInfo{
				"empty": {Name: "empty"},
				"named": {Name: "named", PayloadTypes: []string{"Named"}},
			},
		},
	}
	layout, _, err := ownedStringCollectionLayoutV7("str", types)
	if err != nil {
		t.Fatalf("ownedStringCollectionLayoutV7(str): %v", err)
	}
	types["str"].CollectionValue = layout
	return types
}

func TestPayloadlessEnumCaseReturnV7(t *testing.T) {
	types := ownedStringReturnEnumTypesV7(t)
	cases := []struct {
		name string
		expr frontend.Expr
		on   string
		want bool
	}{
		{
			name: "payload-less field access",
			expr: &frontend.FieldAccessExpr{EnumType: "Msg", Field: "empty"},
			on:   "Msg",
			want: true,
		},
		{
			name: "payload-less field access without enum qualifier",
			expr: &frontend.FieldAccessExpr{Field: "empty"},
			on:   "Msg",
			want: true,
		},
		{
			name: "owned-leaf case carries a payload",
			expr: &frontend.FieldAccessExpr{EnumType: "Msg", Field: "named"},
			on:   "Msg",
			want: false,
		},
		{
			name: "unknown case is not payload-less",
			expr: &frontend.FieldAccessExpr{EnumType: "Msg", Field: "missing"},
			on:   "Msg",
			want: false,
		},
		{
			name: "qualifier for a different enum does not match",
			expr: &frontend.FieldAccessExpr{EnumType: "Other", Field: "empty"},
			on:   "Msg",
			want: false,
		},
		{
			name: "non-enum carrier is never payload-less",
			expr: &frontend.FieldAccessExpr{Field: "empty"},
			on:   "Named",
			want: false,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := payloadlessEnumCaseReturnV7(tc.expr, tc.on, types); got != tc.want {
				t.Fatalf("payloadlessEnumCaseReturnV7(%s) = %v, want %v", tc.name, got, tc.want)
			}
		})
	}
}

// TestApplyOwnedStringReturnContractV7Classes is the proving row for wave 9 lane
// l2 item 3: a payload-less case return (ownedReturnNoLeafV7) must be compatible
// with an owned-leaf return and must never be treated as a borrowed leaf, while a
// genuine owned/borrowed mix still refuses with an exact owner on each path.
func TestApplyOwnedStringReturnContractV7Classes(t *testing.T) {
	types := ownedStringReturnEnumTypesV7(t)
	baseSig := func() FuncSig {
		return FuncSig{ReturnType: "Msg", ReleaseContractLocal: true}
	}
	ownedStmt := &frontend.ReturnStmt{At: frontend.Position{Line: 1}}
	noLeafStmt := &frontend.ReturnStmt{At: frontend.Position{Line: 2}}
	borrowedStmt := &frontend.ReturnStmt{At: frontend.Position{Line: 3}}

	t.Run("owned plus payload-less case is admitted as owned result", func(t *testing.T) {
		analysis := &functionAnalysisState{ownedStringReturnsV7: ownedStringReturnFactsV7{
			ownedStmt:  ownedReturnOwnedV7,
			noLeafStmt: ownedReturnNoLeafV7,
		}}
		sig, err := applyOwnedStringReturnContractV7(baseSig(), analysis, types)
		if err != nil {
			t.Fatalf("unexpected refusal: %v", err)
		}
		if !sig.OwnedStringAggregateResultV7 {
			t.Fatalf("OwnedStringAggregateResultV7 = false, want true")
		}
		if sig.ReturnOwnership != "owned" {
			t.Fatalf("ReturnOwnership = %q, want owned", sig.ReturnOwnership)
		}
		if sig.ReturnReleaseDescriptor == nil {
			t.Fatalf("ReturnReleaseDescriptor = nil, want a derived descriptor")
		}
	})

	t.Run("payload-less cases alone claim no ownership", func(t *testing.T) {
		analysis := &functionAnalysisState{ownedStringReturnsV7: ownedStringReturnFactsV7{
			noLeafStmt: ownedReturnNoLeafV7,
		}}
		sig, err := applyOwnedStringReturnContractV7(baseSig(), analysis, types)
		if err != nil {
			t.Fatalf("unexpected refusal: %v", err)
		}
		if sig.OwnedStringAggregateResultV7 {
			t.Fatalf("OwnedStringAggregateResultV7 = true, want false (no owned leaf)")
		}
		if sig.ReturnReleaseDescriptor != nil {
			t.Fatalf("ReturnReleaseDescriptor set, want nil for a non-owned result")
		}
	})

	t.Run("owned plus borrowed leaf still refuses", func(t *testing.T) {
		analysis := &functionAnalysisState{ownedStringReturnsV7: ownedStringReturnFactsV7{
			ownedStmt:    ownedReturnOwnedV7,
			noLeafStmt:   ownedReturnNoLeafV7,
			borrowedStmt: ownedReturnBorrowedV7,
		}}
		_, err := applyOwnedStringReturnContractV7(baseSig(), analysis, types)
		if err == nil {
			t.Fatalf("expected a mixed owned/borrowed refusal, got nil")
		}
		if !strings.Contains(err.Error(),
			"mixes owned and borrowed leaves across returns") {
			t.Fatalf("refusal = %q, want the mixed owned/borrowed diagnostic", err.Error())
		}
	})

	// w9-l2-fix: two owned return sites beside a payload-less case trap on v2
	// (MEMRT2003 malformed token). Keep that shape refused so auto stays on
	// previous-default instead of admitting a program that births two owned
	// results through one guarded destructor.
	t.Run("payload-less plus two owned return sites refuses", func(t *testing.T) {
		secondOwnedStmt := &frontend.ReturnStmt{At: frontend.Position{Line: 4}}
		analysis := &functionAnalysisState{ownedStringReturnsV7: ownedStringReturnFactsV7{
			noLeafStmt:      ownedReturnNoLeafV7,
			ownedStmt:       ownedReturnOwnedV7,
			secondOwnedStmt: ownedReturnOwnedV7,
		}}
		sig, err := applyOwnedStringReturnContractV7(baseSig(), analysis, types)
		if err == nil {
			t.Fatalf("expected a multiple-owned-site refusal, got nil")
		}
		if !strings.Contains(err.Error(),
			"payload-less case with multiple owned return sites") {
			t.Fatalf("refusal = %q, want the multiple-owned-site diagnostic", err.Error())
		}
		if sig.OwnedStringAggregateResultV7 {
			t.Fatalf("OwnedStringAggregateResultV7 = true, want false on refusal")
		}
	})

	// Two owned return sites WITHOUT a payload-less case keep their prior
	// behavior: this lane narrows only the payload-less admission it introduced,
	// not the pre-existing all-owned multi-return path.
	t.Run("two owned return sites without payload-less are unchanged", func(t *testing.T) {
		secondOwnedStmt := &frontend.ReturnStmt{At: frontend.Position{Line: 5}}
		analysis := &functionAnalysisState{ownedStringReturnsV7: ownedStringReturnFactsV7{
			ownedStmt:       ownedReturnOwnedV7,
			secondOwnedStmt: ownedReturnOwnedV7,
		}}
		sig, err := applyOwnedStringReturnContractV7(baseSig(), analysis, types)
		if err != nil {
			t.Fatalf("unexpected refusal for the pre-existing all-owned path: %v", err)
		}
		if !sig.OwnedStringAggregateResultV7 {
			t.Fatalf("OwnedStringAggregateResultV7 = false, want true (path unchanged)")
		}
	})
}
