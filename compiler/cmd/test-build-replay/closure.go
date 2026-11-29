package main

import (
	"encoding/hex"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	compiler "tetra_language/compiler"
	"tetra_language/compiler/internal/entryledger"
)

// replayPaths maps all writes to a fresh directory, including compiler caches.
type replayPaths struct {
	root          string
	imageRoot     string
	ledger        string
	worker        string
	build         *entryledger.BuildInput
	traced        bool
	controlLedger string
	workerLedger  string
	redirect      []string
	admission     *isolatedReplayAdmission
}

func makeReplayRoot(workDir, requested string) (string, error) {
	if requested == "" {
		return os.MkdirTemp(workDir, "test-build-replay-")
	}
	absolute, err := filepath.Abs(requested)
	if err != nil {
		return "", err
	}
	parent, err := filepath.EvalSymlinks(filepath.Dir(absolute))
	if err != nil {
		return "", err
	}
	if _, ok := relativeWithin(workDir, parent); !ok {
		return "", fmt.Errorf("replay directory must be inside work-dir")
	}
	root := filepath.Join(parent, filepath.Base(absolute))
	if err := os.Mkdir(root, 0o700); err != nil {
		return "", fmt.Errorf("create fresh replay directory: %w", err)
	}
	return root, nil
}

func (p replayPaths) original(path string) string {
	if filepath.IsAbs(path) {
		return filepath.Clean(path)
	}
	dir := p.build.WorkDir
	if !filepath.IsAbs(dir) {
		dir = string(os.PathSeparator)
	}
	return filepath.Clean(filepath.Join(dir, path))
}

func relativeWithin(root, path string) (string, bool) {
	if root == "" {
		return "", false
	}
	rel, err := filepath.Rel(root, path)
	return rel, err == nil && !filepath.IsAbs(rel) && rel != ".." &&
		!strings.HasPrefix(rel, ".."+string(os.PathSeparator))
}

func (p replayPaths) mapPath(path string) string {
	if path == "" {
		return ""
	}
	absolute := p.original(path)
	if rel, ok := relativeWithin(p.build.ImageRoot, absolute); ok {
		return filepath.Join(p.root, "image", rel)
	}
	return filepath.Join(p.root, "captured", strings.TrimPrefix(absolute, string(os.PathSeparator)))
}

func (p replayPaths) materialize() error {
	if len(p.build.Files) != 0 {
		needed := append([]string{p.build.InputPath, p.build.Options.RuntimeObjectPath,
			p.build.Options.RAMContractFile,
			p.build.Options.UnsafeTrustedRuntimeBundleManifestPathForTesting},
			p.build.Options.LinkObjectPaths...)
		available := make(map[string]bool)
		for _, file := range p.build.Files {
			if file.Class != "image" && file.Class != "captured" {
				continue
			}
			path := file.Path
			if file.Class == "image" {
				path = filepath.Join(p.build.ImageRoot, filepath.FromSlash(path))
			}
			available[filepath.Clean(path)] = true
		}
		for _, path := range needed {
			if path != "" && !available[p.original(path)] {
				return fmt.Errorf("required input is not captured: %s", path)
			}
		}
	}
	for _, file := range p.build.Files {
		var original string
		var raw []byte
		switch file.Class {
		case "compiler":
			// The replay intentionally runs a different compiler executable.
			_, digestErr := hex.DecodeString(file.Digest)
			if file.Path != "/proc/self/exe" || len(file.Digest) != 64 || digestErr != nil {
				return fmt.Errorf("invalid compiler identity")
			}
			continue
		case "present", "absent", "listing":
			continue
		case "glob-directory":
			_, original, err := p.statePath(file)
			if err != nil {
				return err
			}
			staged := p.mapPath(original)
			switch file.Lookup {
			case "absent":
			case "directory":
				if err := os.MkdirAll(staged, 0o700); err != nil {
					return err
				}
			case "regular":
				if err := os.MkdirAll(filepath.Dir(staged), 0o700); err != nil {
					return err
				}
				f, err := os.OpenFile(staged, os.O_CREATE|os.O_WRONLY, 0o600)
				if err != nil {
					return err
				}
				if err := f.Close(); err != nil {
					return err
				}
			default:
				return fmt.Errorf("unsupported directory lookup state: %s", file.Path)
			}
			continue
		case "captured":
			if !filepath.IsAbs(file.Path) || filepath.Clean(file.Path) != file.Path {
				return fmt.Errorf("invalid captured path %q", file.Path)
			}
			original = file.Path
			raw = file.Bytes
			if entryledger.Digest(raw) != file.Digest {
				return fmt.Errorf("captured file digest differs: %s", file.Path)
			}
		case "image":
			rel := filepath.FromSlash(file.Path)
			if rel == "." || filepath.IsAbs(rel) || filepath.Clean(rel) != rel ||
				rel == ".." || strings.HasPrefix(rel, ".."+string(os.PathSeparator)) {
				return fmt.Errorf("invalid image path %q", file.Path)
			}
			if p.imageRoot == "" || p.build.ImageRoot == "" {
				return fmt.Errorf("image root is unavailable")
			}
			source := filepath.Join(p.imageRoot, rel)
			resolved, err := filepath.EvalSymlinks(source)
			if err != nil {
				return fmt.Errorf("image file %s: %w", file.Path, err)
			}
			if _, ok := relativeWithin(p.imageRoot, resolved); !ok {
				return fmt.Errorf("image path escapes its root: %s", file.Path)
			}
			raw, err = os.ReadFile(resolved)
			if err != nil {
				return fmt.Errorf("image file %s: %w", file.Path, err)
			}
			original = filepath.Join(p.build.ImageRoot, rel)
		default:
			return fmt.Errorf("unknown input class %q", file.Class)
		}
		destination := p.mapPath(original)
		if err := os.MkdirAll(filepath.Dir(destination), 0o700); err != nil {
			return err
		}
		if err := os.WriteFile(destination, raw, 0o600); err != nil {
			return err
		}
	}
	// Legacy shadow records contain only one source, not a world-loader snapshot.
	if len(p.build.Files) == 0 && p.build.Source != nil {
		input := p.mapPath(p.build.InputPath)
		if err := os.MkdirAll(filepath.Dir(input), 0o700); err != nil {
			return err
		}
		if err := os.WriteFile(input, p.build.Source, 0o600); err != nil {
			return err
		}
	}
	return p.checkLookupStates()
}

func (p replayPaths) options() (compiler.BuildOptions, error) {
	opt := p.build.Options
	opt.SourceRoots = append([]string(nil), opt.SourceRoots...)
	opt.DependencyRoots = append(opt.DependencyRoots[:0:0], opt.DependencyRoots...)
	opt.LinkObjectPaths = append([]string(nil), opt.LinkObjectPaths...)
	for i := range opt.DependencyRoots {
		opt.DependencyRoots[i].SourceRoots = append([]string(nil), opt.DependencyRoots[i].SourceRoots...)
	}
	if opt.SurfaceHostSocketPath != "" {
		return opt, fmt.Errorf("live host socket cannot be replayed")
	}
	if opt.ProjectRoot != "" {
		opt.ProjectRoot = p.mapPath(opt.ProjectRoot)
	}
	for i, root := range opt.SourceRoots {
		if filepath.IsAbs(root) {
			opt.SourceRoots[i] = p.mapPath(root)
		}
	}
	for i := range opt.DependencyRoots {
		opt.DependencyRoots[i].Root = p.mapPath(opt.DependencyRoots[i].Root)
		for j, root := range opt.DependencyRoots[i].SourceRoots {
			if filepath.IsAbs(root) {
				opt.DependencyRoots[i].SourceRoots[j] = p.mapPath(root)
			}
		}
	}
	for i, path := range opt.LinkObjectPaths {
		opt.LinkObjectPaths[i] = p.mapPath(path)
	}
	opt.RuntimeObjectPath = p.mapPath(opt.RuntimeObjectPath)
	opt.RAMContractFile = p.mapPath(opt.RAMContractFile)
	opt.UnsafeTrustedRuntimeBundleManifestPathForTesting =
		p.mapPath(opt.UnsafeTrustedRuntimeBundleManifestPathForTesting)
	opt.CompilerPhaseReportPath = p.mapPath(opt.CompilerPhaseReportPath)
	opt.RuntimeHeapTelemetryDir = p.mapPath(opt.RuntimeHeapTelemetryDir)
	return opt, nil
}

func normalizeDiagnostic(text string, build *entryledger.BuildInput, replayRoot string) string {
	if build == nil || build.InputPath == "" {
		return text
	}
	paths := replayPaths{root: replayRoot, build: build}
	input := paths.original(build.InputPath)
	for _, file := range build.Files {
		if file.Class == "image" &&
			filepath.Join(build.ImageRoot, filepath.FromSlash(file.Path)) == input {
			return text
		}
	}
	original := filepath.Dir(input)
	if original == string(os.PathSeparator) || original == "." {
		return text
	}
	if replayRoot != "" {
		original = paths.mapPath(original)
	}
	return strings.ReplaceAll(text, original, "<TEMP_ROOT>")
}
