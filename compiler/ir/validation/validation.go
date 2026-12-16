package validation

import (
	"fmt"
	"strings"

	"tetra_language/compiler/frontend/syntax"
	"tetra_language/compiler/ir/memoryfacts"
	"tetra_language/compiler/ir/model"
	"tetra_language/compiler/ir/plir"
	"tetra_language/compiler/runtime/islandkernel"
	"tetra_language/compiler/runtime/runtimeabi"
)

type Stage string

const (
	StageTypedAST       Stage = "typed_ast"
	StagePLIR           Stage = "plir"
	StageProofFacts     Stage = "proof_facts"
	StageOptimizedIR    Stage = "optimized_ir"
	StageAllocationPlan Stage = "allocation_plan"
	StageMachineIR      Stage = "machine_ir"
	StageABI            Stage = "abi"
	StageObjectSmoke    Stage = "object_smoke"
)

type StageVerifier struct {
	Stage       Stage  `json:"stage"`
	Verifier    string `json:"verifier"`
	Implemented bool   `json:"implemented"`
}

type ProofReport struct {
	RemovedChecks []RemovedCheck `json:"removed_checks,omitempty"`
	LeftChecks    int            `json:"left_checks"`
}

type RemovedCheck struct {
	Function  string     `json:"function"`
	Site      int        `json:"site"`
	Kind      string     `json:"kind"`
	ProofID   string     `json:"proof_id"`
	ProofTerm *ProofTerm `json:"proof_term,omitempty"`
	FactsUsed []string   `json:"facts_used,omitempty"`
	Source    string     `json:"source,omitempty"`
}

type ProofTerm struct {
	ID            string   `json:"id"`
	Kind          string   `json:"kind"`
	SubjectBaseID string   `json:"subject_base_id,omitempty"`
	IndexValueID  string   `json:"index_value_id,omitempty"`
	Operation     string   `json:"operation,omitempty"`
	Range         string   `json:"range,omitempty"`
	IslandID      string   `json:"island_id,omitempty"`
	Epoch         int      `json:"epoch,omitempty"`
	BaseID        string   `json:"base_id,omitempty"`
	Source        string   `json:"source,omitempty"`
	FactsUsed     []string `json:"facts_used,omitempty"`
}

type plirProofUseEvidence struct {
	ProofID string
	OpID    string
	OpKind  plir.OperationKind
	OpNote  string
	Source  string
}

type TranslationReport struct {
	FunctionsCompared   int      `json:"functions_compared"`
	Functions           []string `json:"functions,omitempty"`
	ProofFactsCompared  int      `json:"proof_facts_compared,omitempty"`
	SemanticLocalChecks int      `json:"semantic_local_checks,omitempty"`
	DifferentialSamples int      `json:"differential_samples,omitempty"`
}

type OptimizationMetadataOptions struct {
	PassName                  string
	InputKind                 string
	OutputKind                string
	InputVerifier             string
	OutputVerifier            string
	ValidationStrategy        string
	RequiredFacts             []string
	PreservedFacts            []string
	InvalidatedFacts          []string
	ProofRule                 string
	TranslationValidationHook string
	ReportRows                []string
	NegativeTestMarker        string
	ProfileInputPolicy        string
	ProfileInputDigest        string
	ProfileInputSchemaVersion string
}

type OptimizationValidationMetadata struct {
	SchemaVersion             string            `json:"schema_version"`
	PassName                  string            `json:"pass_name"`
	InputKind                 string            `json:"input_ir_kind"`
	OutputKind                string            `json:"output_ir_kind"`
	InputVerifier             string            `json:"input_verifier"`
	OutputVerifier            string            `json:"output_verifier"`
	ValidationStrategy        string            `json:"validation_strategy"`
	RequiredFacts             []string          `json:"required_facts,omitempty"`
	PreservedFacts            []string          `json:"preserved_facts,omitempty"`
	InvalidatedFacts          []string          `json:"invalidated_facts,omitempty"`
	ProofRule                 string            `json:"proof_rule"`
	TranslationValidationHook string            `json:"translation_validation_hook"`
	ReportRows                []string          `json:"report_rows"`
	NegativeTestMarker        string            `json:"negative_test_marker"`
	ProfileInputPolicy        string            `json:"profile_input_policy"`
	ProfileInputDigest        string            `json:"profile_input_digest,omitempty"`
	ProfileInputSchemaVersion string            `json:"profile_input_schema_version,omitempty"`
	BeforeHash                string            `json:"before_hash"`
	AfterHash                 string            `json:"after_hash"`
	Functions                 []string          `json:"functions"`
	Translation               TranslationReport `json:"translation"`
}

func VerifierMap() []StageVerifier {
	return []StageVerifier{
		{
			Stage:       StageTypedAST,
			Verifier:    "semantics.Check/CheckWorldOpt",
			Implemented: true,
		},
		{Stage: StagePLIR, Verifier: "plir.VerifyProgram", Implemented: true},
		{
			Stage:       StageProofFacts,
			Verifier:    "validation.CheckBoundsProofsWithPLIR",
			Implemented: true,
		},
		{Stage: StageOptimizedIR, Verifier: "lower.VerifyProgram", Implemented: true},
		{
			Stage:       StageAllocationPlan,
			Verifier:    "allocplan.VerifyPlan + validation.ValidateAllocationLowering",
			Implemented: true,
		},
		{Stage: StageMachineIR, Verifier: "machine.VerifyFunction", Implemented: true},
		{
			Stage:       StageABI,
			Verifier:    "x64abi/x86abi classifiers and target tests",
			Implemented: true,
		},
		{
			Stage:       StageObjectSmoke,
			Verifier:    "target smoke validators",
			Implemented: true,
		},
	}
}

func walkBoundsChecks(
	prog *ir.IRProgram, removed func(string, int, *ir.IRInstr) error, kept func(),
) error {
	if prog == nil {
		return fmt.Errorf("proof checker: missing IR program")
	}
	for _, fn := range prog.Funcs {
		for i := range fn.Instrs {
			in := &fn.Instrs[i]
			switch in.Kind {
			case ir.IRIndexLoadI32Unchecked, ir.IRIndexLoadU8Unchecked, ir.IRIndexLoadU16Unchecked:
			case ir.IRIndexStoreI32, ir.IRIndexStoreU8, ir.IRIndexStoreU16:
				if !in.BoundsProven {
					if kept != nil {
						kept()
					}
					continue
				}
			case ir.IRIndexLoadI32, ir.IRIndexLoadU8, ir.IRIndexLoadU16:
				if kept != nil {
					kept()
				}
				continue
			default:
				continue
			}
			if in.ProofID == "" {
				return fmt.Errorf("proof checker: %s instruction %d removes bounds check without proof id",
					fn.Name, i)
			}
			if removed != nil {
				if err := removed(fn.Name, i, in); err != nil {
					return err
				}
			}
		}
	}
	return nil
}

// CheckBoundsProofTags checks for proof IDs without materializing a report.
func CheckBoundsProofTags(prog *ir.IRProgram) error {
	return walkBoundsChecks(prog, nil, nil)
}

func CheckBoundsProofs(prog *ir.IRProgram) (ProofReport, error) {
	var report ProofReport
	err := walkBoundsChecks(prog, func(name string, site int, in *ir.IRInstr) error {
		check := removedCheckAt(name, site, in)
		check.FactsUsed = []string{"index_in_range", "len_stable"}
		report.RemovedChecks = append(report.RemovedChecks, check)
		return nil
	}, func() { report.LeftChecks++ })
	return report, err
}

func removedCheckAt(name string, site int, in *ir.IRInstr) RemovedCheck {
	removed := RemovedCheck{Function: name, Site: site, Kind: boundsKind(in.Kind), ProofID: in.ProofID}
	if in.Pos != (frontend.Position{}) {
		removed.Source = frontend.FormatPos(in.Pos)
	}
	return removed
}

func verifyPLIRBounds(proofProg *plir.Program, needProofs bool) error {
	if proofProg == nil {
		if !needProofs {
			return nil
		}
		return fmt.Errorf("proof checker: missing PLIR program for removed bounds checks")
	}
	if err := plir.VerifyProgram(proofProg); err != nil {
		return fmt.Errorf("proof checker: PLIR proof verification failed: %w", err)
	}
	return nil
}

func CheckBoundsProofsWithPLIR(
	prog *ir.IRProgram, proofProg *plir.Program,
) (ProofReport, error) {
	report, err := CheckBoundsProofs(prog)
	if err != nil {
		return report, err
	}
	if err := verifyPLIRBounds(proofProg, len(report.RemovedChecks) > 0); err != nil {
		return report, err
	}
	if len(report.RemovedChecks) == 0 {
		return report, nil
	}
	wanted := make(map[string]bool)
	for i := range report.RemovedChecks {
		wanted[report.RemovedChecks[i].Function] = true
	}
	guards, terms, uses := collectPLIRProofEvidence(proofProg, wanted)
	for i := range report.RemovedChecks {
		removed := &report.RemovedChecks[i]
		name := removed.Function
		term, err := validateBoundsUse(removed, guards[name], terms[name], uses[name])
		if err != nil {
			return report, err
		}
		removed.ProofTerm = validationProofTermFromProgramIR(term)
	}
	return report, nil
}

func validateBoundsUse(
	removed *RemovedCheck, guards map[string]bool,
	terms map[string]plir.ProofTerm, uses map[string][]plirProofUseEvidence,
) (plir.ProofTerm, error) {
	want := expectedProofOperationForRemovedCheck(*removed)
	if !guards[removed.ProofID] ||
		!proofUsesContainSite(uses[removed.ProofID], want, removed.Source) {
		if proofID, ok := resolveRemovedProofID(
			*removed,
			want,
			guards,
			terms,
			uses,
		); ok {
			removed.ProofID = proofID
		}
	}
	if !guards[removed.ProofID] {
		return plir.ProofTerm{}, fmt.Errorf(
			"proof checker: %s removed bounds check proof id %q not found in PLIR proof guards",
			removed.Function,
			removed.ProofID,
		)
	}
	proofUses := uses[removed.ProofID]
	if len(proofUses) == 0 {
		return plir.ProofTerm{}, fmt.Errorf(
			"proof checker: %s removed bounds check proof id %q has no dominated PLIR proof use",
			removed.Function,
			removed.ProofID,
		)
	}
	term, ok := terms[removed.ProofID]
	if !ok {
		return plir.ProofTerm{}, fmt.Errorf(
			"proof checker: %s removed bounds check proof id %q has no typed proof term",
			removed.Function,
			removed.ProofID,
		)
	}
	if want != "" && term.Operation != want {
		return plir.ProofTerm{}, fmt.Errorf(
			"proof checker: %s removed bounds check proof id %q operation %q does not match %q",
			removed.Function,
			removed.ProofID,
			term.Operation,
			want,
		)
	}
	if want != "" && !proofUsesContainOperation(proofUses, want) {
		return plir.ProofTerm{}, fmt.Errorf(
			"proof checker: %s removed bounds check proof id %q proof use operation does not match %q",
			removed.Function,
			removed.ProofID,
			want,
		)
	}
	if !proofUsesContainSite(proofUses, want, removed.Source) {
		return plir.ProofTerm{}, fmt.Errorf(
			"proof checker: %s proof %q does not authorize the access at %s",
			removed.Function, removed.ProofID, removed.Source)
	}
	proofReq := islandKernelProofRequest(term, want)
	if decision := islandkernel.CanEliminateBoundsCheck(
		proofReq,
	); decision.Decision !=
		islandkernel.Accept {
		return plir.ProofTerm{}, fmt.Errorf(
			"proof checker: %s removed bounds check proof id %q rejected by islandkernel: %s",
			removed.Function,
			removed.ProofID,
			decision.Reason.Code,
		)
	}
	if decision := islandkernel.CanEraseRuntimeCheck(
		proofReq,
	); decision.Decision !=
		islandkernel.Accept {
		return plir.ProofTerm{}, fmt.Errorf(
			"proof checker: %s removed runtime check proof id %q rejected by islandkernel: %s",
			removed.Function,
			removed.ProofID,
			decision.Reason.Code,
		)
	}
	return term, nil
}

// plirOperationEvidence is the part of a PLIR operation that a proof use
// carries into the removed-check comparison.
type plirOperationEvidence struct {
	kind   plir.OperationKind
	note   string
	source string
}

// collectPLIRProofEvidence gathers the proof guards, the proof terms and the
// bounds-check proof uses of the PLIR functions whose name is wanted, keyed by
// function name. Every function of a wanted name contributes, in program
// order, so a later function of the same name overwrites an earlier entry of
// the same ID and a proof use may name an operation of an earlier function of
// its name. A name that no function carries has no entry.
func collectPLIRProofEvidence(
	proofProg *plir.Program,
	wanted map[string]bool,
) (
	map[string]map[string]bool,
	map[string]map[string]plir.ProofTerm,
	map[string]map[string][]plirProofUseEvidence,
) {
	guards := map[string]map[string]bool{}
	terms := map[string]map[string]plir.ProofTerm{}
	ops := map[string]map[string]plirOperationEvidence{}
	uses := map[string]map[string][]plirProofUseEvidence{}
	for index := range proofProg.Funcs {
		fn := &proofProg.Funcs[index]
		if !wanted[fn.Name] {
			continue
		}
		fnGuards, fnTerms := guards[fn.Name], terms[fn.Name]
		fnOps, fnUses := ops[fn.Name], uses[fn.Name]
		if fnGuards == nil {
			fnGuards = make(map[string]bool, len(fn.ProofGuards))
			guards[fn.Name] = fnGuards
		}
		if fnTerms == nil {
			fnTerms = make(map[string]plir.ProofTerm, len(fn.ProofTerms))
			terms[fn.Name] = fnTerms
		}
		if fnOps == nil {
			fnOps = make(map[string]plirOperationEvidence, len(fn.Ops))
			ops[fn.Name] = fnOps
		}
		if fnUses == nil {
			fnUses = map[string][]plirProofUseEvidence{}
			uses[fn.Name] = fnUses
		}
		for guard := range fn.ProofGuards {
			fnGuards[fn.ProofGuards[guard].ID] = true
		}
		for op := range fn.Ops {
			fnOps[fn.Ops[op].ID] = plirOperationEvidence{
				kind:   fn.Ops[op].Kind,
				note:   fn.Ops[op].Note,
				source: fn.Ops[op].Source,
			}
		}
		for term := range fn.ProofTerms {
			fnTerms[fn.ProofTerms[term].ID] = fn.ProofTerms[term]
		}
		for at := range fn.ProofUses {
			use := &fn.ProofUses[at]
			if use.UseKind != "bounds_check" {
				continue
			}
			evidence := plirProofUseEvidence{ProofID: use.ProofID, OpID: use.OpID}
			if use.OpID != "" {
				op := fnOps[use.OpID]
				evidence.OpKind = op.kind
				evidence.OpNote = op.note
				evidence.Source = proofUseSite(use.Source, op.source)
			}
			fnUses[use.ProofID] = append(fnUses[use.ProofID], evidence)
		}
	}
	return guards, terms, uses
}

func resolveRemovedProofID(
	removed RemovedCheck,
	wantOperation string,
	guards map[string]bool,
	terms map[string]plir.ProofTerm,
	uses map[string][]plirProofUseEvidence,
) (string, bool) {
	prefix := removed.ProofID + ":"
	candidate := ""
	for id, term := range terms {
		if !strings.HasPrefix(id, prefix) || !guards[id] {
			continue
		}
		if wantOperation != "" && term.Operation != wantOperation {
			continue
		}
		if !proofUsesContainSite(uses[id], wantOperation, removed.Source) {
			continue
		}
		if candidate != "" {
			return "", false
		}
		candidate = id
	}
	return candidate, candidate != ""
}

func proofUseSite(use, op string) string {
	if use == "" {
		return op
	}
	if op != "" && use != op {
		return ""
	}
	return use
}

func proofUsesContainSite(uses []plirProofUseEvidence, operation string, source string) bool {
	for _, use := range uses {
		if (source == "" || source == use.Source) &&
			(operation == "" || proofUseOperationMatches(use, operation)) {
			return true
		}
	}
	return false
}

func expectedProofOperationForRemovedCheck(removed RemovedCheck) string {
	switch {
	case strings.HasSuffix(removed.Kind, ".load"):
		return "index_load"
	case strings.HasSuffix(removed.Kind, ".store"):
		return "index_store"
	default:
		return ""
	}
}

func proofUsesContainOperation(uses []plirProofUseEvidence, operation string) bool {
	for _, use := range uses {
		if proofUseOperationMatches(use, operation) {
			return true
		}
	}
	return false
}

func proofUseOperationMatches(use plirProofUseEvidence, operation string) bool {
	switch operation {
	case "index_load":
		switch use.OpKind {
		case plir.OpIndexLoad:
			return true
		case plir.OpForSlice:
			return strings.HasPrefix(use.ProofID, "proof:for-collection")
		case plir.OpAllocIntent, plir.OpCall:
			return strings.HasPrefix(use.ProofID, "proof:copy-loop:") &&
				strings.Contains(use.OpNote, "copy")
		default:
			return false
		}
	case "index_store":
		return use.OpKind == plir.OpIndexStore
	default:
		return false
	}
}

func validationProofTermFromProgramIR(term plir.ProofTerm) *ProofTerm {
	return &ProofTerm{
		ID:            term.ID,
		Kind:          term.Kind,
		SubjectBaseID: term.SubjectBaseID,
		IndexValueID:  term.IndexValueID,
		Operation:     term.Operation,
		Range:         term.Range,
		IslandID:      term.IslandID,
		Epoch:         term.Epoch,
		BaseID:        term.BaseID,
		Source:        term.Source,
		FactsUsed:     append([]string(nil), term.FactsUsed...),
	}
}

func islandKernelProofRequest(
	term plir.ProofTerm,
	operation string,
) islandkernel.ProofRequest {
	if operation == "" {
		operation = term.Operation
	}
	baseID := term.SubjectBaseID
	if baseID == "" {
		baseID = term.BaseID
	}
	epoch := uint64(0)
	if term.Epoch > 0 {
		epoch = uint64(term.Epoch)
	}
	return islandkernel.ProofRequest{
		Ref: islandkernel.MemoryRef{
			BaseID:      baseID,
			IslandID:    term.IslandID,
			Epoch:       epoch,
			Provenance:  memoryfacts.ProvenanceSafeOwned,
			UnsafeClass: memoryfacts.UnsafeSafe,
		},
		Proof: islandkernel.Proof{
			ID:            term.ID,
			Kind:          islandKernelProofKind(term),
			SubjectBaseID: baseID,
			IslandID:      term.IslandID,
			Epoch:         epoch,
			Operation:     operation,
			Verified:      true,
		},
		Operation: operation,
	}
}

func islandKernelProofKind(term plir.ProofTerm) memoryfacts.ProofKind {
	switch term.Kind {
	case string(memoryfacts.ProofBounds), "bounds_check":
		return memoryfacts.ProofBounds
	default:
		return memoryfacts.ProofKind(term.Kind)
	}
}

func validationStackEffect(instr ir.IRInstr) (pop int, push int, known bool) {
	return validationStackEffectAt(&instr)
}

// Lifetime walks track values, not aliases to their storage. An untracked
// address could survive an overwrite and invalidate a no-escape proof.
// Accept only direct scratch consumers emitted by the compiler.
func lifetimeStackEffect(code []ir.IRInstr, index int) (int, int, bool) {
	if code[index].Kind == ir.IRLocalAddr && !localScratchConsumer(code[index+1:]) {
		return 0, 0, false
	}
	return validationStackEffectAt(&code[index])
}

func localScratchConsumer(rest []ir.IRInstr) bool {
	if len(rest) == 0 {
		return false
	}
	call := func(i int, name string, slots int) bool {
		return len(rest) > i && rest[i].Kind == ir.IRCall &&
			rest[i].Name == name && rest[i].ArgSlots == slots
	}
	switch rest[0].Kind {
	case ir.IRConstI32:
		return len(rest) >= 2 && rest[0].Imm == 8 && rest[1].Kind == ir.IRZeroize ||
			call(1, runtimeabi.ActorFutureWaitSymbol, 3) ||
			call(1, runtimeabi.ActorFutureCompleteSymbol, 2)
	case ir.IRLoadLocal:
		return len(rest) >= 3 && rest[1].Kind == ir.IRLoadLocal &&
			call(2, runtimeabi.ActorThreadStartSymbol, 3)
	case ir.IRCall:
		return call(0, runtimeabi.ActorChannelOpenSymbol, 1) ||
			call(0, runtimeabi.ActorFutureSelectSymbol, 1) ||
			call(0, runtimeabi.ActorFutureStartSymbol, 1) ||
			rest[0].ArgSlots == 1 && strings.HasPrefix(rest[0].Name, "__tetra_future_start.")
	}
	return false
}

// validationStackEffectAt reads the instruction in place: an instruction is
// large, and the stack walkers ask this once per visited instruction.
func validationStackEffectAt(instr *ir.IRInstr) (pop int, push int, known bool) {
	if pop, push, known := collectionStackEffectV12(instr); known {
		return pop, push, true
	}
	switch instr.Kind {
	case ir.IRZeroize, ir.IRLocalAddr, ir.IRScalar, ir.IRTestBitI64, ir.IRConstI64, ir.IRConstU32,
		ir.IRAddI64, ir.IRSubI64, ir.IRNegI64, ir.IRMulI64, ir.IRDivI64, ir.IRModI64,
		ir.IRCmpLtI64, ir.IRCmpGtI64, ir.IRCmpGeI64, ir.IRCmpLeI64, ir.IRCmpNeI64,
		ir.IRAddU32, ir.IRSubU32, ir.IRMulU32, ir.IRDivU32, ir.IRModU32,
		ir.IRCmpEqU32, ir.IRCmpLtU32, ir.IRCmpGtU32, ir.IRCmpGeU32, ir.IRCmpLeU32, ir.IRCmpNeU32,
		ir.IRI64FromI32, ir.IRI64FromU32, ir.IRI32FromI64Optional, ir.IRI32FromU32Optional,
		ir.IRU32FromI32Optional, ir.IRU32FromI64Optional:
		return ir.StackEffect(instr)
	case ir.IRWrite:
		return 2, 0, true
	case ir.IRStrLit:
		return 0, 2, true
	case ir.IRConstI32, ir.IRLoadLocal, ir.IRLoadGlobal:
		return 0, 1, true
	case ir.IRStoreLocal, ir.IRStoreGlobal:
		return 1, 0, true
	case ir.IRAddI32, ir.IRSubI32, ir.IRCmpEqI32, ir.IRCmpEqI64, ir.IRCmpLtI32,
		ir.IRMulI32, ir.IRDivI32, ir.IRModI32, ir.IRCmpGtI32,
		ir.IRCmpGeI32, ir.IRCmpLeI32, ir.IRCmpNeI32:
		return 2, 1, true
	case ir.IRNegI32:
		return 1, 1, true
	case ir.IRCall:
		return instr.ArgSlots, instr.RetSlots, true
	case ir.IRLabel, ir.IRJmp:
		return 0, 0, true
	case ir.IRJmpIfZero:
		return 1, 0, true
	case ir.IRReturn, ir.IRTrap:
		return 0, 0, true
	case ir.IRAllocBytes, ir.IRIslandNew, ir.IRScopedBufferAlloc:
		return 1, 1, true
	case ir.IRMakeSliceU8, ir.IRMakeSliceU16, ir.IRMakeSliceI32,
		ir.IRStackSliceU8, ir.IRStackSliceU16, ir.IRStackSliceI32,
		ir.IRRegionMakeSliceU8, ir.IRRegionMakeSliceU16, ir.IRRegionMakeSliceI32:
		return 1, 2, true
	case ir.IRRegionEnter, ir.IRRegionReset:
		return 0, 0, true
	case ir.IRRawSliceFromParts:
		return instr.RawSliceInputSlots(), 2, true
	case ir.IRSliceWindow:
		return 4, 2, true
	case ir.IRSlicePrefix, ir.IRSliceSuffix:
		return 3, 2, true
	case ir.IRIndexLoadI32, ir.IRIndexLoadU8, ir.IRIndexLoadU16,
		ir.IRIndexLoadI32Unchecked, ir.IRIndexLoadU8Unchecked, ir.IRIndexLoadU16Unchecked:
		return 3, 1, true
	case ir.IRIndexStoreI32, ir.IRIndexStoreU8, ir.IRIndexStoreU16:
		return 4, 0, true
	case ir.IRIslandMakeSliceU8, ir.IRIslandMakeSliceU16, ir.IRIslandMakeSliceI32:
		return 2, 2, true
	case ir.IRIslandReset:
		return 1, 1, true
	case ir.IRIslandFree:
		return 1, 0, true
	case ir.IRDropOwned:
		return 1, 1, true
	case ir.IRReleaseAllocation, ir.IRScopedBufferDrop:
		return 1, 0, true
	case ir.IRCapIO, ir.IRCapMem, ir.IRSymAddr:
		return 0, 1, true
	case ir.IRShadowStackToken:
		return 1, 1, true
	case ir.IRMemReadI32, ir.IRMemReadU8, ir.IRMemReadPtr, ir.IRMmioReadI32,
		ir.IRAtomicLoadPtr, ir.IRAtomicLoadI32, ir.IRAtomicLoadI64,
		ir.IRAtomicLoadI8, ir.IRAtomicLoadI16:
		return 2, 1, true
	case ir.IRMemWriteI32,
		ir.IRMemWriteU8,
		ir.IRMemWritePtr,
		ir.IRMemWriteArchPtr,
		ir.IRPtrAdd,
		ir.IRMmioWriteI32,
		ir.IRCtxSwitch,
		ir.IRAtomicStorePtr,
		ir.IRAtomicExchangePtr,
		ir.IRAtomicFetchAddPtr,
		ir.IRAtomicFetchSubPtr,
		ir.IRAtomicFetchAndPtr,
		ir.IRAtomicFetchOrPtr,
		ir.IRAtomicFetchXorPtr,
		ir.IRAtomicStoreI32,
		ir.IRAtomicExchangeI32,
		ir.IRAtomicFetchAddI32,
		ir.IRAtomicFetchSubI32,
		ir.IRAtomicFetchAndI32,
		ir.IRAtomicFetchOrI32,
		ir.IRAtomicFetchXorI32,
		ir.IRAtomicStoreI64,
		ir.IRAtomicExchangeI64,
		ir.IRAtomicFetchAddI64,
		ir.IRAtomicFetchSubI64,
		ir.IRAtomicFetchAndI64,
		ir.IRAtomicFetchOrI64,
		ir.IRAtomicFetchXorI64,
		ir.IRAtomicStoreI8,
		ir.IRAtomicExchangeI8,
		ir.IRAtomicFetchAddI8,
		ir.IRAtomicFetchSubI8,
		ir.IRAtomicFetchAndI8,
		ir.IRAtomicFetchOrI8,
		ir.IRAtomicFetchXorI8,
		ir.IRAtomicStoreI16,
		ir.IRAtomicExchangeI16,
		ir.IRAtomicFetchAddI16,
		ir.IRAtomicFetchSubI16,
		ir.IRAtomicFetchAndI16,
		ir.IRAtomicFetchOrI16,
		ir.IRAtomicFetchXorI16:
		return 3, 1, true
	case ir.IRAtomicCompareExchangePtr,
		ir.IRAtomicCompareExchangeI32,
		ir.IRAtomicCompareExchangeI64,
		ir.IRAtomicCompareExchangeI8,
		ir.IRAtomicCompareExchangeI16:
		return 4, 1, true
	case ir.IRMemReadI32Offset, ir.IRMemReadU8Offset, ir.IRMemReadPtrOffset:
		return 3, 1, true
	case ir.IRMemWriteI32Offset,
		ir.IRMemWriteU8Offset,
		ir.IRMemWritePtrOffset,
		ir.IRMemWriteArchPtrOffset:
		return 4, 1, true
	case ir.IRAtomicFenceSeqCst, ir.IRAtomicFenceRelaxed, ir.IRAtomicFenceAcquire,
		ir.IRAtomicFenceRelease, ir.IRAtomicFenceAcqRel:
		return 0, 0, true
	default:
		return 0, 0, false
	}
}
