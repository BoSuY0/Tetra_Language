package linelength

import (
	"bufio"
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"unicode/utf8"

	"tetra_language/tools/cmd/validate/line-length/internal/jsonline"
	"tetra_language/tools/internal/repohealth"
)

func explainLine(
	cwd string,
	cfg lineConfig,
	target string,
	baseline *BaselineFile,
	strict bool,
) (lineExplanation, error) {
	rel, lineNumber, err := parseExplainTarget(target)
	if err != nil {
		return lineExplanation{}, err
	}
	explanation := lineExplanation{
		OK:   true,
		Path: rel,
		Line: lineNumber,
		Max:  cfg.Max,
	}
	if !pathUnderRoots(rel, cfg.Roots) {
		explanation.Status = "not-scanned"
		explanation.Reasons = append(explanation.Reasons, "path is outside selected roots")
		return explanation, nil
	}
	if repohealth.HasPathPrefix(rel, cfg.ExcludePaths) {
		explanation.Status = "excluded"
		explanation.Reasons = append(explanation.Reasons, "path is excluded")
		return explanation, nil
	}
	if !isMaintainedFile(rel, cfg) {
		explanation.Status = "not-maintained"
		explanation.Reasons = append(explanation.Reasons, "extension is not scanned")
		return explanation, nil
	}

	raw, err := os.ReadFile(filepath.Join(cwd, filepath.FromSlash(rel)))
	if err != nil {
		return lineExplanation{}, err
	}
	validJSONDocument, _ := jsonline.ClassifyDocument(raw, rel)
	line, inFence, err := readExplainLineRaw(raw, lineNumber)
	if err != nil {
		return lineExplanation{}, err
	}
	explanation.Length = utf8.RuneCountInString(line)
	explanation.LineHash = repohealth.HashLine(line)
	if explanation.Length <= cfg.Max {
		explanation.Status = "pass"
		explanation.Reasons = append(explanation.Reasons, "line length is within max")
		return explanation, nil
	}
	if validJSONDocument {
		explanation.Status = "automatic-exception"
		explanation.Reasons = append(explanation.Reasons, "valid JSON document")
		return explanation, nil
	}

	if strings.Contains(line, "line-length: ignore") {
		problems := manualIgnoreProblems(line)
		if len(problems) > 0 {
			explanation.OK = false
			explanation.Status = "manual-ignore-policy-violation"
			explanation.Problems = append(explanation.Problems, problems...)
			return explanation, nil
		}
		explanation.Status = "manual-ignore"
		explanation.Reasons = append(explanation.Reasons, "manual ignore metadata is valid")
		return explanation, nil
	}
	if reasons := automaticExceptionReasons(line, rel, inFence, cfg); len(reasons) > 0 {
		explanation.Status = "automatic-exception"
		explanation.Reasons = append(explanation.Reasons, reasons...)
		return explanation, nil
	}

	violation := lineViolation{
		Path:     rel,
		Line:     lineNumber,
		Length:   explanation.Length,
		Max:      cfg.Max,
		LineHash: explanation.LineHash,
	}
	baselineAllowsLine := baseline != nil &&
		!strict &&
		len(violationsAboveBaseline([]lineViolation{violation}, baseline)) == 0
	if baselineAllowsLine {
		explanation.Status = "baseline-exempt"
		explanation.Reasons = append(explanation.Reasons, "baseline allowance")
		return explanation, nil
	}

	explanation.OK = false
	explanation.Status = "violation"
	explanation.Reasons = append(explanation.Reasons, "line length exceeds max")
	return explanation, nil
}

func parseExplainTarget(target string) (string, int, error) {
	pathPart, linePart, ok := strings.Cut(target, ":")
	if !ok || pathPart == "" || linePart == "" {
		return "", 0, fmt.Errorf("parse --explain %q: want path:line", target)
	}
	lineNumber, err := strconv.Atoi(linePart)
	if err != nil || lineNumber < 1 {
		return "", 0, fmt.Errorf("parse --explain %q: line must be positive", target)
	}
	return repohealth.NormalizeRelativePath(pathPart), lineNumber, nil
}

func pathUnderRoots(rel string, roots []string) bool {
	for _, root := range roots {
		if root == "." || rel == root || strings.HasPrefix(rel, root+"/") {
			return true
		}
	}
	return false
}

func readExplainLine(path string, targetLine int) (string, bool, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return "", false, err
	}
	return readExplainLineRaw(raw, targetLine)
}

func readExplainLineRaw(raw []byte, targetLine int) (string, bool, error) {
	inFence := false
	scanner := bufio.NewScanner(bytes.NewReader(raw))
	scanner.Buffer(make([]byte, 64*1024), 10*1024*1024)
	lineNumber := 0
	for scanner.Scan() {
		lineNumber++
		line := strings.TrimSuffix(scanner.Text(), "\r")
		if lineNumber == targetLine {
			return line, inFence, nil
		}
		if isFenceMarker(line) {
			inFence = !inFence
		}
	}
	if err := scanner.Err(); err != nil {
		return "", false, err
	}
	return "", false, fmt.Errorf("line %d not found", targetLine)
}
