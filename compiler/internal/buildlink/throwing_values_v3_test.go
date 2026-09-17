package buildlink

import (
	"strings"
	"testing"

	"tetra_language/compiler/internal/format/tobj"
	"tetra_language/compiler/internal/physicalabi"
	"tetra_language/compiler/internal/semantics"
)

func TestInterfaceInheritedThrowingValuesV3(t *testing.T) {
	const moduleName, fnName = "math.core", "memory_throw"
	const fullName = moduleName + "." + fnName
	sig := trivialSig()
	sig.Effects = []string{"mem"}
	sig.ThrowsType = "i32"
	sig.ReturnSlots = 2 // The checked compact source envelope.
	types := map[string]*semantics.TypeInfo{
		"i32": {Name: "i32", Kind: semantics.TypeI32, SlotCount: 1},
	}
	abi, err := physicalabi.DeriveLinuxX64CheckedFunctionV3(
		fullName, sig, types, nil, physicalabi.LinuxX64TetraFunctionV3,
	)
	if err != nil {
		t.Fatal(err)
	}
	if abi.ResultSlotCount != 3 {
		t.Fatalf("physical throwing width: %d", abi.ResultSlotCount)
	}
	symbol := symbolForContract(t, fullName, sig)
	symbol.ParamSlots, symbol.ReturnSlots = abi.PhysicalParamSlots, abi.ResultSlotCount
	symbol.HasCallABIDigest = true
	symbol.CallABIDigest, err = tobj.ParseContractDigest(abi.Digest)
	if err != nil {
		t.Fatal(err)
	}
	checked := &semantics.CheckedProgram{
		FuncSigs: map[string]semantics.FuncSig{fullName: sig}, Types: types,
	}
	for name, mutate := range map[string]func(*tobj.Symbol){
		"valid":         func(*tobj.Symbol) {},
		"compact-width": func(s *tobj.Symbol) { s.ReturnSlots = 2 },
		"double-error":  func(s *tobj.Symbol) { s.ReturnSlots = 4 },
		"missing-pair":  func(s *tobj.Symbol) { s.ParamSlots -= 2 },
		"wrong-digest":  func(s *tobj.Symbol) { s.CallABIDigest[0] ^= 1 },
		"no-digest":     func(s *tobj.Symbol) { s.HasCallABIDigest = false },
	} {
		t.Run(name, func(t *testing.T) {
			candidate := symbol
			mutate(&candidate)
			err := ValidateInterfaceImplementationSymbolsWithOptions(
				interfaceWorld(moduleName, fnName), checked, moduleName,
				implementationObject(candidate), "math.core.tobj",
				InterfaceValidationOptions{InheritedMemoryCallABIV3: true},
			)
			if (err == nil) != (name == "valid") {
				t.Fatalf("throwing interface validation: %v", err)
			}
		})
	}
	sig.ReturnSlots = 1
	checked.FuncSigs[fullName] = sig
	err = ValidateInterfaceImplementationSymbolsWithOptions(
		interfaceWorld(moduleName, fnName), checked, moduleName,
		implementationObject(symbol), "math.core.tobj",
		InterfaceValidationOptions{InheritedMemoryCallABIV3: true},
	)
	if err == nil || !strings.Contains(err.Error(), "inconsistent checked throwing slots") {
		t.Fatalf("accepted malformed checked interface: %v", err)
	}
}
