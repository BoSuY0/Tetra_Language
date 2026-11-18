package lower

import (
	"bytes"
	"reflect"
	"strings"

	"tetra_language/compiler/internal/frontend"
	"tetra_language/compiler/internal/ir"
	"tetra_language/compiler/internal/plir"
	"tetra_language/compiler/internal/semantics"
)

type globalOwnedImageStringSiteV12 struct {
	root        string
	source      string
	produce     string
	drop        string
	image       []byte
	replacement bool
}

// The generated root name is stable across the private entry, replacement,
// and forwarding frames. Derive its inactive-token permission only from the
// checked entry let that still contains the image literal.
func globalOwnedImageStringRootsV12(
	program *semantics.CheckedProgram,
) map[string]bool {
	if program == nil {
		return nil
	}
	roots := map[string]bool{}
	for _, fn := range program.Funcs {
		if !fn.ExplicitMemoryRuntimeV2 || !fn.CanonicalAggregateReleaseV1 || fn.Decl == nil {
			continue
		}
		for _, statement := range fn.Decl.Body {
			stmt, direct := statement.(*frontend.LetStmt)
			if !direct || !fn.GlobalOwnedRootsV10[stmt.Name] ||
				fn.Locals[stmt.Name].TypeName != "str" {
				continue
			}
			if _, image := stmt.Value.(*frontend.StringLitExpr); image {
				roots[stmt.Name] = true
			}
		}
	}
	return roots
}

// Bind the structural PLIR marker back to the compiler-created process-root
// let. A source String literal and the checked private-root fact are mandatory.
func globalOwnedImageStringSourceSitesV12(
	checked semantics.CheckedFunc, prog plir.Function,
) map[string]globalOwnedImageStringSiteV12 {
	if !checked.ExplicitMemoryRuntimeV2 || !checked.CanonicalAggregateReleaseV1 ||
		checked.Decl == nil {
		return nil
	}
	statements := map[string]frontend.Stmt{}
	var walk func([]frontend.Stmt)
	walk = func(body []frontend.Stmt) {
		for _, stmt := range body {
			statements[releaseSource(stmt.Pos())] = stmt
			switch s := stmt.(type) {
			case *frontend.IfStmt:
				walk(s.Then)
				walk(s.Else)
			case *frontend.IfLetStmt:
				walk(s.Then)
				walk(s.Else)
			case *frontend.MatchStmt:
				for _, arm := range s.Cases {
					walk(arm.Body)
				}
			case *frontend.WhileStmt:
				walk(s.Body)
			case *frontend.ForRangeStmt:
				walk(s.Body)
			case *frontend.UnsafeStmt:
				walk(s.Body)
			case *frontend.IslandStmt:
				walk(s.Body)
			}
		}
	}
	walk(checked.Decl.Body)
	previous := map[string]plir.Operation{}
	ops := make(map[string]plir.Operation, len(prog.Ops))
	for _, op := range prog.Ops {
		ops[op.ID] = op
	}
	for _, block := range prog.Blocks {
		for index, id := range block.Ops {
			if index > 0 {
				previous[id] = ops[block.Ops[index-1]]
			}
		}
	}
	out := map[string]globalOwnedImageStringSiteV12{}
	for _, op := range prog.Ops {
		root, marked := plir.GlobalOwnedImageStringOperationV12(op)
		if !marked {
			continue
		}
		replacement := plir.GlobalOwnedImageStringReplacementV12(op)
		var value frontend.Expr
		switch stmt := statements[op.Source].(type) {
		case *frontend.LetStmt:
			if replacement || stmt.Name != root || !checked.GlobalOwnedRootsV10[root] ||
				checked.Locals[root].TypeName != "str" {
				continue
			}
			value = stmt.Value
		case *frontend.AssignStmt:
			target, direct := stmt.Target.(*frontend.IdentExpr)
			if !replacement || !direct || target.Name != root ||
				!checked.GlobalOwnedRootsV10[root] || checked.Locals[root].TypeName != "str" {
				continue
			}
			value = stmt.Value
		default:
			continue
		}
		literal, image := value.(*frontend.StringLitExpr)
		if !image {
			continue
		}
		site := globalOwnedImageStringSiteV12{
			root: root, source: op.Source, image: append([]byte(nil), literal.Value...),
			replacement: replacement,
		}
		for _, use := range op.ReleaseUses {
			if use.Role == plir.ReleaseUseProduce && site.produce == "" {
				site.produce = use.BindingID
			} else {
				site.produce = ""
				break
			}
		}
		if replacement {
			prior := previous[op.ID]
			if prior.Kind != plir.OpRelease || prior.Source != op.Source ||
				len(prior.ReleaseUses) != 1 ||
				prior.ReleaseUses[0].Role != plir.ReleaseUseDrop {
				continue
			}
			site.drop = prior.ReleaseUses[0].BindingID
		}
		if site.produce != "" {
			out[op.ID] = site
		}
	}
	return out
}

func (f *canonicalReleaseFunction) globalOwnedImageStringSiteAtV12(
	stmt *frontend.LetStmt,
) (globalOwnedImageStringSiteV12, bool) {
	if f == nil || stmt == nil {
		return globalOwnedImageStringSiteV12{}, false
	}
	for _, site := range f.globalOwnedImageStringsV12 {
		if site.replacement || site.source != releaseSource(stmt.At) || site.root != stmt.Name {
			continue
		}
		literal, image := stmt.Value.(*frontend.StringLitExpr)
		if image && bytes.Equal(literal.Value, site.image) {
			return site, true
		}
	}
	return globalOwnedImageStringSiteV12{}, false
}

func (f *canonicalReleaseFunction) globalOwnedImageStringReplacementAtV12(
	stmt *frontend.AssignStmt,
) (globalOwnedImageStringSiteV12, bool) {
	if f == nil || stmt == nil {
		return globalOwnedImageStringSiteV12{}, false
	}
	target, direct := stmt.Target.(*frontend.IdentExpr)
	literal, image := stmt.Value.(*frontend.StringLitExpr)
	if !direct || !image {
		return globalOwnedImageStringSiteV12{}, false
	}
	for _, site := range f.globalOwnedImageStringsV12 {
		if site.replacement && site.source == releaseSource(stmt.At) &&
			site.root == target.Name && bytes.Equal(literal.Value, site.image) {
			return site, true
		}
	}
	return globalOwnedImageStringSiteV12{}, false
}

func (l *lowerer) emitGlobalOwnedImageStringLetV12(
	stmt *frontend.LetStmt,
) (bool, error) {
	site, proved := l.canonicalRelease.globalOwnedImageStringSiteAtV12(stmt)
	if !proved {
		return false, nil
	}
	f := l.canonicalRelease
	plans := f.produceBySource[site.source]
	if len(plans) != 1 || plans[0].BindingID != site.produce {
		return true, canonicalReleaseUnsupported(f.name, "global image String exact produce")
	}
	binding := f.bindings[site.produce]
	tokenLocal, tokenOK := f.tokenLocals[binding.tokenValueID]
	local, localOK := l.locals[site.root]
	descriptorID, descriptorErr := semantics.OwnedAllocationDescriptorIDV1("str")
	if descriptorErr != nil || !tokenOK || !localOK || local.TypeName != "str" ||
		local.SlotCount != 2 || binding.localName != site.root ||
		binding.local != local.Base || binding.slots != 2 || binding.composite ||
		binding.storage != canonicalReleaseStorageAllocation ||
		binding.binding.TypeName != "str" || binding.binding.DescriptorID != descriptorID ||
		len(binding.binding.Tokens) != 1 || len(binding.binding.DropFlags) != 0 {
		return true, canonicalReleaseUnsupported(f.name, "global image String exact storage")
	}
	literal := stmt.Value.(*frontend.StringLitExpr)
	l.emit(ir.IRInstr{Kind: ir.IRStrLit, Str: literal.Value, Pos: stmt.At})
	l.emit(ir.IRInstr{Kind: ir.IRStoreLocal, Local: local.Base + 1, Pos: stmt.At})
	l.emit(ir.IRInstr{Kind: ir.IRStoreLocal, Local: local.Base, Pos: stmt.At})
	l.emit(ir.IRInstr{Kind: ir.IRConstI32, Imm: 0, Pos: stmt.At})
	l.emit(ir.IRInstr{
		Kind: ir.IRStoreLocal, Local: tokenLocal, Pos: stmt.At,
		ReleaseProducePlan:    releasePlanIRRef(plans[0]),
		ReleaseLeafDescriptor: descriptorID,
		OwnerTokenLocal:       tokenLocal, HasOwnerToken: true,
	})
	delete(f.produceBySource, site.source)
	l.islandSliceOwnerTokens[site.root] = tokenLocal
	return true, nil
}

func (l *lowerer) emitGlobalOwnedImageStringReplacementV12(
	stmt *frontend.AssignStmt, target lvalueInfo,
) (bool, error) {
	site, proved := l.canonicalRelease.globalOwnedImageStringReplacementAtV12(stmt)
	if !proved {
		return false, nil
	}
	f := l.canonicalRelease
	source := site.source
	drops := f.dropBySource[source]
	produces := f.produceBySource[source]
	transfers := f.transferBySource[source]
	if target.Global || target.TypeName != "str" || target.SlotCount != 2 ||
		len(drops) != 1 || drops[0].BindingID != site.drop ||
		len(produces) != 1 || produces[0].BindingID != site.produce ||
		len(transfers) != 0 {
		return true, canonicalReleaseUnsupported(
			f.name, "global image String literal replacement plans",
		)
	}
	old := f.bindings[site.drop]
	next := f.bindings[site.produce]
	oldToken, oldTokenOK := f.tokenLocals[old.tokenValueID]
	nextToken, nextTokenOK := f.tokenLocals[next.tokenValueID]
	descriptorID, descriptorErr := semantics.OwnedAllocationDescriptorIDV1("str")
	if descriptorErr != nil || !oldTokenOK || !nextTokenOK ||
		old.binding.ID == next.binding.ID || old.binding.ValueID != next.binding.ValueID ||
		old.localName != site.root || next.localName != site.root ||
		old.local != target.Base || next.local != target.Base ||
		old.slots != 2 || next.slots != 2 || old.composite || next.composite ||
		old.storage != canonicalReleaseStorageAllocation ||
		next.storage != canonicalReleaseStorageAllocation ||
		old.binding.TypeName != "str" || next.binding.TypeName != "str" ||
		old.binding.DescriptorID != descriptorID || next.binding.DescriptorID != descriptorID ||
		len(old.binding.Tokens) != 1 || len(next.binding.Tokens) != 1 ||
		len(old.binding.DropFlags) != 0 || len(next.binding.DropFlags) != 0 {
		return true, canonicalReleaseUnsupported(
			f.name, "global image String literal replacement storage",
		)
	}
	literal := stmt.Value.(*frontend.StringLitExpr)
	l.emit(ir.IRInstr{Kind: ir.IRStrLit, Str: literal.Value, Pos: stmt.At})
	dropRef := releasePlanIRRef(drops[0])
	skip, guarded, err := l.beginGlobalOwnedImageStringReleaseV12(
		dropRef, oldToken, stmt.At,
	)
	if err != nil {
		return true, err
	}
	if !guarded {
		return true, canonicalReleaseUnsupported(
			f.name, "global image String literal replacement guard",
		)
	}
	l.emit(ir.IRInstr{Kind: ir.IRLoadLocal, Local: target.Base, Pos: stmt.At})
	l.emit(ir.IRInstr{Kind: ir.IRLoadLocal, Local: target.Base + 1, Pos: stmt.At})
	l.emit(ir.IRInstr{Kind: ir.IRStoreLocal, Local: l.ensureDiscardLocal(), Pos: stmt.At})
	l.emit(l.canonicalAllocationReleaseInstr(ir.IRDropOwned, dropRef, oldToken, stmt.At))
	l.emit(l.canonicalAllocationReleaseInstr(
		ir.IRReleaseAllocation, dropRef, oldToken, stmt.At,
	))
	l.endGlobalOwnedImageStringReleaseV12(skip, guarded, stmt.At)
	produceRef := releasePlanIRRef(produces[0])
	l.emit(ir.IRInstr{Kind: ir.IRConstI32, Imm: 0, Pos: stmt.At})
	l.emit(ir.IRInstr{
		Kind: ir.IRStoreLocal, Local: nextToken, Pos: stmt.At,
		ReleaseProducePlan:    produceRef,
		ReleaseLeafDescriptor: descriptorID,
		OwnerTokenLocal:       nextToken, HasOwnerToken: true,
	})
	l.emit(ir.IRInstr{Kind: ir.IRStoreLocal, Local: target.Base + 1, Pos: stmt.At})
	l.emit(ir.IRInstr{Kind: ir.IRStoreLocal, Local: target.Base, Pos: stmt.At})
	delete(f.dropBySource, source)
	delete(f.produceBySource, source)
	l.islandSliceOwnerTokens[site.root] = nextToken
	return true, nil
}

// The exact physical form preserves the image pointer and length and writes a
// literal zero to its owner-token local. No allocation or transfer can appear
// between the image materialization and the inactive-token produce.
func (f *canonicalReleaseFunction) globalOwnedImageStringProduceAtV12(
	fn ir.IRFunc, index int, binding canonicalReleaseBinding, ref ir.IRReleasePlanRefV1,
) bool {
	if f == nil || index < 4 || index >= len(fn.Instrs) || !fn.ExplicitMemoryRuntimeV2 {
		return false
	}
	site, found := f.globalOwnedImageStringsV12[ref.ActionID]
	descriptorID, err := semantics.OwnedAllocationDescriptorIDV1("str")
	tokenLocal, tokenOK := f.tokenLocals[binding.tokenValueID]
	if err != nil || !found || !tokenOK || site.produce != binding.binding.ID ||
		site.root != binding.localName || binding.binding.TypeName != "str" ||
		binding.binding.DescriptorID != descriptorID ||
		binding.storage != canonicalReleaseStorageAllocation ||
		binding.composite || binding.slots != 2 || len(binding.binding.Tokens) != 1 ||
		len(binding.binding.DropFlags) != 0 {
		return false
	}
	if site.replacement {
		return f.globalOwnedImageStringReplacementProduceAtV12(
			fn, index, binding, ref, site, descriptorID, tokenLocal,
		)
	}
	literal := fn.Instrs[index-4]
	highStore := fn.Instrs[index-3]
	lowStore := fn.Instrs[index-2]
	zero := fn.Instrs[index-1]
	produce := fn.Instrs[index]
	if !bytes.Equal(literal.Str, site.image) || !reflect.DeepEqual(literal, ir.IRInstr{
		Kind: ir.IRStrLit, Str: literal.Str, Pos: literal.Pos,
	}) || !reflect.DeepEqual(highStore, ir.IRInstr{
		Kind: ir.IRStoreLocal, Local: binding.local + 1, Pos: highStore.Pos,
	}) || !reflect.DeepEqual(lowStore, ir.IRInstr{
		Kind: ir.IRStoreLocal, Local: binding.local, Pos: lowStore.Pos,
	}) || !reflect.DeepEqual(zero, ir.IRInstr{
		Kind: ir.IRConstI32, Pos: zero.Pos,
	}) || !reflect.DeepEqual(produce, ir.IRInstr{
		Kind: ir.IRStoreLocal, Local: tokenLocal, Pos: produce.Pos,
		ReleaseProducePlan: ref, ReleaseLeafDescriptor: descriptorID,
		OwnerTokenLocal: tokenLocal, HasOwnerToken: true,
	}) {
		return false
	}
	for _, instr := range fn.Instrs[index-4 : index+1] {
		if releaseSource(instr.Pos) != site.source {
			return false
		}
	}
	return true
}

func (f *canonicalReleaseFunction) globalOwnedImageStringReplacementProduceAtV12(
	fn ir.IRFunc,
	index int,
	binding canonicalReleaseBinding,
	ref ir.IRReleasePlanRefV1,
	site globalOwnedImageStringSiteV12,
	descriptorID string,
	tokenLocal int,
) bool {
	if index < 10 || index+2 >= len(fn.Instrs) || site.drop == "" {
		return false
	}
	old, found := f.bindings[site.drop]
	oldToken, tokenOK := f.tokenLocals[old.tokenValueID]
	if !found || !tokenOK || old.localName != site.root || old.local != binding.local ||
		old.binding.ID == binding.binding.ID || old.binding.ValueID != binding.binding.ValueID ||
		old.binding.DescriptorID != descriptorID || old.storage != canonicalReleaseStorageAllocation ||
		old.composite || old.slots != 2 {
		return false
	}
	literal := fn.Instrs[index-10]
	loadToken := fn.Instrs[index-9]
	branch := fn.Instrs[index-8]
	loadPointer := fn.Instrs[index-7]
	loadLength := fn.Instrs[index-6]
	discard := fn.Instrs[index-5]
	drop := fn.Instrs[index-4]
	release := fn.Instrs[index-3]
	label := fn.Instrs[index-2]
	zero := fn.Instrs[index-1]
	produce := fn.Instrs[index]
	highStore := fn.Instrs[index+1]
	lowStore := fn.Instrs[index+2]
	dropPlan, planned := f.expected[drop.ReleasePlan.PlanID]
	if !planned || dropPlan.Role != plir.ReleaseUseDrop || dropPlan.BindingID != site.drop ||
		drop.ReleasePlan != releasePlanIRRef(dropPlan) || release.ReleasePlan != drop.ReleasePlan ||
		!bytes.Equal(literal.Str, site.image) || !reflect.DeepEqual(literal, ir.IRInstr{
		Kind: ir.IRStrLit, Str: literal.Str, Pos: literal.Pos,
	}) || !reflect.DeepEqual(loadToken, ir.IRInstr{
		Kind: ir.IRLoadLocal, Local: oldToken, Pos: loadToken.Pos,
	}) || branch.Kind != ir.IRJmpIfZero || !reflect.DeepEqual(loadPointer, ir.IRInstr{
		Kind: ir.IRLoadLocal, Local: binding.local, Pos: loadPointer.Pos,
	}) || !reflect.DeepEqual(loadLength, ir.IRInstr{
		Kind: ir.IRLoadLocal, Local: binding.local + 1, Pos: loadLength.Pos,
	}) || !reflect.DeepEqual(discard, ir.IRInstr{
		Kind: ir.IRStoreLocal, Local: discard.Local, Pos: discard.Pos,
	}) || drop.Kind != ir.IRDropOwned || !drop.HasOwnerToken ||
		drop.OwnerTokenLocal != oldToken || release.Kind != ir.IRReleaseAllocation ||
		!release.HasOwnerToken || release.OwnerTokenLocal != oldToken ||
		label.Kind != ir.IRLabel || label.Label != branch.Label ||
		!reflect.DeepEqual(zero, ir.IRInstr{Kind: ir.IRConstI32, Pos: zero.Pos}) ||
		!reflect.DeepEqual(produce, ir.IRInstr{
			Kind: ir.IRStoreLocal, Local: tokenLocal, Pos: produce.Pos,
			ReleaseProducePlan: ref, ReleaseLeafDescriptor: descriptorID,
			OwnerTokenLocal: tokenLocal, HasOwnerToken: true,
		}) || !reflect.DeepEqual(highStore, ir.IRInstr{
		Kind: ir.IRStoreLocal, Local: binding.local + 1, Pos: highStore.Pos,
	}) || !reflect.DeepEqual(lowStore, ir.IRInstr{
		Kind: ir.IRStoreLocal, Local: binding.local, Pos: lowStore.Pos,
	}) {
		return false
	}
	for _, instr := range fn.Instrs[index-10 : index+3] {
		if releaseSource(instr.Pos) != site.source {
			return false
		}
	}
	return true
}

func (l *lowerer) beginGlobalOwnedImageStringReleaseV12(
	ref ir.IRReleasePlanRefV1, tokenLocal int, pos frontend.Position,
) (int, bool, error) {
	if l == nil || l.canonicalRelease == nil {
		return 0, false, nil
	}
	f := l.canonicalRelease
	binding, found := f.bindings[ref.BindingID]
	if !found || !f.globalOwnedImageRootsV12[binding.localName] {
		return 0, false, nil
	}
	expected, tokenOK := f.tokenLocals[binding.tokenValueID]
	if binding.binding.TypeName != "str" || binding.storage != canonicalReleaseStorageAllocation ||
		binding.composite || !tokenOK || expected != tokenLocal {
		return 0, false, canonicalReleaseUnsupported(
			f.name, "global image String inactive release token",
		)
	}
	skip := l.newLabel()
	l.emit(ir.IRInstr{Kind: ir.IRLoadLocal, Local: tokenLocal, Pos: pos})
	l.emit(ir.IRInstr{Kind: ir.IRJmpIfZero, Label: skip, Pos: pos})
	return skip, true, nil
}

func (l *lowerer) endGlobalOwnedImageStringReleaseV12(
	skip int, guarded bool, pos frontend.Position,
) {
	if guarded {
		l.emit(ir.IRInstr{Kind: ir.IRLabel, Label: skip, Pos: pos})
	}
}

// Every terminal drop of an image-root generation has one physical token-zero
// branch around the complete drop/release pair. A nonzero successor token takes
// the ordinary pair. The zero image token reaches the matching label directly.
func (f *canonicalReleaseFunction) globalOwnedImageStringDropAtV12(
	fn ir.IRFunc, index int, binding canonicalReleaseBinding, ref ir.IRReleasePlanRefV1,
) bool {
	if f == nil || !f.globalOwnedImageRootsV12[binding.localName] ||
		binding.binding.TypeName != "str" || binding.storage != canonicalReleaseStorageAllocation ||
		binding.composite || index+2 >= len(fn.Instrs) {
		return false
	}
	token, tokenOK := f.tokenLocals[binding.tokenValueID]
	drop, release, label := fn.Instrs[index], fn.Instrs[index+1], fn.Instrs[index+2]
	if !tokenOK || drop.Kind != ir.IRDropOwned || drop.ReleasePlan != ref ||
		release.Kind != ir.IRReleaseAllocation || release.ReleasePlan != ref ||
		label.Kind != ir.IRLabel {
		return false
	}
	guardIndex := index - 3
	if !strings.HasPrefix(ref.ActionID, "cleanup:") {
		guardIndex = index - 5
	}
	if guardIndex < 0 {
		return false
	}
	load, branch := fn.Instrs[guardIndex], fn.Instrs[guardIndex+1]
	dropSource := releaseSource(drop.Pos)
	return reflect.DeepEqual(load, ir.IRInstr{
		Kind: ir.IRLoadLocal, Local: token, Pos: load.Pos,
	}) && reflect.DeepEqual(branch, ir.IRInstr{
		Kind: ir.IRJmpIfZero, Label: label.Label, Pos: branch.Pos,
	}) && reflect.DeepEqual(label, ir.IRInstr{
		Kind: ir.IRLabel, Label: label.Label, Pos: label.Pos,
	}) &&
		release.HasOwnerToken && release.OwnerTokenLocal == token &&
		drop.HasOwnerToken && drop.OwnerTokenLocal == token &&
		dropSource != "" && releaseSource(load.Pos) == dropSource &&
		releaseSource(branch.Pos) == dropSource &&
		releaseSource(release.Pos) == dropSource &&
		releaseSource(label.Pos) == dropSource
}
