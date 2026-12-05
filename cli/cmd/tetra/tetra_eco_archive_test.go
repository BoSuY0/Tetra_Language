package main

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func TestEcoArchiveLimits(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name   string
		limits ecoArchiveLimits
		bodies []string
		fail   bool
	}{
		{"at-all-limits", ecoArchiveLimits{2, 4, 8}, []string{"1234", "5678"}, false},
		{"entry-bytes", ecoArchiveLimits{2, 3, 8}, []string{"1234"}, true},
		{"total-bytes", ecoArchiveLimits{2, 4, 7}, []string{"1234", "5678"}, true},
		{"entry-count", ecoArchiveLimits{1, 4, 8}, []string{"", ""}, true},
		{"invalid-limits", ecoArchiveLimits{}, nil, true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var buf bytes.Buffer
			tw := tar.NewWriter(&buf)
			for i, body := range tc.bodies {
				name := string(rune('a' + i))
				header := &tar.Header{Name: name, Size: int64(len(body))}
				if err := tw.WriteHeader(header); err != nil {
					t.Fatal(err)
				}
				if _, err := tw.Write([]byte(body)); err != nil {
					t.Fatal(err)
				}
			}
			if err := tw.Close(); err != nil {
				t.Fatal(err)
			}
			entries, err := readEcoArchive(tar.NewReader(&buf), tc.limits)
			if tc.fail {
				if !errors.Is(err, errEcoArchiveLimit) || entries != nil {
					t.Fatalf("entries=%v error=%v, want resource rejection", entries, err)
				}
			} else if err != nil || len(entries) != len(tc.bodies) {
				t.Fatalf("entries=%v error=%v", entries, err)
			}
		})
	}
}

func TestEcoUnpackRejectsOversizedHeaderBeforeReadingBodyOrWriting(t *testing.T) {
	t.Parallel()
	var buf bytes.Buffer
	gz := gzip.NewWriter(&buf)
	tw := tar.NewWriter(gz)
	if err := tw.WriteHeader(&tar.Header{
		Name: "large.bin", Size: defaultEcoArchiveLimits().MaxEntryBytes + 1,
	}); err != nil {
		t.Fatal(err)
	}
	// Deliberately omit the body. The size limit must fail before any body read.
	if err := gz.Close(); err != nil {
		t.Fatal(err)
	}
	root := t.TempDir()
	archive := filepath.Join(root, "oversized.todex")
	if err := os.WriteFile(archive, buf.Bytes(), 0o600); err != nil {
		t.Fatal(err)
	}
	out := filepath.Join(root, "unpacked")
	if err := unpackCapsule(archive, out); !errors.Is(err, errEcoArchiveLimit) {
		t.Fatalf("unpack error = %v, want size rejection before truncated body", err)
	}
	if _, err := os.Stat(out); !os.IsNotExist(err) {
		t.Fatalf("unpack created output before resource validation: %v", err)
	}
}

func TestEcoArchiveRejectsTruncatedEntry(t *testing.T) {
	t.Parallel()
	var buf bytes.Buffer
	tw := tar.NewWriter(&buf)
	if err := tw.WriteHeader(&tar.Header{Name: "truncated", Size: 4}); err != nil {
		t.Fatal(err)
	}
	entries, err := readEcoArchive(tar.NewReader(&buf), defaultEcoArchiveLimits())
	if err == nil || entries != nil {
		t.Fatalf("accepted a truncated archive: %v, %v", entries, err)
	}
}
