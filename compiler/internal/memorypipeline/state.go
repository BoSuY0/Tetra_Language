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

	allocOptions    allocplan.Options
	functionDigests map[string]string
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
	if previous == nil || previous.PLIR == nil || previous.Target != opt.Target || previous.allocOptions != opt.AllocPlan {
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
		return nil, err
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
	delta, err := fromallocplan.Delta(prog, plan)
	if err != nil {
		return nil, err
	}
	if err := graph.Apply(delta); err != nil {
		return nil, err
	}
	return &State{
		ProgramID:       programID,
		Target:          opt.Target,
		PLIR:            prog,
		Graph:           graph,
		Plan:            plan,
		Phase:           PhasePlanned,
		allocOptions:    opt.AllocPlan,
		functionDigests: functionDigests,
	}, nil
}

func (s *State) Snapshot() (memoryfacts.Snapshot, error) {
	if s == nil {
		return memoryfacts.Snapshot{}, fmt.Errorf("memorypipeline: nil state")
	}
	if err := s.requirePhaseAtLeast(PhasePLIR); err != nil {
		return memoryfacts.Snapshot{}, err
	}
	if s.Graph == nil {
		return memoryfacts.Snapshot{}, fmt.Errorf("memorypipeline: missing graph")
	}
	return s.Graph.Snapshot()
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
