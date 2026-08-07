package nativepublication

import (
	"strings"
	"testing"

	contract "tetra_language/tools/internal/nativebootstrapcontract"
)

func hexID(value byte) string {
	return strings.Repeat(string([]byte{value}), 64)
}

func bindingForTest(kind, path string, marker byte) map[string]any {
	body := map[string]any{
		"object_kind": kind,
		"schema":      contract.SchemaPrefix + "object-binding.v1.schema.json",
		"object_id":   hexID(marker),
		"path":        path,
		"bytes":       1,
		"sha256":      hexID(marker),
		"rust_signature": map[string]any{
			"ordinal": 0, "object_id": "rust-signature", "kind": "SIGNATURE",
			"origin": "test", "path": "signature/test.asc", "bytes": 1,
			"sha256": hexID('a'), "authority_role": "RUST_RELEASE",
			"signer_fingerprint": "test", "verification_profile": "TEST",
			"row_id": hexID('b'),
		},
	}
	body["binding_id"] = contract.ObjectID("tetra.release.object-binding.v1", body)
	return body
}

func TestTransactionOutcomeClosedArmsAndIdentity(t *testing.T) {
	claim := bindingForTest("CLAIM", "claims/test.json", '1')
	pointer := bindingForTest("POINTER", "pointers/test.json", '2')
	value, err := NewTransactionOutcome(
		"CREATED", claim, pointer, nil, nil, 1, false,
	)
	if err != nil {
		t.Fatal(err)
	}
	if value["commit_state"] != "COMMITTED" ||
		value["outcome_id"] != contract.Identity(
			"tetra.release.a8-product-transaction-outcome.v2",
			value,
			"outcome_id",
		) {
		t.Fatal("created outcome identity or arm differs")
	}
	if _, err := NewTransactionOutcome(
		"CREATED", claim, pointer, nil, nil, 0, false,
	); err == nil {
		t.Fatal("created outcome with zero accepting changes was accepted")
	}
	if _, err := NewTransactionOutcome(
		"UNEQUAL_CONFLICT", nil, nil,
		map[string]any{"failure_class": "WRONG"}, stringPointer("PREFLIGHT"),
		0, false,
	); err == nil {
		t.Fatal("unequal conflict with wrong failure was accepted")
	}
}

func TestReceiptBindsPreparedEntryWithoutSelfCertification(t *testing.T) {
	claim := bindingForTest("CLAIM", "claims/test.json", '1')
	pointer := bindingForTest("POINTER", "pointers/test.json", '2')
	outcome, err := NewTransactionOutcome(
		"CREATED", claim, pointer, nil, nil, 1, false,
	)
	if err != nil {
		t.Fatal(err)
	}
	step, err := NewPublicationStep(0, "CURRENT_POINTER", pointer)
	if err != nil {
		t.Fatal(err)
	}
	prepared, raw, err := NewJournalEntry(
		hexID('3'), 1, StateReceiptPrepared,
		&JournalRecord{
			Entry: JournalEntry{
				Schema: journalSchema, AttemptID: hexID('3'), Ordinal: 0,
				State:                     StateCurrentCommitted,
				PublicationRootIdentityID: hexID('4'),
				StagingRootIdentityID:     hexID('5'),
				Payload:                   map[string]any{"test": true},
				EntryID:                   hexID('6'),
			},
			Raw: []byte(`{"test":"prior"}`),
		},
		hexID('4'), hexID('5'),
		map[string]any{
			"outcome": outcome, "step_count": 1, "steps": []any{step},
		},
	)
	if err != nil {
		t.Fatal(err)
	}
	receipt, receiptRaw, err := NewTransactionReceipt(TransactionReceiptInput{
		AttemptID: hexID('3'), Publisher: "/root/publish-a8-product-binding",
		PublisherSHA256: hexID('7'),
		Candidate:       bindingForTest("CANDIDATE", "candidate.v3.json", '8'),
		CapsuleID:       hexID('9'), BindingID: hexID('a'),
		LockIdentity: map[string]any{"lock_id": hexID('b')},
		Generation:   1,
		GenerationRecord: map[string]any{
			"generation_id": hexID('c'),
		},
		Claim: claim, Pointer: pointer,
		Prepared: JournalRecord{Entry: prepared, Raw: raw},
		Steps:    []map[string]any{step}, Outcome: outcome,
		Limits: contract.LimitProfile("A8_PRODUCT_PUBLICATION_V2", 16<<20),
		Nonclaims: contract.NonclaimSet(
			[]string{"NO_EXTERNAL_PUBLICATION"},
		),
	})
	if err != nil {
		t.Fatal(err)
	}
	if receipt["receipt_basis_entry_id"] != prepared.EntryID ||
		receipt["receipt_basis_entry_sha256"] != contract.SHA256(raw) {
		t.Fatal("receipt basis does not bind the prepared WAL entry")
	}
	for _, forbidden := range []string{
		"receipt_sha256", "receipt_path", "receipt_fsync_complete",
	} {
		if _, present := receipt[forbidden]; present {
			t.Fatalf("receipt self-certifies %s", forbidden)
		}
	}
	if receipt["receipt_id"] != contract.Identity(
		"tetra.release.a8-product-publication-transaction.v2",
		receipt,
		"receipt_id",
	) || len(receiptRaw) == 0 {
		t.Fatal("transaction receipt identity differs")
	}
}

func TestFailedReceiptBeforePreflightHasNoFabricatedCandidateOrGeneration(t *testing.T) {
	failure, err := NewPublicationFailure(
		hexID('3'), "A8_PRODUCT_PUBLICATION_RECOVERY_FAILED",
		hexID('4'), "indexed attempt recovered without preflight evidence",
	)
	if err != nil {
		t.Fatal(err)
	}
	stage := "RECOVERY"
	outcome, err := NewTransactionOutcome(
		"FAILED", nil, nil, failure, &stage, 0, false,
	)
	if err != nil {
		t.Fatal(err)
	}
	prepared, raw, err := NewJournalEntry(
		hexID('3'), 1, StateReceiptPrepared,
		&JournalRecord{
			Entry: JournalEntry{
				Schema: journalSchema, AttemptID: hexID('3'), Ordinal: 0,
				State:                     StateFailedPrecommit,
				PublicationRootIdentityID: hexID('5'),
				StagingRootIdentityID:     hexID('6'),
				Payload:                   map[string]any{"failure": failure},
				EntryID:                   hexID('7'),
			},
			Raw: []byte(`{"test":"prior"}`),
		},
		hexID('5'), hexID('6'),
		map[string]any{
			"outcome": outcome, "step_count": 0, "steps": []any{},
		},
	)
	if err != nil {
		t.Fatal(err)
	}
	receipt, _, err := NewTransactionReceipt(TransactionReceiptInput{
		AttemptID: hexID('3'), Publisher: "/root/publish-a8-product-binding",
		PublisherSHA256: hexID('8'), Candidate: nil,
		CapsuleID: hexID('9'), BindingID: hexID('a'),
		LockIdentity: map[string]any{"lock_id": hexID('b')},
		Prepared:     JournalRecord{Entry: prepared, Raw: raw},
		Steps:        []map[string]any{}, Outcome: outcome,
		Limits: contract.LimitProfile("A8_PRODUCT_PUBLICATION_V2", 16<<20),
		Nonclaims: contract.NonclaimSet(
			[]string{"NO_EXTERNAL_PUBLICATION"},
		),
	})
	if err != nil {
		t.Fatal(err)
	}
	if receipt["candidate"] != nil || receipt["generation"] != nil ||
		receipt["generation_record"] != nil {
		t.Fatal("early failed receipt fabricated unavailable evidence")
	}
}
