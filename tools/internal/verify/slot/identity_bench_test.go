package slot

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"math/rand"
	"os"
	"path/filepath"
	"testing"
)

func BenchmarkHashPaths(b *testing.B) {
	const smallFiles, largeFiles = 512, 8
	const smallSize, largeSize = 4 << 10, 512 << 10
	root := b.TempDir()
	random := rand.New(rand.NewSource(1))
	paths := make([]string, 0, smallFiles+largeFiles)
	serial := sha256.New()
	var bytes int64
	for n := 0; n < smallFiles+largeFiles; n++ {
		name := fmt.Sprintf("file-%03d", n)
		size := smallSize
		if n%((smallFiles+largeFiles)/largeFiles) == 0 {
			size = largeSize
		}
		data := make([]byte, size)
		_, _ = random.Read(data)
		path := filepath.Join(root, name)
		if err := os.WriteFile(path, data, 0o600); err != nil {
			b.Fatal(err)
		}
		info, err := os.Lstat(path)
		if err != nil {
			b.Fatal(err)
		}
		paths = append(paths, name)
		bytes += int64(len(data))
		fmt.Fprintf(serial, "%d:%s:%d:", len(name), name, info.Mode())
		sum := sha256.Sum256(data)
		_, _ = serial.Write(sum[:])
	}
	want := "sha256:" + hex.EncodeToString(serial.Sum(nil))
	ctx := context.Background()
	b.SetBytes(bytes)
	b.ReportAllocs()
	var got string
	for b.Loop() {
		var err error
		got, err = hashPaths(ctx, root, paths, false)
		if err != nil {
			b.Fatal(err)
		}
	}
	if got != want {
		b.Fatalf("parallel hash = %s, want %s", got, want)
	}
	b.ReportMetric(float64(len(paths)), "files/op")
}
