package compiler

import (
	"crypto/sha256"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"tetra_language/compiler/internal/buildnative"
	"tetra_language/compiler/internal/cache"
	ctarget "tetra_language/compiler/target"
)

// An Auto candidate retains the normal logical output path. Only its file
// destinations are private. Publication cannot confer source or image authority.
type memoryDefaultPublicationV10 struct {
	dir            string
	output         string
	reports        map[string]string
	cache          []memoryDefaultCacheWriteV10
	profileParents map[string]bool
}

type memoryDefaultCacheWriteV10 struct {
	root, target, buildTag string
	variant                cache.CodegenCacheVariant
	object                 *Object
}

type memoryDefaultBuildV10 struct {
	publication *memoryDefaultPublicationV10
}

func buildDefaultMemoryRuntimeV2V10(
	input, output, target string, opt BuildOptions,
	selection *buildnative.CodegenSelection,
	choice *MemoryRuntimeSelectionV8,
) (*BuildStats, error) {
	parsed, err := ctarget.Parse(target)
	if err != nil || parsed.Triple != "linux-x64" || opt.MemoryRuntimePolicy != MemoryRuntimeV2 ||
		!opt.MemoryRuntimeV2 || opt.InterfaceOnly || opt.Emit != EmitExe {
		return nil, fmt.Errorf("compiler: private default candidate requires a Linux x64 V2 executable")
	}
	if choice == nil || choice.RequestedPolicy != "auto" || choice.SelectedRoute != "v2" {
		return nil, fmt.Errorf("compiler: private default candidate requires the Auto selection")
	}
	return buildAutoMemoryRuntimeTransaction(input, output, target, opt, selection, choice)
}

func buildAutoMemoryRuntimeTransaction(
	input, output, target string, opt BuildOptions,
	selection *buildnative.CodegenSelection,
	choice *MemoryRuntimeSelectionV8,
) (*BuildStats, error) {
	dir, err := os.MkdirTemp(filepath.Dir(output), ".tetra-v2-build-")
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(dir)
	publication := &memoryDefaultPublicationV10{
		dir: dir, output: filepath.Clean(output), reports: make(map[string]string),
	}
	if err := os.Mkdir(publication.reportDirectory(), 0o700); err != nil {
		return nil, err
	}
	stats, err := buildFileWithStatsOptAndSingleMemoryRouteV8(
		input, output, target, opt, selection, memoryDefaultBuildV10{publication},
	)
	if err != nil {
		// A source failure can publish its cleanup profile. A refusal after linking
		// keeps the entire candidate private.
		if choice.SelectedRoute == "previous-default" && opt.EmitCompilerPhaseReport {
			publication.publishFailureProfile(compilerPhaseProfilePath(output, opt))
		}
		return nil, err
	}
	if opt.Explain || opt.EmitMemoryReport {
		path := publication.reportPath(output + ".memory-runtime.json")
		if err := writeReport(path, choice); err != nil {
			return nil, err
		}
	}
	if err := publication.publish(); err != nil {
		return nil, err
	}
	return stats, nil
}

func memoryDefaultPublicationForBuildV10(
	build []memoryDefaultBuildV10,
) (*memoryDefaultPublicationV10, error) {
	if len(build) > 1 || len(build) == 1 && build[0].publication == nil {
		return nil, fmt.Errorf("compiler: invalid private default publication")
	}
	if len(build) == 1 {
		return build[0].publication, nil
	}
	return nil, nil
}

func (p *memoryDefaultPublicationV10) nativePath(output string) string {
	if p == nil {
		return output
	}
	return filepath.Join(p.dir, filepath.Base(output))
}

func memoryDefaultManifestPathV10(p *memoryDefaultPublicationV10, output, path string) string {
	if p == nil {
		return path
	}
	return buildnative.NativeArtifactCodegenManifestPath(output)
}

func (p *memoryDefaultPublicationV10) retainCache(
	root, target string, opt BuildOptions, plan moduleBuildPlan,
	stats *BuildStats, selection buildnative.CodegenSelection,
) error {
	if p == nil {
		return nil
	}
	allowed, err := nativeObjectCacheAllowedForLoopCurrentOwnerV1(nil, opt)
	if err != nil || !allowed {
		return err
	}
	for _, module := range stats.CompiledModules {
		object := plan.ObjectsByModule[module]
		if object == nil {
			return fmt.Errorf("compiler: successful candidate cache object is absent: %s", module)
		}
		p.cache = append(p.cache, memoryDefaultCacheWriteV10{
			root, target, plan.ObjectCacheTag, selection.CacheVariant(), object,
		})
	}
	return nil
}

func (p *memoryDefaultPublicationV10) reportDirectory() string {
	name := "reports"
	if filepath.Base(p.output) == name {
		name = ".reports"
	}
	return filepath.Join(p.dir, name)
}

func (p *memoryDefaultPublicationV10) reportPath(path string) string {
	if p == nil {
		return path
	}
	path = filepath.Clean(path)
	if staged, ok := p.reports[path]; ok {
		return staged
	}
	staged := filepath.Join(p.reportDirectory(), fmt.Sprintf("%x", sha256.Sum256([]byte(path))))
	p.reports[path] = staged
	return staged
}

func (p *memoryDefaultPublicationV10) publishFailureProfile(path string) {
	if _, err := os.Lstat(p.nativePath(p.output)); !os.IsNotExist(err) {
		return
	}
	path = filepath.Clean(strings.TrimSpace(path))
	staged := p.reports[path]
	if staged == "" {
		return
	}
	outDir, err := filepath.EvalSymlinks(filepath.Dir(p.output))
	if err != nil {
		return
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return
	}
	profileDir, err := filepath.EvalSymlinks(filepath.Dir(path))
	if err != nil {
		return
	}
	out, outErr := filepath.Abs(filepath.Join(outDir, filepath.Base(p.output)))
	profile, profileErr := filepath.Abs(filepath.Join(profileDir, filepath.Base(path)))
	if outErr != nil || profileErr != nil || out == profile {
		return
	}
	if raw, err := os.ReadFile(staged); err == nil {
		_ = writeReportBytes(path, raw)
	}
}

func (p *memoryDefaultPublicationV10) profilePath(path string) string {
	if p == nil {
		return path
	}
	path = strings.TrimSpace(path)
	if p.profileParents == nil {
		p.profileParents = make(map[string]bool)
	}
	p.profileParents[filepath.Dir(path)] = true
	return p.reportPath(path)
}

func (p *memoryDefaultPublicationV10) publishedProfilePath(logical, written string) string {
	if p == nil {
		return written
	}
	return strings.TrimSpace(logical)
}

// Reports retain their logical path in every checked payload. These writers
// change only the destination of bytes produced by the existing construction.
func memoryDefaultReportWritersV10(publication []*memoryDefaultPublicationV10) (
	func(string, any) error,
	func(string, []byte) error,
	func(string, []byte, os.FileMode) error,
) {
	var p *memoryDefaultPublicationV10
	if len(publication) == 1 {
		p = publication[0]
	}
	return func(path string, data any) error {
			return writeReport(p.reportPath(path), data)
		}, func(path string, data []byte) error {
			return writeReportBytes(p.reportPath(path), data)
		}, func(path string, data []byte, mode os.FileMode) error {
			return os.WriteFile(p.reportPath(path), data, mode)
		}
}

func (p *memoryDefaultPublicationV10) publish() error {
	entries, err := os.ReadDir(p.dir)
	if err != nil {
		return err
	}
	files := make(map[string]string, len(entries)+len(p.reports))
	for _, entry := range entries {
		if entry.Name() == filepath.Base(p.reportDirectory()) {
			continue
		}
		target := filepath.Join(filepath.Dir(p.output), entry.Name())
		files[target] = filepath.Join(p.dir, entry.Name())
	}
	for target, staged := range p.reports {
		// A refused candidate's phase report is discarded before this function.
		if target == p.output {
			return fmt.Errorf("compiler: a report cannot replace the private executable")
		}
		files[target] = staged
	}
	if files[p.output] == "" {
		return fmt.Errorf("compiler: private executable is absent")
	}
	paths := make([]string, 0, len(files))
	for parent := range p.profileParents {
		// The phase writer has always created its requested parent directories.
		if err := os.MkdirAll(parent, 0o755); err != nil {
			return err
		}
	}
	var temporaries []string
	defer func() {
		for _, path := range temporaries {
			_ = os.Remove(path)
		}
	}()
	for target, staged := range files {
		info, err := os.Lstat(staged)
		if err != nil || !info.Mode().IsRegular() {
			return fmt.Errorf("compiler: private output is not a regular file: %s", staged)
		}
		if info, err := os.Lstat(target); err == nil && info.IsDir() {
			return fmt.Errorf("compiler: output destination is a directory: %s", target)
		} else if err != nil && !os.IsNotExist(err) {
			return err
		}
		// Resolve output errors before publishing any candidate file.
		probe, err := os.CreateTemp(filepath.Dir(target), ".tetra-publish-*")
		if err != nil {
			return err
		}
		name := probe.Name()
		temporaries = append(temporaries, name)
		if target == p.output {
			// Move the authenticated writer's exact inode. Never reconstruct an
			// executable from a diagnostic copy or a caller-provided byte slice.
			if err := probe.Close(); err != nil {
				return err
			}
			paths = append(paths, target)
			continue
		}
		input, err := os.Open(staged)
		if err != nil {
			_ = probe.Close()
			return err
		}
		_, copyErr := io.Copy(probe, input)
		inputCloseErr := input.Close()
		modeErr := probe.Chmod(info.Mode().Perm())
		syncErr := probe.Sync()
		closeErr := probe.Close()
		for _, err := range []error{copyErr, inputCloseErr, modeErr, syncErr, closeErr} {
			if err != nil {
				return err
			}
		}
		files[target] = name
		paths = append(paths, target)
	}
	sort.Strings(paths)
	for _, entry := range p.cache {
		if err := cache.StoreCachedObjectForCodegenVariant(
			entry.root, entry.target, entry.buildTag, entry.variant, entry.object,
		); err != nil {
			return err
		}
	}
	// The executable is published last. All source, provider, link and report
	// checks have succeeded; this operation cannot repair a refused authority.
	for _, target := range paths {
		if target == p.output {
			continue
		}
		if err := os.Rename(files[target], target); err != nil {
			return err
		}
	}
	return os.Rename(files[p.output], p.output)
}
