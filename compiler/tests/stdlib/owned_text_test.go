package stdlib_test

import (
	"runtime"
	"strings"
	"testing"
)

func TestNativeTextArgumentsAndFlags(t *testing.T) {
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("the fixture uses native owned String collections and Linux argv")
	}
	path := buildOwnedIOFixture(t, "owned_text.tetra")
	run(t, path, 0, "", "--mode=", "-abvalue", "--limit", "-11", "--missing", "--",
		"--literal", "🦊", "", strings.Repeat("x", 8192))
	run(t, path, 77, "", "\xff")
}
