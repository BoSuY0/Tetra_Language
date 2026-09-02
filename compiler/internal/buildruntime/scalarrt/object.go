package scalarrt

import (
	"bytes"
	"fmt"
	"strings"

	"tetra_language/compiler/internal/format/tobj"
	"tetra_language/compiler/internal/runtimeabi"
)

func ValidateObject(obj *tobj.Object) error {
	contract := runtimeabi.ScalarTrapContractV1()
	if obj == nil {
		return fmt.Errorf("SCALARRT1001 scalar trap provider is nil")
	}
	switch obj.Target {
	case "linux-x64", "windows-x64", "macos-x64", "linux-x32", "linux-x86":
	default:
		return fmt.Errorf(
			"SCALARRT1002 unsupported scalar trap provider target = %q",
			obj.Target,
		)
	}
	if obj.Module != runtimeabi.ScalarTrapRuntimeModuleV1 {
		return fmt.Errorf(
			"SCALARRT1003 scalar trap provider module = %q",
			obj.Module,
		)
	}
	if len(obj.Code) == 0 {
		return fmt.Errorf("SCALARRT1004 scalar trap provider has no code")
	}
	wantData := make([]byte, 0, len(contract.UnknownCodeDiagnostic)+
		len(contract.IntegerDivideByZeroDiagnostic)+len(contract.ReturnedDiagnostic))
	wantData = append(wantData, contract.UnknownCodeDiagnostic...)
	wantData = append(wantData, contract.IntegerDivideByZeroDiagnostic...)
	wantData = append(wantData, contract.ReturnedDiagnostic...)
	if !bytes.Equal(obj.Data, wantData) {
		return fmt.Errorf("SCALARRT1013 scalar trap diagnostic data mismatch")
	}
	returnedOffset := uint32(len(contract.UnknownCodeDiagnostic) +
		len(contract.IntegerDivideByZeroDiagnostic))
	returnedRefs := 0
	for _, reloc := range obj.Relocs {
		if reloc.Addend != returnedOffset {
			continue
		}
		switch obj.Target {
		case "linux-x86":
			if reloc.Kind == tobj.RelocDataAbs32 {
				returnedRefs++
			}
		default:
			if reloc.Kind == tobj.RelocDataDisp32 {
				returnedRefs++
			}
		}
	}
	if returnedRefs != 2 {
		return fmt.Errorf(
			"SCALARRT1014 scalar trap returned-diagnostic refs = %d, want 2",
			returnedRefs,
		)
	}
	count := 0
	for _, symbol := range obj.Symbols {
		if strings.HasPrefix(symbol.Name, "__tetra_scalar_") &&
			symbol.Name != contract.Symbol {
			return fmt.Errorf("SCALARRT1005 unknown scalar runtime symbol %q", symbol.Name)
		}
		if symbol.Name != contract.Symbol {
			continue
		}
		count++
		if !symbol.HasSignature || symbol.ParamSlots != contract.ParamSlots ||
			symbol.ReturnSlots != contract.ReturnSlots {
			return fmt.Errorf("SCALARRT1006 scalar trap signature mismatch")
		}
		if !symbol.HasContractDigest || symbol.ContractDigest != contract.DigestBytes {
			return fmt.Errorf("SCALARRT1007 scalar trap contract digest mismatch")
		}
		if int(symbol.Offset) >= len(obj.Code) {
			return fmt.Errorf("SCALARRT1008 scalar trap symbol offset is out of bounds")
		}
	}
	if count != 1 {
		return fmt.Errorf("SCALARRT1009 scalar trap provider count = %d, want 1", count)
	}
	return nil
}
