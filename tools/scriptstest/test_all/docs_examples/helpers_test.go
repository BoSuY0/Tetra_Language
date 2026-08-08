package docs_examples

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func repoRoot(t *testing.T) string {
	t.Helper()

	_, file, _, ok := runtime.Caller(0)
	if !ok {
		t.Fatal("runtime.Caller failed")
	}
	return filepath.Clean(filepath.Join(filepath.Dir(file), "..", "..", "..", ".."))
}

type examplesIndexRow struct {
	purpose  string
	target   string
	expected string
}

func examplesIndexRowsByPath(markdown string) map[string]examplesIndexRow {
	rows := map[string]examplesIndexRow{}
	var currentPath string
	for _, line := range strings.Split(markdown, "\n") {
		trimmed := strings.TrimSpace(line)
		if strings.HasPrefix(trimmed, "- Example: `") {
			currentPath = strings.TrimSuffix(strings.TrimPrefix(trimmed, "- Example: `"), "`")
			rows[currentPath] = examplesIndexRow{}
			continue
		}
		if currentPath != "" {
			row := rows[currentPath]
			switch {
			case strings.HasPrefix(trimmed, "- Purpose: "):
				row.purpose = strings.TrimPrefix(trimmed, "- Purpose: ")
			case strings.HasPrefix(trimmed, "- Target group: "):
				row.target = strings.TrimPrefix(trimmed, "- Target group: ")
			case strings.HasPrefix(trimmed, "- Expected behavior: "):
				row.expected = strings.TrimPrefix(trimmed, "- Expected behavior: ")
			case trimmed == "":
				currentPath = ""
				continue
			default:
				if strings.HasPrefix(trimmed, "- Example: ") || strings.HasPrefix(trimmed, "## ") {
					currentPath = ""
					continue
				}
				if row.purpose != "" && row.target == "" {
					row.purpose += " " + trimmed
				} else if row.expected != "" {
					row.expected += " " + trimmed
				}
			}
			rows[currentPath] = row
			continue
		}
		if !strings.HasPrefix(trimmed, "|") || strings.Contains(trimmed, "---") {
			continue
		}
		cols := splitMarkdownRow(trimmed)
		if len(cols) != 4 || strings.EqualFold(cols[0], "Example") {
			continue
		}
		path := strings.Trim(cols[0], "` ")
		if !strings.HasPrefix(path, "examples/") {
			continue
		}
		rows[path] = examplesIndexRow{
			purpose:  strings.TrimSpace(cols[1]),
			target:   strings.TrimSpace(cols[2]),
			expected: strings.TrimSpace(cols[3]),
		}
	}
	return rows
}

func splitMarkdownRow(line string) []string {
	line = strings.Trim(line, "|")
	parts := strings.Split(line, "|")
	out := make([]string, 0, len(parts))
	for _, part := range parts {
		out = append(out, strings.TrimSpace(part))
	}
	return out
}

func cheatsheetShellCommandsInSection(t *testing.T, path string, heading string) []string {
	t.Helper()
	return markdownShellCommandsInSection(t, path, heading)
}

func markdownShellCommandsInSection(t *testing.T, path string, heading string) []string {
	t.Helper()
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read markdown docs: %v", err)
	}
	var commands []string
	inSection := false
	inShellFence := false
	for _, line := range strings.Split(string(raw), "\n") {
		trimmed := strings.TrimSpace(line)
		if strings.HasPrefix(trimmed, "## ") {
			if inSection && trimmed != heading {
				break
			}
			inSection = trimmed == heading
			inShellFence = false
			continue
		}
		if !inSection {
			continue
		}
		if strings.HasPrefix(trimmed, "```") {
			if inShellFence {
				inShellFence = false
				continue
			}
			inShellFence = trimmed == "```sh" || trimmed == "```bash" || trimmed == "```shell"
			continue
		}
		if inShellFence && trimmed != "" && !strings.HasPrefix(trimmed, "#") {
			commands = append(commands, trimmed)
		}
	}
	if len(commands) == 0 {
		t.Fatalf("no shell commands found in markdown section %q", heading)
	}
	return commands
}

func cheatsheetEcoPackUnpackSnippet(t *testing.T, commands []string) []string {
	t.Helper()
	packIndex := -1
	validateIndex := -1
	for i, command := range commands {
		if packIndex < 0 && strings.Contains(command, "eco pack ") {
			packIndex = i
		}
		if packIndex >= 0 && strings.Contains(command, "validate-eco-unpack") {
			validateIndex = i
			break
		}
	}
	if packIndex < 0 {
		t.Fatal("cheatsheet missing eco pack docs example")
	}
	if validateIndex < 0 {
		t.Fatal("cheatsheet eco pack/unpack docs example missing validate-eco-unpack command")
	}
	start := packIndex
	if start > 0 && strings.HasPrefix(commands[start-1], "tmp_dir=") {
		start--
	}
	return commands[start : validateIndex+1]
}

func cheatsheetDocsExampleScript(commands []string) string {
	var script strings.Builder
	script.WriteString("set -euo pipefail\n")
	for _, command := range commands {
		if strings.HasPrefix(command, "./tetra ") {
			command = "go run ./cli/cmd/tetra " + strings.TrimPrefix(command, "./tetra ")
		}
		script.WriteString(command)
		script.WriteByte('\n')
	}
	return script.String()
}
