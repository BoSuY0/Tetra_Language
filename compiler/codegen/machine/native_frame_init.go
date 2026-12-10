package machine

import "tetra_language/compiler/ir/model"

// EntryZeroSlots returns a bitset of slots that still need a default zero.
// A nil result requests the original, complete frame initialization.
func EntryZeroSlots(fn *NativeFunction) []uint64 {
	body := &fn.Body
	if len(fn.Blocks) == 0 || body.LocalSlots <= body.ParamSlots || body.ExportABI != nil ||
		body.Policy.HasBudget || body.Policy.HasConsent || body.RequiresPrivacyContext ||
		len(body.OwnedParams) != 0 {
		return nil
	}
	for _, op := range fn.Ops {
		if !ir.UsesOnlyExplicitLocals(op.Encoding, body) {
			return nil
		}
	}
	words := (body.LocalSlots-1)/64 + 1
	// Bound temporary compiler memory even for programs with large frames.
	const maxProofWords = 16 * 1024
	if words > maxProofWords/2/len(fn.Blocks) {
		return nil
	}
	required := make([]uint64, words*len(fn.Blocks))
	written := make([]uint64, len(required))
	for b, block := range fn.Blocks {
		start := b * words
		for i := block.Start; i < block.End; i++ {
			in := fn.Ops[i].Encoding
			if in.Kind != ir.IRLoadLocal && in.Kind != ir.IRStoreLocal {
				continue
			}
			if in.Local < body.ParamSlots || in.Local >= body.LocalSlots {
				continue
			}
			at, mask := start+in.Local/64, uint64(1)<<(in.Local%64)
			if in.Kind == ir.IRStoreLocal {
				written[at] |= mask
			} else if written[at]&mask == 0 {
				required[at] |= mask
			}
		}
	}
	// A load before a write on any outgoing path needs the incoming zero.
	for changed := true; changed; {
		changed = false
		for b := len(fn.Blocks) - 1; b >= 0; b-- {
			start := b * words
			for _, edge := range fn.Blocks[b].Edges {
				for w := 0; w < words; w++ {
					at := start + w
					next := required[at] | (required[edge.To*words+w] &^ written[at])
					if next != required[at] {
						required[at], changed = next, true
					}
				}
			}
		}
	}
	entry := required[:words]
	if body.RequiresMemDomain {
		for slot := body.ParamSlots; slot < min(body.SourceValueBaseLocal, body.LocalSlots); slot++ {
			markFrameZero(body, entry, slot)
		}
		markFrameZero(body, entry, body.MemoryDomainLocal)
		markFrameZero(body, entry, body.AllocatorAuthorityLocal)
	}
	return entry
}

func markFrameZero(body *ir.IRFunc, entry []uint64, slot int) {
	if slot >= body.ParamSlots && slot < body.LocalSlots {
		entry[slot/64] |= uint64(1) << (slot % 64)
	}
}
