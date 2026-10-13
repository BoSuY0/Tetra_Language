package plir

import (
	"strings"

	"tetra_language/compiler/internal/frontend"
	"tetra_language/compiler/internal/semantics"
)

const ownedStringAssemblyNoteV7 = "owned String leaf storage assembly v7"

// A field header now names its successor token. Saved views have different
// value IDs and retain their old owner, so overwrite still invalidates them.
func (b *builder) refreshOwnedStringStorageViewsV7(root string) {
	if !b.fn.ExplicitMemoryRuntimeV2 {
		return
	}
	for path, id := range b.releaseBindingByValue {
		if path != root && !strings.HasPrefix(path, root+".") {
			continue
		}
		binding := b.releaseBindingByID[id]
		if binding.TypeName != "str" || releaseDataflowValuePathV1(binding.ValueID) != path {
			continue
		}
		viewID := valueID(ValueView, path)
		if view, found := b.values[viewID]; found && view.Kind == ValueView && view.Type == "str" {
			view.Lifetime.Owner = binding.ValueID
			view.Provenance.Root = binding.ValueID
			b.values[viewID] = view
		}
	}
}

func (p *cleanupPlanBuilder) ownedStringCleanupGenerationV7(item cleanupPlanItem) cleanupPlanItem {
	if p.builder == nil || !p.builder.fn.ExplicitMemoryRuntimeV2 || len(item.guardIDs) != 0 {
		return item
	}
	births := p.builder.releaseBirthByOwner[item.ownerPath]
	index := p.releaseBirthIndex[item.ownerPath] - 1
	if index < 0 || index >= len(births) {
		return item
	}
	old := p.builder.releaseBindingByID[item.releaseBindingID]
	latest := p.builder.releaseBindingByID[births[index]]
	if old.TypeName == "str" && latest.TypeName == "str" &&
		old.DescriptorID == latest.DescriptorID && len(latest.Tokens) == 1 &&
		len(latest.DropFlags) == 0 &&
		releaseDataflowValuePathV1(old.ValueID) == item.ownerPath &&
		releaseDataflowValuePathV1(latest.ValueID) == item.ownerPath {
		item.releaseBindingID = latest.ID
	}
	return item
}

func (b *builder) ownedStringAssemblyNoteV7(root string, inputs []string, fallback string) string {
	if !b.fn.ExplicitMemoryRuntimeV2 || root == "" {
		return fallback
	}
	for _, input := range inputs {
		binding, live := b.releaseBindingForValue(input)
		if live && binding.TypeName == "str" &&
			strings.HasPrefix(releaseDataflowValuePathV1(binding.ValueID), root+".") {
			return ownedStringAssemblyNoteV7
		}
	}
	return fallback
}

// Assembly does not take an owner. The String already occupies its exact
// field storage, with one authenticated token. Later moves and releases are
// still checked independently. A view or a differently rooted field fails.
func ownedStringAssemblyUseV7(fn Function, op Operation, valueID, typeName string) bool {
	if !fn.ExplicitMemoryRuntimeV2 || op.Kind != OpAggregate ||
		op.Note != ownedStringAssemblyNoteV7 || typeName != "str" ||
		len(op.Outputs) != 1 || len(op.ReleaseUses) != 0 {
		return false
	}
	root := releaseDataflowValuePathV1(op.Outputs[0])
	path := releaseDataflowValuePathV1(valueID)
	if root == "" || !strings.HasPrefix(path, root+".") {
		return false
	}
	descriptor, err := semantics.OwnedAllocationDescriptorIDV1("str")
	if err != nil {
		return false
	}
	for _, binding := range fn.ReleaseBindings {
		if binding.ValueID == valueID && binding.TypeName == "str" &&
			binding.DescriptorID == descriptor && len(binding.Tokens) == 1 &&
			len(binding.DropFlags) == 0 {
			return releaseDataflowInputReadsV1(valueID, op.Inputs)
		}
	}
	return false
}

func (b *builder) ownedStringAggregateInputV7(input, field string) string {
	if b.fn.ExplicitMemoryRuntimeV2 {
		if binding, live := b.releaseBindingForValue(field); live && binding.TypeName == "str" {
			return field
		}
	}
	return input
}

// A named String installed in a field transfers its token. Borrowed Strings
// have no binding and keep the ordinary view path. The assignment is anchored
// to the constructor's source position so lowering can copy the token once.
func (b *builder) moveOwnedStringAggregateFieldV7(target string, expr frontend.Expr) bool {
	if !b.fn.ExplicitMemoryRuntimeV2 || b.typeNameForValuePath(target) != "str" {
		return false
	}
	source := exprPath(expr)
	if source == "" || source == target {
		return false
	}
	binding, live := b.releaseBindingForValue(source)
	if !live || binding.TypeName != "str" {
		return false
	}
	if strings.HasPrefix(target, "$return.") || strings.HasPrefix(target, "$throw.") {
		// An exit packs value slots on the return stack. Its existing source
		// token is transferred there; no local field storage is created.
		b.bindAggregateReleaseAliasV1(target, source)
		return true
	}
	pos, found := ownedStringStatementPositionV7(b.fn.Decl.Body, expr)
	if !found {
		b.setReleaseError("plir: owned String field move has no exact statement")
		return true
	}
	index := b.recordLocalAssignmentPath(target, source, pos)
	b.attachLocalMoveReleaseLifecycle(index, source, target)
	return true
}

func ownedStringStatementPositionV7(
	stmts []frontend.Stmt, needle frontend.Expr,
) (frontend.Position, bool) {
	for _, stmt := range stmts {
		var expr frontend.Expr
		var blocks [][]frontend.Stmt
		switch s := stmt.(type) {
		case *frontend.LetStmt:
			expr = s.Value
		case *frontend.AssignStmt:
			expr = s.Value
		case *frontend.ReturnStmt:
			expr = s.Value
		case *frontend.ThrowStmt:
			expr = s.Value
		case *frontend.IfStmt:
			blocks = [][]frontend.Stmt{s.Then, s.Else}
		case *frontend.IfLetStmt:
			blocks = [][]frontend.Stmt{s.Then, s.Else}
		case *frontend.WhileStmt:
			blocks = [][]frontend.Stmt{s.Body}
		case *frontend.ForRangeStmt:
			blocks = [][]frontend.Stmt{s.Body}
		case *frontend.MatchStmt:
			for _, arm := range s.Cases {
				blocks = append(blocks, arm.Body)
			}
		case *frontend.UnsafeStmt:
			blocks = [][]frontend.Stmt{s.Body}
		case *frontend.IslandStmt:
			blocks = [][]frontend.Stmt{s.Body}
		}
		if ownedStringExpressionContainsV7(expr, needle) {
			return stmt.Pos(), true
		}
		for _, block := range blocks {
			if pos, found := ownedStringStatementPositionV7(block, needle); found {
				return pos, true
			}
		}
	}
	return frontend.Position{}, false
}

func ownedStringExpressionContainsV7(expr, needle frontend.Expr) bool {
	if expr == nil {
		return false
	}
	if expr == needle {
		return true
	}
	switch e := expr.(type) {
	case *frontend.StructLitExpr:
		for _, field := range e.Fields {
			if ownedStringExpressionContainsV7(field.Value, needle) {
				return true
			}
		}
	case *frontend.CallExpr:
		for _, arg := range e.Args {
			if ownedStringExpressionContainsV7(arg, needle) {
				return true
			}
		}
	}
	return false
}
