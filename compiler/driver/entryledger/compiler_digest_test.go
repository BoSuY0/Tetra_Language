package entryledger

import (
	"crypto/sha256"
	"encoding/hex"
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

func TestCompilerDigest(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("the running executable is exposed by procfs on Linux")
	}
	raw, err := os.ReadFile("/proc/self/exe")
	if err != nil {
		t.Fatal(err)
	}
	sum := sha256.Sum256(raw)
	got, err := CompilerDigest()
	if err != nil || got != hex.EncodeToString(sum[:]) {
		t.Fatalf("compiler digest = %q, error = %v", got, err)
	}
}

func TestDigestFileChangesWithBytes(t *testing.T) {
	path := filepath.Join(t.TempDir(), "compiler")
	var previous string
	for _, value := range []string{"backend before", "backend after"} {
		if err := os.WriteFile(path, []byte(value), 0o600); err != nil {
			t.Fatal(err)
		}
		digest, err := digestFile(path)
		if err != nil || digest == previous {
			t.Fatalf("digest for %q = %q, error = %v", value, digest, err)
		}
		previous = digest
	}
}
