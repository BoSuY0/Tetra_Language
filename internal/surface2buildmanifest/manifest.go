package surface2buildmanifest

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"

	"tetra_language/internal/strictjson"
)

const SchemaV2 = "tetra.surface2.build-manifest.v2"
const maxBuildManifestBytes = 16 << 20

const ElectronLinuxX64Target = "electron-linux-x64"
const ElectronProducerVersionV1 = "tetra.surface2.electron-producer.v1"
const SurfaceLinuxX64Target = "linux-x64"

type SourceUnit struct {
	Module string `json:"module"`
	SHA256 string `json:"sha256"`
}

type OutputArtifact struct {
	Role   string `json:"role"`
	File   string `json:"file"`
	SHA256 string `json:"sha256"`
	Bytes  uint64 `json:"bytes"`
}

type Provenance struct {
	CompilerVersion     string
	CompilerPath        string
	SourceClosureSHA256 string
	SourceUnits         []SourceUnit
	VCS                 VCSIdentity
}

type VCSIdentity struct {
	Kind   string `json:"kind"`
	Commit string `json:"commit,omitempty"`
	Dirty  bool   `json:"dirty"`
}

type Manifest struct {
	Schema              string           `json:"schema"`
	Target              string           `json:"target"`
	Emit                string           `json:"emit"`
	ReleaseOptimize     bool             `json:"release_optimize"`
	InputSHA256         string           `json:"input_sha256"`
	CompilerVersion     string           `json:"compiler_version"`
	CompilerSHA256      string           `json:"compiler_sha256"`
	SourceClosureSHA256 string           `json:"source_closure_sha256"`
	SourceUnits         []SourceUnit     `json:"source_units"`
	OutputSetSHA256     string           `json:"output_set_sha256"`
	OutputArtifacts     []OutputArtifact `json:"output_artifacts"`
	VCS                 VCSIdentity      `json:"vcs"`
	BinarySHA256        string           `json:"binary_sha256"`
}

type VerifiedManifest struct {
	Manifest
	FileSHA256 string
}

func Create(inputPath, binaryPath, target, emit string, release bool, provenance Provenance) (Manifest, error) {
	inputSHA, err := fileSHA256(inputPath)
	if err != nil {
		return Manifest{}, fmt.Errorf("hash build input: %w", err)
	}
	binarySHA, err := fileSHA256(binaryPath)
	if err != nil {
		return Manifest{}, fmt.Errorf("hash build output: %w", err)
	}
	compilerSHA, err := fileSHA256(provenance.CompilerPath)
	if err != nil {
		return Manifest{}, fmt.Errorf("hash compiler executable: %w", err)
	}
	artifacts, err := collectOutputArtifacts(binaryPath, target)
	if err != nil {
		return Manifest{}, err
	}
	outputSetSHA, err := OutputSetSHA256(artifacts)
	if err != nil {
		return Manifest{}, err
	}
	manifest := Manifest{
		Schema:              SchemaV2,
		Target:              strings.TrimSpace(target),
		Emit:                strings.TrimSpace(emit),
		ReleaseOptimize:     release,
		InputSHA256:         inputSHA,
		CompilerVersion:     strings.TrimSpace(provenance.CompilerVersion),
		CompilerSHA256:      compilerSHA,
		SourceClosureSHA256: provenance.SourceClosureSHA256,
		SourceUnits:         append([]SourceUnit(nil), provenance.SourceUnits...),
		OutputSetSHA256:     outputSetSHA,
		OutputArtifacts:     artifacts,
		VCS:                 provenance.VCS,
		BinarySHA256:        binarySHA,
	}
	if err := Validate(manifest); err != nil {
		return Manifest{}, err
	}
	return manifest, nil
}

// CreateElectron records a release Electron runtime through the same canonical
// byte format as Surface while retaining a dedicated producer and source
// namespace that the paired evidence path can validate independently.
func CreateElectron(entryPath, executablePath, electronVersion string, provenance Provenance) (Manifest, error) {
	electronVersion = strings.TrimSpace(electronVersion)
	if provenance.CompilerVersion != ElectronProducerVersionV1 || !validElectronVersion(electronVersion) {
		return Manifest{}, errors.New("invalid trusted Electron producer identity")
	}
	provenance.CompilerVersion = ElectronProducerVersionV1 + " electron/" + electronVersion
	manifest, err := Create(entryPath, executablePath, ElectronLinuxX64Target, "exe", true, provenance)
	if err != nil {
		return Manifest{}, err
	}
	if err := ValidateElectron(manifest); err != nil {
		return Manifest{}, err
	}
	return manifest, nil
}

func Validate(manifest Manifest) error {
	if manifest.Schema != SchemaV2 || strings.TrimSpace(manifest.Target) == "" || manifest.Emit != "exe" ||
		strings.TrimSpace(manifest.CompilerVersion) == "" || !validSHA256(manifest.InputSHA256) ||
		!validSHA256(manifest.CompilerSHA256) || !validSHA256(manifest.SourceClosureSHA256) ||
		!validSHA256(manifest.OutputSetSHA256) || !validSHA256(manifest.BinarySHA256) ||
		len(manifest.SourceUnits) == 0 || len(manifest.OutputArtifacts) == 0 {
		return errors.New("invalid Surface 2 build manifest")
	}
	if manifest.VCS.Kind != "none" && (manifest.VCS.Kind != "git" || !validGitCommit(manifest.VCS.Commit)) {
		return errors.New("invalid Surface 2 build manifest VCS identity")
	}
	if manifest.VCS.Kind == "none" && (manifest.VCS.Commit != "" || manifest.VCS.Dirty) {
		return errors.New("invalid non-repository Surface 2 build identity")
	}
	for index, unit := range manifest.SourceUnits {
		if strings.TrimSpace(unit.Module) == "" || !validSHA256(unit.SHA256) ||
			(index > 0 && manifest.SourceUnits[index-1].Module >= unit.Module) {
			return errors.New("invalid Surface 2 build manifest source closure")
		}
	}
	closureSHA, err := SourceClosureSHA256(manifest.SourceUnits)
	if err != nil || closureSHA != manifest.SourceClosureSHA256 {
		return errors.New("invalid Surface 2 build manifest source closure hash")
	}
	appCount := 0
	for index, artifact := range manifest.OutputArtifacts {
		if !validArtifactName(artifact.Role) || !validArtifactFile(artifact.File) ||
			!validSHA256(artifact.SHA256) || artifact.Bytes == 0 ||
			(index > 0 && outputArtifactLessOrEqual(artifact, manifest.OutputArtifacts[index-1])) {
			return errors.New("invalid Surface 2 build manifest output set")
		}
		if artifact.Role == "app" {
			appCount++
			if artifact.SHA256 != manifest.BinarySHA256 {
				return errors.New("Surface 2 build manifest app artifact mismatch")
			}
		}
	}
	outputSetSHA, err := OutputSetSHA256(manifest.OutputArtifacts)
	if err != nil || appCount != 1 || outputSetSHA != manifest.OutputSetSHA256 {
		return errors.New("invalid Surface 2 build manifest output-set hash")
	}
	return nil
}

func ValidateElectron(manifest Manifest) error {
	if err := Validate(manifest); err != nil {
		return err
	}
	const versionPrefix = ElectronProducerVersionV1 + " electron/"
	if manifest.Target != ElectronLinuxX64Target || manifest.Emit != "exe" || !manifest.ReleaseOptimize ||
		!strings.HasPrefix(manifest.CompilerVersion, versionPrefix) || !validElectronVersion(strings.TrimPrefix(manifest.CompilerVersion, versionPrefix)) {
		return errors.New("invalid trusted Electron producer identity")
	}
	entryCount := 0
	for _, unit := range manifest.SourceUnits {
		if !strings.HasPrefix(unit.Module, "electron-app/") || len(unit.Module) <= len("electron-app/") {
			return errors.New("invalid trusted Electron source closure")
		}
		if unit.Module == "electron-app/main.js" {
			entryCount++
		}
	}
	if entryCount != 1 {
		return errors.New("invalid trusted Electron source closure")
	}
	return nil
}

func ValidateSurfaceLinux(manifest Manifest) error {
	if err := Validate(manifest); err != nil {
		return err
	}
	if manifest.Target != SurfaceLinuxX64Target || manifest.Emit != "exe" || !manifest.ReleaseOptimize || strings.HasPrefix(manifest.CompilerVersion, ElectronProducerVersionV1+" ") {
		return errors.New("invalid trusted Surface Linux producer identity")
	}
	return nil
}

func validElectronVersion(value string) bool {
	parts := strings.Split(value, ".")
	if len(parts) != 3 {
		return false
	}
	for _, part := range parts {
		if part == "" || (len(part) > 1 && part[0] == '0') {
			return false
		}
		for _, ch := range part {
			if ch < '0' || ch > '9' {
				return false
			}
		}
	}
	return true
}

func CaptureVCS(inputPath string) (VCSIdentity, error) {
	dir := filepath.Dir(inputPath)
	headRaw, err := exec.Command("git", "-C", dir, "rev-parse", "--verify", "HEAD").Output()
	if err != nil {
		return VCSIdentity{Kind: "none"}, nil
	}
	head := strings.TrimSpace(string(headRaw))
	if !validGitCommit(head) {
		return VCSIdentity{}, errors.New("git HEAD is not an exact lowercase commit id")
	}
	statusRaw, err := exec.Command("git", "-C", dir, "status", "--porcelain=v1", "--untracked-files=normal").Output()
	if err != nil {
		return VCSIdentity{}, fmt.Errorf("read git worktree state: %w", err)
	}
	return VCSIdentity{Kind: "git", Commit: head, Dirty: len(bytes.TrimSpace(statusRaw)) != 0}, nil
}

func SourceClosureSHA256(units []SourceUnit) (string, error) {
	raw, err := json.Marshal(units)
	if err != nil {
		return "", err
	}
	return sha256Bytes(raw), nil
}

func OutputSetSHA256(artifacts []OutputArtifact) (string, error) {
	raw, err := json.Marshal(artifacts)
	if err != nil {
		return "", err
	}
	return sha256Bytes(raw), nil
}

func ReadAndVerify(path, binaryPath string, expectedRelease bool) (VerifiedManifest, error) {
	info, err := os.Lstat(path)
	if err != nil {
		return VerifiedManifest{}, fmt.Errorf("inspect build manifest: %w", err)
	}
	if !info.Mode().IsRegular() || info.Size() < 1 || info.Size() > maxBuildManifestBytes {
		return VerifiedManifest{}, errors.New("build manifest is not a bounded regular file")
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		return VerifiedManifest{}, fmt.Errorf("read build manifest: %w", err)
	}
	if len(raw) > maxBuildManifestBytes {
		return VerifiedManifest{}, errors.New("build manifest is not a bounded regular file")
	}
	var manifest Manifest
	limits := strictjson.DefaultLimits()
	limits.MaxInputBytes = maxBuildManifestBytes
	if err := strictjson.Decode(raw, &manifest, limits); err != nil {
		return VerifiedManifest{}, fmt.Errorf("decode noncanonical build manifest: %w", err)
	}
	if err := Validate(manifest); err != nil {
		return VerifiedManifest{}, err
	}
	canonical, err := Marshal(manifest)
	if err != nil {
		return VerifiedManifest{}, err
	}
	if !bytes.Equal(raw, canonical) {
		return VerifiedManifest{}, errors.New("build manifest is not in canonical compiler-owned form")
	}
	if manifest.ReleaseOptimize != expectedRelease {
		return VerifiedManifest{}, errors.New("build manifest release identity mismatch")
	}
	binarySHA, err := fileSHA256(binaryPath)
	if err != nil {
		return VerifiedManifest{}, fmt.Errorf("hash measured executable: %w", err)
	}
	if binarySHA != manifest.BinarySHA256 {
		return VerifiedManifest{}, errors.New("build manifest binary SHA-256 mismatch")
	}
	if err := verifyOutputArtifacts(binaryPath, manifest.OutputArtifacts); err != nil {
		return VerifiedManifest{}, err
	}
	return VerifiedManifest{Manifest: manifest, FileSHA256: sha256Bytes(raw)}, nil
}

func ReadAndVerifyElectron(path, executablePath string) (VerifiedManifest, error) {
	verified, err := ReadAndVerify(path, executablePath, true)
	if err != nil {
		return VerifiedManifest{}, err
	}
	if err := ValidateElectron(verified.Manifest); err != nil {
		return VerifiedManifest{}, err
	}
	return verified, nil
}

func ReadAndVerifySurfaceLinux(path, executablePath string) (VerifiedManifest, error) {
	verified, err := ReadAndVerify(path, executablePath, true)
	if err != nil {
		return VerifiedManifest{}, err
	}
	if err := ValidateSurfaceLinux(verified.Manifest); err != nil {
		return VerifiedManifest{}, err
	}
	return verified, nil
}

type wasmWebArtifact struct {
	File   string `json:"file"`
	SHA256 string `json:"sha256"`
	Bytes  uint64 `json:"bytes"`
}

type wasmWebGeneration struct {
	Schema       string           `json:"schema"`
	Generation   string           `json:"generation_sha256"`
	App          wasmWebArtifact  `json:"app"`
	Loader       wasmWebArtifact  `json:"loader"`
	TextRuntime  *wasmWebArtifact `json:"text_runtime"`
	SurfacePage  *wasmWebArtifact `json:"surface_page"`
	StateSlots   int              `json:"surface_state_slots"`
	StateSchema  string           `json:"surface_state_schema_sha256"`
	ActionCount  int              `json:"surface_action_count"`
	ActionSchema string           `json:"surface_action_schema_sha256"`
}

func collectOutputArtifacts(binaryPath, target string) ([]OutputArtifact, error) {
	if strings.TrimSpace(target) != "wasm32-web" {
		artifact, err := inspectOutputArtifact("app", filepath.Base(binaryPath), binaryPath)
		if err != nil {
			return nil, err
		}
		return []OutputArtifact{artifact}, nil
	}
	base := strings.TrimSuffix(binaryPath, filepath.Ext(binaryPath))
	generationPath := base + ".wasm-web-generation.json"
	raw, err := os.ReadFile(generationPath)
	if err != nil {
		return nil, fmt.Errorf("read Web output generation manifest: %w", err)
	}
	var generation wasmWebGeneration
	if err := strictjson.Decode(
		raw,
		&generation,
		strictjson.DefaultLimits(),
	); err != nil || generation.Schema != "tetra.wasm-web-generation.v1" {
		return nil, errors.New("invalid compiler-owned Web output generation manifest")
	}
	if generation.App.File != filepath.Base(binaryPath) {
		return nil, errors.New("Web output generation app does not identify the requested binary")
	}
	declared := []struct {
		role     string
		artifact *wasmWebArtifact
	}{{"app", &generation.App}, {"loader", &generation.Loader}, {"surface-page", generation.SurfacePage}, {"text-runtime", generation.TextRuntime}}
	artifacts := make([]OutputArtifact, 0, 5)
	for _, item := range declared {
		if item.artifact == nil {
			continue
		}
		if !validArtifactFile(item.artifact.File) {
			return nil, errors.New("unsafe Web output artifact filename")
		}
		artifact, err := inspectOutputArtifact(item.role, item.artifact.File, filepath.Join(filepath.Dir(binaryPath), item.artifact.File))
		if err != nil {
			return nil, err
		}
		if artifact.SHA256 != item.artifact.SHA256 || artifact.Bytes != item.artifact.Bytes {
			return nil, errors.New("Web output artifact differs from compiler generation manifest")
		}
		artifacts = append(artifacts, artifact)
	}
	manifestArtifact, err := inspectOutputArtifact("generation-manifest", filepath.Base(generationPath), generationPath)
	if err != nil {
		return nil, err
	}
	artifacts = append(artifacts, manifestArtifact)
	sort.Slice(artifacts, func(i, j int) bool {
		if artifacts[i].Role != artifacts[j].Role {
			return artifacts[i].Role < artifacts[j].Role
		}
		return artifacts[i].File < artifacts[j].File
	})
	return artifacts, nil
}

func inspectOutputArtifact(role, file, path string) (OutputArtifact, error) {
	info, err := os.Lstat(path)
	if err != nil || !info.Mode().IsRegular() || info.Mode()&os.ModeSymlink != 0 || info.Size() <= 0 {
		return OutputArtifact{}, fmt.Errorf("output artifact %s is not a non-empty regular file", path)
	}
	sha, err := fileSHA256(path)
	if err != nil {
		return OutputArtifact{}, err
	}
	return OutputArtifact{Role: role, File: file, SHA256: sha, Bytes: uint64(info.Size())}, nil
}

func verifyOutputArtifacts(binaryPath string, artifacts []OutputArtifact) error {
	dir := filepath.Dir(binaryPath)
	for _, expected := range artifacts {
		actual, err := inspectOutputArtifact(expected.Role, expected.File, filepath.Join(dir, expected.File))
		if err != nil {
			return err
		}
		if actual != expected {
			return errors.New("Surface 2 build output artifact identity mismatch")
		}
	}
	return nil
}

func validArtifactName(value string) bool {
	if value == "" {
		return false
	}
	for _, r := range value {
		if (r < 'a' || r > 'z') && r != '-' {
			return false
		}
	}
	return true
}

func validArtifactFile(value string) bool {
	return value != "" && filepath.Base(value) == value && value != "." && value != ".."
}

func outputArtifactLessOrEqual(current, previous OutputArtifact) bool {
	return current.Role < previous.Role || (current.Role == previous.Role && current.File <= previous.File)
}

func Marshal(manifest Manifest) ([]byte, error) {
	if err := Validate(manifest); err != nil {
		return nil, err
	}
	raw, err := json.MarshalIndent(manifest, "", "  ")
	if err != nil {
		return nil, err
	}
	return append(raw, '\n'), nil
}

func fileSHA256(path string) (string, error) {
	clean := filepath.Clean(path)
	raw, err := os.ReadFile(clean)
	if err != nil {
		return "", err
	}
	return sha256Bytes(raw), nil
}

func sha256Bytes(raw []byte) string {
	sum := sha256.Sum256(raw)
	return hex.EncodeToString(sum[:])
}

func validSHA256(value string) bool {
	if len(value) != 64 {
		return false
	}
	_, err := hex.DecodeString(value)
	return err == nil && value == strings.ToLower(value)
}

func validGitCommit(value string) bool {
	if len(value) != 40 {
		return false
	}
	for _, r := range value {
		if (r < '0' || r > '9') && (r < 'a' || r > 'f') {
			return false
		}
	}
	return true
}
