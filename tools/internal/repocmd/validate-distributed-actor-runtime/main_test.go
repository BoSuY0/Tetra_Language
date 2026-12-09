package command

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestValidateDistributedActorRuntimeReportAcceptsExecutableEvidence(t *testing.T) {
	reportPath := filepath.Join(t.TempDir(), "distributed-actors.json")
	if err := os.WriteFile(reportPath, validDistributedActorRuntimeReportJSON(), 0o644); err != nil {
		t.Fatalf("write report: %v", err)
	}
	if err := validateDistributedActorRuntimeReport(reportPath, ""); err != nil {
		t.Fatalf("validateDistributedActorRuntimeReport failed: %v", err)
	}
	if err := validateDistributedActorRuntimeReport(
		reportPath,
		"e2c19b8ee276158f8eb2c54cf61e11bd84952893",
	); err != nil {
		t.Fatalf(
			"validateDistributedActorRuntimeReport with matching head failed: %v",
			err,
		)
	}
}

func TestValidateDistributedActorRuntimeReportRequiresCurrentGitHeadMatch(
	t *testing.T,
) {
	reportPath := filepath.Join(t.TempDir(), "distributed-actors.json")
	if err := os.WriteFile(reportPath, validDistributedActorRuntimeReportJSON(), 0o644); err != nil {
		t.Fatalf("write report: %v", err)
	}
	const reportHead = "e2c19b8ee276158f8eb2c54cf61e11bd84952893"
	if err := validateDistributedActorRuntimeReportWithCurrentHead(
		reportPath,
		reportHead,
	); err !=
		nil {
		t.Fatalf(
			"validateDistributedActorRuntimeReportWithCurrentHead matching head failed: %v",
			err,
		)
	}
	err := validateDistributedActorRuntimeReportWithCurrentHead(
		reportPath,
		"0000000000000000000000000000000000000000",
	)
	if err == nil {
		t.Fatalf("expected current-git-head mismatch failure")
	}
	for _, want := range []string{"git_head", "current-git-head"} {
		if !strings.Contains(err.Error(), want) {
			t.Fatalf("error missing %q:\n%v", want, err)
		}
	}
}

func TestValidateDistributedActorRuntimeReportRejectsThinPaperEvidence(t *testing.T) {
	reportPath := filepath.Join(t.TempDir(), "distributed-actors.json")
	raw := []byte(
		("{\"schema\":\"tetra.actors.distributed-runtime.v1\",\"status\"" +
			":\"pass\",\"runtime\":\"compiler/runtime/actorsrt/distributed" +
			"_runtime.go\",\"cases\":[{\"name\":\"cross-node send/receive\"" +
			",\"pass\":true}]}"),
	)
	if err := os.WriteFile(reportPath, raw, 0o644); err != nil {
		t.Fatalf("write report: %v", err)
	}
	err := validateDistributedActorRuntimeReport(reportPath, "")
	if err == nil {
		t.Fatalf("expected thin report to fail")
	}
	for _, want := range []string{"target", "loopback", "process", "frame"} {
		if !strings.Contains(strings.ToLower(err.Error()), want) {
			t.Fatalf("error missing %q:\n%v", want, err)
		}
	}
}

func TestValidateDistributedActorRuntimeReportRejectsStaleCurrentGitHead(t *testing.T) {
	reportPath := filepath.Join(t.TempDir(), "distributed-actors.json")
	if err := os.WriteFile(reportPath, validDistributedActorRuntimeReportJSON(), 0o644); err != nil {
		t.Fatalf("write report: %v", err)
	}
	err := validateDistributedActorRuntimeReport(
		reportPath,
		"c0258b63a636775b114d69d31cb7832fc3991b05",
	)
	if err == nil {
		t.Fatalf("expected stale current git head to fail")
	}
	if !strings.Contains(err.Error(), "does not match current git head") {
		t.Fatalf("error = %v, want stale git_head rejection", err)
	}
}

func validDistributedActorRuntimeReportJSON() []byte {
	return []byte(("{\n  \"schema\": \"tetra.actors.distributed-runtime.v1\",\n  " +
		"\"status\": \"pass\",\n  \"target\": \"linux-x64\",\n  \"host" +
		"\": \"linux-x64\",\n  \"runtime\": \"actornet\",\n  \"transpor" +
		"t\": \"loopback-tcp\",\n  \"git_head\": \"e2c19b8ee276158f8eb2" +
		"c54cf61e11bd84952893\",\n  \"artifact_hashes\": \"artifact-has" +
		"hes.json\",\n  \"claims\": [\"linux-x64 loopback tcp distribut" +
		"ed actor runtime evidence\"],\n  \"nonclaims\": [\n    \"no cl" +
		"uster membership\",\n    \"no reconnect/retry production\",\n " +
		"   \"no non-linux distributed actor runtime support\"\n  ],\n " +
		" \"broker\": {\n    \"runtime\": \"actornet\",\n    \"transpor" +
		"t\": \"loopback-tcp\",\n    \"listen_addr\": \"127.0.0.1:47777" +
		"\",\n    \"accepted_connections\": 8,\n    \"routed_frames\": " +
		"5,\n    \"dropped_frames\": 3,\n    \"decode_errors\": 3,\n   " +
		" \"expected_decode_errors\": 3,\n    \"last_error\": \"actor w" +
		"ire: invalid slot count: 9\"\n  },\n  \"processes\": [\n    {" +
		"\"name\":\"broker\",\"kind\":\"broker\",\"path\":\"./tetra act" +
		"or-net\",\"ran\":true,\"pass\":true,\"exit_code\":0},\n    {\"" +
		"name\":\"node-a\",\"kind\":\"node\",\"path\":\"reports/v0.4.0/" +
		"bin/node-a\",\"ran\":true,\"pass\":true,\"exit_code\":0},\n   " +
		" {\"name\":\"node-b\",\"kind\":\"node\",\"path\":\"reports/v0." +
		"4.0/bin/node-b\",\"ran\":true,\"pass\":true,\"exit_code\":0}\n" +
		"  ],\n  \"frame_counts\": {\n    \"hello\": 2,\n    \"hello_ac" +
		"k\": 2,\n    \"spawn_req\": 1,\n    \"spawn_ack\": 1,\n    \"s" +
		"end_i32\": 1,\n    \"send_msg\": 1,\n    \"send_typed\": 1,\n " +
		"   \"node_down\": 1,\n    \"error\": 2\n  },\n  \"frame_order" +
		"\": [\"hello\",\"hello_ack\",\"spawn_req\",\"spawn_ack\",\"sen" +
		"d_i32\",\"send_msg\",\"send_typed\",\"node_down\",\"error\",\"" +
		"error\"],\n  \"cases\": [\n    {\"name\":\"cross-node i32 send" +
		"/receive\",\"ran\":true,\"pass\":true,\"expected_exit\":0,\"ac" +
		"tual_exit\":0,\"node_processes\":2},\n    {\"name\":\"cross-no" +
		"de tagged send/receive\",\"ran\":true,\"pass\":true,\"expected" +
		"_exit\":0,\"actual_exit\":0,\"node_processes\":2},\n    {\"nam" +
		"e\":\"cross-node typed send/receive\",\"ran\":true,\"pass\":tr" +
		"ue,\"expected_exit\":0,\"actual_exit\":0,\"node_processes\":2}" +
		",\n    {\"name\":\"missing-node failure/status\",\"ran\":true," +
		"\"pass\":true,\"expected_exit\":0,\"actual_exit\":0,\"node_pro" +
		"cesses\":1},\n    {\"name\":\"task cancel/join compatibility\"" +
		",\"ran\":true,\"pass\":true,\"expected_exit\":0,\"actual_exit" +
		"\":0,\"node_processes\":1},\n    {\"name\":\"malformed frame l" +
		"ength rejected\",\"kind\":\"network_negative\",\"ran\":true,\"" +
		"pass\":true,\"expected_exit\":0,\"actual_exit\":0,\"node_proce" +
		"sses\":0},\n    {\"name\":\"duplicate node rejected\",\"kind\"" +
		":\"network_negative\",\"ran\":true,\"pass\":true,\"expected_ex" +
		"it\":0,\"actual_exit\":0,\"node_processes\":0},\n    {\"name\"" +
		":\"unknown frame type rejected\",\"kind\":\"network_negative\"" +
		",\"ran\":true,\"pass\":true,\"expected_exit\":0,\"actual_exit" +
		"\":0,\"node_processes\":0},\n    {\"name\":\"bad typed slot co" +
		"unt rejected\",\"kind\":\"network_negative\",\"ran\":true,\"pa" +
		"ss\":true,\"expected_exit\":0,\"actual_exit\":0,\"node_process" +
		"es\":0},\n    {\"name\":\"missing-node send after broker close" +
		"\",\"kind\":\"network_negative\",\"ran\":true,\"pass\":true,\"" +
		"expected_exit\":0,\"actual_exit\":0,\"node_processes\":0},\n  " +
		"  {\"name\":\"forged source node rejected\",\"kind\":\"network" +
		"_negative\",\"ran\":true,\"pass\":true,\"expected_exit\":0,\"a" +
		"ctual_exit\":0,\"node_processes\":0}\n  ]\n}\n"))
}
