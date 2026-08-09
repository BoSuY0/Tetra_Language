package main

import (
	"bytes"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"unicode/utf8"

	"tetra_language/tools/internal/nativebootstrapcontract"
	"tetra_language/tools/internal/v1roadmapexec/canonical"
)

const (
	toolchainSchema = "https://tetra-lang.org/schemas/release/toolchain-lock.v2.schema.json"
	maxLockBytes    = 256 << 20
	maxWorkflowSize = 8 << 20
)

var laneOrder = []string{
	"GO_RELEASE_TOOLS",
	"TETRA_NATIVE",
	"LINUX_TRACE_KERNEL_NATIVE",
	"SURFACE_HOST_NATIVE",
	"ACTOR_BROKER_NATIVE",
}

var laneMaterializer = map[string]string{
	"GO_RELEASE_TOOLS":          "V1-100",
	"TETRA_NATIVE":              "V1-041S",
	"LINUX_TRACE_KERNEL_NATIVE": "V1-041T",
	"SURFACE_HOST_NATIVE":       "V1-050",
	"ACTOR_BROKER_NATIVE":       "V1-069C",
}

var frozenActionRefs = map[string]string{
	"actions/attest":            "actions/attest@a1948c3f048ba23858d222213b7c278aabede763",
	"actions/checkout":          "actions/checkout@9c091bb21b7c1c1d1991bb908d89e4e9dddfe3e0",
	"actions/download-artifact": "actions/download-artifact@3e5f45b2cfb9172054b4087a40e8e0b5a5461e7c",
	"actions/setup-go":          "actions/setup-go@924ae3a1cded613372ab5595356fb5720e22ba16",
	"actions/upload-artifact":   "actions/upload-artifact@043fb46d1a93c77aae656e7c1c64a875d1fc6a0a",
}

var (
	environmentName    = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*$`)
	sha256Pattern      = regexp.MustCompile(`^[0-9a-f]{64}$`)
	decimalPattern     = regexp.MustCompile(`^(0|[1-9][0-9]*)$`)
	usesPattern        = regexp.MustCompile(`(?m)^\s*-?\s*uses:\s*([^\s#]+)`)
	goVersionPattern   = regexp.MustCompile(`(?m)^\s*go-version:\s*["']?([^"'\s#]+)`)
	ubuntuLabelPattern = regexp.MustCompile(`ubuntu-[A-Za-z0-9._-]+`)
)

type toolchainLock struct {
	Schema            string          `json:"schema"`
	SchemaVersion     int             `json:"schema_version"`
	DecisionID        string          `json:"decision_id"`
	CapsuleGeneration uint64          `json:"capsule_generation"`
	Capsule           json.RawMessage `json:"capsule"`
	SourceLock        json.RawMessage `json:"source_lock"`
	Qualification     json.RawMessage `json:"qualification"`
	LaneCount         int             `json:"lane_count"`
	Lanes             []laneRow       `json:"lanes"`
	OrderedRowsSHA256 string          `json:"ordered_rows_sha256"`
	Limits            limitProfile    `json:"limits"`
	Nonclaims         nonclaimSet     `json:"nonclaims"`
	LockID            string          `json:"lock_id"`
}

type laneRow struct {
	Ordinal                     int              `json:"ordinal"`
	LaneKind                    string           `json:"lane_kind"`
	CapsuleGeneration           uint64           `json:"capsule_generation"`
	CapsuleMemberCount          int              `json:"capsule_member_count"`
	CapsuleMembers              []string         `json:"capsule_members"`
	ProductMaterializerCount    int              `json:"product_materializer_count"`
	ProductMaterializers        []string         `json:"product_materializers"`
	DirectConsumerCount         int              `json:"direct_consumer_count"`
	DirectConsumers             []string         `json:"direct_consumers"`
	ByteProducer                string           `json:"byte_producer"`
	SourceInputCount            int              `json:"source_input_count"`
	SourceInputs                []string         `json:"source_inputs"`
	SemanticInputCount          int              `json:"semantic_input_count"`
	SemanticInputs              []string         `json:"semantic_inputs"`
	Argv                        []string         `json:"argv"`
	Environment                 []environmentRow `json:"environment"`
	NetworkPolicy               string           `json:"network_policy"`
	OutputCount                 int              `json:"output_count"`
	Outputs                     []string         `json:"outputs"`
	RelinkContract              string           `json:"relink_contract"`
	InvalidationDescendantCount int              `json:"invalidation_descendant_count"`
	InvalidationDescendants     []string         `json:"invalidation_descendants"`
	RowID                       string           `json:"row_id"`
}

type environmentRow struct {
	Ordinal int    `json:"ordinal"`
	Name    string `json:"name"`
	Value   string `json:"value"`
	RowID   string `json:"row_id"`
}

type limitProfile struct {
	Schema         string `json:"schema"`
	ProfileKind    string `json:"profile_kind"`
	CPUMax         uint64 `json:"cpu_max"`
	WallSeconds    uint64 `json:"wall_seconds"`
	RSSBytes       uint64 `json:"rss_bytes"`
	FDMax          uint64 `json:"fd_max"`
	PIDsMax        uint64 `json:"pids_max"`
	OutputBytes    uint64 `json:"output_bytes"`
	LogBytes       uint64 `json:"log_bytes"`
	InstructionCap uint64 `json:"instruction_cap"`
	Jobs           uint64 `json:"jobs"`
	SwapBytes      uint64 `json:"swap_bytes"`
	LimitsID       string `json:"limits_id"`
}

type nonclaimSet struct {
	Schema              string   `json:"schema"`
	ClaimCount          int      `json:"claim_count"`
	Claims              []string `json:"claims"`
	OrderedClaimsSHA256 string   `json:"ordered_claims_sha256"`
	NonclaimSetID       string   `json:"nonclaim_set_id"`
}

type dependencyGraph map[string][]string

func main() {
	var lockPath string
	var graphPath string
	var workflowRoot string
	var workflowOnly bool
	flag.StringVar(&lockPath, "lock", "", "path to the canonical ToolchainLockV2 JSON")
	flag.StringVar(
		&graphPath,
		"task-graph",
		"docs/contracts/release/v1-roadmap-task-graph.v33.json",
		"active roadmap task graph",
	)
	flag.StringVar(&workflowRoot, "workflows", ".github/workflows", "workflow tree")
	flag.BoolVar(&workflowOnly, "workflow-only", false, "validate workflow pins without a lock")
	flag.Parse()

	if lockPath == "" && !workflowOnly {
		fmt.Fprintln(os.Stderr, "validate-toolchain-lock: --lock is required")
		os.Exit(2)
	}
	workflowFiles, err := readWorkflowFiles(workflowRoot)
	if err != nil {
		fail(err)
	}
	if err := validateWorkflowPins(workflowFiles); err != nil {
		fail(err)
	}
	if workflowOnly {
		fmt.Println("WORKFLOW_PINS_VALID")
		return
	}
	graphRaw, err := os.ReadFile(graphPath)
	if err != nil {
		fail(fmt.Errorf("read task graph: %w", err))
	}
	graph, err := loadDependencyGraph(graphRaw)
	if err != nil {
		fail(err)
	}
	raw, err := os.ReadFile(lockPath)
	if err != nil {
		fail(fmt.Errorf("read toolchain lock: %w", err))
	}
	if _, err := nativebootstrapcontract.ValidateDocument(
		raw,
		toolchainSchema,
		maxLockBytes,
	); err != nil {
		fail(fmt.Errorf("toolchain lock closed schema and identity validation: %w", err))
	}
	if err := validateToolchainDocument(raw, graph); err != nil {
		fail(err)
	}
	var lock toolchainLock
	if err := decodeStrict(raw, &lock); err != nil {
		fail(err)
	}
	fmt.Println(lock.LockID)
}

func fail(err error) {
	fmt.Fprintf(os.Stderr, "validate-toolchain-lock: %v\n", err)
	os.Exit(1)
}

func validateToolchainDocument(raw []byte, graph dependencyGraph) error {
	if len(raw) == 0 || len(raw) > maxLockBytes {
		return fmt.Errorf("toolchain lock byte limit mismatch")
	}
	canonicalRaw, err := canonical.CanonicalizeBounded(raw, maxLockBytes)
	if err != nil {
		return fmt.Errorf("toolchain lock canonical JSON: %w", err)
	}
	if !bytes.Equal(raw, canonicalRaw) {
		return errors.New("toolchain lock is not exact RFC 8785 canonical JSON")
	}
	var lock toolchainLock
	if err := decodeStrict(raw, &lock); err != nil {
		return fmt.Errorf("toolchain lock schema: %w", err)
	}
	generic, err := decodeObject(raw)
	if err != nil {
		return err
	}
	if lock.Schema != toolchainSchema || lock.SchemaVersion != 2 || lock.DecisionID != "TD-010" {
		return errors.New("toolchain lock authority identity mismatch")
	}
	if lock.CapsuleGeneration == 0 ||
		lock.LaneCount != len(laneOrder) ||
		len(lock.Lanes) != len(laneOrder) {
		return errors.New("toolchain lock must contain exactly five lanes in one nonzero generation")
	}
	if err := validateBoundObject(lock.Capsule); err != nil {
		return fmt.Errorf("capsule binding: %w", err)
	}
	if err := validateNestedIdentity(
		lock.SourceLock,
		"https://tetra-lang.org/schemas/release/native-bootstrap-source-lock.v2.schema.json",
		"tetra.release.native-bootstrap-source-lock.v2",
		"lock_id",
	); err != nil {
		return fmt.Errorf("source lock: %w", err)
	}
	if err := validateNestedIdentity(
		lock.Qualification,
		"https://tetra-lang.org/schemas/release/qualification.v2.schema.json",
		"tetra.release.qualification.v2",
		"qualification_id",
	); err != nil {
		return fmt.Errorf("qualification: %w", err)
	}

	genericLanes, ok := generic["lanes"].([]any)
	if !ok || len(genericLanes) != len(lock.Lanes) {
		return errors.New("toolchain lane generic projection mismatch")
	}
	for index := range lock.Lanes {
		lane := &lock.Lanes[index]
		if lane.Ordinal != index || lane.LaneKind != laneOrder[index] {
			return fmt.Errorf("lane %d violates the frozen lane order", index)
		}
		laneObject, ok := genericLanes[index].(map[string]any)
		if !ok {
			return fmt.Errorf("lane %d is not an object", index)
		}
		if err := validateLane(lane, laneObject, lock.CapsuleGeneration, graph); err != nil {
			return fmt.Errorf("lane %d %s: %w", index, lane.LaneKind, err)
		}
	}
	expectedRows, err := framedDigest("tetra.release.toolchain-lock.v2.ordered-rows", genericLanes)
	if err != nil {
		return err
	}
	if lock.OrderedRowsSHA256 != expectedRows {
		return errors.New("toolchain ordered row digest mismatch")
	}
	if err := validateLimits(lock.Limits, generic["limits"]); err != nil {
		return err
	}
	if err := validateNonclaims(lock.Nonclaims, generic["nonclaims"]); err != nil {
		return err
	}
	if err := verifyObjectID(generic, "tetra.release.toolchain-lock.v2", "lock_id"); err != nil {
		return fmt.Errorf("toolchain lock identity: %w", err)
	}
	return nil
}

func validateLane(
	lane *laneRow,
	generic map[string]any,
	generation uint64,
	graph dependencyGraph,
) error {
	if lane.Ordinal < 0 || lane.Ordinal >= len(laneOrder) || lane.LaneKind != laneOrder[lane.Ordinal] {
		return errors.New("lane ordinal or frozen lane order mismatch")
	}
	if lane.CapsuleGeneration != generation {
		return errors.New("lane capsule generation mismatch")
	}
	if lane.NetworkPolicy != "NO_SOCKET" {
		return errors.New("network policy must be NO_SOCKET")
	}
	if lane.ByteProducer == "" || lane.RelinkContract == "" || len(lane.Argv) == 0 {
		return errors.New("byte producer, argv, and relink contract are required")
	}
	checks := []struct {
		count    int
		rows     []string
		name     string
		nonempty bool
	}{
		{lane.CapsuleMemberCount, lane.CapsuleMembers, "capsule_members", true},
		{lane.ProductMaterializerCount, lane.ProductMaterializers, "product_materializers", true},
		{lane.DirectConsumerCount, lane.DirectConsumers, "direct_consumers", true},
		{lane.SourceInputCount, lane.SourceInputs, "source_inputs", true},
		{lane.SemanticInputCount, lane.SemanticInputs, "semantic_inputs", true},
		{lane.OutputCount, lane.Outputs, "outputs", true},
		{
			lane.InvalidationDescendantCount,
			lane.InvalidationDescendants,
			"invalidation_descendants",
			true,
		},
	}
	for _, check := range checks {
		if check.count != len(check.rows) || (check.nonempty && len(check.rows) == 0) {
			return fmt.Errorf("%s count mismatch", check.name)
		}
		if err := requireSortedUnique(check.rows, check.name); err != nil {
			return err
		}
	}
	wantMaterializer := laneMaterializer[lane.LaneKind]
	if len(lane.ProductMaterializers) != 1 || lane.ProductMaterializers[0] != wantMaterializer {
		return fmt.Errorf("materializer must be exactly %s", wantMaterializer)
	}
	if graph != nil {
		expectedDirect, ok := graph[wantMaterializer]
		if !ok {
			return fmt.Errorf("lane materializer %s is absent from the task DAG", wantMaterializer)
		}
		if !equalStrings(lane.DirectConsumers, expectedDirect) {
			return fmt.Errorf(
				"direct consumers differ from DAG edges: got %v want %v",
				lane.DirectConsumers,
				expectedDirect,
			)
		}
		expected := graphClosure(graph, expectedDirect)
		if !equalStrings(lane.InvalidationDescendants, expected) {
			return fmt.Errorf(
				"invalidation descendants differ from DAG closure: got %v want %v",
				lane.InvalidationDescendants,
				expected,
			)
		}
	}
	if err := validateEnvironment(
		lane.LaneKind,
		lane.Environment,
		generic["environment"],
	); err != nil {
		return err
	}
	if lane.LaneKind == "TETRA_NATIVE" {
		for _, argument := range lane.Argv {
			base := filepath.Base(argument)
			switch base {
			case "as", "cc", "gcc", "g++", "c++", "ld", "ld.bfd", "ld.gold":
				return fmt.Errorf("repository-native Tetra lane invokes forbidden external producer %s", base)
			}
		}
	}
	if err := verifyObjectID(generic, "tetra.release.toolchain-lane-row.v2", "row_id"); err != nil {
		return fmt.Errorf("lane identity: %w", err)
	}
	return nil
}

func validateEnvironment(laneKind string, rows []environmentRow, generic any) error {
	genericRows, ok := generic.([]any)
	if !ok || len(genericRows) != len(rows) || len(rows) == 0 {
		return errors.New("environment projection mismatch")
	}
	values := map[string]string{}
	for index, row := range rows {
		if row.Ordinal != index || !environmentName.MatchString(row.Name) || row.Value == "" {
			return errors.New("environment row ordinal, name, or value mismatch")
		}
		if _, exists := values[row.Name]; exists {
			return fmt.Errorf("duplicate environment variable %s", row.Name)
		}
		values[row.Name] = row.Value
		object, ok := genericRows[index].(map[string]any)
		if !ok {
			return errors.New("environment row is not an object")
		}
		if err := verifyObjectID(object, "tetra.release.environment-row.v1", "row_id"); err != nil {
			return fmt.Errorf("environment row identity: %w", err)
		}
	}
	for name, expected := range map[string]string{"LANG": "C", "LC_ALL": "C", "TZ": "UTC"} {
		if values[name] != expected {
			return fmt.Errorf("%s must equal %s", name, expected)
		}
	}
	for _, name := range []string{"HOME", "PATH", "SOURCE_DATE_EPOCH"} {
		if values[name] == "" {
			return fmt.Errorf("required environment variable %s is absent", name)
		}
	}
	if !filepath.IsAbs(values["HOME"]) {
		return errors.New("HOME must be task-private and absolute")
	}
	if !decimalPattern.MatchString(values["SOURCE_DATE_EPOCH"]) {
		return errors.New("SOURCE_DATE_EPOCH is not canonical unsigned decimal")
	}
	pathParts := strings.Split(values["PATH"], ":")
	if len(pathParts) != 1 || !filepath.IsAbs(pathParts[0]) {
		return errors.New("PATH must name exactly one absolute allowlisted wrapper directory")
	}
	cleanPath := filepath.Clean(pathParts[0])
	for _, forbidden := range []string{"/bin", "/sbin", "/usr/bin", "/usr/sbin", "/usr/local/bin"} {
		if cleanPath == forbidden {
			return fmt.Errorf("ambient PATH directory %s is forbidden", cleanPath)
		}
	}
	if _, err := strconv.ParseUint(values["SOURCE_DATE_EPOCH"], 10, 64); err != nil {
		return errors.New("SOURCE_DATE_EPOCH exceeds uint64")
	}
	if laneKind == "GO_RELEASE_TOOLS" {
		for name, expected := range map[string]string{
			"CGO_ENABLED": "0",
			"GOARCH":      "amd64",
			"GOENV":       "off",
			"GOFLAGS":     "-buildvcs=false -trimpath",
			"GOOS":        "linux",
			"GOTOOLCHAIN": "local",
		} {
			if values[name] != expected {
				return fmt.Errorf("GO_RELEASE_TOOLS %s must equal %q", name, expected)
			}
		}
	}
	return nil
}

func validateLimits(value limitProfile, generic any) error {
	if value.Schema !=
		"https://tetra-lang.org/schemas/release/limit-profile.v1.schema.json" ||
		value.ProfileKind == "" {
		return errors.New("limit profile identity mismatch")
	}
	if value.CPUMax == 0 || value.WallSeconds == 0 || value.RSSBytes == 0 ||
		value.FDMax == 0 || value.PIDsMax == 0 || value.OutputBytes == 0 ||
		value.LogBytes == 0 || value.InstructionCap == 0 || value.Jobs == 0 {
		return errors.New("limit profile must bind nonzero finite resource ceilings")
	}
	object, ok := generic.(map[string]any)
	if !ok {
		return errors.New("limit profile is not an object")
	}
	if err := verifyObjectID(object, "tetra.release.limit-profile.v1", "limits_id"); err != nil {
		return fmt.Errorf("limit profile identity: %w", err)
	}
	return nil
}

func validateNonclaims(value nonclaimSet, generic any) error {
	if value.Schema !=
		"https://tetra-lang.org/schemas/release/nonclaim-set.v1.schema.json" ||
		value.ClaimCount != len(value.Claims) {
		return errors.New("nonclaim set count or schema mismatch")
	}
	if err := requireSortedUnique(value.Claims, "nonclaims"); err != nil {
		return err
	}
	object, ok := generic.(map[string]any)
	if !ok {
		return errors.New("nonclaim set is not an object")
	}
	expected, err := framedDigest("tetra.release.nonclaim-set.v1.ordered-claims", object["claims"])
	if err != nil {
		return err
	}
	if value.OrderedClaimsSHA256 != expected {
		return errors.New("ordered nonclaim digest mismatch")
	}
	if err := verifyObjectID(object, "tetra.release.nonclaim-set.v1", "nonclaim_set_id"); err != nil {
		return fmt.Errorf("nonclaim set identity: %w", err)
	}
	return nil
}

func validateBoundObject(raw []byte) error {
	object, err := decodeObject(raw)
	if err != nil {
		return err
	}
	if stringValue(object, "schema") !=
		"https://tetra-lang.org/schemas/release/object-binding.v1.schema.json" ||
		stringValue(object, "object_kind") == "" ||
		!sha256Pattern.MatchString(stringValue(object, "object_id")) ||
		!sha256Pattern.MatchString(stringValue(object, "sha256")) ||
		stringValue(object, "path") == "" {
		return errors.New("object binding fields are absent or malformed")
	}
	return verifyObjectID(object, "tetra.release.object-binding.v1", "binding_id")
}

func validateNestedIdentity(raw []byte, schema, domain, key string) error {
	object, err := decodeObject(raw)
	if err != nil {
		return err
	}
	if stringValue(object, "schema") != schema {
		return errors.New("nested schema identity mismatch")
	}
	return verifyObjectID(object, domain, key)
}

func loadDependencyGraph(raw []byte) (dependencyGraph, error) {
	if _, err := canonical.CanonicalizeBounded(raw, maxLockBytes); err != nil {
		return nil, fmt.Errorf("task graph canonical JSON: %w", err)
	}
	var document struct {
		Tasks          []graphTask `json:"tasks"`
		BootstrapTasks []graphTask `json:"bootstrap_tasks"`
		Conditional    []struct {
			From string `json:"from"`
			To   string `json:"to"`
		} `json:"conditional_edges"`
	}
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.UseNumber()
	if err := decoder.Decode(&document); err != nil {
		return nil, fmt.Errorf("task graph schema: %w", err)
	}
	if err := requireEOF(decoder); err != nil {
		return nil, fmt.Errorf("task graph schema: %w", err)
	}
	graph := dependencyGraph{}
	all := append(append([]graphTask(nil), document.BootstrapTasks...), document.Tasks...)
	for _, task := range all {
		if task.ID == "" {
			return nil, errors.New("task graph contains empty task ID")
		}
		if _, exists := graph[task.ID]; exists {
			return nil, fmt.Errorf("duplicate task graph ID %s", task.ID)
		}
		graph[task.ID] = nil
	}
	for _, task := range all {
		predecessors := task.UnifiedHardPredecessors
		if predecessors == nil {
			predecessors = task.HardPredecessors
		}
		for _, predecessor := range predecessors {
			if _, ok := graph[predecessor]; !ok {
				return nil, fmt.Errorf("unknown graph predecessor %s", predecessor)
			}
			graph[predecessor] = append(graph[predecessor], task.ID)
		}
	}
	for _, edge := range document.Conditional {
		if _, fromOK := graph[edge.From]; !fromOK {
			return nil, fmt.Errorf("unknown conditional source %s", edge.From)
		}
		if _, toOK := graph[edge.To]; !toOK {
			return nil, fmt.Errorf("unknown conditional target %s", edge.To)
		}
		graph[edge.From] = append(graph[edge.From], edge.To)
	}
	for taskID := range graph {
		sort.Strings(graph[taskID])
		graph[taskID] = deduplicate(graph[taskID])
	}
	return graph, nil
}

type graphTask struct {
	ID                      string   `json:"id"`
	HardPredecessors        []string `json:"hard_predecessors"`
	UnifiedHardPredecessors []string `json:"unified_hard_predecessors"`
}

func graphClosure(graph dependencyGraph, roots []string) []string {
	seen := map[string]bool{}
	stack := append([]string(nil), roots...)
	for len(stack) > 0 {
		current := stack[len(stack)-1]
		stack = stack[:len(stack)-1]
		if seen[current] {
			continue
		}
		seen[current] = true
		stack = append(stack, graph[current]...)
	}
	result := make([]string, 0, len(seen))
	for taskID := range seen {
		result = append(result, taskID)
	}
	sort.Strings(result)
	return result
}

func validateWorkflowPins(files map[string][]byte) error {
	if len(files) == 0 {
		return errors.New("workflow tree contains no YAML files")
	}
	paths := make([]string, 0, len(files))
	for path := range files {
		paths = append(paths, path)
	}
	sort.Strings(paths)
	for _, path := range paths {
		raw := files[path]
		if len(raw) == 0 || len(raw) > maxWorkflowSize || !utf8.Valid(raw) {
			return fmt.Errorf("workflow %s byte or UTF-8 limit mismatch", path)
		}
		text := string(raw)
		if strings.Contains(text, "ubuntu-latest") ||
			strings.Contains(text, "windows-latest") ||
			strings.Contains(text, "macos-latest") {
			return fmt.Errorf("workflow %s contains a floating runner label", path)
		}
		for _, label := range ubuntuLabelPattern.FindAllString(text, -1) {
			if label != "ubuntu-24.04" {
				return fmt.Errorf("workflow %s Linux runner %s differs from ubuntu-24.04", path, label)
			}
		}
		if strings.Contains(text, "github.com/rhysd/actionlint/cmd/actionlint@") {
			return fmt.Errorf(
				"workflow %s performs a network actionlint module install; "+
					"use the evidence-bound executable",
				path,
			)
		}
		for _, match := range usesPattern.FindAllStringSubmatch(text, -1) {
			ref := strings.Trim(match[1], `"'`)
			if strings.HasPrefix(ref, "./") {
				continue
			}
			if strings.HasPrefix(ref, "docker://") {
				if !regexp.MustCompile(`@sha256:[0-9a-f]{64}$`).MatchString(ref) {
					return fmt.Errorf("workflow %s has floating container action %s", path, ref)
				}
				continue
			}
			name, _, ok := strings.Cut(ref, "@")
			if !ok {
				return fmt.Errorf("workflow %s action %s has no immutable ref", path, ref)
			}
			expected, known := frozenActionRefs[name]
			if !known || ref != expected {
				return fmt.Errorf("workflow %s action %s differs from the frozen TD-010 ref", path, ref)
			}
		}
		for _, match := range goVersionPattern.FindAllStringSubmatch(text, -1) {
			if match[1] != "1.26.5" {
				return fmt.Errorf("workflow %s Go version %s differs from 1.26.5", path, match[1])
			}
		}
	}
	return nil
}

func readWorkflowFiles(root string) (map[string][]byte, error) {
	result := map[string][]byte{}
	err := filepath.WalkDir(root, func(path string, entry fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if entry.Type()&os.ModeSymlink != 0 {
			return fmt.Errorf("workflow symlink is forbidden: %s", path)
		}
		if entry.IsDir() {
			return nil
		}
		ext := strings.ToLower(filepath.Ext(path))
		if ext != ".yml" && ext != ".yaml" {
			return fmt.Errorf("unexpected non-YAML workflow member: %s", path)
		}
		info, err := entry.Info()
		if err != nil {
			return err
		}
		if info.Size() <= 0 || info.Size() > maxWorkflowSize || !info.Mode().IsRegular() {
			return fmt.Errorf("workflow member size or type mismatch: %s", path)
		}
		raw, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		relative, err := filepath.Rel(root, path)
		if err != nil {
			return err
		}
		result[filepath.ToSlash(relative)] = raw
		return nil
	})
	return result, err
}

func decodeStrict(raw []byte, target any) error {
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.DisallowUnknownFields()
	decoder.UseNumber()
	if err := decoder.Decode(target); err != nil {
		return err
	}
	if err := requireEOF(decoder); err != nil {
		return err
	}
	return nil
}

func decodeObject(raw []byte) (map[string]any, error) {
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.UseNumber()
	var value map[string]any
	if err := decoder.Decode(&value); err != nil {
		return nil, err
	}
	if value == nil {
		return nil, errors.New("JSON root is not an object")
	}
	if err := requireEOF(decoder); err != nil {
		return nil, err
	}
	return value, nil
}

func requireEOF(decoder *json.Decoder) error {
	var trailing any
	if err := decoder.Decode(&trailing); err != io.EOF {
		if err == nil {
			return errors.New("JSON has trailing value")
		}
		return err
	}
	return nil
}

func verifyObjectID(value map[string]any, domain, key string) error {
	observed := stringValue(value, key)
	if !sha256Pattern.MatchString(observed) {
		return fmt.Errorf("%s is absent or malformed", key)
	}
	body := make(map[string]any, len(value)-1)
	for name, item := range value {
		if name != key {
			body[name] = item
		}
	}
	expected, err := framedDigest(domain, body)
	if err != nil {
		return err
	}
	if observed != expected {
		return fmt.Errorf("%s mismatch", key)
	}
	return nil
}

func framedDigest(domain string, value any) (string, error) {
	raw, err := json.Marshal(value)
	if err != nil {
		return "", err
	}
	payload, err := canonical.CanonicalizeBounded(raw, maxLockBytes)
	if err != nil {
		return "", err
	}
	frame := make([]byte, 0, len(domain)+9+len(payload))
	frame = append(frame, domain...)
	frame = append(frame, 0)
	var width [8]byte
	binary.BigEndian.PutUint64(width[:], uint64(len(payload)))
	frame = append(frame, width[:]...)
	frame = append(frame, payload...)
	return sha256Hex(frame), nil
}

func requireSortedUnique(values []string, name string) error {
	for index, value := range values {
		if value == "" {
			return fmt.Errorf("%s contains an empty member", name)
		}
		if index > 0 && values[index-1] >= value {
			return fmt.Errorf("%s is not strictly byte-sorted and duplicate-free", name)
		}
	}
	return nil
}

func deduplicate(values []string) []string {
	if len(values) < 2 {
		return values
	}
	result := values[:1]
	for _, value := range values[1:] {
		if value != result[len(result)-1] {
			result = append(result, value)
		}
	}
	return result
}

func equalStrings(left, right []string) bool {
	if len(left) != len(right) {
		return false
	}
	for index := range left {
		if left[index] != right[index] {
			return false
		}
	}
	return true
}

func stringValue(value map[string]any, key string) string {
	result, _ := value[key].(string)
	return result
}

func sha256Hex(value []byte) string {
	digest := sha256.Sum256(value)
	return hex.EncodeToString(digest[:])
}
