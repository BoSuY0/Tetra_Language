package plir

import (
	"strings"
	"unicode"
)

// releaseDataflowTransferredHeaderLengthV13 admits one scalar `.len` read of
// a collection header after its only terminal use moved it into a slot of a
// live local collection. The header then belongs to that collection, which
// is born before the read, never moves, is never stored into again, and is
// released only by cleanup after a terminal. The read cannot outlive it.
func releaseDataflowTransferredHeaderLengthV13(
	fn Function,
	group map[string]bool,
	aliases map[string]bool,
	op Operation,
	state releaseStateV1,
) bool {
	if state != releaseReleasedV1 || len(op.ReleaseUses) != 0 || op.Kind == OpCall ||
		op.Kind == OpIndexStore || len(op.Outputs) != 0 {
		return false
	}
	for _, action := range fn.CleanupPlan {
		if group[action.ReleaseBindingID] {
			return false
		}
	}
	var transfer *Operation
	var moved ReleaseBindingV1
	for index := range fn.Ops {
		for _, use := range fn.Ops[index].ReleaseUses {
			if !group[use.BindingID] || use.Role == ReleaseUseProduce {
				continue
			}
			if transfer != nil || use.Role != ReleaseUseTransfer {
				return false
			}
			transfer = &fn.Ops[index]
			for _, binding := range fn.ReleaseBindings {
				if binding.ID == use.BindingID {
					moved = binding
				}
			}
		}
	}
	if transfer == nil || moved.ID == "" || transfer.Kind != OpIndexStore ||
		len(transfer.Inputs) != 3 || len(transfer.ReleaseUses) != 1 ||
		!releaseOperationValueMatches(moved.ValueID, transfer.Inputs[2]) ||
		!releaseDataflowLiveCollectionSinkV13(fn, transfer, op) {
		return false
	}
	_, owner, _ := strings.Cut(moved.ValueID, ":")
	read := false
	for alias := range aliases {
		_, name, _ := strings.Cut(alias, ":")
		if name != owner {
			if releaseDataflowInputReadsV1(alias, op.Inputs) {
				return false
			}
			continue
		}
		reads, onlyLength := releaseDataflowHeaderLengthReadsV13(owner, op.Inputs)
		if reads && !onlyLength {
			return false
		}
		read = read || reads
	}
	return read
}

// releaseDataflowLiveCollectionSinkV13 proves the store target is a plain
// local collection binding that stays live through the read: it has no
// terminal use, receives no other store, is not rewritten or passed to a call,
// and every cleanup that releases it runs at a return or throw.
func releaseDataflowLiveCollectionSinkV13(fn Function, transfer *Operation, read Operation) bool {
	target := releaseDataflowValuePathV1(transfer.Inputs[0])
	if target == "" || strings.ContainsAny(target, ". []") {
		return false
	}
	sink := map[string]bool{}
	var birth string
	for _, binding := range fn.ReleaseBindings {
		if releaseDataflowValuePathV1(binding.ValueID) == target && len(binding.DropFlags) == 0 {
			sink[binding.ID] = true
			birth, _, _ = strings.Cut(binding.BirthID, ":")
		}
	}
	if len(sink) != 1 || birth == "" {
		return false
	}
	terminal := map[string]bool{}
	entry := map[string]int{}
	for _, block := range fn.Blocks {
		if block.Entry {
			for index, id := range block.Ops {
				entry[id] = index + 1
			}
		}
	}
	if entry[birth] == 0 || entry[transfer.ID] <= entry[birth] {
		return false
	}
	for _, op := range fn.Ops {
		if op.Kind == OpReturn || op.Kind == OpThrow {
			terminal[op.ID] = true
		}
		for _, use := range op.ReleaseUses {
			if sink[use.BindingID] && use.Role != ReleaseUseProduce {
				return false
			}
		}
		if op.ID == birth {
			continue
		}
		mentions := releaseDataflowInputReadsV1("local:"+target, op.Inputs)
		for _, output := range op.Outputs {
			path := releaseDataflowValuePathV1(output)
			mentions = mentions || path == target || strings.HasPrefix(path, target+".")
		}
		if mentions && (op.Kind == OpCall || op.Kind == OpIndexStore && op.ID != transfer.ID ||
			len(op.Outputs) != 0) {
			return false
		}
	}
	for _, action := range fn.CleanupPlan {
		if !sink[action.ReleaseBindingID] {
			continue
		}
		if action.AfterOp == "" || !terminal[action.AfterOp] {
			return false
		}
	}
	return read.Kind == OpReturn || read.Kind == OpThrow || read.Kind == OpGuard ||
		read.Kind == OpAssign
}

// releaseDataflowHeaderLengthReadsV13 mirrors releaseDataflowInputReadsV1
// token splitting and reports whether owner is read and whether every read
// is exactly the scalar header field `owner.len`.
func releaseDataflowHeaderLengthReadsV13(owner string, inputs []string) (bool, bool) {
	reads, onlyLength := false, true
	for _, input := range inputs {
		for _, operand := range strings.Split(input, " ") {
			if strings.HasPrefix(operand, "string:") {
				continue
			}
			for _, token := range strings.FieldsFunc(operand, func(r rune) bool {
				return !unicode.IsLetter(r) && !unicode.IsDigit(r) &&
					r != '_' && r != '$' && r != '.' && r != ':'
			}) {
				if prefix, path, found := strings.Cut(token, ":"); found {
					switch prefix {
					case "param", "local", "view", "alloc_intent":
						token = path
					default:
						continue
					}
				}
				if token == owner || strings.HasPrefix(token, owner+".") ||
					strings.HasPrefix(owner, token+".") {
					reads = true
					onlyLength = onlyLength && token == owner+".len"
				}
			}
		}
	}
	return reads, onlyLength
}
