package semantics

import (
	"reflect"

	"tetra_language/compiler/internal/frontend"
)

// The predecessor scope rule describes borrowed aggregate headers. An enum
// put now transfers a whole guarded claim into this function's local backing
// owner. The mandatory V8 source flow proves its generation and each payload
// birth; PLIR and lowering authenticate that transfer and its physical tag.
func collectionEnumScopeTransferV8(
	target assignTargetInfo, targetType string, value frontend.Expr,
	locals map[string]LocalInfo, types map[string]*TypeInfo, state *regionState,
) bool {
	if !aggregateCollectionRulesV1(state) || target.Global || target.ActorField ||
		scopeEscapeParamOwnershipV1(target.Name, state) != "" {
		return false
	}
	source, named := value.(*frontend.IdentExpr)
	if !named || locals[source.Name].TypeName != targetType ||
		scopeEscapeParamOwnershipV1(source.Name, state) != "" {
		return false
	}
	root := types[locals[target.Name].TypeName]
	elem := types[targetType]
	if root == nil || root.Kind != TypeSlice || root.ElemType != targetType ||
		root.CollectionElement == nil || root.CollectionElement.EnumV7 == nil ||
		elem == nil || elem.CollectionValue == nil ||
		!reflect.DeepEqual(root.CollectionElement, elem.CollectionValue) {
		return false
	}
	derived, err := collectionEnumElementLayoutV7(targetType, types)
	return err == nil && reflect.DeepEqual(derived, elem.CollectionValue)
}
