//go:build linux

package mutate

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"tetra_language/tools/internal/verify/slot"
)

func TestMutationRunPropagatesHeadroomRefusal(t *testing.T) {
	options, work := fixture(t)
	test := Test{Package: "./fixture", Name: "TestOther"}
	options.Tests, options.Passed = []Test{test}, map[string]bool{test.ID(): true}
	wrapper, err := exec.LookPath("btrfs")
	if err != nil {
		t.Fatal(err)
	}
	bin := t.TempDir()
	script := `#!/bin/sh
case "$1 $2" in
  'filesystem df')
    printf 'Metadata, DUP: total=2GiB, used=1GiB\nGlobalReserve, single: total=512MiB, used=0B\n'
    ;;
  'filesystem usage') echo unparseable ;;
  *) exec "$TETRA_TEST_BTRFS_WRAPPER" "$@" ;;
esac
`
	if err := os.WriteFile(filepath.Join(bin, "btrfs"), []byte(script), 0o700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("TETRA_TEST_BTRFS_WRAPPER", wrapper)
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	retries := 0
	options.RetryMetadataHeadroom = func(context.Context, string) error {
		retries++
		return nil
	}
	report, err := Run(context.Background(), options)
	var low *slot.MetadataHeadroomError
	if !errors.As(err, &low) || retries != 1 || len(report.Trials) != 1 ||
		report.Trials[0].Status != "incomplete" {
		t.Fatalf("report=%+v retries=%d error=%v", report, retries, err)
	}
	entries, err := os.ReadDir(work)
	if err != nil || len(entries) != 1 || entries[0].Name() != "sealed" {
		t.Fatalf("mutation image created before refusal: %v, %v", entries, err)
	}
}

func TestCloneImageRetriesMeasuredMetadataShortage(t *testing.T) {
	base := os.Getenv("TETRA_MUTATION_TEST_DIR")
	if base == "" {
		t.Skip("set the Btrfs fixture directory")
	}
	bin := t.TempDir()
	state := filepath.Join(bin, "recovered")
	script := fmt.Sprintf(`#!/bin/sh
if [ "$1" = filesystem ]; then
  if [ -e %q ]; then
    read -r result < %q
    if [ "$result" = lost ]; then
      echo unparseable
      exit 0
    fi
    printf 'Metadata, DUP: total=3GiB, used=1GiB\n'
  else
    printf 'Metadata, DUP: total=2GiB, used=1GiB\n'
  fi
  printf 'GlobalReserve, single: total=512MiB, used=0B\n'
  exit 0
fi
exit 42
`, state, state)
	if err := os.WriteFile(filepath.Join(bin, "btrfs"), []byte(script), 0o700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin)
	for _, tc := range []struct {
		name, after string
		recover     bool
	}{
		{"still low", "", false},
		{"measurement lost", "lost", false},
		{"recovered", "recovered", true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if err := os.Remove(state); err != nil && !os.IsNotExist(err) {
				t.Fatal(err)
			}
			called := 0
			_, err := cloneImage(context.Background(), Source{}, base, "", nil, nil,
				func(context.Context, string) error {
					called++
					if tc.after != "" {
						return os.WriteFile(state, []byte(tc.after+"\n"), 0o600)
					}
					return nil
				})
			if called != 1 {
				t.Fatalf("retention callback called %d times", called)
			}
			var low *slot.MetadataHeadroomError
			if tc.recover {
				if err == nil || !strings.Contains(err.Error(), "private snapshot") {
					t.Fatalf("creation did not proceed after recovery: %v", err)
				}
			} else if !errors.As(err, &low) {
				t.Fatalf("unresolved shortage was not refused: %v", err)
			}
		})
	}
}
