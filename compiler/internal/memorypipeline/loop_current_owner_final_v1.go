package memorypipeline

import (
	"bytes"
	"encoding/json"
	"fmt"
	"reflect"

	"tetra_language/compiler/internal/allocplan"
	"tetra_language/compiler/internal/ir"
	"tetra_language/compiler/internal/releasecontract"
)

// LoopCurrentOwnerFinalCapabilityV1 is an opaque reference to a checked,
// one-shot State commit. It carries no caller-created Plan, row, or digest.
// A valid reference remains descriptive until a separate final validator
// proves the actual and summary program. Public final admission stays closed.
type LoopCurrentOwnerFinalCapabilityV1 struct {
	state *State
	seal  *loopCurrentOwnerSealV1
}

// cloneLoopCurrentOwnerFinalProgramV1 retains every typed field, including
// fields omitted by JSON tags. The wire is an independent second comparison.
func cloneLoopCurrentOwnerFinalProgramV1(program *ir.IRProgram) (*ir.IRProgram, []byte, error) {
	if program == nil {
		return nil, nil, fmt.Errorf("memorypipeline: missing loop current owner final program")
	}
	copyValue, err := deepCloneGuardedViewValueV3(reflect.ValueOf(program),
		make(map[guardedViewClonePointerV3]reflect.Value))
	if err != nil {
		return nil, nil, err
	}
	copy, ok := copyValue.Interface().(*ir.IRProgram)
	if !ok || copy == nil || !reflect.DeepEqual(program, copy) {
		return nil, nil, fmt.Errorf("memorypipeline: incomplete loop current owner final clone")
	}
	wire, err := json.Marshal(program)
	if err != nil {
		return nil, nil, err
	}
	retained, err := json.Marshal(copy)
	if err != nil || !bytes.Equal(wire, retained) {
		return nil, nil, fmt.Errorf("memorypipeline: loop current owner final clone wire changed")
	}
	return copy, bytes.Clone(wire), nil
}

func (seal *loopCurrentOwnerSealV1) verifyCommittedProgramV1(program *ir.IRProgram) error {
	if seal == nil || seal.committedProgramCopy == nil ||
		len(seal.committedProgramWire) == 0 || program == nil ||
		!reflect.DeepEqual(program, seal.committedProgramCopy) {
		return fmt.Errorf("memorypipeline: loop current owner complete final program changed")
	}
	for _, object := range []*ir.IRProgram{program, seal.committedProgramCopy} {
		wire, err := json.Marshal(object)
		if err != nil || !bytes.Equal(wire, seal.committedProgramWire) {
			return fmt.Errorf("memorypipeline: loop current owner complete final wire changed")
		}
	}
	return nil
}

// LoopCurrentOwnerFinalCapabilityV1 returns nil only for an ordinary State
// that has no retained loop obligation. A removed public row cannot erase a
// private Build or lower seal. The caller must require a nonnil capability on
// any selected loop route.
func (s *State) LoopCurrentOwnerFinalCapabilityV1(
	actual *ir.IRProgram,
) (*LoopCurrentOwnerFinalCapabilityV1, error) {
	if s == nil || s.Plan == nil {
		return nil, fmt.Errorf("memorypipeline: missing loop current owner final State")
	}
	if !s.loopCurrentOwnerPhiV1 && s.loopCurrentOwnerBuildSealV1 == nil &&
		s.loopCurrentOwnerSealV1 == nil &&
		len(s.Plan.LoopCurrentOwnerPhisV1) == 0 &&
		len(s.Plan.LoopCurrentOwnerPhysicalV1) == 0 &&
		!programHasLoopCurrentOwnerPhiV1(s.PLIR) {
		return nil, nil
	}
	capability := &LoopCurrentOwnerFinalCapabilityV1{
		state: s, seal: s.loopCurrentOwnerSealV1,
	}
	if err := capability.VerifyFinalProgramsV1(s.Plan, actual, actual); err != nil {
		return nil, err
	}
	return capability, nil
}

// VerifyFinalProgramsV1 binds both complete final programs and the exact
// current Plan to the issuing State's immutable committed snapshot. It does
// not replace the independent final allocation/lifetime validator.
func (capability *LoopCurrentOwnerFinalCapabilityV1) VerifyFinalProgramsV1(
	plan *allocplan.Plan, actual, summary *ir.IRProgram,
) error {
	if capability == nil || capability.state == nil || capability.seal == nil {
		return fmt.Errorf("memorypipeline: missing loop current owner final capability")
	}
	s, seal := capability.state, capability.seal
	if s.loopCurrentOwnerSealV1 != seal || seal.state != s ||
		s.loopCurrentOwnerBuildSealV1 == nil || seal.build != s.loopCurrentOwnerBuildSealV1 ||
		plan == nil || plan != s.Plan || s.Target != "linux-x64" ||
		plan.ReleaseABI != releasecontract.ReleaseABIV1 ||
		len(plan.LoopCurrentOwnerPhisV1) != 1 ||
		len(plan.LoopCurrentOwnerPhysicalV1) != 1 {
		return fmt.Errorf("memorypipeline: loop current owner final origin or ABI changed")
	}
	if err := seal.verifyState(s, PhaseOptimized); err != nil {
		return err
	}
	if err := seal.verifyCommittedProgramV1(actual); err != nil {
		return err
	}
	if err := seal.verifyCommittedProgramV1(summary); err != nil {
		return err
	}
	return nil
}
