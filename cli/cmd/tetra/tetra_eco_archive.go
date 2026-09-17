package main

import (
	"archive/tar"
	"errors"
	"fmt"
	"io"
	"path/filepath"
	"strings"
)

var errEcoArchiveLimit = errors.New("Eco archive resource limit exceeded")

type ecoArchiveLimits struct {
	MaxEntries    int
	MaxEntryBytes int64
	MaxTotalBytes int64
}

func defaultEcoArchiveLimits() ecoArchiveLimits {
	return ecoArchiveLimits{
		MaxEntries:    4096,
		MaxEntryBytes: 64 << 20,
		MaxTotalBytes: 256 << 20,
	}
}

// readEcoArchive bounds decompressed data before allocating entry buffers.
// All entries, including package metadata, count toward the limits.
// The caller validates the complete package before writing any output files.
func readEcoArchive(tr *tar.Reader, limits ecoArchiveLimits) (map[string][]byte, error) {
	if limits.MaxEntries <= 0 || limits.MaxEntryBytes <= 0 || limits.MaxTotalBytes <= 0 {
		return nil, fmt.Errorf("%w: invalid limits", errEcoArchiveLimit)
	}
	entries := map[string][]byte{}
	var total int64
	for {
		header, err := tr.Next()
		if err == io.EOF {
			return entries, nil
		}
		if err != nil {
			return nil, err
		}
		if header.Typeflag != tar.TypeReg && header.Typeflag != tar.TypeRegA {
			return nil, fmt.Errorf("unsupported archive entry type for %s", header.Name)
		}
		if len(entries) >= limits.MaxEntries {
			return nil, fmt.Errorf(
				"%w: more than %d entries", errEcoArchiveLimit, limits.MaxEntries,
			)
		}
		if header.Size < 0 || header.Size > limits.MaxEntryBytes ||
			uint64(header.Size) > uint64(^uint(0)>>1) {
			return nil, fmt.Errorf("%w: entry %q is too large", errEcoArchiveLimit, header.Name)
		}
		if header.Size > limits.MaxTotalBytes-total {
			return nil, fmt.Errorf("%w: total decompressed bytes", errEcoArchiveLimit)
		}
		name := filepath.Clean(header.Name)
		if name == "." || strings.HasPrefix(name, "..") || filepath.IsAbs(name) {
			return nil, fmt.Errorf("unsafe archive path %q", header.Name)
		}
		normalizedName := filepath.ToSlash(name)
		if normalizedName != header.Name {
			return nil, fmt.Errorf("archive path %q is not normalized", header.Name)
		}
		if _, exists := entries[normalizedName]; exists {
			return nil, fmt.Errorf("duplicate archive path %q", header.Name)
		}
		raw := make([]byte, int(header.Size))
		if _, err := io.ReadFull(tr, raw); err != nil {
			return nil, fmt.Errorf("read archive entry %q: %w", header.Name, err)
		}
		entries[normalizedName] = raw
		total += header.Size
	}
}
