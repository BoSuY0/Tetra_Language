package lower

import (
	"fmt"
	"strings"

	"tetra_language/compiler/internal/frontend"
	"tetra_language/compiler/internal/ir"
	"tetra_language/compiler/internal/releasecontract"
	"tetra_language/compiler/internal/semantics"
)

func (l *lowerer) emitCanonicalReleaseLeafGuards(
	leaf canonicalReleaseLeaf,
	skipLabel int,
	pos frontend.Position,
) error {
	if l == nil || skipLabel < 0 {
		return fmt.Errorf("lower: invalid guarded release emission context")
	}
	for _, guard := range leaf.guards {
		if guard.stateLocal < 0 || guard.bitIndex >= 64 {
			return fmt.Errorf(
				"lower: release leaf %q has invalid physical guard",
				leaf.path,
			)
		}
		l.emit(ir.IRInstr{Kind: ir.IRLoadLocal, Local: guard.stateLocal, Pos: pos})
		l.emit(ir.IRInstr{
			Kind: ir.IRTestBitI64,
			Imm:  int32(guard.bitIndex),
			Pos:  pos,
		})
		l.emit(ir.IRInstr{Kind: ir.IRJmpIfZero, Label: skipLabel, Pos: pos})
	}
	return nil
}

type canonicalReleaseLeafGuard struct {
	stateValueID string
	stateLocal   int
	wordIndex    uint32
	bitIndex     uint8
}

type canonicalReleaseLeaf struct {
	path         string
	descriptorID string
	local        int
	slots        int
	tokenValueID string
	tokenLocal   int
	guards       []canonicalReleaseLeafGuard
}

func resolveCanonicalStructReleaseLeaves(
	binding releasecontract.ReleaseBindingV1,
	rootLocal int,
	types map[string]*semantics.TypeInfo,
	descriptors map[string]releasecontract.ReleaseDescriptorV1,
	tokenLocals map[string]int,
	dropStateLocals map[string]int,
) ([]canonicalReleaseLeaf, error) {
	tokensByPath := make(map[string]releasecontract.ReleaseTokenBindingV1)
	for _, token := range binding.Tokens {
		if _, duplicate := tokensByPath[token.LeafPath]; duplicate {
			return nil, fmt.Errorf(
				"lower: release binding %q has duplicate leaf token path %q",
				binding.ID,
				token.LeafPath,
			)
		}
		tokensByPath[token.LeafPath] = token
	}
	type flagKey struct {
		path string
		id   string
	}
	flagsByKey := make(map[flagKey]releasecontract.ReleaseDropFlagBindingV1)
	for _, flag := range binding.DropFlags {
		key := flagKey{path: flag.ValuePath, id: flag.FlagID}
		if _, duplicate := flagsByKey[key]; duplicate {
			return nil, fmt.Errorf(
				"lower: release binding %q has duplicate drop flag %q/%q",
				binding.ID,
				flag.ValuePath,
				flag.FlagID,
			)
		}
		flagsByKey[key] = flag
	}
	usedTokens := map[string]struct{}{}
	usedFlags := map[flagKey]struct{}{}
	leaves := []canonicalReleaseLeaf{}
	activeDescriptors := map[string]bool{}
	type scopedGuard struct {
		path  string
		guard releasecontract.ReleaseGuardV1
	}
	var walk func(string, string, int, string, []scopedGuard) error
	walk = func(
		descriptorID string,
		typeName string,
		local int,
		path string,
		inherited []scopedGuard,
	) error {
		descriptor, ok := descriptors[descriptorID]
		if !ok {
			return fmt.Errorf("lower: unknown release descriptor %q", descriptorID)
		}
		if activeDescriptors[descriptorID] {
			return fmt.Errorf("lower: cyclic release descriptor %q", descriptorID)
		}
		activeDescriptors[descriptorID] = true
		defer delete(activeDescriptors, descriptorID)
		guards := append([]scopedGuard(nil), inherited...)
		for _, guard := range descriptor.Guards {
			guards = append(guards, scopedGuard{path: path, guard: guard})
		}
		if descriptor.Action.Kind == releasecontract.ReleaseActionAllocation {
			token, ok := tokensByPath[path]
			if !ok {
				return fmt.Errorf("lower: release leaf %q has no authority token", path)
			}
			tokenLocal, ok := tokenLocals[token.TokenValueID]
			if !ok {
				return fmt.Errorf(
					"lower: release leaf %q token %q has no physical local",
					path,
					token.TokenValueID,
				)
			}
			leaf := canonicalReleaseLeaf{
				path:         path,
				descriptorID: descriptorID,
				local:        local,
				slots:        2,
				tokenValueID: token.TokenValueID,
				tokenLocal:   tokenLocal,
			}
			for _, scoped := range guards {
				guard := scoped.guard
				if guard.Kind != releasecontract.ReleaseGuardDropFlagSet {
					return fmt.Errorf(
						"lower: release leaf %q has unsupported guard %q",
						path,
						guard.Kind,
					)
				}
				key := flagKey{path: scoped.path, id: guard.FlagID}
				flag, ok := flagsByKey[key]
				if ok && flag.Mode == releasecontract.ReleaseDropFlagAlwaysSet &&
					!strings.HasPrefix(binding.BirthID, "entry:param:") {
					// The straight-line local claim owns every leaf. Its whole
					// cleanup is terminal, so no mutable state word is required.
					usedFlags[key] = struct{}{}
					continue
				}
				if !ok || flag.Mode != releasecontract.ReleaseDropFlagBitset {
					return fmt.Errorf(
						"lower: release leaf %q guard %q has no bitset binding",
						path,
						guard.FlagID,
					)
				}
				stateLocal, ok := dropStateLocals[flag.StateValueID]
				if !ok {
					return fmt.Errorf(
						"lower: release leaf %q state %q has no physical local",
						path,
						flag.StateValueID,
					)
				}
				leaf.guards = append(leaf.guards, canonicalReleaseLeafGuard{
					stateValueID: flag.StateValueID,
					stateLocal:   stateLocal,
					wordIndex:    flag.WordIndex,
					bitIndex:     flag.BitIndex,
				})
				usedFlags[key] = struct{}{}
			}
			usedTokens[path] = struct{}{}
			leaves = append(leaves, leaf)
			return nil
		}
		if descriptor.Layout.Kind != releasecontract.ReleaseLayoutStruct ||
			descriptor.Action.Kind != releasecontract.ReleaseActionChildren {
			return fmt.Errorf(
				"lower: release descriptor %q layout %q is not a supported struct",
				descriptorID,
				descriptor.Layout.Kind,
			)
		}
		info := types[typeName]
		if info == nil || info.Kind != semantics.TypeStruct {
			return fmt.Errorf("lower: release type %q has no checked struct layout", typeName)
		}
		for _, child := range descriptor.Children {
			if child.Repeat != nil || child.TypeParamIndex != nil {
				return fmt.Errorf(
					"lower: release struct child %q has unsupported repeat/type parameter",
					child.Path,
				)
			}
			field, ok := checkedReleaseField(info, child.Path)
			if !ok {
				return fmt.Errorf(
					"lower: release type %q has no field %q",
					typeName,
					child.Path,
				)
			}
			childPath := releasecontract.AppendReleasePathSegmentV1(path, child.Path)
			childGuards := append([]scopedGuard(nil), guards...)
			for _, guard := range child.Guards {
				childGuards = append(childGuards, scopedGuard{
					path:  childPath,
					guard: guard,
				})
			}
			if err := walk(
				child.DescriptorID,
				field.TypeName,
				local+field.Offset,
				childPath,
				childGuards,
			); err != nil {
				return err
			}
		}
		return nil
	}
	if err := walk(binding.DescriptorID, binding.TypeName, rootLocal, "", nil); err != nil {
		return nil, err
	}
	if len(usedTokens) != len(tokensByPath) || len(usedFlags) != len(flagsByKey) {
		return nil, fmt.Errorf(
			"lower: release binding %q has unconsumed leaf metadata",
			binding.ID,
		)
	}
	return leaves, nil
}

func checkedReleaseField(
	info *semantics.TypeInfo,
	name string,
) (semantics.FieldInfo, bool) {
	if info == nil {
		return semantics.FieldInfo{}, false
	}
	for _, field := range info.Fields {
		if field.Name == name {
			return field, true
		}
	}
	return semantics.FieldInfo{}, false
}
