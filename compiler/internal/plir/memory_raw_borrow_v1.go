package plir

import (
	"fmt"
	"strconv"
	"strings"

	"tetra_language/compiler/internal/frontend"
	"tetra_language/compiler/internal/semantics"
)

// RawBorrowV1 binds a pointer projection or alias to a live raw allocation and
// its lexical scope. Parent is empty only for the initial base projection.
type RawBorrowV1 struct {
	BindingID string `json:"binding_id"`
	Scope     string `json:"scope"`
	Parent    string `json:"parent,omitempty"`
}

type RawAccessV1 struct {
	Borrow string `json:"borrow"`
	Scope  string `json:"scope"`
}

func (b *builder) materializeRawAccessV1(call *frontend.CallExpr, target string) bool {
	if !b.canonicalRawTrySourceV1() || !semantics.IsMemoryRawScalarAccessV1(call.Name) ||
		len(call.Args) == 0 || target == "" {
		return false
	}
	id, _, ok := b.rawBorrowValueV1(exprPath(call.Args[0]))
	if !ok {
		return false
	}
	b.addOperation(Operation{
		Kind: OpCall, Source: sourceString(call.At), Inputs: callInputs(call.Args),
		Outputs:      []string{b.ensureCallResultValue(target, call.Name, call.At)},
		CallDispatch: CallDispatchDirect, CallTarget: call.Name,
		RawAccess: &RawAccessV1{Borrow: id, Scope: b.rawBorrowScopeV1()},
	})
	return true
}

func (b *builder) rawBorrowScopeV1() string {
	if len(b.rawBorrowScopes) == 0 {
		return "function"
	}
	return b.rawBorrowScopes[len(b.rawBorrowScopes)-1]
}

func (b *builder) rawBorrowValueV1(path string) (string, RawBorrowV1, bool) {
	for id, borrow := range b.rawBorrowValues {
		if releaseOperationValueMatches(id, path) {
			return id, borrow, true
		}
	}
	return "", RawBorrowV1{}, false
}

func (b *builder) rememberRawBorrowV1(index int, borrow RawBorrowV1) {
	op := &b.ops[index]
	if len(op.Outputs) != 1 {
		b.setReleaseError("plir: raw borrow has no exact pointer output")
		return
	}
	if _, ok := b.values[op.Outputs[0]]; !ok {
		op.Outputs[0] = valueID(ValueLocal, op.Outputs[0])
	}
	op.RawBorrow = &borrow
	if b.rawBorrowValues == nil {
		b.rawBorrowValues = map[string]RawBorrowV1{}
	}
	b.rawBorrowValues[op.Outputs[0]] = borrow
}

func (b *builder) attachRawBorrowCallV1(index int, call *frontend.CallExpr) {
	if !b.canonicalRawTrySourceV1() || len(call.Args) == 0 {
		return
	}
	if call.Name == "core.borrow_raw" {
		binding, ok := b.releaseBindingForValue(exprPath(call.Args[0]))
		if !ok || binding.TypeName != "raw.Allocation" {
			b.setReleaseError("plir: raw borrow has no live allocation binding")
			return
		}
		b.rememberRawBorrowV1(index, RawBorrowV1{BindingID: binding.ID, Scope: b.rawBorrowScopeV1()})
	} else if semantics.IsMemoryRawScalarAccessV1(call.Name) {
		id, _, ok := b.rawBorrowValueV1(exprPath(call.Args[0]))
		if !ok {
			b.setReleaseError("plir: scalar raw access has no allocation-bound pointer")
			return
		}
		b.ops[index].RawAccess = &RawAccessV1{Borrow: id, Scope: b.rawBorrowScopeV1()}
	}
}

func (b *builder) attachRawBorrowAliasV1(index int, expr frontend.Expr) {
	if !b.canonicalRawTrySourceV1() {
		return
	}
	if _, ok := expr.(*frontend.IdentExpr); !ok {
		return
	}
	id, parent, ok := b.rawBorrowValueV1(exprPath(expr))
	if ok {
		b.rememberRawBorrowV1(index, RawBorrowV1{
			BindingID: parent.BindingID, Scope: b.rawBorrowScopeV1(), Parent: id,
		})
	}
}

type rawBorrowStateV1 struct {
	scopes []string
	active map[string]RawBorrowV1
}

func (state rawBorrowStateV1) clone() rawBorrowStateV1 {
	next := rawBorrowStateV1{
		scopes: append([]string(nil), state.scopes...), active: map[string]RawBorrowV1{},
	}
	for id, borrow := range state.active {
		next.active[id] = borrow
	}
	return next
}

func (state *rawBorrowStateV1) verify(
	op Operation, bindings map[string]ReleaseBindingV1, values map[string]Value, live []string,
	definitions map[string]string,
) (bool, error) {
	fail := func(reason string) (bool, error) { return true, fmt.Errorf("raw borrow: %s", reason) }
	scope := state.scopes[len(state.scopes)-1]
	if op.RawBorrow != nil {
		borrow := *op.RawBorrow
		binding := bindings[borrow.BindingID]
		if borrow.Scope != scope || binding.TypeName != "raw.Allocation" ||
			!containsString(live, binding.ID) || len(op.ReleaseUses) != 0 ||
			op.RawAccess != nil || op.RawCall != nil || op.RawMatch != nil || op.CallOutcome != nil ||
			len(op.Inputs) != 1 || len(op.Outputs) != 1 || values[op.Outputs[0]].Type != "ptr" ||
			values[op.Outputs[0]].Kind != ValueLocal || !strings.HasPrefix(op.Outputs[0], "local:") ||
			definitions[op.Outputs[0]] != op.ID {
			return fail("unbound pointer projection")
		}
		for _, owner := range bindings {
			if rawTryOperandsMentionOwnerV1(owner.ValueID, op.Outputs) {
				return fail("pointer publication overwrites an owner")
			}
		}
		if borrow.Parent == "" {
			if op.Kind != OpCall || op.CallTarget != "core.borrow_raw" ||
				op.CallDispatch != CallDispatchDirect ||
				!releaseOperationValueMatches(binding.ValueID, op.Inputs[0]) {
				return fail("projection differs from its owner")
			}
		} else {
			parent, ok := state.active[borrow.Parent]
			if !ok || parent.BindingID != borrow.BindingID || op.Kind != OpAssign ||
				op.CallTarget != "" || op.CallDispatch != "" ||
				!releaseOperationValueMatches(borrow.Parent, op.Inputs[0]) {
				return fail("alias lacks a live lexical parent")
			}
		}
		if _, exists := state.active[op.Outputs[0]]; exists {
			return fail("duplicate pointer publication")
		}
		state.active[op.Outputs[0]] = borrow
		return true, nil
	}
	if op.RawAccess != nil {
		access := op.RawAccess
		borrow, ok := state.active[access.Borrow]
		if !ok || access.Scope != scope || !containsString(live, borrow.BindingID) ||
			op.Kind != OpCall || op.CallDispatch != CallDispatchDirect ||
			!semantics.IsMemoryRawScalarAccessV1(op.CallTarget) || len(op.ReleaseUses) != 0 ||
			op.RawCall != nil || op.RawMatch != nil || op.CallOutcome != nil || len(op.Outputs) != 1 {
			return fail("access lacks a live lexical owner")
		}
		inputs, result := 2, "i32"
		if op.CallTarget == "core.store_i32" || op.CallTarget == "core.store_u8" {
			inputs = 3
		}
		if op.CallTarget == "core.load_u8" || op.CallTarget == "core.store_u8" {
			result = "u8"
		}
		if len(op.Inputs) != inputs || values[op.Outputs[0]].Type != result ||
			!releaseOperationValueMatches(access.Borrow, op.Inputs[0]) {
			return fail("access signature differs")
		}
		for _, binding := range bindings {
			if rawTryOperandsMentionOwnerV1(binding.ValueID, op.Inputs[1:]) ||
				rawTryOperandsMentionOwnerV1(binding.ValueID, op.Outputs) {
				return fail("owner escapes through an access operand")
			}
		}
		for id := range definitions {
			if rawTryOperandsMentionOwnerV1(id, op.Inputs[1:]) ||
				rawTryOperandsMentionOwnerV1(id, op.Outputs) {
				return fail("pointer escapes through an access operand")
			}
		}
		if !rawAccessNamedScalarV1(op.Inputs[inputs-1], "cap.mem", values) {
			return fail("access lacks a named memory capability")
		}
		if inputs == 3 && !rawAccessNamedScalarV1(op.Inputs[1], result, values) {
			literal, err := strconv.ParseInt(op.Inputs[1], 10, 32)
			if err != nil || result == "u8" && (literal < 0 || literal > 255) {
				return fail("store lacks a typed scalar or in-range integer literal")
			}
		}
		return true, nil
	}
	for id := range definitions {
		if rawTryOperandsMentionOwnerV1(id, op.Inputs) || rawTryOperandsMentionOwnerV1(id, op.Outputs) {
			return fail("pointer escapes its proved lexical operations")
		}
	}
	if op.Kind == OpUnsafe {
		state.scopes = append(state.scopes, op.Source)
	} else if op.Kind == OpScopeExit {
		if len(state.scopes) < 2 || scope != op.Source {
			return fail("scope exit differs from its entry")
		}
		state.scopes = state.scopes[:len(state.scopes)-1]
		for id, borrow := range state.active {
			if borrow.Scope == op.Source {
				delete(state.active, id)
			}
		}
	}
	return false, nil
}

func rawAccessNamedScalarV1(input, typeName string, values map[string]Value) bool {
	matched := false
	for _, value := range values {
		if !releaseOperationValueMatches(value.ID, input) {
			continue
		}
		if matched || value.Type != typeName {
			return false
		}
		matched = true
	}
	return matched
}
