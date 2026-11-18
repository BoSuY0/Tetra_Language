package maps

import (
	"bufio"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"tetra_language/internal/strictjson"
)

type Script struct {
	Executable string   `json:"executable"`
	Args       []string `json:"args"`
	Dir        string   `json:"dir"`
	Files      []string `json:"files"`
}

type ScriptManifest struct {
	Schema string              `json:"schema"`
	Tests  map[string][]Script `json:"tests"`
}

// ObservedInput records a path operation from the syscall observer. A path is
// diagnostic until the observer and the image together prove read closure. The
// symlink operation binds the link itself, without binding the target directory.
type ObservedInput struct {
	Operation string `json:"operation"`
	Path      string `json:"path"`
	Resolved  string `json:"resolved,omitempty"`
	Errno     int    `json:"errno,omitempty"`
	Ignored   bool   `json:"ignored,omitempty"`
	Snapshot  string `json:"snapshot,omitempty"`
}

// DetachedChild identifies a program whose reads were not observed.
type DetachedChild struct {
	Path   string `json:"path"`
	Digest string `json:"sha256"`
}

// Observation must cover the passing test, its children, and the entire read interval.
// Integration must not assert completeness merely because a test log exists.
type Observation struct {
	TestID                 string
	RecordedRoot           string
	WorkDir                string
	TestLog                []byte
	Modules                []string
	Processes              []Script
	BuiltExecutables       []string
	DetachedChildren       []DetachedChild
	ObservedInputs         []ObservedInput
	FreeRunIntervals       int
	ScratchPaths           []string
	ExcludedRoots          []string
	InputReasons           []string
	TestLogComplete        bool
	ModulesComplete        bool
	ProcessesComplete      bool
	EnvironmentComplete    bool
	OtherReadsComplete     bool
	ImmutableInputs        bool
	CompleteExceptDetached bool
}

type InputSet struct {
	Digest                 string `json:"digest"`
	Complete               bool   `json:"complete"`
	CompleteExceptDetached bool   `json:"complete_except_detached,omitempty"`
	FingerprintVersion     int    `json:"fingerprint_version,omitempty"`
}

// InputFingerprintVersion identifies the directory-lookup fingerprint semantics.
const InputFingerprintVersion = 2

// CaptureInputs fingerprints an observation against a sealed image. Capture it again
// with the same observation for the next image; unknown inputs return an error.
func CaptureInputs(root string, env map[string]string, manifest ScriptManifest,
	observation Observation) (InputSet, error) {
	complete := observation.ModulesComplete && observation.ProcessesComplete &&
		observation.OtherReadsComplete && observation.ImmutableInputs &&
		!observation.CompleteExceptDetached && len(observation.DetachedChildren) == 0
	partial := observation.CompleteExceptDetached && len(observation.DetachedChildren) != 0 &&
		!observation.ModulesComplete && !observation.ProcessesComplete &&
		!observation.OtherReadsComplete && !observation.ImmutableInputs
	if !filepath.IsAbs(root) || observation.TestID == "" || !observation.TestLogComplete ||
		!observation.EnvironmentComplete || (!complete && !partial) || env == nil {
		if len(observation.InputReasons) != 0 {
			return InputSet{}, fmt.Errorf("input observation is incomplete: %s",
				strings.Join(observation.InputReasons, "; "))
		}
		return InputSet{}, fmt.Errorf("input observation is incomplete")
	}
	if len(observation.InputReasons) != 0 {
		return InputSet{}, fmt.Errorf("syscall input observation has refusals")
	}
	if manifest.Schema != "tetra.verify.script-inputs.v1" || manifest.Tests == nil {
		return InputSet{}, fmt.Errorf("invalid script manifest")
	}
	if !safeRelative(observation.WorkDir) {
		return InputSet{}, fmt.Errorf("invalid working directory")
	}
	items := make(map[string]string)
	for _, child := range observation.DetachedChildren {
		if !filepath.IsAbs(child.Path) || !validDigest(child.Digest) {
			return InputSet{}, fmt.Errorf("invalid detached child identity")
		}
	}
	// The full environment is included, not only individual getenv calls.
	for name, value := range env {
		items["env:"+name] = hash([]byte(value))
	}
	if len(observation.ObservedInputs) != 0 {
		if err := captureObservedInputs(items, root, env, observation); err != nil {
			return InputSet{}, err
		}
	}
	if observation.FreeRunIntervals != 0 {
		if !partial || observation.FreeRunIntervals < 0 {
			return InputSet{}, fmt.Errorf("free-run intervals require a partial observation")
		}
		if err := captureFreeRunTestLog(items, root, env, observation); err != nil {
			return InputSet{}, err
		}
	}
	scanner := bufio.NewScanner(strings.NewReader(string(observation.TestLog)))
	scanner.Buffer(make([]byte, 4096), 4*1024*1024)
	if !scanner.Scan() || scanner.Text() != "# test log" {
		return InputSet{}, fmt.Errorf("invalid test log")
	}
	workDir := observation.WorkDir
	for scanner.Scan() {
		op, name, ok := strings.Cut(scanner.Text(), " ")
		if !ok || name == "" {
			return InputSet{}, fmt.Errorf("invalid test log record")
		}
		if op != "getenv" && op != "open" && op != "stat" && op != "chdir" {
			return InputSet{}, fmt.Errorf("unknown test log operation %q", op)
		}
		if len(observation.ObservedInputs) != 0 {
			// Free-run Go file operations are handled above; other operations
			// are covered by the syscall observer and the full environment.
			continue
		}
		if op == "getenv" {
			value, exists := env[name]
			items["getenv:"+name] = fmt.Sprintf("%t:%s", exists, hash([]byte(value)))
			continue
		}
		if filepath.IsAbs(name) && observation.RecordedRoot != "" {
			if !filepath.IsAbs(observation.RecordedRoot) {
				return InputSet{}, fmt.Errorf("recorded root is not absolute")
			}
			oldPath, err := imagePath(observation.RecordedRoot, workDir, name)
			if err != nil {
				return InputSet{}, err
			}
			name = filepath.Join(root, oldPath)
		}
		path, err := imagePath(root, workDir, name)
		if err != nil {
			return InputSet{}, err
		}
		value, err := inputValue(root, path)
		if err != nil {
			return InputSet{}, err
		}
		items[op+":"+path] = value
		if op == "chdir" {
			info, err := os.Stat(filepath.Join(root, path))
			if err != nil || !info.IsDir() {
				return InputSet{}, fmt.Errorf("uncertain chdir %s", path)
			}
			workDir = path
		}
	}
	if err := scanner.Err(); err != nil {
		return InputSet{}, err
	}
	for _, path := range observation.Modules {
		if err := addInput(items, root, "module", path); err != nil {
			return InputSet{}, err
		}
	}
	for _, process := range observation.Processes {
		matched := false
		for _, allowed := range manifest.Tests[observation.TestID] {
			if process.Executable == allowed.Executable && process.Dir == allowed.Dir &&
				equalStrings(process.Args, allowed.Args) {
				matched = true
				if err := addInput(items, root, "script-workdir", allowed.Dir); err != nil {
					return InputSet{}, err
				}
				if err := addInput(items, root, "script", allowed.Executable); err != nil {
					return InputSet{}, err
				}
				for _, path := range allowed.Files {
					if err := addInput(items, root, "script-input", path); err != nil {
						return InputSet{}, err
					}
				}
				encoded, _ := json.Marshal(allowed)
				items["process:"+string(encoded)] = hash(encoded)
				break
			}
		}
		if !matched {
			return InputSet{}, fmt.Errorf("unlisted subprocess: %s", process.Executable)
		}
	}
	for _, digest := range observation.BuiltExecutables {
		if !validDigest(digest) {
			return InputSet{}, fmt.Errorf("invalid built executable digest")
		}
		items["built-executable:"+digest] = digest
	}
	keys := make([]string, 0, len(items))
	for key := range items {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	var combined strings.Builder
	for _, key := range keys {
		fmt.Fprintf(&combined, "%q %q\n", key, items[key])
	}
	return InputSet{Digest: hash([]byte(combined.String())), Complete: complete,
		CompleteExceptDetached: partial, FingerprintVersion: InputFingerprintVersion}, nil
}

func validDigest(digest string) bool {
	if len(digest) != 64 || strings.ToLower(digest) != digest {
		return false
	}
	for _, c := range digest {
		if (c < '0' || c > '9') && (c < 'a' || c > 'f') {
			return false
		}
	}
	return true
}

func ReadScriptManifest(r io.Reader) (ScriptManifest, error) {
	var manifest ScriptManifest
	raw, err := io.ReadAll(r)
	if err != nil {
		return ScriptManifest{}, err
	}
	if err := strictjson.Decode(raw, &manifest, strictjson.UnlimitedLimits()); err != nil {
		return ScriptManifest{}, err
	}
	if manifest.Schema != "tetra.verify.script-inputs.v1" || manifest.Tests == nil {
		return ScriptManifest{}, fmt.Errorf("invalid script manifest")
	}
	return manifest, nil
}

func equalStrings(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

func imagePath(root, dir, path string) (string, error) {
	if !filepath.IsAbs(path) {
		path = filepath.Join(root, dir, path)
	}
	rel, err := filepath.Rel(root, filepath.Clean(path))
	if err != nil || !safeRelative(rel) || rel == ".cache" ||
		strings.HasPrefix(rel, ".cache"+string(filepath.Separator)) ||
		rel == ".tetra_cache" || strings.HasPrefix(rel, ".tetra_cache"+string(filepath.Separator)) {
		return "", fmt.Errorf("input is outside the sealed image: %s", path)
	}
	return rel, nil
}

func addInput(items map[string]string, root, kind, path string) error {
	if !safeRelative(path) {
		return fmt.Errorf("invalid %s path %q", kind, path)
	}
	path, err := imagePath(root, ".", filepath.Join(root, path))
	if err != nil {
		return err
	}
	value, err := inputValue(root, path)
	if err != nil {
		return err
	}
	if value == "missing" {
		return fmt.Errorf("missing %s input: %s", kind, path)
	}
	if kind == "module" || kind == "script" {
		info, err := os.Stat(filepath.Join(root, path))
		if err != nil || !info.Mode().IsRegular() {
			return fmt.Errorf("%s input is not a regular file: %s", kind, path)
		}
	}
	items[kind+":"+path] = value
	return nil
}

func inputValue(root, rel string) (string, error) {
	path := root
	for _, part := range strings.Split(rel, string(filepath.Separator)) {
		path = filepath.Join(path, part)
		info, err := os.Lstat(path)
		if os.IsNotExist(err) {
			return "missing", nil
		}
		if err != nil {
			return "", err
		}
		if info.Mode()&os.ModeSymlink != 0 {
			return "", fmt.Errorf("symlink input is unknown: %s", rel)
		}
	}
	info, err := os.Stat(path)
	if err != nil {
		return "", err
	}
	var content []byte
	switch {
	case info.Mode().IsRegular():
		content, err = os.ReadFile(path)
	case info.IsDir():
		var entries []os.DirEntry
		entries, err = os.ReadDir(path)
		if err == nil {
			for _, entry := range entries {
				var child os.FileInfo
				child, err = entry.Info()
				if err != nil || entry.Type()&os.ModeSymlink != 0 {
					return "", fmt.Errorf("unknown directory entry %s", entry.Name())
				}
				size := int64(0)
				if child.Mode().IsRegular() {
					size = child.Size()
				}
				content = append(content, []byte(fmt.Sprintf("%q:%v:%d\n", entry.Name(),
					child.Mode(), size))...)
			}
		}
	default:
		return "", fmt.Errorf("special input is unknown: %s", rel)
	}
	if err != nil {
		return "", err
	}
	// Mode and content only. Device, inode and timestamps differ between images with
	// identical trees, because every slot is a new subvolume.
	return hash([]byte(fmt.Sprintf("%v:%s", info.Mode(), hash(content)))), nil
}
