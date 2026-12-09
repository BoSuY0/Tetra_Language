package plir

import (
	"fmt"
	"strings"
	"tetra_language/compiler/frontend/syntax"
	"tetra_language/compiler/ir/releasecontract"
	"tetra_language/compiler/sema/semantics"
	"unicode"
)

// sumOverwriteReplacementV15 names the staged release root that replaces a
// canonical enum or optional target as a whole. The RHS staged as the
// target's own type is that root. An optional target of a v15 enum element
// stages a call result of the element type under temporary.value, so that
// element root replaces the target and moves into target.value.
func (b *builder) sumOverwriteReplacementV15(target, temporary string) string {
	targetType := b.typeNameForValuePath(target)
	if replacement, born := b.releaseBindingForValue(temporary); born {
		if replacement.TypeName == targetType {
			return temporary
		}
		return ""
	}
	info := b.types[targetType]
	if info == nil || info.Kind != semantics.TypeOptional ||
		!semantics.AggregateOverwriteEnumV15(info.ElemType, b.types) {
		return ""
	}
	element := temporary + ".value"
	if replacement, born := b.releaseBindingForValue(element); born &&
		replacement.TypeName == info.ElemType &&
		releaseOperationValueMatches(replacement.ValueID, element) {
		return element
	}
	return ""
}

// returnFieldCopyTargetV15 stages an owned copy into a field of the frame's
// return value when an earlier exit already copied into that field. Every
// exit builds its own return literal and a return ends its path, so the two
// copies sit on disjoint exits, but each copy site needs its own allocation
// identity. The later copy is born under the field's overwrite name, which
// lowering resolves to the field's own return storage, and then moves into
// the field path the aggregate reads, as a reassigned local's copy does.
func (b *builder) returnFieldCopyTargetV15(value frontend.Expr, fieldTarget string) string {
	call, direct := value.(*frontend.CallExpr)
	if b == nil || !direct || !strings.HasPrefix(fieldTarget, "$return.") ||
		strings.Contains(fieldTarget, "$overwrite") {
		return fieldTarget
	}
	name := call.Name
	if builtin, ok := semantics.ResolveBuiltinAlias(name); ok {
		name = builtin
	}
	if _, slice := sliceCopyElem(name); !slice && !stringCopyBuiltin(name) {
		return fieldTarget
	}
	if _, exists := b.values[valueID(ValueAllocIntent, fieldTarget)]; !exists {
		return fieldTarget
	}
	return fmt.Sprintf("%s$overwrite%d", fieldTarget, b.opSeq)
}

// releaseDataflowInactiveSumRootReadV16 reports an operation that reaches a
// sum payload leaf, which is not live, only through an ancestor of that leaf's
// sum root. These reads never touch the leaf's own storage. A match guard on
// the sum root reads only its discriminant. An aggregate birth that assembles
// a parent from the sum before the leaf exists on any path copies the root as
// it is. The overwrite's drop of a call root that held the whole sum, before
// the leaf exists on any path, releases that root's storage, which the root's
// own lattice proves.
// A released leaf qualifies only when overwrites of its sum retired it, so
// the root that the guard reads holds a newer value; an explicit drop of a
// constructor's source leaves the old case in place for a later arm to read.
// Every exact read of the leaf, and any other read of an ancestor, still needs
// a live owner.
func releaseDataflowInactiveSumRootReadV16(
	fn Function, group map[string]bool, alias string, op Operation, state releaseStateV1,
) bool {
	owner := releaseDataflowValuePathV1(alias)
	if owner == "" || state&releaseLiveV1 != 0 ||
		state&releaseReleasedV1 != 0 && !releaseDataflowOverwriteRetiredV16(fn, group) {
		return false
	}
	drop := op.Kind == OpRelease && len(op.Inputs) == 1 && len(op.ReleaseUses) == 1 &&
		op.ReleaseUses[0].Role == ReleaseUseDrop && state == releaseUnbornV1
	guard := op.Kind == OpGuard || drop
	if !guard && (op.Kind != OpAggregate || !aggregateBirthNoteV1(op.Note) ||
		state != releaseUnbornV1) {
		return false
	}
	reached := false
	for _, input := range op.Inputs {
		if !releaseDataflowInputReadsV1(alias, []string{input}) {
			continue
		}
		path := releaseDataflowValuePathV1(input)
		if path == "" {
			path = input
		}
		rest, ancestor := strings.CutPrefix(owner, path+".")
		if !ancestor || strings.ContainsAny(input, " ()[]") {
			return false
		}
		if guard && !sumPayloadLeafRestV16(rest, true) ||
			!guard && !sumPayloadLeafRestV16(rest, false) {
			return false
		}
		reached = true
	}
	return reached
}

// releaseDataflowOverwriteRetiredV16 reports a binding group that only the
// drops of owned overwrites release, and at least one of them.
func releaseDataflowOverwriteRetiredV16(fn Function, group map[string]bool) bool {
	retired := false
	for _, op := range fn.Ops {
		for _, use := range op.ReleaseUses {
			if use.Role != ReleaseUseDrop || !group[use.BindingID] {
				continue
			}
			if op.Kind != OpRelease ||
				op.Note != "owned overwrite drops previous value after RHS evaluation" {
				return false
			}
			retired = true
		}
	}
	return retired
}

// sumPayloadLeafRestV16 reports a relative leaf path that enters an enum case
// payload: a case name followed by a payload index. A direct guard needs the
// case to be the first segment, so the guarded value is the sum root itself.
func sumPayloadLeafRestV16(rest string, direct bool) bool {
	segments := strings.Split(rest, ".")
	for index := 0; index+1 < len(segments); index++ {
		if releaseIdentifierV16(segments[index]) && releaseDigitsV16(segments[index+1]) {
			return true
		}
		if direct {
			return false
		}
	}
	return false
}

func releaseIdentifierV16(segment string) bool {
	if segment == "" || strings.Contains(segment, "$") {
		return false
	}
	for index, r := range segment {
		if !unicode.IsLetter(r) && r != '_' && (index == 0 || !unicode.IsDigit(r)) {
			return false
		}
	}
	return true
}

func releaseDigitsV16(segment string) bool {
	if segment == "" {
		return false
	}
	for _, r := range segment {
		if r < '0' || r > '9' {
			return false
		}
	}
	return true
}

// releaseDataflowLeafPhaseRootV16 reports a root binding of an enum value
// whose path also carries case leaf bindings of its own. A case constructor
// births the value leaf by leaf under the path; a later call replacement then
// installs one call root under the same path after the overwrite released the
// old case's leaves. Before that root's birth the path's value belongs to the
// leaf bindings, so the leaf phase's assembly writes and reads the path
// without the root. The lattice still rejects any such write or read while
// the root is live on some path.
func releaseDataflowLeafPhaseRootV16(
	fn Function, binding ReleaseBindingV1,
	descriptors map[string]releasecontract.ReleaseDescriptorV1,
) bool {
	descriptor, found := descriptors[binding.DescriptorID]
	if !found || descriptor.Layout.Kind != releasecontract.ReleaseLayoutEnum {
		return false
	}
	owner := releaseDataflowValuePathV1(binding.ValueID)
	if owner == "" || strings.Contains(owner, "$") {
		return false
	}
	for _, other := range fn.ReleaseBindings {
		rest, leaf := strings.CutPrefix(releaseDataflowValuePathV1(other.ValueID), owner+".")
		if leaf && sumPayloadLeafRestV16(rest, true) {
			return true
		}
	}
	return false
}

// releaseDataflowLeafPhaseOpV16 reports an aggregate birth of the leaf
// phase of binding's root: it sits in the entry block before every operation
// that mentions the root's group. The entry block runs once, before any other
// block, so the root is unborn there on every path.
func releaseDataflowLeafPhaseOpV16(
	fn Function, binding ReleaseBindingV1, group map[string]bool, op Operation,
	descriptors map[string]releasecontract.ReleaseDescriptorV1,
) bool {
	if op.Kind != OpAggregate || !aggregateBirthNoteV1(op.Note) ||
		!releaseDataflowLeafPhaseRootV16(fn, binding, descriptors) {
		return false
	}
	ops := map[string]Operation{}
	for _, candidate := range fn.Ops {
		ops[candidate.ID] = candidate
	}
	for _, block := range fn.Blocks {
		if !block.Entry {
			continue
		}
		for _, id := range block.Ops {
			if id == op.ID {
				return true
			}
			for _, use := range ops[id].ReleaseUses {
				if group[use.BindingID] {
					return false
				}
			}
		}
	}
	return false
}

// releaseDataflowLeafPhaseAssemblyV16 reports an operation of the leaf phase
// while the root is unborn on every path: an aggregate birth that writes the
// root's path from that path's own case leaves or assembles a parent from the
// path, or the overwrite's drop of an old case leaf.
func releaseDataflowLeafPhaseAssemblyV16(
	fn Function, binding ReleaseBindingV1, group map[string]bool, op Operation,
	state releaseStateV1,
	descriptors map[string]releasecontract.ReleaseDescriptorV1,
) bool {
	if state == releaseUnbornV1 && op.Kind == OpRelease &&
		releaseDataflowLeafPhaseRootV16(fn, binding, descriptors) {
		return releaseDataflowLeafPhaseDropV16(fn, binding, op)
	}
	if state != releaseUnbornV1 ||
		!releaseDataflowLeafPhaseOpV16(fn, binding, group, op, descriptors) {
		return false
	}
	owner := releaseDataflowValuePathV1(binding.ValueID)
	for _, input := range op.Inputs {
		path := releaseDataflowValuePathV1(input)
		if strings.ContainsAny(input, " ()[]") {
			if releaseDataflowInputReadsV1(binding.ValueID, []string{input}) {
				return false
			}
			continue
		}
		if path == owner || strings.HasPrefix(path, owner+".") ||
			!releaseDataflowInputReadsV1(binding.ValueID, []string{input}) {
			continue
		}
		return false
	}
	return true
}

// releaseDataflowLeafPhaseDropV16 reports a release whose every input is the
// exact value of a case leaf binding of the root that the release drops. The
// leaf binding's own lattice proves that drop.
func releaseDataflowLeafPhaseDropV16(fn Function, root ReleaseBindingV1, op Operation) bool {
	owner := releaseDataflowValuePathV1(root.ValueID)
	dropped := map[string]bool{}
	for _, use := range op.ReleaseUses {
		if use.Role == ReleaseUseDrop {
			dropped[use.BindingID] = true
		}
	}
	for _, input := range op.Inputs {
		covered := false
		for _, leaf := range fn.ReleaseBindings {
			rest, below := strings.CutPrefix(releaseDataflowValuePathV1(leaf.ValueID), owner+".")
			covered = covered || dropped[leaf.ID] && below && sumPayloadLeafRestV16(rest, true) &&
				releaseOperationValueMatches(leaf.ValueID, input)
		}
		if !covered {
			return false
		}
	}
	return len(op.Inputs) != 0
}

// dropGuardedSumFieldCallRootV16 releases the call root that a guarded enum
// field of a local struct still holds when a write replaces it with a value
// that is no call root: a case constructor, a payload-less case or a local.
// The call result owns the whole field as one root, so the leaf drops of the
// overwrite find nothing; this drop retires that root after the RHS ran.
func (b *builder) dropGuardedSumFieldCallRootV16(stmt *frontend.AssignStmt, target string) bool {
	if !strings.Contains(target, ".") || !b.guardedSumStructFieldTargetV16(target) {
		return false
	}
	old, live := b.releaseBindingForValue(target)
	if !live || !releaseOperationValueMatches(old.ValueID, target) ||
		old.TypeName != b.typeNameForValuePath(target) {
		return false
	}
	use, ok := b.terminalReleaseUseForValue(target, ReleaseUseDrop, old.DescriptorID)
	if !ok {
		return false
	}
	b.addOperation(Operation{
		Kind: OpRelease, Source: sourceString(stmt.At), Inputs: []string{old.ValueID},
		Note:        "owned overwrite drops previous value after RHS evaluation",
		ReleaseUses: []ReleaseUseV1{use},
	})
	delete(b.releaseBindingByValue, target)
	return true
}
