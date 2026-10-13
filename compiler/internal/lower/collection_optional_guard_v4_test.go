package lower

import (
	"testing"

	"tetra_language/compiler/internal/frontend"
	"tetra_language/compiler/internal/ir"
	"tetra_language/compiler/internal/module"
	"tetra_language/compiler/internal/releasecontract"
	"tetra_language/compiler/internal/semantics"
)

func collectionOptionalGuardFixtureV4(t *testing.T) (
	*canonicalReleaseFunction, canonicalReleaseBinding, *semantics.CollectionElementLayoutV1,
) {
	t.Helper()
	file, err := frontend.ParseFile([]byte(`func main() -> Int uses alloc, mem:
    let o: []u8? = none
    return 0
`), "collection-guard.tetra")
	if err != nil {
		t.Fatal(err)
	}
	checked, err := semantics.CheckWorldOpt(&module.World{
		EntryModule: file.Module, Files: []*frontend.FileAST{file},
		ByModule: map[string]*frontend.FileAST{file.Module: file},
	}, semantics.CheckOptions{
		RequireMain: true, CanonicalAggregateReleaseV1: true, ExplicitMemoryRuntimeV2: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	f := &canonicalReleaseFunction{
		name: "main", types: checked.Types, sourceCheckedProgramV1: checked,
		descriptors: map[string]releasecontract.ReleaseDescriptorV1{},
	}
	for _, descriptor := range checked.ReleaseDescriptors {
		f.descriptors[descriptor.ID] = descriptor
	}
	layout := &semantics.CollectionElementLayoutV1{
		ValueBytes: 24, Alignment: 8, Stride: 48, ValueSlotOffsets: []uint32{0, 8, 16},
		OwnedLeaves: []semantics.CollectionOwnedLeafLayoutV1{{
			Path: "value", TypeName: "[]u8", ValueOffset: 0, TokenOffset: 32, LiveOffset: 40,
		}},
		OptionalV4: &semantics.CollectionOptionalElementLayoutV4{
			ElementType: "[]u8?", ValueBytes: 24, Stride: 48, TagOffset: 16, FilledOffset: 24,
			Leaves: []semantics.CollectionOptionalLeafV4{{
				Path: "value", TypeName: "[]u8", ValueOffset: 0, TokenOffset: 32, LiveOffset: 40,
				TagOffset: 16, PresentValue: 1,
			}},
		},
	}
	id, err := semantics.CollectionOptionalReleaseDescriptorV4(layout, f.types, f.descriptors)
	if err != nil {
		t.Fatal(err)
	}
	leafID, err := semantics.OwnedAllocationDescriptorIDV1("[]u8")
	if err != nil {
		t.Fatal(err)
	}
	binding := canonicalReleaseBinding{
		binding: releasecontract.ReleaseBindingV1{
			ID: "binding:optional", ValueID: "local:o", TypeName: "[]u8?", DescriptorID: id,
		},
		localName: "o", local: 10, slots: 3, composite: true,
		leaves: []canonicalReleaseLeaf{{
			path: "value", descriptorID: leafID, local: 10, slots: 2, tokenLocal: 20,
			storage: canonicalReleaseStorageAllocation,
			guards: []canonicalReleaseLeafGuard{{
				kind: releasecontract.ReleaseGuardOptionalPresent, valueLocal: 12,
			}},
		}},
	}
	return f, binding, layout
}

func TestCollectionOptionalPhysicalGuardBindingV4(t *testing.T) {
	for _, mutation := range []string{
		"unchanged", "tag_local", "leaf_local", "token", "path", "descriptor", "drop_flag",
		"guard_kind", "missing_guard", "other_type",
	} {
		t.Run(mutation, func(t *testing.T) {
			proof, binding, layout := collectionOptionalGuardFixtureV4(t)
			switch mutation {
			case "tag_local":
				binding.leaves[0].guards[0].valueLocal--
			case "leaf_local":
				binding.leaves[0].local++
			case "token":
				binding.leaves[0].tokenLocal = -1
			case "path":
				binding.leaves[0].path = "other"
			case "descriptor":
				binding.binding.DescriptorID = binding.leaves[0].descriptorID
			case "drop_flag":
				binding.binding.DropFlags = []releasecontract.ReleaseDropFlagBindingV1{{}}
			case "guard_kind":
				binding.leaves[0].guards[0].kind = releasecontract.ReleaseGuardEnumTagEq
			case "missing_guard":
				binding.leaves[0].guards = nil
			case "other_type":
				binding.binding.TypeName = "[]u16?"
			}
			if valid := proof.collectionOptionalBindingV4(binding, layout); valid !=
				(mutation == "unchanged") {
				t.Fatalf("physical guard proof = %v", valid)
			}
		})
	}
}

func TestCollectionOptionalPutTagBeforePayloadV4(t *testing.T) {
	for _, mutation := range []string{
		"unchanged", "tag", "staged_tag", "branch", "label", "payload", "absent_zero",
	} {
		t.Run(mutation, func(t *testing.T) {
			_, binding, _ := collectionOptionalGuardFixtureV4(t)
			fn := ir.IRFunc{Instrs: []ir.IRInstr{
				{Kind: ir.IRConstI32}, {Kind: ir.IRStoreLocal, Local: 30},
				{Kind: ir.IRConstI32}, {Kind: ir.IRStoreLocal, Local: 31},
				{Kind: ir.IRLoadLocal, Local: 12}, {Kind: ir.IRStoreLocal, Local: 32},
				{Kind: ir.IRLoadLocal, Local: 32}, {Kind: ir.IRJmpIfZero, Label: 1},
				{Kind: ir.IRLoadLocal, Local: 10}, {Kind: ir.IRStoreLocal, Local: 30},
				{Kind: ir.IRLoadLocal, Local: 11}, {Kind: ir.IRStoreLocal, Local: 31},
				{Kind: ir.IRLabel, Label: 1},
				{Kind: ir.IRCollectionPutV1, CollectionValueLocals: []int{30, 31, 32}},
			}}
			switch mutation {
			case "tag":
				fn.Instrs[4].Local = 11
			case "staged_tag":
				fn.Instrs[6].Local = 31
			case "branch":
				fn.Instrs[7].Kind = ir.IRJmp
			case "label":
				fn.Instrs[12].Label++
			case "payload":
				fn.Instrs[8].Local = 15
			case "absent_zero":
				fn.Instrs[0].Imm = 1
			}
			if valid := collectionOptionalPutInputsV4(fn, 13, binding); valid !=
				(mutation == "unchanged") {
				t.Fatalf("tag-first put proof = %v", valid)
			}
		})
	}
}
