package entryledger

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"tetra_language/compiler/internal/buildapi"
)

func TestEnvironmentSnapshotProcess(t *testing.T) {
	if os.Getenv("TETRA_ORACLE_ENV_CONTROL") == "snapshot-child" {
		first := BeginBuild("input", "output", "linux-x64", buildapi.BuildOptions{}, false)
		first.Finish(nil, nil)
		if err := os.Setenv("TETRA_MEMORY_SOAK_TIER", "light"); err != nil {
			t.Fatal(err)
		}
		second := BeginBuild("input", "output", "linux-x64", buildapi.BuildOptions{}, false)
		second.Finish(nil, nil)
		return
	}
	for _, test := range []struct {
		name    string
		extra   []string
		outside bool
	}{
		{name: "allowed"},
		{name: "outside token", extra: []string{"OUTSIDE_TOKEN=never-store-this"}, outside: true},
	} {
		t.Run(test.name, func(t *testing.T) {
			ledger := filepath.Join(t.TempDir(), "ledger")
			cmd := exec.Command(os.Args[0], "-test.run=^TestEnvironmentSnapshotProcess$")
			cmd.Env = append([]string{
				"PATH=/usr/bin", "TETRA_ORACLE_ENV_CONTROL=snapshot-child",
				"TETRA_TEST_ENTRY_LEDGER=" + ledger, "TETRA_TEST_ENTRY_TEST=./pkg/TestSnapshot",
			}, test.extra...)
			if out, err := cmd.CombinedOutput(); err != nil {
				t.Fatalf("child: %v: %s", err, out)
			}
			entries := readEntries(t, ledger)
			if len(entries) != 2 || entries[0].Build.Environment == nil ||
				*entries[0].Build.Environment != *entries[1].Build.Environment {
				t.Fatalf("process snapshots differ: %+v", entries)
			}
			for _, entry := range entries {
				got := strings.Contains(entry.Reason,
					"environment variable outside the allowlist: OUTSIDE_TOKEN")
				if got != test.outside {
					t.Fatalf("outside-name reason = %q", entry.Reason)
				}
			}
			if strings.Contains(entries[0].Reason, "test changed the environment") ||
				!strings.Contains(entries[1].Reason, "test changed the environment") {
				t.Fatalf("changed-environment reasons = %q, %q", entries[0].Reason, entries[1].Reason)
			}
			ref := entries[0].Build.Environment
			path := filepath.Join(filepath.Dir(ledger), ref.File)
			info, err := os.Stat(path)
			if err != nil || info.Mode().Perm() != 0o600 {
				t.Fatalf("snapshot mode = %v, error = %v", info, err)
			}
			raw, err := os.ReadFile(path)
			if err != nil || strings.Contains(string(raw), "never-store-this") {
				t.Fatalf("snapshot leaked a value or could not be read: %v", err)
			}
			snapshot, err := ReadEnvironmentSnapshot(ledger, ref)
			if err != nil || len(snapshot.Values) != 2 || snapshot.Values[0] != "PATH=/usr/bin" ||
				snapshot.Values[1] != "TETRA_ORACLE_ENV_CONTROL=snapshot-child" {
				t.Fatalf("snapshot = %+v, error = %v", snapshot, err)
			}
		})
	}
}

func TestEnvironmentSnapshotRejectsTampering(t *testing.T) {
	dir := t.TempDir()
	ledger := filepath.Join(dir, "ledger")
	name := ".ledger.environment-fixture"
	path := filepath.Join(dir, name)
	raw := []byte(`{"schema":"tetra.test.environment.v1","values":["PATH=bin"]}`)
	if err := os.WriteFile(path, raw, 0o600); err != nil {
		t.Fatal(err)
	}
	ref := &EnvironmentReference{File: name, Digest: Digest(raw)}
	if _, err := ReadEnvironmentSnapshot(ledger, ref); err != nil {
		t.Fatal(err)
	}
	for _, test := range []struct {
		name string
		ref  EnvironmentReference
	}{
		{"wrong digest", EnvironmentReference{File: name, Digest: Digest([]byte("other"))}},
		{"path escape", EnvironmentReference{File: "../other", Digest: ref.Digest}},
		{"wrong name", EnvironmentReference{File: "other", Digest: ref.Digest}},
	} {
		t.Run(test.name, func(t *testing.T) {
			if _, err := ReadEnvironmentSnapshot(ledger, &test.ref); err == nil {
				t.Fatal("accepted invalid reference")
			}
		})
	}
	if err := os.Chmod(path, 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := ReadEnvironmentSnapshot(ledger, ref); err == nil {
		t.Fatal("accepted a readable snapshot")
	}
}

func TestEnvironmentSnapshotJSONCompatibility(t *testing.T) {
	for _, tc := range []struct {
		name, data string
		bad        bool
	}{
		{"extension", `{"schema":"tetra.test.environment.v1","future":true}`, false},
		{"malformed", `{"schema":`, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			ledger := filepath.Join(dir, "ledger")
			name := ".ledger.environment-fixture"
			raw := []byte(tc.data)
			if err := os.WriteFile(filepath.Join(dir, name), raw, 0o600); err != nil {
				t.Fatal(err)
			}
			_, err := ReadEnvironmentSnapshot(ledger, &EnvironmentReference{
				File: name, Digest: Digest(raw)})
			if (err != nil) != tc.bad {
				t.Fatalf("snapshot: %v", err)
			}
		})
	}
}

func TestEnvironmentSnapshotControlAllowlist(t *testing.T) {
	for _, test := range []struct {
		name    string
		allowed bool
	}{
		{"TETRA_TEST_ENTRY_LEDGER", true},
		{"TETRA_TEST_ENTRY_TEST", true},
		{"TETRA_SECRET_TOKEN", false},
		{"TETRA_UNKNOWN_VALUE", false},
	} {
		t.Run(test.name, func(t *testing.T) {
			if got := EnvironmentAllowed(test.name); got != test.allowed {
				t.Fatalf("allowlist(%s) = %v, want %v", test.name, got, test.allowed)
			}
		})
	}
}
