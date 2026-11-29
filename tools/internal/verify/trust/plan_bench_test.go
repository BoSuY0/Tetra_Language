//go:build linux

package trust

import (
	"crypto/sha256"
	"fmt"
	"os"
	"path/filepath"
	"testing"
)

func BenchmarkInspect(b *testing.B) {
	root := b.TempDir()
	lock := filepath.Join(root, "trust-plan.lock")
	writeBenchmarkInventories(b, root)
	// Warm the file cache and check that both inventories describe this fixture.
	plan, err := Inspect(root, lock)
	if err != nil || len(plan.ChangedInputs) != 0 ||
		len(plan.PossiblyAffectedOutputs) != len(outputs) {
		b.Fatalf("plan = %+v, %v", plan, err)
	}
	b.ReportAllocs()
	for b.Loop() {
		if _, err := Inspect(root, lock); err != nil {
			b.Fatal(err)
		}
	}
}

func writeBenchmarkInventories(b *testing.B, root string) {
	b.Helper()
	v1 := inventory{Schema: "tetra.runtime-object-trust-manifest.inventory.v1"}
	v2 := inventory{Schema: "tetra.runtime-object-trust-manifest.standalone-static.v2"}
	// Approximate the path counts, overlap, and total bytes of the trust inventories.
	const shared, v1Only, v2Only, module = 728, 3, 530, 529
	large := make([]byte, 76_000)
	for i := range large {
		large[i] = byte(i)
	}
	small := large[:15_000]
	smallDigest := fmt.Sprintf("sha256:%x", sha256.Sum256(small))
	largeDigest := fmt.Sprintf("sha256:%x", sha256.Sum256(large))
	for i := range module {
		v2.Inputs = append(v2.Inputs, input{Path: fmt.Sprintf("module/input-%04d", i),
			Class: "Module", SHA256: smallDigest})
	}
	for i := range shared + v1Only + v2Only {
		data, digest := small, smallDigest
		if i >= shared+v1Only {
			data, digest = large, largeDigest
		}
		path := fmt.Sprintf("fixture/source/group-%02d/input-%04d.go", i/100, i)
		fullPath := filepath.Join(root, path)
		if i%100 == 0 {
			if err := os.MkdirAll(filepath.Dir(fullPath), 0o700); err != nil {
				b.Fatal(err)
			}
		}
		if err := os.WriteFile(fullPath, data, 0o600); err != nil {
			b.Fatal(err)
		}
		if i < shared+v1Only {
			v1.Inputs = append(v1.Inputs, input{Path: path, Class: "Existing", SHA256: digest})
		}
		if i < shared || i >= shared+v1Only {
			v2.Inputs = append(v2.Inputs, input{Path: "repo/" + path, Class: "Repository",
				Kind: 1, Bytes: uint64(len(data)), SHA256: digest})
		}
	}
	for _, path := range []string{"repo/projection-a", "repo/projection-b"} {
		v2.Inputs = append(v2.Inputs, input{
			Path: path, Class: "Repository", Kind: 14, SHA256: smallDigest,
		})
	}
	writeInventory(b, root, v1Inventory, v1)
	writeInventory(b, root, v2Inventory, v2)
}
