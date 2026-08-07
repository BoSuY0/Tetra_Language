package nativepublication

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"

	contract "tetra_language/tools/internal/nativebootstrapcontract"
)

const journalSchema = "https://tetra-lang.org/schemas/release/a8-product-journal-entry.v2.schema.json"

type JournalEntry struct {
	Schema                    string         `json:"schema"`
	AttemptID                 string         `json:"attempt_id"`
	Ordinal                   uint32         `json:"ordinal"`
	State                     State          `json:"state"`
	PriorEntryID              *string        `json:"prior_entry_id"`
	PriorEntrySHA256          *string        `json:"prior_entry_sha256"`
	PublicationRootIdentityID string         `json:"publication_root_identity_id"`
	StagingRootIdentityID     string         `json:"staging_root_identity_id"`
	Payload                   map[string]any `json:"payload"`
	EntryID                   string         `json:"entry_id"`
}

type JournalRecord struct {
	Entry JournalEntry
	Raw   []byte
}

func knownState(state State) bool {
	switch state {
	case StateAttemptIndexed, StatePreflightValidated, StateGenerationReserved,
		StateClaimInstalled, StateImmutablePointerInstalled, StateCurrentInstallIntent,
		StateCurrentCommitted, StateEqualReplayClassified, StateUnequalConflictClassified,
		StateFailedPrecommit, StateReceiptPrepared, StateReceiptInstalled,
		StateReceiptDurable, StateAttemptArchiveIntent, StateAttemptArchived:
		return true
	default:
		return false
	}
}

func entryMap(value JournalEntry, includeID bool) map[string]any {
	result := map[string]any{
		"schema": value.Schema, "attempt_id": value.AttemptID,
		"ordinal": value.Ordinal, "state": value.State,
		"prior_entry_id":               value.PriorEntryID,
		"prior_entry_sha256":           value.PriorEntrySHA256,
		"publication_root_identity_id": value.PublicationRootIdentityID,
		"staging_root_identity_id":     value.StagingRootIdentityID,
		"payload":                      value.Payload,
	}
	if includeID {
		result["entry_id"] = value.EntryID
	}
	return result
}

func NewJournalEntry(
	attemptID string,
	ordinal uint32,
	state State,
	prior *JournalRecord,
	publicationRootIdentityID string,
	stagingRootIdentityID string,
	payload map[string]any,
) (JournalEntry, []byte, error) {
	for _, value := range []string{attemptID, publicationRootIdentityID, stagingRootIdentityID} {
		if _, err := raw32(value); err != nil {
			return JournalEntry{}, nil, err
		}
	}
	if !knownState(state) || payload == nil {
		return JournalEntry{}, nil, errors.New("journal state or payload is invalid")
	}
	entry := JournalEntry{
		Schema: journalSchema, AttemptID: attemptID, Ordinal: ordinal, State: state,
		PublicationRootIdentityID: publicationRootIdentityID,
		StagingRootIdentityID:     stagingRootIdentityID, Payload: payload,
	}
	if ordinal == 0 {
		if prior != nil || state != StateAttemptIndexed {
			return JournalEntry{}, nil, errors.New("ordinal zero journal grammar differs")
		}
	} else {
		if prior == nil || prior.Entry.Ordinal+1 != ordinal ||
			prior.Entry.AttemptID != attemptID ||
			prior.Entry.PublicationRootIdentityID != publicationRootIdentityID ||
			prior.Entry.StagingRootIdentityID != stagingRootIdentityID ||
			!CanTransition(prior.Entry.State, state) {
			return JournalEntry{}, nil, errors.New("journal predecessor differs")
		}
		priorID := prior.Entry.EntryID
		priorSHA := sha256Bytes(prior.Raw)
		entry.PriorEntryID = &priorID
		entry.PriorEntrySHA256 = &priorSHA
	}
	entry.EntryID = contract.ObjectID(
		"tetra.release.a8-product-journal-entry.v2", entryMap(entry, false),
	)
	raw := contract.Canonical(entryMap(entry, true))
	return entry, raw, nil
}

func ValidateJournalChain(records []JournalRecord) error {
	if len(records) == 0 {
		return errors.New("journal chain is empty")
	}
	var prior *JournalRecord
	for index := range records {
		record := records[index]
		if int(record.Entry.Ordinal) != index {
			return errors.New("journal ordinal gap")
		}
		expected, raw, err := NewJournalEntry(
			record.Entry.AttemptID, record.Entry.Ordinal, record.Entry.State, prior,
			record.Entry.PublicationRootIdentityID, record.Entry.StagingRootIdentityID,
			record.Entry.Payload,
		)
		if err != nil {
			return err
		}
		if expected.EntryID != record.Entry.EntryID ||
			!equalBytes(raw, record.Raw) {
			return errors.New("journal entry identity or bytes differ")
		}
		prior = &records[index]
	}
	return nil
}

func JournalLeaf(ordinal uint64, state State) (string, error) {
	if ordinal > 4294967295 || !knownState(state) {
		return "", errors.New("journal leaf components are invalid")
	}
	return fmt.Sprintf("%016d.%s.v2.json", ordinal, state), nil
}

func sha256Bytes(raw []byte) string {
	sum := sha256.Sum256(raw)
	return hex.EncodeToString(sum[:])
}

func equalBytes(left, right []byte) bool {
	if len(left) != len(right) {
		return false
	}
	var differs byte
	for index := range left {
		differs |= left[index] ^ right[index]
	}
	return differs == 0
}
