package release_v10

import (
	"encoding/json"
	"regexp"
	"testing"
)

func TestRoadmapSchemaValidationPreservesPatternChecks(t *testing.T) {
	const schemaID = "https://tetra.invalid/schema/pattern-fixture"
	const invalidPattern = "("
	_, compileErr := regexp.Compile(invalidPattern)
	if compileErr == nil {
		t.Fatal("expected Go to reject the fixture pattern")
	}
	store := &roadmapSchemaStore{
		byID: map[string]map[string]any{
			schemaID: {
				"$defs": map[string]any{
					"letters": map[string]any{"pattern": "(?i)^[a-z]+$"},
					"digits":  map[string]any{"pattern": "^[0-9]+$"},
					"invalid": map[string]any{
						"minLength": json.Number("2"),
						"pattern":   invalidPattern,
					},
				},
			},
		},
	}
	for _, tc := range []struct {
		name    string
		last    string
		values  []any
		wantErr string
	}{
		{"distinct patterns and values", "letters", []any{"ABC", "123", "def"}, ""},
		{"known pattern rejects a later value", "letters", []any{"ABC", "123", "456"},
			"$instance/2: string does not match pattern"},
		{"second pattern rejects the first value", "letters", []any{"ABC", "ABC", "def"},
			"$instance/1: string does not match pattern"},
		{"length checked before invalid pattern", "invalid", []any{"ABC", "123", "x"},
			"$instance/2: string shorter than minLength"},
		{"invalid pattern", "invalid", []any{"ABC", "123", "xy"},
			"$instance/2: invalid schema pattern: " + compileErr.Error()},
	} {
		t.Run(tc.name, func(t *testing.T) {
			schema := map[string]any{
				"prefixItems": []any{
					map[string]any{"$ref": "#/$defs/letters"},
					map[string]any{"$ref": "#/$defs/digits"},
					map[string]any{"$ref": "#/$defs/" + tc.last},
				},
			}
			err := store.validate(schemaID, schema, tc.values, "$instance")
			got := ""
			if err != nil {
				got = err.Error()
			}
			if got != tc.wantErr {
				t.Fatalf("validation error = %q, want %q", got, tc.wantErr)
			}
		})
	}
}
