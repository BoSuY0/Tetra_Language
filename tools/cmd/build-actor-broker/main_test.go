package main

import (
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
"direct_consumer_count":1,
"direct_consumers":["V1-104"],
"byte_producer":"/capsule/bin/actor-broker-producer",
"source_input_count":1,
"source_inputs":["source"],
"semantic_input_count":1,
"semantic_inputs":["semantic"],
"argv":["/capsule/bin/actor-broker-producer"],
"environment":[],
"network_policy":"$POLICY",
"output_count":1,
"outputs":["broker"],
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
