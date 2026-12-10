package semantics

import "tetra_language/compiler/frontend/syntax"

type ownedSliceFlowBoundaryV2 struct {
	returnType           string
	branchBorn           map[string]bool
	unsafeTryAssignments map[*frontend.AssignStmt]bool
}

func newOwnedSliceFlowBoundaryV2(
	fn *frontend.FuncDecl, sig FuncSig, explicit bool,
) *ownedSliceFlowBoundaryV2 {
	if !explicit || fn == nil || sig.Async {
		return nil
	}
	flow := &ownedSliceFlowBoundaryV2{branchBorn: map[string]bool{},
		unsafeTryAssignments: map[*frontend.AssignStmt]bool{}}
	if semanticNormalizeOwnership(sig.ReturnOwnership) != "borrow" {
		flow.returnType = sig.ReturnType
	}
	var walk func([]frontend.Stmt, int, int)
	walk = func(stmts []frontend.Stmt, arms, loops int) {
		for _, stmt := range stmts {
			switch value := stmt.(type) {
			case *frontend.AssignStmt:
				flow.unsafeTryAssignments[value] = arms != 0 && loops == 0
			case *frontend.IfStmt:
				walk(value.Then, arms+1, loops)
				walk(value.Else, arms+1, loops)
			case *frontend.IfLetStmt:
				walk(value.Then, arms+1, loops)
				walk(value.Else, arms+1, loops)
			case *frontend.MatchStmt:
				for _, arm := range value.Cases {
					walk(arm.Body, arms+1, loops)
				}
			case *frontend.WhileStmt:
				walk(value.Body, arms, loops+1)
			case *frontend.ForRangeStmt:
				walk(value.Body, arms, loops+1)
			}
		}
	}
	walk(fn.Body, 0, 0)
	return flow
}

// Only bare, fresh results cross this additional materialization boundary.
// Existing statement handling remains responsible for every other shape.
func (s *releaseDataflowBoundaryV1) ownedSliceStatementV2(stmt frontend.Stmt) (bool, bool) {
	flow := s.ownedSliceFlowV2
	if flow == nil {
		return false, true
	}
	switch value := stmt.(type) {
	case *frontend.LetStmt:
		name, err := resolveTypeName(&value.Type, s.module, s.imports)
		if err == nil && name == "str" && s.ownedStringMatchBranchBirthV16(value.Value) {
			s.locals[value.Name] = true
			s.localTypes[value.Name] = name
			s.owners[value.Name] = true
			flow.branchBorn[value.Name] = true
			return true, true
		}
		if err != nil || !ownedAllocationSliceType(name) {
			return false, true
		}
		if source, ok := value.Value.(*frontend.IdentExpr); ok && flow.branchBorn[source.Name] {
			flow.branchBorn[value.Name] = true
		}
		branch := s.ownedSliceBranchBirthV2(name, value.Value)
		if !branch && !s.directThrowingOwnedSliceTryV2(name, value.Value) {
			return false, true
		}
		s.locals[value.Name] = true
		s.localTypes[value.Name] = name
		s.owners[value.Name] = true
		flow.branchBorn[value.Name] = branch
		return true, true
	case *frontend.AssignStmt:
		target, direct := value.Target.(*frontend.IdentExpr)
		if direct && flow.branchBorn[target.Name] {
			// A branch join has several births in one slot. A replacement
			// requires a separate group-retirement proof.
			return true, false
		}
		if !direct || !s.locals[target.Name] || s.inout[target.Name] ||
			flow.unsafeTryAssignments[value] ||
			!s.directThrowingOwnedSliceTryV2(s.localTypes[target.Name], value.Value) {
			return false, true
		}
		return true, s.expression(value.Target) && s.expression(value.CompoundValue)
	case *frontend.ReturnStmt:
		if s.directThrowingOwnedSliceTryV2(flow.returnType, value.Value) {
			return true, true
		}
	}
	return false, true
}

func (s *releaseDataflowBoundaryV1) directThrowingOwnedSliceTryV2(
	typeName string, expr frontend.Expr,
) bool {
	tried, ok := expr.(*frontend.TryExpr)
	if s.ownedSliceFlowV2 == nil || !ok || tried == nil {
		return false
	}
	call, direct := tried.X.(*frontend.CallExpr)
	return direct && s.ownedSliceProducerV2(typeName, call, true)
}

func (s *releaseDataflowBoundaryV1) ownedSliceProducerV2(
	typeName string, call *frontend.CallExpr, throwing bool,
) bool {
	if call == nil || s.locals[call.Name] || !ownedAllocationSliceType(typeName) ||
		!OwnedSliceBranchArmArgsPlainV2(call) {
		return false
	}
	name, err := resolveCheckedCallName(call.Name, s.funcs, s.module, s.imports, call.At)
	if err != nil {
		return false
	}
	sig, found := s.funcs[name]
	if !found || sig.Async || sig.Generic || !sig.ReleaseContractLocal ||
		(sig.ThrowsType != "") != throwing || sig.ReturnType != typeName ||
		sig.ReturnReleaseDescriptor == nil ||
		semanticNormalizeOwnership(sig.ReturnOwnership) == "borrow" ||
		sig.ReleaseLifecycleUnsupported != "" ||
		semanticTypeNeedsReleaseLifecycleV1(sig.ThrowsType, s.types) {
		return false
	}
	for _, ownership := range sig.ParamOwnership {
		switch semanticNormalizeOwnership(ownership) {
		case "consume", "inout":
			return false
		}
	}
	return s.expression(call)
}

func (s *releaseDataflowBoundaryV1) ownedSliceBranchBirthV2(
	typeName string, expr frontend.Expr,
) bool {
	if s.ownedSliceFlowV2 == nil || !ownedAllocationSliceType(typeName) {
		return false
	}
	switch value := expr.(type) {
	case *frontend.CatchExpr:
		call, direct := value.Call.(*frontend.CallExpr)
		if !direct || !s.ownedSliceProducerV2(typeName, call, true) || len(value.Cases) == 0 ||
			!CatchExpressionIsClosedV1(value, s.types, s.module, s.imports) {
			return false
		}
		for _, arm := range value.Cases {
			if !OwnedSliceBranchPlainReadV2(arm.Guard) || !s.expression(arm.Guard) ||
				!s.ownedSliceArmBirthV2(typeName, arm.Value) {
				return false
			}
		}
		return true
	case *frontend.MatchExpr:
		scrutinee, direct := value.Value.(*frontend.IdentExpr)
		if !direct || !s.locals[scrutinee.Name] ||
			semanticTypeNeedsReleaseLifecycleV1(s.localTypes[scrutinee.Name], s.types) ||
			len(value.Cases) == 0 || !MatchExpressionIsClosedV1(value, s.types, s.module, s.imports) {
			return false
		}
		for _, arm := range value.Cases {
			if !OwnedSliceBranchPlainReadV2(arm.Guard) || !s.expression(arm.Guard) ||
				!s.ownedSliceArmBirthV2(typeName, arm.Value) {
				return false
			}
		}
		return true
	}
	return false
}

func (s *releaseDataflowBoundaryV1) ownedSliceArmBirthV2(typeName string, expr frontend.Expr) bool {
	if !OwnedSliceBranchArmArgsPlainV2(expr) {
		return false
	}
	if s.directThrowingOwnedSliceTryV2(typeName, expr) {
		return true
	}
	call, ok := expr.(*frontend.CallExpr)
	if !ok {
		return false
	}
	if blockLocalBirthIsAllocationV1(call) {
		name := call.Name
		if target, aliased := ResolveBuiltinAlias(name); aliased {
			name = target
		}
		born, known := canonicalOwnedAllocationSliceBuiltinReturnType(name)
		return known && born == typeName && s.expression(call)
	}
	return s.ownedSliceProducerV2(typeName, call, false)
}

func OwnedSliceBranchPlainReadV2(expr frontend.Expr) bool {
	switch value := expr.(type) {
	case nil, *frontend.IdentExpr, *frontend.NumberExpr, *frontend.BoolLitExpr:
		return true
	case *frontend.BinaryExpr:
		return value.Op != frontend.TokenAmpAmp && value.Op != frontend.TokenPipePipe &&
			OwnedSliceBranchPlainReadV2(value.Left) && OwnedSliceBranchPlainReadV2(value.Right)
	case *frontend.UnaryExpr:
		return OwnedSliceBranchPlainReadV2(value.X)
	case *frontend.IndexExpr:
		return OwnedSliceBranchPlainReadV2(value.Base) && OwnedSliceBranchPlainReadV2(value.Index)
	case *frontend.FieldAccessExpr:
		return OwnedSliceBranchPlainReadV2(value.Base)
	case *frontend.CallExpr:
		if value.Name != frontend.CastCall || len(value.Args) != 1 || len(value.TypeArgs) != 1 {
			return false
		}
		target := value.TypeArgs[0]
		name, builtin := canonicalBuiltinType(target.Name)
		return target.Kind == frontend.TypeRefNamed && len(target.TypeArgs) == 0 && builtin &&
			ScalarKind(name, nil).Integer() && OwnedSliceBranchPlainReadV2(value.Args[0])
	}
	return false
}

func OwnedSliceBranchArmArgsPlainV2(expr frontend.Expr) bool {
	if tried, ok := expr.(*frontend.TryExpr); ok && tried != nil {
		expr = tried.X
	}
	call, ok := expr.(*frontend.CallExpr)
	if !ok || call == nil {
		return false
	}
	for _, arg := range call.Args {
		if !OwnedSliceBranchPlainReadV2(arg) {
			return false
		}
	}
	return true
}

// No aggregate or external writeback receives branch-born slice storage
// without a field-owner transfer proof. This refusal precedes lowering.
func rejectOwnedSliceBranchAggregateEscapeV2(fn *frontend.FuncDecl, sig FuncSig,
	types map[string]*TypeInfo, module string, imports map[string]string, state *regionState) error {
	if state == nil || !state.explicitMemoryRuntimeV2 || fn == nil {
		return nil
	}
	aggregateResult := !ownedAllocationSliceType(sig.ReturnType) &&
		typeContainsOwnedAllocationSlice(sig.ReturnType, types, nil)
	externalWriteback := false
	for index, ownership := range sig.ParamOwnership {
		if ownership == "inout" && typeContainsOwnedAllocationSlice(sig.ParamTypes[index], types, nil) {
			externalWriteback = true
		}
	}
	if !aggregateResult && !externalWriteback {
		return nil
	}
	var scan func([]frontend.Stmt) error
	scan = func(stmts []frontend.Stmt) error {
		for _, stmt := range stmts {
			switch value := stmt.(type) {
			case *frontend.LetStmt:
				name, _ := resolveTypeName(&value.Type, module, imports)
				if !ownedAllocationSliceType(name) {
					continue
				}
				switch value.Value.(type) {
				case *frontend.CatchExpr, *frontend.MatchExpr:
					return ownershipDiagnosticf(value.At,
						("branch-born owned slice cannot leave its frame through an aggregate or inout value; " +
							"field-owner transfer proof is unavailable"))
				}
			case *frontend.IfStmt:
				if err := scan(value.Then); err != nil {
					return err
				}
				if err := scan(value.Else); err != nil {
					return err
				}
			case *frontend.IfLetStmt:
				if err := scan(value.Then); err != nil {
					return err
				}
				if err := scan(value.Else); err != nil {
					return err
				}
			case *frontend.MatchStmt:
				for _, arm := range value.Cases {
					if err := scan(arm.Body); err != nil {
						return err
					}
				}
			case *frontend.WhileStmt:
				if err := scan(value.Body); err != nil {
					return err
				}
			case *frontend.ForRangeStmt:
				if err := scan(value.Body); err != nil {
					return err
				}
			}
		}
		return nil
	}
	return scan(fn.Body)
}

// A try-born slice inside a literal needs cleanup for fields evaluated
// before the throw. Keep that boundary closed until partial-owner cleanup
// has a proof; the existing lowering quarantine remains a backstop.
func rejectOwnedSliceTryLiteralV2(fn *frontend.FuncDecl, funcs map[string]FuncSig,
	types map[string]*TypeInfo, module string, imports map[string]string, state *regionState) error {
	if state == nil || !state.explicitMemoryRuntimeV2 || fn == nil {
		return nil
	}
	var scan func([]frontend.Stmt) error
	scan = func(stmts []frontend.Stmt) error {
		for _, stmt := range stmts {
			var expressions []frontend.Expr
			var bodies [][]frontend.Stmt
			switch value := stmt.(type) {
			case *frontend.LetStmt:
				expressions = []frontend.Expr{value.Value}
			case *frontend.AssignStmt:
				expressions = []frontend.Expr{value.Target, value.Value, value.CompoundValue}
			case *frontend.ReturnStmt:
				expressions = []frontend.Expr{value.Value}
			case *frontend.ThrowStmt:
				expressions = []frontend.Expr{value.Value}
			case *frontend.ExprStmt:
				expressions = []frontend.Expr{value.Expr}
			case *frontend.PrintStmt:
				expressions = []frontend.Expr{value.Value}
			case *frontend.ExpectStmt:
				expressions = []frontend.Expr{value.Cond}
			case *frontend.DropStmt:
				expressions = []frontend.Expr{value.Value}
			case *frontend.FreeStmt:
				expressions = []frontend.Expr{value.Value}
			case *frontend.IfStmt:
				expressions = []frontend.Expr{value.Cond}
				bodies = [][]frontend.Stmt{value.Then, value.Else}
			case *frontend.IfLetStmt:
				expressions = []frontend.Expr{value.Pattern, value.Value}
				bodies = [][]frontend.Stmt{value.Then, value.Else}
			case *frontend.WhileStmt:
				expressions = []frontend.Expr{value.Cond}
				bodies = [][]frontend.Stmt{value.Body}
			case *frontend.ForRangeStmt:
				expressions = []frontend.Expr{value.Start, value.End, value.Iterable}
				bodies = [][]frontend.Stmt{value.Body}
			case *frontend.MatchStmt:
				expressions = []frontend.Expr{value.Value}
				for _, arm := range value.Cases {
					expressions = append(expressions, arm.Pattern, arm.Guard)
					bodies = append(bodies, arm.Body)
				}
			case *frontend.UnsafeStmt:
				bodies = [][]frontend.Stmt{value.Body}
			case *frontend.DeferStmt:
				bodies = [][]frontend.Stmt{value.Body}
			case *frontend.IslandStmt:
				expressions = []frontend.Expr{value.Size}
				bodies = [][]frontend.Stmt{value.Body}
			}
			for _, expr := range expressions {
				if tried := ownedSliceTryInsideLiteralV2(
					expr, false, funcs, types, module, imports,
				); tried != nil {
					return ownershipDiagnosticf(tried.At,
						"owned slice try inside an aggregate literal requires partial-owner "+
							"cleanup on throw; transaction proof is unavailable")
				}
			}
			for _, body := range bodies {
				if err := scan(body); err != nil {
					return err
				}
			}
		}
		return nil
	}
	return scan(fn.Body)
}

func ownedSliceTryInsideLiteralV2(expr frontend.Expr, inside bool, funcs map[string]FuncSig,
	types map[string]*TypeInfo, module string, imports map[string]string) *frontend.TryExpr {
	var children []frontend.Expr
	switch value := expr.(type) {
	case *frontend.StructLitExpr:
		name, err := resolveTypeName(&value.Type, module, imports)
		inside = inside || err == nil && typeContainsOwnedAllocationSlice(name, types, nil)
		for _, field := range value.Fields {
			children = append(children, field.Value)
		}
	case *frontend.TryExpr:
		if call, direct := value.X.(*frontend.CallExpr); inside && direct {
			name, err := resolveCheckedCallName(call.Name, funcs, module, imports, call.At)
			producer, found := funcs[name]
			if err == nil && found && ownedAllocationSliceType(producer.ReturnType) &&
				semanticNormalizeOwnership(producer.ReturnOwnership) != "borrow" {
				return value
			}
		}
		children = []frontend.Expr{value.X}
	case *frontend.CallExpr:
		children = value.Args
	case *frontend.FieldAccessExpr:
		children = []frontend.Expr{value.Base}
	case *frontend.IndexExpr:
		children = []frontend.Expr{value.Base, value.Index}
	case *frontend.BinaryExpr:
		children = []frontend.Expr{value.Left, value.Right}
	case *frontend.UnaryExpr:
		children = []frontend.Expr{value.X}
	case *frontend.AwaitExpr:
		children = []frontend.Expr{value.X}
	case *frontend.CatchExpr:
		children = []frontend.Expr{value.Call}
		for _, arm := range value.Cases {
			children = append(children, arm.Pattern, arm.Guard, arm.Value)
		}
	case *frontend.MatchExpr:
		children = []frontend.Expr{value.Value}
		for _, arm := range value.Cases {
			children = append(children, arm.Pattern, arm.Guard, arm.Value)
		}
	}
	for _, child := range children {
		if tried := ownedSliceTryInsideLiteralV2(
			child, inside, funcs, types, module, imports,
		); tried != nil {
			return tried
		}
	}
	return nil
}
