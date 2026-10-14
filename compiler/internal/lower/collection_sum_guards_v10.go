package lower

import (
	"tetra_language/compiler/internal/frontend"
	"tetra_language/compiler/internal/ir"
	"tetra_language/compiler/internal/releasecontract"
	"tetra_language/compiler/internal/semantics/model"
)

func collectionIRGuardChainV10(
	guards []model.CollectionElementGuardV10,
) []ir.CollectionElementGuardV10 {
	var result []ir.CollectionElementGuardV10
	for _, guard := range guards {
		result = append(result, ir.CollectionElementGuardV10{
			Kind: guard.Kind, Offset: guard.Offset, Expected: guard.Expected,
		})
	}
	return result
}

func collectionSumIRGuardsV10(
	source *model.CollectionEnumElementV7, target *ir.CollectionEnumElementV7,
) {
	for i, leaf := range source.Leaves {
		target.Leaves[i].GuardsV10 = collectionIRGuardChainV10(leaf.GuardsV10)
	}
	for _, value := range source.ValuesV10 {
		target.ValuesV10 = append(target.ValuesV10, ir.CollectionGuardedValueV10{
			Offset: value.Offset, Guards: collectionIRGuardChainV10(value.Guards),
		})
	}
	for _, tag := range source.TagsV10 {
		target.TagsV10 = append(target.TagsV10, ir.CollectionGuardedTagV10{
			Kind: tag.Kind, Offset: tag.Offset, CaseCount: tag.CaseCount,
			Guards: collectionIRGuardChainV10(tag.Guards),
		})
	}
}

func collectionSumBindingGuardsV10(
	base int, actual []canonicalReleaseLeafGuard, physical model.CollectionEnumLeafV7,
) bool {
	guards := physical.GuardsV10
	if len(guards) == 0 {
		guards = []model.CollectionElementGuardV10{{
			Kind: string(releasecontract.ReleaseGuardEnumTagEq), Expected: physical.Ordinal,
		}}
	}
	if len(actual) != len(guards) {
		return false
	}
	for i, guard := range guards {
		if string(actual[i].kind) != guard.Kind || actual[i].valueLocal != base+int(guard.Offset/8) ||
			guard.Kind == string(releasecontract.ReleaseGuardEnumTagEq) &&
				actual[i].expectedOrdinal != guard.Expected {
			return false
		}
	}
	return true
}

func (l *lowerer) stageCollectionSumValuesV10(
	pos frontend.Position, source int, destination []int, layout *model.CollectionEnumElementV7,
) {
	for _, value := range layout.ValuesV10 {
		if value.Offset == 0 {
			continue
		}
		next := l.newLabel()
		for _, guard := range value.Guards {
			l.emit(ir.IRInstr{Kind: ir.IRLoadLocal, Local: source + int(guard.Offset/8), Pos: pos})
			l.emit(ir.IRInstr{Kind: ir.IRConstI32, Imm: guard.Expected, Pos: pos})
			l.emit(ir.IRInstr{Kind: ir.IRCmpEqI32, Pos: pos})
			l.emit(ir.IRInstr{Kind: ir.IRJmpIfZero, Label: next, Pos: pos})
		}
		slot := int(value.Offset / 8)
		l.emit(ir.IRInstr{Kind: ir.IRLoadLocal, Local: source + slot, Pos: pos})
		l.emit(ir.IRInstr{Kind: ir.IRStoreLocal, Local: destination[slot], Pos: pos})
		l.emit(ir.IRInstr{Kind: ir.IRLabel, Label: next, Pos: pos})
	}
}
