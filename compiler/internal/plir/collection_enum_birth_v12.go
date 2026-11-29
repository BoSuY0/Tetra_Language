package plir

import (
	"fmt"
	"sort"
	"strconv"
	"strings"

	"tetra_language/compiler/internal/frontend"
	"tetra_language/compiler/internal/releasecontract"
	"tetra_language/compiler/internal/semantics"
)

func (b *builder) collectionEnumActiveLeavesV12(
	stmt *frontend.LetStmt,
	info *semantics.TypeInfo,
	fact *CollectionEnumBirthV8,
) (map[string]bool, bool) {
	if stmt == nil || info == nil || info.CollectionValue == nil ||
		info.CollectionValue.EnumV7 == nil || fact == nil {
		return nil, false
	}
	nested := false
	for _, leaf := range info.CollectionValue.EnumV7.Leaves {
		nested = nested || len(leaf.GuardsV10) > 1
	}
	if !nested {
		return nil, false
	}
	paths, exact := semantics.HeapEnumActiveLeafPathsV12(
		b.fn.Decl, info.Name, stmt.Value, b.types, b.fn.Module, b.fn.Imports,
	)
	if !exact {
		b.setReleaseError("plir: nested enum collection birth lacks an exact constructor proof")
		return nil, true
	}
	copy := append([]string{}, paths...)
	fact.ActiveLeavesV12 = &copy
	active := make(map[string]bool, len(paths))
	for _, path := range paths {
		if active[path] {
			b.setReleaseError("plir: nested enum collection birth repeats active leaf %s", path)
			return nil, true
		}
		active[path] = true
	}
	return active, true
}

func verifyCollectionEnumNestedBirthV12(
	fn Function,
	op Operation,
	root releasecontract.ReleaseBindingV1,
	sources map[string]releasecontract.ReleaseBindingV1,
	descriptors map[string]releasecontract.ReleaseDescriptorV1,
) error {
	if op.CollectionEnumBirthV8 == nil || op.CollectionEnumBirthV8.ActiveLeavesV12 == nil {
		return fmt.Errorf("nested enum birth lacks its active-leaf fact")
	}
	ordinal, err := strconv.Atoi(strings.TrimPrefix(op.Note, collectionEnumBirthNoteV7))
	if err != nil || ordinal < 0 || ordinal > 63 {
		return fmt.Errorf("nested enum birth has an invalid root case")
	}
	paths := *op.CollectionEnumBirthV8.ActiveLeavesV12
	if !sort.StringsAreSorted(paths) {
		return fmt.Errorf("nested enum birth active leaves are not canonical")
	}
	active := map[string]bool{}
	for _, path := range paths {
		if path == "" || active[path] {
			return fmt.Errorf("nested enum birth has an invalid active leaf")
		}
		active[path] = true
	}
	if len(active) != len(sources) {
		return fmt.Errorf("nested enum birth active leaves differ from its sources")
	}
	for path := range sources {
		if !active[path] {
			return fmt.Errorf("nested enum birth source is not statically active")
		}
	}
	if err := verifyCollectionEnumSourceBoundPathsV12(fn, op, sources); err != nil {
		return err
	}
	leaves := map[string]bool{}
	var walk func(string, string, int32) error
	walk = func(id, path string, rootCase int32) error {
		current, found := descriptors[id]
		if !found {
			return fmt.Errorf("nested enum birth descriptor is missing")
		}
		if current.Action.Kind == releasecontract.ReleaseActionChildren {
			for _, child := range current.Children {
				guarded := rootCase
				for _, condition := range child.Guards {
					switch condition.Kind {
					case releasecontract.ReleaseGuardEnumTagEq:
						if condition.ExpectedOrdinal == nil {
							return fmt.Errorf("nested enum birth enum guard lacks an ordinal")
						}
						if guarded < 0 {
							guarded = *condition.ExpectedOrdinal
						}
					case releasecontract.ReleaseGuardOptionalPresent:
						if guarded < 0 {
							return fmt.Errorf("nested enum birth lacks its root enum guard")
						}
					default:
						return fmt.Errorf("nested enum birth has an unsupported guard")
					}
				}
				name := child.Path
				if path != "" {
					name = path + "." + name
				}
				if err := walk(child.DescriptorID, name, guarded); err != nil {
					return err
				}
			}
			return nil
		}
		if current.Action.Kind != releasecontract.ReleaseActionAllocation || rootCase < 0 {
			return fmt.Errorf("nested enum birth leaf lacks guarded allocation authority")
		}
		if leaves[path] {
			return fmt.Errorf("nested enum birth repeats a descriptor leaf")
		}
		leaves[path] = true
		source, selected := sources[path]
		shouldBeActive := active[path]
		if shouldBeActive && rootCase != int32(ordinal) {
			return fmt.Errorf("nested enum birth activates a leaf outside its root case")
		}
		if selected != shouldBeActive || selected && source.DescriptorID != id {
			return fmt.Errorf("nested enum birth payload differs from its active leaves")
		}
		delete(active, path)
		return nil
	}
	if err := walk(root.DescriptorID, "", -1); err != nil {
		return err
	}
	if len(active) != 0 || len(leaves) != len(root.Tokens) {
		return fmt.Errorf("nested enum birth omits a guarded leaf")
	}
	for _, token := range root.Tokens {
		if !leaves[strings.ReplaceAll(token.LeafPath, "/", ".")] {
			return fmt.Errorf("nested enum birth token has no guarded leaf")
		}
	}
	return nil
}
