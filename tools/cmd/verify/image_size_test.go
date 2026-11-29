//go:build linux

package main

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"tetra_language/tools/internal/verify/slot"
)

func TestRetainedSizeTracksScratchAndInvalidatesCache(t *testing.T) {
	fixture := newRetainedFixture(t)
	states, err := fixtureImageStates(fixture.root)
	if err != nil {
		t.Fatal(err)
	}
	state := states[0]
	manifest, err := slot.ReadManifest(state.record.Path)
	if err != nil {
		t.Fatal(err)
	}
	fingerprint, err := imageFingerprint(state.record.Path, state.record.Identity, manifest.Scratch)
	if err != nil {
		t.Fatal(err)
	}
	cache := imageSizePath(fixture.root, state.record.Run)
	if _, ok := readImageSize(cache, fingerprint); !ok {
		t.Fatal("initial retained-root size was not cached")
	}
	measure := func() uint64 {
		t.Helper()
		got, err := retainedImageBytes(context.Background(), fixture.root, state)
		want, walkErr := slot.AllocatedBytes(context.Background(), state.record.Path)
		if err != nil || walkErr != nil || got != want {
			t.Fatalf("cached=%d walked=%d errors=%v, %v", got, want, err, walkErr)
		}
		return got
	}
	before := measure()
	data := make([]byte, 256<<10)
	if _, err := rand.Read(data); err != nil {
		t.Fatal(err)
	}
	f, err := os.Create(filepath.Join(state.record.Path, ".cache", "grown"))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.Write(data); err != nil {
		t.Fatal(err)
	}
	if err := f.Sync(); err != nil {
		t.Fatal(err)
	}
	if err := f.Close(); err != nil {
		t.Fatal(err)
	}
	after := measure()
	if after <= before {
		t.Fatalf("scratch growth was hidden: before=%d after=%d", before, after)
	}
	plan, err := slot.PlanRetention([]slot.RetentionItem{
		{ID: state.record.Run, Bytes: after, Protected: true},
	}, slot.RetentionLimits{Count: 1, Bytes: before})
	if err != nil || !plan.OverLimit || len(plan.Remove) != 0 {
		t.Fatalf("scratch growth hid a bound or removed a protected image: %+v %v", plan, err)
	}
	raw, err := os.ReadFile(cache)
	if err != nil {
		t.Fatal(err)
	}
	var bad imageSizeRecord
	if err := json.Unmarshal(raw, &bad); err != nil {
		t.Fatal(err)
	}
	bad.Payload.Bytes = 0 // The stale checksum must force a new walk.
	raw, err = json.Marshal(bad)
	if err != nil || os.WriteFile(cache, raw, 0o600) != nil {
		t.Fatal("could not corrupt test cache")
	}
	measure()
	if _, ok := readImageSize(cache, fingerprint); !ok {
		t.Fatal("corrupt cache was not replaced")
	}
	btrfsFixtureCommand(t, "property", "set", "-ts", state.record.Path, "ro", "false")
	newFile := filepath.Join(state.record.Path, "new-root-file")
	if err := os.WriteFile(newFile, data, 0o600); err != nil {
		t.Fatal(err)
	}
	btrfsFixtureCommand(t, "property", "set", "-ts", state.record.Path, "ro", "true")
	changed, err := imageFingerprint(state.record.Path, state.record.Identity, manifest.Scratch)
	if err != nil || changed.Generation == fingerprint.Generation {
		t.Fatalf("root generation did not change: before=%+v after=%+v error=%v",
			fingerprint, changed, err)
	}
	if _, ok := readImageSize(cache, changed); ok {
		t.Fatal("stale sealed-root cache was accepted")
	}
	measure()
	if _, ok := readImageSize(cache, changed); !ok {
		t.Fatal("changed root was not remeasured")
	}
}

func TestRetainedSizeRefusesUnknownNestedSubvolumeCache(t *testing.T) {
	fixture := newRetainedFixture(t)
	states, err := fixtureImageStates(fixture.root)
	if err != nil {
		t.Fatal(err)
	}
	state := states[0]
	rogue := filepath.Join(state.record.Path, "unexpected")
	btrfsFixtureCommand(t, "property", "set", "-ts", state.record.Path, "ro", "false")
	btrfsFixtureCommand(t, "subvolume", "create", rogue)
	t.Cleanup(func() {
		btrfsFixtureCommand(t, "property", "set", "-ts", state.record.Path, "ro", "false")
		if err := os.Remove(filepath.Join(rogue, "payload")); err != nil {
			t.Error(err)
		}
		if err := os.Remove(rogue); err != nil {
			t.Error(err)
		}
		btrfsFixtureCommand(t, "property", "set", "-ts", state.record.Path, "ro", "true")
	})
	if err := os.WriteFile(filepath.Join(rogue, "payload"), []byte(strings.Repeat("data", 4096)),
		0o600); err != nil {
		t.Fatal(err)
	}
	btrfsFixtureCommand(t, "property", "set", "-ts", state.record.Path, "ro", "true")
	manifest, err := slot.ReadManifest(state.record.Path)
	if err != nil {
		t.Fatal(err)
	}
	_, err = imageFingerprint(state.record.Path, state.record.Identity, manifest.Scratch)
	if err == nil {
		t.Fatal("unexpected nested subvolume was accepted for caching")
	}
	got, err := retainedImageBytes(context.Background(), fixture.root, state)
	want, walkErr := slot.AllocatedBytes(context.Background(), state.record.Path)
	if err != nil || walkErr != nil || got != want {
		t.Fatalf("measured=%d walked=%d errors=%v, %v", got, want, err, walkErr)
	}
}

func fixtureImageStates(root string) ([]imageState, error) {
	f, err := os.Open(imageInventory(root))
	if err != nil {
		return nil, err
	}
	defer f.Close()
	return readImageStates(f)
}
