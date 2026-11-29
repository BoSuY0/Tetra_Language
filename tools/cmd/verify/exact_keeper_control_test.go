//go:build linux

package main

import (
	"os"
	"path/filepath"
	"testing"
)

const unresolvedKeeperProfile = `{"schema":"tetra.verify.exact-cold.v1","unresolved":["fixture"]}`

func keeperPolicyFixture(t *testing.T) (string, string, string) {
	t.Helper()
	root := t.TempDir()
	scratch := filepath.Join(root, ".cache", "verify-exact-keeper-control-fixture")
	if err := os.MkdirAll(scratch, 0o700); err != nil {
		t.Fatal(err)
	}
	policy := filepath.Join(scratch, "keeper-control-policy.json")
	if err := os.WriteFile(policy, []byte("{}"), 0o600); err != nil {
		t.Fatal(err)
	}
	return root, scratch, policy
}

func TestKeeperControlPolicyStaysSeparateFromProduction(t *testing.T) {
	root, scratch, _ := keeperPolicyFixture(t)
	profile := []byte(unresolvedKeeperProfile)
	for _, mode := range []string{keeperControlMode, keeperControlLate} {
		if got, err := readKeeperControlPolicy(root, scratch, mode, profile); err != nil ||
			string(got) != "{}" {
			t.Fatalf("test policy was not accepted: %q, %v", got, err)
		}
	}
	if _, err := readKeeperControlPolicy(root, scratch, "other", profile); err == nil {
		t.Fatal("accepted an unknown control mode")
	}
	resolved := []byte(`{"schema":"tetra.verify.exact-cold.v1","unresolved":[]}`)
	if _, err := readKeeperControlPolicy(root, scratch, keeperControlMode, resolved); err == nil {
		t.Fatal("accepted a resolved production profile")
	}
	production := filepath.Join(root, "scripts", "ci", "test-exact-admission.json")
	if err := os.MkdirAll(filepath.Dir(production), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("unavailable.json", production); err != nil {
		t.Fatal(err)
	}
	if _, err := readKeeperControlPolicy(root, scratch, keeperControlMode, profile); err == nil {
		t.Fatal("accepted a production admission policy path")
	}
}

func TestKeeperControlPolicyRejectsUnownedPathsAndNonregularInput(t *testing.T) {
	root, scratch, path := keeperPolicyFixture(t)
	profile := []byte(unresolvedKeeperProfile)
	if err := os.Chmod(scratch, 0o755); err != nil {
		t.Fatal(err)
	}
	if _, err := readKeeperControlPolicy(root, scratch, keeperControlMode, profile); err == nil {
		t.Fatal("accepted a non-private directory")
	}
	if err := os.Chmod(scratch, 0o700); err != nil {
		t.Fatal(err)
	}
	target := path + ".fixture"
	if err := os.Rename(path, target); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(target, path); err != nil {
		t.Fatal(err)
	}
	if _, err := readKeeperControlPolicy(root, scratch, keeperControlMode, profile); err == nil {
		t.Fatal("accepted a symbolic policy path")
	}
}
