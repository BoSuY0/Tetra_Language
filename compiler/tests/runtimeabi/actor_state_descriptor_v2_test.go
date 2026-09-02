package runtimeabi_test

import (
	"bytes"
	"crypto/sha256"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"tetra_language/compiler/internal/releasecontract"
	"tetra_language/compiler/internal/releasederive"
	"tetra_language/compiler/internal/runtimeabi"
)

func TestActorStateDescriptorV2GeneratedSendableRegistryIsCanonicalAndPoolBound(t *testing.T) {
	sliceRelease := actorSendableReleaseForTest(t, "[]i32")
	islandRelease := actorSendableReleaseForTest(t, "island")
	pool, err := releasecontract.FinalizeReleaseDescriptorPoolV1(append(
		append(
			[]releasecontract.ReleaseDescriptorV1(nil),
			sliceRelease.Pool.Descriptors...,
		),
		islandRelease.Pool.Descriptors...,
	))
	if err != nil {
		t.Fatal(err)
	}
	scalar := actorSendableScalarForTest(t, "i32")
	pair, err := runtimeabi.FinalizeActorSendableTypeDescriptorV1(
		runtimeabi.ActorSendableTypeDescriptorV1{
			TypeName: "Pair", TypeDigest: actorSendableDigestForTest("Pair"),
			Kind: runtimeabi.ActorSendableKindStructV1, Slots: 2,
			LocalTransfer: runtimeabi.ActorSendableTransferCopyV1,
			WireCopy:      true, RemoteCopySafe: true,
			Fields: []runtimeabi.ActorSendableFieldV1{
				{Name: "left", TypeDigest: scalar.TypeDigest, OffsetSlots: 0, Slots: 1},
				{Name: "right", TypeDigest: scalar.TypeDigest, OffsetSlots: 1, Slots: 1},
			},
		},
	)
	if err != nil {
		t.Fatal(err)
	}
	slice, err := runtimeabi.FinalizeActorSendableTypeDescriptorV1(
		runtimeabi.ActorSendableTypeDescriptorV1{
			TypeName: "[]i32", TypeDigest: actorSendableDigestForTest("[]i32"),
			Kind: runtimeabi.ActorSendableKindSliceV1, Slots: 2,
			LocalTransfer: runtimeabi.ActorSendableTransferMoveV1,
			WireCopy:      true, RemoteCopySafe: true,
			ReleaseDescriptorID: sliceRelease.Root.DescriptorID,
			Fields: []runtimeabi.ActorSendableFieldV1{{
				Name: "item", TypeDigest: scalar.TypeDigest, OffsetSlots: 0, Slots: 1,
			}},
		},
	)
	if err != nil {
		t.Fatal(err)
	}
	island, err := runtimeabi.FinalizeActorSendableTypeDescriptorV1(
		runtimeabi.ActorSendableTypeDescriptorV1{
			TypeName: "island", TypeDigest: actorSendableDigestForTest("island"),
			Kind: runtimeabi.ActorSendableKindIslandV1, Slots: 1,
			LocalTransfer:       runtimeabi.ActorSendableTransferMoveV1,
			ReleaseDescriptorID: islandRelease.Root.DescriptorID,
		},
	)
	if err != nil {
		t.Fatal(err)
	}
	registry, err := runtimeabi.FinalizeActorSendableRegistryV1(
		[]runtimeabi.ActorSendableTypeDescriptorV1{pair, scalar, slice, island},
		pool.Digest,
	)
	if err != nil {
		t.Fatal(err)
	}
	if err := runtimeabi.ValidateActorSendableRegistryWithPoolV1(registry, pool); err != nil {
		t.Fatal(err)
	}
	proof, err := runtimeabi.ValidateActorSendableRootV1(registry, pair.TypeDigest, 16)
	if err != nil {
		t.Fatal(err)
	}
	if proof.Depth != 2 || proof.Items != 3 || proof.EncodedBytes != 16 ||
		proof.LocalTransfer != runtimeabi.ActorSendableTransferCopyV1 || !proof.RemoteCopySafe {
		t.Fatalf("Sendable root proof = %#v", proof)
	}
	sliceProof, err := runtimeabi.ValidateActorSendableRootV1(
		registry,
		slice.TypeDigest,
		16,
	)
	if err != nil {
		t.Fatal(err)
	}
	if sliceProof.LocalTransfer != runtimeabi.ActorSendableTransferMoveV1 ||
		!sliceProof.RemoteCopySafe {
		t.Fatalf("slice Sendable root proof = %#v", sliceProof)
	}
	islandProof, err := runtimeabi.ValidateActorSendableRootV1(
		registry,
		island.TypeDigest,
		8,
	)
	if err != nil {
		t.Fatal(err)
	}
	if islandProof.LocalTransfer != runtimeabi.ActorSendableTransferMoveV1 ||
		islandProof.RemoteCopySafe {
		t.Fatalf("island Sendable root proof = %#v", islandProof)
	}
	path := filepath.Join(
		"..", "..", "..", "docs", "contracts", "actors",
		"generated-sendable-registry.v1.json",
	)
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(raw, runtimeabi.ActorSendableRegistryContractJSONV1()) {
		t.Fatal("generated SendableV1 registry contract is stale")
	}
}

func TestActorStateDescriptorV2RejectsCapsMissingCycleAndStaleDigests(t *testing.T) {
	pool, err := releasecontract.FinalizeReleaseDescriptorPoolV1(nil)
	if err != nil {
		t.Fatal(err)
	}
	scalar := actorSendableScalarForTest(t, "i32")
	registry, err := runtimeabi.FinalizeActorSendableRegistryV1(
		[]runtimeabi.ActorSendableTypeDescriptorV1{scalar},
		pool.Digest,
	)
	if err != nil {
		t.Fatal(err)
	}
	wrongAggregate, err := runtimeabi.FinalizeActorSendableTypeDescriptorV1(
		runtimeabi.ActorSendableTypeDescriptorV1{
			TypeName: "ScalarPair", TypeDigest: actorSendableDigestForTest("ScalarPair"),
			Kind: runtimeabi.ActorSendableKindStructV1, Slots: 2,
			LocalTransfer: runtimeabi.ActorSendableTransferMoveV1,
			WireCopy:      true, RemoteCopySafe: true,
			Fields: []runtimeabi.ActorSendableFieldV1{
				{Name: "left", TypeDigest: scalar.TypeDigest, OffsetSlots: 0, Slots: 1},
				{Name: "right", TypeDigest: scalar.TypeDigest, OffsetSlots: 1, Slots: 1},
			},
		},
	)
	if err != nil {
		t.Fatal(err)
	}
	assertActorSendableError(t, func() error {
		_, err := runtimeabi.FinalizeActorSendableRegistryV1(
			[]runtimeabi.ActorSendableTypeDescriptorV1{scalar, wrongAggregate},
			pool.Digest,
		)
		return err
	}, "$", "scalar-only aggregate transfer")

	unknownRelease, err := runtimeabi.FinalizeActorSendableTypeDescriptorV1(
		runtimeabi.ActorSendableTypeDescriptorV1{
			TypeName: "[]i32", TypeDigest: actorSendableDigestForTest("[]i32"),
			Kind: runtimeabi.ActorSendableKindSliceV1, Slots: 2,
			LocalTransfer: runtimeabi.ActorSendableTransferMoveV1,
			WireCopy:      true, RemoteCopySafe: true,
			ReleaseDescriptorID: releasecontract.ReleaseDescriptorDigestPrefix +
				strings.Repeat("a", 64),
			Fields: []runtimeabi.ActorSendableFieldV1{{
				Name: "item", TypeDigest: scalar.TypeDigest, OffsetSlots: 0, Slots: 1,
			}},
		},
	)
	if err != nil {
		t.Fatal(err)
	}
	unknownReleaseRegistry, err := runtimeabi.FinalizeActorSendableRegistryV1(
		[]runtimeabi.ActorSendableTypeDescriptorV1{scalar, unknownRelease},
		pool.Digest,
	)
	if err != nil {
		t.Fatal(err)
	}
	assertActorSendableError(t, func() error {
		return runtimeabi.ValidateActorSendableRegistryWithPoolV1(
			unknownReleaseRegistry,
			pool,
		)
	}, "$", "missing release descriptor")

	assertActorSendableError(t, func() error {
		_, err := runtimeabi.ValidateActorSendableRootV1(
			registry,
			scalar.TypeDigest,
			runtimeabi.ActorSendableMaxEncodedBytesV1+1,
		)
		return err
	}, "$", "encoded byte cap")

	array, err := runtimeabi.FinalizeActorSendableTypeDescriptorV1(
		runtimeabi.ActorSendableTypeDescriptorV1{
			TypeName: "Huge", TypeDigest: actorSendableDigestForTest("Huge"),
			Kind: runtimeabi.ActorSendableKindArrayV1, Slots: 1,
			LocalTransfer: runtimeabi.ActorSendableTransferCopyV1,
			WireCopy:      true, RemoteCopySafe: true,
			Fields: []runtimeabi.ActorSendableFieldV1{{
				Name: "item", TypeDigest: scalar.TypeDigest, OffsetSlots: 0, Slots: 1,
				Repeat: runtimeabi.ActorSendableMaxItemsV1 + 1,
			}},
		},
	)
	if err != nil {
		t.Fatal(err)
	}
	itemRegistry, err := runtimeabi.FinalizeActorSendableRegistryV1(
		[]runtimeabi.ActorSendableTypeDescriptorV1{scalar, array},
		pool.Digest,
	)
	if err != nil {
		t.Fatal(err)
	}
	assertActorSendableError(t, func() error {
		_, err := runtimeabi.ValidateActorSendableRootV1(itemRegistry, array.TypeDigest, 1)
		return err
	}, "$.item[4095]", "item cap")

	chain := make([]runtimeabi.ActorSendableTypeDescriptorV1, 0, runtimeabi.ActorSendableMaxDepthV1+1)
	for index := runtimeabi.ActorSendableMaxDepthV1; index >= 1; index-- {
		name := fmt.Sprintf("Depth%d", index)
		row := runtimeabi.ActorSendableTypeDescriptorV1{
			TypeName: name, TypeDigest: actorSendableDigestForTest(name),
			Kind: runtimeabi.ActorSendableKindStructV1, Slots: 1,
			LocalTransfer: runtimeabi.ActorSendableTransferCopyV1,
			WireCopy:      true, RemoteCopySafe: true,
		}
		if len(chain) > 0 {
			row.Fields = []runtimeabi.ActorSendableFieldV1{{
				Name: "next", TypeDigest: chain[len(chain)-1].TypeDigest,
				OffsetSlots: 0, Slots: 1,
			}}
		} else {
			row.Fields = []runtimeabi.ActorSendableFieldV1{{
				Name: "value", TypeDigest: scalar.TypeDigest,
				OffsetSlots: 0, Slots: 1,
			}}
		}
		row, err = runtimeabi.FinalizeActorSendableTypeDescriptorV1(row)
		if err != nil {
			t.Fatal(err)
		}
		chain = append(chain, row)
	}
	depthRegistry, err := runtimeabi.FinalizeActorSendableRegistryV1(
		append([]runtimeabi.ActorSendableTypeDescriptorV1{scalar}, chain...),
		pool.Digest,
	)
	if err != nil {
		t.Fatal(err)
	}
	assertActorSendableError(t, func() error {
		_, err := runtimeabi.ValidateActorSendableRootV1(
			depthRegistry,
			chain[len(chain)-1].TypeDigest,
			1,
		)
		return err
	}, "$.next.next", "depth cap")

	missing := depthRegistry
	missing.Types = missing.Types[1:]
	missing.Digest, err = runtimeabi.ActorSendableRegistryDigestV1(missing)
	if err != nil {
		t.Fatal(err)
	}
	assertActorSendableError(t, func() error {
		return runtimeabi.ValidateActorSendableRegistryWithPoolV1(missing, pool)
	}, "$", "missing descriptor")

	cycle := scalar
	cycle.Kind = runtimeabi.ActorSendableKindStructV1
	cycle.LocalTransfer = runtimeabi.ActorSendableTransferMoveV1
	cycle.Fields = []runtimeabi.ActorSendableFieldV1{{
		Name: "self", TypeDigest: cycle.TypeDigest, OffsetSlots: 0, Slots: 1,
	}}
	cycle.SerializerDigest = runtimeabi.ActorSendableSerializerDigestV1(cycle)
	cycle.DescriptorDigest, err = runtimeabi.ActorSendableTypeDescriptorDigestV1(cycle)
	if err != nil {
		t.Fatal(err)
	}
	cyclic := runtimeabi.ActorSendableRegistryV1{
		Schema:            runtimeabi.ActorSendableRegistrySchemaV1,
		MaxDepth:          runtimeabi.ActorSendableMaxDepthV1,
		MaxItems:          runtimeabi.ActorSendableMaxItemsV1,
		MaxEncodedBytes:   runtimeabi.ActorSendableMaxEncodedBytesV1,
		ReleasePoolDigest: pool.Digest,
		Types:             []runtimeabi.ActorSendableTypeDescriptorV1{cycle},
	}
	cyclic.Digest, err = runtimeabi.ActorSendableRegistryDigestV1(cyclic)
	if err != nil {
		t.Fatal(err)
	}
	assertActorSendableError(t, func() error {
		return runtimeabi.ValidateActorSendableRegistryWithPoolV1(cyclic, pool)
	}, "$.self", "cycle")

	stale := registry
	stale.Types = append([]runtimeabi.ActorSendableTypeDescriptorV1(nil), registry.Types...)
	stale.Types[0].SerializerDigest = actorSendableDigestForTest("stale")
	stale.Digest, err = runtimeabi.ActorSendableRegistryDigestV1(stale)
	if err != nil {
		t.Fatal(err)
	}
	assertActorSendableError(t, func() error {
		return runtimeabi.ValidateActorSendableRegistryWithPoolV1(stale, pool)
	}, "$", "serializer digest")
}

func TestActorStateDescriptorV2RejectsOverflowedSlotByteCount(t *testing.T) {
	tooManySlots := int(^uint(0)>>1)/8 + 1
	if _, err := runtimeabi.NewActorStateDescriptorV1(
		"Overflow",
		[]runtimeabi.ActorStateDescriptorFieldV1{{
			Name:       "value",
			TypeName:   "i32",
			TypeDigest: actorSendableDigestForTest("i32"),
			Slot:       0,
			Slots:      tooManySlots,
			Mutable:    true,
		}},
	); err == nil {
		t.Fatal("an Actor state slot count whose byte width overflows int was accepted")
	}
}

func TestActorStateDescriptorV2RejectsCanonicalReleaseRootSubstitution(t *testing.T) {
	firstRelease := actorSendableReleaseForTest(t, "[]i32")
	secondRelease := actorSendableReleaseForTest(t, "str")
	pool, err := releasecontract.FinalizeReleaseDescriptorPoolV1(append(
		append(
			[]releasecontract.ReleaseDescriptorV1(nil),
			firstRelease.Pool.Descriptors...,
		),
		secondRelease.Pool.Descriptors...,
	))
	if err != nil {
		t.Fatal(err)
	}
	scalar := actorSendableScalarForTest(t, "i32")
	first, err := runtimeabi.FinalizeActorSendableTypeDescriptorV1(
		runtimeabi.ActorSendableTypeDescriptorV1{
			TypeName: "[]i32", TypeDigest: actorSendableDigestForTest("[]i32"),
			Kind: runtimeabi.ActorSendableKindSliceV1, Slots: 2,
			LocalTransfer: runtimeabi.ActorSendableTransferMoveV1,
			WireCopy:      true, RemoteCopySafe: true,
			ReleaseDescriptorID: firstRelease.Root.DescriptorID,
			Fields: []runtimeabi.ActorSendableFieldV1{{
				Name: "item", TypeDigest: scalar.TypeDigest, OffsetSlots: 0, Slots: 1,
			}},
		},
	)
	if err != nil {
		t.Fatal(err)
	}
	second, err := runtimeabi.FinalizeActorSendableTypeDescriptorV1(
		runtimeabi.ActorSendableTypeDescriptorV1{
			TypeName: "str", TypeDigest: actorSendableDigestForTest("str"),
			Kind: runtimeabi.ActorSendableKindStringV1, Slots: 2,
			LocalTransfer: runtimeabi.ActorSendableTransferMoveV1,
			WireCopy:      true, RemoteCopySafe: true,
			ReleaseDescriptorID: secondRelease.Root.DescriptorID,
		},
	)
	if err != nil {
		t.Fatal(err)
	}
	first.ReleaseDescriptorID, second.ReleaseDescriptorID =
		second.ReleaseDescriptorID, first.ReleaseDescriptorID
	first, err = runtimeabi.FinalizeActorSendableTypeDescriptorV1(first)
	if err != nil {
		t.Fatal(err)
	}
	second, err = runtimeabi.FinalizeActorSendableTypeDescriptorV1(second)
	if err != nil {
		t.Fatal(err)
	}
	registry, err := runtimeabi.FinalizeActorSendableRegistryV1(
		[]runtimeabi.ActorSendableTypeDescriptorV1{scalar, first, second},
		pool.Digest,
	)
	if err != nil {
		t.Fatal(err)
	}
	assertActorSendableError(t, func() error {
		return runtimeabi.ValidateActorSendableRegistryWithPoolV1(registry, pool)
	}, "$", "canonical release root substitution")
}

func actorSendableScalarForTest(
	t *testing.T,
	name string,
) runtimeabi.ActorSendableTypeDescriptorV1 {
	t.Helper()
	row, err := runtimeabi.FinalizeActorSendableTypeDescriptorV1(
		runtimeabi.ActorSendableTypeDescriptorV1{
			TypeName: name, TypeDigest: actorSendableDigestForTest(name),
			Kind: runtimeabi.ActorSendableKindScalarV1, Slots: 1,
			LocalTransfer: runtimeabi.ActorSendableTransferCopyV1,
			WireCopy:      true, RemoteCopySafe: true,
		},
	)
	if err != nil {
		t.Fatal(err)
	}
	return row
}

func actorSendableDigestForTest(value string) string {
	digest := sha256.Sum256([]byte(value))
	return runtimeabi.FormatActorSendableDigestV1(digest)
}

func actorSendableReleaseForTest(
	t *testing.T,
	typeName string,
) releasederive.ResultV1 {
	t.Helper()
	typeDigest := actorSendableDigestForTest(typeName)
	result, err := releasederive.DeriveReleaseDescriptorV1(
		releasederive.OwnershipTree{
			Kind:             releasederive.NodeOwnedRuntime,
			ShapeKey:         "actor.sendable." + typeDigest,
			EarlyReleaseSafe: true,
			RuntimeActionID:  runtimeabi.ActorSendableDirectDropActionV1,
		},
	)
	if err != nil || result.Root == nil {
		t.Fatalf("derive Actor Sendable release for %s: %#v, %v", typeName, result.Root, err)
	}
	return result
}

func assertActorSendableError(
	t *testing.T,
	run func() error,
	wantPath string,
	label string,
) {
	t.Helper()
	err := run()
	var diagnostic *runtimeabi.ActorSendableDiagnosticV1
	if !errors.As(err, &diagnostic) || diagnostic.Code != runtimeabi.EActorSendableV1 ||
		diagnostic.Path == "" || !strings.HasPrefix(diagnostic.Path, wantPath) {
		t.Fatalf("%s diagnostic = %#v, %v", label, diagnostic, err)
	}
}
