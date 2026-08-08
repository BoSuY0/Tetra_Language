package repohealth

import (
	"bytes"
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"unicode/utf8"
)

type FileMetrics struct {
	Bytes           int64 `json:"bytes"`
	PhysicalLines   int   `json:"physical_lines"`
	MaxLineLength   int   `json:"max_line_length"`
	P95LineLength   int   `json:"p95_line_length"`
	OverLimitLines  int   `json:"over_limit_lines"`
	ManualIgnores   int   `json:"manual_ignores"`
	NonBlankLines   int   `json:"nonblank_lines"`
	ApproxSourceLOC int   `json:"approx_source_loc"`
}

type FunctionMetric struct {
	Path      string `json:"path"`
	Name      string `json:"name"`
	StartLine int    `json:"start_line"`
	EndLine   int    `json:"end_line"`
	Span      int    `json:"span"`
	IsTest    bool   `json:"is_test"`
}

func MeasureTextFile(path string, maxLineLength int) (FileMetrics, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return FileMetrics{}, err
	}
	return MeasureText(raw, maxLineLength), nil
}

func MeasureText(raw []byte, maxLineLength int) FileMetrics {
	lines := bytes.Split(raw, []byte{'\n'})
	if len(lines) > 0 && len(lines[len(lines)-1]) == 0 {
		lines = lines[:len(lines)-1]
	}

	var lengths []int
	metrics := FileMetrics{Bytes: int64(len(raw))}
	for _, rawLine := range lines {
		line := strings.TrimSuffix(string(rawLine), "\r")
		length := utf8.RuneCountInString(line)
		lengths = append(lengths, length)
		metrics.PhysicalLines++
		if strings.TrimSpace(line) != "" {
			metrics.NonBlankLines++
		}
		if length > metrics.MaxLineLength {
			metrics.MaxLineLength = length
		}
		if maxLineLength > 0 && length > maxLineLength {
			metrics.OverLimitLines++
		}
		if strings.Contains(line, "line-length: ignore") {
			metrics.ManualIgnores++
		}
	}
	metrics.P95LineLength = PercentileInt(lengths, 95)
	metrics.ApproxSourceLOC = metrics.NonBlankLines
	return metrics
}

func PercentileInt(values []int, pct int) int {
	if len(values) == 0 {
		return 0
	}
	ordered := append([]int(nil), values...)
	sort.Ints(ordered)
	index := (pct*len(ordered) + 99) / 100
	if index < 1 {
		index = 1
	}
	if index > len(ordered) {
		index = len(ordered)
	}
	return ordered[index-1]
}

func GoFunctions(path string, rel string) ([]FunctionMetric, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	return GoFunctionsFromSource(raw, rel)
}

func GoFunctionsFromSource(src []byte, rel string) ([]FunctionMetric, error) {
	fset := token.NewFileSet()
	file, err := parser.ParseFile(fset, rel, src, parser.ParseComments)
	if err != nil {
		return nil, err
	}
	var functions []FunctionMetric
	for _, decl := range file.Decls {
		fn, ok := decl.(*ast.FuncDecl)
		if !ok {
			continue
		}
		start := fset.Position(fn.Pos()).Line
		end := fset.Position(fn.End()).Line
		name := fn.Name.Name
		functions = append(functions, FunctionMetric{
			Path:      NormalizeRelativePath(rel),
			Name:      name,
			StartLine: start,
			EndLine:   end,
			Span:      end - start + 1,
			IsTest:    isGoTestFunction(rel, name),
		})
	}
	return functions, nil
}

func isGoTestFunction(rel string, name string) bool {
	if !strings.HasSuffix(filepath.Base(rel), "_test.go") {
		return false
	}
	return strings.HasPrefix(name, "Test") ||
		strings.HasPrefix(name, "Benchmark") ||
		strings.HasPrefix(name, "Fuzz") ||
		strings.HasPrefix(name, "Example")
}
