package semantics

import (
	"fmt"
	"strings"

	"tetra_language/compiler/internal/frontend"
)

type heapEnumFrameFactsV10c struct {
	roots map[string]bool
	err   error
	fn    *frontend.FuncDecl
}

func seedHeapEnumFrameFactsV10c(f *collectionOwnershipFlowV1, fn *frontend.FuncDecl) {
	if f.state == nil || !f.state.explicitMemoryRuntimeV2 {
		return
	}
	checked := CheckedFunc{Decl: fn, Locals: f.locals, ExplicitMemoryRuntimeV2: true,
		CanonicalAggregateReleaseV1: f.state.canonicalAggregateReleaseV1, Async: fn.Async}
	facts := &heapEnumFrameFactsV10c{roots: map[string]bool{}, fn: fn}
	for name := range f.locals {
		if HeapEnumFrameRootV10c(checked, name, f.types) {
			facts.roots[name] = true
		}
	}
	f.state.heapEnumFrameFactsV10c = facts
}

// Check the actual checker authority immediately after binding a constructor.
// A borrowed String or slice cannot fill an active owned leaf in this proof.
func (s *regionState) recordHeapEnumFrameBirthV10c(
	root, name string, value frontend.Expr, types map[string]*TypeInfo,
) {
	facts := s.heapEnumFrameFactsV10c
	if facts == nil || facts.err != nil || !facts.roots[root] {
		return
	}
	info := types[name]
	call, direct := value.(*frontend.CallExpr)
	if !direct || info == nil {
		return // Empty cases and whole named moves acquire no new leaf authority.
	}
	variant, constructor := enumCaseForConstructorV1(call, info)
	if !constructor {
		return
	}
	leaves, _ := OwnedReleaseGuardedLeavesV2(name, types)
	for _, leaf := range leaves {
		if leaf.Guards[0].ExpectedOrdinal == variant.Ordinal &&
			!s.ownedAllocationSlices[joinResourcePath(root, leaf.Path)] {
			facts.err = ownershipDiagnosticf(value.Pos(),
				"guarded enum frame active leaf '%s' requires owned allocation authority", leaf.Path)
			return
		}
	}
}

// Mutable frame enums use one guarded root generation even in an empty case.
// This layout grants no authority: each case birth must conserve its leaf claims.
func heapEnumFrameTypeV10c(name string, types map[string]*TypeInfo) bool {
	if !heapEnumFrameCandidateTypeV10c(name, types) {
		return false
	}
	if heapEnumFrameTypeV12(name, types) {
		return true
	}
	leaves, supported := OwnedReleaseGuardedLeavesV2(name, types)
	if !supported || len(leaves) == 0 {
		return false
	}
	for _, leaf := range leaves {
		if !(ownedAllocationSliceType(leaf.TypeName) || ownedStringLeafV7(leaf.TypeName, types)) ||
			len(leaf.Guards) != 1 || leaf.Guards[0].Path != "" || leaf.Guards[0].Offset != 0 {
			return false
		}
	}
	return true
}

// heapEnumFrameCandidateTypeV10c reports whether name is an enum. Only an enum
// can be a guarded frame type, and this asks nothing else about the type.
func heapEnumFrameCandidateTypeV10c(name string, types map[string]*TypeInfo) bool {
	info := types[name]
	return info != nil && info.Kind == TypeEnum
}

func heapEnumFrameDeclarationsV10c(fn *frontend.FuncDecl) map[string]*frontend.LetStmt {
	decls := map[string]*frontend.LetStmt{}
	assigned := map[string]bool{}
	values := map[string][]frontend.Expr{}
	depth := 0
	nested := func(walk func([]frontend.Stmt), body []frontend.Stmt) {
		depth++
		walk(body)
		depth--
	}
	var walk func([]frontend.Stmt)
	walk = func(body []frontend.Stmt) {
		for _, stmt := range body {
			switch s := stmt.(type) {
			case *frontend.LetStmt:
				if s.Mutable {
					decls[s.Name] = s
				}
			case *frontend.AssignStmt:
				if root, named := s.Target.(*frontend.IdentExpr); named {
					assigned[root.Name] = assigned[root.Name] || depth > 0
					values[root.Name] = append(values[root.Name], s.Value)
				}
			case *frontend.IfStmt:
				nested(walk, s.Then)
				nested(walk, s.Else)
			case *frontend.IfLetStmt:
				nested(walk, s.Then)
				nested(walk, s.Else)
			case *frontend.WhileStmt:
				nested(walk, s.Body)
			case *frontend.MatchStmt:
				for _, arm := range s.Cases {
					nested(walk, arm.Body)
				}
			}
		}
	}
	if fn != nil {
		walk(fn.Body)
	}
	for name, decl := range decls {
		selected := assigned[name] && heapEnumFrameCaseSyntaxV10c(decl.Value, decl.Type.Name)
		for _, value := range values[name] {
			id, named := value.(*frontend.IdentExpr)
			staged := named && strings.HasPrefix(id.Name, "$enumFrameV10c_")
			selected = selected && (staged || heapEnumFrameCaseSyntaxV10c(value, decl.Type.Name))
		}
		if !selected {
			delete(decls, name)
		}
	}
	return decls
}

// Select the missing conditional-constructor proof only. Producer, borrowed,
// named-move and straight-line roots retain their predecessor construction.
func heapEnumFrameCaseSyntaxV10c(value frontend.Expr, name string) bool {
	path := ""
	if call, direct := value.(*frontend.CallExpr); direct {
		path = call.Name
	} else if field, constant := value.(*frontend.FieldAccessExpr); constant {
		path, _ = resourcePathForExpr(field)
	}
	dot := strings.LastIndex(path, ".")
	return name != "" && dot > 0 &&
		(path[:dot] == name || strings.HasSuffix(path[:dot], "."+name))
}

func prepareHeapEnumFrameLayoutsV10c(
	fn *frontend.FuncDecl, types map[string]*TypeInfo, module string, imports map[string]string,
) error {
	if fn == nil || fn.Async || fn.HasThrows || fn.Closure {
		return nil
	}
	if err := checkHeapEnumFrameConstructorsV10c(fn, types, module, imports); err != nil {
		return err
	}
	for _, decl := range heapEnumFrameDeclarationsV10c(fn) {
		name, err := resolveTypeName(&decl.Type, module, imports)
		if err != nil || !heapEnumFrameTypeV10c(name, types) {
			continue
		}
		info := types[name]
		if info.CollectionValue == nil {
			layout, err := collectionEnumElementLayoutV7(name, types)
			if err != nil {
				return ownershipDiagnosticf(decl.At, "guarded enum frame layout: %s", err)
			}
			info.CollectionValue = layout
		}
	}
	stageHeapEnumFrameReplacementsV10c(fn, types, module, imports)
	return nil
}

func checkHeapEnumFrameConstructorsV10c(
	fn *frontend.FuncDecl, types map[string]*TypeInfo, module string, imports map[string]string,
) error {
	roots := map[string]string{}
	for name, decl := range heapEnumFrameDeclarationsV10c(fn) {
		typeName, _ := resolveTypeName(&decl.Type, module, imports)
		if heapEnumFrameTypeV10c(typeName, types) {
			roots[name] = typeName
		}
	}
	// The walk refuses only a write to a root.
	if len(roots) == 0 {
		return nil
	}
	_, err := rewriteGlobalNodesV7(fn.Body, func(raw any) (any, error) {
		var name string
		var value frontend.Expr
		switch stmt := raw.(type) {
		case *frontend.LetStmt:
			name, value = stmt.Name, stmt.Value
		case *frontend.AssignStmt:
			if id, named := stmt.Target.(*frontend.IdentExpr); named {
				name, value = id.Name, stmt.Value
			}
		}
		typeName := roots[name]
		if typeName == "" || value == nil {
			return raw, nil
		}
		if id, named := value.(*frontend.IdentExpr); named &&
			(strings.HasPrefix(id.Name, "$enumFrameV10c_") || roots[id.Name] == typeName) {
			return raw, nil
		}
		call, direct := value.(*frontend.CallExpr)
		if field, constant := value.(*frontend.FieldAccessExpr); constant {
			path, _ := resourcePathForExpr(field)
			call, direct = &frontend.CallExpr{Name: path, At: field.At}, true
		}
		if !direct || !heapEnumCaseConstructorV10c(call, typeName, types, module, imports) {
			return nil, ownershipDiagnosticf(value.Pos(),
				"guarded enum frame requires a direct case constructor or another guarded frame; "+
					"producer and borrowed roots need a whole-generation proof")
		}
		return raw, nil
	})
	return err
}

func heapEnumCaseConstructorV10c(
	call *frontend.CallExpr, name string, types map[string]*TypeInfo,
	module string, imports map[string]string,
) bool {
	if call == nil || len(call.TypeArgs) != 0 {
		return false
	}
	dot := strings.LastIndex(call.Name, ".")
	if dot < 1 || dot == len(call.Name)-1 {
		return false
	}
	resolved, err := resolveTypeName(&frontend.TypeRef{Name: call.Name[:dot]}, module, imports)
	info := types[name]
	if err != nil || resolved != name || info == nil || info.Kind != TypeEnum {
		return false
	}
	variant, found := info.CaseMap[call.Name[dot+1:]]
	return found && len(call.Args) == len(variant.PayloadTypes)
}

// The root construction has no partial-leaf drop-state ABI. It can observe
// payloads or move a whole frame, but cannot move one binder or return this root.
func validateHeapEnumFrameMovesV10c(
	fn *frontend.FuncDecl, locals map[string]LocalInfo, types map[string]*TypeInfo,
	state *regionState,
) error {
	if state == nil || !state.explicitMemoryRuntimeV2 || fn == nil {
		return nil
	}
	if facts := state.heapEnumFrameFactsV10c; facts != nil && facts.err != nil {
		return facts.err
	}
	checked := CheckedFunc{Decl: fn, Locals: locals, ExplicitMemoryRuntimeV2: true,
		CanonicalAggregateReleaseV1: state.canonicalAggregateReleaseV1,
		Async:                       fn.Async}
	// Every refusal below names a root.
	if !heapEnumFrameRootPossibleV10c(checked, types) {
		return nil
	}
	if state.sumPayloadMovesV3 != nil {
		for arm, fact := range state.sumPayloadMovesV3.match {
			if fact.PartiallyConsumed && HeapEnumFrameRootV10c(checked, fact.Scrutinee, types) {
				return ownershipDiagnosticf(arm.At,
					"guarded enum frame payload move requires partial-root drop-state proof")
			}
		}
		for arm, fact := range state.sumPayloadMovesV3.ifLet {
			if fact.PartiallyConsumed && HeapEnumFrameRootV10c(checked, fact.Scrutinee, types) {
				return ownershipDiagnosticf(arm.At,
					"guarded enum frame payload move requires partial-root drop-state proof")
			}
		}
	}
	_, err := rewriteGlobalNodesV7(fn.Body, func(raw any) (any, error) {
		var value frontend.Expr
		switch stmt := raw.(type) {
		case *frontend.ReturnStmt:
			value = stmt.Value
		case *frontend.DropStmt:
			value = stmt.Value
		}
		if id, named := value.(*frontend.IdentExpr); named &&
			HeapEnumFrameRootV10c(checked, id.Name, types) {
			return nil, ownershipDiagnosticf(value.Pos(),
				"guarded enum frame return or explicit drop requires its whole-root exit proof")
		}
		return raw, nil
	})
	return err
}

// heapEnumFrameRootLaneV10c reports whether fn is a function that can have a
// guarded enum frame root: one of the explicit lane that is not async, does
// not throw and is not a closure.
func heapEnumFrameRootLaneV10c(fn CheckedFunc) bool {
	return fn.ExplicitMemoryRuntimeV2 && fn.CanonicalAggregateReleaseV1 && fn.Decl != nil &&
		!fn.Async && fn.ThrowsType == "" && !fn.Decl.Async && !fn.Decl.HasThrows && !fn.Decl.Closure
}

// heapEnumFrameRootPossibleV10c reports whether fn can have a guarded enum
// frame root. When it is false, HeapEnumFrameRootV10c is false for every
// name: the type of a root is the type of the local with its name, or the
// empty type name when fn has no such local, and a frame type is an enum.
func heapEnumFrameRootPossibleV10c(fn CheckedFunc, types map[string]*TypeInfo) bool {
	if !heapEnumFrameRootLaneV10c(fn) {
		return false
	}
	if heapEnumFrameCandidateTypeV10c("", types) {
		return true
	}
	for _, local := range fn.Locals {
		if heapEnumFrameCandidateTypeV10c(local.TypeName, types) {
			return true
		}
	}
	return false
}

func HeapEnumFrameRootV10c(fn CheckedFunc, name string, types map[string]*TypeInfo) bool {
	if !heapEnumFrameRootLaneV10c(fn) {
		return false
	}
	root, _, _ := strings.Cut(name, "$overwrite")
	if strings.HasPrefix(root, "$enumFrameV10c_") {
		return heapEnumFrameTypeV10c(fn.Locals[root].TypeName, types)
	}
	return heapEnumFrameDeclarationsV10c(fn.Decl)[root] != nil &&
		heapEnumFrameTypeV10c(fn.Locals[root].TypeName, types)
}

// The source owner must exist before the target is retired. Ordinary named
// local checking proves that birth; the later assignment moves the whole claim.
func stageHeapEnumFrameReplacementsV10c(
	fn *frontend.FuncDecl, types map[string]*TypeInfo, module string, imports map[string]string,
) {
	decls := heapEnumFrameDeclarationsV10c(fn)
	var walk func([]frontend.Stmt) []frontend.Stmt
	walk = func(body []frontend.Stmt) []frontend.Stmt {
		var out []frontend.Stmt
		for _, raw := range body {
			switch stmt := raw.(type) {
			case *frontend.AssignStmt:
				root, named := stmt.Target.(*frontend.IdentExpr)
				if !named || decls[root.Name] == nil {
					break
				}
				name, _ := resolveTypeName(&decls[root.Name].Type, module, imports)
				if !heapEnumFrameTypeV10c(name, types) {
					break
				}
				if _, alreadyNamed := stmt.Value.(*frontend.IdentExpr); alreadyNamed {
					break
				}
				if _, call := stmt.Value.(*frontend.CallExpr); !call {
					if _, field := stmt.Value.(*frontend.FieldAccessExpr); !field {
						break
					}
				}
				pos := stmt.Value.Pos()
				temporary := fmt.Sprintf("$enumFrameV10c_%d_%d", pos.Line, pos.Col)
				out = append(out, &frontend.LetStmt{Name: temporary, At: pos,
					Type: decls[root.Name].Type, Value: stmt.Value})
				copy := *stmt
				copy.Value = &frontend.IdentExpr{Name: temporary, At: pos}
				raw = &copy
			case *frontend.IfStmt:
				stmt.Then, stmt.Else = walk(stmt.Then), walk(stmt.Else)
			case *frontend.IfLetStmt:
				stmt.Then, stmt.Else = walk(stmt.Then), walk(stmt.Else)
			case *frontend.WhileStmt:
				stmt.Body = walk(stmt.Body)
			case *frontend.MatchStmt:
				for i := range stmt.Cases {
					stmt.Cases[i].Body = walk(stmt.Cases[i].Body)
				}
			}
			out = append(out, raw)
		}
		return out
	}
	fn.Body = walk(fn.Body)
}
