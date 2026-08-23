package semantics

import (
	"strings"
	"testing"

	"tetra_language/compiler/internal/releasecontract"
	semanticsmodel "tetra_language/compiler/internal/semantics/model"
)

func TestActorStateSendableMoveRowsBindGeneratedDirectReleaseDescriptorV1(
	t *testing.T,
) {
	types := baseTypes()
	types["Envelope"] = &TypeInfo{
		Name: "Envelope", Kind: TypeStruct, SlotCount: 2,
		Fields: []FieldInfo{{
			Name: "payload", TypeName: "str", Offset: 0, SlotCount: 2,
		}},
	}
	roots := []semanticsmodel.ActorSendableRootV1{{
		Path: "$.envelope", TypeName: "Envelope",
	}}
	basePool, err := releasecontract.FinalizeReleaseDescriptorPoolV1(nil)
	if err != nil {
		t.Fatal(err)
	}
	provisional, err := semanticsmodel.BuildActorSendableRegistryV1(
		types,
		roots,
		basePool.Digest,
		nil,
	)
	if err != nil {
		t.Fatal(err)
	}
	releaseRoots, descriptors, err :=
		deriveSemanticActorSendableReleaseDescriptorsV1(provisional)
	if err != nil {
		t.Fatal(err)
	}
	pool, err := releasecontract.FinalizeReleaseDescriptorPoolV1(descriptors)
	if err != nil {
		t.Fatal(err)
	}
	registry, err := semanticsmodel.BuildActorSendableRegistryV1(
		types,
		roots,
		pool.Digest,
		releaseRoots,
	)
	if err != nil {
		t.Fatal(err)
	}
	if err := semanticsmodel.ValidateActorSendableRegistryWithPoolV1(
		registry,
		pool,
	); err != nil {
		t.Fatal(err)
	}
	if len(releaseRoots) != 2 || len(pool.Descriptors) != 2 {
		t.Fatalf("Actor Sendable release roots = %#v, pool = %#v", releaseRoots, pool)
	}
	for _, row := range registry.Types {
		if row.LocalTransfer != semanticsmodel.ActorSendableTransferMoveV1 ||
			row.ReleaseDescriptorID != releaseRoots[row.TypeName] {
			t.Fatalf("Actor Sendable MOVE row = %#v", row)
		}
	}
	for _, descriptor := range pool.Descriptors {
		if descriptor.Action.RuntimeActionID !=
			semanticsmodel.ActorSendableDirectDropActionV1 ||
			!descriptor.EarlyReleaseSafe {
			t.Fatalf("Actor Sendable direct drop descriptor = %#v", descriptor)
		}
	}
	stale := semanticsmodel.CloneActorSendableRegistryV1(registry)
	stale.Types[0].ReleaseDescriptorID = releasecontract.ReleaseDescriptorDigestPrefix +
		strings.Repeat("f", 64)
	stale.Types[0], err = semanticsmodel.FinalizeActorSendableTypeDescriptorV1(
		stale.Types[0],
	)
	if err != nil {
		t.Fatal(err)
	}
	stale.Digest, err = semanticsmodel.ActorSendableRegistryDigestV1(stale)
	if err != nil {
		t.Fatal(err)
	}
	if err := semanticsmodel.ValidateActorSendableRegistryWithPoolV1(
		stale,
		pool,
	); err == nil {
		t.Fatal("a stale Actor Sendable release root was accepted")
	}
}

func TestActorStateSendableOwnedSliceAcceptsWideSendableElementV1(t *testing.T) {
	types := baseTypes()
	types["Triple"] = &TypeInfo{
		Name: "Triple", Kind: TypeStruct, SlotCount: 3,
		Fields: []FieldInfo{
			{Name: "first", TypeName: "i32", Offset: 0, SlotCount: 1},
			{Name: "second", TypeName: "i32", Offset: 1, SlotCount: 1},
			{Name: "third", TypeName: "i32", Offset: 2, SlotCount: 1},
		},
	}
	types["[]Triple"] = makeSliceTypeInfo("[]Triple", "Triple")
	pool, err := releasecontract.FinalizeReleaseDescriptorPoolV1(nil)
	if err != nil {
		t.Fatal(err)
	}
	registry, err := semanticsmodel.BuildActorSendableRegistryV1(
		types,
		[]semanticsmodel.ActorSendableRootV1{{
			Path: "$.values", TypeName: "[]Triple",
		}},
		pool.Digest,
		nil,
	)
	if err != nil {
		t.Fatal(err)
	}
	for _, row := range registry.Types {
		if row.TypeName != "[]Triple" {
			continue
		}
		if row.LocalTransfer != semanticsmodel.ActorSendableTransferMoveV1 ||
			len(row.Fields) != 1 || row.Fields[0].Slots != 3 {
			t.Fatalf("wide owned-slice Sendable row = %#v", row)
		}
		return
	}
	t.Fatal("wide owned-slice Sendable row is missing")
}
