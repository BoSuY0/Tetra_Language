package main

import (
	"bytes"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"tetra_language/cli/internal/cmd/testrun"
	"tetra_language/compiler"
	ctarget "tetra_language/compiler/target"
)

func (cli cliInvocation) runDocExamples(paths []string) error {
	examples, err := compiler.DocExamples(paths)
	if err != nil || len(examples) == 0 {
		return err
	}
	triple, runnable := hostTarget()
	if !runnable {
		return fmt.Errorf("cannot execute doctests on this host")
	}
	target, err := ctarget.Parse(triple)
	if err != nil {
		return err
	}
	for _, example := range examples {
		if err := cli.runDocExample(example, target); err != nil {
			return fmt.Errorf("%s:%d: doctest failed: %w", example.Filename, example.Line, err)
		}
	}
	return nil
}

func (cli cliInvocation) runDocExample(example compiler.DocExample, target ctarget.Target) error {
	absolute, err := filepath.Abs(example.Filename)
	if err != nil {
		return err
	}
	root := filepath.Dir(absolute)
	project, err := discoverCLIProject(root)
	if err != nil {
		return err
	}
	if project != nil && project.Found {
		root = project.Root
	} else {
		project = nil
	}
	pkg := packageTests{root: root, project: project}
	if example.Program {
		return cli.runDocProgram(example, pkg, target)
	}
	raw, err := os.ReadFile(absolute)
	if err != nil {
		return err
	}
	name := fmt.Sprintf("documentation example at line %d", example.Line)
	var test bytes.Buffer
	test.Write(raw)
	fmt.Fprintf(&test, "\n\ntest %q:\n", name)
	for _, line := range strings.Split(strings.TrimSpace(example.Source), "\n") {
		fmt.Fprintln(&test, "    "+line)
	}
	filter := regexp.MustCompile("^" + regexp.QuoteMeta(name) + "$")
	mod, source, cases, err := compiler.PlanTestFile(test.Bytes(), example.Filename,
		"__tetra_doc_example", 0, filter, false)
	if err != nil {
		return err
	}
	if len(cases) != 1 {
		return fmt.Errorf("expected one compiled documentation example")
	}
	pkg.files = []packageTestFile{{absolute, mod, source, cases}}
	pkg.count = len(cases)
	var output bytes.Buffer
	results, err := cli.executeTestPackage(&pkg, packageTestOptions{
		target: target, iterations: 1, jobs: 1, timeout: 30 * time.Second,
	}, io.Discard, &output)
	if err != nil {
		return err
	}
	if !results[0].Passed {
		return fmt.Errorf("%s", output.String())
	}
	return nil
}

func (cli cliInvocation) runDocProgram(
	example compiler.DocExample, pkg packageTests, target ctarget.Target,
) error {
	parent := filepath.Join(pkg.root, ".tetra_cache", "doc")
	if err := os.MkdirAll(parent, 0o700); err != nil {
		return err
	}
	dir, err := os.MkdirTemp(parent, "example-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(dir)
	module := modulePathFromSource([]byte(example.Source))
	if module == "" {
		module = "__tetra_doc_example"
	}
	entry := filepath.Join(dir, moduleRelPath(module))
	if err := os.MkdirAll(filepath.Dir(entry), 0o700); err != nil {
		return err
	}
	if err := os.WriteFile(entry, []byte(example.Source), 0o600); err != nil {
		return err
	}
	opt, err := pkg.buildOptions(target.Triple)
	if err != nil {
		return err
	}
	opt.ProjectRoot, opt.PrimaryModuleOverrides = dir, true
	output := filepath.Join(dir, "doctest"+target.ExeExt)
	if _, err := cli.buildProjectFile(entry, output, target.Triple, opt, pkg.project); err != nil {
		return err
	}
	run := testrun.Invoke(output, pkg.root, 30*time.Second, 0, 1, false, nil)
	if run.Err != nil || run.Code != 0 {
		return fmt.Errorf("program exited with code %d (%v)\n%s%s",
			run.Code, run.Err, run.Stdout, run.Stderr)
	}
	return nil
}
