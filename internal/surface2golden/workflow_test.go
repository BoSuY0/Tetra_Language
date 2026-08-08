package surface2golden

import (
	"bytes"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestSurfaceGoldenCaptureApproveCompareCanonicalBundles(t *testing.T) {
	inputs := writeGoldenInputs(t, t.TempDir(), 7)
	candidate := filepath.Join(t.TempDir(), "candidate")
	runGoldenOK(t, "capture", captureArgs(inputs, candidate)...)
	verified, err := loadCapture(candidate)
	if err != nil {
		t.Fatalf("verify candidate: %v", err)
	}
	manifest := verified.manifest
	baseline := filepath.Join(t.TempDir(), "baseline")
	runGoldenOK(t, "approve", "--capture", candidate, "--expected-frame-sha256", manifest.Frame.SHA256,
		"--reviewer", "tetra-owner", "--approval-id", "review-2026-07-12", "--out", baseline)
	if _, _, _, err := loadBaseline(baseline); err != nil {
		t.Fatalf("verify baseline: %v", err)
	}
	before := snapshotDirectory(t, baseline)
	comparison := filepath.Join(t.TempDir(), "comparison")
	runGoldenOK(t, "compare", "--capture", candidate, "--baseline", baseline, "--out", comparison)
	var report comparisonManifest
	readStrictFile(t, filepath.Join(comparison, "comparison.json"), &report)
	if !report.Pass || report.ChangedBytes != 0 || report.MaxChannelDelta != 0 {
		t.Fatalf("comparison = %#v", report)
	}
	if after := snapshotDirectory(t, baseline); !bytes.Equal(before, after) {
		t.Fatal("compare mutated approved baseline")
	}
}

func TestSurfaceGoldenRejectsMalformedTraversalOverwriteAndPartialPublish(t *testing.T) {
	inputs := writeGoldenInputs(t, t.TempDir(), 11)
	t.Run("malformed packet publishes nothing", func(t *testing.T) {
		bad := filepath.Join(t.TempDir(), "bad.packet")
		if err := os.WriteFile(bad, []byte("not a packet"), 0o644); err != nil {
			t.Fatal(err)
		}
		out := filepath.Join(t.TempDir(), "candidate")
		args := captureArgs(inputs, out)
		args[1] = bad
		runGoldenFail(t, "capture", args...)
		if _, err := os.Stat(out); !os.IsNotExist(err) {
			t.Fatalf("rejected capture published %s", out)
		}
	})

	candidate := filepath.Join(t.TempDir(), "candidate")
	runGoldenOK(t, "capture", captureArgs(inputs, candidate)...)
	verified, err := loadCapture(candidate)
	if err != nil {
		t.Fatal(err)
	}
	manifest := verified.manifest

	t.Run("traversal", func(t *testing.T) {
		raw, err := os.ReadFile(filepath.Join(candidate, "capture.json"))
		if err != nil {
			t.Fatal(err)
		}
		var changed captureManifest
		if err := json.Unmarshal(raw, &changed); err != nil {
			t.Fatal(err)
		}
		changed.Frame.Path = "../frame.bgra"
		changedRaw, _ := json.MarshalIndent(changed, "", "  ")
		if err := os.WriteFile(filepath.Join(candidate, "capture.json"), append(changedRaw, '\n'), 0o644); err != nil {
			t.Fatal(err)
		}
		out := filepath.Join(t.TempDir(), "baseline")
		runGoldenFail(t, "approve", "--capture", candidate, "--expected-frame-sha256", manifest.Frame.SHA256,
			"--reviewer", "owner", "--approval-id", "approval-1", "--out", out)
		if _, err := os.Stat(out); !os.IsNotExist(err) {
			t.Fatal("traversal failure published a baseline")
		}
		if err := os.WriteFile(filepath.Join(candidate, "capture.json"), raw, 0o644); err != nil {
			t.Fatal(err)
		}
	})

	t.Run("wrong hash preserves existing destination", func(t *testing.T) {
		out := filepath.Join(t.TempDir(), "baseline")
		if err := os.Mkdir(out, 0o755); err != nil {
			t.Fatal(err)
		}
		marker := filepath.Join(out, "owner.txt")
		if err := os.WriteFile(marker, []byte("keep"), 0o644); err != nil {
			t.Fatal(err)
		}
		runGoldenFail(t, "approve", "--capture", candidate, "--expected-frame-sha256", strings.Repeat("0", 64),
			"--reviewer", "owner", "--approval-id", "approval-2", "--out", out)
		raw, err := os.ReadFile(marker)
		if err != nil || string(raw) != "keep" {
			t.Fatalf("existing destination changed: %q %v", raw, err)
		}
	})

	t.Run("dangling destination symlink is never replaced", func(t *testing.T) {
		parent := t.TempDir()
		out := filepath.Join(parent, "baseline")
		if err := os.Symlink(filepath.Join(parent, "missing-target"), out); err != nil {
			t.Fatal(err)
		}
		runGoldenFail(t, "approve", "--capture", candidate, "--expected-frame-sha256", manifest.Frame.SHA256,
			"--reviewer", "owner", "--approval-id", "approval-symlink", "--out", out)
		info, err := os.Lstat(out)
		if err != nil || info.Mode()&os.ModeSymlink == 0 {
			t.Fatalf("destination symlink was replaced: mode=%v err=%v", info.Mode(), err)
		}
	})

	t.Run("artifact symlink cannot escape bundle", func(t *testing.T) {
		external := filepath.Join(t.TempDir(), "external-frame.bin")
		frame, err := os.ReadFile(filepath.Join(candidate, "frame.bin"))
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(external, frame, 0o644); err != nil {
			t.Fatal(err)
		}
		if err := os.Remove(filepath.Join(candidate, "frame.bin")); err != nil {
			t.Fatal(err)
		}
		if err := os.Symlink(external, filepath.Join(candidate, "frame.bin")); err != nil {
			t.Fatal(err)
		}
		out := filepath.Join(t.TempDir(), "baseline")
		runGoldenFail(t, "approve", "--capture", candidate, "--expected-frame-sha256", manifest.Frame.SHA256,
			"--reviewer", "owner", "--approval-id", "approval-artifact-symlink", "--out", out)
		if _, err := os.Stat(out); !os.IsNotExist(err) {
			t.Fatal("symlinked bundle artifact produced a baseline")
		}
	})
}

func TestSurfaceGoldenCompareMismatchWritesReportWithoutMutatingBaseline(t *testing.T) {
	baseInputs := writeGoldenInputs(t, t.TempDir(), 3)
	baseCandidate := filepath.Join(t.TempDir(), "candidate-base")
	runGoldenOK(t, "capture", captureArgs(baseInputs, baseCandidate)...)
	baseVerified, _ := loadCapture(baseCandidate)
	baseManifest := baseVerified.manifest
	baseline := filepath.Join(t.TempDir(), "baseline")
	runGoldenOK(t, "approve", "--capture", baseCandidate, "--expected-frame-sha256", baseManifest.Frame.SHA256,
		"--reviewer", "owner", "--approval-id", "approval-base", "--out", baseline)
	before := snapshotDirectory(t, baseline)

	changedInputs := writeGoldenInputs(t, t.TempDir(), 201)
	changedCandidate := filepath.Join(t.TempDir(), "candidate-changed")
	runGoldenOK(t, "capture", captureArgs(changedInputs, changedCandidate)...)
	out := filepath.Join(t.TempDir(), "comparison")
	runGoldenFail(t, "compare", "--capture", changedCandidate, "--baseline", baseline, "--out", out)
	var report comparisonManifest
	readStrictFile(t, filepath.Join(out, "comparison.json"), &report)
	if report.Pass || report.ChangedBytes == 0 || report.MaxChannelDelta == 0 {
		t.Fatalf("mismatch report = %#v", report)
	}
	if after := snapshotDirectory(t, baseline); !bytes.Equal(before, after) {
		t.Fatal("mismatch compare mutated baseline")
	}
}

func TestPhysicalFrameByteLengthRejectsOverflow(t *testing.T) {
	if _, err := physicalFrameByteLength(1<<31-1, 1<<31-1, 1<<31-1); err == nil {
		t.Fatal("extreme packet metrics must not wrap into an accepted frame length")
	}
	want := int64(10 * 5 * 4)
	if got, err := physicalFrameByteLength(640, 320, 64); err != nil || got != want {
		t.Fatalf("physicalFrameByteLength = %d, %v; want %d, nil", got, err, want)
	}
}

func TestVerifyApprovedBundleBindsExpectedGitHead(t *testing.T) {
	inputs := writeGoldenInputs(t, t.TempDir(), 17)
	candidate := filepath.Join(t.TempDir(), "candidate")
	runGoldenOK(t, "capture", captureArgs(inputs, candidate)...)
	verified, err := loadCapture(candidate)
	if err != nil {
		t.Fatal(err)
	}
	baseline := filepath.Join(t.TempDir(), "baseline")
	runGoldenOK(t, "approve", "--capture", candidate, "--expected-frame-sha256", verified.manifest.Frame.SHA256,
		"--reviewer", "owner", "--approval-id", "approval-head", "--out", baseline)
	if err := VerifyApprovedBundle(baseline, verified.manifest.GitHead); err != nil {
		t.Fatalf("VerifyApprovedBundle: %v", err)
	}
	if err := VerifyApprovedBundle(baseline, strings.Repeat("0", 40)); err == nil {
		t.Fatal("approved bundle from another git head was accepted")
	}
}

type goldenInputs struct{ framePacket, hostPacket, frame, provenance string }

func captureArgs(in goldenInputs, out string) []string {
	return []string{"--frame-packet", in.framePacket, "--host-packet", in.hostPacket, "--frame", in.frame,
		"--provenance", in.provenance, "--out", out, "--target", "headless", "--case", "studio-expanded-dark"}
}

func writeGoldenInputs(t *testing.T, dir string, pixel byte) goldenInputs {
	t.Helper()
	framePacket := canonicalGoldenFramePacket()
	frame := bytes.Repeat([]byte{pixel}, 10*5*4)
	display := []byte{1, 2, 3, 4, 5, 6, 7, 8}
	hostPacket := canonicalGoldenHostPacket(display)
	decodedSceneWords := canonicalGoldenSceneWords()
	sceneText := []byte("Привітapp/main.tetra")
	sceneRaw := make([]byte, len(decodedSceneWords)*4+len(sceneText))
	for i, word := range decodedSceneWords {
		binary.LittleEndian.PutUint32(sceneRaw[i*4:], uint32(word))
	}
	copy(sceneRaw[len(decodedSceneWords)*4:], sceneText)
	digests := [3][32]byte{sha256.Sum256(sceneRaw), sha256.Sum256(display), sha256.Sum256(frame)}
	for kind := 0; kind < 3; kind++ {
		for i := 0; i < 8; i++ {
			binary.LittleEndian.PutUint32(hostPacket[(24+kind*8+i)*4:], binary.LittleEndian.Uint32(digests[kind][i*4:]))
		}
	}
	provenance := provenanceReport{Schema: provenanceSchemaV2,
		SourceSHA256: strings.Repeat("1", 64), BinarySHA256: strings.Repeat("2", 64),
		DependenciesSHA256: strings.Repeat("3", 64), RuntimeTraceSHA256: strings.Repeat("4", 64),
		SceneSHA256: hex.EncodeToString(digests[0][:]), DisplaySHA256: hex.EncodeToString(digests[1][:]),
		FrameSHA256: hex.EncodeToString(digests[2][:]), WindowID: 1, Generation: 1048577, HostHashesMatch: true, Pass: true}
	paths := goldenInputs{framePacket: filepath.Join(dir, "frame.packet"), hostPacket: filepath.Join(dir, "host.packet"), frame: filepath.Join(dir, "frame.bgra"), provenance: filepath.Join(dir, "provenance.json")}
	if err := os.WriteFile(paths.framePacket, framePacket, 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(paths.hostPacket, hostPacket, 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(paths.frame, frame, 0o644); err != nil {
		t.Fatal(err)
	}
	raw, _ := json.MarshalIndent(provenance, "", "  ")
	if err := os.WriteFile(paths.provenance, append(raw, '\n'), 0o644); err != nil {
		t.Fatal(err)
	}
	return paths
}

func canonicalGoldenSceneWords() []int32 {
	label := []byte("Привіт")
	path := []byte("app/main.tetra")
	_ = path
	words := []int32{1396919858, 2, 0, int32(len(label) + len(path)), 1, 0}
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
	return words
}

func canonicalGoldenFramePacket() []byte {
	words := canonicalGoldenSceneWords()
	text := []byte("Привітapp/main.tetra")
	packet := make([]byte, 64+len(words)*4+len(text))
	put := func(i int, v int32) { binary.LittleEndian.PutUint32(packet[i*4:], uint32(v)) }
	for i, v := range []int32{844318292, 2, 64, int32(len(packet)), 0, 1, 1048577, 640, 320, 64, 64, int32(len(words)), int32(64 + len(words)*4), int32(len(text)), 1, 2} {
		put(i, v)
	}
	for i, word := range words {
		binary.LittleEndian.PutUint32(packet[64+i*4:], uint32(word))
	}
	copy(packet[64+len(words)*4:], text)
	return packet
}

func canonicalGoldenHostPacket(display []byte) []byte {
	sections := [][]byte{display, {}, {1, 2, 3, 4, 5, 6, 7, 8}, {}, {}}
	packet := make([]byte, 256)
	put := func(i int, v int32) { binary.LittleEndian.PutUint32(packet[i*4:], uint32(v)) }
	for i, v := range []int32{843600724, 2, 256, 0, 0, 1, 1048577, 640, 320, 64, 1, 5, 0} {
		put(i, v)
	}
	for i, section := range sections {
		put(13+i*2, int32(len(packet)))
		put(14+i*2, int32(len(section)))
		packet = append(packet, section...)
		for len(packet)%8 != 0 {
			packet = append(packet, 0)
		}
	}
	put(3, int32(len(packet)))
	return packet
}

func runGoldenOK(t *testing.T, operation string, args ...string) {
	t.Helper()
	var stdout, stderr bytes.Buffer
	if code := Run(append([]string{operation}, args...), &stdout, &stderr); code != 0 {
		t.Fatalf("%s failed: stdout=%q stderr=%q", operation, stdout.String(), stderr.String())
	}
}
func runGoldenFail(t *testing.T, operation string, args ...string) {
	t.Helper()
	var stdout, stderr bytes.Buffer
	if code := Run(append([]string{operation}, args...), &stdout, &stderr); code == 0 {
		t.Fatalf("%s unexpectedly passed: stdout=%q stderr=%q", operation, stdout.String(), stderr.String())
	}
}
func readStrictFile(t *testing.T, path string, out any) {
	t.Helper()
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := decodeStrict(raw, out); err != nil {
		t.Fatal(err)
	}
}
func snapshotDirectory(t *testing.T, root string) []byte {
	t.Helper()
	var out bytes.Buffer
	err := filepath.Walk(root, func(path string, info os.FileInfo, err error) error {
		if err != nil {
			return err
		}
		if info.IsDir() {
			return nil
		}
		rel, _ := filepath.Rel(root, path)
		raw, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		out.WriteString(filepath.ToSlash(rel))
		out.WriteByte(0)
		out.Write(raw)
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return out.Bytes()
}
