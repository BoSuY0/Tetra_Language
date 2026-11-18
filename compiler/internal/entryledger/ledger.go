package entryledger

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"sort"
	"strings"
	"sync"
	"time"

	"tetra_language/compiler/internal/buildapi"
	"tetra_language/compiler/internal/entryledger/capture"
)

const (
	Schema       = "tetra.test.entry-ledger.v1"
	ShadowReason = "filesystem read coverage and environment access are not fully attested"
)

// Entry is a single observation. Unrecordable entries must never justify a skip.
type Entry struct {
	Schema        string            `json:"schema"`
	Test          string            `json:"test"`
	Entry         string            `json:"entry"`
	InputDigest   string            `json:"input_digest"`
	OutputDigests map[string]string `json:"output_digests"`
	EnvDigest     string            `json:"env_digest"`
	RuntimeDigest string            `json:"runtime_digest,omitempty"`
	Unrecordable  bool              `json:"unrecordable"`
	Reason        string            `json:"reason"`
	Build         *BuildInput       `json:"build,omitempty"`
	Stats         json.RawMessage   `json:"build_stats,omitempty"`
	Error         string            `json:"error_text,omitempty"`
	IR            json.RawMessage   `json:"ir,omitempty"`
	IRDigests     map[string]string `json:"ir_digests,omitempty"`
	ElapsedNS     int64             `json:"build_elapsed_ns,omitempty"`
}

// BuildInput is a shadow-replay aid. Files do not attest the complete input closure.
type BuildInput struct {
	InputPath        string                `json:"input_path"`
	Output           string                `json:"output_path"`
	Target           string                `json:"target"`
	Source           []byte                `json:"source"`
	Options          buildapi.BuildOptions `json:"options"`
	Explicit         bool                  `json:"explicit_selection"`
	ImageRoot        string                `json:"image_root,omitempty"`
	WorkDir          string                `json:"working_directory,omitempty"`
	GoRuntimeVersion string                `json:"go_runtime_version,omitempty"`
	ProcessArgs      []string              `json:"process_args,omitempty"`
	Files            []InputFile           `json:"files,omitempty"`
	EnvironmentReads []EnvironmentRead     `json:"environment_reads,omitempty"`
	Environment      *EnvironmentReference `json:"environment_snapshot,omitempty"`
}

// EnvironmentRead retains only a name and a digest, never the variable's value.
type EnvironmentRead struct {
	Name   string `json:"name"`
	Digest string `json:"digest"`
}

// InputFile is an observed compiler read. Captured files retain bytes;
// image files retain their image-relative paths and digests instead. Compiler
// identity includes embedded data and is deliberately allowed to change.
type InputFile struct {
	Class   string   `json:"class"`
	Path    string   `json:"path"`
	Digest  string   `json:"digest"`
	Bytes   []byte   `json:"bytes,omitempty"`
	Scope   string   `json:"scope,omitempty"`
	Matches []string `json:"matches,omitempty"`
	Lookup  string   `json:"lookup,omitempty"`
}

type Build struct {
	entry          Entry
	key            string
	path           string
	mu             sync.Mutex
	start          time.Time
	stop           func()
	files          map[string]InputFile
	environment    map[string]string
	startEnvDigest string
	startLedger    string
	startTest      string
	startTestSet   bool
}

var activeBuilds = struct {
	sync.Mutex
	byOutput map[string][]*Build
}{byOutput: make(map[string][]*Build)}

func Enabled() bool { return os.Getenv("TETRA_TEST_ENTRY_LEDGER") != "" }

func Digest(raw []byte) string {
	sum := sha256.Sum256(raw)
	return hex.EncodeToString(sum[:])
}

// EnvironmentDigest hashes the environment without recording its potentially secret values.
func EnvironmentDigest() string {
	var values []string
	for _, value := range os.Environ() {
		key, _, _ := strings.Cut(value, "=")
		if key == "TETRA_TEST_ENTRY_LEDGER" || key == "TETRA_TEST_ENTRY_TEST" {
			continue
		}
		values = append(values, value)
	}
	sort.Strings(values)
	raw, _ := json.Marshal(values)
	return Digest(raw)
}

// RuntimeDigest records process facts that are not environment variables.
func RuntimeDigest() string {
	raw, _ := json.Marshal(struct {
		OS         string
		Arch       string
		CPUs       int
		GOMAXPROCS int
	}{runtime.GOOS, runtime.GOARCH, runtime.NumCPU(), runtime.GOMAXPROCS(0)})
	return Digest(raw)
}

func testName() string {
	if name := os.Getenv("TETRA_TEST_ENTRY_TEST"); name != "" {
		return name
	}
	pcs := make([]uintptr, 128)
	frames := runtime.CallersFrames(pcs[:runtime.Callers(2, pcs)])
	for {
		frame, more := frames.Next()
		if index := strings.Index(frame.Function, ".Test"); index >= 0 {
			name := frame.Function[index+1:]
			if !strings.Contains(name, ".") {
				return name
			}
		}
		if !more {
			return "unknown"
		}
	}
}

func baseEntry(name, reason string) Entry {
	return Entry{
		Schema: Schema, Test: testName(), Entry: name,
		OutputDigests: map[string]string{}, EnvDigest: EnvironmentDigest(),
		RuntimeDigest: RuntimeDigest(),
		Unrecordable:  true, Reason: reason,
	}
}

// Unrecordable records an entry whose complete inputs or outputs are not available.
func Unrecordable(name, reason string) {
	if !Enabled() {
		return
	}
	defer recorderScope()()
	appendEntry(os.Getenv("TETRA_TEST_ENTRY_LEDGER"), baseEntry(name, reason))
}

// BeginBuild captures the build boundary without changing it when recording is disabled.
func BeginBuild(input, output, target string, opt buildapi.BuildOptions, explicit bool) *Build {
	path := os.Getenv("TETRA_TEST_ENTRY_LEDGER")
	if path == "" {
		return nil
	}
	defer recorderScope()()
	startEnvironment := captureProcessEnvironment(os.Environ())
	build := &Build{path: path, key: filepath.Clean(output), start: time.Now(),
		files: make(map[string]InputFile), environment: make(map[string]string),
		startEnvDigest: startEnvironment.digest, startLedger: startEnvironment.snapshot.LedgerPath,
		startTest:    startEnvironment.snapshot.TestName,
		startTestSet: startEnvironment.snapshot.TestNameSet}
	build.entry = baseEntry("BuildFileWithStatsOpt", ShadowReason)
	if startEnvironment.snapshot.LedgerPath != path {
		build.entry.Reason += "; test changed the environment"
	}
	if opt.Explain || opt.EmitRAMContractReport || opt.FailIfHeap || opt.FailIfCopy ||
		opt.FailIfUnbounded || opt.MemoryBudgetBytes > 0 || strings.TrimSpace(opt.RAMContractFile) != "" {
		build.entry.Reason += "; RAM report git subprocess inputs are not captured"
	}
	compilerDigest, compilerErr := CompilerDigest()
	if compilerErr != nil || strings.HasPrefix(compilerDigest, "process-") {
		build.entry.Reason += "; compiler executable identity unavailable"
	} else {
		build.files["\x00compiler"] = InputFile{
			Class: "compiler", Path: "/proc/self/exe", Digest: compilerDigest,
		}
	}
	workDir, _ := os.Getwd()
	build.entry.Build = &BuildInput{InputPath: input, Output: output, Target: target,
		Options: opt, Explicit: explicit, ImageRoot: findImageRoot(workDir),
		WorkDir: workDir, GoRuntimeVersion: runtime.Version(),
		ProcessArgs: append([]string(nil), os.Args...)}
	build.attachEnvironmentSnapshot()
	raw, err := json.Marshal(build.entry.Build)
	if err != nil {
		build.entry.Reason += "; input serialization: " + err.Error()
	} else {
		build.entry.InputDigest = Digest(raw)
	}
	activeBuilds.Lock()
	activeBuilds.byOutput[build.key] = append(activeBuilds.byOutput[build.key], build)
	activeBuilds.Unlock()
	build.stop = capture.Start(capture.Observer{
		Read: build.recordFile, Lookup: build.recordLookup, GlobStart: build.recordGlobStart,
		Glob: build.recordGlob,
		Env:  build.recordEnvironment,
	})
	return build
}

// EnvironmentValueDigest distinguishes an unset variable from an empty value.
func EnvironmentValueDigest(value string, present bool) string {
	prefix := "0:"
	if present {
		prefix = "1:"
	}
	return Digest([]byte(prefix + value))
}

func (build *Build) recordEnvironment(name, value string, present bool) {
	build.mu.Lock()
	defer build.mu.Unlock()
	if !EnvironmentAllowed(name) {
		build.entry.Reason += "; environment variable outside the allowlist: " + name
	}
	digest := EnvironmentValueDigest(value, present)
	if previous, ok := build.environment[name]; ok && previous != digest {
		build.entry.Reason += "; environment variable changed during build: " + name
		return
	}
	build.environment[name] = digest
}

func findImageRoot(start string) string {
	if root := replayImageRoot.Load(); root != nil {
		return *root
	}
	for start != "" {
		if info, err := os.Stat(filepath.Join(start, "go.work")); err == nil && info.Mode().IsRegular() {
			return start
		}
		parent := filepath.Dir(start)
		if parent == start {
			break
		}
		start = parent
	}
	return ""
}

func (build *Build) recordFile(path string, data []byte, readErr error) {
	defer recorderScope()()
	build.mu.Lock()
	defer build.mu.Unlock()
	if readErr != nil {
		build.entry.Reason += "; input read failed: " + path
		return
	}
	absolute, err := filepath.Abs(path)
	if err != nil || len(data) > 16*1024*1024 {
		build.entry.Reason += "; input path or size cannot be captured: " + path
		return
	}
	file := InputFile{Class: "captured", Path: absolute, Digest: Digest(data)}
	root := build.entry.Build.ImageRoot
	if root != "" {
		rel, relErr := filepath.Rel(root, absolute)
		if relErr == nil && rel != ".." && !strings.HasPrefix(rel, ".."+string(os.PathSeparator)) &&
			!filepath.IsAbs(rel) && !generatedPath(rel) {
			resolved, resolveErr := filepath.EvalSymlinks(absolute)
			if resolveErr == nil && resolved == absolute {
				file.Class, file.Path = "image", filepath.ToSlash(rel)
			}
		}
	}
	if file.Class == "captured" {
		file.Bytes = append([]byte{}, data...)
	}
	input := build.entry.Build.InputPath
	if !filepath.IsAbs(input) {
		input = filepath.Join(build.entry.Build.WorkDir, input)
	}
	if filepath.Clean(input) == absolute && build.entry.Build.Source == nil {
		// Preserve the original single-source shadow field for older readers.
		build.entry.Build.Source = append([]byte{}, data...)
	}
	if previous, ok := build.files[absolute]; ok && previous.Digest != file.Digest {
		build.entry.Reason += "; input changed during build: " + absolute
		return
	}
	build.files[absolute] = file
}

func (build *Build) statePath(path string) (string, string, error) {
	absolute, err := filepath.Abs(path)
	if err != nil {
		return "", "", err
	}
	root := build.entry.Build.ImageRoot
	if root != "" {
		rel, relErr := filepath.Rel(root, absolute)
		if relErr == nil && rel != ".." && !strings.HasPrefix(rel, ".."+string(os.PathSeparator)) &&
			!filepath.IsAbs(rel) && !generatedPath(rel) {
			return "image", filepath.ToSlash(rel), nil
		}
	}
	return "captured", absolute, nil
}

func (build *Build) recordLookup(path string, lookupErr error) {
	defer recorderScope()()
	build.mu.Lock()
	defer build.mu.Unlock()
	class := "present"
	if os.IsNotExist(lookupErr) {
		class = "absent"
	} else if lookupErr != nil {
		build.entry.Reason += "; lookup failed: " + path
		return
	}
	scope, name, err := build.statePath(path)
	if err != nil {
		build.entry.Reason += "; lookup path cannot be captured: " + path
		return
	}
	key := "lookup:" + scope + ":" + name
	file := InputFile{Class: class, Scope: scope, Path: name, Digest: Digest([]byte(class))}
	if previous, ok := build.files[key]; ok && previous.Class != class {
		build.entry.Reason += "; lookup changed during build: " + path
		return
	}
	build.files[key] = file
}

func (build *Build) recordGlobStart(pattern string) {
	defer recorderScope()()
	build.mu.Lock()
	defer build.mu.Unlock()
	build.recordGlobDirectory(pattern)
}

func (build *Build) recordGlob(pattern string, matches []string, globErr error, started bool) {
	defer recorderScope()()
	build.mu.Lock()
	defer build.mu.Unlock()
	if !started {
		build.entry.Reason += "; directory lookup started before build: " + pattern
	}
	build.recordGlobDirectory(pattern)
	if globErr != nil {
		build.entry.Reason += "; directory listing failed: " + pattern
		return
	}
	scope, name, err := build.statePath(pattern)
	if err != nil {
		build.entry.Reason += "; directory listing path cannot be captured: " + pattern
		return
	}
	names := make([]string, 0, len(matches))
	for _, match := range matches {
		matchScope, matchName, matchErr := build.statePath(match)
		if matchErr != nil || matchScope != scope {
			build.entry.Reason += "; directory listing escaped its scope: " + pattern
			return
		}
		names = append(names, matchName)
	}
	sort.Strings(names)
	raw, err := json.Marshal(names)
	if err != nil {
		build.entry.Reason += "; directory listing serialization failed: " + pattern
		return
	}
	key := "glob:" + scope + ":" + name
	file := InputFile{Class: "listing", Scope: scope, Path: name, Digest: Digest(raw),
		Matches: names}
	if previous, ok := build.files[key]; ok && previous.Digest != file.Digest {
		build.entry.Reason += "; directory listing changed during build: " + pattern
		return
	}
	build.files[key] = file
}

func generatedPath(path string) bool {
	for _, part := range strings.Split(filepath.ToSlash(path), "/") {
		if part == ".cache" || part == ".tetra_cache" {
			return true
		}
	}
	return false
}

// CaptureIR saves the actual lowered program when exactly one build owns the output path.
func CaptureIR(output string, program any, digests map[string]string) {
	if !Enabled() {
		return
	}
	activeBuilds.Lock()
	owners := append([]*Build(nil), activeBuilds.byOutput[filepath.Clean(output)]...)
	activeBuilds.Unlock()
	if len(owners) != 1 {
		return
	}
	raw, err := json.Marshal(program)
	if err != nil {
		return
	}
	owners[0].mu.Lock()
	owners[0].entry.IR = raw
	owners[0].entry.IRDigests = digests
	owners[0].mu.Unlock()
}

func (build *Build) Finish(stats *buildapi.BuildStats, buildErr error) {
	if build == nil {
		return
	}
	defer recorderScope()()
	build.entry.ElapsedNS = time.Since(build.start).Nanoseconds()
	build.stop()
	activeBuilds.Lock()
	owners := activeBuilds.byOutput[build.key]
	for index, owner := range owners {
		if owner == build {
			owners = append(owners[:index], owners[index+1:]...)
			break
		}
	}
	if len(owners) == 0 {
		delete(activeBuilds.byOutput, build.key)
	} else {
		activeBuilds.byOutput[build.key] = owners
	}
	activeBuilds.Unlock()
	build.mu.Lock()
	defer build.mu.Unlock()
	if build.entry.Build.Source == nil {
		input := build.entry.Build.InputPath
		if info, err := os.Lstat(input); err == nil && info.Mode().IsRegular() &&
			info.Size() <= 16*1024*1024 {
			if source, err := os.ReadFile(input); err == nil {
				build.entry.Build.Source = source
			}
		}
	}
	paths := make([]string, 0, len(build.files))
	for path := range build.files {
		paths = append(paths, path)
	}
	sort.Strings(paths)
	for _, path := range paths {
		build.entry.Build.Files = append(build.entry.Build.Files, build.files[path])
	}
	variables := make([]string, 0, len(build.environment))
	for name := range build.environment {
		variables = append(variables, name)
	}
	sort.Strings(variables)
	for _, name := range variables {
		build.entry.Build.EnvironmentReads = append(build.entry.Build.EnvironmentReads,
			EnvironmentRead{Name: name, Digest: build.environment[name]})
	}
	if raw, err := json.Marshal(build.entry.Build); err == nil {
		build.entry.InputDigest = Digest(raw)
	} else {
		build.entry.Reason += "; input serialization: " + err.Error()
	}
	current := captureProcessEnvironment(os.Environ())
	if current.digest != build.entry.EnvDigest || !build.matchesStartEnvironment(current) {
		build.entry.Reason += "; test changed the environment"
	}
	if initialProcessEnvironment.available {
		if current.snapshot.LedgerPath != initialProcessEnvironment.snapshot.LedgerPath ||
			current.snapshot.TestName != initialProcessEnvironment.snapshot.TestName ||
			current.snapshot.TestNameSet != initialProcessEnvironment.snapshot.TestNameSet {
			build.entry.Reason += "; recorder controls changed during test"
		}
		for _, name := range current.outside {
			build.entry.Reason += "; environment variable outside the allowlist: " + name
		}
	}
	if build.entry.RuntimeDigest != RuntimeDigest() {
		build.entry.Reason += "; runtime state changed during build"
	}
	if !slices.Equal(build.entry.Build.ProcessArgs, os.Args) {
		build.entry.Reason += "; process arguments changed during build"
	}
	if stats != nil && len(stats.CacheHits) != 0 {
		build.entry.Reason += "; build reused the compiler cache"
	}
	if raw, err := json.Marshal(stats); err == nil {
		build.entry.Stats = raw
		build.entry.OutputDigests["build_stats"] = Digest(raw)
	} else {
		build.entry.Reason += "; stats serialization: " + err.Error()
	}
	if buildErr != nil {
		build.entry.Error = buildErr.Error()
	}
	build.entry.OutputDigests["error"] = Digest([]byte(build.entry.Error))
	output := build.entry.Build.Output
	build.addFileDigest("executable", output)
	for _, suffix := range []string{
		".plir.json", ".plir.txt", ".proof.json", ".bounds.json", ".alloc.json",
		".alloc.calls.json", ".alloc.txt", ".memory.json", ".memory-runtime.json",
		".ram-contract.json", ".memory-grade.json", ".proof-store-summary.json",
		".validation-pipeline-coverage.json", ".heap-blockers.json", ".copy-blockers.json",
		".ram-contract.txt", ".backend.json", ".actor-transfer.json", ".layout.json",
		".perf.json", ".explain.txt",
	} {
		build.addFileDigest("sidecar:"+suffix, output+suffix)
	}
	if stats != nil {
		build.addFileDigest("sidecar:compiler-phase-profile", stats.CompilerPhaseProfilePath)
		build.addFileDigest("sidecar:codegen-manifest", stats.NativeArtifactCodegenManifestPath)
		build.addFileDigest("sidecar:intel-receipt", stats.IntelArtifactCompatibilityReceiptPath)
	}
	appendEntry(build.path, build.entry)
}

func (build *Build) addFileDigest(name, path string) {
	if path == "" {
		return
	}
	info, err := os.Stat(path)
	if err != nil || !info.Mode().IsRegular() {
		return
	}
	if digest, err := digestFile(path); err == nil {
		build.entry.OutputDigests[name] = digest
	}
}

func appendEntry(path string, entry Entry) {
	raw, err := json.Marshal(entry)
	if err != nil {
		panic(fmt.Sprintf("entry ledger serialization: %v", err))
	}
	raw = append(raw, '\n')
	f, err := os.OpenFile(path, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o600)
	if err != nil {
		panic(fmt.Sprintf("entry ledger open: %v", err))
	}
	n, writeErr := f.Write(raw)
	closeErr := f.Close()
	if writeErr != nil || n != len(raw) || closeErr != nil {
		panic(fmt.Sprintf("entry ledger append: wrote %d/%d: %v; close: %v",
			n, len(raw), writeErr, closeErr))
	}
}
