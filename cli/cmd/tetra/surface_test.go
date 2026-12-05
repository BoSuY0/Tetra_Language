package main

import (
	"bytes"
	"encoding/binary"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestSurfaceInspectWritesSnapshot(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	packetPath := filepath.Join(dir, "surface-frame.packet")
	hostPacketPath := filepath.Join(dir, "surface-host.packet")
	outPath := filepath.Join(dir, "surface-inspector.json")
	if err := os.WriteFile(packetPath, canonicalInspectorFramePacket(), 0o644); err != nil {
		t.Fatalf("write frame packet: %v", err)
	}
	if err := os.WriteFile(hostPacketPath, canonicalInspectorHostPacket(), 0o644); err != nil {
		t.Fatalf("write Host packet: %v", err)
	}

	var stdout, stderr bytes.Buffer
	code := runCLI([]string{"surface", "inspect", "--frame-packet", packetPath, "--host-packet", hostPacketPath, "--out", outPath}, &stdout, &stderr)
	if code != 0 {
		t.Fatalf("exit code = %d, stdout=%q stderr=%q", code, stdout.String(), stderr.String())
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
		ReleaseScope string `json:"release_scope"`
		PacketSHA256 string `json:"packet_sha256"`
		Generation   int32  `json:"generation"`
		NodeCount    int32  `json:"node_count"`
		TextBytes    int    `json:"text_bytes"`
		Records      []struct {
			Kind string `json:"kind"`
		} `json:"records"`
		Nodes []struct {
			KeyHi int32  `json:"key_hi"`
			Text  string `json:"text"`
		} `json:"nodes"`
		SourceLocations []struct {
			Path string `json:"path"`
			Line int32  `json:"line"`
		} `json:"source_locations"`
		TokenProvenance []struct {
			TokenID int32    `json:"token_id"`
			Layer   int32    `json:"layer"`
			Kind    int32    `json:"kind"`
			Value   [4]int32 `json:"value"`
		} `json:"token_provenance"`
		NegativeGuards struct {
			CanonicalPacketValidated bool `json:"canonical_packet_validated"`
			ReportReconstructionUsed bool `json:"report_reconstruction_used"`
		} `json:"negative_guards"`
		Host struct {
			DamageTileCount int32 `json:"damage_tile_count"`
			DisplayCommands []struct {
				Opcode   int32 `json:"opcode"`
				NodeSlot int32 `json:"node_slot"`
			} `json:"display_commands"`
			SectionSHA256 []string `json:"section_sha256"`
		} `json:"host"`
	}
	if err := json.Unmarshal(raw, &snapshot); err != nil {
		t.Fatalf("unmarshal snapshot: %v\n%s", err, raw)
	}
	if snapshot.Schema != "tetra.surface.inspector-snapshot.v2" || snapshot.ReleaseScope != "surface-2-linux-web-headless" {
		t.Fatalf("snapshot schema/scope = %s/%s", snapshot.Schema, snapshot.ReleaseScope)
	}
	if len(snapshot.PacketSHA256) != 64 || snapshot.Generation != 1048577 || snapshot.NodeCount != 1 || snapshot.TextBytes != len("Привіт")+len("app/main.tetra") {
		t.Fatalf("snapshot identity = %#v", snapshot)
	}
	if len(snapshot.Records) != 12 || len(snapshot.Nodes) != 1 || snapshot.Nodes[0].KeyHi != 7 || snapshot.Nodes[0].Text != "Привіт" {
		t.Fatalf("canonical records/nodes = %#v/%#v", snapshot.Records, snapshot.Nodes)
	}
	if len(snapshot.SourceLocations) != 1 || snapshot.SourceLocations[0].Path != "app/main.tetra" || snapshot.SourceLocations[0].Line != 12 ||
		len(snapshot.TokenProvenance) != 1 || snapshot.TokenProvenance[0].TokenID != 17 || snapshot.TokenProvenance[0].Layer != 5 || snapshot.TokenProvenance[0].Kind != 1 || snapshot.TokenProvenance[0].Value[3] != 244 {
		t.Fatalf("source/token provenance = %#v/%#v", snapshot.SourceLocations, snapshot.TokenProvenance)
	}
	if !snapshot.NegativeGuards.CanonicalPacketValidated || snapshot.NegativeGuards.ReportReconstructionUsed {
		t.Fatalf("negative guards = %#v", snapshot.NegativeGuards)
	}
	if snapshot.Host.DamageTileCount != 1 || len(snapshot.Host.DisplayCommands) != 1 ||
		snapshot.Host.DisplayCommands[0].Opcode != 7 || snapshot.Host.DisplayCommands[0].NodeSlot != 7 ||
		len(snapshot.Host.SectionSHA256) != 5 {
		t.Fatalf("canonical Host channels = %#v", snapshot.Host)
	}
}

func TestSurfaceInspectRejectsReconstructedV1Report(t *testing.T) {
	t.Parallel()
	var stdout, stderr bytes.Buffer
	code := runCLI([]string{"surface", "inspect", "--report", "legacy.json"}, &stdout, &stderr)
	if code != 2 || !strings.Contains(stderr.String(), "reconstructed v1 reports are not canonical evidence") {
		t.Fatalf("exit code = %d stdout=%q stderr=%q", code, stdout.String(), stderr.String())
	}
}

func TestSurfaceGoldenRoutesToCanonicalWorkflow(t *testing.T) {
	t.Parallel()
	var stdout, stderr bytes.Buffer
	code := runCLI([]string{"surface", "golden", "help"}, &stdout, &stderr)
	if code != 0 || !strings.Contains(stdout.String(), "surface-golden <capture|approve|compare>") {
		t.Fatalf("exit code = %d stdout=%q stderr=%q", code, stdout.String(), stderr.String())
	}
}

func TestSurfaceMeasureRoutesToRawPerformanceKernel(t *testing.T) {
	t.Parallel()
	var stdout, stderr bytes.Buffer
	code := runCLI([]string{"surface", "measure", "--help"}, &stdout, &stderr)
	if code != 0 || !strings.Contains(stdout.String(), "--executable") || !strings.Contains(stdout.String(), "raw") {
		t.Fatalf("exit code = %d stdout=%q stderr=%q", code, stdout.String(), stderr.String())
	}
	stdout.Reset()
	stderr.Reset()
	code = runCLI([]string{"surface", "measure", "compare", "--help"}, &stdout, &stderr)
	if code != 0 || !strings.Contains(stderr.String(), "manifest") {
		t.Fatalf("compare help exit code = %d stdout=%q stderr=%q", code, stdout.String(), stderr.String())
	}
	stdout.Reset()
	stderr.Reset()
	code = runCLI([]string{"surface", "measure", "web-latency", "--help"}, &stdout, &stderr)
	if code != 0 || !strings.Contains(stderr.String(), "30 Web runner traces") {
		t.Fatalf("web-latency help exit code = %d stdout=%q stderr=%q", code, stdout.String(), stderr.String())
	}
}

func TestSurfaceInspectRejectsMismatchedHostPacketWithoutReplacingSnapshot(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	framePath := filepath.Join(dir, "frame.packet")
	hostPath := filepath.Join(dir, "host.packet")
	outPath := filepath.Join(dir, "snapshot.json")
	if err := os.WriteFile(framePath, canonicalInspectorFramePacket(), 0o644); err != nil {
		t.Fatal(err)
	}
	host := canonicalInspectorHostPacket()
	binary.LittleEndian.PutUint32(host[6*4:], uint32(1048578))
	if err := os.WriteFile(hostPath, host, 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(outPath, []byte("previous-snapshot"), 0o644); err != nil {
		t.Fatal(err)
	}
	var stdout, stderr bytes.Buffer
	code := runCLI([]string{"surface", "inspect", "--frame-packet", framePath, "--host-packet", hostPath, "--out", outPath}, &stdout, &stderr)
	if code != 1 || !strings.Contains(stderr.String(), "identity mismatch") {
		t.Fatalf("exit code = %d stdout=%q stderr=%q", code, stdout.String(), stderr.String())
	}
	raw, err := os.ReadFile(outPath)
	if err != nil {
		t.Fatal(err)
	}
	if string(raw) != "previous-snapshot" {
		t.Fatalf("rejected Host packet replaced snapshot: %q", raw)
	}
}

func TestSurfaceProvenanceBindsCanonicalChainAndRejectsArtifactMismatch(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	framePacket := canonicalInspectorFramePacket()
	hostPacket := canonicalInspectorHostPacket()
	pixels := []byte{1, 2, 3, 4, 5, 6, 7, 8}
	_, _, digests, err := surfaceProvenanceDigests(framePacket, hostPacket, pixels)
	if err != nil {
		t.Fatalf("prepare provenance digests: %v", err)
	}
	for kind := 0; kind < 3; kind++ {
		for index := 0; index < 8; index++ {
			binary.LittleEndian.PutUint32(hostPacket[(24+kind*8+index)*4:], binary.LittleEndian.Uint32(digests[kind][index*4:]))
		}
	}
	files := map[string][]byte{
		"app.tetra": []byte("func main() -> Int:\n    return 0\n"),
		"app":       []byte("ELF"), "dependencies.json": []byte("{}\n"),
		"trace.json": []byte("{\"actions\":[1]}\n"), "frame.packet": framePacket,
		"host.packet": hostPacket, "frame.bgra": pixels,
	}
	for name, raw := range files {
		if err := os.WriteFile(filepath.Join(dir, name), raw, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	outPath := filepath.Join(dir, "provenance.json")
	args := []string{"surface", "provenance", "--source", filepath.Join(dir, "app.tetra"), "--binary", filepath.Join(dir, "app"),
		"--dependencies", filepath.Join(dir, "dependencies.json"), "--trace", filepath.Join(dir, "trace.json"),
		"--frame-packet", filepath.Join(dir, "frame.packet"), "--host-packet", filepath.Join(dir, "host.packet"),
		"--frame", filepath.Join(dir, "frame.bgra"), "--out", outPath}
	var stdout, stderr bytes.Buffer
	if code := runCLI(args, &stdout, &stderr); code != 0 {
		t.Fatalf("surface provenance exit code = %d stdout=%q stderr=%q", code, stdout.String(), stderr.String())
	}
	reportRaw, err := os.ReadFile(outPath)
	if err != nil {
		t.Fatal(err)
	}
	var report struct {
		Schema          string `json:"schema"`
		SceneSHA256     string `json:"scene_sha256"`
		DisplaySHA256   string `json:"display_list_sha256"`
		FrameSHA256     string `json:"frame_sha256"`
		HostHashesMatch bool   `json:"host_hashes_match"`
		Pass            bool   `json:"pass"`
	}
	if err := json.Unmarshal(reportRaw, &report); err != nil {
		t.Fatal(err)
	}
	if report.Schema != "tetra.surface.provenance.v2" || len(report.SceneSHA256) != 64 || len(report.DisplaySHA256) != 64 || len(report.FrameSHA256) != 64 || !report.HostHashesMatch || !report.Pass {
		t.Fatalf("provenance report = %#v", report)
	}
	if err := os.WriteFile(filepath.Join(dir, "frame.bgra"), append(pixels, 9), 0o644); err != nil {
		t.Fatal(err)
	}
	stdout.Reset()
	stderr.Reset()
	if code := runCLI(args, &stdout, &stderr); code != 1 || !strings.Contains(stderr.String(), "Host hashes do not match") {
		t.Fatalf("mismatched provenance exit code = %d stdout=%q stderr=%q", code, stdout.String(), stderr.String())
	}
	after, err := os.ReadFile(outPath)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(after, reportRaw) {
		t.Fatal("rejected provenance candidate replaced the committed report")
	}
}

func canonicalInspectorFramePacket() []byte {
	label := []byte("Привіт")
	path := []byte("app/main.tetra")
	text := append(append([]byte(nil), label...), path...)
	words := []int32{1396919858, 2, 0, int32(len(text)), 1, 0}
	appendRecord := func(record ...int32) int32 {
		offset := int32(len(words))
		words = append(words, record...)
		return offset
	}
	textOffset := appendRecord(1, 0, int32(len(label)))
	pathOffset := appendRecord(1, int32(len(label)), int32(len(path)))
	paintOffset := appendRecord(2, 1, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0)
	layoutOffset := appendRecord(4, 7, 0, 0, 640, 320, 0, 0, 0, 0, 0)
	eventOffset := appendRecord(5, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0)
	stateOffset := appendRecord(6, 0, 0, 0, 0, 0, 0, 0, 0)
	motionOffset := appendRecord(7, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0)
	assetOffset := appendRecord(8, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0)
	a11yOffset := appendRecord(10, 1, textOffset, -1, -1, -1, -1, -1, -1, 1, 0, 0, 0)
	appendRecord(3, 7, 9, -1, -1, textOffset, paintOffset, layoutOffset, eventOffset, stateOffset, motionOffset, assetOffset, a11yOffset, -1)
	appendRecord(12, 7, 9, pathOffset, 12, 5, 1, 0)
	appendRecord(13, 7, 9, 17, 5, 1, 11, 22, 33, 244, 0)
	words[2] = int32(len(words))

	packet := make([]byte, 64+len(words)*4+len(text))
	put := func(index int, value int32) { binary.LittleEndian.PutUint32(packet[index*4:], uint32(value)) }
	put(0, 844318292)
	put(1, 2)
	put(2, 64)
	put(3, int32(len(packet)))
	put(5, 1)
	put(6, 1048577)
	put(7, 640)
	put(8, 320)
	put(9, 64)
	put(10, 64)
	put(11, int32(len(words)))
	put(12, int32(64+len(words)*4))
	put(13, int32(len(text)))
	put(14, 1)
	put(15, 2)
	for index, word := range words {
		binary.LittleEndian.PutUint32(packet[64+index*4:], uint32(word))
	}
	copy(packet[64+len(words)*4:], text)
	return packet
}

func canonicalInspectorHostPacket() []byte {
	generation := int32(1048577)
	displayWords := []int32{
		1145850956, generation, 23, 1, 0, 0, 0, 65536, 65536, 0, 0,
		7, 12, 7, generation, 101, 202, 0, 0, 640, 320, 0, 0,
	}
	display := make([]byte, 24+(len(displayWords)+2)*4)
	putSection := func(raw []byte, offset int, value int32) {
		binary.LittleEndian.PutUint32(raw[offset:], uint32(value))
	}
	putSection(display, 0, 843859028)
	putSection(display, 4, 2)
	putSection(display, 8, generation)
	putSection(display, 12, int32(len(displayWords)))
	putSection(display, 16, 2)
	for index, word := range displayWords {
		putSection(display, 24+index*4, word)
	}
	putSection(display, 24+len(displayWords)*4, 1145850956)
	putSection(display, 24+(len(displayWords)+1)*4, 0)
	damage := make([]byte, 32)
	for index, value := range []int32{843924564, 2, generation, 1, 64, 0, 0, 0} {
		putSection(damage, index*4, value)
	}
	sections := [][]byte{display, {}, damage, {}, {}}
	packet := make([]byte, 256)
	put := func(index int, value int32) { binary.LittleEndian.PutUint32(packet[index*4:], uint32(value)) }
	put(0, 843600724)
	put(1, 2)
	put(2, 256)
	put(5, 1)
	put(6, generation)
	put(7, 640)
	put(8, 320)
	put(9, 64)
	put(10, 1)
	put(11, 5)
	for index, section := range sections {
		put(13+index*2, int32(len(packet)))
		put(14+index*2, int32(len(section)))
		packet = append(packet, section...)
		for len(packet)%8 != 0 {
			packet = append(packet, 0)
		}
	}
	for index := 0; index < 24; index++ {
		put(24+index, int32(1000+index))
	}
	put(3, int32(len(packet)))
	return packet
}

func TestSurfaceCompileSVGWritesValidatedPathBlob(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	input := filepath.Join(dir, "icon.svg")
	output := filepath.Join(dir, "icon.pathblob")
	if err := os.WriteFile(input, []byte(`<svg viewBox="0 0 16 16"><path d="M1 1L15 1L8 15z"/></svg>`), 0o644); err != nil {
		t.Fatalf("write SVG: %v", err)
	}
	var stdout, stderr bytes.Buffer
	code := runCLI([]string{"surface", "compile-svg", "--out", output, input}, &stdout, &stderr)
	if code != 0 {
		t.Fatalf("exit code = %d stdout=%q stderr=%q", code, stdout.String(), stderr.String())
	}
	raw, err := os.ReadFile(output)
	if err != nil {
		t.Fatalf("read PathBlob: %v", err)
	}
	if len(raw) < 32 || string(raw[:4]) != "TPB1" {
		t.Fatalf("PathBlob header = %x", raw)
	}
	if !strings.Contains(stdout.String(), "compiled Surface SVG PathBlob") {
		t.Fatalf("stdout = %q", stdout.String())
	}

	unsafe := filepath.Join(dir, "unsafe.svg")
	if err := os.WriteFile(unsafe, []byte(`<svg viewBox="0 0 1 1"><script>bad()</script><path d="M0 0"/></svg>`), 0o644); err != nil {
		t.Fatalf("write unsafe SVG: %v", err)
	}
	stdout.Reset()
	stderr.Reset()
	if code := runCLI([]string{"surface", "compile-svg", "--out", output, unsafe}, &stdout, &stderr); code == 0 {
		t.Fatalf("unsafe SVG exit = 0 stdout=%q stderr=%q", stdout.String(), stderr.String())
	}
	afterFailure, err := os.ReadFile(output)
	if err != nil {
		t.Fatalf("read PathBlob after rejected SVG: %v", err)
	}
	if !bytes.Equal(afterFailure, raw) {
		t.Fatal("rejected SVG changed the previously committed PathBlob")
	}
}
