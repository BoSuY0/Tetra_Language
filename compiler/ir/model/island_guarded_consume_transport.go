package ir

// VerifyGuardedConsumeTransportV2 proves that every physical value slot of a
// guarded consumed argument comes from the same checked source root. It admits
// only direct local loads and the compiler's local spill/reload sequence.
// Other argument computations need a separate transport proof.
func VerifyGuardedConsumeTransportV2(
	fn IRFunc, callIndex int, witness IRGuardedConsumeTransportV2,
) bool {
	if callIndex < 0 || callIndex >= len(fn.Instrs) ||
		witness.CallIndex != callIndex ||
		witness.SourceLoadIndex < 0 || witness.SourceLoadIndex >= callIndex ||
		witness.RootSlots <= 0 || witness.SourceRootLocal < 0 ||
		witness.SourceRootLocal+witness.RootSlots > fn.LocalSlots ||
		witness.RootDescriptor == "" || witness.SourceRootName == "" ||
		witness.SourceRootType == "" {
		return false
	}
	call := fn.Instrs[callIndex]
	if call.Kind != IRCall || !call.HasGuardedConsumeTransportV2 ||
		call.ArgSlots <= 0 || witness.ArgRootSlot < 0 ||
		witness.ArgRootSlot+witness.RootSlots > call.ArgSlots ||
		witness.SourceLoadIndex+witness.RootSlots > callIndex {
		return false
	}
	for slot := 0; slot < witness.RootSlots; slot++ {
		load := fn.Instrs[witness.SourceLoadIndex+slot]
		if load.Kind != IRLoadLocal ||
			load.Local != witness.SourceRootLocal+slot {
			return false
		}
	}
	// The checked direct constructor must publish every physical root slot
	// before the call loads it. No branch target can enter this store block.
	barrier := -1
	for index := 0; index < witness.SourceLoadIndex; index++ {
		switch fn.Instrs[index].Kind {
		case IRLabel, IRJmp, IRJmpIfZero, IRReturn:
			barrier = index
		}
	}
	initialized := make([]bool, witness.RootSlots)
	for index := barrier + 1; index < witness.SourceLoadIndex; index++ {
		instr := fn.Instrs[index]
		if instr.Local < witness.SourceRootLocal ||
			instr.Local >= witness.SourceRootLocal+witness.RootSlots {
			continue
		}
		if instr.Kind == IRLocalAddr {
			return false
		}
		if instr.Kind == IRStoreLocal {
			initialized[instr.Local-witness.SourceRootLocal] = true
		}
	}
	for _, written := range initialized {
		if !written {
			return false
		}
	}
	type origin struct {
		kind  uint8
		local int
		value int32
	}
	const (
		unknown uint8 = iota
		root
		local
		constant
	)
	var stack []origin
	stored := map[int]origin{}
	pop := func() origin {
		if len(stack) == 0 {
			return origin{kind: unknown}
		}
		value := stack[len(stack)-1]
		stack = stack[:len(stack)-1]
		return value
	}
	for index := witness.SourceLoadIndex; index < callIndex; index++ {
		instr := fn.Instrs[index]
		switch instr.Kind {
		case IRLoadLocal:
			if instr.Local < 0 || instr.Local >= fn.LocalSlots {
				return false
			}
			if instr.Local >= witness.SourceRootLocal &&
				instr.Local < witness.SourceRootLocal+witness.RootSlots {
				stack = append(stack, origin{kind: root,
					local: instr.Local - witness.SourceRootLocal})
			} else if value, found := stored[instr.Local]; found {
				stack = append(stack, value)
			} else {
				stack = append(stack, origin{kind: local, local: instr.Local})
			}
		case IRStoreLocal:
			if instr.Local < 0 || instr.Local >= fn.LocalSlots ||
				instr.Local >= witness.SourceRootLocal &&
					instr.Local < witness.SourceRootLocal+witness.RootSlots {
				return false
			}
			for _, token := range witness.Tokens {
				if !token.Zero && instr.Local == token.SourceLocal {
					return false
				}
			}
			stored[instr.Local] = pop()
		case IRConstI32:
			stack = append(stack, origin{kind: constant, value: instr.Imm})
		case IRCmpEqI64:
			if len(stack) < 2 {
				return false
			}
			pop()
			pop()
			stack = append(stack, origin{kind: unknown})
		case IRJmpIfZero:
			// The call path may contain the borrow-clearing equality guard.
			// Its target is the immediately following label, so both edges
			// preserve exactly the same argument stack and local origins.
			if index+1 >= callIndex ||
				fn.Instrs[index+1].Kind != IRLabel ||
				fn.Instrs[index+1].Label != instr.Label ||
				len(stack) == 0 {
				return false
			}
			for other, candidate := range fn.Instrs {
				if other != index &&
					(candidate.Kind == IRJmp || candidate.Kind == IRJmpIfZero) &&
					candidate.Label == instr.Label {
					return false
				}
			}
			pop()
		case IRLabel:
			if index == witness.SourceLoadIndex ||
				fn.Instrs[index-1].Kind != IRJmpIfZero ||
				fn.Instrs[index-1].Label != instr.Label {
				return false
			}
		default:
			return false
		}
	}
	if len(stack) > call.ArgSlots {
		return false
	}
	args := make([]origin, call.ArgSlots)
	copy(args[call.ArgSlots-len(stack):], stack)
	for slot := 0; slot < witness.RootSlots; slot++ {
		got := args[witness.ArgRootSlot+slot]
		if got.kind != root || got.local != slot {
			return false
		}
	}
	if call.RequiresMemDomain {
		if witness.ArgRootSlot < 2 ||
			args[0] != (origin{kind: local, local: call.MemoryDomainLocal}) ||
			args[1] != (origin{kind: local, local: call.AllocatorAuthorityLocal}) ||
			call.MemoryDomainLocal == call.AllocatorAuthorityLocal {
			return false
		}
	}
	used := map[int]bool{}
	for _, token := range witness.Tokens {
		if token.Slot < 0 || token.Slot >= call.ArgSlots || used[token.Slot] ||
			token.Slot >= witness.ArgRootSlot &&
				token.Slot < witness.ArgRootSlot+witness.RootSlots {
			return false
		}
		used[token.Slot] = true
		got := args[token.Slot]
		if token.Zero {
			if token.BindingID != "" || got.kind != constant || got.value != 0 {
				return false
			}
		} else if token.BindingID == "" || token.SourceLocal < 0 ||
			token.SourceLocal >= fn.LocalSlots ||
			token.SourceLocal >= witness.SourceRootLocal &&
				token.SourceLocal < witness.SourceRootLocal+witness.RootSlots ||
			got != (origin{kind: local, local: token.SourceLocal}) {
			return false
		}
	}
	return true
}
