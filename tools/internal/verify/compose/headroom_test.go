package compose

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"tetra_language/tools/internal/verify/ledger"
	"tetra_language/tools/internal/verify/slot"
)

func TestComposedSnapshotChecksEveryCreation(t *testing.T) {
	for _, tc := range []struct {
		name string
		stop int
	}{
		{"root", 1},
		{"scratch", 2},
	} {
		t.Run(tc.name, func(t *testing.T) {
			base := t.TempDir()
			dest := filepath.Join(t.TempDir(), "image")
			log := fakeBtrfsForHeadroom(t)
			calls := 0
			check := func(_ context.Context, _ string) error {
				calls++
				if calls == tc.stop {
					return &slot.MetadataHeadroomError{Bytes: 1}
				}
				return nil
			}
			ctx := slot.WithMetadataHeadroomCheck(context.Background(), check)
			image, err := SnapshotCapture(slot.Manifest{Scratch: []string{"scratch"}})(
				ctx, base, dest, nil)
			var low *slot.MetadataHeadroomError
			if !errors.As(err, &low) || calls != tc.stop || image.Created != (tc.stop == 2) {
				t.Fatalf("image=%+v error=%v checks=%d", image, err, calls)
			}
			data, err := os.ReadFile(log)
			if err != nil || strings.Count(string(data), "subvolume snapshot") != tc.stop-1 ||
				strings.Contains(string(data), "subvolume create") {
				t.Fatalf("unexpected commands: %q, %v", data, err)
			}
			if tc.stop == 2 {
				if _, err := os.Stat(filepath.Join(dest, "scratch")); err != nil {
					t.Fatalf("refusal removed scratch placeholder: %v", err)
				}
			}
		})
	}
}

func TestRetainChecksHeadroomBeforeSnapshot(t *testing.T) {
	base := t.TempDir()
	dest := filepath.Join(t.TempDir(), "image")
	log := fakeBtrfsForHeadroom(t)
	hash, err := slot.Hash(context.Background(), base, nil)
	if err != nil {
		t.Fatal(err)
	}
	encoded, err := json.Marshal(struct {
		Base       string                         `json:"base"`
		Exceptions map[string]slot.ExceptionState `json:"exceptions"`
	}{hash, map[string]slot.ExceptionState{}})
	if err != nil {
		t.Fatal(err)
	}
	sum := sha256.Sum256(encoded)
	r := ledger.Receipt{Status: "failed", GitTree: "tree",
		Image: "sha256:" + hex.EncodeToString(sum[:])}
	calls := 0
	err = RetainPinned(context.Background(), base, dest, r, slot.Manifest{},
		func(_ context.Context, path string) error {
			calls++
			if path != filepath.Dir(dest) {
				t.Errorf("checked path %s", path)
			}
			return &slot.MetadataHeadroomError{Bytes: 1}
		})
	var low *slot.MetadataHeadroomError
	if !errors.As(err, &low) || calls != 1 {
		t.Fatalf("error=%v checks=%d", err, calls)
	}
	data, err := os.ReadFile(log)
	if err != nil || strings.Contains(string(data), "subvolume snapshot") {
		t.Fatalf("snapshot attempted before refusal: %q, %v", data, err)
	}
}

func fakeBtrfsForHeadroom(t *testing.T) string {
	t.Helper()
	bin := t.TempDir()
	log := filepath.Join(bin, "commands")
	script := "#!/bin/sh\necho \"$*\" >> \"$HEADROOM_TEST_LOG\"\n" +
		"if [ \"$1 $2\" = 'property get' ]; then echo ro=true; fi\n" +
		"if [ \"$1 $2\" = 'subvolume snapshot' ]; then /bin/mkdir -p \"$4/scratch\"; fi\n"
	if err := os.WriteFile(filepath.Join(bin, "btrfs"), []byte(script), 0o700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	t.Setenv("HEADROOM_TEST_LOG", log)
	return log
}
