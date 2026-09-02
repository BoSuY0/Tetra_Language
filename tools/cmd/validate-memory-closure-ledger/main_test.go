package main

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strconv"
	"testing"

	"tetra_language/tools/internal/v1roadmapexec/canonical"
)

func TestValidateLedgerAcceptsFrozenSparseRegistry(t *testing.T) {
	raw := expectedLedgerBytes(t)
	value, err := validateLedger(raw)
	if err != nil {
		t.Fatalf("validateLedger: %v", err)
	}
	if value.RowCount != 38 || value.CheckedRowCount != 1 || value.RedRowCount != 37 {
		t.Fatalf("unexpected counts: %+v", value)
	}
}

func TestRepositoryLedgerMatchesFrozenSparseRegistry(t *testing.T) {
	root := filepath.Clean(filepath.Join("..", "..", ".."))
	raw, err := os.ReadFile(
		filepath.Join(root, "docs", "contracts", "memory", "memory-closure-ledger.v2.json"),
	)
	if err != nil {
		t.Fatalf("read repository ledger: %v", err)
	}
	if _, err := validateLedger(raw); err != nil {
		t.Fatalf("repository ledger: %v", err)
	}
	if !bytes.Equal(raw, expectedLedgerBytes(t)) {
		t.Fatal("repository ledger differs from the frozen sparse registry")
	}
}

func TestValidateLedgerRejectsDuplicateNoncanonicalAndUnknown(t *testing.T) {
	raw := expectedLedgerBytes(t)
	duplicate := bytes.Replace(raw, []byte(`"schema":`), []byte(`"schema":"x","schema":`), 1)
	unknown := bytes.Replace(
		raw,
		[]byte(`{"authority_source":`),
		[]byte(`{"ambient_fallback":true,"authority_source":`),
		1,
	)
	for name, candidate := range map[string][]byte{
		"duplicate":    duplicate,
		"noncanonical": append([]byte("\n"), raw...),
		"unknown":      unknown,
	} {
		t.Run(name, func(t *testing.T) {
			if _, err := validateLedger(candidate); err == nil {
				t.Fatal("invalid ledger accepted")
			}
		})
	}
}

func TestValidateLedgerRejectsDenseIDPromotionAndSuccessorDrift(t *testing.T) {
	mutations := map[string]func(map[string]any){
		"dense-id": func(value map[string]any) {
			rows := value["rows"].([]any)
			row := cloneObject(t, rows[0].(map[string]any))
			row["id"] = "MC-04"
			row["ordinal"] = json.Number("1")
			row["state"] = "RED"
			failure := "IMPLEMENTATION_PHASE_PENDING:V1-020"
			row["expected_failure"] = failure
			row["next_implementation_task"] = "V1-020"
			row["row_id"] = objectIDForTest(t, rowDomain, row, "row_id")
			value["rows"] = append(rows[:1], append([]any{row}, rows[1:]...)...)
			value["row_count"] = json.Number("39")
			value["red_row_count"] = json.Number("38")
		},
		"promoted-red": func(value map[string]any) {
			row := value["rows"].([]any)[1].(map[string]any)
			row["state"] = "CHECKED"
			row["expected_failure"] = nil
		},
		"successor": func(value map[string]any) {
			row := value["rows"].([]any)[1].(map[string]any)
			row["next_implementation_task"] = "V1-020"
			row["expected_failure"] = "IMPLEMENTATION_PHASE_PENDING:V1-020"
		},
	}
	for name, mutate := range mutations {
		t.Run(name, func(t *testing.T) {
			value := decodeLedgerObject(t, expectedLedgerBytes(t))
			mutate(value)
			rehashLedgerForTest(t, value)
			if _, err := validateLedger(canonicalForTest(t, value)); err == nil {
				t.Fatal("claim-aware semantic mutation accepted")
			}
		})
	}
}

func TestAuthorityAndFilesystemBindingsMatchV33(t *testing.T) {
	root := filepath.Clean(filepath.Join("..", "..", ".."))
	graphRaw, err := os.ReadFile(
		filepath.Join(root, "docs", "contracts", "release", "v1-roadmap-task-graph.v33.json"),
	)
	if err != nil {
		t.Fatal(err)
	}
	taskIORaw, err := os.ReadFile(
		filepath.Join(root, "docs", "contracts", "release", "v1-roadmap-task-io.v33.json"),
	)
	if err != nil {
		t.Fatal(err)
	}
	if err := validateAuthorityBindings(expectedLedger(), graphRaw, taskIORaw); err != nil {
		t.Fatalf("validateAuthorityBindings: %v", err)
	}
	oldWorkingDirectory, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Chdir(root); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := os.Chdir(oldWorkingDirectory); err != nil {
			t.Errorf("restore working directory: %v", err)
		}
	})
	if err := validateFilesystemBindings(expectedLedger()); err != nil {
		t.Fatalf("validateFilesystemBindings: %v", err)
	}
}

func expectedLedgerBytes(t *testing.T) []byte {
	t.Helper()
	raw, err := canonicalLedger(expectedLedger())
	if err != nil {
		t.Fatal(err)
	}
	return raw
}

func decodeLedgerObject(t *testing.T, raw []byte) map[string]any {
	t.Helper()
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.UseNumber()
	var value map[string]any
	if err := decoder.Decode(&value); err != nil {
		t.Fatal(err)
	}
	return value
}

func cloneObject(t *testing.T, value map[string]any) map[string]any {
	t.Helper()
	return decodeLedgerObject(t, canonicalForTest(t, value))
}

func rehashLedgerForTest(t *testing.T, value map[string]any) {
	t.Helper()
	rows := value["rows"].([]any)
	for ordinal, raw := range rows {
		row := raw.(map[string]any)
		row["ordinal"] = json.Number(strconv.Itoa(ordinal))
		row["row_id"] = objectIDForTest(t, rowDomain, row, "row_id")
	}
	value["ordered_rows_sha256"] = digestForTest(t, ledgerDomain+".ordered-rows", rows)
	value["ledger_id"] = objectIDForTest(t, ledgerDomain, value, "ledger_id")
}

func objectIDForTest(t *testing.T, domain string, value map[string]any, key string) string {
	t.Helper()
	body := make(map[string]any, len(value))
	for name, item := range value {
		if name != key {
			body[name] = item
		}
	}
	return digestForTest(t, domain, body)
}

func digestForTest(t *testing.T, domain string, value any) string {
	t.Helper()
	result, err := framedDigest(domain, value)
	if err != nil {
		t.Fatal(err)
	}
	return result
}

func canonicalForTest(t *testing.T, value any) []byte {
	t.Helper()
	raw, err := json.Marshal(value)
	if err != nil {
		t.Fatal(err)
	}
	result, err := canonical.Canonicalize(raw)
	if err != nil {
		t.Fatal(err)
	}
	return result
}
