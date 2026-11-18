package plir

import (
	"strings"

	"tetra_language/compiler/internal/semantics"
)

// guardedSumStructFieldTargetV16 reports a direct field of an explicit-v2
// local whose struct type holds guarded heap enum fields, when that field is
// one of the guarded enums. Its leaves are tracked under the field path, so
// the sum overwrite releases the old case's leaves under the field's own tag
// and installs the new case's leaves under the same paths.
func (b *builder) guardedSumStructFieldTargetV16(target string) bool {
	if b == nil || !b.fn.ExplicitMemoryRuntimeV2 {
		return false
	}
	root, field, dotted := strings.Cut(target, ".")
	if !dotted || root == "" || field == "" || strings.Contains(field, ".") {
		return false
	}
	local, found := b.fn.Locals[root]
	v15 := found && !semantics.GuardedSumStructV16(local.TypeName, b.types) &&
		semantics.AggregateOverwriteStructV15(local.TypeName, b.types)
	if !found || !semantics.GuardedSumStructV16(local.TypeName, b.types) && !v15 {
		return false
	}
	for _, param := range b.fn.Decl.Params {
		if param.Name == root {
			return false
		}
	}
	info := b.types[local.TypeName]
	fieldInfo, known := info.FieldMap[field]
	return known && (semantics.GuardedOwnedSliceEnumV13(fieldInfo.TypeName, b.types) ||
		semantics.GuardedStructPayloadEnumV14(fieldInfo.TypeName, b.types) ||
		v15 && semantics.AggregateOverwriteEnumV15(fieldInfo.TypeName, b.types))
}
