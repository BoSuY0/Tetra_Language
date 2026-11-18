package maps

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestFreeRunTestLogInputs(t *testing.T) {
	root := t.TempDir()
	dir := filepath.Join(root, "pkg")
	if err := os.Mkdir(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	known := filepath.Join(dir, "known")
	input := filepath.Join(dir, "input")
	writeObservedFixture(t, known, "known")
	writeObservedFixture(t, input, "first")
	manifest := ScriptManifest{Schema: "tetra.verify.script-inputs.v1", Tests: map[string][]Script{}}
	base := Observation{TestID: "p/TestA", RecordedRoot: root, WorkDir: "pkg",
		TestLog: []byte("# test log\nopen " + input + "\n"), TestLogComplete: true,
		EnvironmentComplete: true, CompleteExceptDetached: true, FreeRunIntervals: 1,
		DetachedChildren: []DetachedChild{{Path: filepath.Join(root, "built"),
			Digest: strings.Repeat("a", 64)}},
		ObservedInputs: []ObservedInput{{Operation: "open", Path: known}}}
	capture := func(observation Observation) (InputSet, error) {
		return CaptureInputs(root, map[string]string{}, manifest, observation)
	}
	first, err := capture(base)
	if err != nil || !first.CompleteExceptDetached {
		t.Fatalf("capture Go file access: %+v, %v", first, err)
	}
	writeObservedFixture(t, input, "changed")
	second, err := capture(base)
	if err != nil || first.Digest == second.Digest {
		t.Fatalf("unobserved Go file access was not bound: %+v, %v", second, err)
	}

	t.Run("created scratch", func(t *testing.T) {
		scratch := filepath.Join(t.TempDir(), "created")
		observation := base
		observation.ScratchPaths = []string{scratch}
		observation.TestLog = []byte("# test log\nopen " + filepath.Join(scratch, "removed") + "\n")
		if result, err := capture(observation); err != nil || !result.CompleteExceptDetached {
			t.Fatalf("created scratch was not ignored: %+v, %v", result, err)
		}
	})
	t.Run("excluded pre-existing", func(t *testing.T) {
		excluded := t.TempDir()
		path := filepath.Join(excluded, "input")
		writeObservedFixture(t, path, "value")
		observation := base
		observation.ExcludedRoots = []string{excluded}
		observation.TestLog = []byte("# test log\nopen " + path + "\n")
		if _, err := capture(observation); err == nil ||
			!strings.Contains(err.Error(), "excluded scratch") {
			t.Fatalf("excluded input was not refused: %v", err)
		}
	})
	t.Run("unobserved mutable", func(t *testing.T) {
		path := filepath.Join(t.TempDir(), "input")
		if err := os.WriteFile(path, []byte("value"), 0o600); err != nil {
			t.Fatal(err)
		}
		observation := base
		observation.TestLog = []byte("# test log\nopen " + path + "\n")
		if _, err := capture(observation); err == nil || !strings.Contains(err.Error(), "mutable input") {
			t.Fatalf("unobserved mutable input was not refused: %v", err)
		}
	})
	t.Run("known executable", func(t *testing.T) {
		path := filepath.Join(t.TempDir(), "executable")
		writeObservedFixture(t, path, "binary")
		snapshot, err := SnapshotObserved(path, "execute", 0)
		if err != nil {
			t.Fatal(err)
		}
		observation := base
		observation.TestLog = []byte("# test log\nopen " + path + "\n")
		observation.ObservedInputs = append(observation.ObservedInputs,
			ObservedInput{Operation: "execute", Path: path, Snapshot: snapshot})
		if result, err := capture(observation); err != nil || !result.CompleteExceptDetached {
			t.Fatalf("known executable was not reused: %+v, %v", result, err)
		}
	})
	t.Run("known executable through symlink", func(t *testing.T) {
		dir := t.TempDir()
		path := filepath.Join(dir, "executable")
		link := filepath.Join(dir, "link")
		writeObservedFixture(t, path, "binary")
		if err := os.Symlink(path, link); err != nil {
			t.Fatal(err)
		}
		fileSnapshot, err := SnapshotObserved(path, "execute", 0)
		if err != nil {
			t.Fatal(err)
		}
		linkSnapshot, err := SnapshotObserved(link, "lookup", 0)
		if err != nil {
			t.Fatal(err)
		}
		observation := base
		observation.TestLog = []byte("# test log\nopen " + link + "\n")
		observation.ObservedInputs = append(observation.ObservedInputs,
			ObservedInput{Operation: "execute", Path: path, Snapshot: fileSnapshot},
			ObservedInput{Operation: "lookup", Path: link, Snapshot: linkSnapshot})
		if result, err := capture(observation); err != nil || !result.CompleteExceptDetached {
			t.Fatalf("known executable symlink was not reused: %+v, %v", result, err)
		}
	})
	t.Run("directory open binds listing", func(t *testing.T) {
		observation := base
		observation.TestLog = []byte("# test log\nopen " + dir + "\n")
		observation.ObservedInputs = append(observation.ObservedInputs,
			ObservedInput{Operation: "open", Path: dir})
		before, err := capture(observation)
		if err != nil {
			t.Fatal(err)
		}
		writeObservedFixture(t, filepath.Join(dir, "new-entry"), "value")
		after, err := capture(observation)
		if err != nil || before.Digest == after.Digest {
			t.Fatalf("a possible free-run listing did not bind entries: %+v, %v", after, err)
		}
	})
	t.Run("mutable directory listing drift", func(t *testing.T) {
		outside := t.TempDir()
		snapshot, err := SnapshotObserved(outside, "open", 0)
		if err != nil {
			t.Fatal(err)
		}
		writeObservedFixture(t, filepath.Join(outside, "new-entry"), "value")
		observation := base
		observation.TestLog = []byte("# test log\nopen " + outside + "\n")
		observation.ObservedInputs = append(observation.ObservedInputs,
			ObservedInput{Operation: "open", Path: outside, Snapshot: snapshot})
		if _, err := capture(observation); err == nil {
			t.Fatal("a changed possible free-run listing was accepted")
		}
	})
	t.Run("requires partial status", func(t *testing.T) {
		observation := base
		observation.CompleteExceptDetached = false
		if _, err := capture(observation); err == nil {
			t.Fatal("a complete observation contained free-run intervals")
		}
	})
}
