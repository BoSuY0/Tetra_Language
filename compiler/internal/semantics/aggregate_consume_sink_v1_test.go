package semantics

import "testing"

// aggregateConsumeSinkHolds asks the sink proof about one function of a
// program the checker has already accepted.
//
// The whole program is checked, not just the one declaration, because the
// proof reads signatures other than its own: whether a callee consumes what
// it is handed is a question about that callee's signature, and a proof
// answered from a half-built table would not be the one the checker runs.
func aggregateConsumeSinkHolds(
	t *testing.T,
	source string,
	name string,
) bool {
	t.Helper()
	fn, checked := cleanupOnlyFuncDecl(
		t,
		source+aggregateParameterTransferMainV1,
		name,
	)
	sig, ok := checked.FuncSigs[fn.Name]
	if !ok {
		t.Fatalf("no signature for %q", fn.Name)
	}
	return functionHasCanonicalAggregateConsumeSinkV1(
		fn.Decl,
		sig,
		checked.FuncSigs,
		checked.Types,
		fn.Module,
		fn.Imports,
	)
}

func TestAggregateConsumeSinkAcceptsAHandedOverStruct(t *testing.T) {
	for _, test := range []struct {
		name   string
		source string
	}{
		{
			// `lib.core.surface.present` in miniature, and the shape the
			// whole slice is for: the struct arrives by `consume`, the frame
			// reads it, and the allocation inside it dies with the frame.
			name: "a consumed struct read through its fields",
			source: aggregateParameterTransferBoxV1 + `
func present(box: consume Box) -> Int:
    return box.words[0] + box.count
`,
		},
		{
			// Reading the scalar field alone is still the same shape. The
			// allocation is never named here, and it is still this frame's to
			// release at the exit.
			name: "a consumed struct read through its scalar field only",
			source: aggregateParameterTransferBoxV1 + `
func present(box: consume Box) -> Int:
    return box.count
`,
		},
		{
			// A scalar local off a field is an ordinary read, and several
			// exits are not in play: the frame still has exactly one.
			name: "a scalar local bound from a field",
			source: aggregateParameterTransferBoxV1 + `
func present(box: consume Box) -> Int:
    let first: Int = box.words[0]
    let total: Int = first + box.count
    return total
`,
		},
		{
			// The owned field may stand whole as an argument to a callee that
			// leaves it here. That is a read through a helper, and the claim
			// does not move: it is still retired at this frame's exit.
			name: "the owned field is handed to a borrowing callee",
			source: aggregateParameterTransferBoxV1 + `
func peek(words: borrow []i32) -> Int:
    return words[0]

func present(box: consume Box) -> Int:
    return peek(box.words)
`,
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			if !aggregateConsumeSinkHolds(t, test.source, "present") {
				t.Fatal("predicate refused a consumed struct")
			}
		})
	}
}

// TestAggregateConsumeSinkRefusals covers the shapes this proof is what
// refuses. Three of its documented refusals are not rows here because the
// checker stops those programs before any release proof runs: handing the
// owned field to a second consumer and dropping it both need owned allocation
// authority the field does not have, and returning it wants `-> borrow` or a
// copy. Those branches stay in the proof as the closed door they are, but a
// row for them would measure the checker rather than the proof.
func TestAggregateConsumeSinkRefusals(t *testing.T) {
	for _, test := range []struct {
		name   string
		source string
	}{
		{
			// A borrowed struct was never transferred, so this frame owes it
			// no release and the non-owning frame proof is the one that
			// speaks for it.
			name: "the struct is borrowed rather than consumed",
			source: aggregateParameterTransferBoxV1 + `
func present(box: borrow Box) -> Int:
    return box.count
`,
		},
		{
			// Two owned allocation slices inside one value, and a signature
			// carries one release descriptor per parameter -- so there would
			// be nothing to name the second claim with.
			name: "the struct carries two owned fields",
			source: aggregateParameterTransferPairV1 + `
func present(pair: consume Pair) -> Int:
    return pair.a[0] + pair.n
`,
		},
		{
			// Binding the owned field to a local of its own gives the
			// allocation a second name, and the plan retires one of them.
			name: "the owned field is bound to a local",
			source: aggregateParameterTransferBoxV1 + `
func present(box: consume Box) -> Int:
    let words: []i32 = box.words
    return words[0]
`,
		},
		{
			// Branching gives the frame more than one exit, and which one
			// released the allocation is a coverage question this proof does
			// not answer.
			name: "the frame branches",
			source: aggregateParameterTransferBoxV1 + `
func present(box: consume Box) -> Int:
    if box.count > 0:
        return box.words[0]
    return 0
`,
		},
		{
			// An allocation of the frame's own is a second claim with a
			// lifetime of its own, which this proof does not track.
			name: "the frame allocates as well",
			source: aggregateParameterTransferBoxV1 + `
func present(box: consume Box) -> Int
uses alloc, mem:
    var mine: []i32 = core.make_i32(2)
    return box.count + mine[0]
`,
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			if aggregateConsumeSinkHolds(t, test.source, "present") {
				t.Fatal("predicate accepted a shape outside the carve-out")
			}
		})
	}
}
