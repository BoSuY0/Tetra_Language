package techempower

import (
	"errors"
	"fmt"
	"io"
	"math"
	"net/url"
	"strconv"
	"strings"
	"tetra_language/internal/strictjson"
	"time"
)

const SchemaV1 = "tetra.techempower.benchmark.v1"

type Options struct {
	AllowSkipDB bool
}

type schemaEnvelope struct {
	Schema string `json:"schema"`
}

type Report struct {
	Schema           string               `json:"schema"`
	Status           string               `json:"status"`
	GeneratedAt      string               `json:"generated_at"`
	GeneratedLocalAt string               `json:"generated_local_at"`
	BaseURL          string               `json:"base_url"`
	Command          string               `json:"command"`
	Environment      BenchmarkEnvironment `json:"environment"`
	Git              GitState             `json:"git"`
	Endpoints        []EndpointReport     `json:"endpoints"`
	Summary          Summary              `json:"summary"`
	Limitations      []string             `json:"limitations"`
}

type BenchmarkEnvironment struct {
	OS        string `json:"os"`
	Arch      string `json:"arch"`
	GoVersion string `json:"go_version"`
	Hostname  string `json:"hostname"`
}

type GitState struct {
	Head           string `json:"head"`
	WorktreeStatus string `json:"worktree_status"`
}

type EndpointReport struct {
	Name                string   `json:"name"`
	Path                string   `json:"path"`
	Kind                string   `json:"kind"`
	Status              string   `json:"status"`
	HTTPStatus          int      `json:"http_status"`
	Requests            int      `json:"requests"`
	Successes           int      `json:"successes"`
	Failures            int      `json:"failures"`
	Bytes               int64    `json:"bytes"`
	RPS                 float64  `json:"rps"`
	AvgLatencyMS        float64  `json:"avg_latency_ms"`
	P50LatencyMS        float64  `json:"p50_latency_ms"`
	P90LatencyMS        float64  `json:"p90_latency_ms"`
	P95LatencyMS        float64  `json:"p95_latency_ms"`
	P99LatencyMS        float64  `json:"p99_latency_ms"`
	P999LatencyMS       float64  `json:"p999_latency_ms"`
	MaxLatencyMS        float64  `json:"max_latency_ms"`
	ObservedContentType string   `json:"observed_content_type"`
	SemanticChecks      []string `json:"semantic_checks"`
	Threshold           string   `json:"threshold"`
	ThresholdPass       bool     `json:"threshold_pass"`
	Validation          string   `json:"validation"`
	Evidence            string   `json:"evidence"`
	Error               string   `json:"error,omitempty"`
}

type Summary struct {
	EndpointCount  int     `json:"endpoint_count"`
	TotalRequests  int     `json:"total_requests"`
	TotalSuccesses int     `json:"total_successes"`
	TotalFailures  int     `json:"total_failures"`
	MinRPS         float64 `json:"min_rps"`
	Decision       string  `json:"decision"`
}

func ValidateReport(raw []byte, opt Options) error {
	var envelope schemaEnvelope
	if err := strictjson.DecodeExtensible(raw, &envelope, strictjson.DefaultLimits()); err != nil {
		return err
	}
	switch envelope.Schema {
	case SchemaV1:
		return validateBenchmarkReport(raw, opt)
	case MatrixSchemaV1:
		return ValidateMatrixReport(raw)
	default:
		return fmt.Errorf(
			"schema is %q, want %q or %q",
			envelope.Schema,
			SchemaV1,
			MatrixSchemaV1,
		)
	}
}

func validateBenchmarkReport(raw []byte, opt Options) error {
	var report Report
	if err := decodeStrict(raw, &report); err != nil {
		return err
	}

	var issues []string
	issues = append(issues, rejectWeakEvidence(raw)...)
	if report.Schema != SchemaV1 {
		issues = append(
			issues,
			fmt.Sprintf("schema is %q, want %q", report.Schema, SchemaV1),
		)
	}
	if report.Status != "pass" {
		issues = append(issues, fmt.Sprintf("status is %q, want pass", report.Status))
	}
	if _, err := time.Parse(time.RFC3339, report.GeneratedAt); err != nil {
		issues = append(issues, fmt.Sprintf("generated_at is not RFC3339: %v", err))
	}
	if _, err := time.Parse(time.RFC3339, report.GeneratedLocalAt); err != nil {
		issues = append(
			issues,
			fmt.Sprintf("generated_local_at is not RFC3339: %v", err),
		)
	}
	if err := validateBaseURL(report.BaseURL); err != nil {
		issues = append(issues, err.Error())
	}
	issues = append(issues, validateBenchmarkCommandExecutable(report.Command)...)
	if len(report.Limitations) == 0 {
		issues = append(issues, "limitations are required")
	}
	if report.Environment.OS == "" || report.Environment.Arch == "" ||
		report.Environment.GoVersion == "" ||
		report.Environment.Hostname == "" {
		issues = append(issues, "environment os/arch/go_version/hostname are required")
	}
	issues = append(issues, validateGitHead(report.Git.Head)...)
	if report.Git.WorktreeStatus != "clean" && report.Git.WorktreeStatus != "dirty" {
		issues = append(
			issues,
			fmt.Sprintf(
				"git worktree_status is %q, want clean or dirty",
				report.Git.WorktreeStatus,
			),
		)
	}

	totalRequests := 0
	totalSuccesses := 0
	totalFailures := 0
	seen := map[string]bool{}
	for _, endpoint := range report.Endpoints {
		if seen[endpoint.Path] {
			issues = append(issues, fmt.Sprintf("duplicate endpoint %s", endpoint.Path))
		}
		seen[endpoint.Path] = true
		issues = append(issues, validateEndpointReport(endpoint)...)
		totalRequests += endpoint.Requests
		totalSuccesses += endpoint.Successes
		totalFailures += endpoint.Failures
	}
	issues = append(issues, validateEndpointSet(report, opt)...)
	issues = append(
		issues,
		validateSummary(
			report.Summary,
			len(report.Endpoints),
			totalRequests,
			totalSuccesses,
			totalFailures,
		)...)
	issues = append(
		issues,
		validateBenchmarkCommandBaseURL(report.Command, report.BaseURL)...)
	issues = append(
		issues,
		validateBenchmarkCommandRequests(report.Command, report.Endpoints)...)
	issues = append(issues, validateBenchmarkCommandConcurrency(report.Command)...)
	issues = append(
		issues,
		validateBenchmarkCommandSkipDB(report.Command, report.Endpoints)...)
	issues = append(
		issues,
		validateBenchmarkCommandMinRPS(
			report.Command,
			report.Summary,
			report.Endpoints,
		)...)

	if len(issues) > 0 {
		return errors.New(strings.Join(issues, "; "))
	}
	return nil
}

func validateBenchmarkCommandBaseURL(command string, baseURL string) []string {
	if strings.TrimSpace(command) == "" || strings.TrimSpace(baseURL) == "" {
		return nil
	}
	flags := parseCommandFlags(command)
	rawBaseURL := strings.TrimSpace(flags["base-url"])
	if rawBaseURL == "" {
		return []string{"benchmark command base-url flag --base-url is required"}
	}
	expected, err := canonicalBenchmarkBaseURL(rawBaseURL)
	if err != nil {
		return []string{
			fmt.Sprintf(
				"benchmark command base-url %q is invalid: %v",
				rawBaseURL,
				err,
			),
		}
	}
	actual, err := canonicalBenchmarkBaseURL(baseURL)
	if err != nil {
		return []string{
			fmt.Sprintf("benchmark base_url %q is invalid: %v", baseURL, err),
		}
	}
	if expected != actual {
		return []string{
			fmt.Sprintf(
				"benchmark command base-url = %q, want %q from base_url",
				expected,
				actual,
			),
		}
	}
	return nil
}

func validateBenchmarkCommandExecutable(command string) []string {
	fields := strings.Fields(command)
	if len(fields) == 0 {
		return []string{"command is required"}
	}
	if fields[0] != "tetra-techempower-bench" {
		return []string{
			fmt.Sprintf(
				"benchmark command executable is %q, want tetra-techempower-bench",
				fields[0],
			),
		}
	}
	return nil
}

func validateGitHead(head string) []string {
	head = strings.TrimSpace(head)
	if head == "" || head == "unknown" {
		return []string{"git head is required"}
	}
	if len(head) < 7 || len(head) > 40 {
		return []string{
			fmt.Sprintf("git head %q is not a Git object id or abbreviation", head),
		}
	}
	for _, r := range head {
		if (r < '0' || r > '9') && (r < 'a' || r > 'f') {
			return []string{
				fmt.Sprintf("git head %q is not a Git object id or abbreviation", head),
			}
		}
	}
	return nil
}

func canonicalBenchmarkBaseURL(raw string) (string, error) {
	parsed, err := parseBenchmarkOriginURL(raw, "base URL")
	if err != nil {
		return "", err
	}
	return parsed.String(), nil
}

func validateBenchmarkCommandRequests(
	command string,
	endpoints []EndpointReport,
) []string {
	if strings.TrimSpace(command) == "" || len(endpoints) == 0 {
		return nil
	}
	flags := parseCommandFlags(command)
	rawRequests := strings.TrimSpace(flags["requests"])
	if rawRequests == "" {
		return []string{"benchmark command requests flag --requests is required"}
	}
	expected, err := strconv.Atoi(rawRequests)
	if err != nil || expected <= 0 {
		return []string{
			fmt.Sprintf("benchmark command requests %q is invalid", rawRequests),
		}
	}
	var issues []string
	for _, endpoint := range endpoints {
		if endpoint.Requests != expected {
			issues = append(
				issues,
				fmt.Sprintf(
					"benchmark command requests for endpoint %s = %d, want %d from --requests",
					endpoint.Path,
					endpoint.Requests,
					expected,
				),
			)
		}
	}
	return issues
}

func validateBenchmarkCommandConcurrency(command string) []string {
	if strings.TrimSpace(command) == "" {
		return nil
	}
	flags := parseCommandFlags(command)
	rawConcurrency := strings.TrimSpace(flags["concurrency"])
	if rawConcurrency == "" {
		return []string{"benchmark command concurrency flag --concurrency is required"}
	}
	concurrency, err := strconv.Atoi(rawConcurrency)
	if err != nil || concurrency <= 0 {
		return []string{
			fmt.Sprintf("benchmark command concurrency %q is invalid", rawConcurrency),
		}
	}
	return nil
}

func validateBenchmarkCommandSkipDB(
	command string,
	endpoints []EndpointReport,
) []string {
	if strings.TrimSpace(command) == "" || len(endpoints) == 0 {
		return nil
	}
	seen := map[string]bool{}
	for _, endpoint := range endpoints {
		seen[endpoint.Path] = true
	}
	reportSkipsDB := isSkipDBReport(seen)
	_, commandSkipsDB := parseCommandFlags(command)["skip-db"]
	if reportSkipsDB && !commandSkipsDB {
		return []string{
			"benchmark command skip-db flag --skip-db is required for skip-db endpoint reports",
		}
	}
	if !reportSkipsDB && commandSkipsDB {
		return []string{
			"benchmark command skip-db flag --skip-db is present for a full endpoint report",
		}
	}
	return nil
}

func validateBenchmarkCommandMinRPS(
	command string,
	summary Summary,
	endpoints []EndpointReport,
) []string {
	if strings.TrimSpace(command) == "" {
		return nil
	}
	flags := parseCommandFlags(command)
	rawMinRPS := strings.TrimSpace(flags["min-rps"])
	if rawMinRPS == "" {
		return []string{"benchmark command min-rps flag --min-rps is required"}
	}
	expected, err := strconv.ParseFloat(rawMinRPS, 64)
	if err != nil || expected <= 0 {
		return []string{
			fmt.Sprintf("benchmark command min-rps %q is invalid", rawMinRPS),
		}
	}
	var issues []string
	if summary.MinRPS > 0 && math.Abs(summary.MinRPS-expected) > 0.001 {
		issues = append(
			issues,
			fmt.Sprintf(
				"benchmark command min-rps = %g, want %g from summary.min_rps",
				expected,
				summary.MinRPS,
			),
		)
	}
	for _, endpoint := range endpoints {
		threshold, err := parseBenchmarkMinRPSThreshold(endpoint.Threshold)
		if err != nil {
			issues = append(
				issues,
				fmt.Sprintf(
					"endpoint %s threshold %q is invalid: %v",
					endpoint.Path,
					endpoint.Threshold,
					err,
				),
			)
			continue
		}
		if math.Abs(threshold-expected) > 0.001 {
			issues = append(
				issues,
				fmt.Sprintf(
					"benchmark command min-rps for endpoint %s = %g, want %g from threshold",
					endpoint.Path,
					expected,
					threshold,
				),
			)
		}
	}
	return issues
}

func parseBenchmarkMinRPSThreshold(threshold string) (float64, error) {
	fields := strings.Fields(threshold)
	if len(fields) != 3 || fields[0] != "min_rps" || fields[1] != ">=" {
		return 0, errors.New("want format 'min_rps >= <value>'")
	}
	value, err := strconv.ParseFloat(fields[2], 64)
	if err != nil || value <= 0 {
		return 0, fmt.Errorf("value %q is invalid", fields[2])
	}
	return value, nil
}

func validateEndpointSet(report Report, opt Options) []string {
	var issues []string
	required := []string{
		"/plaintext",
		"/json",
		"/db",
		"/queries?queries=2",
		"/updates?queries=2",
		"/fortunes",
	}
	allowed := map[string]bool{}
	for _, path := range required {
		allowed[path] = true
	}
	seen := map[string]bool{}
	for _, endpoint := range report.Endpoints {
		seen[endpoint.Path] = true
		if !allowed[endpoint.Path] {
			issues = append(issues, "unsupported endpoint "+endpoint.Path)
		}
	}
	if isSkipDBReport(seen) {
		if !hasSkipDBLimitation(report.Limitations) {
			issues = append(
				issues,
				"skip-db report must include explicit skip-db limitation",
			)
		}
		if !opt.AllowSkipDB {
			issues = append(issues, "skip-db report requires --allow-skip-db")
		}
		return issues
	}
	for _, path := range required {
		if !seen[path] {
			issues = append(issues, "missing endpoint "+path)
		}
	}
	return issues
}

func isSkipDBReport(seen map[string]bool) bool {
	return len(seen) == 2 && seen["/plaintext"] && seen["/json"]
}

func hasSkipDBLimitation(limitations []string) bool {
	for _, limitation := range limitations {
		if strings.Contains(strings.ToLower(limitation), "skip-db") {
			return true
		}
	}
	return false
}

func validateEndpointReport(endpoint EndpointReport) []string {
	var issues []string
	if strings.TrimSpace(endpoint.Name) == "" ||
		strings.TrimSpace(endpoint.Path) == "" ||
		strings.TrimSpace(endpoint.Kind) == "" {
		issues = append(issues, "endpoint identity is required")
	} else if expected, ok := expectedEndpointIdentity(endpoint.Path); ok {
		if endpoint.Name != expected.name || endpoint.Kind != expected.kind {
			issues = append(
				issues,
				fmt.Sprintf(("endpoint identity for %s is name=%q kind=%q, want name=%q "+
					"kind=%q"), endpoint.Path, endpoint.Name, endpoint.Kind, expected.name, expected.kind),
			)
		}
	}
	if endpoint.Status != "pass" {
		issues = append(
			issues,
			fmt.Sprintf(
				"endpoint %s status is %q, want pass",
				endpoint.Path,
				endpoint.Status,
			),
		)
	}
	if endpoint.HTTPStatus != 200 {
		issues = append(
			issues,
			fmt.Sprintf(
				"endpoint %s http_status = %d, want 200",
				endpoint.Path,
				endpoint.HTTPStatus,
			),
		)
	}
	if endpoint.Requests <= 0 || endpoint.Successes < 0 || endpoint.Failures < 0 ||
		endpoint.Successes+endpoint.Failures != endpoint.Requests {
		issues = append(
			issues,
			fmt.Sprintf("endpoint %s request counters are inconsistent", endpoint.Path),
		)
	}
	if endpoint.Failures != 0 {
		issues = append(
			issues,
			fmt.Sprintf(
				"endpoint %s failures = %d, want 0",
				endpoint.Path,
				endpoint.Failures,
			),
		)
	}
	if endpoint.Bytes <= 0 {
		issues = append(
			issues,
			fmt.Sprintf(
				"endpoint %s bytes = %d, want > 0",
				endpoint.Path,
				endpoint.Bytes,
			),
		)
	}
	if endpoint.RPS <= 0 || endpoint.AvgLatencyMS < 0 || endpoint.P50LatencyMS < 0 ||
		endpoint.P90LatencyMS < 0 ||
		endpoint.P95LatencyMS < 0 ||
		endpoint.P99LatencyMS < 0 ||
		endpoint.P999LatencyMS < 0 ||
		endpoint.MaxLatencyMS < 0 {
		issues = append(
			issues,
			fmt.Sprintf("endpoint %s has invalid timing metrics", endpoint.Path),
		)
	}
	issues = append(
		issues,
		validateLatencyPercentiles(
			"endpoint "+endpoint.Path,
			endpoint.P50LatencyMS,
			endpoint.P90LatencyMS,
			endpoint.P95LatencyMS,
			endpoint.P99LatencyMS,
			endpoint.P999LatencyMS,
			endpoint.MaxLatencyMS,
		)...)
	if endpoint.MaxLatencyMS > 0 && endpoint.P99LatencyMS > endpoint.MaxLatencyMS {
		issues = append(
			issues,
			fmt.Sprintf("endpoint %s p99 latency exceeds max latency", endpoint.Path),
		)
	}
	if endpoint.MaxLatencyMS > 0 && endpoint.P999LatencyMS > endpoint.MaxLatencyMS {
		issues = append(
			issues,
			fmt.Sprintf("endpoint %s p999 latency exceeds max latency", endpoint.Path),
		)
	}
	if strings.TrimSpace(endpoint.ObservedContentType) == "" {
		issues = append(
			issues,
			fmt.Sprintf("endpoint %s missing observed content type", endpoint.Path),
		)
	} else if expected := expectedContentTypePrefix(
		endpoint.Path,
	); expected != "" && !matchesContentType(
		endpoint.ObservedContentType,
		expected,
	) {
		issues = append(
			issues,
			fmt.Sprintf(("endpoint %s observed content type = %q"+
				", want media type %q"), endpoint.Path, endpoint.ObservedContentType, expected),
		)
	}
	if len(endpoint.SemanticChecks) == 0 {
		issues = append(
			issues,
			fmt.Sprintf("endpoint %s missing semantic checks", endpoint.Path),
		)
	} else {
		issues = append(issues, validateSemanticChecks(endpoint.Path, endpoint.SemanticChecks)...)
	}
	if strings.TrimSpace(endpoint.Threshold) == "" ||
		strings.TrimSpace(endpoint.Validation) == "" ||
		strings.TrimSpace(endpoint.Evidence) == "" {
		issues = append(
			issues,
			fmt.Sprintf(
				"endpoint %s missing threshold/validation/evidence",
				endpoint.Path,
			),
		)
	}
	if strings.TrimSpace(endpoint.Threshold) != "" {
		threshold, err := parseBenchmarkMinRPSThreshold(endpoint.Threshold)
		if err != nil {
			issues = append(
				issues,
				fmt.Sprintf(
					"endpoint %s threshold %q is invalid: %v",
					endpoint.Path,
					endpoint.Threshold,
					err,
				),
			)
		} else if endpoint.RPS+0.001 < threshold {
			issues = append(
				issues,
				fmt.Sprintf("endpoint %s rps = %g, below threshold %g", endpoint.Path, endpoint.RPS, threshold),
			)
		}
	}
	if !endpoint.ThresholdPass {
		issues = append(
			issues,
			fmt.Sprintf("endpoint %s threshold_pass is false", endpoint.Path),
		)
	}
	if strings.TrimSpace(endpoint.Error) != "" {
		issues = append(
			issues,
			fmt.Sprintf("endpoint %s has error: %s", endpoint.Path, endpoint.Error),
		)
	}
	return issues
}

type endpointIdentity struct {
	name string
	kind string
}

func expectedEndpointIdentity(path string) (endpointIdentity, bool) {
	switch path {
	case "/plaintext":
		return endpointIdentity{name: "plaintext", kind: "plaintext"}, true
	case "/json":
		return endpointIdentity{name: "json", kind: "json"}, true
	case "/db":
		return endpointIdentity{name: "db", kind: "single-query"}, true
	case "/queries?queries=2":
		return endpointIdentity{name: "queries", kind: "multiple-queries"}, true
	case "/updates?queries=2":
		return endpointIdentity{name: "updates", kind: "updates"}, true
	case "/fortunes":
		return endpointIdentity{name: "fortunes", kind: "fortunes"}, true
	default:
		return endpointIdentity{}, false
	}
}

func validateLatencyPercentiles(
	label string,
	p50, p90, p95, p99, p999, max float64,
) []string {
	ordered := []struct {
		name  string
		value float64
	}{
		{name: "p50", value: p50},
		{name: "p90", value: p90},
		{name: "p95", value: p95},
		{name: "p99", value: p99},
		{name: "p999", value: p999},
		{name: "max", value: max},
	}
	var issues []string
	for i := 1; i < len(ordered); i++ {
		if ordered[i].value < ordered[i-1].value {
			issues = append(
				issues,
				fmt.Sprintf(
					"%s latency percentiles are not monotonic: %s=%g < %s=%g",
					label,
					ordered[i].name,
					ordered[i].value,
					ordered[i-1].name,
					ordered[i-1].value,
				),
			)
			break
		}
	}
	return issues
}

func expectedContentTypePrefix(path string) string {
	switch path {
	case "/plaintext":
		return "text/plain"
	case "/json", "/db", "/queries?queries=2", "/updates?queries=2":
		return "application/json"
	case "/fortunes":
		return "text/html"
	default:
		return ""
	}
}

func matchesContentType(observed string, expected string) bool {
	observed = strings.ToLower(strings.TrimSpace(observed))
	expected = strings.ToLower(strings.TrimSpace(expected))
	if observed == expected {
		return true
	}
	if !strings.HasPrefix(observed, expected) {
		return false
	}
	return strings.HasPrefix(strings.TrimSpace(observed[len(expected):]), ";")
}

func validateSemanticChecks(path string, checks []string) []string {
	var issues []string
	joined := strings.ToLower(strings.Join(checks, "\n"))
	for _, want := range requiredSemanticCheckMarkers(path) {
		if !strings.Contains(joined, strings.ToLower(want)) {
			issues = append(
				issues,
				fmt.Sprintf("endpoint %s semantic checks missing %q", path, want),
			)
		}
	}
	return issues
}

func requiredSemanticCheckMarkers(path string) []string {
	switch path {
	case "/plaintext":
		return []string{
			"status 200",
			"content-type text/plain",
			"body equals Hello, World!",
		}
	case "/json":
		return []string{
			"status 200",
			"content-type application/json",
			"JSON message equals Hello, World!",
		}
	case "/db":
		return []string{
			"status 200",
			"content-type application/json",
			"World object id/randomNumber range",
		}
	case "/queries?queries=2":
		return []string{
			"status 200",
			"content-type application/json",
			"World array shape",
		}
	case "/updates?queries=2":
		return []string{
			"status 200",
			"content-type application/json",
			"World update array shape",
		}
	case "/fortunes":
		return []string{
			"status 200",
			"content-type text/html",
			"request-time fortune present",
			"HTML escaping sentinel",
			"sorted Fortune rows",
		}
	default:
		return nil
	}
}

func validateSummary(
	summary Summary,
	endpointCount int,
	totalRequests int,
	totalSuccesses int,
	totalFailures int,
) []string {
	var issues []string
	if summary.EndpointCount != endpointCount {
		issues = append(
			issues,
			fmt.Sprintf(
				"summary.endpoint_count = %d, want %d",
				summary.EndpointCount,
				endpointCount,
			),
		)
	}
	if summary.TotalRequests != totalRequests {
		issues = append(
			issues,
			fmt.Sprintf(
				"summary.total_requests = %d, want %d",
				summary.TotalRequests,
				totalRequests,
			),
		)
	}
	if summary.TotalSuccesses != totalSuccesses {
		issues = append(
			issues,
			fmt.Sprintf(
				"summary.total_successes = %d, want %d",
				summary.TotalSuccesses,
				totalSuccesses,
			),
		)
	}
	if summary.TotalFailures != totalFailures {
		issues = append(
			issues,
			fmt.Sprintf(
				"summary.total_failures = %d, want %d",
				summary.TotalFailures,
				totalFailures,
			),
		)
	}
	if summary.TotalFailures != 0 {
		issues = append(
			issues,
			fmt.Sprintf("summary.total_failures = %d, want 0", summary.TotalFailures),
		)
	}
	if summary.MinRPS <= 0 {
		issues = append(
			issues,
			fmt.Sprintf("summary.min_rps = %g, want > 0", summary.MinRPS),
		)
	}
	if summary.Decision != "pass" {
		issues = append(
			issues,
			fmt.Sprintf("summary.decision is %q, want pass", summary.Decision),
		)
	}
	return issues
}

func validateBaseURL(raw string) error {
	_, err := parseBenchmarkOriginURL(raw, "base_url")
	return err
}

func parseBenchmarkOriginURL(raw string, field string) (*url.URL, error) {
	if strings.TrimSpace(raw) == "" {
		return nil, fmt.Errorf("%s is required", field)
	}
	parsed, err := url.Parse(raw)
	if err != nil {
		return nil, err
	}
	if parsed.Scheme != "http" && parsed.Scheme != "https" {
		return nil, fmt.Errorf(
			"%s scheme is %q, want http or https",
			field,
			parsed.Scheme,
		)
	}
	if parsed.Host == "" {
		return nil, fmt.Errorf("%s host is required", field)
	}
	if parsed.Path != "" && parsed.Path != "/" {
		return nil, fmt.Errorf("%s path is %q, want origin only", field, parsed.Path)
	}
	if parsed.RawQuery != "" {
		return nil, fmt.Errorf("%s query is not allowed; want origin only", field)
	}
	if parsed.Fragment != "" {
		return nil, fmt.Errorf("%s fragment is not allowed; want origin only", field)
	}
	parsed.Path = ""
	parsed.RawQuery = ""
	parsed.Fragment = ""
	return parsed, nil
}

func rejectWeakEvidence(raw []byte) []string {
	lower := strings.ToLower(string(raw))
	forbidden := []string{
		"placeholder",
		"todo",
		"tbd",
		"metadata-only",
		"docs-only",
		"report-only",
		"fake benchmark",
		" fake ",
		" mock ",
	}
	var issues []string
	for _, marker := range forbidden {
		if strings.Contains(lower, marker) {
			issues = append(
				issues,
				fmt.Sprintf(
					"report contains forbidden weak evidence marker %q",
					strings.TrimSpace(marker),
				),
			)
		}
	}
	return issues
}

func decodeStrict(raw []byte, out any) error {
	decoder := strictjson.NewDecoder(raw, strictjson.DefaultLimits())
	if err := decoder.Decode(out); err != nil {
		return err
	}
	if err := decoder.Decode(&struct{}{}); err != io.EOF {
		return errors.New("report contains trailing JSON values")
	}
	return nil
}
