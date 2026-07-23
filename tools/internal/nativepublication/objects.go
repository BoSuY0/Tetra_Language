package nativepublication

import (
	"errors"
	"fmt"

	contract "tetra_language/tools/internal/nativebootstrapcontract"
)

const (
	transactionReceiptSchema = contract.SchemaPrefix + "a8-product-publication-transaction.v2.schema.json"
	publicationDecision      = "TD-010F-A8-PRODUCT-CAPSULE-V3-P339"
	publisherRowID           = "7ecd55cf7d8cefa55960882062cfae6044f84e53a81c7808971fc38ff7747625"
)

func stringPointer(value string) *string {
	return &value
}

func cloneObject(value map[string]any) map[string]any {
	result := make(map[string]any, len(value))
	for key, item := range value {
		result[key] = item
	}
	return result
}

func identify(domain, key string, body map[string]any) map[string]any {
	result := cloneObject(body)
	result[key] = contract.ObjectID(domain, body)
	return result
}

func NewPublicationGeneration(
	generation uint64,
	capsuleID, candidateBindingID string,
	predecessorPointerID *string,
	ownerAttemptID string,
	sourceDigestSet map[string]any,
) (map[string]any, error) {
	if generation == 0 || generation > MaxU53 || sourceDigestSet == nil {
		return nil, errors.New("publication generation input differs")
	}
	for _, value := range []string{
		capsuleID, candidateBindingID, ownerAttemptID,
	} {
		if _, err := raw32(value); err != nil {
			return nil, err
		}
	}
	if predecessorPointerID != nil {
		if _, err := raw32(*predecessorPointerID); err != nil {
			return nil, err
		}
	}
	body := map[string]any{
		"schema":      contract.SchemaPrefix + "a8-product-publication-generation.v1.schema.json",
		"decision_id": publicationDecision, "generation": generation,
		"capsule_id": capsuleID, "candidate_binding_id": candidateBindingID,
		"predecessor_pointer_id": predecessorPointerID,
		"owner_attempt_id":       ownerAttemptID,
		"generation_state":       "RESERVED",
		"source_digest_set":      sourceDigestSet,
		"limits": contract.LimitProfile(
			"A8_PRODUCT_PUBLICATION_GENERATION_V1", 16<<20,
		),
		"nonclaims": contract.NonclaimSet(
			[]string{"NO_EXTERNAL_PUBLICATION"},
		),
	}
	return identify(
		"tetra.release.a8-product-publication-generation.v1",
		"generation_id",
		body,
	), nil
}

func NewClaimTarget(
	capsuleID, bindingID string, generation uint64,
) (map[string]any, error) {
	if _, err := raw32(capsuleID); err != nil {
		return nil, err
	}
	if _, err := raw32(bindingID); err != nil {
		return nil, err
	}
	if generation == 0 || generation > MaxU53 {
		return nil, errors.New("claim target generation differs")
	}
	directory := fmt.Sprintf(
		"claims/sha256/%s/%s", capsuleID[:2], capsuleID,
	)
	return map[string]any{
		"schema":     contract.SchemaPrefix + "a8-product-claim-target.v1.schema.json",
		"capsule_id": capsuleID, "binding_id": bindingID,
		"generation": generation, "claim_directory": directory,
		"binding_path":            directory + "/binding.v3.json",
		"acceptance_receipt_path": directory + "/acceptance-receipt.v2.json",
	}, nil
}

func NewPointerTarget(
	generation uint64, predecessorPointerID *string,
) (map[string]any, error) {
	if generation == 0 || generation > MaxU53 {
		return nil, errors.New("pointer target generation differs")
	}
	if predecessorPointerID != nil {
		if _, err := raw32(*predecessorPointerID); err != nil {
			return nil, err
		}
	}
	generationName := fmt.Sprintf("%020d.v1.json", generation)
	body := map[string]any{
		"schema":                 contract.SchemaPrefix + "a8-product-pointer-target.v1.schema.json",
		"generation":             generation,
		"immutable_pointer_path": "pointers/" + generationName,
		"current_pointer_path":   "current.v1.json",
		"predecessor_pointer_id": predecessorPointerID,
	}
	return identify(
		"tetra.release.a8-product-pointer-target.v1", "target_id", body,
	), nil
}

func NewAcceptanceReceipt(
	candidateBinding map[string]any,
	architectureReviews, productionReviews, authorDisjointness map[string]any,
	publisher, publisherSHA256, commandRowID string,
	sourceDigestSet, generation, claimTarget, pointerTarget map[string]any,
) (map[string]any, error) {
	for _, value := range []map[string]any{
		candidateBinding, architectureReviews, productionReviews,
		authorDisjointness, sourceDigestSet, generation, claimTarget,
		pointerTarget,
	} {
		if value == nil {
			return nil, errors.New("acceptance receipt input is absent")
		}
	}
	body := map[string]any{
		"schema":    contract.SchemaPrefix + "acceptance-receipt.v2.schema.json",
		"gate_kind": "A8-PRODUCT", "candidate": candidateBinding,
		"architecture_review_set": architectureReviews,
		"production_review_set":   productionReviews,
		"author_disjointness":     authorDisjointness,
		"publisher":               publisher, "publisher_sha256": publisherSHA256,
		"command_row_id":         commandRowID,
		"source_digest_set":      sourceDigestSet,
		"publication_generation": generation,
		"claim":                  claimTarget, "pointer": pointerTarget,
		"limits": contract.LimitProfile(
			"A8_PRODUCT_ACCEPTANCE_V1", 16<<20,
		),
		"nonclaims": contract.NonclaimSet(
			[]string{"NO_EXTERNAL_PUBLICATION"},
		),
	}
	return identify(
		"tetra.release.acceptance-receipt.v2", "receipt_id", body,
	), nil
}

func NewPublicationClaim(
	capsuleID, bindingID, bindingSHA256 string,
	acceptanceReceipt map[string]any,
	acceptanceReceiptRaw []byte,
	generation uint64,
	generationRecord, claimTarget, pointerTarget map[string]any,
	publisher, publisherSHA256 string,
	sourceDigestSet map[string]any,
) (map[string]any, error) {
	receiptID, _ := acceptanceReceipt["receipt_id"].(string)
	if receiptID == "" || len(acceptanceReceiptRaw) == 0 {
		return nil, errors.New("acceptance receipt binding differs")
	}
	body := map[string]any{
		"schema":      contract.SchemaPrefix + "a8-product-publication-claim.v2.schema.json",
		"decision_id": publicationDecision, "capsule_id": capsuleID,
		"binding_id": bindingID, "binding_sha256": bindingSHA256,
		"acceptance_receipt_id":     receiptID,
		"acceptance_receipt_sha256": contract.SHA256(acceptanceReceiptRaw),
		"generation":                generation, "generation_record": generationRecord,
		"claim_target": claimTarget, "pointer_target": pointerTarget,
		"publisher": publisher, "publisher_sha256": publisherSHA256,
		"source_digest_set": sourceDigestSet,
		"limits": contract.LimitProfile(
			"A8_PRODUCT_PUBLICATION_CLAIM_V1", 16<<20,
		),
		"nonclaims": contract.NonclaimSet(
			[]string{"NO_EXTERNAL_PUBLICATION"},
		),
	}
	return identify(
		"tetra.release.a8-product-publication-claim.v2", "claim_id", body,
	), nil
}

func NewPublicationPointer(
	generation uint64,
	capsuleID, bindingID string,
	claimTarget, claim map[string]any,
	bindingSHA256 string,
	acceptanceReceipt map[string]any,
	predecessorPointerID *string,
	sourceDigestSet map[string]any,
) (map[string]any, error) {
	claimID, _ := claim["claim_id"].(string)
	receiptID, _ := acceptanceReceipt["receipt_id"].(string)
	if claimID == "" || receiptID == "" {
		return nil, errors.New("pointer dependency identity differs")
	}
	body := map[string]any{
		"schema":      contract.SchemaPrefix + "a8-product-publication-pointer.v1.schema.json",
		"decision_id": publicationDecision, "generation": generation,
		"capsule_id": capsuleID, "binding_id": bindingID,
		"claim_directory": claimTarget["claim_directory"],
		"claim_id":        claimID,
		"binding_path":    claimTarget["binding_path"], "binding_sha256": bindingSHA256,
		"acceptance_receipt_path": claimTarget["acceptance_receipt_path"],
		"acceptance_receipt_id":   receiptID,
		"predecessor_pointer_id":  predecessorPointerID,
		"source_digest_set":       sourceDigestSet,
	}
	return identify(
		"tetra.release.a8-product-publication-pointer.v1", "pointer_id", body,
	), nil
}

func NewArchiveBinding(
	attemptOrdinal uint64,
	attemptID string,
	archiveDirectoryIdentityID string,
	archiveIntent, receiptDurable JournalRecord,
) (map[string]any, error) {
	paths, err := AttemptPaths(attemptOrdinal, attemptID)
	if err != nil {
		return nil, err
	}
	if archiveIntent.Entry.State != StateAttemptArchiveIntent ||
		receiptDurable.Entry.State != StateReceiptDurable ||
		archiveIntent.Entry.AttemptID != attemptID ||
		receiptDurable.Entry.AttemptID != attemptID {
		return nil, errors.New("archive binding journal basis differs")
	}
	body := map[string]any{
		"schema":          contract.SchemaPrefix + "a8-product-archive-binding.v1.schema.json",
		"attempt_ordinal": attemptOrdinal, "attempt_id": attemptID,
		"archive_leaf": paths.ArchiveLeaf, "archive_relative": paths.ArchiveRelative,
		"archive_directory_identity_id": archiveDirectoryIdentityID,
		"archive_intent_entry_id":       archiveIntent.Entry.EntryID,
		"archive_intent_entry_sha256":   contract.SHA256(archiveIntent.Raw),
		"receipt_durable_entry_id":      receiptDurable.Entry.EntryID,
		"receipt_durable_entry_sha256":  contract.SHA256(receiptDurable.Raw),
	}
	return identify(
		"tetra.release.a8-product-archive-binding.v1", "binding_id", body,
	), nil
}

func NewTerminalSummary(
	index AttemptIndexRow,
	disposition string,
	archiveBinding map[string]any,
	archiveIntent JournalRecord,
	receiptID string,
) (map[string]any, error) {
	switch disposition {
	case "FAILED_PRECOMMIT_ARCHIVED", "COMMITTED_ARCHIVED",
		"EQUAL_REPLAY_ARCHIVED", "UNEQUAL_CONFLICT_ARCHIVED":
	default:
		return nil, errors.New("terminal disposition differs")
	}
	if archiveBinding == nil ||
		archiveIntent.Entry.State != StateAttemptArchiveIntent ||
		archiveIntent.Entry.AttemptID != index.AttemptID {
		return nil, errors.New("terminal summary basis differs")
	}
	body := map[string]any{
		"schema":          contract.SchemaPrefix + "a8-product-attempt-terminal-summary.v1.schema.json",
		"attempt_ordinal": index.AttemptOrdinal, "attempt_id": index.AttemptID,
		"index_row_id": index.RowID, "disposition": disposition,
		"active_directory_present": false, "archive_directory_present": true,
		"archive_binding":    archiveBinding,
		"basis_entry_id":     archiveIntent.Entry.EntryID,
		"basis_entry_sha256": contract.SHA256(archiveIntent.Raw),
		"receipt_id":         receiptID,
	}
	return identify(
		"tetra.release.a8-product-attempt-terminal-summary.v1",
		"summary_id",
		body,
	), nil
}

func NewPublicationFailure(
	attemptID, failureClass, inputSetID, message string,
) (map[string]any, error) {
	if _, err := raw32(attemptID); err != nil {
		return nil, err
	}
	if failureClass == "" {
		return nil, errors.New("publication failure class differs")
	}
	diagnostic := contract.Canonical(map[string]any{
		"failure": failureClass, "message": message,
	})
	body := map[string]any{
		"schema":          contract.SchemaPrefix + "failure-receipt.v1.schema.json",
		"decision_id":     publicationDecision,
		"producer":        "publish-a8-product-binding",
		"producer_sha256": contract.ExecutableSHA256(),
		"command_row_id":  publisherRowID, "attempt_id": attemptID,
		"failure_class": failureClass, "exit_status": 1,
		"input_set_id":      inputSetID,
		"diagnostic_bytes":  len(diagnostic),
		"diagnostic_sha256": contract.SHA256(diagnostic),
		"publication_state": "NO_PUBLICATION",
		"limits": contract.LimitProfile(
			"A8_PRODUCT_PUBLICATION_FAILURE_V2", 1<<20,
		),
		"nonclaims": contract.NonclaimSet(
			[]string{"NO_ACCEPTING_ARTIFACT", "NO_EXTERNAL_PUBLICATION"},
		),
	}
	return identify(
		"tetra.release.failure-receipt.v1", "receipt_id", body,
	), nil
}

func NewTransactionOutcome(
	kind string,
	claim, pointer, failure map[string]any,
	failureStage *string,
	canonicalChangeCount int,
	recoveryRequired bool,
) (map[string]any, error) {
	commitState := ""
	switch kind {
	case "CREATED", "RECOVERED":
		commitState = "COMMITTED"
		if claim == nil || pointer == nil || failure != nil || failureStage != nil ||
			canonicalChangeCount != 1 || recoveryRequired {
			return nil, errors.New("committed outcome arm differs")
		}
	case "EQUAL_REPLAY":
		commitState = "ALREADY_COMMITTED"
		if claim == nil || pointer == nil || failure != nil || failureStage != nil ||
			canonicalChangeCount != 0 || recoveryRequired {
			return nil, errors.New("equal replay outcome arm differs")
		}
	case "UNEQUAL_CONFLICT":
		commitState = "NOT_COMMITTED"
		class, _ := failure["failure_class"].(string)
		if claim != nil || pointer != nil || failure == nil ||
			class != "A8_PRODUCT_PUBLICATION_CONFLICT" ||
			failureStage == nil ||
			(*failureStage != "PREFLIGHT" && *failureStage != "RECOVERY") ||
			canonicalChangeCount != 0 || recoveryRequired {
			return nil, errors.New("unequal conflict outcome arm differs")
		}
	case "FAILED":
		commitState = "NOT_COMMITTED"
		if claim != nil || pointer != nil || failure == nil ||
			failureStage == nil || canonicalChangeCount != 0 ||
			recoveryRequired {
			return nil, errors.New("failed outcome arm differs")
		}
	default:
		return nil, errors.New("outcome kind differs")
	}
	body := map[string]any{
		"kind": kind, "commit_state": commitState,
		"claim": claim, "pointer": pointer, "failure": failure,
		"failure_stage": failureStage, "canonical_change_count": canonicalChangeCount,
		"recovery_required": recoveryRequired,
	}
	return identify(
		"tetra.release.a8-product-transaction-outcome.v2", "outcome_id", body,
	), nil
}

func NewPublicationStep(
	ordinal uint32, kind string, binding map[string]any,
) (map[string]any, error) {
	if kind == "" || binding == nil {
		return nil, errors.New("publication step input differs")
	}
	body := map[string]any{
		"ordinal": ordinal, "step_kind": kind, "target_binding": binding,
		"write_complete": true, "fdatasync_complete": true,
		"readback_complete": true, "install_complete": true,
		"parent_fsync_complete": true,
	}
	return identify(
		"tetra.release.a8-product-publication-step.v2", "row_id", body,
	), nil
}

type TransactionReceiptInput struct {
	AttemptID        string
	Publisher        string
	PublisherSHA256  string
	Candidate        map[string]any
	CapsuleID        string
	BindingID        string
	LockIdentity     map[string]any
	Predecessor      map[string]any
	Generation       uint64
	GenerationRecord map[string]any
	Claim            map[string]any
	Pointer          map[string]any
	Prepared         JournalRecord
	Steps            []map[string]any
	Outcome          map[string]any
	Limits           map[string]any
	Nonclaims        map[string]any
}

func NewTransactionReceipt(
	input TransactionReceiptInput,
) (map[string]any, []byte, error) {
	if input.Prepared.Entry.State != StateReceiptPrepared ||
		input.Prepared.Entry.AttemptID != input.AttemptID ||
		input.Prepared.Entry.EntryID == "" || len(input.Prepared.Raw) == 0 {
		return nil, nil, errors.New("receipt prepared basis differs")
	}
	payloadOutcome, _ := input.Prepared.Entry.Payload["outcome"].(map[string]any)
	payloadSteps, _ := input.Prepared.Entry.Payload["steps"].([]any)
	if !equalBytes(contract.Canonical(payloadOutcome), contract.Canonical(input.Outcome)) ||
		!equalBytes(contract.Canonical(payloadSteps), contract.Canonical(input.Steps)) {
		return nil, nil, errors.New("receipt prepared payload differs")
	}
	outcomeKind, _ := input.Outcome["kind"].(string)
	successful := outcomeKind == "CREATED" || outcomeKind == "EQUAL_REPLAY" ||
		outcomeKind == "RECOVERED"
	hasGeneration := input.Generation > 0 && input.Generation <= MaxU53 &&
		input.GenerationRecord != nil
	if successful && (!hasGeneration || input.Candidate == nil) {
		return nil, nil, errors.New("successful receipt evidence differs")
	}
	if input.Generation > MaxU53 ||
		(input.Generation == 0) != (input.GenerationRecord == nil) {
		return nil, nil, errors.New("receipt generation arm differs")
	}
	for name, value := range map[string]map[string]any{
		"lock": input.LockIdentity, "outcome": input.Outcome,
		"limits": input.Limits, "nonclaims": input.Nonclaims,
	} {
		if value == nil {
			return nil, nil, fmt.Errorf("receipt %s is absent", name)
		}
	}
	steps := make([]any, len(input.Steps))
	for index, step := range input.Steps {
		steps[index] = step
	}
	var candidate any
	if input.Candidate != nil {
		candidate = input.Candidate
	}
	var generation any
	if input.Generation != 0 {
		generation = input.Generation
	}
	var generationRecord any
	if input.GenerationRecord != nil {
		generationRecord = input.GenerationRecord
	}
	body := map[string]any{
		"schema":      transactionReceiptSchema,
		"decision_id": publicationDecision,
		"attempt_id":  input.AttemptID, "publisher": input.Publisher,
		"publisher_sha256": input.PublisherSHA256, "candidate": candidate,
		"capsule_id": input.CapsuleID, "binding_id": input.BindingID,
		"lock_identity":       input.LockIdentity,
		"predecessor_pointer": input.Predecessor,
		"generation":          generation, "generation_record": generationRecord,
		"claim": input.Claim, "pointer": input.Pointer,
		"receipt_basis_entry_id":     input.Prepared.Entry.EntryID,
		"receipt_basis_entry_sha256": contract.SHA256(input.Prepared.Raw),
		"step_count":                 len(steps), "steps": steps, "outcome": input.Outcome,
		"limits": input.Limits, "nonclaims": input.Nonclaims,
	}
	receipt := identify(
		"tetra.release.a8-product-publication-transaction.v2",
		"receipt_id",
		body,
	)
	return receipt, contract.Canonical(receipt), nil
}
