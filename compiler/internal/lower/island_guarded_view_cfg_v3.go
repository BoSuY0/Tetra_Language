package lower

import (
	"fmt"
	"slices"
	"sort"
	"strconv"
	"strings"

	"tetra_language/compiler/internal/allocplan"
	"tetra_language/compiler/internal/frontend"
	"tetra_language/compiler/internal/ir"
	"tetra_language/compiler/internal/semantics"
)

// The V3 source walker recognizes a checked optional/enum envelope, then
// computes view births and exits over an acyclic body. No payload authority is
// obtained from names: the guarded physical entry and all terminal paths are
// verified again after IR emission.
type guardedConsumedViewShapeV3 struct {
	ifLet         *frontend.IfLetStmt
	match         *frontend.MatchStmt
	heldCase      int
	otherCase     int
	rootName      string
	rootType      string
	rootSlots     int
	ownerName     string
	ownerLocal    int
	islandBinding string
	heapBinding   string
	ordinal       int32
	views         []guardedConsumedViewSourceV3
	accesses      []guardedConsumedViewAccessV3
	row           allocplan.GuardedConsumeViewCFGV3
}

type guardedConsumedViewSourceV3 struct {
	name         string
	makeCall     *frontend.CallExpr
	allocationID string
	length       int32
	local        int
	tokenLocal   int
}

type guardedConsumedViewAccessV3 struct {
	name   string
	kind   ir.IRInstrKind
	source string
	value  int32
}

type guardedViewSourceStateV3 struct {
	live map[string]bool
}

func guardedConsumedViewShapeFromCheckedV3(
	checked semantics.CheckedFunc,
	bindings map[string]canonicalReleaseBinding,
	types map[string]*semantics.TypeInfo,
	allocations []allocplan.Allocation,
	rows []allocplan.GuardedConsumeViewCFGV3,
) *guardedConsumedViewShapeV3 {
	if checked.Decl == nil || len(bindings) == 0 {
		return nil
	}
	var row allocplan.GuardedConsumeViewCFGV3
	rowCount := 0
	for _, candidate := range rows {
		if candidate.Source.Function == checked.Name {
			row, rowCount = candidate, rowCount+1
		}
	}
	if rowCount != 1 || len(row.Source.Views) < 2 {
		return nil
	}
	rootName, rootType, rootDescriptor := "", "", ""
	var island canonicalReleaseBinding
	islandCount, heapCount := 0, 0
	for _, binding := range bindings {
		entry := binding.guardedParam
		if !binding.entry || binding.composite || entry == nil || len(entry.guards) != 2 ||
			(binding.storage != canonicalReleaseStorageIsland &&
				binding.storage != canonicalReleaseStorageAllocation) {
			return nil
		}
		if rootName == "" {
			rootName, rootType, rootDescriptor = entry.rootName, entry.rootType, entry.rootDescriptorID
		}
		if entry.rootName != rootName || entry.rootType != rootType ||
			entry.rootDescriptorID != rootDescriptor || rootName == "" || rootDescriptor == "" {
			return nil
		}
		if binding.storage == canonicalReleaseStorageIsland {
			island, islandCount = binding, islandCount+1
		} else {
			heapCount++
			if heapCount > 1 {
				return nil
			}
		}
	}
	if islandCount != 1 || row.Source.RootParam != rootName ||
		row.Source.RootType != rootType || row.Source.IslandBindingID != island.binding.ID {
		return nil
	}
	root := types[rootType]
	if root == nil || root.Kind != semantics.TypeOptional {
		return nil
	}
	enum := types[root.ElemType]
	if enum == nil || enum.Kind != semantics.TypeEnum || len(enum.EnumCases) != 2 {
		return nil
	}
	rootLocal, found := checked.Locals[rootName]
	if !found || rootLocal.TypeName != rootType || rootLocal.Mutable || rootLocal.SlotCount < 3 {
		return nil
	}
	stmts := checked.Decl.Body
	if len(stmts) == 1 {
		unsafe, ok := stmts[0].(*frontend.UnsafeStmt)
		if !ok {
			return nil
		}
		stmts = unsafe.Body
	}
	if len(stmts) != 2 || !guardedViewNumberReturnV2(stmts[1]) {
		return nil
	}
	outer, ok := stmts[0].(*frontend.IfLetStmt)
	if !ok || outer.Pattern != nil || len(outer.Else) != 0 || len(outer.Then) != 1 ||
		outer.Name == "" || outer.ValueLocal == "" || !guardedViewIdentV2(outer.Value, rootName) {
		return nil
	}
	inner, ok := outer.Then[0].(*frontend.MatchStmt)
	if !ok || len(inner.Cases) != 2 || inner.ScrutineeLocal == "" ||
		!guardedViewIdentV2(inner.Value, outer.Name) {
		return nil
	}
	if local, found := checked.Locals[outer.Name]; !found || local.TypeName != root.ElemType {
		return nil
	}
	ordinal := island.guardedParam.guards[1].ExpectedOrdinal
	if ordinal < 0 || ordinal >= int32(len(enum.EnumCases)) {
		return nil
	}
	shape := &guardedConsumedViewShapeV3{ifLet: outer, match: inner,
		heldCase: -1, otherCase: -1, rootName: rootName, rootType: rootType,
		rootSlots: rootLocal.SlotCount, islandBinding: island.binding.ID,
		ordinal: ordinal, row: allocplan.CloneGuardedConsumeViewCFGV3(row)}
	for _, binding := range bindings {
		if binding.storage == canonicalReleaseStorageAllocation {
			shape.heapBinding = binding.binding.ID
		}
	}
	terminals := map[string]map[string]bool{}
	throwCases := map[string]struct {
		typeName string
		caseName string
		ordinal  int32
	}{}
	addTerminal := func(kind string, stmt frontend.Stmt, live map[string]bool) bool {
		key := kind + "@" + frontend.FormatPos(stmt.Pos())
		if kind == "throw" {
			throw, ok := stmt.(*frontend.ThrowStmt)
			if !ok {
				return false
			}
			typeName, caseName, ordinal, valid := guardedViewThrowCaseFromCheckedV3(throw, checked, types)
			if !valid {
				return false
			}
			if prior, exists := throwCases[key]; exists &&
				(prior.typeName != typeName || prior.caseName != caseName || prior.ordinal != ordinal) {
				return false
			}
			throwCases[key] = struct {
				typeName, caseName string
				ordinal            int32
			}{typeName, caseName, ordinal}
		}
		if terminals[key] == nil {
			terminals[key] = map[string]bool{}
		}
		terminals[key][guardedViewSetKeyV3(live)] = true
		return true
	}
	addTerminal("return", stmts[1], map[string]bool{})
	viewNames := map[string]bool{}
	for index, candidate := range inner.Cases {
		if candidate.Default || candidate.Guard != nil {
			return nil
		}
		pattern, held := candidate.Pattern.(*frontend.EnumCasePatternExpr)
		if held && pattern.EnumType == root.ElemType && pattern.EnumOrdinal == ordinal {
			caseInfo := enum.EnumCases[ordinal]
			if pattern.CaseName != caseInfo.Name || len(pattern.Bindings) != len(caseInfo.PayloadTypes) {
				return nil
			}
			ownerIndex := -1
			for payloadIndex := range pattern.Bindings {
				if island.guardedParam.leafPath == rootName+"."+pattern.CaseName+"."+strconv.Itoa(
					payloadIndex,
				) &&
					caseInfo.PayloadTypes[payloadIndex] == "island" {
					ownerIndex = payloadIndex
				}
			}
			if ownerIndex < 0 {
				return nil
			}
			shape.ownerName = pattern.Bindings[ownerIndex]
			if row.Source.OwnerLocal != shape.ownerName {
				return nil
			}
			owner, found := checked.Locals[shape.ownerName]
			if !found || owner.TypeName != "island" || owner.SlotCount != 1 {
				return nil
			}
			states, valid := guardedViewWalkSourceBlockV3(candidate.Body,
				[]guardedViewSourceStateV3{{live: map[string]bool{}}},
				shape, checked, allocations, viewNames, addTerminal)
			if !valid || len(states) != 0 {
				return nil
			}
			shape.heldCase = index
			continue
		}
		if len(candidate.Body) != 1 || !guardedViewNumberReturnV2(candidate.Body[0]) {
			return nil
		}
		otherOrdinal, otherOK := guardedViewCaseOrdinalV2(candidate.Pattern, root.ElemType)
		if !otherOK || otherOrdinal == ordinal || otherOrdinal < 0 ||
			otherOrdinal >= int32(len(enum.EnumCases)) {
			return nil
		}
		addTerminal("return", candidate.Body[0], map[string]bool{})
		shape.otherCase = index
	}
	if shape.heldCase < 0 || shape.otherCase < 0 || len(shape.views) != len(row.Source.Views) {
		return nil
	}
	for index, view := range shape.views {
		origin := row.Source.Views[index]
		if origin.Name != view.name || origin.ValueID != "alloc_intent:"+view.name ||
			origin.Source != frontend.FormatPos(view.makeCall.At) ||
			origin.Builtin != "core.island_make_u8" {
			return nil
		}
	}
	if len(terminals) != len(row.Source.Terminals) {
		return nil
	}
	for _, terminal := range row.Source.Terminals {
		key := string(terminal.Kind) + "@" + terminal.Source
		expected, found := terminals[key]
		if !found || len(expected) != len(terminal.LiveViewSets) {
			return nil
		}
		if terminal.Kind == "throw" {
			caseInfo, found := throwCases[key]
			if !found || terminal.ThrowCase == nil ||
				terminal.ThrowCase.Type != caseInfo.typeName ||
				terminal.ThrowCase.Case != caseInfo.caseName ||
				terminal.ThrowCase.Ordinal != caseInfo.ordinal {
				return nil
			}
		} else if terminal.ThrowCase != nil {
			return nil
		}
		for _, names := range terminal.LiveViewSets {
			set := map[string]bool{}
			for _, name := range names {
				if set[name] {
					return nil
				}
				set[name] = true
			}
			if !expected[guardedViewSetKeyV3(set)] {
				return nil
			}
		}
	}
	// The first physical grammar clears every selected view at each active
	// exit. A branch-local birth with a joined exit needs a later path-sensitive
	// physical grammar and remains refused here.
	for _, terminal := range row.Source.Terminals {
		if len(terminal.LiveViewSets) != 1 {
			return nil
		}
		if len(terminal.LiveViewSets[0]) != 0 && len(terminal.LiveViewSets[0]) != len(shape.views) {
			return nil
		}
	}
	return shape
}

func guardedViewWalkSourceBlockV3(
	stmts []frontend.Stmt, states []guardedViewSourceStateV3,
	shape *guardedConsumedViewShapeV3, checked semantics.CheckedFunc,
	allocations []allocplan.Allocation, viewNames map[string]bool,
	terminal func(string, frontend.Stmt, map[string]bool) bool,
) ([]guardedViewSourceStateV3, bool) {
	for _, stmt := range stmts {
		var next []guardedViewSourceStateV3
		for _, state := range states {
			switch node := stmt.(type) {
			case *frontend.LetStmt:
				call, ok := node.Value.(*frontend.CallExpr)
				if !ok || node.Name == "" || viewNames[node.Name] ||
					node.Type.Name != "[]u8" || !node.Mutable || node.Const ||
					call.Name != "core.island_make_u8" || len(call.Args) != 2 ||
					!guardedViewIdentV2(call.Args[0], shape.ownerName) {
					return nil, false
				}
				length, valid := guardedViewI32V2(call.Args[1])
				if !valid || length < 1 {
					return nil, false
				}
				info, found := checked.Locals[node.Name]
				if !found || info.TypeName != "[]u8" || info.SlotCount != 2 {
					return nil, false
				}
				allocationID := ""
				for _, allocation := range allocations {
					if allocation.Builtin != call.Name || allocation.Source != frontend.FormatPos(call.At) ||
						allocationStorageForLowering(allocation) != allocplan.StorageExplicitIsland {
						continue
					}
					if allocationID != "" || allocation.ID == "" {
						return nil, false
					}
					allocationID = allocation.ID
				}
				if allocationID == "" {
					return nil, false
				}
				shape.views = append(shape.views, guardedConsumedViewSourceV3{
					name: node.Name, makeCall: call, allocationID: allocationID, length: length,
				})
				viewNames[node.Name] = true
				state.live[node.Name] = true
				next = append(next, state)
			case *frontend.AssignStmt:
				name := guardedViewIndexNameV3(node.Target)
				value, valid := guardedViewI32V2(node.Value)
				if !state.live[name] || !valid || value < 0 || value > 255 ||
					node.Op != 0 || node.CompoundValue != nil {
					return nil, false
				}
				shape.accesses = append(shape.accesses, guardedConsumedViewAccessV3{
					name: name, kind: ir.IRIndexStoreU8,
					source: frontend.FormatPos(node.Pos()), value: value,
				})
				next = append(next, state)
			case *frontend.IfStmt:
				condition, ok := node.Cond.(*frontend.IdentExpr)
				if !ok || checked.Locals[condition.Name].TypeName != "bool" {
					return nil, false
				}
				left, valid := guardedViewWalkSourceBlockV3(node.Then,
					[]guardedViewSourceStateV3{{live: guardedViewCopySetV3(state.live)}},
					shape, checked, allocations, viewNames, terminal)
				if !valid {
					return nil, false
				}
				right, valid := guardedViewWalkSourceBlockV3(node.Else,
					[]guardedViewSourceStateV3{{live: guardedViewCopySetV3(state.live)}},
					shape, checked, allocations, viewNames, terminal)
				if !valid {
					return nil, false
				}
				next = append(next, left...)
				next = append(next, right...)
			case *frontend.ReturnStmt:
				if _, number := node.Value.(*frontend.NumberExpr); !number {
					name := guardedViewIndexNameV3(node.Value)
					if !state.live[name] {
						return nil, false
					}
					shape.accesses = append(shape.accesses, guardedConsumedViewAccessV3{
						name: name, kind: ir.IRIndexLoadU8,
						source: frontend.FormatPos(node.Value.Pos()),
					})
				}
				if !terminal("return", stmt, state.live) {
					return nil, false
				}
			case *frontend.ThrowStmt:
				if !terminal("throw", stmt, state.live) {
					return nil, false
				}
			default:
				return nil, false
			}
		}
		states = next
	}
	return states, true
}

func guardedViewIndexNameV3(expr frontend.Expr) string {
	index, ok := expr.(*frontend.IndexExpr)
	if !ok {
		return ""
	}
	name, ok := index.Base.(*frontend.IdentExpr)
	if !ok {
		return ""
	}
	value, valid := guardedViewI32V2(index.Index)
	if !valid || value != 0 {
		return ""
	}
	return name.Name
}

func guardedViewThrowCaseFromCheckedV3(stmt *frontend.ThrowStmt, checked semantics.CheckedFunc,
	types map[string]*semantics.TypeInfo) (string, string, int32, bool) {
	if stmt == nil || checked.ThrowsType == "" {
		return "", "", 0, false
	}
	value, ok := stmt.Value.(*frontend.FieldAccessExpr)
	if !ok || value.EnumType != checked.ThrowsType || value.Field == "" {
		return "", "", 0, false
	}
	base, ok := value.Base.(*frontend.IdentExpr)
	info := types[value.EnumType]
	if !ok || base.Name != checked.ThrowsType || info == nil ||
		info.Kind != semantics.TypeEnum {
		return "", "", 0, false
	}
	caseInfo, found := info.CaseMap[value.Field]
	if !found || caseInfo.Ordinal != value.EnumOrdinal ||
		len(caseInfo.PayloadTypes) != 0 {
		return "", "", 0, false
	}
	return value.EnumType, value.Field, value.EnumOrdinal, true
}

func guardedViewCopySetV3(values map[string]bool) map[string]bool {
	out := make(map[string]bool, len(values))
	for name := range values {
		out[name] = true
	}
	return out
}

func guardedViewSetKeyV3(values map[string]bool) string {
	var names []string
	for name := range values {
		names = append(names, name)
	}
	sort.Strings(names)
	return strings.Join(names, "\x00")
}

func (l *lowerer) lowerGuardedConsumedViewIfLetV3(stmt *frontend.IfLetStmt) (bool, error) {
	if l == nil || l.canonicalRelease == nil || l.canonicalRelease.guardedViewV3 == nil ||
		l.canonicalRelease.guardedViewV3.ifLet != stmt {
		return false, nil
	}
	shape := l.canonicalRelease.guardedViewV3
	binding, found := l.canonicalRelease.bindings[shape.islandBinding]
	root, rootFound := l.locals[shape.rootName]
	owner, ownerFound := l.locals[shape.ownerName]
	if !found || !rootFound || !ownerFound || binding.guardedParam == nil ||
		binding.guardedRootLocal != root.Base || owner.SlotCount != 1 ||
		len(binding.islandGuards) != 2 ||
		binding.islandGuards[0].valueLocal != root.Base+root.SlotCount-1 ||
		binding.islandGuards[1].valueLocal != root.Base ||
		binding.islandGuards[1].expectedOrdinal != shape.ordinal {
		return true, canonicalReleaseUnsupported(l.canonicalRelease.name, "V3 guarded view root layout")
	}
	for index := range shape.views {
		view := &shape.views[index]
		info, found := l.locals[view.name]
		if !found || info.TypeName != "[]u8" || info.SlotCount != 2 ||
			l.allocationNameForBuiltinCall(view.makeCall.Name, view.makeCall.At,
				allocplan.StorageExplicitIsland) != view.allocationID {
			return true, canonicalReleaseUnsupported(
				l.canonicalRelease.name,
				"V3 guarded view allocation identity",
			)
		}
		view.local = info.Base
	}
	shape.ownerLocal = owner.Base
	noneLabel, otherLabel := l.newLabel(), l.newLabel()
	l.emit(ir.IRInstr{Kind: ir.IRLoadLocal, Local: binding.islandGuards[0].valueLocal, Pos: stmt.At})
	l.emit(ir.IRInstr{Kind: ir.IRJmpIfZero, Label: noneLabel, Pos: stmt.At})
	l.emit(ir.IRInstr{Kind: ir.IRLoadLocal, Local: binding.islandGuards[1].valueLocal, Pos: stmt.At})
	l.emit(ir.IRInstr{Kind: ir.IRConstI32, Imm: shape.ordinal, Pos: stmt.At})
	l.emit(ir.IRInstr{Kind: ir.IRCmpEqI32, Pos: stmt.At})
	l.emit(ir.IRInstr{Kind: ir.IRJmpIfZero, Label: otherLabel, Pos: stmt.At})
	l.emit(ir.IRInstr{Kind: ir.IRLoadLocal, Local: binding.local, Pos: stmt.At})
	l.emit(ir.IRInstr{Kind: ir.IRStoreLocal, Local: owner.Base, Pos: stmt.At})
	if l.islandLocalAliases == nil {
		l.islandLocalAliases = map[string]string{}
	}
	l.islandLocalAliases[shape.ownerName] = binding.localName
	start := len(l.instrs)
	if err := l.lowerBlock(shape.match.Cases[shape.heldCase].Body, stmt.At); err != nil {
		return true, err
	}
	seen := make(map[string]bool, len(shape.views))
	for index := start; index < len(l.instrs); index++ {
		instr := l.instrs[index]
		if instr.Kind != ir.IRIslandMakeSliceU8 {
			continue
		}
		matched := false
		for _, view := range shape.views {
			if instr.Name != view.allocationID {
				continue
			}
			if seen[instr.Name] {
				return true, canonicalReleaseUnsupported(
					l.canonicalRelease.name,
					"V3 guarded view make repeats",
				)
			}
			l.instrs[index].Pos = view.makeCall.At
			seen[instr.Name] = true
			matched = true
			break
		}
		if !matched {
			return true, canonicalReleaseUnsupported(
				l.canonicalRelease.name,
				"V3 guarded view make has no source",
			)
		}
	}
	if len(seen) != len(shape.views) {
		return true, canonicalReleaseUnsupported(l.canonicalRelease.name, "V3 guarded view make missing")
	}
	l.emit(ir.IRInstr{Kind: ir.IRLabel, Label: otherLabel, Pos: stmt.At})
	if err := l.lowerBlock(shape.match.Cases[shape.otherCase].Body, stmt.At); err != nil {
		return true, err
	}
	l.emit(ir.IRInstr{Kind: ir.IRLabel, Label: noneLabel, Pos: stmt.At})
	return true, nil
}

func (l *lowerer) emitGuardedConsumedViewIslandDropV3(
	binding canonicalReleaseBinding, ref ir.IRReleasePlanRefV1, pos frontend.Position,
) error {
	if l == nil || l.canonicalRelease == nil || l.canonicalRelease.guardedViewV3 == nil ||
		binding.guardedParam == nil || len(binding.islandGuards) != 2 ||
		binding.binding.ID != l.canonicalRelease.guardedViewV3.islandBinding {
		return canonicalReleaseUnsupported("", "V3 guarded view cleanup shape")
	}
	shape := l.canonicalRelease.guardedViewV3
	skip := l.newLabel()
	if err := l.emitCanonicalReleaseLeafGuards(
		canonicalReleaseLeaf{guards: binding.islandGuards},
		skip,
		pos,
	); err != nil {
		return err
	}
	root := l.canonicalIslandLocalName(binding.localName)
	matching := map[string]bool{}
	for path, owner := range l.islandSliceLocals {
		if l.canonicalIslandLocalName(owner) == root {
			matching[path] = true
		}
	}
	if len(matching) != len(shape.views) {
		return canonicalReleaseUnsupported(
			l.canonicalRelease.name,
			"V3 guarded view registry has wrong owner set",
		)
	}
	for index := range shape.views {
		view := &shape.views[index]
		if !matching[view.name] {
			return canonicalReleaseUnsupported(
				l.canonicalRelease.name,
				"V3 guarded view registry path changed",
			)
		}
		base, slots, typeName, found := l.islandSliceLocalStorage(view.name)
		if !found || base != view.local || slots != 2 || typeName != "[]u8" {
			return canonicalReleaseUnsupported(
				l.canonicalRelease.name,
				"V3 guarded view physical slots changed",
			)
		}
		tokenLocal, found := l.islandSliceOwnerTokens[view.name]
		if !found || l.canonicalRelease.ownsTokenLocal(tokenLocal) ||
			view.tokenLocal != 0 && view.tokenLocal != tokenLocal {
			return canonicalReleaseUnsupported(
				l.canonicalRelease.name,
				"V3 guarded view token origin changed",
			)
		}
		view.tokenLocal = tokenLocal
		l.emit(ir.IRInstr{Kind: ir.IRConstI32, Imm: 0, Pos: pos})
		l.emit(ir.IRInstr{Kind: ir.IRStoreLocal, Local: tokenLocal, Pos: pos})
		for slot := 0; slot < 2; slot++ {
			l.emit(ir.IRInstr{Kind: ir.IRConstI32, Imm: 0, Pos: pos})
			l.emit(ir.IRInstr{Kind: ir.IRStoreLocal, Local: base + slot, Pos: pos})
		}
	}
	l.emit(ir.IRInstr{Kind: ir.IRLoadLocal, Local: binding.local, Pos: pos})
	l.emit(canonicalIslandReleaseInstr(ir.IRDropOwned, ref, pos))
	l.emit(canonicalIslandReleaseInstr(ir.IRIslandFree, ref, pos))
	l.emit(ir.IRInstr{Kind: ir.IRLabel, Label: skip, Pos: pos})
	return nil
}

func (f *canonicalReleaseFunction) guardedConsumedViewPhysicalV3(
	fn ir.IRFunc, dropIndex int, binding canonicalReleaseBinding,
) bool {
	if f == nil || f.guardedViewV3 == nil || binding.guardedParam == nil {
		return false
	}
	shape := f.guardedViewV3
	heap := binding.binding.ID == shape.heapBinding &&
		shape.heapBinding != "" && binding.storage == canonicalReleaseStorageAllocation
	island := binding.binding.ID == shape.islandBinding &&
		binding.storage == canonicalReleaseStorageIsland
	if !heap && !island {
		return false
	}
	row, err := f.guardedConsumedViewPhysicalRowV3(fn)
	if err != nil || row.SourceDigest != shape.row.Digest ||
		!f.guardedConsumedViewSourceAccessesV3(fn, row) {
		return false
	}
	matches := 0
	for _, terminal := range row.Terminals {
		if island && terminal.IslandDropIndex == dropIndex ||
			heap && terminal.HeapDropIndex == dropIndex {
			matches++
		}
	}
	if matches != 1 {
		return false
	}
	plan := &allocplan.Plan{
		GuardedConsumeViewCFGV3:      []allocplan.GuardedConsumeViewCFGV3{shape.row},
		GuardedConsumeViewPhysicalV3: []allocplan.GuardedConsumeViewPhysicalV3{row},
	}
	return allocplan.VerifyGuardedConsumeViewPhysicalIRV3(plan,
		&ir.IRProgram{Funcs: []ir.IRFunc{fn}}) == nil
}

// guardedConsumedViewPhysicalRowV3 records exact emission sites from the
// checked source and release bindings. Site collection alone grants no
// authority: canonical lowering and ApplyLowering must run the complete CFG
// and reaching-definition proof before publishing this row.
func (f *canonicalReleaseFunction) guardedConsumedViewPhysicalRowV3(
	fn ir.IRFunc,
) (allocplan.GuardedConsumeViewPhysicalV3, error) {
	if f == nil || f.guardedViewV3 == nil {
		return allocplan.GuardedConsumeViewPhysicalV3{}, fmt.Errorf(
			"lower: missing V3 guarded view source",
		)
	}
	shape := f.guardedViewV3
	island, found := f.bindings[shape.islandBinding]
	if !found || island.guardedParam == nil || shape.rootSlots <= 0 ||
		island.guardedRootLocal < 0 ||
		island.guardedRootLocal+shape.rootSlots > len(fn.LocalScalarKinds) ||
		shape.row.Source.Function != fn.Name || len(shape.row.Source.Views) != len(shape.views) {
		return allocplan.GuardedConsumeViewPhysicalV3{}, fmt.Errorf(
			"lower: V3 guarded view root source changed",
		)
	}
	root := island.guardedRootLocal
	entry := allocplan.GuardedConsumeViewPhysicalEntryV3{
		OptionalGuardOperation: shape.row.Source.PatternAlias.OptionalGuardOperation,
		CaseTestOperation:      shape.row.Source.PatternAlias.CaseTestOperation,
		PresentLoadIndex:       -1,
	}
	for index := 0; index+7 < len(fn.Instrs); index++ {
		part := fn.Instrs[index : index+8]
		if part[0].Kind != ir.IRLoadLocal || part[0].Local != root+shape.rootSlots-1 ||
			part[1].Kind != ir.IRJmpIfZero ||
			part[2].Kind != ir.IRLoadLocal || part[2].Local != root ||
			part[3].Kind != ir.IRConstI32 || part[3].Imm != shape.ordinal ||
			part[4].Kind != ir.IRCmpEqI32 || part[5].Kind != ir.IRJmpIfZero ||
			part[6].Kind != ir.IRLoadLocal || part[6].Local != island.local ||
			part[7].Kind != ir.IRStoreLocal || part[7].Local != shape.ownerLocal ||
			frontend.FormatPos(part[0].Pos) != frontend.FormatPos(shape.ifLet.At) {
			continue
		}
		if entry.PresentLoadIndex >= 0 {
			return allocplan.GuardedConsumeViewPhysicalV3{}, fmt.Errorf(
				"lower: duplicate V3 guarded view entry",
			)
		}
		entry.PresentLoadIndex, entry.PresentBranchIndex = index, index+1
		entry.TagLoadIndex, entry.HeldBranchIndex = index+2, index+5
		entry.OwnerLoadIndex, entry.OwnerStoreIndex = index+6, index+7
		entry.NoneLabel, entry.OtherLabel = part[1].Label, part[5].Label
	}
	if entry.PresentLoadIndex < 0 {
		return allocplan.GuardedConsumeViewPhysicalV3{}, fmt.Errorf(
			"lower: missing V3 guarded view entry",
		)
	}
	row := allocplan.GuardedConsumeViewPhysicalV3{
		Schema:         allocplan.GuardedConsumeViewPhysicalSchemaV3,
		SourceDigest:   shape.row.Digest,
		Module:         shape.row.Source.Module,
		Function:       fn.Name,
		RootDescriptor: island.guardedParam.rootDescriptorID,
		RootBase:       root, RootSlots: shape.rootSlots,
		RootScalarKinds:         slices.Clone(fn.LocalScalarKinds[root : root+shape.rootSlots]),
		ParamScalarKinds:        slices.Clone(fn.ParamScalarKinds),
		SourceValueBaseLocal:    fn.SourceValueBaseLocal,
		OwnedParams:             slices.Clone(fn.OwnedParams),
		IslandCapabilityLocal:   island.local,
		PatternOwnerLocal:       shape.ownerLocal,
		RequiresMemDomain:       fn.RequiresMemDomain,
		MemoryDomainLocal:       fn.MemoryDomainLocal,
		AllocatorAuthorityLocal: fn.AllocatorAuthorityLocal,
		ContractDigest:          fn.ContractDigest,
		CallABIDigest:           fn.CallABIDigest,
		LogicalCallABIDigest:    fn.LogicalCallABIDigest,
		Entry:                   entry,
	}
	for index := range row.OwnedParams {
		row.OwnedParams[index].Guards = slices.Clone(fn.OwnedParams[index].Guards)
	}
	if row.RequiresMemDomain {
		if row.MemoryDomainLocal < 0 || row.AllocatorAuthorityLocal < 0 ||
			row.MemoryDomainLocal >= len(fn.LocalScalarKinds) ||
			row.AllocatorAuthorityLocal >= len(fn.LocalScalarKinds) {
			return allocplan.GuardedConsumeViewPhysicalV3{}, fmt.Errorf(
				"lower: V3 hidden Memory lane changed",
			)
		}
		row.HiddenScalarKinds = [2]ir.IRScalarKindV1{
			fn.LocalScalarKinds[row.MemoryDomainLocal],
			fn.LocalScalarKinds[row.AllocatorAuthorityLocal],
		}
	}
	if shape.heapBinding != "" {
		heap, found := f.bindings[shape.heapBinding]
		if !found || heap.guardedParam == nil || heap.slots != 2 ||
			heap.guardedRootLocal != root {
			return allocplan.GuardedConsumeViewPhysicalV3{}, fmt.Errorf("lower: V3 heap sibling changed")
		}
		row.HasHeapLeaf, row.HeapPointerLocal = true, heap.local
		row.HeapLengthLocal = heap.local + 1
		for _, owned := range fn.OwnedParams {
			if owned.ReleaseBinding.BindingID == heap.binding.ID && owned.HasOwnerToken {
				row.HeapTokenLocal = owned.OwnerTokenLocal
			}
		}
		if row.HeapTokenLocal <= 0 {
			return allocplan.GuardedConsumeViewPhysicalV3{}, fmt.Errorf("lower: V3 heap owner token changed")
		}
	}
	for index, source := range shape.row.Source.Views {
		view := shape.views[index]
		makeIndex := -1
		for site, instr := range fn.Instrs {
			if instr.Kind != ir.IRIslandMakeSliceU8 || instr.Name != view.allocationID ||
				frontend.FormatPos(instr.Pos) != source.Source {
				continue
			}
			if makeIndex >= 0 {
				return allocplan.GuardedConsumeViewPhysicalV3{}, fmt.Errorf("lower: duplicate V3 view make")
			}
			makeIndex = site
		}
		if makeIndex < 2 || makeIndex+4 >= len(fn.Instrs) ||
			view.local < 0 || view.local+1 >= len(fn.LocalScalarKinds) ||
			view.tokenLocal < 0 || view.tokenLocal >= len(fn.LocalScalarKinds) {
			return allocplan.GuardedConsumeViewPhysicalV3{}, fmt.Errorf("lower: missing V3 physical view")
		}
		row.Views = append(row.Views, allocplan.GuardedConsumeViewPhysicalOriginV3{
			Name: source.Name, SourceOperation: source.Operation,
			Source: source.Source, AllocationID: view.allocationID,
			MakeIndex: makeIndex, ViewBase: view.local,
			TokenLocal:        view.tokenLocal,
			LengthStoreIndex:  makeIndex + 1,
			PointerStoreIndex: makeIndex + 2,
			TokenStoreIndex:   makeIndex + 4,
			ScalarKinds: [3]ir.IRScalarKindV1{
				fn.LocalScalarKinds[view.local], fn.LocalScalarKinds[view.local+1],
				fn.LocalScalarKinds[view.tokenLocal],
			},
		})
	}
	for _, source := range shape.row.Source.Terminals {
		returnIndex := -1
		for site, instr := range fn.Instrs {
			if instr.Kind != ir.IRReturn || frontend.FormatPos(instr.Pos) != source.Source {
				continue
			}
			if returnIndex >= 0 {
				return allocplan.GuardedConsumeViewPhysicalV3{}, fmt.Errorf(
					"lower: duplicate V3 terminal return",
				)
			}
			returnIndex = site
		}
		if returnIndex < 0 {
			return allocplan.GuardedConsumeViewPhysicalV3{}, fmt.Errorf("lower: missing V3 terminal return")
		}
		actionSource := string(source.Kind) + "@" + source.Source
		islandDrop := guardedViewReleaseSiteV3(fn, shape.islandBinding, actionSource)
		if islandDrop < 0 || islandDrop+3 != returnIndex {
			return allocplan.GuardedConsumeViewPhysicalV3{}, fmt.Errorf(
				"lower: missing V3 terminal Island cleanup",
			)
		}
		guardStart := islandDrop - 7 - 6*len(row.Views)
		if guardStart < 0 {
			return allocplan.GuardedConsumeViewPhysicalV3{}, fmt.Errorf(
				"lower: V3 terminal guard is missing",
			)
		}
		terminal := allocplan.GuardedConsumeViewPhysicalTerminalV3{
			SourceOperation: source.Operation, SourceBlock: source.Block,
			Source: source.Source, Kind: source.Kind,
			ReturnIndex: returnIndex, IslandDropIndex: islandDrop,
			IslandFreeIndex: islandDrop + 1,
			CleanupBindings: slices.Clone(source.CleanupBindings),
			LiveViewSets:    make([][]string, len(source.LiveViewSets)),
		}
		for state, names := range source.LiveViewSets {
			terminal.LiveViewSets[state] = slices.Clone(names)
		}
		for view := range row.Views {
			start := guardStart + 6 + 6*view
			terminal.ViewClearStores = append(terminal.ViewClearStores,
				[3]int{start + 1, start + 3, start + 5})
		}
		if row.HasHeapLeaf {
			terminal.HeapDropIndex = guardedViewReleaseSiteV3(fn, shape.heapBinding, actionSource)
			if terminal.HeapDropIndex < 0 {
				return allocplan.GuardedConsumeViewPhysicalV3{}, fmt.Errorf(
					"lower: missing V3 terminal heap cleanup",
				)
			}
			terminal.HeapReleaseIndex = terminal.HeapDropIndex + 1
		}
		row.Terminals = append(row.Terminals, terminal)
	}
	var err error
	row.PreOptFunctionDigest, err = allocplan.GuardedConsumeViewIRFuncDigestV3(fn)
	if err != nil {
		return allocplan.GuardedConsumeViewPhysicalV3{}, err
	}
	return allocplan.FinalizeGuardedConsumeViewPhysicalV3(row)
}

func guardedViewReleaseSiteV3(fn ir.IRFunc, bindingID, actionSource string) int {
	site := -1
	for index, instr := range fn.Instrs {
		if instr.Kind != ir.IRDropOwned || instr.ReleasePlan.BindingID != bindingID ||
			instr.ReleasePlan.ActionSource != actionSource {
			continue
		}
		if site >= 0 {
			return -1
		}
		site = index
	}
	return site
}

// The checked AST, not an IR-local name, supplies each accepted view write
// and read. This check runs before the complete IRFunc wire is retained.
func (f *canonicalReleaseFunction) guardedConsumedViewSourceAccessesV3(
	fn ir.IRFunc, row allocplan.GuardedConsumeViewPhysicalV3,
) bool {
	if f == nil || f.guardedViewV3 == nil {
		return false
	}
	views := make(map[string]allocplan.GuardedConsumeViewPhysicalOriginV3, len(row.Views))
	for _, view := range row.Views {
		if _, duplicate := views[view.Name]; duplicate {
			return false
		}
		views[view.Name] = view
	}
	used := make(map[int]bool, len(f.guardedViewV3.accesses))
	for _, source := range f.guardedViewV3.accesses {
		view, found := views[source.name]
		if !found {
			return false
		}
		matched := -1
		for index, instr := range fn.Instrs {
			kind := instr.Kind
			if source.kind == ir.IRIndexLoadU8 && kind == ir.IRIndexLoadU8Unchecked {
				kind = ir.IRIndexLoadU8
			}
			if kind != source.kind || frontend.FormatPos(instr.Pos) != source.source {
				continue
			}
			span := 4
			if source.kind == ir.IRIndexLoadU8 {
				span = 3
			}
			if index < span ||
				fn.Instrs[index-span].Kind != ir.IRLoadLocal ||
				fn.Instrs[index-span].Local != view.ViewBase ||
				fn.Instrs[index-span+1].Kind != ir.IRLoadLocal ||
				fn.Instrs[index-span+1].Local != view.ViewBase+1 ||
				fn.Instrs[index-span+2].Kind != ir.IRConstI32 ||
				fn.Instrs[index-span+2].Imm != 0 ||
				source.kind == ir.IRIndexStoreU8 &&
					(fn.Instrs[index-1].Kind != ir.IRConstI32 ||
						fn.Instrs[index-1].Imm != source.value) {
				continue
			}
			if matched >= 0 || used[index] {
				return false
			}
			matched = index
		}
		if matched < 0 {
			return false
		}
		used[matched] = true
	}
	for index, instr := range fn.Instrs {
		if instr.Kind == ir.IRIndexStoreU8 || instr.Kind == ir.IRIndexLoadU8 ||
			instr.Kind == ir.IRIndexLoadU8Unchecked {
			if !used[index] {
				return false
			}
		}
	}
	return true
}
