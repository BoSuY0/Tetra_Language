package main

import (
	"bytes"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"regexp"
	"sort"
	"strings"

	"tetra_language/tools/internal/v1roadmapexec/canonical"
)

const (
	ledgerSchema = "tetra.memory.closure-ledger.v2"
	ledgerDomain = "tetra.memory.closure-ledger.v2"
	rowDomain    = "tetra.memory.closure-ledger-row.v2"
	maxBytes     = 4 << 20
)

var sha256Pattern = regexp.MustCompile(`^[0-9a-f]{64}$`)

type ledger struct {
	Schema                    string      `json:"schema"`
	SchemaVersion             int         `json:"schema_version"`
	DecisionIDs               []string    `json:"decision_ids"`
	AuthoritySource           string      `json:"authority_source"`
	TaskGraph                 string      `json:"task_graph"`
	TaskIO                    string      `json:"task_io"`
	IDPolicy                  string      `json:"id_policy"`
	MaximumID                 string      `json:"maximum_id"`
	RowCount                  int         `json:"row_count"`
	CheckedRowCount           int         `json:"checked_row_count"`
	RedRowCount               int         `json:"red_row_count"`
	Rows                      []ledgerRow `json:"rows"`
	OrderedRowsSHA256         string      `json:"ordered_rows_sha256"`
	FinalRevalidationTask     string      `json:"final_revalidation_task"`
	DownstreamInvalidationSet []string    `json:"downstream_invalidation_set"`
	LedgerID                  string      `json:"ledger_id"`
}

type ledgerRow struct {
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

type rowDefinition struct {
	ID       string
	Class    string
	Title    string
	Producer string
	Next     string
	Checked  bool
	Source   string
	Owner    string
}

type graphDocument struct {
	Tasks          []graphTask `json:"tasks"`
	BootstrapTasks []graphTask `json:"bootstrap_tasks"`
}

type graphTask struct {
	ID string `json:"id"`
}

type taskIODocument struct {
	Tasks []taskIO `json:"tasks"`
}

type taskIO struct {
	TaskID   string      `json:"task_id"`
	Commands []ioCommand `json:"commands"`
}

type ioCommand struct {
	ID             string `json:"id"`
	Class          string `json:"class"`
	ExecutionPhase string `json:"execution_phase"`
}

func main() {
	var ledgerPath string
	var graphPath string
	var taskIOPath string
	var printExpected bool
	flag.StringVar(
		&ledgerPath,
		"ledger",
		"docs/contracts/memory/memory-closure-ledger.v2.json",
		"canonical Memory Closure v2 ledger",
	)
	flag.StringVar(
		&graphPath,
		"task-graph",
		"docs/contracts/release/v1-roadmap-task-graph.v33.json",
		"active roadmap task graph",
	)
	flag.StringVar(
		&taskIOPath,
		"task-io",
		"docs/contracts/release/v1-roadmap-task-io.v33.json",
		"active roadmap task I/O",
	)
	flag.BoolVar(&printExpected, "print-expected", false, "print exact canonical ledger bytes")
	flag.Parse()

	if printExpected {
		raw, err := canonicalLedger(expectedLedger())
		if err != nil {
			fail(err)
		}
		if _, err := os.Stdout.Write(raw); err != nil {
			fail(err)
		}
		return
	}
	raw, err := os.ReadFile(ledgerPath)
	if err != nil {
		fail(fmt.Errorf("read ledger: %w", err))
	}
	value, err := validateLedger(raw)
	if err != nil {
		fail(err)
	}
	graphRaw, err := os.ReadFile(graphPath)
	if err != nil {
		fail(fmt.Errorf("read task graph: %w", err))
	}
	taskIORaw, err := os.ReadFile(taskIOPath)
	if err != nil {
		fail(fmt.Errorf("read task I/O: %w", err))
	}
	if err := validateAuthorityBindings(value, graphRaw, taskIORaw); err != nil {
		fail(err)
	}
	if err := validateFilesystemBindings(value); err != nil {
		fail(err)
	}
	fmt.Println(value.LedgerID)
}

func fail(err error) {
	fmt.Fprintf(os.Stderr, "validate-memory-closure-ledger: %v\n", err)
	os.Exit(1)
}

func validateLedger(raw []byte) (ledger, error) {
	var empty ledger
	if len(raw) == 0 || len(raw) > maxBytes {
		return empty, errors.New("ledger byte limit mismatch")
	}
	canonicalRaw, err := canonical.CanonicalizeBounded(raw, maxBytes)
	if err != nil {
		return empty, fmt.Errorf("ledger canonical JSON: %w", err)
	}
	if !bytes.Equal(raw, canonicalRaw) {
		return empty, errors.New("ledger is not exact RFC 8785 canonical JSON")
	}
	var observed ledger
	if err := decodeStrict(raw, &observed); err != nil {
		return empty, fmt.Errorf("ledger schema: %w", err)
	}
	if err := validateLedgerIdentities(raw, observed); err != nil {
		return empty, err
	}
	expectedRaw, err := canonicalLedger(expectedLedger())
	if err != nil {
		return empty, err
	}
	if !bytes.Equal(raw, expectedRaw) {
		return empty, errors.New("ledger bytes differ from the frozen sparse MC registry")
	}
	return observed, nil
}

func validateLedgerIdentities(raw []byte, value ledger) error {
	if value.Schema != ledgerSchema || value.SchemaVersion != 2 {
		return errors.New("ledger schema identity mismatch")
	}
	if value.IDPolicy != "EXPLICIT_SPARSE_ROWS_ONLY" || value.MaximumID != "MC-62" {
		return errors.New("ledger sparse ID policy mismatch")
	}
	if value.RowCount != len(value.Rows) || value.RowCount != 38 ||
		value.CheckedRowCount != 1 || value.RedRowCount != 37 {
		return errors.New("ledger row counts mismatch")
	}
	var generic map[string]any
	if err := decodeJSON(raw, &generic); err != nil {
		return err
	}
	genericRows, ok := generic["rows"].([]any)
	if !ok || len(genericRows) != len(value.Rows) {
		return errors.New("ledger row projection mismatch")
	}
	checked := 0
	red := 0
	for index, row := range value.Rows {
		if row.Ordinal != index {
			return fmt.Errorf("row %s ordinal mismatch", row.ID)
		}
		object, ok := genericRows[index].(map[string]any)
		if !ok {
			return fmt.Errorf("row %s is not an object", row.ID)
		}
		if err := verifyObjectID(object, rowDomain, "row_id"); err != nil {
			return fmt.Errorf("row %s identity: %w", row.ID, err)
		}
		switch row.State {
		case "CHECKED":
			checked++
			if row.ID != "MC-03" || row.ExpectedFailure != nil {
				return fmt.Errorf("row %s has an invalid checked state", row.ID)
			}
		case "RED":
			red++
			if row.ExpectedFailure == nil ||
				*row.ExpectedFailure != "IMPLEMENTATION_PHASE_PENDING:"+row.NextImplementationTask {
				return fmt.Errorf("row %s lacks its exact RED failure", row.ID)
			}
		default:
			return fmt.Errorf("row %s has unsupported state %s", row.ID, row.State)
		}
	}
	if checked != value.CheckedRowCount || red != value.RedRowCount {
		return errors.New("ledger state counts mismatch")
	}
	wantRows, err := framedDigest(ledgerDomain+".ordered-rows", genericRows)
	if err != nil {
		return err
	}
	if value.OrderedRowsSHA256 != wantRows {
		return errors.New("ordered row digest mismatch")
	}
	if err := verifyObjectID(generic, ledgerDomain, "ledger_id"); err != nil {
		return fmt.Errorf("ledger identity: %w", err)
	}
	return nil
}

func validateAuthorityBindings(value ledger, graphRaw, taskIORaw []byte) error {
	var graph graphDocument
	if err := decodeJSON(graphRaw, &graph); err != nil {
		return fmt.Errorf("decode task graph: %w", err)
	}
	graphIDs := map[string]bool{}
	for _, task := range append(graph.BootstrapTasks, graph.Tasks...) {
		if task.ID == "" || graphIDs[task.ID] {
			return errors.New("task graph has an empty or duplicate task ID")
		}
		graphIDs[task.ID] = true
	}
	var ioDoc taskIODocument
	if err := decodeJSON(taskIORaw, &ioDoc); err != nil {
		return fmt.Errorf("decode task I/O: %w", err)
	}
	commands := map[string]ioCommand{}
	for _, task := range ioDoc.Tasks {
		for _, command := range task.Commands {
			if command.ID == "" || commands[command.ID].ID != "" {
				return errors.New("task I/O has an empty or duplicate command ID")
			}
			commands[command.ID] = command
		}
	}
	for _, row := range value.Rows {
		for _, taskID := range []string{
			row.ProducerTask,
			row.NextImplementationTask,
			row.FinalRevalidationTask,
		} {
			if !graphIDs[taskID] {
				return fmt.Errorf("row %s references unknown task %s", row.ID, taskID)
			}
		}
		command, ok := commands[row.ValidatorCommandID]
		if !ok || command.Class != "domain_validator" || command.ExecutionPhase != "evidence" {
			return fmt.Errorf("row %s validator command is not evidence-bound", row.ID)
		}
		if !strings.HasPrefix(row.ValidatorCommandID, row.ProducerTask+".") {
			return fmt.Errorf("row %s validator is not owned by its producer", row.ID)
		}
	}
	return nil
}

func validateFilesystemBindings(value ledger) error {
	paths := map[string]bool{value.AuthoritySource: true}
	for _, row := range value.Rows {
		paths[row.Source] = true
		paths[row.TestOrReportOwner] = true
	}
	for path := range paths {
		info, err := os.Stat(path)
		if err != nil {
			return fmt.Errorf("bound path %s: %w", path, err)
		}
		if !info.Mode().IsRegular() {
			return fmt.Errorf("bound path %s is not a regular file", path)
		}
	}
	return nil
}

func expectedLedger() ledger {
	definitions := expectedDefinitions()
	rows := make([]ledgerRow, 0, len(definitions))
	for ordinal, definition := range definitions {
		row := ledgerRow{
			Ordinal:                ordinal,
			ID:                     definition.ID,
			Class:                  definition.Class,
			State:                  "RED",
			Title:                  definition.Title,
			Source:                 definition.Source,
			TestOrReportOwner:      definition.Owner,
			ProducerTask:           definition.Producer,
			ValidatorCommandID:     definition.Producer + ".domain_validator.0",
			NextImplementationTask: definition.Next,
			ExpectedFailure:        stringPointer("IMPLEMENTATION_PHASE_PENDING:" + definition.Next),
			FinalRevalidationTask:  "V1-088",
		}
		if definition.Checked {
			row.State = "CHECKED"
			row.ExpectedFailure = nil
		}
		row.RowID = structID(rowDomain, row, "row_id")
		rows = append(rows, row)
	}
	result := ledger{
		Schema:        ledgerSchema,
		SchemaVersion: 2,
		DecisionIDs: []string{
			"TD-003", "TD-003-S", "TD-004", "TD-009", "TD-012",
		},
		AuthoritySource: "docs/plans/2026-07-09-memory-closure-v2-implementation-plan.md",
		TaskGraph:       "docs/contracts/release/v1-roadmap-task-graph.v33.json",
		TaskIO:          "docs/contracts/release/v1-roadmap-task-io.v33.json",
		IDPolicy:        "EXPLICIT_SPARSE_ROWS_ONLY",
		MaximumID:       "MC-62",
		RowCount:        len(rows),
		CheckedRowCount: 1,
		RedRowCount:     len(rows) - 1,
		Rows:            rows,
		OrderedRowsSHA256: structDigest(
			ledgerDomain+".ordered-rows",
			rows,
		),
		FinalRevalidationTask: "V1-088",
		DownstreamInvalidationSet: []string{
			"MC-15", "MC-17", "MC-18", "MC-30", "MC-31", "MC-32", "MC-33",
			"MC-34", "MC-35", "MC-36", "MC-37", "MC-40", "MC-41", "MC-42",
			"MC-43", "MC-44", "MC-50", "MC-51", "MC-52", "MC-53", "MC-54",
			"MC-55", "MC-56", "MC-57", "MC-60", "MC-61", "MC-62",
		},
	}
	result.LedgerID = structID(ledgerDomain, result, "ledger_id")
	return result
}

func expectedDefinitions() []rowDefinition {
	const plan = "docs/plans/2026-07-09-memory-closure-v2-implementation-plan.md"
	const redTest = "compiler/tests/memory/memory_closure_red_test.go"
	definitions := []rowDefinition{{
		ID:       "MC-03",
		Class:    "FUNCTIONAL",
		Title:    "actor/task resource-flow fixed point converges deterministically",
		Producer: "V1-020",
		Next:     "V1-088",
		Checked:  true,
		Source:   "compiler/tests/ownership/actor_task/flow_fixed_point_actor_task_test.go",
		Owner:    "compiler/tests/ownership/actor_task/flow_fixed_point_actor_task_test.go",
	}}
	appendGroup := func(class, producer, next string, rows [][2]string) {
		for _, row := range rows {
			definitions = append(definitions, rowDefinition{
				ID: row[0], Class: class, Title: row[1], Producer: producer,
				Next: next, Source: plan, Owner: redTest,
			})
		}
	}
	appendGroup("FUNCTIONAL", "V1-022", "V1-022", [][2]string{
		{"MC-13", "deterministic reverse-leaf drop language surface"},
		{"MC-14", "affine raw allocator and allocation owner API"},
		{"MC-16", "legacy Memory source and stale ABI rejection"},
	})
	appendGroup("FUNCTIONAL", "V1-021", "V1-021", [][2]string{
		{"MC-15", "authenticated ReleaseDescriptorV1 identity"},
		{"MC-17", "ReleaseBindingV1 propagation through compiler artifacts"},
		{"MC-18", "snapshot-bound public cleanup lowering"},
	})
	appendGroup("FUNCTIONAL", "V1-023I", "V1-023A", [][2]string{
		{"MC-20", "complete eighteen-symbol memrt v2 provider contract"},
		{"MC-21", "authenticated five-qword allocation result"},
		{"MC-22", "exact owner-return free behavior"},
		{"MC-23", "allocator and domain authority generations"},
		{"MC-24", "span and direct-extent lifecycle"},
		{"MC-25", "maintenance trim and fatal determinism"},
		{"MC-26", "allocator-v2 aggregate without fallback"},
	})
	appendGroup("FUNCTIONAL", "V1-024", "V1-024", [][2]string{
		{"MC-30", "multi-allocation function region"},
		{"MC-31", "request region closes on every exit"},
		{"MC-32", "lazy task arena closes before terminal publication"},
		{"MC-33", "authenticated Island owner arena"},
		{"MC-34", "Island reset decommits payload pages"},
		{"MC-35", "Island drop closes and retires exact ownership"},
		{"MC-36", "bounded transactional domain move"},
		{"MC-37", "transfer rollback and byte conservation"},
	})
	appendGroup("FUNCTIONAL", "V1-025", "V1-025", [][2]string{
		{"MC-40", "canonical runtime telemetry wire"},
		{"MC-41", "executed counter and domain invariants"},
		{"MC-42", "migration and stale artifact rejection"},
		{"MC-43", "real Memory closure validator inputs"},
		{"MC-44", "functional Memory aggregate through telemetry"},
	})
	appendGroup("NUMERICAL", "V1-045", "V1-026", [][2]string{
		{"MC-50", "four simultaneous Kernel worker identities"},
		{"MC-51", "ten million mixed allocator operations"},
		{"MC-52", "twenty million-operation churn rounds"},
		{"MC-53", "resident-memory slope bound"},
		{"MC-54", "warm resident-memory spread bound"},
		{"MC-55", "drain and trim zero live or cached bytes"},
		{"MC-56", "post-trim RSS and mapping bound"},
		{"MC-57", "macro telemetry and compiler overhead budgets"},
	})
	appendGroup("INTEGRATION", "V1-045", "V1-045", [][2]string{
		{"MC-60", "one Kernel pool and one native TLS identity"},
		{"MC-61", "allocation transfer and domain conservation"},
		{"MC-62", "bounded shutdown and causal invalidation"},
	})
	sort.Slice(definitions, func(left, right int) bool {
		return definitions[left].ID < definitions[right].ID
	})
	return definitions
}

func stringPointer(value string) *string {
	return &value
}

func canonicalLedger(value any) ([]byte, error) {
	raw, err := json.Marshal(value)
	if err != nil {
		return nil, err
	}
	return canonical.CanonicalizeBounded(raw, maxBytes)
}

func decodeStrict(raw []byte, target any) error {
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.DisallowUnknownFields()
	decoder.UseNumber()
	if err := decoder.Decode(target); err != nil {
		return err
	}
	return requireEOF(decoder)
}

func decodeJSON(raw []byte, target any) error {
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.UseNumber()
	if err := decoder.Decode(target); err != nil {
		return err
	}
	return requireEOF(decoder)
}

func requireEOF(decoder *json.Decoder) error {
	var trailing any
	if err := decoder.Decode(&trailing); err != io.EOF {
		if err == nil {
			return errors.New("JSON has trailing value")
		}
		return err
	}
	return nil
}

func verifyObjectID(value map[string]any, domain, key string) error {
	observed, ok := value[key].(string)
	if !ok || !sha256Pattern.MatchString(observed) {
		return fmt.Errorf("%s is absent or malformed", key)
	}
	body := make(map[string]any, len(value)-1)
	for name, item := range value {
		if name != key {
			body[name] = item
		}
	}
	expected, err := framedDigest(domain, body)
	if err != nil {
		return err
	}
	if observed != expected {
		return fmt.Errorf("%s mismatch", key)
	}
	return nil
}

func structID(domain string, value any, key string) string {
	raw, err := json.Marshal(value)
	if err != nil {
		panic(err)
	}
	var object map[string]any
	if err := decodeJSON(raw, &object); err != nil {
		panic(err)
	}
	delete(object, key)
	result, err := framedDigest(domain, object)
	if err != nil {
		panic(err)
	}
	return result
}

func structDigest(domain string, value any) string {
	result, err := framedDigest(domain, value)
	if err != nil {
		panic(err)
	}
	return result
}

func framedDigest(domain string, value any) (string, error) {
	raw, err := json.Marshal(value)
	if err != nil {
		return "", err
	}
	payload, err := canonical.CanonicalizeBounded(raw, maxBytes)
	if err != nil {
		return "", err
	}
	frame := make([]byte, 0, len(domain)+9+len(payload))
	frame = append(frame, domain...)
	frame = append(frame, 0)
	var width [8]byte
	binary.BigEndian.PutUint64(width[:], uint64(len(payload)))
	frame = append(frame, width[:]...)
	frame = append(frame, payload...)
	digest := sha256.Sum256(frame)
	return hex.EncodeToString(digest[:]), nil
}
