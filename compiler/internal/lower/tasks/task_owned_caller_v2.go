package tasks

import (
	"crypto/sha256"
	"encoding/hex"
	"hash/fnv"

	"tetra_language/compiler/internal/callabi"
	"tetra_language/compiler/internal/ir"
	"tetra_language/compiler/internal/runtimeabi"
	"tetra_language/compiler/internal/semantics"
)

// LowerOwnedCallerAdaptersV2 emits the physical spawn/join/drop adapters for
// the closed slice plan. Their handle addresses refer to compiler-owned
// sixteen-byte spans. These are not source builtins or ordinary i32 Tasks.
// The source checker/PLIR must still consume that capability once and register
// the returned owner only on status zero. No such source admission is granted
// by these unselected adapters or their IR/code-generation tests.
func LowerOwnedCallerAdaptersV2(
	checked *semantics.CheckedProgram, plan *OwnedEntryPlanV2,
) ([]ir.IRFunc, error) {
	if err := plan.Verify(checked); err != nil {
		return nil, err
	}
	empty, err := callabi.NewOwnerTokenABIContractV1(nil)
	if err != nil {
		return nil, err
	}
	var functions []ir.IRFunc
	for _, operation := range []struct {
		name, native  string
		results, args int
		join          bool
	}{
		{"spawn", runtimeabi.TaskOwnedSpawnV2Symbol, 1, 4, false},
		{"join", runtimeabi.TaskOwnedAcquireSliceV2Symbol, 4, 3, true},
		{"drop", runtimeabi.TaskOwnedDropV2Symbol, 1, 3, false},
	} {
		digest := func(suffix string) string {
			bytes := sha256.Sum256([]byte("schema=tetra.task-owned-caller-adapter.v2\n" +
				"entry=" + plan.entry.EntryDigest + "\noperation=" + operation.name + suffix + "\n"))
			return "sha256:" + hex.EncodeToString(bytes[:])
		}
		request := callabi.LinuxX64CallABIRequestV3{
			ParamLayouts: []callabi.LinuxX64ParamLayoutV2{
				{Mode: callabi.LinuxX64ParamInputV2, InputValueSlots: 1},
			},
			ParamValueSlots: 1, ResultValueSlots: 1, OwnerTokens: empty,
			RequiresMemDomain: true, LogicalFunctionContractDigest: digest(""),
		}
		if operation.join {
			request.ResultValueSlots = 2
			request.OwnerTokens = plan.workerABI.OwnerTokens
			request.Throws = true // physical status; no owned error carrier
		}
		abi, err := callabi.DeriveLinuxX64CallABIV3(request)
		if err != nil {
			return nil, err
		}
		nativeRequest := request
		nativeRequest.LogicalFunctionContractDigest = digest("/native")
		if operation.name == "spawn" {
			nativeRequest.ParamLayouts = []callabi.LinuxX64ParamLayoutV2{
				{Mode: callabi.LinuxX64ParamInputV2, InputValueSlots: 2},
			}
			nativeRequest.ParamValueSlots = 2
		}
		nativeABI, err := callabi.DeriveLinuxX64CallABIV3(nativeRequest)
		if err != nil {
			return nil, err
		}
		instructions := []ir.IRInstr{{Kind: ir.IRLoadLocal, Local: 0}, {Kind: ir.IRLoadLocal, Local: 1}}
		if operation.name == "spawn" {
			hash := fnv.New32a()
			_, _ = hash.Write([]byte(plan.EntryName()))
			instructions = append(instructions, ir.IRInstr{Kind: ir.IRConstI32, Imm: int32(hash.Sum32())})
		}
		instructions = append(instructions,
			ir.IRInstr{Kind: ir.IRLoadLocal, Local: 2},
			ir.IRInstr{Kind: ir.IRCall, Name: operation.native,
				ArgSlots: operation.args, RetSlots: operation.results,
				CallABIDigest: nativeABI.PhysicalDigest, LogicalCallABIDigest: nativeABI.LogicalDigest,
				RequiresMemDomain: true, MemoryDomainLocal: 0, AllocatorAuthorityLocal: 1,
				RequirementUses: ir.IRRequirementActorTaskOperation},
			ir.IRInstr{Kind: ir.IRReturn})
		functions = append(functions, ir.IRFunc{
			Name: plan.EntryName() + "__" + operation.name, ParamSlots: 3, LocalSlots: 3,
			ReturnSlots: operation.results, ContractDigest: digest(""), RequiresContractDigest: true,
			CallABIDigest: abi.PhysicalDigest, LogicalCallABIDigest: abi.LogicalDigest,
			RequiresCallABIDigest: true, RequiresMemDomain: true,
			MemoryDomainLocal: 0, AllocatorAuthorityLocal: 1, SourceValueBaseLocal: 2,
			ExplicitMemoryRuntimeV2: true, Instrs: instructions,
		})
	}
	return functions, nil
}
