package lower

import (
	"fmt"
	"reflect"

	"tetra_language/compiler/internal/ir"
)

type canonicalReleaseFunctionShapeV1 struct {
	params    int
	results   int
	sret      bool
	authority []ir.IRInstr
	flow      []canonicalReleaseControlFlowV1
}

type canonicalReleaseControlFlowV1 struct {
	kind      ir.IRInstrKind
	label     int
	authority int
}

// A branch can bypass cleanup without changing any annotated instruction.
// Bind every control-flow edge to its position among the authority events.
// Until a canonical lifecycle rewrite proof exists, even an otherwise valid
// scalar CFG rewrite in a release-bearing function must retain this skeleton.
func canonicalReleaseFlowV1(fn ir.IRFunc) []canonicalReleaseControlFlowV1 {
	var flow []canonicalReleaseControlFlowV1
	authority := 0
	for _, instr := range fn.Instrs {
		if instr.HasReleaseAuthorityV1() {
			authority++
		}
		switch instr.Kind {
		case ir.IRLabel, ir.IRJmp, ir.IRJmpIfZero, ir.IRReturn:
			flow = append(flow, canonicalReleaseControlFlowV1{
				kind: instr.Kind, label: instr.Label, authority: authority,
			})
		}
	}
	return flow
}

func canonicalReleaseFunctionShapesV1(
	program *ir.IRProgram, release *canonicalReleaseProgram,
) map[string]canonicalReleaseFunctionShapeV1 {
	shapes := map[string]canonicalReleaseFunctionShapeV1{}
	if release == nil {
		return shapes
	}
	for _, fn := range program.Funcs {
		f := release.function(fn.Name)
		if f != nil && (len(f.bindings) != 0 || len(f.expected) != 0) {
			shapes[fn.Name] = canonicalReleaseShapeV1(fn)
		}
	}
	return shapes
}

func canonicalReleaseShapeV1(fn ir.IRFunc) canonicalReleaseFunctionShapeV1 {
	return canonicalReleaseFunctionShapeV1{
		params: fn.ParamSlots, results: fn.ReturnSlots,
		sret:      fn.UsesCanonicalSRetV2,
		authority: canonicalReleaseEventsV1(fn), flow: canonicalReleaseFlowV1(fn),
	}
}

func (shape canonicalReleaseFunctionShapeV1) validate(fn ir.IRFunc) error {
	if fn.ParamSlots != shape.params || fn.ReturnSlots != shape.results ||
		fn.UsesCanonicalSRetV2 != shape.sret {
		return fmt.Errorf("lower: final release function %q changed physical ABI", fn.Name)
	}
	if !reflect.DeepEqual(shape.authority, canonicalReleaseEventsV1(fn)) {
		return fmt.Errorf("lower: final release function %q changed authority events", fn.Name)
	}
	if !reflect.DeepEqual(shape.flow, canonicalReleaseFlowV1(fn)) {
		return fmt.Errorf("lower: final release function %q changed lifecycle control flow", fn.Name)
	}
	return nil
}

// VerifyCanonicalReleaseV1 rechecks final IR against the source-bound lowering
// proof. Scalar translation equivalence cannot replace exact lifecycle groups.
// Call this after optimization, including when reusing already optimized IR.
func (r *ProgramResult) VerifyCanonicalReleaseV1() error {
	if r == nil || r.Program == nil || r.releaseVerifier == nil {
		return fmt.Errorf("lower: missing source-bound canonical release verifier")
	}
	seen := map[string]bool{}
	for _, fn := range r.Program.Funcs {
		if seen[fn.Name] {
			return fmt.Errorf("lower: duplicate final function %q", fn.Name)
		}
		seen[fn.Name] = true
		if shape, required := r.releaseShapes[fn.Name]; required {
			if err := shape.validate(fn); err != nil {
				return err
			}
		}
		for _, instr := range fn.Instrs {
			if instr.Kind != ir.IRCall || instr.ReleaseConsumePlan.PlanID != "" ||
				len(instr.ReleaseConsumePlans) != 0 {
				continue
			}
			callee := r.releaseVerifier.function(instr.Name)
			if callee == nil {
				continue
			}
			for _, binding := range callee.bindings {
				if binding.entry {
					return fmt.Errorf("lower: unplanned final ownership call to %q", instr.Name)
				}
			}
		}
		f := r.releaseVerifier.function(fn.Name)
		if f == nil {
			if len(fn.OwnedParams) != 0 {
				return fmt.Errorf("lower: unbound final entry authority in %q", fn.Name)
			}
			for _, instr := range fn.Instrs {
				if instr.HasReleaseAuthorityV1() {
					return fmt.Errorf("lower: unbound final release authority in %q", fn.Name)
				}
			}
			continue
		}
		if err := VerifyFunc(fn); err != nil {
			return err
		}
		if err := f.validateIR(fn); err != nil {
			return err
		}
	}
	for name := range r.releaseShapes {
		if !seen[name] {
			return fmt.Errorf("lower: final program lost release function %q", name)
		}
	}
	return nil
}

func canonicalReleaseEventsV1(fn ir.IRFunc) []ir.IRInstr {
	var events []ir.IRInstr
	for _, instr := range fn.Instrs {
		if instr.HasReleaseAuthorityV1() {
			if instr.ReleaseConsumePlans != nil {
				instr.ReleaseConsumePlans = append([]ir.IRReleasePlanRefV1{}, instr.ReleaseConsumePlans...)
			}
			if instr.Str != nil {
				instr.Str = append([]byte{}, instr.Str...)
			}
			events = append(events, instr)
		}
	}
	return events
}
