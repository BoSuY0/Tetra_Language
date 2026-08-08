package fontpackgen

import (
	"bytes"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func TestGenerateBuiltinFontHeaderIsPinnedAndDeterministic(t *testing.T) {
	_, file, _, ok := runtime.Caller(0)
	if !ok {
		t.Fatal("resolve fontpackgen test path")
	}
	repoRoot := filepath.Clean(filepath.Join(filepath.Dir(file), "..", "..", "..", ".."))
	first := filepath.Join(t.TempDir(), "fonts-first.h")
	second := filepath.Join(t.TempDir(), "fonts-second.h")
	if err := Generate(repoRoot, first); err != nil {
		t.Fatalf("generate first header: %v", err)
	}
	if err := Generate(repoRoot, second); err != nil {
		t.Fatalf("generate second header: %v", err)
	}
	firstRaw, err := os.ReadFile(first)
	if err != nil {
		t.Fatal(err)
	}
	secondRaw, err := os.ReadFile(second)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(firstRaw, secondRaw) {
		t.Fatal("builtin font header is not deterministic")
	}
	text := string(firstRaw)
	for _, want := range []string{
		"pack=1 name=common-latin-cyrillic",
		"sha256=fbc0a971e182ee7b0135d1087d48935b175b7a7245c837ac80d9cbf46456fa1f bytes=383668",
		"pack=4 name=arabic",
		"sha256=16034e8459e23bf64de34b49f9ec3065e66b97eaa05f561d47f4bb3eb05c808b bytes=214888",
		"pack=6 name=emoji-ui",
		"sha256=6992103a8fb346f706c43e1d033b286d785fc2c19a2cef668c77847138328a1a bytes=883008",
	} {
		if !strings.Contains(text, want) {
			t.Fatalf("generated header missing %q", want)
		}
	}
}
