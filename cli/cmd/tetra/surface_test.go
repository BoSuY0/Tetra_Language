package main

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestSurfaceInspectWritesSnapshot(t *testing.T) {
	dir := t.TempDir()
	reportPath := filepath.Join(dir, "surface-runtime.json")
	outPath := filepath.Join(dir, "surface-inspector.json")
	if err := os.WriteFile(reportPath, []byte(surfaceInspectorCLIReportJSON), 0o644); err != nil {
		t.Fatalf("write report: %v", err)
	}

	var stdout, stderr bytes.Buffer
	code := runCLI(
		[]string{"surface", "inspect", "--report", reportPath, "--out", outPath},
		&stdout,
		&stderr,
	)
	if code != 0 {
		t.Fatalf(
			"exit code = %d, stdout=%q stderr=%q",
			code,
			stdout.String(),
			stderr.String(),
		)
	}
	if !strings.Contains(stdout.String(), "surface inspector snapshot") {
		t.Fatalf("stdout = %q, want snapshot write confirmation", stdout.String())
	}

	raw, err := os.ReadFile(outPath)
	if err != nil {
		t.Fatalf("read snapshot: %v", err)
	}
	var snapshot struct {
		Schema       string `json:"schema"`
		Level        string `json:"level"`
		Source       string `json:"source"`
		ReleaseScope string `json:"release_scope"`
		Summary      struct {
			ComponentCount          int  `json:"component_count"`
			LayoutBoxCount          int  `json:"layout_box_count"`
			PaintLayerCount         int  `json:"paint_layer_count"`
			AccessibilityNodeCount  int  `json:"accessibility_node_count"`
			PerformanceCounterCount int  `json:"performance_counter_count"`
			DocsOnly                bool `json:"docs_only"`
		} `json:"summary"`
		SourceLocations []struct {
			ID   string `json:"id"`
			Path string `json:"path"`
			Line int    `json:"line"`
		} `json:"source_locations"`
	}
	if err := json.Unmarshal(raw, &snapshot); err != nil {
		t.Fatalf("unmarshal snapshot: %v\n%s", err, raw)
	}
	if snapshot.Schema != "tetra.surface.inspector-snapshot.v1" ||
		snapshot.Level != "surface-inspector-json-mvp-v1" {
		t.Fatalf("snapshot schema/level = %s/%s", snapshot.Schema, snapshot.Level)
	}
	if snapshot.Source != "examples/surface_counter.tetra" ||
		snapshot.ReleaseScope != "surface-v1-linux-web" {
		t.Fatalf(
			"snapshot source/scope = %s/%s",
			snapshot.Source,
			snapshot.ReleaseScope,
		)
	}
	if snapshot.Summary.ComponentCount != 2 || snapshot.Summary.LayoutBoxCount == 0 ||
		snapshot.Summary.PaintLayerCount == 0 ||
		snapshot.Summary.AccessibilityNodeCount == 0 ||
		snapshot.Summary.PerformanceCounterCount == 0 ||
		snapshot.Summary.DocsOnly {
		t.Fatalf("snapshot summary = %#v, want real inspector views", snapshot.Summary)
	}
	if len(snapshot.SourceLocations) == 0 || snapshot.SourceLocations[0].Path == "" ||
		snapshot.SourceLocations[0].Line <= 0 {
		t.Fatalf(
			"source locations = %#v, want source mapping evidence",
			snapshot.SourceLocations,
		)
	}
}

const surfaceInspectorCLIReportJSON = (("{\n  \"schema\": \"tetra.surface.runti" +
	"me.v1\",\n  \"status\": ") +
	"\"pass\",\n  \"target\": \"headless\",\n  \"host\": \"linux-x6" +
	"4\",\n  \"runtime\": \"surface-headless\",\n  \"surface_schema" +
	"\": \"tetra.surface.v1\",\n  \"host_abi\": \"tetra.surface.hos" +
	"t-abi.v1\",\n  \"host_evidence\": {\"level\":\"deterministic-h" +
	"eadless\",\"backend\":\"software-rgba\",\"framebuffer\":true," +
	"\"real_window\":false,\"native_input\":false,\"user_facing_pla" +
	"tform_widgets\":false},\n  \"source\": \"examples/surface_coun" +
	"ter.tetra\",\n  \"processes\": [\n    {\"name\":\"tetra build" +
	"\",\"kind\":\"build\",\"path\":\"tetra build --target linux-x6" +
	"4 examples/surface_counter.tetra -o /tmp/surface-artifacts/sur" +
	"face-counter\",\"ran\":true,\"pass\":true,\"exit_code\":0},\n " +
	"   {\"name\":\"surface component app\",\"kind\":\"app\",\"path" +
	"\":\"/tmp/surface-artifacts/surface-counter\",\"ran\":true,\"p" +
	"ass\":true,\"exit_code\":1,\"expected_exit_code\":1},\n    {\"" +
	"name\":\"surface headless runtime\",\"kind\":\"runtime\",\"pat" +
	"h\":\"tools/cmd/surface-runtime-smoke\",\"ran\":true,\"pass\":" +
	"true,\"exit_code\":0}\n  ],\n  \"artifacts\": [\n    {\"kind\"" +
	":\"component-app\",\"path\":\"/tmp/surface-artifacts/surface-c" +
	"ounter\",\"sha256\":\"sha256:aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa" +
	"aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa\",\"size\":49172},\n    {\"kin" +
	"d\":\"runner-trace\",\"path\":\"/tmp/surface-artifacts/surface" +
	"-runner-trace.json\",\"sha256\":\"sha256:ccccccccccccccccccccc" +
	"ccccccccccccccccccccccccccccccccccccccccccc\",\"size\":409}\n " +
	" ],\n  \"artifact_scan\": {\"root\":\"/tmp/surface-artifacts\"" +
	",\"files_checked\":2,\"forbidden_paths\":[],\"pass\":true},\n " +
	" \"components\": [\n    {\"id\":\"CounterApp\",\"type\":\"exam" +
	"ples.surface_counter.CounterApp\",\"bounds\":{\"x\":0,\"y\":0," +
	"\"w\":320,\"h\":200},\"abilities\":[\"measure\",\"layout\",\"d" +
	"raw\",\"event\",\"focus\",\"text\",\"accessibility\"],\"state" +
	"\":{\"count\":\"1\",\"text_count\":\"1\",\"accessibility_role" +
	"\":\"button\"}},\n    {\"id\":\"CounterButton\",\"type\":\"exa" +
	"mples.surface_counter.CounterButton\",\"parent\":\"CounterApp" +
	"\",\"bounds\":{\"x\":32,\"y\":80,\"w\":160,\"h\":48},\"abiliti" +
	"es\":[\"measure\",\"layout\",\"draw\",\"event\",\"focus\",\"te" +
	"xt\",\"accessibility\"],\"state\":{\"pressed\":\"false\",\"foc" +
	"used\":\"true\",\"text_len_seen\":\"2\",\"accessibility_role\"" +
	":\"button\",\"label\":\"Counter\"}}\n  ],\n  \"events\": [\n  " +
	"  {\"order\":1,\"kind\":\"none\",\"target_component\":\"Counte" +
	"rApp\",\"dispatch_path\":[\"CounterApp\"],\"handled\":false,\"" +
	"pass\":true,\"x\":0,\"y\":0,\"before_state\":{\"CounterApp.cou" +
	"nt\":\"0\"},\"after_state\":{\"CounterApp.count\":\"0\"}},\n  " +
	"  {\"order\":2,\"kind\":\"mouse_up\",\"target_component\":\"Co" +
	"unterButton\",\"dispatch_path\":[\"CounterApp\",\"CounterButto" +
	"n\"],\"handled\":true,\"pass\":true,\"x\":48,\"y\":96,\"key\":" +
	"0,\"width\":320,\"height\":200,\"timestamp_ms\":0,\"buffer_slo" +
	"ts\":[5,48,96,1,0,320,200,0,0],\"before_state\":{\"CounterApp." +
	"count\":\"0\",\"CounterButton.pressed\":\"false\"},\"after_sta" +
	"te\":{\"CounterApp.count\":\"1\",\"CounterButton.pressed\":\"f" +
	"alse\"}},\n    {\"order\":3,\"kind\":\"text_input\",\"target_c" +
	"omponent\":\"CounterButton\",\"dispatch_path\":[\"CounterApp\"" +
	",\"CounterButton\"],\"handled\":true,\"pass\":true,\"x\":0,\"y" +
	"\":0,\"key\":0,\"width\":320,\"height\":200,\"timestamp_ms\":1" +
	",\"text_len\":2,\"text_bytes_hex\":\"4f4b\",\"buffer_slots\":[" +
	"8,0,0,0,0,320,200,1,2],\"before_state\":{\"CounterApp.text_cou" +
	"nt\":\"0\",\"CounterButton.text_len_seen\":\"0\"},\"after_stat" +
	"e\":{\"CounterApp.text_count\":\"1\",\"CounterButton.text_len_" +
	"seen\":\"2\"}}\n  ],\n  \"frames\": [\n    {\"order\":1,\"widt" +
	"h\":320,\"height\":200,\"stride\":1280,\"checksum\":\"11111111" +
	"11111111111111111111111111111111111111111111111111111111\",\"p" +
	"resented\":true},\n    {\"order\":2,\"width\":320,\"height\":2" +
	"00,\"stride\":1280,\"checksum\":\"2222222222222222222222222222" +
	"222222222222222222222222222222222222\",\"presented\":true}\n  " +
	"],\n  \"state_transitions\": [\n    {\"order\":1,\"component\"" +
	":\"CounterApp\",\"field\":\"count\",\"before\":\"0\",\"after\"" +
	":\"1\",\"cause\":\"mouse_up\"},\n    {\"order\":2,\"component" +
	"\":\"CounterApp\",\"field\":\"text_count\",\"before\":\"0\",\"" +
	"after\":\"1\",\"cause\":\"text_input\"}\n  ],\n  \"cases\": [" +
	"\n    {\"name\":\"pure Tetra component app\",\"kind\":\"positi" +
	"ve\",\"ran\":true,\"pass\":true},\n    {\"name\":\"headless ev" +
	"ent dispatch\",\"kind\":\"positive\",\"ran\":true,\"pass\":tru" +
	"e},\n    {\"name\":\"headless framebuffer checksum\",\"kind\":" +
	"\"positive\",\"ran\":true,\"pass\":true},\n    {\"name\":\"hea" +
	"dless actual runner trace\",\"kind\":\"positive\",\"ran\":true" +
	",\"pass\":true},\n    {\"name\":\"host-provided pointer event " +
	"dispatch\",\"kind\":\"positive\",\"ran\":true,\"pass\":true}," +
	"\n    {\"name\":\"host event buffer poll_event\",\"kind\":\"po" +
	"sitive\",\"ran\":true,\"pass\":true},\n    {\"name\":\"pre/pos" +
	"t event frame sequence\",\"kind\":\"positive\",\"ran\":true,\"" +
	"pass\":true},\n    {\"name\":\"component hierarchy dispatch\"," +
	"\"kind\":\"positive\",\"ran\":true,\"pass\":true},\n    {\"nam" +
	"e\":\"component text input scalar dispatch\",\"kind\":\"positi" +
	"ve\",\"ran\":true,\"pass\":true},\n    {\"name\":\"host text p" +
	"ayload buffer\",\"kind\":\"positive\",\"ran\":true,\"pass\":tr" +
	"ue},\n    {\"name\":\"component focus dispatch\",\"kind\":\"po" +
	"sitive\",\"ran\":true,\"pass\":true},\n    {\"name\":\"compone" +
	"nt accessibility metadata\",\"kind\":\"positive\",\"ran\":true" +
	",\"pass\":true},\n    {\"name\":\"no legacy UI sidecar artifac" +
	"ts\",\"kind\":\"positive\",\"ran\":true,\"pass\":true},\n    {" +
	"\"name\":\"state transition\",\"kind\":\"positive\",\"ran\":tr" +
	"ue,\"pass\":true},\n    {\"name\":\"reject legacy UI evidence" +
	"\",\"kind\":\"negative\",\"ran\":true,\"pass\":true,\"expected" +
	"_error\":\"legacy UI evidence rejected\"}\n  ]\n}")
