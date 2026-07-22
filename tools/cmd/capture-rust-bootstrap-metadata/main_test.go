package main

import (
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"os"
	"os/exec"
	"sort"
	"strings"
	"testing"

	"tetra_language/tools/internal/v1roadmapexec/canonical"
)

func TestCaptureRustBootstrapMetadataExactProfile(t *testing.T) {
	inputs := metadataFixture(t)
	result := runMetadataHelper(t, "HOST_I", inputs)
	if result.err != nil {
		t.Fatalf("command failed: %v stderr=%s receipt=%s", result.err, result.stderr, result.receipt)
	}
	var receipt map[string]any
	if err := json.Unmarshal(result.receipt, &receipt); err != nil {
		t.Fatal(err)
	}
	if receipt["schema"] != rustMetadataSchema || receipt["result"] != "PASS" || receipt["failure"] != nil {
		t.Fatalf("unexpected receipt result: %#v", receipt)
	}
	for _, field := range []string{"source_row", "source_tree", "tree_replay", "stage0_binding", "vendored_closure", "patch_set"} {
		binding, ok := receipt[field].(map[string]any)
		if !ok || binding["schema"] != objectBindingSchema || binding["binding_id"] == "" {
			t.Fatalf("%s is not a complete ObjectBindingV1: %#v", field, receipt[field])
		}
		if _, ok := binding["bytes"].(float64); !ok {
			t.Fatalf("%s.bytes is not numeric: %#v", field, binding["bytes"])
		}
	}
	tree := receipt["source_tree"].(map[string]any)
	replay := receipt["tree_replay"].(map[string]any)
	if tree["object_id"] != replay["object_id"] {
		t.Fatalf("independent tree replay disagrees: tree=%v replay=%v", tree["object_id"], replay["object_id"])
	}
	digestSet := receipt["source_digest_set"].(map[string]any)
	if digestSet["row_count"] != float64(6) || len(digestSet["rows"].([]any)) != 6 {
		t.Fatalf("incomplete source digest set: %#v", digestSet)
	}
	withoutID := cloneMap(t, receipt)
	delete(withoutID, "receipt_id")
	if receipt["receipt_id"] != testObjectID(t, "tetra.release.rust-metadata-receipt.v1", withoutID) {
		t.Fatal("receipt_id does not bind the complete RFC 8785 body")
	}
}

func TestCaptureRustBootstrapMetadataRejectsStage0TreeMismatch(t *testing.T) {
	inputs := metadataFixture(t)
	var stage0 map[string]any
	if err := json.Unmarshal(inputs[3], &stage0); err != nil {
		t.Fatal(err)
	}
	stage0["source_tree"] = cloneMap(t, stage0["source_tree"].(map[string]any))
	stage0["source_tree"].(map[string]any)["source_tree_id"] = strings.Repeat("f", 64)
	delete(stage0, "binding_id")
	stage0["binding_id"] = testObjectID(t, "tetra.release.rust-stage0-binding.v1", stage0)
	inputs[3] = testCanonical(t, stage0)
	result := runMetadataHelper(t, "HOST_A", inputs)
	if result.err == nil {
		t.Fatal("mismatched stage0 tree accepted")
	}
	var failure map[string]any
	if err := json.Unmarshal(result.receipt, &failure); err != nil {
		t.Fatalf("failure receipt: %v (%q)", err, result.receipt)
	}
	if failure["failure_class"] != "RUST_STAGE0_MISMATCH" || failure["schema"] != failureReceiptSchema {
		t.Fatalf("wrong failure receipt: %#v", failure)
	}
}

type metadataHelperResult struct {
	receipt []byte
	stderr  string
	err     error
}

func runMetadataHelper(t *testing.T, site string, inputs [6][]byte) metadataHelperResult {
	t.Helper()
	files := make([]*os.File, 0, 7)
	for index, input := range inputs {
		file, err := os.CreateTemp(t.TempDir(), "metadata-input")
		if err != nil {
			t.Fatal(err)
		}
		if _, err := file.Write(input); err != nil {
			t.Fatal(err)
		}
		if _, err := file.Seek(0, 0); err != nil {
			t.Fatal(err)
		}
		files = append(files, file)
		t.Cleanup(func() { _ = file.Close() })
		_ = index
	}
	receiptFile, err := os.CreateTemp(t.TempDir(), "metadata-receipt")
	if err != nil {
		t.Fatal(err)
	}
	files = append(files, receiptFile)
	t.Cleanup(func() { _ = receiptFile.Close() })
	command := exec.Command(os.Args[0], "-test.run=TestCaptureRustBootstrapMetadataHelper", "--",
		"--site="+site, "--source-row-fd=3", "--tree-manifest-fd=4", "--tree-replay-fd=5",
		"--stage0-binding-fd=6", "--vendored-closure-fd=7", "--patch-set-fd=8",
		"--receipt-fd=9", "--expected-source-id=SL-RUST-1_97_1")
	command.Env = append(os.Environ(), "TETRA_METADATA_HELPER=1")
	command.ExtraFiles = files
	var stderr strings.Builder
	command.Stderr = &stderr
	err = command.Run()
	receipt, _ := os.ReadFile(receiptFile.Name())
	return metadataHelperResult{receipt: receipt, stderr: stderr.String(), err: err}
}

func TestCaptureRustBootstrapMetadataHelper(t *testing.T) {
	if os.Getenv("TETRA_METADATA_HELPER") != "1" {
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

func metadataFixture(t *testing.T) [6][]byte {
	signature := authRow(t, 1, "AUTH-RUST-1971-SIGNATURE", "SIGNATURE", 801,
		"14553bf89b963f1d1f0a92413b91510ed43f8d50c68fe665763747d815022017")
	authentication := []any{
		authRow(t, 0, "AUTH-RUST-1971-MANIFEST", "MANIFEST", 845916, "03569b1886ceb5c05276b50c8431ab111de944cd6140fe1fa7d821dd8e0f29cf"),
		signature,
		authRow(t, 2, "AUTH-RUST-RELEASE-KEY", "KEY", 5326, "e54b09a439647e006b4831eec9785cbaaf3e07ab371c3a6ee6a68e1bdb9fbc6b"),
		authRow(t, 3, "SL-RUST-1_97_1", "SOURCE_ARCHIVE", 242787896, "0ed06fdaffd4722a7702e0b4eebfafc897ab8f513e8e1b247cdd7e5c6df6ded2"),
		authRow(t, 4, "AUTH-RUST-1971-SIDECAR", "SIDECAR", 90, "42bbd1473d90ff4c54f831ece8e0dae15b7d83c0a5f918a3e274fc780040b503"),
	}
	source := map[string]any{
		"ordinal": 0, "source_id": "SL-RUST-1_97_1", "kind": "ARCHIVE", "project": "rust", "version": "1.97.1",
		"filename": "rustc-1.97.1-src.tar.xz", "initial_origin": "https://static.rust-lang.org",
		"initial_path": "/dist/2026-07-16/rustc-1.97.1-src.tar.xz", "redirect_count": 0, "redirects": []any{},
		"terminal_host": "static.rust-lang.org", "terminal_path": "/dist/2026-07-16/rustc-1.97.1-src.tar.xz",
		"expected_size": 242787896, "sha256": "0ed06fdaffd4722a7702e0b4eebfafc897ab8f513e8e1b247cdd7e5c6df6ded2",
		"authentication_mode":         "OPENPGP_SIGNED_CHANNEL_MANIFEST_PLUS_SOURCE_SHA256_V1",
		"authentication_object_count": 5, "authentication_objects": authentication,
		"index_origin": "https://static.rust-lang.org", "index_path": "/dist/channel-rust-1.97.1.toml",
		"selected_row_size": 242787896, "selected_row_sha256": "0ed06fdaffd4722a7702e0b4eebfafc897ab8f513e8e1b247cdd7e5c6df6ded2",
		"vcs_repository": "https://github.com/rust-lang/rust", "vcs_ref": "refs/tags/1.97.1",
		"tag_object": "bd3cd8fdf9945e13d317642df03363bfa1b4c30e", "peeled_commit": "8bab26f4f68e0e26f0bb7960be334d5b520ea452",
		"tree":               "80301eeea621f74e1f9eedb2aea738a3c9ffa590",
		"verification_level": "V1_000A_AUTHENTICATED", "direct_consumer_count": 2,
		"direct_consumers": []any{"V1-000B", "V1-000"}, "invalidation_descendant_count": 0, "invalidation_descendants": []any{},
	}
	source["row_id"] = testObjectID(t, "tetra.release.native-bootstrap-source-row.v2", source)
	limits := testLimits(t, "RUST_METADATA_V1")
	nonclaims := testNonclaims(t, []string{"NO_COMPILER_BUILD", "NO_EXTERNAL_PUBLICATION"})
	artifact := map[string]any{"kind": "SOURCE_ARCHIVE", "path": "rustc-1.97.1-src.tar.xz", "bytes": 242787896,
		"sha256": source["sha256"], "producer": "capture-native-bootstrap-sources", "producer_sha256": strings.Repeat("d", 64),
		"input_set_id": strings.Repeat("e", 64), "rust_signature": signature}
	artifact["binding_id"] = testObjectID(t, "tetra.release.artifact-binding.v1", artifact)
	stageRow := map[string]any{"ordinal": 0, "path": "src/stage0", "type": "REGULAR", "mode": 420, "bytes": 54643,
		"sha256": "be7f5a93b78128cb5d81e258261c3103eac251b912c1d59e77425045074d2a49", "link_target": nil, "hardlink_group": nil}
	stageRow["row_id"] = testObjectID(t, "tetra.release.rust-tree-entry-row.v1", stageRow)
	rowsDigest := testOrderedDigest(t, "tetra.release.rust-extracted-tree.v1.ordered-rows", []any{stageRow})
	tree := map[string]any{"schema": rustExtractedTreeSchema, "source_row": source, "archive_binding": artifact,
		"root_name": "rustc-1.97.1-src", "archive_profile": "LARGE_SOURCE_V1", "entry_count": 1,
		"directory_count": 0, "regular_count": 1, "symlink_count": 0, "hardlink_group_count": 0,
		"expanded_bytes": 54643, "rows": []any{stageRow}, "ordered_rows_sha256": rowsDigest,
		"stage0_row": stageRow, "limits": limits, "nonclaims": nonclaims}
	tree["source_tree_id"] = testObjectID(t, "tetra.release.rust-extracted-tree.v1", tree)
	stage0 := map[string]any{"schema": rustStage0Schema, "source_tree": tree, "stage0_path": "src/stage0", "stage0_bytes": 54643,
		"stage0_sha256": stageRow["sha256"], "compiler_version": "1.96.0", "compiler_commit": "ac68faa20c58cbccd01ee7208bf3b6e93a7d7f96",
		"compiler_date": "2026-05-28", "compiler_manifest_sha256": "9af50610e1d82699f78a40b985c9277ae1a2c5a0bec86ae430cfe58832038285",
		"predecessor_source_id": "SL-RUST-1_96_0", "predecessor_source_sha256": "b99ce16cdf0ecfc761b585ac84d131b46733465a02f8ecd0ff2de9713c62ee09",
		"required_predecessor_kind": "SOURCE_BUILT_SAME_CELL_RUST_1_96_0", "limits": limits, "nonclaims": nonclaims}
	stage0["binding_id"] = testObjectID(t, "tetra.release.rust-stage0-binding.v1", stage0)
	vendor := map[string]any{"schema": rustVendorSchema, "source_id": "SL-RUST-1_97_1", "vendor_root": "vendor",
		"package_count": 0, "packages": []any{}, "build_script_count": 0, "build_scripts": []any{}, "checksum_count": 0,
		"checksums": []any{}, "patch_count": 0, "patches": []any{}, "forbidden_lookup_count": 0, "forbidden_lookups": []any{},
		"limits": limits, "nonclaims": nonclaims}
	vendor["closure_id"] = testObjectID(t, "tetra.release.rust-vendored-closure.v1", vendor)
	patches := []any{testPatch(t, 0), testPatch(t, 1), testPatch(t, 2)}
	patchSet := map[string]any{"schema": nativePatchSetSchema, "decision_id": decisionID, "patch_count": 3, "patches": patches,
		"ordered_rows_sha256": testOrderedDigest(t, "tetra.release.native-patch-set.v1.ordered-rows", patches), "limits": limits, "nonclaims": nonclaims}
	patchSet["patch_set_id"] = testObjectID(t, "tetra.release.native-patch-set.v1", patchSet)
	treeBytes := testCanonical(t, tree)
	return [6][]byte{testCanonical(t, source), treeBytes, treeBytes, testCanonical(t, stage0), testCanonical(t, vendor), testCanonical(t, patchSet)}
}

func authRow(t *testing.T, ordinal int, objectID, kind string, bytes int, digest string) map[string]any {
	paths := map[string]string{
		"AUTH-RUST-1971-MANIFEST":  "/dist/channel-rust-1.97.1.toml",
		"AUTH-RUST-1971-SIGNATURE": "/dist/channel-rust-1.97.1.toml.asc",
		"AUTH-RUST-RELEASE-KEY":    "/rust-key.gpg.ascii",
		"SL-RUST-1_97_1":           "/dist/2026-07-16/rustc-1.97.1-src.tar.xz",
		"AUTH-RUST-1971-SIDECAR":   "/dist/2026-07-16/rustc-1.97.1-src.tar.xz.sha256",
	}
	body := map[string]any{"ordinal": ordinal, "object_id": objectID, "kind": kind, "origin": "https://static.rust-lang.org",
		"path": paths[objectID], "bytes": bytes, "sha256": digest, "authority_role": "RUST_RELEASE_AUTHORITY",
		"signer_fingerprint": "108F66205EAEB0AAA8DD5E1C85AB96E6FA1BE5FE", "verification_profile": "OPENPGP_V1"}
	body["row_id"] = testObjectID(t, "tetra.release.authentication-object.v1", body)
	return body
}

func testPatch(t *testing.T, ordinal int) map[string]any {
	paths := []string{
		"tools/native-bootstrap/patches/rust/0001-hermetic-vendor-only.patch",
		"tools/native-bootstrap/patches/rust/0002-reproducible-bootstrap-paths.patch",
		"tools/native-bootstrap/patches/rust/0003-causal-stage0-only.patch",
	}
	contracts := []string{
		"reject every dist, Cargo, Git, LLVM, and network acquisition and accept only the sealed vendored closure",
		"remap every source and build path, sort object and archive generation, and remove wall clock, hostname, random, locale, and host-path influence",
		"remove binary-stage0 acquisition and accept only sealed compiler and Cargo fds from the immediately preceding source-built stage",
	}
	body := map[string]any{"ordinal": ordinal, "path": paths[ordinal],
		"target_stage": "RUST_1_97_1", "bytes": 1, "sha256": strings.Repeat(string(rune('1'+ordinal)), 64),
		"semantic_contract": contracts[ordinal], "positive_test_count": 1, "positive_tests": []any{"POSITIVE"},
		"negative_test_count": 1, "negative_tests": []any{"NEGATIVE"}}
	body["row_id"] = testObjectID(t, "tetra.release.native-patch-row.v1", body)
	return body
}

func testLimits(t *testing.T, kind string) map[string]any {
	body := map[string]any{"schema": limitProfileSchema, "profile_kind": kind, "cpu_max": 1, "wall_seconds": 60,
		"rss_bytes": 268435456, "fd_max": 10, "pids_max": 1, "output_bytes": 16777216, "log_bytes": 65536,
		"instruction_cap": 0, "jobs": 1, "swap_bytes": 0}
	body["limits_id"] = testObjectID(t, "tetra.release.limit-profile.v1", body)
	return body
}

func testNonclaims(t *testing.T, claims []string) map[string]any {
	sort.Strings(claims)
	body := map[string]any{"schema": nonclaimSetSchema, "claim_count": len(claims), "claims": claims,
		"ordered_claims_sha256": testOrderedDigest(t, "tetra.release.nonclaim-set.v1.ordered-rows", anySlice(claims))}
	body["nonclaim_set_id"] = testObjectID(t, "tetra.release.nonclaim-set.v1", body)
	return body
}

func anySlice(values []string) []any {
	result := make([]any, len(values))
	for index := range values {
		result[index] = values[index]
	}
	return result
}

func testOrderedDigest(t *testing.T, domain string, rows []any) string {
	payload := testCanonical(t, rows)
	framed := append([]byte(domain+"\x00"), make([]byte, 8)...)
	binary.BigEndian.PutUint64(framed[len(domain)+1:], uint64(len(payload)))
	framed = append(framed, payload...)
	sum := sha256.Sum256(framed)
	return hex.EncodeToString(sum[:])
}

func testObjectID(t *testing.T, domain string, body map[string]any) string {
	payload := testCanonical(t, body)
	framed := append([]byte(domain+"\x00"), make([]byte, 8)...)
	binary.BigEndian.PutUint64(framed[len(domain)+1:], uint64(len(payload)))
	framed = append(framed, payload...)
	sum := sha256.Sum256(framed)
	return hex.EncodeToString(sum[:])
}

func testCanonical(t *testing.T, value any) []byte {
	encoded, err := json.Marshal(value)
	if err != nil {
		t.Fatal(err)
	}
	result, err := canonical.Canonicalize(encoded)
	if err != nil {
		t.Fatal(err)
	}
	return result
}

func cloneMap(t *testing.T, value map[string]any) map[string]any {
	var clone map[string]any
	if err := json.Unmarshal(testCanonical(t, value), &clone); err != nil {
		t.Fatal(err)
	}
	return clone
}
