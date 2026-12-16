package release_v10

import (
	"bytes"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"syscall"
	"testing"
	"unsafe"

	"tetra_language/tools/internal/releasefixture"
)

func stagedValidatorPath(t *testing.T) string {
	t.Helper()
	root := releasefixture.Root(t, "roadmap")
	dir := filepath.Join(root, "scripts/release/v1_0")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, "validate-v1-roadmap.py")
	if err := copyFile("testdata/roadmap/validate-v1-roadmap.py", path, 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

func runValidatorPython(t *testing.T, program string, args ...string) []byte {
	t.Helper()
	commandArgs := append([]string{"-c", program, stagedValidatorPath(t)}, args...)
	cmd := exec.Command("python3", commandArgs...)
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("python validator probe failed: %v\n%s", err, out)
	}
	return out
}

func newSealableMemfd(t *testing.T) *os.File {
	t.Helper()
	if runtime.GOOS != "linux" {
		t.Skip("authoring FD contract requires Linux memfd seals")
	}
	var syscallNumber uintptr
	switch runtime.GOARCH {
	case "amd64":
		syscallNumber = 319
	case "arm64":
		syscallNumber = 279
	case "386":
		syscallNumber = 356
	default:
		t.Skipf("memfd_create syscall number is not frozen for %s", runtime.GOARCH)
	}
	name := append([]byte("tetra-roadmap-authoring-report"), 0)
	descriptor, _, errno := syscall.Syscall(
		syscallNumber,
		uintptr(unsafe.Pointer(&name[0])),
		uintptr(0x0001|0x0002), // MFD_CLOEXEC | MFD_ALLOW_SEALING
		0,
	)
	if errno != 0 {
		t.Fatalf("memfd_create: %v", errno)
	}
	file := os.NewFile(descriptor, "tetra-roadmap-authoring-report")
	if file == nil {
		t.Fatal("os.NewFile returned nil for memfd")
	}
	if err := file.Chmod(0o600); err != nil {
		file.Close()
		t.Fatalf("chmod report memfd: %v", err)
	}
	return file
}

func TestLegacyRoadmapAuthoringWorkspaceIsOutsideActiveAuthority(t *testing.T) {
	assertPathsOutsideActiveAuthority(
		t,
		".workflow/tetra-v1-roadmap-ultra-rearchitecture/task-graph.json",
		".workflow/tetra-v1-roadmap-ultra-rearchitecture/task-io.json",
		".workflow/tetra-v1-roadmap-ultra-rearchitecture/decisions/"+
			"ADR-ROADMAP-16-OUTPUT-TRANSACTION-V2.md",
	)
}

func TestRoadmapStagedValidatorCanonicalPrimitives(t *testing.T) {
	program := `
import json, runpy, sys
m = runpy.run_path(sys.argv[1])

duplicate_rejected = False
try:
    m["strict_json_loads"](b'{"a":1,"a":2}', "fixture")
except m["ValidationError"] as exc:
    duplicate_rejected = exc.category == "schema"

u64_rejections = []
for value in (0, "01", "18446744073709551616"):
    try:
        m["parse_semantic_u64"](value, "fixture")
    except m["ValidationError"]:
        u64_rejections.append(value)

fd_overflow_rejected = False
try:
    m["derive_fd_upper_bound"](2**63, 3)
except m["ValidationError"] as exc:
    fd_overflow_rejected = exc.category == "profiles"

preimage, attempt_id = m["publication_attempt_identity"](
    "FINAL", "11" * 32, "22" * 32, "33" * 32,
)
print(json.dumps({
    "duplicate_rejected": duplicate_rejected,
    "u64_max": m["parse_semantic_u64"]("18446744073709551615", "fixture"),
    "u64_rejections": u64_rejections,
    "fd_upper_bound": m["derive_fd_upper_bound"](512, 1024),
    "fd_overflow_rejected": fd_overflow_rejected,
    "preimage_hex": preimage.hex(),
    "attempt_id": attempt_id,
}, sort_keys=True))
`
	var got struct {
		DuplicateRejected  bool   `json:"duplicate_rejected"`
		U64Max             uint64 `json:"u64_max"`
		U64Rejections      []any  `json:"u64_rejections"`
		FDUpperBound       uint64 `json:"fd_upper_bound"`
		FDOverflowRejected bool   `json:"fd_overflow_rejected"`
		PreimageHex        string `json:"preimage_hex"`
		AttemptID          string `json:"attempt_id"`
	}
	if err := json.Unmarshal(runValidatorPython(t, program), &got); err != nil {
		t.Fatal(err)
	}
	if !got.DuplicateRejected {
		t.Fatal("strict JSON parser accepted a duplicate object key")
	}
	if got.U64Max != ^uint64(0) || len(got.U64Rejections) != 3 {
		t.Fatalf("semantic u64 result = %#v", got)
	}
	if got.FDUpperBound != 524288 || !got.FDOverflowRejected {
		t.Fatalf("FD derivation result = %#v", got)
	}
	domain := append([]byte("tetra-publication-attempt-v1\x00"), byte(1))
	preimage := append(domain, make([]byte, 0, 96)...)
	for _, value := range []byte{0x11, 0x22, 0x33} {
		preimage = append(preimage, repeatByte(value, 32)...)
	}
	if len(preimage) != 126 {
		t.Fatalf("test preimage length = %d, want 126", len(preimage))
	}
	wantID := sha256.Sum256(preimage)
	if got.PreimageHex != hex.EncodeToString(preimage) ||
		got.AttemptID != hex.EncodeToString(wantID[:]) {
		t.Fatalf("P45 preimage mismatch: %#v", got)
	}
}

func TestRoadmapStagedValidatorPrefixItemsSemantics(t *testing.T) {
	program := `
import json, runpy, sys
m = runpy.run_path(sys.argv[1])
schema_id = "https://tetra.invalid/schema/test/closed-tuple"
document = {
    "$schema": "https://json-schema.org/draft/2020-12/schema",
    "$id": schema_id,
    "type": "array",
    "minItems": 2,
    "maxItems": 2,
    "prefixItems": [
        {"type": "integer", "minimum": 1, "maximum": 1},
        {"type": "string", "const": "x"},
    ],
    "items": False,
}
store = m["ClosedSchemaStore"]({"fixture": document})
checked = store.verify_documents()
store.validate(schema_id, document, [1, "x"], "valid")

def rejected(value):
    try:
        store.validate(schema_id, document, value, "invalid")
    except m["ValidationError"] as exc:
        return exc.category == "schema"
    return False

print(json.dumps({
    "checked": checked,
    "wrong_first_rejected": rejected([2, "x"]),
    "wrong_second_rejected": rejected([1, "y"]),
    "extra_rejected": rejected([1, "x", "trailer"]),
}, sort_keys=True))
`
	var got struct {
		Checked             int  `json:"checked"`
		WrongFirstRejected  bool `json:"wrong_first_rejected"`
		WrongSecondRejected bool `json:"wrong_second_rejected"`
		ExtraRejected       bool `json:"extra_rejected"`
	}
	if err := json.Unmarshal(runValidatorPython(t, program), &got); err != nil {
		t.Fatal(err)
	}
	if got.Checked < 3 || !got.WrongFirstRejected ||
		!got.WrongSecondRejected || !got.ExtraRejected {
		t.Fatalf("prefixItems result = %#v", got)
	}
}

func TestLegacyTD016WorkspaceDecisionIsOutsideActiveAuthority(t *testing.T) {
	assertPathsOutsideActiveAuthority(
		t,
		".workflow/tetra-v1-roadmap-ultra-rearchitecture/decisions/"+
			"P432-historical-capture-v5-successor.md",
	)
}

func TestRoadmapStagedValidatorTransactionIdentityCrossLanguageVector(t *testing.T) {
	sequence := func(first byte, count int) []byte {
		value := make([]byte, count)
		for index := range value {
			value[index] = first + byte(index)
		}
		return value
	}
	controller := sequence(0x00, 32)
	boot := sequence(0x20, 16)
	plan := sequence(0x30, 32)
	nonce := sequence(0x50, 32)
	head := sequence(0x70, 20)
	const bootID = "20212223-2425-2627-2829-2a2b2c2d2e2f"

	var framed bytes.Buffer
	framed.WriteString("tetra-roadmap-transaction-id-v1\x00")
	for _, field := range [][]byte{controller, boot, plan, nonce, head} {
		if err := binary.Write(&framed, binary.BigEndian, uint32(len(field))); err != nil {
			t.Fatal(err)
		}
		framed.Write(field)
	}
	if framed.Len() != 184 {
		t.Fatalf("transaction preimage bytes = %d, want 184", framed.Len())
	}
	wantDigest := sha256.Sum256(framed.Bytes())
	const frozenDigest = "7a34c20b5fe292243d77f74884cf0765c95bcc98c3f422ca09faaab17a8e21e6"
	if hex.EncodeToString(wantDigest[:]) != frozenDigest {
		t.Fatalf("independent Go transaction vector drifted: %x", wantDigest)
	}
	unframed := append([]byte("tetra-roadmap-transaction-id-v1\x00"), controller...)
	unframed = append(unframed, boot...)
	unframed = append(unframed, plan...)
	unframed = append(unframed, nonce...)
	unframed = append(unframed, head...)
	if len(unframed) != 164 {
		t.Fatalf("legacy unframed control bytes = %d, want 164", len(unframed))
	}
	if sha256.Sum256(unframed) == wantDigest {
		t.Fatal("framed and legacy unframed transaction vectors alias")
	}

	program := `
import json, runpy, sys
m = runpy.run_path(sys.argv[1])
preimage, digest = m["roadmap_transaction_identity"](*sys.argv[2:7])
legacy_shape_rejected = False
try:
    m["roadmap_transaction_identity"](
        sys.argv[2], sys.argv[3].replace("-", ""),
        sys.argv[4], sys.argv[5], sys.argv[6],
    )
except m["ValidationError"] as exc:
    legacy_shape_rejected = exc.category == "schema"
print(json.dumps({
    "preimage_hex": preimage.hex(), "digest": digest,
    "preimage_bytes": len(preimage),
    "legacy_shape_rejected": legacy_shape_rejected,
}, sort_keys=True))
`
	var got struct {
		PreimageHex         string `json:"preimage_hex"`
		Digest              string `json:"digest"`
		PreimageBytes       int    `json:"preimage_bytes"`
		LegacyShapeRejected bool   `json:"legacy_shape_rejected"`
	}
	if err := json.Unmarshal(runValidatorPython(
		t, program, hex.EncodeToString(controller), bootID,
		hex.EncodeToString(plan), hex.EncodeToString(nonce),
		hex.EncodeToString(head),
	), &got); err != nil {
		t.Fatal(err)
	}
	if got.PreimageHex != hex.EncodeToString(framed.Bytes()) ||
		got.Digest != frozenDigest || got.PreimageBytes != 184 ||
		!got.LegacyShapeRejected {
		t.Fatalf("Python/Go transaction identity mismatch: %#v", got)
	}
}

func TestRoadmapStagedValidatorInventoryPositiveByteVector(t *testing.T) {
	program := `
import json, runpy, sys
m = runpy.run_path(sys.argv[1])
row = [{"path":"a", "source":"SNAPSHOT", "bytes_u64":"1", "sha256":"11" * 32}]
print(json.dumps({"digest":m["inventory_digest"](row, "INPUT")}))
`
	var got struct {
		Digest string `json:"digest"`
	}
	if err := json.Unmarshal(runValidatorPython(t, program), &got); err != nil {
		t.Fatal(err)
	}
	const want = "45a55e70b1b3e5ec48ad2d466bce54fdcdaeb79f7745d4532d4d0d3b96e333e3"
	if got.Digest != want {
		t.Fatalf("inventory vector = %s, want %s", got.Digest, want)
	}
}

func TestRoadmapStagedValidatorStaticGenerationCrossLanguageVector(t *testing.T) {
	rowDigest := repeatByte(0x11, 32)
	var row bytes.Buffer
	row.WriteByte(0)
	if err := binary.Write(&row, binary.BigEndian, uint32(1)); err != nil {
		t.Fatal(err)
	}
	row.WriteByte('a')
	if err := binary.Write(&row, binary.BigEndian, uint64(1)); err != nil {
		t.Fatal(err)
	}
	row.Write(rowDigest)
	var inputPreimage bytes.Buffer
	inputPreimage.WriteString("tetra-staged-input-inventory-v2\x00")
	if err := binary.Write(&inputPreimage, binary.BigEndian, uint32(1)); err != nil {
		t.Fatal(err)
	}
	if err := binary.Write(
		&inputPreimage, binary.BigEndian, uint32(row.Len()),
	); err != nil {
		t.Fatal(err)
	}
	inputPreimage.Write(row.Bytes())
	inputDigest := sha256.Sum256(inputPreimage.Bytes())
	const frozenInput = "45a55e70b1b3e5ec48ad2d466bce54fdcdaeb79f7745d4532d4d0d3b96e333e3"
	if hex.EncodeToString(inputDigest[:]) != frozenInput {
		t.Fatalf("independent Go INPUT vector drifted: %x", inputDigest)
	}
	staticPreimage := append([]byte{2}, inputDigest[:]...)
	runtimeInternal := append([]byte{0}, make([]byte, 8)...)
	runtimeInternal[len(runtimeInternal)-1] = 1
	var runtimeExternal bytes.Buffer
	runtimeExternal.WriteByte(1)
	if err := binary.Write(
		&runtimeExternal, binary.BigEndian, uint16(len("receipt-A")),
	); err != nil {
		t.Fatal(err)
	}
	runtimeExternal.WriteString("receipt-A")
	runtimeExternal.Write(repeatByte(0x22, 32))

	program := `
import json, runpy, sys
m = runpy.run_path(sys.argv[1])
rows = [{
    "path":"a", "source":"SNAPSHOT", "bytes_u64":"1",
    "sha256":"11" * 32,
}]
input_digest = m["inventory_digest"](rows, "INPUT")
static = m["static_plan_generation_preimage"]({
    "tag":2, "renderer_input_inventory_sha256":input_digest,
}, input_digest)
runtime0 = m["runtime_generation_preimage"]({
    "tag":0, "integration_generation_u64":"1",
})
runtime1 = m["runtime_generation_preimage"]({
    "tag":1, "receipt_id":"receipt-A", "receipt_sha256":"22" * 32,
})
static_runtime_rejected = False
try:
    m["runtime_generation_preimage"]({
        "tag":2, "renderer_input_inventory_sha256":input_digest,
    })
except m["ValidationError"] as exc:
    static_runtime_rejected = (
        exc.category == "invalidation"
        and "INVALIDATION_STATIC_TAG_IN_RUNTIME_RECEIPT" in exc.message
    )
print(json.dumps({
    "input_digest":input_digest, "static_hex":static.hex(),
    "runtime0_hex":runtime0.hex(), "runtime1_hex":runtime1.hex(),
    "static_runtime_rejected":static_runtime_rejected,
}, sort_keys=True))
`
	var got struct {
		InputDigest           string `json:"input_digest"`
		StaticHex             string `json:"static_hex"`
		Runtime0Hex           string `json:"runtime0_hex"`
		Runtime1Hex           string `json:"runtime1_hex"`
		StaticRuntimeRejected bool   `json:"static_runtime_rejected"`
	}
	if err := json.Unmarshal(runValidatorPython(t, program), &got); err != nil {
		t.Fatal(err)
	}
	if got.InputDigest != frozenInput ||
		got.StaticHex != hex.EncodeToString(staticPreimage) ||
		got.Runtime0Hex != hex.EncodeToString(runtimeInternal) ||
		got.Runtime1Hex != hex.EncodeToString(runtimeExternal.Bytes()) ||
		!got.StaticRuntimeRejected {
		t.Fatalf("P54 Go/Python generation vector mismatch: %#v", got)
	}
}

func TestRoadmapStagedValidatorStaticGenerationMalformedCorpus(t *testing.T) {
	program := `
import json, runpy, sys
m = runpy.run_path(sys.argv[1])
expected = "11" * 32

def rejected(value, code):
    try:
        m["static_plan_generation_preimage"](value, expected)
    except m["ValidationError"] as exc:
        return exc.category == "invalidation" and code in exc.message
    return False

cases = {
    "runtime_tag0": rejected(
        {"tag":0, "integration_generation_u64":"1"},
        "INVALIDATION_RUNTIME_TAG_IN_STATIC_PLAN",
    ),
    "runtime_tag1": rejected(
        {"tag":1, "receipt_id":"x", "receipt_sha256":"22" * 32},
        "INVALIDATION_RUNTIME_TAG_IN_STATIC_PLAN",
    ),
    "bool_tag": rejected(
        {"tag":True, "renderer_input_inventory_sha256":expected},
        "INVALIDATION_STATIC_GENERATION_TAG_INVALID",
    ),
    "float_tag": rejected(
        {"tag":2.0, "renderer_input_inventory_sha256":expected},
        "INVALIDATION_STATIC_GENERATION_TAG_INVALID",
    ),
    "missing_tag": rejected(
        {"renderer_input_inventory_sha256":expected},
        "INVALIDATION_STATIC_GENERATION_TAG_INVALID",
    ),
    "missing_digest": rejected(
        {"tag":2}, "INVALIDATION_STATIC_GENERATION_TAG_INVALID",
    ),
    "extra_field": rejected(
        {"tag":2, "renderer_input_inventory_sha256":expected, "extra":0},
        "INVALIDATION_STATIC_GENERATION_TAG_INVALID",
    ),
    "uppercase": rejected(
        {"tag":2, "renderer_input_inventory_sha256":"AA" * 32},
        "INVALIDATION_STATIC_INVENTORY_DIGEST_INVALID",
    ),
    "short": rejected(
        {"tag":2, "renderer_input_inventory_sha256":"11"},
        "INVALIDATION_STATIC_INVENTORY_DIGEST_INVALID",
    ),
    "all_zero": rejected(
        {"tag":2, "renderer_input_inventory_sha256":"00" * 32},
        "INVALIDATION_STATIC_INVENTORY_DIGEST_INVALID",
    ),
    "mismatch": rejected(
        {"tag":2, "renderer_input_inventory_sha256":"22" * 32},
        "INVALIDATION_STATIC_INVENTORY_MISMATCH",
    ),
}
duplicate_rejected = False
try:
    m["strict_json_loads"](
        '{"tag":2,"tag":2,"renderer_input_inventory_sha256":"' + expected + '"}',
        "static-generation", category="invalidation",
    )
except m["ValidationError"] as exc:
    duplicate_rejected = exc.category == "invalidation"
cases["duplicate_tag"] = duplicate_rejected
print(json.dumps(cases, sort_keys=True))
`
	var got map[string]bool
	if err := json.Unmarshal(runValidatorPython(t, program), &got); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{
		"runtime_tag0", "runtime_tag1", "bool_tag", "float_tag",
		"missing_tag", "missing_digest", "extra_field", "uppercase", "short",
		"all_zero", "mismatch", "duplicate_tag",
	} {
		if !got[name] {
			t.Fatalf("P54 malformed case %s did not fail closed: %#v", name, got)
		}
	}
}

func TestRoadmapStagedValidatorStaticInvalidationSnapshotBinding(t *testing.T) {
	t.Parallel()
	program := `
import copy, hashlib, json, runpy, sys
m = runpy.run_path(sys.argv[1])

def load(path):
    return m["strict_json_loads"](
        (m["ROOT"] / path).read_bytes(), path,
    )

graph = load(m["PLAN_INVALIDATION_PATH"])
sources = {
    1:load(m["AUTHORITY_REGISTRY_PATH"]),
    2:load(m["OUTPUT_CONTENT_REGISTRY_PATH"]),
    3:load(m["PROOF_POLICY_PATH"]),
    6:load(m["EXTERNAL_CAPABILITIES_PATH"]),
    7:load(m["TASK_GRAPH_PATH"]),
    9:load(m["CANONICAL_TASK_IO_PATH"]),
    10:load(m["EVIDENCE_CONTRACTS_PATH"]),
    12:load(m["CANONICAL_COVERAGE_PATH"]),
}
input_digest = graph["nodes"][0]["generation_ref"][
    "renderer_input_inventory_sha256"
]
stats = m["validate_invalidation_graph_structure"](
    graph, input_digest, sources,
)

one_node_mismatch = copy.deepcopy(graph)
one_node_mismatch["nodes"][1]["generation_ref"] = {
    "tag":2, "renderer_input_inventory_sha256":"44" * 32,
}
one_node_rejected = False
try:
    m["validate_invalidation_graph_structure"](
        one_node_mismatch, input_digest, sources,
    )
except m["ValidationError"] as exc:
    one_node_rejected = "INVALIDATION_STATIC_INVENTORY_MISMATCH" in exc.message

old_schema = copy.deepcopy(graph)
old_schema["schema"] = "tetra.v1.invalidation-graph.v2"
old_schema_rejected = False
try:
    m["validate_invalidation_graph_structure"](
        old_schema, input_digest, sources,
    )
except m["ValidationError"] as exc:
    old_schema_rejected = "INVALIDATION_GRAPH_SCHEMA_VERSION" in exc.message

input_mutation_rejected = False
try:
    m["validate_invalidation_graph_structure"](graph, "12" * 32, sources)
except m["ValidationError"] as exc:
    input_mutation_rejected = "INVALIDATION_STATIC_INVENTORY_MISMATCH" in exc.message

future_content = copy.deepcopy(graph)
future_content["nodes"][0]["content_sha256"] = "51" * 32
future_content_rejected = False
try:
    m["validate_invalidation_graph_structure"](
        future_content, input_digest, sources,
    )
except m["ValidationError"] as exc:
    future_content_rejected = (
        "INVALIDATION_DECLARATION_DIGEST_MISMATCH" in exc.message
    )

snapshot = [{
    "path":"a", "source":"SNAPSHOT", "bytes_u64":"1",
    "sha256":"11" * 32,
}]
snapshot_digest = m["inventory_digest"](snapshot, "INPUT")
with_output = snapshot + [{
    "path":m["TRANSACTION_OUTPUT_PATHS"][0],
    "source":"STAGED", "bytes_u64":"2",
    "sha256":"51" * 32,
}]
changed_output = copy.deepcopy(with_output)
changed_output[1]["sha256"] = "52" * 32
output_stable = (
    m["inventory_digest"](with_output, "INPUT") == snapshot_digest
    and m["inventory_digest"](changed_output, "INPUT") == snapshot_digest
)
output_as_input_rejected = False
wrong_source = copy.deepcopy(with_output)
wrong_source[1]["source"] = "SNAPSHOT"
try:
    m["inventory_digest"](wrong_source, "INPUT")
except m["ValidationError"] as exc:
    output_as_input_rejected = exc.category == "inventory"

alternate_bindings_rejected = True
alternate_digests = (
    m["inventory_digest"](with_output, "STAGED"),
    m["inventory_digest"](with_output, "VALIDATION"),
    graph["plan_authority_sha256"],
    hashlib.sha256(b"output-3-invalidation-authority").hexdigest(),
    hashlib.sha256(b"generation-pointer-authority").hexdigest(),
)
for digest in alternate_digests:
    try:
        m["static_plan_generation_preimage"]({
            "tag":2, "renderer_input_inventory_sha256":digest,
        }, input_digest)
    except m["ValidationError"] as exc:
        alternate_bindings_rejected = (
            alternate_bindings_rejected
            and "INVALIDATION_STATIC_INVENTORY_MISMATCH" in exc.message
        )
    else:
        alternate_bindings_rejected = False

cross_bound = m["cross_bind_static_input_inventory"](
    input_digest, input_digest, input_digest, input_digest,
) == input_digest
cross_mismatch_rejected = False
try:
    m["cross_bind_static_input_inventory"](
        input_digest, input_digest, "66" * 32, input_digest,
    )
except m["ValidationError"] as exc:
    cross_mismatch_rejected = "INVALIDATION_STATIC_INVENTORY_MISMATCH" in exc.message

print(json.dumps({
    "nodes":stats["nodes"], "one_node_rejected":one_node_rejected,
    "old_schema_rejected":old_schema_rejected,
    "input_mutation_rejected":input_mutation_rejected,
    "output_stable":output_stable,
    "output_as_input_rejected":output_as_input_rejected,
    "alternate_bindings_rejected":alternate_bindings_rejected,
    "future_content_rejected":future_content_rejected,
    "cross_bound":cross_bound,
    "cross_mismatch_rejected":cross_mismatch_rejected,
}, sort_keys=True))
`
	var got struct {
		Nodes                     int  `json:"nodes"`
		OneNodeRejected           bool `json:"one_node_rejected"`
		OldSchemaRejected         bool `json:"old_schema_rejected"`
		InputMutationRejected     bool `json:"input_mutation_rejected"`
		OutputStable              bool `json:"output_stable"`
		OutputAsInputRejected     bool `json:"output_as_input_rejected"`
		AlternateBindingsRejected bool `json:"alternate_bindings_rejected"`
		FutureContentRejected     bool `json:"future_content_rejected"`
		CrossBound                bool `json:"cross_bound"`
		CrossMismatchRejected     bool `json:"cross_mismatch_rejected"`
	}
	if err := json.Unmarshal(runValidatorPython(t, program), &got); err != nil {
		t.Fatal(err)
	}
	if got.Nodes != 1932 || !got.OneNodeRejected || !got.OldSchemaRejected ||
		!got.InputMutationRejected || !got.OutputStable ||
		!got.OutputAsInputRejected || !got.AlternateBindingsRejected ||
		!got.FutureContentRejected || !got.CrossBound ||
		!got.CrossMismatchRejected {
		t.Fatalf("P54 snapshot binding result = %#v", got)
	}
}

func TestRoadmapStagedValidatorStaticDeclarationCrossLanguageVector(t *testing.T) {
	rowJCS := []byte(`{"id":"V1-000"}`)
	var preimage bytes.Buffer
	preimage.WriteString("tetra-static-declaration-row-v1\x00")
	preimage.WriteByte(1)
	preimage.WriteByte(7)
	for _, field := range [][]byte{[]byte("TASK"), []byte("V1-000"), rowJCS} {
		if err := binary.Write(
			&preimage, binary.BigEndian, uint32(len(field)),
		); err != nil {
			t.Fatal(err)
		}
		preimage.Write(field)
	}
	wantDigest := sha256.Sum256(preimage.Bytes())
	const frozenDigest = "7594f8f4934fbc8fa1f5ad589df1eebd3dbd9a04711612c3a58d0e2684a658c6"
	if hex.EncodeToString(wantDigest[:]) != frozenDigest {
		t.Fatalf("independent declaration vector drifted: %x", wantDigest)
	}

	program := `
import json, runpy, sys
m = runpy.run_path(sys.argv[1])
row = {"id":"V1-000"}
preimage = m["static_declaration_preimage"](
    1, 7, "TASK", "V1-000", row,
)
print(json.dumps({
    "preimage_hex":preimage.hex(),
    "digest":m["static_declaration_digest"](
        1, 7, "TASK", "V1-000", row,
    ),
    "node_domain_separated":m["static_declaration_digest"](
        3, 10, "EVIDENCE_CONTRACT", "V1-000",
        {"id":"EV-V1-000", "task_id":"V1-000"},
    ) != m["static_declaration_digest"](
        4, 10, "EVIDENCE_CONTRACT", "V1-000",
        {"id":"EV-V1-000", "task_id":"V1-000"},
    ),
}, sort_keys=True))
`
	var got struct {
		PreimageHex         string `json:"preimage_hex"`
		Digest              string `json:"digest"`
		NodeDomainSeparated bool   `json:"node_domain_separated"`
	}
	if err := json.Unmarshal(runValidatorPython(t, program), &got); err != nil {
		t.Fatal(err)
	}
	if got.PreimageHex != hex.EncodeToString(preimage.Bytes()) ||
		got.Digest != frozenDigest || !got.NodeDomainSeparated {
		t.Fatalf("P54 declaration Go/Python vector mismatch: %#v", got)
	}
}

func TestRoadmapStagedValidatorStaticDeclarationNegativeCorpus(t *testing.T) {
	program := `
import copy, json, runpy, sys
m = runpy.run_path(sys.argv[1])
content = {
    "path":"docs/a", "authority_class":"CONTENT_AUTHORITY",
}
pointer = {
    "path":"docs/p", "authority_class":"GENERATION_POINTER",
}
proof = {"task_id":"V1-000"}
output_content = {"task_id":"V1-000", "locator":"result"}
output_content_id = m["output_content_declaration_row_id"]("V1-000", "result")
capability = {"capability_id":"CAP-A"}
task = {"id":"V1-000"}
task_io = {"id":"IO-V1-000", "task_id":"V1-000"}
evidence = {"id":"EV-V1-000", "task_id":"V1-000"}
sources = {
    1:{"entries":[content, pointer]},
    2:{"rows":[output_content]},
    3:{"proof_contracts":[proof]},
    6:{"capabilities":[capability]},
    7:{"bootstrap_tasks":[], "tasks":[task]},
    9:{"bootstrap_tasks":[], "tasks":[task_io]},
    10:{"bootstrap_contracts":[], "contracts":[evidence]},
    12:{
        "mappings":[{"old_id":"REL-0.1"}],
        "new_task_coverage":{"V1-000":["REL-0.1"]},
        "cross_phase_references":{
            "A7-RC":{"new_task_ids":["V1-135A"], "external":True},
        },
    },
}

def ref(output, kind, row_id):
    return {
        "source_output_index":output, "row_kind":kind, "row_id":row_id,
    }

def rejects(function, code):
    try:
        function()
    except m["ValidationError"] as exc:
        return exc.category == "invalidation" and code in exc.message
    return False

valid = []
for node_kind, output, row_kind, row_id in [
    (0, 1, "AUTHORITY_ENTRY", "docs/a"),
    (0, 2, "OUTPUT_CONTENT", output_content_id),
    (0, 3, "PROOF_CONTRACT", "V1-000"),
    (0, 6, "EXTERNAL_CAPABILITY", "CAP-A"),
    (0, 9, "TASK_INPUT", "V1-000"),
    (0, 12, "OLD_TASK_COVERAGE", "REL-0.1"),
    (0, 12, "NEW_TASK_COVERAGE", "V1-000"),
    (0, 12, "CROSS_PHASE_REFERENCE", "A7-RC"),
    (1, 7, "TASK", "V1-000"),
    (2, 9, "TASK_OUTPUT", "V1-000"),
    (3, 10, "EVIDENCE_CONTRACT", "V1-000"),
    (6, 1, "AUTHORITY_ENTRY", "docs/a"),
    (7, 6, "EXTERNAL_CAPABILITY", "CAP-A"),
    (8, 1, "AUTHORITY_ENTRY", "docs/p"),
    (9, 10, "EVIDENCE_CONTRACT", "V1-000"),
    (10, 10, "EVIDENCE_CONTRACT", "V1-000"),
]:
    declaration, row = m["resolve_static_declaration_row"](
        ref(output, row_kind, row_id), node_kind, sources,
    )
    valid.append(bool(m["static_declaration_digest"](
        node_kind, output, row_kind, row_id, row,
    )))

duplicate = copy.deepcopy(sources)
duplicate[7]["tasks"].append(copy.deepcopy(task))
bad_io = copy.deepcopy(sources)
bad_io[9]["tasks"][0]["id"] = "IO-V1-999"
forbidden = copy.deepcopy(task)
forbidden["generation_ref"] = {
    "tag":0, "integration_generation_u64":"1",
}
forbidden_rows = []
for field in (
    "plan_authority_sha256", "transaction_id",
    "producer_result_receipt_sha256", "integration_generation_u64",
):
    row = copy.deepcopy(task)
    row[field] = "1"
    forbidden_rows.append(row)
bad_wrapper = copy.deepcopy(sources)
bad_wrapper[12]["cross_phase_references"]["A7-RC"]["extra"] = 1
forbidden_output_aliases = all(
    rejects(
        lambda output=output:m["resolve_static_declaration_row"](
            ref(output, "TASK", "V1-000"), 1, sources,
        ),
        "INVALIDATION_DECLARATION_REF_INVALID",
    )
    for output in (1, 2, 3, 4, 5, 6, 8, 9, 10, 11, 12, 13, 14, 15, 16)
)
cases = {
    "forbidden_output_aliases":forbidden_output_aliases,
    "wrong_source_pair": rejects(
        lambda:m["resolve_static_declaration_row"](
            ref(7, "TASK_INPUT", "V1-000"), 0, sources,
        ), "INVALIDATION_DECLARATION_REF_INVALID",
    ),
    "wrong_node_pair": rejects(
        lambda:m["resolve_static_declaration_row"](
            ref(9, "TASK_INPUT", "V1-000"), 1, sources,
        ), "INVALIDATION_DECLARATION_KIND_MISMATCH",
    ),
    "missing": rejects(
        lambda:m["resolve_static_declaration_row"](
            ref(7, "TASK", "V1-999"), 1, sources,
        ), "INVALIDATION_DECLARATION_ROW_MISSING",
    ),
    "duplicate": rejects(
        lambda:m["resolve_static_declaration_row"](
            ref(7, "TASK", "V1-000"), 1, duplicate,
        ), "INVALIDATION_DECLARATION_ROW_DUPLICATE",
    ),
    "mismatched_task_io": rejects(
        lambda:m["resolve_static_declaration_row"](
            ref(9, "TASK_INPUT", "V1-000"), 0, bad_io,
        ), "INVALIDATION_DECLARATION_KIND_MISMATCH",
    ),
    "wrong_authority_class": rejects(
        lambda:m["resolve_static_declaration_row"](
            ref(1, "AUTHORITY_ENTRY", "docs/a"), 8, sources,
        ), "INVALIDATION_DECLARATION_KIND_MISMATCH",
    ),
    "runtime_field": rejects(
        lambda:m["static_declaration_digest"](
            1, 7, "TASK", "V1-000", forbidden,
        ), "INVALIDATION_DECLARATION_FIELD_FORBIDDEN",
    ),
    "all_forbidden_field_classes": all(
        rejects(
            lambda row=row:m["static_declaration_digest"](
                1, 7, "TASK", "V1-000", row,
            ),
            "INVALIDATION_DECLARATION_FIELD_FORBIDDEN",
        )
        for row in forbidden_rows
    ),
    "extra_wrapper_field": rejects(
        lambda:m["resolve_static_declaration_row"](
            ref(12, "CROSS_PHASE_REFERENCE", "A7-RC"), 0, bad_wrapper,
        ), "INVALIDATION_DECLARATION_REF_INVALID",
    ),
}
cases["all_valid"] = all(valid)
print(json.dumps(cases, sort_keys=True))
`
	var got map[string]bool
	if err := json.Unmarshal(runValidatorPython(t, program), &got); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{
		"all_valid", "forbidden_output_aliases", "wrong_source_pair",
		"wrong_node_pair", "all_forbidden_field_classes",
		"missing", "duplicate", "mismatched_task_io",
		"wrong_authority_class", "runtime_field", "extra_wrapper_field",
	} {
		if !got[name] {
			t.Fatalf("P54 declaration case %s did not fail closed: %#v", name, got)
		}
	}
}

func TestRoadmapStagedValidatorRFC8785CrossLanguageVector(t *testing.T) {
	program := `
import hashlib, json, runpy, sys
m = runpy.run_path(sys.argv[1])
fixture = {
    "😀":"😀", "€":"€", "é":"é",
    "control":"\b\t\n\f\r\x00", "<>&":"<>&",
    "n":9007199254740991,
}
canonical = m["jcs_canonicalize"](fixture, "cross-language vector")
digest = hashlib.sha256(
    b"tetra-rfc8785-cross-language-vector-v1\x00" + canonical
).hexdigest()
non_nfc_rejected = False
try:
    m["RepoView"]._parts("e\u0301/path")
except m["ValidationError"] as exc:
    non_nfc_rejected = exc.category == "staged-root"
print(json.dumps({
    "canonical_hex": canonical.hex(), "digest": digest,
    "non_nfc_rejected": non_nfc_rejected,
}, sort_keys=True))
`
	var got struct {
		CanonicalHex   string `json:"canonical_hex"`
		Digest         string `json:"digest"`
		NonNFCRejected bool   `json:"non_nfc_rejected"`
	}
	if err := json.Unmarshal(runValidatorPython(t, program), &got); err != nil {
		t.Fatal(err)
	}
	want := `{"<>&":"<>&","control":"\b\t\n\f\r\u0000",` +
		`"n":9007199254740991,"é":"é","€":"€","😀":"😀"}`
	if got.CanonicalHex != hex.EncodeToString([]byte(want)) {
		t.Fatalf("Python RFC8785 bytes = %s, want %x", got.CanonicalHex, want)
	}
	const wantDigest = "e4d3cc5074e964b8955dafea90b8e7edc33d43325941797d7a3f5cb274310c9b"
	if got.Digest != wantDigest || !got.NonNFCRejected {
		t.Fatalf("Python RFC8785/non-NFC result = %#v", got)
	}
}

func TestRoadmapStagedValidatorEmbeddedDigestSubstitutionRejected(t *testing.T) {
	program := `
import json, runpy, sys
m = runpy.run_path(sys.argv[1])
receipt = {"schema":"fixture", "copied_bytes_u64":"1"}
bound = m["domain_jcs_digest"](
    m["AUTHORING_STAGE_COPY_DOMAIN"], receipt, "copy receipt"
)
receipt["copied_bytes_u64"] = "2"
rejected = bound != m["domain_jcs_digest"](
    m["AUTHORING_STAGE_COPY_DOMAIN"], receipt, "copy receipt"
)
print(json.dumps({"substitution_rejected":rejected}))
`
	var got struct {
		SubstitutionRejected bool `json:"substitution_rejected"`
	}
	if err := json.Unmarshal(runValidatorPython(t, program), &got); err != nil {
		t.Fatal(err)
	}
	if !got.SubstitutionRejected {
		t.Fatal("embedded control-object substitution was accepted")
	}
}

func TestRoadmapStagedValidatorAuthoringProfileIsNonPromotional(t *testing.T) {
	raw, err := os.ReadFile(filepath.Join(
		releasefixture.Root(t, "roadmap"), "docs", "contracts", "release",
		"v1-roadmap-execution-receipts.v1.schema.json",
	))
	if err != nil {
		t.Fatal(err)
	}
	var schema struct {
		Defs map[string]struct {
			Required   []string                  `json:"required"`
			Properties map[string]map[string]any `json:"properties"`
		} `json:"$defs"`
	}
	if err := json.Unmarshal(raw, &schema); err != nil {
		t.Fatal(err)
	}
	copyReceipt := schema.Defs["AuthoringStageCopyReceiptV1"]
	context := schema.Defs["RoadmapAuthoringValidationContextV1"]
	journal := schema.Defs["PreparedJournalCoreV2"]
	report := schema.Defs["RoadmapAuthoringValidationReportV1"]
	for _, forbidden := range []string{
		"staged_validation_context_sha256",
		"staged_validation_report_sha256",
		"prepared_journal_envelope_sha256",
	} {
		if _, exists := journal.Properties[forbidden]; exists {
			t.Fatalf("journal core reintroduced digest cycle field %q", forbidden)
		}
	}
	if got := context.Properties["profile"]["const"]; got != "AUTHORING_NONPROMOTION" {
		t.Fatalf("context profile = %v", got)
	}
	if got := report.Properties["promotion_eligible"]["const"]; got != false {
		t.Fatalf("report promotion eligibility = %v", got)
	}
	if got := copyReceipt.Properties["provenance_scope"]["const"]; got !=
		"CONTEXT_BOUND_RENDERER_PRODUCED_NOT_SOURCE_OR_STAGE_OBSERVED_BY_VALIDATOR" {
		t.Fatalf("stage-copy provenance scope = %v", got)
	}
	for _, field := range []string{
		"stage_copy_receipt", "stage_copy_receipt_sha256",
		"stage_copy_receipt_digest_domain", "nonclaims",
	} {
		if _, exists := context.Properties[field]; !exists {
			t.Fatalf("authoring context lacks %q", field)
		}
	}
	for _, field := range []string{
		"validation_full_pass1_sha256", "staged_subset_pass1_sha256",
		"validation_full_pass2_sha256", "staged_subset_pass2_sha256",
		"validator_observation_scope", "nonclaims",
	} {
		if _, exists := report.Properties[field]; !exists {
			t.Fatalf("authoring report lacks %q", field)
		}
	}
	for _, forbidden := range []string{
		"bootstrap_trust_bundle", "engine_a_verdict", "engine_b_verdict",
		"controller_reverified", "execution_authority",
	} {
		if _, exists := context.Properties[forbidden]; exists {
			t.Fatalf("authoring context contains runtime field %q", forbidden)
		}
		if _, exists := report.Properties[forbidden]; exists {
			t.Fatalf("authoring report contains runtime field %q", forbidden)
		}
	}
}

func repeatByte(value byte, count int) []byte {
	result := make([]byte, count)
	for index := range result {
		result[index] = value
	}
	return result
}

func TestRoadmapStagedValidatorRepoViewIsDescriptorRelativeAndNoFollow(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	if err := os.MkdirAll(filepath.Join(root, "safe"), 0o700); err != nil {
		t.Fatal(err)
	}
	valuePath := filepath.Join(root, "safe", "value.json")
	if err := os.WriteFile(valuePath, []byte("{}\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("value.json", filepath.Join(root, "safe", "escape.json")); err != nil {
		t.Fatal(err)
	}
	rootFile, err := os.Open(root)
	if err != nil {
		t.Fatal(err)
	}
	defer rootFile.Close()

	program := `
import json, runpy, sys
m = runpy.run_path(sys.argv[1])
view = m["RepoView"](int(sys.argv[2]))
safe = view.read_bytes("safe/value.json", 1024)
symlink_rejected = False
try:
    view.read_bytes("safe/escape.json", 1024)
except m["ValidationError"] as exc:
    symlink_rejected = exc.category == "staged-root"
print(json.dumps({"safe": safe.decode("ascii"), "symlink_rejected": symlink_rejected}))
`
	cmd := exec.Command(
		"python3", "-c", program, stagedValidatorPath(t), "3",
	)
	cmd.ExtraFiles = []*os.File{rootFile}
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("RepoView probe failed: %v\n%s", err, out)
	}
	var got struct {
		Safe            string `json:"safe"`
		SymlinkRejected bool   `json:"symlink_rejected"`
	}
	if err := json.Unmarshal(out, &got); err != nil {
		t.Fatal(err)
	}
	if got.Safe != "{}\n" || !got.SymlinkRejected {
		t.Fatalf("RepoView result = %#v", got)
	}
}

func TestRoadmapStagedValidatorTraversalLimitsFailClosed(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	rootFile, err := os.Open(root)
	if err != nil {
		t.Fatal(err)
	}
	defer rootFile.Close()
	program := `
import json, runpy, sys, time
m = runpy.run_path(sys.argv[1])

def rejected(call, category="staged-root"):
    try:
        call()
    except m["ValidationError"] as exc:
        return exc.category == category
    return False

depth = rejected(lambda: m["RepoView"]._parts("/".join(["a"] * 65)))
path_profile = rejected(lambda: m["RepoView"]._parts("docs/name:escape"))
json_depth = rejected(
    lambda: m["strict_json_loads"]("[" * 65 + "0" + "]" * 65, "nested"),
    "schema",
)
nested = 0
for _ in range(65):
    nested = [nested]
jcs_depth = rejected(lambda: m["jcs_canonicalize"](nested, "nested"), "schema")
rows = rejected(lambda: m["checked_limit_add"](4096, 1, 4096, "rows"))
entries = rejected(lambda: m["checked_limit_add"](1048576, 1, 1048576, "entries"))
aggregate = rejected(lambda: m["checked_limit_add"](536870912, 1, 536870912, "bytes"))

with m["RepoView"](int(sys.argv[2])) as view:
    original = m["os"].listdir
    m["os"].listdir = lambda descriptor: ["x"] * 16385
    per_directory = rejected(view.inventory_file_rows)
    m["os"].listdir = original

with m["RepoView"](int(sys.argv[2])) as view:
    view.set_deadline(0, 1)
    deadline = rejected(view.inventory_file_rows)

print(json.dumps({
    "depth": depth, "path_profile": path_profile,
    "json_depth": json_depth, "jcs_depth": jcs_depth,
    "rows": rows, "entries": entries,
    "aggregate": aggregate, "per_directory": per_directory,
    "deadline": deadline,
}, sort_keys=True))
`
	cmd := exec.Command("python3", "-c", program, stagedValidatorPath(t), "3")
	cmd.ExtraFiles = []*os.File{rootFile}
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("resource-limit probe failed: %v\n%s", err, out)
	}
	var got map[string]bool
	if err := json.Unmarshal(out, &got); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{
		"depth", "path_profile", "json_depth", "jcs_depth", "rows", "entries", "aggregate",
		"per_directory", "deadline",
	} {
		if !got[name] {
			t.Fatalf("resource limit %s did not fail closed: %#v", name, got)
		}
	}
}

func TestRoadmapStagedValidatorRejectsReadbackSealWindowMutation(t *testing.T) {
	reportFile := newSealableMemfd(t)
	defer reportFile.Close()
	program := `
import fcntl, json, os, runpy, sys
m = runpy.run_path(sys.argv[1])
descriptor = int(sys.argv[2])
original_fcntl = fcntl.fcntl
injected = False

def rival_write_before_seal(fd, operation, argument=0):
    global injected
    if operation == fcntl.F_ADD_SEALS and not injected:
        os.pwrite(fd, b"X", 0)
        injected = True
    return original_fcntl(fd, operation, argument)

fcntl.fcntl = rival_write_before_seal
rejected = False
try:
    m["publish_report_descriptor"](descriptor, {"schema":"fixture", "result":"PASS"})
except m["ValidationError"] as exc:
    rejected = exc.category == "report"
finally:
    fcntl.fcntl = original_fcntl
seals = original_fcntl(descriptor, fcntl.F_GET_SEALS)
size = os.fstat(descriptor).st_size
print(json.dumps({
    "injected": injected, "rejected": rejected, "seals": seals,
    "size": size,
}))
`
	cmd := exec.Command("python3", "-c", program, stagedValidatorPath(t), "3")
	cmd.ExtraFiles = []*os.File{reportFile}
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("seal-window mutation probe failed: %v\n%s", err, out)
	}
	var got struct {
		Injected bool `json:"injected"`
		Rejected bool `json:"rejected"`
		Seals    int  `json:"seals"`
		Size     int  `json:"size"`
	}
	if err := json.Unmarshal(out, &got); err != nil {
		t.Fatal(err)
	}
	if !got.Injected || !got.Rejected || got.Seals == 0 || got.Size == 0 {
		t.Fatalf("seal-window mutation result = %#v", got)
	}
}

func TestLegacyP40WorkspaceProjectionIsOutsideActiveAuthority(t *testing.T) {
	assertPathsOutsideActiveAuthority(
		t,
		".workflow/tetra-v1-roadmap-ultra-rearchitecture/task-io.json",
	)
}

func TestRoadmapStagedValidatorP43UnifiedTopology(t *testing.T) {
	program := `
import copy, json, runpy, sys
m = runpy.run_path(sys.argv[1])
path = m["TASK_GRAPH_PATH"]
graph = m["strict_json_loads"]((m["ROOT"] / path).read_bytes(), path)
stats = m["validate_unified_graph_contract"](graph)
rejected = False
mutated = copy.deepcopy(graph)
mutated["unified_hard_edge_count"] -= 1
try:
    m["validate_unified_graph_contract"](mutated)
except m["ValidationError"] as exc:
    rejected = exc.category == "graph"
print(json.dumps({"stats": stats, "mutation_rejected": rejected}, sort_keys=True))
`
	var got struct {
		Stats struct {
			ProductNodes   int `json:"product_nodes"`
			ProductEdges   int `json:"product_edges"`
			BootstrapNodes int `json:"bootstrap_nodes"`
			BootstrapEdges int `json:"bootstrap_edges"`
			BoundaryEdges  int `json:"boundary_edges"`
			UnifiedNodes   int `json:"unified_nodes"`
			UnifiedEdges   int `json:"unified_edges"`
		} `json:"stats"`
		MutationRejected bool `json:"mutation_rejected"`
	}
	if err := json.Unmarshal(runValidatorPython(t, program), &got); err != nil {
		t.Fatal(err)
	}
	if got.Stats.ProductNodes != 140 || got.Stats.ProductEdges != 306 ||
		got.Stats.BootstrapNodes != 6 || got.Stats.BootstrapEdges != 5 ||
		got.Stats.BoundaryEdges != 1 || got.Stats.UnifiedNodes != 146 ||
		got.Stats.UnifiedEdges != 312 || !got.MutationRejected {
		t.Fatalf("unified topology result = %#v", got)
	}
}

func TestRoadmapStagedValidatorAuthorityContentMerkle(t *testing.T) {
	rows := []struct {
		Path       string
		Kind       byte
		SchemaID   string
		Bytes      uint64
		DigestRule byte
		Digest     [32]byte
	}{
		{
			Path: "a.json", Kind: 0, SchemaID: "schema-a", Bytes: 7,
			DigestRule: 0, Digest: sha256.Sum256([]byte("alpha")),
		},
		{
			Path: "tree", Kind: 1, SchemaID: "schema-tree", Bytes: 19,
			DigestRule: 1, Digest: sha256.Sum256([]byte("tree")),
		},
	}
	leaves := make([][32]byte, 0, len(rows))
	for _, row := range rows {
		var framed bytes.Buffer
		_ = binary.Write(&framed, binary.BigEndian, uint32(len(row.Path)))
		framed.WriteString(row.Path)
		framed.WriteByte(row.Kind)
		_ = binary.Write(&framed, binary.BigEndian, uint32(len(row.SchemaID)))
		framed.WriteString(row.SchemaID)
		_ = binary.Write(&framed, binary.BigEndian, row.Bytes)
		framed.WriteByte(row.DigestRule)
		framed.Write(row.Digest[:])
		leafPreimage := append(
			[]byte{0}, []byte("tetra-authority-content-row-v2\x00")...,
		)
		leafPreimage = append(leafPreimage, framed.Bytes()...)
		leaves = append(leaves, sha256.Sum256(leafPreimage))
	}
	internal := append([]byte{1}, leaves[0][:]...)
	internal = append(internal, leaves[1][:]...)
	want := sha256.Sum256(internal)

	program := `
import hashlib, json, runpy, sys
m = runpy.run_path(sys.argv[1])
rows = [
    {"path":"a.json", "kind":"FILE", "schema_id":"schema-a", "bytes_u64":"7",
     "digest_rule":"SHA256_BYTES", "sha256":hashlib.sha256(b"alpha").hexdigest()},
    {"path":"tree", "kind":"TREE", "schema_id":"schema-tree", "bytes_u64":"19",
     "digest_rule":"TREE_V2", "sha256":hashlib.sha256(b"tree").hexdigest()},
]
print(json.dumps({"root":m["authority_content_merkle"](rows)}))
`
	var got struct {
		Root string `json:"root"`
	}
	if err := json.Unmarshal(runValidatorPython(t, program), &got); err != nil {
		t.Fatal(err)
	}
	if got.Root != hex.EncodeToString(want[:]) {
		t.Fatalf("authority content Merkle root = %s, want %x", got.Root, want)
	}
}

func TestRoadmapStagedValidatorRegistryAndAuthoritySetDomains(t *testing.T) {
	program := `
import copy, json, runpy, sys
m = runpy.run_path(sys.argv[1])
path = m["AUTHORITY_REGISTRY_PATH"]
registry = m["strict_json_loads"]((m["ROOT"] / path).read_bytes(), path)
registry_digest = m["authority_registry_digest"](registry)
set_digest = m["authority_set_digest"](registry)

mutated = copy.deepcopy(registry)
mutated["entries"][0]["schema_id"] += ".mutation"
mutated_registry_digest = m["authority_registry_digest"](mutated)
mutated_set_digest = m["authority_set_digest"](mutated)

reordered = copy.deepcopy(registry)
row = next(row for row in reordered["entries"] if len(row["required_by_ids"]) > 1)
row["required_by_ids"].reverse()
reorder_rejected = False
try:
    m["authority_set_digest"](reordered)
except m["ValidationError"]:
    reorder_rejected = True
print(json.dumps({
    "registry":registry_digest, "set":set_digest,
    "domains_distinct":registry_digest != set_digest,
    "mutation_changes_both":(
        mutated_registry_digest != registry_digest
        and mutated_set_digest != set_digest
    ),
    "reorder_rejected":reorder_rejected,
}))
`
	var got struct {
		Registry            string `json:"registry"`
		Set                 string `json:"set"`
		DomainsDistinct     bool   `json:"domains_distinct"`
		MutationChangesBoth bool   `json:"mutation_changes_both"`
		ReorderRejected     bool   `json:"reorder_rejected"`
	}
	if err := json.Unmarshal(runValidatorPython(t, program), &got); err != nil {
		t.Fatal(err)
	}
	if len(got.Registry) != 64 || len(got.Set) != 64 ||
		!got.DomainsDistinct || !got.MutationChangesBoth ||
		!got.ReorderRejected {
		t.Fatalf("registry authority result = %#v", got)
	}
}

func TestRoadmapStagedValidatorInvalidationAdjacencyMerkle(t *testing.T) {
	t.Parallel()
	program := `
import copy, json, runpy, sys
m = runpy.run_path(sys.argv[1])

def load(path):
    return m["strict_json_loads"](
        (m["ROOT"] / path).read_bytes(), path,
    )

graph = load(m["PLAN_INVALIDATION_PATH"])
sources = {
    1:load(m["AUTHORITY_REGISTRY_PATH"]),
    2:load(m["OUTPUT_CONTENT_REGISTRY_PATH"]),
    3:load(m["PROOF_POLICY_PATH"]),
    6:load(m["EXTERNAL_CAPABILITIES_PATH"]),
    7:load(m["TASK_GRAPH_PATH"]),
    9:load(m["CANONICAL_TASK_IO_PATH"]),
    10:load(m["EVIDENCE_CONTRACTS_PATH"]),
    12:load(m["CANONICAL_COVERAGE_PATH"]),
}
input_digest = graph["nodes"][0]["generation_ref"][
    "renderer_input_inventory_sha256"
]
stats = m["validate_invalidation_graph_structure"](
    graph, input_digest, sources,
)

bad_root = copy.deepcopy(graph)
bad_root["adjacency_merkle_root_sha256"] = "0" * 64
root_rejected = False
try:
    m["validate_invalidation_graph_structure"](
        bad_root, input_digest, sources,
    )
except m["ValidationError"] as exc:
    root_rejected = exc.category == "invalidation"

bad_edge = copy.deepcopy(graph)
bad_edge["direct_edges"][0]["target_key"] = graph["direct_edges"][1]["target_key"]
edge_rejected = False
try:
    m["validate_invalidation_graph_structure"](
        bad_edge, input_digest, sources,
    )
except m["ValidationError"] as exc:
    edge_rejected = exc.category == "invalidation"
print(json.dumps({
    "stats":stats, "root_rejected":root_rejected,
    "edge_rejected":edge_rejected,
}))
`
	var got struct {
		Stats struct {
			Nodes int `json:"nodes"`
			Edges int `json:"edges"`
		} `json:"stats"`
		RootRejected bool `json:"root_rejected"`
		EdgeRejected bool `json:"edge_rejected"`
	}
	if err := json.Unmarshal(runValidatorPython(t, program), &got); err != nil {
		t.Fatal(err)
	}
	if got.Stats.Nodes != 1932 || got.Stats.Edges != 2274 ||
		!got.RootRejected || !got.EdgeRejected {
		t.Fatalf("invalidation graph result = %#v", got)
	}
}

func TestRoadmapStagedValidatorTreeV2(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	tree := filepath.Join(root, "tree")
	if err := os.MkdirAll(filepath.Join(tree, "d"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(tree, "d", "x"), []byte("hi"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(tree, "z"), nil, 0o700); err != nil {
		t.Fatal(err)
	}
	rootFile, err := os.Open(root)
	if err != nil {
		t.Fatal(err)
	}
	defer rootFile.Close()

	type record struct {
		kind    byte
		path    string
		mode    byte
		size    uint64
		content [32]byte
		links   uint32
	}
	records := []record{
		{path: "d"},
		{kind: 1, path: "d/x", size: 2, content: sha256.Sum256([]byte("hi")), links: 1},
		{kind: 1, path: "z", mode: 1, content: sha256.Sum256(nil), links: 1},
	}
	var preimage bytes.Buffer
	preimage.WriteString("tetra-path-tree-v2\x00")
	_ = binary.Write(&preimage, binary.BigEndian, uint32(len(records)))
	for _, item := range records {
		var framed bytes.Buffer
		framed.WriteByte(item.kind)
		_ = binary.Write(&framed, binary.BigEndian, uint32(len(item.path)))
		framed.WriteString(item.path)
		framed.WriteByte(item.mode)
		_ = binary.Write(&framed, binary.BigEndian, item.size)
		framed.Write(item.content[:])
		_ = binary.Write(&framed, binary.BigEndian, item.links)
		framed.Write(make([]byte, 32))
		_ = binary.Write(&preimage, binary.BigEndian, uint32(framed.Len()))
		preimage.Write(framed.Bytes())
	}
	want := sha256.Sum256(preimage.Bytes())

	program := `
import json, runpy, sys
m = runpy.run_path(sys.argv[1])
with m["RepoView"](int(sys.argv[2])) as view:
    digest, payload, entries = view.digest_tree_v2("tree")
print(json.dumps({"digest":digest, "payload":payload, "entries":entries}))
`
	cmd := exec.Command("python3", "-c", program, stagedValidatorPath(t), "3")
	cmd.ExtraFiles = []*os.File{rootFile}
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("TREE_V2 probe failed: %v\n%s", err, out)
	}
	var got struct {
		Digest  string `json:"digest"`
		Payload uint64 `json:"payload"`
		Entries int    `json:"entries"`
	}
	if err := json.Unmarshal(out, &got); err != nil {
		t.Fatal(err)
	}
	if got.Digest != hex.EncodeToString(want[:]) || got.Payload != 2 || got.Entries != 3 {
		t.Fatalf("TREE_V2 result = %#v, want digest %x", got, want)
	}
}

func TestRoadmapStagedValidatorRejectsPartialOrMixedAuthorityMode(t *testing.T) {
	script := stagedValidatorPath(t)
	tests := [][]string{
		{"--root-fd", "3", "--all"},
		{"--context-fd", "4", "--all"},
		{"--report-fd", "5", "--all"},
		{"--root-fd", "3", "--context-fd", "4", "--report-fd", "5", "--graph"},
		{"--root-fd", "3", "--context-fd", "4", "--report-fd", "5", "--all", "--graph"},
	}
	for _, args := range tests {
		args := args
		t.Run(strings.Join(args, "_"), func(t *testing.T) {
			cmd := exec.Command("python3", append([]string{script}, args...)...)
			out, err := cmd.CombinedOutput()
			if err == nil {
				t.Fatalf("invalid authority CLI unexpectedly passed:\n%s", out)
			}
			if !strings.Contains(string(out), "authoritative FD mode requires exactly") {
				t.Fatalf("wrong rejection for %v:\n%s", args, out)
			}
		})
	}
}

func TestLegacyAuthoringReportFixtureIsOutsideActiveAuthority(t *testing.T) {
	assertPathsOutsideActiveAuthority(
		t,
		".workflow/tetra-v1-roadmap-ultra-rearchitecture/"+
			"authoring-validation-context.json",
	)
}

func TestRoadmapStagedValidatorDeveloperOutputIsNotStageEvidence(t *testing.T) {
	cmd := exec.Command("python3", stagedValidatorPath(t), "--graph")
	cmd.Dir = repoRoot(t)
	out, _ := cmd.CombinedOutput()
	var report struct {
		Schema            string `json:"schema"`
		AuthorityMode     string `json:"authority_mode"`
		PromotionEligible bool   `json:"promotion_eligible"`
	}
	if err := json.Unmarshal(out, &report); err != nil {
		t.Fatalf("developer output is not JSON: %v\n%s", err, out)
	}
	if report.Schema != "tetra.v1.roadmap-developer-diagnostic.v1" ||
		report.AuthorityMode != "NON_AUTHORITATIVE_DEVELOPER_PATH" ||
		report.PromotionEligible {
		t.Fatalf("developer output could be confused with stage evidence: %#v", report)
	}
}
