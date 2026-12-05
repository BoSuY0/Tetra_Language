package release_v10

import (
	"bytes"
	"crypto/sha256"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

const (
	p75GraphPath = "docs/contracts/release/" +
		"v1-security-authority-graph.v1.json"
	p75GraphSchemaPath = "docs/contracts/release/" +
		"v1-security-authority-graph.v1.schema.json"
	p75GraphContractPath = "docs/architecture/" +
		"security_authority_graph_v1.md"
	p75ReportSchemaPath = "docs/contracts/release/" +
		"v1-security-architecture-validation-report.v2.schema.json"
	p75TaskGraphPath = "docs/contracts/release/" +
		"v1-roadmap-task-graph.v1.json"
	p75AuthorityRegistryPath = "docs/contracts/release/" +
		"v1-authority-block-registry.v1.json"
	p75AuthorityRegistrySchemaPath = "docs/contracts/release/" +
		"v1-authority-block-registry.v1.schema.json"
	p75WorkerGeometryPath = "docs/architecture/" +
		"broker_worker_stack_geometry_v1.md"
	p75ValidatorRelative = "scripts/release/v1_0/" +
		"validate-p75-security-contract.py"
	p75TestRelative = "tools/scriptstest/release_v10/" +
		"p75_security_contract_test.go"
	p75GraphSHA256      = "78e06c10073c744547744b934f8d81620deda49b64e72b857eb8c2a2d48b2843"
	p75AuthoritySHA256  = "46e41395a17ea4d9cd3fb17f09d9665b71efd47eaf6c32574d6a0d8c6b2f85e6"
	p75GraphValueSHA256 = "66e5839cd4f3697b851f72f451d746d3f359674b116467f18c6f4e55f122e9cd"
)

type p75AuthorityNode struct {
	DecisionID              string `json:"decision_id"`
	ID                      string `json:"id"`
	ImplementationOwnerTask string `json:"implementation_owner_task"`
	Marker                  string `json:"marker"`
	OwnerOutputOrdinal      int    `json:"owner_output_ordinal"`
	Path                    string `json:"path"`
	ProjectionBytes         int    `json:"projection_bytes"`
	ProjectionSHA256        string `json:"projection_sha256"`
}

type p75AuthorityEdge struct {
	Consumer string `json:"consumer"`
	Producer string `json:"producer"`
	Purpose  string `json:"purpose"`
}

type p75AuthorityGraph struct {
	ArchitectureState string             `json:"architecture_state"`
	ClaimScope        string             `json:"claim_scope"`
	Edges             []p75AuthorityEdge `json:"edges"`
	Nodes             []p75AuthorityNode `json:"nodes"`
	Schema            string             `json:"schema"`
}

type p75FixtureTask struct {
	HardPredecessors []string `json:"hard_predecessors"`
	ID               string   `json:"id"`
}

type p75AuthorityRegistryDocument struct {
	Path string `json:"path"`
}

type p75AuthorityRegistryEntry struct {
	AuthorityClass string   `json:"authority_class"`
	EntryID        string   `json:"entry_id_sha256"`
	Lifecycle      string   `json:"lifecycle"`
	Path           string   `json:"path"`
	SelectorLines  []string `json:"selector_lines"`
}

type p75AuthorityRegistryPredecessor struct {
	ArchivePath string `json:"archive_path"`
}

type p75AuthorityRegistry struct {
	Documents   []p75AuthorityRegistryDocument  `json:"documents"`
	Entries     []p75AuthorityRegistryEntry     `json:"entries"`
	Predecessor p75AuthorityRegistryPredecessor `json:"predecessor"`
}

type p75SuccessReport struct {
	ArchitectureAuthoritySHA256 string `json:"architecture_authority_sha256"`
	ArchitectureGraphSHA256     string `json:"architecture_graph_sha256"`
	AuthorityCount              int    `json:"authority_count"`
	AuthorityEdgeCount          int    `json:"authority_edge_count"`
	CaptureASHA256              string `json:"capture_a_sha256"`
	CaptureBSHA256              string `json:"capture_b_sha256"`
	ClaimScope                  string `json:"claim_scope"`
	Code                        string `json:"code"`
	Detail                      string `json:"detail"`
	ImplementationEvidence      string `json:"implementation_evidence"`
	InputSHA256                 string `json:"input_sha256"`
	RuntimeEvidence             string `json:"runtime_evidence"`
	Schema                      string `json:"schema"`
	Status                      string `json:"status"`
}

func p75ValidatorPath(root string) string {
	return filepath.Join(root, filepath.FromSlash(p75ValidatorRelative))
}

func runP75Validator(
	t *testing.T,
	root string,
	extra ...string,
) (map[string]any, []byte, error) {
	t.Helper()
	args := []string{
		p75ValidatorPath(root),
		"--root", root,
		"--json",
	}
	args = append(args, extra...)
	cmd := exec.Command("python3", args...)
	out, err := cmd.CombinedOutput()
	var report map[string]any
	if decodeErr := json.Unmarshal(out, &report); decodeErr != nil {
		t.Fatalf("decode P75 validator report: %v\n%s", decodeErr, out)
	}
	return report, out, err
}

func requireP75Failure(
	t *testing.T,
	root string,
	code string,
	extra ...string,
) map[string]any {
	t.Helper()
	report, out, err := runP75Validator(t, root, extra...)
	if err == nil {
		t.Fatalf("validator accepted invalid fixture:\n%s", out)
	}
	wantKeys := []string{"code", "detail", "schema", "status"}
	gotKeys := sortedP75MapKeys(report)
	if strings.Join(gotKeys, ",") != strings.Join(wantKeys, ",") {
		t.Fatalf("failure keys = %v, want %v\n%s", gotKeys, wantKeys, out)
	}
	if report["status"] != "FAIL" || report["code"] != code {
		t.Fatalf("failure = %#v, want code %s\n%s", report, code, out)
	}
	return report
}

func sortedP75MapKeys(value map[string]any) []string {
	keys := make([]string, 0, len(value))
	for key := range value {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	return keys
}

func readP75Graph(t *testing.T, root string) p75AuthorityGraph {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(p75GraphPath)))
	if err != nil {
		t.Fatal(err)
	}
	var graph p75AuthorityGraph
	if err := json.Unmarshal(raw, &graph); err != nil {
		t.Fatal(err)
	}
	return graph
}

func readP75AuthorityRegistry(t *testing.T, root string) p75AuthorityRegistry {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join(
		root,
		filepath.FromSlash(p75AuthorityRegistryPath),
	))
	if err != nil {
		t.Fatal(err)
	}
	var registry p75AuthorityRegistry
	if err := json.Unmarshal(raw, &registry); err != nil {
		t.Fatal(err)
	}
	return registry
}

func writeP75Graph(t *testing.T, root string, graph p75AuthorityGraph) {
	t.Helper()
	raw, err := json.MarshalIndent(graph, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	raw = append(raw, '\n')
	path := filepath.Join(root, filepath.FromSlash(p75GraphPath))
	if err := os.WriteFile(path, raw, 0o600); err != nil {
		t.Fatal(err)
	}
}

func p75CanonicalGraphValue(t *testing.T, root string) ([]byte, string) {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join(
		root,
		filepath.FromSlash(p75GraphPath),
	))
	if err != nil {
		t.Fatal(err)
	}
	var value any
	if err := json.Unmarshal(raw, &value); err != nil {
		t.Fatal(err)
	}
	canonical, err := json.Marshal(value)
	if err != nil {
		t.Fatal(err)
	}
	preimage := make(
		[]byte,
		len("TETRA_SECURITY_AUTHORITY_GRAPH_VALUE_V2\x00")+8+
			len(canonical),
	)
	offset := copy(
		preimage,
		[]byte("TETRA_SECURITY_AUTHORITY_GRAPH_VALUE_V2\x00"),
	)
	binary.BigEndian.PutUint64(preimage[offset:offset+8], uint64(len(canonical)))
	copy(preimage[offset+8:], canonical)
	digest := sha256.Sum256(preimage)
	return canonical, fmt.Sprintf("%x", digest)
}

func copyP75File(t *testing.T, root, relative string) {
	t.Helper()
	source := filepath.Join(repoRoot(t), filepath.FromSlash(relative))
	raw, err := os.ReadFile(source)
	if err != nil {
		t.Fatalf("read fixture source %s: %v", relative, err)
	}
	destination := filepath.Join(root, filepath.FromSlash(relative))
	if err := os.MkdirAll(filepath.Dir(destination), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(destination, raw, 0o600); err != nil {
		t.Fatal(err)
	}
}

func buildP75SecurityFixture(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	graph := readP75Graph(t, repoRoot(t))
	paths := []string{
		p75GraphPath,
		p75GraphSchemaPath,
		p75GraphContractPath,
		p75ReportSchemaPath,
		p75AuthorityRegistryPath,
		p75AuthorityRegistrySchemaPath,
		p75WorkerGeometryPath,
		p75ValidatorRelative,
		p75TestRelative,
	}
	seen := map[string]bool{}
	for _, path := range paths {
		seen[path] = true
		copyP75File(t, root, path)
	}
	for _, node := range graph.Nodes {
		if !seen[node.Path] {
			seen[node.Path] = true
			copyP75File(t, root, node.Path)
		}
	}
	registry := readP75AuthorityRegistry(t, repoRoot(t))
	if registry.Predecessor.ArchivePath != "" &&
		!seen[registry.Predecessor.ArchivePath] {
		seen[registry.Predecessor.ArchivePath] = true
		copyP75File(t, root, registry.Predecessor.ArchivePath)
	}
	for _, document := range registry.Documents {
		if !seen[document.Path] {
			seen[document.Path] = true
			copyP75File(t, root, document.Path)
		}
	}
	lockPath := filepath.Join(
		root,
		".workflow",
		"tetra-v1-roadmap-ultra-rearchitecture",
		".authority-publication.v1.lock",
	)
	if err := os.MkdirAll(filepath.Dir(lockPath), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(
		lockPath,
		[]byte("tetra.authority-publication-lock.v1\n"),
		0o600,
	); err != nil {
		t.Fatal(err)
	}
	writeP75OwnerTaskGraph(t, root)
	return root
}

func writeP75OwnerTaskGraph(t *testing.T, root string) {
	t.Helper()
	tasks := []p75FixtureTask{
		{ID: "V1-032R", HardPredecessors: []string{}},
		{ID: "V1-041P", HardPredecessors: []string{}},
		{ID: "V1-041T", HardPredecessors: []string{}},
		{
			ID:               "V1-041S",
			HardPredecessors: []string{"V1-041P", "V1-041T"},
		},
		{
			ID:               "V1-041",
			HardPredecessors: []string{"V1-041S", "V1-101"},
		},
		{
			ID:               "V1-042",
			HardPredecessors: []string{"V1-032R", "V1-041"},
		},
		{
			ID: "V1-042S",
			HardPredecessors: []string{
				"V1-032R", "V1-041S", "V1-042", "V1-101",
			},
		},
		{
			ID:               "V1-069C",
			HardPredecessors: []string{"V1-041T"},
		},
		{
			ID:               "V1-073",
			HardPredecessors: []string{"V1-101T"},
		},
		{
			ID: "V1-073R",
			HardPredecessors: []string{
				"V1-042", "V1-073", "V1-101", "V1-101T",
			},
		},
		{
			ID: "V1-074",
			HardPredecessors: []string{
				"V1-041P", "V1-041S", "V1-069C", "V1-073", "V1-073R",
				"V1-101T",
			},
		},
		{
			ID: "V1-075",
			HardPredecessors: []string{
				"V1-041P", "V1-041S", "V1-041T", "V1-101",
			},
		},
		{ID: "V1-101", HardPredecessors: []string{}},
		{
			ID:               "V1-101T",
			HardPredecessors: []string{"V1-101"},
		},
		{
			ID: "V1-104",
			HardPredecessors: []string{
				"V1-032R", "V1-042S", "V1-074", "V1-075",
				"V1-101", "V1-101T",
			},
		},
	}
	value := map[string]any{
		"schema":     "tetra.v1.roadmap.task-graph.v1",
		"task_count": len(tasks),
		"tasks":      tasks,
	}
	raw, err := json.MarshalIndent(value, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	raw = append(raw, '\n')
	path := filepath.Join(root, filepath.FromSlash(p75TaskGraphPath))
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, raw, 0o600); err != nil {
		t.Fatal(err)
	}
}

func mutateP75File(
	t *testing.T,
	root string,
	relative string,
	old string,
	replacement string,
) {
	t.Helper()
	path := filepath.Join(root, filepath.FromSlash(relative))
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(raw), old) {
		t.Fatalf("mutation source missing in %s: %q", relative, old)
	}
	mutated := strings.Replace(string(raw), old, replacement, 1)
	if err := os.WriteFile(path, []byte(mutated), 0o600); err != nil {
		t.Fatal(err)
	}
}

func p75AuthorityTagFixture(
	t *testing.T,
	root string,
) (string, []byte, string, string) {
	t.Helper()
	registry := readP75AuthorityRegistry(t, root)
	var selected p75AuthorityRegistryEntry
	for _, entry := range registry.Entries {
		if entry.Lifecycle == "LIVE_REQUIRED" &&
			entry.AuthorityClass == "CANONICAL_PREIMAGE" {
			selected = entry
			break
		}
	}
	if selected.EntryID == "" {
		t.Fatal("canonical authority entry is absent")
	}
	path := filepath.Join(root, filepath.FromSlash(selected.Path))
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	opener := []byte("<!-- TETRA-AUTHORITY-DIGEST-V1\n")
	needle := []byte("entry_id=" + selected.EntryID + "\n")
	entryOffset := bytes.Index(raw, needle)
	if entryOffset < 0 {
		t.Fatal("selected authority tag is absent")
	}
	start := bytes.LastIndex(raw[:entryOffset], opener)
	endRelative := bytes.Index(raw[entryOffset:], []byte("\n-->\n"))
	if start < 0 || endRelative < 0 {
		t.Fatal("selected authority tag framing is absent")
	}
	end := entryOffset + endRelative + len("\n-->\n")
	tag := append([]byte(nil), raw[start:end]...)
	lines := bytes.Split(tag, []byte{'\n'})
	if len(lines) != 5 || !bytes.HasPrefix(lines[2], []byte("payload_sha256=")) {
		t.Fatalf("selected authority tag is malformed: %q", tag)
	}
	digest := string(bytes.TrimPrefix(lines[2], []byte("payload_sha256=")))
	return selected.Path, tag, selected.EntryID, digest
}

func replaceP75AuthorityTag(
	t *testing.T,
	root string,
	relative string,
	old []byte,
	replacement []byte,
) {
	t.Helper()
	path := filepath.Join(root, filepath.FromSlash(relative))
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if bytes.Count(raw, old) != 1 {
		t.Fatalf("authority tag replacement count = %d, want 1",
			bytes.Count(raw, old))
	}
	raw = bytes.Replace(raw, old, replacement, 1)
	if err := os.WriteFile(path, raw, 0o600); err != nil {
		t.Fatal(err)
	}
}

func TestP75FourLineAuthorityTagMutationCorpus(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name   string
		mutate func([]byte, string, string) []byte
	}{
		{
			name: "legacy one-line",
			mutate: func(_ []byte, entryID, digest string) []byte {
				return []byte(fmt.Sprintf(
					"<!-- TETRA-AUTHORITY-DIGEST-V1 entry=%s sha256=%s -->\n",
					entryID,
					digest,
				))
			},
		},
		{
			name: "nonadjacent",
			mutate: func(tag []byte, _, _ string) []byte {
				return append([]byte{'\n'}, tag...)
			},
		},
		{
			name: "wrong digest",
			mutate: func(tag []byte, _ string, digest string) []byte {
				return bytes.Replace(
					tag,
					[]byte("payload_sha256="+digest),
					[]byte("payload_sha256="+strings.Repeat("0", 64)),
					1,
				)
			},
		},
		{
			name: "missing entry field",
			mutate: func(tag []byte, entryID, _ string) []byte {
				return bytes.Replace(
					tag,
					[]byte("entry_id="+entryID+"\n"),
					nil,
					1,
				)
			},
		},
		{
			name: "reordered fields",
			mutate: func(_ []byte, entryID, digest string) []byte {
				return []byte(
					"<!-- TETRA-AUTHORITY-DIGEST-V1\n" +
						"payload_sha256=" + digest + "\n" +
						"entry_id=" + entryID + "\n-->\n",
				)
			},
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()
			root := buildP75SecurityFixture(t)
			relative, tag, entryID, digest := p75AuthorityTagFixture(t, root)
			replaceP75AuthorityTag(
				t,
				root,
				relative,
				tag,
				test.mutate(tag, entryID, digest),
			)
			requireP75Failure(t, root, "P75A215_AUTHORITY_TAG")
		})
	}

	for _, name := range []string{"duplicate", "mixed legacy"} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			root := buildP75SecurityFixture(t)
			relative, tag, entryID, digest := p75AuthorityTagFixture(t, root)
			path := filepath.Join(root, filepath.FromSlash(relative))
			document, err := os.ReadFile(path)
			if err != nil {
				t.Fatal(err)
			}
			extra := tag
			if name == "mixed legacy" {
				extra = []byte(fmt.Sprintf(
					"<!-- TETRA-AUTHORITY-DIGEST-V1 entry=%s sha256=%s -->\n",
					entryID,
					digest,
				))
			}
			document = append(document, extra...)
			if err := os.WriteFile(path, document, 0o600); err != nil {
				t.Fatal(err)
			}
			requireP75Failure(t, root, "P75A215_AUTHORITY_TAG")
		})
	}
}

func mutateP75ProjectionRow(
	t *testing.T,
	root string,
	relative string,
	marker string,
	old string,
	replacement string,
) {
	t.Helper()
	path := filepath.Join(root, filepath.FromSlash(relative))
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	begin := "<!-- BEGIN " + marker + " -->\n" +
		"\x60\x60\x60text\n"
	end := "\x60\x60\x60\n<!-- END " + marker + " -->"
	start := strings.Index(string(raw), begin)
	if start < 0 {
		t.Fatalf("projection opener missing: %s", marker)
	}
	start += len(begin)
	finishOffset := strings.Index(string(raw[start:]), end)
	if finishOffset < 0 {
		t.Fatalf("projection closer missing: %s", marker)
	}
	finish := start + finishOffset
	projection := string(raw[start:finish])
	if !strings.Contains(projection, old) {
		t.Fatalf("projection row missing in %s: %q", marker, old)
	}
	projection = strings.Replace(projection, old, replacement, 1)
	mutated := append([]byte(nil), raw[:start]...)
	mutated = append(mutated, []byte(projection)...)
	mutated = append(mutated, raw[finish:]...)
	if err := os.WriteFile(path, mutated, 0o600); err != nil {
		t.Fatal(err)
	}
}

func TestP75SecurityAuthorityGraphArchitectureOnly(t *testing.T) {
	t.Parallel()
	root := buildP75SecurityFixture(t)
	reportMap, out, err := runP75Validator(t, root)
	if err != nil {
		t.Fatalf("architecture validation failed: %v\n%s", err, out)
	}
	var report p75SuccessReport
	if err := json.Unmarshal(out, &report); err != nil {
		t.Fatal(err)
	}
	wantKeys := []string{
		"architecture_authority_sha256",
		"architecture_graph_sha256",
		"authority_count",
		"authority_edge_count",
		"capture_a_sha256",
		"capture_b_sha256",
		"claim_scope",
		"code",
		"detail",
		"implementation_evidence",
		"input_sha256",
		"runtime_evidence",
		"schema",
		"status",
	}
	sort.Strings(wantKeys)
	if got := sortedP75MapKeys(reportMap); strings.Join(got, ",") !=
		strings.Join(wantKeys, ",") {
		t.Fatalf("success keys = %v, want %v", got, wantKeys)
	}
	if report.Schema !=
		"tetra.release.security-architecture-validation-report.v2" ||
		report.Status != "PLAN_CONSISTENT" ||
		report.Code != "P75A200_PLAN_CONSISTENT" ||
		report.ClaimScope != "ARCHITECTURE_ONLY" ||
		report.ImplementationEvidence != "NOT_EVALUATED" ||
		report.RuntimeEvidence != "NOT_EVALUATED" ||
		report.Detail != "ALL_18_AUTHORITIES_AND_37_EDGES_CONSISTENT" {
		t.Fatalf("architecture/runtime boundary drifted: %#v", report)
	}
	if report.AuthorityCount != 18 || report.AuthorityEdgeCount != 37 {
		t.Fatalf("authority cardinality drifted: %#v", report)
	}
	if report.ArchitectureGraphSHA256 != p75GraphSHA256 ||
		report.ArchitectureAuthoritySHA256 != p75AuthoritySHA256 {
		t.Fatalf("authority digest drifted: %#v", report)
	}
	if report.CaptureASHA256 != report.CaptureBSHA256 {
		t.Fatalf("capture replay differs: %#v", report)
	}
	for name, digest := range map[string]string{
		"capture": report.CaptureASHA256,
		"input":   report.InputSHA256,
	} {
		if len(digest) != 64 {
			t.Fatalf("%s is not SHA-256: %q", name, digest)
		}
	}
}

func TestP75P207CanonicalGraphValue(t *testing.T) {
	t.Parallel()
	canonical, digest := p75CanonicalGraphValue(t, repoRoot(t))
	if len(canonical) != 9804 {
		t.Fatalf("canonical graph value bytes = %d, want 9804", len(canonical))
	}
	if digest != p75GraphValueSHA256 {
		t.Fatalf("canonical graph value digest = %s, want %s", digest, p75GraphValueSHA256)
	}
}

func TestP75P207PredecessorPinsRejectCurrentGraph(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name        string
		current     [2]string
		predecessor [2]string
		code        string
	}{
		{
			name: "predecessor_graph",
			current: [2]string{
				"78e06c10073c744547744b934f8d8162",
				"0deda49b64e72b857eb8c2a2d48b2843",
			},
			predecessor: [2]string{
				"cb033d5c0cb09d6bc748eafeca1ed52d",
				"3e3b1fbd4dac1875f3636a457c2388c3",
			},
			code: "P75A203_INVENTORY_MISMATCH",
		},
		{
			name: "predecessor_graph_schema",
			current: [2]string{
				"bf70df5ccc9b1e59aff689152f851364",
				"9761d21e16843a669c4664cbccc15d89",
			},
			predecessor: [2]string{
				"993cbf6d9a077943569a10b8b4c641c8",
				"0a7cb0f75632cb57eb879ad9011b856f",
			},
			code: "P75A202_SCHEMA_MISMATCH",
		},
		{
			name: "predecessor_closure",
			current: [2]string{
				"46e41395a17ea4d9cd3fb17f09d9665b",
				"71efd47eaf6c32574d6a0d8c6b2f85e6",
			},
			predecessor: [2]string{
				"1fd831b60b1b33e91406ccbf3013556f",
				"009e2707678dd58933330ad544c468f2",
			},
			code: "P75A212_HASH_MISMATCH",
		},
		{
			name: "predecessor_graph_value",
			current: [2]string{
				"66e5839cd4f3697b851f72f451d746d3",
				"f359674b116467f18c6f4e55f122e9cd",
			},
			predecessor: [2]string{
				"2f6af3b4dd6ec3cd85d7e0b379770e6",
				"46a953f2f3e6d904082514401f953620b",
			},
			code: "P75A212_HASH_MISMATCH",
		},
		{
			name: "predecessor_contract_projection",
			current: [2]string{
				"246dd92ab1785c99f16fc024f118277f",
				"9e09414f5c516c562bc7b2f9e52ba4cf",
			},
			predecessor: [2]string{
				"4c0d7546f107345c2fb63244dade4e43",
				"301a8b418eacaea0a4e86c5ab0b22f0d",
			},
			code: "P75A212_HASH_MISMATCH",
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()
			root := buildP75SecurityFixture(t)
			for index := range test.current {
				mutateP75File(
					t,
					root,
					p75ValidatorRelative,
					test.current[index],
					test.predecessor[index],
				)
			}
			requireP75Failure(t, root, test.code)
		})
	}
}

func TestP75P207SwappedNodeMarkerAndStaleParentReject(t *testing.T) {
	t.Parallel()
	t.Run("swapped_graph_contract_marker", func(t *testing.T) {
		t.Parallel()
		root := buildP75SecurityFixture(t)
		mutateP75File(
			t,
			root,
			p75GraphContractPath,
			"<!-- BEGIN SECURITY_AUTHORITY_GRAPH_V2 -->",
			"<!-- BEGIN SECURITY_AUTHORITY_GRAPH_V1 -->",
		)
		requireP75Failure(t, root, "P75A206_PROJECTION_MISMATCH")
	})
	t.Run("swapped_node_marker", func(t *testing.T) {
		t.Parallel()
		root := buildP75SecurityFixture(t)
		graph := readP75Graph(t, root)
		graph.Nodes[0].Marker, graph.Nodes[1].Marker =
			graph.Nodes[1].Marker, graph.Nodes[0].Marker
		writeP75Graph(t, root, graph)
		requireP75Failure(t, root, "P75A203_INVENTORY_MISMATCH")
	})
	t.Run("stale_parent", func(t *testing.T) {
		t.Parallel()
		root := buildP75SecurityFixture(t)
		graph := readP75Graph(t, root)
		nodes := make(map[string]p75AuthorityNode, len(graph.Nodes))
		for _, node := range graph.Nodes {
			nodes[node.ID] = node
		}
		edge := graph.Edges[0]
		consumer := nodes[edge.Consumer]
		producer := nodes[edge.Producer]
		stale := graph.Nodes[len(graph.Nodes)-1].ProjectionSHA256
		if stale == producer.ProjectionSHA256 {
			stale = graph.Nodes[len(graph.Nodes)-2].ProjectionSHA256
		}
		old := "parent." + edge.Producer +
			".projection_sha256=" + producer.ProjectionSHA256
		replacement := "parent." + edge.Producer +
			".projection_sha256=" + stale
		mutateP75File(t, root, consumer.Path, old, replacement)
		requireP75Failure(t, root, "P75A207_PARENT_MISMATCH")
	})
}

func TestP75MixedAuthorityRegistryGenerationRejects(t *testing.T) {
	t.Parallel()
	root := buildP75SecurityFixture(t)
	path := filepath.Join(
		root,
		filepath.FromSlash(p75AuthorityRegistryPath),
	)
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var registry map[string]any
	if err := json.Unmarshal(raw, &registry); err != nil {
		t.Fatal(err)
	}
	current, ok := registry["registry_generation"].(string)
	if !ok {
		t.Fatalf("registry generation is not a string: %#v", registry)
	}
	switch current {
	case "4":
		registry["registry_generation"] = "3"
	case "3":
		registry["registry_generation"] = "2"
	case "2":
		registry["registry_generation"] = "1"
	default:
		t.Fatalf("unsupported current registry generation %q", current)
	}
	mutated, err := json.Marshal(registry)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, mutated, 0o600); err != nil {
		t.Fatal(err)
	}
	requireP75Failure(t, root, "P75A214_AUTHORITY_REGISTRY")
}

func TestP75EquivalentCopiesProduceSameReport(t *testing.T) {
	t.Parallel()
	firstRoot := buildP75SecurityFixture(t)
	secondRoot := buildP75SecurityFixture(t)
	_, first, firstErr := runP75Validator(t, firstRoot)
	if firstErr != nil {
		t.Fatalf("first copy validation failed: %v\n%s", firstErr, first)
	}
	_, second, secondErr := runP75Validator(t, secondRoot)
	if secondErr != nil {
		t.Fatalf("second copy validation failed: %v\n%s", secondErr, second)
	}
	if string(first) != string(second) {
		t.Fatalf(
			"byte-identical copies produced different architecture reports:\n%s\n%s",
			first,
			second,
		)
	}
}

func TestP75DocumentedRepoOptionWorks(t *testing.T) {
	t.Parallel()
	root := buildP75SecurityFixture(t)
	cmd := exec.Command(
		"python3",
		p75ValidatorPath(root),
		"--repo",
		root,
		"--json",
	)
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("documented --repo command failed: %v\n%s", err, out)
	}
	var report map[string]any
	if err := json.Unmarshal(out, &report); err != nil {
		t.Fatal(err)
	}
	if report["status"] != "PLAN_CONSISTENT" {
		t.Fatalf("documented command report = %#v", report)
	}
}

func TestP75UnknownOptionIsCanonicalFailure(t *testing.T) {
	t.Parallel()
	root := buildP75SecurityFixture(t)
	report := requireP75Failure(
		t,
		root,
		"P75A204_UNSAFE_PATH",
		"--definitely-unknown",
	)
	if report["detail"] != "invalid command line" {
		t.Fatalf("unexpected command-line failure: %#v", report)
	}
}

func TestP75InternalFailureIsNonLeakingAndNeverPublishes(t *testing.T) {
	t.Parallel()
	root := buildP75SecurityFixture(t)
	secret := "P75_SECRET_/private/validator/source"
	mutateP75File(
		t,
		root,
		p75ValidatorRelative,
		"    try:\n        args = parser.parse_args()\n",
		"    try:\n        raise RuntimeError(\""+secret+"\")\n"+
			"        args = parser.parse_args()\n",
	)
	outRelative := "reports/p75/internal.json"
	outPath := filepath.Join(root, filepath.FromSlash(outRelative))
	if err := os.MkdirAll(filepath.Dir(outPath), 0o700); err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command(
		"python3",
		p75ValidatorPath(root),
		"--root",
		root,
		"--json",
		"--out",
		outRelative,
	)
	var stdout bytes.Buffer
	var stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	err := cmd.Run()
	if err == nil {
		t.Fatalf("internal failure returned success: %s", stdout.Bytes())
	}
	var report map[string]any
	if decodeErr := json.Unmarshal(stdout.Bytes(), &report); decodeErr != nil {
		t.Fatalf("decode internal failure: %v\n%s", decodeErr, stdout.Bytes())
	}
	if report["code"] != "P75A299_INTERNAL" ||
		report["status"] != "FAIL" ||
		report["detail"] != "unexpected validator failure" {
		t.Fatalf("unexpected internal failure ABI: %#v", report)
	}
	if stderr.Len() != 0 ||
		strings.Contains(stdout.String(), secret) ||
		strings.Contains(stdout.String(), root) ||
		strings.Contains(stdout.String(), "Traceback") {
		t.Fatalf(
			"internal failure leaked diagnostic data:\nstdout=%s\nstderr=%s",
			stdout.Bytes(),
			stderr.Bytes(),
		)
	}
	if _, statErr := os.Stat(outPath); !os.IsNotExist(statErr) {
		t.Fatalf("internal failure created output: %v", statErr)
	}
}

func TestP75CurrentRepositoryRequiresFinalOwnerDAG(t *testing.T) {
	ensureTestAuthorityPublicationLock(t, repoRoot(t))
	report, out, err := runP75Validator(t, repoRoot(t))
	if err != nil {
		t.Fatalf("current owner DAG is not integrated: %v\n%#v\n%s", err, report, out)
	}
	if report["status"] != "PLAN_CONSISTENT" {
		t.Fatalf("current report is not architecture success: %#v", report)
	}
}

func TestP75EveryNodeGraphFieldMutationRejects(t *testing.T) {
	t.Parallel()
	base := readP75Graph(t, repoRoot(t))
	for index, node := range base.Nodes {
		for _, field := range []string{"bytes", "digest", "marker"} {
			t.Run(node.ID+"_"+field, func(t *testing.T) {
				t.Parallel()
				root := buildP75SecurityFixture(t)
				graph := readP75Graph(t, root)
				switch field {
				case "bytes":
					graph.Nodes[index].ProjectionBytes++
				case "digest":
					graph.Nodes[index].ProjectionSHA256 =
						strings.Repeat("0", 64)
				case "marker":
					graph.Nodes[index].Marker += "_MUTATED"
				}
				writeP75Graph(t, root, graph)
				requireP75Failure(
					t, root, "P75A203_INVENTORY_MISMATCH",
				)
			})
		}
	}
}

func TestP75GraphCardinalityAndOrderRejects(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name   string
		mutate func(*p75AuthorityGraph)
	}{
		{
			name: "sixteen_nodes",
			mutate: func(graph *p75AuthorityGraph) {
				graph.Nodes = graph.Nodes[:len(graph.Nodes)-1]
			},
		},
		{
			name: "eighteen_nodes",
			mutate: func(graph *p75AuthorityGraph) {
				graph.Nodes = append(graph.Nodes, graph.Nodes[len(graph.Nodes)-1])
			},
		},
		{
			name: "thirty_seven_edges",
			mutate: func(graph *p75AuthorityGraph) {
				graph.Edges = append(graph.Edges, graph.Edges[len(graph.Edges)-1])
			},
		},
		{
			name: "node_reorder",
			mutate: func(graph *p75AuthorityGraph) {
				graph.Nodes[0], graph.Nodes[1] = graph.Nodes[1], graph.Nodes[0]
			},
		},
		{
			name: "edge_reorder",
			mutate: func(graph *p75AuthorityGraph) {
				graph.Edges[0], graph.Edges[1] = graph.Edges[1], graph.Edges[0]
			},
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()
			root := buildP75SecurityFixture(t)
			graph := readP75Graph(t, root)
			test.mutate(&graph)
			writeP75Graph(t, root, graph)
			requireP75Failure(t, root, "P75A203_INVENTORY_MISMATCH")
		})
	}
}

func TestP75AuthorityGraphCycleRejects(t *testing.T) {
	t.Parallel()
	root := buildP75SecurityFixture(t)
	graph := readP75Graph(t, root)
	graph.Edges[len(graph.Edges)-1] = p75AuthorityEdge{
		Consumer: "ACTOR_DISTRIBUTION",
		Producer: "BROKER_READINESS",
		Purpose:  "TEST_REVERSE_EDGE",
	}
	sort.Slice(graph.Edges, func(first, second int) bool {
		left := graph.Edges[first]
		right := graph.Edges[second]
		return left.Producer+"\x00"+left.Consumer+"\x00"+left.Purpose <
			right.Producer+"\x00"+right.Consumer+"\x00"+right.Purpose
	})
	writeP75Graph(t, root, graph)
	requireP75Failure(t, root, "P75A210_CYCLE")
}

func TestP75EverySourceProjectionAndMarkerMutationRejects(t *testing.T) {
	t.Parallel()
	base := readP75Graph(t, repoRoot(t))
	for _, node := range base.Nodes {
		t.Run(node.ID+"_projection", func(t *testing.T) {
			t.Parallel()
			root := buildP75SecurityFixture(t)
			opener := "<!-- BEGIN " + node.Marker + " -->\n" +
				"\x60\x60\x60text\n"
			mutateP75File(t, root, node.Path, opener+"s", opener+"S")
			requireP75Failure(
				t, root, "P75A206_PROJECTION_MISMATCH",
			)
		})
		t.Run(node.ID+"_marker", func(t *testing.T) {
			t.Parallel()
			root := buildP75SecurityFixture(t)
			mutateP75File(
				t,
				root,
				node.Path,
				"<!-- BEGIN "+node.Marker+" -->",
				"<!-- BEGIN "+node.Marker+"_MUTATED -->",
			)
			requireP75Failure(
				t, root, "P75A206_PROJECTION_MISMATCH",
			)
		})
	}
}

func TestP75ProjectionFramingAndParentSetRejects(t *testing.T) {
	t.Parallel()
	base := readP75Graph(t, repoRoot(t))
	nodeByID := map[string]p75AuthorityNode{}
	for _, node := range base.Nodes {
		nodeByID[node.ID] = node
	}
	edge := base.Edges[0]
	producer := nodeByID[edge.Producer]
	consumer := nodeByID[edge.Consumer]
	parentRow := "parent." + edge.Producer +
		".projection_sha256=" + producer.ProjectionSHA256

	t.Run("duplicate_marker", func(t *testing.T) {
		t.Parallel()
		root := buildP75SecurityFixture(t)
		opener := "<!-- BEGIN " + consumer.Marker + " -->\n" +
			"\x60\x60\x60text\n"
		mutateP75File(t, root, consumer.Path, opener, opener+opener)
		requireP75Failure(t, root, "P75A206_PROJECTION_MISMATCH")
	})
	t.Run("missing_parent", func(t *testing.T) {
		t.Parallel()
		root := buildP75SecurityFixture(t)
		mutateP75File(t, root, consumer.Path, parentRow, "not_"+parentRow)
		requireP75Failure(t, root, "P75A207_PARENT_MISMATCH")
	})
	t.Run("extra_parent", func(t *testing.T) {
		t.Parallel()
		root := buildP75SecurityFixture(t)
		extra := "parent.UNDECLARED.projection_sha256=" +
			strings.Repeat("0", 64) + "\n"
		mutateP75File(t, root, consumer.Path, parentRow, extra+parentRow)
		requireP75Failure(t, root, "P75A207_PARENT_MISMATCH")
	})
}

func TestP75EveryParentDigestMutationRejects(t *testing.T) {
	t.Parallel()
	base := readP75Graph(t, repoRoot(t))
	nodeByID := map[string]p75AuthorityNode{}
	for _, node := range base.Nodes {
		nodeByID[node.ID] = node
	}
	for _, edge := range base.Edges {
		name := edge.Producer + "_to_" + edge.Consumer
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			root := buildP75SecurityFixture(t)
			producer := nodeByID[edge.Producer]
			consumer := nodeByID[edge.Consumer]
			old := "parent." + edge.Producer +
				".projection_sha256=" + producer.ProjectionSHA256
			replacement := "parent." + edge.Producer +
				".projection_sha256=" + strings.Repeat("0", 64)
			mutateP75File(t, root, consumer.Path, old, replacement)
			requireP75Failure(t, root, "P75A207_PARENT_MISMATCH")
		})
	}
}

func TestP75EveryEdgeAndOwnerOrdinalMutationRejects(t *testing.T) {
	t.Parallel()
	base := readP75Graph(t, repoRoot(t))
	for index, edge := range base.Edges {
		t.Run(
			fmt.Sprintf("edge_%02d_%s", index, edge.Purpose),
			func(t *testing.T) {
				t.Parallel()
				root := buildP75SecurityFixture(t)
				graph := readP75Graph(t, root)
				graph.Edges = append(
					graph.Edges[:index],
					graph.Edges[index+1:]...,
				)
				writeP75Graph(t, root, graph)
				requireP75Failure(
					t, root, "P75A203_INVENTORY_MISMATCH",
				)
			},
		)
	}
	for index, node := range base.Nodes {
		t.Run("ordinal_"+node.ID, func(t *testing.T) {
			t.Parallel()
			root := buildP75SecurityFixture(t)
			graph := readP75Graph(t, root)
			graph.Nodes[index].OwnerOutputOrdinal++
			writeP75Graph(t, root, graph)
			wantCode := "P75A203_INVENTORY_MISMATCH"
			for otherIndex, other := range base.Nodes {
				if otherIndex != index &&
					other.ImplementationOwnerTask ==
						node.ImplementationOwnerTask &&
					other.OwnerOutputOrdinal ==
						node.OwnerOutputOrdinal+1 {
					wantCode = "P75A208_OWNER_ORDER"
				}
			}
			requireP75Failure(
				t, root, wantCode,
			)
		})
	}
}

func TestP75OwnerForwardAndTaskCycleReject(t *testing.T) {
	t.Parallel()
	t.Run("owner_forward", func(t *testing.T) {
		t.Parallel()
		root := buildP75SecurityFixture(t)
		path := filepath.Join(root, filepath.FromSlash(p75TaskGraphPath))
		raw, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		var value map[string]any
		if err := json.Unmarshal(raw, &value); err != nil {
			t.Fatal(err)
		}
		tasks := value["tasks"].([]any)
		for _, item := range tasks {
			task := item.(map[string]any)
			if task["id"] == "V1-104" {
				task["hard_predecessors"] = []any{}
			}
		}
		writeP75JSON(t, path, value)
		requireP75Failure(t, root, "P75A209_OWNER_FORWARD")
	})
	t.Run("task_cycle", func(t *testing.T) {
		t.Parallel()
		root := buildP75SecurityFixture(t)
		path := filepath.Join(root, filepath.FromSlash(p75TaskGraphPath))
		raw, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		var value map[string]any
		if err := json.Unmarshal(raw, &value); err != nil {
			t.Fatal(err)
		}
		tasks := value["tasks"].([]any)
		for _, item := range tasks {
			task := item.(map[string]any)
			if task["id"] == "V1-101" {
				task["hard_predecessors"] = []any{"V1-104"}
			}
		}
		writeP75JSON(t, path, value)
		requireP75Failure(t, root, "P75A210_CYCLE")
	})
}

func TestP75TaskGraphIdentityRejects(t *testing.T) {
	t.Parallel()
	for _, field := range []string{"schema", "task_count"} {
		t.Run(field, func(t *testing.T) {
			t.Parallel()
			root := buildP75SecurityFixture(t)
			path := filepath.Join(root, filepath.FromSlash(p75TaskGraphPath))
			raw, err := os.ReadFile(path)
			if err != nil {
				t.Fatal(err)
			}
			var value map[string]any
			if err := json.Unmarshal(raw, &value); err != nil {
				t.Fatal(err)
			}
			if field == "schema" {
				value[field] = "tetra.v1.roadmap.task-graph.v0"
			} else {
				value[field] = len(value["tasks"].([]any)) + 1
			}
			writeP75JSON(t, path, value)
			requireP75Failure(t, root, "P75A209_OWNER_FORWARD")
		})
	}
}

func TestP75UnrelatedTaskGraphChangeDoesNotRestampSecurity(t *testing.T) {
	t.Parallel()
	root := buildP75SecurityFixture(t)
	_, before, err := runP75Validator(t, root)
	if err != nil {
		t.Fatalf("baseline validation failed: %v\n%s", err, before)
	}
	path := filepath.Join(root, filepath.FromSlash(p75TaskGraphPath))
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var value map[string]any
	if err := json.Unmarshal(raw, &value); err != nil {
		t.Fatal(err)
	}
	tasks := value["tasks"].([]any)
	tasks = append(tasks, map[string]any{
		"hard_predecessors": []any{},
		"id":                "V1-999",
	})
	value["tasks"] = tasks
	value["task_count"] = len(tasks)
	writeP75JSON(t, path, value)
	_, after, err := runP75Validator(t, root)
	if err != nil {
		t.Fatalf("unrelated task rejected: %v\n%s", err, after)
	}
	if string(after) != string(before) {
		t.Fatalf("unrelated task graph bytes restamped security report")
	}
}

func TestP75OwnerAncestryPathRestampsSecurity(t *testing.T) {
	t.Parallel()
	root := buildP75SecurityFixture(t)
	_, before, err := runP75Validator(t, root)
	if err != nil {
		t.Fatalf("baseline validation failed: %v\n%s", err, before)
	}
	path := filepath.Join(root, filepath.FromSlash(p75TaskGraphPath))
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var value map[string]any
	if err := json.Unmarshal(raw, &value); err != nil {
		t.Fatal(err)
	}
	tasks := value["tasks"].([]any)
	tasks = append(tasks, map[string]any{
		"hard_predecessors": []any{"V1-101"},
		"id":                "V1-998",
	})
	for _, item := range tasks {
		task := item.(map[string]any)
		if task["id"] == "V1-041" {
			parents := task["hard_predecessors"].([]any)
			task["hard_predecessors"] = append(parents, "V1-998")
		}
	}
	value["tasks"] = tasks
	value["task_count"] = len(tasks)
	writeP75JSON(t, path, value)
	_, after, err := runP75Validator(t, root)
	if err != nil {
		t.Fatalf("valid owner path rejected: %v\n%s", err, after)
	}
	if string(after) == string(before) {
		t.Fatal("changed owner-ancestry path did not restamp security report")
	}
}

func writeP75JSON(t *testing.T, path string, value any) {
	t.Helper()
	raw, err := json.MarshalIndent(value, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	raw = append(raw, '\n')
	if err := os.WriteFile(path, raw, 0o600); err != nil {
		t.Fatal(err)
	}
}

func TestP75UnsafePathAndFileIdentityReject(t *testing.T) {
	t.Parallel()
	t.Run("unsafe_relative_path", func(t *testing.T) {
		t.Parallel()
		root := buildP75SecurityFixture(t)
		graph := readP75Graph(t, root)
		graph.Nodes[0].Path = "../escape.md"
		writeP75Graph(t, root, graph)
		requireP75Failure(t, root, "P75A204_UNSAFE_PATH")
	})
	t.Run("parent_symlink", func(t *testing.T) {
		t.Parallel()
		root := buildP75SecurityFixture(t)
		docs := filepath.Join(root, "docs")
		architecture := filepath.Join(docs, "architecture")
		realArchitecture := filepath.Join(docs, "architecture-real")
		if err := os.Rename(architecture, realArchitecture); err != nil {
			t.Fatal(err)
		}
		if err := os.Symlink("architecture-real", architecture); err != nil {
			t.Fatal(err)
		}
		requireP75Failure(t, root, "P75A204_UNSAFE_PATH")
	})
	t.Run("direct_symlink", func(t *testing.T) {
		t.Parallel()
		root := buildP75SecurityFixture(t)
		graph := readP75Graph(t, root)
		path := filepath.Join(root, filepath.FromSlash(graph.Nodes[0].Path))
		real := path + ".real"
		if err := os.Rename(path, real); err != nil {
			t.Fatal(err)
		}
		if err := os.Symlink(filepath.Base(real), path); err != nil {
			t.Fatal(err)
		}
		requireP75Failure(t, root, "P75A204_UNSAFE_PATH")
	})
	t.Run("hardlink", func(t *testing.T) {
		t.Parallel()
		root := buildP75SecurityFixture(t)
		graph := readP75Graph(t, root)
		path := filepath.Join(root, filepath.FromSlash(graph.Nodes[0].Path))
		if err := os.Link(path, path+".second-link"); err != nil {
			t.Fatal(err)
		}
		requireP75Failure(t, root, "P75A204_UNSAFE_PATH")
	})
	t.Run("source_cap", func(t *testing.T) {
		t.Parallel()
		root := buildP75SecurityFixture(t)
		graph := readP75Graph(t, root)
		path := filepath.Join(root, filepath.FromSlash(graph.Nodes[0].Path))
		file, err := os.OpenFile(path, os.O_APPEND|os.O_WRONLY, 0)
		if err != nil {
			t.Fatal(err)
		}
		padding := make([]byte, 16*1024*1024)
		for index := range padding {
			padding[index] = 'x'
		}
		if _, err := file.Write(padding); err != nil {
			t.Fatal(err)
		}
		if err := file.Close(); err != nil {
			t.Fatal(err)
		}
		requireP75Failure(t, root, "P75A204_UNSAFE_PATH")
	})
}

func TestP75IdentityDriftRejects(t *testing.T) {
	t.Parallel()
	root := buildP75SecurityFixture(t)
	graph := readP75Graph(t, root)
	path := filepath.Join(root, filepath.FromSlash(graph.Nodes[0].Path))
	var stop atomic.Bool
	done := make(chan struct{})
	go func() {
		defer close(done)
		for !stop.Load() {
			now := time.Now()
			_ = os.Chtimes(path, now, now)
		}
	}()
	defer func() {
		stop.Store(true)
		<-done
	}()
	for attempt := 0; attempt < 20; attempt++ {
		report, _, err := runP75Validator(t, root)
		if err != nil && report["code"] == "P75A205_SOURCE_DRIFT" {
			return
		}
	}
	t.Fatal("continuous identity drift was not detected in 20 attempts")
}

func TestP75LoadedValidatorIdentitySubstitutionRejects(t *testing.T) {
	t.Parallel()
	root := buildP75SecurityFixture(t)
	path := p75ValidatorPath(root)
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	old := "if __name__ == \"__main__\":\n" +
		"    raise SystemExit(main())\n"
	replacement := "if __name__ == \"__main__\":\n" +
		"    import time\n" +
		"    Path(__file__ + \".ready\").write_text(\n" +
		"        \"ready\", encoding=\"utf-8\"\n" +
		"    )\n" +
		"    time.sleep(2)\n" +
		"    raise SystemExit(main())\n"
	if !strings.Contains(string(raw), old) {
		t.Fatal("validator entry point missing")
	}
	raw = []byte(strings.Replace(string(raw), old, replacement, 1))
	if err := os.WriteFile(path, raw, 0o600); err != nil {
		t.Fatal(err)
	}
	replacementPath := path + ".replacement"
	if err := os.WriteFile(replacementPath, raw, 0o600); err != nil {
		t.Fatal(err)
	}

	cmd := exec.Command("python3", path, "--root", root, "--json")
	var output bytes.Buffer
	cmd.Stdout = &output
	cmd.Stderr = &output
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	ready := path + ".ready"
	deadline := time.Now().Add(3 * time.Second)
	for {
		if _, statErr := os.Stat(ready); statErr == nil {
			break
		}
		if time.Now().After(deadline) {
			_ = cmd.Process.Kill()
			_ = cmd.Wait()
			t.Fatal("validator did not reach substitution barrier")
		}
		time.Sleep(10 * time.Millisecond)
	}
	if err := os.Rename(path, path+".loaded"); err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(replacementPath, path); err != nil {
		t.Fatal(err)
	}
	waitErr := cmd.Wait()
	var report map[string]any
	if err := json.Unmarshal(output.Bytes(), &report); err != nil {
		t.Fatalf("decode substitution report: %v\n%s", err, output.Bytes())
	}
	if waitErr == nil || report["code"] != "P75A205_SOURCE_DRIFT" {
		t.Fatalf(
			"loaded-source substitution was accepted: %v\n%#v\n%s",
			waitErr,
			report,
			output.Bytes(),
		)
	}
}

func TestP75SchemaAndClaimInjectionRejects(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name   string
		path   string
		mutate func(map[string]any)
	}{
		{
			name: "graph_schema_extra",
			path: p75GraphSchemaPath,
			mutate: func(value map[string]any) {
				value["runtime_evidence"] = "EVIDENCE_VERIFIED"
			},
		},
		{
			name: "report_schema_topology",
			path: p75ReportSchemaPath,
			mutate: func(value map[string]any) {
				properties := value["properties"].(map[string]any)
				properties["product_node_count"] = map[string]any{
					"type": "integer",
				}
			},
		},
		{
			name: "report_schema_pass_final",
			path: p75ReportSchemaPath,
			mutate: func(value map[string]any) {
				properties := value["properties"].(map[string]any)
				status := properties["status"].(map[string]any)
				status["const"] = "PASS_FINAL"
			},
		},
	}
	for _, test := range cases {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()
			root := buildP75SecurityFixture(t)
			path := filepath.Join(root, filepath.FromSlash(test.path))
			raw, err := os.ReadFile(path)
			if err != nil {
				t.Fatal(err)
			}
			var value map[string]any
			if err := json.Unmarshal(raw, &value); err != nil {
				t.Fatal(err)
			}
			test.mutate(value)
			writeP75JSON(t, path, value)
			requireP75Failure(t, root, "P75A202_SCHEMA_MISMATCH")
		})
	}
}

func TestP75GraphClaimAndMalformedJSONRejects(t *testing.T) {
	t.Parallel()
	for _, key := range []string{
		"product_node_count",
		"product_edge_count",
		"p31_review",
		"p75_review",
		"p100_receipt",
		"runtime_evidence",
		"PASS_FINAL",
		"PROMOTABLE",
	} {
		t.Run(key, func(t *testing.T) {
			t.Parallel()
			root := buildP75SecurityFixture(t)
			path := filepath.Join(root, filepath.FromSlash(p75GraphPath))
			raw, err := os.ReadFile(path)
			if err != nil {
				t.Fatal(err)
			}
			var value map[string]any
			if err := json.Unmarshal(raw, &value); err != nil {
				t.Fatal(err)
			}
			value[key] = "FORBIDDEN"
			writeP75JSON(t, path, value)
			requireP75Failure(
				t, root, "P75A203_INVENTORY_MISMATCH",
			)
		})
	}
	t.Run("duplicate_key", func(t *testing.T) {
		t.Parallel()
		root := buildP75SecurityFixture(t)
		path := filepath.Join(root, filepath.FromSlash(p75GraphPath))
		raw, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		mutated := strings.Replace(
			string(raw),
			"{",
			"{\n  \"schema\": \"duplicate\",",
			1,
		)
		if err := os.WriteFile(path, []byte(mutated), 0o600); err != nil {
			t.Fatal(err)
		}
		requireP75Failure(t, root, "P75A201_JSON_INVALID")
	})
}

func TestP75BOMCRLFFloatAndNullRejects(t *testing.T) {
	t.Parallel()
	t.Run("bom", func(t *testing.T) {
		t.Parallel()
		root := buildP75SecurityFixture(t)
		graph := readP75Graph(t, root)
		path := filepath.Join(root, filepath.FromSlash(graph.Nodes[0].Path))
		raw, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		raw = append([]byte{0xef, 0xbb, 0xbf}, raw...)
		if err := os.WriteFile(path, raw, 0o600); err != nil {
			t.Fatal(err)
		}
		requireP75Failure(t, root, "P75A204_UNSAFE_PATH")
	})
	t.Run("crlf", func(t *testing.T) {
		t.Parallel()
		root := buildP75SecurityFixture(t)
		graph := readP75Graph(t, root)
		mutateP75File(t, root, graph.Nodes[0].Path, "\n", "\r\n")
		requireP75Failure(t, root, "P75A204_UNSAFE_PATH")
	})
	for _, scalar := range []string{"1.5", "null"} {
		t.Run(scalar, func(t *testing.T) {
			t.Parallel()
			root := buildP75SecurityFixture(t)
			path := filepath.Join(root, filepath.FromSlash(p75GraphPath))
			raw, err := os.ReadFile(path)
			if err != nil {
				t.Fatal(err)
			}
			mutated := strings.Replace(
				string(raw),
				"{",
				"{\n  \"forbidden_scalar\": "+scalar+",",
				1,
			)
			if err := os.WriteFile(path, []byte(mutated), 0o600); err != nil {
				t.Fatal(err)
			}
			requireP75Failure(t, root, "P75A201_JSON_INVALID")
		})
	}
}

func TestP75FailureNeverPublishesAndSuccessIsCreateOnly(t *testing.T) {
	t.Parallel()
	t.Run("failure_no_output", func(t *testing.T) {
		t.Parallel()
		root := buildP75SecurityFixture(t)
		graph := readP75Graph(t, root)
		node := graph.Nodes[0]
		opener := "<!-- BEGIN " + node.Marker + " -->\n" +
			"\x60\x60\x60text\n"
		mutateP75File(
			t,
			root,
			node.Path,
			opener+"s",
			opener+"S",
		)
		outRelative := "reports/p75/failure.json"
		outPath := filepath.Join(root, filepath.FromSlash(outRelative))
		if err := os.MkdirAll(filepath.Dir(outPath), 0o700); err != nil {
			t.Fatal(err)
		}
		requireP75Failure(
			t,
			root,
			"P75A206_PROJECTION_MISMATCH",
			"--out", outRelative,
		)
		if _, err := os.Stat(outPath); !os.IsNotExist(err) {
			t.Fatalf("failure created output: %v", err)
		}
	})
	t.Run("success_create_only", func(t *testing.T) {
		t.Parallel()
		root := buildP75SecurityFixture(t)
		outRelative := "reports/p75/success.json"
		outPath := filepath.Join(root, filepath.FromSlash(outRelative))
		if err := os.MkdirAll(filepath.Dir(outPath), 0o700); err != nil {
			t.Fatal(err)
		}
		_, stdout, err := runP75Validator(
			t, root, "--out", outRelative,
		)
		if err != nil {
			t.Fatalf("success publication failed: %v\n%s", err, stdout)
		}
		published, err := os.ReadFile(outPath)
		if err != nil {
			t.Fatal(err)
		}
		if string(published) != string(stdout) {
			t.Fatalf("published report differs from stdout")
		}
		before := append([]byte(nil), published...)
		requireP75Failure(
			t,
			root,
			"P75A213_REPORT_PUBLICATION",
			"--out", outRelative,
		)
		after, err := os.ReadFile(outPath)
		if err != nil {
			t.Fatal(err)
		}
		if string(after) != string(before) {
			t.Fatal("restamp attempt changed published success")
		}
	})
}

func TestP75PublicationUsesAtomicNoReplace(t *testing.T) {
	t.Parallel()
	raw, err := os.ReadFile(
		filepath.Join(repoRoot(t), filepath.FromSlash(p75ValidatorRelative)),
	)
	if err != nil {
		t.Fatal(err)
	}
	source := string(raw)
	for _, required := range []string{
		"SYS_RENAMEAT2_X86_64",
		"RENAME_NOREPLACE",
		"os.mkdir(stage_name, 0o700, dir_fd=parent_fd)",
		"rename_noreplace(stage_fd, stage_file, parent_fd, name)",
	} {
		if !strings.Contains(source, required) {
			t.Errorf("atomic publication primitive missing: %s", required)
		}
	}
}

func TestP75UsesOneHeldRepositoryRoot(t *testing.T) {
	t.Parallel()
	raw, err := os.ReadFile(
		filepath.Join(repoRoot(t), filepath.FromSlash(p75ValidatorRelative)),
	)
	if err != nil {
		t.Fatal(err)
	}
	source := string(raw)
	if count := strings.Count(source, "open_root(root)"); count != 1 {
		t.Fatalf("open_root(root) call count = %d, want exactly one", count)
	}
	for _, required := range []string{
		"bootstrap_raws, _bootstrap_rows = capture_once(",
		"capture_twice(\n        root_fd,",
		"publish_create_only(root_fd, output_path, raw)",
	} {
		if !strings.Contains(source, required) {
			t.Errorf("held-root flow missing: %q", required)
		}
	}
}

func TestP75SelectedAllocatorSeccompAndTraceSemantics(t *testing.T) {
	t.Parallel()
	root := repoRoot(t)
	checks := map[string][]string{
		"docs/architecture/broker_allocator_v2.md": {
			"ticket_participants_max=5",
			"ticket_failure=WRAP_BACKWARD_SIXTH_RECURSIVE_EXIT_GROUP_70",
			"selected_edge_closure=ALL_ROOTS_TO_EXACT_SEVEN_PRIMITIVES",
			"host_allocator_fallback=FORBIDDEN",
		},
		"docs/architecture/seccomp_policy_compiler_v2.md": {
			"variants=0,1,2,3,4,5,6,7",
			"program_objects=32",
			"candidate_terminal_program=C5_R2_CONTROL_CANDIDATE_V1",
			"worker_terminal_program=C6_W2_CONTROL_WORKER_V1",
			"controller_terminal_program=C7_R2_CONTROL_CONTROLLER_V1",
			"candidate_message_source=C5_TERMINAL_MSG_TUPLES_EXACT_8",
			"worker_message_source=C6_TERMINAL_MSG_TUPLES_EXACT_9",
			"controller_message_source=C7_TERMINAL_MSG_TUPLES_EXACT_10",
			"worker_proc_mem=22_UNIQUE_PREAD64_TWO_PASSES_" +
				"1073152_BYTES_NO_RETRY",
			"post_proc_open_alias_creation=FORBIDDEN_EXCEPT_" +
				"C5M05_SINGLE_TRANSFER",
			"default_action=KILL_PROCESS",
			"errno_eperm_scope=H3_EXACT_8_ACTIVE_CLONE_TUPLES_ONLY",
			"object_byte_cap=65536",
			"runtime_fallback=FORBIDDEN",
		},
		"docs/architecture/linux_trace_isolation_v1.md": {
			"mm_isolated_bit=32",
			"mm_revoked_bit=33",
			"capability_release=AFTER_EXTERNAL_TWO_SAMPLE_RECEIPT_ONLY",
			"fallback=FORBIDDEN",
		},
	}
	for relative, rows := range checks {
		raw, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(relative)))
		if err != nil {
			t.Fatal(err)
		}
		for _, row := range rows {
			if !strings.Contains(string(raw), row) {
				t.Errorf("%s misses selected semantic %q", relative, row)
			}
		}
	}
}

func TestP75ForbiddenSemanticMutationRejects(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name        string
		path        string
		marker      string
		old         string
		replacement string
	}{
		{
			name:        "allocator_fallback",
			path:        "docs/architecture/broker_allocator_v2.md",
			marker:      "BROKER_ALLOCATOR_V2",
			old:         "host_allocator_fallback=FORBIDDEN",
			replacement: "host_allocator_fallback=ALLOWED",
		},
		{
			name:        "seccomp_default",
			path:        "docs/architecture/seccomp_policy_compiler_v2.md",
			marker:      "SECCOMP_POLICY_COMPILER_V2",
			old:         "default_action=KILL_PROCESS",
			replacement: "default_action=ALLOW",
		},
		{
			name:        "seccomp_object_inventory",
			path:        "docs/architecture/seccomp_policy_compiler_v2.md",
			marker:      "SECCOMP_POLICY_COMPILER_V2",
			old:         "program_objects=32",
			replacement: "program_objects=20",
		},
		{
			name:   "seccomp_unused_leaf",
			path:   "docs/architecture/seccomp_policy_compiler_v2.md",
			marker: "SECCOMP_POLICY_COMPILER_V2",
			old: "unused_terminal_leaves=" +
				"C5_W2,C6_R2,C7_W2_KILL_ONLY_NO_ALLOW",
			replacement: "unused_terminal_leaves=ALLOW",
		},
		{
			name:   "seccomp_worker_pread",
			path:   "docs/architecture/seccomp_policy_compiler_v2.md",
			marker: "SECCOMP_POLICY_COMPILER_V2",
			old: "worker_proc_mem=22_UNIQUE_PREAD64_TWO_PASSES_" +
				"1073152_BYTES_NO_RETRY",
			replacement: "worker_proc_mem=RETRY_ALLOWED",
		},
		{
			name:   "seccomp_candidate_alias",
			path:   "docs/architecture/seccomp_policy_compiler_v2.md",
			marker: "SECCOMP_POLICY_COMPILER_V2",
			old: "post_proc_open_alias_creation=FORBIDDEN_EXCEPT_" +
				"C5M05_SINGLE_TRANSFER",
			replacement: "post_proc_open_alias_creation=ALLOWED",
		},
		{
			name:   "trace_capability_release",
			path:   "docs/architecture/linux_trace_isolation_v1.md",
			marker: "TRACE_ISOLATION_BUNDLE_V1",
			old: "capability_release=" +
				"AFTER_EXTERNAL_TWO_SAMPLE_RECEIPT_ONLY",
			replacement: "capability_release=BEFORE_RECEIPT",
		},
	}
	for _, test := range cases {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()
			root := buildP75SecurityFixture(t)
			mutateP75ProjectionRow(
				t,
				root,
				test.path,
				test.marker,
				test.old,
				test.replacement,
			)
			requireP75Failure(
				t, root, "P75A206_PROJECTION_MISMATCH",
			)
		})
	}
}
