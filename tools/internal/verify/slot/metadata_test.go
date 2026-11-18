package slot

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestParseMetadataHeadroom(t *testing.T) {
	for _, tc := range []struct {
		name, output, usage string
		want                uint64
		bad                 bool
	}{
		{"normal", "Metadata, DUP: total=26.50GiB, used=22.79GiB\n" +
			"GlobalReserve, single: total=512.00MiB, used=0.00B\n", "", 3446711255, false},
		{"multiple profiles", "Metadata, DUP: total=2.00GiB, used=1.00GiB\n" +
			"Metadata, single: total=2.00GiB, used=1.00GiB\n" +
			"GlobalReserve, single: total=512.00MiB, used=0.00B\n", "", 3 << 29, false},
		{"reserve exhausted", "Metadata, DUP: total=2.00GiB, used=1.75GiB\n" +
			"GlobalReserve, single: total=512.00MiB, used=0.00B\n", "", 0, false},
		{"nearly full machine", "Metadata, DUP: total=26.50GiB, used=25.75GiB\n" +
			"GlobalReserve, single: total=512MiB, used=0B\n",
			"Device unallocated: 2097152\nMetadata ratio: 2.00\n", (1 << 28) + (1 << 20), false},
		{"unallocated space", "Metadata, DUP: total=2GiB, used=1.75GiB\n" +
			"GlobalReserve, single: total=512MiB, used=0B\n",
			"Device unallocated: 42949672960\nMetadata ratio: 2.00\n", (20 << 30) - (1 << 28), false},
		{"missing reserve", "Metadata, DUP: total=2GiB, used=1GiB\n", "", 0, true},
		{"unknown unit", "Metadata, DUP: total=2GB, used=1GB\n" +
			"GlobalReserve, single: total=1B, used=0B\n", "", 0, true},
		{"invalid usage", "Metadata, DUP: total=1GiB, used=2GiB\n" +
			"GlobalReserve, single: total=1B, used=0B\n", "", 0, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got, err := parseMetadataHeadroom(tc.output, tc.usage)
			if (err != nil) != tc.bad || !tc.bad && got != tc.want {
				t.Fatalf("headroom=%d error=%v; want %d, bad=%v", got, err, tc.want, tc.bad)
			}
		})
	}
}

func TestMetadataUnallocatedFallback(t *testing.T) {
	for _, tc := range []struct {
		name, output string
		want         uint64
	}{
		{"fraction rounds down", "Device unallocated: 9\nMetadata ratio: 2.00\n", 4},
		{"missing", "Device unallocated: 9\n", 0},
		{"bad bytes", "Device unallocated: 9GiB\nMetadata ratio: 2\n", 0},
		{"zero ratio", "Device unallocated: 9\nMetadata ratio: 0\n", 0},
		{"invalid ratio", "Device unallocated: 9\nMetadata ratio: NaN\n", 0},
		{"duplicate", "Device unallocated: 9\nDevice unallocated: 8\nMetadata ratio: 2\n", 0},
		{"empty duplicate", "Device unallocated:\nDevice unallocated: 8\nMetadata ratio: 2\n", 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := metadataUnallocated(tc.output); got != tc.want {
				t.Fatalf("unallocated=%d, want %d", got, tc.want)
			}
		})
	}
}

func TestMetadataUsageFallbackIsSilent(t *testing.T) {
	base := os.Getenv("TETRA_MUTATION_TEST_DIR")
	if base == "" {
		t.Skip("set the Btrfs fixture directory")
	}
	for _, tc := range []struct {
		name, usage string
	}{
		{"unparseable", "echo 'not usage'"},
		{"command fails", "exit 1"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			bin := t.TempDir()
			script := "#!/bin/sh\n[ \"$LC_ALL\" = C ] || exit 1\n" +
				"if [ \"$2\" = usage ]; then\n  echo 'usage warning' >&2\n  " + tc.usage +
				"\nelse\n  printf 'Metadata, DUP: total=2GiB, used=1GiB\\n" +
				"GlobalReserve, single: total=512MiB, used=0B\\n'\nfi\n"
			if err := os.WriteFile(filepath.Join(bin, "btrfs"), []byte(script), 0o700); err != nil {
				t.Fatal(err)
			}
			t.Setenv("PATH", bin)
			warnings, err := os.CreateTemp(t.TempDir(), "warnings-")
			if err != nil {
				t.Fatal(err)
			}
			original := os.Stderr
			os.Stderr = warnings
			err = RequireMetadataHeadroom(context.Background(), base)
			os.Stderr = original
			if closeErr := warnings.Close(); closeErr != nil {
				t.Fatal(closeErr)
			}
			var low *MetadataHeadroomError
			if !errors.As(err, &low) {
				t.Fatalf("unallocated fallback did not refuse: %v", err)
			}
			output, err := os.ReadFile(warnings.Name())
			if err != nil || len(output) != 0 {
				t.Fatalf("usage fallback warned: %q, %v", output, err)
			}
		})
	}
}

func TestRequireMetadataHeadroom(t *testing.T) {
	base := os.Getenv("TETRA_MUTATION_TEST_DIR")
	if base == "" {
		t.Skip("set the Btrfs fixture directory")
	}
	bin := t.TempDir()
	path := filepath.Join(bin, "btrfs")
	t.Setenv("PATH", bin)
	for _, tc := range []struct {
		name, output, usage string
		low                 bool
	}{
		{"low", "Metadata, DUP: total=2GiB, used=1GiB\n" +
			"GlobalReserve, single: total=512MiB, used=0B\n", "", true},
		{"enough", "Metadata, DUP: total=3GiB, used=1GiB\n" +
			"GlobalReserve, single: total=512MiB, used=0B\n", "", false},
		{"unallocated", "Metadata, DUP: total=2GiB, used=1GiB\n" +
			"GlobalReserve, single: total=512MiB, used=0B\n",
			"Device unallocated: 42949672960\nMetadata ratio: 2.00\n", false},
		{"invalid", "unparseable\n", "", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			script := "#!/bin/sh\nif [ \"$2\" = usage ]; then\n" +
				"  printf '%s' '" + tc.usage + "'\n  echo 'usage warning' >&2\nelse\n" +
				"  printf '%s' '" + tc.output + "'\nfi\n"
			if err := os.WriteFile(path, []byte(script), 0o700); err != nil {
				t.Fatal(err)
			}
			err := RequireMetadataHeadroom(context.Background(), base)
			var low *MetadataHeadroomError
			if errors.As(err, &low) != tc.low {
				t.Fatalf("low=%v error=%v", tc.low, err)
			}
			if low != nil && !strings.Contains(low.Error(), "remove finished verify images") {
				t.Fatalf("refusal lacks cleanup guidance: %v", low)
			}
		})
	}
	t.Run("non-Btrfs", func(t *testing.T) {
		path := os.Getenv("TETRA_RETAIN_RAM_DIR")
		if path == "" {
			t.Skip("set TETRA_RETAIN_RAM_DIR to a non-Btrfs directory")
		}
		isBtrfs, err := IsBtrfs(path)
		if err != nil || isBtrfs {
			t.Fatalf("fixture is not a non-Btrfs directory: btrfs=%t error=%v", isBtrfs, err)
		}
		if err := RequireMetadataHeadroom(context.Background(), path); err != nil {
			t.Fatalf("non-Btrfs filesystem must warn and continue: %v", err)
		}
	})
}
