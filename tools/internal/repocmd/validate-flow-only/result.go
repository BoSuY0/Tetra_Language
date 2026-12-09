package command

import (
	"encoding/json"
	"io"
	"io/fs"
	"path/filepath"
	"strings"
	"unicode"
)

type flowResultStatus string

const (
	flowCompleteClean    flowResultStatus = "complete-no-findings"
	flowCompleteFindings flowResultStatus = "complete-findings"
	flowIncomplete       flowResultStatus = "incomplete"
	flowLocationLimit                     = 32
	flowPathByteLimit                     = 256
)

type flowLocation struct {
	Path   string `json:"path"`
	Line   int    `json:"line"`
	Column int    `json:"column"`
}

type flowResult struct {
	Schema       string           `json:"schema"`
	FindingCount int              `json:"finding_count"`
	Locations    []flowLocation   `json:"locations"`
	Status       flowResultStatus `json:"status"`
}

func writeFlowResult(out io.Writer, issues []flowIssue, complete bool) error {
	result := flowResult{
		Schema: "tetra.flow-only-result.v1", FindingCount: len(issues),
		Locations: []flowLocation{}, Status: flowIncomplete,
	}
	if complete {
		result.Status = flowCompleteClean
		if len(issues) > 0 {
			result.Status = flowCompleteFindings
		}
	}
	for _, issue := range issues {
		if len(result.Locations) == flowLocationLimit {
			break
		}
		path := strings.TrimPrefix(filepath.ToSlash(issue.Path), "./")
		if len(path) > flowPathByteLimit || !fs.ValidPath(path) || !filepath.IsLocal(path) ||
			!isTetraSourceFile(path) || strings.ContainsAny(path, "\\:") ||
			strings.ContainsFunc(path, func(r rune) bool { return !unicode.IsPrint(r) }) ||
			issue.Line < 1 || issue.Column < 1 {
			continue
		}
		result.Locations = append(result.Locations, flowLocation{Path: path, Line: issue.Line,
			Column: issue.Column})
	}
	return json.NewEncoder(out).Encode(result)
}
