package compiler

import (
	"bytes"
	"strings"
	"testing"
)

func TestActorGenericOwnerFormatPreservesArguments(t *testing.T) {
	source := []byte(`
func make() -> ReceiveResult<Int>:
    return ReceiveResult<Int>.received(42)
func inspect(value: ReceiveResult<Int>) -> Int:
    match value:
        case ReceiveResult<Int>.received(message):
            return message
        case ReceiveResult<Int>.canceled:
            return 0
    return 1
`)
	formatted, err := FormatSource(source, "generic-owner.tetra")
	if err != nil {
		t.Fatal(err)
	}
	for _, expected := range []string{
		"ReceiveResult<Int>.received(42)",
		"case ReceiveResult<Int>.received(message):",
		"case ReceiveResult<Int>.canceled:",
	} {
		if !strings.Contains(string(formatted), expected) {
			t.Fatalf("formatter erased owner arguments %s:\n%s", expected, formatted)
		}
	}
	again, err := FormatSource(formatted, "generic-owner.tetra")
	if err != nil || !bytes.Equal(formatted, again) {
		t.Fatalf("generic owner formatting is not idempotent: %v", err)
	}
}
