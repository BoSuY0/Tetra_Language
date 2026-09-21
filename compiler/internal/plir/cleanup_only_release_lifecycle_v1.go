package plir

import (
	"fmt"
	"strings"
)

// verifyCanonicalCleanupOnlyReleaseLifecycleV1 proves the release shape that
// has no release operation in it.
//
// Every proof beside this one starts from a drop: it finds the operation that
// retires a binding and argues about where that operation sits relative to the
// birth. A function that allocates a buffer and never writes `drop` has no such
// operation, so each of those proofs reaches its own "never released" arm and
// refuses -- and the program is the most ordinary one there is. On the v2 lane
// it compiled only while the body was straight-line; a single `if` anywhere was
// enough to quarantine it.
//
// The release in that program is planned, not missing. cleanup_plan.go walks
// the body structurally and emits an owned cleanup action at every edge that
// leaves an owner's scope, and semantics has already proved, for the functions
// that reach here, that nothing retires an owner early: no `drop`, no `free`,
// no island, no transfer of an owner into a call, a return, an assignment or a
// capture. This proof does not take that on trust. It re-establishes the same
// boundary from the PLIR alone, and then adds the one claim semantics cannot
// make, because it is a claim about emitted operations:
//
//	every edge that leaves this function carries a cleanup action for
//	every owner, and no owner carries two actions for one edge.
//
// It is checkable exactly. A cleanup action's Source is the kind of edge and
// the position that produced it -- "return@line 9:7" -- and the return
// operation at that position carries the same "line 9:7" as its own Source. So
// the exits the plan claims to cover and the exits the CFG actually holds are
// two lists of the same strings, and this proof compares them.
//
// The checks, in order:
//
//   - no operation drops, consumes or transfers a binding: the only release use
//     in the function is the produce at each birth, and there is exactly one;
//   - every cleanup action is owned and bound, and every binding is claimed;
//   - every exit operation is matched by an action for every binding, one each;
//   - every operation in the function is one that cannot leave by a path the
//     CFG does not draw, which is what makes the exit list above complete;
//   - each owner is read-only after its birth: an element load or store through
//     it, and nothing else, and every value derived from it is a non-escaping
//     immutable borrow.
//
// What this deliberately does not cover: an owner born below the top level of
// the body. Its scope ends at a block edge, the plan emits a "block" action for
// it, and the argument above -- exits are returns and throws, and those are the
// operations a CFG can be asked for -- does not reach it. Such a function is
// refused here and stays quarantined. A function that mixes an explicit `drop`
// with a planned release is refused by the first check, for the same reason
// semantics refuses it: the interaction of the two has not been measured.
func verifyCanonicalCleanupOnlyReleaseLifecycleV1(fn Function) error {
	if len(fn.ReleaseBindings) == 0 || releaseLifecycleIsStraightLine(fn) {
		return nil
	}
	blocks, _, err := verifyCFG(fn)
	if err != nil {
		return err
	}
	if err := canonicalCleanupOnlyMaterializedCFGV1(fn); err != nil {
		return err
	}
	if err := canonicalBlockLocalOperationMembershipV1(fn, blocks); err != nil {
		return err
	}
	births, err := canonicalCleanupOnlyBirthsV1(fn)
	if err != nil {
		return err
	}
	exits, err := canonicalCleanupOnlyExitsV1(fn)
	if err != nil {
		return err
	}
	values := make(map[string]Value, len(fn.Values))
	for _, value := range fn.Values {
		values[value.ID] = value
	}
	for _, binding := range fn.ReleaseBindings {
		if strings.HasPrefix(binding.BirthID, "entry:param:") {
			return fmt.Errorf(
				"plir verifier: %s cleanup-only lifecycle has entry binding %q",
				fn.Name,
				binding.ID,
			)
		}
		value, exists := values[binding.ValueID]
		if !exists || canonicalLoopValueEscapesV1(value) ||
			value.Borrow != BorrowNone {
			return fmt.Errorf(
				"plir verifier: %s cleanup-only binding %q can escape or borrow",
				fn.Name,
				binding.ID,
			)
		}
		birthIndex, born := births[binding.ID]
		if !born {
			return fmt.Errorf(
				"plir verifier: %s cleanup-only binding %q is never born",
				fn.Name,
				binding.ID,
			)
		}
		if err := canonicalCleanupOnlyPlanCoversExitsV1(
			fn,
			binding.ID,
			exits,
			birthIndex,
		); err != nil {
			return err
		}
		if err := canonicalCleanupOnlyOwnerIsReadOnlyV1(
			fn,
			binding.ValueID,
			binding.TypeName,
			fn.Ops[birthIndex],
			values,
		); err != nil {
			return err
		}
	}
	return nil
}

// ReleaseLifecycleHasCanonicalCleanupOnlyReleaseV1 exposes the exact proof
// boundary to the caller that has to make the same decision from outside the
// package. Callers must not infer it from any weaker signal.
func ReleaseLifecycleHasCanonicalCleanupOnlyReleaseV1(fn Function) bool {
	return len(fn.ReleaseBindings) != 0 &&
		verifyCanonicalCleanupOnlyReleaseLifecycleV1(fn) == nil
}

// canonicalCleanupOnlyMaterializedCFGV1 rejects a stand-in operation, for the
// same reason its branch sibling does: the exit list this proof compares
// against the cleanup plan is read off the CFG, and a region the CFG has not
// expanded can hold an exit the list does not name.
func canonicalCleanupOnlyMaterializedCFGV1(fn Function) error {
	for _, op := range fn.Ops {
		if op.Kind != OpControlFlowBoundary {
			continue
		}
		return fmt.Errorf(
			("plir verifier: %s cleanup-only release lifecycle has " +
				"unmaterialized control flow at %q"),
			fn.Name,
			op.ID,
		)
	}
	return nil
}

// canonicalCleanupOnlyBirthsV1 collects the one produce of each binding and
// refuses everything else a release use can say. A drop, a consume or a
// transfer is a second claim on the allocation, and the whole argument of this
// proof is that the cleanup plan is the only claimant.
func canonicalCleanupOnlyBirthsV1(fn Function) (map[string]int, error) {
	births := make(map[string]int, len(fn.ReleaseBindings))
	for index, op := range fn.Ops {
		for _, use := range op.ReleaseUses {
			if use.Role != ReleaseUseProduce {
				return nil, fmt.Errorf(
					("plir verifier: %s cleanup-only binding %q is retired " +
						"by %s at %q"),
					fn.Name,
					use.BindingID,
					use.Role,
					op.ID,
				)
			}
			if _, twice := births[use.BindingID]; twice {
				return nil, fmt.Errorf(
					"plir verifier: %s cleanup-only binding %q is born twice",
					fn.Name,
					use.BindingID,
				)
			}
			if op.Kind != OpAllocIntent {
				return nil, fmt.Errorf(
					("plir verifier: %s cleanup-only binding %q is born by " +
						"%s at %q"),
					fn.Name,
					use.BindingID,
					op.Kind,
					op.ID,
				)
			}
			births[use.BindingID] = index
		}
	}
	return births, nil
}

// canonicalCleanupOnlyExitsV1 names every edge that leaves this function, in
// the spelling the cleanup plan uses for its own Source, and refuses any
// operation that could leave by an edge the CFG does not draw.
//
// The rejected list is the branch proof's list plus the three this proof needs
// to admit and that one could not. `return` and `throw` leave the function
// without taking an edge, which is precisely why they are the exits being
// counted here, whereas that proof needed its window to stop before them.
//
// A `call` is the third, and it is admitted because the one way it could leave
// this frame is refused by this proof rather than assumed away. A callee that
// throws is written under `try` or `catch`. A `catch` draws both of its edges
// into the CFG this proof already walks. A `try` does not, and the cleanup plan
// records it: walkExprForTransfers emits an owned action whose Source names the
// `try` and not a `return`, which the exit-coverage half below reports as a
// release at something that is not an exit. So a `try` reaches a refusal by
// measurement, and a call that is neither cannot unwind at all.
func canonicalCleanupOnlyExitsV1(fn Function) (map[string]int, error) {
	blocks := make(map[string]BasicBlock, len(fn.Blocks))
	for _, block := range fn.Blocks {
		blocks[block.ID] = block
	}
	exits := map[string]int{}
	for index, op := range fn.Ops {
		switch op.Kind {
		case OpReturn, OpThrow:
			source := string(op.Kind) + "@" + op.Source
			if _, twice := exits[source]; twice {
				return nil, fmt.Errorf(
					"plir verifier: %s has two exits at %q",
					fn.Name,
					source,
				)
			}
			exits[source] = index
			continue
		}
		if op.Kind == OpCall ||
			canonicalBranchDiamondInertOpcodeV1(op.Kind) ||
			canonicalBranchDiamondCaughtCallV1(
				blocks,
				op.Block,
				op.ID,
				op.Kind,
			) {
			continue
		}
		return nil, fmt.Errorf(
			("plir verifier: %s cleanup-only lifecycle can be left by %s " +
				"at %q"),
			fn.Name,
			op.Kind,
			op.ID,
		)
	}
	if len(exits) == 0 {
		return nil, fmt.Errorf(
			"plir verifier: %s cleanup-only lifecycle has no exit to cover",
			fn.Name,
		)
	}
	return exits, nil
}

// canonicalCleanupOnlyPlanCoversExitsV1 is the claim this proof exists to make:
// the plan holds one action for this binding at every exit the binding is
// alive at, and holds nothing else for it.
//
// Alive means born, and birthIndex is where the birth stands in the operation
// list. An exit written above the birth is not a leak, it is a return taken
// before the buffer existed -- an ordinary shape, since a function usually
// validates its arguments before it allocates. Operation order decides this
// safely because an owner in this carve-out is born at the top level of the
// body: no loop encloses the birth, so control cannot reach an exit above it
// again once it has run.
func canonicalCleanupOnlyPlanCoversExitsV1(
	fn Function,
	bindingID string,
	exits map[string]int,
	birthIndex int,
) error {
	covered := map[string]bool{}
	for _, action := range fn.CleanupPlan {
		if action.ReleaseBindingID == "" {
			return fmt.Errorf(
				("plir verifier: %s cleanup-only lifecycle has an unbound %s " +
					"action at %q"),
				fn.Name,
				action.Kind,
				action.Source,
			)
		}
		if action.Kind != cleanupKindOwnedValue &&
			action.Kind != cleanupKindOwnedAllocation {
			return fmt.Errorf(
				("plir verifier: %s cleanup-only lifecycle has a %s action " +
					"at %q"),
				fn.Name,
				action.Kind,
				action.Source,
			)
		}
		if action.ReleaseBindingID != bindingID {
			continue
		}
		exitIndex, isExit := exits[action.Source]
		if !isExit {
			return fmt.Errorf(
				("plir verifier: %s cleanup-only binding %q is freed at %q, " +
					"which is not an exit"),
				fn.Name,
				bindingID,
				action.Source,
			)
		}
		if exitIndex < birthIndex {
			return fmt.Errorf(
				("plir verifier: %s cleanup-only binding %q is freed at %q, " +
					"which precedes its birth"),
				fn.Name,
				bindingID,
				action.Source,
			)
		}
		if covered[action.Source] {
			return fmt.Errorf(
				"plir verifier: %s cleanup-only binding %q is freed twice at %q",
				fn.Name,
				bindingID,
				action.Source,
			)
		}
		covered[action.Source] = true
	}
	for source, index := range exits {
		if covered[source] || index < birthIndex {
			continue
		}
		return fmt.Errorf(
			"plir verifier: %s cleanup-only binding %q leaks at %q",
			fn.Name,
			bindingID,
			source,
		)
	}
	return nil
}

// canonicalCleanupOnlyOwnerIsReadOnlyV1 holds the owner still between its birth
// and the exits above. Nothing may write the name, and nothing may read it
// except through one element.
//
// Two halves, because an owner can be reached two ways. An operation reaches it
// by path, and three shapes are admitted: an element load and an element store,
// each written as exactly the owner and one index, over an element type that is
// a scalar -- so what the operation obtains is a copy and not an alias -- and a
// call that borrows the owner, whose rule is stated on
// canonicalCleanupOnlyOwnerCallV1. A value reaches it by provenance, and the
// only shape admitted is a view that borrows immutably and does not escape,
// which is what a for-range iterable is. Anything else fails closed.
func canonicalCleanupOnlyOwnerIsReadOnlyV1(
	fn Function,
	valueID string,
	typeName string,
	birth Operation,
	values map[string]Value,
) error {
	for _, op := range fn.Ops {
		if op.ID == birth.ID {
			continue
		}
		if !releaseOperationValuesContain(valueID, op.Inputs) &&
			!releaseOperationValuesContain(valueID, op.Outputs) {
			continue
		}
		if canonicalCleanupOnlyElementUseV1(op, valueID, typeName) ||
			canonicalCleanupOnlyOwnerCallV1(op, valueID) ||
			canonicalCleanupOnlyOwnerAggregateUseV1(
				fn, op, valueID, typeName,
			) {
			continue
		}
		return fmt.Errorf(
			"plir verifier: %s cleanup-only owner %q is taken by %s at %q",
			fn.Name,
			valueID,
			op.Kind,
			op.ID,
		)
	}
	for _, value := range values {
		if value.ID == valueID || value.Kind == ValueOwnerToken ||
			!releaseOperationValueMatches(valueID, value.Lifetime.Owner) {
			continue
		}
		if containsString(valueIDsForPath(value.Lifetime.Owner), value.ID) {
			// Another spelling of the owner itself rather than something
			// derived from it: the local the source wrote and the allocation
			// it names are one variable under one path, and every use of that
			// path has already been judged by the operation half above. A
			// value derived from the owner carries the owner's path and an ID
			// of its own, which is how the two are told apart.
			continue
		}
		if value.Kind == ValueView && value.Borrow == BorrowImm &&
			!canonicalLoopValueEscapesV1(value) {
			continue
		}
		return fmt.Errorf(
			"plir verifier: %s cleanup-only owner %q is aliased by %q",
			fn.Name,
			valueID,
			value.ID,
		)
	}
	return nil
}

// canonicalCleanupOnlyOwnerCallV1 admits the one operation that may hold an
// owner without copying a scalar out of it: a call that borrows it.
//
// Two conditions, each closing one way a call could claim the allocation.
//
// The owner is not among the outputs, so the call does not rebind the name:
// the allocation the plan will free at the exits is the one the birth made.
//
// The dispatch is not indirect, because the callee of an indirect call is not
// named on the operation, while the whole argument that a call cannot retire
// an owner runs through the callee's parameter ownership. The cleanup plan
// reads that ownership to mark a `consume` argument transferred, and an owner
// marked transferred loses its action at the exits -- which the coverage half
// above then reports as a leak. A callee the plan could not name is a callee
// whose `consume` the plan could not have seen, so it is refused instead.
//
// Nothing is asked of the inputs. An input reaches this proof only when it
// names the owner's own path, because a derived spelling such as an element
// path is a different path and matches nothing; and the owner's own path is
// exactly what an argument that borrows it looks like.
func canonicalCleanupOnlyOwnerCallV1(op Operation, valueID string) bool {
	if op.Kind != OpCall || op.CallDispatch == CallDispatchIndirect {
		return false
	}
	return !releaseOperationValuesContain(valueID, op.Outputs)
}

// canonicalCleanupOnlyElementUseV1 repeats the shape rule the loop proof uses
// for a confined owner use, without its window: there is no window here, the
// owner is live from its birth to every exit, so the rule has to hold of every
// operation rather than of the ones inside a pair.
// cleanupOnlyStructAggregateNoteV1 is the note the builder puts on the
// operation that constructs a struct. The same operation kind with a different
// note is a field assignment, which this proof never admits.
const cleanupOnlyStructAggregateNoteV1 = "struct aggregate"

// canonicalCleanupOnlyOwnerAggregateUseV1 admits the one operation that puts
// an owner into a struct field, and admits nothing else about the struct.
//
// # Why the owner survives being put in a field
//
// Handing an allocation to a struct field does not create a second claim on
// it. The checker binds the field to the local as one ownership alias, so the
// release plan still holds exactly one binding for the allocation -- the
// caller of this function has already proved that the plan retires it once on
// every exit. What this operation could do, and what is checked here, is give
// the program a *second path* to the allocation that the read-only argument
// above does not cover.
//
// So the struct is held to the same standard the owner is: after the
// construction the only thing anyone may do with it is read one element
// through one field. Written as operations that is an `index_load` whose base
// is a path rooted at the struct, over an owner whose element type is scalar,
// so what the load obtains is a copy. Every other mention -- a write to the
// struct or any of its fields, the struct handed to a call, returned, stored
// or built into a second aggregate -- fails closed.
//
// The element-type test is the same one the element rule uses, and it is what
// makes "a copy" true rather than assumed: ownedAllocationSliceType covers
// exactly []u8, []u16, []i32 and []bool.
func canonicalCleanupOnlyOwnerAggregateUseV1(
	fn Function,
	op Operation,
	valueID string,
	typeName string,
) bool {
	if op.Kind != OpAggregate || op.Note != cleanupOnlyStructAggregateNoteV1 {
		return false
	}
	if releaseOperationValuesContain(valueID, op.Outputs) {
		return false
	}
	if len(op.Outputs) != 1 || op.Outputs[0] == "" ||
		strings.ContainsRune(op.Outputs[0], '.') {
		return false
	}
	if !canonicalLoopScalarElementOwnerTypeV1(typeName) {
		return false
	}
	still, unwrapped := canonicalCleanupOnlyAggregateIsElementReadOnlyV1(
		fn,
		op.ID,
		op.Outputs[0],
	)
	if !still {
		return false
	}
	if !unwrapped {
		return true
	}
	return canonicalCleanupOnlyUnwrappedLocalsAreReadOnlyV1(
		fn,
		op.ID,
		valueID,
		typeName,
	)
}

// canonicalCleanupOnlyAggregateIsElementReadOnlyV1 holds the struct still
// after its construction. Nothing may write it or any path under it, and the
// only operation that may read one is an element load whose base is that path
// and whose index is not.
func canonicalCleanupOnlyAggregateIsElementReadOnlyV1(
	fn Function,
	birthID string,
	name string,
) (bool, bool) {
	unwrapped := false
	for _, op := range fn.Ops {
		if op.ID == birthID {
			continue
		}
		for _, path := range op.Outputs {
			if cleanupOnlyPathIsRootedAtV1(path, name) {
				return false, false
			}
		}
		for index, path := range op.Inputs {
			if !cleanupOnlyPathIsRootedAtV1(path, name) {
				continue
			}
			if canonicalCleanupOnlyUnwrapGuardV1(op, path, name) {
				unwrapped = true
				continue
			}
			if op.Kind != OpIndexLoad || index != 0 ||
				len(op.Inputs) != 2 || path == name {
				return false, false
			}
		}
	}
	return true, unwrapped
}

// canonicalCleanupOnlyUnwrapGuardV1 recognises the one operation an `if let`
// over an optional field leaves behind: a guard steered by the field path
// itself, taking nothing else and producing nothing.
//
// The guard reads the optional's tag. It is a second path to the allocation
// only through the local the arm binds, and that local is not on the
// operation -- so admitting this guard is admitting a name the verifier cannot
// see, and the caller pays for it by holding every local of the owner's type
// to the element-read-only rule below.
func canonicalCleanupOnlyUnwrapGuardV1(
	op Operation,
	path string,
	name string,
) bool {
	return op.Kind == OpGuard && path != name &&
		len(op.Inputs) == 1 && len(op.Outputs) == 0 &&
		op.Inputs[0] == path && op.Note == path
}

// canonicalCleanupOnlyUnwrappedLocalsAreReadOnlyV1 closes the name the unwrap
// guard opened.
//
// An `if let` binds the slice inside the field to a local the guard does not
// mention, so the verifier cannot follow that one binding by name. What it can
// do is hold *every* local of the owner's own slice type to the same standard,
// which is a superset of the bindings an unwrap can produce: the allocation
// cannot be reached under a name of any other type. The owner itself is
// skipped, because the operation half that called this has already judged
// every use of it.
//
// The rule differs from the struct's in one place. An input that is exactly
// the local's name is the whole struct being taken, but for a slice local it
// is an ordinary element read -- `index_load` reads `payload`, not
// `payload.something` -- so the base is admitted where the struct's is not.
func canonicalCleanupOnlyUnwrappedLocalsAreReadOnlyV1(
	fn Function,
	birthID string,
	valueID string,
	typeName string,
) bool {
	for _, value := range fn.Values {
		if value.Kind != ValueLocal || value.Type != typeName {
			continue
		}
		name := value.Lifetime.Owner
		if name == "" || releaseOperationValueMatches(valueID, name) {
			continue
		}
		if !canonicalCleanupOnlySliceLocalIsElementReadOnlyV1(
			fn,
			birthID,
			name,
		) {
			return false
		}
	}
	return true
}

// canonicalCleanupOnlySliceLocalIsElementReadOnlyV1 holds one slice local
// still: nothing writes it or anything under it, and the only operation that
// may read it is an element load whose base it is and whose index it is not.
func canonicalCleanupOnlySliceLocalIsElementReadOnlyV1(
	fn Function,
	birthID string,
	name string,
) bool {
	for _, op := range fn.Ops {
		if op.ID == birthID {
			continue
		}
		for _, path := range op.Outputs {
			if cleanupOnlyPathIsRootedAtV1(path, name) {
				return false
			}
		}
		for index, path := range op.Inputs {
			if !cleanupOnlyPathIsRootedAtV1(path, name) {
				continue
			}
			if op.Kind != OpIndexLoad || index != 0 ||
				len(op.Inputs) != 2 {
				return false
			}
		}
	}
	return true
}

// cleanupOnlyPathIsRootedAtV1 reports whether an operation path names a local
// or something reached from it by a field or an element.
func cleanupOnlyPathIsRootedAtV1(path string, name string) bool {
	return path == name || strings.HasPrefix(path, name+".")
}

func canonicalCleanupOnlyElementUseV1(
	op Operation,
	valueID string,
	typeName string,
) bool {
	if op.Kind != OpIndexLoad && op.Kind != OpIndexStore {
		return false
	}
	if releaseOperationValuesContain(valueID, op.Outputs) {
		return false
	}
	if len(op.Inputs) != 2 ||
		!releaseOperationValueMatches(valueID, op.Inputs[0]) ||
		releaseOperationValueMatches(valueID, op.Inputs[1]) {
		return false
	}
	return canonicalLoopScalarElementOwnerTypeV1(typeName)
}
