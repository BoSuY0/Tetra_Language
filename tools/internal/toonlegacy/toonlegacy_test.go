package toonlegacy

import (
	"os"
	"path/filepath"
	"testing"

	"tetra_language/internal/toon"
)

func TestConvertHistoricalListItemFormToCanonicalV33(t *testing.T) {
	legacy := []byte("items[2]:\n  -\n    id: 1\n    name: A\n  -\n    id: 2\n    name: B\n")
	got, err := Convert(legacy)
	if err != nil {
		t.Fatal(err)
	}
	want := "items[2]{id,name}:\n  1,A\n  2,B"
	if string(got) != want {
		t.Fatalf("got:\n%s\nwant:\n%s", got, want)
	}
	if _, err := toon.ConvertTOONToJSON(got, toon.DefaultDecoderOptions()); err != nil {
		t.Fatal(err)
	}
}

func TestAllHistoricalTOONReportsMigrateToStrictV33(t *testing.T) {
	root := filepath.Join("..", "..", "..", "reports", "toon-expanded-surfaces")
	var paths []string
	err := filepath.WalkDir(root, func(path string, entry os.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if !entry.IsDir() && filepath.Ext(path) == ".toon" {
			paths = append(paths, path)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(paths) == 0 {
		t.Fatal("no historical TOON reports discovered")
	}
	for _, path := range paths {
		t.Run(filepath.Base(path), func(t *testing.T) {
			raw, err := os.ReadFile(path)
			if err != nil {
				t.Fatal(err)
			}
			migrated, err := Convert(raw)
			if err != nil {
				t.Fatalf("migrate %s: %v", path, err)
			}
			if _, err := toon.ConvertTOONToJSON(migrated, toon.DefaultDecoderOptions()); err != nil {
				t.Fatalf("strict decode %s: %v", path, err)
			}
		})
	}
}
