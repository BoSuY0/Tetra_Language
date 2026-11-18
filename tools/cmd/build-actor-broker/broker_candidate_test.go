package main

import (
	"bytes"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"testing"

	"tetra_language/tools/internal/v1roadmapexec/canonical"
)

const candidateMaxBytes = 16 << 20

var candidateHexID = regexp.MustCompile(`^[0-9a-f]{64}$`)

// framedDigestForCandidate reproduces the toolchain-lock identity preimage:
// domain, a NUL separator, the big-endian payload length, and the RFC 8785
// canonical JSON body. It must match validate-toolchain-lock exactly.
func framedDigestForCandidate(t *testing.T, domain string, body any) string {
	t.Helper()
	raw, err := json.Marshal(body)
	if err != nil {
		t.Fatalf("marshal %s body: %v", domain, err)
	}
	payload, err := canonical.CanonicalizeBounded(raw, candidateMaxBytes)
	if err != nil {
		t.Fatalf("canonicalize %s body: %v", domain, err)
	}
	frame := make([]byte, 0, len(domain)+9+len(payload))
	frame = append(frame, domain...)
	frame = append(frame, 0)
	var width [8]byte
	binary.BigEndian.PutUint64(width[:], uint64(len(payload)))
	frame = append(frame, width[:]...)
	frame = append(frame, payload...)
	sum := sha256.Sum256(frame)
	return hex.EncodeToString(sum[:])
}

func candidateContractRoot(t *testing.T) string {
	t.Helper()
	current, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	for {
		if info, err := os.Stat(filepath.Join(current, "docs", "contracts", "actors")); err == nil &&
			info.IsDir() {
			return current
		}
		parent := filepath.Dir(current)
		if parent == current {
			t.Fatal("docs/contracts/actors not found above the test working directory")
		}
		current = parent
	}
}

func loadCandidateObject(t *testing.T, name string) map[string]any {
	t.Helper()
	repo := candidateContractRoot(t)
	path := filepath.Join(repo, "docs", "contracts", "actors", name)
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.UseNumber()
	var object map[string]any
	if err := decoder.Decode(&object); err != nil {
		t.Fatalf("decode %s: %v", name, err)
	}
	return object
}

func recomputeObjectID(t *testing.T, domain, key string, object map[string]any) string {
	t.Helper()
	body := make(map[string]any, len(object)-1)
	for name, value := range object {
		if name != key {
			body[name] = value
		}
	}
	return framedDigestForCandidate(t, domain, body)
}

func stringList(t *testing.T, object map[string]any, key string) []string {
	t.Helper()
	raw, ok := object[key].([]any)
	if !ok {
		t.Fatalf("%s is not an array", key)
	}
	out := make([]string, len(raw))
	for index, value := range raw {
		text, ok := value.(string)
		if !ok {
			t.Fatalf("%s[%d] is not a string", key, index)
		}
		out[index] = text
	}
	return out
}

func intField(t *testing.T, object map[string]any, key string) int {
	t.Helper()
	number, ok := object[key].(json.Number)
	if !ok {
		t.Fatalf("%s is not a number", key)
	}
	value, err := number.Int64()
	if err != nil {
		t.Fatalf("%s not integer: %v", key, err)
	}
	return int(value)
}

func TestBrokerCandidateLaneRowSchemaShape(t *testing.T) {
	object := loadCandidateObject(t, "actor-broker-native-lane-row.v2.json")
	want := []string{
		"ordinal", "lane_kind", "capsule_generation", "capsule_member_count",
		"capsule_members", "product_materializer_count", "product_materializers",
		"direct_consumer_count", "direct_consumers", "byte_producer",
		"source_input_count", "source_inputs", "semantic_input_count",
		"semantic_inputs", "argv", "environment", "network_policy",
		"output_count", "outputs", "relink_contract",
		"invalidation_descendant_count", "invalidation_descendants", "row_id",
	}
	allowed := map[string]bool{}
	for _, key := range want {
		if _, ok := object[key]; !ok {
			t.Fatalf("required lane-row key %s is absent", key)
		}
		allowed[key] = true
	}
	for key := range object {
		if !allowed[key] {
			t.Fatalf("lane-row has property %s outside the closed schema", key)
		}
	}
	if object["lane_kind"] != "ACTOR_BROKER_NATIVE" || intField(t, object, "ordinal") != 4 {
		t.Fatalf("lane_kind or ordinal mismatch: %v / %v", object["lane_kind"], object["ordinal"])
	}
	if object["network_policy"] != "NO_SOCKET" {
		t.Fatalf("network_policy = %v", object["network_policy"])
	}
	if object["relink_contract"] != "ACTOR_BROKER_RELINK_V1" {
		t.Fatalf("relink_contract = %v", object["relink_contract"])
	}
	materializers := stringList(t, object, "product_materializers")
	if len(materializers) != 1 || materializers[0] != "V1-069C" {
		t.Fatalf("product_materializers = %v", materializers)
	}
	// The release lane validator (validate-toolchain-lock validateLane ->
	// requireSortedUnique) stores outputs strictly byte-sorted and
	// duplicate-free; the producer emission order lives in finalOutputNames.
	// The contract field must carry the sorted set, not the producer order.
	outputs := stringList(t, object, "outputs")
	assertStrictlySortedUnique(t, outputs, "outputs")
	sortedProducer := append([]string(nil), finalOutputNames...)
	sort.Strings(sortedProducer)
	if !equalStrings(outputs, sortedProducer) {
		t.Fatalf("outputs set differs from producer set: %v vs %v", outputs, sortedProducer)
	}
	countChecks := []struct {
		count int
		rows  string
	}{
		{intField(t, object, "capsule_member_count"), "capsule_members"},
		{intField(t, object, "product_materializer_count"), "product_materializers"},
		{intField(t, object, "direct_consumer_count"), "direct_consumers"},
		{intField(t, object, "source_input_count"), "source_inputs"},
		{intField(t, object, "semantic_input_count"), "semantic_inputs"},
		{intField(t, object, "output_count"), "outputs"},
		{intField(t, object, "invalidation_descendant_count"), "invalidation_descendants"},
	}
	for _, check := range countChecks {
		if got := len(stringList(t, object, check.rows)); got != check.count {
			t.Fatalf("%s count %d != array length %d", check.rows, check.count, got)
		}
	}
	if consumers := stringList(t, object, "direct_consumers"); !containsString(consumers, "V1-074") {
		t.Fatalf("direct_consumers omit V1-074: %v", consumers)
	}
}

// assertStrictlySortedUnique mirrors validate-toolchain-lock's requireSortedUnique:
// every member non-empty and the slice strictly ascending by byte order.
func assertStrictlySortedUnique(t *testing.T, values []string, name string) {
	t.Helper()
	for index, value := range values {
		if value == "" {
			t.Fatalf("%s contains an empty member", name)
		}
		if index > 0 && values[index-1] >= value {
			t.Fatalf("%s is not strictly byte-sorted and duplicate-free: %q then %q",
				name, values[index-1], value)
		}
	}
}

// TestBrokerCandidateLaneRowPassesValidatorRules proves the candidate satisfies the
// field rules that validate-toolchain-lock validateLane / validateEnvironment enforce.
// validateLane lives in package main of tools/cmd/validate-toolchain-lock and cannot be
// imported, so the exact gates are reproduced here against the on-disk candidate row.
func TestBrokerCandidateLaneRowPassesValidatorRules(t *testing.T) {
	object := loadCandidateObject(t, "actor-broker-native-lane-row.v2.json")

	// validateLane requires every count-bearing array to be strictly byte-sorted
	// and duplicate-free, with the paired count equal to the array length.
	arrays := []string{
		"capsule_members", "product_materializers", "direct_consumers",
		"source_inputs", "semantic_inputs", "outputs", "invalidation_descendants",
	}
	counts := map[string]string{
		"capsule_members":          "capsule_member_count",
		"product_materializers":    "product_materializer_count",
		"direct_consumers":         "direct_consumer_count",
		"source_inputs":            "source_input_count",
		"semantic_inputs":          "semantic_input_count",
		"outputs":                  "output_count",
		"invalidation_descendants": "invalidation_descendant_count",
	}
	for _, name := range arrays {
		values := stringList(t, object, name)
		if len(values) == 0 {
			t.Fatalf("%s must be non-empty", name)
		}
		if got := intField(t, object, counts[name]); got != len(values) {
			t.Fatalf("%s count %d != array length %d", name, got, len(values))
		}
		assertStrictlySortedUnique(t, values, name)
	}

	// validateEnvironment: sequential ordinals, mandatory fixed values, and
	// HOME/PATH that are absolute, with PATH a single non-ambient wrapper dir.
	environment, ok := object["environment"].([]any)
	if !ok || len(environment) == 0 {
		t.Fatalf("environment is empty or not an array")
	}
	values := map[string]string{}
	for index, raw := range environment {
		row, ok := raw.(map[string]any)
		if !ok {
			t.Fatalf("environment[%d] is not an object", index)
		}
		if intField(t, row, "ordinal") != index {
			t.Fatalf("environment[%d] ordinal is not sequential", index)
		}
		name, _ := row["name"].(string)
		value, _ := row["value"].(string)
		if name == "" || value == "" {
			t.Fatalf("environment[%d] name or value is empty", index)
		}
		if _, dup := values[name]; dup {
			t.Fatalf("duplicate environment variable %s", name)
		}
		values[name] = value
	}
	for name, want := range map[string]string{"LANG": "C", "LC_ALL": "C", "TZ": "UTC"} {
		if values[name] != want {
			t.Fatalf("%s must equal %s, got %q", name, want, values[name])
		}
	}
	for _, name := range []string{"HOME", "PATH", "SOURCE_DATE_EPOCH"} {
		if values[name] == "" {
			t.Fatalf("required environment variable %s is absent", name)
		}
	}
	if !filepath.IsAbs(values["HOME"]) {
		t.Fatalf("HOME must be task-private and absolute, got %q", values["HOME"])
	}
	pathParts := strings.Split(values["PATH"], ":")
	if len(pathParts) != 1 || !filepath.IsAbs(pathParts[0]) {
		t.Fatalf("PATH must name exactly one absolute wrapper directory, got %q", values["PATH"])
	}
	clean := filepath.Clean(pathParts[0])
	for _, forbidden := range []string{"/bin", "/sbin", "/usr/bin", "/usr/sbin", "/usr/local/bin"} {
		if clean == forbidden {
			t.Fatalf("ambient PATH directory %s is forbidden", clean)
		}
	}
}

func TestBrokerCandidateLaneRowIdentityRecomputes(t *testing.T) {
	object := loadCandidateObject(t, "actor-broker-native-lane-row.v2.json")
	rowID, ok := object["row_id"].(string)
	if !ok || !candidateHexID.MatchString(rowID) {
		t.Fatalf("row_id absent or malformed: %v", object["row_id"])
	}
	expected := recomputeObjectID(t, "tetra.release.toolchain-lane-row.v2", "row_id", object)
	if rowID != expected {
		t.Fatalf("lane row_id mismatch: file %s recompute %s", rowID, expected)
	}
	environment, ok := object["environment"].([]any)
	if !ok || len(environment) == 0 {
		t.Fatalf("environment is empty or not an array")
	}
	for index, entry := range environment {
		row, ok := entry.(map[string]any)
		if !ok {
			t.Fatalf("environment[%d] is not an object", index)
		}
		envID, ok := row["row_id"].(string)
		if !ok || !candidateHexID.MatchString(envID) {
			t.Fatalf("environment[%d] row_id malformed", index)
		}
		if got := recomputeObjectID(t, "tetra.release.environment-row.v1", "row_id", row); got != envID {
			t.Fatalf("environment[%d] row_id mismatch: file %s recompute %s", index, envID, got)
		}
		if intField(t, row, "ordinal") != index {
			t.Fatalf("environment[%d] ordinal is not sequential", index)
		}
	}
}

func TestBrokerNativeSourceManifestMatchesPins(t *testing.T) {
	object := loadCandidateObject(t, "actor-broker-native-sources.v1.json")
	if object["task_id"] != "V1-069C" {
		t.Fatalf("manifest task_id = %v", object["task_id"])
	}
	sources, ok := object["sources"].([]any)
	if !ok || intField(t, object, "source_count") != len(sources) || len(sources) != 3 {
		t.Fatalf("manifest source set mismatch")
	}
	type pin struct {
		size   int64
		sha256 string
		url    string
	}
	wantPins := map[string]pin{
		"SL-GLIBC-2_43-TETRA": {
			284293120,
			"667d59d8ff4f57a6ab8d7071f6845d4547bb3530e5c29f200bcd421b522f9525",
			"https://sourceware.org/git/glibc.git",
		},
		"SL-CRATE-AWS-LC-SYS-0_42_0": {
			9649430,
			"6d9ceb1da931507a12f4fccea479dccd00da1943e1b4ae72d8e502d707361444",
			"https://static.crates.io/crates/aws-lc-sys/aws-lc-sys-0.42.0.crate",
		},
		"SL-CRATE-AWS-LC-RS-1_17_1": {
			240498,
			"4342d8937fc7e5dd9b1c60292261c0670c882a2cd1719cfc11b1af41731e32ad",
			"https://static.crates.io/crates/aws-lc-rs/aws-lc-rs-1.17.1.crate",
		},
	}
	seen := map[string]bool{}
	for index, entry := range sources {
		row, ok := entry.(map[string]any)
		if !ok {
			t.Fatalf("sources[%d] is not an object", index)
		}
		sourceID, _ := row["source_id"].(string)
		want, known := wantPins[sourceID]
		if !known {
			t.Fatalf("sources[%d] unexpected source_id %q", index, sourceID)
		}
		if seen[sourceID] {
			t.Fatalf("duplicate source_id %q", sourceID)
		}
		seen[sourceID] = true
		if row["version"] == nil || row["version"] == "" {
			t.Fatalf("source %s has no version", sourceID)
		}
		if url, _ := row["upstream"].(string); url != want.url {
			t.Fatalf("source %s url = %q", sourceID, url)
		}
		if got := int64(intField(t, row, "size_bytes")); got != want.size {
			t.Fatalf("source %s size %d != %d", sourceID, got, want.size)
		}
		if sha, _ := row["sha256"].(string); sha != want.sha256 {
			t.Fatalf("source %s sha256 = %q", sourceID, sha)
		}
	}
	if len(seen) != 3 {
		t.Fatalf("manifest did not cover all three pinned sources")
	}
}
