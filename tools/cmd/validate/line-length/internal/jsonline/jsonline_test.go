package jsonline

import "testing"

func TestClassifyDocument(t *testing.T) {
	tests := []struct {
		name          string
		raw           string
		rel           string
		wantValid     bool
		wantCanonical bool
	}{
		{
			name:          "canonical",
			raw:           `{"a":"value"}`,
			rel:           "fixture.json",
			wantValid:     true,
			wantCanonical: true,
		},
		{
			name:      "valid formatted",
			raw:       "{\n  \"a\": \"value\"\n}\n",
			rel:       "fixture.json",
			wantValid: true,
		},
		{name: "malformed", raw: `{"a":`, rel: "fixture.json"},
		{name: "wrong extension", raw: `{"a":"value"}`, rel: "fixture.md"},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			valid, canonical := ClassifyDocument([]byte(test.raw), test.rel)
			if valid != test.wantValid || canonical != test.wantCanonical {
				t.Fatalf(
					"ClassifyDocument() = (%t, %t), want (%t, %t)",
					valid,
					canonical,
					test.wantValid,
					test.wantCanonical,
				)
			}
		})
	}
}
