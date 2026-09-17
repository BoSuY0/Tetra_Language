package runtimeabi

import (
	"encoding/hex"
	"fmt"
	"strings"
)

// ActorNodeIdentityV1 is supplied by the local process binding or an immutable
// remote route. This static record does not construct or authenticate routes.
type ActorNodeIdentityV1 struct {
	NodeID    uint32
	NodeEpoch uint64
	ClusterID [16]byte
}

// ActorIdentityV1 carries the complete incarnation. Unlike ActorRefV1, it has
// no process-local route index. A wire codec still must authenticate both ends.
type ActorIdentityV1 struct {
	Node       ActorNodeIdentityV1
	Slot       uint32
	Generation uint64
}

func (node ActorNodeIdentityV1) Validate() error {
	if node.NodeID == 0 || node.NodeEpoch == 0 || !validActorClusterIDV1(node.ClusterID) {
		return fmt.Errorf("actor full-v1: invalid node identity")
	}
	return nil
}

// ResolveIdentity combines a reference with its already-resolved route or local
// binding. Its caller must establish route association and authentication first.
// It performs no registry lookup, route allocation, or authority substitution.
func (ref ActorRefV1) ResolveIdentity(node ActorNodeIdentityV1) (ActorIdentityV1, error) {
	if err := ref.Validate(); err != nil {
		return ActorIdentityV1{}, err
	}
	if err := node.Validate(); err != nil {
		return ActorIdentityV1{}, err
	}
	return ActorIdentityV1{Node: node, Slot: ref.Slot, Generation: ref.Generation}, nil
}

// ParseActorClusterIDV1 implements the canonical lowercase UUIDv4 form frozen
// by actor_runtime_v1.md. The returned bytes retain network order, not host order.
func ParseActorClusterIDV1(text string) ([16]byte, error) {
	var cluster [16]byte
	invalid := func() ([16]byte, error) {
		return [16]byte{}, fmt.Errorf("actor full-v1: cluster must be a canonical UUIDv4")
	}
	if len(text) != 36 || text[8] != '-' || text[13] != '-' ||
		text[18] != '-' || text[23] != '-' {
		return invalid()
	}
	compact := strings.ReplaceAll(text, "-", "")
	if len(compact) != 32 || strings.ToLower(compact) != compact {
		return invalid()
	}
	if _, err := hex.Decode(cluster[:], []byte(compact)); err != nil {
		return invalid()
	}
	if !validActorClusterIDV1(cluster) {
		return invalid()
	}
	return cluster, nil
}

func validActorClusterIDV1(cluster [16]byte) bool {
	// Version and variant also exclude the nil UUID.
	return cluster[6]>>4 == 4 && cluster[8]&0xc0 == 0x80
}
