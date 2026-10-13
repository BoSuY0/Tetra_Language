package memorypipeline

import (
	"bytes"
	"encoding/json"
	"fmt"
	"maps"
	"reflect"

	"tetra_language/compiler/internal/allocplan"
	"tetra_language/compiler/internal/ir"
	"tetra_language/compiler/internal/memoryfacts"
	"tetra_language/compiler/internal/plir"
)

// The Build seal remembers the exact checked PLIR and logical plan before an
// exported State field can change. It is a refusal and replay boundary, not a
// grant to lower or execute a loop.
type loopCurrentOwnerBuildSealV1 struct {
	state           *State
	plirPointer     *plir.Program
	planPointer     *allocplan.Plan
	graphPointer    *memoryfacts.Graph
	plirCopy        *plir.Program
	planCopy        *allocplan.Plan
	plirWire        []byte
	planWire        []byte
	graphDigest     string
	graphStage      memoryfacts.SourceStage
	programID       string
	target          string
	allocOptions    allocplan.Options
	functionDigests map[string]string
}

func newLoopCurrentOwnerBuildSealV1(s *State) (*loopCurrentOwnerBuildSealV1, error) {
	if s == nil || s.Phase != PhasePlanned || !s.loopCurrentOwnerPhiV1 ||
		s.PLIR == nil || s.Plan == nil || s.Graph == nil ||
		len(s.Plan.LoopCurrentOwnerPhisV1) == 0 {
		return nil, fmt.Errorf("memorypipeline: incomplete loop current owner Build seal")
	}
	if err := allocplan.VerifyReleasePlanForProgram(s.Plan, s.PLIR); err != nil {
		return nil, fmt.Errorf("memorypipeline: loop current owner Build source replay: %w", err)
	}
	plirCopy, plirWire, err := deepCopyGuardedViewPLIRV3(s.PLIR)
	if err != nil {
		return nil, err
	}
	planCopy, planWire, err := deepCopyGuardedViewPlanV3(s.Plan)
	if err != nil {
		return nil, err
	}
	snapshot, err := s.Graph.Snapshot()
	if err != nil {
		return nil, err
	}
	return &loopCurrentOwnerBuildSealV1{
		state: s, plirPointer: s.PLIR, planPointer: s.Plan,
		graphPointer: s.Graph, plirCopy: plirCopy, planCopy: planCopy,
		plirWire: plirWire, planWire: planWire,
		graphDigest: snapshot.Digest(), graphStage: s.Graph.CurrentStage(),
		programID: s.ProgramID, target: s.Target, allocOptions: s.allocOptions,
		functionDigests: maps.Clone(s.functionDigests),
	}, nil
}

func (seal *loopCurrentOwnerBuildSealV1) verify(s *State) error {
	if seal == nil || s == nil || seal.state != s ||
		s.loopCurrentOwnerBuildSealV1 != seal || s.Phase != PhasePlanned ||
		!s.loopCurrentOwnerPhiV1 || s.PLIR != seal.plirPointer ||
		s.Plan != seal.planPointer || s.Graph != seal.graphPointer ||
		s.ProgramID != seal.programID || s.Target != seal.target ||
		s.allocOptions != seal.allocOptions ||
		!reflect.DeepEqual(s.functionDigests, seal.functionDigests) ||
		!reflect.DeepEqual(s.PLIR, seal.plirCopy) ||
		!reflect.DeepEqual(s.Plan, seal.planCopy) ||
		len(s.Plan.LoopCurrentOwnerPhisV1) == 0 {
		return fmt.Errorf("memorypipeline: loop current owner Build seal changed")
	}
	for _, object := range []struct {
		current  any
		retained any
		wire     []byte
	}{
		{s.PLIR, seal.plirCopy, seal.plirWire},
		{s.Plan, seal.planCopy, seal.planWire},
	} {
		current, err := json.Marshal(object.current)
		if err != nil || !bytes.Equal(current, object.wire) {
			return fmt.Errorf("memorypipeline: loop current owner Build wire changed")
		}
		retained, err := json.Marshal(object.retained)
		if err != nil || !bytes.Equal(retained, object.wire) {
			return fmt.Errorf("memorypipeline: retained loop current owner Build wire changed")
		}
	}
	if s.Graph.CurrentStage() != seal.graphStage {
		return fmt.Errorf("memorypipeline: loop current owner Build graph stage changed")
	}
	snapshot, err := s.Graph.Snapshot()
	if err != nil || snapshot.Digest() != seal.graphDigest {
		return fmt.Errorf("memorypipeline: loop current owner Build graph changed")
	}
	return nil
}

// The lower seal is private to a one-shot candidate ApplyLowering. Its typed
// source, graph, complete functions, and main selector remain bound through
// optimization. Even a valid seal does not admit final output.
type loopCurrentOwnerSealV1 struct {
	state                 *State
	build                 *loopCurrentOwnerBuildSealV1
	programID             string
	target                string
	allocOptions          allocplan.Options
	functionDigests       map[string]string
	planPointer           *allocplan.Plan
	plirPointer           *plir.Program
	graphPointer          *memoryfacts.Graph
	planCopy              *allocplan.Plan
	plirCopy              *plir.Program
	planWire              []byte
	plirWire              []byte
	graphDigest           string
	graphStage            memoryfacts.SourceStage
	mainIndex             int
	mainName              string
	functionOrder         []string
	protectedFunctions    map[string][]byte
	protectedCopies       map[string]ir.IRFunc
	committed             bool
	committedGraphPointer *memoryfacts.Graph
	committedGraphDigest  string
	committedGraphStage   memoryfacts.SourceStage
	committedProgramCopy  *ir.IRProgram
	committedProgramWire  []byte
}

func newLoopCurrentOwnerSealV1(
	s *State, plan *allocplan.Plan, graph *memoryfacts.Graph,
	program *ir.IRProgram,
) (*loopCurrentOwnerSealV1, error) {
	if s == nil || s.loopCurrentOwnerBuildSealV1 == nil ||
		plan == nil || graph == nil || program == nil || s.PLIR == nil ||
		len(plan.LoopCurrentOwnerPhysicalV1) == 0 ||
		len(plan.GuardedConsumeViewCFGV3) != 0 {
		return nil, fmt.Errorf("memorypipeline: incomplete loop current owner lower seal")
	}
	if err := s.loopCurrentOwnerBuildSealV1.verify(s); err != nil {
		return nil, err
	}
	if err := allocplan.VerifyLoopCurrentOwnerPhiForPLIRV1(plan, s.PLIR); err != nil {
		return nil, fmt.Errorf("memorypipeline: loop current owner checked source replay: %w", err)
	}
	if err := allocplan.VerifyLoopCurrentOwnerPhysicalIRV1(plan, program); err != nil {
		return nil, fmt.Errorf("memorypipeline: loop current owner physical replay: %w", err)
	}
	if err := verifyLoopCurrentOwnerSourceFunctionV1(s.PLIR, plan, program); err != nil {
		return nil, err
	}
	planCopy, planWire, err := deepCopyGuardedViewPlanV3(plan)
	if err != nil {
		return nil, err
	}
	plirCopy, plirWire, err := deepCopyGuardedViewPLIRV3(s.PLIR)
	if err != nil {
		return nil, err
	}
	snapshot, err := graph.Snapshot()
	if err != nil {
		return nil, err
	}
	seal := &loopCurrentOwnerSealV1{
		state: s, build: s.loopCurrentOwnerBuildSealV1,
		programID: s.ProgramID, target: s.Target,
		allocOptions:    s.allocOptions,
		functionDigests: maps.Clone(s.functionDigests),
		planPointer:     plan, plirPointer: s.PLIR, graphPointer: graph,
		planCopy: planCopy, plirCopy: plirCopy,
		planWire: planWire, plirWire: plirWire,
		graphDigest: snapshot.Digest(), graphStage: graph.CurrentStage(),
		mainIndex: program.MainIndex, mainName: program.MainName,
		functionOrder:      make([]string, 0, len(program.Funcs)),
		protectedFunctions: make(map[string][]byte, len(plan.LoopCurrentOwnerPhysicalV1)),
		protectedCopies:    make(map[string]ir.IRFunc, len(plan.LoopCurrentOwnerPhysicalV1)),
	}
	protectedNames := make(map[string]bool, len(plan.LoopCurrentOwnerPhysicalV1))
	for _, row := range plan.LoopCurrentOwnerPhysicalV1 {
		if protectedNames[row.Function] {
			return nil, fmt.Errorf("memorypipeline: duplicate loop current owner protected function")
		}
		protectedNames[row.Function] = true
	}
	seen := make(map[string]bool, len(program.Funcs))
	for _, fn := range program.Funcs {
		if fn.Name == "" || seen[fn.Name] {
			return nil, fmt.Errorf("memorypipeline: missing or duplicate loop current owner IR function")
		}
		seen[fn.Name] = true
		seal.functionOrder = append(seal.functionOrder, fn.Name)
		if !protectedNames[fn.Name] {
			continue
		}
		copyValue, err := deepCloneGuardedViewValueV3(reflect.ValueOf(&fn),
			make(map[guardedViewClonePointerV3]reflect.Value))
		if err != nil {
			return nil, err
		}
		copy := copyValue.Interface().(*ir.IRFunc)
		if !reflect.DeepEqual(fn, *copy) {
			return nil, fmt.Errorf("memorypipeline: loop current owner IR clone changed")
		}
		wire, err := json.Marshal(fn)
		if err != nil {
			return nil, err
		}
		seal.protectedFunctions[fn.Name] = bytes.Clone(wire)
		seal.protectedCopies[fn.Name] = *copy
	}
	if len(seal.protectedFunctions) != len(protectedNames) {
		return nil, fmt.Errorf("memorypipeline: protected loop current owner function is missing")
	}
	return seal, nil
}

// The physical CFG verifier sees Plan and IR. This additional join checks
// function identity fields against the retained checked PLIR summary before
// a State-issued optimizer ticket can exist.
func verifyLoopCurrentOwnerSourceFunctionV1(
	checked *plir.Program, plan *allocplan.Plan, program *ir.IRProgram,
) error {
	if checked == nil || plan == nil || program == nil ||
		len(plan.LoopCurrentOwnerPhysicalV1) != 1 {
		return fmt.Errorf("memorypipeline: loop current owner source function is missing")
	}
	row := plan.LoopCurrentOwnerPhysicalV1[0]
	var source *plir.Function
	for index := range checked.Funcs {
		fn := &checked.Funcs[index]
		if fn.Module != row.Module || fn.Name != row.Function {
			continue
		}
		if source != nil {
			return fmt.Errorf("memorypipeline: duplicate loop current owner source function")
		}
		source = fn
	}
	var actual *ir.IRFunc
	for index := range program.Funcs {
		fn := &program.Funcs[index]
		if fn.Name == row.Function {
			if actual != nil {
				return fmt.Errorf("memorypipeline: duplicate loop current owner IR function")
			}
			actual = fn
		}
	}
	if source == nil || source.Summary == nil || actual == nil ||
		!source.Summary.RequiresMemDomain ||
		source.Summary.MemoryCallABIContract != plir.MemoryCallABIContractV3 ||
		source.Summary.ContractDigest == "" ||
		source.Summary.LogicalCallABIDigest == "" ||
		actual.ContractDigest != source.Summary.ContractDigest ||
		actual.LogicalCallABIDigest != source.Summary.LogicalCallABIDigest {
		return fmt.Errorf("memorypipeline: loop current owner IR contract differs from checked PLIR")
	}
	return nil
}

func (seal *loopCurrentOwnerSealV1) verifyState(s *State, phase Phase) error {
	if seal == nil || s == nil || seal.state != s ||
		s.loopCurrentOwnerSealV1 != seal || s.Phase != phase ||
		!s.loopCurrentOwnerPhiV1 || s.Plan != seal.planPointer ||
		s.PLIR != seal.plirPointer || s.Plan == nil || s.PLIR == nil ||
		seal.planCopy == nil || seal.plirCopy == nil ||
		len(seal.protectedFunctions) == 0 ||
		len(seal.protectedFunctions) != len(seal.protectedCopies) ||
		s.loopCurrentOwnerBuildSealV1 != seal.build ||
		s.ProgramID != seal.programID || s.Target != seal.target ||
		s.allocOptions != seal.allocOptions ||
		!reflect.DeepEqual(s.functionDigests, seal.functionDigests) {
		return fmt.Errorf("memorypipeline: stale or incomplete loop current owner ticket")
	}
	graphPointer, graphDigest, graphStage := seal.graphPointer,
		seal.graphDigest, seal.graphStage
	if phase == PhaseLowered {
		if seal.committed {
			return fmt.Errorf("memorypipeline: loop current owner ticket was committed")
		}
	} else if phase == PhaseOptimized {
		if !seal.committed {
			return fmt.Errorf("memorypipeline: loop current owner optimized State lacks commit")
		}
		graphPointer, graphDigest, graphStage = seal.committedGraphPointer,
			seal.committedGraphDigest, seal.committedGraphStage
	} else {
		return fmt.Errorf("memorypipeline: unsupported loop current owner optimizer phase %q", phase)
	}
	if s.Graph == nil || s.Graph != graphPointer ||
		s.Graph.CurrentStage() != graphStage || graphDigest == "" {
		return fmt.Errorf("memorypipeline: loop current owner graph identity or stage changed")
	}
	snapshot, err := s.Graph.Snapshot()
	if err != nil || snapshot.Digest() != graphDigest {
		return fmt.Errorf("memorypipeline: loop current owner graph contents changed")
	}
	if !reflect.DeepEqual(s.Plan, seal.planCopy) ||
		!reflect.DeepEqual(s.PLIR, seal.plirCopy) {
		return fmt.Errorf("memorypipeline: loop current owner typed source State changed")
	}
	for _, object := range []struct {
		current  any
		retained any
		wire     []byte
	}{
		{s.Plan, seal.planCopy, seal.planWire},
		{s.PLIR, seal.plirCopy, seal.plirWire},
	} {
		current, err := json.Marshal(object.current)
		if err != nil || !bytes.Equal(current, object.wire) {
			return fmt.Errorf("memorypipeline: loop current owner source wire changed")
		}
		retained, err := json.Marshal(object.retained)
		if err != nil || !bytes.Equal(retained, object.wire) {
			return fmt.Errorf("memorypipeline: retained loop current owner source changed")
		}
	}
	return nil
}

func (seal *loopCurrentOwnerSealV1) verifyProgram(program *ir.IRProgram) error {
	if program == nil || len(program.Funcs) != len(seal.functionOrder) ||
		program.MainIndex != seal.mainIndex || program.MainName != seal.mainName {
		return fmt.Errorf("memorypipeline: loop current owner function inventory or entry changed")
	}
	seen := make(map[string]bool, len(program.Funcs))
	protected := 0
	for index, fn := range program.Funcs {
		if fn.Name != seal.functionOrder[index] || seen[fn.Name] {
			return fmt.Errorf("memorypipeline: loop current owner function order changed")
		}
		seen[fn.Name] = true
		want, found := seal.protectedFunctions[fn.Name]
		if !found {
			continue
		}
		protected++
		wire, err := json.Marshal(fn)
		retained, exists := seal.protectedCopies[fn.Name]
		if err != nil || !exists || !bytes.Equal(wire, want) ||
			!reflect.DeepEqual(fn, retained) {
			return fmt.Errorf("memorypipeline: protected loop current owner function %q changed", fn.Name)
		}
		retainedWire, err := json.Marshal(retained)
		if err != nil || !bytes.Equal(retainedWire, want) {
			return fmt.Errorf("memorypipeline: retained loop current owner function %q changed", fn.Name)
		}
	}
	if protected != len(seal.protectedFunctions) {
		return fmt.Errorf("memorypipeline: protected loop current owner function missing")
	}
	return nil
}

// LoopCurrentOwnerOptimizerTicketV1 is issued only for a one-shot physically
// verified candidate. It preserves bodies; it does not admit final output.
type LoopCurrentOwnerOptimizerTicketV1 struct {
	state *State
	seal  *loopCurrentOwnerSealV1
}

func (s *State) LoopCurrentOwnerOptimizerTicketV1() (*LoopCurrentOwnerOptimizerTicketV1, error) {
	if s == nil || s.Plan == nil {
		return nil, fmt.Errorf("memorypipeline: missing loop current owner optimizer State")
	}
	if !s.loopCurrentOwnerPhiV1 && len(s.Plan.LoopCurrentOwnerPhisV1) == 0 {
		if s.loopCurrentOwnerSealV1 != nil {
			return nil, fmt.Errorf("memorypipeline: loop current owner seal has no checked source")
		}
		return nil, nil
	}
	if s.loopCurrentOwnerSealV1 == nil {
		return nil, fmt.Errorf("memorypipeline: loop current owner physical optimizer seal unavailable")
	}
	ticket := &LoopCurrentOwnerOptimizerTicketV1{state: s, seal: s.loopCurrentOwnerSealV1}
	if err := ticket.verifyBoundState(); err != nil {
		return nil, err
	}
	return ticket, nil
}

func (ticket *LoopCurrentOwnerOptimizerTicketV1) verifyBoundState() error {
	if ticket == nil || ticket.seal == nil {
		return fmt.Errorf("memorypipeline: missing loop current owner optimizer ticket")
	}
	return ticket.seal.verifyState(ticket.state, PhaseLowered)
}

func (ticket *LoopCurrentOwnerOptimizerTicketV1) ProtectsFunction(name string) (bool, error) {
	if err := ticket.verifyBoundState(); err != nil {
		return false, err
	}
	_, found := ticket.seal.protectedFunctions[name]
	return found, nil
}

func (ticket *LoopCurrentOwnerOptimizerTicketV1) VerifyProgram(program *ir.IRProgram) error {
	if err := ticket.verifyBoundState(); err != nil {
		return err
	}
	return ticket.seal.verifyProgram(program)
}

func (s *State) VerifyOptimizedLoopCurrentOwnerProgramV1(program *ir.IRProgram) error {
	if s == nil || s.loopCurrentOwnerSealV1 == nil {
		return fmt.Errorf("memorypipeline: missing committed loop current owner seal")
	}
	if err := s.loopCurrentOwnerSealV1.verifyState(s, PhaseOptimized); err != nil {
		return err
	}
	if err := s.loopCurrentOwnerSealV1.verifyProgram(program); err != nil {
		return err
	}
	return s.loopCurrentOwnerSealV1.verifyCommittedProgramV1(program)
}

func (s *State) ApplyOptimizationWithLoopCurrentOwnerTicketV1(
	ticket *LoopCurrentOwnerOptimizerTicketV1,
	program *ir.IRProgram,
	delta memoryfacts.Delta,
) error {
	if s == nil || ticket == nil || ticket.state != s ||
		ticket.seal != s.loopCurrentOwnerSealV1 {
		return fmt.Errorf("memorypipeline: loop current owner ticket belongs to another State")
	}
	if err := ticket.VerifyProgram(program); err != nil {
		return err
	}
	if s.Graph == nil {
		return fmt.Errorf("memorypipeline: missing loop current owner graph")
	}
	graph := s.Graph.Clone()
	if graph == nil {
		return fmt.Errorf("memorypipeline: missing loop current owner graph clone")
	}
	if delta.Stage == "" {
		delta.Stage = memoryfacts.StageOptimization
	}
	if err := graph.Apply(delta); err != nil {
		return err
	}
	if err := graph.Validate(); err != nil {
		return err
	}
	if err := ticket.VerifyProgram(program); err != nil {
		return err
	}
	snapshot, err := graph.Snapshot()
	if err != nil {
		return err
	}
	programCopy, programWire, err := cloneLoopCurrentOwnerFinalProgramV1(program)
	if err != nil {
		return err
	}
	if err := ticket.VerifyProgram(program); err != nil {
		return err
	}
	if !reflect.DeepEqual(program, programCopy) {
		return fmt.Errorf("memorypipeline: loop current owner final program changed during commit")
	}
	seal := s.loopCurrentOwnerSealV1
	seal.committedGraphPointer = graph
	seal.committedGraphDigest = snapshot.Digest()
	seal.committedGraphStage = graph.CurrentStage()
	seal.committedProgramCopy = programCopy
	seal.committedProgramWire = programWire
	seal.committed = true
	s.Graph = graph
	s.Phase = PhaseOptimized
	return nil
}

func (s *State) SkipOptimizationWithLoopCurrentOwnerTicketV1(
	ticket *LoopCurrentOwnerOptimizerTicketV1,
	program *ir.IRProgram,
) error {
	return s.ApplyOptimizationWithLoopCurrentOwnerTicketV1(
		ticket, program, memoryfacts.Delta{Stage: memoryfacts.StageOptimization},
	)
}
