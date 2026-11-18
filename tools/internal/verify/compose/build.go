package compose

import (
	"fmt"
	"strings"
)

// BuildFailure is an incomplete answer, never a passing test result.
type BuildFailure struct {
	Status       string   `json:"status"`
	Message      string   `json:"message"`
	Log          string   `json:"log"`
	Evidence     string   `json:"evidence,omitempty"`
	MissingPaths []string `json:"missing_paths,omitempty"`
}

// ExplainBuildFailure reports missing paths only when the caller supplies
// evidence for them, such as a paired build adding just those files. The caller
// must validate that evidence; a compiler error alone does not identify a file.
func ExplainBuildFailure(log, evidence string, missing []string) (BuildFailure, error) {
	if log == "" {
		return BuildFailure{}, fmt.Errorf("build failure log is required")
	}
	result := BuildFailure{Status: "incomplete", Log: log,
		Message: "build failed; missing dependencies are unknown"}
	if len(missing) == 0 {
		return result, nil
	}
	if evidence == "" {
		return BuildFailure{}, fmt.Errorf("missing paths require evidence")
	}
	paths, err := validatePaths(missing, nil)
	if err != nil {
		return BuildFailure{}, err
	}
	result.Message = "does not build without " + strings.Join(paths, ", ")
	result.Evidence, result.MissingPaths = evidence, paths
	return result, nil
}
