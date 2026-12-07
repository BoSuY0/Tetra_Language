package compiler

import (
	"bytes"
	"fmt"
	"regexp"

	"tetra_language/compiler/internal/entryledger"
	"tetra_language/compiler/internal/frontend"
)

// PlanTestFile replaces a test-bearing source file with callable test functions.
// The caller puts the replacement in a separate physical source root.
func PlanTestFile(
	src []byte, filename, fallbackModule string, first int, filter *regexp.Regexp, bench bool,
) (moduleName string, replacement []byte, cases []TestRunnerSource, err error) {
	entryledger.Unrecordable("PlanTestFile", "entry replay is not implemented")
	// Most sources have no test declarations. Send these through the normal module loader only
	// when the test binary imports them. This also avoids parsing unrelated examples twice.
	keyword := []byte("test")
	if bench {
		keyword = []byte("bench")
	}
	if !bytes.Contains(src, keyword) {
		return "", nil, nil, nil
	}
	file, err := frontend.ParseFile(src, filename)
	if err != nil {
		return "", nil, nil, err
	}
	moduleName = file.Module
	if moduleName == "" {
		moduleName = fallbackModule
	}
	var selected []*frontend.TestDecl
	var p sourcePrinter
	for i, test := range file.Tests {
		if test.Benchmark == bench && filter.MatchString(test.Name) {
			selected = append(selected, test)
			name := fmt.Sprintf("__tetra_test_%d_%s", first+len(cases), sanitizeTestName(test.Name))
			cases = append(cases, TestRunnerSource{
				Name: test.Name, Filename: filename, Index: i, FunctionName: name, Line: test.At.Line,
			})
		}
	}
	if len(cases) == 0 {
		return moduleName, nil, nil, nil
	}
	public := interfaceUsesExplicitPublic(file)
	base := *file
	base.Module, base.Tests = moduleName, nil
	if file.Module == "" {
		base.Funcs = testRunnerReachableFunctions(file, selected...)
	} else {
		base.Funcs = nil
		for _, fn := range file.Funcs {
			if fn.Name != "main" {
				base.Funcs = append(base.Funcs, fn)
			}
		}
	}
	p.file(&base)
	for i, test := range selected {
		p.b.WriteByte('\n')
		name := cases[i].FunctionName
		if public {
			p.b.WriteString("pub ")
		}
		fmt.Fprintf(&p.b, "func %s(__tetra_iterations: Int) -> Int\n%s:\n",
			name, testRunnerUsesClause())
		p.testFunction = name
		indent := 1
		if bench {
			p.line(1, "var __tetra_i: Int = 0")
			p.line(1, "while __tetra_i < __tetra_iterations:")
			indent++
		}
		for _, stmt := range test.Body {
			p.stmt(stmt, indent)
		}
		if bench {
			p.line(indent, "__tetra_i = __tetra_i + 1")
		}
		p.line(1, "return 0")
	}
	return moduleName, p.b.Bytes(), cases, nil
}
