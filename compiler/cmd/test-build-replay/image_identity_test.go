package main

import (
	"os"
	"path/filepath"
	"testing"
)

func TestValidationImageIdentityTracksSealedInputs(t *testing.T) {
	root := t.TempDir()
	for _, dir := range []string{"scripts/ci", ".cache", "source"} {
		if err := os.MkdirAll(filepath.Join(root, dir), 0o700); err != nil {
			t.Fatal(err)
		}
	}
	manifest := `{"schema":"tetra.verify.slot-manifest.v1","scratch":[".cache"],` +
		`"writable_input_exceptions":[".cache/.ignore"]}` + "\n"
	files := map[string]string{"scripts/ci/verify-slot-manifest.json": manifest,
		"source/main": "first\n", ".cache/.ignore": "initial\n", ".cache/other": "scratch"}
	for name, value := range files {
		if err := os.WriteFile(filepath.Join(root, name), []byte(value), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	first, err := fullImageIdentity(root)
	if err != nil {
		t.Fatal(err)
	}
	const coreID = "sha256:af3b894c0c1df86ea7db0fbc17e6fd090b6e59fb7d8deca9bb2e77b23cf9aba5"
	if first != coreID {
		t.Fatalf("identity = %q, slot.Hash-based identity = %q", first, coreID)
	}
	for _, test := range []struct {
		name      string
		path      string
		changesID bool
	}{
		{"scratch", ".cache/other", false},
		{"exception", ".cache/.ignore", true},
		{"sealed file", "source/main", true},
	} {
		t.Run(test.name, func(t *testing.T) {
			path := filepath.Join(root, test.path)
			original, err := os.ReadFile(path)
			if err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(path, []byte("changed"), 0o600); err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() { _ = os.WriteFile(path, original, 0o600) })
			got, err := fullImageIdentity(root)
			if err != nil || (got != first) != test.changesID {
				t.Fatalf("image identity = %q, original = %q, error = %v", got, first, err)
			}
		})
	}
	if err := verifyImageIdentity(root, first); err == nil {
		t.Fatal("a writable image was accepted")
	}
}
