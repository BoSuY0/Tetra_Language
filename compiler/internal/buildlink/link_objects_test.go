package buildlink

import (
	"path/filepath"
	"strings"
	"testing"

	"tetra_language/compiler/internal/format/tobj"
	"tetra_language/compiler/internal/frontend"
	"tetra_language/compiler/internal/module"
	"tetra_language/compiler/internal/physicalabi"
	"tetra_language/compiler/internal/semantics"
)

func TestValidateInterfaceSymbolCallABIDigest(t *testing.T) {
	want := "sha256:2123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef"
	wantBytes, err := tobj.ParseContractDigest(want)
	if err != nil {
		t.Fatalf("ParseContractDigest: %v", err)
	}
	expectation := &callABIExpectation{digest: want}
	base := tobj.Symbol{
		Name:             "lib.relay",
		HasCallABIDigest: true,
		CallABIDigest:    wantBytes,
	}
	current := &tobj.Object{Version: tobj.CurrentObjectVersion()}
	if err := validateInterfaceSymbolCallABIDigest("lib", "lib.relay", expectation, base, current, "lib.tobj"); err != nil {
		t.Fatalf("matching call ABI digest: %v", err)
	}

	missing := base
	missing.HasCallABIDigest = false
	if err := validateInterfaceSymbolCallABIDigest("lib", "lib.relay", expectation, missing, current, "lib.tobj"); err == nil ||
		!strings.Contains(err.Error(), "missing call ABI digest") {
		t.Fatalf("missing call ABI digest error = %v", err)
	}

	tampered := base
	tampered.CallABIDigest[0] ^= 0xff
	if err := validateInterfaceSymbolCallABIDigest("lib", "lib.relay", expectation, tampered, current, "lib.tobj"); err == nil ||
		!strings.Contains(err.Error(), "call ABI digest mismatch") {
		t.Fatalf("tampered call ABI digest error = %v", err)
	}

	previous := &tobj.Object{Version: 6}
	if err := validateInterfaceSymbolCallABIDigest("lib", "lib.relay", expectation, base, previous, "lib.tobj"); err == nil ||
		!strings.Contains(err.Error(), "previous-version object") {
		t.Fatalf("previous-version call ABI error = %v", err)
	}
}

func TestReadLinkObjectsRejectsDynamicImportsOutsideTrustedRuntimePath(t *testing.T) {
	path := filepath.Join(t.TempDir(), "untrusted-dynamic-import.tobj")
	obj := &tobj.Object{
		Target: "linux-x64",
		Module: "app.untrusted",
		Code:   []byte{0, 0, 0, 0},
		Relocs: []tobj.Reloc{{
			At:   0,
			Kind: tobj.RelocImportCallRel32,
			Name: "libc.so.6:write",
		}},
	}
	if err := tobj.WriteObject(path, obj); err != nil {
		t.Fatalf("WriteObject: %v", err)
	}
	if _, err := ReadLinkObjects([]string{path}, "linux-x64"); err == nil ||
		!strings.Contains(err.Error(), "dynamic import relocations are trusted-runtime-only") {
		t.Fatalf("ReadLinkObjects dynamic import error = %v", err)
	}
}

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

func TestValidateInterfaceImplementationSymbolsInheritedMemoryCallABIV3(t *testing.T) {
	const (
		moduleName = "math.core"
		fnName     = "memory_id"
		fullName   = moduleName + "." + fnName
	)
	sig := trivialSig()
	sig.Effects = []string{"mem"}
	types := map[string]*semantics.TypeInfo{
		"i32": {Name: "i32", Kind: semantics.TypeI32, SlotCount: 1},
	}
	abi, err := physicalabi.DeriveLinuxX64FunctionV3(
		fullName, sig, types, nil, physicalabi.LinuxX64TetraFunctionV3,
	)
	if err != nil {
		t.Fatalf("DeriveLinuxX64FunctionV3: %v", err)
	}
	digest, err := tobj.ParseContractDigest(abi.Digest)
	if err != nil {
		t.Fatalf("ParseContractDigest: %v", err)
	}
	symbol := symbolForContract(t, fullName, sig)
	symbol.ParamSlots = abi.PhysicalParamSlots
	symbol.ReturnSlots = abi.ResultSlotCount
	symbol.HasCallABIDigest = true
	symbol.CallABIDigest = digest
	world := interfaceWorld(moduleName, fnName)
	checked := &semantics.CheckedProgram{
		FuncSigs: map[string]semantics.FuncSig{fullName: sig},
		Types:    types,
	}
	object := implementationObject(symbol)
	opt := InterfaceValidationOptions{InheritedMemoryCallABIV3: true}
	if err := ValidateInterfaceImplementationSymbolsWithOptions(
		world, checked, moduleName, object, "math.core.tobj", opt,
	); err != nil {
		t.Fatalf("v3 matching implementation: %v", err)
	}
	t.Run("allocation-memory-effects", func(t *testing.T) {
		allocationSig := trivialSig()
		allocationSig.Effects = []string{"alloc", "mem"}
		allocationABI, err := physicalabi.DeriveLinuxX64FunctionV3(
			fullName, allocationSig, types, nil, physicalabi.LinuxX64TetraFunctionV3,
		)
		if err != nil {
			t.Fatal(err)
		}
		allocationDigest, err := tobj.ParseContractDigest(allocationABI.Digest)
		if err != nil {
			t.Fatal(err)
		}
		allocationSymbol := symbolForContract(t, fullName, allocationSig)
		allocationSymbol.ParamSlots = allocationABI.PhysicalParamSlots
		allocationSymbol.ReturnSlots = allocationABI.ResultSlotCount
		allocationSymbol.HasCallABIDigest = true
		allocationSymbol.CallABIDigest = allocationDigest
		allocationProgram := &semantics.CheckedProgram{
			FuncSigs: map[string]semantics.FuncSig{fullName: allocationSig}, Types: types,
		}
		if err := ValidateInterfaceImplementationSymbolsWithOptions(
			world, allocationProgram, moduleName, implementationObject(allocationSymbol),
			"math.core.tobj", opt,
		); err != nil {
			t.Fatalf("matching allocation V3 import: %v", err)
		}
	})

	missing := symbol
	missing.HasCallABIDigest = false
	if err := ValidateInterfaceImplementationSymbolsWithOptions(
		world, checked, moduleName, implementationObject(missing), "math.core.tobj", opt,
	); err == nil || !strings.Contains(err.Error(), "missing call ABI digest") {
		t.Fatalf("v3 missing digest error = %v", err)
	}
	if err := ValidateInterfaceImplementationSymbols(
		world, checked, moduleName, object, "math.core.tobj",
	); err == nil || !strings.Contains(err.Error(), "signature mismatch") {
		t.Fatalf("v2 default accepted v3 symbol: %v", err)
	}
	for name, change := range map[string]func(*semantics.FuncSig){
		"extra-effect": func(s *semantics.FuncSig) { s.Effects = []string{"actors", "mem"} },
		"effect-order": func(s *semantics.FuncSig) { s.Effects = []string{"mem", "alloc"} },
		"inout":        func(s *semantics.FuncSig) { s.ParamOwnership = []string{"inout"} },
		"aggregate":    func(s *semantics.FuncSig) { s.ParamTypes = []string{"[]u8"} },
		"throws":       func(s *semantics.FuncSig) { s.ThrowsType = "Unknown" },
	} {
		t.Run(name, func(t *testing.T) {
			unsupported := trivialSig()
			unsupported.Effects = []string{"mem"}
			change(&unsupported)
			unsupportedProgram := &semantics.CheckedProgram{
				FuncSigs: map[string]semantics.FuncSig{fullName: unsupported}, Types: types,
			}
			err := ValidateInterfaceImplementationSymbolsWithOptions(
				world, unsupportedProgram, moduleName, object, "math.core.tobj", opt,
			)
			if err == nil || !strings.Contains(err.Error(), "inherited memory CallABI v3") {
				t.Fatalf("unsupported V3 import did not fail at the scalar boundary: %v", err)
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
					ContractDigest:    contractDigestBytes(t, "math.core.borrow_id", borrowReturnSig()),
				},
				{
					Name:              "math.core.borrow_id",
					Offset:            0,
					HasContractDigest: true,
					ContractDigest:    contractDigestBytes(t, "math.core.borrow_id", trivialSig()),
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
