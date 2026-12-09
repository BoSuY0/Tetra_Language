package driver

import (
	"fmt"
	"regexp"
	"sort"
	"strings"
	"tetra_language/compiler/driver/entryledger"
	"tetra_language/compiler/frontend/syntax"
)

type TestRunnerSource struct {
	Name         string
	Filename     string
	Index        int
	FunctionName string
	Line         int
	Source       []byte
}

type TestRunnerResult struct {
	Name         string `json:"name"`
	Filename     string `json:"filename"`
	Index        int    `json:"index"`
	FunctionName string `json:"function_name"`
	ExitCode     int    `json:"exit_code"`
	Passed       bool   `json:"passed"`
	DurationMS   int64  `json:"duration_ms"`
	Error        string `json:"error,omitempty"`
}

type TestRunnerFileReport struct {
	Filename   string `json:"filename"`
	Total      int    `json:"total"`
	Passed     int    `json:"passed"`
	Failed     int    `json:"failed"`
	DurationMS int64  `json:"duration_ms"`
}

type TestRunnerReport struct {
	Total      int                    `json:"total"`
	Passed     int                    `json:"passed"`
	Failed     int                    `json:"failed"`
	Target     string                 `json:"target,omitempty"`
	DurationMS int64                  `json:"duration_ms"`
	Files      []TestRunnerFileReport `json:"files"`
	Results    []TestRunnerResult     `json:"results"`
}

func TestRunnerSources(src []byte, filename string) ([]TestRunnerSource, error) {
	entryledger.Unrecordable("TestRunnerSources", "entry replay is not implemented")
	file, err := frontend.ParseFile(src, filename)
	if err != nil {
		return nil, err
	}
	out := make([]TestRunnerSource, 0, len(file.Tests))
	for i, test := range file.Tests {
		if test.Benchmark {
			continue
		}
		var b strings.Builder
		baseSrc := testRunnerBaseSource(file, test)
		if baseSrc != "" {
			b.WriteString(baseSrc)
			b.WriteString("\n\n")
		}
		fnName := fmt.Sprintf("__tetra_test_%d_%s", i, sanitizeTestName(test.Name))
		b.WriteString("\nfunc ")
		b.WriteString(fnName)
		b.WriteString("() -> Int\n")
		b.WriteString(testRunnerUsesClause())
		b.WriteString(":\n")
		for _, stmt := range test.Body {
			writeTestStmt(&b, stmt, 1)
		}
		b.WriteString("    return 0\n\n")
		b.WriteString("func main() -> Int\n")
		b.WriteString(testRunnerUsesClause())
		b.WriteString(":\n")
		b.WriteString("    return ")
		b.WriteString(fnName)
		b.WriteString("()\n")
		out = append(out, TestRunnerSource{
			Name:         test.Name,
			Filename:     filename,
			Index:        i,
			FunctionName: fnName,
			Source:       []byte(b.String()),
		})
	}
	return out, nil
}

func testRunnerBaseSource(file *frontend.FileAST, test *frontend.TestDecl) string {
	base := *file
	base.Tests = nil
	base.Funcs = testRunnerReachableFunctions(file, test)
	var p sourcePrinter
	p.file(&base)
	return strings.TrimSpace(p.b.String())
}

type testRunnerFunctionReachability struct {
	module  string
	byName  map[string][]*frontend.FuncDecl
	reached map[*frontend.FuncDecl]bool
	queue   []*frontend.FuncDecl
}

func testRunnerReachableFunctions(
	file *frontend.FileAST,
	tests ...*frontend.TestDecl,
) []*frontend.FuncDecl {
	collector := testRunnerFunctionReachability{
		module:  file.Module,
		byName:  make(map[string][]*frontend.FuncDecl, len(file.Funcs)),
		reached: make(map[*frontend.FuncDecl]bool, len(file.Funcs)),
	}
	for _, fn := range file.Funcs {
		if fn == nil || fn.Name == "main" {
			continue
		}
		collector.byName[fn.Name] = append(collector.byName[fn.Name], fn)
	}
	collector.collectRetainedDeclarationReferences(file)
	for _, test := range tests {
		if test != nil {
			collector.collectStmts(test.Body)
		}
	}
	for index := 0; index < len(collector.queue); index++ {
		fn := collector.queue[index]
		for _, clause := range fn.SemanticClauses {
			collector.collectExpr(clause.Value)
		}
		collector.collectStmts(fn.Body)
	}
	reachable := make([]*frontend.FuncDecl, 0, len(collector.reached))
	for _, fn := range file.Funcs {
		if collector.reached[fn] {
			reachable = append(reachable, fn)
		}
	}
	return reachable
}

func (c *testRunnerFunctionReachability) reference(name string) {
	name = strings.TrimSpace(name)
	if c.module != "" {
		name = strings.TrimPrefix(name, c.module+".")
	}
	for _, fn := range c.byName[name] {
		if c.reached[fn] {
			continue
		}
		c.reached[fn] = true
		c.queue = append(c.queue, fn)
	}
}

func (c *testRunnerFunctionReachability) collectRetainedDeclarationReferences(
	file *frontend.FileAST,
) {
	for _, capsule := range file.Capsules {
		if capsule == nil {
			continue
		}
		for _, entry := range capsule.Entries {
			c.collectExpr(entry.Value)
		}
	}
	for _, global := range file.Globals {
		if global != nil {
			c.collectExpr(global.Init)
		}
	}
	for _, state := range file.States {
		if state == nil {
			continue
		}
		for _, field := range state.Fields {
			c.collectExpr(field.Init)
		}
	}
	for _, view := range file.Views {
		if view == nil {
			continue
		}
		for _, binding := range view.Bindings {
			c.collectExpr(binding.Value)
		}
		for _, command := range view.Commands {
			c.collectStmts(command.Body)
		}
		for _, style := range view.Styles {
			c.collectExpr(style.Value)
		}
		for _, accessibility := range view.Accessibility {
			c.collectExpr(accessibility.Value)
		}
	}
	for _, actor := range file.Actors {
		if actor == nil {
			continue
		}
		for _, field := range actor.Fields {
			c.collectExpr(field.Init)
		}
		for _, method := range actor.Methods {
			c.collectFunc(method)
		}
	}
	for _, extension := range file.Extensions {
		if extension == nil {
			continue
		}
		for _, method := range extension.Methods {
			c.collectFunc(method)
		}
	}
}

func (c *testRunnerFunctionReachability) collectFunc(fn *frontend.FuncDecl) {
	if fn == nil {
		return
	}
	for _, clause := range fn.SemanticClauses {
		c.collectExpr(clause.Value)
	}
	c.collectStmts(fn.Body)
}

func (c *testRunnerFunctionReachability) collectStmts(stmts []frontend.Stmt) {
	for _, stmt := range stmts {
		switch s := stmt.(type) {
		case *frontend.PrintStmt:
			c.collectExpr(s.Value)
		case *frontend.ReturnStmt:
			c.collectExpr(s.Value)
		case *frontend.ThrowStmt:
			c.collectExpr(s.Value)
		case *frontend.DeferStmt:
			c.collectStmts(s.Body)
		case *frontend.LetStmt:
			c.collectExpr(s.Value)
		case *frontend.AssignStmt:
			c.collectExpr(s.Target)
			c.collectExpr(s.Value)
			c.collectExpr(s.CompoundValue)
		case *frontend.IfStmt:
			c.collectExpr(s.Cond)
			c.collectStmts(s.Then)
			c.collectStmts(s.Else)
		case *frontend.IfLetStmt:
			c.collectExpr(s.Pattern)
			c.collectExpr(s.Value)
			c.collectStmts(s.Then)
			c.collectStmts(s.Else)
		case *frontend.WhileStmt:
			c.collectExpr(s.Cond)
			c.collectStmts(s.Body)
		case *frontend.ForRangeStmt:
			c.collectExpr(s.Start)
			c.collectExpr(s.End)
			c.collectExpr(s.Iterable)
			c.collectStmts(s.Body)
		case *frontend.MatchStmt:
			c.collectExpr(s.Value)
			for _, matchCase := range s.Cases {
				c.collectExpr(matchCase.Pattern)
				c.collectExpr(matchCase.Guard)
				c.collectStmts(matchCase.Body)
			}
		case *frontend.FreeStmt:
			c.collectExpr(s.Value)
		case *frontend.DropStmt:
			c.collectExpr(s.Value)
		case *frontend.UnsafeStmt:
			c.collectStmts(s.Body)
		case *frontend.IslandStmt:
			c.collectExpr(s.Size)
			c.collectStmts(s.Body)
		case *frontend.ExprStmt:
			c.collectExpr(s.Expr)
		case *frontend.ExpectStmt:
			c.collectExpr(s.Cond)
		}
	}
}

func (c *testRunnerFunctionReachability) collectExpr(expr frontend.Expr) {
	switch e := expr.(type) {
	case *frontend.IdentExpr:
		c.reference(e.Name)
	case *frontend.StringLitExpr:
		c.reference(string(e.Value))
	case *frontend.BinaryExpr:
		c.collectExpr(e.Left)
		c.collectExpr(e.Right)
	case *frontend.UnaryExpr:
		c.collectExpr(e.X)
	case *frontend.TryExpr:
		c.collectExpr(e.X)
	case *frontend.AwaitExpr:
		c.collectExpr(e.X)
	case *frontend.CallExpr:
		c.reference(e.Name)
		for _, arg := range e.Args {
			c.collectExpr(arg)
		}
	case *frontend.ClosureExpr:
		c.collectFunc(e.Decl)
	case *frontend.StructLitExpr:
		for _, field := range e.Fields {
			c.collectExpr(field.Value)
		}
	case *frontend.FieldAccessExpr:
		c.collectExpr(e.Base)
	case *frontend.IndexExpr:
		c.collectExpr(e.Base)
		c.collectExpr(e.Index)
	case *frontend.MatchExpr:
		c.collectExpr(e.Value)
		for _, matchCase := range e.Cases {
			c.collectExpr(matchCase.Pattern)
			c.collectExpr(matchCase.Guard)
			c.collectExpr(matchCase.Value)
		}
	case *frontend.CatchExpr:
		c.collectExpr(e.Call)
		for _, catchCase := range e.Cases {
			c.collectExpr(catchCase.Pattern)
			c.collectExpr(catchCase.Guard)
			c.collectExpr(catchCase.Value)
		}
	}
}

func testRunnerUsesClause() string {
	return "uses actors, alloc, capability, control, islands, io, link, mem, mmio, runtime"
}

func (s TestRunnerSource) Result(exitCode int, runErr error) TestRunnerResult {
	entryledger.Unrecordable("TestRunnerSource.Result", "entry replay is not implemented")
	return s.ResultWithDuration(exitCode, runErr, 0)
}

func (s TestRunnerSource) ResultWithDuration(
	exitCode int,
	runErr error,
	durationMS int64,
) TestRunnerResult {
	entryledger.Unrecordable("TestRunnerSource.ResultWithDuration", "entry replay is not implemented")
	result := TestRunnerResult{
		Name:         s.Name,
		Filename:     s.Filename,
		Index:        s.Index,
		FunctionName: s.FunctionName,
		ExitCode:     exitCode,
		Passed:       exitCode == 0 && runErr == nil,
		DurationMS:   durationMS,
	}
	if runErr != nil {
		result.Error = runErr.Error()
	} else if exitCode != 0 {
		result.Error = fmt.Sprintf("exit code %d", exitCode)
	}
	return result
}

func NewTestRunnerReport(results []TestRunnerResult) TestRunnerReport {
	entryledger.Unrecordable("NewTestRunnerReport", "entry replay is not implemented")
	report := TestRunnerReport{
		Total:   len(results),
		Files:   []TestRunnerFileReport{},
		Results: append([]TestRunnerResult{}, results...),
	}
	sort.SliceStable(report.Results, func(i, j int) bool {
		if report.Results[i].Filename != report.Results[j].Filename {
			return report.Results[i].Filename < report.Results[j].Filename
		}
		return report.Results[i].Index < report.Results[j].Index
	})
	byFile := map[string]*TestRunnerFileReport{}
	for _, result := range results {
		if result.Passed {
			report.Passed++
		} else {
			report.Failed++
		}
		report.DurationMS += result.DurationMS
		file := byFile[result.Filename]
		if file == nil {
			file = &TestRunnerFileReport{Filename: result.Filename}
			byFile[result.Filename] = file
		}
		file.Total++
		file.DurationMS += result.DurationMS
		if result.Passed {
			file.Passed++
		} else {
			file.Failed++
		}
	}
	filenames := make([]string, 0, len(byFile))
	for filename := range byFile {
		filenames = append(filenames, filename)
	}
	sort.Strings(filenames)
	for _, filename := range filenames {
		report.Files = append(report.Files, *byFile[filename])
	}
	return report
}

func NewTestRunnerReportForTarget(
	results []TestRunnerResult,
	target string,
) TestRunnerReport {
	entryledger.Unrecordable("NewTestRunnerReportForTarget", "entry replay is not implemented")
	report := NewTestRunnerReport(results)
	report.Target = strings.TrimSpace(target)
	return report
}

func writeTestStmt(b *strings.Builder, stmt frontend.Stmt, indent int) {
	prefix := strings.Repeat(" ", indent*4)
	switch s := stmt.(type) {
	case *frontend.ExpectStmt:
		b.WriteString(prefix)
		b.WriteString("if ")
		b.WriteString(formatTestExpr(s.Cond))
		b.WriteString(":\n")
		b.WriteString(prefix)
		b.WriteString("    let __ok: Int = 0\n")
		b.WriteString(prefix)
		b.WriteString("else:\n")
		b.WriteString(prefix)
		b.WriteString("    return 1\n")
	default:
		var p sourcePrinter
		p.stmt(stmt, indent)
		b.WriteString(p.b.String())
	}
}

func formatTestExpr(expr frontend.Expr) string {
	var p sourcePrinter
	return p.formatExpr(expr)
}

var nonTestNameChar = regexp.MustCompile(`[^A-Za-z0-9_]+`)

func sanitizeTestName(name string) string {
	clean := nonTestNameChar.ReplaceAllString(name, "_")
	clean = strings.Trim(clean, "_")
	if clean == "" {
		return "case"
	}
	if clean[0] >= '0' && clean[0] <= '9' {
		return "case_" + clean
	}
	return clean
}
