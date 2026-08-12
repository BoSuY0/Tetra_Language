package buildruntime

import (
	"fmt"

	"tetra_language/compiler/internal/ir"
	"tetra_language/compiler/internal/runtimeabi"
)

const MemoryRuntimeV2EntrySymbol = "__tetra_memrt_entry_v2"

func BuildMemoryRuntimeV2EntryFunc(mainName string, mainParamSlots ...int) (ir.IRFunc, error) {
	if mainName == "" || mainName == MemoryRuntimeV2EntrySymbol {
		return ir.IRFunc{}, fmt.Errorf("memory runtime v2 entry requires user main")
	}
	mainArgs := 0
	if len(mainParamSlots) > 1 {
		return ir.IRFunc{}, fmt.Errorf("memory runtime v2 entry accepts one main ABI arity")
	}
	if len(mainParamSlots) == 1 {
		mainArgs = mainParamSlots[0]
	}
	if mainArgs != 0 && mainArgs != 2 {
		return ir.IRFunc{}, fmt.Errorf(
			"memory runtime v2 main ABI arity is %d, want 0 or 2",
			mainArgs,
		)
	}
	const (
		processDomainLocal = iota
		allocatorAuthorityLocal
		statusLocal
		tlsLocal
		resultLocal
		shutdownStatusLocal
		initAuthorityScratchLocal
		initDomainScratchLocal
	)
	const (
		initOK = iota
		attachOK
		detachOK
		shutdownOK
	)
	call := func(name string, args int, returns int) ir.IRInstr {
		return ir.IRInstr{
			Kind:     ir.IRCall,
			Name:     name,
			ArgSlots: args,
			RetSlots: returns,
		}
	}
	instrs := []ir.IRInstr{
		{Kind: ir.IRLocalAddr, Local: initDomainScratchLocal},
		call(runtimeabi.MemoryRuntimeInitV2Symbol, 1, 1),
		{Kind: ir.IRStoreLocal, Local: statusLocal},
		{Kind: ir.IRLoadLocal, Local: statusLocal},
		{Kind: ir.IRJmpIfZero, Label: initOK},
		{Kind: ir.IRConstI32, Imm: 2},
		{Kind: ir.IRReturn},
		{Kind: ir.IRLabel, Label: initOK},
		{Kind: ir.IRLoadLocal, Local: initDomainScratchLocal},
		{Kind: ir.IRStoreLocal, Local: processDomainLocal},
		{Kind: ir.IRLoadLocal, Local: initAuthorityScratchLocal},
		{Kind: ir.IRStoreLocal, Local: allocatorAuthorityLocal},
		{Kind: ir.IRConstI32, Imm: 1},
		{Kind: ir.IRLoadLocal, Local: processDomainLocal},
		{Kind: ir.IRConstI32, Imm: 0},
		{Kind: ir.IRConstI32, Imm: 0},
		{Kind: ir.IRConstI32, Imm: 1},
		call(runtimeabi.MemoryRuntimeWorkerAttachV2Symbol, 5, 2),
		{Kind: ir.IRStoreLocal, Local: tlsLocal},
		{Kind: ir.IRStoreLocal, Local: statusLocal},
		{Kind: ir.IRLoadLocal, Local: statusLocal},
		{Kind: ir.IRJmpIfZero, Label: attachOK},
		call(runtimeabi.MemoryRuntimeShutdownV2Symbol, 0, 1),
		{Kind: ir.IRStoreLocal, Local: statusLocal},
		{Kind: ir.IRConstI32, Imm: 2},
		{Kind: ir.IRReturn},
		{Kind: ir.IRLabel, Label: attachOK},
	}
	if mainArgs == 2 {
		instrs = append(instrs,
			ir.IRInstr{Kind: ir.IRLoadLocal, Local: processDomainLocal},
			ir.IRInstr{Kind: ir.IRLoadLocal, Local: allocatorAuthorityLocal},
		)
	}
	instrs = append(instrs,
		call(mainName, mainArgs, 1),
		ir.IRInstr{Kind: ir.IRStoreLocal, Local: resultLocal},
		ir.IRInstr{Kind: ir.IRLoadLocal, Local: tlsLocal},
		ir.IRInstr{Kind: ir.IRConstI32, Imm: 1},
		call(runtimeabi.MemoryRuntimeWorkerDetachV2Symbol, 2, 1),
		ir.IRInstr{Kind: ir.IRStoreLocal, Local: statusLocal},
		call(runtimeabi.MemoryRuntimeShutdownV2Symbol, 0, 1),
		ir.IRInstr{Kind: ir.IRStoreLocal, Local: shutdownStatusLocal},
		ir.IRInstr{Kind: ir.IRLoadLocal, Local: statusLocal},
		ir.IRInstr{Kind: ir.IRJmpIfZero, Label: detachOK},
		ir.IRInstr{Kind: ir.IRConstI32, Imm: 2},
		ir.IRInstr{Kind: ir.IRReturn},
		ir.IRInstr{Kind: ir.IRLabel, Label: detachOK},
		ir.IRInstr{Kind: ir.IRLoadLocal, Local: shutdownStatusLocal},
		ir.IRInstr{Kind: ir.IRJmpIfZero, Label: shutdownOK},
		ir.IRInstr{Kind: ir.IRConstI32, Imm: 2},
		ir.IRInstr{Kind: ir.IRReturn},
		ir.IRInstr{Kind: ir.IRLabel, Label: shutdownOK},
		ir.IRInstr{Kind: ir.IRLoadLocal, Local: resultLocal},
		ir.IRInstr{Kind: ir.IRReturn},
	)
	return ir.IRFunc{
		Name:        MemoryRuntimeV2EntrySymbol,
		LocalSlots:  8,
		ReturnSlots: 1,
		Instrs:      instrs,
	}, nil
}
