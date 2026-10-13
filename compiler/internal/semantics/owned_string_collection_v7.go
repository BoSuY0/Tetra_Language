package semantics

import (
	"fmt"
	"strings"

	"tetra_language/compiler/internal/frontend"
)

func (f *collectionOwnershipFlowV1) stringValueOwnershipV7(expr frontend.Expr) (string, bool) {
	name, err := inferExprTypeForDecl(
		expr, f.locals, f.globals, f.funcs, f.types, f.module, f.imports,
	)
	if err != nil || !ownedStringLeafV7(name, f.types) {
		return "", false
	}
	if path, direct := canonicalOwnershipAccessPath(expr); direct {
		root, _, _ := strings.Cut(path, ".")
		return f.owners[root], true
	}
	if index, take := expr.(*frontend.IndexExpr); take {
		if f.state != nil && f.state.collectionTakeExprs[index] {
			return "local", true
		}
		return "", true
	}
	if call, direct := expr.(*frontend.CallExpr); direct {
		if canonicalOwnedStringBirthV1(call.Name) {
			return "local", true
		}
		if receiver, method, found := strings.Cut(call.Name, "."); found && method == "copy" {
			if local := f.locals[receiver]; local.TypeName == "str" {
				return "local", true
			}
		}
		if sig, found := ownedAllocationSliceCallSig(call, f.funcs); found &&
			sig.ReturnType == "str" && sig.ReturnOwnership != "borrow" &&
			sig.ReturnReleaseDescriptor != nil {
			return "local", true
		}
	}
	return "", true
}

func refuseOwnedStringArrayV7(name string, types map[string]*TypeInfo) error {
	_, elem, array := parseArrayTypeName(name)
	if array && stringAggregateContainsV7(elem, types) {
		return fmt.Errorf(
			"owned String array '%s' requires repeated leaf release proof; use []String", name,
		)
	}
	return nil
}

func ownedStringCollectionLayoutV7(
	name string, types map[string]*TypeInfo,
) (*CollectionElementLayoutV1, bool, error) {
	if !ownedStringLeafV7(name, types) {
		return nil, false, nil
	}
	layout := aggregateValueLayoutV1(2)
	layout.OwnedLeaves = []CollectionOwnedLeafLayoutV1{{
		Path: "", TypeName: "str", ValueOffset: 0,
	}}
	finished, err := finishCollectionElementLayoutV1(layout)
	return finished, true, err
}
