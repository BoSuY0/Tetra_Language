package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func exactFixtureRepoRoot(t *testing.T) string {
	t.Helper()
	root, err := filepath.Abs("../../../..")
	if err != nil {
		t.Fatalf("resolve repository root: %v", err)
	}
	return root
}

func TestExactFixtureAuthorityLoadsClosedCurrentRegistry(t *testing.T) {
	root := exactFixtureRepoRoot(t)
	authority, err := loadExactFixtureAuthority(root)
	if err != nil {
		t.Fatalf("load exact fixture authority: %v", err)
	}
	if got := authority.Count(); got != 95 {
		t.Fatalf("fixture count = %d, want 95", got)
	}
	for reason, want := range map[string]int{
		"AUTHORITY_DIGEST_SELECTOR":    1,
		"AUTHORITY_PROJECTION_ABI":     20,
		"GO_TEST_SELECTOR":             40,
		"TETRA_MODULE_DECLARATION_ABI": 33,
		"LEXER_LONG_TOKEN_FIXTURE":     1,
	} {
		if got := authority.ReasonCount(reason); got != want {
			t.Fatalf("reason %s count = %d, want %d", reason, got, want)
		}
	}
	if err := authority.VerifyRepository(root); err != nil {
		t.Fatalf("verify repository fixtures: %v", err)
	}
}

func TestExactFixtureAuthorityAllowsOnlyBoundViolation(t *testing.T) {
	root := exactFixtureRepoRoot(t)
	authority, err := loadExactFixtureAuthority(root)
	if err != nil {
		t.Fatal(err)
	}
	row := authority.Rows()[0]
	source, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(row.Path)))
	if err != nil {
		t.Fatal(err)
	}
	line := strings.Split(string(source), "\n")[row.LineNumber-1]
	violation := lineViolation{
		Path: row.Path, Line: row.LineNumber, Length: row.VisibleCodePoints,
		Max: 100, LineHash: hashLine(line),
	}
	if !authority.Allows(violation, row.FileSHA256) {
		t.Fatal("exact bound violation was rejected")
	}
	for _, mutation := range []lineViolation{
		{Path: row.Path + "x", Line: row.LineNumber, Length: row.VisibleCodePoints,
			Max: 100, LineHash: hashLine(line)},
		{Path: row.Path, Line: row.LineNumber + 1, Length: row.VisibleCodePoints,
			Max: 100, LineHash: hashLine(line)},
		{Path: row.Path, Line: row.LineNumber, Length: row.VisibleCodePoints + 1,
			Max: 100, LineHash: hashLine(line)},
		{Path: row.Path, Line: row.LineNumber, Length: row.VisibleCodePoints,
			Max: 100, LineHash: strings.Repeat("0", 64)},
	} {
		if authority.Allows(mutation, row.FileSHA256) {
			t.Fatalf("mutation received authority: %+v", mutation)
		}
	}
	if authority.Allows(violation, strings.Repeat("0", 64)) {
		t.Fatal("whole-file digest mutation received authority")
	}
}

func TestExactFixtureAuthorityMetadataDecodeNeedsNoSourceRetention(t *testing.T) {
	root := exactFixtureRepoRoot(t)
	schemaRaw, err := os.ReadFile(filepath.Join(root, exactFixtureSchemaPath))
	if err != nil {
		t.Fatal(err)
	}
	instanceRaw, err := os.ReadFile(filepath.Join(root, exactFixtureInstancePath))
	if err != nil {
		t.Fatal(err)
	}
	metadata, err := decodeExactFixtureAuthorityMetadata(
		schemaRaw,
		instanceRaw,
	)
	if err != nil || metadata.Count() != 95 {
		t.Fatalf("decode retained metadata: count=%d err=%v", metadata.Count(), err)
	}
	wrongSchema := append([]byte{}, schemaRaw...)
	wrongSchema[0] ^= 1
	if _, err := decodeExactFixtureAuthorityMetadata(
		wrongSchema,
		instanceRaw,
	); err == nil {
		t.Fatal("substituted schema metadata was accepted")
	}
	wrongInstance := append([]byte{}, instanceRaw...)
	wrongInstance[len(wrongInstance)-1] ^= 1
	if _, err := decodeExactFixtureAuthorityMetadata(
		schemaRaw,
		wrongInstance,
	); err == nil {
		t.Fatal("substituted instance metadata was accepted")
	}
}

func TestExactFixtureAuthorityFiltersOnlyCompleteDigestBoundSnapshot(t *testing.T) {
	root := exactFixtureRepoRoot(t)
	authority, err := loadExactFixtureAuthority(root)
	if err != nil {
		t.Fatal(err)
	}
	rows := authority.Rows()
	violations := make([]lineViolation, 0, len(rows))
	fileDigests := make(map[string]string)
	for _, row := range rows {
		violations = append(violations, lineViolation{
			Path: row.Path, Line: row.LineNumber,
			Length: row.VisibleCodePoints, Max: 100,
			LineHash: "sha256:" + row.LineSHA256,
		})
		fileDigests[row.Path] = row.FileSHA256
	}
	remaining, err := authority.FilterSnapshot(violations, fileDigests, []string{"."})
	if err != nil || len(remaining) != 0 {
		t.Fatalf("filter exact snapshot: remaining=%d err=%v", len(remaining), err)
	}
	withUnregistered := append(append([]lineViolation{}, violations...), lineViolation{
		Path: "compiler/unregistered_test.go", Line: 1, Length: 101, Max: 100,
		LineHash: "sha256:" + strings.Repeat("1", 64),
	})
	remaining, err = authority.FilterSnapshot(
		withUnregistered,
		fileDigests,
		[]string{"."},
	)
	if err != nil || len(remaining) != 1 ||
		remaining[0].Path != "compiler/unregistered_test.go" {
		t.Fatalf("unregistered violation was not retained: %#v err=%v", remaining, err)
	}
	if _, err := authority.FilterSnapshot(
		violations[:len(violations)-1],
		fileDigests,
		[]string{"."},
	); err == nil {
		t.Fatal("incomplete fixture consumption was accepted")
	}
	duplicate := append(append([]lineViolation{}, violations...), violations[0])
	if _, err := authority.FilterSnapshot(duplicate, fileDigests, []string{"."}); err == nil {
		t.Fatal("duplicate fixture consumption was accepted")
	}
	mutated := append([]lineViolation{}, violations...)
	mutated[0].LineHash = "sha256:" + strings.Repeat("0", 64)
	if _, err := authority.FilterSnapshot(mutated, fileDigests, []string{"."}); err == nil {
		t.Fatal("line-hash substitution was accepted")
	}
	mutated = append([]lineViolation{}, violations...)
	mutated[0].Length++
	if _, err := authority.FilterSnapshot(mutated, fileDigests, []string{"."}); err == nil {
		t.Fatal("line-length substitution was accepted")
	}
	wrongDigests := make(map[string]string, len(fileDigests))
	for path, digest := range fileDigests {
		wrongDigests[path] = digest
	}
	wrongDigests[rows[0].Path] = strings.Repeat("0", 64)
	if _, err := authority.FilterSnapshot(violations, wrongDigests, []string{"."}); err == nil {
		t.Fatal("whole-file digest substitution was accepted")
	}
	for index := range violations {
		mutated = append([]lineViolation{}, violations...)
		mutated[index].LineHash = "sha256:" + strings.Repeat("0", 64)
		if _, err := authority.FilterSnapshot(
			mutated,
			fileDigests,
			[]string{"."},
		); err == nil {
			t.Fatalf("row %d line-hash mutation was accepted", index)
		}
	}
	remaining, err = authority.FilterSnapshot(
		[]lineViolation{{
			Path: "docs/user/unregistered.md", Line: 1, Length: 101, Max: 100,
			LineHash: "sha256:" + strings.Repeat("2", 64),
		}},
		map[string]string{"docs/user/unregistered.md": strings.Repeat("3", 64)},
		[]string{"docs/user"},
	)
	if err != nil || len(remaining) != 1 {
		t.Fatalf("partial-root filtering changed unregistered verdict: %#v %v", remaining, err)
	}
}

func TestExactFixtureAuthorityRejectsMutations(t *testing.T) {
	root := exactFixtureRepoRoot(t)
	raw, err := os.ReadFile(filepath.Join(root, exactFixtureInstancePath))
	if err != nil {
		t.Fatal(err)
	}
	var base map[string]any
	if err := json.Unmarshal(raw, &base); err != nil {
		t.Fatal(err)
	}
	tests := []struct {
		name string
		edit func(map[string]any)
	}{
		{"wildcard path", func(value map[string]any) {
			value["fixtures"].([]any)[0].(map[string]any)["path_components"] =
				[]any{"compiler", "*"}
		}},
		{"path substitution", func(value map[string]any) {
			rows := value["fixtures"].([]any)
			rows[0].(map[string]any)["path_components"] =
				rows[11].(map[string]any)["path_components"]
		}},
		{"line substitution", func(value map[string]any) {
			row := value["fixtures"].([]any)[0].(map[string]any)
			row["line_number_u64"] = row["line_number_u64"].(float64) + 1
		}},
		{"length substitution", func(value map[string]any) {
			row := value["fixtures"].([]any)[0].(map[string]any)
			row["visible_code_points_u64"] =
				row["visible_code_points_u64"].(float64) + 1
		}},
		{"line hash substitution", func(value map[string]any) {
			value["fixtures"].([]any)[0].(map[string]any)["line_sha256"] =
				strings.Repeat("0", 64)
		}},
		{"file digest substitution", func(value map[string]any) {
			value["fixtures"].([]any)[0].(map[string]any)["file_sha256"] =
				strings.Repeat("0", 64)
		}},
		{"consumer substitution", func(value map[string]any) {
			row := value["fixtures"].([]any)[0].(map[string]any)
			consumers := row["verification_consumers"].([]any)
			consumer := consumers[0].(map[string]any)
			consumer["package_components"] = []any{"compiler"}
		}},
		{"duplicate row", func(value map[string]any) {
			rows := value["fixtures"].([]any)
			value["fixtures"] = append(rows, rows[0])
			value["fixture_count_u64"] = float64(len(rows) + 1)
		}},
		{"unknown reason", func(value map[string]any) {
			value["fixtures"].([]any)[0].(map[string]any)["reason"] = "OTHER"
		}},
		{"wrong hash", func(value map[string]any) {
			value["fixtures"].([]any)[0].(map[string]any)["line_sha256_lf"] =
				strings.Repeat("0", 64)
		}},
		{"too many rows", func(value map[string]any) {
			rows := value["fixtures"].([]any)
			for len(rows) < 97 {
				copyRow := map[string]any{}
				for key, current := range rows[0].(map[string]any) {
					copyRow[key] = current
				}
				copyRow["line_number_u64"] = float64(len(rows) + 1)
				rows = append(rows, copyRow)
			}
			value["fixtures"] = rows
			value["fixture_count_u64"] = float64(len(rows))
		}},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			var value map[string]any
			if err := json.Unmarshal(raw, &value); err != nil {
				t.Fatal(err)
			}
			test.edit(value)
			mutated, err := json.Marshal(value)
			if err != nil {
				t.Fatal(err)
			}
			if _, err := decodeExactFixtureAuthority(root, mutated); err == nil {
				t.Fatal("mutation was accepted")
			}
		})
	}
}

func TestExactFixtureAuthorityRejectsNonCanonicalJSON(t *testing.T) {
	root := exactFixtureRepoRoot(t)
	raw, err := os.ReadFile(filepath.Join(root, exactFixtureInstancePath))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := decodeExactFixtureAuthority(root, append(raw, '\n')); err == nil {
		t.Fatal("noncanonical trailing newline was accepted")
	}
}

func TestExactFixtureAuthorityRejectsDuplicateJSONKey(t *testing.T) {
	root := exactFixtureRepoRoot(t)
	raw, err := os.ReadFile(filepath.Join(root, exactFixtureInstancePath))
	if err != nil {
		t.Fatal(err)
	}
	field := `"schema":"` + exactFixtureSchemaID + `",`
	mutated := strings.Replace(string(raw), field, field+`"schema":"x",`, 1)
	if mutated == string(raw) {
		t.Fatal("duplicate-key mutation did not change the fixture")
	}
	if _, err := decodeExactFixtureAuthority(root, []byte(mutated)); err == nil {
		t.Fatal("duplicate JSON key was accepted")
	}
}
