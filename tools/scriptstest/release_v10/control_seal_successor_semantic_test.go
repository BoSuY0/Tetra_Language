package release_v10

import (
	"bytes"
	"compress/zlib"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"tetra_language/tools/internal/releasefixture"
)

const successorSemanticU64Ref = "roadmap-execution-kernel#/$defs/SemanticU64"

func TestControlSealSuccessorSemanticChecker(t *testing.T) {
	root := controlSealReplayRoot(t)
	checker := filepath.Join(
		root, "scripts", "release", "v1_0", "verify-control-seal-successor.py",
	)
	cmd := exec.Command("python3", checker, "--root", root, "--self-test", "--json")
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("successor semantic checker failed: %v\n%s", err, out)
	}
	var report struct {
		Status              string   `json:"status"`
		SemanticU64Fields   int      `json:"semantic_u64_fields"`
		ActivationBytes     int      `json:"activation_bytes"`
		ActivationChanges   int      `json:"activation_mutation_count"`
		RawBundleBytes      int      `json:"raw_bundle_bytes"`
		BundleABIChanges    int      `json:"bundle_contract_mutation_count"`
		OFDPairRows         int      `json:"ofd_pair_rows"`
		OFDRowMutations     int      `json:"ofd_row_mutation_count"`
		L1FieldMutations    int      `json:"l1_field_mutation_count"`
		DeclaredOutputCount int      `json:"declared_transaction_output_count"`
		EqualityRuleCount   int      `json:"equality_rule_count"`
		RawLogicalBytes     int      `json:"raw_logical_bytes"`
		RawBundleSHA256     string   `json:"raw_bundle_sha256"`
		RawRootSHA256       string   `json:"raw_evidence_root_sha256"`
		ExternalMutations   int      `json:"external_mutation_count"`
		MutationCodes       []string `json:"mutation_codes"`
	}
	if err := json.Unmarshal(out, &report); err != nil {
		t.Fatalf("decode successor checker report: %v\n%s", err, out)
	}
	if report.Status != "PASS" {
		t.Fatalf("successor checker status = %q, want PASS", report.Status)
	}
	if report.SemanticU64Fields != 37 || report.ActivationBytes != 384 ||
		report.ActivationChanges != 4 {
		t.Fatalf("successor scalar/activation facts drifted: %#v", report)
	}
	if report.RawBundleBytes != 3444736 || report.OFDPairRows != 66 ||
		report.OFDRowMutations != 66 || report.L1FieldMutations != 296 ||
		report.BundleABIChanges != 5 {
		t.Fatalf("successor bundle/OFD facts drifted: %#v", report)
	}
	if report.DeclaredOutputCount != 16 {
		t.Fatalf(
			"successor transaction boundary = %d, want 16",
			report.DeclaredOutputCount,
		)
	}
	if report.EqualityRuleCount != 84 || report.RawLogicalBytes != 1102305 ||
		report.ExternalMutations != 17 {
		t.Fatalf("successor equality/logical facts drifted: %#v", report)
	}
	if report.RawBundleSHA256 !=
		"d521ba6b23272961c988d4ef3fb4270fef97311034556352e6b86a9a964e3932" {
		t.Fatalf("raw bundle golden SHA-256 drifted: %s", report.RawBundleSHA256)
	}
	if report.RawRootSHA256 !=
		"246d50ae4bc115a068c5df1de8b01615069fb39fbeba77061c62fafb15d48fb7" {
		t.Fatalf("raw-root golden SHA-256 drifted: %s", report.RawRootSHA256)
	}
	wantCodes := []string{
		"CSE2001_LAUNCH_RECEIPT",
		"CSE2002_PROCESS_IDENTITY",
		"CSE2003_DESCRIPTOR_OFD",
		"CSE2004_RESULT_SEAL_LIFECYCLE",
		"CSE2005_RAW_BUNDLE_ABI",
		"CSE2006_RAW_BUNDLE_DIGEST",
		"CSE2007_EQUALITY_EDGE",
		"CSE2008_MAPPING_RANGE",
		"CSE2009_RAW_ROOT_CYCLE",
		"CSE2010_GOLDEN_DRIFT",
	}
	if !reflect.DeepEqual(report.MutationCodes, wantCodes) {
		t.Fatalf("mutation codes = %#v, want %#v", report.MutationCodes, wantCodes)
	}
}

func TestControlSealSuccessorRawBundleIndependentOracle(t *testing.T) {
	root := repoRoot(t)
	corpus := filepath.Join(
		root, "tools", "scriptstest", "release_v10", "testdata", "control_seal_v2",
	)
	compressed := decodeControlSealHexFile(
		t,
		filepath.Join(corpus, "raw-bundle-v1.zlib.hex"),
	)
	compressedReader := bytes.NewReader(compressed)
	reader, err := zlib.NewReader(compressedReader)
	if err != nil {
		t.Fatalf("open B1 zlib vector: %v", err)
	}
	raw, err := io.ReadAll(reader)
	if err != nil {
		t.Fatalf("inflate B1 vector: %v", err)
	}
	if err := reader.Close(); err != nil {
		t.Fatalf("close B1 zlib vector: %v", err)
	}
	if compressedReader.Len() != 0 {
		t.Fatalf("B1 zlib vector has %d trailing bytes", compressedReader.Len())
	}
	if len(raw) != 3444736 || string(raw[:8]) != "T4CSRAW1" {
		t.Fatalf("B1 header bytes/magic = %d/%q", len(raw), raw[:8])
	}
	if binary.LittleEndian.Uint32(raw[8:12]) != 1 ||
		binary.LittleEndian.Uint32(raw[12:16]) != 4096 ||
		binary.LittleEndian.Uint64(raw[16:24]) != uint64(len(raw)) {
		t.Fatal("B1 ABI/header/size drifted")
	}
	if got := hex.EncodeToString(raw[432:464]); got !=
		"a4bc0ee7695f85135e048748080ec3b2eb66c869a9ad07bd9454f57c13aa955c" {
		t.Fatalf("B1 contract digest = %s", got)
	}
	c2Raw := mustReadControlSealFile(t, filepath.Join(corpus, "c2-v2.golden.jcs"))
	c2Digest := sha256.Sum256(c2Raw)
	if !bytes.Equal(raw[144:176], c2Digest[:]) {
		t.Fatal("B1 C2 digest is not the exact external C2 bytes")
	}
	type bundleRow struct {
		kind     uint32
		encoding uint32
		offset   uint64
		slot     uint64
		name     string
	}
	rows := []bundleRow{
		{1, 2, 3182592, 65536, "L1"},
		{2, 1, 2105344, 4096, "M1"},
		{3, 2, 3248128, 65536, "S2"},
		{4, 2, 3313664, 65536, "E1"},
		{5, 2, 3379200, 65536, "X2"},
		{6, 3, 8192, 1048576, "MAPS1"},
		{7, 3, 1056768, 1048576, "MAPS2"},
		{8, 1, 2109440, 4096, "CONTROL1"},
		{9, 1, 2113536, 4096, "EVIDENCE1"},
		{10, 1, 2117632, 528384, "PLAN1"},
		{11, 1, 2646016, 4096, "CONTROL2"},
		{12, 1, 2650112, 4096, "EVIDENCE2"},
		{13, 1, 2654208, 528384, "PLAN2"},
	}
	expected := map[string][]byte{
		"L1": mustReadControlSealFile(t, filepath.Join(corpus, "l1-v1.golden.jcs")),
		"M1": decodeControlSealHexFile(t, filepath.Join(corpus, "m1-v1.hex")),
		"S2": mustReadControlSealFile(t, filepath.Join(corpus, "s2-v2.golden.jcs")),
		"E1": mustReadControlSealFile(t, filepath.Join(corpus, "e1-v1.golden.jcs")),
		"X2": mustReadControlSealFile(t, filepath.Join(corpus, "x2-v2.golden.jcs")),
	}
	maps := []byte("00101000-00102000 r--p 00000000 00:00 0 [tetra-control]\n")
	expected["MAPS1"] = maps
	expected["MAPS2"] = maps
	for _, entry := range []struct {
		name  string
		bytes int
	}{
		{"CONTROL1", 4096},
		{"EVIDENCE1", 4096},
		{"PLAN1", 528384},
		{"CONTROL2", 4096},
		{"EVIDENCE2", 4096},
		{"PLAN2", 528384},
	} {
		seed := sha256.Sum256([]byte(entry.name))
		repeated := bytes.Repeat(seed[:], (entry.bytes+len(seed)-1)/len(seed))
		expected[entry.name] = repeated[:entry.bytes]
	}
	contentDigests := make([][]byte, 0, len(rows))
	var logicalTotal uint64
	for index, row := range rows {
		rowOffset := 512 + index*96
		kind := binary.LittleEndian.Uint32(raw[rowOffset : rowOffset+4])
		encoding := binary.LittleEndian.Uint32(raw[rowOffset+4 : rowOffset+8])
		offset := binary.LittleEndian.Uint64(raw[rowOffset+8 : rowOffset+16])
		slot := binary.LittleEndian.Uint64(raw[rowOffset+16 : rowOffset+24])
		logical := binary.LittleEndian.Uint64(raw[rowOffset+24 : rowOffset+32])
		if kind != row.kind || encoding != row.encoding || offset != row.offset ||
			slot != row.slot {
			t.Fatalf("B1 row %d layout drifted", index)
		}
		payload := expected[row.name]
		if logical != uint64(len(payload)) {
			t.Fatalf("B1 %s logical = %d, want %d", row.name, logical, len(payload))
		}
		content := raw[offset : offset+logical]
		if !bytes.Equal(content, payload) {
			t.Fatalf("B1 %s payload differs from external vector", row.name)
		}
		digest := sha256.Sum256(content)
		stored := raw[rowOffset+32 : rowOffset+64]
		if !bytes.Equal(stored, digest[:]) {
			t.Fatalf("B1 %s content digest mismatch", row.name)
		}
		if !allControlSealZero(raw[offset+logical : offset+slot]) {
			t.Fatalf("B1 %s padding is nonzero", row.name)
		}
		contentDigests = append(contentDigests, append([]byte(nil), stored...))
		logicalTotal += logical
	}
	if binary.LittleEndian.Uint64(raw[64:72]) != logicalTotal {
		t.Fatalf("B1 logical total = %d", logicalTotal)
	}
	containerDigest := sha256.Sum256(raw[4096:3182592])
	if !bytes.Equal(raw[400:432], containerDigest[:]) {
		t.Fatal("B1 snapshot-container digest mismatch")
	}
	bundleDigest := sha256.Sum256(raw)
	if got := hex.EncodeToString(bundleDigest[:]); got !=
		"d521ba6b23272961c988d4ef3fb4270fef97311034556352e6b86a9a964e3932" {
		t.Fatalf("B1 SHA-256 = %s", got)
	}
	rootHash := sha256.New()
	rootHash.Write([]byte("tetra.control-seal.raw-root.v2\x00"))
	rootHash.Write(bundleDigest[:])
	var scalar [12]byte
	binary.LittleEndian.PutUint64(scalar[0:8], uint64(len(raw)))
	binary.LittleEndian.PutUint32(scalar[8:12], uint32(len(rows)))
	rootHash.Write(scalar[:])
	for _, digest := range contentDigests {
		rootHash.Write(digest)
	}
	if got := hex.EncodeToString(rootHash.Sum(nil)); got !=
		"246d50ae4bc115a068c5df1de8b01615069fb39fbeba77061c62fafb15d48fb7" {
		t.Fatalf("B1 raw-root SHA-256 = %s", got)
	}
}

func TestControlSealSuccessorHistoricalCorpusIsSelfContained(t *testing.T) {
	root := repoRoot(t)
	corpus := filepath.Join(
		root, "tools", "scriptstest", "release_v10", "testdata", "control_seal_v2",
	)
	chainPath := filepath.Join(corpus, "semantic-chain-v2.golden.json")
	chainRaw := mustReadControlSealFile(t, chainPath)
	if !json.Valid(chainRaw) {
		t.Fatal("semantic-chain-v2.golden.json is not valid JSON")
	}

	manifestRaw := mustReadControlSealFile(
		t,
		filepath.Join(corpus, "golden-manifest-v1.json"),
	)
	var manifest struct {
		Files map[string]string `json:"files"`
	}
	if err := json.Unmarshal(manifestRaw, &manifest); err != nil {
		t.Fatalf("decode control-seal golden manifest: %v", err)
	}
	for name, want := range manifest.Files {
		payload := mustReadControlSealFile(t, filepath.Join(corpus, name))
		got := sha256.Sum256(payload)
		if hex.EncodeToString(got[:]) != want {
			t.Fatalf("manifest digest for %s is stale", name)
		}
	}

	compressed := decodeControlSealHexFile(
		t,
		filepath.Join(corpus, "raw-bundle-v1.zlib.hex"),
	)
	reader, err := zlib.NewReader(bytes.NewReader(compressed))
	if err != nil {
		t.Fatalf("open B1 zlib vector: %v", err)
	}
	bundle, err := io.ReadAll(reader)
	if err != nil {
		t.Fatalf("inflate B1 vector: %v", err)
	}
	if err := reader.Close(); err != nil {
		t.Fatalf("close B1 zlib vector: %v", err)
	}
	if len(bundle) != 3444736 {
		t.Fatalf("B1 bytes = %d, want 3444736", len(bundle))
	}
	var chain struct {
		AuthoritySourceSHA256 map[string]string `json:"authority_source_sha256"`
	}
	if err := json.Unmarshal(chainRaw, &chain); err != nil {
		t.Fatalf("decode historical authority snapshot: %v", err)
	}
	wantM1Type, err := hex.DecodeString(
		chain.AuthoritySourceSHA256["docs/architecture/execution_kernel_memrt_binding_v1.md"],
	)
	if err != nil || len(wantM1Type) != sha256.Size {
		t.Fatal("historical memrt authority digest is malformed")
	}
	const m1RowTypeOffset = 512 + 96 + 64
	if !bytes.Equal(bundle[m1RowTypeOffset:m1RowTypeOffset+32], wantM1Type) {
		t.Fatal("B1 M1 type digest does not bind its historical authority snapshot")
	}
}

func decodeControlSealHexFile(t *testing.T, path string) []byte {
	t.Helper()
	raw := mustReadControlSealFile(t, path)
	decoded, err := hex.DecodeString(strings.Join(strings.Fields(string(raw)), ""))
	if err != nil {
		t.Fatalf("decode %s: %v", path, err)
	}
	return decoded
}

func mustReadControlSealFile(t *testing.T, path string) []byte {
	t.Helper()
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return raw
}

func allControlSealZero(raw []byte) bool {
	for _, value := range raw {
		if value != 0 {
			return false
		}
	}
	return true
}

func TestControlSealSuccessorExternalReplay(t *testing.T) {
	args := controlSealExternalReplayArgs(t)
	cmd := exec.Command("python3", args...)
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("external successor replay failed: %v\n%s", err, out)
	}
	var report struct {
		Status             string `json:"status"`
		InputArtifactCount int    `json:"input_artifact_count"`
		SchemaValidCount   int    `json:"schema_valid_artifact_count"`
		ExternalReplay     bool   `json:"external_replay"`
		AuthorityMode      string `json:"authority_mode"`
		PromotionEligible  bool   `json:"promotion_eligible"`
	}
	if err := json.Unmarshal(out, &report); err != nil {
		t.Fatalf("decode external replay report: %v\n%s", err, out)
	}
	if report.Status != "PASS" || !report.ExternalReplay {
		t.Fatalf("external replay did not pass: %#v", report)
	}
	if report.InputArtifactCount != 10 || report.SchemaValidCount != 7 {
		t.Fatalf("external replay coverage drifted: %#v", report)
	}
	if report.AuthorityMode != "HISTORICAL_NONPROMOTABLE" ||
		report.PromotionEligible {
		t.Fatalf("historical replay gained current authority: %#v", report)
	}
}

func TestControlSealSuccessorHistoricalMutationCorpusIsImmutable(t *testing.T) {
	cases := []struct {
		name string
		code string
	}{
		{"l1_jcs_trailing_lf", "CSE2001_LAUNCH_RECEIPT"},
		{"l1_jcs_noncanonical_order", "CSE2001_LAUNCH_RECEIPT"},
		{"l1_jcs_duplicate_key", "CSE2001_LAUNCH_RECEIPT"},
		{"l1_jcs_bom", "CSE2001_LAUNCH_RECEIPT"},
		{"l1_jcs_float_integer", "CSE2001_LAUNCH_RECEIPT"},
		{"l1_jcs_invalid_utf8", "CSE2001_LAUNCH_RECEIPT"},
		{"candidate_executable_substitution", "CSE2002_PROCESS_IDENTITY"},
		{"ofd_invented_descriptor_matrix", "CSE2003_DESCRIPTOR_OFD"},
		{"lifecycle_device_cross_substitution", "CSE2004_RESULT_SEAL_LIFECYCLE"},
		{"raw_bundle_magic_flip", "CSE2005_RAW_BUNDLE_ABI"},
		{"raw_bundle_payload_flip", "CSE2006_RAW_BUNDLE_DIGEST"},
		{"raw_bundle_m1_type_stale", "CSE2007_EQUALITY_EDGE"},
		{"coherent_transform_substitution", "CSE2007_EQUALITY_EDGE"},
		{"attacker_chosen_equality_table", "CSE2007_EQUALITY_EDGE"},
		{"mapping_runtime_overlap", "CSE2008_MAPPING_RANGE"},
		{"raw_root_descendant_cycle", "CSE2009_RAW_ROOT_CYCLE"},
		{"schema_pin_substitution", "CSE2010_GOLDEN_DRIFT"},
	}
	for _, test := range cases {
		t.Run(test.name, func(t *testing.T) {
			args := append(controlSealExternalReplayArgs(t), "--mutation", test.name)
			cmd := exec.Command("python3", args...)
			out, err := cmd.CombinedOutput()
			if err == nil {
				t.Fatalf("external mutation was accepted:\n%s", out)
			}
			if !strings.Contains(
				string(out),
				"historical replay is immutable and does not accept mutations",
			) {
				t.Fatalf("historical mutation %s returned %q", test.code, out)
			}
		})
	}
}

func controlSealReplayRoot(t *testing.T) string {
	t.Helper()
	root := releasefixture.Root(t, "roadmap")
	releasefixture.Copy(t, repoRoot(t), root,
		"docs/architecture/seccomp_policy_compiler_v1.md",
		"docs/architecture/linux_x64_control_flow_security_profile_v1.md",
		"docs/architecture/execution_kernel_v1.md",
		"docs/architecture/execution_kernel_memrt_binding_v1.md",
		"tools/scriptstest/release_v10/control_seal_successor_semantic_test.go",
		".workflow/tetra-v1-roadmap-ultra-rearchitecture/decisions/ADR-CONTROL-SEAL-EVIDENCE-V1.md",
	)
	corpus := "tools/scriptstest/release_v10/testdata/control_seal_v2"
	source := os.DirFS(filepath.Join(repoRoot(t), corpus))
	if err := os.CopyFS(filepath.Join(root, corpus), source); err != nil {
		t.Fatal(err)
	}
	target := filepath.Join(root, "scripts/release/v1_0/verify-control-seal-successor.py")
	if err := copyFile("testdata/verify-control-seal-successor.py", target, 0o600); err != nil {
		t.Fatal(err)
	}
	return root
}

func controlSealExternalReplayArgs(t *testing.T) []string {
	t.Helper()
	root := controlSealReplayRoot(t)
	corpus := filepath.Join(
		root, "tools", "scriptstest", "release_v10", "testdata", "control_seal_v2",
	)
	checker := filepath.Join(
		root, "scripts", "release", "v1_0", "verify-control-seal-successor.py",
	)
	return []string{
		checker,
		"--root", root,
		"--historical-replay",
		"--c2", filepath.Join(corpus, "c2-v2.golden.jcs"),
		"--l1", filepath.Join(corpus, "l1-v1.golden.jcs"),
		"--s2", filepath.Join(corpus, "s2-v2.golden.jcs"),
		"--e1", filepath.Join(corpus, "e1-v1.golden.jcs"),
		"--x2", filepath.Join(corpus, "x2-v2.golden.jcs"),
		"--y1", filepath.Join(corpus, "y1-v1.golden.jcs"),
		"--v2", filepath.Join(corpus, "v2.golden.jcs"),
		"--activation-hex",
		filepath.Join(corpus, "capture-worker-start-v2.hex"),
		"--raw-bundle-zlib-hex",
		filepath.Join(corpus, "raw-bundle-v1.zlib.hex"),
		"--m1-hex", filepath.Join(corpus, "m1-v1.hex"),
		"--json",
	}
}

func TestControlSealSuccessorSemanticU64PathsAreExact(t *testing.T) {
	root := releasefixture.Root(t, "roadmap")
	lPath := "docs/contracts/release/control-seal-evidence-launch-receipt.v1.schema.json"
	yPath := "docs/contracts/release/control-seal-raw-evidence-receipt.v1.schema.json"
	vPath := "docs/contracts/release/control-seal-domain-verdict.v2.schema.json"
	docs := map[string]map[string]any{
		"L1": decodeSuccessorSchema(t, filepath.Join(root, lPath)),
		"Y1": decodeSuccessorSchema(t, filepath.Join(root, yPath)),
		"V2": decodeSuccessorSchema(t, filepath.Join(root, vPath)),
	}
	paths := successorSemanticU64Paths()
	if len(paths) != 37 {
		t.Fatalf("test inventory has %d semantic-u64 paths, want 37", len(paths))
	}
	for _, entry := range paths {
		parts := strings.Split(entry, "/")
		node := any(docs[parts[0]])
		for _, part := range parts[1:] {
			object, ok := node.(map[string]any)
			if !ok {
				t.Fatalf("%s: %q is not an object", entry, part)
			}
			node, ok = object[part]
			if !ok {
				t.Fatalf("%s: missing %q", entry, part)
			}
		}
		property, ok := node.(map[string]any)
		if !ok || property["$ref"] != successorSemanticU64Ref {
			t.Errorf("%s = %#v, want exact SemanticU64 ref", entry, node)
		}
	}
}

func TestCaptureWorkerStartV2GoldenIsLiteralAndExact(t *testing.T) {
	path := filepath.Join(
		repoRoot(t), "tools", "scriptstest", "release_v10", "testdata",
		"control_seal_v2", "capture-worker-start-v2.hex",
	)
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	payload, err := hex.DecodeString(strings.Join(strings.Fields(string(raw)), ""))
	if err != nil {
		t.Fatalf("decode activation golden: %v", err)
	}
	if len(payload) != 384 {
		t.Fatalf("activation golden bytes = %d, want 384", len(payload))
	}
	if binary.LittleEndian.Uint32(payload[0:4]) != 2 ||
		binary.LittleEndian.Uint32(payload[4:8]) != 384 {
		t.Fatal("activation golden ABI/record size drifted")
	}
	if strings.Trim(string(payload[360:384]), "\x00") != "" {
		t.Fatal("activation golden reserved tail is nonzero")
	}
	want := "ccab3387140c8a46229ee4b854db6d92ceb869da38c90f2527b4e6ab541ae485"
	got := sha256.Sum256(payload)
	if hex.EncodeToString(got[:]) != want {
		t.Fatalf("activation golden SHA-256 = %x, want %s", got, want)
	}
}

func TestControlSealSuccessorTypedY1V2GoldensAndBoundaries(t *testing.T) {
	root := repoRoot(t)
	path := filepath.Join(
		root, "tools", "scriptstest", "release_v10", "testdata",
		"control_seal_v2", "semantic-chain-v2.golden.json",
	)
	doc := decodeSuccessorSchema(t, path)
	objects, ok := doc["objects"].(map[string]any)
	if !ok {
		t.Fatal("semantic-chain objects are absent")
	}
	y1, ok := objects["Y1"].(map[string]any)
	if !ok {
		t.Fatal("typed Y1 golden is absent")
	}
	v2, ok := objects["V2"].(map[string]any)
	if !ok {
		t.Fatal("typed V2 golden is absent")
	}
	store := loadRoadmapSchemaStoreFromPaths(
		t,
		controlSealSuccessorCombinedSchemaPaths(),
	)
	assertSchemaAccepts(t, store, controlSealRawEvidenceV1SchemaID, "#", y1)
	assertSchemaAccepts(t, store, controlSealVerdictV2SchemaID, "#", v2)

	legacyContract := validControlSealCaptureContract(t, store)
	legacySnapshot := validControlSealSnapshotReceipt()
	legacyCapture := validControlSealCaptureReceipt(legacySnapshot)
	genericRaw := validControlSealRawEvidenceReceipt(
		legacyContract,
		legacySnapshot,
		legacyCapture,
	)
	assertSchemaAccepts(
		t,
		store,
		receiptSchemaID,
		"#/$defs/RawEvidenceCaptureReceiptV1",
		genericRaw,
	)
	assertSchemaRejects(
		t,
		store,
		controlSealRawEvidenceV1SchemaID,
		"#",
		genericRaw,
	)
	rawSchemaSubstitution := cloneJSONObject(t, y1)
	rawSchemaSubstitution["schema"] = "tetra.v1.raw-evidence-capture-receipt.v1"
	assertSchemaRejects(
		t,
		store,
		controlSealRawEvidenceV1SchemaID,
		"#",
		rawSchemaSubstitution,
	)

	for _, value := range []string{"0", "18446744073709551615"} {
		mutated := cloneJSONObject(t, y1)
		mutated["raw_logical_bytes_u64"] = value
		assertSchemaAccepts(t, store, controlSealRawEvidenceV1SchemaID, "#", mutated)
	}
	overflow := cloneJSONObject(t, y1)
	overflow["raw_logical_bytes_u64"] = "18446744073709551616"
	assertSchemaRejects(t, store, controlSealRawEvidenceV1SchemaID, "#", overflow)

	for _, code := range []string{
		"CSE2001_LAUNCH_RECEIPT",
		"CSE2002_PROCESS_IDENTITY",
		"CSE2003_DESCRIPTOR_OFD",
		"CSE2004_RESULT_SEAL_LIFECYCLE",
		"CSE2005_RAW_BUNDLE_ABI",
		"CSE2006_RAW_BUNDLE_DIGEST",
		"CSE2007_EQUALITY_EDGE",
		"CSE2008_MAPPING_RANGE",
		"CSE2009_RAW_ROOT_CYCLE",
		"CSE2010_GOLDEN_DRIFT",
	} {
		fail := cloneJSONObject(t, v2)
		fail["verdict"] = "FAIL"
		fail["failure_code"] = code
		fail["technical_promotion_eligible"] = false
		assertSchemaAccepts(t, store, controlSealVerdictV2SchemaID, "#", fail)
		wrongClass := cloneJSONObject(t, v2)
		wrongClass["failure_code"] = code
		assertSchemaRejects(t, store, controlSealVerdictV2SchemaID, "#", wrongClass)
	}
}

func TestControlSealSuccessorFullGoldensAndReceiptUnion(t *testing.T) {
	root := repoRoot(t)
	corpus := filepath.Join(
		root, "tools", "scriptstest", "release_v10", "testdata", "control_seal_v2",
	)
	store := loadRoadmapSchemaStoreFromPaths(
		t,
		controlSealSuccessorCombinedSchemaPaths(),
	)
	fixtures := []struct {
		name        string
		file        string
		documentID  string
		ref         string
		mixedSchema string
		inUnion     bool
	}{
		{
			"C2", "c2-v2.golden.jcs", captureContractV2SchemaID, "#",
			"tetra.v1.control-seal-capture-contract.v1", false,
		},
		{
			"L1", "l1-v1.golden.jcs", controlSealLaunchV1SchemaID, "#",
			"tetra.v1.candidate-exit-receipt.v1", false,
		},
		{
			"S2", "s2-v2.golden.jcs", controlSealSnapshotV2SchemaID, "#",
			"tetra.v1.control-seal-snapshot-receipt.v1", false,
		},
		{
			"E1", "e1-v1.golden.jcs", receiptSchemaID,
			"#/$defs/CandidateExitReceiptV1",
			"tetra.v1.control-seal-evidence-launch-receipt.v1", true,
		},
		{
			"X2", "x2-v2.golden.jcs", controlSealCaptureV2SchemaID, "#",
			"tetra.v1.control-seal-capture-receipt.v1", false,
		},
		{
			"Y1", "y1-v1.golden.jcs", controlSealRawEvidenceV1SchemaID, "#",
			"tetra.v1.raw-evidence-capture-receipt.v1", false,
		},
		{
			"V2", "v2.golden.jcs", controlSealVerdictV2SchemaID, "#",
			"tetra.v1.control-seal-domain-verdict.v1", false,
		},
	}
	for _, fixture := range fixtures {
		t.Run(fixture.name, func(t *testing.T) {
			instance := decodeSuccessorSchema(t, filepath.Join(corpus, fixture.file))
			assertSchemaAccepts(t, store, fixture.documentID, fixture.ref, instance)
			if fixture.inUnion {
				assertSchemaAccepts(t, store, receiptSchemaID, "#", instance)
			} else {
				assertSchemaRejects(t, store, receiptSchemaID, "#", instance)
			}
			mixed := cloneJSONObject(t, instance)
			mixed["schema"] = fixture.mixedSchema
			assertSchemaRejects(t, store, fixture.documentID, fixture.ref, mixed)
			if fixture.inUnion {
				assertSchemaRejects(t, store, receiptSchemaID, "#", mixed)
			}
		})
	}

	legacyContract := validControlSealCaptureContract(t, store)
	legacySnapshot := validControlSealSnapshotReceipt()
	legacyCapture := validControlSealCaptureReceipt(legacySnapshot)
	genericRaw := validControlSealRawEvidenceReceipt(
		legacyContract,
		legacySnapshot,
		legacyCapture,
	)
	assertSchemaAccepts(t, store, receiptSchemaID, "#", genericRaw)
	assertSchemaRejects(t, store, controlSealRawEvidenceV1SchemaID, "#", genericRaw)
}

func decodeSuccessorSchema(t *testing.T, path string) map[string]any {
	t.Helper()
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var doc map[string]any
	if err := json.Unmarshal(raw, &doc); err != nil {
		t.Fatalf("decode %s: %v", path, err)
	}
	return doc
}

func controlSealSuccessorCombinedSchemaPaths() []string {
	paths := append([]string(nil), roadmapExecutionSchemaPaths...)
	paths = append(paths, roadmapHistoricalControlSealSchemaPaths[1:]...)
	return paths
}

func successorSemanticU64Paths() []string {
	paths := []string{
		"L1/properties/controller_identity/properties/starttime_ticks_u64",
		"L1/properties/capture_worker_identity/properties/starttime_ticks_u64",
		"L1/properties/capture_worker_identity/properties/parent_starttime_ticks_u64",
		"L1/properties/candidate_identity/properties/starttime_ticks_u64",
		"L1/properties/candidate_identity/properties/parent_starttime_ticks_u64",
	}
	for _, lifecycle := range []string{
		"raw_sink_lifecycle",
		"snapshot_container_lifecycle",
		"snapshot_receipt_lifecycle",
		"raw_bundle_lifecycle",
		"capture_report_lifecycle",
	} {
		prefix := "L1/properties/" + lifecycle + "/properties/"
		paths = append(paths,
			prefix+"device_u64",
			prefix+"inode_u64",
			prefix+"writer_descriptor/properties/status_flags_u64",
			prefix+"controller_reader_descriptor/properties/status_flags_u64",
			prefix+"final_size_min_u64",
		)
	}
	paths = append(paths,
		"L1/$defs/WorkerDescriptor/properties/status_flags_u64",
		"L1/$defs/AuthorityReaderDescriptor/properties/status_flags_u64",
		"L1/properties/launch_started_monotonic_ns_u64",
		"L1/properties/launch_finished_monotonic_ns_u64",
		"Y1/properties/raw_logical_bytes_u64",
		"Y1/properties/captured_monotonic_ns_u64",
		"V2/properties/raw_logical_bytes_u64",
	)
	return paths
}

func TestControlSealEvidenceV1SuccessorSchemasAreClosed(t *testing.T) {
	root := releasefixture.Root(t, "roadmap")
	paths := map[string]string{
		"C3": "control-seal-capture-contract.v3.schema.json",
		"L2": "control-seal-evidence-launch-receipt.v2.schema.json",
		"S3": "control-seal-snapshot-receipt.v3.schema.json",
		"X3": "control-seal-capture-receipt.v3.schema.json",
		"Y2": "control-seal-raw-evidence-receipt.v2.schema.json",
		"V3": "control-seal-domain-verdict.v3.schema.json",
	}
	wantIDs := map[string]string{
		"C3": "https://tetra.invalid/schema/v1/control-seal-capture-contract.v3",
		"L2": "https://tetra.invalid/schema/v1/control-seal-evidence-launch-receipt.v2",
		"S3": "https://tetra.invalid/schema/v1/control-seal-snapshot-receipt.v3",
		"X3": "https://tetra.invalid/schema/v1/control-seal-capture-receipt.v3",
		"Y2": "https://tetra.invalid/schema/v1/control-seal-raw-evidence-receipt.v2",
		"V3": "https://tetra.invalid/schema/v1/control-seal-domain-verdict.v3",
	}
	for name, file := range paths {
		schema := decodeSuccessorSchema(
			t,
			filepath.Join(root, "docs", "contracts", "release", file),
		)
		if schema["$id"] != wantIDs[name] {
			t.Fatalf("%s schema ID = %#v, want %s", name, schema["$id"], wantIDs[name])
		}
		if schema["additionalProperties"] != false {
			t.Fatalf("%s root is not closed", name)
		}
		properties := schemaObject(t, schema, "properties")
		required := schemaStringSet(t, schema["required"])
		if len(required) != len(properties) {
			t.Fatalf(
				"%s required/property count = %d/%d",
				name,
				len(required),
				len(properties),
			)
		}
		for property := range properties {
			if !required[property] {
				t.Fatalf("%s optional root property %q", name, property)
			}
		}
		for _, forbidden := range []string{
			"yama_scope",
			"ptracer_policy",
			"worker_ptracer_authorized",
			"process_vm_readv_passes",
			"process_vm_readv_successful_read_count",
			"process_vm_readv_syscall_attempt_count",
			"process_vm_readv_bytes_u64",
		} {
			if successorSchemaHasProperty(schema, forbidden) {
				t.Fatalf("%s retains legacy property %q", name, forbidden)
			}
		}
	}

	c3 := decodeSuccessorSchema(
		t,
		filepath.Join(
			root,
			"docs",
			"contracts",
			"release",
			paths["C3"],
		),
	)
	properties := schemaObject(t, c3, "properties")
	if schemaConst(t, properties, "protocol_abi") != float64(3) {
		t.Fatal("C3 protocol ABI is not three")
	}
	if schemaConst(t, properties, "capability_release_stage") !=
		"AFTER_CAPTURE_READY_ACCEPTED" {
		t.Fatal("C3 capability release is not receipt-gated")
	}
	if schemaConst(t, properties, "capture_read_operation") !=
		"PREAD64_DELEGATED_PROC_MEM_ONLY" {
		t.Fatal("C3 capture read operation drifted")
	}
	assertDelegatedProcFDTable(t, c3, properties["delegated_proc_fd_table"])
	assertBootstrapCapabilityTable(t, properties)

	y2 := decodeSuccessorSchema(
		t,
		filepath.Join(root, "docs", "contracts", "release", paths["Y2"]),
	)
	y2Properties := schemaObject(t, y2, "properties")
	if schemaConst(t, y2Properties, "domain_verdict_emitted") != false {
		t.Fatal("Y2 is not pre-verdict raw evidence")
	}
	v3 := decodeSuccessorSchema(
		t,
		filepath.Join(root, "docs", "contracts", "release", paths["V3"]),
	)
	v3Properties := schemaObject(t, v3, "properties")
	if schemaConst(t, v3Properties, "verdict_generated_after_raw_evidence_receipt") != true {
		t.Fatal("V3 is not a separate post-raw-evidence verdict")
	}
}

func TestControlSealEvidenceV1DecisionRecordIsComplete(t *testing.T) {
	path := filepath.Join(
		repoRoot(t),
		".workflow",
		"tetra-v1-roadmap-ultra-rearchitecture",
		"decisions",
		"ADR-CONTROL-SEAL-EVIDENCE-V1.md",
	)
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	text := string(raw)
	for _, required := range []string{
		"Status: `DECIDED`",
		"Decision ID: `ADR-CONTROL-SEAL-EVIDENCE-V1`",
		"## Problem",
		"## Current observed state",
		"## Hard constraints",
		"## Affected modules and contracts",
		"## Alternatives and weighted decision matrix",
		"## Selected design",
		"## Exact invariants",
		"## Ownership and lifecycle",
		"## ABI and data layout",
		"## Failure behavior",
		"## Concurrency and memory ordering",
		"## Resource limits",
		"## Migration path and compatibility",
		"## Negative tests",
		"## Evidence gates",
		"## Rejected alternatives",
		"## Residual risks and nonclaims",
		"## Provenance, source digests and review evidence",
		"## Change-control rule",
		"supersedes the live authority portions of `ADR-CSE-006`",
		"supersedes the live authority portions of `ADR-CSE-007`",
		"never calls `PR_SET_DUMPABLE`",
		"ControlSealBootstrapCapabilityEnvelopeV1",
		"T4CSBSP1",
		"CaptureReadyV1",
		"CaptureReadyAcceptedV1",
		"CandidateControlCloseProofV1",
		"CandidateProcSourceCloseV1",
		"CaptureFdAdoptionAckV2",
		"WorkerProcReadyV1",
		"C5_R2_CONTROL_CANDIDATE_V1",
		"C6_W2_CONTROL_WORKER_V1",
		"C7_R2_CONTROL_CONTROLLER_V1",
		"V1-041P_FINAL_V2_32_OBJECT_RECEIPT",
		"SCM_CREDENTIALS",
		"SO_PEERCRED",
		"user-delegated autonomous technical adjudication by GPT-5.6 Sol Ultra",
	} {
		if !strings.Contains(text, required) {
			t.Errorf("decision record lacks %q", required)
		}
	}
}

func TestControlSealEvidenceV1VerifierRejectsLegacyRestamping(t *testing.T) {
	root := controlSealReplayRoot(t)
	checker := filepath.Join(
		root, "scripts", "release", "v1_0", "verify-control-seal-successor.py",
	)
	cmd := exec.Command("python3", checker, "--root", root, "--self-test", "--json")
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("current control-seal verifier failed: %v\n%s", err, out)
	}
	var report struct {
		Status                   string `json:"status"`
		SuccessorSchemaCount     int    `json:"successor_schema_count"`
		LegacyFieldMutations     int    `json:"successor_legacy_field_mutation_count"`
		TranslationMutations     int    `json:"successor_translation_mutation_count"`
		RestampMutations         int    `json:"successor_restamp_mutation_count"`
		BootstrapMutations       int    `json:"successor_bootstrap_mutation_count"`
		CaptureReadyMutations    int    `json:"successor_capture_ready_mutation_count"`
		DigestPreimageMutations  int    `json:"successor_digest_preimage_mutation_count"`
		SourceCloseMutations     int    `json:"successor_source_close_mutation_count"`
		ControlChannelMutations  int    `json:"successor_control_channel_mutation_count"`
		ActivationMutations      int    `json:"successor_activation_mutation_count"`
		HistoricalCorpusVerified bool   `json:"historical_corpus_verified"`
	}
	if err := json.Unmarshal(out, &report); err != nil {
		t.Fatalf("decode current control-seal report: %v\n%s", err, out)
	}
	if report.Status != "PASS" || report.SuccessorSchemaCount != 6 {
		t.Fatalf("successor verification did not pass: %#v", report)
	}
	if report.LegacyFieldMutations != 42 || report.TranslationMutations != 4 ||
		report.RestampMutations != 6 || report.BootstrapMutations != 18 ||
		report.CaptureReadyMutations != 10 ||
		report.DigestPreimageMutations != 15 ||
		report.SourceCloseMutations != 10 ||
		report.ControlChannelMutations != 8 || report.ActivationMutations != 8 {
		t.Fatalf("successor mutation closure drifted: %#v", report)
	}
	if !report.HistoricalCorpusVerified {
		t.Fatal("historical corpus was not explicitly replayed")
	}
}

func TestControlSealEvidenceV1TerminalHandshakeIsFrozen(t *testing.T) {
	root := releasefixture.Root(t, "roadmap")
	c3 := decodeSuccessorSchema(
		t,
		filepath.Join(
			root,
			"docs",
			"contracts",
			"release",
			"control-seal-capture-contract.v3.schema.json",
		),
	)
	properties := schemaObject(t, c3, "properties")
	ready, ok := schemaConst(t, properties, "capture_ready_profile").(map[string]any)
	if !ok {
		t.Fatal("CaptureReady profile is not an object")
	}
	for key, want := range map[string]any{
		"name":                             "CaptureReadyV1",
		"record_bytes":                     float64(512),
		"candidate_control_fd":             float64(3),
		"flags_u32":                        float64(31),
		"task_count":                       float64(1),
		"ready_sequence_u64":               "1",
		"rights_count":                     float64(0),
		"accepted_record_bytes":            float64(128),
		"object_creation_after_acceptance": true,
	} {
		if ready[key] != want {
			t.Fatalf("CaptureReady %s = %#v, want %#v", key, ready[key], want)
		}
	}
	assertSuccessorLayoutField(
		t,
		ready,
		"record_layout",
		464,
		"u8[32]",
		"capture_ready_callsite_sha256",
	)
	assertSuccessorLayoutField(
		t,
		ready,
		"accepted_layout",
		96,
		"u8[32]",
		"controller_reauthentication_sha256",
	)

	bootstrap := schemaConst(
		t,
		properties,
		"bootstrap_capability_record_profile",
	).(map[string]any)
	assertSuccessorLayoutField(
		t,
		bootstrap,
		"header_layout",
		472,
		"u8[32]",
		"capture_ready_sha256",
	)
	assertSuccessorLayoutField(
		t,
		bootstrap,
		"descriptor_row_layout",
		124,
		"u32",
		"st_gid",
	)

	transfer := schemaConst(t, properties, "proc_transfer_profile").(map[string]any)
	if transfer["candidate_source_fds"] == nil ||
		transfer["source_close_record_bytes"] != float64(256) ||
		transfer["worker_proc_ready_record_bytes"] != float64(256) {
		t.Fatalf("proc source-close profile is incomplete: %#v", transfer)
	}
	assertSuccessorLayoutField(
		t,
		transfer,
		"source_close_layout",
		184,
		"u8[32]",
		"ordered_source_identity_set_sha256",
	)
	assertSuccessorLayoutField(
		t,
		transfer,
		"worker_proc_ready_layout",
		216,
		"u8[32]",
		"channel_close_proof_sha256",
	)

	digests := schemaConst(t, properties, "digest_preimage_profiles")
	digestMap, ok := digests.(map[string]any)
	if !ok || len(digestMap) != 15 {
		t.Fatalf("digest preimage profile count = %d, want 15", len(digestMap))
	}
	for _, name := range []string{
		"capture_ready",
		"bootstrap_descriptor_identity",
		"bootstrap_descriptor_table",
		"bootstrap_envelope",
		"proc_transfer_channel_pair",
		"candidate_proc_source_close",
		"worker_proc_ready",
		"snapshot_authority_and_activation",
	} {
		if _, ok := digestMap[name]; !ok {
			t.Errorf("digest preimage %q is absent", name)
		}
	}

	wantTerminalLifecycle := []any{
		"PROTECTED_EXEC",
		"BOTH_TRACE_RECEIPTS_VERIFIED",
		"WORKLOAD_EXECUTED_WITHOUT_SENSITIVE_EVIDENCE_AUTHORITY",
		"TERMINAL_EXTENTS_SEALED_REHASHED",
		"CAPTURE_READY_SENT",
		"CAPTURE_READY_ACCEPTED",
		"BOOTSTRAP_OBJECTS_CREATED",
		"BOOTSTRAP_CAPABILITY_ENVELOPE_FROZEN",
		"BOOTSTRAP_CAPABILITIES_PREPARED",
		"BOOTSTRAP_CAPABILITIES_COMMITTED",
		"CANDIDATE_CONTROL_FD3_CLOSED_PROVED",
		"CANDIDATE_RECEIPT_SINK_ADOPTED",
		"CANDIDATE_RECEIPT_SEALED_READBACK",
		"PROC_VIEWS_OPENED",
		"PROC_FD_TRANSFER_SENT",
		"CANDIDATE_PROC_SOURCE_FDS_200_206_CLOSED_EBADF_PROVED",
		"CANDIDATE_PROC_SOURCE_CLOSE_V1_SENT",
		"WORKER_PROC_FDS_ADOPTED",
		"WORKER_PROC_ADOPTION_ACK_V2_RECEIVED",
		"CANDIDATE_DIRECT_FD196_CLOSED",
		"WORKER_DIRECT_EOF_OBSERVED_FD199_CLOSED",
		"WORKER_PROC_READY_AUTHENTICATED",
		"CANDIDATE_WSTOPPED_AND_WORKER_READY_JOINED",
		"WORKER_ACTIVATED_AFTER_JOIN",
		"SNAPSHOT_CAPTURED",
		"WORKER_PROC_FDS_CLOSED",
		"OLD_MM_REVOCATION_REPLAYED",
		"RAW_EVIDENCE_SEALED",
		"DOMAIN_VERDICT_EMITTED",
	}
	if got := schemaConst(t, properties, "lifecycle_order"); !reflect.DeepEqual(
		got,
		wantTerminalLifecycle,
	) {
		t.Fatalf("terminal lifecycle order drifted:\ngot  %#v\nwant %#v", got, wantTerminalLifecycle)
	}

	channel := schemaConst(t, properties, "terminal_channel_profile").(map[string]any)
	if channel["existing_reactor_ranges_reused"] != false ||
		channel["allocation"] != "FORBIDDEN" ||
		channel["callback"] != "FORBIDDEN" {
		t.Fatalf("terminal channel projection is not closed: %#v", channel)
	}

	for _, fixture := range []struct {
		file   string
		fields []string
	}{
		{
			"control-seal-evidence-launch-receipt.v2.schema.json",
			[]string{
				"capture_ready_sha256",
				"capture_ready_accepted_sha256",
				"terminal_deadline_monotonic_ns_u64",
				"candidate_proc_source_close_proof_sha256",
				"worker_proc_ready_sha256",
			},
		},
		{
			"control-seal-snapshot-receipt.v3.schema.json",
			[]string{
				"capture_ready_sha256",
				"candidate_proc_source_close_proof_sha256",
				"proc_transfer_channel_close_proof_sha256",
				"worker_proc_ready_sha256",
			},
		},
	} {
		schema := decodeSuccessorSchema(
			t,
			filepath.Join(root, "docs", "contracts", "release", fixture.file),
		)
		required := schemaStringSet(t, schema["required"])
		for _, field := range fixture.fields {
			if !required[field] {
				t.Errorf("%s does not require %s", fixture.file, field)
			}
		}
	}
}

func assertSuccessorLayoutField(
	t *testing.T,
	profile map[string]any,
	key string,
	offset float64,
	typeName string,
	name string,
) {
	t.Helper()
	rows, ok := profile[key].([]any)
	if !ok {
		t.Fatalf("%s is not a layout", key)
	}
	for _, raw := range rows {
		row, ok := raw.(map[string]any)
		if ok && row["offset"] == offset && row["type"] == typeName &&
			row["name"] == name {
			return
		}
	}
	t.Fatalf("%s lacks %s %s at %.0f", key, typeName, name, offset)
}

func TestControlSealEvidenceV1LegacyReplayIsExplicitlyNonpromotable(t *testing.T) {
	args := controlSealExternalReplayArgs(t)
	for index, value := range args {
		if value == "--replay" {
			args[index] = "--historical-replay"
		}
	}
	cmd := exec.Command("python3", args...)
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("historical replay failed: %v\n%s", err, out)
	}
	var report struct {
		AuthorityMode     string `json:"authority_mode"`
		PromotionEligible bool   `json:"promotion_eligible"`
	}
	if err := json.Unmarshal(out, &report); err != nil {
		t.Fatalf("decode historical replay report: %v\n%s", err, out)
	}
	if report.AuthorityMode != "HISTORICAL_NONPROMOTABLE" ||
		report.PromotionEligible {
		t.Fatalf("legacy replay can masquerade as current: %#v", report)
	}
}

func schemaObject(t *testing.T, parent map[string]any, key string) map[string]any {
	t.Helper()
	value, ok := parent[key].(map[string]any)
	if !ok {
		t.Fatalf("%s is not an object", key)
	}
	return value
}

func schemaStringSet(t *testing.T, value any) map[string]bool {
	t.Helper()
	rows, ok := value.([]any)
	if !ok {
		t.Fatal("schema required is not an array")
	}
	result := make(map[string]bool, len(rows))
	for _, row := range rows {
		text, ok := row.(string)
		if !ok {
			t.Fatal("schema required row is not a string")
		}
		result[text] = true
	}
	return result
}

func schemaConst(t *testing.T, properties map[string]any, key string) any {
	t.Helper()
	property, ok := properties[key].(map[string]any)
	if !ok {
		t.Fatalf("schema property %s is absent", key)
	}
	value, ok := property["const"]
	if !ok {
		t.Fatalf("schema property %s has no const", key)
	}
	return value
}

func successorSchemaHasProperty(node any, property string) bool {
	switch value := node.(type) {
	case map[string]any:
		if properties, ok := value["properties"].(map[string]any); ok {
			if _, ok := properties[property]; ok {
				return true
			}
		}
		for _, child := range value {
			if successorSchemaHasProperty(child, property) {
				return true
			}
		}
	case []any:
		for _, child := range value {
			if successorSchemaHasProperty(child, property) {
				return true
			}
		}
	}
	return false
}

func assertDelegatedProcFDTable(t *testing.T, schema map[string]any, raw any) {
	t.Helper()
	table, ok := raw.(map[string]any)
	if !ok {
		t.Fatal("delegated proc fd table is absent")
	}
	if ref, ok := table["$ref"].(string); ok {
		const prefix = "#/$defs/"
		if !strings.HasPrefix(ref, prefix) {
			t.Fatalf("delegated proc fd table ref = %q", ref)
		}
		defs := schemaObject(t, schema, "$defs")
		table = schemaObject(t, defs, strings.TrimPrefix(ref, prefix))
	}
	rows, ok := table["prefixItems"].([]any)
	if !ok || len(rows) != 7 {
		t.Fatalf("delegated proc fd rows = %d, want 7", len(rows))
	}
	wantRoles := []string{
		"PROC_DIRECTORY",
		"PROC_MEM",
		"PROC_MAPS_A",
		"PROC_MAPS_B",
		"PROC_STAT",
		"PROC_STATUS_A",
		"PROC_STATUS_B",
	}
	for index, rawRow := range rows {
		row, ok := rawRow.(map[string]any)
		if !ok {
			t.Fatalf("delegated proc fd row %d is not an object", index)
		}
		if ref, ok := row["$ref"].(string); ok {
			const prefix = "#/$defs/"
			if !strings.HasPrefix(ref, prefix) {
				t.Fatalf("delegated proc fd row %d ref = %q", index, ref)
			}
			defs := schemaObject(t, schema, "$defs")
			row = schemaObject(t, defs, strings.TrimPrefix(ref, prefix))
		}
		properties := schemaObject(t, row, "properties")
		if schemaConst(t, properties, "ordinal") != float64(index) ||
			schemaConst(t, properties, "target_fd") != float64(200+index) ||
			schemaConst(t, properties, "role") != wantRoles[index] {
			t.Fatalf("delegated proc fd row %d drifted", index)
		}
		if schemaConst(t, properties, "transfer_stage") !=
			"AFTER_CANDIDATE_RECEIPT_SEALED_READBACK" {
			t.Fatalf("delegated proc fd row %d is pre-receipt", index)
		}
	}
}

func assertBootstrapCapabilityTable(t *testing.T, properties map[string]any) {
	t.Helper()
	profile, ok := schemaConst(
		t,
		properties,
		"bootstrap_capability_record_profile",
	).(map[string]any)
	if !ok {
		t.Fatal("bootstrap capability profile is not an object")
	}
	for key, want := range map[string]float64{
		"record_bytes":           2048,
		"descriptor_row_count":   9,
		"zero_tail_bytes":        384,
		"candidate_rights_count": 3,
		"worker_rights_count":    6,
		"prepare_ack_bytes":      128,
		"commit_bytes":           128,
	} {
		if profile[key] != want {
			t.Fatalf("bootstrap profile %s = %#v, want %.0f", key, profile[key], want)
		}
	}
	rows, ok := schemaConst(t, properties, "bootstrap_capability_table").([]any)
	if !ok || len(rows) != 9 {
		t.Fatalf("bootstrap capability rows = %d, want 9", len(rows))
	}
	want := []struct {
		recipient string
		fd        float64
		role      string
		flags     float64
	}{
		{"CANDIDATE", 198, "RUNTIME_RECEIPT_SINK", 285},
		{"CANDIDATE", 197, "BOUND_TARGET_PROC_DIRECTORY", 16},
		{"CANDIDATE", 196, "CANDIDATE_PROC_TRANSFER_ENDPOINT", 240},
		{"WORKER", 192, "RUNTIME_RECEIPT_READER", 31},
		{"WORKER", 193, "CANDIDATE_ELF", 20},
		{"WORKER", 194, "CAPTURE_CONTRACT_AND_LINK_EVIDENCE", 20},
		{"WORKER", 197, "SNAPSHOT_CONTAINER_RESULT", 284},
		{"WORKER", 198, "SNAPSHOT_RECEIPT_RESULT", 284},
		{"WORKER", 199, "WORKER_PROC_TRANSFER_ENDPOINT", 240},
	}
	for index, raw := range rows {
		row, ok := raw.(map[string]any)
		if !ok {
			t.Fatalf("bootstrap capability row %d is not an object", index)
		}
		if row["ordinal"] != float64(index) || row["recipient"] != want[index].recipient ||
			row["target_fd"] != want[index].fd || row["role"] != want[index].role ||
			row["policy_flags_u32"] != want[index].flags {
			t.Fatalf("bootstrap capability row %d drifted: %#v", index, row)
		}
	}
	transfer, ok := schemaConst(t, properties, "proc_transfer_profile").(map[string]any)
	if !ok || transfer["sender_fd"] != float64(196) ||
		transfer["receiver_fd"] != float64(199) ||
		transfer["sender_authentication"] !=
			"ONE_KERNEL_VALIDATED_LIVE_CANDIDATE_UCRED" ||
		transfer["so_peercred_as_sender_proof"] != "FORBIDDEN" {
		t.Fatalf("direct proc-transfer topology drifted: %#v", transfer)
	}
}
