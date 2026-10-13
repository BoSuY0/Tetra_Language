// Command validate-standalone-static-host-v2 binds a pinned, offline host
// compiler build to the separately audited Standalone Static V2 source set.
// It is invoked only by the repository-local bootstrap wrapper. The command
// never accepts a source override, a provider object, or an output directory.
package main

import (
	"bytes"
	"crypto/sha256"
	"debug/buildinfo"
	"encoding/hex"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"runtime/debug"
	"sort"
	"strings"
	"syscall"

	// The standalone-static provider replay decodes x86-64 instructions.
	_ "tetra_language/compiler/internal/backend/x64decode/xarchdecoder"
	"tetra_language/compiler/runtimeobjecttrustgen"
	"tetra_language/internal/strictjson"
)

const (
	generatedGoV2 = "compiler/internal/runtimeobjecttrust/generated_linux_x64_standalone_static_v2.go"
	inventoryV2   = "docs/contracts/runtime/runtime-object-trust-manifest.standalone-static.v2.json"
	toolchainRel  = "toolchain/golang.org/toolchain@v0.0.1-go1.26.3.linux-amd64/bin/go"
	toolchainSHA  = "d68b7abbc40d0844f673f6cf06ae3cded225c50437c6454fa37ef178d079fe65"
	goVersionV2   = "go1.26.3-X:nodwarf5"
)

type sourceInputV2 struct {
	Path   string `json:"path"`
	Class  string `json:"class"`
	Kind   uint16 `json:"kind"`
	Bytes  uint64 `json:"bytes"`
	SHA256 string `json:"sha256"`
}

type inventoryRootV2 struct {
	Schema string          `json:"schema"`
	Target string          `json:"target"`
	Inputs []sourceInputV2 `json:"inputs"`
}

type moduleIdentityV2 struct {
	Path    string            `json:"Path"`
	Version string            `json:"Version"`
	Main    bool              `json:"Main"`
	Replace *moduleIdentityV2 `json:"Replace"`
}

type packageIdentityV2 struct {
	ImportPath   string            `json:"ImportPath"`
	Name         string            `json:"Name"`
	Standard     bool              `json:"Standard"`
	Incomplete   bool              `json:"Incomplete"`
	Error        json.RawMessage   `json:"Error"`
	DepsErrors   []json.RawMessage `json:"DepsErrors"`
	Module       *moduleIdentityV2 `json:"Module"`
	GoFiles      []string          `json:"GoFiles"`
	CgoFiles     []string          `json:"CgoFiles"`
	SFiles       []string          `json:"SFiles"`
	CFiles       []string          `json:"CFiles"`
	CXXFiles     []string          `json:"CXXFiles"`
	MFiles       []string          `json:"MFiles"`
	HFiles       []string          `json:"HFiles"`
	FFiles       []string          `json:"FFiles"`
	SwigFiles    []string          `json:"SwigFiles"`
	SwigCXXFiles []string          `json:"SwigCXXFiles"`
	SysoFiles    []string          `json:"SysoFiles"`
	EmbedFiles   []string          `json:"EmbedFiles"`
	Imports      []string          `json:"Imports"`
	Deps         []string          `json:"Deps"`
}

type hostReceiptV2 struct {
	Schema            string                 `json:"schema"`
	PublicationState  string                 `json:"publication_state"`
	GoVersion         string                 `json:"go_version"`
	ToolchainSHA256   string                 `json:"toolchain_binary_sha256"`
	GeneratedGoSHA256 string                 `json:"generated_go_sha256"`
	InventorySHA256   string                 `json:"inventory_sha256"`
	SourceGraphSHA256 string                 `json:"source_graph_sha256"`
	BinarySHA256      string                 `json:"binary_sha256"`
	BinaryBytes       int64                  `json:"binary_bytes"`
	BuildSettings     map[string]string      `json:"build_settings"`
	BuildArguments    []string               `json:"build_arguments"`
	BuildEnvironment  map[string]string      `json:"build_environment"`
	ModuleVersions    map[string]string      `json:"module_versions"`
	Outputs           []string               `json:"outputs,omitempty"`
	ObservedOutputs   []observedHostOutputV2 `json:"observed_outputs,omitempty"`
	LinkSucceeded     []string               `json:"link_syscall_succeeded,omitempty"`
	Failure           string                 `json:"failure,omitempty"`
	Recovery          string                 `json:"recovery,omitempty"`
	Nonclaims         []string               `json:"nonclaims"`
}

type observedHostOutputV2 struct {
	Name     string `json:"name"`
	State    string `json:"state"`
	Identity string `json:"identity,omitempty"`
	Mode     uint32 `json:"mode,omitempty"`
	Bytes    int64  `json:"bytes,omitempty"`
	SHA256   string `json:"sha256,omitempty"`
	Detail   string `json:"detail,omitempty"`
}

type hostConfigV2 struct {
	root, task, goBinary, overlay string
	wantGo, wantInventory         [32]byte
}

func main() {
	if err := runHostV2(os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, "standalone static host V2:", err)
		os.Exit(1)
	}
}

func runHostV2(args []string) error {
	flags := flag.NewFlagSet("validate-standalone-static-host-v2", flag.ContinueOnError)
	flags.SetOutput(io.Discard)
	rootFlag := flags.String("root", "", "exact repository root")
	taskFlag := flags.String("task", "", "task-local cache root")
	goFlag := flags.String("go", "", "pinned Go binary")
	overlayFlag := flags.String("overlay", "", "inert generator overlay")
	goSHAFlag := flags.String("want-go", "", "reviewed generated Go SHA256")
	jsonSHAFlag := flags.String("want-inventory", "", "reviewed inventory SHA256")
	if err := flags.Parse(args); err != nil || flags.NArg() != 0 {
		return errors.New("exact root, task, go, overlay, and two reviewed hashes are required")
	}
	goSHA, err := parseSHA256V2(*goSHAFlag)
	if err != nil {
		return fmt.Errorf("reviewed Go pin: %w", err)
	}
	jsonSHA, err := parseSHA256V2(*jsonSHAFlag)
	if err != nil {
		return fmt.Errorf("reviewed inventory pin: %w", err)
	}
	config := hostConfigV2{*rootFlag, *taskFlag, *goFlag, *overlayFlag, goSHA, jsonSHA}
	if err := config.validate(); err != nil {
		return err
	}
	return buildAndPublishHostV2(config)
}

func parseSHA256V2(value string) ([32]byte, error) {
	var out [32]byte
	if len(value) != 64 || strings.Trim(value, "0") == "" {
		return out, errors.New("expected a nonzero 64-digit SHA256")
	}
	raw, err := hex.DecodeString(value)
	if err != nil {
		return out, err
	}
	copy(out[:], raw)
	return out, nil
}

func (config hostConfigV2) validate() error {
	if config.root == "" || config.task == "" || config.goBinary == "" || config.overlay == "" {
		return errors.New("host paths are incomplete")
	}
	root, err := filepath.EvalSymlinks(config.root)
	if err != nil || root != config.root || !filepath.IsAbs(root) {
		return errors.New("repository root must be a real absolute path")
	}
	wd, err := os.Getwd()
	if err != nil || wd != root {
		return errors.New("host command must run from the repository root")
	}
	if filepath.Dir(config.task) != filepath.Join(root, ".cache") ||
		!strings.HasPrefix(filepath.Base(config.task), "rtm-standalone-host-v2.") {
		return errors.New("host task must be an exact repository-local cache child")
	}
	for _, directory := range []string{filepath.Join(root, ".cache"), config.task} {
		info, err := os.Lstat(directory)
		if err != nil || !info.IsDir() || info.Mode()&os.ModeSymlink != 0 {
			return fmt.Errorf("host cache path is not a real directory: %s", directory)
		}
	}
	if config.goBinary != filepath.Join(config.task, toolchainRel) ||
		config.overlay != filepath.Join(config.task, "source-view", "overlay.json") {
		return errors.New("host Go or overlay path is not the task-owned path")
	}
	if err := requireSHAFileV2(config.goBinary, mustParseSHA256V2(toolchainSHA)); err != nil {
		return fmt.Errorf("pinned Go binary: %w", err)
	}
	return nil
}

func mustParseSHA256V2(value string) [32]byte {
	valueBytes, _ := hex.DecodeString(value)
	var out [32]byte
	copy(out[:], valueBytes)
	return out
}

func readSHAFileV2(path string) ([32]byte, int64, error) {
	var zero [32]byte
	info, err := os.Lstat(path)
	if err != nil {
		return zero, 0, err
	}
	if !info.Mode().IsRegular() {
		return zero, 0, fmt.Errorf("%s is not a regular file", path)
	}
	file, err := os.Open(path)
	if err != nil {
		return zero, 0, err
	}
	defer file.Close()
	hash := sha256.New()
	count, err := io.Copy(hash, file)
	if err != nil || count != info.Size() {
		return zero, 0, fmt.Errorf("read changed %s: %v", path, err)
	}
	copy(zero[:], hash.Sum(nil))
	return zero, count, nil
}

func requireSHAFileV2(path string, want [32]byte) error {
	got, _, err := readSHAFileV2(path)
	if err != nil {
		return err
	}
	if got != want {
		return fmt.Errorf("SHA256 changed: %s", path)
	}
	return nil
}

func readPinnedPairV2(config hostConfigV2) ([]byte, []byte, error) {
	goPath, err := safeRepositoryPathV2(config.root, "repo/"+generatedGoV2)
	if err != nil {
		return nil, nil, err
	}
	jsonPath, err := safeRepositoryPathV2(config.root, "repo/"+inventoryV2)
	if err != nil {
		return nil, nil, err
	}
	for _, item := range []struct {
		path string
		want [32]byte
	}{{goPath, config.wantGo}, {jsonPath, config.wantInventory}} {
		if err := requireSHAFileV2(item.path, item.want); err != nil {
			return nil, nil, fmt.Errorf("reviewed pair: %w", err)
		}
	}
	goBytes, err := os.ReadFile(goPath)
	if err != nil {
		return nil, nil, err
	}
	jsonBytes, err := os.ReadFile(jsonPath)
	if err != nil {
		return nil, nil, err
	}
	if sha256.Sum256(goBytes) != config.wantGo || sha256.Sum256(jsonBytes) != config.wantInventory {
		return nil, nil, errors.New("reviewed pair changed during read")
	}
	return goBytes, jsonBytes, nil
}

func decodeInventoryV2(raw []byte) (inventoryRootV2, error) {
	var document inventoryDocumentV4
	if err := strictjson.Decode(raw, &document, strictjson.DefaultLimits()); err != nil {
		return document.inventoryRootV2, err
	}
	inventory := document.inventoryRootV2
	if inventory.Schema != "tetra.runtime-object-trust-manifest.standalone-static.v2" ||
		inventory.Target != "linux-x64" || len(inventory.Inputs) < 100 || len(inventory.Inputs) > 8192 {
		return inventory, errors.New("V2 inventory identity or extent is invalid")
	}
	seen := make(map[string]bool, len(inventory.Inputs))
	hasCLI, hasValidator, hasGeneratedView := false, false, false
	for _, record := range inventory.Inputs {
		if record.Path == "" || seen[record.Path] {
			return inventory, errors.New("V2 inventory has missing or duplicate source identity")
		}
		seen[record.Path] = true
		if _, err := parseRecordSHA256V2(record); err != nil {
			return inventory, err
		}
		hasCLI = hasCLI || record.Path == "repo/cli/cmd/tetra/tetra_core.go"
		hasValidator = hasValidator ||
			record.Path == "repo/compiler/cmd/validate-standalone-static-host-v2/main.go"
		hasGeneratedView = hasGeneratedView || record.Path == "source-view/repo/"+generatedGoV2
	}
	if !hasCLI || !hasValidator || !hasGeneratedView {
		return inventory, errors.New("V2 CLI, validator, or inert source-view closure is absent")
	}
	return inventory, nil
}

func parseRecordSHA256V2(record sourceInputV2) ([32]byte, error) {
	var out [32]byte
	if !strings.HasPrefix(record.SHA256, "sha256:") || len(record.SHA256) != 71 {
		return out, fmt.Errorf("malformed source digest %q", record.Path)
	}
	value, err := hex.DecodeString(strings.TrimPrefix(record.SHA256, "sha256:"))
	if err != nil {
		return out, err
	}
	copy(out[:], value)
	return out, nil
}

func safeRepositoryPathV2(root, identity string) (string, error) {
	if !strings.HasPrefix(identity, "repo/") {
		return "", errors.New("source is not repository-owned")
	}
	relative := strings.TrimPrefix(identity, "repo/")
	if relative == "" || filepath.IsAbs(relative) || strings.Contains(relative, "\\") ||
		filepath.Clean(relative) != relative || relative == ".." ||
		strings.HasPrefix(relative, "../") {
		return "", fmt.Errorf("source path escapes repository: %q", identity)
	}
	path := root
	for _, part := range strings.Split(relative, "/") {
		if part == "" || part == "." || part == ".." {
			return "", fmt.Errorf("invalid source component: %q", identity)
		}
		path = filepath.Join(path, part)
		info, err := os.Lstat(path)
		if err != nil {
			if errors.Is(err, fs.ErrNotExist) {
				continue
			}
			return "", err
		}
		if info.Mode()&os.ModeSymlink != 0 {
			return "", fmt.Errorf("source path contains symlink: %q", identity)
		}
	}
	return filepath.Join(root, relative), nil
}

func verifyRepositoryInputsV2(root string, inputs []sourceInputV2) error {
	for _, record := range inputs {
		if record.Class != "Repository" {
			continue
		}
		path, err := safeRepositoryPathV2(root, record.Path)
		if err != nil {
			return err
		}
		want, err := parseRecordSHA256V2(record)
		if err != nil {
			return err
		}
		if record.Kind == 5 && record.Bytes == 0 && want == ([32]byte{}) {
			if _, err := os.Lstat(path); !errors.Is(err, fs.ErrNotExist) {
				return fmt.Errorf("optional source unexpectedly exists: %s", record.Path)
			}
			continue
		}
		got, count, err := readSourceSHAFileV3(record, path)
		if err != nil || got != want || uint64(count) != record.Bytes {
			return fmt.Errorf("repository source changed: %s: %v", record.Path, err)
		}
	}
	return nil
}

func verifyRenderedPairV2(
	config hostConfigV2,
	goBytes, jsonBytes []byte,
) (runtimeobjecttrustgen.StandaloneStaticBundleV2, error) {
	bundle, err := runtimeobjecttrustgen.BuildStandaloneStaticBundleV2(config.root)
	if err != nil {
		return bundle, err
	}
	if err := runtimeobjecttrustgen.VerifyStandaloneStaticModuleCacheV2(
		config.root,
		bundle.Closure,
	); err != nil {
		return bundle, err
	}
	renderedGo, err := runtimeobjecttrustgen.RenderLinuxStandaloneStaticGoV2(bundle)
	if err != nil || !bytes.Equal(renderedGo, goBytes) {
		return bundle, fmt.Errorf("live V2 Go differs from canonical source re-emission: %v", err)
	}
	renderedJSON, err := runtimeobjecttrustgen.RenderStandaloneStaticInventoryV2(bundle)
	if err != nil || !bytes.Equal(renderedJSON, jsonBytes) {
		return bundle, fmt.Errorf("live V2 inventory differs from canonical source re-emission: %v", err)
	}
	return bundle, nil
}

func fixedGoEnvV2(task, work string) []string {
	return []string{
		"PATH=/usr/bin:/bin",
		"GOWORK=" + work,
		"GOCACHE=" + filepath.Join(task, "gocache"),
		"GOTMPDIR=" + filepath.Join(task, "gotmp"),
		"TMPDIR=" + filepath.Join(task, "tmp"),
		"GOMODCACHE=" + filepath.Join(task, "gomodcache"),
		"GOPATH=" + filepath.Join(task, "gopath"),
		"GOENV=off", "GOTOOLCHAIN=local", "GOEXPERIMENT=nodwarf5",
		"GOTELEMETRY=off", "GOFLAGS=-p=1", "GO111MODULE=on",
		"GOOS=linux", "GOARCH=amd64", "GOAMD64=v1", "CGO_ENABLED=0",
		"GOSUMDB=off", "GOPROXY=off",
	}
}

func goListCLIPlanV2(
	config hostConfigV2,
	directory, workspace string,
	overlay bool,
) ([]packageIdentityV2, error) {
	args := []string{"list", "-mod=readonly", "-deps", "-json", "-buildvcs=false"}
	if overlay {
		args = append(args, "-overlay="+config.overlay)
	}
	args = append(args, "./cli/cmd/tetra")
	command := exec.Command(config.goBinary, args...)
	command.Dir = directory
	command.Env = fixedGoEnvV2(config.task, workspace)
	output, err := command.Output()
	if err != nil {
		var exit *exec.ExitError
		if errors.As(err, &exit) {
			return nil, fmt.Errorf("CLI graph: %s", strings.TrimSpace(string(exit.Stderr)))
		}
		return nil, err
	}
	return decodeCLIPlanV2(output)
}

func decodeCLIPlanV2(raw []byte) ([]packageIdentityV2, error) {
	packages, err := decodeCLIPlanDocumentsV4(raw)
	if err != nil {
		return nil, err
	}
	seen := make(map[string]bool)
	for _, pkg := range packages {
		if pkg.ImportPath == "" || seen[pkg.ImportPath] || pkg.Incomplete ||
			pkg.Error != nil || len(pkg.DepsErrors) != 0 {
			return nil, errors.New("CLI graph is incomplete or duplicated")
		}
		seen[pkg.ImportPath] = true
	}
	if len(packages) == 0 || len(packages) > 4096 || !seen["tetra_language/cli/cmd/tetra"] {
		return nil, errors.New("CLI graph has no exact entry package")
	}
	sort.Slice(
		packages,
		func(i, j int) bool { return packages[i].ImportPath < packages[j].ImportPath },
	)
	return packages, nil
}

func requireSameCLIPlanV2(left, right []packageIdentityV2) error {
	if !reflect.DeepEqual(left, right) {
		return errors.New("overlaid, real, or snapshotted CLI graph differs")
	}
	return nil
}

func copySourceSnapshotV2(
	root, task string,
	inputs []sourceInputV2,
	goBytes []byte,
) (string, error) {
	snapshot := filepath.Join(task, "source-snapshot")
	if err := os.Mkdir(snapshot, 0o700); err != nil {
		return "", err
	}
	for _, record := range inputs {
		if record.Class != "Repository" {
			continue
		}
		path, err := safeRepositoryPathV2(root, record.Path)
		if err != nil {
			return "", err
		}
		want, err := parseRecordSHA256V2(record)
		if err != nil {
			return "", err
		}
		if record.Kind == 5 && record.Bytes == 0 && want == ([32]byte{}) {
			continue
		}
		relative := strings.TrimPrefix(record.Path, "repo/")
		to := filepath.Join(snapshot, relative)
		if err := os.MkdirAll(filepath.Dir(to), 0o700); err != nil {
			return "", err
		}
		data, err := os.ReadFile(path)
		if err != nil || uint64(len(data)) != record.Bytes || sha256.Sum256(data) != want {
			return "", fmt.Errorf("source changed while snapshotting %s: %v", relative, err)
		}
		if err := os.WriteFile(to, data, 0o600); err != nil {
			return "", err
		}
	}
	generated := filepath.Join(snapshot, generatedGoV2)
	if err := os.MkdirAll(filepath.Dir(generated), 0o700); err != nil {
		return "", err
	}
	if err := os.WriteFile(generated, goBytes, 0o600); err != nil {
		return "", err
	}
	return snapshot, nil
}

func verifySnapshotV2(snapshot string, inputs []sourceInputV2, wantGo [32]byte) error {
	if err := verifyRepositoryInputsV2(snapshot, inputs); err != nil {
		return err
	}
	return requireSHAFileV2(filepath.Join(snapshot, generatedGoV2), wantGo)
}

func buildCLIFromSnapshotV2(config hostConfigV2, snapshot string) (string, error) {
	stage := filepath.Join(config.task, "staged-cli")
	if err := os.Mkdir(stage, 0o700); err != nil {
		return "", err
	}
	output := filepath.Join(stage, "tetra")
	args := []string{"build", "-mod=readonly", "-buildvcs=false", "-o", output, "./cli/cmd/tetra"}
	command := exec.Command(config.goBinary, args...)
	command.Dir = snapshot
	command.Env = fixedGoEnvV2(config.task, filepath.Join(snapshot, "go.work"))
	if data, err := command.CombinedOutput(); err != nil {
		return "", fmt.Errorf("pinned CLI build failed: %v: %s", err, strings.TrimSpace(string(data)))
	}
	return output, nil
}

func requireBuildInfoV2(binary string) (map[string]string, map[string]string, error) {
	info, err := buildinfo.ReadFile(binary)
	if err != nil {
		return nil, nil, err
	}
	return verifyBuildInfoObjectV2(info)
}

func verifyBuildInfoObjectV2(info *debug.BuildInfo) (map[string]string, map[string]string, error) {
	if info == nil {
		return nil, nil, errors.New("CLI build info is absent")
	}
	if info.GoVersion != goVersionV2 || info.Path != "tetra_language/cli/cmd/tetra" ||
		info.Main.Path != "tetra_language/cli" {
		return nil, nil, errors.New("CLI Go version or main package identity differs")
	}
	settings := make(map[string]string, len(info.Settings))
	for _, setting := range info.Settings {
		if _, exists := settings[setting.Key]; exists {
			return nil, nil, errors.New("CLI build setting is duplicated")
		}
		settings[setting.Key] = setting.Value
	}
	for key, value := range map[string]string{
		"GOOS": "linux", "GOARCH": "amd64", "GOAMD64": "v1",
		"GOEXPERIMENT": "nodwarf5", "CGO_ENABLED": "0",
		"-buildmode": "exe", "-compiler": "gc",
	} {
		if settings[key] != value {
			return nil, nil, fmt.Errorf("CLI build setting %s differs", key)
		}
	}
	for key := range settings {
		if strings.HasPrefix(key, "vcs.") || key == "vcs" {
			return nil, nil, errors.New("CLI build retained an unbound VCS setting")
		}
	}
	modules := make(map[string]string)
	for _, dep := range info.Deps {
		if dep == nil || dep.Path == "" || dep.Replace != nil {
			return nil, nil, errors.New("CLI build has an unbound dependency replacement")
		}
		if _, exists := modules[dep.Path]; exists {
			return nil, nil, errors.New("CLI build dependency is duplicated")
		}
		modules[dep.Path] = dep.Version
	}
	if modules["golang.org/x/arch"] != "v0.31.0" {
		return nil, nil, errors.New("CLI decoder dependency differs")
	}
	return settings, modules, nil
}

func requireBuildModulesMatchCLIPlanV2(
	packages []packageIdentityV2,
	modules map[string]string,
) error {
	want := make(map[string]string)
	add := func(path, version string) error {
		if prior, exists := want[path]; exists && prior != version {
			return fmt.Errorf("CLI graph has conflicting module versions: %s", path)
		}
		want[path] = version
		return nil
	}
	for _, pkg := range packages {
		if pkg.Module == nil || pkg.Module.Path == "" {
			continue
		}
		module := pkg.Module
		if module.Replace != nil {
			expected := map[string]string{
				"tetra_language/compiler": "../compiler",
				"tetra_language/tools":    "../tools",
			}[module.Path]
			if expected == "" {
				return fmt.Errorf("CLI graph has unexpected replacement: %s", module.Path)
			}
			if module.Replace.Version != "" || module.Replace.Path != expected {
				return fmt.Errorf("CLI graph has noncanonical local replacement: %s", module.Path)
			}
		}
		if module.Main {
			if module.Path != "tetra_language" && module.Path != "tetra_language/compiler" &&
				module.Path != "tetra_language/cli" && module.Path != "tetra_language/tools" {
				return fmt.Errorf("CLI graph has unexpected workspace module: %s", module.Path)
			}
			if module.Path == "tetra_language/cli" {
				continue
			}
			if err := add(module.Path, "(devel)"); err != nil {
				return err
			}
			continue
		}
		if module.Replace != nil {
			if err := add(module.Path, "(devel)"); err != nil {
				return err
			}
		} else {
			if err := add(module.Path, module.Version); err != nil {
				return err
			}
		}
	}
	if !reflect.DeepEqual(want, modules) {
		return errors.New("CLI binary module set differs from the checked graph")
	}
	return nil
}

func writeHostReceiptV2(path string, receipt hostReceiptV2) error {
	raw, err := json.MarshalIndent(receipt, "", "  ")
	if err != nil {
		return err
	}
	raw = append(raw, '\n')
	return writeAtomicFileV2(path, raw, 0o600)
}

func writeAtomicFileV2(path string, data []byte, mode fs.FileMode) error {
	parent := filepath.Dir(path)
	file, err := os.CreateTemp(parent, ".standalone-static-host-v2-*")
	if err != nil {
		return err
	}
	temporary := file.Name()
	defer os.Remove(temporary)
	if err := file.Chmod(mode); err != nil {
		file.Close()
		return err
	}
	if _, err := file.Write(data); err != nil {
		file.Close()
		return err
	}
	if err := file.Sync(); err != nil {
		file.Close()
		return err
	}
	if err := file.Close(); err != nil {
		return err
	}
	return os.Rename(temporary, path)
}

func buildAndPublishHostV2(config hostConfigV2) error {
	goBytes, jsonBytes, err := readPinnedPairV2(config)
	if err != nil {
		return err
	}
	inventory, err := decodeInventoryV2(jsonBytes)
	if err != nil {
		return err
	}
	if err := verifyRepositoryInputsV2(config.root, inventory.Inputs); err != nil {
		return err
	}
	if _, err := verifyRenderedPairV2(config, goBytes, jsonBytes); err != nil {
		return err
	}
	liveOverlay, err := goListCLIPlanV2(config, config.root,
		filepath.Join(config.task, "workspace", "go.work"), true)
	if err != nil {
		return err
	}
	liveReal, err := goListCLIPlanV2(config, config.root,
		filepath.Join(config.task, "workspace", "go.work"), false)
	if err != nil {
		return err
	}
	if err := requireSameCLIPlanV2(liveOverlay, liveReal); err != nil {
		return err
	}
	snapshot, err := copySourceSnapshotV2(config.root, config.task, inventory.Inputs, goBytes)
	if err != nil {
		return err
	}
	if err := verifySnapshotV2(snapshot, inventory.Inputs, config.wantGo); err != nil {
		return err
	}
	snapshotPlan, err := goListCLIPlanV2(config, snapshot, filepath.Join(snapshot, "go.work"), false)
	if err != nil {
		return err
	}
	if err := requireSameCLIPlanV2(liveReal, snapshotPlan); err != nil {
		return err
	}
	binary, err := buildCLIFromSnapshotV2(config, snapshot)
	if err != nil {
		return err
	}
	settings, modules, err := requireBuildInfoV2(binary)
	if err != nil {
		return err
	}
	if err := requireBuildModulesMatchCLIPlanV2(liveReal, modules); err != nil {
		return err
	}
	if err := verifySnapshotV2(snapshot, inventory.Inputs, config.wantGo); err != nil {
		return err
	}
	if err := verifyRepositoryInputsV2(config.root, inventory.Inputs); err != nil {
		return err
	}
	if _, _, err := readPinnedPairV2(config); err != nil {
		return err
	}
	binarySHA, binaryBytes, err := readSHAFileV2(binary)
	if err != nil {
		return err
	}
	graphBytes, err := json.Marshal(liveReal)
	if err != nil {
		return err
	}
	graphSHA := sha256.Sum256(graphBytes)
	receipt := hostReceiptV2{
		Schema:            "tetra.runtime-object.standalone-static.host-build.v2",
		PublicationState:  "candidate",
		GoVersion:         goVersionV2,
		ToolchainSHA256:   toolchainSHA,
		GeneratedGoSHA256: hex.EncodeToString(config.wantGo[:]),
		InventorySHA256:   hex.EncodeToString(config.wantInventory[:]),
		SourceGraphSHA256: hex.EncodeToString(graphSHA[:]),
		BinarySHA256:      hex.EncodeToString(binarySHA[:]),
		BinaryBytes:       binaryBytes,
		BuildSettings:     settings,
		ModuleVersions:    modules,
		BuildArguments: []string{
			"build",
			"-mod=readonly",
			"-buildvcs=false",
			"-o",
			"<task>/staged-cli/tetra",
			"./cli/cmd/tetra",
		},
		BuildEnvironment: map[string]string{
			"GOOS": "linux", "GOARCH": "amd64", "GOAMD64": "v1", "CGO_ENABLED": "0",
			"GOEXPERIMENT": "nodwarf5", "GOFLAGS": "-p=1", "GOPROXY": "off",
		},
		Nonclaims: []string{
			"No external signing",
			"No support for arbitrary direct go build",
			"No replacement of existing tetra/t without authenticated prior receipt",
			"No crash-atomic two-file publication",
			"Observed identities do not grant destination ownership or automatic recovery authority",
		},
	}
	return publishAndRecordHostV2(config.root, config.task, binary, binarySHA, receipt, nil)
}

// publishAndRecordHostV2 records an uncertain attempt before the first link.
// It reports success only after both destinations have been read back.
func publishAndRecordHostV2(
	root, task, binary string, want [32]byte, receipt hostReceiptV2, afterFirst func() error,
) error {
	path := filepath.Join(task, "host-build-receipt.json")
	receipt.PublicationState = "candidate"
	receipt.Outputs = nil
	if err := writeHostReceiptV2(path, receipt); err != nil {
		return err
	}
	receipt.PublicationState = "incomplete"
	receipt.Recovery = "Publication may be in progress. Inspect tetra and t before any recovery or " +
		"retry."
	if err := writeHostReceiptV2(path, receipt); err != nil {
		return err
	}
	var progress publicationProgressV2
	if err := publishManagedPairTrackedV2(
		root,
		task,
		binary,
		want,
		nil,
		afterFirst,
		&progress,
	); err != nil {
		return recordHostPublicationFailureV2(root, path, receipt, progress, err)
	}
	observed := observeHostOutputsV2(root)
	wantHex := hex.EncodeToString(want[:])
	for _, output := range observed {
		if output.State != "regular" || output.SHA256 != wantHex {
			return recordHostPublicationFailureV2(root, path, receipt, progress,
				fmt.Errorf("published output changed before receipt: %s", output.Name))
		}
	}
	receipt.PublicationState = "published"
	receipt.Outputs = []string{"tetra", "t"}
	receipt.ObservedOutputs = observed
	receipt.LinkSucceeded = progress.linkNamesV2()
	receipt.Recovery = ""
	if err := writeHostReceiptV2(path, receipt); err != nil {
		return recordHostPublicationFailureV2(root, path, receipt, progress,
			fmt.Errorf("published receipt write failed: %w", err))
	}
	return nil
}

type publicationProgressV2 struct {
	firstLinked  bool
	secondLinked bool
}

func (progress publicationProgressV2) linkNamesV2() []string {
	var names []string
	if progress.firstLinked {
		names = append(names, "tetra")
	}
	if progress.secondLinked {
		names = append(names, "t")
	}
	return names
}

func observeHostOutputV2(root, name string) observedHostOutputV2 {
	path := filepath.Join(root, name)
	observed := observedHostOutputV2{Name: name}
	info, err := os.Lstat(path)
	if errors.Is(err, fs.ErrNotExist) {
		observed.State = "absent"
		return observed
	}
	if err != nil {
		observed.State, observed.Detail = "unknown", err.Error()
		return observed
	}
	stat, ok := info.Sys().(*syscall.Stat_t)
	if !ok {
		observed.State, observed.Detail = "unknown", "destination has no Linux file identity"
		return observed
	}
	observed.Identity = fmt.Sprintf("%016x:%016x", uint64(stat.Dev), stat.Ino)
	observed.Mode = uint32(info.Mode())
	if info.Mode().IsRegular() {
		fd, err := syscall.Open(path, syscall.O_RDONLY|syscall.O_CLOEXEC|syscall.O_NOFOLLOW, 0)
		if err != nil {
			observed.State, observed.Detail = "unknown", err.Error()
			return observed
		}
		file := os.NewFile(uintptr(fd), path)
		defer file.Close()
		opened, err := file.Stat()
		if err != nil || !os.SameFile(info, opened) {
			observed.State, observed.Detail = "unknown", "destination identity changed before read"
			return observed
		}
		hash := sha256.New()
		count, err := io.Copy(hash, file)
		if err != nil {
			observed.State, observed.Detail = "unknown", err.Error()
			return observed
		}
		after, err := os.Lstat(path)
		if err != nil || !after.Mode().IsRegular() || !os.SameFile(info, after) ||
			after.Size() != count || !after.ModTime().Equal(info.ModTime()) {
			observed.State, observed.Detail = "unknown", "destination changed during read"
			return observed
		}
		observed.State, observed.Bytes = "regular", count
		observed.SHA256 = hex.EncodeToString(hash.Sum(nil))
		return observed
	}
	if info.Mode()&os.ModeSymlink != 0 {
		link, err := os.Readlink(path)
		if err != nil {
			observed.State, observed.Detail = "unknown", err.Error()
			return observed
		}
		after, err := os.Lstat(path)
		if err != nil || !os.SameFile(info, after) {
			observed.State, observed.Detail = "unknown", "destination symlink changed during read"
			return observed
		}
		observed.State, observed.Bytes = "symlink", int64(len(link))
		hash := sha256.Sum256([]byte(link))
		observed.SHA256 = hex.EncodeToString(hash[:])
		return observed
	}
	observed.State = "other"
	return observed
}

func observeHostOutputsV2(root string) []observedHostOutputV2 {
	return []observedHostOutputV2{
		observeHostOutputV2(root, "tetra"),
		observeHostOutputV2(root, "t"),
	}
}

func recordHostPublicationFailureV2(
	root, receiptPath string, receipt hostReceiptV2, progress publicationProgressV2, cause error,
) error {
	receipt.ObservedOutputs = observeHostOutputsV2(root)
	receipt.LinkSucceeded = progress.linkNamesV2()
	receipt.Outputs = nil
	receipt.Failure = cause.Error()
	receipt.PublicationState = "candidate"
	for _, output := range receipt.ObservedOutputs {
		if output.State != "absent" {
			receipt.PublicationState = "incomplete"
		}
	}
	if progress.firstLinked || progress.secondLinked {
		receipt.PublicationState = "incomplete"
	}
	if receipt.PublicationState == "incomplete" {
		receipt.Recovery = "Inspect both recorded destination identities and bytes. Do not rerun, " +
			"delete, or rename either destination automatically."
	} else {
		receipt.Recovery = "No destination was observed. Repair the failure and recheck both names " +
			"before retry."
	}
	if err := writeHostReceiptV2(receiptPath, receipt); err != nil {
		return fmt.Errorf("%w; recovery receipt write failed: %v", cause, err)
	}
	return cause
}

type managedTargetV2 struct {
	path      string
	published fs.FileInfo
}

func requireAbsentManagedTargetV2(path string) error {
	if _, err := os.Lstat(path); errors.Is(err, fs.ErrNotExist) {
		return nil
	} else if err != nil {
		return err
	}
	return fmt.Errorf("managed output already exists without an authenticated prior receipt: %s", path)
}

func copyPinnedFileV2(from, to string, want [32]byte, mode fs.FileMode) (fs.FileInfo, error) {
	input, err := os.Open(from)
	if err != nil {
		return nil, err
	}
	defer input.Close()
	output, err := os.OpenFile(to, os.O_CREATE|os.O_EXCL|os.O_WRONLY, mode)
	if err != nil {
		return nil, err
	}
	remove := true
	defer func() {
		output.Close()
		if remove {
			os.Remove(to)
		}
	}()
	hash := sha256.New()
	if _, err := io.Copy(io.MultiWriter(output, hash), input); err != nil {
		return nil, err
	}
	var got [32]byte
	copy(got[:], hash.Sum(nil))
	if got != want {
		return nil, fmt.Errorf("staged source bytes changed: %s", from)
	}
	if err := output.Chmod(mode); err != nil {
		return nil, err
	}
	if err := output.Sync(); err != nil {
		return nil, err
	}
	if err := output.Close(); err != nil {
		return nil, err
	}
	info, err := os.Lstat(to)
	if err != nil {
		return nil, err
	}
	remove = false
	return info, nil
}

func samePublishedTargetV2(target managedTargetV2, want [32]byte) error {
	info, err := os.Lstat(target.path)
	if err != nil || !info.Mode().IsRegular() || !os.SameFile(info, target.published) ||
		info.Mode().Perm() != 0o755 {
		return fmt.Errorf("published output identity changed: %s", target.path)
	}
	got, _, err := readSHAFileV2(target.path)
	if err != nil || got != want {
		return fmt.Errorf("published output bytes changed: %s: %v", target.path, err)
	}
	return nil
}

// publishManagedPairV2 creates only two absent repository-managed CLI names.
// It cannot authenticate a prior managed receipt and therefore refuses every
// preexisting target. Linux link(2) creates each destination only when absent;
// a concurrent creator cannot be overwritten. A failed pair may retain one or
// both visible outputs. No destination is deleted or renamed automatically.
func publishManagedPairV2(root, task, binary string, want [32]byte, afterFirst func() error) error {
	return publishManagedPairTrackedV2(root, task, binary, want, nil, afterFirst, nil)
}

// The two hooks are used only by adversarial publication tests.
func publishManagedPairWithHooksV2(
	root, task, binary string, want [32]byte, beforeFirst, afterFirst func() error,
) error {
	return publishManagedPairTrackedV2(root, task, binary, want, beforeFirst, afterFirst, nil)
}

func publishManagedPairTrackedV2(
	root, task, binary string, want [32]byte, beforeFirst, afterFirst func() error,
	progress *publicationProgressV2,
) error {
	if filepath.Dir(task) != filepath.Join(root, ".cache") ||
		!strings.HasPrefix(filepath.Base(task), "rtm-standalone-host-v2.") {
		return errors.New("managed publication task is outside the repository cache")
	}
	if err := requireSHAFileV2(binary, want); err != nil {
		return err
	}
	stageDir := filepath.Join(task, "managed-output-stages")
	if err := os.Mkdir(stageDir, 0o700); err != nil {
		return err
	}
	defer func() {
		os.Remove(filepath.Join(stageDir, "tetra"))
		os.Remove(filepath.Join(stageDir, "t"))
		os.Remove(stageDir)
	}()
	targets := make([]managedTargetV2, 2)
	for index, name := range []string{"tetra", "t"} {
		path := filepath.Join(root, name)
		if err := requireAbsentManagedTargetV2(path); err != nil {
			return err
		}
		targets[index] = managedTargetV2{path: path}
	}
	for index, name := range []string{"tetra", "t"} {
		stagePath := filepath.Join(stageDir, name)
		info, err := copyPinnedFileV2(binary, stagePath, want, 0o755)
		if err != nil {
			return err
		}
		targets[index].published = info
	}
	if err := requireAbsentManagedTargetV2(targets[0].path); err != nil {
		return err
	}
	if err := requireAbsentManagedTargetV2(targets[1].path); err != nil {
		return err
	}
	if beforeFirst != nil {
		if err := beforeFirst(); err != nil {
			return err
		}
	}
	firstStage := filepath.Join(stageDir, "tetra")
	if err := os.Link(firstStage, targets[0].path); err != nil {
		return err
	}
	if progress != nil {
		progress.firstLinked = true
	}
	if err := os.Remove(firstStage); err != nil {
		return err
	}
	if afterFirst != nil {
		if err := afterFirst(); err != nil {
			return err
		}
	}
	if err := samePublishedTargetV2(targets[0], want); err != nil {
		return err
	}
	secondStage := filepath.Join(stageDir, "t")
	if err := os.Link(secondStage, targets[1].path); err != nil {
		return err
	}
	if progress != nil {
		progress.secondLinked = true
	}
	if err := os.Remove(secondStage); err != nil {
		return err
	}
	for _, target := range targets {
		if err := samePublishedTargetV2(target, want); err != nil {
			return fmt.Errorf("managed pair changed during verification: %w", err)
		}
	}
	directory, err := os.Open(root)
	if err != nil {
		return err
	}
	defer directory.Close()
	return directory.Sync()
}
