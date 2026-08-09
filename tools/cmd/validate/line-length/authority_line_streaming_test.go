package main

import (
	"bytes"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func TestAuthorityLineStreamingInventoryFrozenBounds(t *testing.T) {
	if maxAuthorityLineInventoryFile != 64*1024*1024 {
		t.Fatalf("inventory file bound = %d", maxAuthorityLineInventoryFile)
	}
	if maxAuthorityLineInventoryBytes != 256*1024*1024 {
		t.Fatalf("inventory aggregate bound = %d", maxAuthorityLineInventoryBytes)
	}
	if maxAuthorityLinePhysicalLineBytes != 10*1024*1024 {
		t.Fatalf("physical line bound = %d", maxAuthorityLinePhysicalLineBytes)
	}
	if maxAuthorityLineRetainedViolations != 262_144 {
		t.Fatalf("retained violation bound = %d", maxAuthorityLineRetainedViolations)
	}
	rowType := reflect.TypeOf(authorityLineInventoryRow{})
	if _, retained := rowType.FieldByName("Raw"); retained {
		t.Fatal("maintained inventory row retains raw payload")
	}
}

func TestAuthorityLineStreamingMatchesRawOracleAcrossChunks(t *testing.T) {
	authority := &authorityLineBindings{
		rows: map[string]map[int]authorityLineBinding{}, wholeFiles: map[string]string{},
	}
	cfg := lineConfig{Max: 3, Strict: true, Authority: authority}
	raw := []byte("abc\r\n\nαβ\nabcdef\nfinal")
	wantViolations, wantIgnores, err := scanFileRaw(raw, "docs/input.md", cfg)
	if err != nil {
		t.Fatal(err)
	}
	for chunk := 1; chunk <= 7; chunk++ {
		t.Run(string(rune('0'+chunk)), func(t *testing.T) {
			scanner := newAuthorityLineStreamScanner("docs/input.md", cfg)
			for offset := 0; offset < len(raw); offset += chunk {
				end := offset + chunk
				if end > len(raw) {
					end = len(raw)
				}
				if err := scanner.write(raw[offset:end]); err != nil {
					t.Fatal(err)
				}
			}
			gotViolations, gotIgnores, err := scanner.finish(sha256Hex(raw))
			if err != nil {
				t.Fatal(err)
			}
			if gotIgnores != wantIgnores || !reflect.DeepEqual(gotViolations, wantViolations) {
				t.Fatalf(
					"chunk %d differs: violations=%#v ignores=%d; want %#v, %d",
					chunk, gotViolations, gotIgnores, wantViolations, wantIgnores,
				)
			}
		})
	}
}

func TestAuthorityLineStreamingRejectsMalformedUTF8AcrossChunkBoundary(t *testing.T) {
	cfg := lineConfig{
		Max: 100, Strict: true,
		Authority: &authorityLineBindings{
			rows: map[string]map[int]authorityLineBinding{}, wholeFiles: map[string]string{},
		},
	}
	scanner := newAuthorityLineStreamScanner("docs/input.md", cfg)
	if err := scanner.write([]byte{'a', 0xe2}); err != nil {
		t.Fatal(err)
	}
	if err := scanner.write([]byte{0x28, 0xa1, '\n'}); err == nil ||
		!strings.Contains(err.Error(), "UTF-8") {
		t.Fatalf("malformed UTF-8 accepted: %v", err)
	}

	incomplete := newAuthorityLineStreamScanner("docs/input.md", cfg)
	if err := incomplete.write([]byte{'a', 0xe2, 0x82}); err != nil {
		t.Fatal(err)
	}
	if _, _, err := incomplete.finish(sha256Hex([]byte{'a', 0xe2, 0x82})); err == nil ||
		!strings.Contains(err.Error(), "UTF-8") {
		t.Fatalf("incomplete UTF-8 accepted: %v", err)
	}
}

func TestAuthorityLineStreamingPhysicalLineAndFindingCaps(t *testing.T) {
	authority := &authorityLineBindings{
		rows: map[string]map[int]authorityLineBinding{}, wholeFiles: map[string]string{},
	}
	cfg := lineConfig{Max: maxAuthorityLineVisible, Strict: true, Authority: authority}
	exact := bytes.Repeat([]byte("é"), maxAuthorityLinePhysicalLineBytes/2)
	scanner := newAuthorityLineStreamScanner("docs/exact.md", cfg)
	for offset := 0; offset < len(exact); offset += maxAuthorityLineStreamChunkBytes {
		end := offset + maxAuthorityLineStreamChunkBytes
		if end > len(exact) {
			end = len(exact)
		}
		if err := scanner.write(exact[offset:end]); err != nil {
			t.Fatal(err)
		}
	}
	if _, _, err := scanner.finish(sha256Hex(exact)); err != nil {
		t.Fatalf("exact physical-line bound rejected: %v", err)
	}
	over := newAuthorityLineStreamScanner("docs/over.md", cfg)
	if err := over.write(exact); err != nil {
		t.Fatal(err)
	}
	if err := over.write([]byte("x")); err == nil ||
		!strings.Contains(err.Error(), "physical line") {
		t.Fatalf("physical-line cap plus one accepted: %v", err)
	}

	findings := newAuthorityLineStreamScanner(
		"docs/findings.md",
		lineConfig{Max: 1, Strict: true, Authority: authority},
	)
	batch := bytes.Repeat([]byte("xx\n"), maxAuthorityLineRetainedViolations)
	if err := findings.write(batch); err != nil {
		t.Fatalf("exact finding cap rejected: %v", err)
	}
	if err := findings.write([]byte("xx\n")); err == nil ||
		!strings.Contains(err.Error(), "violation count") {
		t.Fatalf("finding cap plus one accepted: %v", err)
	}
}

func TestAuthorityLineStreamingRetainsExactFixtureOwnedLine(t *testing.T) {
	line := []byte("exact-fixture-owned-line")
	path := "docs/exact-owned.md"
	authority := &authorityLineBindings{
		rows: map[string]map[int]authorityLineBinding{
			path: {1: {VisibleCodePoints: len(line), LineSHA256LF: hashLineBytes(line)}},
		},
		wholeFiles: map[string]string{},
		exactFixtures: &exactFixtureAuthority{byPathLine: map[string]exactFixtureRow{
			exactFixtureKey(path, 1): {},
		}},
	}
	scanner := newAuthorityLineStreamScanner(
		path,
		lineConfig{Max: 1, Strict: true, Authority: authority},
	)
	if err := scanner.write(append(append([]byte{}, line...), '\n')); err != nil {
		t.Fatal(err)
	}
	violations, _, err := scanner.finish(sha256Hex(append(line, '\n')))
	if err != nil {
		t.Fatal(err)
	}
	if len(violations) != 1 || violations[0].Path != path || violations[0].Line != 1 {
		t.Fatalf("exact-fixture-owned line was prefiltered: %#v", violations)
	}
}

func TestAuthorityLineStreamingInventoryFileAndAggregateCaps(t *testing.T) {
	dir := t.TempDir()
	if err := os.MkdirAll(filepath.Join(dir, "docs"), 0o755); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, "docs", "oversized.md")
	file, err := os.OpenFile(path, os.O_CREATE|os.O_WRONLY, 0o600)
	if err != nil {
		t.Fatal(err)
	}
	line := append(bytes.Repeat([]byte{'x'}, 63), '\n')
	chunk := bytes.Repeat(line, maxAuthorityLineStreamChunkBytes/len(line))
	for written := 0; written < maxAuthorityLineInventoryFile; written += len(chunk) {
		if _, err := file.Write(chunk); err != nil {
			file.Close()
			t.Fatal(err)
		}
	}
	if err := file.Close(); err != nil {
		t.Fatal(err)
	}
	reader, err := newAuthorityLineRepositoryReader(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer reader.close()
	cfg := lineConfig{
		Max: 100, Strict: true,
		Authority: &authorityLineBindings{
			rows: map[string]map[int]authorityLineBinding{}, wholeFiles: map[string]string{},
		},
	}
	row, violations, ignores, err := reader.captureInventory(
		"docs/oversized.md", maxAuthorityLineInventoryFile, cfg,
	)
	if err != nil || row.Bytes != maxAuthorityLineInventoryFile ||
		len(violations) != 0 || ignores != 0 {
		t.Fatalf(
			"exact inventory file bound rejected: row=%#v violations=%d ignores=%d err=%v",
			row, len(violations), ignores, err,
		)
	}
	if err := os.Truncate(path, int64(maxAuthorityLineInventoryFile)+1); err != nil {
		t.Fatal(err)
	}
	if _, _, _, err := reader.captureInventory(
		"docs/oversized.md", maxAuthorityLineInventoryFile, cfg,
	); err == nil || !strings.Contains(err.Error(), "size exceeds limit") {
		t.Fatalf("inventory file cap plus one accepted: %v", err)
	}

	accumulator, err := newAuthorityLineTransactionAccumulator(
		authorityLineTransactionLimits{
			Files: 2, Bytes: maxAuthorityLineInventoryBytes,
		},
		nil,
	)
	if err != nil {
		t.Fatal(err)
	}
	first := authorityLineInventoryRow{
		Path: "docs/a.md", Bytes: maxAuthorityLineInventoryBytes,
		SHA256: strings.Repeat("0", 64),
	}
	if err := accumulator.addInventory(first); err != nil {
		t.Fatalf("exact aggregate bound rejected: %v", err)
	}
	second := authorityLineInventoryRow{
		Path: "docs/b.md", Bytes: 1, SHA256: strings.Repeat("1", 64),
	}
	if err := accumulator.addInventory(second); err == nil ||
		!strings.Contains(err.Error(), "bytes") {
		t.Fatalf("aggregate cap plus one accepted: %v", err)
	}
}

func TestAuthorityLineStreamingCaptureRejectsPostReadMutation(t *testing.T) {
	dir := t.TempDir()
	writeFile(t, dir, "docs/input.md", "stable\n")
	reader, err := newAuthorityLineRepositoryReader(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer reader.close()
	prior := authorityLineTestDuringCapture
	authorityLineTestDuringCapture = func(path string) {
		if path == "docs/input.md" {
			writeFile(t, dir, path, "changed\n")
		}
	}
	t.Cleanup(func() { authorityLineTestDuringCapture = prior })
	cfg := lineConfig{
		Max: 100, Strict: true,
		Authority: &authorityLineBindings{
			rows: map[string]map[int]authorityLineBinding{}, wholeFiles: map[string]string{},
		},
	}
	if _, _, _, err := reader.captureInventory("docs/input.md", 64, cfg); err == nil ||
		!strings.Contains(err.Error(), "substitution") {
		t.Fatalf("post-read mutation accepted: %v", err)
	}
}

func TestAuthorityLineRootDirectoryReplayHasIndependentOffsets(t *testing.T) {
	dir := t.TempDir()
	writeFile(t, dir, "docs/input.md", "stable\n")
	reader, err := newAuthorityLineRepositoryReader(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer reader.close()
	first, _, err := reader.readDirectory(".")
	if err != nil {
		t.Fatal(err)
	}
	second, _, err := reader.readDirectory(".")
	if err != nil {
		t.Fatal(err)
	}
	if len(first) == 0 || !reflect.DeepEqual(first, second) {
		t.Fatalf("root directory replay differs: first=%#v second=%#v", first, second)
	}
}

func TestAuthorityLineStreamingManifestMatchesLegacyPreimage(t *testing.T) {
	root := authorityLineFileIdentity{Dev: 1, Ino: 2}
	directory := authorityLineDirectoryRow{
		Path: "docs", Identity: authorityLineFileIdentity{Dev: 3, Ino: 4},
	}
	raw := []byte("x\n")
	row := authorityLineInventoryRow{
		Path: "docs/input.md", AncestorPaths: []string{"docs"},
		Directories: []authorityLineDirectoryRow{directory},
		Identity:    authorityLineFileIdentity{Dev: 5, Ino: 6, Size: uint64(len(raw))},
		Bytes:       uint64(len(raw)), SHA256: sha256Hex(raw), Role: "MAINTAINED_FILE",
	}
	inventory := authorityLineInventory{
		Rows:        []authorityLineInventoryRow{row},
		Directories: []authorityLineDirectoryRow{directory},
	}
	got, err := authorityLineTransactionManifestSHA256(
		root, map[string]authorityLineCapture{}, inventory,
	)
	if err != nil {
		t.Fatal(err)
	}
	want := legacyInventoryManifestDigestForTest(t, root, row)
	if got != want {
		t.Fatalf("streaming manifest = %s; legacy preimage = %s", got, want)
	}

	mutated := inventory
	mutated.Rows = append([]authorityLineInventoryRow(nil), inventory.Rows...)
	mutated.Rows[0].Identity.Ino++
	if authorityLineInventoryEqual(inventory, mutated) {
		t.Fatal("inventory identity mutation compared equal")
	}
}

func legacyInventoryManifestDigestForTest(
	t *testing.T,
	root authorityLineFileIdentity,
	row authorityLineInventoryRow,
) string {
	t.Helper()
	buffer := bytes.NewBufferString(authorityLineTransactionManifestDomain)
	if err := authorityLineManifestWriteIdentity(buffer, root); err != nil {
		t.Fatal(err)
	}
	if err := binary.Write(buffer, binary.BigEndian, uint32(len(row.Directories))); err != nil {
		t.Fatal(err)
	}
	for _, directory := range row.Directories {
		if err := authorityLineManifestWriteString(buffer, directory.Path); err != nil {
			t.Fatal(err)
		}
		if err := authorityLineManifestWriteIdentity(buffer, directory.Identity); err != nil {
			t.Fatal(err)
		}
	}
	if err := binary.Write(buffer, binary.BigEndian, uint32(1)); err != nil {
		t.Fatal(err)
	}
	if err := authorityLineManifestWriteString(buffer, row.Path); err != nil {
		t.Fatal(err)
	}
	if err := authorityLineManifestWriteString(buffer, "INVENTORY"); err != nil {
		t.Fatal(err)
	}
	if err := binary.Write(
		buffer, binary.BigEndian, uint32(len(row.AncestorPaths)),
	); err != nil {
		t.Fatal(err)
	}
	for _, ancestor := range row.AncestorPaths {
		if err := authorityLineManifestWriteString(buffer, ancestor); err != nil {
			t.Fatal(err)
		}
	}
	if err := authorityLineManifestWriteIdentity(buffer, row.Identity); err != nil {
		t.Fatal(err)
	}
	if err := binary.Write(buffer, binary.BigEndian, row.Bytes); err != nil {
		t.Fatal(err)
	}
	digest, err := hex.DecodeString(row.SHA256)
	if err != nil || len(digest) != sha256.Size {
		t.Fatalf("invalid test digest: %v", err)
	}
	if _, err := buffer.Write(digest); err != nil {
		t.Fatal(err)
	}
	return sha256Hex(buffer.Bytes())
}
