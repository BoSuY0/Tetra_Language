package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
)

const (
	memoryLeakGateSchema    = "tetra.memory.leak-soak.v1"
	memoryLatencyGateSchema = "tetra.memory.runtime-latency.v1"
)

type memoryGateReport struct {
	Schema        string            `json:"schema"`
	Target        string            `json:"target"`
	Status        string            `json:"status"`
	GateType      string            `json:"gate_type"`
	BlocksRelease bool              `json:"blocks_release"`
	Commands      []string          `json:"commands"`
	Artifacts     map[string]string `json:"artifacts"`
	NonClaims     []string          `json:"non_claims"`
}

type memoryGateRequirement struct {
	Schema        string
	GateType      string
	BlocksRelease bool
	Commands      []string
	Artifacts     map[string]string
	NonClaims     []string
}

func main() {
	kind := flag.String("kind", "", "memory gate kind: leak or bench")
	reportPath := flag.String("report", "", "path to memory gate report JSON")
	reportDir := flag.String("report-dir", "", "directory containing report artifacts")
	flag.Parse()

	if strings.TrimSpace(*kind) == "" {
		fmt.Fprintln(os.Stderr, "error: --kind is required")
		os.Exit(2)
	}
	if strings.TrimSpace(*reportPath) == "" {
		fmt.Fprintln(os.Stderr, "error: --report is required")
		os.Exit(2)
	}
	if strings.TrimSpace(*reportDir) == "" {
		fmt.Fprintln(os.Stderr, "error: --report-dir is required")
		os.Exit(2)
	}
	if err := validateMemoryGateReport(*reportPath, *reportDir, *kind); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func validateMemoryGateReport(path string, reportDir string, kind string) error {
	requirement, err := memoryGateRequirementForKind(kind)
	if err != nil {
		return err
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	var report memoryGateReport
	if err := decodeMemoryGateStrictJSON(raw, &report); err != nil {
		return err
	}
	if requirement.Schema == memoryLeakGateSchema && (report.Schema == memoryLatencyGateSchema || report.GateType == "latency_cost_canary") {
		return fmt.Errorf("latency-only report cannot satisfy leak correctness gate")
	}

	var issues []string
	if report.Schema != requirement.Schema {
		issues = append(issues, fmt.Sprintf("schema is %q, want %s", report.Schema, requirement.Schema))
	}
	if report.Target != "linux-x64" {
		issues = append(issues, fmt.Sprintf("target is %q, want linux-x64", report.Target))
	}
	if report.Status != "pass" {
		issues = append(issues, fmt.Sprintf("status is %q, want pass", report.Status))
	}
	if report.GateType != requirement.GateType {
		issues = append(issues, fmt.Sprintf("gate_type is %q, want %s", report.GateType, requirement.GateType))
	}
	if report.BlocksRelease != requirement.BlocksRelease {
		issues = append(issues, fmt.Sprintf("blocks_release is %t, want %t", report.BlocksRelease, requirement.BlocksRelease))
	}
	for _, command := range requirement.Commands {
		if !memoryGateHasString(report.Commands, command) {
			issues = append(issues, fmt.Sprintf("missing command %q", command))
		}
	}
	for key, rel := range requirement.Artifacts {
		actual, ok := report.Artifacts[key]
		if !ok {
			issues = append(issues, fmt.Sprintf("missing artifact %s", key))
			continue
		}
		if actual != rel {
			issues = append(issues, fmt.Sprintf("artifact %s is %q, want %s", key, actual, rel))
			continue
		}
		if err := validateMemoryGateSafeRel(actual); err != nil {
			issues = append(issues, fmt.Sprintf("artifact %s path is invalid: %v", key, err))
			continue
		}
		if strings.TrimSpace(reportDir) != "" {
			if err := validateMemoryGateArtifactExists(reportDir, actual); err != nil {
				issues = append(issues, fmt.Sprintf("artifact %s %s: %v", key, actual, err))
			}
		}
	}
	for _, nonClaim := range requirement.NonClaims {
		if !memoryGateHasString(report.NonClaims, nonClaim) {
			issues = append(issues, fmt.Sprintf("missing non_claim %q", nonClaim))
		}
	}
	if len(issues) > 0 {
		return errors.New(strings.Join(issues, "; "))
	}
	return nil
}

func memoryGateRequirementForKind(kind string) (memoryGateRequirement, error) {
	switch strings.TrimSpace(kind) {
	case "leak":
		return memoryGateRequirement{
			Schema:        memoryLeakGateSchema,
			GateType:      "correctness_leak_soak",
			BlocksRelease: true,
			Commands: []string{
				"go test ./cli/internal/actornet -run 'Leak|CloseWithoutCancel|Broker' -count=1",
			},
			Artifacts: map[string]string{
				"pprof_report": "pprof/goroutine-pprof.txt",
				"fd_summary":   "fd-summary.json",
				"rss_summary":  "rss-summary.json",
			},
			NonClaims: []string{
				"not proof of global host leak impossibility",
			},
		}, nil
	case "bench":
		return memoryGateRequirement{
			Schema:        memoryLatencyGateSchema,
			GateType:      "latency_cost_canary",
			BlocksRelease: false,
			Commands: []string{
				"go test ./tools/cmd/memory-production-smoke -run 'Benchmark|RequiredPassingBenchmarks' -count=1",
			},
			Artifacts: map[string]string{
				"bench_summary": "bench-summary.json",
			},
			NonClaims: []string{
				"latency-only report is not leak proof",
				"not an official performance claim",
			},
		}, nil
	default:
		return memoryGateRequirement{}, fmt.Errorf("unknown memory gate kind %q; want leak or bench", kind)
	}
}

func decodeMemoryGateStrictJSON(raw []byte, out any) error {
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.DisallowUnknownFields()
	if err := dec.Decode(out); err != nil {
		return err
	}
	if err := dec.Decode(&struct{}{}); err != io.EOF {
		return fmt.Errorf("JSON must contain a single document")
	}
	return nil
}

func memoryGateHasString(values []string, want string) bool {
	for _, value := range values {
		if value == want {
			return true
		}
	}
	return false
}

func validateMemoryGateSafeRel(rel string) error {
	if strings.TrimSpace(rel) == "" {
		return fmt.Errorf("path is required")
	}
	if filepath.IsAbs(rel) {
		return fmt.Errorf("absolute paths are not allowed")
	}
	clean := filepath.ToSlash(filepath.Clean(filepath.FromSlash(rel)))
	if clean == "." || clean != rel {
		return fmt.Errorf("path must be clean relative path")
	}
	for _, part := range strings.Split(clean, "/") {
		if part == ".." {
			return fmt.Errorf("parent traversal is not allowed")
		}
	}
	return nil
}

func validateMemoryGateArtifactExists(root string, rel string) error {
	path := filepath.Join(root, filepath.FromSlash(rel))
	info, err := os.Stat(path)
	if err != nil {
		return err
	}
	if info.IsDir() {
		return fmt.Errorf("must be a file")
	}
	if info.Size() == 0 {
		return fmt.Errorf("must be non-empty")
	}
	return nil
}
