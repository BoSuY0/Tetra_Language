package lower

import (
	"fmt"
	"strconv"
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
		switch guard.kind {
		case "", releasecontract.ReleaseGuardDropFlagSet:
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
		case releasecontract.ReleaseGuardEnumTagEq:
			if guard.valueLocal < 0 || guard.expectedOrdinal < 0 {
				return fmt.Errorf(
					"lower: release leaf %q has invalid enum guard",
					leaf.path,
				)
			}
			l.emit(ir.IRInstr{Kind: ir.IRLoadLocal, Local: guard.valueLocal, Pos: pos})
			l.emit(ir.IRInstr{Kind: ir.IRConstI32, Imm: guard.expectedOrdinal, Pos: pos})
			l.emit(ir.IRInstr{Kind: ir.IRCmpEqI32, Pos: pos})
		case releasecontract.ReleaseGuardOptionalPresent:
			if guard.valueLocal < 0 {
				return fmt.Errorf(
					"lower: release leaf %q has invalid optional guard",
					leaf.path,
				)
			}
			l.emit(ir.IRInstr{Kind: ir.IRLoadLocal, Local: guard.valueLocal, Pos: pos})
		default:
			return fmt.Errorf(
				"lower: release leaf %q has unsupported physical guard %q",
				leaf.path,
				guard.kind,
			)
		}
		l.emit(ir.IRInstr{Kind: ir.IRJmpIfZero, Label: skipLabel, Pos: pos})
	}
	return nil
}

type canonicalReleaseLeafGuard struct {
	kind            releasecontract.ReleaseGuardKind
	stateValueID    string
	stateLocal      int
	wordIndex       uint32
	bitIndex        uint8
	valueLocal      int
	expectedOrdinal int32
}

type canonicalReleaseLeaf struct {
	path         string
	descriptorID string
	local        int
	slots        int
	tokenValueID string
	tokenLocal   int
	storage      canonicalReleaseStorage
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
		path       string
		guard      releasecontract.ReleaseGuardV1
		valueLocal int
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
			guards = append(guards, scopedGuard{
				path: path, guard: guard, valueLocal: -1,
			})
		}
		leafStorage, leafSupported := canonicalReleaseStorageForDescriptor(descriptor)
		if descriptor.Action.Kind == releasecontract.ReleaseActionAllocation ||
			leafSupported && canonicalReleaseStorageIsRawV1(leafStorage) {
			leaf := canonicalReleaseLeaf{
				path:         path,
				descriptorID: descriptorID,
				local:        local,
				storage:      leafStorage,
				tokenLocal:   -1,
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
				leaf.slots = 2
				leaf.storage = canonicalReleaseStorageAllocation
				leaf.tokenValueID = token.TokenValueID
				leaf.tokenLocal = tokenLocal
				usedTokens[path] = struct{}{}
			} else {
				switch leafStorage {
				case canonicalReleaseStorageRawAllocator:
					leaf.slots = 2
				case canonicalReleaseStorageRawAllocation:
					leaf.slots = 5
				default:
					return fmt.Errorf("lower: release leaf %q has unsupported runtime action", path)
				}
			}
			for _, scoped := range guards {
				guard := scoped.guard
				if guard.Kind == releasecontract.ReleaseGuardEnumTagEq {
					if guard.ValuePath != "tag" || guard.ExpectedOrdinal == nil ||
						*guard.ExpectedOrdinal < 0 || guard.FlagID != "" ||
						scoped.valueLocal < 0 {
						return fmt.Errorf(
							"lower: release leaf %q has invalid enum guard",
							path,
						)
					}
					leaf.guards = append(leaf.guards, canonicalReleaseLeafGuard{
						kind:            guard.Kind,
						valueLocal:      scoped.valueLocal,
						expectedOrdinal: *guard.ExpectedOrdinal,
						stateLocal:      -1,
					})
					continue
				}
				if guard.Kind == releasecontract.ReleaseGuardOptionalPresent {
					if guard.ValuePath != "value" || guard.ExpectedOrdinal != nil ||
						guard.FlagID != "" || scoped.valueLocal < 0 {
						return fmt.Errorf(
							"lower: release leaf %q has invalid optional guard",
							path,
						)
					}
					leaf.guards = append(leaf.guards, canonicalReleaseLeafGuard{
						kind: guard.Kind, valueLocal: scoped.valueLocal, stateLocal: -1,
					})
					continue
				}
				if guard.Kind != releasecontract.ReleaseGuardDropFlagSet {
					return fmt.Errorf(
						"lower: release leaf %q has unsupported guard %q",
						path,
						guard.Kind,
					)
				}
				key := flagKey{path: scoped.path, id: guard.FlagID}
				flag, ok := flagsByKey[key]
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
					kind:         guard.Kind,
					stateValueID: flag.StateValueID,
					stateLocal:   stateLocal,
					wordIndex:    flag.WordIndex,
					bitIndex:     flag.BitIndex,
					valueLocal:   -1,
				})
				usedFlags[key] = struct{}{}
			}
			leaves = append(leaves, leaf)
			return nil
		}
		if descriptor.Layout.Kind == releasecontract.ReleaseLayoutEnum &&
			descriptor.Action.Kind == releasecontract.ReleaseActionChildren {
			if typeName == "raw.FreeResult" &&
				canonicalRawFreeResultDescriptorSupported(descriptor, descriptors) {
				child := descriptor.Children[0]
				childPath := releasecontract.AppendReleasePathSegmentV1(path, child.Path)
				childGuards := append([]scopedGuard(nil), guards...)
				for _, guard := range child.Guards {
					childGuards = append(childGuards, scopedGuard{
						path: childPath, guard: guard, valueLocal: local,
					})
				}
				return walk(
					child.DescriptorID,
					"raw.Allocation",
					local+1,
					childPath,
					childGuards,
				)
			}
		}
		if (descriptor.Layout.Kind == releasecontract.ReleaseLayoutEnum ||
			descriptor.Layout.Kind == releasecontract.ReleaseLayoutOptional) &&
			descriptor.Action.Kind == releasecontract.ReleaseActionChildren {
			info := types[typeName]
			if info == nil {
				return fmt.Errorf("lower: release type %q has no checked sum layout", typeName)
			}
			for _, child := range descriptor.Children {
				if child.Repeat != nil || child.TypeParamIndex != nil {
					return fmt.Errorf(
						"lower: release sum child %q has unsupported repeat/type parameter",
						child.Path,
					)
				}
				childType, childLocal, guardLocal, ok := checkedReleaseSumChild(
					info,
					descriptor.Layout.Kind,
					child.Path,
					local,
				)
				if !ok {
					return fmt.Errorf(
						"lower: release type %q has no sum child %q",
						typeName,
						child.Path,
					)
				}
				childPath := releasecontract.AppendReleasePathSegmentV1(path, child.Path)
				childGuards := append([]scopedGuard(nil), guards...)
				for _, guard := range child.Guards {
					childGuards = append(childGuards, scopedGuard{
						path: childPath, guard: guard, valueLocal: guardLocal,
					})
				}
				if err := walk(
					child.DescriptorID,
					childType,
					childLocal,
					childPath,
					childGuards,
				); err != nil {
					return err
				}
			}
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
					path: childPath, guard: guard, valueLocal: -1,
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

func checkedReleaseSumChild(
	info *semantics.TypeInfo,
	layout releasecontract.ReleaseLayoutKind,
	path string,
	local int,
) (string, int, int, bool) {
	if info == nil {
		return "", 0, 0, false
	}
	if layout == releasecontract.ReleaseLayoutOptional {
		if info.Kind != semantics.TypeOptional || path != "value" || info.SlotCount < 2 {
			return "", 0, 0, false
		}
		return info.ElemType, local, local + info.SlotCount - 1, true
	}
	if layout != releasecontract.ReleaseLayoutEnum || info.Kind != semantics.TypeEnum {
		return "", 0, 0, false
	}
	dot := strings.LastIndex(path, ".")
	if dot <= 0 || dot == len(path)-1 {
		return "", 0, 0, false
	}
	caseInfo, ok := info.CaseMap[path[:dot]]
	if !ok || len(caseInfo.PayloadTypes) != len(caseInfo.PayloadSlots) {
		return "", 0, 0, false
	}
	payload, err := strconv.Atoi(path[dot+1:])
	if err != nil || payload < 0 || payload >= len(caseInfo.PayloadTypes) {
		return "", 0, 0, false
	}
	childLocal := local + 1
	for _, slots := range caseInfo.PayloadSlots[:payload] {
		childLocal += slots
	}
	return caseInfo.PayloadTypes[payload], childLocal, local, true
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
