package x64core

import (
	"fmt"

	"tetra_language/compiler/internal/backend/x64"
	"tetra_language/compiler/internal/backend/x64abi"
	"tetra_language/compiler/internal/backend/x64obj"
	"tetra_language/compiler/internal/ir"
	"tetra_language/compiler/internal/runtimeabi"
)

// This is the exact code emitted by lower.emitBudgetFailureHandler. Other
// scalar traps, consent denials and ordinary heap functions keep their ABI.
const islandTerminalBudgetCodeV2 int32 = 0x5001

func emitIslandTerminalBudgetV2(
	e *x64.Emitter, abi x64abi.ABI, fn ir.IRFunc, index int, depth *int,
	data *[][]byte, leas *[]x64obj.LeaPatch, opt x64.CodegenOptions,
) (bool, error) {
	if !fn.ExplicitMemoryRuntimeV2 || !fn.NativeIslandCapabilityV2 ||
		!usesNativeIslandCapabilityV2(abi, opt) ||
		!hasIslandTerminalBudgetAuthorityV2(fn) || !fn.Policy.HasBudget ||
		fn.Policy.FailLabel < 0 || index < 2 || index+1 >= len(fn.Instrs) {
		return false, nil
	}
	label, code := fn.Instrs[index-2], fn.Instrs[index-1]
	call, terminal := fn.Instrs[index], fn.Instrs[index+1]
	if label.Kind != ir.IRLabel || label.Label != fn.Policy.FailLabel ||
		code.Kind != ir.IRConstI32 || code.Imm != islandTerminalBudgetCodeV2 ||
		call.Kind != ir.IRCall || call.Name != runtimeabi.ScalarTrapSymbolV1 ||
		call.ArgSlots != 1 || call.RetSlots != 0 ||
		terminal.Kind != ir.IRJmp || terminal.Label != fn.Policy.FailLabel {
		return false, nil
	}
	sysv, ok := abi.(*x64abi.SysVUnix)
	if !ok || sysv.SysWrite != 1 || e == nil || depth == nil ||
		data == nil || leas == nil || *depth != 1 {
		return true, fmt.Errorf("x64 Island budget trap: invalid terminal emission state")
	}
	// Keep the frozen unknown-code diagnostic and process-terminal exit. No
	// foreign scalar helper enters a closed Island source. No release is added
	// to the verified release plan, and the following IR loop remains intact.
	diagnostic := runtimeabi.ScalarTrapContractV1().UnknownCodeDiagnostic
	dataIndex := len(*data)
	*data = append(*data, diagnostic)
	e.PopRax()
	*depth--
	*leas = append(*leas, x64obj.LeaPatch{At: e.LeaRsiRipDisp(), DataIndex: dataIndex})
	e.MovEdxImm32(uint32(len(diagnostic)))
	e.MovEdiImm32(2)
	e.MovEaxImm32(1)
	e.Syscall()
	e.MovEdiImm32(runtimeabi.ScalarTrapExitEquivalentV1)
	e.MovEaxImm32(231) // Linux x64 exit_group, including every process thread.
	e.Syscall()
	e.Emit(0x0f, 0x0b) // A returned exit must never reach user code.
	return true, nil
}

func hasIslandTerminalBudgetAuthorityV2(fn ir.IRFunc) bool {
	if hasIslandCapabilityOperationsV2(fn) {
		return true
	}
	// A relay can carry verified Island result authority without allocating or
	// dropping a capability itself. Ordinary heap results do not qualify.
	for _, instr := range fn.Instrs {
		slots, role := instr.RetSlots, "produce"
		if instr.Kind == ir.IRReturn {
			slots, role = fn.ReturnSlots, "transfer"
		} else if instr.Kind != ir.IRCall {
			continue
		}
		for _, result := range instr.IslandResultPlansV2 {
			ref := result.Plan
			if result.Slot >= 0 && result.Slot < slots && ref.Role == role &&
				ref.DescriptorAction == "release_island" && ref.EarlyReleaseSafe &&
				ref.PlanID != "" && ref.PlanDigest != "" && ref.ActionID != "" &&
				ref.ActionSource != "" && ref.BindingID != "" &&
				ref.BindingDigest != "" && ref.DescriptorID != "" {
				return true
			}
		}
	}
	return false
}
