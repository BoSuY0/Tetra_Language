package main

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

func splitDumpFile(path string, maxBytes int64) ([]string, error) {
	if maxBytes <= 0 {
		return nil, fmt.Errorf("dump file limit must be positive")
	}
	if err := removeExistingChunks(path); err != nil {
		return nil, err
	}

	info, err := os.Stat(path)
	if err != nil {
		return nil, fmt.Errorf("stat dump file: %w", err)
	}
	if info.Size() <= maxBytes {
		return []string{path}, nil
	}

	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("read dump for splitting: %w", err)
	}
	chunks, err := splitDumpBytes(data, maxBytes)
	if err != nil {
		return nil, err
	}

	base := strings.TrimSuffix(path, filepath.Ext(path))
	var paths []string
	for i, chunk := range chunks {
		chunkPath := fmt.Sprintf("%s_part_%03d.md", base, i+1)
		if err := os.WriteFile(chunkPath, chunk, 0o644); err != nil {
			return nil, fmt.Errorf("write dump chunk: %w", err)
		}
		paths = append(paths, chunkPath)
	}

	if err := os.Remove(path); err != nil {
		return nil, fmt.Errorf("remove oversized dump after splitting: %w", err)
	}
	return paths, nil
}

func splitDumpBytes(data []byte, maxBytes int64) ([][]byte, error) {
	sectionStarts := findDumpSectionStarts(data)
	if len(sectionStarts) == 0 {
		return splitRawBytes(data, maxBytes)
	}

	header := data[:sectionStarts[0]]
	current := dumpChunkHeader(header, 1)
	if int64(len(current)) > maxBytes {
		return nil, fmt.Errorf("dump header exceeds file limit")
	}

	var chunks [][]byte
	sectionsInCurrent := 0
	for i, start := range sectionStarts {
		end := len(data)
		if i+1 < len(sectionStarts) {
			end = sectionStarts[i+1]
		}
		section := data[start:end]
		if int64(len(current)+len(section)) > maxBytes && sectionsInCurrent > 0 {
			chunks = append(chunks, current)
			current = dumpChunkHeader(header, len(chunks)+1)
			sectionsInCurrent = 0
		}
		if int64(len(current)+len(section)) > maxBytes {
			return nil, fmt.Errorf("dump section exceeds file limit")
		}
		current = append(current, section...)
		sectionsInCurrent++
	}
	if sectionsInCurrent > 0 {
		chunks = append(chunks, current)
	}
	return chunks, nil
}

func dumpChunkHeader(header []byte, part int) []byte {
	out := append([]byte{}, header...)
	if len(out) > 0 && !bytes.HasSuffix(out, []byte("\n")) {
		out = append(out, '\n')
	}
	out = append(out, []byte(fmt.Sprintf("Dump part: %03d\n\n", part))...)
	return out
}

func findDumpSectionStarts(data []byte) []int {
	marker := append(bytes.Repeat([]byte{'='}, 88), '\n')
	filePrefix := []byte("FILE: ")
	var starts []int
	for offset := 0; offset < len(data); {
		idx := bytes.Index(data[offset:], marker)
		if idx < 0 {
			break
		}
		start := offset + idx
		after := start + len(marker)
		if (start == 0 || data[start-1] == '\n') &&
			after < len(data) &&
			bytes.HasPrefix(data[after:], filePrefix) {
			starts = append(starts, start)
		}
		offset = start + 1
	}
	return starts
}

func splitRawBytes(data []byte, maxBytes int64) ([][]byte, error) {
	chunkSize, err := intFromInt64(maxBytes)
	if err != nil {
		return nil, err
	}
	var chunks [][]byte
	for len(data) > 0 {
		n := chunkSize
		if len(data) < n {
			n = len(data)
		}
		chunks = append(chunks, append([]byte{}, data[:n]...))
		data = data[n:]
	}
	return chunks, nil
}

func removeExistingChunks(path string) error {
	base := strings.TrimSuffix(path, filepath.Ext(path))
	matches, err := filepath.Glob(base + "_part_*.md")
	if err != nil {
		return fmt.Errorf("find existing dump chunks: %w", err)
	}
	for _, match := range matches {
		if err := os.Remove(match); err != nil && !os.IsNotExist(err) {
			return fmt.Errorf("remove stale dump chunk %s: %w", match, err)
		}
	}
	return nil
}

func removePreviousDumpFiles(dumpDir string) (int, error) {
	entries, err := os.ReadDir(dumpDir)
	if err != nil {
		if os.IsNotExist(err) {
			return 0, nil
		}
		return 0, fmt.Errorf("read dumps directory: %w", err)
	}

	removed := 0
	for _, entry := range entries {
		if entry.IsDir() {
			continue
		}
		path := filepath.Join(dumpDir, entry.Name())
		if err := os.Remove(path); err != nil {
			if os.IsNotExist(err) {
				continue
			}
			return removed, fmt.Errorf("remove previous dump file %s: %w", path, err)
		}
		removed++
	}
	return removed, nil
}

func intFromInt64(value int64) (int, error) {
	out := int(value)
	if int64(out) != value {
		return 0, fmt.Errorf("dump file limit is too large for this platform")
	}
	return out, nil
}

func printDumpResult(paths []string, maxBytes int64) {
	if len(paths) == 1 {
		fmt.Printf("Dump created: %s\n", paths[0])
		return
	}

	fmt.Printf("Dump split into %d Markdown files (max %d bytes each):\n", len(paths), maxBytes)
	for _, path := range paths {
		fmt.Printf("  %s\n", path)
	}
}
