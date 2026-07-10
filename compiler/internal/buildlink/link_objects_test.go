package buildlink

import (
	"strings"
	"testing"

	"tetra_language/compiler/internal/format/tobj"
	"tetra_language/compiler/internal/frontend"
	"tetra_language/compiler/internal/module"
	"tetra_language/compiler/internal/semantics"
)

func TestValidateInterfaceImplementationSymbolsContractDigest(t *testing.T) {
	const (
		moduleName = "math.core"
		fnName     = "borrow_id"
		fullName   = moduleName + "." + fnName
	)
	nontrivial := borrowReturnSig()
	matching := symbolForContract(t, fullName, nontrivial)
	mismatched := matching
	changed := nontrivial
	changed.Effects = []string{"io"}
	mismatched.ContractDigest = contractDigestBytes(t, fullName, changed)

	cases := []struct {
		name    string
		sig     semantics.FuncSig
		obj     *tobj.Object
		wantErr string
	}{
		{
			name: "match_passes",
			sig:  nontrivial,
			obj:  implementationObject(matching),
		},
		{
			name:    "digest_mismatch_rejects",
			sig:     nontrivial,
			obj:     implementationObject(mismatched),
			wantErr: "contract digest mismatch",
		},
		{
			name: "missing_digest_for_nontrivial_rejects",
			sig:  nontrivial,
			obj: implementationObject(tobj.Symbol{
				Name:         fullName,
				Offset:       0,
				HasSignature: true,
				ParamSlots:   nontrivial.ParamSlots,
				ReturnSlots:  nontrivial.ReturnSlots,
			}),
			wantErr: "missing contract digest",
		},
		{
			name: "previous_version_nontrivial_rejects",
			sig:  nontrivial,
			obj: implementationObjectWithVersion(5, tobj.Symbol{
				Name:         fullName,
				Offset:       0,
				HasSignature: true,
				ParamSlots:   nontrivial.ParamSlots,
				ReturnSlots:  nontrivial.ReturnSlots,
			}),
			wantErr: "previous-version object",
		},
		{
			name: "previous_version_trivial_passes",
			sig:  trivialSig(),
			obj: implementationObjectWithVersion(5, tobj.Symbol{
				Name:         fullName,
				Offset:       0,
				HasSignature: true,
				ParamSlots:   1,
				ReturnSlots:  1,
			}),
		},
		{
			name:    "signature_match_digest_mismatch_rejects",
			sig:     changed,
			obj:     implementationObject(matching),
			wantErr: "contract digest mismatch",
		},
		{
			name: "digest_match_signature_mismatch_rejects",
			sig:  nontrivial,
			obj: implementationObject(tobj.Symbol{
				Name:              fullName,
				Offset:            0,
				HasSignature:      true,
				ParamSlots:        99,
				ReturnSlots:       nontrivial.ReturnSlots,
				HasContractDigest: true,
				ContractDigest:    contractDigestBytes(t, fullName, nontrivial),
			}),
			wantErr: "signature mismatch",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			world := interfaceWorld(moduleName, fnName)
			checked := &semantics.CheckedProgram{
				FuncSigs: map[string]semantics.FuncSig{fullName: tc.sig},
			}
			err := ValidateInterfaceImplementationSymbols(
				world,
				checked,
				moduleName,
				tc.obj,
				"math.core.tobj",
			)
			if tc.wantErr == "" {
				if err != nil {
					t.Fatalf("ValidateInterfaceImplementationSymbols: %v", err)
				}
				return
			}
			if err == nil {
				t.Fatalf("expected %q error", tc.wantErr)
			}
			if !strings.Contains(err.Error(), tc.wantErr) {
				t.Fatalf("error = %v, want substring %q", err, tc.wantErr)
			}
		})
	}
}

func TestValidateLinkedObjectSymbolsRejectsDigestAmbiguity(t *testing.T) {
	current := LinkedObject{
		Path: "math.core.tobj",
		Object: &tobj.Object{
			Code: []byte{0xC3},
			Symbols: []tobj.Symbol{
				{
					Name:              "math.core.borrow_id",
					Offset:            0,
					HasContractDigest: true,
					ContractDigest: contractDigestBytes(
						t,
						"math.core.borrow_id",
						borrowReturnSig(),
					),
				},
				{
					Name:              "math.core.borrow_id",
					Offset:            0,
					HasContractDigest: true,
					ContractDigest: contractDigestBytes(
						t,
						"math.core.borrow_id",
						trivialSig(),
					),
				},
			},
		},
	}
	err := ValidateLinkedObjectSymbols(current, map[string]LinkedObject{})
	if err == nil {
		t.Fatalf("expected duplicate symbol digest ambiguity error")
	}
	if !strings.Contains(err.Error(), "duplicate symbol") {
		t.Fatalf("error = %v", err)
	}
}

func interfaceWorld(moduleName, fnName string) *module.World {
	file := &frontend.FileAST{
		Module: moduleName,
		Funcs: []*frontend.FuncDecl{{
			Name:   fnName,
			Public: true,
		}},
	}
	return &module.World{
		InterfaceModules: map[string]bool{moduleName: true},
		ByModule:         map[string]*frontend.FileAST{moduleName: file},
	}
}

func TestInterfaceContractTreatsReturnOwnerSummaryAsNontrivial(t *testing.T) {
	sig := trivialSig()
	sig.ReturnOwnerSummary = semantics.ReturnResourceSummary{
		"left": {{ParamIndex: 0, ParamPath: "right"}},
	}
	if !interfaceFuncSigHasNontrivialContract(sig) {
		t.Fatal("exact return owner summary was treated as a trivial contract")
	}
}

func implementationObject(sym tobj.Symbol) *tobj.Object {
	return implementationObjectWithVersion(0, sym)
}

func implementationObjectWithVersion(version uint8, sym tobj.Symbol) *tobj.Object {
	return &tobj.Object{
		Version: version,
		Target:  "linux-x64",
		Module:  "math.core",
		Code:    []byte{0xC3},
		Symbols: []tobj.Symbol{sym},
	}
}

func symbolForContract(t *testing.T, name string, sig semantics.FuncSig) tobj.Symbol {
	t.Helper()
	return tobj.Symbol{
		Name:              name,
		Offset:            0,
		HasSignature:      true,
		ParamSlots:        sig.ParamSlots,
		ReturnSlots:       sig.ReturnSlots,
		HasContractDigest: true,
		ContractDigest:    contractDigestBytes(t, name, sig),
	}
}

func contractDigestBytes(t *testing.T, name string, sig semantics.FuncSig) [32]byte {
	t.Helper()
	digest, err := semantics.FunctionContractDigest(name, sig)
	if err != nil {
		t.Fatalf("FunctionContractDigest: %v", err)
	}
	out, err := tobj.ParseContractDigest(digest)
	if err != nil {
		t.Fatalf("ParseContractDigest: %v", err)
	}
	return out
}

func trivialSig() semantics.FuncSig {
	return semantics.FuncSig{
		Public:              true,
		ParamNames:          []string{"x"},
		ParamTypes:          []string{"i32"},
		ParamSlots:          1,
		ReturnType:          "i32",
		ReturnSlots:         1,
		ReturnRegionParam:   semantics.SummaryParamNone,
		ReturnResourceParam: semantics.SummaryParamNone,
	}
}

func borrowReturnSig() semantics.FuncSig {
	return semantics.FuncSig{
		Public:              true,
		ParamNames:          []string{"x"},
		ParamTypes:          []string{"String"},
		ParamOwnership:      []string{"borrow"},
		ParamSlots:          1,
		ReturnType:          "String",
		ReturnOwnership:     "borrow",
		ReturnSlots:         1,
		ReturnRegionParam:   0,
		ReturnResourceParam: semantics.SummaryParamNone,
	}
}
