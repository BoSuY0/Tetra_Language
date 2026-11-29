//go:build linux

package trust

import (
	"context"
	"crypto/sha256"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func TestGeneratorEnvironmentOmitsSubscriberIdentity(t *testing.T) {
	t.Setenv("TETRA_VERIFY_SUBSCRIBER", "agent-identity")
	t.Setenv("TETRA_STANDALONE_STATIC_V2_GOCACHE", "/untrusted/cache")
	for _, item := range generatorEnvironment() {
		if strings.HasPrefix(item, "TETRA_VERIFY_SUBSCRIBER=") ||
			strings.HasPrefix(item, "TETRA_STANDALONE_STATIC_V2_GOCACHE=") {
			t.Fatalf("uncontrolled value leaked into trust generator environment: %s", item)
		}
	}
}

func TestDeriverUsesGeneratorOrderAndChecksFixedPoint(t *testing.T) {
	for _, tc := range []struct {
		name       string
		unstable   bool
		unchanged  bool
		wantPasses int
	}{
		{"fixed", false, false, 2},
		{"changed-second-pass", true, false, 2},
		{"first-pass-unchanged", false, true, 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			root, slot := fakeSlot(t)
			if tc.unchanged {
				for _, name := range outputs {
					if err := os.WriteFile(filepath.Join(slot, name), []byte("derived"), 0o600); err != nil {
						t.Fatal(err)
					}
				}
			}
			var commands []string
			var report Derivation
			d := Deriver{LiveRoot: root, GoBinary: "go", OnResult: func(r Derivation) { report = r }}
			d.run = func(_ context.Context, dir string, argv, _ []string) error {
				commands = append(commands, argv[0])
				if len(commands) == 5 || len(commands) == 10 {
					content := "derived"
					if tc.unstable && len(commands) == 10 {
						content = "changed"
					}
					for _, name := range outputs {
						if err := os.WriteFile(filepath.Join(dir, name), []byte(content), 0o600); err != nil {
							return err
						}
					}
				}
				return nil
			}
			err := d.Prepare(context.Background(), slot)
			if (err != nil) != tc.unstable {
				t.Fatalf("Prepare error = %v, unstable=%v", err, tc.unstable)
			}
			want := []string{"go", "go", "bash", "go", "go"}
			if tc.wantPasses == 2 {
				want = append(want, want...)
			}
			if !reflect.DeepEqual(commands, want) {
				t.Fatalf("commands = %v", commands)
			}
			if !tc.unstable && len(report.OutputsDigest) != 64 {
				t.Fatalf("derivation report = %+v", report)
			}
			if !tc.unstable && (len(report.GenerateSteps) != 5 ||
				len(report.FixedPointSteps) != 5*(tc.wantPasses-1) ||
				(report.FixedPointSkipped != "") != tc.unchanged) {
				t.Fatalf("fixed-point report = %+v", report)
			}
		})
	}
}

func TestDeriverDoesNotSkipUnverifiedInventory(t *testing.T) {
	for _, tc := range []struct {
		name, contents, reason string
		addSource              bool
	}{
		{"matching", "before", "unchanged recorded inputs do not prove all trust bindings", false},
		{"added-source", "before", "unchanged recorded inputs do not prove all trust bindings", true},
		{"changed", "after", "recorded trust inputs changed", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			root, slot := fakeSlot(t)
			digest := sha256.Sum256([]byte("before"))
			value := fmt.Sprintf("sha256:%x", digest)
			inputPath := filepath.Join(slot, "input.txt")
			if err := os.WriteFile(inputPath, []byte(tc.contents), 0o600); err != nil {
				t.Fatal(err)
			}
			if tc.addSource {
				path := filepath.Join(slot, "compiler", "unlisted.go")
				if err := os.WriteFile(path, []byte("package compiler\n"), 0o600); err != nil {
					t.Fatal(err)
				}
			}
			writeInventory(t, slot, v1Inventory, inventory{
				Schema: "tetra.runtime-object-trust-manifest.inventory.v1",
				Inputs: []input{{Path: "input.txt", Class: "Existing", SHA256: value}},
			})
			writeInventory(t, slot, v2Inventory, inventory{
				Schema: "tetra.runtime-object-trust-manifest.standalone-static.v2",
				Inputs: []input{
					{Path: "repo/projection-a", Class: "Repository", Kind: 14, SHA256: value},
					{Path: "repo/projection-b", Class: "Repository", Kind: 14, SHA256: value},
				},
			})
			calls := 0
			var report Derivation
			d := Deriver{LiveRoot: root, NoCache: true,
				OnResult: func(r Derivation) { report = r },
				run: func(_ context.Context, dir string, _, _ []string) error {
					calls++
					return nil
				}}
			if err := d.Prepare(context.Background(), slot); err != nil {
				t.Fatal(err)
			}
			if calls != 5 || report.GenerationReason != tc.reason {
				t.Fatalf("calls=%d report=%+v", calls, report)
			}
		})
	}
}

func TestDeriverRejectsLiveRootAndSymlinkedOutput(t *testing.T) {
	root, slot := fakeSlot(t)
	called := false
	d := Deriver{LiveRoot: root, run: func(context.Context, string, []string, []string) error {
		called = true
		return nil
	}}
	if err := d.Prepare(context.Background(), root); err == nil {
		t.Fatal("live root was accepted as a slot")
	}
	path := filepath.Join(slot, outputs[0])
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(filepath.Join(root, "outside"), path); err != nil {
		t.Fatal(err)
	}
	if err := d.Prepare(context.Background(), slot); err == nil || called {
		t.Fatalf("symlinked output accepted: %v", err)
	}
}

func TestDeriverRejectsSharedGoDirectories(t *testing.T) {
	root, slot := fakeSlot(t)
	cache := filepath.Join(root, ".cache", "shared")
	if err := os.Mkdir(cache, 0o700); err != nil {
		t.Fatal(err)
	}
	called := false
	d := Deriver{LiveRoot: root, GoCache: cache, GoTmp: cache,
		run: func(context.Context, string, []string, []string) error {
			called = true
			return nil
		}}
	if err := d.Prepare(context.Background(), slot); err == nil || called {
		t.Fatalf("shared Go cache was accepted: %v", err)
	}
}

func fakeSlot(t *testing.T) (string, string) {
	t.Helper()
	root := t.TempDir()
	slot := filepath.Join(root, ".cache", "v", "1")
	if err := os.MkdirAll(filepath.Join(slot, ".cache"), 0o700); err != nil {
		t.Fatal(err)
	}
	for _, name := range outputs {
		path := filepath.Join(slot, name)
		if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(fmt.Sprintf("original:%s", name)), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	return root, slot
}
