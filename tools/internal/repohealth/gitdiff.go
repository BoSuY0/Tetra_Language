package repohealth

import (
	"fmt"
	"os/exec"
	"regexp"
	"strconv"
	"strings"
)

var diffHunkRE = regexp.MustCompile(`^@@ -\d+(?:,\d+)? \+(\d+)(?:,\d+)? @@`)

type ChangedLine struct {
	Path string
	Line int
}

func ChangedLines(cwd string, fromRef string, roots []string) ([]ChangedLine, error) {
	args := []string{"-C", cwd, "diff", "--unified=0", "--no-ext-diff", fromRef, "--"}
	args = append(args, roots...)
	cmd := exec.Command("git", args...)
	raw, err := cmd.Output()
	if err != nil {
		if exitErr, ok := err.(*exec.ExitError); ok {
			return nil, fmt.Errorf("git diff: %s", strings.TrimSpace(string(exitErr.Stderr)))
		}
		return nil, fmt.Errorf("git diff: %w", err)
	}
	return ParseChangedLines(string(raw))
}

func ParseChangedLines(diff string) ([]ChangedLine, error) {
	var lines []ChangedLine
	currentPath := ""
	newLine := 0
	inHunk := false

	for _, raw := range strings.Split(diff, "\n") {
		switch {
		case strings.HasPrefix(raw, "+++ "):
			currentPath = parseDiffPath(strings.TrimPrefix(raw, "+++ "))
			inHunk = false
		case strings.HasPrefix(raw, "@@ "):
			match := diffHunkRE.FindStringSubmatch(raw)
			if match == nil {
				return nil, fmt.Errorf("parse diff hunk: %s", raw)
			}
			line, err := strconv.Atoi(match[1])
			if err != nil {
				return nil, fmt.Errorf("parse diff hunk line: %w", err)
			}
			newLine = line
			inHunk = true
		case inHunk && strings.HasPrefix(raw, "+") && !strings.HasPrefix(raw, "+++ "):
			if currentPath != "" {
				lines = append(lines, ChangedLine{Path: currentPath, Line: newLine})
			}
			newLine++
		case inHunk && strings.HasPrefix(raw, "-") && !strings.HasPrefix(raw, "--- "):
		case inHunk:
			newLine++
		}
	}
	return lines, nil
}

func parseDiffPath(raw string) string {
	if raw == "/dev/null" {
		return ""
	}
	raw = strings.TrimPrefix(raw, "b/")
	return NormalizeRelativePath(raw)
}
