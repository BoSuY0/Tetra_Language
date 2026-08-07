package nativepublication

import (
	"strings"
	"testing"
)

func TestJournalChainBindsPriorCompleteEntryBytes(t *testing.T) {
	attemptID := strings.Repeat("a", 64)
	rootID := strings.Repeat("b", 64)
	stageID := strings.Repeat("c", 64)
	first, firstRaw, err := NewJournalEntry(
		attemptID, 0, StateAttemptIndexed, nil, rootID, stageID,
		map[string]any{"attempt_index": map[string]any{"row_id": strings.Repeat("d", 64)}},
	)
	if err != nil {
		t.Fatal(err)
	}
	if first.PriorEntryID != nil || first.PriorEntrySHA256 != nil {
		t.Fatal("ordinal zero has predecessor")
	}
	second, secondRaw, err := NewJournalEntry(
		attemptID, 1, StatePreflightValidated,
		&JournalRecord{Entry: first, Raw: firstRaw},
		rootID, stageID, map[string]any{"validation_report": strings.Repeat("e", 64)},
	)
	if err != nil {
		t.Fatal(err)
	}
	if second.PriorEntryID == nil || *second.PriorEntryID != first.EntryID {
		t.Fatal("entry ID predecessor differs")
	}
	if second.PriorEntrySHA256 == nil || *second.PriorEntrySHA256 != sha256Bytes(firstRaw) {
		t.Fatal("entry byte digest predecessor differs")
	}
	records := []JournalRecord{{Entry: first, Raw: firstRaw}, {Entry: second, Raw: secondRaw}}
	if err := ValidateJournalChain(records); err != nil {
		t.Fatal(err)
	}
	records[1].Raw = append([]byte(nil), records[1].Raw...)
	records[1].Raw[len(records[1].Raw)-1] ^= 1
	if err := ValidateJournalChain(records); err == nil {
		t.Fatal("mutated final bytes accepted")
	}
}

func TestJournalRejectsGapAndIllegalTransition(t *testing.T) {
	id := strings.Repeat("1", 64)
	root := strings.Repeat("2", 64)
	stage := strings.Repeat("3", 64)
	first, firstRaw, err := NewJournalEntry(id, 0, StateAttemptIndexed, nil, root, stage, map[string]any{})
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err := NewJournalEntry(
		id, 2, StatePreflightValidated, &JournalRecord{Entry: first, Raw: firstRaw},
		root, stage, map[string]any{},
	); err == nil {
		t.Fatal("ordinal gap accepted")
	}
	if _, _, err := NewJournalEntry(
		id, 1, StateCurrentCommitted, &JournalRecord{Entry: first, Raw: firstRaw},
		root, stage, map[string]any{},
	); err == nil {
		t.Fatal("illegal transition accepted")
	}
}

func TestJournalLeafNameIsExact(t *testing.T) {
	got, err := JournalLeaf(14, StateReceiptDurable)
	if err != nil {
		t.Fatal(err)
	}
	if got != "0000000000000014.RECEIPT_DURABLE.v2.json" {
		t.Fatalf("leaf differs: %s", got)
	}
	if _, err := JournalLeaf(MaxU53+1, StateReceiptDurable); err == nil {
		t.Fatal("oversized ordinal accepted")
	}
	if _, err := JournalLeaf(0, State("UNKNOWN")); err == nil {
		t.Fatal("unknown state accepted")
	}
}
