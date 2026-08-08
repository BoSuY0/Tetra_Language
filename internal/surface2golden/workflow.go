package surface2golden

import (
	"bytes"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"tetra_language/internal/surface2frame"
)

const (
	captureSchemaV1    = "tetra.surface2.golden-capture.v1"
	approvalSchemaV1   = "tetra.surface2.golden-approval.v1"
	comparisonSchemaV1 = "tetra.surface2.golden-comparison.v1"
	provenanceSchemaV2 = "tetra.surface.provenance.v2"
	maxGoldenInput     = 64 << 20
)

var errVisualMismatch = errors.New("Surface 2 visual comparison mismatch")

type goldenArtifact struct {
	Path   string `json:"path"`
	SHA256 string `json:"sha256"`
	Size   int64  `json:"size"`
}

type captureManifest struct {
	Schema      string         `json:"schema"`
	Operation   string         `json:"operation"`
	GitHead     string         `json:"git_head"`
	CaseID      string         `json:"case_id"`
	Target      string         `json:"target"`
	WindowID    int32          `json:"window_id"`
	Generation  int32          `json:"generation"`
	Width26_6   int32          `json:"width_26_6"`
	Height26_6  int32          `json:"height_26_6"`
	Scale26_6   int32          `json:"scale_26_6"`
	FramePacket goldenArtifact `json:"frame_packet"`
	HostPacket  goldenArtifact `json:"host_packet"`
	Frame       goldenArtifact `json:"frame"`
	Provenance  goldenArtifact `json:"provenance"`
}

type approvalManifest struct {
	Schema             string `json:"schema"`
	Operation          string `json:"operation"`
	CaptureManifestSHA string `json:"capture_manifest_sha256"`
	FrameSHA256        string `json:"frame_sha256"`
	Reviewer           string `json:"reviewer"`
	ApprovalID         string `json:"approval_id"`
}

type comparisonManifest struct {
	Schema                  string `json:"schema"`
	Operation               string `json:"operation"`
	CandidateManifestSHA256 string `json:"candidate_manifest_sha256"`
	BaselineApprovalSHA256  string `json:"baseline_approval_sha256"`
	BaselineFrameSHA256     string `json:"baseline_frame_sha256"`
	CandidateFrameSHA256    string `json:"candidate_frame_sha256"`
	ChangedBytes            int    `json:"changed_bytes"`
	MaxChannelDelta         int    `json:"max_channel_delta"`
	Pass                    bool   `json:"pass"`
}

type provenanceReport struct {
	Schema             string `json:"schema"`
	SourceSHA256       string `json:"source_sha256"`
	BinarySHA256       string `json:"binary_sha256"`
	DependenciesSHA256 string `json:"dependency_manifest_sha256"`
	RuntimeTraceSHA256 string `json:"runtime_trace_sha256"`
	SceneSHA256        string `json:"scene_sha256"`
	DisplaySHA256      string `json:"display_list_sha256"`
	FrameSHA256        string `json:"frame_sha256"`
	WindowID           int32  `json:"window_id"`
	Generation         int32  `json:"generation"`
	HostHashesMatch    bool   `json:"host_hashes_match"`
	Pass               bool   `json:"pass"`
}

type verifiedCapture struct {
	manifest    captureManifest
	manifestRaw []byte
	framePacket []byte
	hostPacket  []byte
	frame       []byte
	provenance  []byte
}

// Run executes the permission-separated Surface 2 capture, approval, and
// comparison workflow. It never overwrites an existing artifact directory.
func Run(args []string, stdout io.Writer, stderr io.Writer) int {
	if len(args) == 0 {
		printGoldenUsage(stderr)
		return 2
	}
	var err error
	switch args[0] {
	case "capture":
		err = runGoldenCapture(args[1:])
	case "approve":
		err = runGoldenApprove(args[1:])
	case "compare":
		err = runGoldenCompare(args[1:])
	case "-h", "--help", "help":
		printGoldenUsage(stdout)
		return 0
	default:
		fmt.Fprintf(stderr, "unknown surface-golden operation %q\n", args[0])
		printGoldenUsage(stderr)
		return 2
	}
	if err != nil {
		fmt.Fprintln(stderr, err)
		return 1
	}
	fmt.Fprintf(stdout, "surface-golden %s completed\n", args[0])
	return 0
}

func printGoldenUsage(w io.Writer) {
	fmt.Fprintln(w, "usage: surface-golden <capture|approve|compare> [options]")
}

func runGoldenCapture(args []string) error {
	flags := flag.NewFlagSet("surface-golden capture", flag.ContinueOnError)
	flags.SetOutput(io.Discard)
	framePacketPath := flags.String("frame-packet", "", "canonical Surface 2 frame packet")
	hostPacketPath := flags.String("host-packet", "", "canonical Host ABI v2 packet")
	framePath := flags.String("frame", "", "presented BGRA frame")
	provenancePath := flags.String("provenance", "", "canonical provenance report")
	caseID := flags.String("case", "", "stable visual case id")
	target := flags.String("target", "", "headless, linux-x64, or wasm32-web")
	out := flags.String("out", "", "new candidate bundle directory")
	if err := flags.Parse(args); err != nil {
		return err
	}
	if flags.NArg() != 0 || anyBlank(*framePacketPath, *hostPacketPath, *framePath, *provenancePath, *caseID, *target, *out) {
		return errors.New("capture requires --frame-packet, --host-packet, --frame, --provenance, --case, --target, and --out")
	}
	if !validTarget(*target) || !validIdentity(*caseID) {
		return errors.New("capture target or case identity is invalid")
	}
	framePacket, err := readBounded(*framePacketPath)
	if err != nil {
		return err
	}
	hostPacket, err := readBounded(*hostPacketPath)
	if err != nil {
		return err
	}
	frame, err := readBounded(*framePath)
	if err != nil {
		return err
	}
	provenance, err := readBounded(*provenancePath)
	if err != nil {
		return err
	}
	decoded, _, err := validateCanonicalGoldenInputs(framePacket, hostPacket, frame, provenance)
	if err != nil {
		return err
	}
	head, err := currentGitHead()
	if err != nil {
		return err
	}
	manifest := captureManifest{
		Schema: captureSchemaV1, Operation: "capture", GitHead: head,
		CaseID: *caseID, Target: *target, WindowID: decoded.WindowID, Generation: decoded.Generation,
		Width26_6: decoded.Width26_6, Height26_6: decoded.Height26_6, Scale26_6: decoded.Scale26_6,
		FramePacket: artifact("frame.packet", framePacket), HostPacket: artifact("host.packet", hostPacket),
		Frame: artifact("frame.bin", frame), Provenance: artifact("provenance.json", provenance),
	}
	manifestRaw, err := marshalManifest(manifest)
	if err != nil {
		return err
	}
	return publishGoldenDirectory(*out, map[string][]byte{
		"capture.json": manifestRaw, "frame.packet": framePacket, "host.packet": hostPacket,
		"frame.bin": frame, "provenance.json": provenance,
	})
}

func runGoldenApprove(args []string) error {
	flags := flag.NewFlagSet("surface-golden approve", flag.ContinueOnError)
	flags.SetOutput(io.Discard)
	captureRoot := flags.String("capture", "", "verified candidate bundle")
	expected := flags.String("expected-frame-sha256", "", "human-reviewed frame SHA-256")
	reviewer := flags.String("reviewer", "", "human reviewer identity")
	approvalID := flags.String("approval-id", "", "review system approval id")
	out := flags.String("out", "", "new approved baseline bundle directory")
	if err := flags.Parse(args); err != nil {
		return err
	}
	if flags.NArg() != 0 || anyBlank(*captureRoot, *expected, *reviewer, *approvalID, *out) {
		return errors.New("approve requires --capture, --expected-frame-sha256, --reviewer, --approval-id, and --out")
	}
	if !isSHA256(*expected) || !validIdentity(*reviewer) || !validIdentity(*approvalID) {
		return errors.New("approval SHA or human identity is invalid")
	}
	capture, err := loadCapture(*captureRoot)
	if err != nil {
		return err
	}
	if capture.manifest.Frame.SHA256 != *expected {
		return fmt.Errorf("expected frame SHA-256 %s does not match candidate %s", *expected, capture.manifest.Frame.SHA256)
	}
	approval := approvalManifest{
		Schema: approvalSchemaV1, Operation: "approve",
		CaptureManifestSHA: shaHex(capture.manifestRaw), FrameSHA256: capture.manifest.Frame.SHA256,
		Reviewer: *reviewer, ApprovalID: *approvalID,
	}
	approvalRaw, err := marshalManifest(approval)
	if err != nil {
		return err
	}
	return publishGoldenDirectory(*out, map[string][]byte{
		"approval.json": approvalRaw, "capture.json": capture.manifestRaw,
		"frame.packet": capture.framePacket, "host.packet": capture.hostPacket,
		"frame.bin": capture.frame, "provenance.json": capture.provenance,
	})
}

func runGoldenCompare(args []string) error {
	flags := flag.NewFlagSet("surface-golden compare", flag.ContinueOnError)
	flags.SetOutput(io.Discard)
	candidateRoot := flags.String("capture", "", "verified candidate bundle")
	baselineRoot := flags.String("baseline", "", "approved baseline bundle")
	out := flags.String("out", "", "new comparison bundle directory")
	if err := flags.Parse(args); err != nil {
		return err
	}
	if flags.NArg() != 0 || anyBlank(*candidateRoot, *baselineRoot, *out) {
		return errors.New("compare requires --capture, --baseline, and --out")
	}
	candidate, err := loadCapture(*candidateRoot)
	if err != nil {
		return err
	}
	baseline, approval, approvalRaw, err := loadBaseline(*baselineRoot)
	if err != nil {
		return err
	}
	if candidate.manifest.CaseID != baseline.manifest.CaseID || candidate.manifest.Target != baseline.manifest.Target ||
		candidate.manifest.Width26_6 != baseline.manifest.Width26_6 || candidate.manifest.Height26_6 != baseline.manifest.Height26_6 ||
		candidate.manifest.Scale26_6 != baseline.manifest.Scale26_6 {
		return errors.New("candidate and baseline visual identities differ")
	}
	changed, maxDelta := compareFrameBytes(baseline.frame, candidate.frame)
	report := comparisonManifest{
		Schema: comparisonSchemaV1, Operation: "compare",
		CandidateManifestSHA256: shaHex(candidate.manifestRaw), BaselineApprovalSHA256: shaHex(approvalRaw),
		BaselineFrameSHA256: approval.FrameSHA256, CandidateFrameSHA256: candidate.manifest.Frame.SHA256,
		ChangedBytes: changed, MaxChannelDelta: maxDelta, Pass: changed == 0,
	}
	reportRaw, err := marshalManifest(report)
	if err != nil {
		return err
	}
	if err := publishGoldenDirectory(*out, map[string][]byte{"comparison.json": reportRaw}); err != nil {
		return err
	}
	if !report.Pass {
		return errVisualMismatch
	}
	return nil
}

func validateCanonicalGoldenInputs(framePacketRaw, hostPacketRaw, frameRaw, provenanceRaw []byte) (surface2frame.FramePacket, surface2frame.HostFramePacket, error) {
	frame, err := surface2frame.Decode(framePacketRaw)
	if err != nil {
		return surface2frame.FramePacket{}, surface2frame.HostFramePacket{}, err
	}
	host, err := surface2frame.DecodeHostPacket(hostPacketRaw)
	if err != nil {
		return surface2frame.FramePacket{}, surface2frame.HostFramePacket{}, err
	}
	if frame.WindowID != host.WindowID || frame.Generation != host.Generation || frame.Width26_6 != host.Width26_6 ||
		frame.Height26_6 != host.Height26_6 || frame.Scale26_6 != host.Scale26_6 {
		return surface2frame.FramePacket{}, surface2frame.HostFramePacket{}, errors.New("FramePacket and HostPacket identity mismatch")
	}
	expectedFrameBytes, err := physicalFrameByteLength(frame.Width26_6, frame.Height26_6, frame.Scale26_6)
	if err != nil || expectedFrameBytes != int64(len(frameRaw)) {
		return surface2frame.FramePacket{}, surface2frame.HostFramePacket{}, errors.New("presented frame byte length does not match packet metrics")
	}
	sceneRaw := make([]byte, len(frame.Scene.Words)*4+len(frame.Scene.Text))
	for index, word := range frame.Scene.Words {
		binary.LittleEndian.PutUint32(sceneRaw[index*4:], uint32(word))
	}
	copy(sceneRaw[len(frame.Scene.Words)*4:], frame.Scene.Text)
	digests := [3][32]byte{sha256.Sum256(sceneRaw), sha256.Sum256(host.Sections[0]), sha256.Sum256(frameRaw)}
	for kind := range host.Hashes {
		for index := range host.Hashes[kind] {
			if uint32(host.Hashes[kind][index]) != binary.LittleEndian.Uint32(digests[kind][index*4:]) {
				return surface2frame.FramePacket{}, surface2frame.HostFramePacket{}, errors.New("HostPacket provenance hashes do not match canonical artifacts")
			}
		}
	}
	var provenance provenanceReport
	if err := decodeStrict(provenanceRaw, &provenance); err != nil {
		return surface2frame.FramePacket{}, surface2frame.HostFramePacket{}, err
	}
	if provenance.Schema != provenanceSchemaV2 || !provenance.Pass || !provenance.HostHashesMatch ||
		!isSHA256(provenance.SourceSHA256) || !isSHA256(provenance.BinarySHA256) ||
		!isSHA256(provenance.DependenciesSHA256) || !isSHA256(provenance.RuntimeTraceSHA256) ||
		provenance.WindowID != frame.WindowID || provenance.Generation != frame.Generation ||
		provenance.SceneSHA256 != hex.EncodeToString(digests[0][:]) ||
		provenance.DisplaySHA256 != hex.EncodeToString(digests[1][:]) ||
		provenance.FrameSHA256 != hex.EncodeToString(digests[2][:]) {
		return surface2frame.FramePacket{}, surface2frame.HostFramePacket{}, errors.New("provenance report does not bind canonical visual artifacts")
	}
	return frame, host, nil
}

func physicalFrameByteLength(width26_6, height26_6, scale26_6 int32) (int64, error) {
	if width26_6 <= 0 || height26_6 <= 0 || scale26_6 <= 0 {
		return 0, errors.New("frame metrics must be positive")
	}
	physicalWidth := (int64(width26_6)*int64(scale26_6) + 4095) / 4096
	physicalHeight := (int64(height26_6)*int64(scale26_6) + 4095) / 4096
	const maxInt64 = int64(^uint64(0) >> 1)
	if physicalWidth <= 0 || physicalHeight <= 0 || physicalWidth > maxInt64/physicalHeight/4 {
		return 0, errors.New("physical frame byte length overflows int64")
	}
	return physicalWidth * physicalHeight * 4, nil
}

func loadCapture(root string) (verifiedCapture, error) {
	manifestRaw, err := readBundleFile(root, "capture.json")
	if err != nil {
		return verifiedCapture{}, err
	}
	var manifest captureManifest
	if err := decodeStrict(manifestRaw, &manifest); err != nil {
		return verifiedCapture{}, err
	}
	if manifest.Schema != captureSchemaV1 || manifest.Operation != "capture" || !validIdentity(manifest.CaseID) ||
		!validTarget(manifest.Target) || !isGitHead(manifest.GitHead) {
		return verifiedCapture{}, errors.New("capture manifest identity is invalid")
	}
	result := verifiedCapture{manifest: manifest, manifestRaw: manifestRaw}
	for ref, destination := range map[*goldenArtifact]*[]byte{
		&manifest.FramePacket: &result.framePacket, &manifest.HostPacket: &result.hostPacket,
		&manifest.Frame: &result.frame, &manifest.Provenance: &result.provenance,
	} {
		raw, err := verifyBundleArtifact(root, *ref)
		if err != nil {
			return verifiedCapture{}, err
		}
		*destination = raw
	}
	if _, _, err := validateCanonicalGoldenInputs(result.framePacket, result.hostPacket, result.frame, result.provenance); err != nil {
		return verifiedCapture{}, err
	}
	result.manifest = manifest
	return result, nil
}

func loadBaseline(root string) (verifiedCapture, approvalManifest, []byte, error) {
	capture, err := loadCapture(root)
	if err != nil {
		return verifiedCapture{}, approvalManifest{}, nil, err
	}
	approvalRaw, err := readBundleFile(root, "approval.json")
	if err != nil {
		return verifiedCapture{}, approvalManifest{}, nil, err
	}
	var approval approvalManifest
	if err := decodeStrict(approvalRaw, &approval); err != nil {
		return verifiedCapture{}, approvalManifest{}, nil, err
	}
	if approval.Schema != approvalSchemaV1 || approval.Operation != "approve" ||
		approval.CaptureManifestSHA != shaHex(capture.manifestRaw) || approval.FrameSHA256 != capture.manifest.Frame.SHA256 ||
		!validIdentity(approval.Reviewer) || !validIdentity(approval.ApprovalID) {
		return verifiedCapture{}, approvalManifest{}, nil, errors.New("baseline approval identity is invalid")
	}
	return capture, approval, approvalRaw, nil
}

// VerifyApprovedBundle revalidates every immutable baseline artifact and binds
// its capture to the exact commit selected by the promotion gate.
func VerifyApprovedBundle(root, expectedGitHead string) error {
	if !isGitHead(expectedGitHead) {
		return errors.New("expected git HEAD is invalid")
	}
	capture, _, _, err := loadBaseline(root)
	if err != nil {
		return err
	}
	if capture.manifest.GitHead != expectedGitHead {
		return fmt.Errorf("approved bundle git_head %s does not match promotion commit %s", capture.manifest.GitHead, expectedGitHead)
	}
	return nil
}

func verifyBundleArtifact(root string, ref goldenArtifact) ([]byte, error) {
	if ref.Path == "" || filepath.Base(ref.Path) != ref.Path || ref.Path == "." || ref.Path == ".." ||
		!isSHA256(ref.SHA256) || ref.Size < 0 || ref.Size > maxGoldenInput {
		return nil, errors.New("bundle artifact reference is invalid")
	}
	raw, err := readBundleFile(root, ref.Path)
	if err != nil {
		return nil, err
	}
	if int64(len(raw)) != ref.Size || shaHex(raw) != ref.SHA256 {
		return nil, fmt.Errorf("bundle artifact %s hash or size mismatch", ref.Path)
	}
	return raw, nil
}

func readBundleFile(root, name string) ([]byte, error) {
	if filepath.Base(name) != name {
		return nil, errors.New("bundle path traversal rejected")
	}
	return readBounded(filepath.Join(root, name))
}

func readBounded(path string) ([]byte, error) {
	info, err := os.Lstat(path)
	if err != nil {
		return nil, err
	}
	if !info.Mode().IsRegular() || info.Size() < 0 || info.Size() > maxGoldenInput {
		return nil, fmt.Errorf("golden input %s is not a bounded regular file", path)
	}
	return os.ReadFile(path)
}

func publishGoldenDirectory(destination string, files map[string][]byte) (err error) {
	destination = filepath.Clean(destination)
	if destination == "." || destination == "" {
		return errors.New("golden destination is invalid")
	}
	if _, statErr := os.Lstat(destination); statErr == nil {
		return fmt.Errorf("golden destination %s already exists", destination)
	} else if !os.IsNotExist(statErr) {
		return statErr
	}
	parent := filepath.Dir(destination)
	if err := os.MkdirAll(parent, 0o755); err != nil {
		return err
	}
	temporary, err := os.MkdirTemp(parent, ".surface2-golden-*")
	if err != nil {
		return err
	}
	defer func() {
		if err != nil {
			_ = os.RemoveAll(temporary)
		}
	}()
	for name, raw := range files {
		if filepath.Base(name) != name {
			return errors.New("golden output path traversal rejected")
		}
		if err := os.WriteFile(filepath.Join(temporary, name), raw, 0o644); err != nil {
			return err
		}
	}
	if err := os.Rename(temporary, destination); err != nil {
		return err
	}
	return nil
}

func compareFrameBytes(baseline, candidate []byte) (int, int) {
	limit := len(baseline)
	if len(candidate) < limit {
		limit = len(candidate)
	}
	changed, maxDelta := 0, 0
	for index := 0; index < limit; index++ {
		if baseline[index] == candidate[index] {
			continue
		}
		changed++
		delta := int(baseline[index]) - int(candidate[index])
		if delta < 0 {
			delta = -delta
		}
		if delta > maxDelta {
			maxDelta = delta
		}
	}
	if len(baseline) != len(candidate) {
		difference := len(baseline) - len(candidate)
		if difference < 0 {
			difference = -difference
		}
		changed += difference
		maxDelta = 255
	}
	return changed, maxDelta
}

func artifact(path string, raw []byte) goldenArtifact {
	return goldenArtifact{Path: path, SHA256: shaHex(raw), Size: int64(len(raw))}
}

func shaHex(raw []byte) string {
	digest := sha256.Sum256(raw)
	return hex.EncodeToString(digest[:])
}

func marshalManifest(value any) ([]byte, error) {
	raw, err := json.MarshalIndent(value, "", "  ")
	if err != nil {
		return nil, err
	}
	return append(raw, '\n'), nil
}

func decodeStrict(raw []byte, destination any) error {
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(destination); err != nil {
		return err
	}
	if decoder.Decode(&struct{}{}) != io.EOF {
		return errors.New("JSON artifact contains trailing values")
	}
	return nil
}

func currentGitHead() (string, error) {
	output, err := exec.Command("git", "rev-parse", "--verify", "HEAD").Output()
	if err != nil {
		return "", err
	}
	head := strings.TrimSpace(string(output))
	if !isGitHead(head) {
		return "", errors.New("git HEAD is not an exact lowercase commit id")
	}
	return head, nil
}

func anyBlank(values ...string) bool {
	for _, value := range values {
		if strings.TrimSpace(value) == "" {
			return true
		}
	}
	return false
}

func validTarget(value string) bool {
	return value == "headless" || value == "linux-x64" || value == "wasm32-web"
}

func validIdentity(value string) bool {
	value = strings.TrimSpace(value)
	if value == "" || len(value) > 160 || value == "." || value == ".." {
		return false
	}
	for _, character := range value {
		if !(character >= 'a' && character <= 'z' || character >= 'A' && character <= 'Z' ||
			character >= '0' && character <= '9' || strings.ContainsRune("._:@/-", character)) {
			return false
		}
	}
	return !strings.Contains(value, "..") && !strings.HasPrefix(value, "/")
}

func isSHA256(value string) bool {
	if len(value) != 64 || strings.ToLower(value) != value {
		return false
	}
	_, err := hex.DecodeString(value)
	return err == nil
}

func isGitHead(value string) bool {
	return len(value) == 40 && isLowerHex(value)
}

func isLowerHex(value string) bool {
	for _, character := range value {
		if !(character >= '0' && character <= '9' || character >= 'a' && character <= 'f') {
			return false
		}
	}
	return true
}
