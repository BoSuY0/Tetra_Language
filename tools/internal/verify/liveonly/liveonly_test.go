package liveonly

import (
	"context"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func TestLoadAndMatchRequireExactNames(t *testing.T) {
	for _, tc := range []struct {
		name, data string
		bad        bool
	}{
		{"extension", `{"extra":1,"live_only":[{"package":"./p","test":"TestOne",` +
			`"reason":"required","inputs":["file"]}]}`, false},
		{"missing", `{}`, true},
		{"unsafe input", `{"live_only":[{"package":"./p","test":"TestOne",` +
			`"reason":"required","inputs":["../file"]}]}`, true},
		{"subtest", `{"live_only":[{"package":"./p","test":"TestOne/sub",` +
			`"reason":"required","inputs":["file"]}]}`, true},
		{"malformed", `{"live_only":`, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "tiers.json")
			if err := os.WriteFile(path, []byte(tc.data), 0o600); err != nil {
				t.Fatal(err)
			}
			entries, err := Load(path)
			if (err != nil) != tc.bad {
				t.Fatalf("load: %v", err)
			}
			if tc.bad {
				return
			}
			for _, match := range []struct {
				pkg, test string
				want      bool
			}{
				{"./p", "TestOne", true}, {"./other", "TestOne", false},
				{"./p", "TestOne/sub", false}, {"./p", "TestOneMore", false},
			} {
				_, got := Match(entries, match.pkg, match.test)
				if got != match.want {
					t.Fatalf("match %s/%s = %t", match.pkg, match.test, got)
				}
			}
		})
	}
}

func TestCaptureComparesAllDirectoryFilesBeforeAndAfter(t *testing.T) {
	ctx := context.Background()
	root := t.TempDir()
	if err := os.Mkdir(filepath.Join(root, "d"), 0o700); err != nil {
		t.Fatal(err)
	}
	file := filepath.Join(root, "d", "a")
	if err := os.WriteFile(file, []byte("image"), 0o600); err != nil {
		t.Fatal(err)
	}
	entries := []Entry{{Inputs: []string{"d"}}}
	image, err := Capture(ctx, root, entries)
	if err != nil {
		t.Fatal(err)
	}
	before, err := Capture(ctx, root, entries)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(file, []byte("other"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "d", "b"), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	after, err := Capture(ctx, root, entries)
	if err != nil {
		t.Fatal(err)
	}
	diffs, err := Differences(image, before, after)
	if err != nil || !reflect.DeepEqual(diffs, []string{"d/a", "d/b"}) {
		t.Fatalf("differences=%v error=%v", diffs, err)
	}
	if _, err := Differences(image, nil, after); err == nil {
		t.Fatal("accepted a missing snapshot")
	}
}

func TestCaptureIgnoresDirectoriesWithoutFiles(t *testing.T) {
	ctx := context.Background()
	image, live := t.TempDir(), t.TempDir()
	for _, root := range []string{image, live} {
		if err := os.MkdirAll(filepath.Join(root, "d", "full"), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(root, "d", "full", "a"), []byte("x"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.MkdirAll(filepath.Join(live, "d", "empty", "nested"), 0o700); err != nil {
		t.Fatal(err)
	}
	entries := []Entry{{Inputs: []string{"d"}}}
	sealed, err := Capture(ctx, image, entries)
	if err != nil {
		t.Fatal(err)
	}
	current, err := Capture(ctx, live, entries)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(sealed, current) {
		t.Fatalf("empty live directories changed the snapshot: image=%v live=%v", sealed, current)
	}
	if _, ok := current["d/full"]; !ok {
		t.Fatalf("a directory with a file was dropped: %v", current)
	}
	if err := os.WriteFile(filepath.Join(live, "d", "empty", "nested", "b"), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	current, err = Capture(ctx, live, entries)
	if err != nil {
		t.Fatal(err)
	}
	diffs, err := Differences(sealed, current, current)
	want := []string{"d/empty", "d/empty/nested", "d/empty/nested/b"}
	if err != nil || !reflect.DeepEqual(diffs, want) {
		t.Fatalf("differences=%v error=%v", diffs, err)
	}
}

func TestCaptureRejectsSymlinksAndMissingInputs(t *testing.T) {
	root := t.TempDir()
	if err := os.Symlink(t.TempDir(), filepath.Join(root, "link")); err != nil {
		t.Fatal(err)
	}
	for _, path := range []string{"link", "link/file", "missing", "../outside"} {
		t.Run(strings.ReplaceAll(path, "/", "_"), func(t *testing.T) {
			if _, err := Capture(context.Background(), root, []Entry{{Inputs: []string{path}}}); err == nil {
				t.Fatalf("accepted %s", path)
			}
		})
	}
}
