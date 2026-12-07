package compiler

import (
	"fmt"
	"os"
	"strings"

	"tetra_language/compiler/internal/frontend"
)

// SourceDocAt returns the /// comment directly above a declaration (one-based line).
func SourceDocAt(src []byte, line int) string {
	lines := strings.Split(string(src), "\n")
	if line <= 1 || line > len(lines)+1 {
		return ""
	}
	end := line - 1
	for end > 0 && strings.HasPrefix(strings.TrimSpace(lines[end-1]), "@") {
		end--
	}
	start := end
	for start > 0 {
		if _, doc := docLine(lines[start-1]); !doc {
			break
		}
		start--
	}
	var parts []string
	for _, value := range lines[start:end] {
		text, _ := docLine(value)
		parts = append(parts, text)
	}
	return strings.Join(parts, "\n")
}

func docLine(line string) (string, bool) {
	text, ok := strings.CutPrefix(strings.TrimSpace(line), "///")
	return strings.TrimPrefix(text, " "), ok
}

type DocExample struct {
	Filename string
	Line     int
	Source   string
	Program  bool
}

// DocExamples extracts language examples from fenced /// documentation blocks.
func DocExamples(paths []string) ([]DocExample, error) {
	files, err := collectDocFiles(paths)
	if err != nil {
		return nil, err
	}
	var examples []DocExample
	for _, path := range files {
		raw, err := os.ReadFile(path)
		if err != nil {
			return nil, err
		}
		var source []string
		start := 0
		for index, line := range strings.Split(string(raw), "\n") {
			text, doc := docLine(line)
			if start != 0 {
				if !doc {
					return nil, fmt.Errorf("%s:%d: unterminated Tetra doctest", path, start)
				}
				if strings.TrimSpace(text) == "```" {
					snippet := strings.Join(source, "\n") + "\n"
					file, _ := frontend.ParseFile([]byte(snippet), path)
					program := false
					if file != nil {
						for _, fn := range file.Funcs {
							program = program || fn.Name == "main"
						}
					}
					examples = append(examples, DocExample{path, start + 1, snippet, program})
					start, source = 0, nil
				} else {
					source = append(source, text)
				}
			} else if doc && strings.TrimSpace(text) == "```tetra" {
				start = index + 1
			}
		}
		if start != 0 {
			return nil, fmt.Errorf("%s:%d: unterminated Tetra doctest", path, start)
		}
	}
	return examples, nil
}
