//go:build linux && amd64

package nativepublication

import (
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"sort"
	"strconv"
	"syscall"
	"time"

	contract "tetra_language/tools/internal/nativebootstrapcontract"
)

const publisherPath = "/root/publish-a8-product-binding"

var (
	ErrCrashInjected       = errors.New("native publication crash cut injected")
	ErrPublicationConflict = errors.New("A8_PRODUCT_PUBLICATION_CONFLICT")
	generationPattern      = regexp.MustCompile(`^([0-9]{20})\.v1\.json$`)
)

type CrashHook func(State) error

type PublishRequest struct {
	PublicationRootFD int
	StagingRootFD     int
	Product           ProductInputs
	ValidationReport  map[string]any
	PublisherSHA256   string
	LockTimeout       time.Duration
	AfterAppend       CrashHook
	ReceiptWriter     func([]byte) error
	recovering        bool
}

type PublishResult struct {
	Receipt    map[string]any
	ReceiptRaw []byte
	Outcome    map[string]any
	AttemptID  string
}

func mapFrom(value any) (map[string]any, error) {
	raw, err := json.Marshal(value)
	if err != nil {
		return nil, err
	}
	var result map[string]any
	if err := json.Unmarshal(raw, &result); err != nil {
		return nil, err
	}
	return result, nil
}

func bindingFromRaw(
	objectID, kind, path string,
	raw []byte,
	signature map[string]any,
) map[string]any {
	body := map[string]any{
		"object_kind":    kind,
		"schema":         contract.SchemaPrefix + "object-binding.v1.schema.json",
		"object_id":      objectID,
		"path":           path,
		"bytes":          len(raw),
		"sha256":         contract.SHA256(raw),
		"rust_signature": signature,
	}
	body["binding_id"] = contract.ObjectID(
		"tetra.release.object-binding.v1", body,
	)
	return body
}

func appendState(
	attempt *Attempt,
	state State,
	payload map[string]any,
	hook CrashHook,
) (JournalRecord, error) {
	records, err := LoadJournal(attempt.JournalFD)
	if err != nil || len(records) == 0 {
		return JournalRecord{}, fmt.Errorf(
			"load journal before %s append: %w", state, err,
		)
	}
	prior := records[len(records)-1]
	entry, raw, err := NewJournalEntry(
		attempt.Index.AttemptID, prior.Entry.Ordinal+1, state, &prior,
		prior.Entry.PublicationRootIdentityID,
		prior.Entry.StagingRootIdentityID,
		payload,
	)
	if err != nil {
		return JournalRecord{}, err
	}
	leaf, err := JournalLeaf(uint64(entry.Ordinal), state)
	if err != nil {
		return JournalRecord{}, err
	}
	if _, err := InstallImmutable(
		attempt.JournalFD, leaf, raw, 0o600,
	); err != nil {
		return JournalRecord{}, err
	}
	record := JournalRecord{Entry: entry, Raw: raw}
	if hook != nil {
		if err := hook(state); err != nil {
			return record, err
		}
	}
	return record, nil
}

func validateTerminalArchives(layout *Layout) error {
	rows, err := loadIndexRows(layout.AttemptIndexFD)
	if err != nil {
		return err
	}
	active, err := listNames(layout.AttemptsFD)
	if err != nil {
		return err
	}
	if len(active) != 0 {
		return errors.New("A8_PRODUCT_PUBLICATION_RECOVERY_FAILED: active attempt remains")
	}
	archives, err := listNames(layout.ArchiveFD)
	if err != nil {
		return err
	}
	expected := make([]string, len(rows))
	var currentPointerBinding map[string]any
	for index, row := range rows {
		paths, _ := AttemptPaths(row.AttemptOrdinal, row.AttemptID)
		expected[index] = paths.ArchiveLeaf
		archiveFD, err := openDirectoryPath(layout.ArchiveFD, paths.ArchiveLeaf)
		if err != nil {
			return err
		}
		archiveIdentity, identityErr := ObserveDescriptor(
			archiveFD, "ARCHIVE_DIRECTORY", FileTypeDirectory,
		)
		if identityErr != nil || archiveIdentity.Mode != 0o700 {
			syscall.Close(archiveFD)
			return errors.New(
				"A8_PRODUCT_PUBLICATION_RECOVERY_FAILED: archive identity differs",
			)
		}
		archiveParent, parentErr := ObserveDescriptor(
			layout.ArchiveFD, "ARCHIVE_PARENT", FileTypeDirectory,
		)
		if parentErr != nil || archiveIdentity.MountID != archiveParent.MountID {
			syscall.Close(archiveFD)
			return errors.New(
				"A8_PRODUCT_PUBLICATION_RECOVERY_FAILED: archive mount differs",
			)
		}
		journalFD, err := openDirectoryPath(archiveFD, "journal")
		if err != nil {
			syscall.Close(archiveFD)
			return err
		}
		records, loadErr := LoadJournal(journalFD)
		syscall.Close(journalFD)
		if loadErr != nil || len(records) == 0 ||
			records[len(records)-1].Entry.State != StateAttemptArchived {
			syscall.Close(archiveFD)
			return errors.New("A8_PRODUCT_PUBLICATION_RECOVERY_FAILED: archive is nonterminal")
		}
		pointerBinding, err := validateTerminalArchive(
			layout, row, archiveIdentity, records,
		)
		if err != nil {
			syscall.Close(archiveFD)
			return err
		}
		if pointerBinding != nil {
			currentPointerBinding = pointerBinding
		}
		syscall.Close(archiveFD)
	}
	sort.Strings(expected)
	if !equalStringSlices(expected, archives) {
		return errors.New("A8_PRODUCT_PUBLICATION_RECOVERY_FAILED: archive/index set differs")
	}
	if currentPointerBinding != nil {
		first, err := readInstalled(
			layout.PublicationRootFD, "current.v1.json", 16<<20,
		)
		if err != nil {
			return err
		}
		second, err := readInstalled(
			layout.PublicationRootFD, "current.v1.json", 16<<20,
		)
		if err != nil || !equalBytes(first, second) {
			return errors.New(
				"A8_PRODUCT_PUBLICATION_RECOVERY_FAILED: current double-read differs",
			)
		}
		document, err := contract.ValidateDocument(
			first,
			contract.SchemaPrefix+"a8-product-publication-pointer.v1.schema.json",
			16<<20,
		)
		expectedBytes, bytesErr := contract.Integer(currentPointerBinding, "bytes")
		expectedSHA, _ := currentPointerBinding["sha256"].(string)
		expectedObjectID, _ := currentPointerBinding["object_id"].(string)
		if err != nil || bytesErr != nil || expectedBytes != len(first) ||
			expectedSHA != contract.SHA256(first) ||
			expectedObjectID != document.ObjectID {
			return errors.New(
				"A8_PRODUCT_PUBLICATION_RECOVERY_FAILED: current pointer binding differs",
			)
		}
	}
	return nil
}

func validateTerminalArchive(
	layout *Layout,
	row AttemptIndexRow,
	archiveIdentity DescriptorIdentity,
	records []JournalRecord,
) (map[string]any, error) {
	intent := findRecord(records, StateAttemptArchiveIntent)
	durable := findRecord(records, StateReceiptDurable)
	if intent == nil || durable == nil {
		return nil, errors.New(
			"A8_PRODUCT_PUBLICATION_RECOVERY_FAILED: terminal archive basis differs",
		)
	}
	archiveBinding, err := NewArchiveBinding(
		row.AttemptOrdinal, row.AttemptID, archiveIdentity.IdentityID,
		*intent, *durable,
	)
	if err != nil {
		return nil, err
	}
	receiptLeaf := row.AttemptID + ".transaction.v2.json"
	receiptRaw, err := readInstalled(layout.ReceiptsFD, receiptLeaf, 64<<20)
	if err != nil {
		return nil, err
	}
	receipt, err := contract.ValidateDocument(
		receiptRaw,
		contract.SchemaPrefix+"a8-product-publication-transaction.v2.schema.json",
		64<<20,
	)
	if err != nil || receipt.Value["attempt_id"] != row.AttemptID {
		return nil, errors.New(
			"A8_PRODUCT_PUBLICATION_RECOVERY_FAILED: terminal receipt differs",
		)
	}
	durableBytes, bytesErr := contract.Integer(durable.Entry.Payload, "bytes")
	durableSHA, _ := durable.Entry.Payload["sha256"].(string)
	durableID, _ := durable.Entry.Payload["receipt_id"].(string)
	if bytesErr != nil || durableBytes != len(receiptRaw) ||
		durableSHA != contract.SHA256(receiptRaw) ||
		durableID != receipt.ObjectID {
		return nil, errors.New(
			"A8_PRODUCT_PUBLICATION_RECOVERY_FAILED: durable receipt binding differs",
		)
	}
	disposition := ""
	switch {
	case findRecord(records, StateCurrentCommitted) != nil:
		disposition = "COMMITTED_ARCHIVED"
	case findRecord(records, StateEqualReplayClassified) != nil:
		disposition = "EQUAL_REPLAY_ARCHIVED"
	case findRecord(records, StateUnequalConflictClassified) != nil:
		disposition = "UNEQUAL_CONFLICT_ARCHIVED"
	case findRecord(records, StateFailedPrecommit) != nil:
		disposition = "FAILED_PRECOMMIT_ARCHIVED"
	default:
		return nil, errors.New(
			"A8_PRODUCT_PUBLICATION_RECOVERY_FAILED: terminal disposition basis differs",
		)
	}
	summary, err := NewTerminalSummary(
		row, disposition, archiveBinding, *intent, receipt.ObjectID,
	)
	if err != nil {
		return nil, err
	}
	payload := records[len(records)-1].Entry.Payload
	storedBinding, _ := payload["archive_binding"].(map[string]any)
	storedSummary, _ := payload["terminal_summary"].(map[string]any)
	storedIdentity, _ := payload["archive_directory_identity"].(map[string]any)
	identityMap, mapErr := mapFrom(archiveIdentity)
	if mapErr != nil ||
		!equalBytes(contract.Canonical(storedBinding), contract.Canonical(archiveBinding)) ||
		!equalBytes(contract.Canonical(storedSummary), contract.Canonical(summary)) ||
		!equalBytes(contract.Canonical(storedIdentity), contract.Canonical(identityMap)) {
		return nil, errors.New(
			"A8_PRODUCT_PUBLICATION_RECOVERY_FAILED: terminal archive summary differs",
		)
	}
	pointer, _ := receipt.Value["pointer"].(map[string]any)
	return pointer, nil
}

func equalStringSlices(left, right []string) bool {
	if len(left) != len(right) {
		return false
	}
	for index := range left {
		if left[index] != right[index] {
			return false
		}
	}
	return true
}

func nextGeneration(generationsFD int) (uint64, error) {
	names, err := listNames(generationsFD)
	if err != nil {
		return 0, err
	}
	var greatest uint64
	for _, name := range names {
		match := generationPattern.FindStringSubmatch(name)
		if match == nil {
			return 0, errors.New("generation name differs")
		}
		value, err := strconv.ParseUint(match[1], 10, 64)
		if err != nil || value == 0 || value > MaxU53 || value <= greatest {
			return 0, errors.New("generation order differs")
		}
		raw, err := readInstalled(generationsFD, name, 16<<20)
		if err != nil {
			return 0, err
		}
		document, err := contract.ValidateDocument(
			raw,
			contract.SchemaPrefix+"a8-product-publication-generation.v1.schema.json",
			16<<20,
		)
		if err != nil {
			return 0, err
		}
		embedded, err := contract.Integer(document.Value, "generation")
		if err != nil || embedded != int(value) {
			return 0, errors.New("generation filename/content differs")
		}
		greatest = value
	}
	if greatest == MaxU53 {
		return 0, errors.New("A8_PRODUCT_GENERATION_EXHAUSTED")
	}
	return greatest + 1, nil
}

func installedJSON(
	parentFD int, leaf, schema string,
) (contract.Document, error) {
	raw, err := readInstalled(parentFD, leaf, 64<<20)
	if err != nil {
		return contract.Document{}, err
	}
	return contract.ValidateDocument(raw, contract.SchemaPrefix+schema, 64<<20)
}

func provisionCanonicalParents(publicationRootFD int) error {
	for _, path := range [][]string{
		{"generations"},
		{"pointers"},
		{"claims", "sha256"},
	} {
		fd, err := ensureDirectoryPath(publicationRootFD, path...)
		if err != nil {
			return err
		}
		if err := syscall.Close(fd); err != nil {
			return err
		}
	}
	return nil
}

func PublishPrepared(request PublishRequest) (PublishResult, error) {
	var result PublishResult
	if request.PublicationRootFD < 0 || request.StagingRootFD < 0 {
		return result, errors.New("publisher descriptor profile differs")
	}
	if request.ValidationReport == nil ||
		!contract.IsSHA256(request.PublisherSHA256) {
		return result, errors.New("publisher preflight input differs")
	}
	if request.LockTimeout <= 0 {
		request.LockTimeout = 60 * time.Second
	}

	publicationMetaFD, err := ensureDirectory(
		request.PublicationRootFD, ".tetra-a8",
	)
	if err != nil {
		return result, err
	}
	defer syscall.Close(publicationMetaFD)
	if err := ProvisionLock(publicationMetaFD); err != nil {
		return result, err
	}
	layout, err := OpenLayout(
		request.PublicationRootFD, request.StagingRootFD,
	)
	if err != nil {
		return result, err
	}
	defer layout.Close()
	if err := provisionCanonicalParents(request.PublicationRootFD); err != nil {
		return result, err
	}
	lock, err := OpenLock(
		request.PublicationRootFD, publicationMetaFD,
	)
	if err != nil {
		return result, fmt.Errorf("open permanent lock: %w", err)
	}
	defer lock.Close()
	release, err := lock.Acquire(request.LockTimeout)
	if err != nil {
		return result, err
	}
	defer release()

	publicationRoot, err := ObserveDescriptor(
		request.PublicationRootFD, RolePublicationRoot, FileTypeDirectory,
	)
	if err != nil {
		return result, err
	}
	stagingRoot, err := ObserveDescriptor(
		request.StagingRootFD, RoleStagingRoot, FileTypeDirectory,
	)
	if err != nil {
		return result, err
	}
	descriptorSet := DescriptorSet{
		PublicationRoot: publicationRoot, StagingRoot: stagingRoot,
		LockParent: lock.LockParent, LockObject: lock.LockObject,
	}
	if err := descriptorSet.Validate(); err != nil {
		return result, fmt.Errorf("A8_PRODUCT_LOCK_IDENTITY_MISMATCH: %w", err)
	}
	if err := lock.Revalidate(); err != nil {
		return result, fmt.Errorf("post-layout lock revalidation: %w", err)
	}
	publicationCapability, _ := NewPublicationRootCapability(publicationRoot, 10)
	stagingCapability, _ := NewPublicationRootCapability(stagingRoot, 15)
	capsuleID, err := CandidateCapsuleID(request.Product)
	if err != nil {
		return result, err
	}
	bindingID := request.Product.Candidate.ObjectID
	if candidateBindingID, _ := request.Product.Candidate.Value["binding_id"].(string); candidateBindingID != bindingID {
		return result, errors.New("candidate binding identity differs")
	}
	recovered, err := recoverAttempts(
		request, &layout, lock, publicationRoot, stagingRoot,
	)
	if err != nil {
		return result, err
	}
	if recovered != nil {
		if err := validateTerminalArchives(&layout); err != nil {
			return result, err
		}
		if err := lock.Revalidate(); err != nil {
			return result, err
		}
		return *recovered, nil
	}
	if err := validateTerminalArchives(&layout); err != nil {
		return result, err
	}
	attempt, err := ReserveAttempt(&layout, ReserveInput{
		PublicationRoot: publicationCapability, StagingRoot: stagingCapability,
		CapsuleID: capsuleID, BindingID: bindingID,
		PublisherIdentityID: request.PublisherSHA256,
	})
	if err != nil {
		return result, err
	}
	defer attempt.Close()
	result.AttemptID = attempt.Index.AttemptID
	if request.AfterAppend != nil {
		if err := request.AfterAppend(StateAttemptIndexed); err != nil {
			return result, err
		}
	}

	candidateBinding := contract.ObjectBinding(
		request.Product.Candidate, "CANDIDATE",
		"candidate.v3.json", request.Product.Signature,
	)
	validationRaw := contract.Canonical(request.ValidationReport)
	validationID, _ := request.ValidationReport["report_id"].(string)
	publicationCapabilityMap, err := mapFrom(publicationCapability)
	if err != nil {
		return result, err
	}
	stagingCapabilityMap, err := mapFrom(stagingCapability)
	if err != nil {
		return result, err
	}
	lockParentMap, err := mapFrom(lock.LockParent)
	if err != nil {
		return result, err
	}
	lockObjectMap, err := mapFrom(lock.LockObject)
	if err != nil {
		return result, err
	}
	preflightPayload := map[string]any{
		"candidate": candidateBinding,
		"architecture_reviews": contract.ObjectBinding(
			request.Product.ArchitectureReview, "ARCHITECTURE_REVIEW_SET",
			"architecture-review-set.v1.json", request.Product.Signature,
		),
		"production_reviews": contract.ObjectBinding(
			request.Product.ProductionReview, "PRODUCTION_REVIEW_SET",
			"production-review-set.v1.json", request.Product.Signature,
		),
		"source_set": contract.ObjectBinding(
			request.Product.SourceSet, "SOURCE_DIGEST_SET",
			"source-digest-set.v1.json", request.Product.Signature,
		),
		"publication_root":    publicationCapabilityMap,
		"staging_root":        stagingCapabilityMap,
		"lock_parent":         lockParentMap,
		"lock_object":         lockObjectMap,
		"predecessor_pointer": nil,
		"validation_report": bindingFromRaw(
			validationID, "VALIDATION_REPORT", "validation-report.v1.json",
			validationRaw, request.Product.Signature,
		),
	}
	if _, err := appendState(
		&attempt, StatePreflightValidated, preflightPayload,
		request.AfterAppend,
	); err != nil {
		return result, err
	}
	existing, exists, err := inspectExistingPublication(
		request, capsuleID, bindingID, candidateBinding,
	)
	if err != nil {
		return result, err
	}
	if exists {
		return publishExisting(
			request, &layout, lock, &attempt, candidateBinding, existing,
		)
	}
	return publishNew(
		request, &layout, lock, &attempt, candidateBinding,
		capsuleID, bindingID,
	)
}

func recoverAttempts(
	request PublishRequest,
	layout *Layout,
	lock *PermanentLock,
	publicationRoot, stagingRoot DescriptorIdentity,
) (*PublishResult, error) {
	var recoveredResult *PublishResult
	rows, err := loadIndexRows(layout.AttemptIndexFD)
	if err != nil {
		return nil, err
	}
	activeNames, err := listNames(layout.AttemptsFD)
	if err != nil {
		return nil, err
	}
	archiveNames, err := listNames(layout.ArchiveFD)
	if err != nil {
		return nil, err
	}
	activeSet := make(map[string]bool, len(activeNames))
	for _, name := range activeNames {
		activeSet[name] = true
	}
	archiveSet := make(map[string]bool, len(archiveNames))
	for _, name := range archiveNames {
		archiveSet[name] = true
	}
	for _, row := range rows {
		paths, _ := AttemptPaths(row.AttemptOrdinal, row.AttemptID)
		active, archived := activeSet[row.AttemptID], archiveSet[paths.ArchiveLeaf]
		if active && archived {
			return nil, errors.New("A8_PRODUCT_PUBLICATION_RECOVERY_FAILED: attempt exists on both sides")
		}
		attempt := Attempt{Index: row, ActiveFD: -1, JournalFD: -1}
		if archived {
			attempt.ActiveFD, err = openDirectoryPath(
				layout.ArchiveFD, paths.ArchiveLeaf,
			)
			if err != nil {
				return nil, err
			}
		} else if !active {
			attempt.ActiveFD, err = ensureDirectory(layout.AttemptsFD, row.AttemptID)
			if err != nil {
				return nil, err
			}
		} else {
			attempt.ActiveFD, err = openDirectoryPath(layout.AttemptsFD, row.AttemptID)
			if err != nil {
				return nil, err
			}
		}
		if archived {
			attempt.JournalFD, err = openDirectoryPath(attempt.ActiveFD, "journal")
		} else {
			attempt.JournalFD, err = ensureDirectory(attempt.ActiveFD, "journal")
		}
		if err != nil {
			attempt.Close()
			return nil, err
		}
		records, err := LoadJournal(attempt.JournalFD)
		if err != nil {
			attempt.Close()
			return nil, err
		}
		if len(records) == 0 {
			_, raw, err := NewJournalEntry(
				row.AttemptID, 0, StateAttemptIndexed, nil,
				publicationRoot.IdentityID, stagingRoot.IdentityID,
				map[string]any{"attempt_index": indexMap(row)},
			)
			if err != nil {
				attempt.Close()
				return nil, err
			}
			leaf, _ := JournalLeaf(0, StateAttemptIndexed)
			if _, err := InstallImmutable(
				attempt.JournalFD, leaf, raw, 0o600,
			); err != nil {
				attempt.Close()
				return nil, err
			}
			records, err = LoadJournal(attempt.JournalFD)
			if err != nil {
				attempt.Close()
				return nil, err
			}
		}
		last := records[len(records)-1].Entry.State
		if last == StateAttemptArchived {
			attempt.Close()
			if archived {
				continue
			}
			return nil, errors.New("A8_PRODUCT_PUBLICATION_RECOVERY_FAILED: terminal journal is active")
		}
		if last == StateCurrentInstallIntent {
			if err := recoverCurrentIntent(request, &attempt); err != nil {
				attempt.Close()
				return nil, err
			}
			records, err = LoadJournal(attempt.JournalFD)
			if err != nil {
				attempt.Close()
				return nil, err
			}
			last = records[len(records)-1].Entry.State
		}
		if last == StateCurrentCommitted {
			recovered, err := recoverCommittedAttempt(
				request, layout, lock, &attempt, records,
			)
			attempt.Close()
			if err != nil {
				return nil, err
			}
			recoveredResult = &recovered
			continue
		}
		switch last {
		case StateReceiptPrepared, StateReceiptInstalled, StateReceiptDurable,
			StateAttemptArchiveIntent:
			recovered, err := recoverReceiptAndArchive(
				request, layout, lock, &attempt, records, archived,
			)
			attempt.Close()
			if err != nil {
				return nil, err
			}
			recoveredResult = &recovered
			continue
		}
		switch last {
		case StatePreflightValidated, StateGenerationReserved,
			StateClaimInstalled, StateImmutablePointerInstalled:
			preflight := findRecord(records, StatePreflightValidated)
			candidateBinding, _ :=
				preflight.Entry.Payload["candidate"].(map[string]any)
			expectedCandidate := contract.ObjectBinding(
				request.Product.Candidate, "CANDIDATE",
				"candidate.v3.json", request.Product.Signature,
			)
			if candidateBinding == nil ||
				!equalBytes(
					contract.Canonical(candidateBinding),
					contract.Canonical(expectedCandidate),
				) ||
				row.CapsuleID != mustCandidateCapsuleID(request.Product) ||
				row.BindingID != request.Product.Candidate.ObjectID {
				attempt.Close()
				return nil, errors.New(
					"A8_PRODUCT_PUBLICATION_RECOVERY_FAILED: restart input differs",
				)
			}
			recoveryRequest := request
			recoveryRequest.PublisherSHA256 = row.PublisherIdentityID
			recoveryRequest.recovering = true
			recovered, err := publishNew(
				recoveryRequest, layout, lock, &attempt,
				candidateBinding, row.CapsuleID, row.BindingID,
			)
			attempt.Close()
			if err != nil {
				return nil, err
			}
			recoveredResult = &recovered
			continue
		}
		switch last {
		case StateAttemptIndexed:
		default:
			attempt.Close()
			return nil, fmt.Errorf(
				"A8_PRODUCT_PUBLICATION_RECOVERY_FAILED: unsupported recovery state %s",
				last,
			)
		}
		preflight := findRecord(records, StatePreflightValidated)
		var candidateBinding map[string]any
		var signature map[string]any
		inputSetID := row.RowID
		if preflight != nil {
			candidateBinding, _ = preflight.Entry.Payload["candidate"].(map[string]any)
			report, _ := preflight.Entry.Payload["validation_report"].(map[string]any)
			if value, ok := report["object_id"].(string); ok {
				inputSetID = value
			}
			signature, _ = candidateBinding["rust_signature"].(map[string]any)
		}
		if candidateBinding == nil {
			signature = request.Product.Signature
		}
		failure, err := NewPublicationFailure(
			row.AttemptID, "A8_PRODUCT_PUBLICATION_RECOVERY_FAILED",
			inputSetID, "precommit attempt recovered forward to failure",
		)
		if err != nil {
			attempt.Close()
			return nil, err
		}
		if _, err := appendState(
			&attempt, StateFailedPrecommit,
			map[string]any{
				"failure": failure, "failure_stage": "RECOVERY",
				"canonical_change_count": 0,
			},
			nil,
		); err != nil {
			attempt.Close()
			return nil, err
		}
		stage := "RECOVERY"
		outcome, err := NewTransactionOutcome(
			"FAILED", nil, nil, failure, &stage, 0, false,
		)
		if err != nil {
			attempt.Close()
			return nil, err
		}
		var generation uint64
		var generationRecord map[string]any
		if record := findRecord(records, StateGenerationReserved); record != nil {
			generationRecord, _ = record.Entry.Payload["generation"].(map[string]any)
			if value, valueErr := contract.Integer(
				generationRecord, "generation",
			); valueErr == nil {
				generation = uint64(value)
			}
		}
		recoveryRequest := request
		recoveryRequest.PublisherSHA256 = row.PublisherIdentityID
		recoveryRequest.Product.Signature = signature
		recovered, err := finishAttempt(
			recoveryRequest, layout, lock, &attempt,
			candidateBinding, generation, generationRecord,
			nil, nil, nil, []map[string]any{}, outcome,
			"FAILED_PRECOMMIT_ARCHIVED",
		)
		if err != nil {
			attempt.Close()
			return nil, err
		}
		attempt.Close()
		recoveredResult = &recovered
	}
	return recoveredResult, nil
}

func findRecord(records []JournalRecord, state State) *JournalRecord {
	for index := range records {
		if records[index].Entry.State == state {
			return &records[index]
		}
	}
	return nil
}

func mustCandidateCapsuleID(product ProductInputs) string {
	value, err := CandidateCapsuleID(product)
	if err != nil {
		return ""
	}
	return value
}

func recoverCurrentIntent(
	request PublishRequest,
	attempt *Attempt,
) error {
	records, err := LoadJournal(attempt.JournalFD)
	if err != nil {
		return err
	}
	generationRecord := findRecord(records, StateGenerationReserved)
	pointerRecord := findRecord(records, StateImmutablePointerInstalled)
	intent := findRecord(records, StateCurrentInstallIntent)
	if generationRecord == nil || pointerRecord == nil || intent == nil {
		return errors.New("A8_PRODUCT_PUBLICATION_RECOVERY_FAILED: current intent basis differs")
	}
	generationValue, err := contract.Integer(
		generationRecord.Entry.Payload["generation"].(map[string]any),
		"generation",
	)
	if err != nil || generationValue <= 0 {
		return errors.New("A8_PRODUCT_PUBLICATION_RECOVERY_FAILED: generation differs")
	}
	generationLeaf := fmt.Sprintf("%020d.v1.json", generationValue)
	pointersFD, err := openDirectoryPath(request.PublicationRootFD, "pointers")
	if err != nil {
		return err
	}
	defer syscall.Close(pointersFD)
	pointerRaw, err := readInstalled(pointersFD, generationLeaf, 16<<20)
	if err != nil {
		return err
	}
	pointerBinding, _ := pointerRecord.Entry.Payload["pointer_binding"].(map[string]any)
	if pointerBinding == nil ||
		pointerBinding["sha256"] != contract.SHA256(pointerRaw) {
		return errors.New("A8_PRODUCT_PUBLICATION_RECOVERY_FAILED: pointer binding differs")
	}
	currentRaw, currentErr := readInstalled(
		request.PublicationRootFD, "current.v1.json", 16<<20,
	)
	if errors.Is(currentErr, syscall.ENOENT) {
		stagedRaw, err := readInstalled(
			attempt.ActiveFD, "current-pointer.v1.json.tmp", 16<<20,
		)
		if err != nil || !equalBytes(stagedRaw, pointerRaw) {
			return errors.New("A8_PRODUCT_PUBLICATION_RECOVERY_FAILED: staged pointer differs")
		}
		if err := renameAt2(
			attempt.ActiveFD, "current-pointer.v1.json.tmp",
			request.PublicationRootFD, "current.v1.json", true,
		); err != nil {
			return err
		}
		currentRaw = pointerRaw
	} else if currentErr != nil {
		return currentErr
	} else if !equalBytes(currentRaw, pointerRaw) {
		return errors.New("A8_PRODUCT_PUBLICATION_RECOVERY_FAILED: current commit is ambiguous")
	}
	if err := syscall.Fsync(request.PublicationRootFD); err != nil {
		return err
	}
	signature, _ := pointerBinding["rust_signature"].(map[string]any)
	currentBinding := bindingFromRaw(
		pointerBinding["object_id"].(string), "POINTER",
		"current.v1.json", currentRaw, signature,
	)
	_, err = appendState(
		attempt, StateCurrentCommitted,
		map[string]any{
			"pointer": pointerBinding, "commit_readback": currentBinding,
			"root_fsync_complete": true,
			"commit_entry_kind":   "CURRENT_POINTER",
		},
		nil,
	)
	return err
}

func recoverCommittedAttempt(
	request PublishRequest,
	layout *Layout,
	lock *PermanentLock,
	attempt *Attempt,
	records []JournalRecord,
) (PublishResult, error) {
	preflight := findRecord(records, StatePreflightValidated)
	generation := findRecord(records, StateGenerationReserved)
	claim := findRecord(records, StateClaimInstalled)
	pointer := findRecord(records, StateImmutablePointerInstalled)
	committed := findRecord(records, StateCurrentCommitted)
	if preflight == nil || generation == nil || claim == nil ||
		pointer == nil || committed == nil {
		return PublishResult{}, errors.New(
			"A8_PRODUCT_PUBLICATION_RECOVERY_FAILED: committed basis differs",
		)
	}
	candidateBinding, _ := preflight.Entry.Payload["candidate"].(map[string]any)
	generationRecord, _ := generation.Entry.Payload["generation"].(map[string]any)
	generationBinding, _ := generation.Entry.Payload["generation_binding"].(map[string]any)
	installedCandidate, _ := claim.Entry.Payload["binding"].(map[string]any)
	acceptanceBinding, _ := claim.Entry.Payload["acceptance_receipt"].(map[string]any)
	claimBinding, _ := claim.Entry.Payload["claim"].(map[string]any)
	pointerBinding, _ := pointer.Entry.Payload["pointer_binding"].(map[string]any)
	currentBinding, _ := committed.Entry.Payload["commit_readback"].(map[string]any)
	for _, binding := range []map[string]any{
		candidateBinding, generationBinding, installedCandidate,
		acceptanceBinding, claimBinding, pointerBinding, currentBinding,
	} {
		if binding == nil {
			return PublishResult{}, errors.New(
				"A8_PRODUCT_PUBLICATION_RECOVERY_FAILED: committed binding absent",
			)
		}
	}
	generationValue, err := contract.Integer(generationRecord, "generation")
	if err != nil || generationValue <= 0 {
		return PublishResult{}, errors.New(
			"A8_PRODUCT_PUBLICATION_RECOVERY_FAILED: committed generation differs",
		)
	}
	bindings := []struct {
		kind    string
		binding map[string]any
	}{
		{"GENERATION", generationBinding},
		{"BINDING", installedCandidate},
		{"ACCEPTANCE_RECEIPT", acceptanceBinding},
		{"CLAIM", claimBinding},
		{"IMMUTABLE_POINTER", pointerBinding},
		{"CURRENT_POINTER", currentBinding},
	}
	steps := make([]map[string]any, len(bindings))
	for index, item := range bindings {
		steps[index], _ = NewPublicationStep(
			uint32(index), item.kind, item.binding,
		)
	}
	outcome, err := NewTransactionOutcome(
		"RECOVERED", claimBinding, pointerBinding, nil, nil, 1, false,
	)
	if err != nil {
		return PublishResult{}, err
	}
	recoveryRequest := request
	recoveryRequest.PublisherSHA256 = attempt.Index.PublisherIdentityID
	recoveryRequest.Product.Signature, _ =
		candidateBinding["rust_signature"].(map[string]any)
	return finishAttempt(
		recoveryRequest, layout, lock, attempt, candidateBinding,
		uint64(generationValue), generationRecord,
		claimBinding, pointerBinding, nil, steps, outcome,
		"COMMITTED_ARCHIVED",
	)
}

func recoverReceiptAndArchive(
	request PublishRequest,
	layout *Layout,
	lock *PermanentLock,
	attempt *Attempt,
	records []JournalRecord,
	alreadyArchived bool,
) (PublishResult, error) {
	preflight := findRecord(records, StatePreflightValidated)
	prepared := findRecord(records, StateReceiptPrepared)
	if prepared == nil {
		return PublishResult{}, errors.New(
			"A8_PRODUCT_PUBLICATION_RECOVERY_FAILED: receipt basis differs",
		)
	}
	outcome, _ := prepared.Entry.Payload["outcome"].(map[string]any)
	rawSteps, _ := prepared.Entry.Payload["steps"].([]any)
	kind, _ := outcome["kind"].(string)
	var candidateBinding map[string]any
	if preflight != nil {
		candidateBinding, _ = preflight.Entry.Payload["candidate"].(map[string]any)
	}
	if (candidateBinding == nil && kind != "FAILED") ||
		outcome == nil || rawSteps == nil {
		return PublishResult{}, errors.New(
			"A8_PRODUCT_PUBLICATION_RECOVERY_FAILED: prepared payload differs",
		)
	}
	steps := make([]map[string]any, len(rawSteps))
	for index, raw := range rawSteps {
		steps[index], _ = raw.(map[string]any)
		if steps[index] == nil {
			return PublishResult{}, errors.New(
				"A8_PRODUCT_PUBLICATION_RECOVERY_FAILED: prepared step differs",
			)
		}
	}
	var generation uint64
	var generationRecord map[string]any
	var predecessor map[string]any
	if kind == "CREATED" || kind == "RECOVERED" || kind == "EQUAL_REPLAY" {
		currentRaw, err := readInstalled(
			request.PublicationRootFD, "current.v1.json", 16<<20,
		)
		if err != nil {
			return PublishResult{}, err
		}
		current, err := contract.ValidateDocument(
			currentRaw,
			contract.SchemaPrefix+"a8-product-publication-pointer.v1.schema.json",
			16<<20,
		)
		if err != nil {
			return PublishResult{}, err
		}
		value, err := contract.Integer(current.Value, "generation")
		if err != nil || value <= 0 {
			return PublishResult{}, errors.New(
				"A8_PRODUCT_PUBLICATION_RECOVERY_FAILED: receipt generation differs",
			)
		}
		generation = uint64(value)
		generationsFD, err := openDirectoryPath(
			request.PublicationRootFD, "generations",
		)
		if err != nil {
			return PublishResult{}, err
		}
		document, readErr := installedJSON(
			generationsFD, fmt.Sprintf("%020d.v1.json", generation),
			"a8-product-publication-generation.v1.schema.json",
		)
		syscall.Close(generationsFD)
		if readErr != nil {
			return PublishResult{}, readErr
		}
		generationRecord = document.Value
		if kind == "EQUAL_REPLAY" {
			predecessor = current.Value
		} else if value, ok := preflight.Entry.Payload["predecessor_pointer"].(map[string]any); ok {
			predecessor = value
		}
	} else if kind == "UNEQUAL_CONFLICT" {
		currentRaw, err := readInstalled(
			request.PublicationRootFD, "current.v1.json", 16<<20,
		)
		if err == nil {
			current, validateErr := contract.ValidateDocument(
				currentRaw,
				contract.SchemaPrefix+"a8-product-publication-pointer.v1.schema.json",
				16<<20,
			)
			if validateErr != nil {
				return PublishResult{}, validateErr
			}
			predecessor = current.Value
		}
	}
	claimBinding, _ := outcome["claim"].(map[string]any)
	pointerBinding, _ := outcome["pointer"].(map[string]any)
	lockIdentity, err := mapFrom(lock.Identity)
	if err != nil {
		return PublishResult{}, err
	}
	recoveryRequest := request
	recoveryRequest.PublisherSHA256 = attempt.Index.PublisherIdentityID
	if candidateBinding != nil {
		recoveryRequest.Product.Signature, _ =
			candidateBinding["rust_signature"].(map[string]any)
	}
	receipt, receiptRaw, err := NewTransactionReceipt(TransactionReceiptInput{
		AttemptID:       attempt.Index.AttemptID,
		Publisher:       publisherPath,
		PublisherSHA256: attempt.Index.PublisherIdentityID,
		Candidate:       candidateBinding, CapsuleID: attempt.Index.CapsuleID,
		BindingID: attempt.Index.BindingID, LockIdentity: lockIdentity,
		Predecessor: predecessor, Generation: generation,
		GenerationRecord: generationRecord,
		Claim:            claimBinding, Pointer: pointerBinding,
		Prepared: *prepared, Steps: steps, Outcome: outcome,
		Limits: contract.LimitProfile(
			"A8_PRODUCT_PUBLICATION_V2", 16<<20,
		),
		Nonclaims: contract.NonclaimSet(
			[]string{"NO_EXTERNAL_PUBLICATION"},
		),
	})
	if err != nil {
		return PublishResult{}, err
	}
	result := PublishResult{
		Receipt: receipt, ReceiptRaw: receiptRaw,
		Outcome: outcome, AttemptID: attempt.Index.AttemptID,
	}
	last := records[len(records)-1].Entry.State
	receiptLeaf := attempt.Index.AttemptID + ".transaction.v2.json"
	receiptPath := ".tetra-a8/receipts/" + receiptLeaf
	if last == StateReceiptPrepared {
		if _, err := InstallImmutable(
			layout.ReceiptsFD, receiptLeaf, receiptRaw, 0o600,
		); err != nil {
			return result, err
		}
		receiptBinding := bindingFromRaw(
			receipt["receipt_id"].(string), "TRANSACTION_RECEIPT",
			receiptPath, receiptRaw, recoveryRequest.Product.Signature,
		)
		if _, err := appendState(
			attempt, StateReceiptInstalled,
			map[string]any{
				"receipt_id": receipt["receipt_id"], "bytes": len(receiptRaw),
				"sha256":             contract.SHA256(receiptRaw),
				"installed_relative": receiptPath, "readback": receiptBinding,
			},
			nil,
		); err != nil {
			return result, err
		}
		last = StateReceiptInstalled
	}
	if last == StateReceiptInstalled {
		existing, err := readInstalled(
			layout.ReceiptsFD, receiptLeaf, len(receiptRaw),
		)
		if err != nil || !equalBytes(existing, receiptRaw) {
			return result, errors.New(
				"A8_PRODUCT_PUBLICATION_RECOVERY_FAILED: receipt readback differs",
			)
		}
		if err := syscall.Fsync(layout.ReceiptsFD); err != nil {
			return result, err
		}
		parent, err := ObserveDescriptor(
			layout.ReceiptsFD, "RECEIPT_PARENT", FileTypeDirectory,
		)
		if err != nil {
			return result, err
		}
		parentMap, err := mapFrom(parent)
		if err != nil {
			return result, err
		}
		if _, err := appendState(
			attempt, StateReceiptDurable,
			map[string]any{
				"receipt_id": receipt["receipt_id"], "bytes": len(receiptRaw),
				"sha256":                  contract.SHA256(receiptRaw),
				"receipt_parent_identity": parentMap,
				"parent_fsync_complete":   true,
			},
			nil,
		); err != nil {
			return result, err
		}
		last = StateReceiptDurable
	}
	if last == StateReceiptDurable {
		if request.ReceiptWriter != nil {
			if err := request.ReceiptWriter(receiptRaw); err != nil {
				return result, err
			}
		}
		records, err = LoadJournal(attempt.JournalFD)
		if err != nil {
			return result, err
		}
		durable := records[len(records)-1]
		durableBinding := bindingFromRaw(
			durable.Entry.EntryID, "JOURNAL_ENTRY",
			attempt.Index.JournalRelative+"/"+
				fmt.Sprintf("%016d.%s.v2.json", durable.Entry.Ordinal, durable.Entry.State),
			durable.Raw, recoveryRequest.Product.Signature,
		)
		if _, err := appendState(
			attempt, StateAttemptArchiveIntent,
			map[string]any{
				"destination_relative":  mustAttemptPaths(attempt.Index).ArchiveRelative,
				"receipt_durable_entry": durableBinding,
			},
			nil,
		); err != nil {
			return result, err
		}
		last = StateAttemptArchiveIntent
	}
	if last != StateAttemptArchiveIntent {
		return result, errors.New(
			"A8_PRODUCT_PUBLICATION_RECOVERY_FAILED: archive intent absent",
		)
	}
	if err := completeArchive(
		recoveryRequest, layout, lock, attempt,
		receipt["receipt_id"].(string), kind, alreadyArchived,
	); err != nil {
		return result, err
	}
	return result, nil
}

func completeArchive(
	request PublishRequest,
	layout *Layout,
	lock *PermanentLock,
	attempt *Attempt,
	receiptID, outcomeKind string,
	alreadyArchived bool,
) error {
	records, err := LoadJournal(attempt.JournalFD)
	if err != nil {
		return err
	}
	intent := findRecord(records, StateAttemptArchiveIntent)
	durable := findRecord(records, StateReceiptDurable)
	if intent == nil || durable == nil {
		return errors.New("A8_PRODUCT_PUBLICATION_RECOVERY_FAILED: archive basis differs")
	}
	paths := mustAttemptPaths(attempt.Index)
	attempt.Close()
	if !alreadyArchived {
		if err := renameAt2(
			layout.AttemptsFD, attempt.Index.AttemptID,
			layout.ArchiveFD, paths.ArchiveLeaf, true,
		); err != nil {
			return err
		}
	}
	if err := syscall.Fsync(layout.AttemptsFD); err != nil {
		return err
	}
	if err := syscall.Fsync(layout.ArchiveFD); err != nil {
		return err
	}
	archiveFD, err := openDirectoryPath(layout.ArchiveFD, paths.ArchiveLeaf)
	if err != nil {
		return err
	}
	journalFD, err := openDirectoryPath(archiveFD, "journal")
	if err != nil {
		syscall.Close(archiveFD)
		return err
	}
	attempt.ActiveFD, attempt.JournalFD = archiveFD, journalFD
	archiveIdentity, err := ObserveDescriptor(
		archiveFD, "ARCHIVE_DIRECTORY", FileTypeDirectory,
	)
	if err != nil {
		return err
	}
	archiveIdentityMap, err := mapFrom(archiveIdentity)
	if err != nil {
		return err
	}
	archiveBinding, err := NewArchiveBinding(
		attempt.Index.AttemptOrdinal, attempt.Index.AttemptID,
		archiveIdentity.IdentityID, *intent, *durable,
	)
	if err != nil {
		return err
	}
	disposition := map[string]string{
		"CREATED":          "COMMITTED_ARCHIVED",
		"RECOVERED":        "COMMITTED_ARCHIVED",
		"EQUAL_REPLAY":     "EQUAL_REPLAY_ARCHIVED",
		"UNEQUAL_CONFLICT": "UNEQUAL_CONFLICT_ARCHIVED",
		"FAILED":           "FAILED_PRECOMMIT_ARCHIVED",
	}[outcomeKind]
	if disposition == "" {
		return errors.New("A8_PRODUCT_PUBLICATION_RECOVERY_FAILED: outcome differs")
	}
	summary, err := NewTerminalSummary(
		attempt.Index, disposition, archiveBinding, *intent, receiptID,
	)
	if err != nil {
		return err
	}
	if _, err := appendState(
		attempt, StateAttemptArchived,
		map[string]any{
			"archive_binding": archiveBinding, "terminal_summary": summary,
			"archive_directory_identity":    archiveIdentityMap,
			"source_parent_fsync_complete":  true,
			"archive_parent_fsync_complete": true,
		},
		nil,
	); err != nil {
		return err
	}
	if err := syscall.Fsync(journalFD); err != nil {
		return err
	}
	if err := syscall.Fsync(archiveFD); err != nil {
		return err
	}
	return lock.Revalidate()
}

type existingPublication struct {
	Equal             bool
	Generation        uint64
	GenerationRecord  map[string]any
	Pointer           map[string]any
	GenerationBinding map[string]any
	CandidateBinding  map[string]any
	AcceptanceBinding map[string]any
	ClaimBinding      map[string]any
	PointerBinding    map[string]any
}

func inspectExistingPublication(
	request PublishRequest,
	capsuleID, bindingID string,
	candidateBinding map[string]any,
) (existingPublication, bool, error) {
	var result existingPublication
	currentRaw, err := readInstalled(
		request.PublicationRootFD, "current.v1.json", 16<<20,
	)
	if errors.Is(err, syscall.ENOENT) {
		return result, false, nil
	}
	if err != nil {
		return result, false, err
	}
	current, err := contract.ValidateDocument(
		currentRaw,
		contract.SchemaPrefix+"a8-product-publication-pointer.v1.schema.json",
		16<<20,
	)
	if err != nil {
		return result, false, err
	}
	result.Pointer = current.Value
	if current.Value["capsule_id"] != capsuleID ||
		current.Value["binding_id"] != bindingID {
		return result, true, nil
	}
	generationValue, err := contract.Integer(current.Value, "generation")
	if err != nil || generationValue <= 0 {
		return result, false, errors.New("current generation differs")
	}
	result.Generation = uint64(generationValue)
	generationLeaf := fmt.Sprintf("%020d.v1.json", generationValue)
	generationsFD, err := openDirectoryPath(
		request.PublicationRootFD, "generations",
	)
	if err != nil {
		return result, false, err
	}
	defer syscall.Close(generationsFD)
	generation, err := installedJSON(
		generationsFD, generationLeaf,
		"a8-product-publication-generation.v1.schema.json",
	)
	if err != nil {
		return result, false, err
	}
	result.GenerationRecord = generation.Value
	pointersFD, err := openDirectoryPath(request.PublicationRootFD, "pointers")
	if err != nil {
		return result, false, err
	}
	defer syscall.Close(pointersFD)
	immutablePointerRaw, err := readInstalled(
		pointersFD, generationLeaf, 16<<20,
	)
	if err != nil {
		return result, false, err
	}
	if !equalBytes(immutablePointerRaw, currentRaw) {
		return result, true, nil
	}
	claimFD, err := openDirectoryPath(
		request.PublicationRootFD, "claims", "sha256",
		capsuleID[:2], capsuleID,
	)
	if err != nil {
		return result, false, err
	}
	defer syscall.Close(claimFD)
	candidateRaw, err := readInstalled(claimFD, "binding.v3.json", maxProductInput)
	if err != nil {
		return result, false, err
	}
	acceptanceRaw, err := readInstalled(
		claimFD, "acceptance-receipt.v2.json", 64<<20,
	)
	if err != nil {
		return result, false, err
	}
	claimRaw, err := readInstalled(claimFD, "claim.v2.json", 64<<20)
	if err != nil {
		return result, false, err
	}
	if !equalBytes(candidateRaw, request.Product.Candidate.Raw) {
		return result, true, nil
	}
	ownerAttemptID, _ := generation.Value["owner_attempt_id"].(string)
	var predecessorID *string
	if value, ok := generation.Value["predecessor_pointer_id"].(string); ok {
		predecessorID = &value
	}
	expectedGeneration, err := NewPublicationGeneration(
		result.Generation, capsuleID, bindingID, predecessorID,
		ownerAttemptID, request.Product.SourceSet.Value,
	)
	if err != nil ||
		!equalBytes(contract.Canonical(expectedGeneration), generation.Raw) {
		return result, true, nil
	}
	claimTarget, _ := NewClaimTarget(capsuleID, bindingID, result.Generation)
	pointerTarget, _ := NewPointerTarget(result.Generation, predecessorID)
	disjointness, err := contract.Object(
		request.Product.ProductionReview.Value, "author_disjointness",
	)
	if err != nil {
		return result, false, err
	}
	expectedAcceptance, err := NewAcceptanceReceipt(
		candidateBinding, request.Product.ArchitectureReview.Value,
		request.Product.ProductionReview.Value, disjointness,
		publisherPath, request.PublisherSHA256, publisherRowID,
		request.Product.SourceSet.Value, expectedGeneration,
		claimTarget, pointerTarget,
	)
	if err != nil {
		return result, false, err
	}
	if !equalBytes(contract.Canonical(expectedAcceptance), acceptanceRaw) {
		return result, true, nil
	}
	expectedClaim, err := NewPublicationClaim(
		capsuleID, bindingID, contract.SHA256(candidateRaw),
		expectedAcceptance, acceptanceRaw, result.Generation,
		expectedGeneration, claimTarget, pointerTarget,
		publisherPath, request.PublisherSHA256, request.Product.SourceSet.Value,
	)
	if err != nil || !equalBytes(contract.Canonical(expectedClaim), claimRaw) {
		return result, true, nil
	}
	expectedPointer, err := NewPublicationPointer(
		result.Generation, capsuleID, bindingID, claimTarget,
		expectedClaim, contract.SHA256(candidateRaw),
		expectedAcceptance, predecessorID, request.Product.SourceSet.Value,
	)
	if err != nil ||
		!equalBytes(contract.Canonical(expectedPointer), currentRaw) {
		return result, true, nil
	}
	result.GenerationBinding = bindingFromRaw(
		expectedGeneration["generation_id"].(string), "GENERATION",
		"generations/"+generationLeaf, generation.Raw, request.Product.Signature,
	)
	result.CandidateBinding = bindingFromRaw(
		bindingID, "CANDIDATE", claimTarget["binding_path"].(string),
		candidateRaw, request.Product.Signature,
	)
	result.AcceptanceBinding = bindingFromRaw(
		expectedAcceptance["receipt_id"].(string), "ACCEPTANCE_RECEIPT",
		claimTarget["acceptance_receipt_path"].(string),
		acceptanceRaw, request.Product.Signature,
	)
	result.ClaimBinding = bindingFromRaw(
		expectedClaim["claim_id"].(string), "CLAIM",
		claimTarget["claim_directory"].(string)+"/claim.v2.json",
		claimRaw, request.Product.Signature,
	)
	result.PointerBinding = bindingFromRaw(
		expectedPointer["pointer_id"].(string), "POINTER",
		"pointers/"+generationLeaf, currentRaw, request.Product.Signature,
	)
	result.Equal = true
	return result, true, nil
}

func publishExisting(
	request PublishRequest,
	layout *Layout,
	lock *PermanentLock,
	attempt *Attempt,
	candidateBinding map[string]any,
	existing existingPublication,
) (PublishResult, error) {
	if existing.Equal {
		equalBindings := []any{
			existing.GenerationBinding, existing.CandidateBinding,
			existing.AcceptanceBinding, existing.ClaimBinding,
			existing.PointerBinding,
		}
		if _, err := appendState(
			attempt, StateEqualReplayClassified,
			map[string]any{
				"equal_binding_count": 5, "equal_bindings": equalBindings,
			},
			request.AfterAppend,
		); err != nil {
			return PublishResult{}, err
		}
		steps := make([]map[string]any, len(equalBindings))
		for index, raw := range equalBindings {
			steps[index], _ = NewPublicationStep(
				uint32(index), "EQUAL_REPLAY_READBACK", raw.(map[string]any),
			)
		}
		outcome, err := NewTransactionOutcome(
			"EQUAL_REPLAY", existing.ClaimBinding,
			existing.PointerBinding, nil, nil, 0, false,
		)
		if err != nil {
			return PublishResult{}, err
		}
		return finishAttempt(
			request, layout, lock, attempt, candidateBinding,
			existing.Generation, existing.GenerationRecord,
			existing.ClaimBinding, existing.PointerBinding,
			existing.Pointer, steps, outcome, "EQUAL_REPLAY_ARCHIVED",
		)
	}
	reportID, _ := request.ValidationReport["report_id"].(string)
	failure, err := NewPublicationFailure(
		attempt.Index.AttemptID, "A8_PRODUCT_PUBLICATION_CONFLICT",
		reportID, "existing accepted publication differs",
	)
	if err != nil {
		return PublishResult{}, err
	}
	if _, err := appendState(
		attempt, StateUnequalConflictClassified,
		map[string]any{"failure": failure}, request.AfterAppend,
	); err != nil {
		return PublishResult{}, err
	}
	stage := "PREFLIGHT"
	outcome, err := NewTransactionOutcome(
		"UNEQUAL_CONFLICT", nil, nil, failure, &stage, 0, false,
	)
	if err != nil {
		return PublishResult{}, err
	}
	result, err := finishAttempt(
		request, layout, lock, attempt, candidateBinding,
		0, nil, nil, nil, existing.Pointer, []map[string]any{}, outcome,
		"UNEQUAL_CONFLICT_ARCHIVED",
	)
	if err != nil {
		return result, err
	}
	return result, ErrPublicationConflict
}

func publishNew(
	request PublishRequest,
	layout *Layout,
	lock *PermanentLock,
	attempt *Attempt,
	candidateBinding map[string]any,
	capsuleID, bindingID string,
) (PublishResult, error) {
	result := PublishResult{AttemptID: attempt.Index.AttemptID}
	generationsFD, err := ensureDirectory(
		request.PublicationRootFD, "generations",
	)
	if err != nil {
		return result, err
	}
	defer syscall.Close(generationsFD)
	pointersFD, err := ensureDirectory(request.PublicationRootFD, "pointers")
	if err != nil {
		return result, err
	}
	defer syscall.Close(pointersFD)
	claimParentFD, err := ensureDirectoryPath(
		request.PublicationRootFD, "claims", "sha256", capsuleID[:2],
	)
	if err != nil {
		return result, err
	}
	defer syscall.Close(claimParentFD)
	records, err := LoadJournal(attempt.JournalFD)
	if err != nil {
		return result, err
	}
	isRecovery := request.recovering || len(records) > 2
	var generation uint64
	var generationRecord, generationBinding map[string]any
	var generationRaw []byte
	if record := findRecord(records, StateGenerationReserved); record != nil {
		generationRecord, _ = record.Entry.Payload["generation"].(map[string]any)
		generationBinding, _ = record.Entry.Payload["generation_binding"].(map[string]any)
		value, valueErr := contract.Integer(generationRecord, "generation")
		if valueErr != nil || value <= 0 || generationBinding == nil {
			return result, errors.New(
				"A8_PRODUCT_PUBLICATION_RECOVERY_FAILED: reserved generation differs",
			)
		}
		generation = uint64(value)
		generationRaw = contract.Canonical(generationRecord)
	} else {
		generation, err = nextGeneration(generationsFD)
		if err != nil {
			return result, err
		}
		generationRecord, err = NewPublicationGeneration(
			generation, capsuleID, bindingID, nil,
			attempt.Index.AttemptID, request.Product.SourceSet.Value,
		)
		if err != nil {
			return result, err
		}
		generationRaw = contract.Canonical(generationRecord)
		generationLeaf := fmt.Sprintf("%020d.v1.json", generation)
		if _, err := InstallImmutable(
			generationsFD, generationLeaf, generationRaw, 0o644,
		); err != nil {
			return result, err
		}
		generationBinding = bindingFromRaw(
			generationRecord["generation_id"].(string), "GENERATION",
			"generations/"+generationLeaf, generationRaw, request.Product.Signature,
		)
		if _, err := appendState(
			attempt, StateGenerationReserved,
			map[string]any{
				"generation":         generationRecord,
				"generation_binding": generationBinding,
			},
			request.AfterAppend,
		); err != nil {
			return result, err
		}
	}
	generationLeaf := fmt.Sprintf("%020d.v1.json", generation)
	installedGeneration, err := readInstalled(
		generationsFD, generationLeaf, len(generationRaw),
	)
	if err != nil || !equalBytes(installedGeneration, generationRaw) {
		return result, errors.New(
			"A8_PRODUCT_PUBLICATION_RECOVERY_FAILED: generation readback differs",
		)
	}
	steps := make([]map[string]any, 0, 6)
	step, _ := NewPublicationStep(0, "GENERATION", generationBinding)
	steps = append(steps, step)

	claimTarget, _ := NewClaimTarget(capsuleID, bindingID, generation)
	pointerTarget, _ := NewPointerTarget(generation, nil)
	authorDisjointness, err := contract.Object(
		request.Product.ProductionReview.Value, "author_disjointness",
	)
	if err != nil {
		return result, err
	}
	acceptance, err := NewAcceptanceReceipt(
		candidateBinding, request.Product.ArchitectureReview.Value,
		request.Product.ProductionReview.Value, authorDisjointness,
		publisherPath, request.PublisherSHA256, publisherRowID,
		request.Product.SourceSet.Value, generationRecord,
		claimTarget, pointerTarget,
	)
	if err != nil {
		return result, err
	}
	acceptanceRaw := contract.Canonical(acceptance)
	claim, err := NewPublicationClaim(
		capsuleID, bindingID, contract.SHA256(request.Product.Candidate.Raw),
		acceptance, acceptanceRaw, generation, generationRecord,
		claimTarget, pointerTarget, publisherPath, request.PublisherSHA256,
		request.Product.SourceSet.Value,
	)
	if err != nil {
		return result, err
	}
	claimRaw := contract.Canonical(claim)
	pointer, err := NewPublicationPointer(
		generation, capsuleID, bindingID, claimTarget, claim,
		contract.SHA256(request.Product.Candidate.Raw), acceptance, nil,
		request.Product.SourceSet.Value,
	)
	if err != nil {
		return result, err
	}
	pointerRaw := contract.Canonical(pointer)

	var claimBinding, acceptanceBinding, installedCandidateBinding map[string]any
	claimRecord := findRecord(records, StateClaimInstalled)
	if claimRecord == nil {
		stagedClaimFD, err := ensureDirectory(attempt.ActiveFD, "claim.v2.stage")
		if err != nil {
			return result, err
		}
		for _, item := range []struct {
			leaf string
			raw  []byte
		}{
			{"binding.v3.json", request.Product.Candidate.Raw},
			{"acceptance-receipt.v2.json", acceptanceRaw},
			{"claim.v2.json", claimRaw},
		} {
			if _, err := InstallImmutable(
				stagedClaimFD, item.leaf, item.raw, 0o644,
			); err != nil {
				syscall.Close(stagedClaimFD)
				return result, err
			}
		}
		if err := syscall.Fsync(stagedClaimFD); err != nil {
			syscall.Close(stagedClaimFD)
			return result, err
		}
		syscall.Close(stagedClaimFD)
		if err := renameAt2(
			attempt.ActiveFD, "claim.v2.stage",
			claimParentFD, capsuleID, true,
		); err != nil {
			return result, err
		}
		if err := syscall.Fsync(claimParentFD); err != nil {
			return result, err
		}
		claimParentIdentity, err := ObserveDescriptor(
			claimParentFD, "CLAIM_PARENT", FileTypeDirectory,
		)
		if err != nil {
			return result, err
		}
		claimParentMap, err := mapFrom(claimParentIdentity)
		if err != nil {
			return result, err
		}
		bindingPath := claimTarget["binding_path"].(string)
		acceptancePath := claimTarget["acceptance_receipt_path"].(string)
		claimBinding = bindingFromRaw(
			claim["claim_id"].(string), "CLAIM",
			claimTarget["claim_directory"].(string)+"/claim.v2.json",
			claimRaw, request.Product.Signature,
		)
		acceptanceBinding = bindingFromRaw(
			acceptance["receipt_id"].(string), "ACCEPTANCE_RECEIPT",
			acceptancePath, acceptanceRaw, request.Product.Signature,
		)
		installedCandidateBinding = bindingFromRaw(
			bindingID, "CANDIDATE", bindingPath,
			request.Product.Candidate.Raw, request.Product.Signature,
		)
		if _, err := appendState(
			attempt, StateClaimInstalled,
			map[string]any{
				"claim_target": claimTarget, "binding": installedCandidateBinding,
				"acceptance_receipt": acceptanceBinding, "claim": claimBinding,
				"claim_parent": claimParentMap, "readback": claimBinding,
			},
			request.AfterAppend,
		); err != nil {
			return result, err
		}
	} else {
		claimBinding, _ = claimRecord.Entry.Payload["claim"].(map[string]any)
		acceptanceBinding, _ =
			claimRecord.Entry.Payload["acceptance_receipt"].(map[string]any)
		installedCandidateBinding, _ =
			claimRecord.Entry.Payload["binding"].(map[string]any)
		claimFD, err := openDirectoryPath(claimParentFD, capsuleID)
		if err != nil {
			return result, err
		}
		defer syscall.Close(claimFD)
		for _, item := range []struct {
			leaf string
			raw  []byte
		}{
			{"binding.v3.json", request.Product.Candidate.Raw},
			{"acceptance-receipt.v2.json", acceptanceRaw},
			{"claim.v2.json", claimRaw},
		} {
			existing, err := readInstalled(claimFD, item.leaf, len(item.raw))
			if err != nil || !equalBytes(existing, item.raw) {
				return result, errors.New(
					"A8_PRODUCT_PUBLICATION_RECOVERY_FAILED: claim readback differs",
				)
			}
		}
	}
	for _, item := range []struct {
		kind    string
		binding map[string]any
	}{
		{"BINDING", installedCandidateBinding},
		{"ACCEPTANCE_RECEIPT", acceptanceBinding},
		{"CLAIM", claimBinding},
	} {
		step, _ = NewPublicationStep(uint32(len(steps)), item.kind, item.binding)
		steps = append(steps, step)
	}

	var pointerBinding map[string]any
	pointerRecord := findRecord(records, StateImmutablePointerInstalled)
	if pointerRecord == nil {
		if _, err := InstallImmutable(
			pointersFD, generationLeaf, pointerRaw, 0o644,
		); err != nil {
			return result, err
		}
		pointerBinding = bindingFromRaw(
			pointer["pointer_id"].(string), "POINTER",
			"pointers/"+generationLeaf, pointerRaw, request.Product.Signature,
		)
		if _, err := appendState(
			attempt, StateImmutablePointerInstalled,
			map[string]any{
				"pointer_target":  pointerTarget,
				"pointer_binding": pointerBinding,
			},
			request.AfterAppend,
		); err != nil {
			return result, err
		}
	} else {
		pointerBinding, _ =
			pointerRecord.Entry.Payload["pointer_binding"].(map[string]any)
		existing, err := readInstalled(
			pointersFD, generationLeaf, len(pointerRaw),
		)
		if pointerBinding == nil || err != nil ||
			!equalBytes(existing, pointerRaw) {
			return result, errors.New(
				"A8_PRODUCT_PUBLICATION_RECOVERY_FAILED: immutable pointer differs",
			)
		}
	}
	step, _ = NewPublicationStep(
		uint32(len(steps)), "IMMUTABLE_POINTER", pointerBinding,
	)
	steps = append(steps, step)

	if _, err := InstallImmutable(
		attempt.ActiveFD, "current-pointer.v1.json.tmp", pointerRaw, 0o644,
	); err != nil {
		return result, err
	}
	if err := lock.Revalidate(); err != nil {
		return result, fmt.Errorf("precommit lock revalidation: %w", err)
	}
	if _, err := appendState(
		attempt, StateCurrentInstallIntent,
		map[string]any{
			"predecessor_pointer_id":    nil,
			"new_pointer_id":            pointer["pointer_id"],
			"staged_pointer":            pointerBinding,
			"install_kind":              "FIRST_NOREPLACE",
			"commit_parent_identity_id": lock.PublicationRoot.IdentityID,
		},
		request.AfterAppend,
	); err != nil {
		return result, err
	}
	if err := renameAt2(
		attempt.ActiveFD, "current-pointer.v1.json.tmp",
		request.PublicationRootFD, "current.v1.json", true,
	); err != nil {
		return result, err
	}
	if err := syscall.Fsync(request.PublicationRootFD); err != nil {
		return result, err
	}
	first, err := readInstalled(
		request.PublicationRootFD, "current.v1.json", 16<<20,
	)
	if err != nil {
		return result, err
	}
	second, err := readInstalled(
		request.PublicationRootFD, "current.v1.json", 16<<20,
	)
	if err != nil || !equalBytes(first, second) || !equalBytes(first, pointerRaw) {
		return result, errors.New("A8_PRODUCT_POINTER_STALE")
	}
	currentBinding := bindingFromRaw(
		pointer["pointer_id"].(string), "POINTER",
		"current.v1.json", pointerRaw, request.Product.Signature,
	)
	if _, err := appendState(
		attempt, StateCurrentCommitted,
		map[string]any{
			"pointer": pointerBinding, "commit_readback": currentBinding,
			"root_fsync_complete": true,
			"commit_entry_kind":   "CURRENT_POINTER",
		},
		request.AfterAppend,
	); err != nil {
		return result, err
	}
	step, _ = NewPublicationStep(
		uint32(len(steps)), "CURRENT_POINTER", currentBinding,
	)
	steps = append(steps, step)
	outcomeKind := "CREATED"
	if isRecovery {
		outcomeKind = "RECOVERED"
	}
	outcome, err := NewTransactionOutcome(
		outcomeKind, claimBinding, pointerBinding, nil, nil, 1, false,
	)
	if err != nil {
		return result, err
	}
	return finishAttempt(
		request, layout, lock, attempt,
		candidateBinding, generation, generationRecord,
		claimBinding, pointerBinding, nil, steps, outcome,
		"COMMITTED_ARCHIVED",
	)
}

func finishAttempt(
	request PublishRequest,
	layout *Layout,
	lock *PermanentLock,
	attempt *Attempt,
	candidateBinding map[string]any,
	generation uint64,
	generationRecord, claimBinding, pointerBinding map[string]any,
	predecessor map[string]any,
	steps []map[string]any,
	outcome map[string]any,
	disposition string,
) (PublishResult, error) {
	result := PublishResult{
		Outcome: outcome, AttemptID: attempt.Index.AttemptID,
	}
	stepValues := make([]any, len(steps))
	for index, step := range steps {
		stepValues[index] = step
	}
	prepared, err := appendState(
		attempt, StateReceiptPrepared,
		map[string]any{
			"outcome": outcome, "step_count": len(steps), "steps": stepValues,
		},
		request.AfterAppend,
	)
	if err != nil {
		return result, err
	}
	lockIdentity, err := mapFrom(lock.Identity)
	if err != nil {
		return result, err
	}
	receipt, receiptRaw, err := NewTransactionReceipt(TransactionReceiptInput{
		AttemptID: attempt.Index.AttemptID,
		Publisher: publisherPath, PublisherSHA256: request.PublisherSHA256,
		Candidate: candidateBinding, CapsuleID: attempt.Index.CapsuleID,
		BindingID: attempt.Index.BindingID, LockIdentity: lockIdentity,
		Predecessor: predecessor,
		Generation:  generation, GenerationRecord: generationRecord,
		Claim: claimBinding, Pointer: pointerBinding,
		Prepared: prepared, Steps: steps, Outcome: outcome,
		Limits: contract.LimitProfile(
			"A8_PRODUCT_PUBLICATION_V2", 16<<20,
		),
		Nonclaims: contract.NonclaimSet(
			[]string{"NO_EXTERNAL_PUBLICATION"},
		),
	})
	if err != nil {
		return result, err
	}
	result.Receipt, result.ReceiptRaw = receipt, receiptRaw
	receiptLeaf := attempt.Index.AttemptID + ".transaction.v2.json"
	if _, err := InstallImmutable(
		layout.ReceiptsFD, receiptLeaf, receiptRaw, 0o600,
	); err != nil {
		return result, err
	}
	receiptPath := ".tetra-a8/receipts/" + receiptLeaf
	receiptBinding := bindingFromRaw(
		receipt["receipt_id"].(string), "TRANSACTION_RECEIPT",
		receiptPath, receiptRaw, request.Product.Signature,
	)
	if _, err := appendState(
		attempt, StateReceiptInstalled,
		map[string]any{
			"receipt_id": receipt["receipt_id"], "bytes": len(receiptRaw),
			"sha256":             contract.SHA256(receiptRaw),
			"installed_relative": receiptPath, "readback": receiptBinding,
		},
		request.AfterAppend,
	); err != nil {
		return result, err
	}
	if err := syscall.Fsync(layout.ReceiptsFD); err != nil {
		return result, err
	}
	receiptParentIdentity, err := ObserveDescriptor(
		layout.ReceiptsFD, "RECEIPT_PARENT", FileTypeDirectory,
	)
	if err != nil {
		return result, err
	}
	receiptParentMap, err := mapFrom(receiptParentIdentity)
	if err != nil {
		return result, err
	}
	durable, err := appendState(
		attempt, StateReceiptDurable,
		map[string]any{
			"receipt_id": receipt["receipt_id"], "bytes": len(receiptRaw),
			"sha256":                  contract.SHA256(receiptRaw),
			"receipt_parent_identity": receiptParentMap,
			"parent_fsync_complete":   true,
		},
		request.AfterAppend,
	)
	if err != nil {
		return result, err
	}
	if request.ReceiptWriter != nil {
		if err := request.ReceiptWriter(receiptRaw); err != nil {
			return result, err
		}
	}
	durableBinding := bindingFromRaw(
		durable.Entry.EntryID, "JOURNAL_ENTRY",
		attempt.Index.JournalRelative+"/"+
			fmt.Sprintf("%016d.%s.v2.json", durable.Entry.Ordinal, durable.Entry.State),
		durable.Raw, request.Product.Signature,
	)
	intent, err := appendState(
		attempt, StateAttemptArchiveIntent,
		map[string]any{
			"destination_relative":  mustAttemptPaths(attempt.Index).ArchiveRelative,
			"receipt_durable_entry": durableBinding,
		},
		request.AfterAppend,
	)
	if err != nil {
		return result, err
	}
	paths := mustAttemptPaths(attempt.Index)
	attempt.Close()
	if err := renameAt2(
		layout.AttemptsFD, attempt.Index.AttemptID,
		layout.ArchiveFD, paths.ArchiveLeaf, true,
	); err != nil {
		return result, err
	}
	if err := syscall.Fsync(layout.AttemptsFD); err != nil {
		return result, err
	}
	if err := syscall.Fsync(layout.ArchiveFD); err != nil {
		return result, err
	}
	archiveFD, err := openDirectoryPath(layout.ArchiveFD, paths.ArchiveLeaf)
	if err != nil {
		return result, err
	}
	journalFD, err := openDirectoryPath(archiveFD, "journal")
	if err != nil {
		syscall.Close(archiveFD)
		return result, err
	}
	attempt.ActiveFD, attempt.JournalFD = archiveFD, journalFD
	archiveIdentity, err := ObserveDescriptor(
		archiveFD, "ARCHIVE_DIRECTORY", FileTypeDirectory,
	)
	if err != nil {
		return result, err
	}
	archiveIdentityMap, err := mapFrom(archiveIdentity)
	if err != nil {
		return result, err
	}
	archiveBinding, err := NewArchiveBinding(
		attempt.Index.AttemptOrdinal, attempt.Index.AttemptID,
		archiveIdentity.IdentityID, intent, durable,
	)
	if err != nil {
		return result, err
	}
	summary, err := NewTerminalSummary(
		attempt.Index, disposition, archiveBinding, intent,
		receipt["receipt_id"].(string),
	)
	if err != nil {
		return result, err
	}
	if _, err := appendState(
		attempt, StateAttemptArchived,
		map[string]any{
			"archive_binding": archiveBinding, "terminal_summary": summary,
			"archive_directory_identity":    archiveIdentityMap,
			"source_parent_fsync_complete":  true,
			"archive_parent_fsync_complete": true,
		},
		request.AfterAppend,
	); err != nil {
		return result, err
	}
	if err := syscall.Fsync(journalFD); err != nil {
		return result, err
	}
	if err := syscall.Fsync(archiveFD); err != nil {
		return result, err
	}
	if err := lock.Revalidate(); err != nil {
		return result, fmt.Errorf("terminal lock revalidation: %w", err)
	}
	return result, nil
}

func mustAttemptPaths(index AttemptIndexRow) Paths {
	paths, err := AttemptPaths(index.AttemptOrdinal, index.AttemptID)
	if err != nil {
		panic(err)
	}
	return paths
}
