package slot

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestCaptureChecksHeadroomOnceForRootAndScratch(t *testing.T) {
	for _, tc := range []struct {
		name string
		low  bool
	}{
		{"refuse before creation", true},
		{"one check for all subvolumes", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			root := t.TempDir()
			bin := t.TempDir()
			log := filepath.Join(bin, "btrfs.log")
			for name, script := range map[string]string{
				"git": "#!/bin/sh\nexit 0\n",
				"btrfs": "#!/bin/sh\necho \"$*\" >> \"$HEADROOM_TEST_LOG\"\n" +
					"if [ \"$1 $2\" = 'subvolume create' ]; then /bin/mkdir \"$3\"; fi\n",
			} {
				if err := os.WriteFile(filepath.Join(bin, name), []byte(script), 0o700); err != nil {
					t.Fatal(err)
				}
			}
			t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
			t.Setenv("HEADROOM_TEST_LOG", log)
			dest := filepath.Join(t.TempDir(), "image")
			calls := 0
			check := func(_ context.Context, path string) error {
				calls++
				if path != filepath.Dir(dest) {
					t.Errorf("checked path %s", path)
				}
				if tc.low {
					return &MetadataHeadroomError{Bytes: 1}
				}
				return nil
			}
			image, err := Capture(context.Background(), root, dest,
				Manifest{Scratch: []string{"scratch"}}, nil, Full, check)
			var low *MetadataHeadroomError
			if errors.As(err, &low) != tc.low || calls != 1 || image.Created == tc.low {
				t.Fatalf("image=%+v error=%v checks=%d", image, err, calls)
			}
			data, readErr := os.ReadFile(log)
			if tc.low {
				if !os.IsNotExist(readErr) {
					t.Fatalf("creation attempted before refusal: %q, %v", data, readErr)
				}
			} else if readErr != nil || strings.Count(string(data), "subvolume create ") != 2 {
				t.Fatalf("expected root and scratch creation: %q, %v", data, readErr)
			}
			if !tc.low {
				found := false
				for _, phase := range image.Phases {
					found = found || (phase.Name == "scratch" && phase.Count == 1)
				}
				if !found {
					t.Fatalf("missing scratch phase and count: %+v", image.Phases)
				}
			}
		})
	}
}
