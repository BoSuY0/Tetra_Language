package compiler

import (
	"crypto/sha256"
	"testing"

	"tetra_language/compiler/internal/frontend"
)

func TestSourceCacheHashV1ExcludesIntegerSpellingAndBase(t *testing.T) {
	t.Parallel()
	sources := [][]byte{
		[]byte("func main() -> Int:\n    return 00042\n"),
		[]byte("func main() -> Int:\n    return 0x02A\n"),
		[]byte("func main() -> Int:\n    return 0b00101010\n"),
	}
	var want [32]byte
	for index, source := range sources {
		file, err := frontend.ParseFile(source, "cache.tetra")
		if err != nil {
			t.Fatal(err)
		}
		got, err := sourceCacheHashV1(file)
		if err != nil {
			t.Fatal(err)
		}
		if got == sha256.Sum256(source) {
			t.Fatal("cache identity still hashes raw literal spelling")
		}
		if index == 0 {
			want = got
			continue
		}
		if got != want {
			t.Fatalf("source %q cache hash = %x, want %x", source, got, want)
		}
	}
}
