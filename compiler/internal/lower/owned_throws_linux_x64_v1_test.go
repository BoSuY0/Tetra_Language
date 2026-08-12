package lower

import (
	"strings"
	"testing"

	"tetra_language/compiler/internal/callabi"
	"tetra_language/compiler/internal/ir"
)

func TestOwnedThrowsResultAndErrorLowerToStatusLastPhysicalReturns(t *testing.T) {
	checked := checkCallableProgram(t, `
func owned_success() -> []u8 throws []u16
uses alloc, mem:
    let value: []u8 = core.make_u8(3)
    return value

func owned_failure() -> []u8 throws []u16
uses alloc, mem:
    let problem: []u16 = core.make_u16(2)
    throw problem

func main() -> Int:
    return 0
`)
	prog, err := lowerTestProgramWithOptions(checked, Options{
		Target:                   "linux-x64",
		PhysicalOwnerTokenABI:    true,
		CanonicalReleaseLowering: true,
	})
	if err != nil {
		t.Fatalf("lower owned-plus-throws: %v", err)
	}
	if err := VerifyProgram(prog); err != nil {
		t.Fatalf("VerifyProgram: %v", err)
	}
	for _, name := range []string{"owned_success", "owned_failure"} {
		fn := findIRFuncByName(t, prog.Funcs, name)
		if fn.ReturnSlots != 7 {
			t.Fatalf("%s physical return slots = %d, want 7", name, fn.ReturnSlots)
		}
		for _, instr := range fn.Instrs {
			if instr.Kind != ir.IRReturn {
				continue
			}
			if !instr.HasOwnerToken {
				t.Fatalf("%s owned success/error return lost transfer token: %#v", name, instr)
			}
		}
		if len(fn.ReturnScalarKinds) != 7 ||
			fn.ReturnScalarKinds[2] != ir.IRScalarI64V1 ||
			fn.ReturnScalarKinds[5] != ir.IRScalarI64V1 {
			t.Fatalf("%s physical return scalar kinds = %#v", name, fn.ReturnScalarKinds)
		}
	}
}

func TestOwnedThrowsNormalizeCallCapturesResultAndErrorTokensWithoutOldSlotOrder(t *testing.T) {
	lanes, err := callabi.NewOwnerTokenABIContractV1([]callabi.OwnerTokenLaneV1{
		{
			Site: callabi.OwnerTokenLaneSiteResultV1, ParamIndex: callabi.OwnerTokenNoParamV1,
			Kind: callabi.OwnerTokenLaneAuthorityV1,
		},
		{
			Site: callabi.OwnerTokenLaneSiteErrorV1, ParamIndex: callabi.OwnerTokenNoParamV1,
			Kind: callabi.OwnerTokenLaneAuthorityV1,
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	abi, err := callabi.DeriveLinuxX64CallABIV3(callabi.LinuxX64CallABIRequestV3{
		ResultValueSlots:              2,
		ErrorValueSlots:               2,
		Throws:                        true,
		OwnerTokens:                   lanes,
		LogicalFunctionContractDigest: "sha256:" + strings.Repeat("a", 64),
	})
	if err != nil {
		t.Fatal(err)
	}
	if abi.StatusSlot != 6 || abi.ResultSlots[2].Kind != callabi.LinuxX64SlotResultTokenV2 ||
		abi.ResultSlots[5].Kind != callabi.LinuxX64SlotErrorTokenV2 ||
		abi.ResultSlots[6].Kind != callabi.LinuxX64SlotStatusV2 {
		t.Fatalf("status-last owned throw ABI = %#v", abi)
	}
}

func TestOwnedThrowsTryCallNormalizesPhysicalTokensToSourceLayout(t *testing.T) {
	checked := checkCallableProgram(t, `
func owned_success() -> []u8 throws []u16
uses alloc, mem:
    let result: []u8 = core.make_u8(2)
    return result

func relay() -> []u8 throws []u16
uses alloc, mem:
    let value: []u8 = try owned_success()
    return value

func main() -> Int:
    return 0
`)
	prog, err := lowerTestProgramWithOptions(checked, Options{
		Target:                   "linux-x64",
		PhysicalOwnerTokenABI:    true,
		CanonicalReleaseLowering: true,
	})
	if err != nil {
		t.Fatalf("lower owned throw try call: %v", err)
	}
	if err := VerifyProgram(prog); err != nil {
		t.Fatalf("VerifyProgram: %v", err)
	}
}

func TestOwnedThrowsFunctionTypedCallUsesTargetPhysicalCallABI(t *testing.T) {
	checked := checkCallableProgram(t, `
func fail() -> Int throws []u8
uses alloc, mem:
    throw core.make_u8(1)

func invoke(cb: fn() -> Int throws []u8 uses alloc, mem) -> Int throws []u8
uses alloc, mem:
    return try cb()

func driver() -> Int throws []u8
uses alloc, mem:
    return try invoke(fail)

func main() -> Int:
    return 0
`)
	prog, err := lowerTestProgramWithOptions(checked, Options{
		Target:                   "linux-x64",
		PhysicalOwnerTokenABI:    true,
		CanonicalReleaseLowering: true,
	})
	if err != nil {
		t.Fatalf("lower function-typed owned throw: %v", err)
	}
	if err := VerifyProgram(prog); err != nil {
		t.Fatalf("VerifyProgram: %v", err)
	}
	invoke := findIRFuncByName(t, prog.Funcs, "invoke")
	found := false
	for _, instr := range invoke.Instrs {
		if instr.Kind == ir.IRCall && instr.Name == "fail" {
			found = instr.CallABIDigest != "" && instr.LogicalCallABIDigest != "" &&
				instr.RequiresMemDomain
		}
	}
	if !found {
		t.Fatal("function-typed dispatch did not bind physical/logical CallABI and memory domain")
	}
}

func TestOwnedThrowsMultiTargetFunctionTypedCallMergesBranchOwnerTokens(t *testing.T) {
	checked := checkCallableProgram(t, `
func fail_first() -> Int throws []u8
uses alloc, mem:
    throw core.make_u8(1)

func fail_second() -> Int throws []u8
uses alloc, mem:
    throw core.make_u8(2)

func invoke(cb: fn() -> Int throws []u8 uses alloc, mem) -> Int throws []u8
uses alloc, mem:
    return try cb()

func call_first() -> Int throws []u8
uses alloc, mem:
    return try invoke(fail_first)

func call_second() -> Int throws []u8
uses alloc, mem:
    return try invoke(fail_second)

func main() -> Int:
    return 0
`)
	prog, err := lowerTestProgramWithOptions(checked, Options{
		Target:                   "linux-x64",
		PhysicalOwnerTokenABI:    true,
		CanonicalReleaseLowering: true,
	})
	if err != nil {
		t.Fatalf("lower multi-target function-typed owned throw: %v", err)
	}
	if err := VerifyProgram(prog); err != nil {
		t.Fatalf("VerifyProgram: %v", err)
	}
	invoke := findIRFuncByName(t, prog.Funcs, "invoke")
	returnedToken := -1
	for _, instr := range invoke.Instrs {
		if instr.Kind == ir.IRReturn && instr.HasOwnerToken {
			returnedToken = instr.OwnerTokenLocal
			break
		}
	}
	if returnedToken < 0 {
		t.Fatal("multi-target throwing dispatch has no propagated error owner token")
	}
	stores := 0
	for _, instr := range invoke.Instrs {
		if instr.Kind == ir.IRStoreLocal && instr.Local == returnedToken {
			stores++
		}
	}
	if stores < 2 {
		t.Fatalf(
			"multi-target error owner token local %d has %d branch stores, want at least 2: %#v",
			returnedToken,
			stores,
			invoke.Instrs,
		)
	}
}

func TestOwnedThrowsUnsupportedTargetRejectsMissingPhysicalAdapter(t *testing.T) {
	checked := checkCallableProgram(t, `
func relay(value: []u8) -> Int throws []u8:
    throw value

func main() -> Int:
    return 0
`)
	_, err := lowerTestProgramWithOptions(checked, Options{
		Target:                "wasm32-wasi",
		PhysicalOwnerTokenABI: true,
	})
	if err == nil || !strings.Contains(err.Error(), "no physical adapter") ||
		!strings.Contains(err.Error(), "owner-token CallABI v3") {
		t.Fatalf("unsupported owned-throw target error = %v", err)
	}
}
