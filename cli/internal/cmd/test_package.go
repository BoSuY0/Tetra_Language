package cmd

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"time"

	"tetra_language/cli/internal/cmd/test"
	"tetra_language/compiler"
	ctarget "tetra_language/compiler/target"
)

type packageTestFile struct {
	path, module string
	source       []byte
	cases        []compiler.TestRunnerSource
}

type packageTests struct {
	root    string
	project *cliProjectContext
	files   []packageTestFile
	count   int
}

type packageTestOptions struct {
	target     ctarget.Target
	filter     *regexp.Regexp
	jobs       int
	timeout    time.Duration
	nocapture  bool
	bench      bool
	iterations int
	textReport bool
	useLegacy  bool
}

func planPackageTests(
	files []string, discovered *cliProjectContext, opt packageTestOptions,
) ([]*packageTests, error) {
	groups := map[string]*packageTests{}
	projects := map[string]*cliProjectContext{}
	if discovered != nil {
		projects[discovered.Root] = discovered
	}
	for _, path := range files {
		abs, err := filepath.Abs(path)
		if err != nil {
			return nil, err
		}
		raw, err := os.ReadFile(abs)
		if err != nil {
			return nil, err
		}
		module := modulePathFromSource(raw)
		root := filepath.Dir(abs)
		_, projectRoot, projectFound, err := findProjectCapsule(root)
		if err != nil {
			return nil, err
		}
		if projectFound {
			root = projectRoot
		} else if module != "" {
			if loose, err := moduleRootFromEntry(primaryTestFile(abs), module); err == nil {
				root = loose
			}
		}
		group := groups[root]
		if group == nil {
			group = &packageTests{root: root}
		}
		fallback := fmt.Sprintf("__tetra_test_module_%d", len(group.files))
		module, source, cases, err := compiler.PlanTestFile(raw, path, fallback,
			group.count, opt.filter, opt.bench)
		if err != nil {
			return nil, err
		}
		if len(cases) == 0 {
			continue
		}
		if projectFound {
			p := projects[projectRoot]
			if p == nil {
				p, err = discoverCLIProject(projectRoot)
				if err != nil {
					return nil, err
				}
				projects[projectRoot] = p
			}
			if module == fallback || fileModuleMatchesProjectSourceRoots(primaryTestFile(abs), module, p) {
				group.project = p
			} else {
				// Legacy examples declare a repository-relative module, outside capsule source roots.
				loose, err := moduleRootFromEntry(primaryTestFile(abs), module)
				if err != nil {
					return nil, err
				}
				key := root + "\x00" + loose
				group = groups[key]
				if group == nil {
					group = &packageTests{root: loose}
				}
				module, source, cases, err = compiler.PlanTestFile(raw, path, fallback,
					group.count, opt.filter, opt.bench)
				if err != nil {
					return nil, err
				}
				root = key
			}
		}
		group.files = append(group.files, packageTestFile{abs, module, source, cases})
		group.count += len(cases)
		groups[root] = group
	}
	keys := make([]string, 0, len(groups))
	for key := range groups {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	out := make([]*packageTests, 0, len(keys))
	for _, key := range keys {
		out = append(out, groups[key])
	}
	return out, nil
}

func primaryTestFile(path string) string {
	dir := filepath.Dir(path)
	if stem, fragment := strings.CutSuffix(filepath.Base(dir), ".parts"); fragment {
		return filepath.Join(filepath.Dir(dir), stem+filepath.Ext(path))
	}
	return path
}

func (cli cliInvocation) executeTestPackage(
	pkg *packageTests, opt packageTestOptions, stdout, stderr io.Writer,
) ([]compiler.TestRunnerResult, error) {
	if err := validateDiscoveredProjectLock(pkg.project, opt.target.Triple); err != nil {
		return nil, err
	}
	buildOptions, err := pkg.buildOptions(opt.target.Triple)
	if err != nil {
		return nil, err
	}
	cache := filepath.Join(pkg.root, ".tetra_cache", "test")
	if err := os.MkdirAll(cache, 0o700); err != nil {
		return nil, err
	}
	stage, err := os.MkdirTemp(cache, "run-")
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(stage)
	if err := stageTestFiles(stage, pkg.files); err != nil {
		return nil, err
	}
	useSelector := opt.target.Triple == "linux-x64"
	if !useSelector && pkg.count > 1 {
		return nil, fmt.Errorf("multiple source tests per package require the linux-x64 runner")
	}
	entry := filepath.Join(stage, "__tetra_package_test.t4")
	source, cases := pkg.testEntry(useSelector, opt.iterations)
	if err := os.WriteFile(entry, []byte(source), 0o600); err != nil {
		return nil, err
	}
	buildOptions.ProjectRoot = stage
	buildOptions.PrimaryModuleOverrides = true
	out := filepath.Join(stage, "runner"+opt.target.ExeExt)
	_, err = cli.buildProjectFile(entry, out, opt.target.Triple, buildOptions, pkg.project)
	if err != nil {
		return nil, err
	}
	var legacy func(string, io.Writer, io.Writer) int
	if opt.useLegacy && !useSelector {
		legacy = cli.deps.execNativeProgram
	}
	workDir := cli.workDir
	if pkg.project != nil {
		workDir = pkg.project.Root
	}
	executions := testrun.Run(len(cases), opt.jobs, func(i int) testrun.Execution {
		return testrun.Invoke(out, workDir, opt.timeout, i, opt.iterations, useSelector, legacy)
	})
	results := make([]compiler.TestRunnerResult, len(cases))
	for i, test := range cases {
		run := executions[i]
		result := test.ResultWithDuration(run.Code, run.Err, elapsedMillis(run.Duration))
		results[i] = result
		log := stdout
		if !opt.textReport {
			log = stderr
		}
		if !result.Passed || opt.nocapture {
			_, _ = log.Write(run.Stdout)
			_, _ = stderr.Write(run.Stderr)
		}
		if result.Passed && opt.bench && opt.textReport {
			fmt.Fprintf(stdout, "BENCH %s: %d iterations, %d ns/op (includes process startup)\n",
				test.Name, opt.iterations, run.Duration.Nanoseconds()/int64(opt.iterations))
		} else if result.Passed && opt.textReport {
			fmt.Fprintf(stdout, "PASS %s\n", test.Name)
		} else if !result.Passed {
			fmt.Fprintf(log, "FAIL %s (%s)\n", test.Name, result.Error)
			if !strings.Contains(string(run.Stdout)+string(run.Stderr), "stacktrace") {
				fmt.Fprintf(log, "test entry: %s (%s:%d)\n", test.FunctionName, test.Filename, test.Line)
			}
		}
	}
	return results, nil
}

func (pkg *packageTests) buildOptions(target string) (compiler.BuildOptions, error) {
	opt := compiler.BuildOptions{Jobs: 1}
	if pkg.project != nil {
		p := pkg.project
		opt.Capsule = rootCapsule(p.Manifest)
		opt.DependencyRoots = append(opt.DependencyRoots, compiler.ModuleRoot{
			Root: p.Root, SourceRoots: p.SourceRoots,
		})
		opt.DependencyRoots = append(opt.DependencyRoots, p.DependencyRoots...)
		var err error
		opt.LinkObjectPaths, err = projectLinkObjects(p, target, nil)
		return opt, err
	}
	roots, err := appendProjectStdlibDependencyRoot(pkg.root, nil)
	opt.DependencyRoots = append([]compiler.ModuleRoot{{Root: pkg.root}}, roots...)
	return opt, err
}

func stageTestFiles(stage string, files []packageTestFile) error {
	staged := map[string][]byte{}
	seen := map[string]string{}
	for _, file := range files {
		primary := primaryTestFile(file.path)
		if previous, ok := seen[file.module]; ok && previous != primary {
			return fmt.Errorf("multiple sources declare test module %q", file.module)
		}
		path := filepath.Join(stage, moduleRelPath(file.module))
		if _, copied := seen[file.module]; !copied {
			if err := copyTestModule(staged, primary, path, primary != file.path); err != nil {
				return err
			}
			seen[file.module] = primary
		}
		if primary != file.path {
			path = testFragmentPath(path, file.path)
		}
		staged[path] = file.source
	}
	for path, raw := range staged {
		if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
			return err
		}
		if err := os.WriteFile(path, raw, 0o600); err != nil {
			return err
		}
	}
	return nil
}

func copyTestModule(staged map[string][]byte, primary, path string, copyPrimary bool) error {
	if copyPrimary {
		raw, err := os.ReadFile(primary)
		if err != nil {
			return err
		}
		staged[path] = raw
	}
	ext := filepath.Ext(primary)
	fragments, err := filepath.Glob(strings.TrimSuffix(primary, ext) + ".parts/*" + ext)
	if err != nil {
		return err
	}
	for _, fragment := range fragments {
		raw, err := os.ReadFile(fragment)
		if err != nil {
			return err
		}
		staged[testFragmentPath(path, fragment)] = raw
	}
	return nil
}

func testFragmentPath(primary, fragment string) string {
	dir := strings.TrimSuffix(primary, filepath.Ext(primary)) + ".parts"
	name := strings.TrimSuffix(filepath.Base(fragment), filepath.Ext(fragment))
	return filepath.Join(dir, name+".t4")
}

func (pkg *packageTests) testEntry(
	selector bool, iterations int,
) (string, []compiler.TestRunnerSource) {
	var src strings.Builder
	src.WriteString("module __tetra_package_test\n")
	if selector {
		src.WriteString("import lib.sys.linux as __tetra_linux\n")
	}
	var cases []compiler.TestRunnerSource
	aliases := map[string]string{}
	for i, file := range pkg.files {
		if aliases[file.module] == "" {
			aliases[file.module] = fmt.Sprintf("__m_%d", i)
			fmt.Fprintf(&src, "import %s as %s\n", file.module, aliases[file.module])
		}
	}
	src.WriteString("func main() -> Int\n")
	src.WriteString("uses actors, alloc, capability, control, islands, io, link, " +
		"mem, mmio, runtime:\n")
	if selector {
		src.WriteString(`    var selected: u32 = 0u32
    var iterations: u32 = 0u32
    unsafe:
        let buffer = __tetra_linux.mmap(0usize, 4096usize, 3u64, 34u64, -1i64, 0u64)
        if buffer < 0i64:
            return 125
        if __tetra_linux.read(0i64, buffer as *mut u8, 8usize) != 8i64:
            return 125
        let words = buffer as *const u32
        selected = words.read()
        iterations = words.offset(1isize).read()
        if __tetra_linux.munmap(buffer as usize, 4096usize) != 0i64:
            return 125
`)
	}
	for _, file := range pkg.files {
		for _, test := range file.cases {
			if selector {
				fmt.Fprintf(&src, "    if selected == %du32:\n", len(cases))
				fmt.Fprintf(&src, "        return %s.%s(iterations as Int)\n",
					aliases[file.module], test.FunctionName)
			} else {
				fmt.Fprintf(&src, "    return %s.%s(%d)\n", aliases[file.module], test.FunctionName, iterations)
			}
			cases = append(cases, test)
		}
	}
	if selector {
		src.WriteString("    return 125\n")
	}
	return src.String(), cases
}
