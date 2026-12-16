package validation

import (
	"fmt"
	"sort"
	"strconv"
	"strings"
	"tetra_language/compiler/ir/allocplan"
	"tetra_language/compiler/ir/model"
)

func firstFreedIslandUse(tags []string, freed map[string]bool) string {
	for _, tag := range tags {
		if tag == "" {
			continue
		}
		if strings.HasPrefix(tag, "island:") || strings.HasPrefix(tag, "island-param:") {
			if freed[tag] {
				return tag
			}
			continue
		}
		if _, islandTag, ok := islandSliceTagParts(tag); ok {
			if freed[islandTag] {
				return tag
			}
		}
	}
	return ""
}

func firstEscapingTrackedExplicitIslandSlice(
	tags []string,
	expected map[string]islandExpectation,
) string {
	for _, tag := range tags {
		name, handleTag, ok := islandSliceTagParts(tag)
		if !ok {
			continue
		}
		expectation, ok := expected[name]
		if !ok {
			continue
		}
		if expectation.handleParamSlotKnown &&
			islandParamSlot(handleTag) == expectation.handleParamSlot {
			continue
		}
		return name
	}
	return ""
}

func firstLiveIslandSliceForHandle(stack []string, locals []string, handleTag string) string {
	for _, tags := range [][]string{stack, locals} {
		for _, tag := range tags {
			name, tagHandle, ok := islandSliceTagParts(tag)
			if ok && tagHandle == handleTag {
				return name
			}
		}
	}
	return ""
}

func islandSliceTagParts(tag string) (name string, handleTag string, ok bool) {
	const prefix = "island-slice:"
	if !strings.HasPrefix(tag, prefix) {
		return "", "", false
	}
	rest := strings.TrimPrefix(tag, prefix)
	at := strings.LastIndex(rest, "@")
	if at < 0 || at == 0 || at+1 >= len(rest) {
		return "", "", false
	}
	return rest[:at], rest[at+1:], true
}

func cloneBoolMap(in map[string]bool) map[string]bool {
	out := map[string]bool{}
	for key, value := range in {
		out[key] = value
	}
	return out
}

func cloneIslandLifetimeState(state islandLifetimeState) islandLifetimeState {
	return islandLifetimeState{
		idx:                      state.idx,
		stack:                    append([]string(nil), state.stack...),
		locals:                   append([]string(nil), state.locals...),
		freed:                    cloneBoolMap(state.freed),
		islandCollectionSlotsV12: cloneIslandCollectionSlotsV12(state.islandCollectionSlotsV12),
	}
}

func islandLifetimeStateKey(state islandLifetimeState) string {
	var b strings.Builder
	b.WriteString(strconv.Itoa(state.idx))
	b.WriteByte('|')
	for _, tag := range state.stack {
		b.WriteString(tag)
		b.WriteByte(',')
	}
	b.WriteByte('|')
	for i, tag := range state.locals {
		if tag == "" {
			continue
		}
		b.WriteString(strconv.Itoa(i))
		b.WriteByte('=')
		b.WriteString(tag)
		b.WriteByte(',')
	}
	b.WriteByte('|')
	collectionKeys := make([]string, 0, len(state.islandCollectionSlotsV12))
	for key := range state.islandCollectionSlotsV12 {
		collectionKeys = append(collectionKeys, key)
	}
	sort.Strings(collectionKeys)
	for _, key := range collectionKeys {
		b.WriteString(key)
		b.WriteByte('=')
		b.WriteString(state.islandCollectionSlotsV12[key])
		b.WriteByte(',')
	}
	b.WriteByte('|')
	freed := make([]string, 0, len(state.freed))
	for tag, value := range state.freed {
		if value {
			freed = append(freed, tag)
		}
	}
	sort.Strings(freed)
	for _, tag := range freed {
		b.WriteString(tag)
		b.WriteByte(',')
	}
	return b.String()
}

func buildStackCallSummaries(prog *ir.IRProgram) map[string]stackCallSummary {
	return buildStackCallSummariesIncremental(prog, nil, nil)
}

func buildStackCallSummariesIncremental(
	prog *ir.IRProgram,
	previous *AllocationSummaryCache,
	changedFunctions map[string]bool,
) map[string]stackCallSummary {
	if prog == nil {
		return nil
	}
	summaries := map[string]stackCallSummary{}
	functions := make(map[string]ir.IRFunc, len(prog.Funcs))
	callers := make(map[string][]string, len(prog.Funcs))
	queue := make([]string, 0, len(prog.Funcs))
	queued := make(map[string]bool, len(prog.Funcs))
	for _, fn := range prog.Funcs {
		functions[fn.Name] = fn
		if previous == nil || changedFunctions == nil || changedFunctions[fn.Name] {
			queue = append(queue, fn.Name)
			queued[fn.Name] = true
		} else if cached, ok := previous.stack[fn.Name]; ok {
			summaries[fn.Name] = cached
		} else {
			queue = append(queue, fn.Name)
			queued[fn.Name] = true
		}
		seenCallee := map[string]bool{}
		for i := range fn.Instrs {
			instr := &fn.Instrs[i]
			if instr.Kind != ir.IRCall || instr.Name == "" || seenCallee[instr.Name] {
				continue
			}
			seenCallee[instr.Name] = true
			callers[instr.Name] = append(callers[instr.Name], fn.Name)
		}
	}
	for len(queue) > 0 {
		name := queue[0]
		queue = queue[1:]
		queued[name] = false
		fn, exists := functions[name]
		if !exists {
			continue
		}
		summary, ok := summarizeStackCall(fn, summaries)
		if !ok {
			continue
		}
		if existing, exists := summaries[name]; exists && stackCallSummaryEqual(existing, summary) {
			continue
		}
		summaries[name] = summary
		for _, caller := range callers[name] {
			if !queued[caller] {
				queue = append(queue, caller)
				queued[caller] = true
			}
		}
	}
	return summaries
}

func stackCallSummaryEqual(a, b stackCallSummary) bool {
	if len(a.retTags) != len(b.retTags) {
		return false
	}
	for i := range a.retTags {
		if a.retTags[i] != b.retTags[i] {
			return false
		}
	}
	return true
}

func summarizeStackCall(
	fn ir.IRFunc,
	callSummaries map[string]stackCallSummary,
) (stackCallSummary, bool) {
	labels := map[int]int{}
	stateCheckpoints := map[int]bool{}
	for i := range fn.Instrs {
		instr := &fn.Instrs[i]
		if instr.Kind == ir.IRLabel {
			labels[instr.Label] = i
			stateCheckpoints[i] = true
		}
	}
	locals := make([]string, fn.LocalSlots)
	for i := 0; i < fn.ParamSlots && i < len(locals); i++ {
		locals[i] = stackParamTag(i)
	}
	work := []stackEscapeState{{idx: 0, locals: locals}}
	seen := map[string]bool{}
	var merged []string
	hasReturn := false
	for len(work) > 0 {
		cur := work[len(work)-1]
		work = work[:len(work)-1]
		if cur.idx < 0 || cur.idx >= len(fn.Instrs) {
			continue
		}
		if stateCheckpoints[cur.idx] {
			key := stackEscapeStateKey(cur)
			if seen[key] {
				continue
			}
			seen[key] = true
		}
		next, ret, ok := stepStackCallSummaryState(fn, cur, labels, callSummaries)
		if !ok {
			return stackCallSummary{}, false
		}
		if ret != nil {
			if !hasReturn {
				merged = append([]string(nil), ret...)
				hasReturn = true
			} else {
				merged = mergeStackReturnTags(merged, ret)
			}
			continue
		}
		work = append(work, next...)
	}
	if !hasReturn {
		return stackCallSummary{}, false
	}
	return stackCallSummary{retTags: merged}, true
}

func stepStackCallSummaryState(
	fn ir.IRFunc,
	cur stackEscapeState,
	labels map[int]int,
	callSummaries map[string]stackCallSummary,
) ([]stackEscapeState, []string, bool) {
	instr := &fn.Instrs[cur.idx]
	stack := cur.stack
	locals := cur.locals
	pop, push, ok := lifetimeStackEffect(fn.Instrs, cur.idx)
	if !ok {
		return nil, nil, false
	}

	switch instr.Kind {
	case ir.IRReturn:
		return nil, stackReturnTags(stack, fn.ReturnSlots), true
	case ir.IRCall, ir.IRStoreGlobal:
		popped, rest := popStackTags(stack, pop)
		if firstStackParamTag(popped) != "" {
			if instr.Kind == ir.IRStoreGlobal {
				return nil, nil, false
			}
			retTags, ok := stackCallReturnTags(*instr, popped, callSummaries)
			if !ok {
				return nil, nil, false
			}
			stack = append(rest, retTags...)
			break
		}
		stack = pushEmptyTags(rest, push)
	case ir.IRStoreLocal:
		popped, rest := popStackTags(stack, pop)
		stack = rest
		if instr.Local >= 0 && instr.Local < len(locals) {
			locals[instr.Local] = firstStackParamTag(popped)
		}
	case ir.IRLoadLocal:
		if instr.Local >= 0 && instr.Local < len(locals) {
			stack = append(stack, locals[instr.Local])
		} else {
			stack = append(stack, "")
		}
	case ir.IRRawSliceFromParts, ir.IRSliceWindow, ir.IRSlicePrefix, ir.IRSliceSuffix:
		popped, rest := popStackTags(stack, pop)
		stack = append(rest, firstStackParamTag(popped), "")
	case ir.IRIndexStoreI32, ir.IRIndexStoreU8, ir.IRIndexStoreU16:
		popped, rest := popStackTags(stack, pop)
		if len(popped) > 0 && isStackParamTag(popped[0]) {
			return nil, nil, false
		}
		stack = rest
	case ir.IRMemWriteI32, ir.IRMemWriteU8, ir.IRMemWritePtr, ir.IRMemWriteArchPtr,
		ir.IRMemWriteI32Offset, ir.IRMemWriteU8Offset, ir.IRMemWritePtrOffset, ir.IRMemWriteArchPtrOffset,
		ir.IRMmioWriteI32, ir.IRAtomicStorePtr, ir.IRAtomicExchangePtr,
		ir.IRAtomicFetchAddPtr, ir.IRAtomicFetchSubPtr, ir.IRAtomicFetchAndPtr,
		ir.IRAtomicFetchOrPtr, ir.IRAtomicFetchXorPtr, ir.IRAtomicStoreI32,
		ir.IRAtomicExchangeI32, ir.IRAtomicFetchAddI32, ir.IRAtomicFetchSubI32,
		ir.IRAtomicFetchAndI32, ir.IRAtomicFetchOrI32, ir.IRAtomicFetchXorI32,
		ir.IRAtomicStoreI64, ir.IRAtomicExchangeI64, ir.IRAtomicFetchAddI64,
		ir.IRAtomicFetchSubI64, ir.IRAtomicFetchAndI64, ir.IRAtomicFetchOrI64,
		ir.IRAtomicFetchXorI64, ir.IRAtomicStoreI8, ir.IRAtomicExchangeI8,
		ir.IRAtomicFetchAddI8, ir.IRAtomicFetchSubI8, ir.IRAtomicFetchAndI8,
		ir.IRAtomicFetchOrI8, ir.IRAtomicFetchXorI8, ir.IRAtomicStoreI16,
		ir.IRAtomicExchangeI16, ir.IRAtomicFetchAddI16, ir.IRAtomicFetchSubI16,
		ir.IRAtomicFetchAndI16, ir.IRAtomicFetchOrI16, ir.IRAtomicFetchXorI16,
		ir.IRAtomicCompareExchangePtr, ir.IRAtomicCompareExchangeI32,
		ir.IRAtomicCompareExchangeI64, ir.IRAtomicCompareExchangeI8,
		ir.IRAtomicCompareExchangeI16:
		popped, rest := popStackTags(stack, pop)
		if len(popped) > 0 && isStackParamTag(popped[0]) {
			return nil, nil, false
		}
		stack = pushEmptyTags(rest, push)
	case ir.IRPtrAdd:
		popped, rest := popStackTags(stack, pop)
		stack = append(rest, firstStackParamTag(popped))
	default:
		_, rest := popStackTags(stack, pop)
		stack = pushEmptyTags(rest, push)
	}

	next := stackEscapeState{idx: cur.idx + 1, stack: stack, locals: locals}
	switch instr.Kind {
	case ir.IRJmp:
		next.idx = labels[instr.Label]
		return []stackEscapeState{next}, nil, true
	case ir.IRJmpIfZero:
		branch := cloneStackEscapeState(next)
		branch.idx = labels[instr.Label]
		return []stackEscapeState{next, branch}, nil, true
	default:
		return []stackEscapeState{next}, nil, true
	}
}

func validateFunctionStackAllocationsDoNotEscape(
	fn ir.IRFunc,
	tracked map[string]bool,
	callSummaries map[string]stackCallSummary,
) error {
	labels := map[int]int{}
	stateCheckpoints := map[int]bool{}
	for i, instr := range fn.Instrs {
		if instr.Kind == ir.IRLabel {
			labels[instr.Label] = i
			stateCheckpoints[i] = true
		}
	}
	work := []stackEscapeState{{
		idx:    0,
		locals: make([]string, fn.LocalSlots),
	}}
	seen := map[string]bool{}
	for len(work) > 0 {
		cur := work[len(work)-1]
		work = work[:len(work)-1]
		if cur.idx < 0 || cur.idx >= len(fn.Instrs) {
			continue
		}
		if stateCheckpoints[cur.idx] {
			key := stackEscapeStateKey(cur)
			if seen[key] {
				continue
			}
			seen[key] = true
		}
		next, err := stepStackEscapeState(fn, cur, labels, tracked, callSummaries)
		if err != nil {
			return err
		}
		work = append(work, next...)
	}
	return nil
}

func stepStackEscapeState(
	fn ir.IRFunc,
	cur stackEscapeState,
	labels map[int]int,
	tracked map[string]bool,
	callSummaries map[string]stackCallSummary,
) ([]stackEscapeState, error) {
	instr := fn.Instrs[cur.idx]
	stack := cur.stack
	locals := cur.locals
	pop, push, ok := lifetimeStackEffect(fn.Instrs, cur.idx)
	if !ok {
		return nil, fmt.Errorf(
			"allocation lowering validation: %s instruction %d has unknown IR kind %d",
			fn.Name,
			cur.idx,
			instr.Kind,
		)
	}

	switch instr.Kind {
	case ir.IRTrap:
		return nil, nil
	case ir.IRReturn:
		if tag := firstStackTag(stack); tag != "" {
			return nil, fmt.Errorf(
				"allocation lowering validation: %s instruction %d stack allocation %q escapes via return",
				fn.Name,
				cur.idx,
				tag,
			)
		}
		return nil, nil
	case ir.IRCall:
		popped, rest := popStackTags(stack, pop)
		if tag := firstStackTag(popped); tag != "" {
			retTags, ok := stackCallReturnTags(instr, popped, callSummaries)
			if !ok {
				return nil, fmt.Errorf(
					"allocation lowering validation: %s instruction %d stack allocation %q escapes via call %q",
					fn.Name,
					cur.idx,
					tag,
					instr.Name,
				)
			}
			stack = append(rest, retTags...)
		} else {
			stack = pushEmptyTags(rest, push)
		}
	case ir.IRStoreGlobal:
		popped, rest := popStackTags(stack, pop)
		if tag := firstStackTag(popped); tag != "" {
			return nil, fmt.Errorf(
				("allocation lowering validation: %s instruction %d stack " +
					"allocation %q escapes via global store"),
				fn.Name,
				cur.idx,
				tag,
			)
		}
		stack = rest
	case ir.IRStoreLocal:
		popped, rest := popStackTags(stack, pop)
		stack = rest
		if instr.Local >= 0 && instr.Local < len(locals) {
			locals[instr.Local] = firstStackTag(popped)
		}
	case ir.IRLoadLocal:
		if instr.Local >= 0 && instr.Local < len(locals) {
			stack = append(stack, locals[instr.Local])
		} else {
			stack = append(stack, "")
		}
	case ir.IRStackSliceU8, ir.IRStackSliceU16, ir.IRStackSliceI32,
		ir.IRRegionMakeSliceU8, ir.IRRegionMakeSliceU16, ir.IRRegionMakeSliceI32:
		_, rest := popStackTags(stack, pop)
		if tracked[instr.Name] {
			stack = append(rest, instr.Name, "")
		} else {
			stack = pushEmptyTags(rest, push)
		}
	case ir.IRIslandMakeSliceU8, ir.IRIslandMakeSliceU16, ir.IRIslandMakeSliceI32:
		_, rest := popStackTags(stack, pop)
		if tracked[instr.Name] {
			stack = append(rest, instr.Name, "")
		} else {
			stack = pushEmptyTags(rest, push)
		}
	case ir.IRRawSliceFromParts, ir.IRSliceWindow, ir.IRSlicePrefix, ir.IRSliceSuffix:
		popped, rest := popStackTags(stack, pop)
		tag := firstStackTag(popped)
		stack = append(rest, tag, "")
	case ir.IRIndexStoreI32, ir.IRIndexStoreU8, ir.IRIndexStoreU16:
		popped, rest := popStackTags(stack, pop)
		if len(popped) > 0 && popped[0] != "" {
			return nil, fmt.Errorf(
				("allocation lowering validation: %s instruction %d stack " +
					"allocation %q escapes via indexed store value"),
				fn.Name,
				cur.idx,
				popped[0],
			)
		}
		stack = rest
	case ir.IRMemWriteI32, ir.IRMemWriteU8, ir.IRMemWritePtr, ir.IRMemWriteArchPtr,
		ir.IRMemWriteI32Offset, ir.IRMemWriteU8Offset, ir.IRMemWritePtrOffset, ir.IRMemWriteArchPtrOffset,
		ir.IRMmioWriteI32, ir.IRAtomicStorePtr, ir.IRAtomicExchangePtr,
		ir.IRAtomicFetchAddPtr, ir.IRAtomicFetchSubPtr, ir.IRAtomicFetchAndPtr,
		ir.IRAtomicFetchOrPtr, ir.IRAtomicFetchXorPtr, ir.IRAtomicStoreI32,
		ir.IRAtomicExchangeI32, ir.IRAtomicFetchAddI32, ir.IRAtomicFetchSubI32,
		ir.IRAtomicFetchAndI32, ir.IRAtomicFetchOrI32, ir.IRAtomicFetchXorI32,
		ir.IRAtomicStoreI64, ir.IRAtomicExchangeI64, ir.IRAtomicFetchAddI64,
		ir.IRAtomicFetchSubI64, ir.IRAtomicFetchAndI64, ir.IRAtomicFetchOrI64,
		ir.IRAtomicFetchXorI64, ir.IRAtomicStoreI8, ir.IRAtomicExchangeI8,
		ir.IRAtomicFetchAddI8, ir.IRAtomicFetchSubI8, ir.IRAtomicFetchAndI8,
		ir.IRAtomicFetchOrI8, ir.IRAtomicFetchXorI8, ir.IRAtomicStoreI16,
		ir.IRAtomicExchangeI16, ir.IRAtomicFetchAddI16, ir.IRAtomicFetchSubI16,
		ir.IRAtomicFetchAndI16, ir.IRAtomicFetchOrI16, ir.IRAtomicFetchXorI16,
		ir.IRAtomicCompareExchangePtr, ir.IRAtomicCompareExchangeI32,
		ir.IRAtomicCompareExchangeI64, ir.IRAtomicCompareExchangeI8,
		ir.IRAtomicCompareExchangeI16:
		popped, rest := popStackTags(stack, pop)
		if len(popped) > 0 && popped[0] != "" {
			return nil, fmt.Errorf(
				("allocation lowering validation: %s instruction %d stack " +
					"allocation %q escapes via memory store value"),
				fn.Name,
				cur.idx,
				popped[0],
			)
		}
		stack = pushEmptyTags(rest, push)
	case ir.IRPtrAdd:
		popped, rest := popStackTags(stack, pop)
		tag := firstStackTag(popped)
		stack = append(rest, tag)
	default:
		_, rest := popStackTags(stack, pop)
		stack = pushEmptyTags(rest, push)
	}

	next := stackEscapeState{idx: cur.idx + 1, stack: stack, locals: locals}
	switch instr.Kind {
	case ir.IRJmp:
		next.idx = labels[instr.Label]
		return []stackEscapeState{next}, nil
	case ir.IRJmpIfZero:
		branch := cloneStackEscapeState(next)
		branch.idx = labels[instr.Label]
		return []stackEscapeState{next, branch}, nil
	default:
		return []stackEscapeState{next}, nil
	}
}

func popStackTags(stack []string, count int) ([]string, []string) {
	if count <= 0 {
		return nil, stack
	}
	if count > len(stack) {
		count = len(stack)
	}
	popped := make([]string, count)
	for i := 0; i < count; i++ {
		popped[i] = stack[len(stack)-1-i]
	}
	return popped, stack[:len(stack)-count]
}

func stackReturnTags(stack []string, slots int) []string {
	tags := make([]string, slots)
	if slots <= 0 || len(stack) < slots {
		return tags
	}
	start := len(stack) - slots
	for i := 0; i < slots; i++ {
		if isStackParamTag(stack[start+i]) {
			tags[i] = stack[start+i]
		}
	}
	return tags
}

func mergeStackReturnTags(merged []string, ret []string) []string {
	if merged == nil {
		return append([]string(nil), ret...)
	}
	for i := range merged {
		if i >= len(ret) || merged[i] != ret[i] {
			merged[i] = ""
		}
	}
	return merged
}

func stackCallReturnTags(
	instr ir.IRInstr,
	popped []string,
	summaries map[string]stackCallSummary,
) ([]string, bool) {
	if instr.SurfaceTextIntrinsicV1 != nil {
		if err := ir.ValidateSurfaceTextCallV1(instr); err != nil ||
			len(popped) != instr.ArgSlots {
			return nil, false
		}
		for poppedIndex, tag := range popped {
			if tag == "" {
				continue
			}
			sourceSlot := instr.ArgSlots - 1 - poppedIndex
			if !ir.SurfaceTextArgumentSlotNoEscapeV1(instr, sourceSlot) {
				return nil, false
			}
		}
		tags := make([]string, instr.RetSlots)
		for returnSlot := range tags {
			sourceSlot, ok := ir.SurfaceTextInoutReturnSourceSlotV1(instr, returnSlot)
			if !ok {
				continue
			}
			poppedIndex := instr.ArgSlots - 1 - sourceSlot
			if poppedIndex >= 0 && poppedIndex < len(popped) {
				tags[returnSlot] = popped[poppedIndex]
			}
		}
		return tags, true
	}
	tags := make([]string, instr.RetSlots)
	summary, ok := summaries[instr.Name]
	if !ok {
		return nil, false
	}
	for i := range tags {
		if i >= len(summary.retTags) {
			continue
		}
		tags[i] = substituteStackSummaryTag(summary.retTags[i], instr.ArgSlots, popped)
	}
	return tags, true
}

func substituteStackSummaryTag(tag string, argSlots int, popped []string) string {
	slot := stackParamSlot(tag)
	if slot < 0 || slot >= argSlots || slot >= len(popped) {
		return ""
	}
	return popped[len(popped)-1-slot]
}

func stackParamTag(slot int) string {
	return fmt.Sprintf("stack-param:%d", slot)
}

func firstStackParamTag(tags []string) string {
	for _, tag := range tags {
		if isStackParamTag(tag) {
			return tag
		}
	}
	return ""
}

func isStackParamTag(tag string) bool {
	return stackParamSlot(tag) >= 0
}

func stackParamSlot(tag string) int {
	const prefix = "stack-param:"
	if !strings.HasPrefix(tag, prefix) {
		return -1
	}
	slot, err := strconv.Atoi(strings.TrimPrefix(tag, prefix))
	if err != nil {
		return -1
	}
	return slot
}

func pushEmptyTags(stack []string, count int) []string {
	for i := 0; i < count; i++ {
		stack = append(stack, "")
	}
	return stack
}

func firstStackTag(tags []string) string {
	for _, tag := range tags {
		if tag != "" {
			return tag
		}
	}
	return ""
}

func cloneStackEscapeState(state stackEscapeState) stackEscapeState {
	return stackEscapeState{
		idx:    state.idx,
		stack:  append([]string(nil), state.stack...),
		locals: append([]string(nil), state.locals...),
	}
}

func stackEscapeStateKey(state stackEscapeState) string {
	var b strings.Builder
	b.WriteString(strconv.Itoa(state.idx))
	b.WriteByte('|')
	for _, tag := range state.stack {
		b.WriteString(tag)
		b.WriteByte(',')
	}
	b.WriteByte('|')
	for i, tag := range state.locals {
		if tag == "" {
			continue
		}
		b.WriteString(strconv.Itoa(i))
		b.WriteByte('=')
		b.WriteString(tag)
		b.WriteByte(',')
	}
	return b.String()
}

func explicitIslandIRKind(alloc allocplan.Allocation) (ir.IRInstrKind, bool) {
	switch alloc.Builtin {
	case "core.island_make_u8":
		return ir.IRIslandMakeSliceU8, true
	case "core.island_make_u16":
		return ir.IRIslandMakeSliceU16, true
	case "core.island_make_i32", "core.island_make_bool":
		return ir.IRIslandMakeSliceI32, true
	default:
		return 0, false
	}
}

func islandIRKindName(kind ir.IRInstrKind) string {
	switch kind {
	case ir.IRIslandMakeSliceU8:
		return "IRIslandMakeSliceU8"
	case ir.IRIslandMakeSliceU16:
		return "IRIslandMakeSliceU16"
	case ir.IRIslandMakeSliceI32:
		return "IRIslandMakeSliceI32"
	case ir.IRIslandReset:
		return "IRIslandReset"
	default:
		return fmt.Sprintf("ir.%d", kind)
	}
}

func regionIRKind(alloc allocplan.Allocation) (ir.IRInstrKind, bool) {
	switch alloc.Builtin {
	case "core.slice_copy_u8", "core.string_copy":
		return ir.IRRegionMakeSliceU8, true
	case "core.slice_copy_u16":
		return ir.IRRegionMakeSliceU16, true
	case "core.slice_copy_i32", "core.slice_copy_bool":
		return ir.IRRegionMakeSliceI32, true
	default:
		return 0, false
	}
}

func regionIRKindName(kind ir.IRInstrKind) string {
	switch kind {
	case ir.IRRegionMakeSliceU8:
		return "IRRegionMakeSliceU8"
	case ir.IRRegionMakeSliceU16:
		return "IRRegionMakeSliceU16"
	case ir.IRRegionMakeSliceI32:
		return "IRRegionMakeSliceI32"
	default:
		return fmt.Sprintf("ir.%d", kind)
	}
}
