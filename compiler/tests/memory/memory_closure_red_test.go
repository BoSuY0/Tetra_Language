package memory_test

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"testing"
)

type closureLedger struct {
	Schema                    string       `json:"schema"`
	SchemaVersion             int          `json:"schema_version"`
	DecisionIDs               []string     `json:"decision_ids"`
	AuthoritySource           string       `json:"authority_source"`
	TaskGraph                 string       `json:"task_graph"`
	TaskIO                    string       `json:"task_io"`
	IDPolicy                  string       `json:"id_policy"`
	MaximumID                 string       `json:"maximum_id"`
	RowCount                  int          `json:"row_count"`
	CheckedRowCount           int          `json:"checked_row_count"`
	RedRowCount               int          `json:"red_row_count"`
	Rows                      []closureRow `json:"rows"`
	OrderedRowsSHA256         string       `json:"ordered_rows_sha256"`
	FinalRevalidationTask     string       `json:"final_revalidation_task"`
	DownstreamInvalidationSet []string     `json:"downstream_invalidation_set"`
	LedgerID                  string       `json:"ledger_id"`
}

type closureRow struct {
	Ordinal                int     `json:"ordinal"`
	ID                     string  `json:"id"`
	Class                  string  `json:"class"`
	State                  string  `json:"state"`
	Title                  string  `json:"title"`
	Source                 string  `json:"source"`
	TestOrReportOwner      string  `json:"test_or_report_owner"`
	ProducerTask           string  `json:"producer_task"`
	ValidatorCommandID     string  `json:"validator_command_id"`
	NextImplementationTask string  `json:"next_implementation_task"`
	ExpectedFailure        *string `json:"expected_failure"`
	FinalRevalidationTask  string  `json:"final_revalidation_task"`
	RowID                  string  `json:"row_id"`
}

type expectedClosureRow struct {
	ID       string
	Producer string
	Next     string
}

func TestMemoryClosureREDRegistryIsSparseAndFailClosed(t *testing.T) {
	t.Parallel()
	root := filepath.Clean(filepath.Join("..", "..", ".."))
	document := readClosureLedger(t, root)
	if err := validateRedProjection(document); err != nil {
		t.Fatal(err)
	}
	for _, row := range document.Rows {
		for _, relative := range []string{row.Source, row.TestOrReportOwner} {
			info, err := os.Stat(filepath.Join(root, filepath.FromSlash(relative)))
			if err != nil {
				t.Fatalf("%s bound path %s: %v", row.ID, relative, err)
			}
			if !info.Mode().IsRegular() {
				t.Fatalf("%s bound path %s is not a regular file", row.ID, relative)
			}
		}
	}
}

func TestMemoryClosureREDRejectsFalseGreenAndDenseRows(t *testing.T) {
	t.Parallel()
	root := filepath.Clean(filepath.Join("..", "..", ".."))
	for name, mutate := range map[string]func(*closureLedger){
		"false-green": func(document *closureLedger) {
			document.Rows[1].State = "CHECKED"
			document.Rows[1].ExpectedFailure = nil
		},
		"dense-row": func(document *closureLedger) {
			document.Rows = append(document.Rows, closureRow{
				Ordinal: 38, ID: "MC-04", State: "RED",
			})
			document.RowCount++
			document.RedRowCount++
		},
		"wrong-successor": func(document *closureLedger) {
			document.Rows[1].NextImplementationTask = "V1-020"
			failure := "IMPLEMENTATION_PHASE_PENDING:V1-020"
			document.Rows[1].ExpectedFailure = &failure
		},
	} {
		t.Run(name, func(t *testing.T) {
			document := readClosureLedger(t, root)
			mutate(&document)
			if err := validateRedProjection(document); err == nil {
				t.Fatal("invalid RED projection accepted")
			}
		})
	}
}

func readClosureLedger(t *testing.T, root string) closureLedger {
	t.Helper()
	path := filepath.Join(root, "docs", "contracts", "memory", "memory-closure-ledger.v2.json")
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read Memory Closure ledger: %v", err)
	}
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.DisallowUnknownFields()
	var document closureLedger
	if err := decoder.Decode(&document); err != nil {
		t.Fatalf("decode Memory Closure ledger: %v", err)
	}
	var trailing any
	if err := decoder.Decode(&trailing); err != io.EOF {
		if err == nil {
			t.Fatal("Memory Closure ledger has a trailing JSON value")
		}
		t.Fatalf("Memory Closure ledger trailing JSON: %v", err)
	}
	return document
}

func validateRedProjection(document closureLedger) error {
	expected := expectedClosureRows()
	if document.Schema != "tetra.memory.closure-ledger.v2" || document.SchemaVersion != 2 {
		return errors.New("Memory Closure ledger schema mismatch")
	}
	if document.IDPolicy != "EXPLICIT_SPARSE_ROWS_ONLY" || document.MaximumID != "MC-62" {
		return errors.New("Memory Closure ledger is not explicitly sparse")
	}
	if document.RowCount != len(expected) || len(document.Rows) != len(expected) ||
		document.CheckedRowCount != 1 || document.RedRowCount != len(expected)-1 {
		return errors.New("Memory Closure ledger counts mismatch")
	}
	for index, want := range expected {
		row := document.Rows[index]
		if row.Ordinal != index || row.ID != want.ID {
			return fmt.Errorf("row %d identity = %s", index, row.ID)
		}
		if row.ProducerTask != want.Producer || row.NextImplementationTask != want.Next {
			return fmt.Errorf("row %s producer/successor drift", row.ID)
		}
		if row.ValidatorCommandID != row.ProducerTask+".domain_validator.0" {
			return fmt.Errorf("row %s validator owner drift", row.ID)
		}
		if row.FinalRevalidationTask != "V1-088" || row.Title == "" || row.Source == "" ||
			row.TestOrReportOwner == "" || row.RowID == "" {
			return fmt.Errorf("row %s has incomplete ownership", row.ID)
		}
		if row.ID == "MC-03" {
			if row.State != "CHECKED" || row.ExpectedFailure != nil {
				return errors.New("MC-03 is not the sole checked row")
			}
			continue
		}
		if row.State != "RED" || row.ExpectedFailure == nil {
			return fmt.Errorf("open row %s is not RED", row.ID)
		}
		wantFailure := "IMPLEMENTATION_PHASE_PENDING:" + row.NextImplementationTask
		if *row.ExpectedFailure != wantFailure {
			return fmt.Errorf("open row %s fails for %q", row.ID, *row.ExpectedFailure)
		}
		if row.TestOrReportOwner != "compiler/tests/memory/memory_closure_red_test.go" {
			return fmt.Errorf("open row %s lacks the RED test owner", row.ID)
		}
	}
	return nil
}

func expectedClosureRows() []expectedClosureRow {
	rows := []expectedClosureRow{{ID: "MC-03", Producer: "V1-020", Next: "V1-088"}}
	appendRange := func(first, last int, producer, next string) {
		for value := first; value <= last; value++ {
			rows = append(rows, expectedClosureRow{
				ID: fmt.Sprintf("MC-%02d", value), Producer: producer, Next: next,
			})
		}
	}
	appendRange(13, 14, "V1-022", "V1-022")
	rows = append(rows, expectedClosureRow{ID: "MC-15", Producer: "V1-021", Next: "V1-021"})
	rows = append(rows, expectedClosureRow{ID: "MC-16", Producer: "V1-022", Next: "V1-022"})
	appendRange(17, 18, "V1-021", "V1-021")
	appendRange(20, 26, "V1-023I", "V1-023A")
	appendRange(30, 37, "V1-024", "V1-024")
	appendRange(40, 44, "V1-025", "V1-025")
	appendRange(50, 57, "V1-045", "V1-026")
	appendRange(60, 62, "V1-045", "V1-045")
	return rows
}
