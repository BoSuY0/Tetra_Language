package memorypipeline

import (
	"fmt"

	"tetra_language/compiler/internal/allocplan"
	"tetra_language/compiler/internal/memoryfacts"
	"tetra_language/compiler/internal/memoryfacts/fromallocplan"
	"tetra_language/compiler/internal/memoryfacts/fromplir"
	"tetra_language/compiler/internal/plir"
	"tetra_language/compiler/internal/semantics"
)

type Phase string

const (
	PhasePLIR      Phase = "plir"
	PhasePlanned   Phase = "planned"
	PhaseLowered   Phase = "lowered"
	PhaseOptimized Phase = "optimized"
	PhaseValidated Phase = "validated"
	PhaseFinal     Phase = "final"
)

type Options struct {
	Target    string
	AllocPlan allocplan.Options
}

type State struct {
	ProgramID string
	Target    string
	PLIR      *plir.Program
	Graph     *memoryfacts.Graph
	Plan      *allocplan.Plan
	Phase     Phase

	allocOptions                allocplan.Options
	functionDigests             map[string]string
	guardedViewSealV3           *guardedConsumeViewSealV3
	loopCurrentOwnerBuildSealV1 *loopCurrentOwnerBuildSealV1
	loopCurrentOwnerSealV1      *loopCurrentOwnerSealV1
	// This refusal-only bit is minted by canonical Build. Exported PLIR and Plan
	// slices cannot erase a checked loop obligation before ApplyLowering.
	loopCurrentOwnerPhiV1    bool
	collectionFieldCleanupV1 bool
	flatOptionalCaptureV4    bool
}

func Build(checked *semantics.CheckedProgram, opt Options) (*State, error) {
	return build(checked, opt, nil, nil)
}

// BuildIncremental rebuilds the canonical graph and allocation plan while
// reusing PLIR functions only for caller-verified unchanged modules.
func BuildIncremental(
	checked *semantics.CheckedProgram,
	opt Options,
	previous *State,
	changedModules map[string]bool,
) (*State, error) {
	if previous == nil || previous.PLIR == nil || previous.Target != opt.Target ||
		previous.allocOptions != opt.AllocPlan {
		return Build(checked, opt)
	}
	return build(checked, opt, previous, changedModules)
}

func build(
	checked *semantics.CheckedProgram,
	opt Options,
	previous *State,
	changedModules map[string]bool,
) (*State, error) {
	if checked == nil {
		return nil, fmt.Errorf("memorypipeline: missing checked program")
	}
	var previousPLIR *plir.Program
	if previous != nil {
		previousPLIR = previous.PLIR
	}
	prog, err := plir.FromCheckedProgramIncremental(checked, previousPLIR, changedModules)
	if err != nil {
		return nil, err
	}
	if err := plir.VerifyProgram(prog); err != nil {
		return nil, plir.ReleaseLifecycleUserDiagnosticV1(err)
	}
	functionDigests, err := incrementalPLIRFunctionDigests(prog, previous, changedModules)
	if err != nil {
		return nil, err
	}
	programID, err := programIDForFunctionDigests(opt.Target, opt.AllocPlan, functionDigests)
	if err != nil {
		return nil, err
	}
	graph, err := fromplir.Build(programID, prog)
	if err != nil {
		return nil, err
	}
	if err := graph.AdvanceTo(memoryfacts.StagePLIR); err != nil {
		return nil, err
	}
	snapshot, err := graph.Snapshot()
	if err != nil {
		return nil, err
	}
	plan, err := allocplan.Build(allocplan.Input{
		Program:  prog,
		Snapshot: snapshot,
		Options:  opt.AllocPlan,
	})
	if err != nil {
		return nil, err
	}
	if err := plan.BindCollectionFieldCleanupsV1(checked, prog); err != nil {
		return nil, err
	}
	if opt.Target == "linux-x64" {
		if err := plan.BindFlatOptionalCapturesV4(checked, prog); err != nil {
			return nil, err
		}
	}
	delta, err := fromallocplan.Delta(prog, plan)
	if err != nil {
		return nil, err
	}
	if err := graph.Apply(delta); err != nil {
		return nil, err
	}
	state := &State{
		ProgramID:       programID,
		Target:          opt.Target,
		PLIR:            prog,
		Graph:           graph,
		Plan:            plan,
		Phase:           PhasePlanned,
		allocOptions:    opt.AllocPlan,
		functionDigests: functionDigests,
		loopCurrentOwnerPhiV1: programHasLoopCurrentOwnerPhiV1(prog) ||
			len(plan.LoopCurrentOwnerPhisV1) != 0,
		collectionFieldCleanupV1: plan.HasCollectionFieldCleanupsV1(),
		flatOptionalCaptureV4:    plan.HasFlatOptionalCapturesV4(),
	}
	if state.loopCurrentOwnerPhiV1 {
		seal, err := newLoopCurrentOwnerBuildSealV1(state)
		if err != nil {
			return nil, err
		}
		state.loopCurrentOwnerBuildSealV1 = seal
	}
	return state, nil
}

func (s *State) CheckCollectionFieldCleanupPlanV1() error {
	if s != nil && s.collectionFieldCleanupV1 && !s.Plan.HasCollectionFieldCleanupsV1() {
		return fmt.Errorf("%w: missing checked cleanup plan", allocplan.ErrCollectionFieldCleanupV1)
	}
	return nil
}

func (s *State) CheckFlatOptionalCapturePlanV4() error {
	if s != nil && s.flatOptionalCaptureV4 && !s.Plan.HasFlatOptionalCapturesV4() {
		return fmt.Errorf("%w: missing checked capture plan", allocplan.ErrFlatOptionalCaptureV4)
	}
	return nil
}

func programHasLoopCurrentOwnerPhiV1(prog *plir.Program) bool {
	if prog == nil {
		return false
	}
	for _, fn := range prog.Funcs {
		if len(fn.LoopCurrentOwnerPhisV1) != 0 {
			return true
		}
	}
	return false
}

// RefuseLoopCurrentOwnerPhysicalV1 is a refusal-only gate. A nil result does
// not attest that an image or a lowering result is safe to execute.
func (s *State) RefuseLoopCurrentOwnerPhysicalV1() error {
	if s == nil {
		return fmt.Errorf("memorypipeline: missing state for loop current owner refusal")
	}
	if s.loopCurrentOwnerPhiV1 || programHasLoopCurrentOwnerPhiV1(s.PLIR) ||
		s.Plan != nil && len(s.Plan.LoopCurrentOwnerPhisV1) != 0 {
		return fmt.Errorf("memorypipeline: loop current owner physical proof is unavailable")
	}
	return nil
}

func (s *State) Snapshot() (memoryfacts.Snapshot, error) {
	graph, err := s.factGraph()
	if err != nil {
		return memoryfacts.Snapshot{}, err
	}
	return graph.Snapshot()
}

// factGraph returns the graph Snapshot reads, or the error Snapshot returns
// before it reads the graph.
func (s *State) factGraph() (*memoryfacts.Graph, error) {
	if s == nil {
		return nil, fmt.Errorf("memorypipeline: nil state")
	}
	if err := s.requirePhaseAtLeast(PhasePLIR); err != nil {
		return nil, err
	}
	if s.Graph == nil {
		return nil, fmt.Errorf("memorypipeline: missing graph")
	}
	return s.Graph, nil
}

func (s *State) requirePhaseAtLeast(phase Phase) error {
	if s == nil {
		return fmt.Errorf("memorypipeline: nil state")
	}
	if !phaseAtLeast(s.Phase, phase) {
		return fmt.Errorf(
			"memorypipeline: phase %q is before required phase %q",
			s.Phase,
			phase,
		)
	}
	return nil
}

func phaseAtLeast(current Phase, required Phase) bool {
	return phaseRank(current) >= phaseRank(required)
}

func phaseRank(phase Phase) int {
	for i, candidate := range []Phase{
		PhasePLIR,
		PhasePlanned,
		PhaseLowered,
		PhaseOptimized,
		PhaseValidated,
		PhaseFinal,
	} {
		if phase == candidate {
			return i
		}
	}
	return -1
}
