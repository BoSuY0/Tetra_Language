package semantics

import (
	"testing"

	"tetra_language/compiler/internal/releasecontract"
	"tetra_language/compiler/internal/releasederive"
)

func TestCollectionOptionalDescriptorGuardV4(t *testing.T) {
	for _, mutation := range []string{
		"unchanged", "tag", "leaf_tag", "present", "token", "stride", "value",
		"descriptor_guard", "descriptor_path", "missing_descriptor",
	} {
		t.Run(mutation, func(t *testing.T) {
			types := baseTypes()
			info, err := ensureTypeInfo("[]u8?", types)
			if err != nil || !admitCollectionOptionalElementV4(info, types, true) {
				t.Fatalf("optional layout was not selected: %v", err)
			}
			tree, err := semanticAggregateOwnershipTreeV1(info.Name, types, map[string]bool{}, true)
			if err != nil {
				t.Fatal(err)
			}
			proof, err := releasederive.DeriveReleaseDescriptorV1(tree)
			if err != nil {
				t.Fatal(err)
			}
			descriptors := map[string]releasecontract.ReleaseDescriptorV1{}
			for _, descriptor := range proof.Pool.Descriptors {
				descriptors[descriptor.ID] = descriptor
			}
			layout := info.CollectionValue
			guarded := layout.OptionalV4
			switch mutation {
			case "tag":
				guarded.TagOffset = 0
			case "leaf_tag":
				guarded.Leaves[0].TagOffset = 0
			case "present":
				guarded.Leaves[0].PresentValue = 0
			case "token":
				layout.OwnedLeaves[0].TokenOffset += 8
			case "stride":
				layout.Stride += 8
			case "value":
				layout.ValueSlotOffsets[2] = 0
			case "descriptor_guard":
				d := descriptors[proof.Root.DescriptorID]
				d.Children[0].Guards[0].ValuePath = "tag"
				descriptors[d.ID] = d
			case "descriptor_path":
				d := descriptors[proof.Root.DescriptorID]
				d.Children[0].Path = "other"
				descriptors[d.ID] = d
			case "missing_descriptor":
				delete(descriptors, proof.Root.DescriptorID)
			}
			_, err = CollectionOptionalReleaseDescriptorV4(layout, types, descriptors)
			if (err == nil) != (mutation == "unchanged") {
				t.Fatalf("guard validation = %v", err)
			}
		})
	}
}

func TestCollectionOptionalExplicitAdmissionV4(t *testing.T) {
	for _, explicit := range []bool{false, true} {
		types := baseTypes()
		info, err := ensureTypeInfo("[]u8?", types)
		if err != nil {
			t.Fatal(err)
		}
		admitted := isSupportedCollectionElemTypeV4(info, types, true, explicit)
		if admitted != explicit {
			t.Fatalf("explicit=%v admitted=%v", explicit, admitted)
		}
		if !explicit && info.CollectionValue != nil {
			t.Fatal("default optional acquired a collection layout")
		}
	}
}
