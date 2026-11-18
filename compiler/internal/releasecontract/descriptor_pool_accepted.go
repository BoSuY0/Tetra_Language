package releasecontract

import (
	"slices"
	"sync"
)

// acceptedReleaseDescriptorPoolLimitV1 bounds the pools kept for the life of
// the process. The pool kept longest is dropped first.
const acceptedReleaseDescriptorPoolLimitV1 = 64

// acceptedReleaseDescriptorPoolsV1 holds private copies of pools the full check
// has accepted. Every release binding names its pool, and every check of a
// binding checks that pool, so one pool is checked once for each of its
// bindings. The full check depends on nothing but the pool, so a pool that is
// equal, field by field, to an accepted one is accepted too. A refused pool is
// never kept: it is refused by the full check every time.
var acceptedReleaseDescriptorPoolsV1 = newAcceptedReleaseDescriptorPoolSetV1(
	acceptedReleaseDescriptorPoolLimitV1,
)

type acceptedReleaseDescriptorPoolSetV1 struct {
	limit int

	mu sync.Mutex
	// byDigest maps a declared pool digest, as it was spelled, to the last
	// accepted pool that declared it. The kept pools are never changed.
	byDigest map[string]*ReleaseDescriptorPoolV1
	// digests lists the keys of byDigest; oldest is the next one to drop.
	digests []string
	oldest  int
}

func newAcceptedReleaseDescriptorPoolSetV1(limit int) *acceptedReleaseDescriptorPoolSetV1 {
	return &acceptedReleaseDescriptorPoolSetV1{
		limit:    limit,
		byDigest: make(map[string]*ReleaseDescriptorPoolV1, limit),
	}
}

// validate rules on the pool like validateReleaseDescriptorPoolInFullV1 does.
func (set *acceptedReleaseDescriptorPoolSetV1) validate(pool ReleaseDescriptorPoolV1) error {
	set.mu.Lock()
	kept := set.byDigest[pool.Digest]
	set.mu.Unlock()
	if kept != nil && sameReleaseDescriptorPoolV1(kept, &pool) {
		return nil
	}
	// The copy is what gets checked and kept, so a caller that changes its pool
	// afterwards, or while it is checked, cannot change what was accepted.
	private := cloneReleaseDescriptorPoolV1(pool)
	if err := validateReleaseDescriptorPoolInFullV1(private); err != nil {
		return err
	}
	set.keep(&private)
	return nil
}

func (set *acceptedReleaseDescriptorPoolSetV1) keep(pool *ReleaseDescriptorPoolV1) {
	set.mu.Lock()
	defer set.mu.Unlock()
	if _, kept := set.byDigest[pool.Digest]; !kept {
		if len(set.digests) < set.limit {
			set.digests = append(set.digests, pool.Digest)
		} else {
			delete(set.byDigest, set.digests[set.oldest])
			set.digests[set.oldest] = pool.Digest
			set.oldest = (set.oldest + 1) % set.limit
		}
	}
	set.byDigest[pool.Digest] = pool
}

// cloneReleaseDescriptorPoolV1 copies every slice and pointed-to value of the
// pool. A nil slice stays nil and an empty one stays empty.
func cloneReleaseDescriptorPoolV1(in ReleaseDescriptorPoolV1) ReleaseDescriptorPoolV1 {
	out := in
	out.Descriptors = slices.Clone(in.Descriptors)
	for index := range out.Descriptors {
		descriptor := &out.Descriptors[index]
		descriptor.Guards = cloneReleaseGuardsV1(descriptor.Guards)
		descriptor.Children = slices.Clone(descriptor.Children)
		for childIndex := range descriptor.Children {
			child := &descriptor.Children[childIndex]
			child.TypeParamIndex = cloneReleasePointeeV1(child.TypeParamIndex)
			child.Guards = cloneReleaseGuardsV1(child.Guards)
			child.Repeat = cloneReleasePointeeV1(child.Repeat)
		}
	}
	return out
}

func cloneReleaseGuardsV1(in []ReleaseGuardV1) []ReleaseGuardV1 {
	out := slices.Clone(in)
	for index := range out {
		out[index].ExpectedOrdinal = cloneReleasePointeeV1(out[index].ExpectedOrdinal)
	}
	return out
}

func cloneReleasePointeeV1[T any](in *T) *T {
	if in == nil {
		return nil
	}
	out := *in
	return &out
}

// sameReleaseDescriptorPoolV1 reports whether two pools hold the same value in
// every field, in the same order. It is stricter than the check needs: a nil
// slice and an empty one count as different, as does spacing the check trims.
func sameReleaseDescriptorPoolV1(left, right *ReleaseDescriptorPoolV1) bool {
	return left.Schema == right.Schema && left.Digest == right.Digest &&
		sameReleaseSliceV1(left.Descriptors, right.Descriptors, sameReleaseDescriptorV1)
}

func sameReleaseDescriptorV1(left, right *ReleaseDescriptorV1) bool {
	return left.Schema == right.Schema && left.ID == right.ID &&
		left.OwnershipClass == right.OwnershipClass &&
		left.Layout == right.Layout && left.Action == right.Action &&
		left.EarlyReleaseSafe == right.EarlyReleaseSafe &&
		sameReleaseSliceV1(left.Guards, right.Guards, sameReleaseGuardV1) &&
		sameReleaseSliceV1(left.Children, right.Children, sameReleaseChildV1)
}

func sameReleaseChildV1(left, right *ReleaseChildV1) bool {
	return left.Path == right.Path && left.DescriptorID == right.DescriptorID &&
		sameReleasePointeeV1(left.TypeParamIndex, right.TypeParamIndex) &&
		sameReleasePointeeV1(left.Repeat, right.Repeat) &&
		sameReleaseSliceV1(left.Guards, right.Guards, sameReleaseGuardV1)
}

func sameReleaseGuardV1(left, right *ReleaseGuardV1) bool {
	return left.ID == right.ID && left.Kind == right.Kind &&
		left.ValuePath == right.ValuePath && left.FlagID == right.FlagID &&
		sameReleasePointeeV1(left.ExpectedOrdinal, right.ExpectedOrdinal)
}

func sameReleaseSliceV1[T any](left, right []T, same func(left, right *T) bool) bool {
	if len(left) != len(right) || (left == nil) != (right == nil) {
		return false
	}
	for index := range left {
		if !same(&left[index], &right[index]) {
			return false
		}
	}
	return true
}

func sameReleasePointeeV1[T comparable](left, right *T) bool {
	if left == nil || right == nil {
		return left == nil && right == nil
	}
	return *left == *right
}
