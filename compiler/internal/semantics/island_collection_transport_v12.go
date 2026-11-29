package semantics

import (
	"fmt"
	"strings"

	"tetra_language/compiler/internal/frontend"
)

const islandCollectionTransportDiagnosticV12 = "Island collection transport requires one " +
	"straight-line put/take pair per stable slot"

func islandCollectionIndexV12(
	expr frontend.Expr,
	locals map[string]LocalInfo,
	types map[string]*TypeInfo,
) (*frontend.IndexExpr, string, bool) {
	index, indexed := expr.(*frontend.IndexExpr)
	if !indexed || index == nil {
		return nil, "", false
	}
	base, direct := index.Base.(*frontend.IdentExpr)
	if !direct || base == nil {
		return nil, "", false
	}
	local, declared := locals[base.Name]
	info := types[local.TypeName]
	if !declared || info == nil || info.Kind != TypeSlice ||
		info.CollectionElement == nil || len(info.CollectionElement.OwnedLeaves) != 1 ||
		!info.CollectionElement.OwnedLeaves[0].IslandV12 {
		return nil, "", false
	}
	number, stable := index.Index.(*frontend.NumberExpr)
	if !stable || number == nil {
		return index, "", false
	}
	key := fmt.Sprintf("%s[%d]", base.Name, number.Literal.MagnitudeU64)
	return index, key, true
}

func islandCollectionLiteralLeafV12(
	expr frontend.Expr,
	typeName string,
	leafPath string,
	types map[string]*TypeInfo,
) (frontend.Expr, bool) {
	current := expr
	currentType := typeName
	for _, segment := range strings.Split(leafPath, ".") {
		literal, ok := current.(*frontend.StructLitExpr)
		info := types[currentType]
		if !ok || literal == nil || info == nil || info.Kind != TypeStruct {
			return nil, false
		}
		field, found := info.FieldMap[segment]
		if !found {
			return nil, false
		}
		var next frontend.Expr
		for _, init := range literal.Fields {
			if init.Name == segment {
				next = init.Value
				break
			}
		}
		if next == nil {
			return nil, false
		}
		current = next
		currentType = field.TypeName
	}
	return current, currentType == "island"
}

func prepareIslandCollectionTransportV12(
	fn *frontend.FuncDecl,
	locals map[string]LocalInfo,
	types map[string]*TypeInfo,
	state *regionState,
) error {
	if fn == nil || state == nil || !state.canonicalAggregateReleaseV1 ||
		!state.explicitMemoryRuntimeV2 {
		return nil
	}
	selected := false
	for _, local := range locals {
		if strings.HasPrefix(local.TypeName, "[]") {
			if err := prepareCollectionConstructionV7(local.TypeName, types, state); err != nil {
				return err
			}
		}
		info := types[local.TypeName]
		selected = selected || info != nil && info.Kind == TypeSlice &&
			info.CollectionElement != nil && len(info.CollectionElement.OwnedLeaves) == 1 &&
			info.CollectionElement.OwnedLeaves[0].IslandV12
	}
	if !selected {
		return nil
	}

	live := make(map[string]bool)
	completed := make(map[string]bool)
	var walk func([]frontend.Stmt) error
	walk = func(body []frontend.Stmt) error {
		for _, raw := range body {
			switch stmt := raw.(type) {
			case *frontend.UnsafeStmt:
				if err := walk(stmt.Body); err != nil {
					return err
				}
			case *frontend.AssignStmt:
				index, key, exact := islandCollectionIndexV12(stmt.Target, locals, types)
				if index == nil {
					continue
				}
				if !exact || live[key] || completed[key] {
					return ownershipDiagnosticf(stmt.At,
						islandCollectionTransportDiagnosticV12)
				}
				base := index.Base.(*frontend.IdentExpr)
				baseType := locals[base.Name].TypeName
				layout := types[baseType].CollectionElement
				value, ok := islandCollectionLiteralLeafV12(
					stmt.Value, types[baseType].ElemType, layout.OwnedLeaves[0].Path, types,
				)
				if !ok {
					return ownershipDiagnosticf(stmt.At,
						islandCollectionTransportDiagnosticV12)
				}
				state.islandCollectionStoresV12[stmt] = true
				state.islandCollectionStoreValuesV12[stmt] = value
				state.islandCollectionSlotLeavesV12[key] = layout.OwnedLeaves[0].Path
				live[key] = true
			case *frontend.LetStmt:
				index, key, exact := islandCollectionIndexV12(stmt.Value, locals, types)
				if index == nil {
					continue
				}
				base := index.Base.(*frontend.IdentExpr)
				baseType := locals[base.Name].TypeName
				if !exact || !live[key] || stmt.Type.Name != types[baseType].ElemType {
					return ownershipDiagnosticf(stmt.At,
						islandCollectionTransportDiagnosticV12)
				}
				state.islandCollectionTakesV12[index] = true
				delete(live, key)
				completed[key] = true
			case *frontend.ReturnStmt, *frontend.ThrowStmt:
				if len(live) != 0 {
					return ownershipDiagnosticf(raw.Pos(),
						islandCollectionTransportDiagnosticV12)
				}
			case *frontend.IfStmt, *frontend.IfLetStmt, *frontend.WhileStmt,
				*frontend.ForRangeStmt, *frontend.MatchStmt, *frontend.DeferStmt,
				*frontend.IslandStmt:
				return ownershipDiagnosticf(raw.Pos(),
					islandCollectionTransportDiagnosticV12)
			}
		}
		return nil
	}
	if err := walk(fn.Body); err != nil {
		return err
	}
	if len(live) != 0 {
		return ownershipDiagnosticf(fn.Pos,
			islandCollectionTransportDiagnosticV12)
	}
	return nil
}

func (s *regionState) captureIslandCollectionStoreV12(
	stmt *frontend.AssignStmt,
	funcs map[string]FuncSig,
	module string,
	imports map[string]string,
) error {
	if s == nil || !s.islandCollectionStoresV12[stmt] {
		return nil
	}
	index := stmt.Target.(*frontend.IndexExpr)
	base := index.Base.(*frontend.IdentExpr)
	number := index.Index.(*frontend.NumberExpr)
	key := fmt.Sprintf("%s[%d]", base.Name, number.Literal.MagnitudeU64)
	source, err := resourceSourceForExpr(
		s.islandCollectionStoreValuesV12[stmt], funcs, module, imports, s,
	)
	if err != nil {
		return err
	}
	if source.ambiguous || source.unknown || !source.known {
		return ownershipDiagnosticf(stmt.At,
			"Island collection put requires known, unambiguous ownership")
	}
	s.islandCollectionSlotSourcesV12[key] = source.name
	return nil
}

func bindIslandCollectionTakeV12(
	name string,
	expr frontend.Expr,
	state *regionState,
) (bool, error) {
	index, ok := expr.(*frontend.IndexExpr)
	if state == nil || !ok || index == nil || !state.islandCollectionTakesV12[index] {
		return false, nil
	}
	base := index.Base.(*frontend.IdentExpr)
	number := index.Index.(*frontend.NumberExpr)
	key := fmt.Sprintf("%s[%d]", base.Name, number.Literal.MagnitudeU64)
	source := state.islandCollectionSlotSourcesV12[key]
	leaf := state.islandCollectionSlotLeavesV12[key]
	if source == "" || leaf == "" {
		return true, ownershipDiagnosticf(index.At,
			"Island collection take has no live source authority")
	}
	state.clearResourceTree(name)
	state.bindTransferredResource(joinResourcePath(name, leaf), source)
	delete(state.islandCollectionSlotSourcesV12, key)
	return true, nil
}
