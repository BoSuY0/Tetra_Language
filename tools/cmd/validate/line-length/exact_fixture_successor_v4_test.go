package main

import (
	"encoding/json"
	"reflect"
	"strings"
	"testing"
)

func TestExactFixtureV4KeepsV3AsExactPredecessor(t *testing.T) {
	checkExactFixturePredecessor(t, exactFixtureV3PredecessorPath,
		exactFixtureV3PredecessorSHA256, exactFixtureV3SchemaPath, exactFixtureV3SchemaSHA256)
}

func TestExactFixtureV4PreservesEveryAuthorizedLine(t *testing.T) {
	var previous, current exactFixtureInstance
	for _, input := range []struct {
		path   string
		result *exactFixtureInstance
	}{
		{exactFixtureV3PredecessorPath, &previous},
		{exactFixtureV4PredecessorPath, &current},
	} {
		if err := json.Unmarshal(readRepositoryFile(t, input.path), input.result); err != nil {
			t.Fatal(err)
		}
	}
	if current.ContractVersion != 4 || len(current.Fixtures) != len(previous.Fixtures) {
		t.Fatal("successor version or row count changed")
	}
	changed := map[string]bool{}
	for index, row := range current.Fixtures {
		old := previous.Fixtures[index]
		if row.FileSHA256 != old.FileSHA256 {
			changed[strings.Join(row.PathComponents, "/")] = true
		}
		row.FileSHA256, old.FileSHA256 = "", ""
		if !reflect.DeepEqual(row, old) {
			t.Fatalf("authorized line %d changed", index)
		}
	}
	want := map[string]bool{
		"cli/cmd/tetra/tetra_suite_test.go":           true,
		"compiler/compiler_suite_test.go":             true,
		"compiler/internal/lower/lower_suite_test.go": true,
	}
	if !reflect.DeepEqual(changed, want) {
		t.Fatalf("changed file bindings = %v", changed)
	}
	var schema struct {
		Properties struct {
			SchemaBinding struct {
				Properties struct {
					PathComponents struct {
						Const []string `json:"const"`
					} `json:"path_components"`
				} `json:"properties"`
			} `json:"schema_binding"`
		} `json:"properties"`
	}
	if err := json.Unmarshal(readRepositoryFile(t, exactFixtureV4SchemaPath), &schema); err != nil {
		t.Fatal(err)
	}
	boundPath := strings.Join(schema.Properties.SchemaBinding.Properties.PathComponents.Const, "/")
	if boundPath != exactFixtureV4SchemaPath {
		t.Fatalf("schema requires %q instead of its current path", boundPath)
	}
}

func TestExactFixtureV5RebindsOnlyMovedTestLines(t *testing.T) {
	checkExactFixturePredecessor(t, exactFixtureV4PredecessorPath,
		exactFixtureV4PredecessorSHA256, exactFixtureV4SchemaPath, exactFixtureV4SchemaSHA256)
	var previous, current exactFixtureInstance
	previousRaw := readRepositoryFile(t, exactFixtureV4PredecessorPath)
	if err := json.Unmarshal(previousRaw, &previous); err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(readRepositoryFile(t, exactFixtureInstancePath), &current); err != nil {
		t.Fatal(err)
	}
	if current.ContractVersion != 5 || len(current.Fixtures) != len(previous.Fixtures) {
		t.Fatal("successor version or row count changed")
	}
	for index, row := range current.Fixtures {
		old := previous.Fixtures[index]
		switch strings.Join(old.PathComponents, "/") {
		case "cli/cmd/tetra/tetra_suite_test.go",
			"compiler/compiler_suite_test.go",
			"compiler/internal/lower/lower_suite_test.go":
			// These files can be rebound. The exact line text and test selector must stay fixed.
			row.FileSHA256, row.LineNumber = old.FileSHA256, old.LineNumber
		}
		if !reflect.DeepEqual(row, old) {
			t.Fatalf("fixture %d binds to a different line", index)
		}
	}
}
