package actorsendable

import (
	"crypto/sha256"
	"errors"
	"fmt"
	"regexp"
	"strings"
	"testing"

	"tetra_language/compiler/internal/releasecontract"
)

var actorSendableBoundaryCanonicalPathV1 = regexp.MustCompile(
	`^\$(\.[A-Za-z_$][A-Za-z0-9_$]*|\[[0-9]+\])*$`,
)

func actorSendableBoundaryPoolDigestV1() string {
	return releasecontract.ReleaseDescriptorPoolDigestPrefix + strings.Repeat("0", 64)
}

func actorSendableBoundaryDigestV1(name string) string {
	return FormatActorSendableDigestV1(sha256.Sum256([]byte("boundary:" + name)))
}

func actorSendableBoundaryScalarV1(t *testing.T) ActorSendableTypeDescriptorV1 {
	t.Helper()
	return actorSendableBoundaryFinalizeV1(t, ActorSendableTypeDescriptorV1{
		TypeName: "i64", TypeDigest: actorSendableBoundaryDigestV1("i64"),
		Kind: ActorSendableKindScalarV1, Slots: 1,
		LocalTransfer: ActorSendableTransferCopyV1, WireCopy: true, RemoteCopySafe: true,
	})
}

func actorSendableBoundaryAggregateV1(
	t *testing.T,
	name, kind string,
	slots int,
	fields ...ActorSendableFieldV1,
) ActorSendableTypeDescriptorV1 {
	t.Helper()
	return actorSendableBoundaryFinalizeV1(t, ActorSendableTypeDescriptorV1{
		TypeName: name, TypeDigest: actorSendableBoundaryDigestV1(name),
		Kind: kind, Slots: slots, Fields: fields,
		LocalTransfer: ActorSendableTransferCopyV1, WireCopy: true, RemoteCopySafe: true,
	})
}

func actorSendableBoundaryFinalizeV1(
	t *testing.T,
	row ActorSendableTypeDescriptorV1,
) ActorSendableTypeDescriptorV1 {
	t.Helper()
	out, err := FinalizeActorSendableTypeDescriptorV1(row)
	if err != nil {
		t.Fatalf("finalize %s: %v", row.TypeName, err)
	}
	return out
}

func actorSendableBoundaryRegistryV1(
	t *testing.T,
	rows ...ActorSendableTypeDescriptorV1,
) ActorSendableRegistryV1 {
	t.Helper()
	registry, err := FinalizeActorSendableRegistryV1(rows, actorSendableBoundaryPoolDigestV1())
	if err != nil {
		t.Fatalf("finalize registry: %v", err)
	}
	return registry
}

// requireActorSendableBoundaryDiagnosticV1 proves one stable code and exactly
// one canonical path: the diagnostic path is the whole location and the reason
// never names a second path.
func requireActorSendableBoundaryDiagnosticV1(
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
	if !actorSendableBoundaryCanonicalPathV1.MatchString(diagnostic.Path) {
		t.Fatalf("diagnostic path %q is not canonical", diagnostic.Path)
	}
	if strings.Contains(diagnostic.Reason, "$") {
		t.Fatalf("diagnostic reason %q names a second path", diagnostic.Reason)
	}
	want := fmt.Sprintf("%s at %s: %s", EActorSendableV1, wantPath, diagnostic.Reason)
	if err.Error() != want {
		t.Fatalf("diagnostic text = %q, want %q", err.Error(), want)
	}
}

// actorSendableBoundaryChainV1 returns rows whose root walk reaches depth
// structs+1: Chain<structs> -> ... -> Chain1 -> i64.
func actorSendableBoundaryChainV1(
	t *testing.T,
	structs int,
) (ActorSendableRegistryV1, string) {
	t.Helper()
	scalar := actorSendableBoundaryScalarV1(t)
	rows := []ActorSendableTypeDescriptorV1{scalar}
	previous := scalar
	for index := 1; index <= structs; index++ {
		name := "value"
		if index > 1 {
			name = "next"
		}
		row := actorSendableBoundaryAggregateV1(
			t,
			fmt.Sprintf("Chain%d", index),
			ActorSendableKindStructV1,
			1,
			ActorSendableFieldV1{Name: name, TypeDigest: previous.TypeDigest, Slots: 1},
		)
		rows = append(rows, row)
		previous = row
	}
	return actorSendableBoundaryRegistryV1(t, rows...), previous.TypeDigest
}

func TestActorSendableBoundaryV1DepthCap(t *testing.T) {
	registry, root := actorSendableBoundaryChainV1(t, ActorSendableMaxDepthV1-1)
	proof, err := ValidateActorSendableRootV1(registry, root, 8)
	if err != nil {
		t.Fatalf("depth %d rejected: %v", ActorSendableMaxDepthV1, err)
	}
	if proof.Depth != ActorSendableMaxDepthV1 || proof.Items != ActorSendableMaxDepthV1 {
		t.Fatalf("depth-cap proof = %#v", proof)
	}

	registry, root = actorSendableBoundaryChainV1(t, ActorSendableMaxDepthV1)
	_, err = ValidateActorSendableRootV1(registry, root, 8)
	requireActorSendableBoundaryDiagnosticV1(
		t,
		err,
		"$"+strings.Repeat(".next", ActorSendableMaxDepthV1-1)+".value",
		"descriptor depth cap exceeded",
	)
}

func TestActorSendableBoundaryV1ItemCap(t *testing.T) {
	scalar := actorSendableBoundaryScalarV1(t)
	array := func(
		name string,
		repeat int,
		item ActorSendableTypeDescriptorV1,
	) ActorSendableTypeDescriptorV1 {
		return actorSendableBoundaryAggregateV1(
			t, name, ActorSendableKindArrayV1, repeat*item.Slots,
			ActorSendableFieldV1{
				Name: "item", TypeDigest: item.TypeDigest, Slots: item.Slots, Repeat: repeat,
			},
		)
	}

	t.Run("flat array", func(t *testing.T) {
		atCap := array("AtCap", ActorSendableMaxItemsV1-1, scalar)
		proof, err := ValidateActorSendableRootV1(
			actorSendableBoundaryRegistryV1(t, scalar, atCap), atCap.TypeDigest, 0,
		)
		if err != nil || proof.Items != ActorSendableMaxItemsV1 || proof.Depth != 2 {
			t.Fatalf("item-cap array proof = %#v, %v", proof, err)
		}
		over := array("Over", ActorSendableMaxItemsV1, scalar)
		_, err = ValidateActorSendableRootV1(
			actorSendableBoundaryRegistryV1(t, scalar, over), over.TypeDigest, 0,
		)
		requireActorSendableBoundaryDiagnosticV1(
			t, err, fmt.Sprintf("$.item[%d]", ActorSendableMaxItemsV1-1),
			"descriptor item cap exceeded",
		)
	})

	t.Run("repeat-expanded nested array", func(t *testing.T) {
		// 1 + 63 * (1 + 64) = 4096 visited items.
		inner := array("Inner64", 64, scalar)
		outer := array("Outer63", 63, inner)
		proof, err := ValidateActorSendableRootV1(
			actorSendableBoundaryRegistryV1(t, scalar, inner, outer), outer.TypeDigest, 0,
		)
		if err != nil || proof.Items != ActorSendableMaxItemsV1 || proof.Depth != 3 {
			t.Fatalf("nested item-cap proof = %#v, %v", proof, err)
		}
		// 1 + 64 * (1 + 63) = 4097 visited items.
		inner = array("Inner63", 63, scalar)
		outer = array("Outer64", 64, inner)
		_, err = ValidateActorSendableRootV1(
			actorSendableBoundaryRegistryV1(t, scalar, inner, outer), outer.TypeDigest, 0,
		)
		requireActorSendableBoundaryDiagnosticV1(
			t, err, "$.item[63].item[62]", "descriptor item cap exceeded",
		)
	})

	t.Run("struct fields", func(t *testing.T) {
		wide := func(name string, count int) ActorSendableTypeDescriptorV1 {
			fields := make([]ActorSendableFieldV1, count)
			for index := range fields {
				fields[index] = ActorSendableFieldV1{
					Name: fmt.Sprintf("f%d", index), TypeDigest: scalar.TypeDigest,
					OffsetSlots: index, Slots: 1,
				}
			}
			return actorSendableBoundaryAggregateV1(
				t, name, ActorSendableKindStructV1, count, fields...,
			)
		}
		atCap := wide("WideAtCap", ActorSendableMaxItemsV1-1)
		proof, err := ValidateActorSendableRootV1(
			actorSendableBoundaryRegistryV1(t, scalar, atCap), atCap.TypeDigest, 0,
		)
		if err != nil || proof.Items != ActorSendableMaxItemsV1 {
			t.Fatalf("item-cap struct proof = %#v, %v", proof, err)
		}
		over := wide("WideOver", ActorSendableMaxItemsV1)
		_, err = ValidateActorSendableRootV1(
			actorSendableBoundaryRegistryV1(t, scalar, over), over.TypeDigest, 0,
		)
		requireActorSendableBoundaryDiagnosticV1(
			t, err, fmt.Sprintf("$.f%d", ActorSendableMaxItemsV1-1),
			"descriptor item cap exceeded",
		)
	})
}

func TestActorSendableBoundaryV1EncodedByteCap(t *testing.T) {
	scalar := actorSendableBoundaryScalarV1(t)
	registry := actorSendableBoundaryRegistryV1(t, scalar)
	proof, err := ValidateActorSendableRootV1(
		registry, scalar.TypeDigest, ActorSendableMaxEncodedBytesV1,
	)
	if err != nil || proof.EncodedBytes != ActorSendableMaxEncodedBytesV1 {
		t.Fatalf("encoded-byte cap proof = %#v, %v", proof, err)
	}
	for _, bytes := range []int{ActorSendableMaxEncodedBytesV1 + 1, -1} {
		_, err := ValidateActorSendableRootV1(registry, scalar.TypeDigest, bytes)
		requireActorSendableBoundaryDiagnosticV1(t, err, "$", "encoded byte cap exceeded")
	}
}

func TestActorSendableBoundaryV1Cycles(t *testing.T) {
	cyclic := func(
		t *testing.T,
		rows ...ActorSendableTypeDescriptorV1,
	) error {
		t.Helper()
		for index := range rows {
			rows[index].SerializerDigest = ActorSendableSerializerDigestV1(rows[index])
			digest, err := ActorSendableTypeDescriptorDigestV1(rows[index])
			if err != nil {
				t.Fatal(err)
			}
			rows[index].DescriptorDigest = digest
		}
		_, err := FinalizeActorSendableRegistryV1(rows, actorSendableBoundaryPoolDigestV1())
		return err
	}
	row := func(name, kind string, field ActorSendableFieldV1) ActorSendableTypeDescriptorV1 {
		return ActorSendableTypeDescriptorV1{
			TypeName: name, TypeDigest: actorSendableBoundaryDigestV1(name), Kind: kind,
			Slots: 2, Fields: []ActorSendableFieldV1{field},
			LocalTransfer: ActorSendableTransferCopyV1, WireCopy: true, RemoteCopySafe: true,
		}
	}
	// The registry walks rows in digest order, so the cycle closes on the
	// first row: its path is the one canonical path.
	twoCycle := func(t *testing.T, first, second ActorSendableTypeDescriptorV1) string {
		t.Helper()
		if first.TypeDigest > second.TypeDigest {
			first, second = second, first
		}
		return "$." + first.Fields[0].Name + "." + second.Fields[0].Name
	}

	t.Run("direct", func(t *testing.T) {
		self := row("Loop", ActorSendableKindStructV1, ActorSendableFieldV1{
			Name: "next", TypeDigest: actorSendableBoundaryDigestV1("Loop"), Slots: 2,
		})
		requireActorSendableBoundaryDiagnosticV1(
			t, cyclic(t, self), "$.next", "cyclic Sendable descriptor graph",
		)
	})
	t.Run("through optional", func(t *testing.T) {
		node := row("Node", ActorSendableKindStructV1, ActorSendableFieldV1{
			Name: "next", TypeDigest: actorSendableBoundaryDigestV1("Node?"), Slots: 2,
		})
		optional := row("Node?", ActorSendableKindOptionalV1, ActorSendableFieldV1{
			Name: "some", TypeDigest: node.TypeDigest, OffsetSlots: 0, Slots: 2,
		})
		requireActorSendableBoundaryDiagnosticV1(
			t, cyclic(t, node, optional), twoCycle(t, node, optional),
			"cyclic Sendable descriptor graph",
		)
	})
	t.Run("through enum", func(t *testing.T) {
		tree := row("Tree", ActorSendableKindStructV1, ActorSendableFieldV1{
			Name: "child", TypeDigest: actorSendableBoundaryDigestV1("Branch"), Slots: 2,
		})
		branch := row("Branch", ActorSendableKindEnumV1, ActorSendableFieldV1{
			Name: "$case1.payload0", TypeDigest: tree.TypeDigest, OffsetSlots: 0, Slots: 2,
		})
		requireActorSendableBoundaryDiagnosticV1(
			t, cyclic(t, tree, branch), twoCycle(t, tree, branch),
			"cyclic Sendable descriptor graph",
		)
	})
}

func TestActorSendableBoundaryV1MissingNestedDescriptor(t *testing.T) {
	scalar := actorSendableBoundaryScalarV1(t)
	holder := actorSendableBoundaryAggregateV1(
		t, "Holder", ActorSendableKindStructV1, 1,
		ActorSendableFieldV1{
			Name: "ghost", TypeDigest: actorSendableBoundaryDigestV1("Ghost"), Slots: 1,
		},
	)
	_, err := FinalizeActorSendableRegistryV1(
		[]ActorSendableTypeDescriptorV1{scalar, holder},
		actorSendableBoundaryPoolDigestV1(),
	)
	requireActorSendableBoundaryDiagnosticV1(t, err, "$", "missing descriptor for Holder.ghost")

	registry := actorSendableBoundaryRegistryV1(t, scalar)
	_, err = ValidateActorSendableRootV1(registry, holder.TypeDigest, 0)
	requireActorSendableBoundaryDiagnosticV1(t, err, "$", "root descriptor is missing")
}

func TestActorSendableBoundaryV1ForbiddenKinds(t *testing.T) {
	for _, kind := range []string{
		"pointer", "borrowed_view", "task", "task_scope", "actor_ref", "capability",
		"closure", "opaque", "",
	} {
		_, err := FinalizeActorSendableTypeDescriptorV1(ActorSendableTypeDescriptorV1{
			TypeName: "Forbidden", TypeDigest: actorSendableBoundaryDigestV1("Forbidden"),
			Kind: kind, Slots: 1,
			LocalTransfer: ActorSendableTransferCopyV1, WireCopy: true, RemoteCopySafe: true,
		})
		requireActorSendableBoundaryDiagnosticV1(
			t, err, "$", "forbidden or unknown Sendable kind",
		)
	}
	// An island is Sendable but never RemoteCopySafe or COPY.
	_, err := FinalizeActorSendableTypeDescriptorV1(ActorSendableTypeDescriptorV1{
		TypeName: "island", TypeDigest: actorSendableBoundaryDigestV1("island"),
		Kind: ActorSendableKindIslandV1, Slots: 1,
		LocalTransfer: ActorSendableTransferMoveV1, WireCopy: true, RemoteCopySafe: true,
	})
	requireActorSendableBoundaryDiagnosticV1(t, err, "$", "island transfer row is not canonical")
}

func TestActorSendableBoundaryV1CanonicalPath(t *testing.T) {
	for input, want := range map[string]string{
		"":          "$",
		"  ":        "$",
		"$":         "$",
		"state":     "$.state",
		".state":    "$.state",
		" $.a.b ":   "$.a.b",
		"$.a.b[3]":  "$.a.b[3]",
		"$[0].next": "$[0].next",
	} {
		if got := canonicalActorSendablePathV1(input); got != want {
			t.Fatalf("canonical path %q = %q, want %q", input, got, want)
		}
	}
	if got := appendActorSendableFieldPathV1("$", "a"); got != "$.a" {
		t.Fatalf("append to root = %q", got)
	}
	if got := appendActorSendableFieldPathV1("$.a[3]", "b"); got != "$.a[3].b" {
		t.Fatalf("append to indexed path = %q", got)
	}
	err := actorSendableErrorV1("a.b[3]", "probe")
	requireActorSendableBoundaryDiagnosticV1(t, err, "$.a.b[3]", "probe")
	var nilDiagnostic *ActorSendableDiagnosticV1
	if nilDiagnostic.Error() != EActorSendableV1 {
		t.Fatalf("nil diagnostic text = %q", nilDiagnostic.Error())
	}
	empty := &ActorSendableDiagnosticV1{Code: EActorSendableV1, Reason: "probe"}
	if empty.Error() != EActorSendableV1+" at $: probe" {
		t.Fatalf("empty-path diagnostic text = %q", empty.Error())
	}
}
