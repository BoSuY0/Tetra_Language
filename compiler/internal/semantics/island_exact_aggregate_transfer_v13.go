package semantics

import (
	"tetra_language/compiler/internal/frontend"
	"tetra_language/compiler/internal/releasecontract"
)

// IslandExactAggregateTransferV13 admits closed straight-line functions whose
// complete source proves every owner generation. The accepted struct forms
// either move two distinct owners once or keep one borrowed slice under the
// same Island owner. The enum form replaces one live Island generation with a
// distinct direct birth.
func IslandExactAggregateTransferV13(
	fn *frontend.FuncDecl,
	sig FuncSig,
	types map[string]*TypeInfo,
	module string,
	imports map[string]string,
) bool {
	stmts, ok := islandExactAggregateBodyV13(fn, sig)
	if !ok {
		return false
	}
	return islandHeapStructTransferBodyV13(stmts, types, module, imports) ||
		mutableIslandEnumTransferBodyV13(stmts, types, module, imports)
}

func islandExactAggregateBodyV13(
	fn *frontend.FuncDecl,
	sig FuncSig,
) ([]frontend.Stmt, bool) {
	if fn == nil || fn.Async || fn.HasThrows || fn.Closure ||
		len(fn.TypeParams) != 0 || sig.Generic || sig.Async ||
		sig.ThrowsType != "" || sig.ReturnType != "i32" ||
		sig.ReturnSlots != 1 || sig.TouchesMutableGlobals ||
		len(fn.Params) != 0 || len(sig.ParamTypes) != 0 {
		return nil, false
	}
	stmts := fn.Body
	if len(stmts) == 1 {
		unsafe, ok := stmts[0].(*frontend.UnsafeStmt)
		if !ok {
			return nil, false
		}
		stmts = unsafe.Body
	}
	return stmts, len(stmts) >= 2 && islandZeroReturnV13(stmts[len(stmts)-1])
}

func islandZeroReturnV13(stmt frontend.Stmt) bool {
	ret, ok := stmt.(*frontend.ReturnStmt)
	if !ok || ret.Value == nil {
		return false
	}
	zero, ok := ret.Value.(*frontend.NumberExpr)
	if !ok {
		return false
	}
	value, exact := zero.Int32Value()
	return exact && value == 0
}

func islandHeapStructTransferBodyV13(
	stmts []frontend.Stmt,
	types map[string]*TypeInfo,
	module string,
	imports map[string]string,
) bool {
	switch len(stmts) {
	case 2:
		root, ok := immutableIslandTransferLetV13(stmts[0], module, imports)
		if !ok {
			return false
		}
		literal, ok := root.Value.(*frontend.StructLitExpr)
		return ok && islandHeapStructShapeV13(root.TypeName, types) &&
			islandHeapDirectLiteralV13(literal, root.TypeName, types)
	case 5:
		owner, ownerOK := immutableIslandTransferLetV13(stmts[0], module, imports)
		bytes, bytesOK := immutableIslandTransferLetV13(stmts[1], module, imports)
		frame, frameOK := immutableIslandTransferLetV13(stmts[2], module, imports)
		root, rootOK := immutableIslandTransferLetV13(stmts[3], module, imports)
		if !ownerOK || !bytesOK || !frameOK || !rootOK ||
			owner.TypeName != "island" || bytes.TypeName != "[]u8" ||
			!IslandLiteralBirthV2(owner.Value) ||
			!islandHeapStructShapeV13(root.TypeName, types) {
			return false
		}
		borrowed := islandBorrowedSliceBirthV13(bytes.Value, owner.Name)
		if !borrowed && !islandHeapLiteralBirthV13(bytes.Value) {
			return false
		}
		frameInfo := types[frame.TypeName]
		if frameInfo == nil || frameInfo.Kind != TypeEnum ||
			!islandHeapNamedFrameV13(frame.Value, frameInfo, bytes.Name) {
			return false
		}
		literal, ok := root.Value.(*frontend.StructLitExpr)
		return ok && islandHeapNamedRootV13(
			literal, root.TypeName, types, owner.Name, frame.Name, frame.TypeName,
		)
	default:
		return false
	}
}

type islandTransferLetV13 struct {
	Name     string
	TypeName string
	Value    frontend.Expr
}

func immutableIslandTransferLetV13(
	stmt frontend.Stmt,
	module string,
	imports map[string]string,
) (islandTransferLetV13, bool) {
	let, ok := stmt.(*frontend.LetStmt)
	if !ok || let.Name == "" || let.Mutable || let.Const || let.Value == nil {
		return islandTransferLetV13{}, false
	}
	typeName, err := resolveTypeName(&let.Type, module, imports)
	if err != nil || typeName == "" {
		return islandTransferLetV13{}, false
	}
	return islandTransferLetV13{
		Name: let.Name, TypeName: typeName, Value: let.Value,
	}, true
}

func islandHeapStructShapeV13(
	typeName string,
	types map[string]*TypeInfo,
) bool {
	info := types[typeName]
	if info == nil || info.Kind != TypeStruct || len(info.Fields) != 2 {
		return false
	}
	islandFields := 0
	enumFields := 0
	for _, field := range info.Fields {
		switch {
		case field.TypeName == "island" && field.SlotCount == 1:
			islandFields++
		case islandHeapFrameShapeV13(field.TypeName, types):
			enumFields++
		default:
			return false
		}
	}
	leaves, supported := OwnedReleaseGuardedLeavesV2(typeName, types)
	if !supported || islandFields != 1 || enumFields != 1 || len(leaves) != 2 {
		return false
	}
	islandLeaves := 0
	heapLeaves := 0
	for _, leaf := range leaves {
		switch {
		case leaf.TypeName == "island" && len(leaf.Guards) == 0:
			islandLeaves++
		case leaf.TypeName == "[]u8" && len(leaf.Guards) == 1 &&
			leaf.Guards[0].Kind == releasecontract.ReleaseGuardEnumTagEq:
			heapLeaves++
		default:
			return false
		}
	}
	return islandLeaves == 1 && heapLeaves == 1
}

func islandHeapFrameShapeV13(
	typeName string,
	types map[string]*TypeInfo,
) bool {
	info := types[typeName]
	if info == nil || info.Kind != TypeEnum || info.SlotCount != 3 ||
		len(info.EnumCases) != 2 {
		return false
	}
	bytes, bytesOK := info.CaseMap["bytes"]
	empty, emptyOK := info.CaseMap["empty"]
	return bytesOK && emptyOK && bytes.Ordinal != empty.Ordinal &&
		len(bytes.PayloadTypes) == 1 && bytes.PayloadTypes[0] == "[]u8" &&
		len(bytes.PayloadSlots) == 1 && bytes.PayloadSlots[0] == 2 &&
		len(empty.PayloadTypes) == 0
}

func islandHeapDirectLiteralV13(
	literal *frontend.StructLitExpr,
	typeName string,
	types map[string]*TypeInfo,
) bool {
	info := types[typeName]
	if literal == nil || info == nil || literal.Type.Name != typeName ||
		len(literal.Fields) != 2 {
		return false
	}
	islandFields := 0
	frameFields := 0
	for _, field := range literal.Fields {
		fieldInfo, found := info.FieldMap[field.Name]
		if !found {
			return false
		}
		switch {
		case fieldInfo.TypeName == "island" && IslandLiteralBirthV2(field.Value):
			islandFields++
		case islandHeapFrameShapeV13(fieldInfo.TypeName, types) &&
			islandHeapDirectFrameV13(field.Value, types[fieldInfo.TypeName]):
			frameFields++
		default:
			return false
		}
	}
	return islandFields == 1 && frameFields == 1
}

func islandHeapDirectFrameV13(expr frontend.Expr, info *TypeInfo) bool {
	call, ok := expr.(*frontend.CallExpr)
	if !ok || info == nil || len(call.Args) != 1 {
		return false
	}
	variant, found := enumCaseForConstructorV1(call, info)
	return found && variant.Name == "bytes" &&
		islandHeapLiteralBirthV13(call.Args[0])
}

func islandHeapLiteralBirthV13(expr frontend.Expr) bool {
	call, ok := expr.(*frontend.CallExpr)
	if !ok || call.Name != "core.make_u8" || len(call.Args) != 1 {
		return false
	}
	size, ok := call.Args[0].(*frontend.NumberExpr)
	if !ok {
		return false
	}
	value, exact := size.Int32Value()
	return exact && value > 0
}

func islandBorrowedSliceBirthV13(expr frontend.Expr, owner string) bool {
	call, ok := expr.(*frontend.CallExpr)
	if !ok || call.Name != "core.island_make_u8" || len(call.Args) != 2 {
		return false
	}
	named, ok := call.Args[0].(*frontend.IdentExpr)
	size, sizeOK := call.Args[1].(*frontend.NumberExpr)
	if !ok || !sizeOK {
		return false
	}
	value, exact := size.Int32Value()
	return named.Name == owner && exact && value > 0
}

func islandHeapNamedFrameV13(
	expr frontend.Expr,
	info *TypeInfo,
	bytes string,
) bool {
	call, ok := expr.(*frontend.CallExpr)
	if !ok || info == nil || len(call.Args) != 1 {
		return false
	}
	variant, found := enumCaseForConstructorV1(call, info)
	named, namedOK := call.Args[0].(*frontend.IdentExpr)
	return found && variant.Name == "bytes" && namedOK && named.Name == bytes
}

func islandHeapNamedRootV13(
	literal *frontend.StructLitExpr,
	typeName string,
	types map[string]*TypeInfo,
	owner string,
	frame string,
	frameType string,
) bool {
	info := types[typeName]
	if literal == nil || info == nil || literal.Type.Name != typeName ||
		len(literal.Fields) != 2 {
		return false
	}
	islandFields := 0
	frameFields := 0
	for _, field := range literal.Fields {
		fieldInfo, found := info.FieldMap[field.Name]
		named, namedOK := field.Value.(*frontend.IdentExpr)
		if !found || !namedOK {
			return false
		}
		switch {
		case fieldInfo.TypeName == "island" && named.Name == owner:
			islandFields++
		case fieldInfo.TypeName == frameType && named.Name == frame &&
			islandHeapFrameShapeV13(fieldInfo.TypeName, types):
			frameFields++
		default:
			return false
		}
	}
	return islandFields == 1 && frameFields == 1
}

func mutableIslandEnumTransferBodyV13(
	stmts []frontend.Stmt,
	types map[string]*TypeInfo,
	module string,
	imports map[string]string,
) bool {
	if len(stmts) != 3 {
		return false
	}
	root, ok := stmts[0].(*frontend.LetStmt)
	assign, assignOK := stmts[1].(*frontend.AssignStmt)
	if !ok || !assignOK || root.Name == "" || !root.Mutable || root.Const ||
		root.Value == nil || assign.CompoundValue != nil {
		return false
	}
	typeName, err := resolveTypeName(&root.Type, module, imports)
	if err != nil || !directIslandEnumShapeV13(typeName, types) ||
		!directIslandEnumBirthV13(root.Value, typeName, types) ||
		!directIslandEnumBirthV13(assign.Value, typeName, types) {
		return false
	}
	target, ok := assign.Target.(*frontend.IdentExpr)
	return ok && target.Name == root.Name
}

// DirectIslandEnumShapeV13 identifies the exact two-slot enum layout used by
// the mutable generation proof.
func DirectIslandEnumShapeV13(
	typeName string,
	types map[string]*TypeInfo,
) bool {
	return directIslandEnumShapeV13(typeName, types)
}

func directIslandEnumShapeV13(
	typeName string,
	types map[string]*TypeInfo,
) bool {
	info := types[typeName]
	if info == nil || info.Kind != TypeEnum || info.SlotCount != 2 ||
		len(info.EnumCases) != 2 {
		return false
	}
	held, heldOK := info.CaseMap["held"]
	empty, emptyOK := info.CaseMap["empty"]
	if !heldOK || !emptyOK || held.Ordinal == empty.Ordinal ||
		len(held.PayloadTypes) != 1 || held.PayloadTypes[0] != "island" ||
		len(held.PayloadSlots) != 1 || held.PayloadSlots[0] != 1 ||
		len(empty.PayloadTypes) != 0 {
		return false
	}
	leaves, supported := OwnedReleaseGuardedLeavesV2(typeName, types)
	return supported && len(leaves) == 1 && leaves[0].Path == "held.0" &&
		leaves[0].TypeName == "island" && leaves[0].Offset == 1 &&
		len(leaves[0].Guards) == 1 &&
		leaves[0].Guards[0].Kind == releasecontract.ReleaseGuardEnumTagEq &&
		leaves[0].Guards[0].Offset == 0 &&
		leaves[0].Guards[0].ExpectedOrdinal == held.Ordinal
}

// DirectIslandEnumBirthV13 proves one direct held-case Island birth.
func DirectIslandEnumBirthV13(
	expr frontend.Expr,
	typeName string,
	types map[string]*TypeInfo,
) bool {
	return directIslandEnumBirthV13(expr, typeName, types)
}

func directIslandEnumBirthV13(
	expr frontend.Expr,
	typeName string,
	types map[string]*TypeInfo,
) bool {
	info := types[typeName]
	call, ok := expr.(*frontend.CallExpr)
	if !ok || info == nil || len(call.Args) != 1 {
		return false
	}
	variant, found := enumCaseForConstructorV1(call, info)
	return found && variant.Name == "held" && IslandLiteralBirthV2(call.Args[0])
}
