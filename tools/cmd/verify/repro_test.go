package main

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"tetra_language/tools/internal/verify/ledger"
	"tetra_language/tools/internal/verify/selector"
	"tetra_language/tools/internal/verify/slot"
)

func TestReproNamesOnlyRecordedFailures(t *testing.T) {
	tests := []selector.Test{{Package: "./p", Name: "TestParent", File: "p/p_test.go"}}
	results := []ledger.Result{{ID: "./p/TestParent", Status: "failed"},
		{ID: "./p/TestParent/child", Status: "failed"},
		{ID: "./p/TestParent/pass", Status: "passed"}}
	for _, tc := range []struct {
		id, name string
		valid    bool
	}{
		{"./p/TestParent", "TestParent", true},
		{"./p/TestParent/child", "TestParent/child", true},
		{"./p/TestParent/pass", "", false},
		{"./other/TestParent", "", false},
		{"./p/TestOther", "", false},
	} {
		t.Run(tc.id, func(t *testing.T) {
			got, err := recordedTest(tests, results, tc.id)
			if (err == nil) != tc.valid || got.Name != tc.name {
				t.Fatalf("test=%+v error=%v", got, err)
			}
		})
	}
}

func TestReproRejectsUnmanagedExecutionPaths(t *testing.T) {
	root := t.TempDir()
	for _, tc := range []struct {
		name, detail string
		want         int
	}{
		{"managed", filepath.Join(root, ".cache/v/2"), 2},
		{"live tree", root, 0},
		{"outside root", filepath.Join(root, "../elsewhere/.cache/v/2"), 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "ledger.jsonl")
			log, err := ledger.Open(path)
			if err != nil {
				t.Fatal(err)
			}
			if err := log.Append(ledger.Event{Kind: "capture_start", Detail: tc.detail}); err != nil {
				t.Fatal(err)
			}
			if err := log.Close(); err != nil {
				t.Fatal(err)
			}
			got, number, err := originalSlotPath(root, path)
			if tc.want == 0 {
				if err == nil {
					t.Fatalf("unmanaged path accepted: %s", got)
				}
			} else if err != nil || number != tc.want || got != tc.detail {
				t.Fatalf("path=%s number=%d error=%v", got, number, err)
			}
		})
	}
}

func TestReproRefusesAbsentReceiptBeforeSlotChanges(t *testing.T) {
	root := t.TempDir()
	if code := repro(root, []string{"20261108T123456-1234567890abcdef", "./p/Test"}); code != 2 {
		t.Fatalf("exit = %d", code)
	}
	if _, err := os.Stat(filepath.Join(root, ".cache/verify/slots")); !os.IsNotExist(err) {
		t.Fatalf("slot state changed before evidence validation: %v", err)
	}
}

func TestReproUsesComposedExecutionPath(t *testing.T) {
	root := t.TempDir()
	path := filepath.Join(root, "ledger.jsonl")
	log, err := ledger.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	for _, event := range []ledger.Event{
		{Kind: "capture_start", Detail: filepath.Join(root, ".cache/v/1")},
		{Kind: "execution_path", Detail: filepath.Join(root, ".cache/v/2")},
	} {
		if err := log.Append(event); err != nil {
			t.Fatal(err)
		}
	}
	if err := log.Close(); err != nil {
		t.Fatal(err)
	}
	_, number, err := originalSlotPath(root, path)
	if err != nil || number != 2 {
		t.Fatalf("execution slot=%d error=%v", number, err)
	}
}

func TestReproPreservesDisplacedSlotAndRestoresOriginal(t *testing.T) {
	root, _ := liveFixture(t)
	btrfs := filepath.Join(root, "bin/btrfs")
	script := "#!/bin/sh\ncase \"$1 $2\" in\n" +
		"'inspect-internal rootid') echo 123;;\n" +
		"'property get') echo ro=true;;\n" +
		"'property set') exit 0;;\n" +
		"'subvolume snapshot') /bin/cp -a -- \"$3\" \"$4\";;\n" +
		"*) exit 1;;\nesac\n"
	if err := os.WriteFile(btrfs, []byte(script), 0o700); err != nil {
		t.Fatal(err)
	}
	archive := filepath.Join(root, ".cache/verify/images/archive")
	slotPath := filepath.Join(root, ".cache/v/1")
	for _, path := range []string{archive, slotPath} {
		if err := os.MkdirAll(filepath.Join(path, ".git"), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.MkdirAll(filepath.Join(path, "sample"), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(path, ".git/index"), []byte("index"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	archiveFile := filepath.Join(archive, "sample/sample_test.go")
	if err := os.WriteFile(archiveFile, []byte("original"), 0o600); err != nil {
		t.Fatal(err)
	}
	slotFile := filepath.Join(slotPath, "sample/sample_test.go")
	if err := os.WriteFile(slotFile, []byte("newer"), 0o600); err != nil {
		t.Fatal(err)
	}
	image, err := slot.CaptureLive(context.Background(), archive, slot.Manifest{})
	if err != nil {
		t.Fatal(err)
	}
	marker := filepath.Join(root, ".cache/verify/slots/1.marker")
	if err := os.MkdirAll(filepath.Dir(marker), 0o700); err != nil {
		t.Fatal(err)
	}
	identity, err := slot.Identity(context.Background(), slotPath)
	if err != nil {
		t.Fatal(err)
	}
	markerData := []byte("tetra.verify.slot.v1 idle " + identity + "\n")
	if err := os.WriteFile(marker, markerData, 0o600); err != nil {
		t.Fatal(err)
	}
	s := &reservedSlot{path: slotPath, marker: marker, number: 1}
	r := ledger.Receipt{Image: image.Digest, RetainedImage: archive, Exceptions: image.Exceptions}
	if err := prepareReproSlot(context.Background(), s, r, slot.Manifest{}); err != nil {
		t.Fatal(err)
	}
	restored, err := os.ReadFile(filepath.Join(slotPath, "sample/sample_test.go"))
	if err != nil || string(restored) != "original" || s.identity == "" {
		t.Fatalf("restored=%s identity=%s error=%v", restored, s.identity, err)
	}
	displaced := filepath.Join(root, ".cache/verify/displaced")
	entries, err := os.ReadDir(displaced)
	if err != nil || len(entries) != 1 {
		t.Fatalf("displaced entries=%v error=%v", entries, err)
	}
	previous, err := os.ReadFile(filepath.Join(displaced, entries[0].Name(), "sample/sample_test.go"))
	if err != nil || string(previous) != "newer" {
		t.Fatalf("previous=%s error=%v", previous, err)
	}
}
