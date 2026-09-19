package buildruntime

import (
	"fmt"

	"tetra_language/compiler/internal/ir"
	"tetra_language/compiler/internal/runtimeabi"
)

const MemoryRuntimeV2EntrySymbol = "__tetra_memrt_entry_v2"

// BuildMemoryRuntimeV2EntryFuncs returns the generated process entry and the
// process binding accessor. Both functions must be compiled into one object:
// init writes the object-private 16-byte binding record and the accessor
// exports it as (domain_handle, allocator_authority) to every other object.
//
// The entry is the generated coordinator of tetra.memrt.lifecycle-binding.v1:
// after the main worker detached it calls the standalone exit coordinator
// exactly once on the retained main thread. That routine performs the final
// trim, the ACTIVE_NONE1 -> QUIESCING_COORDINATOR1 release CAS, the freeze
// transaction, the freeze coordinator, the plan-driven shutdown and the
// post-root seal; the entry never calls __tetra_memory_shutdown_v2 directly.
func BuildMemoryRuntimeV2EntryFuncs(mainName string) (ir.IRFunc, ir.IRFunc, error) {
	return BuildMemoryRuntimeV2EntryFuncsWithBinding(mainName, false)
}

// BuildMemoryRuntimeV2EntryFuncsWithBinding also forwards the exact process
// binding to a v3 memory main. The accessor remains the only root source of
// this pair; ordinary lowered functions inherit locals zero and one instead.
func BuildMemoryRuntimeV2EntryFuncsWithBinding(
	mainName string,
	mainUsesInheritedMemoryBinding bool,
) (ir.IRFunc, ir.IRFunc, error) {
	if mainName == "" || mainName == MemoryRuntimeV2EntrySymbol ||
		mainName == runtimeabi.MemoryRuntimeV2ProcessBindingSymbol {
		return ir.IRFunc{}, ir.IRFunc{}, fmt.Errorf(
			"memory runtime v2 entry requires user main",
		)
	}
	const (
		statusLocal = iota
		authorityLocal
		tlsLocal
		resultLocal
		exitStatusLocal
		domainLocal
	)
	const (
		initOK = iota
		attachOK
		detachOK
		exitOK
	)
	call := func(name string, args int, returns int) ir.IRInstr {
		return ir.IRInstr{
			Kind:     ir.IRCall,
			Name:     name,
			ArgSlots: args,
			RetSlots: returns,
		}
	}
	entry := ir.IRFunc{
		Name:        MemoryRuntimeV2EntrySymbol,
		LocalSlots:  5,
		ReturnSlots: 1,
		Instrs: []ir.IRInstr{
			// init(out16) fills the binding record; the status is the only return.
			{Kind: ir.IRMemoryV2Init},
			{Kind: ir.IRStoreLocal, Local: statusLocal},
			{Kind: ir.IRLoadLocal, Local: statusLocal},
			{Kind: ir.IRJmpIfZero, Label: initOK},
			{Kind: ir.IRConstI32, Imm: 2},
			{Kind: ir.IRReturn},
			{Kind: ir.IRLabel, Label: initOK},
			{Kind: ir.IRConstI32, Imm: 1},
			// worker_attach receives the exact process domain from the binding.
			{Kind: ir.IRMemoryV2ProcessBinding},
			{Kind: ir.IRStoreLocal, Local: authorityLocal},
		},
	}
	if mainUsesInheritedMemoryBinding {
		entry.LocalSlots++
		entry.Instrs = append(entry.Instrs,
			ir.IRInstr{Kind: ir.IRStoreLocal, Local: domainLocal},
			ir.IRInstr{Kind: ir.IRLoadLocal, Local: domainLocal},
		)
	}
	entry.Instrs = append(entry.Instrs, []ir.IRInstr{
		{Kind: ir.IRConstI32, Imm: 0},
		{Kind: ir.IRConstI32, Imm: 0},
		{Kind: ir.IRConstI32, Imm: 1},
		call(runtimeabi.MemoryRuntimeWorkerAttachV2Symbol, 5, 2),
		{Kind: ir.IRStoreLocal, Local: tlsLocal},
		{Kind: ir.IRStoreLocal, Local: statusLocal},
		{Kind: ir.IRLoadLocal, Local: statusLocal},
		{Kind: ir.IRJmpIfZero, Label: attachOK},
		// A failed attach leaves the process ACTIVE with no worker: the
		// exit coordinator still owns the only teardown path.
		call(runtimeabi.MemoryRuntimeV2ExitCoordinatorSymbol, 0, 1),
		{Kind: ir.IRStoreLocal, Local: statusLocal},
		{Kind: ir.IRConstI32, Imm: 2},
		{Kind: ir.IRReturn},
		{Kind: ir.IRLabel, Label: attachOK},
		// A v3 memory main receives the initialized pair directly from the
		// generated root adapter. No ordinary source function may materialize it.
	}...)
	mainCall := call(mainName, 0, 1)
	if mainUsesInheritedMemoryBinding {
		entry.Instrs = append(entry.Instrs,
			ir.IRInstr{Kind: ir.IRLoadLocal, Local: domainLocal},
			ir.IRInstr{Kind: ir.IRLoadLocal, Local: authorityLocal},
		)
		mainCall.ArgSlots = 2
	}
	entry.Instrs = append(entry.Instrs, []ir.IRInstr{
		mainCall,
		{Kind: ir.IRStoreLocal, Local: resultLocal},
		{Kind: ir.IRLoadLocal, Local: tlsLocal},
		{Kind: ir.IRConstI32, Imm: 1},
		call(runtimeabi.MemoryRuntimeWorkerDetachV2Symbol, 2, 1),
		{Kind: ir.IRStoreLocal, Local: statusLocal},
		// The exit coordinator runs even after a failed detach so the
		// process never returns with a claimed root; a non-OK stage is
		// fatal70 inside the coordinator, so its status is OK or the
		// terminal SHUT_DOWN answer of a repeated call.
		call(runtimeabi.MemoryRuntimeV2ExitCoordinatorSymbol, 0, 1),
		{Kind: ir.IRStoreLocal, Local: exitStatusLocal},
		{Kind: ir.IRLoadLocal, Local: statusLocal},
		{Kind: ir.IRJmpIfZero, Label: detachOK},
		{Kind: ir.IRConstI32, Imm: 2},
		{Kind: ir.IRReturn},
		{Kind: ir.IRLabel, Label: detachOK},
		{Kind: ir.IRLoadLocal, Local: exitStatusLocal},
		{Kind: ir.IRJmpIfZero, Label: exitOK},
		{Kind: ir.IRConstI32, Imm: 2},
		{Kind: ir.IRReturn},
		{Kind: ir.IRLabel, Label: exitOK},
		{Kind: ir.IRLoadLocal, Local: resultLocal},
		{Kind: ir.IRReturn},
	}...)
	binding := ir.IRFunc{
		Name:        runtimeabi.MemoryRuntimeV2ProcessBindingSymbol,
		ReturnSlots: 2,
		Instrs: []ir.IRInstr{
			{Kind: ir.IRMemoryV2ProcessBinding},
			{Kind: ir.IRReturn},
		},
	}
	return entry, binding, nil
}
