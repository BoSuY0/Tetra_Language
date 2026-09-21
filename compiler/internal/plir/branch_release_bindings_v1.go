package plir

// Release-binding liveness across a branch.
//
// The builder walks statements in source order and retires a binding the
// moment it sees a terminal use of it. That is right for a straight line: a
// value released once is gone. It is wrong for a branch, whose arms are
// alternatives and not a sequence. Walking `if c: drop(a) else: drop(a)` in
// source order retires the binding on the first arm, so the second arm finds
// nothing live and emits a release operation carrying no release use at all --
// a drop the plan has never heard of, which lowering then refuses as an
// unplanned drop.
//
// The three helpers below give a branch the same save, restore and merge the
// range proofs already get. Each arm starts from the state at the branch, so
// each arm's release is recorded against the one binding, and the join keeps
// only what every arm that reaches it agrees on.
//
// None of this decides whether the shape is legal. It makes the arms describe
// what the program actually does; proving that every path releases the owner
// exactly once is the verifier's job.

// releaseBindingsAtBranchV1 is the live value-to-binding map captured at one
// point in the walk.
type releaseBindingsAtBranchV1 struct {
	bindings map[string]string
	expected map[string]string
}

func (b *builder) snapshotReleaseBindingsV1() releaseBindingsAtBranchV1 {
	if b == nil {
		return releaseBindingsAtBranchV1{}
	}
	return releaseBindingsAtBranchV1{
		bindings: cloneReleaseValueBindingsV1(b.releaseBindingByValue),
		expected: cloneReleaseValueBindingsV1(b.releaseExpectedByValue),
	}
}

func (b *builder) restoreReleaseBindingsV1(state releaseBindingsAtBranchV1) {
	if b == nil {
		return
	}
	b.releaseBindingByValue = cloneReleaseValueBindingsV1(state.bindings)
	b.releaseExpectedByValue = cloneReleaseValueBindingsV1(state.expected)
}

// mergeReleaseBindingsV1 sets the state at a join from the arms that reach it.
//
// An arm that returned, threw, broke or continued never reaches the join, so
// its state says nothing about what is live there and is left out. What
// survives is the agreement of the rest: a value stays live only where every
// contributing arm still holds it under the same binding identity. A value one
// arm released and another did not is therefore retired at the join, which is
// the safe direction -- a later use finds nothing live and is refused, rather
// than being planned against a binding that is already gone on some path.
//
// With every arm terminated the join is unreachable, and the state kept is the
// one at the branch, which no operation there can consult.
func (b *builder) mergeReleaseBindingsV1(
	branchState releaseBindingsAtBranchV1,
	arms []releaseBindingsAtBranchV1,
) {
	if b == nil {
		return
	}
	if len(arms) == 0 {
		b.restoreReleaseBindingsV1(branchState)
		return
	}
	merged := cloneReleaseValueBindingsV1(arms[0].bindings)
	for _, arm := range arms[1:] {
		for value, binding := range merged {
			if arm.bindings[value] != binding {
				delete(merged, value)
			}
		}
	}
	expected := map[string]string{}
	for value := range merged {
		// The descriptor rides along with the binding it belongs to, so it is
		// kept exactly where the binding survived the merge.
		if descriptor := arms[0].expected[value]; descriptor != "" {
			expected[value] = descriptor
		}
	}
	b.releaseBindingByValue = merged
	b.releaseExpectedByValue = expected
}
