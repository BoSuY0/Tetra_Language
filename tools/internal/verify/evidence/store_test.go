package evidence

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"tetra_language/tools/internal/verify/maps"
	"tetra_language/tools/internal/verify/selector"
	"tetra_language/tools/internal/verify/slot"
)

func samplePass(t *testing.T) Pass {
	t.Helper()
	hash := Digest([]byte("data"))
	test := selector.Test{Package: "./compiler/example", Name: "TestExample"}
	image := slot.Image{Digest: "sha256:" + hash, Level: slot.Quick, Sealed: true}
	binding, err := NewBinding(test, image, hash, hash, hash)
	if err != nil {
		t.Fatal(err)
	}
	return Pass{Schema: "tetra.verify.pass.v2", RunID: "run-1", Binding: binding, Passed: true,
		OutputDigest: hash, LedgerDigest: hash, Seconds: 1.5,
		Observation: maps.Observation{TestID: test.ID(), TestLog: []byte("# test log\n")}}
}

func TestEvidenceDoesNotFollowCacheSymlink(t *testing.T) {
	root, outside := t.TempDir(), t.TempDir()
	if err := os.Symlink(outside, filepath.Join(root, ".cache")); err != nil {
		t.Fatal(err)
	}
	store, _ := NewStore(root)
	if err := store.WritePass(samplePass(t)); err == nil {
		t.Fatal("followed a cache symlink")
	}
	if _, err := os.Stat(filepath.Join(outside, "verify")); !os.IsNotExist(err) {
		t.Fatalf("wrote outside the cache: %v", err)
	}
}

func TestPassRecordBindingAndAtomicity(t *testing.T) {
	store, err := NewStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	pass := samplePass(t)
	if err := store.WritePass(pass); err != nil {
		t.Fatal(err)
	}
	if _, err := store.ReadPass(pass.RunID, pass.Binding); err != nil {
		t.Fatal(err)
	}
	if err := store.WritePass(pass); err == nil {
		t.Fatal("overwrote an existing immutable pass")
	}
	for _, tc := range []struct {
		name   string
		change func(*Binding)
	}{
		{"other image", func(b *Binding) { b.ImageDigest = "sha256:" + Digest([]byte("other")) }},
		{"other binary", func(b *Binding) { b.Binary = Digest([]byte("other")) }},
		{"other environment", func(b *Binding) { b.Environment = Digest([]byte("other")) }},
		{"other configuration", func(b *Binding) { b.BuildConfiguration = Digest([]byte("other")) }},
		{"other package", func(b *Binding) { b.Test.Package = "./compiler/other" }},
		{"subtest", func(b *Binding) { b.Test.Name += "/subtest" }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			binding := pass.Binding
			tc.change(&binding)
			if _, err := store.ReadPass(pass.RunID, binding); err == nil {
				t.Fatal("accepted a different binding")
			}
		})
	}
	path := store.filename("pass", pass.RunID, pass.Binding.Test.ID())
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, data[:len(data)-2], 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := store.ReadPass(pass.RunID, pass.Binding); err == nil {
		t.Fatal("accepted a truncated record")
	}
}

func TestPassRecordRejectsFailureAndUnprovenCompleteness(t *testing.T) {
	for _, tc := range []struct {
		name   string
		change func(*Pass)
	}{
		{"failed test", func(p *Pass) { p.Passed = false }},
		{"truncated test log", func(p *Pass) { p.Observation.TestLog = []byte("# test log") }},
		{"wrong test", func(p *Pass) { p.Observation.TestID = "./other/TestExample" }},
		{"claimed complete inputs", func(p *Pass) {
			p.Inputs = maps.InputSet{Complete: true, Digest: strings.Repeat("a", 64)}
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			store, _ := NewStore(t.TempDir())
			pass := samplePass(t)
			tc.change(&pass)
			if err := store.WritePass(pass); err == nil {
				t.Fatal("accepted invalid pass")
			}
			if _, err := store.ReadPass(pass.RunID, pass.Binding); !os.IsNotExist(err) {
				t.Fatalf("failed test created a pass: %v", err)
			}
		})
	}
}

func TestPassRecordDetachedCompleteness(t *testing.T) {
	for _, tc := range []struct {
		name   string
		change func(*Pass)
		valid  bool
	}{
		{"partial", func(*Pass) {}, true},
		{"no child", func(p *Pass) { p.Observation.DetachedChildren = nil }, false},
		{"wrong digest", func(p *Pass) { p.Observation.DetachedChildren[0].Digest = "bad" }, false},
		{"missing flag", func(p *Pass) { p.Observation.CompleteExceptDetached = false }, false},
		{"missing fingerprint flag", func(p *Pass) { p.Inputs.CompleteExceptDetached = false }, false},
		{"claims full", func(p *Pass) { p.Inputs.Complete = true }, false},
		{"claims child reads", func(p *Pass) { p.Observation.OtherReadsComplete = true }, false},
		{"other refusal", func(p *Pass) { p.Observation.InputReasons = []string{"unknown"} }, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			pass := samplePass(t)
			pass.Observation.TestLogComplete = true
			pass.Observation.EnvironmentComplete = true
			pass.Observation.CompleteExceptDetached = true
			pass.Observation.DetachedChildren = []maps.DetachedChild{{Path: "/created/helper",
				Digest: Digest([]byte("helper"))}}
			pass.Inputs = maps.InputSet{Digest: Digest([]byte("partial")), CompleteExceptDetached: true}
			tc.change(&pass)
			store, _ := NewStore(t.TempDir())
			if err := store.WritePass(pass); (err == nil) != tc.valid {
				t.Fatalf("valid=%v, error=%v", tc.valid, err)
			}
		})
	}
}
