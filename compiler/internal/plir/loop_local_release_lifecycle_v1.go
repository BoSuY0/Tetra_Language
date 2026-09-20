package plir

import (
	"fmt"
	"strings"
)

// verifyCanonicalLoopLocalAllocationDropLifecycle proves the one bounded-loop
// CFG the canonical release lowering admits. The header sees an absent owner on
// the preheader edge. The body transfer is absent -> present -> absent, so the
// backedge reaches the header in the same state and, by induction, so does the
// zero-iteration exit. Anything else keeps the old quarantine: this is a proof
// of one shape, not a CFG dataflow lattice.
func verifyCanonicalLoopLocalAllocationDropLifecycle(fn Function) error {
	if len(fn.ReleaseBindings) == 0 || releaseLifecycleIsStraightLine(fn) {
		return nil
	}
	blocks := make(map[string]BasicBlock, len(fn.Blocks))
	for _, block := range fn.Blocks {
		blocks[block.ID] = block
	}
	if len(blocks) != 4 {
		return fmt.Errorf(
			"plir verifier: %s non-linear release lifecycle is not a canonical loop",
			fn.Name,
		)
	}
	header, body, after, err := canonicalLoopBlocksV1(fn)
	if err != nil {
		return err
	}
	if err := canonicalLoopEdgesV1(fn, header, body, after); err != nil {
		return err
	}
	if err := verifyCanonicalLoopOperationMembership(fn, blocks); err != nil {
		return err
	}
	for _, action := range fn.CleanupPlan {
		if action.ReleaseBindingID != "" {
			return fmt.Errorf("plir verifier: %s loop-local release binding has cleanup", fn.Name)
		}
	}
	uses, guardCount, err := canonicalLoopReleaseUsesV1(fn, header)
	if err != nil {
		return err
	}
	if guardCount != 1 {
		return fmt.Errorf(
			"plir verifier: %s canonical release loop must have one header guard",
			fn.Name,
		)
	}
	bodyOrder := make(map[string]int, len(body.Ops))
	for index, id := range body.Ops {
		bodyOrder[id] = index
	}
	values := make(map[string]Value, len(fn.Values))
	for _, value := range fn.Values {
		values[value.ID] = value
	}
	for _, binding := range fn.ReleaseBindings {
		if strings.HasPrefix(binding.BirthID, "entry:param:") {
			return fmt.Errorf(
				"plir verifier: %s loop lifecycle has entry binding %q",
				fn.Name,
				binding.ID,
			)
		}
		value, exists := values[binding.ValueID]
		if !exists || canonicalLoopValueEscapesV1(value) ||
			value.Borrow != BorrowNone {
			return fmt.Errorf(
				"plir verifier: %s loop binding %q can escape or borrow",
				fn.Name,
				binding.ID,
			)
		}
		bindingUses := uses[binding.ID]
		if len(bindingUses) != 2 {
			return fmt.Errorf(
				"plir verifier: %s loop binding %q must have one produce and one drop",
				fn.Name,
				binding.ID,
			)
		}
		window, err := canonicalLoopProduceDropV1(
			fn,
			binding.ID,
			binding.ValueID,
			binding.BirthID,
			bindingUses,
			body.ID,
			bodyOrder,
		)
		if err != nil {
			return err
		}
		if window.produceOrdinal >= window.dropOrdinal {
			return fmt.Errorf(
				"plir verifier: %s loop binding %q does not return to the absent state",
				fn.Name,
				binding.ID,
			)
		}
		if err := verifyCanonicalLoopBindingDoesNotEscape(
			fn,
			binding.ValueID,
			binding.TypeName,
			window,
			body.ID,
			bodyOrder,
		); err != nil {
			return err
		}
		// The unique produce/drop pair has no bypass, and every other mention
		// of the owner is a confined element access strictly between them, so
		// an absent owner on the preheader edge stays absent on every backedge.
	}
	return nil
}

// ReleaseLifecycleHasCanonicalLoopLocalAllocationDropV1 exposes the exact proof
// boundary to lowering. Callers must not infer CFG soundness from any weaker
// signal, such as the mere presence of a while header.
func ReleaseLifecycleHasCanonicalLoopLocalAllocationDropV1(fn Function) bool {
	return len(fn.ReleaseBindings) != 0 &&
		verifyCanonicalLoopLocalAllocationDropLifecycle(fn) == nil
}

func canonicalLoopBlocksV1(fn Function) (BasicBlock, BasicBlock, BasicBlock, error) {
	var header, body, after BasicBlock
	for _, block := range fn.Blocks {
		switch block.Kind {
		case "while_header":
			if header.ID != "" {
				return header, body, after, fmt.Errorf(
					"plir verifier: %s has multiple release loop headers",
					fn.Name,
				)
			}
			header = block
		case "while_body":
			if body.ID != "" {
				return header, body, after, fmt.Errorf(
					"plir verifier: %s has multiple release loop bodies",
					fn.Name,
				)
			}
			body = block
		case "while_after":
			if after.ID != "" {
				return header, body, after, fmt.Errorf(
					"plir verifier: %s has multiple release loop exits",
					fn.Name,
				)
			}
			after = block
		}
	}
	if header.ID == "" || body.ID == "" || after.ID == "" {
		return header, body, after, fmt.Errorf(
			"plir verifier: %s non-linear release lifecycle is not a canonical loop",
			fn.Name,
		)
	}
	return header, body, after, nil
}

func canonicalLoopEdgesV1(fn Function, header, body, after BasicBlock) error {
	var entry BasicBlock
	for _, block := range fn.Blocks {
		if !block.Entry {
			continue
		}
		if entry.ID != "" {
			return fmt.Errorf("plir verifier: %s has multiple loop entries", fn.Name)
		}
		entry = block
	}
	if entry.ID == "" || entry.Kind != "entry" || len(entry.Preds) != 0 ||
		len(body.Succs) != 1 || len(after.Succs) != 0 ||
		!sameUniquePLIRIDs(entry.Succs, []string{header.ID}) ||
		!sameUniquePLIRIDs(header.Preds, []string{entry.ID, body.ID}) ||
		!sameUniquePLIRIDs(header.Succs, []string{body.ID, after.ID}) ||
		!sameUniquePLIRIDs(body.Preds, []string{header.ID}) ||
		!sameUniquePLIRIDs(body.Succs, []string{header.ID}) ||
		!sameUniquePLIRIDs(after.Preds, []string{header.ID}) {
		return fmt.Errorf(
			"plir verifier: %s has invalid canonical release loop edges",
			fn.Name,
		)
	}
	return nil
}

type canonicalLoopReleaseEventV1 struct {
	op  Operation
	use ReleaseUseV1
}

func canonicalLoopReleaseUsesV1(
	fn Function,
	header BasicBlock,
) (map[string][]canonicalLoopReleaseEventV1, int, error) {
	uses := make(map[string][]canonicalLoopReleaseEventV1, len(fn.ReleaseBindings))
	guardCount := 0
	for _, op := range fn.Ops {
		if op.Kind == OpGuard {
			guardCount++
		}
		if op.Kind == OpForSlice || op.Kind == OpControlFlowBoundary ||
			(op.Kind == OpGuard && op.Block != header.ID) {
			return nil, 0, fmt.Errorf(
				"plir verifier: %s has unsupported release control flow",
				fn.Name,
			)
		}
		for _, use := range op.ReleaseUses {
			uses[use.BindingID] = append(
				uses[use.BindingID],
				canonicalLoopReleaseEventV1{op: op, use: use},
			)
		}
	}
	return uses, guardCount, nil
}

// canonicalLoopOwnerWindowV1 names the single produce/drop pair of one loop
// owner, both by body ordinal and by operation identity. The identities matter
// as much as the ordinals: the confinement proof has to skip exactly the two
// operations that carry the lifecycle and judge every other mention, so it
// cannot rely on the incidental order of a binding's release-use slice.
type canonicalLoopOwnerWindowV1 struct {
	produceOrdinal int
	dropOrdinal    int
	produceOpID    string
	dropOpID       string
}

func canonicalLoopProduceDropV1(
	fn Function,
	bindingID string,
	valueID string,
	birthID string,
	events []canonicalLoopReleaseEventV1,
	bodyID string,
	bodyOrder map[string]int,
) (canonicalLoopOwnerWindowV1, error) {
	window := canonicalLoopOwnerWindowV1{produceOrdinal: -1, dropOrdinal: -1}
	for _, event := range events {
		if event.op.Block != bodyID || event.op.Kind == OpReturn {
			return canonicalLoopOwnerWindowV1{}, fmt.Errorf(
				"plir verifier: %s loop binding %q escapes its body",
				fn.Name,
				bindingID,
			)
		}
		ordinal, exists := bodyOrder[event.op.ID]
		if !exists {
			return canonicalLoopOwnerWindowV1{}, fmt.Errorf(
				"plir verifier: %s loop binding %q has an unbound body operation",
				fn.Name,
				bindingID,
			)
		}
		switch event.use.Role {
		case ReleaseUseProduce:
			if window.produceOpID != "" {
				return canonicalLoopOwnerWindowV1{}, fmt.Errorf(
					"plir verifier: %s loop binding %q has duplicate produce",
					fn.Name,
					bindingID,
				)
			}
			birthOrdinal := exactReleaseOutputOrdinal(valueID, event.op.Outputs)
			wantBirth := fmt.Sprintf("%s:output:%d", event.op.ID, birthOrdinal)
			if birthOrdinal < 0 || birthID != wantBirth {
				return canonicalLoopOwnerWindowV1{}, fmt.Errorf(
					"plir verifier: %s loop binding %q has invalid produce birth",
					fn.Name,
					bindingID,
				)
			}
			window.produceOrdinal = ordinal
			window.produceOpID = event.op.ID
		case ReleaseUseDrop:
			if window.dropOpID != "" {
				return canonicalLoopOwnerWindowV1{}, fmt.Errorf(
					"plir verifier: %s loop binding %q has duplicate drop",
					fn.Name,
					bindingID,
				)
			}
			window.dropOrdinal = ordinal
			window.dropOpID = event.op.ID
		default:
			return canonicalLoopOwnerWindowV1{}, fmt.Errorf(
				"plir verifier: %s loop binding %q has unsupported role %q",
				fn.Name,
				bindingID,
				event.use.Role,
			)
		}
	}
	// An empty operation identity, not a negative ordinal, is the test for a
	// missing half: body ordinal zero is a legitimate position.
	if window.produceOpID == "" || window.dropOpID == "" ||
		window.produceOpID == window.dropOpID {
		return canonicalLoopOwnerWindowV1{}, fmt.Errorf(
			"plir verifier: %s loop binding %q must have one produce and one drop",
			fn.Name,
			bindingID,
		)
	}
	return window, nil
}

func verifyCanonicalLoopOperationMembership(fn Function, blocks map[string]BasicBlock) error {
	counts := map[string]int{}
	for _, block := range fn.Blocks {
		for _, opID := range block.Ops {
			counts[opID]++
		}
	}
	for _, op := range fn.Ops {
		if op.Block == "" || counts[op.ID] != 1 {
			return fmt.Errorf(
				"plir verifier: %s loop operation %q has invalid block membership",
				fn.Name,
				op.ID,
			)
		}
		if !containsString(blocks[op.Block].Ops, op.ID) {
			return fmt.Errorf(
				"plir verifier: %s loop operation %q is not in its block",
				fn.Name,
				op.ID,
			)
		}
	}
	return nil
}

// verifyCanonicalLoopBindingDoesNotEscape proves that the owner value cannot
// outlive its drop. It is deliberately not a proof that the owner is never
// used: reading or writing the buffer an owner points at is exactly what the
// allocation is for, and the semantic loop-local predicate already sanctions
// such a use. Every mention outside the produce/drop pair must instead be a
// confined element access, which consumes the pointer inside one operation and
// yields nothing that holds it afterwards. Anything else is an escape.
func verifyCanonicalLoopBindingDoesNotEscape(
	fn Function,
	valueID string,
	typeName string,
	window canonicalLoopOwnerWindowV1,
	bodyID string,
	bodyOrder map[string]int,
) error {
	for _, op := range fn.Ops {
		if op.ID == window.produceOpID || op.ID == window.dropOpID {
			continue
		}
		if !releaseOperationValuesContain(valueID, op.Inputs) &&
			!releaseOperationValuesContain(valueID, op.Outputs) {
			continue
		}
		if canonicalLoopOwnerUseIsConfinedV1(
			op,
			valueID,
			typeName,
			window,
			bodyID,
			bodyOrder,
		) {
			continue
		}
		return fmt.Errorf(
			"plir verifier: %s loop owner value %q escapes through %s",
			fn.Name,
			valueID,
			op.ID,
		)
	}
	return nil
}

// canonicalLoopOwnerUseIsConfinedV1 reports whether one operation that mentions
// the owner value is provably unable to let that value outlive its drop.
//
// The canonical loop body is straight line, so a position in the body operation
// order is a position in time: an operation between the produce and the drop
// runs after the allocation exists and before it is released, on every path
// through the iteration. Three conditions together make the use confined.
//
//  1. The operation sits in the same block as the produce and the drop. A
//     mention from the header, the preheader or the loop exit reaches the owner
//     on an iteration where it is absent.
//  2. Its position is strictly after the produce and strictly before the drop.
//     A mention at or after the drop is a use-after-free; one at or before the
//     produce reads the previous iteration's released buffer.
//  3. Its opcode cannot retain the value, and the value appears only in the
//     element-base operand. This is an allow-list, so an opcode added to PLIR
//     later is rejected until it is classified here by hand.
//
// A mention in the operation outputs is never confined, whatever the opcode: an
// operation that defines the owner value is a re-definition, not a use, and the
// lifecycle proof reasons about exactly one birth.
func canonicalLoopOwnerUseIsConfinedV1(
	op Operation,
	valueID string,
	typeName string,
	window canonicalLoopOwnerWindowV1,
	bodyID string,
	bodyOrder map[string]int,
) bool {
	if op.Block != bodyID {
		return false
	}
	ordinal, exists := bodyOrder[op.ID]
	if !exists || ordinal <= window.produceOrdinal ||
		ordinal >= window.dropOrdinal {
		return false
	}
	if releaseOperationValuesContain(valueID, op.Outputs) {
		return false
	}
	if !canonicalLoopConfinedOwnerOpcodeV1(op.Kind) {
		return false
	}
	// Both confined opcodes are emitted with exactly the element base and the
	// element index, in that order. Requiring the shape rather than scanning
	// for the value keeps the proof fail-closed: an operand added to either
	// opcode later fails this test instead of passing unexamined.
	if len(op.Inputs) != 2 ||
		!releaseOperationValueMatches(valueID, op.Inputs[0]) ||
		releaseOperationValueMatches(valueID, op.Inputs[1]) {
		return false
	}
	return canonicalLoopScalarElementOwnerTypeV1(typeName)
}

// canonicalLoopConfinedOwnerOpcodeV1 is the allow-list of operations that may
// mention a loop owner value between its produce and its drop.
//
// OpIndexLoad reads one element out of the buffer the owner points at. The
// pointer is consumed inside the operation and the result is the element, so
// nothing that survives the operation holds the owner.
//
// OpIndexStore writes one element into that buffer. The owner is the
// destination base; the stored element is not an operand of the operation, so
// the operation cannot place the owner anywhere.
//
// Every other opcode is rejected, and the cases below record why so that the
// classification survives the next reader:
//
//	alloc_intent          a second definition of the same owner value
//	aggregate             places the owner in a struct that outlives the drop
//	assign                copies the owner into another local
//	actor_send            hands the owner to another actor
//	call                  a callee may retain the owner
//	closure_capture       a closure holds the owner past the iteration
//	control_flow_boundary unmaterialized CFG; position proves nothing
//	for_slice             unmaterialized loop CFG; position proves nothing
//	global_store          stores the owner into a global
//	guard                 only the header guard is legal, and that is not the body
//	print                 hands the buffer to the runtime with no retention proof
//	release               a second drop of the same owner is a double free
//	return                the owner leaves the function
//	throw                 the owner leaves the function as a payload
//	slice_window          derives an alias that can outlive the owner
//	unsafe_boundary       unconstrained by construction
//
// The default arm rejects, so an opcode introduced after this proof was written
// is denied until someone classifies it here.
func canonicalLoopConfinedOwnerOpcodeV1(kind OperationKind) bool {
	switch kind {
	case OpIndexLoad, OpIndexStore:
		return true
	default:
		return false
	}
}

// canonicalLoopScalarElementOwnerTypeV1 restricts the confined element access
// to owners whose element type is a scalar. An element load from such a buffer
// yields a value, never another owner, so the load cannot hand out a second
// pointer into the allocation. An owner type this list does not name keeps the
// stricter never-used proof.
func canonicalLoopScalarElementOwnerTypeV1(typeName string) bool {
	switch typeName {
	case "[]u8", "[]u16", "[]i32", "[]bool":
		return true
	default:
		return false
	}
}

func sameUniquePLIRIDs(got, want []string) bool {
	if len(got) != len(want) {
		return false
	}
	seen := make(map[string]bool, len(got))
	for _, id := range got {
		if id == "" || seen[id] {
			return false
		}
		seen[id] = true
	}
	for _, id := range want {
		if !seen[id] {
			return false
		}
	}
	return true
}

// canonicalLoopValueEscapesV1 reports whether a value is known to escape. A
// fresh allocation intent carries EscapeConservative until the memory-facts
// pass refines it, so an unrefined state is not evidence of an escape here;
// verifyCanonicalLoopBindingDoesNotEscape supplies the real proof by showing
// that every operation mentioning the owner value is either its own produce,
// its own drop, or a confined element access strictly between the two.
func canonicalLoopValueEscapesV1(value Value) bool {
	switch value.Escape {
	case EscapeNoEscape, EscapeUnknown, EscapeConservative:
		return false
	default:
		return true
	}
}
