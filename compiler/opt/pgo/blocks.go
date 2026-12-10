package pgo

import "tetra_language/compiler/ir/model"

// PlaceHotBranches swaps the arms of a single-entry scalar diamond after
// inverting its condition. It only changes the native input copy. The original
// checked IR and proof identities never move. A colder taken edge keeps the
// normal layout; a hot taken edge becomes the fallthrough.
func (p *Profile) PlaceHotBranches(fn ir.IRFunc) ir.IRFunc {
	if !p.Guided() || fn.RequiresMemDomain || fn.RequiresPrivacyContext ||
		len(fn.OwnedParams) != 0 || fn.Policy.HasBudget || fn.Policy.HasConsent {
		return fn
	}
	ins := fn.Instrs
	labels := make(map[int]int)
	users := make(map[int]int)
	for i, in := range ins {
		if in.ProofID != "" || in.BoundsProven || in.HasReleaseAuthorityV1() ||
			in.HasAsyncSuspendPoint || in.Assembly != nil {
			return fn
		}
		switch in.Kind {
		case ir.IRLabel:
			labels[in.Label] = i
		case ir.IRJmp, ir.IRJmpIfZero:
			users[in.Label]++
		}
	}
	var out []ir.IRInstr
	start := 0
	for at, in := range ins {
		if at < start || in.Kind != ir.IRJmpIfZero || users[in.Label] != 1 ||
			!p.PreferTaken(fn.Name, at) {
			continue
		}
		otherwise := labels[in.Label]
		if otherwise < at+2 || ins[otherwise-1].Kind != ir.IRJmp {
			continue
		}
		join := labels[ins[otherwise-1].Label]
		if join <= otherwise+1 || !scalarArm(ins[at+1:otherwise-1]) ||
			!scalarArm(ins[otherwise+1:join]) {
			continue
		}
		if out == nil {
			out = make([]ir.IRInstr, 0, len(ins)+2)
		}
		out = append(out, ins[start:at]...)
		out = append(out, ir.IRInstr{Kind: ir.IRConstI32, Pos: in.Pos},
			ir.IRInstr{Kind: ir.IRCmpEqI32, Pos: in.Pos}, in)
		out = append(out, ins[otherwise+1:join]...)
		out = append(out, ins[otherwise-1], ins[otherwise])
		out = append(out, ins[at+1:otherwise-1]...)
		start = join
	}
	if out != nil {
		fn.Instrs = append(out, ins[start:]...)
	}
	return fn
}

func scalarArm(instructions []ir.IRInstr) bool {
	for _, in := range instructions {
		switch in.Kind {
		case ir.IRConstI32, ir.IRConstI64, ir.IRScalar, ir.IRLoadLocal, ir.IRStoreLocal,
			ir.IRAddI32, ir.IRSubI32, ir.IRMulI32, ir.IRReturn:
		default:
			return false
		}
	}
	return true
}
