package lower

import (
	"strings"

	"tetra_language/compiler/internal/callabi"
	"tetra_language/compiler/internal/frontend"
	"tetra_language/compiler/internal/ir"
	"tetra_language/compiler/internal/plir"
	"tetra_language/compiler/internal/releasecontract"
	"tetra_language/compiler/internal/semantics"
)

// throwingOptionalCatchResultBindingV14 returns the canonical binding PLIR
// births at the call of a checked optional catch whose arms are all `none`.
// Only that walk gives the call result a produce binding named by the catch
// result; every other catch walks its call with no target.
func (l *lowerer) throwingOptionalCatchResultBindingV14(
	e *frontend.CatchExpr, call *frontend.CallExpr,
) (canonicalReleaseBinding, bool) {
	if l == nil || l.canonicalRelease == nil || e == nil || call == nil ||
		e.ResultLocal == "" || len(e.Cases) == 0 {
		return canonicalReleaseBinding{}, false
	}
	for _, arm := range e.Cases {
		if _, none := arm.Value.(*frontend.NoneLitExpr); !none || arm.Guard != nil {
			return canonicalReleaseBinding{}, false
		}
	}
	found := canonicalReleaseBinding{}
	matches := 0
	for _, plan := range l.canonicalRelease.expected {
		if plan.Role != plir.ReleaseUseProduce || plan.ActionSource != releaseSource(call.At) {
			continue
		}
		binding := l.canonicalRelease.bindings[plan.BindingID]
		if binding.localName != e.ResultLocal || !binding.composite {
			continue
		}
		found = binding
		matches++
	}
	return found, matches == 1
}

// lowerThrowingOptionalCatchEmptyTokensV14 clears the leaf tokens of that
// binding on an error edge. The arm stores the empty case, so the success
// edge's token never reaches the guarded release; clearing it keeps the
// token lane exact on every edge into the join.
func (l *lowerer) lowerThrowingOptionalCatchEmptyTokensV14(
	e *frontend.CatchExpr, call *frontend.CallExpr, at frontend.Position,
) {
	binding, found := l.throwingOptionalCatchResultBindingV14(e, call)
	if !found {
		return
	}
	for _, leaf := range binding.leaves {
		if leaf.tokenLocal < 0 {
			continue
		}
		l.emit(ir.IRInstr{Kind: ir.IRConstI32, Imm: 0, Pos: at})
		l.emit(ir.IRInstr{Kind: ir.IRStoreLocal, Local: leaf.tokenLocal, Pos: at})
	}
}

// throwingOptionalCatchStoredV14 proves the token lane of the one checked
// optional `none` catch of an explicit-v2 frame from the lowered IR alone.
// The call returns three value slots, one result owner token, one
// payload-free error tag and the status. Both outcomes are walked from the
// call to the binding's first later release use (the move into the declared
// local, which stands right after the catch join):
//
//   - success: the binding's three slots hold the three value slots and the
//     leaf token holds the result token, each copied unchanged;
//   - error: the three slots and the token hold literal zero, the empty case,
//     on every feasible path. The error tag is known to be one of the error
//     enum's ordinals, so a test-chain fallthrough no case matches is
//     infeasible and is not walked.
//
// Between the call and that use only loads, stores, i32 constants, i32
// equality, labels and forward jumps may run, and no value or token slot may
// reach any instruction but a store; anything else refuses.
func (f *canonicalReleaseFunction) throwingOptionalCatchStoredV14(
	fn ir.IRFunc, index int, binding canonicalReleaseBinding,
) bool {
	if f == nil || f.sourceCheckedProgramV1 == nil || !binding.composite ||
		binding.entry || binding.local < 0 || binding.slots != 3 ||
		len(binding.leaves) != 1 || index < 0 || index >= len(fn.Instrs) {
		return false
	}
	leaf := binding.leaves[0]
	if leaf.local != binding.local || leaf.slots != 2 || leaf.tokenLocal < 0 ||
		leaf.tokenLocal >= fn.LocalSlots || binding.local+binding.slots > fn.LocalSlots ||
		leaf.tokenLocal >= binding.local && leaf.tokenLocal < binding.local+binding.slots ||
		leaf.storage != canonicalReleaseStorageAllocation || len(leaf.guards) != 1 ||
		leaf.guards[0].kind != releasecontract.ReleaseGuardOptionalPresent ||
		leaf.guards[0].valueLocal != binding.local+2 {
		return false
	}
	var expr *frontend.CatchExpr
	for _, checked := range f.sourceCheckedProgramV1.Funcs {
		if checked.Name != f.name {
			continue
		}
		found, proved := semantics.ThrowingOptionalCatchTransferV14(
			checked, f.sourceCheckedProgramV1.FuncSigs, f.types,
		)
		if !proved || expr != nil {
			return false
		}
		expr = found
	}
	instr := fn.Instrs[index]
	sig, found := f.sourceCheckedProgramV1.FuncSigs[instr.Name]
	if expr == nil || expr.ResultLocal != binding.localName || instr.Kind != ir.IRCall ||
		!found || sig.ThrowsType == "" || sig.ReturnType != binding.binding.TypeName ||
		sig.ReturnReleaseDescriptor.DescriptorID != binding.binding.DescriptorID {
		return false
	}
	domain, closed := throwingOptionalCatchErrorDomainV14(f.types[sig.ThrowsType])
	if !closed {
		return false
	}
	abi, err := deriveLinuxX64OwnerTokenLoweringABI(instr.Name, sig, f.types,
		f.sourceCheckedProgramV1.ReleaseDescriptors, "linux-x64", true)
	if err != nil || abi == nil || !abi.contract.Throws ||
		abi.contract.ResultValueSlots != 3 || abi.contract.InoutValueSlots != 0 ||
		abi.contract.ErrorValueSlots != 1 ||
		abi.contract.StatusSlot != abi.contract.ResultSlotCount-1 ||
		len(abi.contract.ResultSlots) != abi.contract.ResultSlotCount ||
		instr.RetSlots != abi.contract.ResultSlotCount ||
		instr.ArgSlots != physicalParamSlots(sig.ParamSlots, abi) ||
		instr.CallABIDigest != abi.contract.Digest ||
		instr.LogicalCallABIDigest != abi.contract.LogicalDigest {
		return false
	}
	entry := make([]throwingOptionalCatchValueV14, instr.RetSlots)
	values, token := []int{}, -1
	for slotIndex, slot := range abi.contract.ResultSlots {
		if slot.Slot != slotIndex {
			return false
		}
		switch slot.Kind {
		case callabi.LinuxX64SlotResultValueV2:
			values = append(values, slotIndex)
			entry[slotIndex] = throwingOptionalCatchValueV14{kind: optionalCatchOwnedV14,
				n: int32(slotIndex)}
		case callabi.LinuxX64SlotResultTokenV2:
			if token >= 0 || slot.Token == nil ||
				slot.Token.Site != callabi.OwnerTokenLaneSiteResultV1 ||
				slot.Token.ParamIndex != callabi.OwnerTokenNoParamV1 ||
				slot.Token.Kind != callabi.OwnerTokenLaneAuthorityV1 ||
				strings.ReplaceAll(slot.Token.LeafPath, "/", ".") !=
					strings.ReplaceAll(leaf.path, "/", ".") {
				return false
			}
			token = slotIndex
			entry[slotIndex] = throwingOptionalCatchValueV14{kind: optionalCatchOwnedV14,
				n: int32(slotIndex)}
		case callabi.LinuxX64SlotErrorValueV2:
			entry[slotIndex] = throwingOptionalCatchValueV14{kind: optionalCatchErrorV14}
		case callabi.LinuxX64SlotStatusV2:
			if slotIndex != abi.contract.StatusSlot {
				return false
			}
		default:
			return false
		}
	}
	if len(values) != 3 || token < 0 {
		return false
	}
	stop := -1
	for next := index + 1; next < len(fn.Instrs) && stop < 0; next++ {
		if throwingOptionalCatchUsesBindingV14(fn.Instrs[next], binding.binding.ID) {
			stop = next
		}
	}
	if stop < 0 {
		return false
	}
	want := func(outcome int, locals []throwingOptionalCatchValueV14) bool {
		for offset := 0; offset < 3; offset++ {
			expected := throwingOptionalCatchValueV14{kind: optionalCatchConstV14}
			if outcome == 0 {
				expected = throwingOptionalCatchValueV14{kind: optionalCatchOwnedV14,
					n: int32(values[offset])}
			}
			if locals[binding.local+offset] != expected {
				return false
			}
		}
		expected := throwingOptionalCatchValueV14{kind: optionalCatchConstV14}
		if outcome == 0 {
			expected = throwingOptionalCatchValueV14{kind: optionalCatchOwnedV14,
				n: int32(token)}
		}
		return locals[leaf.tokenLocal] == expected
	}
	for outcome := 0; outcome <= 1; outcome++ {
		stack := append([]throwingOptionalCatchValueV14(nil), entry...)
		stack[abi.contract.StatusSlot] = throwingOptionalCatchValueV14{
			kind: optionalCatchConstV14, n: int32(outcome),
		}
		if !throwingOptionalCatchWalkV14(fn, index+1, stop, stack, domain,
			func(locals []throwingOptionalCatchValueV14) bool {
				return want(outcome, locals)
			}) {
			return false
		}
	}
	return true
}

type throwingOptionalCatchKindV14 uint8

const (
	optionalCatchUnknownV14 throwingOptionalCatchKindV14 = iota
	optionalCatchConstV14
	optionalCatchOwnedV14
	optionalCatchErrorV14
	optionalCatchTestV14
)

// throwingOptionalCatchValueV14 is one abstract stack or local value: an
// i32 constant, a call value or token slot (owned), the error tag, the
// result of comparing the error tag with an ordinal, or unknown.
type throwingOptionalCatchValueV14 struct {
	kind throwingOptionalCatchKindV14
	n    int32
}

func throwingOptionalCatchErrorDomainV14(info *semantics.TypeInfo) (uint64, bool) {
	if info == nil || info.Kind != semantics.TypeEnum || info.SlotCount != 1 ||
		len(info.EnumCases) == 0 {
		return 0, false
	}
	domain := uint64(0)
	for _, variant := range info.EnumCases {
		if len(variant.PayloadTypes) != 0 || variant.Ordinal < 0 || variant.Ordinal >= 64 ||
			domain&(1<<uint(variant.Ordinal)) != 0 {
			return 0, false
		}
		domain |= 1 << uint(variant.Ordinal)
	}
	return domain, true
}

func throwingOptionalCatchUsesBindingV14(instr ir.IRInstr, bindingID string) bool {
	for _, ref := range []ir.IRReleasePlanRefV1{
		instr.ReleasePlan, instr.ReleaseConsumePlan, instr.ReleaseProducePlan,
		instr.ReleaseTransferPlan,
	} {
		if ref.BindingID == bindingID {
			return true
		}
	}
	return false
}

// throwingOptionalCatchWalkV14 walks every feasible path from start to stop
// and asks final about the locals each path reaches stop with. Jumps must go
// forward, so the walk ends; a path past stop, off the end or through any
// other instruction refuses.
func throwingOptionalCatchWalkV14(
	fn ir.IRFunc, start, stop int, stack []throwingOptionalCatchValueV14, domain uint64,
	final func([]throwingOptionalCatchValueV14) bool,
) bool {
	labels := map[int]int{}
	for index, instr := range fn.Instrs {
		if instr.Kind != ir.IRLabel {
			continue
		}
		if _, duplicate := labels[instr.Label]; duplicate {
			return false
		}
		labels[instr.Label] = index
	}
	type path struct {
		index  int
		stack  []throwingOptionalCatchValueV14
		locals []throwingOptionalCatchValueV14
		domain uint64
	}
	pending := []path{{start, stack, make([]throwingOptionalCatchValueV14, fn.LocalSlots), domain}}
	reached, budget := 0, 1<<16
	for len(pending) != 0 {
		current := pending[len(pending)-1]
		pending = pending[:len(pending)-1]
		for {
			budget--
			if budget < 0 || current.index > stop || current.index >= len(fn.Instrs) {
				return false
			}
			if current.index == stop {
				if !final(current.locals) {
					return false
				}
				reached++
				break
			}
			instr := fn.Instrs[current.index]
			pop := func() (throwingOptionalCatchValueV14, bool) {
				if len(current.stack) == 0 {
					return throwingOptionalCatchValueV14{}, false
				}
				value := current.stack[len(current.stack)-1]
				current.stack = current.stack[:len(current.stack)-1]
				return value, true
			}
			target := func() (int, bool) {
				at, found := labels[instr.Label]
				return at, found && at > current.index
			}
			switch instr.Kind {
			case ir.IRLabel:
			case ir.IRConstI32:
				current.stack = append(current.stack, throwingOptionalCatchValueV14{
					kind: optionalCatchConstV14, n: instr.Imm,
				})
			case ir.IRLoadLocal:
				if instr.Local < 0 || instr.Local >= len(current.locals) {
					return false
				}
				current.stack = append(current.stack, current.locals[instr.Local])
			case ir.IRStoreLocal:
				value, ok := pop()
				if !ok || instr.Local < 0 || instr.Local >= len(current.locals) {
					return false
				}
				current.locals = append([]throwingOptionalCatchValueV14(nil),
					current.locals...)
				current.locals[instr.Local] = value
			case ir.IRCmpEqI32:
				right, okRight := pop()
				left, okLeft := pop()
				if !okRight || !okLeft || left.kind == optionalCatchOwnedV14 ||
					right.kind == optionalCatchOwnedV14 {
					return false
				}
				result := throwingOptionalCatchValueV14{}
				switch {
				case left.kind == optionalCatchErrorV14 && right.kind == optionalCatchConstV14:
					result = throwingOptionalCatchValueV14{kind: optionalCatchTestV14, n: right.n}
				case left.kind == optionalCatchConstV14 && right.kind == optionalCatchErrorV14:
					result = throwingOptionalCatchValueV14{kind: optionalCatchTestV14, n: left.n}
				case left.kind == optionalCatchConstV14 && right.kind == optionalCatchConstV14:
					result.kind = optionalCatchConstV14
					if left.n == right.n {
						result.n = 1
					}
				}
				current.stack = append(current.stack, result)
			case ir.IRJmp:
				at, ok := target()
				if !ok {
					return false
				}
				current.index = at
				continue
			case ir.IRJmpIfZero:
				value, ok := pop()
				at, forward := target()
				if !ok || !forward || value.kind == optionalCatchOwnedV14 {
					return false
				}
				taken, falls := current.domain, current.domain
				switch value.kind {
				case optionalCatchConstV14:
					if value.n == 0 {
						falls = 0
					} else {
						taken = 0
					}
				case optionalCatchTestV14:
					bit := uint64(0)
					if value.n >= 0 && value.n < 64 {
						bit = 1 << uint(value.n)
					}
					taken &^= bit
					falls &= bit
				}
				if taken != 0 {
					pending = append(pending, path{
						at, append([]throwingOptionalCatchValueV14(nil), current.stack...),
						current.locals, taken,
					})
				}
				current.domain = falls
			default:
				return false
			}
			if current.domain == 0 {
				break
			}
			current.index++
		}
	}
	return reached != 0
}
