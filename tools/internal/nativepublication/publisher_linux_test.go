//go:build linux && amd64

package nativepublication

import (
	"bytes"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	contract "tetra_language/tools/internal/nativebootstrapcontract"
)

func identifiedTestObject(
	domain, key string, body map[string]any,
) map[string]any {
	body[key] = contract.ObjectID(domain, body)
	return body
}

func publisherSignatureFixture() map[string]any {
	return identifiedTestObject(
		"tetra.release.authentication-object.v1", "row_id",
		map[string]any{
			"ordinal": 0, "object_id": "rust-signature", "kind": "SIGNATURE",
			"origin": "test", "path": "signature/test.asc", "bytes": 1,
			"sha256":               strings.Repeat("a", 64),
			"authority_role":       "RUST_RELEASE",
			"signer_fingerprint":   "test",
			"verification_profile": "TEST",
		},
	)
}

func sourceSetFixture(signature map[string]any) map[string]any {
	return identifiedTestObject(
		"tetra.release.source-digest-set.v1", "set_id",
		map[string]any{
			"schema":      contract.SchemaPrefix + "source-digest-set.v1.schema.json",
			"decision_id": "TEST", "rust_signature": signature,
			"row_count": 0, "rows": []any{},
			"ordered_rows_sha256": strings.Repeat("b", 64),
		},
	)
}

func publicationProductFixture() ProductInputs {
	signature := publisherSignatureFixture()
	sourceSet := sourceSetFixture(signature)
	sourceRaw := contract.Canonical(sourceSet)
	bindingID := strings.Repeat("c", 64)
	capsuleID := strings.Repeat("d", 64)
	candidateValue := map[string]any{
		"binding_id": bindingID,
		"capsule":    map[string]any{"object_id": capsuleID},
	}
	candidateRaw := contract.Canonical(candidateValue)
	return ProductInputs{
		Candidate: contract.Document{
			Raw: candidateRaw, Canonical: candidateRaw,
			Value: candidateValue, ObjectID: bindingID,
		},
		ArchitectureReview: contract.Document{
			Raw:       []byte(`{"review":"architecture"}`),
			Canonical: []byte(`{"review":"architecture"}`),
			Value:     map[string]any{"review_kind": "ARCHITECTURE"},
			ObjectID:  strings.Repeat("e", 64),
		},
		ProductionReview: contract.Document{
			Raw:       []byte(`{"review":"production"}`),
			Canonical: []byte(`{"review":"production"}`),
			Value: map[string]any{
				"review_kind":         "PRODUCTION",
				"author_disjointness": map[string]any{"result": "PASS"},
			},
			ObjectID: strings.Repeat("f", 64),
		},
		SourceSet: contract.Document{
			Raw: sourceRaw, Canonical: sourceRaw, Value: sourceSet,
			ObjectID: sourceSet["set_id"].(string),
		},
		Signature: signature,
	}
}

func TestPublishPreparedCommitsOnlyThroughCurrentAndArchivesAttempt(t *testing.T) {
	base := t.TempDir()
	publicationPath := filepath.Join(base, "publication")
	stagingPath := filepath.Join(base, "staging")
	for _, path := range []string{publicationPath, stagingPath} {
		if err := os.Mkdir(path, 0o700); err != nil {
			t.Fatal(err)
		}
	}
	publication, err := os.OpenFile(publicationPath, os.O_RDONLY, 0)
	if err != nil {
		t.Fatal(err)
	}
	defer publication.Close()
	staging, err := os.OpenFile(stagingPath, os.O_RDONLY, 0)
	if err != nil {
		t.Fatal(err)
	}
	defer staging.Close()
	product := publicationProductFixture()
	report := identifiedTestObject(
		"tetra.release.validation-report.v1", "report_id",
		map[string]any{"result": "PASS"},
	)
	var exported []byte
	result, err := PublishPrepared(PublishRequest{
		PublicationRootFD: int(publication.Fd()),
		StagingRootFD:     int(staging.Fd()),
		Product:           product,
		ValidationReport:  report,
		PublisherSHA256:   strings.Repeat("1", 64),
		LockTimeout:       time.Second,
		ReceiptWriter: func(raw []byte) error {
			active, err := os.ReadDir(
				filepath.Join(stagingPath, ".tetra-a8", "attempts"),
			)
			if err != nil {
				return err
			}
			if len(active) != 1 {
				return errors.New("receipt export did not precede archive")
			}
			exported = append([]byte(nil), raw...)
			return nil
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	if result.Outcome["kind"] != "CREATED" || len(result.ReceiptRaw) == 0 {
		t.Fatalf("publication result differs: %+v", result)
	}
	if !equalBytes(exported, result.ReceiptRaw) {
		t.Fatal("task-owned receipt export bytes differ")
	}
	current, err := os.ReadFile(filepath.Join(publicationPath, "current.v1.json"))
	if err != nil {
		t.Fatal(err)
	}
	if len(current) == 0 {
		t.Fatal("accepting current pointer is empty")
	}
	active, err := os.ReadDir(filepath.Join(stagingPath, ".tetra-a8", "attempts"))
	if err != nil {
		t.Fatal(err)
	}
	archives, err := os.ReadDir(filepath.Join(stagingPath, ".tetra-a8", "archive"))
	if err != nil {
		t.Fatal(err)
	}
	if len(active) != 0 || len(archives) != 1 {
		t.Fatalf("terminal attempt namespace differs: active=%d archive=%d", len(active), len(archives))
	}
	storedReceipt, err := os.ReadFile(filepath.Join(
		publicationPath, ".tetra-a8", "receipts",
		result.AttemptID+".transaction.v2.json",
	))
	if err != nil {
		t.Fatal(err)
	}
	if !equalBytes(storedReceipt, result.ReceiptRaw) {
		t.Fatal("durable receipt bytes differ from export bytes")
	}
	if _, err := contract.ValidateDocument(
		storedReceipt,
		contract.SchemaPrefix+"a8-product-publication-transaction.v2.schema.json",
		64<<20,
	); err != nil {
		t.Fatalf("durable transaction receipt violates its schema: %v", err)
	}

	replay, err := PublishPrepared(PublishRequest{
		PublicationRootFD: int(publication.Fd()),
		StagingRootFD:     int(staging.Fd()),
		Product:           product,
		ValidationReport:  report,
		PublisherSHA256:   strings.Repeat("1", 64),
		LockTimeout:       time.Second,
	})
	if err != nil {
		t.Fatal(err)
	}
	if replay.Outcome["kind"] != "EQUAL_REPLAY" {
		t.Fatalf("equal replay outcome differs: %+v", replay.Outcome)
	}
	generations, err := os.ReadDir(filepath.Join(publicationPath, "generations"))
	if err != nil {
		t.Fatal(err)
	}
	if len(generations) != 1 {
		t.Fatal("equal replay allocated a generation")
	}

	conflicting := product
	conflicting.Candidate = product.Candidate
	conflicting.Candidate.ObjectID = strings.Repeat("2", 64)
	conflicting.Candidate.Value = map[string]any{
		"binding_id": conflicting.Candidate.ObjectID,
		"capsule":    product.Candidate.Value["capsule"],
	}
	conflicting.Candidate.Raw = contract.Canonical(conflicting.Candidate.Value)
	conflicting.Candidate.Canonical = conflicting.Candidate.Raw
	conflict, err := PublishPrepared(PublishRequest{
		PublicationRootFD: int(publication.Fd()),
		StagingRootFD:     int(staging.Fd()),
		Product:           conflicting,
		ValidationReport:  report,
		PublisherSHA256:   strings.Repeat("1", 64),
		LockTimeout:       time.Second,
	})
	if !errors.Is(err, ErrPublicationConflict) {
		t.Fatalf("unequal replay did not fail closed: %v", err)
	}
	if conflict.Outcome["kind"] != "UNEQUAL_CONFLICT" ||
		len(conflict.ReceiptRaw) == 0 {
		t.Fatalf("conflict receipt differs: %+v", conflict)
	}
	currentAfterConflict, err := os.ReadFile(
		filepath.Join(publicationPath, "current.v1.json"),
	)
	if err != nil {
		t.Fatal(err)
	}
	if !equalBytes(currentAfterConflict, current) {
		t.Fatal("unequal conflict changed the accepting current pointer")
	}
}

func TestPublishPreparedRecoversPreflightCrashBeforeAllocatingAgain(t *testing.T) {
	base := t.TempDir()
	publicationPath := filepath.Join(base, "publication")
	stagingPath := filepath.Join(base, "staging")
	for _, path := range []string{publicationPath, stagingPath} {
		if err := os.Mkdir(path, 0o700); err != nil {
			t.Fatal(err)
		}
	}
	publication, err := os.OpenFile(publicationPath, os.O_RDONLY, 0)
	if err != nil {
		t.Fatal(err)
	}
	defer publication.Close()
	staging, err := os.OpenFile(stagingPath, os.O_RDONLY, 0)
	if err != nil {
		t.Fatal(err)
	}
	defer staging.Close()
	product := publicationProductFixture()
	report := identifiedTestObject(
		"tetra.release.validation-report.v1", "report_id",
		map[string]any{"result": "PASS"},
	)
	crashed := false
	_, err = PublishPrepared(PublishRequest{
		PublicationRootFD: int(publication.Fd()),
		StagingRootFD:     int(staging.Fd()),
		Product:           product,
		ValidationReport:  report,
		PublisherSHA256:   strings.Repeat("1", 64),
		LockTimeout:       time.Second,
		AfterAppend: func(state State) error {
			if state == StatePreflightValidated && !crashed {
				crashed = true
				return ErrCrashInjected
			}
			return nil
		},
	})
	if !errors.Is(err, ErrCrashInjected) {
		t.Fatalf("preflight crash cut did not fire: %v", err)
	}
	if _, err := os.Stat(filepath.Join(publicationPath, "current.v1.json")); !os.IsNotExist(err) {
		t.Fatal("precommit crash produced an accepting current pointer")
	}
	result, err := PublishPrepared(PublishRequest{
		PublicationRootFD: int(publication.Fd()),
		StagingRootFD:     int(staging.Fd()),
		Product:           product,
		ValidationReport:  report,
		PublisherSHA256:   strings.Repeat("1", 64),
		LockTimeout:       time.Second,
	})
	if err != nil {
		t.Fatal(err)
	}
	if result.Outcome["kind"] != "RECOVERED" {
		t.Fatalf("restarted publication did not converge: %+v", result.Outcome)
	}
	archives, err := os.ReadDir(filepath.Join(stagingPath, ".tetra-a8", "archive"))
	if err != nil {
		t.Fatal(err)
	}
	if len(archives) != 1 {
		t.Fatalf("recovered attempt was not archived exactly once: %d", len(archives))
	}
}

func TestPublishPreparedRecoversIndexedOnlyCrashWithoutFabricatedEvidence(t *testing.T) {
	base := t.TempDir()
	publicationPath := filepath.Join(base, "publication")
	stagingPath := filepath.Join(base, "staging")
	for _, path := range []string{publicationPath, stagingPath} {
		if err := os.Mkdir(path, 0o700); err != nil {
			t.Fatal(err)
		}
	}
	publication, err := os.OpenFile(publicationPath, os.O_RDONLY, 0)
	if err != nil {
		t.Fatal(err)
	}
	defer publication.Close()
	staging, err := os.OpenFile(stagingPath, os.O_RDONLY, 0)
	if err != nil {
		t.Fatal(err)
	}
	defer staging.Close()
	product := publicationProductFixture()
	report := identifiedTestObject(
		"tetra.release.validation-report.v1", "report_id",
		map[string]any{"result": "PASS"},
	)
	crashed := false
	_, err = PublishPrepared(PublishRequest{
		PublicationRootFD: int(publication.Fd()),
		StagingRootFD:     int(staging.Fd()),
		Product:           product,
		ValidationReport:  report,
		PublisherSHA256:   strings.Repeat("1", 64),
		LockTimeout:       time.Second,
		AfterAppend: func(state State) error {
			if state == StateAttemptIndexed && !crashed {
				crashed = true
				return ErrCrashInjected
			}
			return nil
		},
	})
	if !errors.Is(err, ErrCrashInjected) {
		t.Fatalf("indexed-only crash cut did not fire: %v", err)
	}
	recoveryCrashed := false
	_, err = PublishPrepared(PublishRequest{
		PublicationRootFD: int(publication.Fd()),
		StagingRootFD:     int(staging.Fd()),
		Product:           product,
		ValidationReport:  report,
		PublisherSHA256:   strings.Repeat("1", 64),
		LockTimeout:       time.Second,
		AfterAppend: func(state State) error {
			if state == StateReceiptPrepared && !recoveryCrashed {
				recoveryCrashed = true
				return ErrCrashInjected
			}
			return nil
		},
	})
	if !errors.Is(err, ErrCrashInjected) {
		t.Fatalf("failed-recovery receipt cut did not fire: %v", err)
	}
	result, err := PublishPrepared(PublishRequest{
		PublicationRootFD: int(publication.Fd()),
		StagingRootFD:     int(staging.Fd()),
		Product:           product,
		ValidationReport:  report,
		PublisherSHA256:   strings.Repeat("1", 64),
		LockTimeout:       time.Second,
	})
	if err != nil {
		t.Fatal(err)
	}
	if result.Outcome["kind"] != "FAILED" ||
		result.Receipt["candidate"] != nil ||
		result.Receipt["generation"] != nil ||
		result.Receipt["generation_record"] != nil {
		t.Fatalf("indexed-only recovery fabricated unavailable evidence: %+v", result)
	}
	if _, err := os.Stat(filepath.Join(publicationPath, "current.v1.json")); !os.IsNotExist(err) {
		t.Fatal("indexed-only recovery changed the accepting current pointer")
	}
	archives, err := os.ReadDir(filepath.Join(stagingPath, ".tetra-a8", "archive"))
	if err != nil || len(archives) != 1 {
		t.Fatalf("indexed-only recovery did not archive exactly once: %v %d", err, len(archives))
	}
}

func TestTerminalArchiveValidationRecomputesNestedArchiveBindings(t *testing.T) {
	base := t.TempDir()
	publicationPath := filepath.Join(base, "publication")
	stagingPath := filepath.Join(base, "staging")
	for _, path := range []string{publicationPath, stagingPath} {
		if err := os.Mkdir(path, 0o700); err != nil {
			t.Fatal(err)
		}
	}
	publication, err := os.OpenFile(publicationPath, os.O_RDONLY, 0)
	if err != nil {
		t.Fatal(err)
	}
	defer publication.Close()
	staging, err := os.OpenFile(stagingPath, os.O_RDONLY, 0)
	if err != nil {
		t.Fatal(err)
	}
	defer staging.Close()
	product := publicationProductFixture()
	report := identifiedTestObject(
		"tetra.release.validation-report.v1", "report_id",
		map[string]any{"result": "PASS"},
	)
	if _, err := PublishPrepared(PublishRequest{
		PublicationRootFD: int(publication.Fd()),
		StagingRootFD:     int(staging.Fd()),
		Product:           product,
		ValidationReport:  report,
		PublisherSHA256:   strings.Repeat("1", 64),
		LockTimeout:       time.Second,
	}); err != nil {
		t.Fatal(err)
	}
	archives, err := os.ReadDir(filepath.Join(stagingPath, ".tetra-a8", "archive"))
	if err != nil || len(archives) != 1 {
		t.Fatalf("archive setup differs: %v %d", err, len(archives))
	}
	journalPath := filepath.Join(
		stagingPath, ".tetra-a8", "archive", archives[0].Name(), "journal",
	)
	entries, err := os.ReadDir(journalPath)
	if err != nil || len(entries) == 0 {
		t.Fatalf("journal setup differs: %v", err)
	}
	terminalPath := filepath.Join(journalPath, entries[len(entries)-1].Name())
	raw, err := os.ReadFile(terminalPath)
	if err != nil {
		t.Fatal(err)
	}
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.UseNumber()
	var entry map[string]any
	if err := decoder.Decode(&entry); err != nil {
		t.Fatal(err)
	}
	payload := entry["payload"].(map[string]any)
	binding := payload["archive_binding"].(map[string]any)
	binding["archive_directory_identity_id"] = strings.Repeat("0", 64)
	binding["binding_id"] = contract.Identity(
		"tetra.release.a8-product-archive-binding.v1", binding, "binding_id",
	)
	summary := payload["terminal_summary"].(map[string]any)
	summary["archive_binding"] = binding
	summary["summary_id"] = contract.Identity(
		"tetra.release.a8-product-attempt-terminal-summary.v1",
		summary,
		"summary_id",
	)
	entry["entry_id"] = contract.Identity(
		"tetra.release.a8-product-journal-entry.v2", entry, "entry_id",
	)
	if err := os.WriteFile(terminalPath, contract.Canonical(entry), 0o600); err != nil {
		t.Fatal(err)
	}
	layout, err := OpenLayout(int(publication.Fd()), int(staging.Fd()))
	if err != nil {
		t.Fatal(err)
	}
	defer layout.Close()
	if err := validateTerminalArchives(&layout); err == nil {
		t.Fatal("semantically forged archive binding was accepted")
	}
}

func TestTerminalArchiveValidationRejectsCurrentPointerDrift(t *testing.T) {
	base := t.TempDir()
	publicationPath := filepath.Join(base, "publication")
	stagingPath := filepath.Join(base, "staging")
	for _, path := range []string{publicationPath, stagingPath} {
		if err := os.Mkdir(path, 0o700); err != nil {
			t.Fatal(err)
		}
	}
	publication, err := os.OpenFile(publicationPath, os.O_RDONLY, 0)
	if err != nil {
		t.Fatal(err)
	}
	defer publication.Close()
	staging, err := os.OpenFile(stagingPath, os.O_RDONLY, 0)
	if err != nil {
		t.Fatal(err)
	}
	defer staging.Close()
	if _, err := PublishPrepared(PublishRequest{
		PublicationRootFD: int(publication.Fd()),
		StagingRootFD:     int(staging.Fd()),
		Product:           publicationProductFixture(),
		ValidationReport: identifiedTestObject(
			"tetra.release.validation-report.v1", "report_id",
			map[string]any{"result": "PASS"},
		),
		PublisherSHA256: strings.Repeat("1", 64),
		LockTimeout:     time.Second,
	}); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(
		filepath.Join(publicationPath, "current.v1.json"),
		[]byte(`{"drift":true}`), 0o600,
	); err != nil {
		t.Fatal(err)
	}
	layout, err := OpenLayout(int(publication.Fd()), int(staging.Fd()))
	if err != nil {
		t.Fatal(err)
	}
	defer layout.Close()
	if err := validateTerminalArchives(&layout); err == nil {
		t.Fatal("current pointer drift was accepted after terminal archive")
	}
}

func TestPublishPreparedRecoversPrecommitAndCurrentCutsForward(t *testing.T) {
	for _, cut := range []State{
		StateGenerationReserved,
		StateClaimInstalled,
		StateImmutablePointerInstalled,
		StateCurrentInstallIntent,
		StateCurrentCommitted,
	} {
		t.Run(string(cut), func(t *testing.T) {
			base := t.TempDir()
			publicationPath := filepath.Join(base, "publication")
			stagingPath := filepath.Join(base, "staging")
			for _, path := range []string{publicationPath, stagingPath} {
				if err := os.Mkdir(path, 0o700); err != nil {
					t.Fatal(err)
				}
			}
			publication, err := os.OpenFile(publicationPath, os.O_RDONLY, 0)
			if err != nil {
				t.Fatal(err)
			}
			defer publication.Close()
			staging, err := os.OpenFile(stagingPath, os.O_RDONLY, 0)
			if err != nil {
				t.Fatal(err)
			}
			defer staging.Close()
			product := publicationProductFixture()
			report := identifiedTestObject(
				"tetra.release.validation-report.v1", "report_id",
				map[string]any{"result": "PASS"},
			)
			crashed := false
			_, err = PublishPrepared(PublishRequest{
				PublicationRootFD: int(publication.Fd()),
				StagingRootFD:     int(staging.Fd()),
				Product:           product,
				ValidationReport:  report,
				PublisherSHA256:   strings.Repeat("1", 64),
				LockTimeout:       time.Second,
				AfterAppend: func(state State) error {
					if state == cut && !crashed {
						crashed = true
						return ErrCrashInjected
					}
					return nil
				},
			})
			if !errors.Is(err, ErrCrashInjected) {
				t.Fatalf("%s crash cut did not fire: %v", cut, err)
			}
			result, err := PublishPrepared(PublishRequest{
				PublicationRootFD: int(publication.Fd()),
				StagingRootFD:     int(staging.Fd()),
				Product:           product,
				ValidationReport:  report,
				PublisherSHA256:   strings.Repeat("1", 64),
				LockTimeout:       time.Second,
			})
			if err != nil {
				t.Fatal(err)
			}
			if result.Outcome["kind"] != "RECOVERED" {
				t.Fatalf("%s did not recover forward: %+v", cut, result.Outcome)
			}
			active, err := os.ReadDir(
				filepath.Join(stagingPath, ".tetra-a8", "attempts"),
			)
			if err != nil {
				t.Fatal(err)
			}
			archives, err := os.ReadDir(
				filepath.Join(stagingPath, ".tetra-a8", "archive"),
			)
			if err != nil {
				t.Fatal(err)
			}
			if len(active) != 0 || len(archives) != 1 {
				t.Fatalf(
					"%s recovery namespace differs: active=%d archive=%d",
					cut, len(active), len(archives),
				)
			}
		})
	}
}

func TestPublishPreparedRecoversReceiptAndArchiveCuts(t *testing.T) {
	cuts := []struct {
		state       State
		archiveOnly bool
	}{
		{StateReceiptPrepared, false},
		{StateReceiptInstalled, false},
		{StateReceiptDurable, false},
		{StateAttemptArchiveIntent, false},
		{StateAttemptArchiveIntent, true},
	}
	for _, cut := range cuts {
		name := string(cut.state)
		if cut.archiveOnly {
			name += "_ARCHIVE_ONLY"
		}
		t.Run(name, func(t *testing.T) {
			base := t.TempDir()
			publicationPath := filepath.Join(base, "publication")
			stagingPath := filepath.Join(base, "staging")
			for _, path := range []string{publicationPath, stagingPath} {
				if err := os.Mkdir(path, 0o700); err != nil {
					t.Fatal(err)
				}
			}
			publication, err := os.OpenFile(publicationPath, os.O_RDONLY, 0)
			if err != nil {
				t.Fatal(err)
			}
			defer publication.Close()
			staging, err := os.OpenFile(stagingPath, os.O_RDONLY, 0)
			if err != nil {
				t.Fatal(err)
			}
			defer staging.Close()
			product := publicationProductFixture()
			report := identifiedTestObject(
				"tetra.release.validation-report.v1", "report_id",
				map[string]any{"result": "PASS"},
			)
			crashed := false
			partial, err := PublishPrepared(PublishRequest{
				PublicationRootFD: int(publication.Fd()),
				StagingRootFD:     int(staging.Fd()),
				Product:           product,
				ValidationReport:  report,
				PublisherSHA256:   strings.Repeat("1", 64),
				LockTimeout:       time.Second,
				AfterAppend: func(state State) error {
					if state == cut.state && !crashed {
						crashed = true
						return ErrCrashInjected
					}
					return nil
				},
			})
			if !errors.Is(err, ErrCrashInjected) {
				t.Fatalf("%s crash cut did not fire: %v", cut.state, err)
			}
			if cut.archiveOnly {
				active := filepath.Join(
					stagingPath, ".tetra-a8", "attempts", partial.AttemptID,
				)
				archive := filepath.Join(
					stagingPath, ".tetra-a8", "archive",
					"0000000000000001-"+partial.AttemptID,
				)
				if err := os.Rename(active, archive); err != nil {
					t.Fatal(err)
				}
			}
			result, err := PublishPrepared(PublishRequest{
				PublicationRootFD: int(publication.Fd()),
				StagingRootFD:     int(staging.Fd()),
				Product:           product,
				ValidationReport:  report,
				PublisherSHA256:   strings.Repeat("1", 64),
				LockTimeout:       time.Second,
			})
			if err != nil {
				t.Fatal(err)
			}
			if result.Outcome["kind"] != "CREATED" ||
				len(result.ReceiptRaw) == 0 {
				t.Fatalf("%s recovery receipt differs: %+v", cut.state, result)
			}
			active, err := os.ReadDir(
				filepath.Join(stagingPath, ".tetra-a8", "attempts"),
			)
			if err != nil {
				t.Fatal(err)
			}
			archives, err := os.ReadDir(
				filepath.Join(stagingPath, ".tetra-a8", "archive"),
			)
			if err != nil {
				t.Fatal(err)
			}
			if len(active) != 0 || len(archives) != 1 {
				t.Fatalf(
					"%s recovery namespace differs: active=%d archive=%d",
					cut.state, len(active), len(archives),
				)
			}
		})
	}
}

func TestPublishPreparedSerializesThirtyTwoWriters(t *testing.T) {
	base := t.TempDir()
	publicationPath := filepath.Join(base, "publication")
	stagingPath := filepath.Join(base, "staging")
	for _, path := range []string{publicationPath, stagingPath} {
		if err := os.Mkdir(path, 0o700); err != nil {
			t.Fatal(err)
		}
	}
	publication, err := os.OpenFile(publicationPath, os.O_RDONLY, 0)
	if err != nil {
		t.Fatal(err)
	}
	defer publication.Close()
	staging, err := os.OpenFile(stagingPath, os.O_RDONLY, 0)
	if err != nil {
		t.Fatal(err)
	}
	defer staging.Close()
	product := publicationProductFixture()
	report := identifiedTestObject(
		"tetra.release.validation-report.v1", "report_id",
		map[string]any{"result": "PASS"},
	)
	type writerResult struct {
		kind string
		err  error
	}
	results := make(chan writerResult, 32)
	var start sync.WaitGroup
	start.Add(1)
	var writers sync.WaitGroup
	for index := 0; index < 32; index++ {
		writers.Add(1)
		go func() {
			defer writers.Done()
			start.Wait()
			result, err := PublishPrepared(PublishRequest{
				PublicationRootFD: int(publication.Fd()),
				StagingRootFD:     int(staging.Fd()),
				Product:           product,
				ValidationReport:  report,
				PublisherSHA256:   strings.Repeat("1", 64),
				LockTimeout:       60 * time.Second,
			})
			kind, _ := result.Outcome["kind"].(string)
			results <- writerResult{kind: kind, err: err}
		}()
	}
	start.Done()
	writers.Wait()
	close(results)
	created, equal := 0, 0
	for result := range results {
		if result.err != nil {
			t.Fatal(result.err)
		}
		switch result.kind {
		case "CREATED":
			created++
		case "EQUAL_REPLAY":
			equal++
		default:
			t.Fatalf("unexpected writer outcome %q", result.kind)
		}
	}
	if created != 1 || equal != 31 {
		t.Fatalf("writer outcomes differ: created=%d equal=%d", created, equal)
	}
	generations, err := os.ReadDir(filepath.Join(publicationPath, "generations"))
	if err != nil {
		t.Fatal(err)
	}
	if len(generations) != 1 {
		t.Fatalf("concurrent writers allocated %d generations", len(generations))
	}
}
