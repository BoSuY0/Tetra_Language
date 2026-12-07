package reportverify

import (
	"strings"
	"testing"
)

func TestSchemaValidatesExactNumbersAndRejectsDuplicateKeys(t *testing.T) {
	s, err := compileSchema([]byte(`{
  "type": "object",
  "properties": {"answer": {"const": 9007199254740993}},
  "required": ["answer"],
  "additionalProperties": false
}`))
	if err != nil {
		t.Fatal(err)
	}
	if err := validateInstance(s, []byte(`{"answer":9007199254740993}`), "json"); err != nil {
		t.Fatal(err)
	}
	if err := validateInstance(s, []byte(`{"answer":9007199254740992}`), "json"); err == nil {
		t.Fatal("schema accepted a nearby but unequal integer")
	}
	err = validateInstance(s, []byte(`{"answer":0,"answer":9007199254740993}`), "json")
	if err == nil || !strings.Contains(err.Error(), "duplicate") {
		t.Fatalf("duplicate key was not rejected: %v", err)
	}
}

func TestSchemaCannotLoadAnExternalReference(t *testing.T) {
	for _, ref := range []string{"file:///etc/passwd", "https://untrusted.invalid/schema"} {
		raw := []byte(`{"$ref":"` + ref + `"}`)
		if _, err := compileSchema(raw); err == nil {
			t.Fatalf("external reference was not rejected: %s", ref)
		}
	}
}
