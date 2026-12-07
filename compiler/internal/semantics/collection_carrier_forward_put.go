package semantics

import (
	"strings"

	"tetra_language/compiler/internal/frontend"
)

// A wrapper can hand over its record as-is or first consume its input in a
// local constructor. Only a checked put may receive the backing and the record.
func managedBackingForwardPut(
	body []frontend.Stmt, root, source, sourceType, carrierType string, field FieldInfo,
	funcs map[string]FuncSig, types map[string]*TypeInfo, module string, imports map[string]string,
) bool {
	last := len(body) - 1
	if last < 0 || last > 1 {
		return false
	}
	ret, returned := body[last].(*frontend.ReturnStmt)
	if !returned {
		return false
	}
	call, direct := ret.Value.(*frontend.CallExpr)
	if !direct || !OwnedSliceBranchArmArgsPlainV2(call) {
		return false
	}
	name, err := resolveCheckedCallName(call.Name, funcs, module, imports, call.At)
	callee := funcs[name]
	inout, record, single := managedBackingParameters(callee, types)
	if err != nil || !single || record < 0 || !managedBackingScalarFrame(callee) ||
		len(call.Args) != len(callee.ParamTypes) || callee.ParamTypes[inout] != carrierType ||
		!collectionFieldIdentV1(call.Args[inout], root) {
		return false
	}
	_, forwarded := ManagedBackingInoutField(callee, inout, types)
	if !forwarded {
		return false
	}
	recordType := strings.TrimPrefix(field.TypeName, "[]")
	if last == 0 {
		return sourceType == recordType && collectionFieldIdentV1(call.Args[record], source)
	}
	prepared, bound := body[0].(*frontend.LetStmt)
	if !bound || prepared.Mutable || !collectionFieldIdentV1(call.Args[record], prepared.Name) {
		return false
	}
	ctor, direct := prepared.Value.(*frontend.CallExpr)
	return direct && managedBackingPrepareRecord(
		ctor, source, sourceType, recordType, funcs, module, imports,
	)
}

func managedBackingPrepareRecord(
	call *frontend.CallExpr, source, sourceType, recordType string,
	funcs map[string]FuncSig, module string, imports map[string]string,
) bool {
	name, err := resolveCheckedCallName(call.Name, funcs, module, imports, call.At)
	sig, found := funcs[name]
	if err != nil || !found || !managedBackingLocalFrame(sig) || sig.ReturnType != recordType ||
		!OwnedSliceBranchArmArgsPlainV2(call) || len(call.Args) != len(sig.ParamTypes) ||
		len(sig.Effects) > 1 || len(sig.Effects) == 1 && sig.Effects[0] != "mem" {
		return false
	}
	consumed := false
	for i, typ := range sig.ParamTypes {
		switch semanticStringAt(sig.ParamOwnership, i) {
		case "consume":
			if consumed || typ != sourceType || !collectionFieldIdentV1(call.Args[i], source) {
				return false
			}
			consumed = true
		case "", "owned", "borrow":
			if !managedBackingScalar(typ) {
				return false
			}
		default:
			return false
		}
	}
	return consumed
}
