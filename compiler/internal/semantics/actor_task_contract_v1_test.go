package semantics

import (
	"testing"

	"tetra_language/compiler/internal/semantics/model"
)

func TestActorStateDescriptorV1BindsArbitraryTypedShapeAndSlotLayout(t *testing.T) {
	types := baseTypes()
	types["pkg.Pair"] = &TypeInfo{
		Name: "pkg.Pair", Kind: TypeStruct, SlotCount: 2,
		Fields: []FieldInfo{
			{Name: "left", TypeName: "i32", Offset: 0, SlotCount: 1},
			{Name: "right", TypeName: "bool", Offset: 1, SlotCount: 1},
		},
	}
	fields := map[string]ActorStateField{
		"pair": {
			Name: "pair", Slot: 0, Slots: 2, TypeName: "pkg.Pair", Mutable: true,
		},
		"generation": {
			Name: "generation", Slot: 2, Slots: 1, TypeName: "u32", Const: true,
		},
	}
	descriptor, err := buildActorStateDescriptorV1("pkg.Worker", fields, types)
	if err != nil {
		t.Fatalf("buildActorStateDescriptorV1: %v", err)
	}
	if descriptor.Schema != model.ActorStateDescriptorSchemaV1 ||
		descriptor.Slots != 3 || len(descriptor.Fields) != 2 ||
		descriptor.Fields[0].Slots != 2 || descriptor.Fields[0].TypeDigest == "" {
		t.Fatalf("typed state descriptor = %#v", descriptor)
	}
	if err := model.ValidateActorStateDescriptorV1(descriptor); err != nil {
		t.Fatalf("ValidateActorStateDescriptorV1: %v", err)
	}

	changedTypes := baseTypes()
	changedTypes["pkg.Pair"] = &TypeInfo{
		Name: "pkg.Pair", Kind: TypeStruct, SlotCount: 2,
		Fields: []FieldInfo{
			{Name: "left", TypeName: "bool", Offset: 0, SlotCount: 1},
			{Name: "right", TypeName: "i32", Offset: 1, SlotCount: 1},
		},
	}
	changed, err := buildActorStateDescriptorV1("pkg.Worker", fields, changedTypes)
	if err != nil {
		t.Fatalf("build changed descriptor: %v", err)
	}
	if changed.Digest == descriptor.Digest ||
		changed.Fields[0].TypeDigest == descriptor.Fields[0].TypeDigest {
		t.Fatalf("same-width nested type mutation did not change typed identity")
	}

	tampered := descriptor
	tampered.Fields = append([]ActorStateDescriptorFieldV1(nil), descriptor.Fields...)
	tampered.Fields[1].Slot = 1
	if err := model.ValidateActorStateDescriptorV1(tampered); err == nil {
		t.Fatalf("overlapping/noncanonical state layout was accepted")
	}
}
