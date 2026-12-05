package memorypipeline

import (
	"bytes"
	"encoding/json"
	"fmt"
	"reflect"

	"tetra_language/compiler/internal/allocplan"
	"tetra_language/compiler/internal/ir"
	"tetra_language/compiler/internal/memoryfacts"
	"tetra_language/compiler/internal/plir"
	"tetra_language/internal/strictjson"
)

// guardedConsumeViewSealV3 is private to the one-shot lowering transition.
// No constructor may publish it before checked PLIR replay and the complete
// pre-optimization physical CFG proof succeed.
type guardedConsumeViewSealV3 struct {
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
}

// GuardedConsumeViewOptimizerTicketV3 identifies the State-owned V3 bodies
// that must keep their exact lower-produced IR across every optimizer pass.
// The ticket does not authorize code generation or replace final validation.
type GuardedConsumeViewOptimizerTicketV3 struct {
	state *State
	seal  *guardedConsumeViewSealV3
}

// GuardedConsumeViewOptimizerTicketV3 returns nil only when this State has no
// V3 checked source rows. A V3 row without a completed private seal refuses.
func (s *State) GuardedConsumeViewOptimizerTicketV3() (
	*GuardedConsumeViewOptimizerTicketV3,
	error,
) {
	if s == nil || s.Plan == nil {
		return nil, fmt.Errorf("memorypipeline: missing V3 optimizer State or plan")
	}
	if len(s.Plan.GuardedConsumeViewCFGV3) == 0 {
		if s.guardedViewSealV3 != nil {
			return nil, fmt.Errorf("memorypipeline: V3 optimizer seal has no checked source")
		}
		return nil, nil
	}
	if s.guardedViewSealV3 == nil {
		return nil, fmt.Errorf("memorypipeline: V3 physical optimizer seal is unavailable")
	}
	ticket := &GuardedConsumeViewOptimizerTicketV3{state: s, seal: s.guardedViewSealV3}
	if err := ticket.verifyBoundState(); err != nil {
		return nil, err
	}
	return ticket, nil
}

func (t *GuardedConsumeViewOptimizerTicketV3) verifyBoundState() error {
	if t == nil {
		return fmt.Errorf("memorypipeline: missing V3 optimizer ticket")
	}
	return t.seal.verifyState(t.state, PhaseLowered)
}

func (seal *guardedConsumeViewSealV3) verifyState(s *State, phase Phase) error {
	if seal == nil || s == nil || s.guardedViewSealV3 != seal ||
		s.Phase != phase || s.Plan != seal.planPointer ||
		s.PLIR != seal.plirPointer || s.Plan == nil || s.PLIR == nil ||
		seal.planCopy == nil || seal.plirCopy == nil ||
		len(seal.protectedFunctions) == 0 ||
		len(seal.protectedFunctions) != len(seal.protectedCopies) {
		return fmt.Errorf("memorypipeline: stale or incomplete V3 optimizer ticket")
	}
	graphPointer, graphDigest, graphStage := seal.graphPointer,
		seal.graphDigest, seal.graphStage
	if phase == PhaseLowered {
		if seal.committed {
			return fmt.Errorf("memorypipeline: V3 optimizer ticket was already committed")
		}
	} else if phase == PhaseOptimized {
		if !seal.committed {
			return fmt.Errorf("memorypipeline: V3 optimized State lacks checked commit")
		}
		graphPointer, graphDigest, graphStage = seal.committedGraphPointer,
			seal.committedGraphDigest, seal.committedGraphStage
	} else {
		return fmt.Errorf("memorypipeline: unsupported V3 optimizer phase %q", phase)
	}
	if s.Graph == nil || s.Graph != graphPointer || graphDigest == "" ||
		s.Graph.CurrentStage() != graphStage {
		return fmt.Errorf("memorypipeline: V3 optimizer graph identity or stage changed")
	}
	graphSnapshot, err := s.Graph.Snapshot()
	if err != nil || graphSnapshot.Digest() != graphDigest {
		return fmt.Errorf("memorypipeline: V3 optimizer graph contents changed")
	}
	// The Plan has authority-bearing fields excluded from its JSON wire. Keep
	// exact typed equality as well as the canonical wire comparison below.
	if !reflect.DeepEqual(s.Plan, seal.planCopy) ||
		!reflect.DeepEqual(s.PLIR, seal.plirCopy) {
		return fmt.Errorf("memorypipeline: V3 optimizer typed source State changed")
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
			return fmt.Errorf("memorypipeline: V3 optimizer source State changed")
		}
		retained, err := json.Marshal(object.retained)
		if err != nil || !bytes.Equal(retained, object.wire) {
			return fmt.Errorf("memorypipeline: V3 optimizer source seal changed")
		}
	}
	return nil
}

// ProtectsFunction reports a retained function only after checking the bound
// State. The optimizer must also call VerifyProgram before and after each pass.
func (t *GuardedConsumeViewOptimizerTicketV3) ProtectsFunction(name string) (bool, error) {
	if err := t.verifyBoundState(); err != nil {
		return false, err
	}
	_, found := t.seal.protectedFunctions[name]
	return found, nil
}

// VerifyProgram rejects removal, duplication, reordering, or mutation of a
// protected complete IRFunc. Unprotected functions may change under passes.
func (t *GuardedConsumeViewOptimizerTicketV3) VerifyProgram(program *ir.IRProgram) error {
	if err := t.verifyBoundState(); err != nil {
		return err
	}
	return t.seal.verifyProgram(program)
}

// VerifyOptimizedGuardedConsumeViewProgramV3 is read-only. A repeated build
// may reuse an optimized State only if a newly lowered program retains the
// same protected complete functions and unchanged checked Plan/PLIR origins.
// It does not replay the one-shot optimizer ticket.
func (s *State) VerifyOptimizedGuardedConsumeViewProgramV3(program *ir.IRProgram) error {
	if s == nil || s.guardedViewSealV3 == nil {
		return fmt.Errorf("memorypipeline: missing committed V3 optimizer seal")
	}
	if err := s.guardedViewSealV3.verifyState(s, PhaseOptimized); err != nil {
		return err
	}
	return s.guardedViewSealV3.verifyProgram(program)
}

func (seal *guardedConsumeViewSealV3) verifyProgram(program *ir.IRProgram) error {
	if program == nil || len(program.Funcs) != len(seal.functionOrder) {
		return fmt.Errorf("memorypipeline: V3 optimizer function inventory changed")
	}
	if program.MainIndex != seal.mainIndex || program.MainName != seal.mainName {
		return fmt.Errorf("memorypipeline: V3 optimizer entry function changed")
	}
	seen := make(map[string]bool, len(program.Funcs))
	protected := 0
	for index, fn := range program.Funcs {
		if fn.Name != seal.functionOrder[index] || seen[fn.Name] {
			return fmt.Errorf("memorypipeline: V3 optimizer function order changed")
		}
		seen[fn.Name] = true
		want, found := seal.protectedFunctions[fn.Name]
		if !found {
			continue
		}
		protected++
		wire, err := json.Marshal(fn)
		if err != nil || !bytes.Equal(wire, want) {
			return fmt.Errorf("memorypipeline: protected V3 function %q changed", fn.Name)
		}
		retained, exists := seal.protectedCopies[fn.Name]
		retainedWire, err := json.Marshal(retained)
		if !exists || err != nil || !bytes.Equal(retainedWire, want) {
			return fmt.Errorf("memorypipeline: retained V3 function %q changed", fn.Name)
		}
	}
	if protected != len(seal.protectedFunctions) {
		return fmt.Errorf("memorypipeline: protected V3 function is missing")
	}
	return nil
}

func deepCopyGuardedViewJSONV3[T any](value *T) (*T, []byte, error) {
	if value == nil {
		return nil, nil, fmt.Errorf("memorypipeline: missing V3 seal source")
	}
	wire, err := json.Marshal(value)
	if err != nil {
		return nil, nil, err
	}
	copy := new(T)
	if err := strictjson.Decode(wire, copy, strictjson.DefaultLimits()); err != nil {
		return nil, nil, err
	}
	copyWire, err := json.Marshal(copy)
	if err != nil || !bytes.Equal(copyWire, wire) {
		return nil, nil, fmt.Errorf("memorypipeline: V3 seal source cannot be copied exactly")
	}
	return copy, wire, nil
}

func deepCopyGuardedViewPlanV3(value *allocplan.Plan) (*allocplan.Plan, []byte, error) {
	if value == nil {
		return nil, nil, fmt.Errorf("memorypipeline: missing V3 checked Plan")
	}
	// ClonePlan canonicalizes some nil slices to empty slices. The private seal
	// must retain the exact typed source, including JSON-omitted fields.
	copyValue, err := deepCloneGuardedViewValueV3(reflect.ValueOf(value),
		make(map[guardedViewClonePointerV3]reflect.Value))
	if err != nil {
		return nil, nil, err
	}
	copy := copyValue.Interface().(*allocplan.Plan)
	if !reflect.DeepEqual(value, copy) {
		return nil, nil, fmt.Errorf("memorypipeline: V3 Plan typed clone changed the checked plan")
	}
	wire, err := json.Marshal(value)
	if err != nil {
		return nil, nil, err
	}
	copyWire, err := json.Marshal(copy)
	if err != nil || !bytes.Equal(copyWire, wire) {
		return nil, nil, fmt.Errorf("memorypipeline: V3 Plan typed clone changed its wire")
	}
	return copy, wire, nil
}

type guardedViewClonePointerV3 struct {
	typeOf  reflect.Type
	address uintptr
}

// deepCopyGuardedViewPLIRV3 copies the exact typed graph. PLIR FactKind has a
// string JSON encoding without a matching JSON decoder, so a wire round-trip
// would discard a valid checked program. Only Plan's two private collection
// fields have a typed copier. Other unexported fields and unsupported
// reference kinds fail closed.
func deepCopyGuardedViewPLIRV3(value *plir.Program) (*plir.Program, []byte, error) {
	if value == nil {
		return nil, nil, fmt.Errorf("memorypipeline: missing V3 checked PLIR")
	}
	copyValue, err := deepCloneGuardedViewValueV3(reflect.ValueOf(value),
		make(map[guardedViewClonePointerV3]reflect.Value))
	if err != nil {
		return nil, nil, err
	}
	copy := copyValue.Interface().(*plir.Program)
	if !reflect.DeepEqual(value, copy) {
		return nil, nil, fmt.Errorf("memorypipeline: V3 PLIR typed clone changed the checked program")
	}
	wire, err := json.Marshal(value)
	if err != nil {
		return nil, nil, err
	}
	copyWire, err := json.Marshal(copy)
	if err != nil || !bytes.Equal(copyWire, wire) {
		return nil, nil, fmt.Errorf("memorypipeline: V3 PLIR typed clone changed its wire")
	}
	return copy, wire, nil
}

func deepCloneGuardedViewValueV3(
	value reflect.Value,
	seen map[guardedViewClonePointerV3]reflect.Value,
) (reflect.Value, error) {
	switch value.Kind() {
	case reflect.Pointer:
		if value.IsNil() {
			return reflect.Zero(value.Type()), nil
		}
		key := guardedViewClonePointerV3{value.Type(), value.Pointer()}
		if prior, exists := seen[key]; exists {
			return prior, nil
		}
		copy := reflect.New(value.Type().Elem())
		seen[key] = copy
		element, err := deepCloneGuardedViewValueV3(value.Elem(), seen)
		if err != nil {
			return reflect.Value{}, err
		}
		copy.Elem().Set(element)
		return copy, nil
	case reflect.Interface:
		if value.IsNil() {
			return reflect.Zero(value.Type()), nil
		}
		element, err := deepCloneGuardedViewValueV3(value.Elem(), seen)
		if err != nil {
			return reflect.Value{}, err
		}
		copy := reflect.New(value.Type()).Elem()
		copy.Set(element)
		return copy, nil
	case reflect.Slice:
		if value.IsNil() {
			return reflect.Zero(value.Type()), nil
		}
		copy := reflect.MakeSlice(value.Type(), value.Len(), value.Len())
		for index := 0; index < value.Len(); index++ {
			element, err := deepCloneGuardedViewValueV3(value.Index(index), seen)
			if err != nil {
				return reflect.Value{}, err
			}
			copy.Index(index).Set(element)
		}
		return copy, nil
	case reflect.Array:
		copy := reflect.New(value.Type()).Elem()
		for index := 0; index < value.Len(); index++ {
			element, err := deepCloneGuardedViewValueV3(value.Index(index), seen)
			if err != nil {
				return reflect.Value{}, err
			}
			copy.Index(index).Set(element)
		}
		return copy, nil
	case reflect.Map:
		if value.IsNil() {
			return reflect.Zero(value.Type()), nil
		}
		copy := reflect.MakeMapWithSize(value.Type(), value.Len())
		iterator := value.MapRange()
		for iterator.Next() {
			key := iterator.Key()
			switch key.Kind() {
			case reflect.String, reflect.Int, reflect.Int8, reflect.Int16,
				reflect.Int32, reflect.Int64, reflect.Uint, reflect.Uint8,
				reflect.Uint16, reflect.Uint32, reflect.Uint64, reflect.Bool:
			default:
				return reflect.Value{}, fmt.Errorf("memorypipeline: unsupported V3 PLIR map key %s", key.Type())
			}
			element, err := deepCloneGuardedViewValueV3(iterator.Value(), seen)
			if err != nil {
				return reflect.Value{}, err
			}
			copy.SetMapIndex(key, element)
		}
		return copy, nil
	case reflect.Struct:
		copy := reflect.New(value.Type()).Elem()
		planType := value.Type() == reflect.TypeFor[allocplan.Plan]()
		for index := 0; index < value.NumField(); index++ {
			field := value.Type().Field(index)
			if field.PkgPath != "" {
				if planType && (field.Name == "collectionFieldCleanupsV1" ||
					field.Name == "flatOptionalCapturesV4") {
					continue
				}
				return reflect.Value{}, fmt.Errorf("memorypipeline: unexported V3 PLIR field %s.%s",
					value.Type(), field.Name)
			}
			element, err := deepCloneGuardedViewValueV3(value.Field(index), seen)
			if err != nil {
				return reflect.Value{}, err
			}
			copy.Field(index).Set(element)
		}
		if planType {
			plan := value.Interface().(allocplan.Plan)
			copy.Addr().Interface().(*allocplan.Plan).CopyPrivatePlanStateFrom(&plan)
		}
		return copy, nil
	case reflect.Func, reflect.Chan, reflect.UnsafePointer:
		return reflect.Value{}, fmt.Errorf(
			"memorypipeline: unsupported V3 PLIR reference %s",
			value.Type(),
		)
	default:
		return value, nil
	}
}

// newGuardedConsumeViewSealV3 is called only by the one-shot canonical
// ApplyLowering transition. A checked source row, physical row, complete
// pre-optimization CFG proof, and staged graph must all agree first.
func newGuardedConsumeViewSealV3(
	plan *allocplan.Plan,
	source *plir.Program,
	graph *memoryfacts.Graph,
	program *ir.IRProgram,
) (*guardedConsumeViewSealV3, error) {
	if plan == nil || source == nil || graph == nil || program == nil {
		return nil, fmt.Errorf("memorypipeline: missing V3 seal input")
	}
	if len(plan.GuardedConsumeViewCFGV3) == 0 {
		if len(plan.GuardedConsumeViewPhysicalV3) != 0 {
			return nil, fmt.Errorf("memorypipeline: V3 physical row has no checked source")
		}
		return nil, nil
	}
	if err := allocplan.VerifyGuardedConsumeViewCFGForPLIRV3(plan, source); err != nil {
		return nil, fmt.Errorf("memorypipeline: %w", err)
	}
	if err := allocplan.VerifyGuardedConsumeViewPhysicalIRV3(plan, program); err != nil {
		return nil, fmt.Errorf("memorypipeline: %w", err)
	}
	planCopy, planWire, err := deepCopyGuardedViewPlanV3(plan)
	if err != nil {
		return nil, err
	}
	plirCopy, plirWire, err := deepCopyGuardedViewPLIRV3(source)
	if err != nil {
		return nil, err
	}
	graphSnapshot, err := graph.Snapshot()
	if err != nil {
		return nil, err
	}
	seal := &guardedConsumeViewSealV3{
		planPointer: plan, plirPointer: source, graphPointer: graph,
		planCopy: planCopy, plirCopy: plirCopy,
		planWire: planWire, plirWire: plirWire,
		graphDigest: graphSnapshot.Digest(), graphStage: graph.CurrentStage(),
		mainIndex: program.MainIndex, mainName: program.MainName,
		functionOrder:      make([]string, 0, len(program.Funcs)),
		protectedFunctions: make(map[string][]byte, len(plan.GuardedConsumeViewCFGV3)),
		protectedCopies:    make(map[string]ir.IRFunc, len(plan.GuardedConsumeViewCFGV3)),
	}
	protectedNames := make(map[string]bool, len(plan.GuardedConsumeViewCFGV3))
	for _, row := range plan.GuardedConsumeViewCFGV3 {
		if protectedNames[row.Source.Function] {
			return nil, fmt.Errorf("memorypipeline: duplicate V3 protected function")
		}
		protectedNames[row.Source.Function] = true
	}
	seen := make(map[string]bool, len(program.Funcs))
	for _, fn := range program.Funcs {
		if fn.Name == "" || seen[fn.Name] {
			return nil, fmt.Errorf("memorypipeline: missing or duplicate IR function in V3 seal")
		}
		seen[fn.Name] = true
		seal.functionOrder = append(seal.functionOrder, fn.Name)
		if !protectedNames[fn.Name] {
			continue
		}
		copy, wire, err := deepCopyGuardedViewJSONV3(&fn)
		if err != nil {
			return nil, err
		}
		seal.protectedFunctions[fn.Name] = wire
		seal.protectedCopies[fn.Name] = *copy
	}
	if len(seal.protectedFunctions) != len(plan.GuardedConsumeViewCFGV3) {
		return nil, fmt.Errorf("memorypipeline: V3 source function missing from lower result")
	}
	return seal, nil
}

// ApplyOptimizationWithGuardedConsumeViewTicketV3 is the only V3 optimization
// commit. It publishes the graph and phase only after complete ticket replay.
func (s *State) ApplyOptimizationWithGuardedConsumeViewTicketV3(
	ticket *GuardedConsumeViewOptimizerTicketV3,
	program *ir.IRProgram,
	delta memoryfacts.Delta,
) error {
	if s == nil || ticket == nil || ticket.state != s ||
		ticket.seal != s.guardedViewSealV3 {
		return fmt.Errorf("memorypipeline: V3 optimizer ticket belongs to another State")
	}
	if err := ticket.VerifyProgram(program); err != nil {
		return err
	}
	if s.Graph == nil {
		return fmt.Errorf("memorypipeline: missing V3 optimizer graph")
	}
	graph := s.Graph.Clone()
	if graph == nil {
		return fmt.Errorf("memorypipeline: missing V3 optimizer graph clone")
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
	graphSnapshot, err := graph.Snapshot()
	if err != nil {
		return err
	}
	s.guardedViewSealV3.committedGraphPointer = graph
	s.guardedViewSealV3.committedGraphDigest = graphSnapshot.Digest()
	s.guardedViewSealV3.committedGraphStage = graph.CurrentStage()
	s.guardedViewSealV3.committed = true
	s.Graph = graph
	s.Phase = PhaseOptimized
	return nil
}

func (s *State) SkipOptimizationWithGuardedConsumeViewTicketV3(
	ticket *GuardedConsumeViewOptimizerTicketV3,
	program *ir.IRProgram,
) error {
	return s.ApplyOptimizationWithGuardedConsumeViewTicketV3(
		ticket, program, memoryfacts.Delta{Stage: memoryfacts.StageOptimization},
	)
}
