package lower

import (
	"fmt"
	"strings"

	"tetra_language/compiler/internal/callabi"
	"tetra_language/compiler/internal/frontend"
	"tetra_language/compiler/internal/ir"
	"tetra_language/compiler/internal/semantics"
)

// emitAliasedAggregateReturnTokensV12 is a narrow predecessor hook. The
// semantic proof authenticates one owner plus proved shared immutable aliases.
// Lowering then requires every aliased ABI lane to resolve to that owner's
// exact token local before it emits the repeated physical token value.
func (l *lowerer) emitAliasedAggregateReturnTokensV12(
	expr frontend.Expr,
	pos frontend.Position,
) (bool, error) {
	if l == nil || l.physicalOwnerTokenABI == nil || l.canonicalRelease == nil ||
		l.canonicalRelease.sourceCheckedProgramV1 == nil || expr == nil {
		return false, nil
	}
	checked, sig, found := l.aliasedAggregateReturnFunctionV12()
	if !found {
		return false, nil
	}
	proof, applicable, err := semantics.ProveAliasedAggregateReturnV12(
		checked,
		sig,
		expr,
		l.types,
	)
	if !applicable {
		return false, nil
	}
	if err != nil {
		return true, fmt.Errorf("%s: %w", frontend.FormatPos(pos), err)
	}
	paths := make([]string, 0, len(proof.Leaves))
	for _, slot := range l.physicalOwnerTokenABI.contract.ResultSlots {
		if slot.Kind == callabi.LinuxX64SlotResultTokenV2 && slot.Token != nil {
			paths = append(paths, strings.ReplaceAll(slot.Token.LeafPath, "/", "."))
		}
	}
	if err := aliasedAggregateReturnPathsV12(proof, paths); err != nil {
		return true, fmt.Errorf("%s: %w", frontend.FormatPos(pos), err)
	}
	leafByPath := make(map[string]semantics.AliasedAggregateReturnLeafV12, len(proof.Leaves))
	for _, leaf := range proof.Leaves {
		leafByPath[leaf.Path] = leaf
	}
	localByPath := make(map[string]int, len(paths))
	sourceByLocal := make(map[int]string)
	for _, path := range paths {
		leaf := leafByPath[path]
		local, resolved := l.aggregateLeafOwnerTokenV1(expr, path)
		if !resolved {
			return true, fmt.Errorf(
				"%s: aliased aggregate return V12: missing physical token for leaf %q",
				frontend.FormatPos(pos),
				path,
			)
		}
		source := aliasedAggregateReturnLowerSourceKeyV12(leaf.Source)
		if prior, exists := sourceByLocal[local]; exists && prior != source {
			return true, fmt.Errorf(
				"%s: aliased aggregate return V12: distinct sources share a physical token local",
				frontend.FormatPos(pos),
			)
		}
		sourceByLocal[local] = source
		localByPath[path] = local
	}
	for _, group := range proof.Groups {
		ownerLocal, exists := localByPath[group.OwnerPath]
		if !exists {
			return true, fmt.Errorf(
				"%s: aliased aggregate return V12: direct owner token is missing",
				frontend.FormatPos(pos),
			)
		}
		for _, path := range group.LeafPaths {
			local := localByPath[path]
			leaf := leafByPath[path]
			aliasKind := leaf.Kind == semantics.AliasedAggregateReturnEmptyViewV12 ||
				leaf.Kind == semantics.AliasedAggregateReturnNonemptyViewV12 ||
				leaf.Kind == semantics.AliasedAggregateReturnSharedImmutableV12
			if local != ownerLocal &&
				(!aliasKind || !l.aliasedAggregateReturnTokenCopyV12(local, ownerLocal)) {
				return true, fmt.Errorf(
					"%s: aliased aggregate return V12: alias token is not copied from its direct owner",
					frontend.FormatPos(pos),
				)
			}
		}
	}
	for _, path := range paths {
		l.emit(ir.IRInstr{Kind: ir.IRLoadLocal, Local: localByPath[path], Pos: pos})
	}
	return true, nil
}

func (l *lowerer) aliasedAggregateReturnTokenCopyV12(local, owner int) bool {
	active := make(map[int]bool)
	for local != owner {
		if active[local] {
			return false
		}
		active[local] = true
		source, copied := l.aliasedAggregateReturnLastTokenWriteV12(local)
		if !copied {
			return false
		}
		local = source
	}
	return true
}

func (l *lowerer) aliasedAggregateReturnLastTokenWriteV12(local int) (int, bool) {
	for index := len(l.instrs) - 1; index >= 0; index-- {
		instr := l.instrs[index]
		if instr.Kind != ir.IRStoreLocal || instr.Local != local {
			continue
		}
		if index == 0 || l.instrs[index-1].Kind != ir.IRLoadLocal {
			return 0, false
		}
		return l.instrs[index-1].Local, true
	}
	return 0, false
}

func (l *lowerer) aliasedAggregateReturnFunctionV12() (
	semantics.CheckedFunc,
	semantics.FuncSig,
	bool,
) {
	source := l.canonicalRelease.sourceCheckedProgramV1
	for _, checked := range source.Funcs {
		if checked.Name != l.canonicalRelease.name {
			continue
		}
		sig, found := source.FuncSigs[checked.Name]
		return checked, sig, found
	}
	return semantics.CheckedFunc{}, semantics.FuncSig{}, false
}

func aliasedAggregateReturnPathsV12(
	proof semantics.AliasedAggregateReturnProofV12,
	paths []string,
) error {
	if len(paths) != len(proof.Leaves) {
		return fmt.Errorf("aliased aggregate return V12: physical result leaf set changed")
	}
	seen := make(map[string]bool, len(paths))
	for _, path := range paths {
		if seen[path] {
			return fmt.Errorf("aliased aggregate return V12: duplicate physical result leaf %q", path)
		}
		seen[path] = true
	}
	for _, leaf := range proof.Leaves {
		if !seen[leaf.Path] {
			return fmt.Errorf(
				"aliased aggregate return V12: physical result leaf %q is missing",
				leaf.Path,
			)
		}
	}
	return nil
}

func aliasedAggregateReturnLowerSourceKeyV12(source semantics.ResourceProvenance) string {
	return fmt.Sprintf("%d:%s", source.ParamIndex, strings.ReplaceAll(source.ParamPath, "/", "."))
}
