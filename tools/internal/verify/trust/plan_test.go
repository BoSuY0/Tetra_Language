//go:build linux

package trust

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"syscall"
	"testing"
)

func TestPlanReportsChangedInputsAndUnverifiedFixedPoint(t *testing.T) {
	root := t.TempDir()
	inputPath := filepath.Join(root, "input.txt")
	if err := os.WriteFile(inputPath, []byte("before"), 0o600); err != nil {
		t.Fatal(err)
	}
	v2Path := filepath.Join(root, "v2-input.txt")
	if err := os.WriteFile(v2Path, []byte("before"), 0o600); err != nil {
		t.Fatal(err)
	}
	digest := sha256.Sum256([]byte("before"))
	value := "sha256:" + hex.EncodeToString(digest[:])
	writeInventory(t, root, v1Inventory, inventory{
		Schema: "tetra.runtime-object-trust-manifest.inventory.v1",
		Inputs: []input{{Path: "input.txt", Class: "Existing", SHA256: value}},
	})
	writeInventory(t, root, v2Inventory, inventory{
		Schema: "tetra.runtime-object-trust-manifest.standalone-static.v2",
		Inputs: []input{
			{Path: "repo/input.txt", Class: "Repository", Kind: 1, Bytes: 6, SHA256: value},
			{Path: "repo/projection-a", Class: "Repository", Kind: 14, SHA256: value},
			{Path: "repo/projection-b", Class: "Repository", Kind: 14, SHA256: value},
			{Path: "repo/v2-input.txt", Class: "Repository", Kind: 1, Bytes: 6, SHA256: value},
		},
	})
	lock := filepath.Join(root, "trust.lock")
	f, err := os.OpenFile(lock, os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	if err := syscall.Flock(int(f.Fd()), syscall.LOCK_EX); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(inputPath, []byte("after"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(v2Path, []byte("update"), 0o600); err != nil {
		t.Fatal(err)
	}
	plan, err := Inspect(root, lock)
	if err != nil || !slices.Equal(plan.ChangedInputs, []string{"input.txt", "v2-input.txt"}) ||
		!slices.Equal(plan.AffectedOutputs, outputs) || len(plan.Unverified) != 3 ||
		!strings.Contains(plan.Lock, "held") || !strings.Contains(plan.FixedPoint, "not checked") {
		t.Fatalf("plan = %+v, %v", plan, err)
	}
	got, err := os.ReadFile(inputPath)
	if err != nil || string(got) != "after" {
		t.Fatalf("plan changed input: %q, %v", got, err)
	}
}

func TestPlanRejectsUnsafeInventoryPath(t *testing.T) {
	_, err := matches(
		t.TempDir(), "../outside", "sha256:"+strings.Repeat("0", 64), false, 0, false, nil,
	)
	if err == nil || err.Error() != `unsafe trust input "../outside"` {
		t.Fatalf("unsafe input error = %v", err)
	}
}

func writeInventory(t testing.TB, root, path string, value inventory) {
	t.Helper()
	path = filepath.Join(root, path)
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}
	raw, err := json.Marshal(value)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, raw, 0o600); err != nil {
		t.Fatal(err)
	}
}
