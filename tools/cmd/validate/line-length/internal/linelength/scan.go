package linelength

import (
	"bufio"
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"time"
	"unicode/utf8"

	"tetra_language/tools/cmd/validate/line-length/internal/jsonline"
	"tetra_language/tools/internal/repohealth"
)

var (
	urlPattern                      = regexp.MustCompile(`https?://\S+`)
	generatedRoadmapSnapshotPattern = regexp.MustCompile(
		`^docs/contracts/release/v1-roadmap-[a-z0-9-]+\.v[1-9][0-9]*\.json$`,
	)
	checksumPattern = regexp.MustCompile(`(?i)\b(?:md5|sha1|sha256|sha512):[0-9a-f]{32,}\b`)
)

func scanLineLengths(
	cwd string,
	cfg lineConfig,
) ([]lineViolation, int, []manualIgnoreIssue, error) {
	var violations []lineViolation
	var manualIgnoreIssues []manualIgnoreIssue
	manualIgnores := 0
	files, err := repohealth.DiscoverFiles(cwd, repohealth.DiscoverConfig{
		Roots:        cfg.Roots,
		ExcludeDirs:  cfg.ExcludeDirs,
		ExcludePaths: cfg.ExcludePaths,
		IncludeFile: func(_ string, rel string) (bool, error) {
			return isMaintainedFile(rel, cfg), nil
		},
	})
	if err != nil {
		return nil, 0, nil, err
	}
	for _, file := range files {
		fileViolations, fileIgnores, fileIgnoreIssues, err := scanFile(
			file.AbsPath,
			file.RelPath,
			cfg,
		)
		if err != nil {
			return nil, 0, nil, err
		}
		manualIgnores += fileIgnores
		violations = append(violations, fileViolations...)
		manualIgnoreIssues = append(manualIgnoreIssues, fileIgnoreIssues...)
	}
	sortViolations(violations)
	sortManualIgnoreIssues(manualIgnoreIssues)
	return violations, manualIgnores, manualIgnoreIssues, nil
}

func scanChangedLineLengths(
	cwd string,
	cfg lineConfig,
	changedFrom string,
) ([]lineViolation, int, []manualIgnoreIssue, error) {
	changedLines, err := repohealth.ChangedLines(cwd, changedFrom, cfg.Roots)
	if err != nil {
		return nil, 0, nil, err
	}
	byPath := map[string]map[int]bool{}
	for _, changedLine := range changedLines {
		rel := repohealth.NormalizeRelativePath(changedLine.Path)
		if repohealth.HasPathPrefix(rel, cfg.ExcludePaths) || !isMaintainedFile(rel, cfg) {
			continue
		}
		if byPath[rel] == nil {
			byPath[rel] = map[int]bool{}
		}
		byPath[rel][changedLine.Line] = true
	}

	var paths []string
	for rel := range byPath {
		paths = append(paths, rel)
	}
	sort.Strings(paths)

	var violations []lineViolation
	var manualIgnoreIssues []manualIgnoreIssue
	manualIgnores := 0
	for _, rel := range paths {
		path := filepath.Join(cwd, filepath.FromSlash(rel))
		fileViolations, fileIgnores, fileIgnoreIssues, err := scanFileChanged(
			path,
			rel,
			cfg,
			byPath[rel],
		)
		if err != nil {
			return nil, 0, nil, err
		}
		manualIgnores += fileIgnores
		violations = append(violations, fileViolations...)
		manualIgnoreIssues = append(manualIgnoreIssues, fileIgnoreIssues...)
	}
	sortViolations(violations)
	sortManualIgnoreIssues(manualIgnoreIssues)
	return violations, manualIgnores, manualIgnoreIssues, nil
}

func scanFile(path, rel string, cfg lineConfig) ([]lineViolation, int, []manualIgnoreIssue, error) {
	return scanFileChanged(path, rel, cfg, nil)
}

func scanFileChanged(
	path string,
	rel string,
	cfg lineConfig,
	changedLines map[int]bool,
) ([]lineViolation, int, []manualIgnoreIssue, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, 0, nil, err
	}
	validJSONDocument, _ := jsonline.ClassifyDocument(raw, rel)
	if validJSONDocument {
		return nil, 0, nil, nil
	}

	var violations []lineViolation
	var manualIgnoreIssues []manualIgnoreIssue
	manualIgnores := 0
	inFence := false
	scanner := bufio.NewScanner(bytes.NewReader(raw))
	scanner.Buffer(make([]byte, 64*1024), 10*1024*1024)
	lineNumber := 0
	for scanner.Scan() {
		lineNumber++
		line := strings.TrimSuffix(scanner.Text(), "\r")
		if changedLines != nil && !changedLines[lineNumber] {
			if isFenceMarker(line) {
				inFence = !inFence
			}
			continue
		}
		length := utf8.RuneCountInString(line)
		if length > cfg.Max {
			if strings.Contains(line, "line-length: ignore") {
				manualIgnores++
				if problems := manualIgnoreProblems(line); len(problems) > 0 {
					manualIgnoreIssues = append(manualIgnoreIssues, manualIgnoreIssue{
						Path:     rel,
						Line:     lineNumber,
						Problems: problems,
					})
				}
			} else if !isAutomaticException(line, rel, inFence, cfg) {
				violations = append(violations, lineViolation{
					Path:     rel,
					Line:     lineNumber,
					Length:   length,
					Max:      cfg.Max,
					LineHash: repohealth.HashLine(line),
				})
			}
		}
		if isFenceMarker(line) {
			inFence = !inFence
		}
	}
	if err := scanner.Err(); err != nil {
		return nil, 0, nil, fmt.Errorf("scan %s: %w", rel, err)
	}
	return violations, manualIgnores, manualIgnoreIssues, nil
}

func manualIgnoreProblems(line string) []string {
	metadata := manualIgnoreMetadata(line)
	var problems []string
	if metadata["owner"] == "" {
		problems = append(problems, "missing owner")
	}
	if metadata["reason"] == "" {
		problems = append(problems, "missing reason")
	}
	dateValue := metadata["expires"]
	dateKind := "expires"
	if dateValue == "" {
		dateValue = metadata["review"]
		dateKind = "review"
	}
	if dateValue == "" {
		problems = append(problems, "missing expires or review")
	} else if problem := manualIgnoreDateProblem(dateKind, dateValue); problem != "" {
		problems = append(problems, problem)
	}
	return problems
}

func manualIgnoreMetadata(line string) map[string]string {
	metadata := map[string]string{}
	_, after, ok := strings.Cut(line, "line-length: ignore")
	if !ok {
		return metadata
	}
	for _, field := range strings.Fields(after) {
		key, value, ok := strings.Cut(field, "=")
		if !ok || key == "" || value == "" {
			continue
		}
		metadata[key] = strings.Trim(value, "`'\",;)")
	}
	return metadata
}

func manualIgnoreDateProblem(kind, value string) string {
	date, err := time.Parse("2006-01-02", value)
	if err != nil {
		return fmt.Sprintf("invalid %s date %q", kind, value)
	}
	today := time.Now().UTC().Truncate(24 * time.Hour)
	if date.Before(today) {
		return fmt.Sprintf("expired %s date %s", kind, value)
	}
	return ""
}

func isMaintainedFile(rel string, cfg lineConfig) bool {
	if isGeneratedHistoricalMachineSnapshot(rel) {
		return false
	}
	lower := strings.ToLower(rel)
	for _, suffix := range cfg.SkipSuffixes {
		if strings.HasSuffix(lower, suffix) {
			return false
		}
	}
	return cfg.Extensions[strings.ToLower(filepath.Ext(rel))]
}

func isGeneratedHistoricalMachineSnapshot(rel string) bool {
	return rel == "docs/release/v1_0/rust-repair-corpus.v1.json" ||
		generatedRoadmapSnapshotPattern.MatchString(rel)
}

func isAutomaticException(line, rel string, inFence bool, cfg lineConfig) bool {
	return len(automaticExceptionReasons(line, rel, inFence, cfg)) > 0
}

func automaticExceptionReasons(line, rel string, inFence bool, cfg lineConfig) []string {
	var reasons []string
	if urlPattern.MatchString(line) {
		reasons = append(reasons, "url")
	}
	if checksumPattern.MatchString(line) {
		reasons = append(reasons, "checksum")
	}
	if isMarkdownTableSeparator(line) {
		reasons = append(reasons, "markdown table separator")
	}
	if cfg.IgnoreMarkdownFences && isMarkdownFile(rel) && inFence {
		reasons = append(reasons, "markdown fence")
	}
	return reasons
}

func isMarkdownFile(rel string) bool {
	return strings.EqualFold(filepath.Ext(rel), ".md")
}

func isFenceMarker(line string) bool {
	trimmed := strings.TrimSpace(line)
	return strings.HasPrefix(trimmed, "```") || strings.HasPrefix(trimmed, "~~~")
}

func isMarkdownTableSeparator(line string) bool {
	trimmed := strings.TrimSpace(line)
	if !strings.Contains(trimmed, "|") || !strings.Contains(trimmed, "-") {
		return false
	}
	withoutAllowed := strings.Map(func(r rune) rune {
		switch r {
		case '|', '-', ':', ' ':
			return -1
		default:
			return r
		}
	}, trimmed)
	return withoutAllowed == ""
}

func sortViolations(violations []lineViolation) {
	sort.Slice(violations, func(i, j int) bool {
		if violations[i].Path != violations[j].Path {
			return violations[i].Path < violations[j].Path
		}
		return violations[i].Line < violations[j].Line
	})
}

func sortManualIgnoreIssues(issues []manualIgnoreIssue) {
	sort.Slice(issues, func(i, j int) bool {
		if issues[i].Path != issues[j].Path {
			return issues[i].Path < issues[j].Path
		}
		return issues[i].Line < issues[j].Line
	})
}
