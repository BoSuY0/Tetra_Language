package validation

import (
	"strings"
	"testing"

	"tetra_language/compiler/internal/ir"
	"tetra_language/compiler/internal/proof"
)

func TestBuildOptimizationValidationMetadataRecordsMachineCheckableEvidence(t *testing.T) {
	before := singleReturnIR("main", 1,
		ir.IRInstr{Kind: ir.IRLoadLocal, Local: 0},
		ir.IRInstr{Kind: ir.IRConstI32, Imm: 0},
		ir.IRInstr{Kind: ir.IRAddI32},
	)
	after := singleReturnIR("main", 1,
		ir.IRInstr{Kind: ir.IRLoadLocal, Local: 0},
	)

	meta, err := BuildOptimizationValidationMetadata(before, after, OptimizationMetadataOptions{
		PassName:                  "basic-scalar",
		InputKind:                 "stack_ir",
		OutputKind:                "optimized_ir",
		InputVerifier:             "lower.VerifyProgram",
		OutputVerifier:            "lower.VerifyProgram",
		ValidationStrategy:        "translation_validation",
		RequiredFacts:             []string{"ir_verified"},
		PreservedFacts:            []string{"bounds_proofs"},
		InvalidatedFacts:          []string{"liveness"},
		RequiresRecheck:           []string{"ir_verified"},
		ProofTransitions:          standardMetadataProofTransitions(),
		ProofRule:                 "preserve_bounds_proofs_invalidate_liveness",
		TranslationValidationHook: "validation.ValidateTranslation",
		ReportRows:                []string{"input_verifier", "output_verifier", "proof_rule", "translation_validation_hook", "translation_report", "validation_metadata", "before_dump", "after_dump", "profile_input_policy", "proof_transitions"},
		NegativeTestMarker:        "compiler/internal/opt/manager_test.go::TestManagerRejectsIncompletePassContractEvidence",
		ProfileInputPolicy:        "unused",
		ProfileInputDigest:        "sha256:1111111111111111111111111111111111111111111111111111111111111111",
		ProfileInputSchemaVersion: "tetra.optimizer.profile.v1",
	})
	if err != nil {
		t.Fatalf("BuildOptimizationValidationMetadata: %v", err)
	}
	if meta.SchemaVersion != "tetra.translation.validation.metadata.v1" {
		t.Fatalf("schema = %q", meta.SchemaVersion)
	}
	if meta.PassName != "basic-scalar" || meta.InputKind != "stack_ir" || meta.OutputKind != "optimized_ir" {
		t.Fatalf("metadata identity = %+v", meta)
	}
	if meta.InputVerifier != "lower.VerifyProgram" || meta.OutputVerifier != "lower.VerifyProgram" || meta.ProofRule == "" || meta.TranslationValidationHook != "validation.ValidateTranslation" {
		t.Fatalf("contract metadata = %+v", meta)
	}
	if meta.ProfileInputPolicy != "unused" || meta.ProfileInputDigest != "sha256:1111111111111111111111111111111111111111111111111111111111111111" || meta.ProfileInputSchemaVersion != "tetra.optimizer.profile.v1" {
		t.Fatalf("profile metadata = %+v", meta)
	}
	if !strings.HasPrefix(meta.BeforeHash, "sha256:") || !strings.HasPrefix(meta.AfterHash, "sha256:") {
		t.Fatalf("hashes = before %q after %q", meta.BeforeHash, meta.AfterHash)
	}
	if len(meta.Functions) != 1 || meta.Functions[0] != "main" {
		t.Fatalf("functions = %v", meta.Functions)
	}
	if meta.Translation.FunctionsCompared != 1 || meta.Translation.SemanticLocalChecks == 0 || meta.Translation.DifferentialSamples == 0 {
		t.Fatalf("translation evidence = %+v", meta.Translation)
	}
	if err := ValidateOptimizationValidationMetadata(meta); err != nil {
		t.Fatalf("ValidateOptimizationValidationMetadata: %v", err)
	}
}

func TestBuildOptimizationValidationMetadataRejectsSemanticMismatch(t *testing.T) {
	before := singleReturnIR("main", 0,
		ir.IRInstr{Kind: ir.IRConstI32, Imm: 1},
	)
	after := singleReturnIR("main", 0,
		ir.IRInstr{Kind: ir.IRConstI32, Imm: 2},
	)
	_, err := BuildOptimizationValidationMetadata(before, after, OptimizationMetadataOptions{
		PassName:                  "bad-fold",
		InputKind:                 "stack_ir",
		OutputKind:                "optimized_ir",
		InputVerifier:             "lower.VerifyProgram",
		OutputVerifier:            "lower.VerifyProgram",
		ValidationStrategy:        "translation_validation",
		ProofRule:                 "preserve_bounds_proofs_invalidate_liveness",
		TranslationValidationHook: "validation.ValidateTranslation",
		ReportRows:                []string{"input_verifier"},
		NegativeTestMarker:        "compiler/internal/opt/manager_test.go::TestManagerRejectsIncompletePassContractEvidence",
		ProfileInputPolicy:        "unused",
	})
	if err == nil || !strings.Contains(err.Error(), "semantic local equivalence") {
		t.Fatalf("BuildOptimizationValidationMetadata error = %v, want semantic mismatch", err)
	}
}

func TestTranslationValidationRecordsRefinedFacts(t *testing.T) {
	before := singleReturnIR("main", 1,
		ir.IRInstr{Kind: ir.IRLoadLocal, Local: 0},
		ir.IRInstr{Kind: ir.IRConstI32, Imm: 0},
		ir.IRInstr{Kind: ir.IRAddI32},
	)
	after := singleReturnIR("main", 1,
		ir.IRInstr{Kind: ir.IRLoadLocal, Local: 0},
	)
	meta, err := BuildOptimizationValidationMetadata(before, after, OptimizationMetadataOptions{
		PassName:                  "basic-scalar",
		InputKind:                 "stack_ir",
		OutputKind:                "optimized_ir",
		InputVerifier:             "lower.VerifyProgram",
		OutputVerifier:            "lower.VerifyProgram",
		ValidationStrategy:        "translation_validation",
		RequiredFacts:             []string{"ir_verified"},
		PreservedFacts:            []string{"bounds_proofs"},
		RefinedFacts:              []string{"ir_verified"},
		InvalidatedFacts:          []string{"liveness"},
		NewFacts:                  []string{"scalar_simplified"},
		RequiresRecheck:           []string{"ir_verified"},
		ProofRule:                 "preserve_bounds_proofs_invalidate_liveness",
		TranslationValidationHook: "validation.ValidateTranslation",
		ReportRows:                []string{"input_verifier", "output_verifier", "proof_rule", "translation_validation_hook", "translation_report", "validation_metadata", "before_dump", "after_dump", "profile_input_policy", "proof_transitions"},
		NegativeTestMarker:        "compiler/internal/opt/manager_test.go::TestManagerRejectsIncompletePassContractEvidence",
		ProfileInputPolicy:        "unused",
		ProofTransitions: []proof.Transition{
			{
				Fact:           "ir_verified",
				Kind:           proof.TransitionRefined,
				BeforeProofIDs: []string{"lower.VerifyProgram:input"},
				AfterProofIDs:  []string{"lower.VerifyProgram:output"},
				Recheck:        "lower.VerifyProgram",
				Reason:         "output verifier refines IR validity after scalar simplification",
			},
			{
				Fact:           "bounds_proofs",
				Kind:           proof.TransitionPreserved,
				BeforeProofIDs: []string{"validation.CheckBoundsProofs:input"},
				AfterProofIDs:  []string{"validation.CheckBoundsProofs:output"},
				Reason:         "bounds proof multiset preserved",
			},
			{
				Fact:           "liveness",
				Kind:           proof.TransitionInvalidated,
				BeforeProofIDs: []string{"optimizer.input:liveness"},
				Reason:         "stack IR rewrites invalidate liveness facts",
			},
			{
				Fact:          "scalar_simplified",
				Kind:          proof.TransitionNew,
				AfterProofIDs: []string{"validation.ValidateTranslation:semantic-local-equivalence"},
				Reason:        "scalar simplification fact is created by translation validation",
			},
		},
	})
	if err != nil {
		t.Fatalf("BuildOptimizationValidationMetadata: %v", err)
	}
	if !containsMetadataString(meta.RefinedFacts, "ir_verified") || !containsMetadataString(meta.NewFacts, "scalar_simplified") || !containsMetadataString(meta.RequiresRecheck, "ir_verified") {
		t.Fatalf("metadata proof-transition facts missing: %+v", meta)
	}
	if !hasProofTransitionKind(meta.ProofTransitions, proof.TransitionRefined) {
		t.Fatalf("proof transitions = %+v, want refined transition", meta.ProofTransitions)
	}
}

func TestTranslationValidationRequiresRecheckForUnknownFacts(t *testing.T) {
	meta := minimalOptimizationValidationMetadata()
	meta.RequiredFacts = []string{"alias_analysis"}
	meta.PreservedFacts = []string{"bounds_proofs"}
	meta.InvalidatedFacts = []string{"liveness"}
	meta.RequiresRecheck = nil
	meta.ProofTransitions = standardMetadataProofTransitions()
	err := ValidateOptimizationValidationMetadata(meta)
	if err == nil || !strings.Contains(err.Error(), "requires recheck") {
		t.Fatalf("ValidateOptimizationValidationMetadata error = %v, want requires recheck rejection", err)
	}
}

func minimalOptimizationValidationMetadata() OptimizationValidationMetadata {
	return OptimizationValidationMetadata{
		SchemaVersion:             "tetra.translation.validation.metadata.v1",
		PassName:                  "metadata-test",
		InputKind:                 "stack_ir",
		OutputKind:                "optimized_ir",
		InputVerifier:             "lower.VerifyProgram",
		OutputVerifier:            "lower.VerifyProgram",
		ValidationStrategy:        "translation_validation",
		RequiredFacts:             []string{"ir_verified"},
		PreservedFacts:            []string{"bounds_proofs"},
		InvalidatedFacts:          []string{"liveness"},
		RequiresRecheck:           []string{"ir_verified"},
		ProofTransitions:          standardMetadataProofTransitions(),
		ProofRule:                 "preserve_bounds_proofs_invalidate_liveness",
		TranslationValidationHook: "validation.ValidateTranslation",
		ReportRows:                []string{"input_verifier", "output_verifier", "proof_rule", "translation_validation_hook", "translation_report", "validation_metadata", "before_dump", "after_dump", "profile_input_policy", "proof_transitions"},
		NegativeTestMarker:        "compiler/internal/opt/manager_test.go::TestManagerRejectsIncompletePassContractEvidence",
		ProfileInputPolicy:        "unused",
		BeforeHash:                "sha256:1111111111111111111111111111111111111111111111111111111111111111",
		AfterHash:                 "sha256:2222222222222222222222222222222222222222222222222222222222222222",
		Functions:                 []string{"main"},
		Translation: TranslationReport{
			FunctionsCompared:   1,
			Functions:           []string{"main"},
			SemanticLocalChecks: 1,
			DifferentialSamples: 1,
		},
	}
}

func standardMetadataProofTransitions() []proof.Transition {
	return []proof.Transition{
		{
			Fact:           "ir_verified",
			Kind:           proof.TransitionRechecked,
			BeforeProofIDs: []string{"lower.VerifyProgram:input"},
			AfterProofIDs:  []string{"lower.VerifyProgram:output"},
			Recheck:        "lower.VerifyProgram",
			Reason:         "output verifier rechecks IR validity after optimization",
		},
		{
			Fact:           "bounds_proofs",
			Kind:           proof.TransitionPreserved,
			BeforeProofIDs: []string{"validation.CheckBoundsProofs:input"},
			AfterProofIDs:  []string{"validation.CheckBoundsProofs:output"},
			Reason:         "bounds proof multiset preserved",
		},
		{
			Fact:           "liveness",
			Kind:           proof.TransitionInvalidated,
			BeforeProofIDs: []string{"optimizer.input:liveness"},
			Reason:         "stack IR rewrites invalidate liveness facts",
		},
	}
}

func containsMetadataString(values []string, want string) bool {
	for _, value := range values {
		if value == want {
			return true
		}
	}
	return false
}

func hasProofTransitionKind(transitions []proof.Transition, want proof.TransitionKind) bool {
	for _, transition := range transitions {
		if transition.Kind == want {
			return true
		}
	}
	return false
}
