//go:build linux

package main

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// The fake Btrfs command exercises lease wiring; actual sealing is checked by
// the full-run fixture on Btrfs.
func TestReplayUsesOnlySealedLeasedModules(t *testing.T) {
	root := t.TempDir()
	bin := filepath.Join(root, "bin")
	if err := os.Mkdir(bin, 0o700); err != nil {
		t.Fatal(err)
	}
	script := `#!/bin/sh
case "$1:$2" in
  property:get)
    if [ -e "$4/.writable" ]; then echo ro=false; else echo ro=true; fi ;;
  inspect-internal:rootid) echo 256 ;;
  *) exit 1 ;;
esac
`
	if err := os.WriteFile(filepath.Join(bin, "btrfs"), []byte(script), 0o700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	image := filepath.Join(root, "image")
	leased := filepath.Join(image, ".cache", "gomodcache")
	other := filepath.Join(root, "other")
	for _, dir := range []string{leased, other} {
		if err := os.MkdirAll(dir, 0o700); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(filepath.Join(leased, "module"), []byte("content"), 0o600); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name, source string
		writable     bool
		wantError    string
	}{
		{"sealed lease", leased, false, ""},
		{"different path", other, false, "not sealed"},
		{"writable lease", leased, true, "not sealed"},
		{"missing cache", filepath.Join(root, "missing"), false, "unavailable"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if tc.writable {
				marker := filepath.Join(leased, ".writable")
				if err := os.WriteFile(marker, nil, 0o600); err != nil {
					t.Fatal(err)
				}
				t.Cleanup(func() { _ = os.Remove(marker) })
			}
			replay := shadowReplay{root: root, imagePath: image, useLeasedModules: true,
				env: []string{"GOMODCACHE=" + tc.source}}
			got, err := replay.moduleCache(context.Background())
			if tc.wantError != "" {
				if err == nil || !strings.Contains(err.Error(), tc.wantError) {
					t.Fatalf("cache=%q error=%v, want %q", got, err, tc.wantError)
				}
				return
			}
			if err != nil || got != leased || replay.moduleID == "" || replay.moduleDigest == "" {
				t.Fatalf("cache=%q identity=%q digest=%q error=%v", got,
					replay.moduleID, replay.moduleDigest, err)
			}
			if _, err := replay.sealReplayModules(context.Background(), nil, leased); err != nil {
				t.Fatalf("sealed lease rejected: %v", err)
			}
			marker := filepath.Join(leased, ".writable")
			if err := os.WriteFile(marker, nil, 0o600); err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() { _ = os.Remove(marker) })
			if _, err := replay.sealReplayModules(context.Background(), nil, leased); err == nil {
				t.Fatal("accepted a lease that became writable")
			}
		})
	}
}
