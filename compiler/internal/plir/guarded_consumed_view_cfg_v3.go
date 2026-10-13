package plir

import (
	"fmt"
	"sort"
	"strings"

	"tetra_language/compiler/internal/frontend"
	"tetra_language/compiler/internal/releasecontract"
	"tetra_language/compiler/internal/semantics"
)

type guardedViewIfLetContextV3 struct {
	rootParam          string
	rootType           string
	rootDefinition     string
	optionalBinder     string
	optionalDefinition string
	optionalSource     string
	guardOperation     string
	thenBlock          string
	enumType           string
}

func guardedViewDefinitionIDV3(kind, module, function, source, name string, index int) string {
	return fmt.Sprintf("v3/%q/%q/%q/%q/%q/%d", kind, module, function, source, name, index)
}

func (b *builder) ensureGuardedViewDefinitionsV3() {
	if b == nil || b.guardedViewDefinitionsV3 != nil {
		return
	}
	b.guardedViewDefinitionsV3 = map[string]string{}
	if b.fn.Decl == nil {
		return
	}
	for index, param := range b.fn.Decl.Params {
		b.guardedViewDefinitionsV3[param.Name] = guardedViewDefinitionIDV3(
			"param", b.fn.Module, b.fn.Name, "", param.Name, index)
	}
}

func (b *builder) guardedViewParamDefinitionV3(name string) string {
	if b == nil || b.fn.Decl == nil {
		return ""
	}
	for index, param := range b.fn.Decl.Params {
		if param.Name == name {
			return guardedViewDefinitionIDV3(
				"param", b.fn.Module, b.fn.Name, "", name, index)
		}
	}
	return ""
}

func (b *builder) snapshotGuardedViewDefinitionsV3() map[string]string {
	b.ensureGuardedViewDefinitionsV3()
	out := make(map[string]string, len(b.guardedViewDefinitionsV3))
	for name, definition := range b.guardedViewDefinitionsV3 {
		out[name] = definition
	}
	return out
}

func (b *builder) defineGuardedViewLocalV3(name, kind, source string, index int) string {
	b.ensureGuardedViewDefinitionsV3()
	if name == "" {
		return ""
	}
	definition := guardedViewDefinitionIDV3(kind, b.fn.Module, b.fn.Name, source, name, index)
	b.guardedViewDefinitionsV3[name] = definition
	return definition
}

func (b *builder) bindGuardedViewPatternDefinitionsV3(pattern frontend.Expr, source string) {
	switch value := pattern.(type) {
	case *frontend.SomePatternExpr:
		b.defineGuardedViewLocalV3(value.Name, "optional_payload", source, 0)
	case *frontend.EnumCasePatternExpr:
		for index, name := range value.Bindings {
			b.defineGuardedViewLocalV3(name, "enum_payload", source, index)
		}
	case *frontend.IdentExpr:
		b.defineGuardedViewLocalV3(value.Name, "ident_pattern", source, 0)
	}
}

func (b *builder) bindGuardedViewAllocationOwnerV3(
	start int,
	name string,
	call *frontend.CallExpr,
) {
	if b == nil || call == nil || name != "core.island_make_u8" || len(call.Args) != 2 {
		return
	}
	owner, direct := call.Args[0].(*frontend.IdentExpr)
	if !direct || owner.Name == "" {
		return
	}
	b.ensureGuardedViewDefinitionsV3()
	definition := b.guardedViewDefinitionsV3[owner.Name]
	if definition == "" {
		return
	}
	for index := start; index < len(b.ops); index++ {
		op := &b.ops[index]
		if op.Kind == OpAllocIntent && op.Source == sourceString(call.At) &&
			len(op.Inputs) == 2 && op.Inputs[0] == owner.Name {
			op.GuardedViewOwnerDefinitionV3 = definition
		}
	}
}

func (b *builder) checkedGuardedViewIfLetContextV3(
	s *frontend.IfLetStmt, guardOperation, thenBlock string,
) *guardedViewIfLetContextV3 {
	if b == nil || b.fn.Decl == nil || s == nil || s.Pattern != nil ||
		s.Name == "" || guardOperation == "" || thenBlock == "" {
		return nil
	}
	root, direct := s.Value.(*frontend.IdentExpr)
	if !direct || root.Name == "" {
		return nil
	}
	parameter := false
	for _, param := range b.fn.Decl.Params {
		if param.Name == root.Name && param.Ownership == "consume" {
			parameter = true
		}
	}
	if !parameter {
		return nil
	}
	b.ensureGuardedViewDefinitionsV3()
	rootDefinition := b.guardedViewParamDefinitionV3(root.Name)
	if rootDefinition == "" || b.guardedViewDefinitionsV3[root.Name] != rootDefinition {
		return nil
	}
	rootType := b.fn.Locals[root.Name].TypeName
	optional := b.types[rootType]
	if optional == nil || optional.Kind != semantics.TypeOptional ||
		b.fn.Locals[s.Name].TypeName != optional.ElemType {
		return nil
	}
	enum := b.types[optional.ElemType]
	if enum == nil || enum.Kind != semantics.TypeEnum {
		return nil
	}
	return &guardedViewIfLetContextV3{
		rootParam: root.Name, rootType: rootType, rootDefinition: rootDefinition,
		optionalBinder: s.Name,
		optionalDefinition: guardedViewDefinitionIDV3("if_let", b.fn.Module,
			b.fn.Name, sourceString(s.At), s.Name, 0),
		optionalSource: sourceString(s.At), guardOperation: guardOperation,
		thenBlock: thenBlock, enumType: optional.ElemType,
	}
}

func (b *builder) checkedGuardedViewPatternAliasesForCaseV3(
	s *frontend.MatchStmt, matchCase *frontend.MatchCase,
	bodyBlock, caseTestOperation string,
) {
	ctx := b.guardedViewIfLetV3
	if b == nil || ctx == nil || s == nil || matchCase == nil ||
		bodyBlock == "" || matchCase.Guard != nil {
		return
	}
	scrutinee, direct := s.Value.(*frontend.IdentExpr)
	pattern, concrete := matchCase.Pattern.(*frontend.EnumCasePatternExpr)
	if !direct || !concrete || scrutinee.Name != ctx.optionalBinder ||
		b.guardedViewDefinitionsV3[ctx.optionalBinder] != ctx.optionalDefinition ||
		pattern.EnumType != ctx.enumType || pattern.TypeName != ctx.enumType ||
		!pattern.HasPayload {
		return
	}
	enum := b.types[ctx.enumType]
	if enum == nil || enum.Kind != semantics.TypeEnum {
		return
	}
	variant, found := enum.CaseMap[pattern.CaseName]
	if !found || variant.Ordinal != pattern.EnumOrdinal ||
		len(pattern.Bindings) != len(variant.PayloadTypes) ||
		len(pattern.PayloadSlots) != len(variant.PayloadSlots) {
		return
	}
	for index, name := range pattern.Bindings {
		if name == "" || variant.PayloadTypes[index] != "island" ||
			b.fn.Locals[name].TypeName != "island" ||
			pattern.PayloadSlots[index] != variant.PayloadSlots[index] {
			continue
		}
		path := fmt.Sprintf("value.%s.%d", variant.Name, index)
		bindingValue := "param:" + ctx.rootParam + "." + path
		var binding ReleaseBindingV1
		count := 0
		for _, candidate := range b.releaseBindings {
			if candidate.ValueID == bindingValue && candidate.TypeName == "island" &&
				candidate.BirthID == "entry:"+bindingValue && candidate.DescriptorID != "" {
				binding, count = candidate, count+1
			}
		}
		if count != 1 {
			continue
		}
		b.guardedViewPatternAliasesV3 = append(b.guardedViewPatternAliasesV3,
			GuardedViewPatternAliasV3{
				RootParam: ctx.rootParam, RootType: ctx.rootType,
				RootDefinitionV3: ctx.rootDefinition,
				OptionalBinder:   ctx.optionalBinder, OptionalSource: ctx.optionalSource,
				OptionalDefinitionV3:   ctx.optionalDefinition,
				OptionalGuardOperation: ctx.guardOperation,
				OptionalThenBlock:      ctx.thenBlock, EnumType: ctx.enumType,
				CaseName: variant.Name, CaseOrdinal: variant.Ordinal,
				CaseSource: sourceString(matchCase.At), CaseBlock: bodyBlock,
				CaseTestOperation: caseTestOperation,
				OwnerLocal:        name,
				OwnerDefinitionV3: guardedViewDefinitionIDV3("enum_payload",
					b.fn.Module, b.fn.Name, sourceString(matchCase.At), name, index),
				PayloadIndex: index, PayloadPath: path,
				IslandBindingID: binding.ID, IslandBirthID: binding.BirthID,
				IslandDescriptorID: binding.DescriptorID,
			})
	}
}

// One-view V2 programs keep their exact old serialized form and digest.
func (b *builder) checkedGuardedViewPatternAliasesV3() []GuardedViewPatternAliasV3 {
	if b == nil || len(b.guardedViewPatternAliasesV3) == 0 {
		return nil
	}
	definitions, closed := guardedViewSourceDefinitionsV3(b.fn.Decl)
	if !closed {
		return nil
	}
	var out []GuardedViewPatternAliasV3
	for _, alias := range b.guardedViewPatternAliasesV3 {
		optional := definitions[alias.OptionalBinder]
		owner := definitions[alias.OwnerLocal]
		if len(definitions[alias.RootParam]) != 0 || len(optional) != 1 ||
			optional[0].kind != "if_let" || optional[0].source != alias.OptionalSource ||
			len(owner) != 1 || owner[0].kind != "enum_payload" ||
			owner[0].source != alias.CaseSource {
			continue
		}
		count := 0
		for _, op := range b.ops {
			if op.Kind != OpAllocIntent || len(op.Inputs) != 2 ||
				len(op.Outputs) != 1 || op.Inputs[0] != alias.OwnerLocal {
				continue
			}
			value := b.values[op.Outputs[0]]
			if value.Alloc != nil && value.Alloc.Builtin == "core.island_make_u8" {
				count++
			}
		}
		if count >= 2 {
			out = append(out, alias)
		}
	}
	return out
}

func (b *builder) finalizeGuardedViewPatternAliasesV3(
	unsupported *ReleaseUnsupportedV1,
) []GuardedViewPatternAliasV3 {
	aliases := b.checkedGuardedViewPatternAliasesV3()
	if unsupported != nil || len(aliases) == 0 {
		for index := range b.ops {
			b.ops[index].GuardedViewOwnerDefinitionV3 = ""
			b.ops[index].GuardedThrowCaseV3 = nil
		}
		return nil
	}
	return aliases
}

type guardedViewSourceDefinitionV3 struct {
	kind   string
	source string
}

// The current V3 grammar admits a pattern local only when its spelling has
// one source definition in the whole function. This stronger restriction
// prevents a nested or sibling same-name binder from lending a view the outer
// pattern's release binding, even when scoped locals share one physical slot.
func guardedViewSourceDefinitionsV3(
	decl *frontend.FuncDecl,
) (map[string][]guardedViewSourceDefinitionV3, bool) {
	if decl == nil {
		return nil, false
	}
	definitions := map[string][]guardedViewSourceDefinitionV3{}
	add := func(name, kind, source string) {
		if name != "" {
			definitions[name] = append(definitions[name], guardedViewSourceDefinitionV3{kind, source})
		}
	}
	pattern := func(expr frontend.Expr, source string) {
		switch value := expr.(type) {
		case *frontend.SomePatternExpr:
			add(value.Name, "optional_payload", source)
		case *frontend.EnumCasePatternExpr:
			for _, name := range value.Bindings {
				add(name, "enum_payload", source)
			}
		case *frontend.IdentExpr:
			add(value.Name, "ident_pattern", source)
		}
	}
	var walkExpr func(frontend.Expr) bool
	var walkStmts func([]frontend.Stmt) bool
	walkExpr = func(expr frontend.Expr) bool {
		switch value := expr.(type) {
		case nil, *frontend.NumberExpr, *frontend.BoolLitExpr,
			*frontend.NoneLitExpr, *frontend.StringLitExpr,
			*frontend.IdentExpr, *frontend.SomePatternExpr,
			*frontend.EnumCasePatternExpr:
			return true
		case *frontend.BinaryExpr:
			return walkExpr(value.Left) && walkExpr(value.Right)
		case *frontend.UnaryExpr:
			return walkExpr(value.X)
		case *frontend.TryExpr:
			return walkExpr(value.X)
		case *frontend.AwaitExpr:
			return walkExpr(value.X)
		case *frontend.CallExpr:
			for _, arg := range value.Args {
				if !walkExpr(arg) {
					return false
				}
			}
			return true
		case *frontend.FieldAccessExpr:
			return walkExpr(value.Base)
		case *frontend.IndexExpr:
			return walkExpr(value.Base) && walkExpr(value.Index)
		case *frontend.StructLitExpr:
			for _, field := range value.Fields {
				if !walkExpr(field.Value) {
					return false
				}
			}
			return true
		case *frontend.MatchExpr:
			if !walkExpr(value.Value) {
				return false
			}
			for _, arm := range value.Cases {
				pattern(arm.Pattern, sourceString(arm.At))
				if !walkExpr(arm.Guard) || !walkExpr(arm.Value) {
					return false
				}
			}
			return true
		case *frontend.CatchExpr:
			if !walkExpr(value.Call) {
				return false
			}
			for _, arm := range value.Cases {
				pattern(arm.Pattern, sourceString(arm.At))
				if !walkExpr(arm.Guard) || !walkExpr(arm.Value) {
					return false
				}
			}
			return true
		default:
			return false
		}
	}
	walkStmts = func(stmts []frontend.Stmt) bool {
		for _, stmt := range stmts {
			switch value := stmt.(type) {
			case *frontend.PrintStmt:
				if !walkExpr(value.Value) {
					return false
				}
			case *frontend.ReturnStmt:
				if !walkExpr(value.Value) {
					return false
				}
			case *frontend.ThrowStmt:
				if !walkExpr(value.Value) {
					return false
				}
			case *frontend.DeferStmt:
				if !walkStmts(value.Body) {
					return false
				}
			case *frontend.LetStmt:
				add(value.Name, "let", sourceString(value.At))
				if !walkExpr(value.Value) {
					return false
				}
			case *frontend.AssignStmt:
				if !walkExpr(value.Target) || !walkExpr(value.Value) ||
					!walkExpr(value.CompoundValue) {
					return false
				}
			case *frontend.IfStmt:
				if !walkExpr(value.Cond) || !walkStmts(value.Then) ||
					!walkStmts(value.Else) {
					return false
				}
			case *frontend.IfLetStmt:
				add(value.Name, "if_let", sourceString(value.At))
				pattern(value.Pattern, sourceString(value.At))
				if !walkExpr(value.Value) || !walkStmts(value.Then) ||
					!walkStmts(value.Else) {
					return false
				}
			case *frontend.MatchStmt:
				if !walkExpr(value.Value) {
					return false
				}
				for _, arm := range value.Cases {
					pattern(arm.Pattern, sourceString(arm.At))
					if !walkExpr(arm.Guard) || !walkStmts(arm.Body) {
						return false
					}
				}
			case *frontend.WhileStmt:
				if !walkExpr(value.Cond) || !walkStmts(value.Body) {
					return false
				}
			case *frontend.ForRangeStmt:
				add(value.Name, "for_range", sourceString(value.At))
				if !walkExpr(value.Start) || !walkExpr(value.End) ||
					!walkExpr(value.Iterable) || !walkStmts(value.Body) {
					return false
				}
			case *frontend.IslandStmt:
				add(value.Name, "island", sourceString(value.At))
				if !walkExpr(value.Size) || !walkStmts(value.Body) {
					return false
				}
			case *frontend.UnsafeStmt:
				if !walkStmts(value.Body) {
					return false
				}
			case *frontend.ExprStmt:
				if !walkExpr(value.Expr) {
					return false
				}
			case *frontend.ExpectStmt:
				if !walkExpr(value.Cond) {
					return false
				}
			case *frontend.FreeStmt:
				if !walkExpr(value.Value) {
					return false
				}
			case *frontend.DropStmt:
				if !walkExpr(value.Value) {
					return false
				}
			case *frontend.BreakStmt, *frontend.ContinueStmt:
			default:
				return false
			}
		}
		return true
	}
	return definitions, walkStmts(decl.Body)
}

// GuardedConsumedViewCFGV3 is a checked-PLIR CFG witness. It records source
// operations and cleanup obligations, but it does not authorize a physical
// payload read. Lowering and final IR validation must prove the guards again.
type GuardedConsumedViewCFGV3 struct {
	Module          string                          `json:"module,omitempty"`
	Function        string                          `json:"function"`
	RootParam       string                          `json:"root_param"`
	RootType        string                          `json:"root_type"`
	IslandBindingID string                          `json:"island_binding_id"`
	OwnerLocal      string                          `json:"owner_local"`
	PatternAlias    GuardedViewPatternAliasV3       `json:"pattern_alias"`
	ReachableBlocks []string                        `json:"reachable_blocks"`
	Views           []GuardedConsumedViewOriginV3   `json:"views"`
	Terminals       []GuardedConsumedViewTerminalV3 `json:"terminals"`
}

type GuardedConsumedViewOriginV3 struct {
	Name      string `json:"name"`
	ValueID   string `json:"value_id"`
	Operation string `json:"operation"`
	Block     string `json:"block"`
	Source    string `json:"source"`
	Builtin   string `json:"builtin"`
}

type GuardedConsumedViewTerminalV3 struct {
	Operation       string              `json:"operation"`
	Block           string              `json:"block"`
	Source          string              `json:"source"`
	Kind            OperationKind       `json:"kind"`
	ThrowCase       *GuardedThrowCaseV3 `json:"throw_case,omitempty"`
	LiveViewSets    [][]string          `json:"live_view_sets"`
	CleanupBindings []string            `json:"cleanup_bindings"`
}

// CheckedGuardedConsumedViewCFGV3 reconstructs the witness from the current
// checked PLIR. It returns no row for ordinary functions and the accepted V2
// single-view form. Two-view candidates with an uncertain path fail closed.
func CheckedGuardedConsumedViewCFGV3(prog *Program) ([]GuardedConsumedViewCFGV3, error) {
	if prog == nil {
		return nil, fmt.Errorf("guarded view CFG: missing program")
	}
	descriptors := releaseDescriptorsInPool(prog.ReleaseDescriptorPool)
	var rows []GuardedConsumedViewCFGV3
	for _, fn := range prog.Funcs {
		row, candidate, err := guardedConsumedViewFunctionCFGV3(fn, descriptors)
		if err != nil {
			return nil, err
		}
		if candidate {
			rows = append(rows, row)
		}
	}
	sort.Slice(rows, func(i, j int) bool {
		if rows[i].Module != rows[j].Module {
			return rows[i].Module < rows[j].Module
		}
		return rows[i].Function < rows[j].Function
	})
	return rows, nil
}

func guardedConsumedViewFunctionCFGV3(
	fn Function, descriptors map[string]releasecontract.ReleaseDescriptorV1,
) (GuardedConsumedViewCFGV3, bool, error) {
	var zero GuardedConsumedViewCFGV3
	if fn.Summary == nil || fn.ReleaseUnsupported != nil {
		return zero, false, nil
	}
	var rootParam, rootType, bindingID string
	for index, name := range fn.Summary.ParamNames {
		if index >= len(fn.Summary.ParamTypes) || index >= len(fn.Summary.ParamOwnership) ||
			fn.Summary.ParamOwnership[index] != "consume" ||
			!strings.HasSuffix(fn.Summary.ParamTypes[index], "?") {
			continue
		}
		for _, binding := range fn.ReleaseBindings {
			if binding.TypeName != "island" ||
				!strings.HasPrefix(binding.ValueID, "param:"+name+".value.") ||
				binding.BirthID != "entry:"+binding.ValueID {
				continue
			}
			if bindingID != "" {
				return zero, false, nil
			}
			rootParam, rootType, bindingID = name, fn.Summary.ParamTypes[index], binding.ID
		}
	}
	if bindingID == "" {
		return zero, false, nil
	}
	values := make(map[string]Value, len(fn.Values))
	for _, value := range fn.Values {
		if _, duplicate := values[value.ID]; duplicate {
			return zero, false, fmt.Errorf("guarded view CFG: %s duplicate value %q", fn.Name, value.ID)
		}
		values[value.ID] = value
	}
	row := GuardedConsumedViewCFGV3{Module: fn.Module, Function: fn.Name,
		RootParam: rootParam, RootType: rootType, IslandBindingID: bindingID}
	viewByName := map[string]GuardedConsumedViewOriginV3{}
	viewByOp := map[string]GuardedConsumedViewOriginV3{}
	for _, op := range fn.Ops {
		if op.Kind != OpAllocIntent || len(op.Inputs) != 2 || len(op.Outputs) != 1 {
			continue
		}
		value, found := values[op.Outputs[0]]
		owner := values[valueID(ValueLocal, op.Inputs[0])]
		if owner.Kind != ValueLocal || owner.Type != "island" {
			continue
		}
		if !found || value.Alloc == nil || value.Alloc.Builtin != "core.island_make_u8" {
			continue
		}
		if value.Kind != ValueAllocIntent || value.Type != "[]u8" ||
			value.Source != op.Source || value.Alloc.Source != op.Source ||
			value.Provenance.Kind != ProvenanceIsland {
			return zero, false, fmt.Errorf(
				"guarded view CFG: %s Island allocation source or kind changed",
				fn.Name,
			)
		}
		name := strings.TrimPrefix(op.Outputs[0], "alloc_intent:")
		if name == "" || name == op.Outputs[0] ||
			values[valueID(ValueLocal, name)].Type != "[]u8" {
			return zero, false, fmt.Errorf("guarded view CFG: %s allocation has no exact local", fn.Name)
		}
		if row.OwnerLocal != "" && row.OwnerLocal != op.Inputs[0] {
			return zero, false, fmt.Errorf("guarded view CFG: %s views have different owners", fn.Name)
		}
		if _, duplicate := viewByName[name]; duplicate {
			return zero, false, fmt.Errorf("guarded view CFG: %s duplicate view %q", fn.Name, name)
		}
		row.OwnerLocal = op.Inputs[0]
		view := GuardedConsumedViewOriginV3{Name: name, ValueID: op.Outputs[0],
			Operation: op.ID, Block: op.Block, Source: op.Source, Builtin: value.Alloc.Builtin}
		row.Views = append(row.Views, view)
		viewByName[name] = view
		viewByOp[op.ID] = view
	}
	if len(row.Views) < 2 {
		return zero, false, nil
	}
	refuse := func(reason string) (GuardedConsumedViewCFGV3, bool, error) {
		return zero, false, fmt.Errorf("guarded view CFG: %s %s", fn.Name, reason)
	}
	aliasCount := 0
	for _, alias := range fn.GuardedViewPatternAliasesV3 {
		if alias.OwnerLocal != row.OwnerLocal {
			continue
		}
		if !guardedViewPatternAliasMatchesV3(fn, alias, rootParam, rootType,
			bindingID, values, descriptors) {
			return refuse("has a mismatched checked pattern alias")
		}
		row.PatternAlias, aliasCount = alias, aliasCount+1
	}
	if aliasCount != 1 || len(fn.GuardedViewPatternAliasesV3) != 1 {
		return refuse("has no unique checked pattern owner")
	}
	blocks := make(map[string]BasicBlock, len(fn.Blocks))
	ops := make(map[string]Operation, len(fn.Ops))
	for _, op := range fn.Ops {
		if op.ID == "" {
			return refuse("has unnamed operation")
		}
		if _, duplicate := ops[op.ID]; duplicate {
			return refuse("has duplicate operation")
		}
		ops[op.ID] = op
	}
	for _, view := range row.Views {
		if ops[view.Operation].GuardedViewOwnerDefinitionV3 !=
			row.PatternAlias.OwnerDefinitionV3 {
			return refuse("view uses a different scoped pattern owner")
		}
	}
	entry := ""
	opMembership := map[string]int{}
	for _, block := range fn.Blocks {
		if block.ID == "" {
			return refuse("has unnamed block")
		}
		if _, duplicate := blocks[block.ID]; duplicate {
			return refuse("has duplicate block")
		}
		blocks[block.ID] = block
		if block.Entry {
			if entry != "" {
				return refuse("has multiple entries")
			}
			entry = block.ID
		}
	}
	if entry == "" {
		return refuse("has no entry")
	}
	for _, block := range fn.Blocks {
		for _, next := range block.Succs {
			successor, found := blocks[next]
			if !found || !containsGuardedViewStringV3(successor.Preds, block.ID) {
				return refuse("has an unpaired CFG successor")
			}
		}
		for _, previous := range block.Preds {
			predecessor, found := blocks[previous]
			if !found || !containsGuardedViewStringV3(predecessor.Succs, block.ID) {
				return refuse("has an unpaired CFG predecessor")
			}
		}
		for _, id := range block.Ops {
			op, found := ops[id]
			if !found || op.Block != block.ID {
				return refuse("has an operation in the wrong block")
			}
			opMembership[id]++
		}
	}
	for _, view := range row.Views {
		if opMembership[view.Operation] != 1 {
			return refuse("has an unexecuted or duplicate view birth")
		}
	}
	for _, id := range []string{row.PatternAlias.OptionalGuardOperation,
		row.PatternAlias.CaseTestOperation} {
		if id != "" && opMembership[id] != 1 {
			return refuse("has an unexecuted or duplicate pattern guard")
		}
	}
	color := map[string]uint8{}
	var walk func(string) error
	walk = func(id string) error {
		if color[id] == 1 {
			return fmt.Errorf("backedge reaches %s", id)
		}
		if color[id] == 2 {
			return nil
		}
		color[id] = 1
		for _, next := range blocks[id].Succs {
			if err := walk(next); err != nil {
				return err
			}
		}
		color[id] = 2
		return nil
	}
	if err := walk(entry); err != nil {
		return refuse(err.Error())
	}
	for id := range color {
		row.ReachableBlocks = append(row.ReachableBlocks, id)
	}
	sort.Strings(row.ReachableBlocks)
	for _, view := range row.Views {
		if color[view.Block] != 2 {
			return refuse("view is outside reachable CFG")
		}
		guardBlock := ops[row.PatternAlias.OptionalGuardOperation].Block
		if !guardedViewBlockDominatesV3(blocks, entry,
			guardBlock, row.PatternAlias.OptionalThenBlock) ||
			!guardedViewBlockDominatesV3(blocks, entry,
				row.PatternAlias.OptionalThenBlock, row.PatternAlias.CaseBlock) ||
			!guardedViewBlockDominatesV3(blocks, entry,
				row.PatternAlias.CaseBlock, view.Block) {
			return refuse("view birth is outside checked pattern branch")
		}
	}
	// Keep distinct live-view sets at joins. A view can be used only on a path
	// on which its checked allocation operation has already executed.
	states := map[string]map[string]bool{entry: {"": true}}
	queue := []string{entry}
	queued := map[string]bool{entry: true}
	terminalStates := map[string]map[string]bool{}
	for len(queue) != 0 {
		id := queue[0]
		queue = queue[1:]
		queued[id] = false
		block := blocks[id]
		out := map[string]bool{}
		for key := range states[id] {
			live := guardedViewSetFromKeyV3(key)
			for _, opID := range block.Ops {
				op := ops[opID]
				if view, found := viewByOp[op.ID]; found && op.Kind == OpAllocIntent {
					if live[view.Name] {
						return refuse("repeats a live view birth")
					}
					live[view.Name] = true
				}
				if op.Kind == OpIndexLoad || op.Kind == OpIndexStore {
					if len(op.Inputs) > 0 {
						if _, selected := viewByName[op.Inputs[0]]; selected && !live[op.Inputs[0]] {
							return refuse("uses a view before its birth")
						}
					}
				}
				if op.Kind == OpReturn || op.Kind == OpThrow {
					if opID != block.Ops[len(block.Ops)-1] || len(block.Succs) != 0 {
						return refuse("terminal has a bypass edge")
					}
					if err := guardedViewTerminalCleanupV3(fn, op, bindingID); err != nil {
						return refuse(err.Error())
					}
					if terminalStates[op.ID] == nil {
						terminalStates[op.ID] = map[string]bool{}
					}
					terminalStates[op.ID][guardedViewSetKeyV3(live)] = true
					continue
				}
			}
			out[guardedViewSetKeyV3(live)] = true
		}
		if len(block.Succs) == 0 {
			if len(block.Ops) == 0 {
				return refuse("reachable empty sink")
			}
			last := ops[block.Ops[len(block.Ops)-1]]
			if last.Kind != OpReturn && last.Kind != OpThrow {
				return refuse("reachable unterminated sink")
			}
			continue
		}
		for _, next := range block.Succs {
			if states[next] == nil {
				states[next] = map[string]bool{}
			}
			changed := false
			for key := range out {
				if !states[next][key] {
					states[next][key], changed = true, true
				}
			}
			if len(states[next]) > 64 {
				return refuse("has too many live-view states")
			}
			if changed && !queued[next] {
				queue = append(queue, next)
				queued[next] = true
			}
		}
	}
	for _, op := range fn.Ops {
		if len(terminalStates[op.ID]) == 0 {
			continue
		}
		if op.Kind == OpThrow {
			caseInfo := op.GuardedThrowCaseV3
			if fn.Summary == nil || caseInfo == nil ||
				caseInfo.Type != fn.Summary.ThrowsType || caseInfo.Case == "" ||
				caseInfo.Ordinal < 0 || len(op.Inputs) == 0 ||
				op.Inputs[0] != caseInfo.Type+"."+caseInfo.Case {
				return refuse("has no checked throw case")
			}
		} else if op.Kind != OpReturn || op.GuardedThrowCaseV3 != nil {
			return refuse("has an invalid terminal throw case")
		}
		var keys []string
		for key := range terminalStates[op.ID] {
			keys = append(keys, key)
		}
		sort.Strings(keys)
		var sets [][]string
		for _, key := range keys {
			var names []string
			for name := range guardedViewSetFromKeyV3(key) {
				names = append(names, name)
			}
			sort.Strings(names)
			sets = append(sets, names)
		}
		var bindings []string
		for _, action := range fn.CleanupPlan {
			if action.AfterOp == op.ID && action.Block == op.Block {
				bindings = append(bindings, action.ReleaseBindingID)
			}
		}
		var throwCase *GuardedThrowCaseV3
		if op.GuardedThrowCaseV3 != nil {
			caseCopy := *op.GuardedThrowCaseV3
			throwCase = &caseCopy
		}
		row.Terminals = append(row.Terminals, GuardedConsumedViewTerminalV3{
			Operation: op.ID, Block: op.Block, Source: op.Source, Kind: op.Kind,
			ThrowCase:    throwCase,
			LiveViewSets: sets, CleanupBindings: bindings,
		})
	}
	if len(row.Terminals) == 0 {
		return refuse("has no terminal")
	}
	return row, true, nil
}

func guardedViewPatternAliasMatchesV3(
	fn Function, alias GuardedViewPatternAliasV3,
	rootParam, rootType, bindingID string, values map[string]Value,
	descriptors map[string]releasecontract.ReleaseDescriptorV1,
) bool {
	if alias.RootParam != rootParam || alias.RootType != rootType ||
		alias.EnumType != strings.TrimSuffix(rootType, "?") ||
		alias.OptionalBinder == "" || alias.OptionalSource == "" ||
		alias.OptionalGuardOperation == "" || alias.OptionalThenBlock == "" ||
		alias.CaseName == "" || alias.CaseSource == "" || alias.CaseBlock == "" ||
		alias.OwnerLocal == "" || alias.PayloadIndex < 0 ||
		alias.IslandBindingID != bindingID || alias.IslandBirthID == "" ||
		alias.IslandDescriptorID == "" ||
		alias.PayloadPath != fmt.Sprintf("value.%s.%d", alias.CaseName, alias.PayloadIndex) ||
		values[valueID(ValueLocal, alias.OptionalBinder)].Type != alias.EnumType ||
		values[valueID(ValueLocal, alias.OwnerLocal)].Type != "island" {
		return false
	}
	if alias.OptionalDefinitionV3 != guardedViewDefinitionIDV3(
		"if_let", fn.Module, fn.Name, alias.OptionalSource, alias.OptionalBinder, 0) ||
		alias.OwnerDefinitionV3 != guardedViewDefinitionIDV3(
			"enum_payload", fn.Module, fn.Name, alias.CaseSource,
			alias.OwnerLocal, alias.PayloadIndex) {
		return false
	}
	var binding ReleaseBindingV1
	bindingCount := 0
	for _, candidate := range fn.ReleaseBindings {
		if candidate.ID != bindingID {
			continue
		}
		binding, bindingCount = candidate, bindingCount+1
	}
	if bindingCount != 1 || binding.TypeName != "island" ||
		binding.ValueID != "param:"+rootParam+"."+alias.PayloadPath ||
		binding.BirthID != alias.IslandBirthID ||
		binding.BirthID != "entry:"+binding.ValueID ||
		binding.DescriptorID != alias.IslandDescriptorID {
		return false
	}
	var rootRef *releasecontract.ReleaseDescriptorRefV1
	for index, name := range fn.Summary.ParamNames {
		if name != rootParam || index >= len(fn.Summary.ParamTypes) ||
			index >= len(fn.Summary.ParamOwnership) ||
			index >= len(fn.Summary.ParamReleaseDescriptors) ||
			fn.Summary.ParamTypes[index] != rootType ||
			fn.Summary.ParamOwnership[index] != "consume" {
			continue
		}
		if rootRef != nil {
			return false
		}
		if alias.RootDefinitionV3 != guardedViewDefinitionIDV3(
			"param", fn.Module, fn.Name, "", name, index) {
			return false
		}
		rootRef = fn.Summary.ParamReleaseDescriptors[index]
	}
	if rootRef == nil || rootRef.Kind != releasecontract.DescriptorRefConcrete ||
		rootRef.DescriptorID == "" {
		return false
	}
	optional, found := descriptors[rootRef.DescriptorID]
	if !found || optional.Layout.Kind != releasecontract.ReleaseLayoutOptional ||
		optional.Layout.Arity != 1 || len(optional.Children) != 1 ||
		optional.Children[0].Path != "value" ||
		len(optional.Children[0].Guards) != 1 ||
		optional.Children[0].Guards[0].Kind != releasecontract.ReleaseGuardOptionalPresent ||
		optional.Children[0].Guards[0].ValuePath != "value" {
		return false
	}
	enum, found := descriptors[optional.Children[0].DescriptorID]
	if !found || enum.Layout.Kind != releasecontract.ReleaseLayoutEnum ||
		enum.Layout.Arity < 2 {
		return false
	}
	leafCount := 0
	for _, child := range enum.Children {
		if child.Path != fmt.Sprintf("%s.%d", alias.CaseName, alias.PayloadIndex) {
			continue
		}
		if child.DescriptorID != alias.IslandDescriptorID ||
			len(child.Guards) != 1 ||
			child.Guards[0].Kind != releasecontract.ReleaseGuardEnumTagEq ||
			child.Guards[0].ValuePath != "tag" ||
			child.Guards[0].ExpectedOrdinal == nil ||
			*child.Guards[0].ExpectedOrdinal != alias.CaseOrdinal {
			return false
		}
		leafCount++
	}
	leaf, found := descriptors[alias.IslandDescriptorID]
	if leafCount != 1 || !found || leaf.Layout.Kind != releasecontract.ReleaseLayoutIsland ||
		leaf.Action.Kind != releasecontract.ReleaseActionIsland {
		return false
	}
	var optionalGuard, caseTest Operation
	guardCount, caseTestCount := 0, 0
	for _, op := range fn.Ops {
		if op.ID == alias.OptionalGuardOperation {
			optionalGuard, guardCount = op, guardCount+1
		}
		if op.Kind == OpGuard && op.Source == alias.CaseSource &&
			len(op.Inputs) == 1 && op.Inputs[0] == alias.OptionalBinder {
			caseTest, caseTestCount = op, caseTestCount+1
		}
	}
	if guardCount != 1 || optionalGuard.Kind != OpGuard ||
		optionalGuard.Source != alias.OptionalSource ||
		len(optionalGuard.Inputs) != 1 || optionalGuard.Inputs[0] != rootParam ||
		caseTestCount > 1 ||
		(caseTestCount == 0) != (alias.CaseTestOperation == "") ||
		(caseTestCount == 1 && caseTest.ID != alias.CaseTestOperation) {
		return false
	}
	blocks := make(map[string]BasicBlock, len(fn.Blocks))
	for _, block := range fn.Blocks {
		blocks[block.ID] = block
	}
	then, thenFound := blocks[alias.OptionalThenBlock]
	caseBody, caseFound := blocks[alias.CaseBlock]
	guardBlock, guardFound := blocks[optionalGuard.Block]
	if !thenFound || !caseFound || !guardFound ||
		then.Kind != "if_let_then" || then.Source != alias.OptionalSource ||
		caseBody.Kind != "match_case" || caseBody.Source != alias.CaseSource ||
		!containsGuardedViewStringV3(guardBlock.Succs, alias.OptionalThenBlock) ||
		len(caseBody.Preds) != 1 {
		return false
	}
	if len(guardBlock.Ops) == 0 ||
		guardBlock.Ops[len(guardBlock.Ops)-1] != alias.OptionalGuardOperation {
		return false
	}
	if caseTestCount == 1 && caseTest.Block != caseBody.Preds[0] {
		return false
	}
	if caseTestCount == 1 {
		testBlock := blocks[caseTest.Block]
		if len(testBlock.Ops) == 0 ||
			testBlock.Ops[len(testBlock.Ops)-1] != alias.CaseTestOperation ||
			!containsGuardedViewStringV3(testBlock.Succs, alias.CaseBlock) {
			return false
		}
	}
	if caseTestCount == 0 {
		predecessor := blocks[caseBody.Preds[0]]
		if predecessor.Kind != "match_test" {
			return false
		}
	}
	return true
}

func guardedViewBlockDominatesV3(
	blocks map[string]BasicBlock, entry, dominator, target string,
) bool {
	if blocks[dominator].ID != dominator || blocks[target].ID != target {
		return false
	}
	if dominator == target {
		return true
	}
	seen := map[string]bool{dominator: true}
	queue := []string{entry}
	for len(queue) != 0 {
		id := queue[0]
		queue = queue[1:]
		if seen[id] {
			continue
		}
		if id == target {
			return false
		}
		seen[id] = true
		queue = append(queue, blocks[id].Succs...)
	}
	return true
}

func guardedViewTerminalCleanupV3(fn Function, op Operation, islandBinding string) error {
	expected := map[string]bool{}
	for _, binding := range fn.ReleaseBindings {
		if strings.HasPrefix(binding.BirthID, "entry:param:") &&
			strings.HasPrefix(binding.ValueID, "param:") {
			expected[binding.ID] = true
		}
	}
	if !expected[islandBinding] {
		return fmt.Errorf("terminal lost Island binding")
	}
	seen := map[string]bool{}
	for _, action := range fn.CleanupPlan {
		if action.AfterOp != op.ID || action.Block != op.Block {
			continue
		}
		if action.Kind != "owned_value" || action.ReleaseBindingID == "" ||
			!expected[action.ReleaseBindingID] || seen[action.ReleaseBindingID] ||
			action.Source != string(op.Kind)+"@"+op.Source {
			return fmt.Errorf("terminal has mismatched cleanup")
		}
		seen[action.ReleaseBindingID] = true
	}
	if len(seen) != len(expected) {
		return fmt.Errorf("terminal omits a possible owned leaf")
	}
	return nil
}

func containsGuardedViewStringV3(values []string, want string) bool {
	for _, value := range values {
		if value == want {
			return true
		}
	}
	return false
}

func guardedViewSetKeyV3(set map[string]bool) string {
	var names []string
	for name := range set {
		names = append(names, name)
	}
	sort.Strings(names)
	return strings.Join(names, "\x00")
}

func guardedViewSetFromKeyV3(key string) map[string]bool {
	set := map[string]bool{}
	if key == "" {
		return set
	}
	for _, name := range strings.Split(key, "\x00") {
		set[name] = true
	}
	return set
}
