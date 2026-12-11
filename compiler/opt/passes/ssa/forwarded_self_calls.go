package ssa

import (
	"tetra_language/compiler/ir/model"
	"tetra_language/compiler/ir/ssair"
)

// Convert a self call into a loop when its result is copied to private
// source slots and returned unchanged. An inout parameter can use this ABI
// even if the source function returns void.
func loopForwardedSelfCalls(fn *ssair.NativeFunction) {
	body := &fn.Source.Body
	if body.ReturnSlots == 0 || body.ReturnSlots > body.ParamSlots || body.ParamSlots > 64 ||
		body.LocalSlots < body.ParamSlots || len(fn.Blocks) < 2 || len(fn.Blocks[0].Inputs) != 0 ||
		len(body.OwnedParams) != 0 || body.RequiresPrivacyContext ||
		body.Policy.HasBudget || body.Policy.HasConsent || body.ExportABI != nil ||
		body.Driver.Naked || body.Driver.Interrupt {
		return
	}
	base := body.SourceValueBaseLocal
	if body.RequiresMemDomain {
		if base != 2 || body.MemoryDomainLocal != 0 || body.AllocatorAuthorityLocal != 1 {
			return
		}
	} else if base != 0 {
		return
	}

	entryLabel, selfCall := 0, false
	for i := range body.Instrs {
		in := &body.Instrs[i]
		if !ir.UsesOnlyExplicitLocals(in, body) || in.Volatile ||
			in.Kind == ir.IRStoreLocal && in.Local < base {
			return
		}
		if in.Kind == ir.IRCall {
			if in.RequiresMemDomain != body.RequiresMemDomain ||
				in.RequiresPrivacyContext || in.ReacquiresProcessRootMemoryBinding {
				return
			}
			selfCall = true
		}
		if in.Kind == ir.IRLabel {
			entryLabel = max(entryLabel, in.Label+1)
		}
	}
	if !selfCall {
		return
	}
	removeDeadValues(fn)
	var changed bool
	for i := range fn.Blocks {
		b := &fn.Blocks[i]
		if len(b.Edges) != 1 || len(b.Edges[0].Args) != 0 ||
			b.Edges[0].To != i+1 || len(b.Instructions) <= body.ReturnSlots {
			continue
		}
		exit := fn.Blocks[i+1].Instructions
		for len(exit) > 0 && fn.Encoding(&exit[0]).Kind == ir.IRLabel {
			exit = exit[1:]
		}
		if len(exit) != body.ReturnSlots+1 || fn.Encoding(&exit[len(exit)-1]).Kind != ir.IRReturn {
			continue
		}
		at := len(b.Instructions) - body.ReturnSlots - 1
		call := b.Instructions[at]
		in := fn.Encoding(&call)
		if in.Kind != ir.IRCall || len(call.Defs) != body.ReturnSlots ||
			len(call.Uses) != body.ParamSlots || in.RequirementUses != 0 ||
			!forwardsPrivateResults(fn, b.Instructions[at+1:], exit, call.Defs, base) {
			continue
		}
		before := b.Instructions[:at]
		current := currentParamValues(fn, before, body.ParamSlots)
		if base != 0 && (call.Uses[0] != current[0] || call.Uses[1] != current[1]) {
			continue
		}
		b.Instructions = before
		// The original call already evaluated all operands. Write them
		// back only after their SSA values are available, even for swaps.
		for slot := base; slot < len(call.Uses); slot++ {
			value := call.Uses[slot]
			if value == current[slot] {
				continue
			}
			b.Instructions = append(b.Instructions, ssair.NativeInstruction{
				Source: call.Source, Uses: []ssair.NativeValue{value},
				Replacement: &ir.IRInstr{Kind: ir.IRStoreLocal, Local: slot, Pos: in.Pos},
				Effect:      ssair.EffectMemory, MemoryOut: fn.NewValue(ssair.TypeEffect),
			})
		}
		b.Instructions = append(b.Instructions, ssair.NativeInstruction{
			Source:      call.Source,
			Replacement: &ir.IRInstr{Kind: ir.IRJmp, Label: entryLabel, Pos: in.Pos},
		})
		b.Edges[0].To = 0
		changed = true
	}
	if changed {
		entry := &fn.Blocks[0].Instructions
		*entry = append([]ssair.NativeInstruction{{
			Replacement: &ir.IRInstr{Kind: ir.IRLabel, Label: entryLabel, Pos: body.Instrs[0].Pos},
		}}, *entry...)
		fn.Changed = true
		rethreadMemory(fn)
	}
}

func forwardsPrivateResults(
	fn *ssair.NativeFunction, stores, exit []ssair.NativeInstruction,
	values []ssair.NativeValue, base int,
) bool {
	used := uint64(0)
	ret := &exit[len(exit)-1]
	if len(ret.Uses) != len(values) {
		return false
	}
	for k, value := range values {
		store := &stores[len(stores)-1-k]
		slot := fn.Encoding(store).Local
		load := &exit[k]
		if fn.Encoding(store).Kind != ir.IRStoreLocal || slot < base ||
			slot >= fn.Source.Body.ParamSlots || used&(1<<slot) != 0 ||
			len(store.Uses) != 1 || store.Uses[0] != value ||
			fn.Encoding(load).Kind != ir.IRLoadLocal || fn.Encoding(load).Local != slot ||
			len(load.Defs) != 1 || ret.Uses[k] != load.Defs[0] {
			return false
		}
		used |= 1 << slot
	}
	return true
}

func currentParamValues(
	fn *ssair.NativeFunction, code []ssair.NativeInstruction, params int,
) [64]ssair.NativeValue {
	var slots [64]ssair.NativeValue
	for i := range code {
		op := &code[i]
		in := fn.Encoding(op)
		if in.Local < 0 || in.Local >= params {
			continue
		}
		switch in.Kind {
		case ir.IRLoadLocal:
			slots[in.Local] = op.Defs[0]
		case ir.IRStoreLocal:
			slots[in.Local] = op.Uses[0]
		}
	}
	return slots
}
