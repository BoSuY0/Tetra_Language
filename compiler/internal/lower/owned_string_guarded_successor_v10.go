package lower

import (
	"strings"

	"tetra_language/compiler/internal/plir"
	"tetra_language/compiler/internal/semantics"
)

func checkedOwnedStringOptionalFieldBirthV10(
	checked semantics.CheckedFunc, fn plir.Function, types map[string]*semantics.TypeInfo,
	op plir.Operation, binding canonicalReleaseBinding,
) bool {
	if !checked.ExplicitMemoryRuntimeV2 || binding.storage != canonicalReleaseStorageAllocation ||
		binding.binding.TypeName != "str" || binding.slots != 2 ||
		!plir.OwnedStringOptionalInjectionBirthV10(fn, op, binding.binding.ID) {
		return false
	}
	root := strings.TrimPrefix(op.Outputs[0], "local:")
	if !strings.Contains(root, ".") || binding.localName != root+".value" {
		return false
	}
	header, known := canonicalReleaseAggregateFieldStorage(checked, types, root)
	payload, exact := canonicalReleaseAggregateFieldStorage(checked, types, binding.localName)
	return known && exact && header.TypeName == "str?" && header.SlotCount == 3 &&
		payload.TypeName == "str" && payload.SlotCount == 2 &&
		header.Base == payload.Base && payload.Base == binding.local
}
