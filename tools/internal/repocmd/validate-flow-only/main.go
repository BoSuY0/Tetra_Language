package command

import (
	"bufio"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
)

type flowIssue struct {
	Path    string
	Line    int
	Column  int
	Message string
}

// Keep these boundaries aligned with docs/spec/flow/flow_syntax_v1.md.
var legacyPatterns = []struct {
	re      *regexp.Regexp
	message string
}{
	{
		regexp.MustCompile(`^\s*(fun|fn)\b.*\{\s*$`),
		"legacy function syntax; use Flow 'func name(...) -> Type:'",
	},
	{
		regexp.MustCompile(`^\s*if\s*\(.*\)\s*\{\s*$`),
		"legacy braced if syntax; use Flow 'if condition:'",
	},
	{
		regexp.MustCompile(`^\s*while\s*\(.*\)\s*\{\s*$`),
		"legacy braced while syntax; use Flow 'while condition:'",
	},
	{
		regexp.MustCompile(`^\s*unsafe\s*\{\s*$`),
		"legacy braced unsafe syntax; use Flow 'unsafe:'",
	},
	{
		regexp.MustCompile(`^\s*island\s*\(.*\)\s+as\s+\w+\s*\{\s*$`),
		"legacy braced island syntax; use Flow 'island(size) as name:'",
	},
	{
		regexp.MustCompile(`^\s*test\b.*\{\s*$`),
		"legacy braced test syntax; use Flow 'test \"name\":'",
	},
}

var inlineStructLiteralPattern = regexp.MustCompile(
	`\b[A-Za-z_][A-Za-z0-9_.]*\s*\{[^{}]*\}`,
)

func main() {
	os.Exit(runFlowOnly(os.Args[1:], os.Stdout, os.Stderr))
}

func runFlowOnly(paths []string, stdout, stderr io.Writer) int {
	machine := len(paths) >= 2 && paths[0] == "--result-json" && paths[1] == "--"
	if machine {
		paths = paths[2:]
	}
	if len(paths) == 0 {
		if machine {
			_ = writeFlowResult(stdout, nil, false)
		} else {
			fmt.Fprintln(stderr, "usage: validate-flow-only <file-or-dir>...")
		}
		return 2
	}
	issues, err := validatePaths(paths)
	if machine {
		if writeFlowResult(stdout, issues, err == nil) != nil {
			return 2
		}
		if err != nil || len(issues) > 0 {
			return 1
		}
		return 0
	}
	if err != nil {
		fmt.Fprintln(stderr, err)
		return 1
	}
	if len(issues) > 0 {
		for _, issue := range issues {
			fmt.Fprintf(
				stderr,
				"%s:%d:%d: %s\n",
				issue.Path,
				issue.Line,
				issue.Column,
				issue.Message,
			)
		}
		return 1
	}
	return 0
}

func validatePaths(paths []string) ([]flowIssue, error) {
	var files []string
	for _, path := range paths {
		info, err := os.Stat(path)
		if err != nil {
			return nil, err
		}
		if !info.IsDir() {
			if isTetraSourceFile(path) {
				files = append(files, path)
			}
			continue
		}
		if err := filepath.WalkDir(path, func(p string, d os.DirEntry, err error) error {
			if err != nil {
				return err
			}
			if d.IsDir() {
				name := d.Name()
				if strings.HasPrefix(name, ".") && p != path {
					return filepath.SkipDir
				}
				return nil
			}
			if isTetraSourceFile(p) {
				files = append(files, p)
			}
			return nil
		}); err != nil {
			return nil, err
		}
	}
	sort.Strings(files)

	var issues []flowIssue
	for _, file := range files {
		fileIssues, err := validateFile(file)
		issues = append(issues, fileIssues...)
		if err != nil {
			return issues, err
		}
	}
	return issues, nil
}

func isTetraSourceFile(path string) bool {
	base := filepath.Base(path)
	if base == "Capsule.t4" || base == "Tetra.capsule" {
		return false
	}
	switch strings.ToLower(filepath.Ext(path)) {
	case ".t4", ".tetra":
		return true
	default:
		return false
	}
}

func validateFile(path string) ([]flowIssue, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()

	var issues []flowIssue
	scanner := bufio.NewScanner(f)
	lineNo := 0
	for scanner.Scan() {
		lineNo++
		line := scanner.Text()
		code := stripStringsAndLineComment(line)
		braceScan := stripInlineStructLiterals(code)
		trimmed := strings.TrimSpace(code)
		if trimmed == "" {
			continue
		}
		for _, pattern := range legacyPatterns {
			if pattern.re.MatchString(trimmed) || pattern.re.MatchString(code) {
				issues = append(
					issues,
					flowIssue{
						Path:    path,
						Line:    lineNo,
						Column:  firstCodeColumn(line),
						Message: pattern.message,
					},
				)
			}
		}
		if strings.HasSuffix(trimmed, ";") {
			issues = append(
				issues,
				flowIssue{
					Path:    path,
					Line:    lineNo,
					Column:  strings.LastIndex(code, ";") + 1,
					Message: "trailing semicolon; Flow syntax is semicolon-free",
				},
			)
		}
		if col := strings.Index(code, "\t"); col >= 0 {
			issues = append(
				issues,
				flowIssue{
					Path:    path,
					Line:    lineNo,
					Column:  col + 1,
					Message: "tabs are not supported in Flow indentation",
				},
			)
		}
		if col := strings.Index(braceScan, "{"); col >= 0 {
			issues = append(
				issues,
				flowIssue{
					Path:    path,
					Line:    lineNo,
					Column:  col + 1,
					Message: "legacy brace token; Flow syntax uses indentation blocks",
				},
			)
		}
		if col := strings.Index(braceScan, "}"); col >= 0 {
			issues = append(
				issues,
				flowIssue{
					Path:    path,
					Line:    lineNo,
					Column:  col + 1,
					Message: "legacy brace token; Flow syntax uses indentation blocks",
				},
			)
		}
	}
	return issues, scanner.Err()
}

func stripStringsAndLineComment(line string) string {
	var out strings.Builder
	out.Grow(len(line))
	inString := false
	escaped := false
	for i := 0; i < len(line); i++ {
		ch := line[i]
		if !inString && ch == '/' && i+1 < len(line) && line[i+1] == '/' {
			break
		}
		if inString {
			if escaped {
				escaped = false
				out.WriteByte(' ')
				continue
			}
			if ch == '\\' {
				escaped = true
				out.WriteByte(' ')
				continue
			}
			if ch == '"' {
				inString = false
			}
			out.WriteByte(' ')
			continue
		}
		if ch == '"' {
			inString = true
			out.WriteByte(' ')
			continue
		}
		out.WriteByte(ch)
	}
	return out.String()
}

func stripInlineStructLiterals(line string) string {
	return inlineStructLiteralPattern.ReplaceAllStringFunc(line, func(m string) string {
		return strings.Repeat(" ", len(m))
	})
}

func firstCodeColumn(line string) int {
	for i, r := range line {
		if r != ' ' && r != '\t' {
			return i + 1
		}
	}
	return 1
}

// Main runs this tool with the selected command arguments.
func Main() { main() }
