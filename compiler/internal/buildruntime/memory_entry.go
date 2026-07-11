package buildruntime

import (
	"fmt"

	"tetra_language/compiler/internal/ir"
	"tetra_language/compiler/internal/runtimeabi"
)

const MemoryRuntimeV2EntrySymbol = "__tetra_memrt_entry_v2"

func BuildMemoryRuntimeV2EntryFunc(mainName string) (ir.IRFunc, error) {
	if mainName == "" || mainName == MemoryRuntimeV2EntrySymbol {
		return ir.IRFunc{}, fmt.Errorf("memory runtime v2 entry requires user main")
	}
	const (
		processDomainLocal = iota
		statusLocal
		tlsLocal
		resultLocal
		shutdownStatusLocal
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
	return ir.IRFunc{
		Name:        MemoryRuntimeV2EntrySymbol,
		LocalSlots:  5,
		ReturnSlots: 1,
		Instrs: []ir.IRInstr{
			call(runtimeabi.MemoryRuntimeInitV2Symbol, 0, 2),
			{Kind: ir.IRStoreLocal, Local: processDomainLocal},
			{Kind: ir.IRStoreLocal, Local: statusLocal},
			{Kind: ir.IRLoadLocal, Local: statusLocal},
			{Kind: ir.IRJmpIfZero, Label: initOK},
			{Kind: ir.IRConstI32, Imm: 2},
			{Kind: ir.IRReturn},
			{Kind: ir.IRLabel, Label: initOK},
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
			call(mainName, 0, 1),
			{Kind: ir.IRStoreLocal, Local: resultLocal},
			{Kind: ir.IRLoadLocal, Local: tlsLocal},
			{Kind: ir.IRConstI32, Imm: 1},
			call(runtimeabi.MemoryRuntimeWorkerDetachV2Symbol, 2, 1),
			{Kind: ir.IRStoreLocal, Local: statusLocal},
			call(runtimeabi.MemoryRuntimeShutdownV2Symbol, 0, 1),
			{Kind: ir.IRStoreLocal, Local: shutdownStatusLocal},
			{Kind: ir.IRLoadLocal, Local: statusLocal},
			{Kind: ir.IRJmpIfZero, Label: detachOK},
			{Kind: ir.IRConstI32, Imm: 2},
			{Kind: ir.IRReturn},
			{Kind: ir.IRLabel, Label: detachOK},
			{Kind: ir.IRLoadLocal, Local: shutdownStatusLocal},
			{Kind: ir.IRJmpIfZero, Label: shutdownOK},
			{Kind: ir.IRConstI32, Imm: 2},
			{Kind: ir.IRReturn},
			{Kind: ir.IRLabel, Label: shutdownOK},
			{Kind: ir.IRLoadLocal, Local: resultLocal},
			{Kind: ir.IRReturn},
		},
	}, nil
}
