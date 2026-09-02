package main

import (
	"bytes"
	"encoding/binary"
	"encoding/json"
	"os"
	"strings"
	"testing"

	"tetra_language/tools/internal/v1roadmapexec/canonical"
)

var testLaneOrder = []string{
	"GO_RELEASE_TOOLS",
	"TETRA_NATIVE",
	"LINUX_TRACE_KERNEL_NATIVE",
	"SURFACE_HOST_NATIVE",
	"ACTOR_BROKER_NATIVE",
}

var testMaterializers = map[string]string{
	"GO_RELEASE_TOOLS":          "V1-100",
	"TETRA_NATIVE":              "V1-041S",
	"LINUX_TRACE_KERNEL_NATIVE": "V1-041T",
	"SURFACE_HOST_NATIVE":       "V1-050",
	"ACTOR_BROKER_NATIVE":       "V1-069C",
}

func TestValidateToolchainDocumentAcceptsStrictFiveLaneLock(t *testing.T) {
	if err := validateToolchainDocument(testToolchainLock(t), testDependencyGraph()); err != nil {
		t.Fatalf("validateToolchainDocument: %v", err)
	}
}

func TestValidateToolchainDocumentRejectsDuplicateAndNoncanonicalJSON(t *testing.T) {
	raw := testToolchainLock(t)
	duplicate := bytes.Replace(raw, []byte(`"schema":`), []byte(`"schema":"duplicate","schema":`), 1)
	for name, candidate := range map[string][]byte{
		"duplicate":    duplicate,
		"noncanonical": append([]byte(" "), raw...),
	} {
		t.Run(name, func(t *testing.T) {
			if err := validateToolchainDocument(candidate, testDependencyGraph()); err == nil {
				t.Fatal("invalid JSON accepted")
			}
		})
	}
}

func TestValidateToolchainDocumentRejectsFourRowsReorderAndCollapsedLane(t *testing.T) {
	for name, mutate := range map[string]func(map[string]any){
		"four-rows": func(lock map[string]any) {
			lock["lanes"] = lock["lanes"].([]any)[:4]
			lock["lane_count"] = 4
		},
		"reordered": func(lock map[string]any) {
			lanes := lock["lanes"].([]any)
			lanes[1], lanes[2] = lanes[2], lanes[1]
		},
		"collapsed": func(lock map[string]any) {
			lock["lanes"].([]any)[1].(map[string]any)["lane_kind"] = "GO_RELEASE_TOOLS"
		},
	} {
		t.Run(name, func(t *testing.T) {
			lock := decodeTestObject(t, testToolchainLock(t))
			mutate(lock)
			rehashToolchainFixture(t, lock)
			if err := validateToolchainDocument(testCanonical(t, lock), testDependencyGraph()); err == nil {
				t.Fatal("invalid lane topology accepted")
			}
		})
	}
}

func TestValidateToolchainDocumentRejectsCountIdentityAndInvalidationDrift(t *testing.T) {
	for name, mutate := range map[string]func(map[string]any){
		"count": func(lock map[string]any) {
			lock["lanes"].([]any)[0].(map[string]any)["source_input_count"] = 9
		},
		"row-identity": func(lock map[string]any) {
			lock["lanes"].([]any)[0].(map[string]any)["row_id"] = strings.Repeat("0", 64)
		},
		"invalidation": func(lock map[string]any) {
			lane := lock["lanes"].([]any)[0].(map[string]any)
			lane["invalidation_descendants"] = []any{"V1-100"}
			lane["invalidation_descendant_count"] = 1
		},
	} {
		t.Run(name, func(t *testing.T) {
			lock := decodeTestObject(t, testToolchainLock(t))
			mutate(lock)
			if name != "row-identity" {
				rehashToolchainFixture(t, lock)
			}
			if err := validateToolchainDocument(testCanonical(t, lock), testDependencyGraph()); err == nil {
				t.Fatal("invalid closure accepted")
			}
		})
	}
}

func TestValidateToolchainDocumentRejectsAmbientPathAndExternalTetraLinker(t *testing.T) {
	for name, mutate := range map[string]func(map[string]any){
		"ambient-path": func(lock map[string]any) {
			env := lock["lanes"].([]any)[0].(map[string]any)["environment"].([]any)
			for _, raw := range env {
				row := raw.(map[string]any)
				if row["name"] == "PATH" {
					row["value"] = "/locked/bin:/usr/bin"
				}
			}
		},
		"external-tetra-linker": func(lock map[string]any) {
			lock["lanes"].([]any)[1].(map[string]any)["argv"] = []any{"gcc", "-o", "tetra"}
		},
		"go-toolchain-drift": func(lock map[string]any) {
			env := lock["lanes"].([]any)[0].(map[string]any)["environment"].([]any)
			for _, raw := range env {
				row := raw.(map[string]any)
				if row["name"] == "GOTOOLCHAIN" {
					row["value"] = "auto"
				}
			}
		},
	} {
		t.Run(name, func(t *testing.T) {
			lock := decodeTestObject(t, testToolchainLock(t))
			mutate(lock)
			rehashToolchainFixture(t, lock)
			if err := validateToolchainDocument(testCanonical(t, lock), testDependencyGraph()); err == nil {
				t.Fatal("ambient or external producer accepted")
			}
		})
	}
}

func TestValidateWorkflowPinsAcceptsOnlyFrozenRefs(t *testing.T) {
	valid := map[string][]byte{
		"ci.yml": []byte(
			"runs-on: ubuntu-24.04\n" +
				"- uses: actions/checkout@" +
				"9c091bb21b7c1c1d1991bb908d89e4e9dddfe3e0\n" +
				"- uses: actions/setup-go@" +
				"924ae3a1cded613372ab5595356fb5720e22ba16\n" +
				"  with:\n    go-version: \"1.26.5\"\n",
		),
	}
	if err := validateWorkflowPins(valid); err != nil {
		t.Fatalf("validateWorkflowPins: %v", err)
	}
	for name, text := range map[string]string{
		"floating-action":    "uses: actions/checkout@v7\n",
		"wrong-action":       "uses: actions/checkout@0000000000000000000000000000000000000000\n",
		"floating-runner":    "runs-on: ubuntu-latest\n",
		"wrong-fixed-runner": "runs-on: ubuntu-22.04\n",
		"floating-go":        "go-version: \"1.26.x\"\n",
		"network-actionlint": "run: go run github.com/rhysd/actionlint/cmd/actionlint@v1.7.12\n",
	} {
		t.Run(name, func(t *testing.T) {
			if err := validateWorkflowPins(map[string][]byte{"ci.yml": []byte(text)}); err == nil {
				t.Fatal("forbidden workflow identity accepted")
			}
		})
	}
}

func TestLoadDependencyGraphMatchesActiveLaneEdges(t *testing.T) {
	raw, err := os.ReadFile(
		"../../../docs/contracts/release/v1-roadmap-task-graph.v33.json",
	)
	if err != nil {
		t.Fatalf("read active task graph: %v", err)
	}
	graph, err := loadDependencyGraph(raw)
	if err != nil {
		t.Fatalf("load active task graph: %v", err)
	}
	want := map[string][]string{
		"V1-100":  {"V1-004E", "V1-013", "V1-069C", "V1-081", "V1-103", "V1-104"},
		"V1-041S": {"V1-041", "V1-050", "V1-063A", "V1-064S", "V1-069C"},
		"V1-041T": {"V1-041S", "V1-041V", "V1-050", "V1-064S", "V1-069C"},
		"V1-050":  {"V1-051", "V1-052", "V1-053", "V1-075", "V1-076C", "V1-078"},
		"V1-069C": {"V1-070", "V1-074", "V1-081", "V1-104"},
	}
	for taskID, successors := range want {
		if got := strings.Join(graph[taskID], ","); got != strings.Join(successors, ",") {
			t.Errorf("%s direct successors = %q, want %q", taskID, got, successors)
		}
	}
}

func testToolchainLock(t *testing.T) []byte {
	t.Helper()
	lanes := make([]any, 0, len(testLaneOrder))
	graph := testDependencyGraph()
	for ordinal, laneKind := range testLaneOrder {
		materializer := testMaterializers[laneKind]
		row := map[string]any{
			"ordinal":              ordinal,
			"lane_kind":            laneKind,
			"capsule_generation":   7,
			"capsule_member_count": 1,
			"capsule_members": []any{
				"sha256:" + strings.Repeat(string(rune('a'+ordinal)), 64),
			},
			"product_materializer_count":    1,
			"product_materializers":         []any{materializer},
			"direct_consumer_count":         1,
			"direct_consumers":              []any{"V1-103"},
			"byte_producer":                 "tetra." + strings.ToLower(laneKind),
			"source_input_count":            1,
			"source_inputs":                 []any{"source:" + strings.ToLower(laneKind)},
			"semantic_input_count":          1,
			"semantic_inputs":               []any{"semantic:" + strings.ToLower(laneKind)},
			"argv":                          []any{"/capsule/bin/producer", "--lane", laneKind},
			"environment":                   testEnvironment(t, laneKind),
			"network_policy":                "NO_SOCKET",
			"output_count":                  1,
			"outputs":                       []any{"out/" + strings.ToLower(laneKind)},
			"relink_contract":               "RELINK_" + laneKind,
			"invalidation_descendant_count": 1,
			"invalidation_descendants":      stringSliceAny(closureForTest(graph, graph[materializer])),
		}
		row["row_id"] = testFramedID(t, "tetra.release.toolchain-lane-row.v2", row, "row_id")
		lanes = append(lanes, row)
	}
	lock := map[string]any{
		"schema":             "https://tetra-lang.org/schemas/release/toolchain-lock.v2.schema.json",
		"schema_version":     2,
		"decision_id":        "TD-010",
		"capsule_generation": 7,
		"capsule":            testBoundObject(t, "CAPSULE"),
		"source_lock": testIdentityObject(t,
			"https://tetra-lang.org/schemas/release/native-bootstrap-source-lock.v2.schema.json",
			"tetra.release.native-bootstrap-source-lock.v2", "lock_id"),
		"qualification": testIdentityObject(t,
			"https://tetra-lang.org/schemas/release/qualification.v2.schema.json",
			"tetra.release.qualification.v2", "qualification_id"),
		"lane_count":          5,
		"lanes":               lanes,
		"ordered_rows_sha256": testFramedValue(t, "tetra.release.toolchain-lock.v2.ordered-rows", lanes),
		"limits":              testLimits(t),
		"nonclaims":           testNonclaims(t),
	}
	lock["lock_id"] = testFramedID(t, "tetra.release.toolchain-lock.v2", lock, "lock_id")
	return testCanonical(t, lock)
}

func testEnvironment(t *testing.T, lane string) []any {
	t.Helper()
	values := [][2]string{
		{"HOME", "/task/home"}, {"LANG", "C"}, {"LC_ALL", "C"},
		{"PATH", "/capsule/bin"}, {"SOURCE_DATE_EPOCH", "1721000000"}, {"TZ", "UTC"},
	}
	if lane == "GO_RELEASE_TOOLS" {
		values = append(values,
			[2]string{"CGO_ENABLED", "0"}, [2]string{"GOARCH", "amd64"},
			[2]string{"GOENV", "off"}, [2]string{"GOFLAGS", "-buildvcs=false -trimpath"},
			[2]string{"GOOS", "linux"}, [2]string{"GOTOOLCHAIN", "local"},
		)
	}
	rows := make([]any, 0, len(values))
	for ordinal, value := range values {
		row := map[string]any{"ordinal": ordinal, "name": value[0], "value": value[1]}
		row["row_id"] = testFramedID(t, "tetra.release.environment-row.v1", row, "row_id")
		rows = append(rows, row)
	}
	return rows
}

func testBoundObject(t *testing.T, kind string) map[string]any {
	t.Helper()
	row := map[string]any{
		"object_kind":    kind,
		"schema":         "https://tetra-lang.org/schemas/release/object-binding.v1.schema.json",
		"object_id":      strings.Repeat("1", 64),
		"path":           "capsule.json",
		"bytes":          1,
		"sha256":         strings.Repeat("2", 64),
		"rust_signature": map[string]any{},
	}
	row["binding_id"] = testFramedID(t, "tetra.release.object-binding.v1", row, "binding_id")
	return row
}

func testIdentityObject(t *testing.T, schema, domain, key string) map[string]any {
	t.Helper()
	row := map[string]any{"schema": schema, "decision_id": "TD-010"}
	row[key] = testFramedID(t, domain, row, key)
	return row
}

func testLimits(t *testing.T) map[string]any {
	t.Helper()
	row := map[string]any{
		"schema":       "https://tetra-lang.org/schemas/release/limit-profile.v1.schema.json",
		"profile_kind": "STANDARD", "cpu_max": 1, "wall_seconds": 1,
		"rss_bytes": 1, "fd_max": 1, "pids_max": 1, "output_bytes": 1,
		"log_bytes": 1, "instruction_cap": 1, "jobs": 1, "swap_bytes": 0,
	}
	row["limits_id"] = testFramedID(t, "tetra.release.limit-profile.v1", row, "limits_id")
	return row
}

func testNonclaims(t *testing.T) map[string]any {
	t.Helper()
	claims := []any{"NO_AMBIENT_TOOLCHAIN"}
	row := map[string]any{
		"schema":      "https://tetra-lang.org/schemas/release/nonclaim-set.v1.schema.json",
		"claim_count": 1,
		"claims":      claims,
		"ordered_claims_sha256": testFramedValue(
			t,
			"tetra.release.nonclaim-set.v1.ordered-claims",
			claims,
		),
	}
	row["nonclaim_set_id"] = testFramedID(t, "tetra.release.nonclaim-set.v1", row, "nonclaim_set_id")
	return row
}

func rehashToolchainFixture(t *testing.T, lock map[string]any) {
	t.Helper()
	lanes := lock["lanes"].([]any)
	for _, raw := range lanes {
		lane := raw.(map[string]any)
		for _, rawEnv := range lane["environment"].([]any) {
			env := rawEnv.(map[string]any)
			env["row_id"] = testFramedID(t, "tetra.release.environment-row.v1", env, "row_id")
		}
		lane["row_id"] = testFramedID(t, "tetra.release.toolchain-lane-row.v2", lane, "row_id")
	}
	lock["ordered_rows_sha256"] = testFramedValue(
		t,
		"tetra.release.toolchain-lock.v2.ordered-rows",
		lanes,
	)
	lock["lock_id"] = testFramedID(t, "tetra.release.toolchain-lock.v2", lock, "lock_id")
}

func testDependencyGraph() dependencyGraph {
	return dependencyGraph{
		"V1-100":  {"V1-103"},
		"V1-041S": {"V1-103"},
		"V1-041T": {"V1-103"},
		"V1-050":  {"V1-103"},
		"V1-069C": {"V1-103"},
		"V1-103":  nil,
	}
}

func closureForTest(graph dependencyGraph, roots []string) []string {
	seen := map[string]bool{}
	stack := append([]string(nil), roots...)
	for len(stack) > 0 {
		current := stack[len(stack)-1]
		stack = stack[:len(stack)-1]
		if seen[current] {
			continue
		}
		seen[current] = true
		stack = append(stack, graph[current]...)
	}
	result := make([]string, 0, len(seen))
	for _, candidate := range []string{"V1-041S", "V1-041T", "V1-050", "V1-069C", "V1-100", "V1-103"} {
		if seen[candidate] {
			result = append(result, candidate)
		}
	}
	return result
}

func stringSliceAny(values []string) []any {
	result := make([]any, len(values))
	for index, value := range values {
		result[index] = value
	}
	return result
}

func decodeTestObject(t *testing.T, raw []byte) map[string]any {
	t.Helper()
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.UseNumber()
	var value map[string]any
	if err := decoder.Decode(&value); err != nil {
		t.Fatal(err)
	}
	return value
}

func testCanonical(t *testing.T, value any) []byte {
	t.Helper()
	raw, err := json.Marshal(value)
	if err != nil {
		t.Fatal(err)
	}
	result, err := canonical.Canonicalize(raw)
	if err != nil {
		t.Fatal(err)
	}
	return result
}

func testFramedID(t *testing.T, domain string, value map[string]any, key string) string {
	t.Helper()
	body := make(map[string]any, len(value))
	for name, item := range value {
		if name != key {
			body[name] = item
		}
	}
	return testFramedValue(t, domain, body)
}

func testFramedValue(t *testing.T, domain string, value any) string {
	t.Helper()
	payload := testCanonical(t, value)
	framed := make([]byte, 0, len(domain)+9+len(payload))
	framed = append(framed, domain...)
	framed = append(framed, 0)
	var width [8]byte
	binary.BigEndian.PutUint64(width[:], uint64(len(payload)))
	framed = append(framed, width[:]...)
	framed = append(framed, payload...)
	return sha256Hex(framed)
}
