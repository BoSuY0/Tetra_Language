package runtimeabi_test

import (
	"math"
	"testing"

	"tetra_language/compiler/internal/runtimeabi"
)

func TestActorStaticABICompleteRouteIdentity(t *testing.T) {
	cluster, err := runtimeabi.ParseActorClusterIDV1("00112233-4455-4677-8899-aabbccddeeff")
	if err != nil {
		t.Fatal(err)
	}
	want := [16]byte{0, 17, 34, 51, 68, 85, 70, 119, 136, 153, 170, 187, 204, 221, 238, 255}
	if cluster != want {
		t.Fatalf("cluster byte order changed: %x", cluster)
	}
	node := runtimeabi.ActorNodeIdentityV1{
		NodeID: math.MaxUint32, NodeEpoch: math.MaxUint64, ClusterID: cluster,
	}
	for _, route := range []uint32{0, 1, 131071} {
		ref := runtimeabi.ActorRefV1{Slot: 4096, Route: route, Generation: math.MaxUint64}
		identity, err := ref.ResolveIdentity(node)
		if err != nil || identity.Node != node || identity.Slot != 4096 ||
			identity.Generation != math.MaxUint64 {
			t.Fatalf("identity truncated: %+v, %v", identity, err)
		}
	}
	for _, invalid := range []runtimeabi.ActorNodeIdentityV1{
		{}, {NodeID: 1, NodeEpoch: 1},
		{NodeID: 1, ClusterID: cluster}, {NodeEpoch: 1, ClusterID: cluster},
	} {
		ref := runtimeabi.ActorRefV1{Slot: 1, Generation: 1}
		if _, err := ref.ResolveIdentity(invalid); err == nil {
			t.Fatalf("accepted incomplete route identity %+v", invalid)
		}
	}
	if _, err := (runtimeabi.ActorRefV1{}).ResolveIdentity(node); err == nil {
		t.Fatal("valid route laundered an invalid actor reference")
	}
}

func TestActorStaticABIClusterCanonicalForm(t *testing.T) {
	for _, input := range []string{
		"", "00000000-0000-0000-0000-000000000000",
		"00112233-4455-4677-8899-AABBCCDDEEFF",
		"00112233445546778899aabbccddeeff",
		"00112233-4455-5677-8899-aabbccddeeff",
		"00112233-4455-4677-c899-aabbccddeeff",
		"00112233-4455-4677-4899-aabbccddeeff",
		"00112233_4455-4677-8899-aabbccddeeff",
		"00112233-4455-4677-8899-aabbccddeeff\n",
		" 00112233-4455-4677-8899-aabbccddeeff",
	} {
		if _, err := runtimeabi.ParseActorClusterIDV1(input); err == nil {
			t.Fatalf("accepted noncanonical cluster %q", input)
		}
	}
}
