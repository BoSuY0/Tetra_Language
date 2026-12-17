package maps

import (
	"path/filepath"
	"strings"
	"testing"
)

func TestDetachedInputFingerprint(t *testing.T) {
	root := t.TempDir()
	manifest := ScriptManifest{Schema: "tetra.verify.script-inputs.v1", Tests: map[string][]Script{}}
	base := Observation{TestID: "p/TestA", WorkDir: "pkg", RecordedRoot: root,
		TestLog: []byte("# test log\n"), TestLogComplete: true, EnvironmentComplete: true,
		CompleteExceptDetached: true,
		DetachedChildren: []DetachedChild{{Path: filepath.Join(root, "built"),
			Digest: strings.Repeat("a", 64)}}}
	env := map[string]string{"X": "one"}
	first, err := CaptureInputs(root, env, manifest, base)
	if err != nil || first.Complete || !first.CompleteExceptDetached || len(first.Digest) != 64 {
		t.Fatalf("partial fingerprint: %+v, %v", first, err)
	}
	for _, tc := range []struct {
		name, path, digest string
	}{
		{"path", filepath.Join(root, "another-built"), strings.Repeat("a", 64)},
		{"bytes", filepath.Join(root, "built"), strings.Repeat("b", 64)},
		{"both", filepath.Join(root, "another-built"), strings.Repeat("b", 64)},
	} {
		t.Run(tc.name, func(t *testing.T) {
			changed := base
			changed.DetachedChildren = []DetachedChild{{Path: tc.path, Digest: tc.digest}}
			second, err := CaptureInputs(root, env, manifest, changed)
			if err != nil || first.Digest != second.Digest {
				t.Fatalf("detached program changed input fingerprint: %+v, %v", second, err)
			}
		})
	}
	changedEnv, err := CaptureInputs(root, map[string]string{"X": "two"}, manifest, base)
	if err != nil || first.Digest == changedEnv.Digest {
		t.Fatalf("changed environment did not change fingerprint: %+v, %v", changedEnv, err)
	}
	for _, tc := range []struct {
		name   string
		change func(*Observation)
	}{
		{"no child", func(o *Observation) { o.DetachedChildren = nil }},
		{"bad path", func(o *Observation) { o.DetachedChildren = []DetachedChild{{Path: "relative"}} }},
		{"bad digest", func(o *Observation) {
			o.DetachedChildren = []DetachedChild{{Path: filepath.Join(root, "built"), Digest: "bad"}}
		}},
		{"refusal", func(o *Observation) { o.InputReasons = []string{"other unknown input"} }},
		{"false full coverage", func(o *Observation) { o.ProcessesComplete = true }},
		{"no partial assertion", func(o *Observation) { o.CompleteExceptDetached = false }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			observation := base
			tc.change(&observation)
			if got, err := CaptureInputs(root, env, manifest, observation); err == nil ||
				got.Complete || got.CompleteExceptDetached {
				t.Fatalf("invalid observation accepted: %+v, %v", got, err)
			}
		})
	}
}

func TestSharedMemoryIsNotADeviceInput(t *testing.T) {
	// Walking the path must not stop at /dev before seeing the shm component.
	_, _, state, err := resolveObservedPath(t.TempDir(), "/dev/shm/a-normal-file", nil)
	if err != nil || state == "excluded" {
		t.Fatalf("shared memory lookup: state=%q err=%v", state, err)
	}
	if ignoredObservedPath("/dev/shm/a-normal-file") {
		t.Fatal("ordinary shared-memory files cannot be marked as ignored")
	}
	for _, tc := range []struct {
		path     string
		extra    []string
		excluded bool
	}{
		{"/dev/shm", nil, false},
		{"/dev/shm/child-output", nil, false},
		{"/dev/shm-other/child-output", nil, true},
		{"/dev/null", nil, true},
		{"/proc/1/status", nil, true},
		{"/dev/shm/cache/item", []string{"/dev/shm/cache"}, true},
	} {
		t.Run(tc.path, func(t *testing.T) {
			if got := ExcludedPath("", tc.path, tc.extra); got != tc.excluded {
				t.Fatalf("excluded=%v, want %v", got, tc.excluded)
			}
		})
	}
}
