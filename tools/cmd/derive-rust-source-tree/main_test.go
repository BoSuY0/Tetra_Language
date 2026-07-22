package main

import (
	"archive/tar"
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func TestNormalizeMemberPath(t *testing.T) {
	tests := []struct {
		name, input, want string
		valid             bool
	}{
		{name: "root row", input: expectedRoot, want: ".", valid: true},
		{name: "member", input: expectedRoot + "/src/stage0", want: "src/stage0", valid: true},
		{name: "wrong root", input: "other/src/stage0"},
		{name: "absolute", input: "/" + expectedRoot + "/src/stage0"},
		{name: "traversal", input: expectedRoot + "/src/../stage0"},
		{name: "empty component", input: expectedRoot + "/src//stage0"},
		{name: "not NFC", input: expectedRoot + "/cafe\u0301"},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			got, err := normalizeMemberPath(test.input)
			if test.valid && (err != nil || got != test.want) {
				t.Fatalf("normalizeMemberPath(%q) = %q, %v", test.input, got, err)
			}
			if !test.valid && err == nil {
				t.Fatalf("normalizeMemberPath(%q) unexpectedly accepted %q", test.input, got)
			}
		})
	}
}

func TestResolveLinkTargetContextually(t *testing.T) {
	got, err := resolveLinkTarget("src/tools/rustfmt/bin/tool", "../../../stage0")
	if err != nil || got != "src/stage0" {
		t.Fatalf("valid contextual target = %q, %v", got, err)
	}
	for _, target := range []string{"/etc/passwd", "../../../../escape", "bad\x00target"} {
		if _, err := resolveLinkTarget("src/link", target); err == nil {
			t.Fatalf("unsafe target %q accepted", target)
		}
	}
}

func TestExactCaseFoldCollisionAllowlist(t *testing.T) {
	paths := make([]string, 0, len(exactCasePairs)*2)
	for _, pair := range exactCasePairs {
		paths = append(paths, pair[0], pair[1])
	}
	if err := validateExactCollisions(paths); err != nil {
		t.Fatalf("exact allowlist rejected: %v", err)
	}
	if err := validateExactCollisions(append(paths, "unexpected/Foo", "unexpected/foo")); err == nil {
		t.Fatal("unrecognized case-fold collision accepted")
	}
}

func TestScanTarAcceptsGNUNameAndRawParentSymlink(t *testing.T) {
	longPath := expectedRoot + "/vendor/" + strings.Repeat("a", 120)
	var raw bytes.Buffer
	writer := tar.NewWriter(&raw)
	writeTarHeader(t, writer, &tar.Header{Name: expectedRoot, Typeflag: tar.TypeDir, Mode: 0755, Format: tar.FormatGNU})
	data := []byte("payload")
	writeTarHeader(t, writer, &tar.Header{Name: longPath, Typeflag: tar.TypeReg, Mode: 0644, Size: int64(len(data)), Format: tar.FormatGNU})
	if _, err := writer.Write(data); err != nil {
		t.Fatal(err)
	}
	writeTarHeader(t, writer, &tar.Header{Name: expectedRoot + "/vendor/link", Typeflag: tar.TypeSymlink, Mode: 0755, Linkname: "../src/stage0", Format: tar.FormatGNU})
	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}
	members, err := scanTar(bytes.NewReader(raw.Bytes()), nil)
	if err != nil {
		t.Fatalf("scanTar rejected valid GNU archive: %v", err)
	}
	if len(members) != 3 || members[0].Path != "." || members[1].Path != strings.TrimPrefix(longPath, expectedRoot+"/") ||
		members[1].SHA256 != sha256Hex(data) || members[2].LinkTarget != "../src/stage0" {
		t.Fatalf("unexpected members: %#v", members)
	}
}

func TestScanTarRejectsHardlink(t *testing.T) {
	var raw bytes.Buffer
	writer := tar.NewWriter(&raw)
	writeTarHeader(t, writer, &tar.Header{Name: expectedRoot + "/hard", Typeflag: tar.TypeLink, Mode: 0644, Linkname: expectedRoot + "/target", Format: tar.FormatGNU})
	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}
	if _, err := scanTar(bytes.NewReader(raw.Bytes()), nil); err == nil || !strings.Contains(err.Error(), "hardlink forbidden") {
		t.Fatalf("hardlink result = %v", err)
	}
}

func TestPAXAndTarNumberMalice(t *testing.T) {
	if _, err := parsePAX([]byte("16 xattr.bad=yes\n")); err == nil {
		t.Fatal("unrecognized PAX key accepted")
	}
	overflow := bytes.Repeat([]byte{0xff}, 12)
	overflow[0] = 0xbf
	if _, err := parseTarNumber(overflow); err == nil {
		t.Fatal("overflowing base-256 tar number accepted")
	}
}

func TestCanonicalValueBoundedExceedsDefaultProfile(t *testing.T) {
	value := map[string]any{"payload": strings.Repeat("x", 17<<20)}
	got := canonicalValueBounded(value, 18<<20)
	if len(got) <= 16<<20 {
		t.Fatalf("bounded canonical payload unexpectedly small: %d", len(got))
	}
}

func TestRequireNewFDPreservesCallerOwnershipAcrossGC(t *testing.T) {
	file := writeTempInput(t, nil)
	for index := 0; index < 100; index++ {
		if err := requireNewFD(int(file.Fd())); err != nil {
			t.Fatal(err)
		}
	}
	runtime.GC()
	if _, err := file.Write([]byte("still-open")); err != nil {
		t.Fatalf("descriptor ownership was lost: %v", err)
	}
}

func TestVerifySourceRowRejectsAuthenticationSubstitution(t *testing.T) {
	raw := sourceFixture()
	if _, err := verifySourceRow(raw); err != nil {
		t.Fatalf("valid frozen source rejected: %v", err)
	}
	var source map[string]any
	if err := json.Unmarshal(raw, &source); err != nil {
		t.Fatal(err)
	}
	objects := source["authentication_objects"].([]any)
	signature := objects[1].(map[string]any)
	signature["sha256"] = strings.Repeat("0", 64)
	signature["row_id"] = objectID("tetra.release.authentication-object.v1", cloneWithout(signature, "row_id"))
	source["row_id"] = objectID("tetra.release.native-bootstrap-source-row.v2", cloneWithout(source, "row_id"))
	if _, err := verifySourceRow(canonicalValue(source)); err == nil {
		t.Fatal("substituted Rust signature accepted")
	}
}

func TestMaterializerRollbackLeavesEmptyRoot(t *testing.T) {
	rootPath := t.TempDir()
	root, err := os.Open(rootPath)
	if err != nil {
		t.Fatal(err)
	}
	defer root.Close()
	m := &materializer{rootFD: int(root.Fd())}
	members := []member{{Path: ".", Type: "DIRECTORY", Mode: 0755}, {Path: "a", Type: "DIRECTORY", Mode: 0755}}
	if err := m.prepareDirectories(members); err != nil {
		t.Fatal(err)
	}
	output, err := m.regularWriter(member{Path: "a/file", Type: "REGULAR", Mode: 0644})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := output.Write([]byte("content")); err != nil {
		t.Fatal(err)
	}
	if err := output.Close(); err != nil {
		t.Fatal(err)
	}
	info, err := os.Stat(filepath.Join(rootPath, "a/file"))
	if err != nil || info.Mode().Perm() != 0644 {
		t.Fatalf("materialized regular mode = %v, %v", info, err)
	}
	symlink := member{Path: "link", Type: "SYMLINK", LinkTarget: "a/file", ResolvedTarget: "a/file"}
	if err := m.createSymlinks([]member{symlink}); err != nil {
		t.Fatal(err)
	}
	if err := m.rollback(); err != nil {
		t.Fatal(err)
	}
	entries, err := root.Readdirnames(-1)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 0 {
		t.Fatalf("rollback left entries: %v", entries)
	}
}

func TestMaterializerRejectsParentInodeExchange(t *testing.T) {
	rootPath := t.TempDir()
	root, err := os.Open(rootPath)
	if err != nil {
		t.Fatal(err)
	}
	defer root.Close()
	m := &materializer{rootFD: int(root.Fd())}
	members := []member{{Path: ".", Type: "DIRECTORY", Mode: 0755}, {Path: "a", Type: "DIRECTORY", Mode: 0755}}
	if err := m.prepareDirectories(members); err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(filepath.Join(rootPath, "a"), filepath.Join(rootPath, "moved")); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(filepath.Join(rootPath, "a"), 0755); err != nil {
		t.Fatal(err)
	}
	if _, err := m.regularWriter(member{Path: "a/file", Type: "REGULAR", Mode: 0644}); err == nil || !strings.Contains(err.Error(), "stat drift") {
		t.Fatalf("parent inode exchange result = %v", err)
	}
}

func TestCommandFailureIsTransactionalAndEmitsV6Receipt(t *testing.T) {
	rootPath := t.TempDir()
	source := writeTempInput(t, sourceFixture())
	archive := writeTempInput(t, []byte("not-the-pinned-archive"))
	root, err := os.Open(rootPath)
	if err != nil {
		t.Fatal(err)
	}
	defer root.Close()
	manifest := writeTempInput(t, nil)
	receipt := writeTempInput(t, nil)
	command := exec.Command(os.Args[0], "-test.run=TestDeriveRustSourceTreeHelper", "--",
		"--source-row-fd=3", "--archive-fd=4", "--output-tree-fd=5", "--manifest-fd=6", "--receipt-fd=7",
		"--expected-source-id="+expectedSourceID, "--expected-root="+expectedRoot, "--archive-profile="+expectedProfile)
	command.Env = append(os.Environ(), "TETRA_DERIVE_RUST_HELPER=1")
	command.ExtraFiles = []*os.File{source, archive, root, manifest, receipt}
	if output, err := command.CombinedOutput(); err == nil || !strings.Contains(string(output), "RUST_TREE_INVALID") {
		t.Fatalf("invalid archive result: err=%v output=%s", err, output)
	}
	if got := readFromStart(t, manifest); len(got) != 0 {
		t.Fatalf("failure left accepting manifest bytes: %d", len(got))
	}
	entries, err := os.ReadDir(rootPath)
	if err != nil || len(entries) != 0 {
		t.Fatalf("failure left tree entries: %v, %v", entries, err)
	}
	var failure map[string]any
	if err := json.Unmarshal(readFromStart(t, receipt), &failure); err != nil {
		t.Fatal(err)
	}
	if failure["decision_id"] != decisionID || failure["failure_class"] != "RUST_TREE_INVALID" || failure["publication_state"] != "NO_PUBLICATION" {
		t.Fatalf("unexpected failure receipt: %#v", failure)
	}
}

func TestRealPinnedRustArchiveReplay(t *testing.T) {
	archivePath := os.Getenv("TETRA_RUST_ARCHIVE")
	if archivePath == "" {
		t.Skip("set TETRA_RUST_ARCHIVE for the 3.49 GiB pinned archive replay")
	}
	replayRoot := os.Getenv("TETRA_RUST_REPLAY_ROOT")
	if replayRoot == "" {
		t.Fatal("TETRA_RUST_REPLAY_ROOT must name a persistent filesystem, not tmpfs")
	}
	treePath, err := os.MkdirTemp(replayRoot, "derive-rust-source-tree-*")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := os.RemoveAll(treePath); err != nil {
			t.Errorf("remove real replay tree: %v", err)
		}
	})
	source := writeTempInput(t, sourceFixture())
	archive, err := os.Open(archivePath)
	if err != nil {
		t.Fatal(err)
	}
	defer archive.Close()
	root, err := os.Open(treePath)
	if err != nil {
		t.Fatal(err)
	}
	defer root.Close()
	manifest := writeTempInput(t, nil)
	receipt := writeTempInput(t, nil)
	command := exec.Command(os.Args[0], "-test.run=TestDeriveRustSourceTreeHelper", "--",
		"--source-row-fd=3", "--archive-fd=4", "--output-tree-fd=5", "--manifest-fd=6", "--receipt-fd=7",
		"--expected-source-id="+expectedSourceID, "--expected-root="+expectedRoot, "--archive-profile="+expectedProfile)
	command.Env = append(os.Environ(), "TETRA_DERIVE_RUST_HELPER=1")
	command.ExtraFiles = []*os.File{source, archive, root, manifest, receipt}
	output, err := command.CombinedOutput()
	if err != nil {
		t.Fatalf("real replay failed: %v\n%s", err, output)
	}
	manifestRaw := readFromStart(t, manifest)
	if outputPath := os.Getenv("TETRA_RUST_MANIFEST_OUT"); outputPath != "" {
		output, err := os.OpenFile(outputPath, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := output.Write(manifestRaw); err != nil {
			_ = output.Close()
			t.Fatal(err)
		}
		if err := output.Sync(); err != nil {
			_ = output.Close()
			t.Fatal(err)
		}
		if err := output.Close(); err != nil {
			t.Fatal(err)
		}
	}
	var value map[string]any
	if err := json.Unmarshal(manifestRaw, &value); err != nil {
		t.Fatal(err)
	}
	if int(value["entry_count"].(float64)) != exactEntries || int(value["symlink_count"].(float64)) != exactSymlinks ||
		int64(value["expanded_bytes"].(float64)) != exactExpandedBytes || value["archive_profile"] != expectedProfile || value["source_tree_id"] == "" {
		t.Fatalf("unexpected real manifest counters/profile")
	}
	rows, ok := value["rows"].([]any)
	if !ok || len(rows) != exactEntries || value["ordered_rows_sha256"] != orderedDigestBounded("tetra.release.rust-extracted-tree.v1.ordered-rows", rows, manifestBytesMax) {
		t.Fatal("real manifest row count or ordered digest mismatch")
	}
	if value["source_tree_id"] != objectIDBounded("tetra.release.rust-extracted-tree.v1", cloneWithout(value, "source_tree_id"), manifestBytesMax) {
		t.Fatal("real manifest source_tree_id mismatch")
	}
	stage, err := os.ReadFile(filepath.Join(treePath, stage0Path))
	if err != nil || int64(len(stage)) != stage0Bytes || sha256Hex(stage) != stage0SHA256 {
		t.Fatalf("materialized stage0 mismatch: bytes=%d digest=%s err=%v", len(stage), sha256Hex(stage), err)
	}
	if got := readFromStart(t, receipt); len(got) != 0 {
		t.Fatalf("success wrote failure receipt: %s", got)
	}
	t.Logf("manifest_bytes=%d source_tree_id=%s", len(manifestRaw), value["source_tree_id"])
}

func TestDeriveRustSourceTreeHelper(t *testing.T) {
	if os.Getenv("TETRA_DERIVE_RUST_HELPER") != "1" {
		return
	}
	separator := 0
	for index, argument := range os.Args {
		if argument == "--" {
			separator = index + 1
			break
		}
	}
	if err := run(os.Args[separator:]); err != nil {
		_, _ = os.Stderr.WriteString(err.Error())
		os.Exit(1)
	}
	os.Exit(0)
}

func sourceFixture() []byte {
	ids := []string{"AUTH-RUST-1971-MANIFEST", "AUTH-RUST-1971-SIGNATURE", "AUTH-RUST-RELEASE-KEY", expectedSourceID, "AUTH-RUST-1971-SIDECAR"}
	kinds := []string{"MANIFEST", "SIGNATURE", "KEY", "SOURCE_ARCHIVE", "SIDECAR"}
	paths := []string{"/dist/channel-rust-1.97.1.toml", "/dist/channel-rust-1.97.1.toml.asc", "/rust-key.gpg.ascii", "/dist/2026-07-16/rustc-1.97.1-src.tar.xz", "/dist/2026-07-16/rustc-1.97.1-src.tar.xz.sha256"}
	sizes := []int64{845916, 801, 5326, archiveBytes, 90}
	digests := []string{"03569b1886ceb5c05276b50c8431ab111de944cd6140fe1fa7d821dd8e0f29cf", "14553bf89b963f1d1f0a92413b91510ed43f8d50c68fe665763747d815022017", "e54b09a439647e006b4831eec9785cbaaf3e07ab371c3a6ee6a68e1bdb9fbc6b", archiveSHA256, "42bbd1473d90ff4c54f831ece8e0dae15b7d83c0a5f918a3e274fc780040b503"}
	objects := make([]any, len(ids))
	for index := range ids {
		row := map[string]any{"ordinal": index, "object_id": ids[index], "kind": kinds[index], "origin": "https://static.rust-lang.org",
			"path": paths[index], "bytes": sizes[index], "sha256": digests[index], "authority_role": "RUST_RELEASE_AUTHORITY",
			"signer_fingerprint": "108F66205EAEB0AAA8DD5E1C85AB96E6FA1BE5FE", "verification_profile": "OPENPGP_V1"}
		row["row_id"] = objectID("tetra.release.authentication-object.v1", row)
		objects[index] = row
	}
	source := map[string]any{"ordinal": 0, "source_id": expectedSourceID, "kind": "ARCHIVE", "project": "rust", "version": "1.97.1",
		"filename": "rustc-1.97.1-src.tar.xz", "initial_origin": "https://static.rust-lang.org", "initial_path": "/dist/2026-07-16/rustc-1.97.1-src.tar.xz",
		"redirect_count": 0, "redirects": []any{}, "terminal_host": "static.rust-lang.org", "terminal_path": "/dist/2026-07-16/rustc-1.97.1-src.tar.xz",
		"expected_size": archiveBytes, "sha256": archiveSHA256, "authentication_mode": "OPENPGP_SIGNED_CHANNEL_MANIFEST_PLUS_SOURCE_SHA256_V1",
		"authentication_object_count": 5, "authentication_objects": objects, "index_origin": "https://static.rust-lang.org", "index_path": "/dist/channel-rust-1.97.1.toml",
		"selected_row_size": archiveBytes, "selected_row_sha256": archiveSHA256, "vcs_repository": "https://github.com/rust-lang/rust", "vcs_ref": "refs/tags/1.97.1",
		"tag_object": "bd3cd8fdf9945e13d317642df03363bfa1b4c30e", "peeled_commit": "8bab26f4f68e0e26f0bb7960be334d5b520ea452", "tree": "80301eeea621f74e1f9eedb2aea738a3c9ffa590",
		"verification_level": "V1_000A_AUTHENTICATED", "direct_consumer_count": 2, "direct_consumers": []any{"V1-000B", "V1-000"},
		"invalidation_descendant_count": 0, "invalidation_descendants": []any{}}
	source["row_id"] = objectID("tetra.release.native-bootstrap-source-row.v2", source)
	return canonicalValue(source)
}

func writeTarHeader(t *testing.T, writer *tar.Writer, header *tar.Header) {
	t.Helper()
	if err := writer.WriteHeader(header); err != nil {
		t.Fatal(err)
	}
}

func sha256Hex(value []byte) string {
	sum := sha256.Sum256(value)
	return hex.EncodeToString(sum[:])
}

func writeTempInput(t *testing.T, value []byte) *os.File {
	t.Helper()
	file, err := os.CreateTemp(t.TempDir(), "fd-input-*")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = file.Close() })
	if len(value) > 0 {
		if _, err := file.Write(value); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := file.Seek(0, io.SeekStart); err != nil {
		t.Fatal(err)
	}
	return file
}

func readFromStart(t *testing.T, file *os.File) []byte {
	t.Helper()
	if _, err := file.Seek(0, io.SeekStart); err != nil {
		t.Fatal(err)
	}
	value, err := io.ReadAll(file)
	if err != nil {
		t.Fatal(err)
	}
	return value
}
