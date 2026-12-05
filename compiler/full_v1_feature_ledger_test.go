package compiler

import (
	"bytes"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"tetra_language/internal/strictjson"
)

const (
	fullV1LedgerSchema = "tetra.compiler.full-v1-feature-ledger.v1"
	fullV1LedgerDomain = "tetra.compiler.full-v1-feature-ledger.v1"
	fullV1RowDomain    = "tetra.compiler.full-v1-feature-ledger-row.v1"
	fullV1OpenNonclaim = "Ledger presence does not claim implementation or accepted evidence."
)

type fullV1ScopeAuthority struct {
	Status string `json:"status"`
	Kind   string `json:"kind"`
	Source string `json:"source"`
}

type fullV1ScopeRow struct {
	Ordinal           int      `json:"ordinal"`
	RowID             string   `json:"row_id"`
	Area              string   `json:"area"`
	Requirement       string   `json:"requirement"`
	SourcePath        string   `json:"source_path"`
	SourceAnchor      string   `json:"source_anchor"`
	Owner             string   `json:"owner"`
	Gates             []string `json:"gates"`
	Artifacts         []string `json:"artifacts"`
	TargetTier        string   `json:"target_tier"`
	ResidualNonclaims []string `json:"residual_nonclaims"`
}

type fullV1Scope struct {
	Schema        string               `json:"schema"`
	SchemaVersion int                  `json:"schema_version"`
	DecisionID    string               `json:"decision_id"`
	Authority     fullV1ScopeAuthority `json:"authority"`
	RowCount      int                  `json:"row_count"`
	Rows          []fullV1ScopeRow     `json:"rows"`
	Nonclaims     []string             `json:"nonclaims"`
}

type fullV1FeatureLedger struct {
	Schema                       string                   `json:"schema"`
	SchemaVersion                int                      `json:"schema_version"`
	DecisionID                   string                   `json:"decision_id"`
	SourceRegistry               string                   `json:"source_registry"`
	SourceRegistrySHA256         string                   `json:"source_registry_sha256"`
	TaskGraph                    string                   `json:"task_graph"`
	TaskGraphSHA256              string                   `json:"task_graph_sha256"`
	TaskIO                       string                   `json:"task_io"`
	TaskIOSHA256                 string                   `json:"task_io_sha256"`
	ManifestFeatureID            string                   `json:"manifest_feature_id"`
	ClaimPolicy                  string                   `json:"claim_policy"`
	RowCount                     int                      `json:"row_count"`
	MandatoryRowCount            int                      `json:"mandatory_row_count"`
	MandatoryCoveredRowCount     int                      `json:"mandatory_covered_row_count"`
	MandatoryEnumerationCoverage int                      `json:"mandatory_enumeration_coverage_bps"`
	ImplementationPassCount      int                      `json:"implementation_pass_count"`
	CommandCount                 int                      `json:"command_count"`
	CommandRegistrySHA256        string                   `json:"command_registry_sha256"`
	Rows                         []fullV1FeatureLedgerRow `json:"rows"`
	RowsSHA256                   string                   `json:"rows_sha256"`
	ScopeNonclaims               []string                 `json:"scope_nonclaims"`
	Nonclaims                    []string                 `json:"nonclaims"`
	LedgerID                     string                   `json:"ledger_id"`
}

type fullV1FeatureLedgerRow struct {
	Ordinal           int                        `json:"ordinal"`
	ScopeRowID        string                     `json:"scope_row_id"`
	Area              string                     `json:"area"`
	Requirement       string                     `json:"requirement"`
	Mandatory         bool                       `json:"mandatory"`
	Owner             string                     `json:"owner"`
	SourcePath        string                     `json:"source_path"`
	SourceAnchor      string                     `json:"source_anchor"`
	Commands          []FullV1FeatureGateCommand `json:"commands"`
	Artifacts         []string                   `json:"artifacts"`
	TargetTier        string                     `json:"target_tier"`
	ResidualNonclaims []string                   `json:"residual_nonclaims"`
	Implementation    string                     `json:"implementation_state"`
	SuccessorTask     string                     `json:"successor_task"`
	RowID             string                     `json:"row_id"`
}

func TestFullV1FeatureLedgerMatchesTypedScopeAndManifest(t *testing.T) {
	t.Parallel()
	root := filepath.Clean("..")
	expected := expectedFullV1FeatureLedger(t, root)
	expectedRaw := marshalFullV1Ledger(t, expected)
	path := filepath.Join(
		root, "docs", "contracts", "compiler", "full-v1-feature-ledger.v1.json",
	)
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read full-v1 feature ledger: %v", err)
	}
	var observed fullV1FeatureLedger
	if err := strictjson.Decode(raw, &observed, strictjson.DefaultLimits()); err != nil {
		t.Fatalf("decode full-v1 feature ledger: %v", err)
	}
	if err := validateFullV1FeatureLedger(root, observed, expected); err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(raw, expectedRaw) {
		t.Fatal("full-v1 feature ledger bytes differ from the typed A0 projection")
	}
	assertFullV1ManifestBinding(t, root)
}

func TestFullV1FeatureLedgerRejectsSemanticMutations(t *testing.T) {
	t.Parallel()
	root := filepath.Clean("..")
	expected := expectedFullV1FeatureLedger(t, root)
	mutations := map[string]func(*fullV1FeatureLedger){
		"missing-row": func(value *fullV1FeatureLedger) {
			value.Rows = value.Rows[1:]
		},
		"duplicate-row": func(value *fullV1FeatureLedger) {
			value.Rows[1].ScopeRowID = value.Rows[0].ScopeRowID
		},
		"docs-only-green": func(value *fullV1FeatureLedger) {
			value.Rows[0].Implementation = "PASS"
			value.ImplementationPassCount = 1
		},
		"mandatory-demotion": func(value *fullV1FeatureLedger) {
			value.Rows[0].Mandatory = false
			value.MandatoryRowCount--
		},
		"empty-owner": func(value *fullV1FeatureLedger) {
			value.Rows[0].Owner = ""
		},
		"empty-source-path": func(value *fullV1FeatureLedger) {
			value.Rows[0].SourcePath = ""
		},
		"empty-source-anchor": func(value *fullV1FeatureLedger) {
			value.Rows[0].SourceAnchor = ""
		},
		"empty-command": func(value *fullV1FeatureLedger) {
			value.Rows[0].Commands[0].Argv = nil
		},
		"empty-artifact": func(value *fullV1FeatureLedger) {
			value.Rows[0].Artifacts = nil
		},
		"empty-target-tier": func(value *fullV1FeatureLedger) {
			value.Rows[0].TargetTier = ""
		},
		"empty-residual-nonclaim": func(value *fullV1FeatureLedger) {
			value.Rows[0].ResidualNonclaims = nil
		},
		"successor-drift": func(value *fullV1FeatureLedger) {
			value.Rows[0].SuccessorTask = "V1-030"
		},
	}
	for name, mutate := range mutations {
		t.Run(name, func(t *testing.T) {
			candidate := cloneFullV1Ledger(t, expected)
			mutate(&candidate)
			rehashFullV1Ledger(t, &candidate)
			if err := validateFullV1FeatureLedger(root, candidate, expected); err == nil {
				t.Fatal("semantic feature-ledger mutation accepted")
			}
		})
	}
}

func TestFullV1FeatureGateCommandsAreFrozenAndDetached(t *testing.T) {
	t.Parallel()
	commands := FullV1FeatureGateCommands()
	if len(commands) != 31 {
		t.Fatalf("full-v1 command count = %d, want 31", len(commands))
	}
	seen := map[string]bool{}
	pending := []string{}
	for index, command := range commands {
		if command.ID == "" || seen[command.ID] {
			t.Fatalf("command %d has empty or duplicate ID %q", index, command.ID)
		}
		seen[command.ID] = true
		if index > 0 && commands[index-1].ID >= command.ID {
			t.Fatalf("commands are not strictly ordered at %s", command.ID)
		}
		if len(command.Argv) == 0 {
			t.Fatalf("command %s has empty argv", command.ID)
		}
		if command.Availability != "REPOSITORY_COMMAND" &&
			command.Availability != "SUCCESSOR_PENDING" {
			t.Fatalf("command %s has invalid availability", command.ID)
		}
		if command.Availability == "SUCCESSOR_PENDING" {
			pending = append(pending, command.ID)
		}
		assertFullV1CommandEnvironment(t, command)
	}
	if !reflect.DeepEqual(pending, []string{"native-actor-platform-linux-x64-gate"}) {
		t.Fatalf("successor-pending commands = %v", pending)
	}
	commands[0].Argv[0] = "mutated"
	commands[0].EnvironmentRefs = append(commands[0].EnvironmentRefs, "MUTATED")
	fresh := FullV1FeatureGateCommands()
	if fresh[0].Argv[0] == "mutated" || len(fresh[0].EnvironmentRefs) != 0 {
		t.Fatal("FullV1FeatureGateCommands returned shared mutable storage")
	}
}

func expectedFullV1FeatureLedger(t *testing.T, root string) fullV1FeatureLedger {
	t.Helper()
	scopePath := "docs/contracts/release/v1-scope.v1.json"
	graphPath := "docs/contracts/release/v1-roadmap-task-graph.v33.json"
	taskIOPath := "docs/contracts/release/v1-roadmap-task-io.v33.json"
	scopeRaw := readFullV1File(t, root, scopePath)
	graphRaw := readFullV1File(t, root, graphPath)
	taskIORaw := readFullV1File(t, root, taskIOPath)
	var scope fullV1Scope
	if err := strictjson.Decode(scopeRaw, &scope, strictjson.DefaultLimits()); err != nil {
		t.Fatalf("decode typed v1 scope: %v", err)
	}
	if scope.Schema != "https://tetra-lang.org/schemas/release/v1-scope.schema.json" ||
		scope.SchemaVersion != 1 || scope.DecisionID != "A0" ||
		scope.Authority.Status != "DECIDED" || scope.Authority.Kind != "typed_decision" ||
		scope.RowCount != len(scope.Rows) {
		t.Fatal("typed v1 scope identity mismatch")
	}
	commands := FullV1FeatureGateCommands()
	commandByID := make(map[string]FullV1FeatureGateCommand, len(commands))
	for _, command := range commands {
		commandByID[command.ID] = command
	}
	rows := make([]fullV1FeatureLedgerRow, 0, len(scope.Rows))
	mandatoryCount := 0
	usedCommands := map[string]bool{}
	for _, source := range scope.Rows {
		rowCommands := make([]FullV1FeatureGateCommand, 0, len(source.Gates))
		for _, commandID := range source.Gates {
			command, ok := commandByID[commandID]
			if !ok {
				t.Fatalf("typed scope row %s references unknown command %s", source.RowID, commandID)
			}
			rowCommands = append(rowCommands, command)
			usedCommands[commandID] = true
		}
		mandatory := source.Requirement != "experimental" && source.Requirement != "planned"
		if mandatory {
			mandatoryCount++
		}
		nonclaims := append([]string(nil), source.ResidualNonclaims...)
		nonclaims = append(nonclaims, fullV1OpenNonclaim)
		row := fullV1FeatureLedgerRow{
			Ordinal:           source.Ordinal,
			ScopeRowID:        source.RowID,
			Area:              source.Area,
			Requirement:       source.Requirement,
			Mandatory:         mandatory,
			Owner:             source.Owner,
			SourcePath:        source.SourcePath,
			SourceAnchor:      source.SourceAnchor,
			Commands:          rowCommands,
			Artifacts:         append([]string(nil), source.Artifacts...),
			TargetTier:        source.TargetTier,
			ResidualNonclaims: nonclaims,
			Implementation:    "OPEN",
			SuccessorTask:     fullV1SuccessorTask(source.RowID),
		}
		row.RowID = fullV1Hash(fullV1RowDomain, row)
		rows = append(rows, row)
	}
	if len(usedCommands) != len(commands) {
		t.Fatalf(
			"typed scope uses %d of %d full-v1 commands",
			len(usedCommands),
			len(commands),
		)
	}
	result := fullV1FeatureLedger{
		Schema:                       fullV1LedgerSchema,
		SchemaVersion:                1,
		DecisionID:                   "A0",
		SourceRegistry:               scopePath,
		SourceRegistrySHA256:         fullV1BytesSHA256(scopeRaw),
		TaskGraph:                    graphPath,
		TaskGraphSHA256:              fullV1BytesSHA256(graphRaw),
		TaskIO:                       taskIOPath,
		TaskIOSHA256:                 fullV1BytesSHA256(taskIORaw),
		ManifestFeatureID:            "compiler.full-v1-feature-ledger",
		ClaimPolicy:                  "ENUMERATION_ONLY_OPEN_UNTIL_ACCEPTED_EVIDENCE",
		RowCount:                     len(rows),
		MandatoryRowCount:            mandatoryCount,
		MandatoryCoveredRowCount:     mandatoryCount,
		MandatoryEnumerationCoverage: 10000,
		ImplementationPassCount:      0,
		CommandCount:                 len(commands),
		CommandRegistrySHA256:        fullV1Hash(fullV1LedgerDomain+".commands", commands),
		Rows:                         rows,
		RowsSHA256:                   fullV1Hash(fullV1LedgerDomain+".rows", rows),
		ScopeNonclaims:               append([]string(nil), scope.Nonclaims...),
		Nonclaims: []string{
			"The ledger enumerates work and does not promote incomplete rows.",
			"A command definition is not an executed or accepted evidence result.",
			"Experimental and planned A0 rows remain explicit nonmandatory boundaries.",
			"language.full-v1-guarantees remains planned until final release gates pass.",
		},
	}
	result.LedgerID = fullV1Hash(fullV1LedgerDomain, result)
	return result
}

func validateFullV1FeatureLedger(
	root string,
	observed fullV1FeatureLedger,
	expected fullV1FeatureLedger,
) error {
	if observed.Schema != fullV1LedgerSchema || observed.SchemaVersion != 1 ||
		observed.DecisionID != "A0" {
		return errors.New("full-v1 feature ledger identity mismatch")
	}
	if observed.RowCount != len(observed.Rows) || observed.RowCount != 28 ||
		observed.MandatoryRowCount != 26 ||
		observed.MandatoryCoveredRowCount != observed.MandatoryRowCount ||
		observed.MandatoryEnumerationCoverage != 10000 ||
		observed.ImplementationPassCount != 0 || observed.CommandCount != 31 {
		return errors.New("full-v1 feature ledger counts mismatch")
	}
	seen := map[string]bool{}
	for index, row := range observed.Rows {
		if row.Ordinal != index+1 || row.ScopeRowID == "" || seen[row.ScopeRowID] {
			return fmt.Errorf("full-v1 row %d identity mismatch", index+1)
		}
		seen[row.ScopeRowID] = true
		if row.Owner == "" || row.SourcePath == "" || row.SourceAnchor == "" ||
			len(row.Commands) == 0 || len(row.Artifacts) == 0 || row.TargetTier == "" ||
			len(row.ResidualNonclaims) == 0 || row.SuccessorTask == "" {
			return fmt.Errorf("full-v1 row %s has an empty binding", row.ScopeRowID)
		}
		if row.Implementation != "OPEN" {
			return fmt.Errorf("full-v1 row %s is green without evidence", row.ScopeRowID)
		}
		mandatory := row.Requirement != "experimental" && row.Requirement != "planned"
		if row.Mandatory != mandatory {
			return fmt.Errorf("full-v1 row %s mandatory status drift", row.ScopeRowID)
		}
		if row.RowID != fullV1HashWithEmptyRowID(row) {
			return fmt.Errorf("full-v1 row %s identity mismatch", row.ScopeRowID)
		}
		for _, command := range row.Commands {
			if len(command.Argv) == 0 {
				return fmt.Errorf("full-v1 row %s has empty command", row.ScopeRowID)
			}
		}
	}
	if observed.RowsSHA256 != fullV1Hash(fullV1LedgerDomain+".rows", observed.Rows) {
		return errors.New("full-v1 row digest mismatch")
	}
	if observed.LedgerID != fullV1HashWithEmptyLedgerID(observed) {
		return errors.New("full-v1 ledger identity mismatch")
	}
	if !reflect.DeepEqual(observed, expected) {
		return errors.New("full-v1 ledger differs from the typed A0 projection")
	}
	if err := validateFullV1SuccessorTasks(root, observed.Rows); err != nil {
		return err
	}
	return validateFullV1SourceAnchors(root, observed.Rows)
}

func validateFullV1SuccessorTasks(root string, rows []fullV1FeatureLedgerRow) error {
	raw, err := os.ReadFile(filepath.Join(
		root, "docs", "contracts", "release", "v1-roadmap-task-graph.v33.json",
	))
	if err != nil {
		return err
	}
	var graph struct {
		Tasks []struct {
			ID string `json:"id"`
		} `json:"tasks"`
	}
	if err := json.Unmarshal(raw, &graph); err != nil {
		return err
	}
	known := map[string]bool{}
	for _, task := range graph.Tasks {
		known[task.ID] = true
	}
	for _, row := range rows {
		if !known[row.SuccessorTask] {
			return fmt.Errorf("full-v1 row %s has unknown successor", row.ScopeRowID)
		}
	}
	return nil
}

func validateFullV1SourceAnchors(root string, rows []fullV1FeatureLedgerRow) error {
	byPath := map[string]string{}
	for _, row := range rows {
		if _, ok := byPath[row.SourcePath]; ok {
			continue
		}
		raw, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(row.SourcePath)))
		if err != nil {
			return err
		}
		byPath[row.SourcePath] = string(raw)
	}
	for _, row := range rows {
		if !strings.Contains(byPath[row.SourcePath], row.SourceAnchor) {
			return fmt.Errorf("full-v1 row %s source anchor is absent", row.ScopeRowID)
		}
	}
	return nil
}

func assertFullV1ManifestBinding(t *testing.T, root string) {
	t.Helper()
	raw := readFullV1File(t, root, "docs/generated/manifest.json")
	var manifest struct {
		Features []FeatureInfo `json:"features"`
	}
	if err := json.Unmarshal(raw, &manifest); err != nil {
		t.Fatal(err)
	}
	seenLedger := false
	seenFullV1 := false
	for _, feature := range manifest.Features {
		switch feature.ID {
		case "compiler.full-v1-feature-ledger":
			seenLedger = feature.Status == FeatureStatusExperimental &&
				strings.Contains(
					feature.Scope,
					"docs/contracts/compiler/full-v1-feature-ledger.v1.json",
				) &&
				containsFullV1String(feature.Docs, "docs/spec/flow/v1_scope.md")
		case "language.full-v1-guarantees":
			seenFullV1 = feature.Status == FeatureStatusPlanned
		}
	}
	if !seenLedger || !seenFullV1 {
		t.Fatal("manifest does not preserve the open full-v1 ledger boundary")
	}
}

func assertFullV1CommandEnvironment(t *testing.T, command FullV1FeatureGateCommand) {
	t.Helper()
	references := map[string]bool{}
	for _, name := range command.EnvironmentRefs {
		if name == "" || references[name] {
			t.Fatalf("command %s has empty or duplicate environment ref", command.ID)
		}
		references[name] = true
	}
	joined := strings.Join(command.Argv, "\x00")
	for name := range references {
		if !strings.Contains(joined, "${"+name+"}") {
			t.Fatalf("command %s does not consume environment ref %s", command.ID, name)
		}
	}
	for _, argument := range command.Argv {
		if !strings.Contains(argument, "${") {
			continue
		}
		matched := false
		for name := range references {
			matched = matched || strings.Contains(argument, "${"+name+"}")
		}
		if !matched {
			t.Fatalf("command %s has undeclared environment placeholder", command.ID)
		}
	}
}

func fullV1SuccessorTask(rowID string) string {
	switch rowID {
	case "flow-syntax", "parser-diagnostics", "capsule-metadata", "formatter":
		return "V1-031"
	case "callable-level0", "callable-level1", "callable-level2",
		"generic-functions", "protocol-conformance", "core-type-contracts":
		return "V1-032"
	case "ownership-markers", "resource-lifetime", "actor-task-transfer",
		"lifetime-ssa", "safety-checks", "effects-capabilities",
		"privacy-consent-budget":
		return "V1-033"
	case "async-functions", "task-runtime", "actors-runtime", "runtime-abi":
		return "V1-034"
	case "native-actor-platform":
		return "V1-086"
	case "ui-metadata":
		return "V1-054"
	case "cli-commands", "json-reports":
		return "V1-090"
	case "lsp":
		return "V1-091"
	case "eco-local":
		return "V1-092"
	case "docs-manifest":
		return "V1-094"
	default:
		return ""
	}
}

func marshalFullV1Ledger(t *testing.T, value fullV1FeatureLedger) []byte {
	t.Helper()
	raw, err := json.Marshal(value)
	if err != nil {
		t.Fatal(err)
	}
	raw, err = strictjson.Canonicalize(raw)
	if err != nil {
		t.Fatal(err)
	}
	return raw
}

func cloneFullV1Ledger(t *testing.T, value fullV1FeatureLedger) fullV1FeatureLedger {
	t.Helper()
	raw := marshalFullV1Ledger(t, value)
	var clone fullV1FeatureLedger
	if err := strictjson.Decode(raw, &clone, strictjson.DefaultLimits()); err != nil {
		t.Fatal(err)
	}
	return clone
}

func rehashFullV1Ledger(t *testing.T, value *fullV1FeatureLedger) {
	t.Helper()
	for index := range value.Rows {
		value.Rows[index].RowID = ""
		value.Rows[index].RowID = fullV1Hash(fullV1RowDomain, value.Rows[index])
	}
	value.RowsSHA256 = fullV1Hash(fullV1LedgerDomain+".rows", value.Rows)
	value.LedgerID = ""
	value.LedgerID = fullV1Hash(fullV1LedgerDomain, *value)
}

func fullV1HashWithEmptyRowID(value fullV1FeatureLedgerRow) string {
	value.RowID = ""
	return fullV1Hash(fullV1RowDomain, value)
}

func fullV1HashWithEmptyLedgerID(value fullV1FeatureLedger) string {
	value.LedgerID = ""
	return fullV1Hash(fullV1LedgerDomain, value)
}

func fullV1Hash(domain string, value any) string {
	payload, err := json.Marshal(value)
	if err != nil {
		panic(err)
	}
	frame := make([]byte, 0, len(domain)+9+len(payload))
	frame = append(frame, domain...)
	frame = append(frame, 0)
	var width [8]byte
	binary.BigEndian.PutUint64(width[:], uint64(len(payload)))
	frame = append(frame, width[:]...)
	frame = append(frame, payload...)
	digest := sha256.Sum256(frame)
	return hex.EncodeToString(digest[:])
}

func fullV1BytesSHA256(raw []byte) string {
	digest := sha256.Sum256(raw)
	return hex.EncodeToString(digest[:])
}

func readFullV1File(t *testing.T, root, relative string) []byte {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(relative)))
	if err != nil {
		t.Fatal(err)
	}
	return raw
}

func containsFullV1String(values []string, want string) bool {
	for _, value := range values {
		if value == want {
			return true
		}
	}
	return false
}
