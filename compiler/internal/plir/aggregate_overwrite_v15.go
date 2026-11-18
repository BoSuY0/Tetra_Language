package plir

import (
	"fmt"
	"strings"

	"tetra_language/compiler/internal/frontend"
	"tetra_language/compiler/internal/semantics"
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
