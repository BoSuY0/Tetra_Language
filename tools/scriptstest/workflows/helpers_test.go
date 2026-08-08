package workflows

import (
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"tetra_language/tools/internal/gatecontract"
)

func repoRoot(t *testing.T) string {
	t.Helper()
	_, file, _, ok := runtime.Caller(0)
	if !ok {
		t.Fatal("runtime.Caller failed")
	}
	return filepath.Clean(filepath.Join(filepath.Dir(file), "..", "..", ".."))
}

func loadSurfaceReleaseContract(t *testing.T, root string) gatecontract.Contract {
	t.Helper()
	contractPath := filepath.Join(
		root,
		"scripts",
		"release",
		"surface",
		"contracts",
		"surface-release-v1.json",
	)
	contract, err := gatecontract.Load(contractPath)
	if err != nil {
		t.Fatalf("load Surface release contract: %v", err)
	}
	return contract
}

func loadMemory100Contract(t *testing.T, root string) gatecontract.Contract {
	t.Helper()
	contractPath := filepath.Join(
		root,
		"scripts",
		"release",
		"post_v0_4",
		"contracts",
		"memory-100-prod-stable-linux-x64.json",
	)
	contract, err := gatecontract.Load(contractPath)
	if err != nil {
		t.Fatalf("load Memory100 gate contract: %v", err)
	}
	return contract
}

func loadActorRuntimeFoundationContract(t *testing.T, root string) gatecontract.Contract {
	t.Helper()
	contractPath := filepath.Join(
		root,
		"scripts",
		"release",
		"post_v0_4",
		"contracts",
		"actor-runtime-foundation-linux-x64.json",
	)
	contract, err := gatecontract.Load(contractPath)
	if err != nil {
		t.Fatalf("load actor runtime foundation gate contract: %v", err)
	}
	return contract
}

func loadRAMContract(t *testing.T, root string) gatecontract.Contract {
	t.Helper()
	contractPath := filepath.Join(
		root,
		"scripts",
		"release",
		"post_v0_4",
		"contracts",
		"ram-contract-linux-x64.json",
	)
	contract, err := gatecontract.Load(contractPath)
	if err != nil {
		t.Fatalf("load RAM contract gate contract: %v", err)
	}
	return contract
}

func ciArtifactPaths(t *testing.T, contract gatecontract.Contract) []string {
	t.Helper()
	paths := make([]string, 0, len(contract.CIArtifacts))
	for _, artifact := range contract.CIArtifacts {
		if !artifact.Required {
			t.Fatalf("release contract ci_artifacts entry %q must be required", artifact.Path)
		}
		paths = append(paths, artifact.Path)
	}
	return paths
}

func assertOrderedFragments(t *testing.T, text string, fragments ...string) {
	t.Helper()
	last := -1
	for _, fragment := range fragments {
		idx := strings.Index(text, fragment)
		if idx < 0 {
			t.Fatalf("missing ordered fragment %q", fragment)
		}
		if idx < last {
			t.Fatalf("fragment %q appears out of order", fragment)
		}
		last = idx
	}
}

func workflowJobSection(workflow, job string) string {
	lines := strings.Split(workflow, "\n")
	var section []string
	inJob := false
	for _, line := range lines {
		if strings.HasPrefix(line, "  ") && !strings.HasPrefix(line, "    ") {
			if inJob {
				break
			}
			inJob = line == "  "+job
		}
		if inJob {
			section = append(section, line)
		}
	}
	return strings.Join(section, "\n")
}

func releaseStepWindow(workflow, start, end string) string {
	startIdx := strings.Index(workflow, start)
	if startIdx < 0 {
		return ""
	}
	endIdx := strings.Index(workflow[startIdx:], end)
	if endIdx < 0 {
		return workflow[startIdx:]
	}
	return workflow[startIdx : startIdx+endIdx]
}

func assertWorkflowUploadsContractArtifacts(
	t *testing.T,
	workflowSection, reportRoot string,
	contract gatecontract.Contract,
) {
	t.Helper()
	uploadPaths := workflowUploadPaths(workflowSection)
	if len(uploadPaths) == 0 {
		t.Fatalf("workflow section has no upload-artifact paths for %s", reportRoot)
	}
	var missing []string
	for _, artifactPath := range ciArtifactPaths(t, contract) {
		expectedPath := reportRoot + "/" + artifactPath
		if !workflowUploadPathsCover(uploadPaths, expectedPath) {
			missing = append(missing, expectedPath)
		}
	}
	if len(missing) > 0 {
		t.Fatalf(
			"workflow upload paths do not cover contract artifacts under %s\n"+
				"missing: %q\nupload paths: %q",
			reportRoot,
			missing,
			uploadPaths,
		)
	}
}

func workflowUploadPaths(workflowSection string) []string {
	lines := strings.Split(workflowSection, "\n")
	var paths []string
	for i := 0; i < len(lines); i++ {
		line := lines[i]
		trimmed := strings.TrimSpace(line)
		if !strings.HasPrefix(trimmed, "path:") {
			continue
		}
		value := strings.TrimSpace(strings.TrimPrefix(trimmed, "path:"))
		if value != "" && value != "|" && value != ">" {
			paths = append(paths, normalizeWorkflowUploadPath(value))
			continue
		}
		baseIndent := len(line) - len(strings.TrimLeft(line, " "))
		for j := i + 1; j < len(lines); j++ {
			candidate := lines[j]
			candidateTrimmed := strings.TrimSpace(candidate)
			if candidateTrimmed == "" || strings.HasPrefix(candidateTrimmed, "#") {
				continue
			}
			indent := len(candidate) - len(strings.TrimLeft(candidate, " "))
			if indent <= baseIndent {
				break
			}
			paths = append(paths, normalizeWorkflowUploadPath(candidateTrimmed))
		}
	}
	return paths
}

func workflowUploadPathsCover(uploadPaths []string, artifactPath string) bool {
	for _, uploadPath := range uploadPaths {
		if uploadPath == "" {
			continue
		}
		if strings.HasSuffix(uploadPath, "/**/*") {
			uploadPath = strings.TrimSuffix(uploadPath, "/**/*")
		} else if strings.HasSuffix(uploadPath, "/**") {
			uploadPath = strings.TrimSuffix(uploadPath, "/**")
		}
		if artifactPath == uploadPath || strings.HasPrefix(artifactPath, uploadPath+"/") {
			return true
		}
	}
	return false
}

func normalizeWorkflowUploadPath(path string) string {
	path = strings.TrimSpace(path)
	if value, _, ok := strings.Cut(path, " #"); ok {
		path = value
	}
	path = strings.Trim(path, "\"'")
	return strings.TrimSuffix(path, "/")
}
