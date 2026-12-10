package opt

import (
	"encoding/json"
	"fmt"
	"reflect"
	"sort"
	"strings"
	"tetra_language/compiler/ir/lower"
	"tetra_language/compiler/ir/memoryfacts"
	"tetra_language/compiler/ir/memorypipeline"
	"tetra_language/compiler/ir/model"
	"tetra_language/compiler/ir/validation"
)

type IRKind string

const (
	IRKindStack     IRKind = "stack_ir"
	IRKindOptimized IRKind = "optimized_ir"
	IRKindMachine   IRKind = "machine_ir"
)

type Fact string

const (
	FactIRVerified   Fact = "ir_verified"
	FactBoundsProofs Fact = "bounds_proofs"
	FactLiveness     Fact = "liveness"
)

type ValidationStrategy string

const (
	ValidationTranslation ValidationStrategy = "translation_validation"
)

type ProfileInputPolicy string

const (
	ProfileInputUnused        ProfileInputPolicy = "unused"
	ProfileInputGuidedRewrite ProfileInputPolicy = "guided_rewrite"
)

const (
	VerifierLowerVerifyProgram         = "lower.VerifyProgram"
	VerifierMachineVerifyFunction      = "machine.VerifyFunction"
	TranslationHookValidateTranslation = "validation.ValidateTranslation"
	NegativeTestPassContractV1         = ("compiler/opt/passes/opt_suite_test.go::" +
		"TestManagerRejectsIncompletePassContractEvidence")
)

type ProofRule string

const (
	ProofRulePreserveBoundsProofs              ProofRule = "preserve_bounds_proofs"
	ProofRulePreserveBoundsInvalidateLiveness  ProofRule = "preserve_bounds_proofs_invalidate_liveness"
	ProofRuleInvalidateBoundsProofs            ProofRule = "invalidate_bounds_proofs"
	ProofRuleInvalidateBoundsProofsAndLiveness ProofRule = "invalidate_bounds_proofs_and_liveness"
)

type RewriteCategory string

const (
	RewriteBoundsCheckRemoval   RewriteCategory = "bounds_check_removal"
	RewriteNoAliasRewrite       RewriteCategory = "noalias_rewrite"
	RewriteTrustedAllocation    RewriteCategory = "trusted_allocation"
	RewriteScalarReplacement    RewriteCategory = "scalar_replacement"
	RewriteLICM                 RewriteCategory = "licm"
	RewriteInlineMemoryBoundary RewriteCategory = "inline_memory_boundary"
	RewriteRuntimeCheckErasure  RewriteCategory = "runtime_check_erasure"
)

type DecisionCode string

const (
	DecisionCodeRewriteApplied    DecisionCode = "optimizer:rewrite_applied"
	DecisionCodeProofMissing      DecisionCode = "optimizer:proof_missing"
	DecisionCodeProofMismatched   DecisionCode = "optimizer:proof_mismatched"
	DecisionCodeProofInvalidated  DecisionCode = "optimizer:proof_invalidated"
	DecisionCodeProofUnsafe       DecisionCode = "optimizer:proof_unsafe"
	DecisionCodeProofNotValidated DecisionCode = "optimizer:proof_not_validated"
)

type Pass struct {
	Name                      string
	InputKind                 IRKind
	OutputKind                IRKind
	InputVerifier             string
	OutputVerifier            string
	RequiredFacts             []Fact
	PreservedFacts            []Fact
	InvalidatedFacts          []Fact
	RequiredProofKinds        []memoryfacts.ProofKind
	PreservedProofKinds       []memoryfacts.ProofKind
	InvalidatedProofKinds     []memoryfacts.ProofKind
	ProofRule                 ProofRule
	ValidationStrategy        ValidationStrategy
	TranslationValidationHook string
	ReportOutput              string
	ReportRows                []string
	NegativeTestMarker        string
	ProfileInputPolicy        ProfileInputPolicy
	Run                       func(*PassContext) error
	Decisions                 func() []PassDecision
}

type Manager struct{}

type Options struct {
	OnlyPass     string
	ProfileInput *ProfileCollection
	MemoryFacts  memoryfacts.Snapshot
	OmitDumps    bool
	// OmitReports keeps semantic validation and proof changes while omitting
	// the pass descriptions, dumps and informational facts for the report.
	OmitReports          bool
	GuardedConsumeViewV3 *memorypipeline.GuardedConsumeViewOptimizerTicketV3
	LoopCurrentOwnerV1   *memorypipeline.LoopCurrentOwnerOptimizerTicketV1
}

type Report struct {
	Passes               []PassReport      `json:"passes"`
	MemorySnapshotBefore string            `json:"memory_snapshot_before,omitempty"`
	MemorySnapshotAfter  string            `json:"memory_snapshot_after,omitempty"`
	MemoryDelta          memoryfacts.Delta `json:"memory_delta,omitempty"`
}

type (
	passFactSet              = []Fact
	passProfileInputEvidence = OptimizerProfileInputEvidence
	passTranslationReport    = validation.TranslationReport
	passOptimizationMetadata = validation.OptimizationValidationMetadata
	smCodeRows               = []SpecializationMachineCodeRow
	smCodeWitnesses          = []SpecializationMachineWitness
)

type PassReport struct {
	Name                      string                    `json:"name"`
	InputKind                 IRKind                    `json:"input_ir_kind"`
	OutputKind                IRKind                    `json:"output_ir_kind"`
	InputVerifier             string                    `json:"input_verifier"`
	OutputVerifier            string                    `json:"output_verifier"`
	RequiredFacts             passFactSet               `json:"required_facts,omitempty"`
	PreservedFacts            passFactSet               `json:"preserved_facts,omitempty"`
	InvalidatedFacts          passFactSet               `json:"invalidated_facts,omitempty"`
	RequiredProofKinds        []memoryfacts.ProofKind   `json:"required_proof_kinds,omitempty"`
	PreservedProofKinds       []memoryfacts.ProofKind   `json:"preserved_proof_kinds,omitempty"`
	InvalidatedProofKinds     []memoryfacts.ProofKind   `json:"invalidated_proof_kinds,omitempty"`
	ProofRule                 ProofRule                 `json:"proof_rule"`
	ValidationStrategy        ValidationStrategy        `json:"validation_strategy"`
	TranslationValidationHook string                    `json:"translation_validation_hook"`
	ReportOutput              string                    `json:"report_output"`
	ReportRows                []string                  `json:"report_rows"`
	NegativeTestMarker        string                    `json:"negative_test_marker"`
	ProfileInputPolicy        ProfileInputPolicy        `json:"profile_input_policy"`
	ProfileInput              *passProfileInputEvidence `json:"profile_input,omitempty"`
	BeforeDump                string                    `json:"before_dump"`
	AfterDump                 string                    `json:"after_dump"`
	VerifiedInput             bool                      `json:"verified_input"`
	VerifiedOutput            bool                      `json:"verified_output"`
	VerifiedProofs            bool                      `json:"verified_proofs"`
	TranslationValidated      bool                      `json:"translation_validated,omitempty"`
	TranslationReport         *passTranslationReport    `json:"translation_report,omitempty"`
	ValidationMetadata        *passOptimizationMetadata `json:"validation_metadata,omitempty"`
	Decisions                 []PassDecision            `json:"decisions,omitempty"`
	MemorySnapshotBefore      string                    `json:"memory_snapshot_before,omitempty"`
	MemorySnapshotAfter       string                    `json:"memory_snapshot_after,omitempty"`
	MemoryDelta               memoryfacts.Delta         `json:"memory_delta,omitempty"`
}

type PassDecision struct {
	Action          string          `json:"action"`
	Caller          string          `json:"caller,omitempty"`
	Callee          string          `json:"callee,omitempty"`
	Site            int             `json:"site"`
	Reason          string          `json:"reason"`
	DecisionCode    DecisionCode    `json:"decision_code,omitempty"`
	RewriteCategory RewriteCategory `json:"rewrite_category,omitempty"`
	ProofIDs        []string        `json:"proof_ids,omitempty"`
	ProofFactIDs    []string        `json:"proof_fact_ids,omitempty"`
}

type MemoryContext struct {
	Snapshot memoryfacts.Snapshot
	Enabled  bool
}

type PassContext struct {
	Program              *ir.IRProgram
	PassName             string
	Memory               *MemoryContext
	memoryDelta          memoryfacts.Delta
	guardedConsumeViewV3 *memorypipeline.GuardedConsumeViewOptimizerTicketV3
	loopCurrentOwnerV1   *memorypipeline.LoopCurrentOwnerOptimizerTicketV1
}

func ctxProgram(ctx *PassContext) *ir.IRProgram {
	if ctx == nil {
		return nil
	}
	return ctx.Program
}

func newMemoryContext(snapshot memoryfacts.Snapshot) *MemoryContext {
	enabled := snapshot.ProgramID() != "" || len(snapshot.Facts()) > 0
	return &MemoryContext{Snapshot: snapshot, Enabled: enabled}
}

func (ctx *PassContext) requireMemoryProofs(
	function string,
	proofIDs []string,
	kind memoryfacts.ProofKind,
	category RewriteCategory,
	site int,
) ([]string, *PassDecision, bool) {
	if ctx == nil || ctx.Memory == nil || !ctx.Memory.Enabled {
		return nil, nil, true
	}
	cleanProofIDs := cleanProofIDs(proofIDs)
	if len(cleanProofIDs) == 0 {
		decision := memoryProofDecision(
			function,
			site,
			category,
			DecisionCodeProofMissing,
			nil,
			nil,
			"canonical proof id is required",
		)
		return nil, &decision, false
	}
	proofFactIDs := make([]string, 0, len(cleanProofIDs))
	for _, proofID := range cleanProofIDs {
		proof, ok := ctx.Memory.Snapshot.ResolveProof(memoryfacts.ProofQuery{
			FunctionID: function,
			ProofID:    proofID,
			Kind:       kind,
		})
		if !ok {
			code, factIDs := ctx.Memory.proofFailure(function, proofID, kind)
			decision := memoryProofDecision(
				function,
				site,
				category,
				code,
				[]string{proofID},
				factIDs,
				string(code),
			)
			return proofFactIDs, &decision, false
		}
		proofFactIDs = append(proofFactIDs, string(proof.FactID))
	}
	return proofFactIDs, nil, true
}

func (ctx *PassContext) InvalidateProof(factID memoryfacts.FactID, reason string) {
	if ctx == nil || factID == "" {
		return
	}
	if ctx.memoryDelta.Stage == "" {
		ctx.memoryDelta.Stage = memoryfacts.StageOptimization
	}
	ctx.memoryDelta.Invalidate = append(
		ctx.memoryDelta.Invalidate,
		memoryfacts.Invalidation{
			FactID: factID,
			Reason: strings.TrimSpace(reason),
		},
	)
}

func (m *MemoryContext) proofFailure(
	function string,
	proofID string,
	kind memoryfacts.ProofKind,
) (DecisionCode, []string) {
	if m == nil {
		return DecisionCodeProofMissing, nil
	}
	facts := m.Snapshot.FactsForProof(
		memoryfacts.ProofKey{FunctionID: function, ProofID: proofID},
	)
	if len(facts) == 0 {
		for _, fact := range m.Snapshot.Facts() {
			if fact.ProofID == proofID {
				facts = append(facts, fact)
			}
		}
	}
	if len(facts) == 0 {
		return DecisionCodeProofMissing, nil
	}
	factIDs := make([]string, 0, len(facts))
	code := DecisionCodeProofNotValidated
	for _, fact := range facts {
		factIDs = append(factIDs, string(fact.ID))
		switch {
		case fact.ValidationState == memoryfacts.ValidationInvalidated:
			return DecisionCodeProofInvalidated, factIDs
		case fact.ProofKind != kind:
			code = DecisionCodeProofMismatched
		case fact.ProvenanceClass == memoryfacts.ProvenanceUnsafeUnknown ||
			fact.UnsafeClass == memoryfacts.UnsafeUnknown:
			return DecisionCodeProofUnsafe, factIDs
		case fact.ValidationState != memoryfacts.ValidationPass ||
			strings.TrimSpace(fact.ValidatorName) == "":
			code = DecisionCodeProofNotValidated
		}
	}
	return code, factIDs
}

func memoryProofDecision(
	function string,
	site int,
	category RewriteCategory,
	code DecisionCode,
	proofIDs []string,
	proofFactIDs []string,
	reason string,
) PassDecision {
	return PassDecision{
		Action:          "skipped",
		Caller:          function,
		Site:            site,
		Reason:          reason,
		DecisionCode:    code,
		RewriteCategory: category,
		ProofIDs:        append([]string(nil), proofIDs...),
		ProofFactIDs:    append([]string(nil), proofFactIDs...),
	}
}

func memoryRewriteDecision(
	action string,
	function string,
	site int,
	reason string,
	category RewriteCategory,
	proofIDs []string,
	proofFactIDs []string,
) PassDecision {
	return PassDecision{
		Action:          action,
		Caller:          function,
		Site:            site,
		Reason:          reason,
		DecisionCode:    DecisionCodeRewriteApplied,
		RewriteCategory: category,
		ProofIDs:        append([]string(nil), cleanProofIDs(proofIDs)...),
		ProofFactIDs:    append([]string(nil), cleanStrings(proofFactIDs)...),
	}
}

func cleanProofIDs(ids []string) []string {
	return cleanStrings(ids)
}

func cleanStrings(values []string) []string {
	seen := map[string]struct{}{}
	out := make([]string, 0, len(values))
	for _, value := range values {
		value = strings.TrimSpace(value)
		if value == "" {
			continue
		}
		if _, ok := seen[value]; ok {
			continue
		}
		seen[value] = struct{}{}
		out = append(out, value)
	}
	sort.Strings(out)
	return out
}

func NewManager() Manager {
	return Manager{}
}

func RegisteredPasses() []Pass {
	return []Pass{
		BasicScalarPass(),
		SCCPPass(),
		Mem2RegPass(),
		InlineSmallPurePass(),
		LoopCanonicalizationPass(),
		LICMPureInvariantPass(),
	}
}

// Run is the legacy optimizer entry point for noncanonical tests and callers
// that do not participate in Memory Core evidence. Memory Core v2 production
// paths must use RunWithOptions with Options.MemoryFacts so proof-sensitive
// rewrites are resolved against the canonical memory snapshot.
func (m Manager) Run(prog *ir.IRProgram, passes ...Pass) (Report, error) {
	return m.RunWithOptions(prog, Options{}, passes...)
}

func (m Manager) RunWithOptions(
	prog *ir.IRProgram,
	opt Options,
	passes ...Pass,
) (Report, error) {
	selected, err := selectPassesForRun(opt, passes)
	if err != nil {
		return Report{}, err
	}
	var profileEvidence *OptimizerProfileInputEvidence
	if opt.ProfileInput != nil {
		evidence, err := BuildOptimizerProfileInputEvidence(*opt.ProfileInput)
		if err != nil {
			return Report{}, fmt.Errorf("optimizer profile input: %w", err)
		}
		profileEvidence = &evidence
	}
	return m.runSelected(prog, opt, profileEvidence, selected...)
}

func (m Manager) runSelected(
	prog *ir.IRProgram,
	opt Options,
	profileEvidence *OptimizerProfileInputEvidence,
	passes ...Pass,
) (Report, error) {
	var report Report
	if !opt.OmitReports {
		report.Passes = make([]PassReport, 0, len(passes))
	}
	record := func(row PassReport) {
		if !opt.OmitReports {
			report.Passes = append(report.Passes, row)
		}
	}
	if opt.GuardedConsumeViewV3 != nil && opt.LoopCurrentOwnerV1 != nil {
		return report, fmt.Errorf(
			"mixed V3 view and loop owner optimizer tickets need a separate joint proof",
		)
	}
	if opt.GuardedConsumeViewV3 != nil {
		if err := opt.GuardedConsumeViewV3.VerifyProgram(prog); err != nil {
			return report, fmt.Errorf("V3 guarded consume view optimizer input: %w", err)
		}
	}
	if opt.LoopCurrentOwnerV1 != nil {
		if err := opt.LoopCurrentOwnerV1.VerifyProgram(prog); err != nil {
			return report, fmt.Errorf("loop current owner optimizer input: %w", err)
		}
	}
	memoryCtx := newMemoryContext(opt.MemoryFacts)
	if memoryCtx.Enabled {
		if !opt.OmitReports {
			report.MemorySnapshotBefore = memoryCtx.Snapshot.Digest()
			report.MemorySnapshotAfter = report.MemorySnapshotBefore
		}
		report.MemoryDelta.Stage = memoryfacts.StageOptimization
	}
	// A pass is checked against a copy of the program it was given. The copy is
	// read by the checks of that pass alone, so the next pass copies into the
	// same storage.
	var beforeStorage programCloneStorage
	orderedDevice := collectOrderedDevice(prog)
	for passIndex, pass := range passes {
		if opt.GuardedConsumeViewV3 != nil {
			if err := opt.GuardedConsumeViewV3.VerifyProgram(prog); err != nil {
				return report, fmt.Errorf("%s V3 guarded consume view input: %w", pass.Name, err)
			}
		}
		if opt.LoopCurrentOwnerV1 != nil {
			if err := opt.LoopCurrentOwnerV1.VerifyProgram(prog); err != nil {
				return report, fmt.Errorf("%s loop current owner input: %w", pass.Name, err)
			}
		}
		if err := validatePassMetadata(pass); err != nil {
			return report, err
		}
		row := PassReport{Name: pass.Name}
		if !opt.OmitReports {
			row = newPassReport(pass, profileEvidence)
			if memoryCtx.Enabled {
				row.MemorySnapshotBefore = memoryCtx.Snapshot.Digest()
			}
		}
		if err := lower.VerifyProgram(prog); err != nil {
			return report, fmt.Errorf(
				"%s input verification failed: %w",
				pass.Name,
				err,
			)
		}
		row.VerifiedInput = true
		if !opt.OmitDumps && !opt.OmitReports {
			row.BeforeDump = FormatProgram(prog)
		}
		before := beforeStorage.clone(prog)
		passCtx := &PassContext{
			Program: prog, PassName: pass.Name, Memory: memoryCtx,
			guardedConsumeViewV3: opt.GuardedConsumeViewV3,
			loopCurrentOwnerV1:   opt.LoopCurrentOwnerV1,
		}
		if err := pass.Run(passCtx); err != nil {
			record(row)
			return report, fmt.Errorf("%s failed: %w", pass.Name, err)
		}
		if len(orderedDevice) != 0 {
			if err := verifyOrderedDevice(orderedDevice, prog); err != nil {
				return report, fmt.Errorf("%s: %w", pass.Name, err)
			}
		}
		if opt.GuardedConsumeViewV3 != nil {
			if err := opt.GuardedConsumeViewV3.VerifyProgram(prog); err != nil {
				record(row)
				return report, fmt.Errorf("%s V3 guarded consume view preservation failed: %w", pass.Name, err)
			}
		}
		if opt.LoopCurrentOwnerV1 != nil {
			if err := opt.LoopCurrentOwnerV1.VerifyProgram(prog); err != nil {
				record(row)
				return report, fmt.Errorf("%s loop current owner preservation failed: %w", pass.Name, err)
			}
		}
		if err := validateAsyncSuspendPointPreservation(before, prog); err != nil {
			record(row)
			return report, fmt.Errorf("%s async proof preservation failed: %w", pass.Name, err)
		}
		if pass.Decisions != nil {
			row.Decisions = pass.Decisions()
			if !opt.OmitReports {
				row.Decisions = append([]PassDecision(nil), row.Decisions...)
			}
		}
		row.MemoryDelta = passCtx.memoryDelta
		if err := validateMemoryDecisionEvidence(pass, row, memoryCtx); err != nil {
			record(row)
			return report, fmt.Errorf(
				"%s memory decision evidence failed: %w",
				pass.Name,
				err,
			)
		}
		if !opt.OmitDumps && !opt.OmitReports {
			row.AfterDump = FormatProgram(prog)
		}
		if err := lower.VerifyProgram(prog); err != nil {
			record(row)
			return report, fmt.Errorf(
				"%s output verification failed: %w",
				pass.Name,
				err,
			)
		}
		row.VerifiedOutput = true
		if pass.ValidationStrategy == ValidationTranslation {
			translationReport, err := validation.ValidateTranslation(before, prog)
			if err != nil {
				record(row)
				return report, fmt.Errorf(
					"%s translation validation failed: %w",
					pass.Name,
					err,
				)
			}
			if !opt.OmitReports {
				metadata, err := validation.BuildOptimizationValidationMetadata(
					before,
					prog,
					validation.OptimizationMetadataOptions{
						PassName:                  pass.Name,
						InputKind:                 string(pass.InputKind),
						OutputKind:                string(pass.OutputKind),
						InputVerifier:             pass.InputVerifier,
						OutputVerifier:            pass.OutputVerifier,
						ValidationStrategy:        string(pass.ValidationStrategy),
						RequiredFacts:             factStrings(pass.RequiredFacts),
						PreservedFacts:            factStrings(pass.PreservedFacts),
						InvalidatedFacts:          factStrings(pass.InvalidatedFacts),
						ProofRule:                 string(pass.ProofRule),
						TranslationValidationHook: pass.TranslationValidationHook,
						ReportRows: append(
							[]string(nil),
							pass.ReportRows...),
						NegativeTestMarker: pass.NegativeTestMarker,
						ProfileInputPolicy: string(pass.ProfileInputPolicy),
					},
				)
				if err != nil {
					record(row)
					return report, fmt.Errorf(
						"%s validation metadata failed: %w",
						pass.Name,
						err,
					)
				}
				if profileEvidence != nil {
					metadata.ProfileInputDigest = profileEvidence.Digest
					metadata.ProfileInputSchemaVersion = profileEvidence.SchemaVersion
					if err := validation.ValidateOptimizationValidationMetadata(metadata); err != nil {
						record(row)
						return report, fmt.Errorf(
							"%s validation metadata failed: %w", pass.Name, err,
						)
					}
				}
				row.TranslationValidated = true
				row.TranslationReport = &translationReport
				row.ValidationMetadata = &metadata
			}
		}
		if err := validation.CheckBoundsProofTags(prog); err != nil {
			record(row)
			return report, fmt.Errorf(
				"%s proof verification failed: %w",
				pass.Name,
				err,
			)
		}
		row.VerifiedProofs = true
		if memoryCtx.Enabled {
			passDelta := row.MemoryDelta
			if !opt.OmitReports {
				passDelta = buildOptimizerMemoryDelta(passIndex, row)
			}
			row.MemoryDelta = passDelta
			if len(passDelta.Add)+len(passDelta.Invalidate)+len(passDelta.Attach)+
				len(passDelta.Validate) != 0 {
				nextSnapshot, err := applyOptimizerDeltaToSnapshot(memoryCtx.Snapshot, passDelta)
				if err != nil {
					record(row)
					return report, fmt.Errorf("%s memory delta failed: %w", pass.Name, err)
				}
				memoryCtx.Snapshot = nextSnapshot
				report.MemoryDelta = mergeMemoryDeltas(report.MemoryDelta, passDelta)
			}
			if !opt.OmitReports {
				row.MemorySnapshotAfter = memoryCtx.Snapshot.Digest()
				report.MemorySnapshotAfter = row.MemorySnapshotAfter
			}
		}
		record(row)
	}
	return report, nil
}

func factStrings(facts []Fact) []string {
	out := make([]string, len(facts))
	for i, fact := range facts {
		out[i] = string(fact)
	}
	return out
}

func selectPassesForRun(opt Options, passes []Pass) ([]Pass, error) {
	if opt.OnlyPass == "" {
		return passes, nil
	}
	var selected []Pass
	for _, pass := range passes {
		if pass.Name == opt.OnlyPass {
			selected = append(selected, pass)
		}
	}
	if len(selected) == 0 {
		return nil, fmt.Errorf("optimizer pass %q not found", opt.OnlyPass)
	}
	if len(selected) > 1 {
		return nil, fmt.Errorf("optimizer pass %q is ambiguous", opt.OnlyPass)
	}
	return selected, nil
}

func validatePassMetadata(pass Pass) error {
	return ValidatePassContract(pass)
}

func ValidatePassContract(pass Pass) error {
	if pass.Name == "" {
		return fmt.Errorf("optimizer pass is missing name")
	}
	if pass.InputKind == "" {
		return fmt.Errorf("optimizer pass %q missing input IR kind", pass.Name)
	}
	if pass.OutputKind == "" {
		return fmt.Errorf("optimizer pass %q missing output IR kind", pass.Name)
	}
	if pass.InputVerifier == "" {
		return fmt.Errorf("optimizer pass %q missing input verifier", pass.Name)
	}
	if !supportsVerifier(pass.InputKind, pass.InputVerifier) {
		return fmt.Errorf(
			"optimizer pass %q unsupported input verifier %q for %s",
			pass.Name,
			pass.InputVerifier,
			pass.InputKind,
		)
	}
	if pass.OutputVerifier == "" {
		return fmt.Errorf("optimizer pass %q missing output verifier", pass.Name)
	}
	if !supportsVerifier(pass.OutputKind, pass.OutputVerifier) {
		return fmt.Errorf(
			"optimizer pass %q unsupported output verifier %q for %s",
			pass.Name,
			pass.OutputVerifier,
			pass.OutputKind,
		)
	}
	if pass.ProofRule == "" {
		return fmt.Errorf(
			"optimizer pass %q missing proof preservation or invalidation rule",
			pass.Name,
		)
	}
	if err := validateProofRule(pass); err != nil {
		return err
	}
	if err := validateProofKindMetadata(pass); err != nil {
		return err
	}
	if pass.ValidationStrategy == "" {
		return fmt.Errorf("optimizer pass %q missing validation strategy", pass.Name)
	}
	switch pass.ValidationStrategy {
	case ValidationTranslation:
	default:
		return fmt.Errorf(
			"optimizer pass %q must use translation validation strategy, got %q",
			pass.Name,
			pass.ValidationStrategy,
		)
	}
	if pass.TranslationValidationHook == "" {
		return fmt.Errorf(
			"optimizer pass %q missing translation validation hook",
			pass.Name,
		)
	}
	if pass.TranslationValidationHook != TranslationHookValidateTranslation {
		return fmt.Errorf(
			"optimizer pass %q unsupported translation validation hook %q",
			pass.Name,
			pass.TranslationValidationHook,
		)
	}
	if pass.ReportOutput == "" {
		return fmt.Errorf("optimizer pass %q missing report output", pass.Name)
	}
	if len(pass.ReportRows) == 0 {
		return fmt.Errorf("optimizer pass %q missing report rows", pass.Name)
	}
	for _, row := range RequiredP17ReportRows() {
		if !hasReportRow(pass.ReportRows, row) {
			return fmt.Errorf(
				"optimizer pass %q missing required report row %q",
				pass.Name,
				row,
			)
		}
	}
	if pass.NegativeTestMarker == "" {
		return fmt.Errorf("optimizer pass %q missing negative-test marker", pass.Name)
	}
	if pass.NegativeTestMarker != NegativeTestPassContractV1 {
		return fmt.Errorf(
			"optimizer pass %q unknown negative-test marker %q",
			pass.Name,
			pass.NegativeTestMarker,
		)
	}
	if pass.ProfileInputPolicy == "" {
		return fmt.Errorf("optimizer pass %q missing profile input policy", pass.Name)
	}
	switch pass.ProfileInputPolicy {
	case ProfileInputUnused:
	case ProfileInputGuidedRewrite:
		return fmt.Errorf(
			"optimizer pass %q profile-guided optimizer decisions require dedicated validation",
			pass.Name,
		)
	default:
		return fmt.Errorf(
			"optimizer pass %q unsupported profile input policy %q",
			pass.Name,
			pass.ProfileInputPolicy,
		)
	}
	if pass.Run == nil {
		return fmt.Errorf("optimizer pass %q is missing run function", pass.Name)
	}
	return nil
}

func validateProofKindMetadata(pass Pass) error {
	for _, preserved := range pass.PreservedProofKinds {
		for _, invalidated := range pass.InvalidatedProofKinds {
			if preserved == invalidated {
				return fmt.Errorf(
					"optimizer pass %q cannot preserve and invalidate proof kind %q",
					pass.Name,
					preserved,
				)
			}
		}
	}
	if passMentionsBoundsFacts(pass) &&
		!passMentionsProofKind(pass, memoryfacts.ProofBounds) {
		return fmt.Errorf(
			"optimizer pass %q mentions bounds facts but lacks %q proof kind metadata",
			pass.Name,
			memoryfacts.ProofBounds,
		)
	}
	return nil
}

func passMentionsBoundsFacts(pass Pass) bool {
	return hasFact(pass.RequiredFacts, FactBoundsProofs) ||
		hasFact(pass.PreservedFacts, FactBoundsProofs) ||
		hasFact(pass.InvalidatedFacts, FactBoundsProofs)
}

func passMentionsProofKind(pass Pass, kind memoryfacts.ProofKind) bool {
	for _, candidate := range pass.RequiredProofKinds {
		if candidate == kind {
			return true
		}
	}
	for _, candidate := range pass.PreservedProofKinds {
		if candidate == kind {
			return true
		}
	}
	for _, candidate := range pass.InvalidatedProofKinds {
		if candidate == kind {
			return true
		}
	}
	return false
}

func RequiredP17ReportRows() []string {
	return []string{
		"input_verifier",
		"output_verifier",
		"proof_rule",
		"translation_validation_hook",
		"translation_report",
		"validation_metadata",
		"before_dump",
		"after_dump",
		"profile_input_policy",
	}
}

func validateMemoryDecisionEvidence(
	pass Pass,
	row PassReport,
	memoryCtx *MemoryContext,
) error {
	for _, decision := range row.Decisions {
		if decision.DecisionCode == DecisionCodeRewriteApplied &&
			decision.RewriteCategory != "" &&
			len(cleanProofIDs(decision.ProofIDs)) == 0 {
			return fmt.Errorf(
				"memory rewrite %q at site %d missing proof id",
				decision.RewriteCategory,
				decision.Site,
			)
		}
		if decision.DecisionCode == DecisionCodeRewriteApplied &&
			decision.RewriteCategory != "" &&
			memoryCtx != nil &&
			memoryCtx.Enabled {
			if err := validateCanonicalRewriteProofs(pass, decision, memoryCtx); err != nil {
				return err
			}
		}
	}
	if len(pass.InvalidatedProofKinds) > 0 && performedMemoryRewrite(row.Decisions) &&
		len(row.MemoryDelta.Invalidate) == 0 {
		return fmt.Errorf(
			"invalidating memory rewrite missing memoryfacts invalidation delta",
		)
	}
	return nil
}

func validateCanonicalRewriteProofs(
	pass Pass,
	decision PassDecision,
	memoryCtx *MemoryContext,
) error {
	proofIDs := cleanProofIDs(decision.ProofIDs)
	if len(proofIDs) == 0 {
		return nil
	}
	proofFactIDs := cleanStrings(decision.ProofFactIDs)
	proofFactIDSet := map[string]struct{}{}
	for _, factID := range proofFactIDs {
		proofFactIDSet[factID] = struct{}{}
	}
	kind := canonicalRewriteProofKind(pass, decision)
	for _, proofID := range proofIDs {
		proof, ok := resolveCanonicalRewriteProof(
			memoryCtx,
			decision.Caller,
			proofID,
			kind,
		)
		if !ok {
			return fmt.Errorf(
				"memory rewrite %q at site %d has noncanonical proof id %q",
				decision.RewriteCategory,
				decision.Site,
				proofID,
			)
		}
		if _, ok := proofFactIDSet[string(proof.FactID)]; !ok {
			return fmt.Errorf(
				"memory rewrite %q at site %d missing canonical proof fact id %q",
				decision.RewriteCategory,
				decision.Site,
				proof.FactID,
			)
		}
	}
	return nil
}

func resolveCanonicalRewriteProof(
	memoryCtx *MemoryContext,
	function string,
	proofID string,
	kind memoryfacts.ProofKind,
) (memoryfacts.ProofEvidence, bool) {
	if memoryCtx == nil || !memoryCtx.Enabled {
		return memoryfacts.ProofEvidence{}, false
	}
	if kind != "" {
		return memoryCtx.Snapshot.ResolveProof(memoryfacts.ProofQuery{
			FunctionID: strings.TrimSpace(function),
			ProofID:    proofID,
			Kind:       kind,
		})
	}
	for _, fact := range memoryCtx.Snapshot.FactsForProof(memoryfacts.ProofKey{
		FunctionID: strings.TrimSpace(function),
		ProofID:    proofID,
	}) {
		if fact.ValidationState != memoryfacts.ValidationPass ||
			strings.TrimSpace(fact.ValidatorName) == "" ||
			fact.ProvenanceClass == memoryfacts.ProvenanceUnsafeUnknown ||
			fact.UnsafeClass == memoryfacts.UnsafeUnknown ||
			fact.ProofKind == "" {
			continue
		}
		return memoryfacts.ProofEvidence{
			FactID:        fact.ID,
			ProofID:       fact.ProofID,
			Kind:          fact.ProofKind,
			SubjectBaseID: fact.ProofSubjectBaseID,
			Operation:     fact.ProofOperation,
			IslandID:      fact.IslandID,
			Epoch:         fact.Epoch,
			ValidatorName: fact.ValidatorName,
			SourceStage:   fact.SourceStage,
		}, true
	}
	return memoryfacts.ProofEvidence{}, false
}

func canonicalRewriteProofKind(pass Pass, decision PassDecision) memoryfacts.ProofKind {
	if len(pass.RequiredProofKinds) == 1 {
		return pass.RequiredProofKinds[0]
	}
	switch decision.RewriteCategory {
	case RewriteBoundsCheckRemoval, RewriteLICM, RewriteRuntimeCheckErasure:
		return memoryfacts.ProofBounds
	case RewriteNoAliasRewrite:
		return memoryfacts.ProofNoAlias
	case RewriteTrustedAllocation, RewriteScalarReplacement:
		return memoryfacts.ProofNoEscape
	default:
		return ""
	}
}

func performedMemoryRewrite(decisions []PassDecision) bool {
	for _, decision := range decisions {
		if decision.DecisionCode == DecisionCodeRewriteApplied &&
			decision.RewriteCategory != "" {
			return true
		}
	}
	return false
}

func buildOptimizerMemoryDelta(passIndex int, row PassReport) memoryfacts.Delta {
	delta := memoryfacts.Delta{Stage: memoryfacts.StageOptimization}
	delta.Add = append(delta.Add, optimizerPassFact(passIndex, row))
	for decisionIndex, decision := range row.Decisions {
		if decision.DecisionCode == "" &&
			decision.RewriteCategory == "" &&
			len(decision.ProofIDs) == 0 {
			continue
		}
		delta.Add = append(
			delta.Add,
			optimizerDecisionFact(passIndex, decisionIndex, row, decision),
		)
	}
	delta.Invalidate = append(delta.Invalidate, row.MemoryDelta.Invalidate...)
	return delta
}

func optimizerPassFact(passIndex int, row PassReport) memoryfacts.Fact {
	identity := fmt.Sprintf("optimizer-pass:%03d:%s", passIndex, safeFactPart(row.Name))
	return memoryfacts.Fact{
		ID: memoryfacts.FactID(
			fmt.Sprintf("optimizer:pass:%03d:%s", passIndex, safeFactPart(row.Name)),
		),
		FunctionID:      "",
		SiteID:          identity,
		SourceStage:     memoryfacts.StageOptimization,
		Claim:           memoryfacts.ClaimOptimizerPass,
		ProvenanceClass: memoryfacts.ProvenanceSafeKnown,
		UnsafeClass:     memoryfacts.UnsafeSafe,
		Reason:          row.Name,
	}
}

func optimizerDecisionFact(
	passIndex int,
	decisionIndex int,
	row PassReport,
	decision PassDecision,
) memoryfacts.Fact {
	proofIDs := cleanProofIDs(decision.ProofIDs)
	proofFactIDs := cleanStrings(decision.ProofFactIDs)
	fact := memoryfacts.Fact{
		ID: memoryfacts.FactID(fmt.Sprintf(
			"optimizer:decision:%03d:%03d:%s:%d",
			passIndex,
			decisionIndex,
			safeFactPart(row.Name+"-"+decision.Action),
			decision.Site,
		)),
		FunctionID:      decision.Caller,
		SiteID:          fmt.Sprintf("%d", decision.Site),
		SourceStage:     memoryfacts.StageOptimization,
		Claim:           memoryfacts.ClaimOptimizerDecision,
		ProvenanceClass: memoryfacts.ProvenanceSafeKnown,
		UnsafeClass:     memoryfacts.UnsafeSafe,
		ProofID:         firstString(proofIDs),
		DecisionCode:    string(decision.DecisionCode),
		Reason: fmt.Sprintf(
			"%s site=%d action=%s reason=%s",
			row.Name,
			decision.Site,
			decision.Action,
			decision.Reason,
		),
	}
	if len(proofFactIDs) > 0 {
		fact.ParentFactID = memoryfacts.FactID(proofFactIDs[0])
	}
	if decision.DecisionCode == DecisionCodeProofUnsafe {
		fact.ProvenanceClass = memoryfacts.ProvenanceUnsafeUnknown
		fact.UnsafeClass = memoryfacts.UnsafeUnknown
		fact.AliasState = memoryfacts.AliasUnknownConservative
	}
	return fact
}

func applyOptimizerDeltaToSnapshot(
	snapshot memoryfacts.Snapshot,
	delta memoryfacts.Delta,
) (memoryfacts.Snapshot, error) {
	graph := memoryfacts.NewGraph(snapshot.ProgramID())
	for _, fact := range snapshot.Facts() {
		if _, err := graph.AddFact(fact); err != nil {
			return memoryfacts.Snapshot{}, err
		}
	}
	if err := graph.Apply(delta); err != nil {
		return memoryfacts.Snapshot{}, err
	}
	return graph.Snapshot()
}

func mergeMemoryDeltas(
	left memoryfacts.Delta,
	right memoryfacts.Delta,
) memoryfacts.Delta {
	if left.Stage == "" {
		left.Stage = right.Stage
	}
	left.Add = append(left.Add, right.Add...)
	left.Invalidate = append(left.Invalidate, right.Invalidate...)
	left.Attach = append(left.Attach, right.Attach...)
	left.Validate = append(left.Validate, right.Validate...)
	return left
}

func safeFactPart(value string) string {
	value = strings.TrimSpace(value)
	if value == "" {
		return "unknown"
	}
	replacer := strings.NewReplacer(
		" ", "_",
		":", "_",
		"/", "_",
		"\\", "_",
		"\t", "_",
		"\n", "_",
	)
	return replacer.Replace(value)
}

func firstString(values []string) string {
	if len(values) == 0 {
		return ""
	}
	return values[0]
}

func supportsVerifier(kind IRKind, verifier string) bool {
	switch kind {
	case IRKindStack, IRKindOptimized:
		return verifier == VerifierLowerVerifyProgram
	case IRKindMachine:
		return verifier == VerifierMachineVerifyFunction
	default:
		return false
	}
}

func validateProofRule(pass Pass) error {
	switch pass.ProofRule {
	case ProofRulePreserveBoundsProofs:
		if !hasFact(pass.PreservedFacts, FactBoundsProofs) {
			return fmt.Errorf(
				"optimizer pass %q proof rule %q requires preserved fact %q",
				pass.Name,
				pass.ProofRule,
				FactBoundsProofs,
			)
		}
	case ProofRulePreserveBoundsInvalidateLiveness:
		if !hasFact(pass.PreservedFacts, FactBoundsProofs) {
			return fmt.Errorf(
				"optimizer pass %q proof rule %q requires preserved fact %q",
				pass.Name,
				pass.ProofRule,
				FactBoundsProofs,
			)
		}
		if !hasFact(pass.InvalidatedFacts, FactLiveness) {
			return fmt.Errorf(
				"optimizer pass %q proof rule %q requires invalidated fact %q",
				pass.Name,
				pass.ProofRule,
				FactLiveness,
			)
		}
	case ProofRuleInvalidateBoundsProofs:
		if !hasFact(pass.InvalidatedFacts, FactBoundsProofs) {
			return fmt.Errorf(
				"optimizer pass %q proof rule %q requires invalidated fact %q",
				pass.Name,
				pass.ProofRule,
				FactBoundsProofs,
			)
		}
	case ProofRuleInvalidateBoundsProofsAndLiveness:
		if !hasFact(pass.InvalidatedFacts, FactBoundsProofs) ||
			!hasFact(pass.InvalidatedFacts, FactLiveness) {
			return fmt.Errorf(
				"optimizer pass %q proof rule %q requires invalidated facts %q and %q",
				pass.Name,
				pass.ProofRule,
				FactBoundsProofs,
				FactLiveness,
			)
		}
	default:
		return fmt.Errorf(
			"optimizer pass %q unknown proof preservation or invalidation rule %q",
			pass.Name,
			pass.ProofRule,
		)
	}
	return nil
}

func hasFact(facts []Fact, want Fact) bool {
	for _, fact := range facts {
		if fact == want {
			return true
		}
	}
	return false
}

func hasReportRow(rows []string, want string) bool {
	for _, row := range rows {
		if row == want {
			return true
		}
	}
	return false
}

func newPassReport(
	pass Pass,
	profileEvidence *OptimizerProfileInputEvidence,
) PassReport {
	var profileInput *OptimizerProfileInputEvidence
	if profileEvidence != nil {
		copyEvidence := *profileEvidence
		copyEvidence.CounterKinds = append(
			[]string(nil),
			profileEvidence.CounterKinds...)
		profileInput = &copyEvidence
	}
	return PassReport{
		Name:             pass.Name,
		InputKind:        pass.InputKind,
		OutputKind:       pass.OutputKind,
		InputVerifier:    pass.InputVerifier,
		OutputVerifier:   pass.OutputVerifier,
		RequiredFacts:    append([]Fact(nil), pass.RequiredFacts...),
		PreservedFacts:   append([]Fact(nil), pass.PreservedFacts...),
		InvalidatedFacts: append([]Fact(nil), pass.InvalidatedFacts...),
		RequiredProofKinds: append(
			[]memoryfacts.ProofKind(nil),
			pass.RequiredProofKinds...),
		PreservedProofKinds: append(
			[]memoryfacts.ProofKind(nil),
			pass.PreservedProofKinds...),
		InvalidatedProofKinds: append(
			[]memoryfacts.ProofKind(nil),
			pass.InvalidatedProofKinds...),
		ProofRule:                 pass.ProofRule,
		ValidationStrategy:        pass.ValidationStrategy,
		TranslationValidationHook: pass.TranslationValidationHook,
		ReportOutput:              pass.ReportOutput,
		ReportRows:                append([]string(nil), pass.ReportRows...),
		NegativeTestMarker:        pass.NegativeTestMarker,
		ProfileInputPolicy:        pass.ProfileInputPolicy,
		ProfileInput:              profileInput,
	}
}

func FormatProgram(prog *ir.IRProgram) string {
	if prog == nil {
		return "program stack_ir <nil>\n"
	}
	var b strings.Builder
	fmt.Fprintf(
		&b,
		"program stack_ir main:%s index:%d\n",
		prog.MainName,
		prog.MainIndex,
	)
	for i, fn := range prog.Funcs {
		if i > 0 {
			fmt.Fprintln(&b)
		}
		fmt.Fprintf(
			&b,
			"func %s params:%d locals:%d returns:%d\n",
			fn.Name,
			fn.ParamSlots,
			fn.LocalSlots,
			fn.ReturnSlots,
		)
		for _, instr := range fn.Instrs {
			fmt.Fprintf(&b, "  %s", instrName(instr.Kind))
			switch instr.Kind {
			case ir.IRConstI32:
				fmt.Fprintf(&b, " %d", instr.Imm)
			case ir.IRLoadLocal, ir.IRStoreLocal, ir.IRLoadGlobal, ir.IRStoreGlobal:
				fmt.Fprintf(&b, " local:%d", instr.Local)
			case ir.IRCall:
				fmt.Fprintf(
					&b,
					" %s args:%d rets:%d call_abi:%s logical_abi:%s requirements:%#x",
					instr.Name,
					instr.ArgSlots,
					instr.RetSlots,
					instr.CallABIDigest,
					instr.LogicalCallABIDigest,
					uint64(instr.RequirementUses),
				)
				if instr.HasAsyncSuspendPoint {
					point := instr.AsyncSuspendPoint
					fmt.Fprintf(
						&b,
						(" async_suspend:%s resume_owner:%s frame_stores_mem:%t " +
							"reacquire_mem:%t provider:%x caller_logical:%s caller_physical:%s"),
						point.Schema,
						point.ResumeOwnerSource,
						point.FrameStoresMemoryBinding,
						point.ResumeReacquiresMemoryBinding,
						point.MemoryProviderDigest,
						point.CallerLogicalCallABIDigest,
						point.CallerPhysicalCallABIDigest,
					)
				}
			case ir.IRLabel, ir.IRJmp, ir.IRJmpIfZero:
				fmt.Fprintf(&b, " label:%d", instr.Label)
			case ir.IRStrLit:
				fmt.Fprintf(
					&b,
					" bytes:%d storage:%d",
					len(instr.Str),
					instr.BlobStorage,
				)
			}
			if instr.ProofID != "" {
				fmt.Fprintf(&b, " proof:%s", instr.ProofID)
			}
			fmt.Fprintln(&b)
		}
	}
	return b.String()
}

func validateAsyncSuspendPointPreservation(before, after *ir.IRProgram) error {
	collect := func(prog *ir.IRProgram) (map[string]int, error) {
		out := map[string]int{}
		if prog == nil {
			return out, nil
		}
		for _, fn := range prog.Funcs {
			for _, instr := range fn.Instrs {
				if !instr.HasAsyncSuspendPoint {
					continue
				}
				raw, err := json.Marshal(instr)
				if err != nil {
					return nil, fmt.Errorf(
						"encode async suspend point in %q: %w",
						fn.Name,
						err,
					)
				}
				key := fn.Name + "|" + string(raw)
				out[key]++
			}
		}
		return out, nil
	}
	want, err := collect(before)
	if err != nil {
		return err
	}
	got, err := collect(after)
	if err != nil {
		return err
	}
	if !reflect.DeepEqual(want, got) {
		return fmt.Errorf("optimizer changed async suspend/resume proof set")
	}
	return nil
}

// cloneProgram copies a program so that a change to the functions of either
// one, to their owned parameters, instructions or island result plans, does not
// show in the other. Everything else an instruction points to is shared.
func cloneProgram(prog *ir.IRProgram) *ir.IRProgram {
	return new(programCloneStorage).clone(prog)
}

// programCloneStorage holds one copy of a program, as cloneProgram makes it,
// in storage that the next copy takes over.
type programCloneStorage struct {
	prog   ir.IRProgram
	funcs  []ir.IRFunc
	owned  [][]ir.IROwnedParam
	instrs [][]ir.IRInstr
}

// clone copies the program into the storage and returns the copy. The copy
// before it is overwritten, so the caller must have finished with that one.
//
// A function of the copy has no owned parameters or instructions as nil, also
// where the program has an empty list, and no list has room to grow into.
func (s *programCloneStorage) clone(prog *ir.IRProgram) *ir.IRProgram {
	if prog == nil {
		return nil
	}
	count := len(prog.Funcs)
	if s.funcs == nil || cap(s.funcs) < count {
		s.funcs = make([]ir.IRFunc, count)
	}
	if len(s.owned) < count {
		s.owned = append(s.owned, make([][]ir.IROwnedParam, count-len(s.owned))...)
		s.instrs = append(s.instrs, make([][]ir.IRInstr, count-len(s.instrs))...)
	}
	// Storage that this copy does not fill must not keep the last one alive.
	if count < len(s.funcs) {
		clear(s.funcs[count:])
	}
	for i := count; i < len(s.owned); i++ {
		s.owned[i], s.instrs[i] = nil, nil
	}
	s.funcs = s.funcs[:count]
	for i := range prog.Funcs {
		fn := &prog.Funcs[i]
		s.owned[i] = refillCloneStorage(s.owned[i], fn.OwnedParams)
		s.instrs[i] = refillCloneStorage(s.instrs[i], fn.Instrs)
		for j := range s.instrs[i] {
			s.instrs[i][j].IslandResultPlansV2 = ir.CloneIslandResultPlansV2(
				fn.Instrs[j].IslandResultPlansV2,
			)
		}
		s.funcs[i] = *fn
		s.funcs[i].OwnedParams = clippedOrNil(s.owned[i])
		s.funcs[i].Instrs = clippedOrNil(s.instrs[i])
	}
	s.prog = *prog
	s.prog.Funcs = s.funcs[:count:count]
	return &s.prog
}

// refillCloneStorage copies the values into the storage, which it replaces
// when the storage is too small, and clears what the values do not fill.
func refillCloneStorage[T any](storage, values []T) []T {
	if cap(storage) < len(values) {
		storage = make([]T, len(values))
		copy(storage, values)
		return storage
	}
	if len(values) < len(storage) {
		clear(storage[len(values):])
	}
	storage = storage[:len(values)]
	copy(storage, values)
	return storage
}

// clippedOrNil gives the values without room to grow into, and nil for none.
func clippedOrNil[T any](values []T) []T {
	if len(values) == 0 {
		return nil
	}
	return values[:len(values):len(values)]
}

func instrName(kind ir.IRInstrKind) string {
	switch kind {
	case ir.IRWrite:
		return "write"
	case ir.IRStrLit:
		return "str_lit"
	case ir.IRConstI32:
		return "const_i32"
	case ir.IRLoadLocal:
		return "load_local"
	case ir.IRStoreLocal:
		return "store_local"
	case ir.IRLoadGlobal:
		return "load_global"
	case ir.IRStoreGlobal:
		return "store_global"
	case ir.IRAddI32:
		return "add_i32"
	case ir.IRSubI32:
		return "sub_i32"
	case ir.IRNegI32:
		return "neg_i32"
	case ir.IRCmpEqI32:
		return "cmp_eq_i32"
	case ir.IRCmpEqI64:
		return "cmp_eq_i64"
	case ir.IRCmpLtI32:
		return "cmp_lt_i32"
	case ir.IRMulI32:
		return "mul_i32"
	case ir.IRDivI32:
		return "div_i32"
	case ir.IRModI32:
		return "mod_i32"
	case ir.IRCmpGtI32:
		return "cmp_gt_i32"
	case ir.IRCmpGeI32:
		return "cmp_ge_i32"
	case ir.IRCmpLeI32:
		return "cmp_le_i32"
	case ir.IRCmpNeI32:
		return "cmp_ne_i32"
	case ir.IRCall:
		return "call"
	case ir.IRColumnVectorPrefix:
		return "column_vector_prefix"
	case ir.IRVectorBinary:
		return "vector_binary"
	case ir.IRLabel:
		return "label"
	case ir.IRJmp:
		return "jmp"
	case ir.IRJmpIfZero:
		return "jmp_if_zero"
	case ir.IRReturn:
		return "return"
	default:
		return fmt.Sprintf("ir_%d", kind)
	}
}
