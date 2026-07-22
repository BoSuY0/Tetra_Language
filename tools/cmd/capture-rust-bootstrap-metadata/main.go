package main

import (
	"bytes"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"sort"
	"strconv"
	"strings"

	"tetra_language/internal/strictjson"
	"tetra_language/tools/internal/v1roadmapexec/canonical"
)

const (
	// V6 changes accepting/failure authority while preserving the V3 patch-set
	// command ABI; only extractor row 4 changes argv in the successor registry.
	decisionID              = "TD-010F-A8-PRODUCT-CAPSULE-V10"
	patchSetDecisionID      = "TD-010F-A8-PRODUCT-CAPSULE-V3"
	expectedRustSourceID    = "SL-RUST-1_97_1"
	commandRowID            = "c6dfb846b33abe41562994d9fb28a5a06f2771780474c6c5a5c24e0910108537"
	rustMetadataSchema      = "https://tetra-lang.org/schemas/release/rust-metadata-receipt.v1.schema.json"
	objectBindingSchema     = "https://tetra-lang.org/schemas/release/object-binding.v1.schema.json"
	failureReceiptSchema    = "https://tetra-lang.org/schemas/release/failure-receipt.v1.schema.json"
	rustExtractedTreeSchema = "https://tetra-lang.org/schemas/release/rust-extracted-tree.v1.schema.json"
	rustStage0Schema        = "https://tetra-lang.org/schemas/release/rust-stage0-binding.v1.schema.json"
	rustVendorSchema        = "https://tetra-lang.org/schemas/release/rust-vendored-closure.v1.schema.json"
	nativePatchSetSchema    = "https://tetra-lang.org/schemas/release/native-patch-set.v1.schema.json"
	sourceDigestSetSchema   = "https://tetra-lang.org/schemas/release/source-digest-set.v1.schema.json"
	limitProfileSchema      = "https://tetra-lang.org/schemas/release/limit-profile.v1.schema.json"
	nonclaimSetSchema       = "https://tetra-lang.org/schemas/release/nonclaim-set.v1.schema.json"
	metadataInputLimit      = 256 << 20
	metadataOutputLimit     = 16 << 20
	rustArchiveSHA256       = "0ed06fdaffd4722a7702e0b4eebfafc897ab8f513e8e1b247cdd7e5c6df6ded2"
	rustSignatureSHA256     = "14553bf89b963f1d1f0a92413b91510ed43f8d50c68fe665763747d815022017"
	rustSignatureObjectID   = "AUTH-RUST-1971-SIGNATURE"
	rustStage0SHA256        = "be7f5a93b78128cb5d81e258261c3103eac251b912c1d59e77425045074d2a49"
	rustTreeProfile         = "RUST_1_97_1_SOURCE_V2"
	rustTreeEntryCount      = 323914
	rustTreeDirectoryCount  = 42427
	rustTreeRegularCount    = 281339
	rustTreeSymlinkCount    = 148
	rustTreeHardlinkGroups  = 0
)

type options struct {
	site, expectedSourceID                         string
	sourceFD, treeFD, replayFD, stage0FD, vendorFD int
	patchFD, receiptFD                             int
}

type classifiedError struct {
	class string
	cause error
}

func (err classifiedError) Error() string { return err.class + ": " + err.cause.Error() }
func (err classifiedError) Unwrap() error { return err.cause }

type document struct {
	raw       []byte
	canonical []byte
	value     map[string]any
	objectID  string
}

type inputSpec struct {
	role, path, objectKind string
	document               document
}

func run(args []string) error {
	o, err := parseOptions(args)
	if err != nil {
		return err
	}
	rawInputs := make([][]byte, 6)
	for index, fd := range []int{o.sourceFD, o.treeFD, o.replayFD, o.stage0FD, o.vendorFD, o.patchFD} {
		rawInputs[index], err = readBoundedFD(fd, metadataInputLimit)
		if err != nil {
			return emitFailure(o, rawInputs, "RUST_TREE_INVALID", errors.New("sealed input descriptor unreadable"))
		}
	}
	receipt, buildErr := buildMetadataReceipt(o, rawInputs)
	if buildErr != nil {
		class := "RUST_TREE_INVALID"
		var classified classifiedError
		if errors.As(buildErr, &classified) {
			class = classified.class
		}
		return emitFailure(o, rawInputs, class, buildErr)
	}
	if len(receipt) > metadataOutputLimit {
		return emitFailure(o, rawInputs, "RUST_TREE_INVALID", errors.New("metadata receipt exceeds output limit"))
	}
	return writeNewFD(o.receiptFD, receipt)
}

func parseOptions(args []string) (options, error) {
	flags := flag.NewFlagSet("capture-rust-bootstrap-metadata", flag.ContinueOnError)
	flags.SetOutput(io.Discard)
	var o options
	flags.StringVar(&o.site, "site", "", "")
	flags.IntVar(&o.sourceFD, "source-row-fd", -1, "")
	flags.IntVar(&o.treeFD, "tree-manifest-fd", -1, "")
	flags.IntVar(&o.replayFD, "tree-replay-fd", -1, "")
	flags.IntVar(&o.stage0FD, "stage0-binding-fd", -1, "")
	flags.IntVar(&o.vendorFD, "vendored-closure-fd", -1, "")
	flags.IntVar(&o.patchFD, "patch-set-fd", -1, "")
	flags.IntVar(&o.receiptFD, "receipt-fd", -1, "")
	flags.StringVar(&o.expectedSourceID, "expected-source-id", "", "")
	if err := flags.Parse(args); err != nil || flags.NArg() != 0 {
		return o, errors.New("NATIVE_SCHEMA_MISMATCH: invalid argument grammar")
	}
	if (o.site != "HOST_I" && o.site != "HOST_A") || o.sourceFD != 3 || o.treeFD != 4 || o.replayFD != 5 ||
		o.stage0FD != 6 || o.vendorFD != 7 || o.patchFD != 8 || o.receiptFD != 9 || o.expectedSourceID != expectedRustSourceID {
		return o, errors.New("NATIVE_SCHEMA_MISMATCH: descriptor profile mismatch")
	}
	return o, nil
}

func buildMetadataReceipt(o options, rawInputs [][]byte) ([]byte, error) {
	source, signature, err := verifySourceRow(rawInputs[0])
	if err != nil {
		return nil, classifiedError{"RUST_TREE_INVALID", err}
	}
	tree, err := verifyTree(rawInputs[1], source)
	if err != nil {
		return nil, classifiedError{"RUST_TREE_INVALID", err}
	}
	replay, err := verifyTree(rawInputs[2], source)
	if err != nil {
		return nil, classifiedError{"RUST_TREE_INVALID", err}
	}
	if !bytes.Equal(tree.canonical, replay.canonical) || tree.objectID != replay.objectID {
		return nil, classifiedError{"RUST_TREE_INVALID", errors.New("independent tree replay differs")}
	}
	stage0, err := verifyStage0(rawInputs[3], tree)
	if err != nil {
		return nil, classifiedError{"RUST_STAGE0_MISMATCH", err}
	}
	vendor, err := verifyVendor(rawInputs[4])
	if err != nil {
		return nil, classifiedError{"RUST_VENDOR_CLOSURE_MISMATCH", err}
	}
	patchSet, err := verifyPatchSet(rawInputs[5])
	if err != nil {
		return nil, classifiedError{"RUST_PATCH_SET_MISMATCH", err}
	}
	inputs := []inputSpec{
		{"SOURCE_ROW", "native-bootstrap-source-row.v2.json", "SOURCE_ROW", source},
		{"TREE", "rust-1.97.1-tree.v1.json", "TREE", tree},
		{"REPLAY", "rust-tree-replay.v1.json", "REPLAY", replay},
		{"STAGE0", "rust-1.97.1-stage0.v1.json", "STAGE0", stage0},
		{"VENDOR", "rust-vendored-closure.v1.json", "VENDOR", vendor},
		{"PATCH_SET", "native-patch-set.v1.json", "PATCH_SET", patchSet},
	}
	bindings := make(map[string]map[string]any, len(inputs))
	rows := make([]any, 0, len(inputs))
	for _, input := range inputs {
		bindings[input.role] = objectBinding(input, signature)
		rows = append(rows, sourceDigestRow(input))
	}
	sort.Slice(rows, func(left, right int) bool {
		a := rows[left].(map[string]any)
		b := rows[right].(map[string]any)
		if a["role"].(string) != b["role"].(string) {
			return a["role"].(string) < b["role"].(string)
		}
		return a["path"].(string) < b["path"].(string)
	})
	for index, rawRow := range rows {
		row := rawRow.(map[string]any)
		delete(row, "row_id")
		row["ordinal"] = index
		row["row_id"] = objectID("tetra.release.source-digest-row.v1", row)
	}
	digestSet := map[string]any{
		"schema": sourceDigestSetSchema, "decision_id": decisionID, "rust_signature": signature,
		"row_count": len(rows), "rows": rows,
		"ordered_rows_sha256": orderedDigest("tetra.release.source-digest-set.v1.ordered-rows", rows),
	}
	digestSet["set_id"] = objectID("tetra.release.source-digest-set.v1", digestSet)
	limits := limitProfile("RUST_METADATA_V1")
	nonclaims := nonclaimSet([]string{"NO_COMPILER_BUILD", "NO_EXTERNAL_PUBLICATION", "NO_HOST_QUALIFICATION", "NO_PRODUCT_QUALIFICATION"})
	body := map[string]any{
		"schema": rustMetadataSchema, "decision_id": decisionID, "site": o.site,
		"source_row": bindings["SOURCE_ROW"], "source_tree": bindings["TREE"], "tree_replay": bindings["REPLAY"],
		"stage0_binding": bindings["STAGE0"], "vendored_closure": bindings["VENDOR"], "patch_set": bindings["PATCH_SET"],
		"source_digest_set": digestSet, "result": "PASS", "failure": nil,
		"limits": limits, "nonclaims": nonclaims,
	}
	body["receipt_id"] = objectID("tetra.release.rust-metadata-receipt.v1", body)
	return canonicalValue(body), nil
}

func verifySourceRow(raw []byte) (document, map[string]any, error) {
	keys := words("ordinal source_id kind project version filename initial_origin initial_path redirect_count redirects terminal_host terminal_path expected_size sha256 authentication_mode authentication_object_count authentication_objects index_origin index_path selected_row_size selected_row_sha256 vcs_repository vcs_ref tag_object peeled_commit tree verification_level direct_consumer_count direct_consumers invalidation_descendant_count invalidation_descendants row_id")
	doc, err := parseDocument(raw, keys, "row_id", "tetra.release.native-bootstrap-source-row.v2", "")
	if err != nil {
		return document{}, nil, err
	}
	if stringField(doc.value, "source_id") != expectedRustSourceID || stringField(doc.value, "project") != "rust" ||
		stringField(doc.value, "version") != "1.97.1" || stringField(doc.value, "filename") != "rustc-1.97.1-src.tar.xz" ||
		stringField(doc.value, "initial_origin") != "https://static.rust-lang.org" ||
		stringField(doc.value, "initial_path") != "/dist/2026-07-16/rustc-1.97.1-src.tar.xz" ||
		intField(doc.value, "redirect_count") != 0 || stringField(doc.value, "terminal_host") != "static.rust-lang.org" ||
		stringField(doc.value, "terminal_path") != "/dist/2026-07-16/rustc-1.97.1-src.tar.xz" ||
		intField(doc.value, "expected_size") != 242787896 || stringField(doc.value, "sha256") != rustArchiveSHA256 ||
		intField(doc.value, "selected_row_size") != 242787896 || stringField(doc.value, "selected_row_sha256") != rustArchiveSHA256 ||
		stringField(doc.value, "vcs_repository") != "https://github.com/rust-lang/rust" || stringField(doc.value, "vcs_ref") != "refs/tags/1.97.1" ||
		stringField(doc.value, "tag_object") != "bd3cd8fdf9945e13d317642df03363bfa1b4c30e" ||
		stringField(doc.value, "peeled_commit") != "8bab26f4f68e0e26f0bb7960be334d5b520ea452" ||
		stringField(doc.value, "tree") != "80301eeea621f74e1f9eedb2aea738a3c9ffa590" ||
		stringField(doc.value, "verification_level") != "V1_000A_AUTHENTICATED" ||
		stringField(doc.value, "authentication_mode") != "OPENPGP_SIGNED_CHANNEL_MANIFEST_PLUS_SOURCE_SHA256_V1" {
		return document{}, nil, errors.New("frozen Rust source identity mismatch")
	}
	redirects, redirectsOK := arrayField(doc.value, "redirects")
	consumers, consumersOK := arrayField(doc.value, "direct_consumers")
	descendants, descendantsOK := arrayField(doc.value, "invalidation_descendants")
	if !redirectsOK || len(redirects) != 0 || !consumersOK || len(consumers) != 2 || consumers[0] != "V1-000B" || consumers[1] != "V1-000" ||
		intField(doc.value, "direct_consumer_count") != 2 || !descendantsOK || intField(doc.value, "invalidation_descendant_count") != len(descendants) {
		return document{}, nil, errors.New("frozen Rust source dependency closure mismatch")
	}
	objects, ok := arrayField(doc.value, "authentication_objects")
	if !ok || len(objects) != 5 || intField(doc.value, "authentication_object_count") != 5 {
		return document{}, nil, errors.New("Rust authentication closure mismatch")
	}
	expectedIDs := []string{"AUTH-RUST-1971-MANIFEST", rustSignatureObjectID, "AUTH-RUST-RELEASE-KEY", expectedRustSourceID, "AUTH-RUST-1971-SIDECAR"}
	expectedOrigins := []string{"https://static.rust-lang.org", "https://static.rust-lang.org", "https://static.rust-lang.org", "https://static.rust-lang.org", "https://static.rust-lang.org"}
	expectedPaths := []string{"/dist/channel-rust-1.97.1.toml", "/dist/channel-rust-1.97.1.toml.asc", "/rust-key.gpg.ascii", "/dist/2026-07-16/rustc-1.97.1-src.tar.xz", "/dist/2026-07-16/rustc-1.97.1-src.tar.xz.sha256"}
	expectedBytes := []int{845916, 801, 5326, 242787896, 90}
	expectedDigests := []string{
		"03569b1886ceb5c05276b50c8431ab111de944cd6140fe1fa7d821dd8e0f29cf",
		rustSignatureSHA256,
		"e54b09a439647e006b4831eec9785cbaaf3e07ab371c3a6ee6a68e1bdb9fbc6b",
		rustArchiveSHA256,
		"42bbd1473d90ff4c54f831ece8e0dae15b7d83c0a5f918a3e274fc780040b503",
	}
	var signature map[string]any
	for index, value := range objects {
		object, ok := value.(map[string]any)
		if !ok {
			return document{}, nil, errors.New("authentication object is not an object")
		}
		verified, err := verifyNested(object, words("ordinal object_id kind origin path bytes sha256 authority_role signer_fingerprint verification_profile row_id"), "row_id", "tetra.release.authentication-object.v1")
		if err != nil || intField(verified, "ordinal") != index || stringField(verified, "object_id") != expectedIDs[index] ||
			stringField(verified, "origin") != expectedOrigins[index] || stringField(verified, "path") != expectedPaths[index] ||
			intField(verified, "bytes") != expectedBytes[index] || stringField(verified, "sha256") != expectedDigests[index] {
			return document{}, nil, errors.New("authentication object identity mismatch")
		}
		if index == 1 {
			if stringField(verified, "sha256") != rustSignatureSHA256 || intField(verified, "bytes") != 801 {
				return document{}, nil, errors.New("Rust signature identity mismatch")
			}
			signature = verified
		}
	}
	if signature == nil {
		return document{}, nil, errors.New("Rust signature absent")
	}
	return doc, signature, nil
}

func verifyTree(raw []byte, source document) (document, error) {
	keys := words("schema source_row archive_binding root_name archive_profile entry_count directory_count regular_count symlink_count hardlink_group_count expanded_bytes rows ordered_rows_sha256 stage0_row limits nonclaims source_tree_id")
	doc, err := parseDocument(raw, keys, "source_tree_id", "tetra.release.rust-extracted-tree.v1", rustExtractedTreeSchema)
	if err != nil {
		return document{}, err
	}
	embedded, ok := mapField(doc.value, "source_row")
	if !ok || !equalCanonical(embedded, source.value) {
		return document{}, errors.New("tree source row mismatch")
	}
	authentication, _ := arrayField(source.value, "authentication_objects")
	signature, _ := authentication[1].(map[string]any)
	archive, ok := mapField(doc.value, "archive_binding")
	if !ok {
		return document{}, errors.New("tree archive binding absent")
	}
	archive, err = verifyNested(archive, words("kind path bytes sha256 producer producer_sha256 input_set_id rust_signature binding_id"), "binding_id", "tetra.release.artifact-binding.v1")
	if err != nil || stringField(archive, "kind") != "SOURCE_ARCHIVE" || stringField(archive, "path") != "rustc-1.97.1-src.tar.xz" ||
		intField(archive, "bytes") != 242787896 || stringField(archive, "sha256") != rustArchiveSHA256 || !equalCanonical(archive["rust_signature"], signature) {
		return document{}, errors.New("tree archive binding mismatch")
	}
	rows, ok := arrayField(doc.value, "rows")
	if !ok {
		return document{}, errors.New("tree rows absent")
	}
	if err := validateRustTreeProfile(doc.value, len(rows)); err != nil {
		return document{}, fmt.Errorf("tree counter or profile mismatch: %w", err)
	}
	var priorPath string
	var expandedBytes int
	var stageFromRows map[string]any
	var directoryCount, regularCount, symlinkCount, hardlinkCount int
	for index, rawRow := range rows {
		row, ok := rawRow.(map[string]any)
		if !ok {
			return document{}, errors.New("tree row is not an object")
		}
		row, err = verifyNested(row, words("ordinal path type mode bytes sha256 link_target hardlink_group row_id"), "row_id", "tetra.release.rust-tree-entry-row.v1")
		if err != nil || intField(row, "ordinal") != index || (index > 0 && stringField(row, "path") <= priorPath) {
			return document{}, errors.New("tree row identity or order mismatch")
		}
		priorPath = stringField(row, "path")
		switch stringField(row, "type") {
		case "REGULAR":
			if !isSHA256(stringField(row, "sha256")) || row["link_target"] != nil || row["hardlink_group"] != nil {
				return document{}, errors.New("regular tree row union mismatch")
			}
			expandedBytes += intField(row, "bytes")
			regularCount++
		case "DIRECTORY":
			if intField(row, "bytes") != 0 || row["sha256"] != nil || row["link_target"] != nil || row["hardlink_group"] != nil {
				return document{}, errors.New("directory tree row union mismatch")
			}
			directoryCount++
		case "SYMLINK":
			if intField(row, "bytes") != 0 || row["sha256"] != nil || stringField(row, "link_target") == "" || row["hardlink_group"] != nil {
				return document{}, errors.New("symlink tree row union mismatch")
			}
			symlinkCount++
		case "HARDLINK":
			if intField(row, "bytes") != 0 || row["sha256"] != nil || row["link_target"] != nil || intField(row, "hardlink_group") <= 0 {
				return document{}, errors.New("hardlink tree row union mismatch")
			}
			hardlinkCount++
		default:
			return document{}, errors.New("unknown tree row type")
		}
		if stringField(row, "path") == "src/stage0" {
			stageFromRows = row
		}
	}
	if err := validateRustTreeObservedCounts(directoryCount, regularCount, symlinkCount, hardlinkCount); err != nil {
		return document{}, err
	}
	if stringField(doc.value, "ordered_rows_sha256") != orderedDigest("tetra.release.rust-extracted-tree.v1.ordered-rows", rows) ||
		intField(doc.value, "expanded_bytes") != expandedBytes {
		return document{}, errors.New("tree ordered digest or byte total mismatch")
	}
	stage, ok := mapField(doc.value, "stage0_row")
	if !ok || stringField(stage, "path") != "src/stage0" || intField(stage, "bytes") != 54643 || stringField(stage, "sha256") != rustStage0SHA256 {
		return document{}, errors.New("tree stage0 row mismatch")
	}
	if stageFromRows == nil || !equalCanonical(stage, stageFromRows) {
		return document{}, errors.New("tree stage0 row is not the complete ordered member")
	}
	return doc, nil
}

func validateRustTreeProfile(value map[string]any, rowCount int) error {
	if stringField(value, "root_name") != "rustc-1.97.1-src" ||
		stringField(value, "archive_profile") != rustTreeProfile ||
		intField(value, "entry_count") != rustTreeEntryCount || rowCount != rustTreeEntryCount ||
		intField(value, "directory_count") != rustTreeDirectoryCount ||
		intField(value, "regular_count") != rustTreeRegularCount ||
		intField(value, "symlink_count") != rustTreeSymlinkCount ||
		intField(value, "hardlink_group_count") != rustTreeHardlinkGroups {
		return errors.New("terminal Rust tree profile mismatch")
	}
	return nil
}

func validateRustTreeObservedCounts(directories, regular, symlinks, hardlinks int) error {
	if directories != rustTreeDirectoryCount || regular != rustTreeRegularCount ||
		symlinks != rustTreeSymlinkCount || hardlinks != 0 {
		return errors.New("observed terminal Rust tree type counts mismatch")
	}
	return nil
}

func verifyStage0(raw []byte, tree document) (document, error) {
	keys := words("schema source_tree stage0_path stage0_bytes stage0_sha256 compiler_version compiler_commit compiler_date compiler_manifest_sha256 predecessor_source_id predecessor_source_sha256 required_predecessor_kind limits nonclaims binding_id")
	doc, err := parseDocument(raw, keys, "binding_id", "tetra.release.rust-stage0-binding.v1", rustStage0Schema)
	if err != nil {
		return document{}, err
	}
	embedded, ok := mapField(doc.value, "source_tree")
	if !ok || !equalCanonical(embedded, tree.value) || stringField(doc.value, "stage0_path") != "src/stage0" ||
		intField(doc.value, "stage0_bytes") != 54643 || stringField(doc.value, "stage0_sha256") != rustStage0SHA256 ||
		stringField(doc.value, "compiler_version") != "1.96.0" || stringField(doc.value, "compiler_commit") != "ac68faa20c58cbccd01ee7208bf3b6e93a7d7f96" ||
		stringField(doc.value, "compiler_date") != "2026-05-28" || stringField(doc.value, "compiler_manifest_sha256") != "9af50610e1d82699f78a40b985c9277ae1a2c5a0bec86ae430cfe58832038285" ||
		stringField(doc.value, "predecessor_source_id") != "SL-RUST-1_96_0" ||
		stringField(doc.value, "predecessor_source_sha256") != "b99ce16cdf0ecfc761b585ac84d131b46733465a02f8ecd0ff2de9713c62ee09" ||
		stringField(doc.value, "required_predecessor_kind") != "SOURCE_BUILT_SAME_CELL_RUST_1_96_0" {
		return document{}, errors.New("stage0 binding does not bind the frozen tree and predecessor")
	}
	return doc, nil
}

func verifyVendor(raw []byte) (document, error) {
	keys := words("schema source_id vendor_root package_count packages build_script_count build_scripts checksum_count checksums patch_count patches forbidden_lookup_count forbidden_lookups limits nonclaims closure_id")
	doc, err := parseDocument(raw, keys, "closure_id", "tetra.release.rust-vendored-closure.v1", rustVendorSchema)
	if err != nil {
		return document{}, err
	}
	if stringField(doc.value, "source_id") != expectedRustSourceID || stringField(doc.value, "vendor_root") != "vendor" {
		return document{}, errors.New("vendored closure source mismatch")
	}
	for _, pair := range [][2]string{{"package_count", "packages"}, {"build_script_count", "build_scripts"}, {"checksum_count", "checksums"}, {"patch_count", "patches"}, {"forbidden_lookup_count", "forbidden_lookups"}} {
		values, ok := arrayField(doc.value, pair[1])
		if !ok || intField(doc.value, pair[0]) != len(values) {
			return document{}, errors.New("vendored closure count mismatch")
		}
	}
	return doc, nil
}

func verifyPatchSet(raw []byte) (document, error) {
	keys := words("schema decision_id patch_count patches ordered_rows_sha256 limits nonclaims patch_set_id")
	doc, err := parseDocument(raw, keys, "patch_set_id", "tetra.release.native-patch-set.v1", nativePatchSetSchema)
	if err != nil {
		return document{}, err
	}
	patches, ok := arrayField(doc.value, "patches")
	if !ok || len(patches) != 3 || intField(doc.value, "patch_count") != 3 || stringField(doc.value, "decision_id") != patchSetDecisionID {
		return document{}, errors.New("patch set cardinality or decision mismatch")
	}
	expectedPaths := []string{
		"tools/native-bootstrap/patches/rust/0001-hermetic-vendor-only.patch",
		"tools/native-bootstrap/patches/rust/0002-reproducible-bootstrap-paths.patch",
		"tools/native-bootstrap/patches/rust/0003-causal-stage0-only.patch",
	}
	expectedContracts := []string{
		"reject every dist, Cargo, Git, LLVM, and network acquisition and accept only the sealed vendored closure",
		"remap every source and build path, sort object and archive generation, and remove wall clock, hostname, random, locale, and host-path influence",
		"remove binary-stage0 acquisition and accept only sealed compiler and Cargo fds from the immediately preceding source-built stage",
	}
	for index, rawPatch := range patches {
		patch, ok := rawPatch.(map[string]any)
		if !ok {
			return document{}, errors.New("patch row is not an object")
		}
		patch, err = verifyNested(patch, words("ordinal path target_stage bytes sha256 semantic_contract positive_test_count positive_tests negative_test_count negative_tests row_id"), "row_id", "tetra.release.native-patch-row.v1")
		positive, positiveOK := arrayField(patch, "positive_tests")
		negative, negativeOK := arrayField(patch, "negative_tests")
		if err != nil || intField(patch, "ordinal") != index || stringField(patch, "path") != expectedPaths[index] ||
			stringField(patch, "semantic_contract") != expectedContracts[index] || intField(patch, "bytes") <= 0 || !isSHA256(stringField(patch, "sha256")) ||
			!positiveOK || len(positive) == 0 || intField(patch, "positive_test_count") != len(positive) ||
			!negativeOK || len(negative) == 0 || intField(patch, "negative_test_count") != len(negative) ||
			!sortedUniqueStrings(positive) || !sortedUniqueStrings(negative) {
			return document{}, errors.New("patch row is not materialized")
		}
	}
	if stringField(doc.value, "ordered_rows_sha256") != orderedDigest("tetra.release.native-patch-set.v1.ordered-rows", patches) {
		return document{}, errors.New("patch ordered digest mismatch")
	}
	return doc, nil
}

func parseDocument(raw []byte, keys []string, idKey, domain, schema string) (document, error) {
	if err := strictjson.Validate(raw, metadataJSONLimits()); err != nil {
		return document{}, err
	}
	canonicalRaw, err := canonical.CanonicalizeBounded(raw, metadataInputLimit)
	if err != nil {
		return document{}, err
	}
	decoder := json.NewDecoder(bytes.NewReader(canonicalRaw))
	decoder.UseNumber()
	var value map[string]any
	if err := decoder.Decode(&value); err != nil {
		return document{}, err
	}
	if !hasExactKeys(value, keys) {
		return document{}, errors.New("object field closure mismatch")
	}
	if schema != "" && stringField(value, "schema") != schema {
		return document{}, errors.New("schema URI mismatch")
	}
	id := stringField(value, idKey)
	if !isSHA256(id) {
		return document{}, errors.New("outer object ID encoding mismatch")
	}
	body := cloneWithout(value, idKey)
	if objectID(domain, body) != id {
		return document{}, errors.New("outer object ID mismatch")
	}
	return document{raw: raw, canonical: canonicalRaw, value: value, objectID: id}, nil
}

func verifyNested(value map[string]any, keys []string, idKey, domain string) (map[string]any, error) {
	raw := canonicalValue(value)
	doc, err := parseDocument(raw, keys, idKey, domain, "")
	if err != nil {
		return nil, err
	}
	return doc.value, nil
}

func objectBinding(input inputSpec, signature map[string]any) map[string]any {
	sum := sha256.Sum256(input.document.raw)
	body := map[string]any{
		"object_kind": input.objectKind, "schema": objectBindingSchema, "object_id": input.document.objectID,
		"path": input.path, "bytes": len(input.document.raw), "sha256": hex.EncodeToString(sum[:]), "rust_signature": signature,
	}
	body["binding_id"] = objectID("tetra.release.object-binding.v1", body)
	return body
}

func sourceDigestRow(input inputSpec) map[string]any {
	sum := sha256.Sum256(input.document.raw)
	return map[string]any{
		"ordinal": 0, "role": input.role, "path": input.path, "bytes": len(input.document.raw),
		"sha256": hex.EncodeToString(sum[:]), "object_id": input.document.objectID,
	}
}

func emitFailure(o options, inputs [][]byte, class string, cause error) error {
	if o.receiptFD != 9 {
		return fmt.Errorf("%s: %w", class, cause)
	}
	diagnostic := canonicalValue(map[string]any{"failure": class, "message": cause.Error()})
	if len(diagnostic) > 65536 {
		diagnostic = canonicalValue(map[string]any{"failure": class, "message": "diagnostic truncated"})
	}
	diagnosticSum := sha256.Sum256(diagnostic)
	inputHasher := sha256.New()
	for _, input := range inputs {
		var length [8]byte
		binary.BigEndian.PutUint64(length[:], uint64(len(input)))
		_, _ = inputHasher.Write(length[:])
		_, _ = inputHasher.Write(input)
	}
	executable, _ := os.ReadFile("/proc/self/exe")
	producerSum := sha256.Sum256(executable)
	limits := limitProfile("RUST_METADATA_V1")
	nonclaims := nonclaimSet([]string{"NO_COMPILER_BUILD", "NO_EXTERNAL_PUBLICATION", "NO_PRODUCT_QUALIFICATION"})
	body := map[string]any{
		"schema": failureReceiptSchema, "decision_id": decisionID, "producer": "capture-rust-bootstrap-metadata",
		"producer_sha256": hex.EncodeToString(producerSum[:]), "command_row_id": commandRowID,
		"attempt_id": hex.EncodeToString(diagnosticSum[:]), "failure_class": class, "exit_status": 1,
		"input_set_id": hex.EncodeToString(inputHasher.Sum(nil)), "diagnostic_bytes": len(diagnostic),
		"diagnostic_sha256": hex.EncodeToString(diagnosticSum[:]), "publication_state": "NO_PUBLICATION",
		"limits": limits, "nonclaims": nonclaims,
	}
	body["receipt_id"] = objectID("tetra.release.failure-receipt.v1", body)
	if err := writeNewFD(o.receiptFD, canonicalValue(body)); err != nil {
		return fmt.Errorf("%s: failure receipt: %w", class, err)
	}
	return fmt.Errorf("%s: %w", class, cause)
}

func readBoundedFD(fd, limit int) ([]byte, error) {
	file := os.NewFile(uintptr(fd), "fd-"+strconv.Itoa(fd))
	if file == nil {
		return nil, errors.New("invalid descriptor")
	}
	if _, err := file.Seek(0, io.SeekStart); err != nil {
		return nil, err
	}
	data, err := io.ReadAll(io.LimitReader(file, int64(limit)+1))
	if err != nil {
		return nil, err
	}
	if len(data) > limit {
		return nil, errors.New("descriptor byte limit exceeded")
	}
	return data, nil
}

func metadataJSONLimits() strictjson.Limits {
	return strictjson.Limits{
		MaxInputBytes:  metadataInputLimit,
		MaxDepth:       256,
		MaxArrayItems:  1_000_000,
		MaxObjectKeys:  100_000,
		MaxValues:      4_000_000,
		MaxStringBytes: 16 << 20,
	}
}

func writeNewFD(fd int, data []byte) error {
	file := os.NewFile(uintptr(fd), "fd-"+strconv.Itoa(fd))
	if file == nil {
		return errors.New("invalid output descriptor")
	}
	info, err := file.Stat()
	if err != nil {
		return err
	}
	if info.Size() != 0 {
		return errors.New("output descriptor is not new")
	}
	if _, err := file.Write(data); err != nil {
		return err
	}
	return file.Sync()
}

func canonicalValue(value any) []byte {
	raw, err := json.Marshal(value)
	if err != nil {
		panic(err)
	}
	result, err := canonical.Canonicalize(raw)
	if err != nil {
		panic(err)
	}
	return result
}

func objectID(domain string, body map[string]any) string {
	payload := canonicalValue(body)
	framed := append([]byte(domain+"\x00"), make([]byte, 8)...)
	binary.BigEndian.PutUint64(framed[len(domain)+1:], uint64(len(payload)))
	framed = append(framed, payload...)
	sum := sha256.Sum256(framed)
	return hex.EncodeToString(sum[:])
}

func orderedDigest(domain string, rows []any) string {
	payload := canonicalValue(rows)
	framed := append([]byte(domain+"\x00"), make([]byte, 8)...)
	binary.BigEndian.PutUint64(framed[len(domain)+1:], uint64(len(payload)))
	framed = append(framed, payload...)
	sum := sha256.Sum256(framed)
	return hex.EncodeToString(sum[:])
}

func limitProfile(kind string) map[string]any {
	body := map[string]any{
		"schema": limitProfileSchema, "profile_kind": kind, "cpu_max": 1, "wall_seconds": 60,
		"rss_bytes": 536870912, "fd_max": 10, "pids_max": 1, "output_bytes": metadataOutputLimit,
		"log_bytes": 65536, "instruction_cap": 0, "jobs": 1, "swap_bytes": 0,
	}
	body["limits_id"] = objectID("tetra.release.limit-profile.v1", body)
	return body
}

func nonclaimSet(claims []string) map[string]any {
	sort.Strings(claims)
	rows := make([]any, len(claims))
	for index := range claims {
		rows[index] = claims[index]
	}
	body := map[string]any{
		"schema": nonclaimSetSchema, "claim_count": len(claims), "claims": claims,
		"ordered_claims_sha256": orderedDigest("tetra.release.nonclaim-set.v1.ordered-rows", rows),
	}
	body["nonclaim_set_id"] = objectID("tetra.release.nonclaim-set.v1", body)
	return body
}

func hasExactKeys(value map[string]any, keys []string) bool {
	if len(value) != len(keys) {
		return false
	}
	for _, key := range keys {
		if _, ok := value[key]; !ok {
			return false
		}
	}
	return true
}

func words(value string) []string { return strings.Fields(value) }

func stringField(value map[string]any, key string) string {
	result, _ := value[key].(string)
	return result
}

func intField(value map[string]any, key string) int {
	switch number := value[key].(type) {
	case json.Number:
		result, err := strconv.ParseInt(string(number), 10, 64)
		if err == nil && result >= 0 && result <= 9007199254740991 {
			return int(result)
		}
	case float64:
		return int(number)
	case int:
		return number
	}
	return -1
}

func arrayField(value map[string]any, key string) ([]any, bool) {
	result, ok := value[key].([]any)
	return result, ok
}

func mapField(value map[string]any, key string) (map[string]any, bool) {
	result, ok := value[key].(map[string]any)
	return result, ok
}

func cloneWithout(value map[string]any, key string) map[string]any {
	clone := make(map[string]any, len(value)-1)
	for current, child := range value {
		if current != key {
			clone[current] = child
		}
	}
	return clone
}

func equalCanonical(left, right any) bool {
	return bytes.Equal(canonicalValue(left), canonicalValue(right))
}

func isSHA256(value string) bool {
	if len(value) != 64 || strings.ToLower(value) != value {
		return false
	}
	_, err := hex.DecodeString(value)
	return err == nil
}

func sortedUniqueStrings(values []any) bool {
	prior := ""
	for index, value := range values {
		text, ok := value.(string)
		if !ok || text == "" || (index > 0 && text <= prior) {
			return false
		}
		prior = text
	}
	return true
}

func main() {
	if err := run(os.Args[1:]); err != nil {
		_, _ = fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
