package model

import (
	"errors"
	"fmt"
	"regexp"
	"strings"
	"testing"

	"tetra_language/compiler/internal/releasecontract"
)

var actorSendableBoundaryModelPathV1 = regexp.MustCompile(
	`^\$(\.[A-Za-z_$][A-Za-z0-9_$]*|\[[0-9]+\])*$`,
)

func actorSendableBoundaryModelTypesV1() map[string]*TypeInfo {
	return map[string]*TypeInfo{
		"i32":  {Name: "i32", Kind: TypeI32, SlotCount: 1},
		"u8":   {Name: "u8", Kind: TypeU8, SlotCount: 1},
		"bool": {Name: "bool", Kind: TypeBool, SlotCount: 1},
		"ptr":  {Name: "ptr", Kind: TypePtr, SlotCount: 1},
	}
}

// The checker's own fixed-array, slice and String layouts: two header slots.
func actorSendableBoundaryHeaderFieldsV1() []FieldInfo {
	return []FieldInfo{
		{Name: "ptr", TypeName: "ptr", Offset: 0, SlotCount: 1},
		{Name: "len", TypeName: "i32", Offset: 1, SlotCount: 1},
	}
}

func actorSendableBoundaryArrayV1(name, elem string, n int) *TypeInfo {
	return &TypeInfo{
		Name: name, Kind: TypeArray, SlotCount: 2, ElemType: elem, ArrayLen: n,
		Fields: actorSendableBoundaryHeaderFieldsV1(),
	}
}

func actorSendableBoundaryStructV1(name string, fields ...FieldInfo) *TypeInfo {
	slots := 0
	for index := range fields {
		fields[index].Offset = slots
		slots += fields[index].SlotCount
	}
	return &TypeInfo{Name: name, Kind: TypeStruct, SlotCount: slots, Fields: fields}
}

func actorSendableBoundaryBuildV1(
	types map[string]*TypeInfo,
	typeName string,
) (ActorSendableRegistryV1, error) {
	return BuildActorSendableRegistryV1(
		types,
		[]ActorSendableRootV1{{Path: "$.state", TypeName: typeName}},
		releasecontract.ReleaseDescriptorPoolDigestPrefix+strings.Repeat("0", 64),
		nil,
	)
}

func actorSendableBoundaryProofV1(
	t *testing.T,
	types map[string]*TypeInfo,
	typeName string,
) ActorSendableRootProofV1 {
	t.Helper()
	registry, err := actorSendableBoundaryBuildV1(types, typeName)
	if err != nil {
		t.Fatalf("%s rejected: %v", typeName, err)
	}
	for _, row := range registry.Types {
		if row.TypeName != typeName {
			continue
		}
		proof, err := ValidateActorSendableRootV1(registry, row.TypeDigest, row.Slots*8)
		if err != nil {
			t.Fatalf("%s root proof: %v", typeName, err)
		}
		return proof
	}
	t.Fatalf("%s row is missing", typeName)
	return ActorSendableRootProofV1{}
}

func requireActorSendableBoundaryModelV1(
	t *testing.T,
	err error,
	wantPath, wantReason string,
) {
	t.Helper()
	var diagnostic *ActorSendableDiagnosticV1
	if !errors.As(err, &diagnostic) {
		t.Fatalf("error = %v, want an ActorSendableDiagnosticV1", err)
	}
	if diagnostic.Code != EActorSendableV1 || diagnostic.Path != wantPath ||
		!strings.Contains(diagnostic.Reason, wantReason) {
		t.Fatalf("diagnostic = %#v, want path %q reason %q", diagnostic, wantPath, wantReason)
	}
	if !actorSendableBoundaryModelPathV1.MatchString(diagnostic.Path) {
		t.Fatalf("diagnostic path %q is not canonical", diagnostic.Path)
	}
	if strings.Contains(diagnostic.Reason, "$") {
		t.Fatalf("diagnostic reason %q names a second path", diagnostic.Reason)
	}
	want := EActorSendableV1 + " at " + wantPath + ": " + diagnostic.Reason
	if err.Error() != want {
		t.Fatalf("diagnostic text = %q, want %q", err.Error(), want)
	}
}

// actorSendableBoundaryChainTypesV1 declares Chain<structs> -> ... -> Chain1
// -> i32, a root walk of depth structs+1.
func actorSendableBoundaryChainTypesV1(structs int) (map[string]*TypeInfo, string) {
	types := actorSendableBoundaryModelTypesV1()
	previous := "i32"
	for index := 1; index <= structs; index++ {
		name := fmt.Sprintf("Chain%d", index)
		field := "next"
		if index == 1 {
			field = "value"
		}
		types[name] = actorSendableBoundaryStructV1(
			name,
			FieldInfo{Name: field, TypeName: previous, SlotCount: 1},
		)
		previous = name
	}
	return types, previous
}

func TestActorSendableBoundaryV1DepthCap(t *testing.T) {
	types, root := actorSendableBoundaryChainTypesV1(ActorSendableMaxDepthV1 - 1)
	proof := actorSendableBoundaryProofV1(t, types, root)
	if proof.Depth != ActorSendableMaxDepthV1 {
		t.Fatalf("depth-cap proof = %#v", proof)
	}

	types, root = actorSendableBoundaryChainTypesV1(ActorSendableMaxDepthV1)
	_, err := actorSendableBoundaryBuildV1(types, root)
	requireActorSendableBoundaryModelV1(
		t,
		err,
		"$.state"+strings.Repeat(".next", ActorSendableMaxDepthV1-1)+".value",
		"descriptor depth cap exceeded",
	)
}

func TestActorSendableBoundaryV1ItemCap(t *testing.T) {
	t.Run("flat array", func(t *testing.T) {
		types := actorSendableBoundaryModelTypesV1()
		types["[4095]i32"] = actorSendableBoundaryArrayV1("[4095]i32", "i32", 4095)
		types["[4096]i32"] = actorSendableBoundaryArrayV1("[4096]i32", "i32", 4096)
		if proof := actorSendableBoundaryProofV1(t, types, "[4095]i32"); proof.Items !=
			ActorSendableMaxItemsV1 {
			t.Fatalf("item-cap array proof = %#v", proof)
		}
		_, err := actorSendableBoundaryBuildV1(types, "[4096]i32")
		requireActorSendableBoundaryModelV1(
			t, err, "$.state.item[4095]", "descriptor item cap exceeded",
		)
	})

	t.Run("repeat-expanded nested array", func(t *testing.T) {
		types := actorSendableBoundaryModelTypesV1()
		types["[64]i32"] = actorSendableBoundaryArrayV1("[64]i32", "i32", 64)
		types["[63][64]i32"] = actorSendableBoundaryArrayV1("[63][64]i32", "[64]i32", 63)
		types["[63]i32"] = actorSendableBoundaryArrayV1("[63]i32", "i32", 63)
		types["[64][63]i32"] = actorSendableBoundaryArrayV1("[64][63]i32", "[63]i32", 64)
		// 1 + 63 * (1 + 64) = 4096 visited items.
		if proof := actorSendableBoundaryProofV1(t, types, "[63][64]i32"); proof.Items !=
			ActorSendableMaxItemsV1 || proof.Depth != 3 {
			t.Fatalf("nested item-cap proof = %#v", proof)
		}
		// 1 + 64 * (1 + 63) = 4097 visited items.
		_, err := actorSendableBoundaryBuildV1(types, "[64][63]i32")
		requireActorSendableBoundaryModelV1(
			t, err, "$.state.item[63].item[62]", "descriptor item cap exceeded",
		)
	})

	t.Run("struct fields", func(t *testing.T) {
		types := actorSendableBoundaryModelTypesV1()
		leaves := make([]FieldInfo, 64)
		for index := range leaves {
			leaves[index] = FieldInfo{
				Name: fmt.Sprintf("f%d", index), TypeName: "i32", SlotCount: 1,
			}
		}
		types["Leaf64"] = actorSendableBoundaryStructV1("Leaf64", leaves...)
		groups := make([]FieldInfo, 63)
		for index := range groups {
			groups[index] = FieldInfo{
				Name: fmt.Sprintf("a%d", index), TypeName: "Leaf64", SlotCount: 64,
			}
		}
		// 1 + 63 * (1 + 64) = 4096 visited items.
		types["AtCap"] = actorSendableBoundaryStructV1(
			"AtCap", append([]FieldInfo(nil), groups...)...,
		)
		if proof := actorSendableBoundaryProofV1(t, types, "AtCap"); proof.Items !=
			ActorSendableMaxItemsV1 {
			t.Fatalf("item-cap struct proof = %#v", proof)
		}
		types["Over"] = actorSendableBoundaryStructV1(
			"Over",
			append(
				append([]FieldInfo(nil), groups...),
				FieldInfo{Name: "extra", TypeName: "i32", SlotCount: 1},
			)...,
		)
		_, err := actorSendableBoundaryBuildV1(types, "Over")
		requireActorSendableBoundaryModelV1(
			t, err, "$.state.extra", "descriptor item cap exceeded",
		)
	})
}

func TestActorSendableBoundaryV1EncodedByteCap(t *testing.T) {
	types := actorSendableBoundaryModelTypesV1()
	types["str"] = &TypeInfo{
		Name: "str", Kind: TypeStr, SlotCount: 2, ElemType: "u8",
		Fields: actorSendableBoundaryHeaderFieldsV1(),
	}
	// The widest value under the item cap: 4,095 two-slot Strings encode
	// 65,520 static bytes, so the item cap binds before the byte cap.
	texts := make([]FieldInfo, ActorSendableMaxItemsV1-1)
	for index := range texts {
		texts[index] = FieldInfo{
			Name: fmt.Sprintf("s%d", index), TypeName: "str", SlotCount: 2,
		}
	}
	types["Texts"] = actorSendableBoundaryStructV1("Texts", texts...)
	proof := actorSendableBoundaryProofV1(t, types, "Texts")
	if proof.Items != ActorSendableMaxItemsV1 || proof.EncodedBytes != 65_520 ||
		proof.LocalTransfer != ActorSendableTransferMoveV1 {
		t.Fatalf("widest item-cap proof = %#v", proof)
	}

	// The builder charges eight bytes per slot, so 8,192 slots sit exactly
	// on the cap and 8,193 slots are the first rejected width.
	wide := func(name string, slots int) {
		types[name] = &TypeInfo{
			Name: name, Kind: TypeStruct, SlotCount: slots,
			Fields: []FieldInfo{{Name: "head", TypeName: "i32", SlotCount: 1}},
		}
	}
	wide("AtCap", ActorSendableMaxEncodedBytesV1/8)
	wide("Over", ActorSendableMaxEncodedBytesV1/8+1)
	if proof := actorSendableBoundaryProofV1(t, types, "AtCap"); proof.EncodedBytes !=
		ActorSendableMaxEncodedBytesV1 {
		t.Fatalf("encoded-byte cap proof = %#v", proof)
	}
	_, err := actorSendableBoundaryBuildV1(types, "Over")
	requireActorSendableBoundaryModelV1(t, err, "$.state", "encoded byte cap exceeded")
}

func TestActorSendableBoundaryV1Cycles(t *testing.T) {
	tests := []struct {
		name  string
		types func(map[string]*TypeInfo)
		path  string
	}{
		{name: "direct", path: "$.state.next", types: func(types map[string]*TypeInfo) {
			types["Root"] = actorSendableBoundaryStructV1(
				"Root", FieldInfo{Name: "next", TypeName: "Root", SlotCount: 1},
			)
		}},
		{name: "through optional", path: "$.state.next.some", types: func(
			types map[string]*TypeInfo,
		) {
			types["Root"] = actorSendableBoundaryStructV1(
				"Root", FieldInfo{Name: "next", TypeName: "Root?", SlotCount: 2},
			)
			types["Root?"] = &TypeInfo{
				Name: "Root?", Kind: TypeOptional, SlotCount: 2, ElemType: "Root",
			}
		}},
		{name: "through enum", path: "$.state.child.$case1.payload0", types: func(
			types map[string]*TypeInfo,
		) {
			types["Root"] = actorSendableBoundaryStructV1(
				"Root", FieldInfo{Name: "child", TypeName: "Branch", SlotCount: 2},
			)
			types["Branch"] = &TypeInfo{
				Name: "Branch", Kind: TypeEnum, SlotCount: 2,
				EnumCases: []EnumCaseInfo{
					{Name: "leaf", Ordinal: 0},
					{
						Name: "node", Ordinal: 1, PayloadTypes: []string{"Root"},
						PayloadSlots: []int{1},
					},
				},
			}
		}},
		{name: "through slice", path: "$.state.kids.item", types: func(
			types map[string]*TypeInfo,
		) {
			types["Root"] = actorSendableBoundaryStructV1(
				"Root", FieldInfo{Name: "kids", TypeName: "[]Root", SlotCount: 2},
			)
			types["[]Root"] = &TypeInfo{
				Name: "[]Root", Kind: TypeSlice, SlotCount: 2, ElemType: "Root",
				Fields: actorSendableBoundaryHeaderFieldsV1(),
			}
		}},
		{name: "through array", path: "$.state.cells.item[0]", types: func(
			types map[string]*TypeInfo,
		) {
			types["Root"] = actorSendableBoundaryStructV1(
				"Root", FieldInfo{Name: "cells", TypeName: "[2]Root", SlotCount: 2},
			)
			types["[2]Root"] = actorSendableBoundaryArrayV1("[2]Root", "Root", 2)
		}},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			types := actorSendableBoundaryModelTypesV1()
			test.types(types)
			_, err := actorSendableBoundaryBuildV1(types, "Root")
			requireActorSendableBoundaryModelV1(
				t, err, test.path, "cyclic type descriptor for Root",
			)
		})
	}
}

func TestActorSendableBoundaryV1MissingNestedDescriptor(t *testing.T) {
	types := actorSendableBoundaryModelTypesV1()
	types["Holder"] = actorSendableBoundaryStructV1(
		"Holder", FieldInfo{Name: "ghost", TypeName: "Ghost", SlotCount: 1},
	)
	_, err := actorSendableBoundaryBuildV1(types, "Holder")
	requireActorSendableBoundaryModelV1(
		t, err, "$.state.ghost", "semantic type descriptor is missing",
	)
	_, err = actorSendableBoundaryBuildV1(types, "Nope")
	requireActorSendableBoundaryModelV1(t, err, "$.state", "semantic type descriptor is missing")
}

func TestActorSendableBoundaryV1ForbiddenKinds(t *testing.T) {
	opaque := func(name string, slots int, affine bool) *TypeInfo {
		return &TypeInfo{
			Name: name, Kind: TypeOpaque, SlotCount: slots, RuntimeOwned: true,
			Opaque: true, CompilerOwned: true, Affine: affine,
		}
	}
	forbidden := map[string]*TypeInfo{
		"ptr":                   {Name: "ptr", Kind: TypePtr, SlotCount: 1},
		"ref":                   {Name: "ref", Kind: TypePtr, SlotCount: 1},
		"Task<TaskError>":       opaque("Task<TaskError>", 2, true),
		"TaskScope":             opaque("TaskScope", 2, true),
		"ActorRef<Message>":     opaque("ActorRef<Message>", 2, false),
		"Instant":               opaque("Instant", 1, false),
		"actor":                 {Name: "actor", Kind: TypeActor, SlotCount: 1},
		"cap.io":                {Name: "cap.io", Kind: TypeCap, SlotCount: 1},
		"Owned":                 {Name: "Owned", Kind: TypeStruct, SlotCount: 1},
		"secret.i32":            {Name: "secret.i32", Kind: TypeI32, SlotCount: 1, Opaque: true},
		"raw.Allocation":        opaque("raw.Allocation", 5, true),
		"fn() -> i32 (closure)": nil,
	}
	forbidden["Owned"].RuntimeOwned = true
	forbidden["Owned"].Fields = []FieldInfo{{Name: "value", TypeName: "i32", SlotCount: 1}}
	reasons := map[string]string{
		"Owned":                 "forbidden Actor state ownership for Owned",
		"secret.i32":            "forbidden Actor state ownership for secret.i32",
		"fn() -> i32 (closure)": "semantic type descriptor is missing",
	}
	wrappers := []struct {
		name   string
		suffix string
		wrap   func(types map[string]*TypeInfo, inner string) string
	}{
		{name: "field", suffix: "", wrap: func(_ map[string]*TypeInfo, inner string) string {
			return inner
		}},
		{name: "optional", suffix: ".some", wrap: func(
			types map[string]*TypeInfo,
			inner string,
		) string {
			name := inner + "?"
			types[name] = &TypeInfo{Name: name, Kind: TypeOptional, SlotCount: 3, ElemType: inner}
			return name
		}},
		{name: "array", suffix: ".item[0]", wrap: func(
			types map[string]*TypeInfo,
			inner string,
		) string {
			name := "[2]" + inner
			types[name] = actorSendableBoundaryArrayV1(name, inner, 2)
			return name
		}},
		{name: "enum payload", suffix: ".$case0.payload0", wrap: func(
			types map[string]*TypeInfo,
			inner string,
		) string {
			types["Carrier"] = &TypeInfo{
				Name: "Carrier", Kind: TypeEnum, SlotCount: 6,
				EnumCases: []EnumCaseInfo{{
					Name: "held", PayloadTypes: []string{inner}, PayloadSlots: []int{5},
				}},
			}
			return "Carrier"
		}},
	}
	for name, info := range forbidden {
		reason := reasons[name]
		if reason == "" {
			reason = "forbidden Actor state type " + name
		}
		for _, wrapper := range wrappers {
			t.Run(name+"/"+wrapper.name, func(t *testing.T) {
				types := actorSendableBoundaryModelTypesV1()
				if info != nil {
					types[name] = info
				}
				held := wrapper.wrap(types, name)
				types["Holder"] = actorSendableBoundaryStructV1(
					"Holder", FieldInfo{Name: "held", TypeName: held, SlotCount: 1},
				)
				_, err := actorSendableBoundaryBuildV1(types, "Holder")
				requireActorSendableBoundaryModelV1(
					t, err, "$.state.held"+wrapper.suffix, reason,
				)
			})
		}
	}
}

func TestActorSendableBoundaryV1CanonicalPath(t *testing.T) {
	for _, test := range []struct{ root, nested, want string }{
		{root: "state", nested: "$", want: "$.state"},
		{root: "$.state", nested: "", want: "$.state"},
		{root: "$.state", nested: "$.item[3]", want: "$.state.item[3]"},
		{root: " $.state ", nested: "$[0].next", want: "$.state[0].next"},
	} {
		if got := prefixActorSendablePathV1(test.root, test.nested); got != test.want {
			t.Fatalf("prefix(%q, %q) = %q, want %q", test.root, test.nested, got, test.want)
		}
	}
	// A root path without the "$." prefix is canonicalized before the walk.
	types := actorSendableBoundaryModelTypesV1()
	types["Holder"] = actorSendableBoundaryStructV1(
		"Holder", FieldInfo{Name: "raw", TypeName: "ptr", SlotCount: 1},
	)
	_, err := BuildActorSendableRegistryV1(
		types,
		[]ActorSendableRootV1{{Path: "state", TypeName: "Holder"}},
		releasecontract.ReleaseDescriptorPoolDigestPrefix+strings.Repeat("0", 64),
		nil,
	)
	requireActorSendableBoundaryModelV1(t, err, "$.state.raw", "forbidden Actor state type ptr")
}
