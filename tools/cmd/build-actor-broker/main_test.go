package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestBrokerImageClosureSelectsExactNativeLane(t *testing.T) {
	raw := testToolchainLock("NO_SOCKET", "V1-069C")
	lane, err := parseToolchainLock([]byte(raw))
	if err != nil {
		t.Fatal(err)
	}
	if lane.LaneKind != "ACTOR_BROKER_NATIVE" || lane.Ordinal != 4 {
		t.Fatalf("selected lane = %+v", lane)
	}
}

func TestBrokerImageClosureRejectsAmbientNetwork(t *testing.T) {
	raw := testToolchainLock("ALLOW", "V1-069C")
	if _, err := parseToolchainLock([]byte(raw)); err == nil ||
		!strings.Contains(err.Error(), "NO_SOCKET") {
		t.Fatalf("network-enabled lane error = %v", err)
	}
}

func TestBrokerImageClosureRequiresDirectMaterializer(t *testing.T) {
	raw := testToolchainLock("NO_SOCKET", "V1-074")
	if _, err := parseToolchainLock([]byte(raw)); err == nil ||
		!strings.Contains(err.Error(), "V1-069C") {
		t.Fatalf("wrong materializer error = %v", err)
	}
}

func TestBrokerArenaContractIsFixed(t *testing.T) {
	contract := substrateContract()
	if contract.ArenaBytes != 268435456 || contract.DomainRows != 2306 ||
		contract.DescriptorRows != 64489 || contract.PostReadyGrowth {
		t.Fatalf("arena contract = %+v", contract)
	}
}

func TestBrokerRingsContractIsFixed(t *testing.T) {
	contract := substrateContract()
	if contract.ControlRingCells != 1024 || contract.WorkRingCells != 256 ||
		contract.ResultRingCells != 256 || !contract.ReservedResultCredit {
		t.Fatalf("ring contract = %+v", contract)
	}
}

func TestBrokerSeccompUsesSharedCompiler(t *testing.T) {
	contract := substrateContract()
	if contract.SeccompCompilerProjection !=
		"a0c48b544c05279546c8cc17b50cec1e789acfb2ce21038949f6b8f7bbfc943f" {
		t.Fatalf("seccomp projection = %q", contract.SeccompCompilerProjection)
	}
	if contract.BrokerCBPFEncoder {
		t.Fatal("broker-specific cBPF encoder enabled")
	}
}

func TestBrokerAggregateFinalLaneIsClosed(t *testing.T) {
	lane, err := parseToolchainLock([]byte(testToolchainLock("NO_SOCKET", "V1-069C")))
	if err != nil {
		t.Fatal(err)
	}
	if err := validateFinalLane(lane); err != nil {
		t.Fatal(err)
	}
	lane.Outputs = append([]string(nil), lane.Outputs...)
	lane.Outputs[0] = "different-broker"
	if err := validateFinalLane(lane); err == nil ||
		!strings.Contains(err.Error(), "output contract") {
		t.Fatalf("changed final output error = %v", err)
	}
}

func TestBrokerAggregateFinalRequiresPublicationRoot(t *testing.T) {
	_, err := parseOptions([]string{
		"--lock", "lock.json",
		"--phase", "final",
		"--network", "deny",
		"--double-clean",
		"--out", filepath.Join(t.TempDir(), "private"),
	})
	if err == nil || !strings.Contains(err.Error(), "publish-root") {
		t.Fatalf("missing publish-root error = %v", err)
	}
}

func TestBrokerAggregateFinalMaterializesEqualClosedSet(t *testing.T) {
	lockRaw, lane := brokerAggregateTestLock(t, []any{
		map[string]any{
			"ordinal": float64(0),
			"name":    "GO_WANT_BROKER_AGGREGATE_HELPER",
			"value":   "1",
		},
	})
	repo := t.TempDir()
	publishRoot := filepath.Join(repo, "reports", "v1_0", "actors")
	out := filepath.Join(repo, "private", "final-broker")
	if err := os.MkdirAll(filepath.Dir(out), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := materializeFinal(repo, out, publishRoot, lockRaw, lane); err != nil {
		t.Fatal(err)
	}
	for _, name := range finalOutputNames {
		path := filepath.Join(publishRoot, name)
		if _, err := os.Stat(path); err != nil {
			t.Fatalf("published output %s: %v", name, err)
		}
	}
	receiptPath := filepath.Join(out, "broker-final-materialization.json")
	var receipt finalMaterializationReceipt
	if err := readJSONForTest(receiptPath, &receipt); err != nil {
		t.Fatal(err)
	}
	if receipt.TaskID != "V1-074" || receipt.CleanRootCount != 2 ||
		!receipt.OutputsEqual || receipt.Status != "PASS" || receipt.Promotable {
		t.Fatalf("final materialization receipt = %+v", receipt)
	}
}

func TestBrokerAggregateFinalRejectsDifferentCleanRoots(t *testing.T) {
	lockRaw, lane := brokerAggregateTestLock(t, []any{
		map[string]any{
			"ordinal": float64(0),
			"name":    "GO_WANT_BROKER_AGGREGATE_HELPER",
			"value":   "1",
		},
		map[string]any{
			"ordinal": float64(1),
			"name":    "GO_BROKER_AGGREGATE_DIVERGE",
			"value":   "1",
		},
	})
	repo := t.TempDir()
	publishRoot := filepath.Join(repo, "reports", "v1_0", "actors")
	out := filepath.Join(repo, "private", "final-broker")
	if err := os.MkdirAll(filepath.Dir(out), 0o700); err != nil {
		t.Fatal(err)
	}
	err := materializeFinal(repo, out, publishRoot, lockRaw, lane)
	if err == nil || !strings.Contains(err.Error(), "different final broker") {
		t.Fatalf("different-root error = %v", err)
	}
	for _, name := range finalOutputNames {
		if _, err := os.Stat(filepath.Join(publishRoot, name)); !os.IsNotExist(err) {
			t.Fatalf("output published after mismatch: %s", name)
		}
	}
}

func TestBrokerAggregateHelperProcess(t *testing.T) {
	if os.Getenv("GO_WANT_BROKER_AGGREGATE_HELPER") != "1" {
		return
	}
	separator := -1
	for index, value := range os.Args {
		if value == "--" {
			separator = index
			break
		}
	}
	if separator < 0 || separator+5 != len(os.Args) ||
		os.Args[separator+1] != "--phase" || os.Args[separator+2] != "final" ||
		os.Args[separator+3] != "--out" {
		os.Exit(91)
	}
	out := os.Args[separator+4]
	if err := os.MkdirAll(out, 0o700); err != nil {
		os.Exit(92)
	}
	for _, name := range finalOutputNames {
		mode := os.FileMode(0o600)
		if name == "tetra-actor-broker" {
			mode = 0o700
		}
		content := "final-output:" + name + "\n"
		if os.Getenv("GO_BROKER_AGGREGATE_DIVERGE") == "1" &&
			strings.Contains(out, "root-b") && name == "tetra-actor-broker" {
			content = "different-root-b\n"
		}
		if err := os.WriteFile(
			filepath.Join(out, name),
			[]byte(content),
			mode,
		); err != nil {
			os.Exit(93)
		}
	}
	os.Exit(0)
}

func brokerAggregateTestLock(
	t *testing.T,
	environment []any,
) ([]byte, toolchainLane) {
	t.Helper()
	executable, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	raw := testToolchainLock("NO_SOCKET", "V1-069C")
	var lock map[string]any
	if err := json.Unmarshal([]byte(raw), &lock); err != nil {
		t.Fatal(err)
	}
	lanes := lock["lanes"].([]any)
	actorLane := lanes[4].(map[string]any)
	actorLane["argv"] = []any{
		executable,
		"-test.run=TestBrokerAggregateHelperProcess",
		"--",
		"--phase",
		"${TETRA_PRODUCT_PHASE}",
		"--out",
		"${TETRA_OUTPUT_ROOT}",
	}
	actorLane["environment"] = environment
	lockRaw, err := json.Marshal(lock)
	if err != nil {
		t.Fatal(err)
	}
	lane, err := parseToolchainLock(lockRaw)
	if err != nil {
		t.Fatal(err)
	}
	return lockRaw, lane
}

func readJSONForTest(path string, target any) error {
	raw, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	return json.Unmarshal(raw, target)
}

func testToolchainLock(network, materializer string) string {
	lanes := []string{
		"GO_RELEASE_TOOLS",
		"TETRA_NATIVE",
		"LINUX_TRACE_KERNEL_NATIVE",
		"SURFACE_HOST_NATIVE",
		"ACTOR_BROKER_NATIVE",
	}
	var rows []string
	for ordinal, lane := range lanes {
		owner := "V1-000"
		if lane == "ACTOR_BROKER_NATIVE" {
			owner = materializer
		}
		policy := "NO_SOCKET"
		if lane == "ACTOR_BROKER_NATIVE" {
			policy = network
		}
		rows = append(rows, strings.NewReplacer(
			"$ORDINAL", string(rune('0'+ordinal)),
			"$LANE", lane,
			"$OWNER", owner,
			"$POLICY", policy,
		).Replace(`{
"ordinal":$ORDINAL,
"lane_kind":"$LANE",
"capsule_generation":1,
"capsule_member_count":1,
"capsule_members":["member"],
"product_materializer_count":1,
"product_materializers":["$OWNER"],
"direct_consumer_count":2,
"direct_consumers":["V1-074","V1-104"],
"byte_producer":"/capsule/bin/actor-broker-producer",
"source_input_count":1,
"source_inputs":["source"],
"semantic_input_count":1,
"semantic_inputs":["semantic"],
"argv":["/capsule/bin/actor-broker-producer","--phase","${TETRA_PRODUCT_PHASE}"],
"environment":[],
"network_policy":"$POLICY",
"output_count":6,
"outputs":[
"tetra-actor-broker",
"actor-broker-selected-objects.json",
"actor-broker-link.map",
"actor-broker-relink.json",
"actor-broker-source-offer.json",
"tetra-actor-broker-relink-v1.tar.gz"
],
"relink_contract":"ACTOR_BROKER_RELINK_V1",
"invalidation_descendant_count":1,
"invalidation_descendants":["V1-104"],
"row_id":"aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"
}`))
	}
	return `{
"schema":"https://tetra-lang.org/schemas/release/toolchain-lock.v2.schema.json",
"schema_version":2,
"decision_id":"TD-010",
"capsule_generation":1,
"lane_count":5,
"lanes":[` + strings.Join(rows, ",") + `],
"lock_id":"bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb"
}`
}
