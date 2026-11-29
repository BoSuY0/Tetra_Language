package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"

	compiler "tetra_language/compiler"
	"tetra_language/compiler/internal/entryledger"
	"tetra_language/internal/compilergate"
	"tetra_language/internal/strictjson"
)

const workerControlHeader = "tetra-test-replay-worker-v1\n"

var errIsolatedAdmission = fmt.Errorf("%w: isolated replay worker has no authenticated transport",
	compilergate.ErrAdmission)

type isolatedReplayAdmission struct {
	capability        *compilergate.ReplayCapability
	authorizeLauncher func(expected compilergate.ReplayRequest) error
}

func replayEntryHook(entry string) string {
	switch entry {
	case "BuildFileWithStatsOpt":
		return "compiler.build"
	case "IncrementalBuildSession.BuildFileWithStatsOpt":
		return "compiler.incremental"
	default:
		return ""
	}
}

func decodeWorkerEntry(raw []byte) (entryledger.Entry, error) {
	var entry entryledger.Entry
	err := strictjson.DecodeExtensible(raw, &entry, strictjson.UnlimitedLimits())
	return entry, err
}

func hasCompilerIdentity(build *entryledger.BuildInput) bool {
	for _, file := range build.Files {
		if file.Class == "compiler" {
			return true
		}
	}
	return false
}

func runWorkerInput(raw []byte) error {
	admitted := bytes.HasPrefix(raw, []byte(compilergate.ReplayControlHeader))
	if !admitted && !bytes.HasPrefix(raw, []byte(workerControlHeader)) {
		return fmt.Errorf("invalid isolated build control header")
	}
	entry, err := decodeWorkerEntry(raw[len(workerControlHeader):])
	if err != nil || entry.Build == nil {
		return fmt.Errorf("invalid isolated build input")
	}
	build := entry.Build
	restoreRoot, err := entryledger.OverrideReplayImageRoot(build.ImageRoot)
	if err != nil {
		return err
	}
	defer restoreRoot()
	entryledger.EnableReplayTrace()
	if admitted {
		err = compiler.ReplayBuildFileWithAdmission(
			build.InputPath, build.Output, build.Target, build.Options, replayEntryHook(entry.Entry))
		if errors.Is(err, compilergate.ErrAdmission) {
			return err
		}
		return nil
	}
	switch entry.Entry {
	case "NewIncrementalBuildSession":
		_ = compiler.NewIncrementalBuildSession()
	case "IncrementalBuildSession.BuildFileWithStatsOpt":
		_, err = compiler.NewIncrementalBuildSession().BuildFileWithStatsOpt(
			build.InputPath, build.Output, build.Target, build.Options)
	case "BuildFileWithStatsOpt":
		_, err = compiler.BuildFileWithStatsOpt(
			build.InputPath, build.Output, build.Target, build.Options)
	default:
		return fmt.Errorf("unsupported isolated replay entry %q", entry.Entry)
	}
	if errors.Is(err, compilergate.ErrAdmission) {
		return err
	}
	return nil
}

func replayIsolated(p replayPaths, entry entryledger.Entry) (*entryledger.Entry, error) {
	var launchCap *os.File
	if p.admission != nil {
		launchCap = p.admission.capability.Take()
		if launchCap == nil {
			return nil, errIsolatedAdmission
		}
		defer launchCap.Close()
		expected := p.admission.capability.Request()
		if !compilergate.ReplayEnabled() || !p.traced || replayEntryHook(entry.Entry) == "" ||
			expected.Policy != compilergate.ReplayPolicy || expected.Hook != replayEntryHook(entry.Entry) ||
			p.admission.authorizeLauncher == nil {
			return nil, errIsolatedAdmission
		}
	} else if entry.Entry != "NewIncrementalBuildSession" && compilergate.MustEnroll() {
		return nil, errIsolatedAdmission
	}
	build := entry.Build
	binary := p.worker
	if binary == "" {
		var err error
		binary, err = os.Executable()
		if err != nil {
			return nil, fmt.Errorf("isolated replay executable: %w", err)
		}
	} else if !filepath.IsAbs(binary) {
		return nil, fmt.Errorf("isolated replay executable must be absolute")
	}
	bwrap, err := exec.LookPath("bwrap")
	if err != nil {
		return nil, fmt.Errorf("isolated replay unavailable: bwrap: %w", err)
	}
	if launchCap != nil {
		launcherSHA256, err := digestFile(bwrap)
		expected := p.admission.capability.Request()
		if err != nil || launcherSHA256 != expected.LauncherSHA256 ||
			p.admission.authorizeLauncher(expected) != nil {
			return nil, errIsolatedAdmission
		}
		if digest, err := digestFile(binary); err != nil || digest != expected.ExecutableSHA256 {
			return nil, errIsolatedAdmission
		}
	}
	if p.imageRoot == "" || p.build.ImageRoot == "" || !filepath.IsAbs(p.build.WorkDir) {
		return nil, fmt.Errorf("isolated replay unavailable: recorded image or working directory missing")
	}
	snapshot, err := entryledger.ReadEnvironmentSnapshot(p.ledger, entry.Build.Environment)
	if err != nil {
		return nil, fmt.Errorf("isolated replay environment: %w", err)
	}
	environment, err := replayEnvironment(entry, snapshot)
	if err != nil {
		return nil, fmt.Errorf("isolated replay environment: %w", err)
	}
	if p.redirect, err = cacheRedirectRoots(environment, build.ImageRoot); err != nil {
		return nil, err
	}
	if !filepath.IsAbs(snapshot.LedgerPath) ||
		filepath.Clean(snapshot.LedgerPath) != snapshot.LedgerPath {
		return nil, fmt.Errorf("isolated replay environment: original recorder path unavailable")
	}
	input := filepath.Join(p.root, "worker.json")
	f, err := os.CreateTemp(p.root, "worker-ledger-")
	if err != nil {
		return nil, fmt.Errorf("isolated replay ledger: %w", err)
	}
	ledger := f.Name()
	if err := f.Close(); err != nil {
		return nil, err
	}
	p.controlLedger, p.workerLedger = snapshot.LedgerPath, ledger
	raw, err := json.Marshal(entry)
	if err != nil {
		return nil, err
	}
	header, tracerMode := workerControlHeader, "-internal-tracer-fd"
	if launchCap != nil {
		header, tracerMode = compilergate.ReplayControlHeader, compilergate.ReplayTracerArgument
	}
	if err := os.WriteFile(input, append([]byte(header), raw...), 0o600); err != nil {
		return nil, err
	}
	args, err := p.hermeticArgs(binary)
	if err != nil {
		return nil, err
	}
	if len(build.ProcessArgs) == 0 {
		return nil, fmt.Errorf("isolated replay process arguments unavailable")
	}
	if len(build.ProcessArgs) == 2 && (build.ProcessArgs[1] == "-internal-tracer-fd" ||
		build.ProcessArgs[1] == compilergate.ReplayTracerArgument) {
		return nil, fmt.Errorf("recorded process arguments conflict with tracer control")
	}
	if p.traced {
		args = append(args, "--", binary, tracerMode)
	} else {
		args = append(args, "--argv0", build.ProcessArgs[0], "--", binary)
		args = append(args, build.ProcessArgs[1:]...)
	}
	cmd := exec.Command(bwrap, args...)
	control, err := os.Open(input)
	if err != nil {
		return nil, err
	}
	defer control.Close()
	cmd.ExtraFiles = []*os.File{control}
	cmd.Env = append(environment, "TETRA_TEST_ENTRY_LEDGER="+snapshot.LedgerPath)
	if snapshot.TestNameSet {
		cmd.Env = append(cmd.Env, "TETRA_TEST_ENTRY_TEST="+snapshot.TestName)
	}
	if !p.traced {
		cmd.Env = append(cmd.Env, "TETRA_TEST_REPLAY_WORKER=1")
	}
	var output []byte
	if launchCap == nil {
		output, err = cmd.CombinedOutput()
	} else {
		cmd.ExtraFiles = append(cmd.ExtraFiles, launchCap)
		var log bytes.Buffer
		cmd.Stdout, cmd.Stderr = &log, &log
		err = cmd.Start()
		_ = launchCap.Close()
		if err == nil {
			err = cmd.Wait()
		}
		output = log.Bytes()
	}
	if err != nil {
		if launchCap != nil {
			return nil, fmt.Errorf("%w: admitted isolated replay did not complete",
				compilergate.ErrAdmission)
		}
		return nil, fmt.Errorf("isolated replay unavailable: %w: %s",
			err, strings.TrimSpace(string(output)))
	}
	rows, err := readLedger(ledger)
	if err != nil {
		return nil, fmt.Errorf("isolated replay observation: %w", err)
	}
	observed, err := matchingReplayEntry(rows, entry.Entry)
	if err != nil {
		return nil, err
	}
	if p.traced {
		if err := checkObservedGlobs(build, observed.Build); err != nil {
			return nil, err
		}
	}
	return observed, nil
}

// cacheRedirectRoots returns the verify cache redirect roots of the recorded environment. The
// compiler refuses to build unless both are real directories, so the namespace must hold them.
func cacheRedirectRoots(environment []string, imageRoot string) ([]string, error) {
	values := make(map[string]string)
	for _, item := range environment {
		name, value, _ := strings.Cut(item, "=")
		if name == "TETRA_VERIFY_IMAGE_ROOT" || name == "TETRA_VERIFY_CACHE_ROOT" {
			values[name] = value
		}
	}
	if len(values) == 0 {
		return nil, nil
	}
	image, scratch := values["TETRA_VERIFY_IMAGE_ROOT"], values["TETRA_VERIFY_CACHE_ROOT"]
	rel, within := relativeWithin(image, scratch)
	if len(values) != 2 || image != imageRoot || !within ||
		!strings.HasPrefix(rel, ".cache"+string(os.PathSeparator)) ||
		filepath.Clean(scratch) != scratch {
		return nil, fmt.Errorf("isolated replay unavailable: recorded cache redirect is invalid")
	}
	return []string{image, scratch}, nil
}

func matchingReplayEntry(rows []entryledger.Entry, name string) (*entryledger.Entry, error) {
	var observed *entryledger.Entry
	constructors := 0
	for index := range rows {
		if rows[index].Entry != name {
			if name == "IncrementalBuildSession.BuildFileWithStatsOpt" &&
				rows[index].Entry == "NewIncrementalBuildSession" {
				constructors++
				if constructors > 1 || rows[index].Build == nil {
					return nil, fmt.Errorf("isolated replay produced invalid session constructors")
				}
				continue
			}
			return nil, fmt.Errorf("isolated replay produced unexpected entry %s", rows[index].Entry)
		}
		if observed != nil || rows[index].Build == nil {
			return nil, fmt.Errorf("isolated replay did not produce exactly one matching entry")
		}
		observed = &rows[index]
	}
	if observed == nil {
		return nil, fmt.Errorf("isolated replay produced no matching entry among %d entries", len(rows))
	}
	if name == "IncrementalBuildSession.BuildFileWithStatsOpt" && constructors != 1 {
		return nil, fmt.Errorf("isolated replay omitted the session constructor")
	}
	return observed, nil
}

// An unseen pattern could observe names omitted from the reconstructed directory.
func checkObservedGlobs(original, observed *entryledger.BuildInput) error {
	recorded := make(map[string]entryledger.InputFile)
	for _, file := range original.Files {
		if file.Class == "listing" || file.Class == "glob-directory" {
			key := file.Class + "\x00" + file.Scope + "\x00" + file.Path
			if _, exists := recorded[key]; exists {
				return fmt.Errorf("duplicate recorded directory input: %s", file.Path)
			}
			recorded[key] = file
		}
	}
	for _, file := range observed.Files {
		if file.Class != "listing" && file.Class != "glob-directory" {
			continue
		}
		key := file.Class + "\x00" + file.Scope + "\x00" + file.Path
		before, exists := recorded[key]
		if !exists || before.Digest != file.Digest || before.Lookup != file.Lookup {
			return fmt.Errorf("unrecorded or changed directory input: %s", file.Path)
		}
	}
	return nil
}

// hermeticArgs constructs the mount tree from staged inputs, never from the host root.
func (p replayPaths) hermeticArgs(binary string) ([]string, error) {
	roots, err := p.scratchMounts()
	if err != nil {
		return nil, err
	}
	for _, root := range roots {
		if _, hidden := relativeWithin(root, binary); hidden {
			return nil, fmt.Errorf("isolated replay unavailable: scratch mount hides executable")
		}
		if err := os.MkdirAll(p.mapPath(root), 0o700); err != nil {
			return nil, err
		}
	}
	outputDir := ""
	if p.build.Output != "" {
		outputDir = filepath.Dir(p.original(p.build.Output))
		covered := false
		for _, root := range roots {
			_, within := relativeWithin(root, outputDir)
			covered = covered || within
		}
		if !covered {
			return nil, fmt.Errorf("isolated replay output directory is outside scratch")
		}
		if err := os.MkdirAll(p.mapPath(outputDir), 0o700); err != nil {
			return nil, err
		}
	}
	files := make(map[string]string)
	for _, file := range p.build.Files {
		var original string
		switch file.Class {
		case "image":
			original = filepath.Join(p.build.ImageRoot, filepath.FromSlash(file.Path))
		case "captured":
			original = file.Path
		case "glob-directory":
			if file.Lookup != "regular" {
				continue
			}
			_, original, err = p.statePath(file)
			if err != nil {
				return nil, err
			}
		default:
			continue
		}
		if !filepath.IsAbs(original) || filepath.Clean(original) != original ||
			original == "/" || isRuntimeMountPath(original) {
			return nil, fmt.Errorf("invalid isolated input path: %s", original)
		}
		staged := p.mapPath(original)
		if previous, exists := files[original]; exists && previous != staged {
			return nil, fmt.Errorf("conflicting isolated input path: %s", original)
		}
		files[original] = staged
	}
	if err := p.checkStagedListings(); err != nil {
		return nil, err
	}
	dirs := make(map[string]bool)
	addDir := func(path string) error {
		if !filepath.IsAbs(path) || filepath.Clean(path) != path {
			return fmt.Errorf("invalid isolated directory: %s", path)
		}
		_, inSharedMemory := relativeWithin("/dev/shm", path)
		for path != "/" {
			if path == "/dev" && inSharedMemory {
				break
			}
			if isRuntimeMountPath(path) {
				return fmt.Errorf("isolated directory conflicts with runtime mounts: %s", path)
			}
			dirs[path] = true
			path = filepath.Dir(path)
		}
		return nil
	}
	for _, path := range append([]string{p.build.WorkDir, filepath.Dir(binary)}, p.redirect...) {
		if err := addDir(path); err != nil {
			return nil, err
		}
	}
	for _, root := range roots {
		if err := addDir(root); err != nil {
			return nil, err
		}
	}
	if outputDir != "" {
		if err := addDir(outputDir); err != nil {
			return nil, err
		}
	}
	for name := range files {
		if err := addDir(filepath.Dir(name)); err != nil {
			return nil, err
		}
	}
	for _, file := range p.build.Files {
		if file.Class == "glob-directory" && file.Lookup == "directory" {
			_, original, err := p.statePath(file)
			if err != nil {
				return nil, err
			}
			if err := addDir(original); err != nil {
				return nil, err
			}
		}
	}
	if p.controlLedger != "" {
		if !filepath.IsAbs(p.controlLedger) || filepath.Clean(p.controlLedger) != p.controlLedger ||
			p.controlLedger == binary || p.controlLedger == p.build.Output ||
			files[p.controlLedger] != "" || isRuntimeMountPath(p.controlLedger) {
			return nil, fmt.Errorf("isolated recorder path conflicts with an input or output")
		}
		if err := addDir(filepath.Dir(p.controlLedger)); err != nil {
			return nil, err
		}
	}
	virtualFiles := make(map[string]string, len(files)+1)
	for name, source := range files {
		virtualFiles[name] = source
	}
	if p.controlLedger != "" {
		virtualFiles[p.controlLedger] = p.workerLedger
	}
	if err := p.checkNamespaceStates(dirs, virtualFiles, binary); err != nil {
		return nil, err
	}
	orderedDirs := make([]string, 0, len(dirs))
	for dir := range dirs {
		orderedDirs = append(orderedDirs, dir)
	}
	sort.Slice(orderedDirs, func(i, j int) bool {
		if len(orderedDirs[i]) == len(orderedDirs[j]) {
			return orderedDirs[i] < orderedDirs[j]
		}
		return len(orderedDirs[i]) < len(orderedDirs[j])
	})
	args := []string{"--die-with-parent", "--unshare-user", "--unshare-pid", "--unshare-net",
		"--tmpfs", "/", "--dir", "/dev"}
	for _, dir := range orderedDirs {
		args = append(args, "--dir", dir)
	}
	// The worker sees a synthetic /proc: cgroup and mountinfo are absent, while
	// /proc/self/exe still identifies the executable. The tracer uses a separate
	// procfs to inspect traced descriptors and working directories.
	args = append(args, "--dir", "/proc", "--dir", "/proc/self",
		"--dev-bind", "/dev/null", "/dev/null", "--proc", "/traceproc",
		"--symlink", binary, "/proc/self/exe", "--symlink", "self", "/proc/thread-self")
	for _, root := range roots {
		args = append(args, "--bind", p.mapPath(root), root)
	}
	names := make([]string, 0, len(files))
	for name := range files {
		names = append(names, name)
	}
	sort.Strings(names)
	for _, name := range names {
		args = append(args, "--ro-bind", files[name], name)
	}
	if p.controlLedger != "" {
		args = append(args, "--bind", p.workerLedger, p.controlLedger)
	}
	args = append(args, "--ro-bind", binary, binary, "--chdir", p.build.WorkDir)
	return args, nil
}

func isRuntimeMountPath(path string) bool {
	_, proc := relativeWithin("/proc", path)
	_, dev := relativeWithin("/dev", path)
	_, sharedMemory := relativeWithin("/dev/shm", path)
	_, traceproc := relativeWithin("/traceproc", path)
	return proc || dev && !sharedMemory || traceproc
}

func (p replayPaths) checkNamespaceStates(
	dirs map[string]bool, files map[string]string, binary string,
) error {
	for _, file := range p.build.Files {
		if file.Class != "absent" && file.Class != "listing" && file.Class != "glob-directory" {
			continue
		}
		_, original, err := p.statePath(file)
		if err != nil {
			return err
		}
		if file.Class == "glob-directory" {
			switch file.Lookup {
			case "absent":
				if dirs[original] || files[original] != "" || original == binary {
					return fmt.Errorf("recorded absent directory is needed by namespace: %s", original)
				}
			case "directory":
				if !dirs[original] || files[original] != "" || original == binary {
					return fmt.Errorf("recorded directory cannot be reconstructed: %s", original)
				}
			case "regular":
				if dirs[original] || files[original] == "" {
					return fmt.Errorf("recorded regular file cannot be reconstructed: %s", original)
				}
			default:
				return fmt.Errorf("unsupported directory lookup state: %s", original)
			}
			continue
		}
		if file.Class == "absent" {
			if dirs[original] || files[original] != "" || original == binary {
				return fmt.Errorf("recorded absent path is needed by the namespace: %s", original)
			}
			continue
		}
		names := make(map[string]bool)
		check := func(path string) error {
			if filepath.Dir(path) != filepath.Dir(original) {
				return nil
			}
			match, err := filepath.Match(filepath.Base(original), filepath.Base(path))
			if err != nil {
				return err
			}
			if match {
				if file.Scope == "image" {
					rel, ok := relativeWithin(p.build.ImageRoot, path)
					if !ok {
						return fmt.Errorf("isolated directory listing escapes image")
					}
					path = filepath.ToSlash(rel)
				}
				names[path] = true
			}
			return nil
		}
		for path := range dirs {
			if err := check(path); err != nil {
				return err
			}
		}
		for path := range files {
			if err := check(path); err != nil {
				return err
			}
		}
		if err := check(binary); err != nil {
			return err
		}
		if len(names) != len(file.Matches) {
			return fmt.Errorf("isolated directory listing differs: %s", file.Path)
		}
		for _, name := range file.Matches {
			if !names[name] {
				return fmt.Errorf("isolated directory listing differs: %s", file.Path)
			}
		}
	}
	return nil
}

func (p replayPaths) checkStagedListings() error {
	for _, file := range p.build.Files {
		if file.Class != "listing" {
			continue
		}
		_, original, err := p.statePath(file)
		if err != nil {
			return err
		}
		pattern := p.mapPath(original)
		matches, err := filepath.Glob(pattern)
		if err != nil {
			return fmt.Errorf("staged directory listing unavailable: %s", file.Path)
		}
		actual := make([]string, 0, len(matches))
		for _, match := range matches {
			name := filepath.Join(filepath.Dir(original), filepath.Base(match))
			if file.Scope == "image" {
				rel, ok := relativeWithin(p.build.ImageRoot, name)
				if !ok {
					return fmt.Errorf("staged directory listing escapes image: %s", file.Path)
				}
				name = filepath.ToSlash(rel)
			}
			actual = append(actual, name)
		}
		sort.Strings(actual)
		if len(actual) != len(file.Matches) {
			return fmt.Errorf("recorded directory listing cannot be reconstructed: %s", file.Path)
		}
		for i := range actual {
			if actual[i] != file.Matches[i] {
				return fmt.Errorf("recorded directory listing cannot be reconstructed: %s", file.Path)
			}
		}
	}
	return nil
}

func (p replayPaths) scratchMounts() ([]string, error) {
	paths := []string{p.build.Output, p.build.Options.CompilerPhaseReportPath,
		p.build.Options.RuntimeHeapTelemetryDir}
	for _, file := range p.build.Files {
		if file.Class == "captured" || file.Scope == "captured" {
			paths = append(paths, file.Path)
		}
	}
	var roots []string
	for _, path := range paths {
		if path == "" {
			continue
		}
		path = p.original(path)
		if strings.ContainsAny(path, "*?[") {
			path = filepath.Dir(path)
		}
		dir := filepath.Dir(path)
		for {
			info, err := os.Stat(dir)
			if err == nil && info.IsDir() {
				break
			}
			parent := filepath.Dir(dir)
			if parent == dir {
				return nil, fmt.Errorf("isolated replay cannot find a scratch mount for %s", path)
			}
			dir = parent
		}
		resolved, err := filepath.EvalSymlinks(dir)
		if err != nil || resolved != dir {
			return nil, fmt.Errorf("isolated replay refuses symbolic scratch mount: %s", dir)
		}
		_, inTemp := relativeWithin(os.TempDir(), dir)
		if !inTemp && !insideWorkspaceCache(dir) {
			return nil, fmt.Errorf("isolated replay refuses scratch outside cache or temp: %s", dir)
		}
		if _, hidden := relativeWithin(dir, p.root); hidden {
			return nil, fmt.Errorf("isolated replay scratch mount hides replay data: %s", dir)
		}
		if _, hidden := relativeWithin(dir, p.imageRoot); hidden {
			return nil, fmt.Errorf("isolated replay scratch mount hides image: %s", dir)
		}
		roots = append(roots, dir)
	}
	sort.Slice(roots, func(i, j int) bool { return len(roots[i]) < len(roots[j]) })
	var unique []string
	for _, root := range roots {
		covered := false
		for _, existing := range unique {
			if _, ok := relativeWithin(existing, root); ok {
				covered = true
				break
			}
		}
		if !covered {
			unique = append(unique, root)
		}
	}
	return unique, nil
}
