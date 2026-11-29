package validation

import (
	"fmt"
	"sort"
	"strconv"
	"strings"

	"tetra_language/compiler/internal/ir"
)

const islandCollectionIdentityPrefixV12 = "island-collection:"

func collectionStackEffectV12(instr *ir.IRInstr) (int, int, bool) {
	switch instr.Kind {
	case ir.IRCollectionMakeV1:
		return 1, 2, true
	case ir.IRCollectionLoadV1, ir.IRCollectionTakeV1:
		if instr.ArgSlots < 1 {
			return 0, 0, false
		}
		return 3, instr.ArgSlots, true
	case ir.IRCollectionPutV1:
		return 3, 0, true
	default:
		return 0, 0, false
	}
}

func islandCollectionIdentityTagV12(function string, index int) string {
	return fmt.Sprintf("%s%s:%d", islandCollectionIdentityPrefixV12, function, index)
}

func firstIslandOrCollectionValueTagV12(tags []string) string {
	if tag := firstIslandLifetimeValueTag(tags); tag != "" {
		return tag
	}
	for _, tag := range tags {
		if strings.HasPrefix(tag, islandCollectionIdentityPrefixV12) {
			return tag
		}
	}
	return ""
}

func cloneIslandCollectionSlotsV12(input map[string]string) map[string]string {
	result := make(map[string]string, len(input))
	for key, value := range input {
		result[key] = value
	}
	return result
}

func equalIslandCollectionSlotsV12(left, right map[string]string) bool {
	if len(left) != len(right) {
		return false
	}
	for key, value := range left {
		if right[key] != value {
			return false
		}
	}
	return true
}

func islandCollectionSlotKeyV12(popped []string) (string, error) {
	if len(popped) != 3 ||
		!strings.HasPrefix(popped[2], islandCollectionIdentityPrefixV12) {
		return "", fmt.Errorf("collection base identity is unavailable")
	}
	index, known := islandI32ConstValue(popped[0])
	if !known || index < 0 {
		return "", fmt.Errorf("collection index is not a stable nonnegative constant")
	}
	return popped[2] + "[" + strconv.FormatInt(int64(index), 10) + "]", nil
}

func islandCollectionValueSlotV12(instr ir.IRInstr) (int, error) {
	if len(instr.CollectionIslandLeavesV12) != 1 ||
		!instr.CollectionIslandLeavesV12[0] || instr.ArgSlots < 1 ||
		len(instr.CollectionSlotOffsets) != instr.ArgSlots ||
		len(instr.CollectionValueOffsets) != 1 ||
		len(instr.CollectionTokenOffsets) != 1 ||
		len(instr.CollectionLiveOffsets) != 1 ||
		instr.CollectionStride < 24 || instr.CollectionStride%8 != 0 ||
		instr.CollectionOptionalV4 != nil || instr.CollectionEnumV7 != nil ||
		instr.CollectionNestedV7 != nil {
		return -1, fmt.Errorf("invalid Island collection layout")
	}
	for slot, offset := range instr.CollectionSlotOffsets {
		if offset == instr.CollectionValueOffsets[0] {
			return slot, nil
		}
	}
	return -1, fmt.Errorf("Island collection value offset has no value slot")
}

func stepIslandCollectionStateV12(
	fn ir.IRFunc,
	index int,
	instr ir.IRInstr,
	stack []string,
	locals []string,
	slots map[string]string,
	freed map[string]bool,
	calls islandCallLifetimesV2,
) ([]string, []string, map[string]string, bool, error) {
	if instr.Kind != ir.IRCollectionPutV1 && instr.Kind != ir.IRCollectionTakeV1 ||
		len(instr.CollectionIslandLeavesV12) == 0 {
		return stack, locals, slots, false, nil
	}
	valueSlot, err := islandCollectionValueSlotV12(instr)
	if err != nil {
		return nil, nil, nil, true, fmt.Errorf(
			"allocation lowering validation: %s instruction %d %w",
			fn.Name,
			index,
			err,
		)
	}
	if len(instr.CollectionTokenLocals) != 1 {
		return nil, nil, nil, true, fmt.Errorf(
			"allocation lowering validation: %s instruction %d invalid Island collection token local",
			fn.Name,
			index,
		)
	}
	tokenLocal := instr.CollectionTokenLocals[0]
	if tokenLocal < 0 || tokenLocal >= len(locals) || len(stack) < 3 {
		return nil, nil, nil, true, fmt.Errorf(
			"allocation lowering validation: %s instruction %d Island collection state is out of range",
			fn.Name,
			index,
		)
	}
	popped, rest := popStackTags(stack, 3)
	key, err := islandCollectionSlotKeyV12(popped)
	if err != nil {
		return nil, nil, nil, true, fmt.Errorf(
			"allocation lowering validation: %s instruction %d: %w",
			fn.Name,
			index,
			err,
		)
	}
	if instr.Kind == ir.IRCollectionPutV1 {
		if !instr.CollectionPutEmptyOnly ||
			len(instr.CollectionValueLocals) != instr.ArgSlots {
			return nil, nil, nil, true, fmt.Errorf(
				"allocation lowering validation: %s instruction %d Island collection put can overwrite",
				fn.Name,
				index,
			)
		}
		valueLocal := instr.CollectionValueLocals[valueSlot]
		if valueLocal < 0 || valueLocal >= len(locals) {
			return nil, nil, nil, true, fmt.Errorf(
				"allocation lowering validation: %s instruction %d "+
					"Island collection value local is out of range",
				fn.Name,
				index,
			)
		}
		tag := locals[tokenLocal]
		if firstExplicitIslandHandleTag([]string{tag}) != tag ||
			locals[valueLocal] != tag || freed[tag] || slots[key] != "" {
			return nil, nil, nil, true, fmt.Errorf(
				"allocation lowering validation: %s instruction %d invalid Island collection put authority",
				fn.Name,
				index,
			)
		}
		if fn.NativeIslandCapabilityV2 &&
			(!calls.islandRef(fn.Name, instr.ReleaseTransferPlan, "transfer", instr.Pos) ||
				calls.ownerBinding(fn, tag) != instr.ReleaseTransferPlan.BindingID) {
			return nil, nil, nil, true, fmt.Errorf(
				"allocation lowering validation: %s instruction %d invalid Island collection put transfer",
				fn.Name,
				index,
			)
		}
		if live := firstLiveIslandSliceForHandle(stack, locals, tag); live != "" {
			return nil, nil, nil, true, fmt.Errorf(
				"allocation lowering validation: %s instruction %d Island collection put has live slice %s",
				fn.Name,
				index,
				live,
			)
		}
		slots[key] = tag
		locals[tokenLocal] = ""
		locals[valueLocal] = ""
		return rest, locals, slots, true, nil
	}

	tag := slots[key]
	if firstExplicitIslandHandleTag([]string{tag}) != tag || freed[tag] ||
		locals[tokenLocal] != "" {
		return nil, nil, nil, true, fmt.Errorf(
			"allocation lowering validation: %s instruction %d invalid Island collection take authority",
			fn.Name,
			index,
		)
	}
	delete(slots, key)
	tag = explicitIslandHandleTag(fn.Name, index)
	delete(freed, tag)
	locals[tokenLocal] = tag
	values := make([]string, instr.ArgSlots)
	values[valueSlot] = tag
	return append(rest, values...), locals, slots, true, nil
}

func (c islandCallLifetimesV2) islandCollectionTakeBindingV12(
	fn ir.IRFunc,
	index int,
	instr ir.IRInstr,
	tag string,
) string {
	if tag != explicitIslandHandleTag(fn.Name, index) ||
		instr.Kind != ir.IRCollectionTakeV1 ||
		len(instr.CollectionIslandLeavesV12) != 1 ||
		!instr.CollectionIslandLeavesV12[0] ||
		len(instr.CollectionTokenLocals) != 1 ||
		!c.islandRef(fn.Name, instr.ReleaseProducePlan, "produce", instr.Pos) {
		return ""
	}
	return instr.ReleaseProducePlan.BindingID
}

func validateIslandCollectionDropStateV12(
	fn ir.IRFunc,
	index int,
	instr ir.IRInstr,
	locals []string,
	slots map[string]string,
) error {
	if len(instr.CollectionIslandLeavesV12) == 0 {
		return nil
	}
	if instr.Kind != ir.IRDropOwned {
		return fmt.Errorf(
			"allocation lowering validation: %s instruction %d invalid Island collection drop",
			fn.Name,
			index,
		)
	}
	if _, err := islandCollectionValueSlotV12(instr); err != nil {
		return fmt.Errorf(
			"allocation lowering validation: %s instruction %d %w",
			fn.Name,
			index,
			err,
		)
	}
	baseLocal := instr.CollectionLengthLocal - 1
	if baseLocal < 0 || baseLocal >= len(locals) ||
		!strings.HasPrefix(locals[baseLocal], islandCollectionIdentityPrefixV12) {
		return fmt.Errorf(
			"allocation lowering validation: %s instruction %d Island collection drop lost base identity",
			fn.Name,
			index,
		)
	}
	prefix := locals[baseLocal] + "["
	keys := make([]string, 0, len(slots))
	for key := range slots {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	for _, key := range keys {
		if strings.HasPrefix(key, prefix) {
			return fmt.Errorf(
				"allocation lowering validation: %s instruction %d drops a live Island collection slot",
				fn.Name,
				index,
			)
		}
	}
	return nil
}
