package main

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"tetra_language/compiler/internal/entryledger"
)

func TestReplayRechecksImageLookupStates(t *testing.T) {
	for _, test := range []struct {
		name   string
		change string
	}{
		{"unchanged", ""},
		{"missing input appeared", "absent"},
		{"present input disappeared", "present"},
		{"fragment added", "listing"},
	} {
		t.Run(test.name, func(t *testing.T) {
			dir := t.TempDir()
			image := filepath.Join(dir, "image")
			parts := filepath.Join(image, "lib", "dep.parts")
			if err := os.MkdirAll(parts, 0o700); err != nil {
				t.Fatal(err)
			}
			for _, path := range []string{"lib/dep.t4", "lib/dep.parts/a.t4"} {
				if err := os.WriteFile(filepath.Join(image, path), []byte("data"), 0o600); err != nil {
					t.Fatal(err)
				}
			}
			matches := []string{"lib/dep.parts/a.t4"}
			raw, _ := json.Marshal(matches)
			build := &entryledger.BuildInput{ImageRoot: "/original", Files: []entryledger.InputFile{
				{Class: "absent", Scope: "image", Path: "lib/dep.tetra",
					Digest: entryledger.Digest([]byte("absent"))},
				{Class: "present", Scope: "image", Path: "lib/dep.t4",
					Digest: entryledger.Digest([]byte("present"))},
				{Class: "listing", Scope: "image", Path: "lib/dep.parts/*.t4",
					Digest: entryledger.Digest(raw), Matches: matches},
			}}
			switch test.change {
			case "absent":
				if err := os.WriteFile(filepath.Join(image, "lib/dep.tetra"), nil, 0o600); err != nil {
					t.Fatal(err)
				}
			case "present":
				if err := os.Remove(filepath.Join(image, "lib/dep.t4")); err != nil {
					t.Fatal(err)
				}
			case "listing":
				if err := os.WriteFile(filepath.Join(parts, "b.t4"), nil, 0o600); err != nil {
					t.Fatal(err)
				}
			}
			paths := replayPaths{root: filepath.Join(dir, "scratch"), imageRoot: image, build: build}
			err := paths.checkLookupStates()
			var changed *changedInputError
			if test.change == "" && err != nil || test.change != "" && !errors.As(err, &changed) {
				t.Fatalf("change = %q, error = %v", test.change, err)
			}
		})
	}
}

func TestReplayRejectsTamperedListing(t *testing.T) {
	dir := t.TempDir()
	build := &entryledger.BuildInput{ImageRoot: "/original", Files: []entryledger.InputFile{{
		Class: "listing", Scope: "image", Path: "parts/*.t4", Digest: "wrong",
	}}}
	paths := replayPaths{root: filepath.Join(dir, "scratch"), imageRoot: dir, build: build}
	if err := paths.checkLookupStates(); err == nil || !strings.Contains(err.Error(), "digest") {
		t.Fatalf("tampered listing error = %v", err)
	}
}
