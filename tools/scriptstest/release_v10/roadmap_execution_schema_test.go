package release_v10

import (
	"bytes"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"maps"
	"net/url"
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"testing"
	"unicode/utf16"
	"unicode/utf8"

	"tetra_language/tools/internal/releasefixture"
)

const draft202012 = "https://json-schema.org/draft/2020-12/schema"

var roadmapExecutionSchemaPaths = []string{
	"docs/contracts/release/v1-roadmap-execution-kernel.v1.schema.json",
	"docs/contracts/release/v1-roadmap-proof-registry.v1.schema.json",
	"docs/contracts/release/v1-roadmap-proof-cases.v1.schema.json",
	"docs/contracts/release/v1-roadmap-proof-registry.v2.schema.json",
	"docs/contracts/release/v1-roadmap-proof-cases.v2.schema.json",
	"docs/contracts/release/v1-roadmap-output-content-registry.v1.schema.json",
	"docs/contracts/release/v1-roadmap-local-output-catalog.v1.schema.json",
	"docs/contracts/release/v1-roadmap-json-resolution.v1.schema.json",
	"docs/contracts/release/v1-roadmap-publication-effects.v1.schema.json",
	"docs/contracts/release/v1-roadmap-bootstrap-trust-bundle.v1.schema.json",
	"docs/contracts/release/v1-roadmap-execution-receipts.v1.schema.json",
	"docs/contracts/release/control-seal-capture-contract.v3.schema.json",
	"docs/contracts/release/control-seal-evidence-launch-receipt.v2.schema.json",
	"docs/contracts/release/control-seal-snapshot-receipt.v3.schema.json",
	"docs/contracts/release/control-seal-capture-receipt.v3.schema.json",
	"docs/contracts/release/control-seal-raw-evidence-receipt.v2.schema.json",
	"docs/contracts/release/control-seal-domain-verdict.v3.schema.json",
}

var roadmapHistoricalControlSealSchemaPaths = []string{
	"docs/contracts/release/v1-roadmap-execution-kernel.v1.schema.json",
	"docs/contracts/release/v1-roadmap-proof-registry.v1.schema.json",
	"docs/contracts/release/v1-roadmap-proof-cases.v1.schema.json",
	"docs/contracts/release/control-seal-capture-contract.v1.schema.json",
	"docs/contracts/release/control-seal-snapshot-receipt.v1.schema.json",
	"docs/contracts/release/control-seal-capture-receipt.v1.schema.json",
	"docs/contracts/release/control-seal-domain-verdict.v1.schema.json",
	"docs/contracts/release/control-seal-capture-contract.v2.schema.json",
	"docs/contracts/release/control-seal-evidence-launch-receipt.v1.schema.json",
	"docs/contracts/release/control-seal-snapshot-receipt.v2.schema.json",
	"docs/contracts/release/control-seal-capture-receipt.v2.schema.json",
	"docs/contracts/release/control-seal-raw-evidence-receipt.v1.schema.json",
	"docs/contracts/release/control-seal-domain-verdict.v2.schema.json",
}

const (
	schemaV1Prefix                   = "https://tetra.invalid/schema/v1/"
	kernelSchemaID                   = "https://tetra.invalid/schema/v1/roadmap-execution-kernel"
	proofRegistrySchemaID            = schemaV1Prefix + "roadmap-proof-registry.v1"
	proofCasesSchemaID               = schemaV1Prefix + "roadmap-proof-cases.v1"
	successorProofRegistrySchemaID   = schemaV1Prefix + "roadmap-proof-registry.v2"
	successorProofCasesSchemaID      = schemaV1Prefix + "roadmap-proof-cases.v2"
	outputContentSchemaID            = schemaV1Prefix + "roadmap-output-content-registry.v1"
	localOutputCatalogSchemaID       = schemaV1Prefix + "roadmap-local-output-catalog.v1"
	jsonResolutionSchemaID           = schemaV1Prefix + "roadmap-json-resolution.v1"
	publicationEffectsSchemaID       = schemaV1Prefix + "roadmap-publication-effects.v1"
	trustSchemaID                    = "https://tetra.invalid/schema/v1/roadmap-bootstrap-trust-bundle"
	receiptSchemaID                  = "https://tetra.invalid/schema/v1/roadmap-execution-receipts"
	captureContractSchemaID          = "https://tetra.invalid/schema/v1/control-seal-capture-contract"
	snapshotReceiptSchemaID          = "https://tetra.invalid/schema/v1/control-seal-snapshot-receipt"
	captureReceiptSchemaID           = "https://tetra.invalid/schema/v1/control-seal-capture-receipt"
	controlSealVerdictSchemaID       = "https://tetra.invalid/schema/v1/control-seal-domain-verdict"
	captureContractV3SchemaID        = schemaV1Prefix + "control-seal-capture-contract.v3"
	controlSealLaunchV2SchemaID      = schemaV1Prefix + "control-seal-evidence-launch-receipt.v2"
	controlSealSnapshotV3SchemaID    = schemaV1Prefix + "control-seal-snapshot-receipt.v3"
	controlSealCaptureV3SchemaID     = schemaV1Prefix + "control-seal-capture-receipt.v3"
	controlSealRawEvidenceV2SchemaID = schemaV1Prefix + "control-seal-raw-evidence-receipt.v2"
	controlSealVerdictV3SchemaID     = "https://tetra.invalid/schema/v1/control-seal-domain-verdict.v3"
	// Historical IDs remain available only to diagnostic predecessor tests.
	captureContractV2SchemaID        = schemaV1Prefix + "control-seal-capture-contract.v2"
	controlSealLaunchV1SchemaID      = schemaV1Prefix + "control-seal-evidence-launch-receipt.v1"
	controlSealSnapshotV2SchemaID    = schemaV1Prefix + "control-seal-snapshot-receipt.v2"
	controlSealCaptureV2SchemaID     = schemaV1Prefix + "control-seal-capture-receipt.v2"
	controlSealRawEvidenceV1SchemaID = schemaV1Prefix + "control-seal-raw-evidence-receipt.v1"
	controlSealVerdictV2SchemaID     = "https://tetra.invalid/schema/v1/control-seal-domain-verdict.v2"
	decisionAuthority                = "user-delegated autonomous technical adjudication " +
		"by GPT-5.6 Sol Ultra"
	controllerMeasurementScope   = "CONTROLLER_MEASURED_CONTEXT_BOUND_NOT_POST_RETURN_REVERIFIED"
	originalStageContextNonclaim = "CONTEXT_BOUND_RENDERER_OWNED_NOT_FSTAT_VERIFIED"
	originalStageReportNonclaim  = "ORIGINAL_STAGE_INODE_AND_TREE_NOT_OBSERVED_BY_FD_VALIDATOR"
	workflowKernelPath           = "docs/contracts/release/v1-roadmap-execution-kernel.v1.schema.json"
	transactionPreimageLayout    = "DOMAIN32_THEN_U32BE_LENGTH_RAW_IN_ORDER_" +
		"CONTROLLER32_BOOT16_PLAN32_NONCE32_HEAD20"
	controllerIdentityPreimageLayout = "DOMAIN_BUNDLE_RAW32_RUNNER_RAW32_" +
		"KERNEL_RAW32_CAPSULE_RAW32"
	capsuleLoaderAllowance = "PREOPENED_LOADER_EXECUTABLE_AND_STDLIB_" +
		"BEFORE_AUTHORITY_ENTRY"
	authoritativeEntryPathPolicy = "NO_REPOSITORY_PATH_CWD_PROC_OR_AMBIENT_" +
		"LOOKUP_AFTER_ENTRY"
	validationChronologyPolicy = "A_FINISH<=LAUNCH<=B_START<=B_FINISH<=" +
		"CONTROLLER_ACCEPT;SAME_BOOT"
	recoveryAuthority = "CONTROLLER_ONLY_VALIDATOR_CANNOT_RECOVER_DELETE_OR_PUBLISH"
	authorityFDScope  = "EXACTLY_THREE_PASSED_AUTHORITY_ROLE_FDS_" +
		"NO_RUNTIME_FD_TABLE_CLAIM"
	reportStoragePolicy = "MEMFD_ALLOW_SEALING_RDWR_VALIDATOR_WRITE_FSYNC_" +
		"PREAD_SEAL_VERIFY"
	authoringCopyProvenance = "CONTEXT_BOUND_RENDERER_PRODUCED_NOT_SOURCE_OR_" +
		"STAGE_OBSERVED_BY_VALIDATOR"
	staticInputInventoryVector = "45a55e70b1b3e5ec48ad2d466bce54fd" +
		"cdaeb79f7745d4532d4d0d3b96e333e3"
)

type roadmapSchemaStore struct {
	byID map[string]map[string]any
}

type roadmapSchemaValidation struct {
	*roadmapSchemaStore
	patterns map[string]*regexp.Regexp
}

type staticDeclarationFixture struct {
	reference map[string]any
	row       map[string]any
}

type staticInvalidationExpectation struct {
	inputInventorySHA256        string
	planAuthoritySHA256         string
	taskIOSHA256                string
	outputContentRegistrySHA256 string
	proofRegistrySHA256         string
	proofCaseManifestSHA256     string
	adjacencyRootSHA256         string
	declarations                map[string]staticDeclarationFixture
}

type staticDirectEdge struct {
	source string
	target string
}

func TestRoadmapFinalProductTopologySource(t *testing.T) {
	type taskRow struct {
		ID      string   `json:"id"`
		Pred    []string `json:"hard_predecessors"`
		Barrier int      `json:"unified_barrier"`
	}
	type taskGraph struct {
		TaskCount            int       `json:"task_count"`
		ProductHardEdgeCount int       `json:"product_hard_edge_count"`
		UnifiedNodeCount     int       `json:"unified_node_count"`
		UnifiedHardEdgeCount int       `json:"unified_hard_edge_count"`
		Tasks                []taskRow `json:"tasks"`
	}
	raw, err := os.ReadFile(filepath.Join(
		releasefixture.Root(t, "roadmap"),
		"docs/contracts/release/v1-roadmap-task-graph.v102.json",
	))
	if err != nil {
		t.Fatal(err)
	}
	var graph taskGraph
	if err := json.Unmarshal(raw, &graph); err != nil {
		t.Fatal(err)
	}
	if graph.TaskCount != 140 || len(graph.Tasks) != 140 ||
		graph.ProductHardEdgeCount != 307 || graph.UnifiedNodeCount != 146 ||
		graph.UnifiedHardEdgeCount != 313 {
		t.Fatalf("final topology counts differ: %#v tasks=%d", graph, len(graph.Tasks))
	}
	byID := make(map[string]taskRow, len(graph.Tasks))
	for _, row := range graph.Tasks {
		if _, exists := byID[row.ID]; exists {
			t.Fatalf("duplicate task ID %s", row.ID)
		}
		byID[row.ID] = row
	}
	exactRows := map[string][]string{
		"V1-000A": {},
		"V1-000H": {"V1-000A"},
		"V1-000B": {"V1-000H"},
		"V1-000":  {"V1-000B"},
		"V1-041P": {"V1-013", "V1-101T"},
		"V1-041T": {"V1-000", "V1-013", "V1-101T"},
		"V1-041S": {"V1-032R", "V1-041P", "V1-041T"},
		"V1-041":  {"V1-041S"},
		"V1-042":  {"V1-025", "V1-041"},
		"V1-042S": {"V1-042"},
		"V1-050":  {"V1-000", "V1-041P", "V1-041T", "V1-041S", "V1-045", "V1-101"},
		"V1-062A": {"V1-034", "V1-035", "V1-060", "V1-061"},
		"V1-062R": {"V1-042", "V1-062A", "V1-101"},
		"V1-063A": {"V1-041S", "V1-062A", "V1-062R"},
		"V1-064Q": {"V1-063A"},
		"V1-064S": {"V1-041", "V1-041S", "V1-041T", "V1-063A", "V1-064Q", "V1-045"},
		"V1-065":  {"V1-063B", "V1-064S"},
		"V1-068P": {"V1-062R", "V1-064S"},
		"V1-068F": {"V1-062R", "V1-064S", "V1-066E", "V1-067"},
		"V1-068":  {"V1-068P", "V1-068F", "V1-069A"},
		"V1-068T": {"V1-068"},
		"V1-069A": {"V1-062R", "V1-063B"},
		"V1-069C": {"V1-000", "V1-041P", "V1-041T", "V1-041S", "V1-069A", "V1-069B", "V1-100", "V1-101T"},
		"V1-070":  {"V1-069B", "V1-069C", "V1-101T"},
		"V1-073A": {"V1-066B", "V1-067"},
		"V1-073B": {"V1-073A"},
		"V1-073C": {"V1-073A"},
		"V1-073D": {"V1-073B", "V1-073C"},
		"V1-073E": {"V1-073D", "V1-068", "V1-071"},
		"V1-073R": {"V1-072", "V1-073", "V1-073E"},
		"V1-074":  {"V1-069C", "V1-073R"},
		"V1-077":  {"V1-041", "V1-062R", "V1-065", "V1-066E"},
		"V1-081":  {"V1-062R", "V1-100", "V1-069C"},
		"V1-078":  {"V1-050", "V1-068", "V1-068T", "V1-074", "V1-075", "V1-076E", "V1-077"},
		"V1-080":  {"V1-079", "V1-068", "V1-068T", "V1-073E"},
		"V1-082":  {"V1-064S", "V1-065", "V1-080", "V1-081", "V1-074"},
		"V1-083":  {"V1-064S"},
		"V1-084H": {"V1-074", "V1-075", "V1-076E", "V1-080", "V1-084", "V1-041V"},
		"V1-085":  {"V1-068", "V1-068T", "V1-074", "V1-080", "V1-082", "V1-084", "V1-084H"},
		"V1-104":  {"V1-069C", "V1-094", "V1-100", "V1-101"},
	}
	for taskID, predecessors := range exactRows {
		if !reflect.DeepEqual(byID[taskID].Pred, predecessors) {
			t.Errorf("%s predecessors = %v, want %v", taskID, byID[taskID].Pred, predecessors)
		}
	}
	for _, removed := range []string{"V1-062", "V1-064"} {
		if _, exists := byID[removed]; exists {
			t.Errorf("removed task %s remains live", removed)
		}
	}
	indegree := make(map[string]int, len(byID))
	successors := make(map[string][]string, len(byID))
	edges := 0
	for taskID, row := range byID {
		seen := make(map[string]bool, len(row.Pred))
		for _, predecessor := range row.Pred {
			parent, exists := byID[predecessor]
			if !exists || predecessor == taskID || seen[predecessor] {
				t.Errorf("invalid edge %s->%s", predecessor, taskID)
				continue
			}
			seen[predecessor] = true
			if parent.Barrier >= row.Barrier {
				t.Errorf("non-forward barrier %s->%s", predecessor, taskID)
			}
			indegree[taskID]++
			successors[predecessor] = append(successors[predecessor], taskID)
			edges++
		}
	}
	if edges != 307 {
		t.Fatalf("product edge count = %d, want 307", edges)
	}
	ready := make([]string, 0, len(byID))
	for taskID := range byID {
		if indegree[taskID] == 0 {
			ready = append(ready, taskID)
		}
	}
	sort.Strings(ready)
	visited := 0
	for len(ready) > 0 {
		taskID := ready[0]
		ready = ready[1:]
		visited++
		sort.Strings(successors[taskID])
		for _, child := range successors[taskID] {
			indegree[child]--
			if indegree[child] == 0 {
				ready = append(ready, child)
				sort.Strings(ready)
			}
		}
	}
	if visited != 140 {
		t.Fatalf("lexical Kahn visited %d tasks, want 140", visited)
	}
}

func TestRoadmapActorReportRegistryCanonicalOrder(t *testing.T) {
	expected := []string{
		"actor-broker-deployment.json",
		"actor-cluster-membership.json",
		"actor-distributed-runtime-v2.json",
		"actor-mailbox-memory.json",
		"actor-runtime-integrated.json",
		"actor-scheduler-linux-x64.json",
		"actor-structured-concurrency.json",
		"actor-supervision.json",
		"actor-terminal-proof.json",
		"actor-transport-security.json",
		"benchmark-rust-c-parity.json",
		"flagship-native-app.json",
		"linux-x64-cet-product-closure.json",
		"surface-native-host.json",
		"surface-text-filesystem-app.json",
	}
	if expected[8] != "actor-terminal-proof.json" {
		t.Fatal("terminal proof is not canonical row 9")
	}
	hash := sha256.New()
	hash.Write([]byte("tetra.v1.actor-report-registry-order.v1\x00"))
	for index, relative := range expected {
		if index != 0 {
			hash.Write([]byte{0})
		}
		hash.Write([]byte("reports/v1_0/actors/" + relative))
	}
	if got := hex.EncodeToString(hash.Sum(nil)); got !=
		"3f6406cb4cab115bcfee358b6d8170484fde0dae21578c331035ea166f733209" {
		t.Fatalf("Actor report order digest = %s", got)
	}

	assertSourceOrder := func(relative, begin, end string) {
		t.Helper()
		raw, err := os.ReadFile(filepath.Join(repoRoot(t), filepath.FromSlash(relative)))
		if err != nil {
			t.Fatal(err)
		}
		start := bytes.Index(raw, []byte(begin))
		finish := bytes.Index(raw, []byte(end))
		if start < 0 || finish <= start {
			t.Fatalf("%s canonical order block is absent", relative)
		}
		block := raw[start:finish]
		prior := -1
		for _, name := range expected {
			position := bytes.Index(block, []byte(name))
			if position <= prior {
				t.Fatalf("%s is absent or reordered in %s", name, relative)
			}
			prior = position
		}
	}
	assertSourceOrder(
		"docs/architecture/actor_task_program_registry_v1.md",
		"### 19.1 V1-085 report-registry boundary", "## 20. Canonical contract preimage",
	)
	assertSourceOrder(
		"tools/scriptstest/release_v10/testdata/roadmap/validate-v1-roadmap.py",
		"ACTOR_PREFINAL_REPORTS = (", "ACTOR_PREFINAL_PRODUCERS = (",
	)

	rejects := func(observed []string) bool { return !reflect.DeepEqual(observed, expected) }
	inherited := []string{
		"actor-runtime-integrated.json", "actor-scheduler-linux-x64.json",
		"actor-mailbox-memory.json", "actor-structured-concurrency.json",
		"actor-supervision.json", "actor-cluster-membership.json",
		"actor-distributed-runtime-v2.json", "actor-transport-security.json",
		"actor-terminal-proof.json", "actor-broker-deployment.json",
		"surface-native-host.json", "surface-text-filesystem-app.json",
		"flagship-native-app.json", "benchmark-rust-c-parity.json",
		"linux-x64-cet-product-closure.json",
	}
	adjacent := append([]string(nil), expected...)
	adjacent[0], adjacent[1] = adjacent[1], adjacent[0]
	terminalMoved := append([]string(nil), expected...)
	terminalMoved[8], terminalMoved[9] = terminalMoved[9], terminalMoved[8]
	for name, mutation := range map[string][]string{
		"inherited": inherited, "adjacent": adjacent,
		"right-set-wrong-order": append([]string(nil), adjacent...),
		"terminal-moved":        terminalMoved,
	} {
		if !rejects(mutation) {
			t.Errorf("%s Actor report order mutation was accepted", name)
		}
	}
}

func TestRoadmapNativePrefixBuildIdentityClassifierSource(t *testing.T) {
	expected := map[string]bool{
		"WK-EXE-03/capture-producer-reproducible-build-2": true,
		"WK-EXE-03/engine-a-go-reproducible-build-2":      true,
		"WK-EXE-03/engine-b-python3.14-disjoint-proof-vm": true,
		"WK-EXE-03/typed-vector-agreement-controller":     true,
		"WK-EXE-03/generic-seal-verifier-distinct-build":  true,
	}
	validator, err := os.ReadFile(filepath.Join(
		repoRoot(t), "tools/scriptstest/release_v10/testdata/roadmap/validate-v1-roadmap.py",
	))
	if err != nil {
		t.Fatal(err)
	}
	start := bytes.Index(validator, []byte("NATIVE_PREFIX_BUILD_IDENTITIES = {"))
	finish := bytes.Index(validator, []byte("def is_native_prefix_build_identity"))
	if start < 0 || finish <= start {
		t.Fatal("native-prefix build-identity allowlist source is absent")
	}
	block := validator[start:finish]
	for identity := range expected {
		if bytes.Count(block, []byte(identity)) != 1 {
			t.Fatalf("build identity is absent or duplicated: %s", identity)
		}
	}
	for _, mutation := range []string{
		"WK-EXE-03/unknown-build",
		"WK-EXE-04/engine-a-go-reproducible-build-2",
		"WK-EXE-03/engine-a-go-reproducible-build-2/extra",
		"WK-EXE-03/../engine-a-go-reproducible-build-2",
		"WK-EXE-03/proof-engine-a",
		"WK-EXE-03/engine-a-go-reproducible-build-2\t",
		"WK-EXE-03/engine-a-go-reproducible-build-2é",
	} {
		if expected[mutation] {
			t.Fatalf("malformed build identity entered allowlist: %q", mutation)
		}
	}
}

func TestRoadmapExecutionSchemasAreClosedBoundedDraft202012(t *testing.T) {
	for suiteName, paths := range map[string][]string{
		"current-promotable":       roadmapExecutionSchemaPaths,
		"historical-nonpromotable": roadmapHistoricalControlSealSchemaPaths,
	} {
		suiteName, paths := suiteName, paths
		t.Run(suiteName, func(t *testing.T) {
			store := loadRoadmapSchemaStoreFromPaths(t, paths)
			archive := releasefixture.Archive(t, "roadmap")
			for _, rel := range paths {
				rel := rel
				t.Run(filepath.Base(rel), func(t *testing.T) {
					raw, err := fs.ReadFile(archive, rel)
					if err != nil {
						t.Fatal(err)
					}
					for _, forbidden := range []string{
						"TODO",
						"TBD",
						"unknown",
						"open question",
						"ask user",
						"needs architecture approval",
					} {
						if bytes.Contains(bytes.ToLower(raw), bytes.ToLower([]byte(forbidden))) {
							t.Fatalf("%s contains forbidden marker %q", rel, forbidden)
						}
					}

					doc := decodeJSONDocument(t, raw)
					if got := doc["$schema"]; got != draft202012 {
						t.Fatalf("%s $schema = %v, want %q", rel, got, draft202012)
					}
					id, ok := doc["$id"].(string)
					if !ok || id == "" {
						t.Fatalf("%s must have a nonempty $id", rel)
					}
					assertSchemaNodeClosedAndBounded(t, rel+"#", doc)
					assertSchemaRefsResolve(t, store, id, rel+"#", doc)
				})
			}
		})
	}
}

func TestRoadmapOutputSourceAuthoritiesValidateAndRejectStructuralDrift(t *testing.T) {
	root := releasefixture.Root(t, "roadmap")
	store := loadRoadmapSchemaStore(t)
	tests := []struct {
		name     string
		relative string
		schemaID string
		mutate   func(map[string]any)
	}{
		{
			name: "complete local catalog",
			relative: "docs/contracts/release/" +
				"v1-roadmap-local-output-catalog.v1.json",
			schemaID: localOutputCatalogSchemaID,
			mutate: func(value map[string]any) {
				rows := value["rows"].([]any)
				value["rows"] = rows[:len(rows)-1]
			},
		},
		{
			name: "executable JSON resolution",
			relative: "docs/contracts/release/" +
				"v1-roadmap-json-resolution.v1.json",
			schemaID: jsonResolutionSchemaID,
			mutate: func(value map[string]any) {
				rows := value["bootstrap_resolutions"].([]any)
				rows[0].(map[string]any)["output_key"] = "V1-001|wrong.json"
			},
		},
		{
			name: "publication effect authority",
			relative: "docs/contracts/release/" +
				"v1-roadmap-publication-effects.v1.json",
			schemaID: publicationEffectsSchemaID,
			mutate: func(value map[string]any) {
				rows := value["rows"].([]any)
				rows[0].(map[string]any)["sequence"] = float64(10)
			},
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			raw, err := os.ReadFile(filepath.Join(
				root, filepath.FromSlash(test.relative),
			))
			if err != nil {
				t.Fatal(err)
			}
			value := decodeJSONDocument(t, raw)
			assertSchemaAccepts(t, store, test.schemaID, "#", value)
			mutated := cloneJSONObject(t, value)
			test.mutate(mutated)
			assertSchemaRejects(t, store, test.schemaID, "#", mutated)
		})
	}
}

func TestRoadmapExecutionControlSealSuccessorUnionIsAtomic(t *testing.T) {
	store := loadRoadmapSchemaStore(t)
	receipt := store.byID[receiptSchemaID]
	branches, ok := receipt["oneOf"].([]any)
	if !ok {
		t.Fatal("execution receipt union oneOf is absent")
	}
	refs := make(map[string]bool, len(branches))
	for _, raw := range branches {
		row, ok := raw.(map[string]any)
		if !ok {
			t.Fatalf("execution receipt branch is not an object: %T", raw)
		}
		ref, ok := row["$ref"].(string)
		if !ok {
			t.Fatalf("execution receipt branch has no $ref: %#v", row)
		}
		refs[ref] = true
	}
	for _, ref := range []string{
		"control-seal-evidence-launch-receipt.v2#",
		"control-seal-snapshot-receipt.v3#",
		"control-seal-capture-receipt.v3#",
		"control-seal-raw-evidence-receipt.v2#",
		"control-seal-domain-verdict.v3#",
	} {
		if !refs[ref] {
			t.Errorf("successor receipt union omits %s", ref)
		}
	}
	for _, ref := range []string{
		"control-seal-snapshot-receipt#",
		"control-seal-capture-receipt#",
		"control-seal-domain-verdict#",
		"control-seal-evidence-launch-receipt.v1#",
		"control-seal-snapshot-receipt.v2#",
		"control-seal-capture-receipt.v2#",
		"control-seal-raw-evidence-receipt.v1#",
		"control-seal-domain-verdict.v2#",
	} {
		if refs[ref] {
			t.Errorf("promotable union retains predecessor branch %s", ref)
		}
	}

	for _, id := range []string{
		captureContractV3SchemaID,
		controlSealLaunchV2SchemaID,
		controlSealSnapshotV3SchemaID,
		controlSealCaptureV3SchemaID,
		controlSealRawEvidenceV2SchemaID,
		controlSealVerdictV3SchemaID,
	} {
		if store.byID[id] == nil {
			t.Errorf("successor schema %s is absent from the closed store", id)
		}
	}

	kernelDefs := store.byID[kernelSchemaID]["$defs"].(map[string]any)
	if _, legacy := kernelDefs["ProofPolicyV1"]; legacy {
		t.Fatal("legacy product-only ProofPolicyV1 remains schema-authoritative")
	}
	for _, legacy := range []string{
		"TaskClaimPlanV1", "PluginPlanV1", "AuthorityRegistryV2",
		"AuthorityManifestV2", "AuthorityManifestV3",
		"PlanAuthorityProjectionV1", "PlanAuthorityProjectionV2",
		"TransactionPolicyV1", "TransactionPolicyV2",
		"RenderTransactionJournalV2",
	} {
		if _, exists := kernelDefs[legacy]; exists {
			t.Fatalf("legacy schema definition %s remains authoritative", legacy)
		}
	}
	for _, required := range []string{
		"AuthorityRegistryV3", "AuthorityManifestV4", "PlanAuthorityProjectionV3",
		"TransactionPolicyV3", "RenderTransactionJournalV3", "TaskProofRefV1",
	} {
		if _, exists := kernelDefs[required]; !exists {
			t.Fatalf("successor schema definition %s is absent", required)
		}
	}
	for definition, contract := range map[string]struct {
		rowsField string
		schemaID  string
	}{
		"ProofRegistryV1": {
			rowsField: "proof_contracts",
			schemaID:  proofRegistrySchemaID,
		},
		"ProofCaseManifestV1": {
			rowsField: "task_case_manifests",
			schemaID:  proofCasesSchemaID,
		},
	} {
		wrapper, ok := kernelDefs[definition].(map[string]any)
		if !ok || wrapper["$ref"] == nil {
			t.Fatalf("typed proof definition %s is absent", definition)
		}
		proof := store.byID[contract.schemaID]
		proofProps := proof["properties"].(map[string]any)
		for field, want := range map[string]string{
			"product_task_count":   "136",
			"bootstrap_task_count": "6",
			"unified_task_count":   "142",
		} {
			count := proofProps[field].(map[string]any)["const"]
			if fmt.Sprint(count) != want {
				t.Fatalf("%s %s = %v, want %s", definition, field, count, want)
			}
		}
		rows := proofProps[contract.rowsField].(map[string]any)
		if fmt.Sprint(rows["minItems"]) != "142" ||
			fmt.Sprint(rows["maxItems"]) != "142" {
			t.Fatalf("%s row bounds are not exactly 142: %#v", definition, rows)
		}
	}
}

func TestRoadmapExecutionSchemasRejectDuplicateJSONKeys(t *testing.T) {
	if err := rejectDuplicateJSONKeys([]byte(`{"a":1,"nested":{"a":2,"a":3}}`)); err == nil {
		t.Fatal("duplicate nested key was accepted")
	}
	if err := rejectDuplicateJSONKeys([]byte(`{"a":1,"nested":{"a":2}}`)); err != nil {
		t.Fatalf("valid JSON rejected: %v", err)
	}
}

func TestRoadmapDecodedSchemaInputMatchesNormalization(t *testing.T) {
	for _, test := range []struct{ name, raw string }{
		{"null root", "null"},
		{"empty object", "{}"},
		{"nested null and empty containers", `{"object":{},"array":[],"nested":[null,{},[]]}`},
		{"lexical numbers", `{"numbers":[-0,0,1E+02,1e-02,1.000,9007199254740993]}`},
		{"strings and booleans", `{"f":false,"t":true,"s":"\u0061é\u2028\uD800<>&","key\u003d":1}`},
	} {
		t.Run(test.name, func(t *testing.T) {
			decoded := decodeRoadmapObject(t, []byte(test.raw))
			want := normalizeJSON(t, decoded.fields)
			if got := decoded.schemaValue(); !reflect.DeepEqual(got, want) {
				t.Fatalf("decoded input = %#v, normalized input = %#v", got, want)
			}
			store := &roadmapSchemaStore{byID: map[string]map[string]any{
				"test": {"const": want},
			}}
			assertDecodedSchemaAccepts(t, store, "test", "#", decoded)
		})
	}
}

func TestRoadmapExecutionSemanticU64Fixtures(t *testing.T) {
	store := loadRoadmapSchemaStore(t)
	valid := []any{
		"0",
		"1",
		"9007199254740991",
		"9007199254740992",
		"9223372036854775808",
		"18446744073709551614",
		"18446744073709551615",
	}
	invalid := []any{
		0,
		"",
		" 1",
		"+1",
		"-1",
		"01",
		"1.0",
		"1e3",
		"18446744073709551616",
		"000000000000000000000",
	}
	for _, schemaID := range []string{kernelSchemaID, proofRegistrySchemaID} {
		for _, value := range valid {
			assertSchemaAccepts(t, store, schemaID, "#/$defs/SemanticU64", value)
		}
		for _, value := range invalid {
			assertSchemaRejects(t, store, schemaID, "#/$defs/SemanticU64", value)
		}
	}
}

func TestRoadmapTypedProofRefFixtures(t *testing.T) {
	store := loadRoadmapSchemaStore(t)
	for _, fixture := range []struct {
		name string
		file string
		want bool
	}{
		{"valid", "task-proof-ref.valid.json", true},
		{"extra-authority", "task-proof-ref.extra-authority.invalid.json", false},
		{"zero-cases", "task-proof-ref.zero-cases.invalid.json", false},
		{"string-count", "task-proof-ref.string-count.invalid.json", false},
		{"bad-digest", "task-proof-ref.bad-digest.invalid.json", false},
		{"missing-digest", "task-proof-ref.missing-digest.invalid.json", false},
	} {
		fixture := fixture
		t.Run(fixture.name, func(t *testing.T) {
			raw, err := os.ReadFile(filepath.Join(
				repoRoot(t), "tools/scriptstest/release_v10/testdata/proof_v1",
				fixture.file,
			))
			if err != nil {
				t.Fatal(err)
			}
			value := decodeJSONDocument(t, raw)
			if fixture.want {
				assertSchemaAccepts(
					t, store, kernelSchemaID, "#/$defs/TaskProofRefV1", value,
				)
				return
			}
			assertSchemaRejects(
				t, store, kernelSchemaID, "#/$defs/TaskProofRefV1", value,
			)
		})
	}
}

func TestRoadmapTypedProofExpansionAndDigestClosure(t *testing.T) {
	root := releasefixture.Root(t, "roadmap", "roadmap-proof")
	load := func(relative string) decodedRoadmapObject {
		raw, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(relative)))
		if err != nil {
			t.Fatal(err)
		}
		if !bytes.HasSuffix(raw, []byte("\n")) || bytes.HasSuffix(raw, []byte("\n\n")) {
			t.Fatalf("%s is not exact one-LF pretty JSON transport", relative)
		}
		return decodeRoadmapObject(t, raw)
	}
	registryDoc := load("docs/contracts/release/v1-roadmap-proof-modules.v1.json")
	manifestDoc := load("docs/contracts/release/v1-roadmap-proof-cases.v1.json")
	taskIO := load("docs/contracts/release/v1-roadmap-task-io.v1.json").fields
	evidence := load("docs/contracts/release/v1-roadmap-evidence-contracts.v1.json").fields
	store := loadRoadmapSchemaStore(t)
	assertDecodedSchemaAccepts(t, store, successorProofRegistrySchemaID, "#", registryDoc)
	assertDecodedSchemaAccepts(t, store, successorProofCasesSchemaID, "#", manifestDoc)
	registry, manifest := registryDoc.fields, manifestDoc.fields

	profile := registry["proof_profile"].(map[string]any)
	profilePreimage := cloneJSONObject(t, profile)
	delete(profilePreimage, "proof_profile_sha256")
	profileDigest := proofFramedDigest(
		t, "tetra.v1.roadmap.proof-profile.v1\x00", profilePreimage,
	)
	const frozenProofProfileSHA256 = "66dd5fa9efd97c75156185d516e4c5efad3fc7bf003db5fff328080b55a44498"
	if profile["proof_profile_sha256"] != profileDigest ||
		profileDigest != frozenProofProfileSHA256 {
		t.Fatal("proof profile digest does not replay to the frozen typed VM")
	}
	if err := verifyTypedProofVM(profile); err != nil {
		t.Fatalf("independent typed proof VM replay: %v", err)
	}
	mutatedProfile := cloneJSONObject(t, profile)
	mutatedModules := mutatedProfile["predicate_modules"].([]any)
	mutatedProgram := mutatedModules[0].(map[string]any)["opcode_program"].([]any)
	for _, rawInstruction := range mutatedProgram {
		instruction := rawInstruction.(map[string]any)
		if instruction["opcode"] == "LOAD_INPUT" {
			instruction["operand_names"] = []any{"tetra.invalid.input.v1"}
			break
		}
	}
	if err := verifyTypedProofVM(mutatedProfile); err == nil {
		t.Fatal("typed proof VM accepted an undeclared LOAD_INPUT type")
	}
	assertNominalSwapRejected := func(first string, second string) {
		t.Helper()
		mutated := cloneJSONObject(t, profile)
		for _, rawModule := range mutated["predicate_modules"].([]any) {
			module := rawModule.(map[string]any)
			if module["predicate_module_id"] != "DECLARED_PUBLICATION_OUTPUT_V1" {
				continue
			}
			for _, rawInstruction := range module["opcode_program"].([]any) {
				instruction := rawInstruction.(map[string]any)
				if instruction["opcode"] != "LOAD_INPUT" {
					continue
				}
				operands := instruction["operand_names"].([]any)
				switch operands[0] {
				case first:
					operands[0] = second
				case second:
					operands[0] = first
				}
			}
		}
		if err := verifyTypedProofVM(mutated); err == nil {
			t.Fatalf("typed proof VM accepted nominal input swap %s/%s", first, second)
		}
	}
	assertNominalSwapRejected(
		"tetra.remote-publish-step-receipt.v1",
		"tetra.remote-publish-aggregate.v1",
	)
	assertNominalSwapRejected(
		"tetra.external-capability-receipt-set.v1",
		"tetra.release.a7-observation.v1",
	)

	ioByTask := rowsByStringField(t, taskIO, "bootstrap_tasks", "tasks", "task_id")
	evidenceByTask := rowsByStringField(
		t, evidence, "bootstrap_contracts", "contracts", "task_id",
	)
	caseByTask := rowsByStringField(
		t, manifest, "task_case_manifests", "", "task_id",
	)
	contracts := registry["proof_contracts"].([]any)
	if len(contracts) != 146 || len(caseByTask) != 146 {
		t.Fatalf("typed proof authority has %d contracts/%d manifests, want 146/146",
			len(contracts), len(caseByTask))
	}
	total := 0
	seenTasks := make(map[string]bool, len(contracts))
	for _, rawContract := range contracts {
		contract := rawContract.(map[string]any)
		taskID := contract["task_id"].(string)
		if seenTasks[taskID] {
			t.Fatalf("duplicate typed proof contract %s", taskID)
		}
		seenTasks[taskID] = true
		ioRow := ioByTask[taskID]
		caseRow := caseByTask[taskID]
		if ioRow == nil || caseRow == nil || evidenceByTask[taskID] == nil {
			t.Fatalf("%s proof join authority is absent", taskID)
		}
		expected := expandTypedProofCases(t, taskID, contract, ioRow)
		actual := caseRow["cases"].([]any)
		if !reflect.DeepEqual(actual, expected) {
			t.Fatalf("%s independently expanded proof cases differ", taskID)
		}
		casePreimage := map[string]any{
			"task_id":              taskID,
			"task_semantic_sha256": caseRow["task_semantic_sha256"],
			"cases":                actual,
		}
		caseDigest := proofTaskDigest(
			t, "tetra.v1.roadmap.task-proof-case-manifest.v1\x00",
			taskID, casePreimage,
		)
		if caseRow["expanded_case_manifest_sha256"] != caseDigest ||
			contract["expanded_case_manifest_sha256"] != caseDigest ||
			fmt.Sprint(caseRow["expanded_case_count"]) != strconv.Itoa(len(actual)) ||
			fmt.Sprint(contract["expanded_case_count"]) != strconv.Itoa(len(actual)) {
			t.Fatalf("%s expanded proof case digest/count join differs", taskID)
		}
		contractPreimage := maps.Clone(contract)
		delete(contractPreimage, "proof_contract_sha256")
		contractDigest := proofTaskDigest(
			t, "tetra.v1.roadmap.task-proof-contract.v1\x00",
			taskID, contractPreimage,
		)
		if contract["proof_contract_sha256"] != contractDigest {
			t.Fatalf("%s proof-contract digest does not replay", taskID)
		}
		wantRef := map[string]any{
			"task_id":                       taskID,
			"task_semantic_sha256":          contract["task_semantic_sha256"],
			"proof_contract_sha256":         contractDigest,
			"expanded_case_count":           contract["expanded_case_count"],
			"expanded_case_manifest_sha256": caseDigest,
		}
		if !reflect.DeepEqual(ioRow["proof_contract_ref"], wantRef) ||
			!reflect.DeepEqual(
				evidenceByTask[taskID]["proof_contract_ref"], wantRef,
			) {
			t.Fatalf("%s digest-only proof reference join differs", taskID)
		}
		total += len(actual)
	}
	if fmt.Sprint(manifest["expanded_case_count"]) != strconv.Itoa(total) {
		t.Fatalf("expanded case total = %v, independently counted %d",
			manifest["expanded_case_count"], total)
	}
}

type typedProofOpcodeSignature struct {
	operandRoles []string
	stackInputs  []string
	stackOutputs []string
	terminal     bool
}

func verifyTypedProofVM(profile map[string]any) error {
	objectType := func(typeID string) string { return "OBJECT<" + typeID + ">" }
	a7Object := objectType("tetra.release.a7-observation.v1")
	aggregateObject := objectType("tetra.remote-publish-aggregate.v1")
	capabilitySetObject := objectType("tetra.external-capability-receipt-set.v1")
	claimRowObject := objectType("tetra.surface.text-evidence-claim-row.v1")
	claimSetObject := objectType("tetra.proof.claim-verdict-set.v1")
	fileObject := objectType("tetra.proof.file-output.v1")
	forbiddenSetObject := objectType("tetra.proof.forbidden-observation-set.v1")
	rawResultObject := objectType("tetra.release.raw-command-result.v1")
	registryObject := objectType("tetra.surface.text-evidence-claim-registry.v1")
	rollbackObject := objectType("tetra.proof.rollback-receipt.v1")
	stateObject := objectType("tetra.proof.state-snapshot.v1")
	stepObject := objectType("tetra.remote-publish-step-receipt.v1")
	treeObject := objectType("tetra.proof.tree-output.v1")
	expected := map[string]typedProofOpcodeSignature{
		"A7_AUTHORIZED": {
			stackInputs:  []string{a7Object, "STRING", "STRING", "STRING"},
			stackOutputs: []string{"BOOL"},
		},
		"A7_INPUT_LOCATOR_EQUALS": {
			stackInputs: []string{a7Object, "STRING"}, stackOutputs: []string{"BOOL"},
		},
		"AGGREGATE_CONTAINS_STEP": {
			stackInputs:  []string{aggregateObject, stepObject},
			stackOutputs: []string{"BOOL"},
		},
		"AGGREGATE_DESTINATION_SET_EQUALS": {
			stackInputs:  []string{aggregateObject, "STRING_ARRAY"},
			stackOutputs: []string{"BOOL"},
		},
		"AGGREGATE_INPUT_LOCATOR_EQUALS": {
			stackInputs:  []string{aggregateObject, "STRING"},
			stackOutputs: []string{"BOOL"},
		},
		"ALL_TRUE": {
			operandRoles: []string{"BOOL_COUNT"}, stackInputs: []string{"$BOOL_COUNT"},
			stackOutputs: []string{"BOOL"},
		},
		"CAPABILITY_SET_VALID": {
			stackInputs: []string{
				capabilitySetObject, "STRING_ARRAY", "STRING", "STRING",
			},
			stackOutputs: []string{"BOOL"},
		},
		"COMMAND_OUTPUT_BOUND": {
			stackInputs:  []string{rawResultObject, "STRING", "STRING"},
			stackOutputs: []string{"BOOL"},
		},
		"EXTERNAL_COMMIT_STATE_EQUALS": {
			stackInputs:  []string{aggregateObject, "STRING", "STRING"},
			stackOutputs: []string{"BOOL"},
		},
		"EXTERNAL_DESTINATION_VALID": {
			stackInputs: []string{
				stepObject, "STRING", "STRING", "STRING", "INTEGER",
			},
			stackOutputs: []string{"BOOL"},
		},
		"EXTERNAL_REMOTE_IMMUTABLE": {
			stackInputs: []string{stepObject, "STRING"}, stackOutputs: []string{"BOOL"},
		},
		"EXTERNAL_SUBJECTS_MATCH": {
			stackInputs:  []string{stepObject, aggregateObject, "STRING", "STRING"},
			stackOutputs: []string{"BOOL"},
		},
		"FIELD_STRING": {
			operandRoles: []string{"FIELD_NAME"}, stackInputs: []string{claimRowObject},
			stackOutputs: []string{"STRING"},
		},
		"FILE_DIGEST_RULE_MATCH": {
			stackInputs:  []string{fileObject, "STRING", "STRING"},
			stackOutputs: []string{"BOOL"},
		},
		"FILE_REGULAR_NO_SYMLINK": {
			stackInputs: []string{fileObject}, stackOutputs: []string{"BOOL"},
		},
		"FORBIDDEN_OBSERVATION_ABSENT": {
			stackInputs:  []string{forbiddenSetObject, "STRING", "STRING_ARRAY"},
			stackOutputs: []string{"BOOL"},
		},
		"LOAD_INPUT": {
			operandRoles: []string{"INPUT_TYPE_ID"}, stackOutputs: []string{"$INPUT_TYPE"},
		},
		"LOAD_PARAMETER": {
			operandRoles: []string{"PARAMETER_NAME"},
			stackOutputs: []string{"$PARAMETER_TYPE"},
		},
		"LOOKUP_UNIQUE_BY_ID": {
			operandRoles: []string{"FIELD_NAME"},
			stackInputs:  []string{registryObject, "STRING"},
			stackOutputs: []string{claimRowObject},
		},
		"OBJECT_JCS_SHA256": {
			stackInputs: []string{claimRowObject}, stackOutputs: []string{"SHA256"},
		},
		"PRIVATE_STAGE_VALID": {
			stackInputs: []string{stateObject}, stackOutputs: []string{"BOOL"},
		},
		"RAW_INPUT_SHA256": {
			stackInputs: []string{registryObject}, stackOutputs: []string{"SHA256"},
		},
		"RAW_RESULT_INPUT_LOCATOR_EQUALS": {
			stackInputs:  []string{rawResultObject, "STRING"},
			stackOutputs: []string{"BOOL"},
		},
		"REGISTRY_INPUT_LOCATOR_EQUALS": {
			stackInputs:  []string{registryObject, "STRING"},
			stackOutputs: []string{"BOOL"},
		},
		"RETURN": {
			stackInputs: []string{"BOOL"}, stackOutputs: []string{"VERDICT"}, terminal: true,
		},
		"ROLLBACK_POSTCONDITION_VALID": {
			stackInputs: []string{rollbackObject}, stackOutputs: []string{"BOOL"},
		},
		"SHA256_EQUALS": {
			stackInputs: []string{"SHA256", "SHA256"}, stackOutputs: []string{"BOOL"},
		},
		"STATE_DIGEST_UNCHANGED": {
			stackInputs: []string{stateObject}, stackOutputs: []string{"BOOL"},
		},
		"STEP_INPUT_LOCATOR_EQUALS": {
			stackInputs: []string{stepObject, "STRING"}, stackOutputs: []string{"BOOL"},
		},
		"JSON_RESOLUTION_BOUND": {
			stackInputs: []string{
				fileObject, "STRING", "STRING", "STRING", "STRING", "STRING",
				"STRING", "STRING_ARRAY", "STRING_ARRAY",
			},
			stackOutputs: []string{"BOOL"},
		},
		"STRICT_JSON_SYNTAX_VALID": {
			stackInputs:  []string{fileObject, "STRING", "STRING"},
			stackOutputs: []string{"BOOL"},
		},
		"STRING_EQUALS": {
			stackInputs: []string{"STRING", "STRING"}, stackOutputs: []string{"BOOL"},
		},
		"TASK_AGGREGATE_VALID": {
			stackInputs: []string{
				claimSetObject, rawResultObject, "STRING_ARRAY", "STRING_ARRAY",
				"STRING_ARRAY",
			},
			stackOutputs: []string{"BOOL"},
		},
		"TREE_MERKLE_VALID": {
			stackInputs:  []string{treeObject, "STRING", "STRING"},
			stackOutputs: []string{"BOOL"},
		},
	}
	rows, ok := profile["opcode_signatures"].([]any)
	if !ok || len(rows) != len(expected) {
		return fmt.Errorf("opcode signature registry has invalid cardinality")
	}
	observed := make(map[string]typedProofOpcodeSignature, len(rows))
	previous := ""
	for _, raw := range rows {
		row, ok := raw.(map[string]any)
		if !ok || len(row) != 5 {
			return fmt.Errorf("opcode signature row is not closed")
		}
		opcode, _ := row["opcode"].(string)
		want, known := expected[opcode]
		if !known || opcode <= previous {
			return fmt.Errorf("opcode signature registry is unknown or reordered")
		}
		previous = opcode
		got := typedProofOpcodeSignature{
			operandRoles: stringSlice(row["operand_roles"]),
			stackInputs:  stringSlice(row["stack_input_types"]),
			stackOutputs: stringSlice(row["stack_output_types"]),
		}
		got.terminal, ok = row["terminal"].(bool)
		if !ok || !reflect.DeepEqual(got, want) {
			return fmt.Errorf("opcode signature drift for %s", opcode)
		}
		observed[opcode] = got
	}
	wantModules := []string{
		"CANONICAL_STATE_UNCHANGED_V1", "DECLARED_BYTES_OUTPUT_V1",
		"DECLARED_EVIDENCE_ENVELOPE_V1", "DECLARED_EXTERNAL_OUTPUT_V1",
		"DECLARED_JSON_OUTPUT_V1", "DECLARED_PUBLICATION_OUTPUT_V1",
		"DECLARED_TREE_OUTPUT_V1", "FORBIDDEN_OBSERVATION_ABSENT_V1",
		"PRIVATE_STAGE_STATE_V1", "ROLLBACK_POSTCONDITION_V1",
		"TASK_AGGREGATE_V1", "TEXT_EVIDENCE_AUTHORITY_V1",
	}
	modules, ok := profile["predicate_modules"].([]any)
	if !ok || len(modules) != len(wantModules) {
		return fmt.Errorf("predicate module registry has invalid cardinality")
	}
	for moduleIndex, rawModule := range modules {
		module, ok := rawModule.(map[string]any)
		if !ok || module["predicate_module_id"] != wantModules[moduleIndex] {
			return fmt.Errorf("predicate module registry is reordered or unknown")
		}
		if err := verifyTypedProofProgram(module, observed); err != nil {
			return fmt.Errorf("%s: %w", wantModules[moduleIndex], err)
		}
	}
	return nil
}

func verifyTypedProofProgram(
	module map[string]any,
	signatures map[string]typedProofOpcodeSignature,
) error {
	inputs := make(map[string]bool)
	for _, value := range stringSlice(module["input_type_ids"]) {
		inputs[value] = true
	}
	parameterTypes := make(map[string]string)
	for _, raw := range module["parameter_fields"].([]any) {
		row := raw.(map[string]any)
		parameterTypes[row["name"].(string)] = row["value_type"].(string)
	}
	parameterStackTypes := map[string]string{
		"BOOLEAN": "BOOL", "INTEGER": "INTEGER", "NULLABLE_STRING": "NULLABLE_STRING",
		"SHA256": "SHA256", "STRING": "STRING", "STRING_ARRAY": "STRING_ARRAY",
		"U64_DECIMAL": "INTEGER",
	}
	program, ok := module["opcode_program"].([]any)
	if !ok || len(program) == 0 {
		return fmt.Errorf("empty opcode program")
	}
	maximumSteps, err := integerAsUint64(module["maximum_steps"])
	if err != nil || maximumSteps != uint64(len(program)) {
		return fmt.Errorf("maximum_steps does not bind program length")
	}
	stack := make([]string, 0, 32)
	maximumDepth := 0
	for index, rawInstruction := range program {
		instruction, ok := rawInstruction.(map[string]any)
		if !ok || len(instruction) != 2 {
			return fmt.Errorf("instruction is not closed")
		}
		opcode, _ := instruction["opcode"].(string)
		signature, known := signatures[opcode]
		operands := stringSlice(instruction["operand_names"])
		if !known || len(operands) != len(signature.operandRoles) {
			return fmt.Errorf("unknown opcode or operand arity drift")
		}
		for operandIndex, role := range signature.operandRoles {
			operand := operands[operandIndex]
			switch role {
			case "INPUT_TYPE_ID":
				if !inputs[operand] {
					return fmt.Errorf("LOAD_INPUT names undeclared type %s", operand)
				}
			case "PARAMETER_NAME":
				if _, exists := parameterTypes[operand]; !exists {
					return fmt.Errorf("LOAD_PARAMETER names undeclared field %s", operand)
				}
			case "FIELD_NAME":
				if operand == "" {
					return fmt.Errorf("empty structured lookup field")
				}
			case "BOOL_COUNT":
				count, parseErr := strconv.ParseUint(operand, 10, 16)
				if parseErr != nil || count == 0 || strconv.FormatUint(count, 10) != operand {
					return fmt.Errorf("invalid ALL_TRUE count")
				}
			}
		}
		popTypes := append([]string(nil), signature.stackInputs...)
		if opcode == "ALL_TRUE" {
			count, _ := strconv.Atoi(operands[0])
			popTypes = make([]string, count)
			for index := range popTypes {
				popTypes[index] = "BOOL"
			}
		}
		if len(stack) < len(popTypes) {
			return fmt.Errorf("%s typed stack underflow/mismatch", opcode)
		}
		stackStart := len(stack) - len(popTypes)
		for popIndex, popType := range popTypes {
			if stack[stackStart+popIndex] != popType {
				return fmt.Errorf("%s typed stack underflow/mismatch", opcode)
			}
		}
		stack = stack[:len(stack)-len(popTypes)]
		pushTypes := append([]string(nil), signature.stackOutputs...)
		if opcode == "LOAD_INPUT" {
			pushTypes = []string{"OBJECT<" + operands[0] + ">"}
		}
		if opcode == "LOAD_PARAMETER" {
			pushType, exists := parameterStackTypes[parameterTypes[operands[0]]]
			if !exists {
				return fmt.Errorf("unknown parameter stack type")
			}
			pushTypes = []string{pushType}
		}
		stack = append(stack, pushTypes...)
		if len(stack) > maximumDepth {
			maximumDepth = len(stack)
		}
		if signature.terminal != (index == len(program)-1) {
			return fmt.Errorf("RETURN is not the unique terminal instruction")
		}
	}
	maximumStackDepth, err := integerAsUint64(module["maximum_stack_depth"])
	if err != nil || uint64(maximumDepth) > maximumStackDepth {
		return fmt.Errorf("declared stack bound is insufficient")
	}
	if !reflect.DeepEqual(stack, []string{"VERDICT"}) {
		return fmt.Errorf("program does not terminate in exactly one verdict")
	}
	return nil
}

func stringSlice(value any) []string {
	raw, ok := value.([]any)
	if !ok || len(raw) == 0 {
		return nil
	}
	result := make([]string, len(raw))
	for index, item := range raw {
		result[index], _ = item.(string)
	}
	return result
}

func rowsByStringField(
	t *testing.T,
	document map[string]any,
	first string,
	second string,
	field string,
) map[string]map[string]any {
	t.Helper()
	result := make(map[string]map[string]any)
	for _, name := range []string{first, second} {
		if name == "" {
			continue
		}
		rows, ok := document[name].([]any)
		if !ok {
			t.Fatalf("%s is not a row array", name)
		}
		for _, raw := range rows {
			row := raw.(map[string]any)
			id := row[field].(string)
			if result[id] != nil {
				t.Fatalf("duplicate %s row %s", name, id)
			}
			result[id] = row
		}
	}
	return result
}

func expandTypedProofCases(
	t *testing.T,
	taskID string,
	contract map[string]any,
	ioRow map[string]any,
) []any {
	t.Helper()
	runnerID := contract["runner_binding"].(map[string]any)["runner_binding_id"]
	outputs := ioRow["declared_output_locators"].([]any)
	consumers := []any{"ALL_TRANSITIVE_EVIDENCE_AND_DAG_CONSUMERS", taskID}
	cases := make([]map[string]any, 0)
	for _, rawFamily := range contract["universal_case_families"].([]any) {
		family := rawFamily.(map[string]any)
		index := 0
		for _, rawSelector := range family["selector_ids"].([]any) {
			selector := rawSelector.(string)
			selectorDigest := sha256.Sum256([]byte(selector))
			selectorSHA := hex.EncodeToString(selectorDigest[:])
			for _, rawBinding := range family["operator_bindings"].([]any) {
				binding := rawBinding.(map[string]any)
				index++
				faultPoint := binding["fault_point_id"]
				if faultPoint == "SELECTOR_VALUE" {
					faultPoint = selector
				}
				stateAfter := "CANONICAL_STATE_UNCHANGED_V1"
				if binding["mutation_operator_id"] ==
					"ROLLBACK_POSTCONDITION_CORRUPT" {
					stateAfter = "ROLLBACK_POSTCONDITION_V1"
				}
				cases = append(cases, map[string]any{
					"case_id": fmt.Sprintf(
						"%s.%s.%06d.%s", taskID, family["family_id"],
						index, selectorSHA,
					),
					"task_id":                     taskID,
					"source_kind":                 "UNIVERSAL_FAMILY",
					"source_id":                   family["family_id"],
					"selector_kind":               family["selector_kind"],
					"selector_id":                 selector,
					"selector_sha256":             selectorSHA,
					"mutation_operator_id":        binding["mutation_operator_id"],
					"mutation_parameters":         binding["mutation_parameters"],
					"runner_binding_id":           runnerID,
					"fault_point_id":              faultPoint,
					"expected_exit_class":         binding["expected_exit_class"],
					"expected_exit_code":          binding["expected_exit_code"],
					"expected_diagnostic_code":    binding["expected_diagnostic_code"],
					"expected_verdict":            binding["expected_verdict"],
					"rollback_profile_id":         binding["rollback_profile_id"],
					"state_before_predicate_id":   "PRIVATE_STAGE_STATE_V1",
					"state_after_predicate_id":    stateAfter,
					"evidence_output_locator_ids": outputs,
					"invalidated_consumer_ids":    consumers,
				})
			}
		}
	}
	for _, rawDomain := range contract["domain_failure_cases"].([]any) {
		domain := rawDomain.(map[string]any)
		fixture := domain["fixture_binding"].(map[string]any)
		selector := domain["case_id"].(string)
		selectorDigest := sha256.Sum256([]byte(selector))
		cases = append(cases, map[string]any{
			"case_id":                     domain["case_id"],
			"task_id":                     taskID,
			"source_kind":                 "DOMAIN_FAILURE_CASE",
			"source_id":                   domain["case_id"],
			"selector_kind":               "FORBIDDEN_RULE_CASE",
			"selector_id":                 selector,
			"selector_sha256":             hex.EncodeToString(selectorDigest[:]),
			"mutation_operator_id":        domain["mutation_operator_id"],
			"mutation_parameters":         domain["mutation_parameters"],
			"runner_binding_id":           domain["runner_binding_id"],
			"fault_point_id":              fixture["fault_point_id"],
			"expected_exit_class":         domain["expected_exit_class"],
			"expected_exit_code":          domain["expected_exit_code"],
			"expected_diagnostic_code":    domain["expected_diagnostic_code"],
			"expected_verdict":            domain["expected_verdict"],
			"rollback_profile_id":         domain["rollback_profile_id"],
			"state_before_predicate_id":   domain["state_before_predicate_id"],
			"state_after_predicate_id":    domain["state_after_predicate_id"],
			"evidence_output_locator_ids": domain["evidence_output_locator_ids"],
			"invalidated_consumer_ids":    domain["invalidated_consumer_ids"],
		})
	}
	sort.Slice(cases, func(left, right int) bool {
		return cases[left]["case_id"].(string) < cases[right]["case_id"].(string)
	})
	result := make([]any, len(cases))
	for index, row := range cases {
		if index > 0 && cases[index-1]["case_id"] == row["case_id"] {
			t.Fatalf("%s expanded proof case ID collision", taskID)
		}
		result[index] = row
	}
	return result
}

func proofFramedDigest(t *testing.T, domain string, value any) string {
	t.Helper()
	canonical, err := boundedJCS(value)
	if err != nil {
		t.Fatal(err)
	}
	var preimage bytes.Buffer
	preimage.WriteString(domain)
	if err := binary.Write(&preimage, binary.BigEndian, uint64(len(canonical))); err != nil {
		t.Fatal(err)
	}
	preimage.Write(canonical)
	digest := sha256.Sum256(preimage.Bytes())
	return hex.EncodeToString(digest[:])
}

func proofTaskDigest(
	t *testing.T,
	domain string,
	taskID string,
	value any,
) string {
	t.Helper()
	canonical, err := boundedJCS(value)
	if err != nil {
		t.Fatal(err)
	}
	var preimage bytes.Buffer
	preimage.WriteString(domain)
	if err := binary.Write(&preimage, binary.BigEndian, uint32(len(taskID))); err != nil {
		t.Fatal(err)
	}
	preimage.WriteString(taskID)
	if err := binary.Write(&preimage, binary.BigEndian, uint64(len(canonical))); err != nil {
		t.Fatal(err)
	}
	preimage.Write(canonical)
	digest := sha256.Sum256(preimage.Bytes())
	return hex.EncodeToString(digest[:])
}

func TestRoadmapExecutionP40ProjectionFixtures(t *testing.T) {
	store := loadRoadmapSchemaStore(t)
	document := store.byID[kernelSchemaID]
	projection := constObjectFixture(
		t,
		document["$defs"].(map[string]any)["PlanAuthorityProjectionV3"],
	)
	assertSchemaAccepts(
		t,
		store,
		kernelSchemaID,
		"#/$defs/PlanAuthorityProjectionV3",
		projection,
	)
	if projection["content_root_domain"] != "tetra-roadmap-plan-content-root-v3\x00" {
		t.Fatalf("content-root domain does not decode to terminal NUL")
	}
	if projection["plan_authority_domain"] != "tetra-roadmap-plan-authority-v4\x00" {
		t.Fatalf("plan-authority domain does not decode to successor identity")
	}
	rowOrder := projection["row_order"].([]any)
	if len(rowOrder) != 15 || fmt.Sprint(projection["row_count"]) != "15" {
		t.Fatalf("projection row count = %d/%v, want 15", len(rowOrder), projection["row_count"])
	}
	if rowOrder[3] != "docs/contracts/release/v1-roadmap-proof-cases.v1.json" {
		t.Fatalf("projection output 04 is %v, want proof-case manifest", rowOrder[3])
	}
	for _, row := range rowOrder {
		if row == "docs/contracts/release/v1-authority-manifest.v1.json" {
			t.Fatal("generation pointer entered P40 projection")
		}
	}
	mutated := cloneJSONObject(t, projection)
	mutatedRows := mutated["row_order"].([]any)
	mutatedRows[0], mutatedRows[1] = mutatedRows[1], mutatedRows[0]
	assertSchemaRejects(
		t,
		store,
		kernelSchemaID,
		"#/$defs/PlanAuthorityProjectionV3",
		mutated,
	)
}

func TestRoadmapExecutionSixteenOutputV4SchemaClosure(t *testing.T) {
	store := loadRoadmapSchemaStore(t)
	document := store.byID[kernelSchemaID]
	definitions := document["$defs"].(map[string]any)
	transaction := constObjectFixture(t, definitions["TransactionPolicyV3"])
	assertSchemaAccepts(
		t, store, kernelSchemaID, "#/$defs/TransactionPolicyV3", transaction,
	)
	paths := transaction["ordered_output_paths"].([]any)
	if len(paths) != 16 || paths[3] !=
		"docs/contracts/release/v1-roadmap-proof-cases.v1.json" ||
		paths[15] != "docs/contracts/release/v1-authority-manifest.v1.json" {
		t.Fatalf("successor transaction path closure differs: %#v", paths)
	}
	legacy := cloneJSONObject(t, transaction)
	legacy["ordered_output_paths"] = append([]any{paths[0]}, paths[2:]...)
	legacy["transaction_output_count"] = 15
	legacy["content_output_count"] = 14
	assertSchemaRejects(
		t, store, kernelSchemaID, "#/$defs/TransactionPolicyV3", legacy,
	)

	for definition, wantSchema := range map[string]string{
		"AuthorityRegistryV3":        "tetra.v1.roadmap-authority-registry.v3",
		"AuthorityManifestV4":        "tetra.v1.authority-manifest.v4",
		"RenderTransactionJournalV3": "tetra.v1.roadmap-render-transaction.v3",
	} {
		row := definitions[definition].(map[string]any)
		properties := row["properties"].(map[string]any)
		if properties["schema"].(map[string]any)["const"] != wantSchema {
			t.Fatalf("%s schema identity is not %s", definition, wantSchema)
		}
	}
	journal := definitions["RenderTransactionJournalV3"].(map[string]any)
	journalEntries := journal["properties"].(map[string]any)["entries"].(map[string]any)
	if fmt.Sprint(journalEntries["minItems"]) != "16" ||
		fmt.Sprint(journalEntries["maxItems"]) != "16" {
		t.Fatalf("journal output bounds are not exactly 16: %#v", journalEntries)
	}
	invalidation := definitions["InvalidationGraphV3"].(map[string]any)
	required := stringSet(t, "InvalidationGraphV3/required", invalidation["required"])
	if _, exists := required["output_content_registry_sha256"]; !exists {
		t.Fatal("invalidation graph omits output-content authority digest")
	}
	if _, exists := required["proof_case_manifest_sha256"]; !exists {
		t.Fatal("invalidation graph omits proof-case authority digest")
	}
}

func TestRoadmapEvidenceArtifactContractKindClosesSchemaID(t *testing.T) {
	store := loadRoadmapSchemaStore(t)
	base := map[string]any{
		"locator":                     "reports/stabilization/example.json",
		"content_contract_kind":       "JSON",
		"schema_id":                   "tetra.v1.example.v1",
		"predicate_module_id":         "DECLARED_JSON_OUTPUT_V1",
		"predicate_parameters_sha256": digestHex('a'),
		"validator_command_id":        "validate-example",
	}
	assertSchemaAccepts(
		t, store, kernelSchemaID, "#/$defs/EvidenceArtifactContractV1", base,
	)
	bytesOutput := cloneJSONObject(t, base)
	bytesOutput["content_contract_kind"] = "BYTES"
	bytesOutput["schema_id"] = nil
	bytesOutput["predicate_module_id"] = "DECLARED_BYTES_OUTPUT_V1"
	assertSchemaAccepts(
		t, store, kernelSchemaID, "#/$defs/EvidenceArtifactContractV1", bytesOutput,
	)
	jsonWithoutSchema := cloneJSONObject(t, base)
	jsonWithoutSchema["schema_id"] = nil
	assertSchemaRejects(
		t, store, kernelSchemaID, "#/$defs/EvidenceArtifactContractV1", jsonWithoutSchema,
	)
	bytesWithSchema := cloneJSONObject(t, bytesOutput)
	bytesWithSchema["schema_id"] = "tetra.v1.forbidden.v1"
	assertSchemaRejects(
		t, store, kernelSchemaID, "#/$defs/EvidenceArtifactContractV1", bytesWithSchema,
	)
}

func TestRoadmapExecutionBootstrapTrustBundleFixtures(t *testing.T) {
	store := loadRoadmapSchemaStore(t)
	executable := validExecutableBinding()
	executableDigest := mustJCSDigest("tetra-executable-binding-v1\x00", executable)
	fixture := map[string]any{
		"schema":                            "tetra.v1.bootstrap-trust-bundle.v1",
		"target":                            "linux-x64",
		"git_object_format":                 "sha1",
		"workflow_execution_kernel_sha256":  digestHex('1'),
		"tool_capsule_tree_sha256":          digestHex('2'),
		"bootstrap_runner":                  executable,
		"bootstrap_validator":               executable,
		"proof_engine_a":                    executable,
		"proof_engine_b":                    executable,
		"staged_engine_a_implementation":    validEngineAImplementation(executableDigest),
		"staged_engine_b_implementation":    validEngineBImplementation(executableDigest),
		"staged_engine_independence_policy": engineIndependencePolicy(),
		"seal_verifier":                     executable,
		"schema_set_sha256":                 digestHex('3'),
		"dynamic_dependency_set_sha256":     digestHex('4'),
		"toolchain_provenance_sha256":       digestHex('5'),
		"producer_receipt_sha256":           digestHex('6'),
	}
	assertSchemaAccepts(t, store, trustSchemaID, "#", fixture)

	missing := cloneJSONObject(t, fixture)
	delete(missing, "proof_engine_b")
	assertSchemaRejects(t, store, trustSchemaID, "#", missing)

	extra := cloneJSONObject(t, fixture)
	extra["ambient_git"] = true
	assertSchemaRejects(t, store, trustSchemaID, "#", extra)
}

func TestRoadmapExecutionP44CapacityFixtures(t *testing.T) {
	store := loadRoadmapSchemaStore(t)
	profiles := []any{
		map[string]any{
			"profile_id":          "standard",
			"rss_bytes_u64":       "8589934592",
			"pids":                256,
			"per_process_nofile":  512,
			"fd_upper_bound_u64":  "131072",
			"workspace_bytes_u64": "17179869184",
			"wall_seconds":        3600,
		},
		map[string]any{
			"profile_id":          "campaign",
			"rss_bytes_u64":       "17179869184",
			"pids":                512,
			"per_process_nofile":  1024,
			"fd_upper_bound_u64":  "524288",
			"workspace_bytes_u64": "68719476736",
			"wall_seconds":        7200,
		},
		map[string]any{
			"profile_id":          "external-publication",
			"rss_bytes_u64":       "8589934592",
			"pids":                256,
			"per_process_nofile":  512,
			"fd_upper_bound_u64":  "131072",
			"workspace_bytes_u64": "17179869184",
			"wall_seconds":        3600,
		},
	}
	for _, profile := range profiles {
		assertSchemaAccepts(t, store, kernelSchemaID, "#/$defs/ResourceProfileV1", profile)
		if err := verifyFDUpperBound(profile.(map[string]any)); err != nil {
			t.Fatal(err)
		}
	}
	oldShape := cloneJSONObject(t, profiles[0].(map[string]any))
	oldShape["file_descriptors"] = 4096
	assertSchemaRejects(t, store, kernelSchemaID, "#/$defs/ResourceProfileV1", oldShape)

	lease := validCapacityLease()
	assertSchemaAccepts(t, store, receiptSchemaID, "#/$defs/CapacityLeaseV1", lease)
	fifth := cloneJSONObject(t, lease)
	fifth["selected_task_attempt_ids"] = []any{"a", "b", "c", "d", "e"}
	assertSchemaRejects(t, store, receiptSchemaID, "#/$defs/CapacityLeaseV1", fifth)
}

func TestRoadmapExecutionP45PublicationAttemptFixtures(t *testing.T) {
	store := loadRoadmapSchemaStore(t)
	intent := digestHex('1')
	nonce := digestHex('a')
	generation := digestHex('3')
	attemptID, preimageBytes := publicationAttemptID(t, "RC", intent, nonce, generation)
	if preimageBytes != 126 {
		t.Fatalf("attempt preimage bytes = %d, want 126", preimageBytes)
	}
	fixture := map[string]any{
		"schema":                     "tetra.v1.publication-attempt.v1",
		"publication_attempt_id":     attemptID,
		"channel":                    "RC",
		"channel_u8":                 0,
		"intent_sha256":              intent,
		"intent_nonce":               nonce,
		"execution_generation_id":    generation,
		"state":                      "PREPARED",
		"created_monotonic_ns_u64":   "1",
		"attempt_id_preimage_domain": "tetra-publication-attempt-v1\x00",
		"attempt_id_preimage_bytes":  126,
	}
	assertSchemaAccepts(t, store, receiptSchemaID, "#/$defs/PublicationAttemptV1", fixture)
	if err := verifyPublicationAttemptIdentity(fixture); err != nil {
		t.Fatal(err)
	}

	wrongChannel := cloneJSONObject(t, fixture)
	wrongChannel["channel_u8"] = 1
	if err := verifyPublicationAttemptIdentity(wrongChannel); err == nil {
		t.Fatal("RC attempt with FINAL channel byte was accepted")
	}
	wrongID := cloneJSONObject(t, fixture)
	wrongID["publication_attempt_id"] = digestHex('f')
	if err := verifyPublicationAttemptIdentity(wrongID); err == nil {
		t.Fatal("mismatched publication attempt ID was accepted")
	}
	uppercase := cloneJSONObject(t, fixture)
	uppercase["intent_nonce"] = strings.ToUpper(nonce)
	assertSchemaRejects(
		t,
		store,
		receiptSchemaID,
		"#/$defs/PublicationAttemptV1",
		uppercase,
	)
}

func TestRoadmapExecutionReceiptUnionNegatives(t *testing.T) {
	store := loadRoadmapSchemaStore(t)
	internal := map[string]any{
		"tag":                        0,
		"integration_generation_u64": "18446744073709551615",
	}
	external := map[string]any{
		"tag":            1,
		"receipt_id":     "github:receipt:1",
		"receipt_sha256": digestHex('a'),
	}
	assertSchemaAccepts(t, store, kernelSchemaID, "#/$defs/GenerationRefV1", internal)
	assertSchemaAccepts(t, store, kernelSchemaID, "#/$defs/GenerationRefV1", external)
	mixed := cloneJSONObject(t, internal)
	mixed["receipt_id"] = "mixed"
	mixed["receipt_sha256"] = digestHex('b')
	assertSchemaRejects(t, store, kernelSchemaID, "#/$defs/GenerationRefV1", mixed)

	legalNone := map[string]any{
		"schema":                                 "tetra.v1.legal-authorization-input.v2",
		"variant":                                "NONE",
		"authorized_legal_policy_receipt_sha256": digestHex('c'),
		"verified_decision":                      "NO_ADDITIONAL_SIGNATURE",
	}
	assertSchemaAccepts(
		t,
		store,
		receiptSchemaID,
		"#/$defs/LegalAuthorizationInputV2",
		legalNone,
	)
	missingPolicy := cloneJSONObject(t, legalNone)
	delete(missingPolicy, "authorized_legal_policy_receipt_sha256")
	assertSchemaRejects(
		t,
		store,
		receiptSchemaID,
		"#/$defs/LegalAuthorizationInputV2",
		missingPolicy,
	)

	context := validStagedValidationContext()
	assertSchemaAccepts(
		t,
		store,
		receiptSchemaID,
		"#/$defs/StagedValidationContextV2",
		context,
	)
	fakeSigned := cloneJSONObject(t, context)
	fakeSigned["signature"] = digestHex('d')
	assertSchemaRejects(
		t,
		store,
		receiptSchemaID,
		"#/$defs/StagedValidationContextV2",
		fakeSigned,
	)
}

func TestRoadmapExecutionHistoricalControlSealEvidenceSchemaClosure(t *testing.T) {
	paths := append([]string{}, roadmapExecutionSchemaPaths...)
	paths = append(paths, roadmapHistoricalControlSealSchemaPaths[1:]...)
	store := loadRoadmapSchemaStoreFromPaths(t, paths)
	contract := validControlSealCaptureContract(t, store)
	snapshot := validControlSealSnapshotReceipt()
	capture := validControlSealCaptureReceipt(snapshot)
	raw := validControlSealRawEvidenceReceipt(contract, snapshot, capture)
	verdict := validControlSealDomainVerdict(contract, snapshot, capture, raw)

	assertSchemaAccepts(t, store, captureContractSchemaID, "#", contract)
	assertSchemaAccepts(t, store, snapshotReceiptSchemaID, "#", snapshot)
	assertSchemaAccepts(t, store, captureReceiptSchemaID, "#", capture)
	assertSchemaAccepts(t, store, controlSealVerdictSchemaID, "#", verdict)
	assertSchemaAccepts(
		t,
		store,
		receiptSchemaID,
		"#/$defs/RawEvidenceCaptureReceiptV1",
		raw,
	)
	for name, value := range map[string]map[string]any{
		"snapshot": snapshot,
		"capture":  capture,
		"verdict":  verdict,
	} {
		value := value
		t.Run("current_union_rejects_historical_"+name, func(t *testing.T) {
			assertSchemaRejects(t, store, receiptSchemaID, "#", value)
		})
	}
	if err := verifyControlSealEvidenceChain(
		contract,
		snapshot,
		capture,
		raw,
		verdict,
	); err != nil {
		t.Fatalf("valid control-seal chain rejected: %v", err)
	}

	failVerdict := cloneJSONObject(t, verdict)
	failVerdict["verdict"] = "FAIL"
	failVerdict["failure_code"] = "CSE1009_NO_ALIAS"
	failVerdict["technical_promotion_eligible"] = false
	assertSchemaAccepts(t, store, controlSealVerdictSchemaID, "#", failVerdict)

	schemaMutations := []struct {
		name       string
		documentID string
		ref        string
		base       map[string]any
		mutate     func(map[string]any)
	}{
		{
			name:       "snapshot_missing_key",
			documentID: snapshotReceiptSchemaID,
			ref:        "#",
			base:       snapshot,
			mutate: func(value map[string]any) {
				delete(value, "control_seal_receipt_sha256")
			},
		},
		{
			name:       "snapshot_extra_key",
			documentID: snapshotReceiptSchemaID,
			ref:        "#",
			base:       snapshot,
			mutate: func(value map[string]any) {
				value["unexpected"] = true
			},
		},
		{
			name:       "snapshot_numeric_semantic_u64",
			documentID: snapshotReceiptSchemaID,
			ref:        "#",
			base:       snapshot,
			mutate: func(value map[string]any) {
				value["capture_deadline_ns_u64"] = 30000000000
			},
		},
		{
			name:       "snapshot_producer_pass",
			documentID: snapshotReceiptSchemaID,
			ref:        "#",
			base:       snapshot,
			mutate: func(value map[string]any) {
				value["status"] = "pass"
			},
		},
		{
			name:       "snapshot_promotion_true",
			documentID: snapshotReceiptSchemaID,
			ref:        "#",
			base:       snapshot,
			mutate: func(value map[string]any) {
				value["promotion_eligible"] = true
			},
		},
		{
			name:       "post_cont_fact_in_snapshot",
			documentID: snapshotReceiptSchemaID,
			ref:        "#",
			base:       snapshot,
			mutate: func(value map[string]any) {
				value["sigcont_sent"] = true
			},
		},
		{
			name:       "snapshot_mapping_order",
			documentID: snapshotReceiptSchemaID,
			ref:        "#",
			base:       snapshot,
			mutate: func(value map[string]any) {
				rows := value["mappings"].([]any)
				rows[0], rows[1] = rows[1], rows[0]
			},
		},
		{
			name:       "snapshot_read_attempt_count",
			documentID: snapshotReceiptSchemaID,
			ref:        "#",
			base:       snapshot,
			mutate: func(value map[string]any) {
				value["process_vm_readv_syscall_attempt_count"] = 23
			},
		},
		{
			name:       "contract_initial_stop_consumed",
			documentID: captureContractSchemaID,
			ref:        "#",
			base:       contract,
			mutate: func(value map[string]any) {
				protocol := value["capture_protocol"].(map[string]any)
				protocol["initial_stop_event_consumed"] = true
			},
		},
		{
			name:       "contract_initial_stop_missing_wnowait",
			documentID: captureContractSchemaID,
			ref:        "#",
			base:       contract,
			mutate: func(value map[string]any) {
				protocol := value["capture_protocol"].(map[string]any)
				protocol["initial_stop_waitid_flags"] = []any{"WSTOPPED"}
			},
		},
		{
			name:       "contract_stop_not_consumed_before_cont",
			documentID: captureContractSchemaID,
			ref:        "#",
			base:       contract,
			mutate: func(value map[string]any) {
				protocol := value["capture_protocol"].(map[string]any)
				protocol["stop_consume_before_cont"] = false
			},
		},
		{
			name:       "contract_worker_fd_substitution",
			documentID: captureContractSchemaID,
			ref:        "#",
			base:       contract,
			mutate: func(value map[string]any) {
				rows := value["capture_worker_fd_table"].([]any)
				rows[0].(map[string]any)["access"] = "O_RDWR"
			},
		},
		{
			name:       "contract_candidate_private_fd_substitution",
			documentID: captureContractSchemaID,
			ref:        "#",
			base:       contract,
			mutate: func(value map[string]any) {
				transition := value["candidate_fd_transition"].(map[string]any)
				transition["private_fd"] = 200
			},
		},
		{
			name:       "contract_worker_thread_substitution",
			documentID: captureContractSchemaID,
			ref:        "#",
			base:       contract,
			mutate: func(value map[string]any) {
				protocol := value["capture_protocol"].(map[string]any)
				protocol["capture_worker_kind"] = "THREAD"
			},
		},
		{
			name:       "contract_signal_domain_without_nul",
			documentID: captureContractSchemaID,
			ref:        "#",
			base:       contract,
			mutate: func(value map[string]any) {
				domains := value["observation_digest_domains"].(map[string]any)
				sender := domains["sigcont_sender"].(map[string]any)
				sender["domain"] = "tetra.control-seal.sigcont-sender.v1"
			},
		},
		{
			name:       "contract_raw_root_contains_y",
			documentID: captureContractSchemaID,
			ref:        "#",
			base:       contract,
			mutate: func(value map[string]any) {
				retention := value["raw_retention_policy"].(map[string]any)
				retention["raw_evidence_excludes"] = []any{"RAW_ROOT_DIGEST"}
			},
		},
		{
			name:       "contract_maps_only_alias_proof",
			documentID: captureContractSchemaID,
			ref:        "#",
			base:       contract,
			mutate: func(value map[string]any) {
				policy := value["no_writable_alias_policy"].(map[string]any)
				policy["required_inputs"] = []any{"TWO_IDENTICAL_LIVE_MAPS_SNAPSHOTS"}
			},
		},
		{
			name:       "contract_unsealed_result",
			documentID: captureContractSchemaID,
			ref:        "#",
			base:       contract,
			mutate: func(value map[string]any) {
				layout := value["snapshot_container_layout"].(map[string]any)
				layout["seal_set"] = "WRITE|GROW|SHRINK"
			},
		},
		{
			name:       "contract_container_size",
			documentID: captureContractSchemaID,
			ref:        "#",
			base:       contract,
			mutate: func(value map[string]any) {
				layout := value["snapshot_container_layout"].(map[string]any)
				layout["container_bytes"] = 3178495
			},
		},
		{
			name:       "capture_producer_pass",
			documentID: captureReceiptSchemaID,
			ref:        "#",
			base:       capture,
			mutate: func(value map[string]any) {
				value["status"] = "pass"
			},
		},
		{
			name:       "capture_worker_not_dead",
			documentID: captureReceiptSchemaID,
			ref:        "#",
			base:       capture,
			mutate: func(value map[string]any) {
				value["capture_worker_process_dead"] = false
			},
		},
		{
			name:       "capture_timer_expired",
			documentID: captureReceiptSchemaID,
			ref:        "#",
			base:       capture,
			mutate: func(value map[string]any) {
				value["timerfd_expirations"] = 1
			},
		},
		{
			name:       "verdict_missing_rtm",
			documentID: controlSealVerdictSchemaID,
			ref:        "#",
			base:       verdict,
			mutate: func(value map[string]any) {
				delete(value, "rtm_manifest_sha256")
			},
		},
		{
			name:       "verdict_pass_with_failure",
			documentID: controlSealVerdictSchemaID,
			ref:        "#",
			base:       verdict,
			mutate: func(value map[string]any) {
				value["failure_code"] = "CSE1009_NO_ALIAS"
			},
		},
		{
			name:       "verdict_numeric_semantic_u64",
			documentID: controlSealVerdictSchemaID,
			ref:        "#",
			base:       verdict,
			mutate: func(value map[string]any) {
				value["produced_monotonic_ns_u64"] = 106
			},
		},
		{
			name:       "verdict_status_alias",
			documentID: controlSealVerdictSchemaID,
			ref:        "#",
			base:       verdict,
			mutate: func(value map[string]any) {
				value["status"] = "pass"
			},
		},
	}
	for _, test := range schemaMutations {
		test := test
		t.Run(test.name, func(t *testing.T) {
			mutated := cloneJSONObject(t, test.base)
			test.mutate(mutated)
			assertSchemaRejects(t, store, test.documentID, test.ref, mutated)
		})
	}

	semanticMutations := []struct {
		name   string
		mutate func(map[string]any, map[string]any)
	}{
		{
			name: "raw_receipt_order",
			mutate: func(value, _ map[string]any) {
				rows := value["declared_output_receipts"].([]any)
				rows[0], rows[1] = rows[1], rows[0]
			},
		},
		{
			name: "raw_receipt_root_cycle",
			mutate: func(value, _ map[string]any) {
				rows := value["declared_output_receipts"].([]any)
				rows[0] = value["raw_evidence_root_sha256"]
			},
		},
		{
			name: "raw_receipt_self_cycle",
			mutate: func(value, domain map[string]any) {
				rows := value["declared_output_receipts"].([]any)
				rows[0] = domain["raw_evidence_capture_receipt_sha256"]
			},
		},
		{
			name: "capture_manifest_not_snapshot_container",
			mutate: func(_ map[string]any, domain map[string]any) {
				domain["control_seal_capture_receipt_sha256"] = digestIndex(900)
			},
		},
	}
	for _, test := range semanticMutations {
		test := test
		t.Run(test.name, func(t *testing.T) {
			mutatedRaw := cloneJSONObject(t, raw)
			mutatedVerdict := cloneJSONObject(t, verdict)
			test.mutate(mutatedRaw, mutatedVerdict)
			if err := verifyControlSealEvidenceChain(
				contract,
				snapshot,
				capture,
				mutatedRaw,
				mutatedVerdict,
			); err == nil {
				t.Fatal("invalid control-seal semantic chain was accepted")
			}
		})
	}
	t.Run("plan_serialized_relation", func(t *testing.T) {
		mutatedSnapshot := cloneJSONObject(t, snapshot)
		mutatedSnapshot["plan_entry_count"] = 3
		mutatedSnapshot["plan_serialized_bytes"] = 320
		assertSchemaAccepts(
			t,
			store,
			snapshotReceiptSchemaID,
			"#",
			mutatedSnapshot,
		)
		mutatedCapture := validControlSealCaptureReceipt(mutatedSnapshot)
		mutatedRaw := validControlSealRawEvidenceReceipt(
			contract,
			mutatedSnapshot,
			mutatedCapture,
		)
		mutatedVerdict := validControlSealDomainVerdict(
			contract,
			mutatedSnapshot,
			mutatedCapture,
			mutatedRaw,
		)
		if err := verifyControlSealEvidenceChain(
			contract,
			mutatedSnapshot,
			mutatedCapture,
			mutatedRaw,
			mutatedVerdict,
		); err == nil {
			t.Fatal("PlanV5 serialized-byte mismatch was accepted")
		}
	})
}

func validControlSealCaptureContract(
	t *testing.T,
	store *roadmapSchemaStore,
) map[string]any {
	t.Helper()
	document := store.byID[captureContractSchemaID]
	properties := document["properties"].(map[string]any)
	result := make(map[string]any, len(properties))
	digestOrdinal := 1
	for name, raw := range properties {
		property := raw.(map[string]any)
		if constant, ok := property["const"]; ok {
			result[name] = normalizeJSON(t, constant)
			continue
		}
		if name == "head_commit" {
			result[name] = strings.Repeat("a", 40)
			continue
		}
		result[name] = digestIndex(digestOrdinal)
		digestOrdinal++
	}
	return result
}

func validControlSealSnapshotReceipt() map[string]any {
	controlDigest := digestIndex(110)
	evidenceDigest := digestIndex(111)
	planDigest := digestIndex(112)
	return map[string]any{
		"schema":                                   "tetra.v1.control-seal-snapshot-receipt.v1",
		"status":                                   "snapshotted",
		"attempt_binding_sha256":                   digestIndex(1),
		"execution_generation_id":                  digestIndex(2),
		"controller_launch_receipt_sha256":         digestIndex(3),
		"candidate_executable_sha256":              digestIndex(4),
		"head_commit":                              strings.Repeat("a", 40),
		"dirty":                                    false,
		"controller_executable_binding_sha256":     digestIndex(5),
		"capture_worker_executable_binding_sha256": digestIndex(6),
		"capture_worker_identity_sha256":           digestIndex(7),
		"capture_worker_start_sha256":              digestIndex(8),
		"capture_profile_sha256":                   digestIndex(9),
		"calibration_sha256":                       digestIndex(10),
		"rtm_manifest_sha256":                      digestIndex(11),
		"rtm_link_evidence_sha256":                 digestIndex(12),
		"object_contract_registry_schema_sha256":   digestIndex(13),
		"child_identity_sha256":                    digestIndex(14),
		"sink_identity_sha256":                     digestIndex(15),
		"stop_observation_sha256":                  digestIndex(16),
		"control_seal_receipt_sha256":              digestIndex(17),
		"evidence_stop_syscall_offset_u64":         "4096",
		"stop_signal":                              19,
		"waitid_code":                              "CLD_STOPPED",
		"pdeathsig":                                9,
		"parent_race_rechecked":                    true,
		"worker_ptracer_authorized":                true,
		"task_count":                               1,
		"controller_memfd_access":                  "O_RDONLY",
		"child_memfd_access":                       "O_RDWR",
		"capture_worker_kind":                      "PROCESS",
		"capture_worker_count":                     1,
		"capture_deadline_ns_u64":                  "30000000000",
		"stop_observed_monotonic_ns_u64":           "100",
		"capture_started_monotonic_ns_u64":         "101",
		"capture_finished_monotonic_ns_u64":        "102",
		"first_maps_snapshot_sha256":               digestIndex(100),
		"second_maps_snapshot_sha256":              digestIndex(100),
		"mappings": []any{
			controlSealMapping("CONTROL", 1, "448", "4096", "3648", controlDigest),
			controlSealMapping("EVIDENCE", 2, "1344", "4096", "2752", evidenceDigest),
			controlSealMapping("PLAN", 3, "525376", "528384", "3008", planDigest),
		},
		"process_vm_readv_passes":                2,
		"process_vm_readv_successful_read_count": 22,
		"process_vm_readv_syscall_attempt_count": 22,
		"process_vm_readv_bytes_u64":             "1073152",
		"control_page_pass1_sha256":              controlDigest,
		"control_page_pass2_sha256":              controlDigest,
		"evidence_page_pass1_sha256":             evidenceDigest,
		"evidence_page_pass2_sha256":             evidenceDigest,
		"plan_page_pass1_sha256":                 planDigest,
		"plan_page_pass2_sha256":                 planDigest,
		"plan_logical_sha256":                    digestIndex(113),
		"plan_entry_count":                       2,
		"plan_serialized_bytes":                  320,
		"plan_tail_zero":                         true,
		"no_writable_alias_composite_sha256":     digestIndex(114),
		"snapshot_object_manifest_sha256":        digestIndex(115),
		"promotion_eligible":                     false,
	}
}

func controlSealMapping(
	kind string,
	ordinal int,
	logical string,
	extent string,
	tail string,
	digest string,
) map[string]any {
	return map[string]any{
		"kind":                    kind,
		"elf_load_ordinal":        ordinal,
		"link_vaddr":              fmt.Sprintf("0x%016x", ordinal*0x1000),
		"runtime_base":            fmt.Sprintf("0x%016x", (ordinal+16)*0x1000),
		"logical_bytes_u64":       logical,
		"page_extent_bytes_u64":   extent,
		"permissions":             "r--p",
		"private":                 true,
		"tail_bytes_u64":          tail,
		"tail_zero":               true,
		"derived_without_receipt": true,
		"content_sha256":          digest,
	}
}

func validControlSealCaptureReceipt(snapshot map[string]any) map[string]any {
	return map[string]any{
		"schema":                                 "tetra.v1.control-seal-capture-receipt.v1",
		"status":                                 "captured",
		"attempt_binding_sha256":                 snapshot["attempt_binding_sha256"],
		"execution_generation_id":                snapshot["execution_generation_id"],
		"controller_launch_receipt_sha256":       snapshot["controller_launch_receipt_sha256"],
		"control_seal_snapshot_receipt_sha256":   mustRawJCSDigest(snapshot),
		"candidate_exit_receipt_sha256":          digestIndex(120),
		"raw_object_manifest_sha256":             snapshot["snapshot_object_manifest_sha256"],
		"capture_worker_exit_observation_sha256": digestIndex(121),
		"capture_worker_exit_code":               0,
		"capture_worker_exit_signal":             0,
		"capture_worker_process_dead":            true,
		"timerfd_deadline_enforced":              true,
		"timerfd_expirations":                    0,
		"continued_monotonic_ns_u64":             "103",
		"exited_monotonic_ns_u64":                "104",
		"sigcont_sender_identity_sha256":         digestIndex(122),
		"sigcont_observation_sha256":             digestIndex(123),
		"sigcont_sent":                           true,
		"exit_code":                              0,
		"exit_signal":                            0,
		"process_tree_dead":                      true,
		"promotion_eligible":                     false,
	}
}

func validControlSealRawEvidenceReceipt(
	contract map[string]any,
	snapshot map[string]any,
	capture map[string]any,
) map[string]any {
	return map[string]any{
		"schema":                          "tetra.v1.raw-evidence-capture-receipt.v1",
		"attempt_binding_sha256":          snapshot["attempt_binding_sha256"],
		"candidate_exit_receipt_sha256":   capture["candidate_exit_receipt_sha256"],
		"capture_producer_binding_sha256": mustRawJCSDigest(contract),
		"declared_output_receipts": []any{
			snapshot["control_seal_receipt_sha256"],
			mustRawJCSDigest(snapshot),
			mustRawJCSDigest(capture),
		},
		"raw_object_count":          13,
		"raw_bytes_u64":             "3178496",
		"raw_evidence_root_sha256":  digestIndex(130),
		"domain_verdict_emitted":    false,
		"captured_monotonic_ns_u64": "105",
	}
}

func validControlSealDomainVerdict(
	contract map[string]any,
	snapshot map[string]any,
	capture map[string]any,
	raw map[string]any,
) map[string]any {
	return map[string]any{
		"schema":                                 "tetra.v1.control-seal-domain-verdict.v1",
		"attempt_binding_sha256":                 snapshot["attempt_binding_sha256"],
		"execution_generation_id":                snapshot["execution_generation_id"],
		"validator_executable_binding_sha256":    digestIndex(140),
		"control_seal_capture_contract_sha256":   mustRawJCSDigest(contract),
		"control_seal_capture_receipt_sha256":    mustRawJCSDigest(capture),
		"raw_evidence_capture_receipt_sha256":    mustRawJCSDigest(raw),
		"raw_evidence_root_sha256":               raw["raw_evidence_root_sha256"],
		"raw_runtime_receipt_sha256":             snapshot["control_seal_receipt_sha256"],
		"control_seal_snapshot_receipt_sha256":   mustRawJCSDigest(snapshot),
		"candidate_exit_receipt_sha256":          capture["candidate_exit_receipt_sha256"],
		"rtm_manifest_sha256":                    snapshot["rtm_manifest_sha256"],
		"rtm_link_evidence_sha256":               snapshot["rtm_link_evidence_sha256"],
		"object_contract_registry_schema_sha256": snapshot["object_contract_registry_schema_sha256"],
		"closed_callsite_proof_sha256":           digestIndex(141),
		"seccomp_profile_sha256":                 digestIndex(142),
		"capture_profile_sha256":                 snapshot["capture_profile_sha256"],
		"calibration_sha256":                     snapshot["calibration_sha256"],
		"candidate_executable_sha256":            snapshot["candidate_executable_sha256"],
		"head_commit":                            snapshot["head_commit"],
		"dirty":                                  false,
		"control_seal_receipt_abi":               1,
		"control_seal_receipt_bytes":             160,
		"terminal_control_hex":                   "0x000000000001000c",
		"control_page_extent_bytes":              4096,
		"evidence_page_extent_bytes":             4096,
		"plan_logical_bytes":                     525376,
		"plan_entry_count":                       snapshot["plan_entry_count"],
		"plan_serialized_bytes":                  snapshot["plan_serialized_bytes"],
		"plan_tail_zero":                         true,
		"process_vm_readv_passes":                2,
		"process_vm_readv_successful_read_count": 22,
		"process_vm_readv_syscall_attempt_count": 22,
		"process_vm_readv_bytes_u64":             "1073152",
		"no_writable_alias_composite_sha256":     snapshot["no_writable_alias_composite_sha256"],
		"claim_vector_sha256":                    digestIndex(143),
		"verdict":                                "PASS",
		"failure_code":                           "NONE",
		"technical_promotion_eligible":           true,
		"external_publication_authorized":        false,
		"produced_monotonic_ns_u64":              "106",
	}
}

func verifyControlSealEvidenceChain(
	contract map[string]any,
	snapshot map[string]any,
	capture map[string]any,
	raw map[string]any,
	verdict map[string]any,
) error {
	if capture["attempt_binding_sha256"] != snapshot["attempt_binding_sha256"] ||
		capture["execution_generation_id"] != snapshot["execution_generation_id"] ||
		capture["controller_launch_receipt_sha256"] !=
			snapshot["controller_launch_receipt_sha256"] {
		return fmt.Errorf("capture does not bind the snapshot launch generation")
	}
	snapshotDigest := mustRawJCSDigest(snapshot)
	captureDigest := mustRawJCSDigest(capture)
	rawDigest := mustRawJCSDigest(raw)
	contractDigest := mustRawJCSDigest(contract)
	if capture["control_seal_snapshot_receipt_sha256"] != snapshotDigest ||
		capture["raw_object_manifest_sha256"] !=
			snapshot["snapshot_object_manifest_sha256"] {
		return fmt.Errorf("capture does not consume S and its fd-197 container")
	}
	wantOutputs := []any{
		snapshot["control_seal_receipt_sha256"],
		snapshotDigest,
		captureDigest,
	}
	if !reflect.DeepEqual(raw["declared_output_receipts"], wantOutputs) {
		return fmt.Errorf("raw evidence output order is not exact [M,S,X]")
	}
	for _, digest := range raw["declared_output_receipts"].([]any) {
		if digest == raw["raw_evidence_root_sha256"] || digest == rawDigest {
			return fmt.Errorf("raw evidence contains its root or own digest")
		}
	}
	if raw["capture_producer_binding_sha256"] != contractDigest ||
		raw["candidate_exit_receipt_sha256"] !=
			capture["candidate_exit_receipt_sha256"] {
		return fmt.Errorf("raw evidence ancestry mismatch")
	}
	bindings := map[string]any{
		"control_seal_capture_contract_sha256": contractDigest,
		"control_seal_capture_receipt_sha256":  captureDigest,
		"raw_evidence_capture_receipt_sha256":  rawDigest,
		"raw_evidence_root_sha256":             raw["raw_evidence_root_sha256"],
		"raw_runtime_receipt_sha256":           snapshot["control_seal_receipt_sha256"],
		"control_seal_snapshot_receipt_sha256": snapshotDigest,
		"candidate_exit_receipt_sha256":        capture["candidate_exit_receipt_sha256"],
		"rtm_manifest_sha256":                  snapshot["rtm_manifest_sha256"],
		"rtm_link_evidence_sha256":             snapshot["rtm_link_evidence_sha256"],
		"capture_profile_sha256":               snapshot["capture_profile_sha256"],
		"calibration_sha256":                   snapshot["calibration_sha256"],
	}
	for field, want := range bindings {
		if verdict[field] != want {
			return fmt.Errorf("domain verdict binding %s mismatch", field)
		}
	}
	if snapshot["first_maps_snapshot_sha256"] !=
		snapshot["second_maps_snapshot_sha256"] {
		return fmt.Errorf("maps snapshots differ")
	}
	entryCount, err := integerAsUint64(snapshot["plan_entry_count"])
	if err != nil {
		return fmt.Errorf("plan entry count: %w", err)
	}
	serializedBytes, err := integerAsUint64(snapshot["plan_serialized_bytes"])
	if err != nil || serializedBytes != 64+entryCount*128 ||
		serializedBytes > 525376 {
		return fmt.Errorf("PlanV5 serialized-byte relation mismatch")
	}
	if verdict["plan_entry_count"] != snapshot["plan_entry_count"] ||
		verdict["plan_serialized_bytes"] != snapshot["plan_serialized_bytes"] {
		return fmt.Errorf("domain verdict PlanV5 size binding mismatch")
	}
	rows := snapshot["mappings"].([]any)
	passFields := [][3]string{
		{"CONTROL", "control_page_pass1_sha256", "control_page_pass2_sha256"},
		{"EVIDENCE", "evidence_page_pass1_sha256", "evidence_page_pass2_sha256"},
		{"PLAN", "plan_page_pass1_sha256", "plan_page_pass2_sha256"},
	}
	for index, fields := range passFields {
		row := rows[index].(map[string]any)
		if row["kind"] != fields[0] ||
			snapshot[fields[1]] != snapshot[fields[2]] ||
			row["content_sha256"] != snapshot[fields[1]] {
			return fmt.Errorf("mapping or extent digest mismatch at %s", fields[0])
		}
	}
	if err := verifyMonotonicOrder([]any{
		snapshot["stop_observed_monotonic_ns_u64"],
		snapshot["capture_started_monotonic_ns_u64"],
		snapshot["capture_finished_monotonic_ns_u64"],
		capture["continued_monotonic_ns_u64"],
		capture["exited_monotonic_ns_u64"],
		raw["captured_monotonic_ns_u64"],
		verdict["produced_monotonic_ns_u64"],
	}); err != nil {
		return err
	}
	if verdict["verdict"] == "PASS" &&
		(verdict["technical_promotion_eligible"] != true ||
			verdict["failure_code"] != "NONE" ||
			snapshot["dirty"] != false ||
			raw["domain_verdict_emitted"] != false) {
		return fmt.Errorf("producer or dirty evidence authorized PASS")
	}
	return nil
}

func TestRoadmapExecutionStaticInvalidationGenerationV3(t *testing.T) {
	store := loadRoadmapSchemaStore(t)
	internal := map[string]any{
		"tag":                        0,
		"integration_generation_u64": "1",
	}
	external := map[string]any{
		"tag":            1,
		"receipt_id":     "github:receipt:1",
		"receipt_sha256": digestHex('a'),
	}
	static := staticGenerationRef(staticInputInventoryVector)

	for _, runtime := range []map[string]any{internal, external} {
		assertSchemaAccepts(t, store, kernelSchemaID, "#/$defs/GenerationRefV1", runtime)
		assertSchemaAccepts(t, store, kernelSchemaID, "#/$defs/GenerationRefV2", runtime)
		assertSchemaRejects(
			t,
			store,
			kernelSchemaID,
			"#/$defs/StaticPlanGenerationRefV1",
			runtime,
		)
	}
	assertSchemaRejects(t, store, kernelSchemaID, "#/$defs/GenerationRefV1", static)
	assertSchemaAccepts(t, store, kernelSchemaID, "#/$defs/GenerationRefV2", static)
	assertSchemaAccepts(
		t,
		store,
		kernelSchemaID,
		"#/$defs/StaticPlanGenerationRefV1",
		static,
	)

	staticInput := validStaticInvalidationInput(staticInputInventoryVector)
	assertSchemaAccepts(
		t,
		store,
		kernelSchemaID,
		"#/$defs/StaticInvalidationInputV3",
		staticInput,
	)
	runtimeInput := cloneJSONObject(t, staticInput)
	runtimeInput["generation_ref"] = internal
	assertSchemaAccepts(
		t,
		store,
		kernelSchemaID,
		"#/$defs/InvalidationInputV2",
		runtimeInput,
	)
	assertSchemaRejects(
		t,
		store,
		kernelSchemaID,
		"#/$defs/StaticInvalidationInputV3",
		runtimeInput,
	)
	assertSchemaRejects(
		t,
		store,
		kernelSchemaID,
		"#/$defs/InvalidationInputV2",
		staticInput,
	)

	expectation := validStaticInvalidationExpectation(staticInputInventoryVector)
	graphV3 := validStaticInvalidationGraphV3(expectation)
	assertSchemaAccepts(t, store, kernelSchemaID, "#/$defs/InvalidationGraphV3", graphV3)
	assertSchemaRejects(t, store, kernelSchemaID, "#/$defs/InvalidationGraphV2", graphV3)
	if err := verifyStaticInvalidationGraphV3(graphV3, expectation); err != nil {
		t.Fatal(err)
	}

	graphV2 := validRuntimeInvalidationGraphV2()
	assertSchemaAccepts(t, store, kernelSchemaID, "#/$defs/InvalidationGraphV2", graphV2)
	assertSchemaRejects(t, store, kernelSchemaID, "#/$defs/InvalidationGraphV3", graphV2)

	kernel := store.byID[kernelSchemaID]
	properties := kernel["properties"].(map[string]any)
	current := properties["invalidation_graph"].(map[string]any)
	if current["$ref"] != "#/$defs/InvalidationGraphV3" {
		t.Fatalf("current invalidation graph ref = %v, want V3", current["$ref"])
	}
}

func TestRoadmapExecutionStaticDeclarationRefV1Negatives(t *testing.T) {
	store := loadRoadmapSchemaStore(t)
	valid := staticDeclarationRef(7, "TASK", "V1-001")
	assertSchemaAccepts(
		t,
		store,
		kernelSchemaID,
		"#/$defs/StaticDeclarationRefV1",
		valid,
	)
	for _, pair := range []struct {
		index int
		kind  string
	}{
		{1, "AUTHORITY_ENTRY"},
		{2, "OUTPUT_CONTENT"},
		{3, "PROOF_CONTRACT"},
		{6, "EXTERNAL_CAPABILITY"},
		{7, "TASK"},
		{9, "TASK_INPUT"},
		{9, "TASK_OUTPUT"},
		{10, "EVIDENCE_CONTRACT"},
		{12, "OLD_TASK_COVERAGE"},
		{12, "NEW_TASK_COVERAGE"},
		{12, "CROSS_PHASE_REFERENCE"},
	} {
		assertSchemaAccepts(
			t,
			store,
			kernelSchemaID,
			"#/$defs/StaticDeclarationRefV1",
			staticDeclarationRef(pair.index, pair.kind, "row-1"),
		)
	}

	for name, mutate := range map[string]func(map[string]any){
		"missing index": func(value map[string]any) {
			delete(value, "source_output_index")
		},
		"missing kind": func(value map[string]any) {
			delete(value, "row_kind")
		},
		"missing id": func(value map[string]any) {
			delete(value, "row_id")
		},
		"extra field": func(value map[string]any) {
			value["json_pointer"] = "/tasks/0"
		},
		"invalid index": func(value map[string]any) {
			value["source_output_index"] = 3
		},
		"bool index": func(value map[string]any) {
			value["source_output_index"] = true
		},
		"invalid kind": func(value map[string]any) {
			value["row_kind"] = "FUTURE_RESULT"
		},
		"cross output kind": func(value map[string]any) {
			value["row_kind"] = "PROOF_CONTRACT"
		},
		"empty id": func(value map[string]any) {
			value["row_id"] = ""
		},
		"noncanonical id": func(value map[string]any) {
			value["row_id"] = "V1 001"
		},
	} {
		t.Run(name, func(t *testing.T) {
			mutated := cloneJSONObject(t, valid)
			mutate(mutated)
			assertSchemaRejects(
				t,
				store,
				kernelSchemaID,
				"#/$defs/StaticDeclarationRefV1",
				mutated,
			)
		})
	}

	duplicate := []byte(
		`{"source_output_index":5,"row_kind":"TASK",` +
			`"row_id":"V1-001","row_id":"V1-002"}`,
	)
	if err := rejectDuplicateJSONKeys(duplicate); err == nil {
		t.Fatal("duplicate static declaration field was accepted")
	}

	expectation := validStaticInvalidationExpectation(staticInputInventoryVector)
	validNode := validStaticInvalidationGraphV3(expectation)["nodes"].([]any)[0]
	missingReference := cloneJSONObject(t, validNode.(map[string]any))
	delete(missingReference, "declaration_ref")
	assertSchemaRejects(
		t,
		store,
		kernelSchemaID,
		"#/$defs/StaticFlowNodeV2",
		missingReference,
	)
	extraReference := cloneJSONObject(t, validNode.(map[string]any))
	extraReference["declaration_ref"].(map[string]any)["source_path"] =
		"docs/contracts/release/v1-roadmap-task-graph.v1.json"
	assertSchemaRejects(
		t,
		store,
		kernelSchemaID,
		"#/$defs/StaticFlowNodeV2",
		extraReference,
	)
	zeroContent := cloneJSONObject(t, validNode.(map[string]any))
	zeroContent["content_sha256"] = strings.Repeat("0", 64)
	assertSchemaRejects(
		t,
		store,
		kernelSchemaID,
		"#/$defs/StaticFlowNodeV2",
		zeroContent,
	)
}

func TestRoadmapExecutionStaticGenerationRefNegatives(t *testing.T) {
	store := loadRoadmapSchemaStore(t)
	valid := staticGenerationRef(staticInputInventoryVector)
	for name, mutate := range map[string]func(map[string]any){
		"runtime internal tag": func(value map[string]any) {
			value["tag"] = 0
		},
		"runtime external tag": func(value map[string]any) {
			value["tag"] = 1
		},
		"bool tag": func(value map[string]any) {
			value["tag"] = true
		},
		"float tag": func(value map[string]any) {
			value["tag"] = 2.5
		},
		"missing tag": func(value map[string]any) {
			delete(value, "tag")
		},
		"missing digest": func(value map[string]any) {
			delete(value, "renderer_input_inventory_sha256")
		},
		"runtime field": func(value map[string]any) {
			value["integration_generation_u64"] = "1"
		},
		"uppercase digest": func(value map[string]any) {
			value["renderer_input_inventory_sha256"] =
				strings.ToUpper(staticInputInventoryVector)
		},
		"short digest": func(value map[string]any) {
			value["renderer_input_inventory_sha256"] = "11"
		},
		"all zero digest": func(value map[string]any) {
			value["renderer_input_inventory_sha256"] = strings.Repeat("0", 64)
		},
	} {
		t.Run(name, func(t *testing.T) {
			mutated := cloneJSONObject(t, valid)
			mutate(mutated)
			assertSchemaRejects(
				t,
				store,
				kernelSchemaID,
				"#/$defs/StaticPlanGenerationRefV1",
				mutated,
			)
		})
	}

	duplicate := []byte(
		`{"tag":2,"tag":2,"renderer_input_inventory_sha256":"` +
			staticInputInventoryVector + `"}`,
	)
	if err := rejectDuplicateJSONKeys(duplicate); err == nil {
		t.Fatal("duplicate static generation tag was accepted")
	}
}

func TestRoadmapExecutionStaticNodeKindMapping(t *testing.T) {
	store := loadRoadmapSchemaStore(t)
	for _, fixture := range []struct {
		nodeKind int
		index    int
		rowKind  string
	}{
		{0, 1, "AUTHORITY_ENTRY"},
		{0, 2, "OUTPUT_CONTENT"},
		{0, 3, "PROOF_CONTRACT"},
		{0, 6, "EXTERNAL_CAPABILITY"},
		{0, 9, "TASK_INPUT"},
		{0, 12, "OLD_TASK_COVERAGE"},
		{0, 12, "NEW_TASK_COVERAGE"},
		{0, 12, "CROSS_PHASE_REFERENCE"},
		{1, 7, "TASK"},
		{2, 9, "TASK_OUTPUT"},
		{3, 10, "EVIDENCE_CONTRACT"},
		{4, 10, "EVIDENCE_CONTRACT"},
		{5, 10, "EVIDENCE_CONTRACT"},
		{6, 1, "AUTHORITY_ENTRY"},
		{7, 6, "EXTERNAL_CAPABILITY"},
		{8, 1, "AUTHORITY_ENTRY"},
		{9, 10, "EVIDENCE_CONTRACT"},
		{10, 10, "EVIDENCE_CONTRACT"},
	} {
		node := map[string]any{
			"node_key":       fmt.Sprintf("node-%d-%s", fixture.nodeKind, fixture.rowKind),
			"node_kind":      fixture.nodeKind,
			"generation_ref": staticGenerationRef(staticInputInventoryVector),
			"declaration_ref": staticDeclarationRef(
				fixture.index,
				fixture.rowKind,
				"row-1",
			),
			"content_sha256": digestHex('1'),
		}
		assertSchemaAccepts(t, store, kernelSchemaID, "#/$defs/StaticFlowNodeV2", node)
	}

	invalid := map[string]any{
		"node_key":       "wrong-node-kind",
		"node_kind":      1,
		"generation_ref": staticGenerationRef(staticInputInventoryVector),
		"declaration_ref": staticDeclarationRef(
			9,
			"TASK_OUTPUT",
			"V1-001.result",
		),
		"content_sha256": digestHex('1'),
	}
	assertSchemaRejects(t, store, kernelSchemaID, "#/$defs/StaticFlowNodeV2", invalid)
}

func TestRoadmapExecutionStaticInvalidationSemanticNegatives(t *testing.T) {
	store := loadRoadmapSchemaStore(t)
	expectation := validStaticInvalidationExpectation(staticInputInventoryVector)
	valid := validStaticInvalidationGraphV3(expectation)

	for _, field := range []string{
		"plan_authority_sha256",
		"task_io_sha256",
		"output_content_registry_sha256",
		"proof_registry_sha256",
		"proof_case_manifest_sha256",
		"adjacency_merkle_root_sha256",
	} {
		t.Run("wrong "+field, func(t *testing.T) {
			mutated := cloneJSONObject(t, valid)
			mutated[field] = digestHex('9')
			if err := verifyStaticInvalidationGraphV3(mutated, expectation); err == nil {
				t.Fatal("wrong graph binding was accepted")
			}
		})
		t.Run("zero "+field, func(t *testing.T) {
			mutated := cloneJSONObject(t, valid)
			mutated[field] = strings.Repeat("0", 64)
			assertSchemaRejects(
				t,
				store,
				kernelSchemaID,
				"#/$defs/InvalidationGraphV3",
				mutated,
			)
		})
	}

	stageRows := validStageFileRows()
	stagedInventory := mustInventoryDigest(
		"tetra-staged-output-inventory-v2\x00",
		filterStageFileRows(stageRows, "STAGED"),
	)
	fullInventory := mustInventoryDigest(
		"tetra-validation-root-inventory-v2\x00",
		stageRows,
	)
	for name, otherDigest := range map[string]string{
		"staged inventory": stagedInventory,
		"full inventory":   fullInventory,
		"plan authority":   expectation.planAuthoritySHA256,
		"output 3":         digestHex('6'),
		"pointer":          digestHex('7'),
	} {
		t.Run("generation bound to "+name, func(t *testing.T) {
			mutated := cloneJSONObject(t, valid)
			setStaticGraphInventoryDigest(mutated, otherDigest)
			assertSchemaAccepts(
				t,
				store,
				kernelSchemaID,
				"#/$defs/InvalidationGraphV3",
				mutated,
			)
			if err := verifyStaticInvalidationGraphV3(mutated, expectation); err == nil {
				t.Fatal("non-INPUT generation binding was accepted")
			}
		})
	}

	wrongNodeInventory := cloneJSONObject(t, valid)
	second := wrongNodeInventory["nodes"].([]any)[1].(map[string]any)
	second["generation_ref"].(map[string]any)["renderer_input_inventory_sha256"] =
		digestHex('8')
	if err := verifyStaticInvalidationGraphV3(
		wrongNodeInventory,
		expectation,
	); err == nil {
		t.Fatal("one node bound to another inventory was accepted")
	}

	futureResult := cloneJSONObject(t, valid)
	futureResult["nodes"].([]any)[0].(map[string]any)["content_sha256"] =
		digestHex('f')
	if err := verifyStaticInvalidationGraphV3(futureResult, expectation); err == nil {
		t.Fatal("future materialized result digest was accepted")
	}

	wrongDeclaration := cloneJSONObject(t, valid)
	declaration := wrongDeclaration["nodes"].([]any)[0].(map[string]any)
	declaration["declaration_ref"].(map[string]any)["row_id"] = "V1-002"
	assertSchemaAccepts(
		t,
		store,
		kernelSchemaID,
		"#/$defs/InvalidationGraphV3",
		wrongDeclaration,
	)
	if err := verifyStaticInvalidationGraphV3(wrongDeclaration, expectation); err == nil {
		t.Fatal("content digest retained across declaration substitution")
	}

	wrongNodeKind := cloneJSONObject(t, valid)
	wrongNodeKind["nodes"].([]any)[0].(map[string]any)["node_kind"] = 2
	assertSchemaRejects(
		t,
		store,
		kernelSchemaID,
		"#/$defs/InvalidationGraphV3",
		wrongNodeKind,
	)

	closureExpectation := validStaticInvalidationExpectation(staticInputInventoryVector)
	closureDeclaration := staticDeclarationFixture{
		reference: staticDeclarationRef(9, "TASK_OUTPUT", "V1-002.result"),
		row: map[string]any{
			"task_id":     "V1-002",
			"output_id":   "result",
			"digest_rule": "SHA256_BYTES",
		},
	}
	closureExpectation.declarations["task-result-2"] = closureDeclaration
	closureGraph := validStaticInvalidationGraphV3(closureExpectation)
	closureDigest, err := staticDeclarationDigest(
		2,
		closureDeclaration.reference,
		closureDeclaration.row,
	)
	if err != nil {
		t.Fatal(err)
	}
	closureGraph["nodes"] = append(
		closureGraph["nodes"].([]any),
		map[string]any{
			"node_key":        "task-result-2",
			"node_kind":       2,
			"generation_ref":  staticGenerationRef(staticInputInventoryVector),
			"declaration_ref": closureDeclaration.reference,
			"content_sha256":  closureDigest,
		},
	)
	closureGraph["topological_order"] = []any{
		"task-plan",
		"task-result",
		"task-result-2",
	}
	closureGraph["direct_edges"] = []any{
		map[string]any{
			"source_key": "task-plan",
			"edge_kind":  0,
			"target_key": "task-result",
		},
		map[string]any{
			"source_key": "task-result",
			"edge_kind":  0,
			"target_key": "task-result-2",
		},
		map[string]any{
			"source_key": "task-plan",
			"edge_kind":  0,
			"target_key": "task-result-2",
		},
	}
	assertSchemaAccepts(
		t,
		store,
		kernelSchemaID,
		"#/$defs/InvalidationGraphV3",
		closureGraph,
	)
	if err := verifyStaticInvalidationGraphV3(
		closureGraph,
		closureExpectation,
	); err == nil {
		t.Fatal("transitive closure edge was accepted as direct")
	}

	mutatedExpectation := validStaticInvalidationExpectation(staticInputInventoryVector)
	mutatedExpectation.declarations["task-plan"].row["phase"] = "P01"
	if err := verifyStaticInvalidationGraphV3(valid, mutatedExpectation); err == nil {
		t.Fatal("old graph survived a referenced source-row mutation")
	}

	row := staticInventoryVectorRow()
	for name, forbiddenRow := range map[string]map[string]any{
		"output": {
			"path":      "docs/generated/output-03.json",
			"source":    "STAGED",
			"bytes_u64": "1",
			"sha256":    strings.Repeat("22", 32),
		},
		"transaction control": {
			"path":      ".workflow/transactions/current.json",
			"source":    "SNAPSHOT",
			"bytes_u64": "1",
			"sha256":    strings.Repeat("33", 32),
		},
	} {
		t.Run("INPUT contaminated by "+name, func(t *testing.T) {
			contaminated := mustInventoryDigest(
				"tetra-staged-input-inventory-v2\x00",
				[]map[string]any{row, forbiddenRow},
			)
			contaminatedGraph := validStaticInvalidationGraphV3(
				validStaticInvalidationExpectation(contaminated),
			)
			assertSchemaAccepts(
				t,
				store,
				kernelSchemaID,
				"#/$defs/InvalidationGraphV3",
				contaminatedGraph,
			)
			if err := verifyStaticInvalidationGraphV3(
				contaminatedGraph,
				expectation,
			); err == nil {
				t.Fatal("forbidden row entered INPUT inventory")
			}
		})
	}
}

func TestRoadmapExecutionStaticInvalidationMutationProperties(t *testing.T) {
	inputRow := staticInventoryVectorRow()
	before := mustInventoryDigest(
		"tetra-staged-input-inventory-v2\x00",
		[]map[string]any{inputRow},
	)
	if before != staticInputInventoryVector {
		t.Fatalf("fixture INPUT digest = %s, want frozen vector", before)
	}

	mutatedInput := cloneJSONObject(t, inputRow)
	mutatedInput["sha256"] = strings.Repeat("22", 32)
	afterInput := mustInventoryDigest(
		"tetra-staged-input-inventory-v2\x00",
		[]map[string]any{mutatedInput},
	)
	if afterInput == before {
		t.Fatal("input-byte mutation did not change INPUT digest")
	}
	oldGraph := validStaticInvalidationGraphV3(
		validStaticInvalidationExpectation(before),
	)
	if err := verifyStaticInvalidationGraphV3(
		oldGraph,
		validStaticInvalidationExpectation(afterInput),
	); err == nil {
		t.Fatal("old graph survived an INPUT digest mutation")
	}

	outputA := map[string]any{
		"path":      "docs/generated/output-03.json",
		"source":    "STAGED",
		"bytes_u64": "1",
		"sha256":    strings.Repeat("33", 32),
	}
	outputB := cloneJSONObject(t, outputA)
	outputB["sha256"] = strings.Repeat("44", 32)
	inputWithOutputA := filterStageFileRows(
		[]map[string]any{inputRow, outputA},
		"SNAPSHOT",
	)
	inputWithOutputB := filterStageFileRows(
		[]map[string]any{inputRow, outputB},
		"SNAPSHOT",
	)
	if mustInventoryDigest(
		"tetra-staged-input-inventory-v2\x00",
		inputWithOutputA,
	) != mustInventoryDigest(
		"tetra-staged-input-inventory-v2\x00",
		inputWithOutputB,
	) {
		t.Fatal("output-only mutation changed INPUT digest")
	}
}

func TestRoadmapExecutionStaticPreimageVectors(t *testing.T) {
	tag2, err := encodeStaticGenerationRefV1(
		staticGenerationRef(staticInputInventoryVector),
	)
	if err != nil {
		t.Fatal(err)
	}
	const wantTag2Hex = "0245a55e70b1b3e5ec48ad2d466bce54fd" +
		"cdaeb79f7745d4532d4d0d3b96e333e3"
	if len(tag2) != 33 || hex.EncodeToString(tag2) != wantTag2Hex {
		t.Fatalf("tag-2 bytes = %x (%d), want %s (33)", tag2, len(tag2), wantTag2Hex)
	}
	tag2Digest := sha256.Sum256(tag2)
	const wantTag2Digest = "9c4af47d0daf2539161308b30414fdc1f" +
		"529c44fc483e34295c12a5bfab0b8e3"
	if hex.EncodeToString(tag2Digest[:]) != wantTag2Digest {
		t.Fatalf("tag-2 digest = %x, want %s", tag2Digest, wantTag2Digest)
	}
	runtimeInternal, err := encodeRuntimeGenerationRefV1(map[string]any{
		"tag":                        0,
		"integration_generation_u64": "1",
	})
	if err != nil || hex.EncodeToString(runtimeInternal) != "000000000000000001" {
		t.Fatalf("runtime tag-0 ABI changed: %x (%v)", runtimeInternal, err)
	}
	runtimeExternal, err := encodeRuntimeGenerationRefV1(map[string]any{
		"tag":            1,
		"receipt_id":     "r",
		"receipt_sha256": strings.Repeat("11", 32),
	})
	wantRuntimeExternal := "01000172" + strings.Repeat("11", 32)
	if err != nil || hex.EncodeToString(runtimeExternal) != wantRuntimeExternal {
		t.Fatalf("runtime tag-1 ABI changed: %x (%v)", runtimeExternal, err)
	}
	if _, err := encodeRuntimeGenerationRefV1(
		staticGenerationRef(staticInputInventoryVector),
	); err == nil {
		t.Fatal("runtime V1 encoder accepted static tag 2")
	}

	declaration := staticDeclarationRef(7, "TASK", "V1-001")
	row := map[string]any{"task_id": "V1-001", "phase": "P00"}
	preimage, err := staticDeclarationPreimage(1, declaration, row)
	if err != nil {
		t.Fatal(err)
	}
	const wantDeclarationHex = "74657472612d7374617469632d6465636c61726174696f6e2d726f772d763100" +
		"0107000000045441534b0000000656312d303031000000227b22706861736522" +
		"3a22503030222c227461736b5f6964223a2256312d303031227d"
	if len(preimage) != 90 || hex.EncodeToString(preimage) != wantDeclarationHex {
		t.Fatalf("declaration preimage = %x (%d)", preimage, len(preimage))
	}
	declarationDigest := sha256.Sum256(preimage)
	const wantDeclarationDigest = "f9c7f3f201ed91a50e3e7c1e1d2dd43" +
		"b06ae636fc820a5873e746211dedbd198"
	if hex.EncodeToString(declarationDigest[:]) != wantDeclarationDigest {
		t.Fatalf("declaration digest = %x, want %s", declarationDigest, wantDeclarationDigest)
	}
	evidenceReference := staticDeclarationRef(
		10,
		"EVIDENCE_CONTRACT",
		"V1-001",
	)
	evidenceRow := map[string]any{"task_id": "V1-001", "schema": "evidence.v1"}
	rawEvidence, err := staticDeclarationPreimage(3, evidenceReference, evidenceRow)
	if err != nil {
		t.Fatal(err)
	}
	domainVerdict, err := staticDeclarationPreimage(4, evidenceReference, evidenceRow)
	if err != nil {
		t.Fatal(err)
	}
	if bytes.Equal(rawEvidence, domainVerdict) {
		t.Fatal("different node kinds produced the same declaration preimage")
	}
}

func TestRoadmapExecutionThreeFDContextIsDerivable(t *testing.T) {
	store := loadRoadmapSchemaStore(t)
	context := validStagedValidationContext()
	assertSchemaAccepts(
		t,
		store,
		receiptSchemaID,
		"#/$defs/StagedValidationContextV2",
		context,
	)
	if err := verifyStagedValidationContext(context); err != nil {
		t.Fatal(err)
	}

	for name, mutate := range map[string]func(map[string]any){
		"owner object without digest": func(value map[string]any) {
			value["stage_owner"].(map[string]any)["owner_uid_u64"] = "1001"
		},
		"journal cross transaction": func(value map[string]any) {
			value["prepared_journal_core"].(map[string]any)["transaction_id"] =
				digestHex('e')
		},
		"validation root fstat": func(value map[string]any) {
			launch := value["validator_launch_binding"].(map[string]any)
			receipt := launch["controller_launch_receipt"].(map[string]any)
			receipt["validation_root_descriptor"].(map[string]any)["inode_u64"] =
				"999"
		},
		"source flip": func(value map[string]any) {
			value["file_rows"].([]any)[0].(map[string]any)["source"] = "STAGED"
		},
		"launch executable substitution": func(value map[string]any) {
			launch := value["validator_launch_binding"].(map[string]any)
			launch["executable_binding"].(map[string]any)["object_sha256"] =
				digestHex('e')
		},
		"engine role alias": func(value map[string]any) {
			engine := value["engine_a_verdict"].(map[string]any)
			launch := value["validator_launch_binding"].(map[string]any)
			engine["engine_executable_binding_sha256"] =
				launch["executable_binding_sha256"]
		},
		"original stage observed": func(value map[string]any) {
			value["original_stage_observation"] = "FSTAT_VERIFIED"
		},
	} {
		t.Run(name, func(t *testing.T) {
			mutated := cloneJSONObject(t, context)
			mutate(mutated)
			if err := verifyStagedValidationContext(mutated); err == nil {
				t.Fatal("semantically invalid context was accepted")
			}
		})
	}
}

func TestRoadmapExecutionInventoryDigestByteVector(t *testing.T) {
	row := map[string]any{
		"path":      "a",
		"source":    "SNAPSHOT",
		"bytes_u64": "1",
		"sha256":    strings.Repeat("11", 32),
	}
	got, err := inventoryDigest(
		"tetra-staged-input-inventory-v2\x00",
		[]map[string]any{row},
	)
	if err != nil {
		t.Fatal(err)
	}
	const want = "45a55e70b1b3e5ec48ad2d466bce54fdcdaeb79f7745d4532d4d0d3b96e333e3"
	if got != want {
		t.Fatalf("inventory vector = %s, want %s", got, want)
	}
}

func TestRoadmapExecutionRFC8785NonASCIIVector(t *testing.T) {
	fixture := map[string]any{
		"😀":       "😀",
		"€":       "€",
		"é":       "é",
		"control": "\b\t\n\f\r\x00",
		"<>&":     "<>&",
		"n":       9007199254740991,
	}
	canonical, err := boundedJCS(fixture)
	if err != nil {
		t.Fatal(err)
	}
	const want = `{"<>&":"<>&","control":"\b\t\n\f\r\u0000",` +
		`"n":9007199254740991,"é":"é","€":"€","😀":"😀"}`
	if string(canonical) != want {
		t.Fatalf("RFC8785 bytes = %q, want %q", canonical, want)
	}
	digest := sha256.Sum256(append(
		[]byte("tetra-rfc8785-cross-language-vector-v1\x00"),
		canonical...,
	))
	const wantDigest = "e4d3cc5074e964b8955dafea90b8e7edc33d43325941797d7a3f5cb274310c9b"
	if hex.EncodeToString(digest[:]) != wantDigest {
		t.Fatalf("RFC8785 vector digest = %x, want %s", digest, wantDigest)
	}
}

func TestRoadmapExecutionRepositoryPathBounds(t *testing.T) {
	for name, path := range map[string]string{
		"decomposed unicode": "docs/e\u0301.json",
		"absolute":           "/docs/a.json",
		"dot segment":        "docs/../a.json",
		"backslash":          "docs\\a.json",
		"control":            "docs/a\n.json",
		"over bytes":         strings.Repeat("a", 4097),
		"over components":    strings.Repeat("a/", 64) + "a",
		"over component":     "docs/" + strings.Repeat("a", 256),
	} {
		t.Run(name, func(t *testing.T) {
			if err := verifyRepositoryPath(path); err == nil {
				t.Fatalf("invalid repository path %q was accepted", path)
			}
		})
	}
	if err := verifyRepositoryPath("docs/contracts/release/v1.json"); err != nil {
		t.Fatalf("portable repository path rejected: %v", err)
	}
	rows := []map[string]any{
		{
			"path": "same.json", "source": "SNAPSHOT",
			"bytes_u64": "1", "sha256": digestHex('1'),
		},
		{
			"path": "same.json", "source": "STAGED",
			"bytes_u64": "1", "sha256": digestHex('2'),
		},
	}
	if err := verifyStageFileRowOrder(rows); err == nil {
		t.Fatal("source/path identity ambiguity was accepted")
	}
}

func TestRoadmapExecutionThreeFDReportIsDerivable(t *testing.T) {
	store := loadRoadmapSchemaStore(t)
	context := validStagedValidationContext()
	report := validStagedValidationReport(context)
	assertSchemaAccepts(
		t,
		store,
		receiptSchemaID,
		"#/$defs/StagedValidationReportV2",
		report,
	)
	if err := verifyStagedValidationReport(context, report); err != nil {
		t.Fatal(err)
	}

	for name, mutate := range map[string]func(map[string]any){
		"context digest substitution": func(value map[string]any) {
			value["staged_validation_context_sha256"] = digestHex('e')
		},
		"Engine B object without digest": func(value map[string]any) {
			value["engine_b_verdict"].(map[string]any)["task_count"] = 119
		},
		"validator executable substitution": func(value map[string]any) {
			value["validator_executable_binding_sha256"] = digestHex('e')
		},
		"copied staged subset substitution": func(value map[string]any) {
			value["staged_subset_pass2_sha256"] = digestHex('e')
		},
		"original stage observation claim": func(value map[string]any) {
			value["original_stage_observation_nonclaim"] = "ORIGINAL_STAGE_VERIFIED"
		},
	} {
		t.Run(name, func(t *testing.T) {
			mutated := cloneJSONObject(t, report)
			mutate(mutated)
			if err := verifyStagedValidationReport(context, mutated); err == nil {
				t.Fatal("semantically invalid report was accepted")
			}
		})
	}

	cyclicContext := cloneJSONObject(t, context)
	cyclicContext["staged_validation_report_sha256"] = digestHex('f')
	assertSchemaRejects(
		t,
		store,
		receiptSchemaID,
		"#/$defs/StagedValidationContextV2",
		cyclicContext,
	)

	objectAlias := cloneJSONObject(t, context)
	launch := objectAlias["validator_launch_binding"].(map[string]any)
	launchReceipt := launch["controller_launch_receipt"].(map[string]any)
	contextDescriptor := launchReceipt["context_descriptor"].(map[string]any)
	reportDescriptor := launchReceipt["report_descriptor"].(map[string]any)
	contextDescriptor["device_u64"] = reportDescriptor["device_u64"]
	contextDescriptor["inode_u64"] = reportDescriptor["inode_u64"]
	launch["controller_launch_receipt_sha256"] = mustJCSDigest(
		"tetra-controller-launch-receipt-v1\x00",
		launchReceipt,
	)
	objectAlias["validator_launch_binding_sha256"] = mustJCSDigest(
		"tetra-validator-launch-binding-v1\x00",
		launch,
	)
	assertSchemaAccepts(
		t,
		store,
		receiptSchemaID,
		"#/$defs/StagedValidationContextV2",
		objectAlias,
	)
	if err := verifyStagedValidationContext(objectAlias); err == nil {
		t.Fatal("distinct FD numbers aliasing one actual object were accepted")
	}

	oldTransaction := cloneJSONObject(t, context)
	owner := oldTransaction["stage_owner"].(map[string]any)
	owner["transaction_id_preimage_bytes"] = 164
	assertSchemaRejects(
		t,
		store,
		receiptSchemaID,
		"#/$defs/StagedValidationContextV2",
		oldTransaction,
	)

	for name, mutate := range map[string]func(map[string]any){
		"input inventory": func(copy map[string]any) {
			copy["input_inventory_sha256"] = digestHex('f')
		},
		"original before": func(copy map[string]any) {
			copy["original_stage_inventory_before_sha256"] = digestHex('f')
		},
		"original after": func(copy map[string]any) {
			copy["original_stage_inventory_after_sha256"] = digestHex('f')
		},
		"copied staged subset": func(copy map[string]any) {
			copy["copied_staged_subset_inventory_sha256"] = digestHex('f')
		},
		"full copied root": func(copy map[string]any) {
			copy["validation_root_inventory_sha256"] = digestHex('f')
		},
		"ordered rows": func(copy map[string]any) {
			rows := copy["ordered_file_rows"].([]any)
			rows[0].(map[string]any)["sha256"] = digestHex('f')
		},
		"transaction count": func(copy map[string]any) {
			copy["transaction_output_count"] = 15
		},
		"projected count": func(copy map[string]any) {
			copy["projected_content_output_count"] = 14
		},
		"terminal count": func(copy map[string]any) {
			copy["terminal_pointer_output_count"] = 0
		},
		"copied bytes": func(copy map[string]any) {
			copy["copied_bytes_u64"] = "1735"
		},
		"resource profile": func(copy map[string]any) {
			copy["resource_limits"].(map[string]any)["deadline_seconds"] = 301
		},
		"copy chronology": func(copy map[string]any) {
			copy["copy_started_monotonic_ns_u64"] = "81"
		},
		"stage root": func(copy map[string]any) {
			copy["stage_root_identity"] = validRootIdentity("10", "99")
		},
	} {
		t.Run("stage-copy "+name, func(t *testing.T) {
			mutated := cloneJSONObject(t, context)
			stageCopy := mutated["stage_copy_receipt"].(map[string]any)
			mutate(stageCopy)
			mutated["stage_copy_receipt_sha256"] = mustJCSDigest(
				"tetra-stage-copy-receipt-v1\x00",
				stageCopy,
			)
			if err := verifyStagedValidationContext(mutated); err == nil {
				t.Fatal("invalid stage-copy binding was accepted")
			}
		})
	}
}

func TestRoadmapExecutionAuthoringProfileCannotPromote(t *testing.T) {
	store := loadRoadmapSchemaStore(t)
	context := validAuthoringValidationContext()
	report := validAuthoringValidationReport(context)
	assertSchemaAccepts(
		t,
		store,
		receiptSchemaID,
		"#/$defs/RoadmapAuthoringValidationContextV1",
		context,
	)
	assertSchemaAccepts(
		t,
		store,
		receiptSchemaID,
		"#/$defs/RoadmapAuthoringValidationReportV1",
		report,
	)
	if err := verifyAuthoringValidation(context, report); err != nil {
		t.Fatal(err)
	}

	promoting := cloneJSONObject(t, report)
	promoting["promotion_eligible"] = true
	assertSchemaRejects(
		t,
		store,
		receiptSchemaID,
		"#/$defs/RoadmapAuthoringValidationReportV1",
		promoting,
	)
	forbiddenTrust := cloneJSONObject(t, context)
	forbiddenTrust["bootstrap_trust_bundle_sha256"] = digestHex('a')
	assertSchemaRejects(
		t,
		store,
		receiptSchemaID,
		"#/$defs/RoadmapAuthoringValidationContextV1",
		forbiddenTrust,
	)
	drift := cloneJSONObject(t, report)
	drift["validation_full_pass2_sha256"] = digestHex('b')
	if err := verifyAuthoringValidation(context, drift); err == nil {
		t.Fatal("authoring pass2 drift was accepted")
	}
}

func TestRoadmapExecutionTransactionAndControllerAcceptance(t *testing.T) {
	store := loadRoadmapSchemaStore(t)
	context := validStagedValidationContext()
	report := validStagedValidationReport(context)
	acceptance := validControllerValidationAcceptance(context, report)
	assertSchemaAccepts(
		t,
		store,
		receiptSchemaID,
		"#/$defs/ControllerValidationAcceptanceV1",
		acceptance,
	)
	if err := verifyControllerValidationAcceptance(context, report, acceptance); err != nil {
		t.Fatal(err)
	}

	ownerMutation := cloneJSONObject(t, context)
	owner := ownerMutation["stage_owner"].(map[string]any)
	owner["nonce_256_sha256"] = digestHex('e')
	ownerMutation["stage_owner_sha256"] = mustJCSDigest(
		"tetra-stage-owner-v1\x00",
		owner,
	)
	if err := verifyStagedValidationContext(ownerMutation); err == nil {
		t.Fatal("transaction preimage mutation was accepted")
	}

	early := cloneJSONObject(t, acceptance)
	early["accepted_monotonic_ns_u64"] = "109"
	if err := verifyControllerValidationAcceptance(context, report, early); err == nil {
		t.Fatal("controller acceptance before Engine B completion was accepted")
	}

	alias := cloneJSONObject(t, report)
	engineB := alias["engine_b_verdict"].(map[string]any)
	engineA := context["engine_a_verdict"].(map[string]any)
	engineBImplementation := engineB["implementation_binding"].(map[string]any)
	engineAImplementation := engineA["implementation_binding"].(map[string]any)
	engineBImplementation["source_root_sha256"] =
		engineAImplementation["source_root_sha256"]
	engineB["implementation_binding_sha256"] = mustJCSDigest(
		"tetra-engine-b-implementation-binding-v1\x00",
		engineBImplementation,
	)
	alias["engine_b_verdict_sha256"] = mustJCSDigest(
		"tetra-staged-validation-engine-b-verdict-v1\x00",
		engineB,
	)
	if err := verifyStagedValidationReport(context, alias); err == nil {
		t.Fatal("structurally aliased Engine B was accepted")
	}

	for name, mutate := range map[string]func(map[string]any){
		"transaction": func(renderer map[string]any) {
			renderer["transaction_id"] = digestHex('f')
		},
		"boot": func(renderer map[string]any) {
			renderer["boot_id"] = "aaaaaaaa-aaaa-aaaa-aaaa-aaaaaaaaaaaa"
		},
		"generation": func(renderer map[string]any) {
			renderer["execution_generation_id"] = digestHex('f')
		},
		"controller": func(renderer map[string]any) {
			renderer["controller_identity_sha256"] = digestHex('f')
		},
		"context": func(renderer map[string]any) {
			renderer["staged_validation_context_sha256"] = digestHex('f')
		},
		"report": func(renderer map[string]any) {
			renderer["staged_validation_report_sha256"] = digestHex('f')
		},
		"stage copy": func(renderer map[string]any) {
			renderer["stage_copy_receipt_sha256"] = digestHex('f')
		},
		"final full inventory": func(renderer map[string]any) {
			renderer["validation_full_controller_sha256"] = digestHex('f')
		},
		"final staged inventory": func(renderer map[string]any) {
			renderer["copied_staged_subset_controller_sha256"] = digestHex('f')
		},
	} {
		t.Run("renderer "+name, func(t *testing.T) {
			mutated := cloneJSONObject(t, acceptance)
			renderer := mutated["renderer_revalidation_receipt"].(map[string]any)
			mutate(renderer)
			mutated["renderer_revalidation_receipt_sha256"] = mustJCSDigest(
				"tetra-renderer-revalidation-receipt-v1\x00",
				renderer,
			)
			if err := verifyControllerValidationAcceptance(
				context,
				report,
				mutated,
			); err == nil {
				t.Fatal("substituted renderer ancestry was accepted")
			}
		})
	}

	aliasedReportHash := cloneJSONObject(t, acceptance)
	aliasedReportHash["report_readback_sha256"] =
		aliasedReportHash["staged_validation_report_sha256"]
	if err := verifyControllerValidationAcceptance(
		context,
		report,
		aliasedReportHash,
	); err == nil {
		t.Fatal("raw readback hash aliased the domain-separated report digest")
	}
}

func TestRoadmapExecutionEngineIndependenceMutationMatrix(t *testing.T) {
	engineA := validEngineAImplementation(digestHex('a'))
	engineB := validEngineBImplementation(digestHex('b'))
	if err := verifyEngineIndependence(engineA, engineB); err != nil {
		t.Fatal(err)
	}
	for _, field := range []string{
		"executable_binding_sha256",
		"language",
		"implementation_family",
		"source_language_profile",
		"source_root_sha256",
		"build_recipe_sha256",
		"compile_toolchain_sha256",
		"runtime_toolchain_sha256",
		"dependency_closure_sha256",
	} {
		t.Run("alias "+field, func(t *testing.T) {
			mutated := cloneJSONObject(t, engineB)
			mutated[field] = engineA[field]
			if err := verifyEngineIndependence(engineA, mutated); err == nil {
				t.Fatalf("Engine implementations alias %s", field)
			}
		})
	}
	for _, field := range []string{"algorithm_spec_sha256", "schema_set_sha256"} {
		t.Run("shared divergence "+field, func(t *testing.T) {
			mutated := cloneJSONObject(t, engineB)
			mutated[field] = digestHex('f')
			if err := verifyEngineIndependence(engineA, mutated); err == nil {
				t.Fatalf("Engine shared input divergence %s", field)
			}
		})
	}
}

func TestRoadmapExecutionFutureChronologyMutationMatrix(t *testing.T) {
	mutations := map[string]func(map[string]any, map[string]any, map[string]any){
		"Engine A finish after launch": func(context, _, _ map[string]any) {
			context["engine_a_verdict"].(map[string]any)["finished_monotonic_ns_u64"] = "101"
		},
		"launch after Engine B start": func(context, _, _ map[string]any) {
			launch := context["validator_launch_binding"].(map[string]any)
			receipt := launch["controller_launch_receipt"].(map[string]any)
			receipt["launch_monotonic_ns_u64"] = "102"
		},
		"Engine B pass1 start after finish": func(_, report, _ map[string]any) {
			engineB := report["engine_b_verdict"].(map[string]any)
			engineB["pass1_started_monotonic_ns_u64"] = "106"
		},
		"Engine B pass1 finish after pass2 start": func(_, report, _ map[string]any) {
			engineB := report["engine_b_verdict"].(map[string]any)
			engineB["pass1_finished_monotonic_ns_u64"] = "107"
		},
		"Engine B pass2 start after finish": func(_, report, _ map[string]any) {
			engineB := report["engine_b_verdict"].(map[string]any)
			engineB["pass2_started_monotonic_ns_u64"] = "111"
		},
		"Engine B finish after report": func(_, report, _ map[string]any) {
			engineB := report["engine_b_verdict"].(map[string]any)
			engineB["pass2_finished_monotonic_ns_u64"] = "121"
		},
		"report after renderer start": func(_, report, _ map[string]any) {
			report["produced_monotonic_ns_u64"] = "131"
		},
		"renderer start after finish": func(_, _, acceptance map[string]any) {
			renderer := acceptance["renderer_revalidation_receipt"].(map[string]any)
			renderer["revalidation_started_monotonic_ns_u64"] = "141"
		},
		"renderer finish after acceptance": func(_, _, acceptance map[string]any) {
			renderer := acceptance["renderer_revalidation_receipt"].(map[string]any)
			renderer["revalidation_finished_monotonic_ns_u64"] = "151"
		},
		"Engine A mixed boot": func(context, _, _ map[string]any) {
			context["engine_a_verdict"].(map[string]any)["boot_id"] =
				"aaaaaaaa-aaaa-aaaa-aaaa-aaaaaaaaaaaa"
		},
		"Engine B mixed boot": func(_, report, _ map[string]any) {
			report["engine_b_verdict"].(map[string]any)["boot_id"] =
				"aaaaaaaa-aaaa-aaaa-aaaa-aaaaaaaaaaaa"
		},
		"renderer mixed boot": func(_, _, acceptance map[string]any) {
			acceptance["renderer_revalidation_receipt"].(map[string]any)["boot_id"] =
				"aaaaaaaa-aaaa-aaaa-aaaa-aaaaaaaaaaaa"
		},
	}
	for name, mutate := range mutations {
		t.Run(name, func(t *testing.T) {
			context := validStagedValidationContext()
			report := validStagedValidationReport(context)
			acceptance := validControllerValidationAcceptance(context, report)
			mutate(context, report, acceptance)
			rebindFutureValidationEvidence(context, report, acceptance)
			if err := verifyControllerValidationAcceptance(
				context,
				report,
				acceptance,
			); err == nil {
				t.Fatal("invalid future chronology or mixed boot was accepted")
			}
		})
	}
}

func TestRoadmapExecutionControllerExecutionGenerationAnchor(t *testing.T) {
	context := validStagedValidationContext()
	if err := verifyStagedValidationContext(context); err != nil {
		t.Fatal(err)
	}
	mutated := cloneJSONObject(t, context)
	bundle := mutated["bootstrap_trust_bundle"].(map[string]any)
	runner := bundle["bootstrap_runner"].(map[string]any)
	runner["source_tree_sha256"] = digestHex('f')
	rebindContextAfterTrustBundleMutation(mutated)
	if err := verifyStagedValidationContext(mutated); err == nil {
		t.Fatal("controller identity survived a bootstrap-runner substitution")
	}
}

func TestRoadmapExecutionP50ProfileSeparationInventory(t *testing.T) {
	store := loadRoadmapSchemaStore(t)
	definitions := store.byID[receiptSchemaID]["$defs"].(map[string]any)
	for _, name := range []string{
		"RoadmapAuthoringValidationContextV1",
		"RoadmapAuthoringValidationReportV1",
		"AuthoringStageCopyReceiptV1",
		"StagedValidationContextV2",
		"StagedValidationReportV2",
		"ControllerValidationAcceptanceV1",
		"RendererRevalidationReceiptV1",
	} {
		if _, exists := definitions[name]; !exists {
			t.Fatalf("required P50 definition %q is absent", name)
		}
	}
	if _, aliasExists := definitions["ControllerStagedValidationAcceptanceV1"]; aliasExists {
		t.Fatal("obsolete controller-acceptance alias remains")
	}
	authoring := definitions["RoadmapAuthoringValidationContextV1"].(map[string]any)
	authoringProperties := authoring["properties"].(map[string]any)
	for _, forbidden := range []string{
		"bootstrap_trust_bundle",
		"tool_capsule_tree_sha256",
		"engine_a_verdict",
		"execution_authority_sha256",
	} {
		if _, exists := authoringProperties[forbidden]; exists {
			t.Fatalf("authoring profile contains runtime field %q", forbidden)
		}
	}
	futureReport := definitions["StagedValidationReportV2"].(map[string]any)
	reportProperties := futureReport["properties"].(map[string]any)
	if reportProperties["state"].(map[string]any)["const"] !=
		"SEALED_PENDING_CONTROLLER_ACCEPTANCE" {
		t.Fatal("future report bypasses controller acceptance")
	}
	envelope := definitions["PreparedJournalEnvelopeV2"].(map[string]any)
	required := stringSet(t, "PreparedJournalEnvelopeV2/required", envelope["required"])
	if _, exists := required["controller_validation_acceptance_sha256"]; !exists {
		t.Fatal("prepared journal envelope does not bind controller acceptance")
	}
}

func TestRoadmapExecutionActorP05CommonBaseCohort(t *testing.T) {
	store := loadRoadmapSchemaStore(t)
	plan := validActorP05CohortPlan()
	acceptance := validActorP05CohortAcceptance()
	assertSchemaAccepts(
		t,
		store,
		kernelSchemaID,
		"#/$defs/ActorP05ParallelCohortPlanV1",
		plan,
	)
	assertSchemaAccepts(
		t,
		store,
		receiptSchemaID,
		"#/$defs/ActorP05CohortAcceptanceV1",
		acceptance,
	)
	if err := verifyActorP05CohortAcceptance(acceptance); err != nil {
		t.Fatal(err)
	}

	inferredWriter := cloneJSONObject(t, acceptance)
	memberB := inferredWriter["member_b_receipt"].(map[string]any)
	memberB["command_path_output_owner"] = "V1-066B"
	assertSchemaRejects(
		t,
		store,
		receiptSchemaID,
		"#/$defs/ActorP05CohortAcceptanceV1",
		inferredWriter,
	)

	resealed := cloneJSONObject(t, acceptance)
	memberD := resealed["member_d_receipt"].(map[string]any)
	memberD["child_reseal_state"] = "RESEALED_AFTER_SIBLING_MERGE"
	assertSchemaRejects(
		t,
		store,
		receiptSchemaID,
		"#/$defs/ActorP05CohortAcceptanceV1",
		resealed,
	)

	aliasedRoot := cloneJSONObject(t, acceptance)
	memberB = aliasedRoot["member_b_receipt"].(map[string]any)
	memberC := aliasedRoot["member_c_receipt"].(map[string]any)
	memberC["go_cache_root_sha256"] = memberB["go_cache_root_sha256"]
	rebindCohortMemberDigest(aliasedRoot, "c")
	if err := verifyActorP05CohortAcceptance(aliasedRoot); err == nil {
		t.Fatal("shared sibling cache root was accepted")
	}

	missingAbsence := cloneJSONObject(t, acceptance)
	memberC = missingAbsence["member_c_receipt"].(map[string]any)
	proof := memberC["sibling_absence_proof"].(map[string]any)
	proof["absent_paths"] = proof["absent_paths"].([]any)[1:]
	proof["observed_path_count"] = 3
	memberC["sibling_absence_proof_sha256"] = mustJCSDigest(
		"tetra-actor-p05-sibling-absence-proof-v1\x00",
		proof,
	)
	rebindCohortMemberDigest(missingAbsence, "c")
	if err := verifyActorP05CohortAcceptance(missingAbsence); err == nil {
		t.Fatal("incomplete sibling-absence proof was accepted")
	}
}

func TestRoadmapExecutionTypedRecoveryBindings(t *testing.T) {
	store := loadRoadmapSchemaStore(t)
	context := validStagedValidationContext()
	receipt := validRecoveryActionReceipt(context)
	assertSchemaAccepts(
		t,
		store,
		receiptSchemaID,
		"#/$defs/RecoveryActionReceiptV1",
		receipt,
	)
	if err := verifyRecoveryActionReceipt(context, receipt); err != nil {
		t.Fatal(err)
	}
	for name, mutate := range map[string]func(map[string]any){
		"transaction": func(value map[string]any) {
			value["transaction_id"] = digestHex('f')
		},
		"generation": func(value map[string]any) {
			value["execution_generation_id"] = digestHex('f')
		},
		"controller": func(value map[string]any) {
			value["controller_identity_sha256"] = digestHex('f')
		},
		"root": func(value map[string]any) {
			value["stage_root_identity"] = validRootIdentity("10", "99")
		},
		"journal row": func(value map[string]any) {
			value["journal_output_row_sha256"] = digestHex('f')
		},
		"restored path": func(value map[string]any) {
			value["restored_state"].(map[string]any)["path"] = "other.json"
		},
		"restored absence": func(value map[string]any) {
			value["restored_state"].(map[string]any)["absence_sha256"] = digestHex('f')
		},
		"state choice": func(value map[string]any) {
			value["chosen_state"] = "NEW"
		},
		"backup digest": func(value map[string]any) {
			value["backup_preimage_sha256"] = digestHex('f')
		},
		"backup ancestry": func(value map[string]any) {
			backup := value["backup_preimage"].(map[string]any)
			backup["transaction_id"] = digestHex('f')
			value["backup_preimage_sha256"] = mustJCSDigest(
				"tetra-backup-preimage-v1\x00",
				backup,
			)
		},
		"recovery authority": func(value map[string]any) {
			value["producer"] = "UNTRUSTED-RECOVERY-WRITER"
		},
	} {
		t.Run(name, func(t *testing.T) {
			mutated := cloneJSONObject(t, receipt)
			mutate(mutated)
			if err := verifyRecoveryActionReceipt(context, mutated); err == nil {
				t.Fatal("invalid recovery action was accepted")
			}
		})
	}

	backupContext := cloneJSONObject(t, context)
	journal := backupContext["prepared_journal_core"].(map[string]any)
	row := journal["ordered_output_rows"].([]any)[0].(map[string]any)
	backup := row["backup_preimage"].(map[string]any)
	backup["backup_state"] = "OPAQUE_ASSERTION"
	row["backup_preimage_sha256"] = mustJCSDigest(
		"tetra-backup-preimage-v1\x00",
		backup,
	)
	backupContext["prepared_journal_core_sha256"] = mustJCSDigest(
		"tetra-prepared-journal-core-v2\x00",
		journal,
	)
	assertSchemaRejects(
		t,
		store,
		receiptSchemaID,
		"#/$defs/StagedValidationContextV2",
		backupContext,
	)

	sameInode := cloneJSONObject(t, context)
	journal = sameInode["prepared_journal_core"].(map[string]any)
	row = journal["ordered_output_rows"].([]any)[0].(map[string]any)
	identity := map[string]any{
		"device_u64": "10", "inode_u64": "500", "owner_uid_u64": "1000",
		"mode": "0644", "nlink_u64": "1",
	}
	presentBackup := map[string]any{
		"schema":                    "tetra.v1.backup-preimage.present.v1",
		"profile":                   "WK_EXE_06_FUTURE_RUNTIME_SCHEMA_ONLY",
		"producer":                  "WK-EXE-06",
		"instance_status":           "SCHEMA_ONLY_UNTIL_PRODUCED",
		"transaction_id":            sameInode["transaction_id"],
		"stage_root_identity":       sameInode["stage_root_identity"],
		"path":                      row["path"],
		"old_target_state":          "PRESENT",
		"old_target_identity":       identity,
		"old_target_bytes_u64":      "7",
		"old_target_sha256":         digestHex('7'),
		"backup_identity":           identity,
		"backup_bytes_u64":          "7",
		"backup_sha256":             digestHex('7'),
		"new_inode_proof":           "BACKUP_DEVICE_INODE_DIFFERS_FROM_OLD_TARGET",
		"copy_policy":               "NEW_INODE_BYTE_COPY_FSYNC",
		"captured_monotonic_ns_u64": "20",
	}
	row["old_exists"] = true
	row["old_bytes_u64"] = "7"
	row["old_sha256"] = digestHex('7')
	row["backup_preimage"] = presentBackup
	row["backup_preimage_sha256"] = mustJCSDigest(
		"tetra-backup-preimage-v1\x00",
		presentBackup,
	)
	sameInode["prepared_journal_core_sha256"] = mustJCSDigest(
		"tetra-prepared-journal-core-v2\x00",
		journal,
	)
	assertSchemaAccepts(
		t,
		store,
		receiptSchemaID,
		"#/$defs/StagedValidationContextV2",
		sameInode,
	)
	if err := verifyStagedValidationContext(sameInode); err == nil {
		t.Fatal("backup reusing the old target inode was accepted")
	}
}

func rebindCohortMemberDigest(acceptance map[string]any, member string) {
	receiptField := "member_" + member + "_receipt"
	digestField := receiptField + "_sha256"
	receipt := acceptance[receiptField].(map[string]any)
	acceptance[digestField] = mustJCSDigest(
		"tetra-actor-p05-cohort-member-receipt-v1\x00",
		receipt,
	)
}

func constObjectFixture(t *testing.T, raw any) map[string]any {
	t.Helper()
	schema, ok := raw.(map[string]any)
	if !ok {
		t.Fatal("const-object schema is not an object")
	}
	properties, ok := schema["properties"].(map[string]any)
	if !ok {
		t.Fatal("const-object schema has no properties")
	}
	fixture := make(map[string]any, len(properties))
	for name, rawProperty := range properties {
		property, ok := rawProperty.(map[string]any)
		if !ok {
			t.Fatalf("property %q is not an object", name)
		}
		constant, ok := property["const"]
		if !ok {
			t.Fatalf("property %q has no const", name)
		}
		fixture[name] = normalizeJSON(t, constant)
	}
	return fixture
}

func cloneJSONObject(t *testing.T, value map[string]any) map[string]any {
	t.Helper()
	cloned, ok := normalizeJSON(t, value).(map[string]any)
	if !ok {
		t.Fatal("cloned JSON is not an object")
	}
	return cloned
}

func digestHex(character byte) string {
	return strings.Repeat(string(character), 64)
}

func digestIndex(index int) string {
	return fmt.Sprintf("%064x", index+1)
}

func staticGenerationRef(inputInventorySHA256 string) map[string]any {
	return map[string]any{
		"tag":                             2,
		"renderer_input_inventory_sha256": inputInventorySHA256,
	}
}

func staticDeclarationRef(
	outputIndex int,
	rowKind string,
	rowID string,
) map[string]any {
	return map[string]any{
		"source_output_index": outputIndex,
		"row_kind":            rowKind,
		"row_id":              rowID,
	}
}

func validStaticInvalidationInput(inputInventorySHA256 string) map[string]any {
	return map[string]any{
		"input_id":       "task-input:V1-001:source",
		"input_kind":     "PATH_SNAPSHOT",
		"generation_ref": staticGenerationRef(inputInventorySHA256),
		"digest_rule":    "SHA256_BYTES",
		"digest_sha256":  digestHex('1'),
	}
}

func staticInventoryVectorRow() map[string]any {
	return map[string]any{
		"path":      "a",
		"source":    "SNAPSHOT",
		"bytes_u64": "1",
		"sha256":    strings.Repeat("11", 32),
	}
}

func validStaticInvalidationExpectation(
	inputInventorySHA256 string,
) staticInvalidationExpectation {
	return staticInvalidationExpectation{
		inputInventorySHA256:        inputInventorySHA256,
		planAuthoritySHA256:         digestHex('a'),
		taskIOSHA256:                digestHex('b'),
		outputContentRegistrySHA256: digestHex('e'),
		proofRegistrySHA256:         digestHex('c'),
		proofCaseManifestSHA256:     digestHex('f'),
		adjacencyRootSHA256:         digestHex('d'),
		declarations: map[string]staticDeclarationFixture{
			"task-plan": {
				reference: staticDeclarationRef(7, "TASK", "V1-001"),
				row: map[string]any{
					"task_id": "V1-001",
					"phase":   "P00",
				},
			},
			"task-result": {
				reference: staticDeclarationRef(
					9,
					"TASK_OUTPUT",
					"V1-001.result",
				),
				row: map[string]any{
					"task_id":     "V1-001",
					"output_id":   "result",
					"digest_rule": "SHA256_BYTES",
				},
			},
		},
	}
}

func validStaticInvalidationGraphV3(
	expectation staticInvalidationExpectation,
) map[string]any {
	nodes := make([]any, 0, 2)
	for _, specification := range []struct {
		key      string
		nodeKind int
	}{
		{"task-plan", 1},
		{"task-result", 2},
	} {
		declaration := expectation.declarations[specification.key]
		contentDigest, err := staticDeclarationDigest(
			specification.nodeKind,
			declaration.reference,
			declaration.row,
		)
		if err != nil {
			panic(err)
		}
		nodes = append(nodes, map[string]any{
			"node_key":  specification.key,
			"node_kind": specification.nodeKind,
			"generation_ref": staticGenerationRef(
				expectation.inputInventorySHA256,
			),
			"declaration_ref": declaration.reference,
			"content_sha256":  contentDigest,
		})
	}
	return map[string]any{
		"schema":                         "tetra.v1.invalidation-graph.v3",
		"plan_authority_sha256":          expectation.planAuthoritySHA256,
		"task_io_sha256":                 expectation.taskIOSHA256,
		"output_content_registry_sha256": expectation.outputContentRegistrySHA256,
		"proof_registry_sha256":          expectation.proofRegistrySHA256,
		"proof_case_manifest_sha256":     expectation.proofCaseManifestSHA256,
		"nodes":                          nodes,
		"direct_edges": []any{
			map[string]any{
				"source_key": "task-plan",
				"edge_kind":  0,
				"target_key": "task-result",
			},
		},
		"topological_order":            []any{"task-plan", "task-result"},
		"adjacency_merkle_root_sha256": expectation.adjacencyRootSHA256,
		"limits":                       invalidationGraphLimits(),
	}
}

func validRuntimeInvalidationGraphV2() map[string]any {
	return map[string]any{
		"schema":                         "tetra.v1.invalidation-graph.v2",
		"plan_authority_sha256":          digestHex('a'),
		"task_io_sha256":                 digestHex('b'),
		"output_content_registry_sha256": digestHex('e'),
		"proof_registry_sha256":          digestHex('c'),
		"nodes": []any{
			map[string]any{
				"node_key":  "runtime-task",
				"node_kind": 1,
				"generation_ref": map[string]any{
					"tag":                        0,
					"integration_generation_u64": "1",
				},
				"content_sha256": digestHex('e'),
			},
		},
		"direct_edges":                 []any{},
		"topological_order":            []any{"runtime-task"},
		"adjacency_merkle_root_sha256": digestHex('d'),
		"limits":                       invalidationGraphLimits(),
	}
}

func invalidationGraphLimits() map[string]any {
	return map[string]any{
		"max_nodes":                  16384,
		"max_direct_edges":           65536,
		"max_out_degree":             512,
		"max_direct_inputs_per_task": 4096,
		"max_node_key_bytes":         256,
		"max_receipt_id_bytes":       256,
		"max_serialized_graph_bytes": 16777216,
		"max_traversal_node_visits":  16384,
		"max_traversal_edge_visits":  65536,
		"max_staleness_record_bytes": 16777216,
	}
}

func setStaticGraphInventoryDigest(graph map[string]any, digest string) {
	for _, rawNode := range graph["nodes"].([]any) {
		node := rawNode.(map[string]any)
		generation := node["generation_ref"].(map[string]any)
		generation["renderer_input_inventory_sha256"] = digest
	}
}

func encodeStaticGenerationRefV1(reference map[string]any) ([]byte, error) {
	if len(reference) != 2 {
		return nil, fmt.Errorf("static generation reference must have two fields")
	}
	tag, err := integerAsUint64(reference["tag"])
	if err != nil || tag != 2 {
		return nil, fmt.Errorf("static generation tag must equal 2")
	}
	digest, ok := reference["renderer_input_inventory_sha256"].(string)
	if !ok || digest == strings.Repeat("0", 64) ||
		!regexp.MustCompile(`^[0-9a-f]{64}$`).MatchString(digest) {
		return nil, fmt.Errorf("invalid static INPUT digest")
	}
	rawDigest, err := hex.DecodeString(digest)
	if err != nil || len(rawDigest) != sha256.Size {
		return nil, fmt.Errorf("invalid static INPUT digest bytes")
	}
	return append([]byte{2}, rawDigest...), nil
}

func encodeRuntimeGenerationRefV1(reference map[string]any) ([]byte, error) {
	tag, err := integerAsUint64(reference["tag"])
	if err != nil {
		return nil, fmt.Errorf("invalid runtime generation tag")
	}
	switch tag {
	case 0:
		if len(reference) != 2 {
			return nil, fmt.Errorf("internal generation reference field mismatch")
		}
		generation, ok := reference["integration_generation_u64"].(string)
		if !ok {
			return nil, fmt.Errorf("internal generation is not semantic u64")
		}
		value, err := strconv.ParseUint(generation, 10, 64)
		if err != nil || strconv.FormatUint(value, 10) != generation {
			return nil, fmt.Errorf("invalid internal generation")
		}
		encoded := make([]byte, 9)
		binary.BigEndian.PutUint64(encoded[1:], value)
		return encoded, nil
	case 1:
		if len(reference) != 3 {
			return nil, fmt.Errorf("external generation reference field mismatch")
		}
		receiptID, ok := reference["receipt_id"].(string)
		if !ok || len(receiptID) == 0 || len(receiptID) > 256 {
			return nil, fmt.Errorf("invalid external receipt ID")
		}
		for _, character := range []byte(receiptID) {
			if character < 0x20 || character > 0x7e {
				return nil, fmt.Errorf("external receipt ID is not printable ASCII")
			}
		}
		digest, ok := reference["receipt_sha256"].(string)
		if !ok || !regexp.MustCompile(`^[0-9a-f]{64}$`).MatchString(digest) {
			return nil, fmt.Errorf("invalid external receipt digest")
		}
		rawDigest, err := hex.DecodeString(digest)
		if err != nil || len(rawDigest) != sha256.Size {
			return nil, fmt.Errorf("invalid external receipt digest bytes")
		}
		encoded := []byte{1, 0, 0}
		binary.BigEndian.PutUint16(encoded[1:], uint16(len(receiptID)))
		encoded = append(encoded, []byte(receiptID)...)
		return append(encoded, rawDigest...), nil
	default:
		return nil, fmt.Errorf("runtime V1 rejects generation tag %d", tag)
	}
}

func staticDeclarationPreimage(
	nodeKind any,
	reference map[string]any,
	row map[string]any,
) ([]byte, error) {
	nodeKindValue, err := integerAsUint64(nodeKind)
	if err != nil || nodeKindValue > 10 {
		return nil, fmt.Errorf("invalid static node kind")
	}
	if len(reference) != 3 {
		return nil, fmt.Errorf("static declaration reference must have three fields")
	}
	outputIndex, err := integerAsUint64(reference["source_output_index"])
	if err != nil || outputIndex > 255 {
		return nil, fmt.Errorf("invalid static declaration output index")
	}
	rowKind, ok := reference["row_kind"].(string)
	if !ok {
		return nil, fmt.Errorf("invalid static declaration row kind")
	}
	rowID, ok := reference["row_id"].(string)
	if !ok || len(rowID) == 0 || len(rowID) > 256 ||
		!regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._:/-]{0,255}$`).MatchString(rowID) {
		return nil, fmt.Errorf("invalid static declaration row ID")
	}
	if !staticDeclarationOutputKindAllowed(outputIndex, rowKind) {
		return nil, fmt.Errorf("static declaration output/kind mismatch")
	}
	if !staticNodeKindAllowsRowKind(nodeKindValue, rowKind) {
		return nil, fmt.Errorf("static node/declaration kind mismatch")
	}
	canonicalRow, err := boundedJCS(row)
	if err != nil {
		return nil, fmt.Errorf("canonicalize static declaration row: %w", err)
	}
	preimage := bytes.NewBufferString("tetra-static-declaration-row-v1\x00")
	preimage.WriteByte(byte(nodeKindValue))
	preimage.WriteByte(byte(outputIndex))
	for _, field := range [][]byte{[]byte(rowKind), []byte(rowID), canonicalRow} {
		if uint64(len(field)) > uint64(^uint32(0)) {
			return nil, fmt.Errorf("static declaration field exceeds u32")
		}
		if err := binary.Write(preimage, binary.BigEndian, uint32(len(field))); err != nil {
			return nil, err
		}
		preimage.Write(field)
	}
	return preimage.Bytes(), nil
}

func staticDeclarationDigest(
	nodeKind any,
	reference map[string]any,
	row map[string]any,
) (string, error) {
	preimage, err := staticDeclarationPreimage(nodeKind, reference, row)
	if err != nil {
		return "", err
	}
	digest := sha256.Sum256(preimage)
	return hex.EncodeToString(digest[:]), nil
}

func staticDeclarationOutputKindAllowed(outputIndex uint64, rowKind string) bool {
	allowed := map[uint64]map[string]bool{
		1:  {"AUTHORITY_ENTRY": true},
		2:  {"OUTPUT_CONTENT": true},
		3:  {"PROOF_CONTRACT": true},
		6:  {"EXTERNAL_CAPABILITY": true},
		7:  {"TASK": true},
		9:  {"TASK_INPUT": true, "TASK_OUTPUT": true},
		10: {"EVIDENCE_CONTRACT": true},
		12: {
			"OLD_TASK_COVERAGE":     true,
			"NEW_TASK_COVERAGE":     true,
			"CROSS_PHASE_REFERENCE": true,
		},
	}
	return allowed[outputIndex][rowKind]
}

func staticNodeKindAllowsRowKind(nodeKind uint64, rowKind string) bool {
	allowed := map[uint64]map[string]bool{
		0: {
			"AUTHORITY_ENTRY":       true,
			"OUTPUT_CONTENT":        true,
			"PROOF_CONTRACT":        true,
			"TASK_INPUT":            true,
			"EXTERNAL_CAPABILITY":   true,
			"OLD_TASK_COVERAGE":     true,
			"NEW_TASK_COVERAGE":     true,
			"CROSS_PHASE_REFERENCE": true,
		},
		1:  {"TASK": true},
		2:  {"TASK_OUTPUT": true},
		3:  {"EVIDENCE_CONTRACT": true},
		4:  {"EVIDENCE_CONTRACT": true},
		5:  {"EVIDENCE_CONTRACT": true},
		6:  {"AUTHORITY_ENTRY": true},
		7:  {"EXTERNAL_CAPABILITY": true},
		8:  {"AUTHORITY_ENTRY": true},
		9:  {"EVIDENCE_CONTRACT": true},
		10: {"EVIDENCE_CONTRACT": true},
	}
	return allowed[nodeKind][rowKind]
}

func verifyStaticInvalidationGraphV3(
	graph map[string]any,
	expectation staticInvalidationExpectation,
) error {
	if graph["schema"] != "tetra.v1.invalidation-graph.v3" {
		return fmt.Errorf("static invalidation graph schema mismatch")
	}
	for field, expected := range map[string]string{
		"plan_authority_sha256":          expectation.planAuthoritySHA256,
		"task_io_sha256":                 expectation.taskIOSHA256,
		"output_content_registry_sha256": expectation.outputContentRegistrySHA256,
		"proof_registry_sha256":          expectation.proofRegistrySHA256,
		"proof_case_manifest_sha256":     expectation.proofCaseManifestSHA256,
		"adjacency_merkle_root_sha256":   expectation.adjacencyRootSHA256,
	} {
		if graph[field] != expected {
			return fmt.Errorf("static invalidation %s binding mismatch", field)
		}
	}
	if !canonicalJSONEqual(graph["limits"], invalidationGraphLimits()) {
		return fmt.Errorf("static invalidation graph limits mismatch")
	}
	canonicalGraph, err := boundedJCS(graph)
	if err != nil || len(canonicalGraph) > 16777216 {
		return fmt.Errorf("static invalidation graph exceeds serialization bound")
	}

	rawNodes, ok := graph["nodes"].([]any)
	if !ok || len(rawNodes) == 0 || len(rawNodes) > 16384 {
		return fmt.Errorf("static invalidation node count invalid")
	}
	nodeKinds := make(map[string]uint64, len(rawNodes))
	nodeOrder := make([]string, 0, len(rawNodes))
	for _, rawNode := range rawNodes {
		node, ok := rawNode.(map[string]any)
		if !ok || len(node) != 5 {
			return fmt.Errorf("static invalidation node shape invalid")
		}
		nodeKey, ok := node["node_key"].(string)
		if !ok || len(nodeKey) == 0 || len(nodeKey) > 256 {
			return fmt.Errorf("static invalidation node key invalid")
		}
		if _, duplicate := nodeKinds[nodeKey]; duplicate {
			return fmt.Errorf("duplicate static invalidation node %q", nodeKey)
		}
		nodeKind, err := integerAsUint64(node["node_kind"])
		if err != nil || nodeKind > 10 {
			return fmt.Errorf("static invalidation node kind invalid")
		}
		generation, ok := node["generation_ref"].(map[string]any)
		if !ok {
			return fmt.Errorf("static invalidation generation reference invalid")
		}
		if _, err := encodeStaticGenerationRefV1(generation); err != nil {
			return err
		}
		if generation["renderer_input_inventory_sha256"] !=
			expectation.inputInventorySHA256 {
			return fmt.Errorf("static invalidation INPUT inventory mismatch")
		}
		declaration, ok := node["declaration_ref"].(map[string]any)
		if !ok {
			return fmt.Errorf("static declaration reference invalid")
		}
		expectedDeclaration, exists := expectation.declarations[nodeKey]
		if !exists || !staticDeclarationRefsEqual(
			declaration,
			expectedDeclaration.reference,
		) {
			return fmt.Errorf("static declaration lookup mismatch for %q", nodeKey)
		}
		rowKind, _ := declaration["row_kind"].(string)
		if !staticNodeKindAllowsRowKind(nodeKind, rowKind) {
			return fmt.Errorf("static node/declaration kind mismatch")
		}
		contentDigest, err := staticDeclarationDigest(
			node["node_kind"],
			declaration,
			expectedDeclaration.row,
		)
		if err != nil || node["content_sha256"] != contentDigest {
			return fmt.Errorf("static declaration content digest mismatch")
		}
		nodeKinds[nodeKey] = nodeKind
		nodeOrder = append(nodeOrder, nodeKey)
	}
	if len(nodeKinds) != len(expectation.declarations) {
		return fmt.Errorf("static declaration set is incomplete")
	}

	rawOrder, ok := graph["topological_order"].([]any)
	if !ok || len(rawOrder) != len(nodeOrder) {
		return fmt.Errorf("static invalidation topological order invalid")
	}
	positions := make(map[string]int, len(rawOrder))
	for index, rawKey := range rawOrder {
		key, ok := rawKey.(string)
		if !ok || key != nodeOrder[index] {
			return fmt.Errorf("static invalidation order is not canonical")
		}
		if _, duplicate := positions[key]; duplicate {
			return fmt.Errorf("duplicate key in topological order")
		}
		positions[key] = index
	}

	rawEdges, ok := graph["direct_edges"].([]any)
	if !ok || len(rawEdges) > 65536 {
		return fmt.Errorf("static invalidation edge count invalid")
	}
	edges := make([]staticDirectEdge, 0, len(rawEdges))
	outDegree := make(map[string]int)
	for _, rawEdge := range rawEdges {
		edge, ok := rawEdge.(map[string]any)
		if !ok || len(edge) != 3 {
			return fmt.Errorf("static invalidation edge shape invalid")
		}
		source, sourceOK := edge["source_key"].(string)
		target, targetOK := edge["target_key"].(string)
		edgeKind, kindErr := integerAsUint64(edge["edge_kind"])
		if !sourceOK || !targetOK || kindErr != nil || edgeKind > 11 {
			return fmt.Errorf("static invalidation edge field invalid")
		}
		if _, exists := nodeKinds[source]; !exists {
			return fmt.Errorf("static invalidation edge source missing")
		}
		if _, exists := nodeKinds[target]; !exists || positions[source] >= positions[target] {
			return fmt.Errorf("static invalidation edge violates topological order")
		}
		outDegree[source]++
		if outDegree[source] > 512 {
			return fmt.Errorf("static invalidation out-degree exceeds limit")
		}
		edges = append(edges, staticDirectEdge{source: source, target: target})
	}
	for candidateIndex, candidate := range edges {
		if alternateStaticPath(candidate, candidateIndex, edges) {
			return fmt.Errorf("static invalidation contains a closure edge")
		}
	}
	return nil
}

func canonicalJSONEqual(left any, right any) bool {
	leftBytes, leftErr := boundedJCS(left)
	rightBytes, rightErr := boundedJCS(right)
	return leftErr == nil && rightErr == nil && bytes.Equal(leftBytes, rightBytes)
}

func staticDeclarationRefsEqual(left map[string]any, right map[string]any) bool {
	if len(left) != 3 || len(right) != 3 {
		return false
	}
	leftIndex, leftErr := integerAsUint64(left["source_output_index"])
	rightIndex, rightErr := integerAsUint64(right["source_output_index"])
	return leftErr == nil && rightErr == nil && leftIndex == rightIndex &&
		left["row_kind"] == right["row_kind"] && left["row_id"] == right["row_id"]
}

func alternateStaticPath(
	candidate staticDirectEdge,
	candidateIndex int,
	edges []staticDirectEdge,
) bool {
	type visit struct {
		key   string
		depth int
	}
	queue := []visit{{key: candidate.source}}
	bestDepth := map[string]int{candidate.source: 0}
	for len(queue) > 0 {
		current := queue[0]
		queue = queue[1:]
		for edgeIndex, edge := range edges {
			if edgeIndex == candidateIndex || edge.source != current.key {
				continue
			}
			depth := current.depth + 1
			if edge.target == candidate.target && depth >= 2 {
				return true
			}
			if previous, seen := bestDepth[edge.target]; seen && previous <= depth {
				continue
			}
			bestDepth[edge.target] = depth
			queue = append(queue, visit{key: edge.target, depth: depth})
		}
	}
	return false
}

func validExecutableBinding() map[string]any {
	return validExecutableBindingWithID("bootstrap-validator", '1')
}

func validExecutableBindingWithID(executableID string, objectDigest byte) map[string]any {
	return map[string]any{
		"executable_id":             executableID,
		"target_os":                 "linux",
		"target_arch":               "x86_64",
		"object_sha256":             digestHex(objectDigest),
		"source_tree_sha256":        digestHex('2'),
		"build_recipe_sha256":       digestHex('3'),
		"format":                    "ELF_STATIC",
		"interpreter_or_loader_id":  nil,
		"dependency_object_ids":     []any{},
		"subprocess_executable_ids": []any{},
		"configuration_object_ids":  []any{"validator-config"},
		"ca_bundle_object_id":       "ca-bundle",
		"capsule_tree_sha256":       digestHex('4'),
		"producer_receipt_sha256":   digestHex('5'),
	}
}

func validEngineAImplementation(executableDigest string) map[string]any {
	return map[string]any{
		"schema":                    "tetra.v1.engine-a-implementation-binding.v1",
		"role":                      "ENGINE_A_PRE_CONTEXT",
		"language":                  "GO",
		"implementation_family":     "NATIVE_STATIC_ELF",
		"source_language_profile":   "GO_NO_CGO",
		"executable_binding_sha256": executableDigest,
		"source_root_sha256":        digestHex('1'),
		"algorithm_spec_sha256":     digestHex('2'),
		"build_recipe_sha256":       digestHex('3'),
		"compile_toolchain_sha256":  digestHex('4'),
		"runtime_toolchain_sha256":  digestHex('5'),
		"dependency_closure_sha256": digestHex('6'),
		"schema_set_sha256":         digestHex('7'),
	}
}

func validEngineBImplementation(executableDigest string) map[string]any {
	return map[string]any{
		"schema":                    "tetra.v1.engine-b-implementation-binding.v1",
		"role":                      "ENGINE_B_FD_VALIDATOR",
		"language":                  "PYTHON",
		"implementation_family":     "CPYTHON_ISOLATED_CAPSULE",
		"source_language_profile":   "PYTHON_ISOLATED_NO_SITE",
		"executable_binding_sha256": executableDigest,
		"source_root_sha256":        digestHex('8'),
		"algorithm_spec_sha256":     digestHex('2'),
		"build_recipe_sha256":       digestHex('9'),
		"compile_toolchain_sha256":  digestHex('a'),
		"runtime_toolchain_sha256":  digestHex('b'),
		"dependency_closure_sha256": digestHex('c'),
		"schema_set_sha256":         digestHex('7'),
	}
}

func engineIndependencePolicy() map[string]any {
	return map[string]any{
		"required_distinct_dimensions": []any{
			"EXECUTABLE",
			"LANGUAGE_RUNTIME",
			"SOURCE_ROOT",
			"BUILD_RECIPE",
			"COMPILE_TOOLCHAIN",
			"RUNTIME_TOOLCHAIN",
			"DEPENDENCY_CLOSURE",
		},
		"shared_input_dimensions": []any{
			"ALGORITHM_SPEC",
			"SCHEMA_SET",
		},
		"digest_inequality_alone_sufficient": false,
		"alias_failure":                      "ENGINE_IMPLEMENTATION_ALIAS",
	}
}

func verifyFDUpperBound(profile map[string]any) error {
	pids, err := integerAsUint64(profile["pids"])
	if err != nil {
		return fmt.Errorf("pids: %w", err)
	}
	nofile, err := integerAsUint64(profile["per_process_nofile"])
	if err != nil {
		return fmt.Errorf("per_process_nofile: %w", err)
	}
	if nofile != 0 && pids > ^uint64(0)/nofile {
		return fmt.Errorf("file-descriptor upper bound overflows uint64")
	}
	want := pids * nofile
	got, err := strconv.ParseUint(profile["fd_upper_bound_u64"].(string), 10, 64)
	if err != nil {
		return fmt.Errorf("fd_upper_bound_u64: %w", err)
	}
	if got != want {
		return fmt.Errorf("fd upper bound = %d, want %d", got, want)
	}
	return nil
}

func integerAsUint64(value any) (uint64, error) {
	switch typed := value.(type) {
	case int:
		if typed < 0 {
			return 0, fmt.Errorf("negative integer")
		}
		return uint64(typed), nil
	case json.Number:
		return strconv.ParseUint(typed.String(), 10, 64)
	default:
		return 0, fmt.Errorf("unsupported integer type %T", value)
	}
}

func validCapacityLease() map[string]any {
	vector := map[string]any{
		"rss_bytes_u64":       "1073741824",
		"pids_u64":            "32",
		"fd_upper_bound_u64":  "16384",
		"workspace_bytes_u64": "2147483648",
	}
	return map[string]any{
		"schema":                     "tetra.v1.capacity-lease.v1",
		"round_u64":                  "1",
		"lease_nonce":                digestHex('1'),
		"boot_id":                    "12345678-1234-1234-1234-123456789abc",
		"controller_identity_sha256": digestHex('2'),
		"capacity_snapshot_sha256":   digestHex('3'),
		"selected_task_attempt_ids":  []any{"V1-000:1"},
		"reserved_vector":            vector,
		"per_task_vectors":           []any{vector},
		"issued_monotonic_ns_u64":    "1",
		"expires_monotonic_ns_u64":   "601",
		"cgroup_child_ids":           []any{"cgroup-1"},
		"project_quota_ids":          []any{"quota-1"},
	}
}

func publicationAttemptID(
	t *testing.T,
	channel string,
	intent string,
	nonce string,
	generation string,
) (string, int) {
	t.Helper()
	channelByte := byte(0)
	if channel == "FINAL" {
		channelByte = 1
	} else if channel != "RC" {
		t.Fatalf("unsupported publication channel %q", channel)
	}
	preimage := []byte("tetra-publication-attempt-v1\x00")
	preimage = append(preimage, channelByte)
	for _, item := range []struct {
		name  string
		value string
	}{
		{"intent", intent},
		{"nonce", nonce},
		{"generation", generation},
	} {
		decoded, err := hex.DecodeString(item.value)
		if err != nil || len(decoded) != sha256.Size {
			t.Fatalf("decode %s digest: %v", item.name, err)
		}
		preimage = append(preimage, decoded...)
	}
	digest := sha256.Sum256(preimage)
	return hex.EncodeToString(digest[:]), len(preimage)
}

func verifyPublicationAttemptIdentity(value map[string]any) error {
	channel, _ := value["channel"].(string)
	wantChannel := int64(0)
	if channel == "FINAL" {
		wantChannel = 1
	} else if channel != "RC" {
		return fmt.Errorf("unsupported channel %q", channel)
	}
	channelValue, err := integerAsUint64(value["channel_u8"])
	if err != nil || channelValue != uint64(wantChannel) {
		return fmt.Errorf("channel byte mismatch")
	}
	preimage := []byte("tetra-publication-attempt-v1\x00")
	preimage = append(preimage, byte(channelValue))
	for _, name := range []string{
		"intent_sha256", "intent_nonce", "execution_generation_id",
	} {
		digest, err := hex.DecodeString(value[name].(string))
		if err != nil || len(digest) != sha256.Size {
			return fmt.Errorf("%s is not raw32 lower hex", name)
		}
		preimage = append(preimage, digest...)
	}
	if len(preimage) != 126 {
		return fmt.Errorf("preimage length = %d", len(preimage))
	}
	got := sha256.Sum256(preimage)
	if hex.EncodeToString(got[:]) != value["publication_attempt_id"] {
		return fmt.Errorf("publication attempt digest mismatch")
	}
	return nil
}

func roadmapTransactionID(
	controller string,
	bootID string,
	plan string,
	nonce string,
	head string,
) (string, int, error) {
	preimage := []byte("tetra-roadmap-transaction-id-v1\x00")
	for _, encoded := range []struct {
		name  string
		value string
		size  int
	}{
		{"controller", controller, 32},
		{"boot_id", strings.ReplaceAll(bootID, "-", ""), 16},
		{"plan", plan, 32},
		{"nonce", nonce, 32},
		{"head", head, 20},
	} {
		decoded, err := hex.DecodeString(encoded.value)
		if err != nil || len(decoded) != encoded.size {
			return "", 0, fmt.Errorf(
				"invalid %s transaction component",
				encoded.name,
			)
		}
		lengthPrefix := make([]byte, 4)
		binary.BigEndian.PutUint32(lengthPrefix, uint32(len(decoded)))
		preimage = append(preimage, lengthPrefix...)
		preimage = append(preimage, decoded...)
	}
	digest := sha256.Sum256(preimage)
	return hex.EncodeToString(digest[:]), len(preimage), nil
}

func controllerIdentityDigest(
	bundleDigest string,
	runnerBindingDigest string,
	kernelDigest string,
	capsuleDigest string,
) (string, error) {
	preimage := []byte("tetra-controller-identity-v1\x00")
	for _, item := range []struct {
		name  string
		value string
	}{
		{"bundle", bundleDigest},
		{"runner", runnerBindingDigest},
		{"kernel", kernelDigest},
		{"capsule", capsuleDigest},
	} {
		decoded, err := hex.DecodeString(item.value)
		if err != nil || len(decoded) != sha256.Size {
			return "", fmt.Errorf("invalid controller %s digest", item.name)
		}
		preimage = append(preimage, decoded...)
	}
	digest := sha256.Sum256(preimage)
	return hex.EncodeToString(digest[:]), nil
}

func executionGenerationProjection(generation map[string]any) map[string]any {
	return map[string]any{
		"plan_authority_sha256":            generation["plan_authority_sha256"],
		"baseline_parent_git_oid":          generation["baseline_parent_git_oid"],
		"baseline_commit_git_oid":          generation["baseline_commit_git_oid"],
		"baseline_tree_sha256":             generation["baseline_tree_sha256"],
		"bootstrap_trust_bundle_sha256":    generation["bootstrap_trust_bundle_sha256"],
		"workflow_execution_kernel_sha256": generation["workflow_execution_kernel_sha256"],
		"controller_identity_sha256":       generation["controller_identity_sha256"],
		"created_boot_id":                  generation["created_boot_id"],
		"created_monotonic_ns_u64":         generation["created_monotonic_ns_u64"],
	}
}

func bindExecutionGenerationID(generation map[string]any) {
	generation["execution_generation_id"] = mustJCSDigest(
		"tetra-execution-generation-id-v1\x00",
		executionGenerationProjection(generation),
	)
}

func validRootIdentity(device, inode string) map[string]any {
	return map[string]any{
		"device_u64":    device,
		"inode_u64":     inode,
		"owner_uid_u64": "1000",
		"mode":          "0700",
	}
}

func validFileDescriptor(
	role string,
	fd int,
	device string,
	inode string,
) map[string]any {
	fileType := "REGULAR"
	access := "READ_ONLY"
	mode := "0400"
	if role == "VALIDATION_ROOT" {
		fileType = "DIRECTORY"
		mode = "0700"
	}
	if role == "REPORT" {
		access = "READ_WRITE"
		mode = "0600"
	}
	result := map[string]any{
		"role":          role,
		"fd_u32":        fd,
		"file_type":     fileType,
		"access_mode":   access,
		"device_u64":    device,
		"inode_u64":     inode,
		"owner_uid_u64": "1000",
		"mode":          mode,
	}
	if role == "REPORT" {
		result["file_type"] = "MEMFD_REGULAR"
		result["storage_kind"] = "LINUX_MEMFD"
		result["initial_size_u64"] = "0"
		result["sealing_capability"] = "MFD_ALLOW_SEALING"
	}
	return result
}

func validActorP05CohortPlan() map[string]any {
	return map[string]any{
		"schema":                    "tetra.v1.actor-p05-parallel-cohort-plan.v1",
		"decision_id":               "P53-ACTOR-P05-COMMON-BASE-COHORT-V1",
		"cohort_id":                 "ACTOR-P05-BCD-V1",
		"base_task":                 "V1-066A",
		"members":                   []any{"V1-066B", "V1-066C", "V1-066D"},
		"merge_order":               []any{"V1-066B", "V1-066C", "V1-066D"},
		"integrator":                "V1-066E",
		"member_base_policy":        "EXACT_COMMON_BASE",
		"child_reseal_policy":       "FORBIDDEN_AFTER_SIBLING_MERGE",
		"command_path_access":       "READ_ONLY",
		"command_path_output_owner": nil,
		"inferred_writers_allowed":  false,
		"member_count":              3,
		"retry_limit":               0,
		"merge_writer_count":        1,
	}
}

func actorP05WritePaths(memberID string) []any {
	return map[string][]any{
		"V1-066B": {
			"compiler/runtime/actorsrt/compiler_contract.go",
			"compiler/runtime/actorsrt/compiler_contract_test.go",
		},
		"V1-066C": {
			"compiler/runtime/actorsrt/runtime_contract.go",
			"compiler/runtime/actorsrt/runtime_contract_test.go",
		},
		"V1-066D": {
			"compiler/runtime/actorsrt/kernel_contract.go",
			"compiler/runtime/actorsrt/kernel_contract_test.go",
		},
	}[memberID]
}

func actorP05SiblingPaths(memberID string) []any {
	result := make([]any, 0, 4)
	for _, siblingID := range []string{"V1-066B", "V1-066C", "V1-066D"} {
		if siblingID != memberID {
			result = append(result, actorP05WritePaths(siblingID)...)
		}
	}
	sort.Slice(result, func(left, right int) bool {
		return result[left].(string) < result[right].(string)
	})
	return result
}

func validActorP05CohortMember(
	memberID string,
	digestOffset int,
	producedTime string,
) map[string]any {
	writePaths := actorP05WritePaths(memberID)
	absenceProof := map[string]any{
		"schema":                    "tetra.v1.actor-p05-sibling-absence-proof.v1",
		"profile":                   "WK_EXE_06_FUTURE_RUNTIME_SCHEMA_ONLY",
		"producer":                  "WK-EXE-06",
		"instance_status":           "SCHEMA_ONLY_UNTIL_PRODUCED",
		"cohort_id":                 "ACTOR-P05-BCD-V1",
		"member_id":                 memberID,
		"common_base_commit":        strings.Repeat("a", 40),
		"common_base_tree_sha256":   digestIndex(300),
		"absent_paths":              actorP05SiblingPaths(memberID),
		"observed_path_count":       4,
		"observation_scope":         "COMMON_BASE_WORKTREE_BEFORE_MEMBER_EXECUTION",
		"result":                    "ABSENT",
		"observed_monotonic_ns_u64": strconv.Itoa(digestOffset - 280),
	}
	return map[string]any{
		"schema":                         "tetra.v1.actor-p05-cohort-member-receipt.v1",
		"profile":                        "WK_EXE_06_FUTURE_RUNTIME_SCHEMA_ONLY",
		"producer":                       "WK-EXE-06",
		"instance_status":                "SCHEMA_ONLY_UNTIL_PRODUCED",
		"cohort_id":                      "ACTOR-P05-BCD-V1",
		"member_id":                      memberID,
		"base_task":                      "V1-066A",
		"common_base_commit":             strings.Repeat("a", 40),
		"common_base_tree_sha256":        digestIndex(300),
		"isolated_worktree_root_sha256":  digestIndex(digestOffset),
		"go_cache_root_sha256":           digestIndex(digestOffset + 1),
		"scratch_root_sha256":            digestIndex(digestOffset + 2),
		"raw_evidence_root_sha256":       digestIndex(digestOffset + 3),
		"command_input_root_sha256":      digestIndex(digestOffset + 4),
		"explicit_write_paths":           writePaths,
		"explicit_write_set_root_sha256": digestIndex(digestOffset + 5),
		"explicit_write_count":           len(writePaths),
		"sibling_absence_proof":          absenceProof,
		"sibling_absence_proof_sha256": mustJCSDigest(
			"tetra-actor-p05-sibling-absence-proof-v1\x00",
			absenceProof,
		),
		"sibling_absence_proof_digest_domain": "tetra-actor-p05-sibling-absence-proof-v1\x00",
		"member_test_evidence_sha256":         digestIndex(digestOffset + 7),
		"command_path_access":                 "READ_ONLY",
		"command_path_output_owner":           nil,
		"inferred_writer_count":               0,
		"undeclared_write_count":              0,
		"sibling_reference_count":             0,
		"cache_scratch_escape_count":          0,
		"child_reseal_state":                  "SEALED_ON_COMMON_BASE_ONLY",
		"merged_validity_claim":               false,
		"result":                              "PASS",
		"produced_monotonic_ns_u64":           producedTime,
	}
}

func validActorP05CohortAcceptance() map[string]any {
	plan := validActorP05CohortPlan()
	memberB := validActorP05CohortMember("V1-066B", 310, "40")
	memberC := validActorP05CohortMember("V1-066C", 320, "50")
	memberD := validActorP05CohortMember("V1-066D", 330, "60")
	const memberDomain = "tetra-actor-p05-cohort-member-receipt-v1\x00"
	return map[string]any{
		"schema":                       "tetra.v1.actor-p05-cohort-acceptance.v1",
		"profile":                      "WK_EXE_06_FUTURE_RUNTIME_SCHEMA_ONLY",
		"producer":                     "WK-EXE-06",
		"instance_status":              "SCHEMA_ONLY_UNTIL_PRODUCED",
		"technical_promotion_eligible": false,
		"cohort_plan":                  plan,
		"cohort_plan_sha256": mustJCSDigest(
			"tetra-actor-p05-parallel-cohort-plan-v1\x00",
			plan,
		),
		"cohort_plan_digest_domain":          "tetra-actor-p05-parallel-cohort-plan-v1\x00",
		"common_base_commit":                 strings.Repeat("a", 40),
		"common_base_tree_sha256":            digestIndex(300),
		"member_b_receipt":                   memberB,
		"member_b_receipt_sha256":            mustJCSDigest(memberDomain, memberB),
		"member_c_receipt":                   memberC,
		"member_c_receipt_sha256":            mustJCSDigest(memberDomain, memberC),
		"member_d_receipt":                   memberD,
		"member_d_receipt_sha256":            mustJCSDigest(memberDomain, memberD),
		"member_receipt_digest_domain":       memberDomain,
		"child_receipt_count":                3,
		"merge_order":                        []any{"V1-066B", "V1-066C", "V1-066D"},
		"child_reseal_count":                 0,
		"inferred_writer_count":              0,
		"write_set_overlap_count":            0,
		"merge_conflict_count":               0,
		"merge_output_tree_sha256":           digestIndex(340),
		"integrator":                         "V1-066E",
		"combined_validation_receipt_sha256": digestIndex(341),
		"combined_validation_result":         "PASS",
		"accepted_monotonic_ns_u64":          "65",
	}
}

func validStagedValidationContext() map[string]any {
	planAuthority := digestHex('2')
	controllerID := digestHex('3')
	bootID := "12345678-1234-1234-1234-123456789abc"
	head := strings.Repeat("1", 40)
	nonce := digestHex('4')
	transactionID, preimageBytes, err := roadmapTransactionID(
		controllerID,
		bootID,
		planAuthority,
		nonce,
		head,
	)
	if err != nil || preimageBytes != 184 {
		panic("invalid transaction fixture")
	}
	stageRoot := validRootIdentity("10", "20")
	validationRoot := validRootIdentity("10", "21")
	fileRows := validStageFileRows()
	inputInventory := mustInventoryDigest(
		"tetra-staged-input-inventory-v2\x00",
		filterStageFileRows(fileRows, "SNAPSHOT"),
	)
	stagedInventory := mustInventoryDigest(
		"tetra-staged-output-inventory-v2\x00",
		filterStageFileRows(fileRows, "STAGED"),
	)
	validationInventory := mustInventoryDigest(
		"tetra-validation-root-inventory-v2\x00",
		fileRows,
	)
	owner := map[string]any{
		"schema":                         "tetra.v1.stage-owner.v1",
		"transaction_id":                 transactionID,
		"transaction_id_domain":          "tetra-roadmap-transaction-id-v1\x00",
		"transaction_id_preimage_bytes":  184,
		"transaction_id_preimage_layout": transactionPreimageLayout,
		"controller_identity_sha256":     controllerID,
		"boot_id":                        bootID,
		"captured_git_head":              head,
		"owner_uid_u64":                  "1000",
		"root_identity":                  stageRoot,
		"plan_authority_sha256":          planAuthority,
		"nonce_256_sha256":               nonce,
	}
	ownerDigest := mustJCSDigest("tetra-stage-owner-v1\x00", owner)
	journal := map[string]any{
		"schema":                           "tetra.v1.prepared-journal-core.v2",
		"transaction_id":                   transactionID,
		"stage_owner_sha256":               ownerDigest,
		"captured_git_head":                head,
		"source_inventory_sha256":          inputInventory,
		"stage_inventory_sha256":           stagedInventory,
		"validation_root_inventory_sha256": validationInventory,
		"ordered_output_rows":              validJournalOutputRows(transactionID, stageRoot),
	}
	journalDigest := mustJCSDigest("tetra-prepared-journal-core-v2\x00", journal)
	executable := validExecutableBinding()
	engineAExecutable := validExecutableBindingWithID("proof-engine-a", 'a')
	executableDigest := mustJCSDigest("tetra-executable-binding-v1\x00", executable)
	engineAExecutableDigest := mustJCSDigest(
		"tetra-executable-binding-v1\x00",
		engineAExecutable,
	)
	engineAImplementation := validEngineAImplementation(engineAExecutableDigest)
	engineBImplementation := validEngineBImplementation(executableDigest)
	workflowKernelDigest := digestHex('8')
	trustBundle := map[string]any{
		"schema":                           "tetra.v1.bootstrap-trust-bundle.v1",
		"target":                           "linux-x64",
		"git_object_format":                "sha1",
		"workflow_execution_kernel_sha256": workflowKernelDigest,
		"tool_capsule_tree_sha256":         executable["capsule_tree_sha256"],
		"bootstrap_runner": validExecutableBindingWithID(
			"bootstrap-runner",
			'6',
		),
		"bootstrap_validator": executable,
		"proof_engine_a":      engineAExecutable,
		"proof_engine_b": validExecutableBindingWithID(
			"proof-engine-b",
			'b',
		),
		"staged_engine_a_implementation":    engineAImplementation,
		"staged_engine_b_implementation":    engineBImplementation,
		"staged_engine_independence_policy": engineIndependencePolicy(),
		"seal_verifier": validExecutableBindingWithID(
			"seal-verifier",
			'c',
		),
		"schema_set_sha256":             digestHex('d'),
		"dynamic_dependency_set_sha256": digestHex('e'),
		"toolchain_provenance_sha256":   digestHex('f'),
		"producer_receipt_sha256":       digestHex('0'),
	}
	trustBundleDigest := mustJCSDigest(
		"tetra-bootstrap-trust-bundle-v1\x00",
		trustBundle,
	)
	runnerBindingDigest := mustJCSDigest(
		"tetra-executable-binding-v1\x00",
		trustBundle["bootstrap_runner"].(map[string]any),
	)
	controllerID, err = controllerIdentityDigest(
		trustBundleDigest,
		runnerBindingDigest,
		workflowKernelDigest,
		executable["capsule_tree_sha256"].(string),
	)
	if err != nil {
		panic(err)
	}
	executionGeneration := map[string]any{
		"schema":                           "tetra.v1.execution-generation.v1",
		"execution_generation_id":          digestHex('0'),
		"execution_generation_id_domain":   "tetra-execution-generation-id-v1\x00",
		"execution_generation_id_rule":     "SHA256_DOMAIN_THEN_RFC8785_ANCESTOR_PROJECTION",
		"plan_authority_sha256":            planAuthority,
		"baseline_parent_git_oid":          strings.Repeat("0", 40),
		"baseline_commit_git_oid":          head,
		"baseline_tree_sha256":             digestIndex(350),
		"bootstrap_trust_bundle_sha256":    trustBundleDigest,
		"workflow_execution_kernel_sha256": workflowKernelDigest,
		"controller_identity_sha256":       controllerID,
		"created_boot_id":                  bootID,
		"created_monotonic_ns_u64":         "10",
	}
	bindExecutionGenerationID(executionGeneration)
	executionGenerationID := executionGeneration["execution_generation_id"]
	executionGenerationDigest := mustJCSDigest(
		"tetra-execution-generation-v1\x00",
		executionGeneration,
	)
	transactionID, preimageBytes, err = roadmapTransactionID(
		controllerID,
		bootID,
		planAuthority,
		nonce,
		head,
	)
	if err != nil || preimageBytes != 184 {
		panic("invalid anchored transaction fixture")
	}
	owner["transaction_id"] = transactionID
	owner["execution_generation_id"] = executionGenerationID
	owner["controller_identity_sha256"] = controllerID
	ownerDigest = mustJCSDigest("tetra-stage-owner-v1\x00", owner)
	journal["transaction_id"] = transactionID
	journal["stage_owner_sha256"] = ownerDigest
	rebindJournalBackupPreimages(journal, transactionID, stageRoot)
	journalDigest = mustJCSDigest("tetra-prepared-journal-core-v2\x00", journal)
	launchReceipt := map[string]any{
		"schema":                      "tetra.v1.controller-launch-receipt.v1",
		"transaction_id":              transactionID,
		"execution_generation_id":     executionGenerationID,
		"execution_generation_sha256": executionGenerationDigest,
		"controller_identity_sha256":  controllerID,
		"boot_id":                     bootID,
		"executable_binding_sha256":   executableDigest,
		"validation_root_descriptor":  validFileDescriptor("VALIDATION_ROOT", 3, "10", "21"),
		"context_descriptor":          validFileDescriptor("CONTEXT", 4, "10", "22"),
		"report_descriptor":           validFileDescriptor("REPORT", 5, "10", "23"),
		"descriptor_count":            3,
		"authoritative_argv_shape":    "--root-fd FD --context-fd FD --report-fd FD --all",
		"launch_monotonic_ns_u64":     "100",
	}
	launchReceiptDigest := mustJCSDigest(
		"tetra-controller-launch-receipt-v1\x00",
		launchReceipt,
	)
	launch := map[string]any{
		"schema":                                  "tetra.v1.validator-launch-binding.v1",
		"executable_binding":                      executable,
		"executable_binding_sha256":               executableDigest,
		"executable_binding_digest_domain":        "tetra-executable-binding-v1\x00",
		"bootstrap_trust_bundle_sha256":           trustBundleDigest,
		"controller_launch_receipt":               launchReceipt,
		"controller_launch_receipt_sha256":        launchReceiptDigest,
		"controller_launch_receipt_digest_domain": "tetra-controller-launch-receipt-v1\x00",
		"jcs_canonicalization":                    "RFC8785",
		"digest_preimage_framing":                 "DOMAIN_BYTES_THEN_JCS_OBJECT_BYTES",
		"authority_role_fd_count":                 3,
		"authority_fd_scope":                      "ROOT_CONTEXT_REPORT_ONLY",
		"runtime_fd_table_claim":                  "NO_CLAIM_ABOUT_ORDINARY_RUNTIME_FILE_DESCRIPTORS",
		"capsule_loader_allowance":                capsuleLoaderAllowance,
		"authoritative_entry_path_policy":         authoritativeEntryPathPolicy,
		"measurement_scope":                       controllerMeasurementScope,
		"ambient_path_access":                     "FORBIDDEN",
	}
	launchDigest := mustJCSDigest("tetra-validator-launch-binding-v1\x00", launch)
	stageCopy := map[string]any{
		"schema":                                 "tetra.v1.stage-copy-receipt.v1",
		"producer":                               "WK-EXE-06",
		"instance_status":                        "SCHEMA_ONLY_UNTIL_PRODUCED",
		"transaction_id":                         transactionID,
		"boot_id":                                bootID,
		"stage_root_identity":                    stageRoot,
		"validation_root_identity":               validationRoot,
		"input_inventory_sha256":                 inputInventory,
		"original_stage_inventory_before_sha256": stagedInventory,
		"original_stage_inventory_after_sha256":  stagedInventory,
		"copied_staged_subset_inventory_sha256":  stagedInventory,
		"validation_root_inventory_sha256":       validationInventory,
		"ordered_file_rows":                      stageFileRowsAsAny(fileRows),
		"transaction_output_count":               16,
		"projected_content_output_count":         15,
		"terminal_pointer_output_count":          1,
		"copy_policy":                            "NEW_INODE_BYTE_COPY_FSYNC_NO_SYMLINK_HARDLINK_REFLINK",
		"copied_bytes_u64":                       "1736",
		"copy_started_monotonic_ns_u64":          "70",
		"copy_finished_monotonic_ns_u64":         "80",
		"resource_limits":                        validationResourceLimits(),
	}
	stageCopyDigest := mustJCSDigest("tetra-stage-copy-receipt-v1\x00", stageCopy)
	engineAImplementationDigest := mustJCSDigest(
		"tetra-engine-a-implementation-binding-v1\x00",
		engineAImplementation,
	)
	engineA := map[string]any{
		"schema":                                     "tetra.v1.staged-validation-engine-a-verdict.v1",
		"producer":                                   "WK-EXE-06",
		"instance_status":                            "SCHEMA_ONLY_UNTIL_PRODUCED",
		"engine":                                     "ENGINE_A_PRE_CONTEXT",
		"implementation_binding":                     engineAImplementation,
		"implementation_binding_sha256":              engineAImplementationDigest,
		"implementation_binding_digest_domain":       "tetra-engine-a-implementation-binding-v1\x00",
		"engine_executable_binding_sha256":           engineAExecutableDigest,
		"transaction_id":                             transactionID,
		"boot_id":                                    bootID,
		"input_inventory_sha256":                     inputInventory,
		"staged_subset_inventory_sha256":             stagedInventory,
		"validation_root_inventory_sha256":           validationInventory,
		"authority_set_sha256":                       digestHex('b'),
		"plan_authority_sha256":                      planAuthority,
		"product_task_count":                         136,
		"product_hard_edge_count":                    295,
		"conditional_edge_count":                     3,
		"bootstrap_node_count":                       6,
		"bootstrap_hard_edge_count":                  5,
		"product_bootstrap_boundary_hard_edge_count": 1,
		"unified_node_count":                         142,
		"unified_hard_edge_count":                    301,
		"cycle_count":                                0,
		"forward_contradiction_count":                0,
		"result":                                     "PASS",
		"started_monotonic_ns_u64":                   "85",
		"finished_monotonic_ns_u64":                  "90",
	}
	engineADigest := mustJCSDigest(
		"tetra-staged-validation-engine-a-verdict-v1\x00",
		engineA,
	)
	cohortAcceptance := validActorP05CohortAcceptance()
	cohortAcceptanceDigest := mustJCSDigest(
		"tetra-actor-p05-cohort-acceptance-v1\x00",
		cohortAcceptance,
	)
	return map[string]any{
		"schema":                                    "tetra.v1.staged-validation-context.v2",
		"profile":                                   "WK_EXE_06_FUTURE_RUNTIME_SCHEMA_ONLY",
		"producer":                                  "WK-EXE-06",
		"instance_status":                           "SCHEMA_ONLY_UNTIL_PRODUCED",
		"decision_authority":                        decisionAuthority,
		"context_digest_domain":                     "tetra-staged-validation-context-v2\x00",
		"jcs_canonicalization":                      "RFC8785",
		"jcs_profile":                               runtimeJCSProfile(),
		"digest_preimage_framing":                   "DOMAIN_BYTES_THEN_JCS_OBJECT_BYTES",
		"transaction_id":                            transactionID,
		"boot_id":                                   bootID,
		"execution_generation_id":                   executionGenerationID,
		"execution_generation":                      executionGeneration,
		"execution_generation_sha256":               executionGenerationDigest,
		"execution_generation_digest_domain":        "tetra-execution-generation-v1\x00",
		"controller_identity_sha256":                controllerID,
		"controller_identity_digest_domain":         "tetra-controller-identity-v1\x00",
		"controller_identity_preimage_layout":       controllerIdentityPreimageLayout,
		"stage_owner":                               owner,
		"stage_owner_sha256":                        ownerDigest,
		"stage_owner_digest_domain":                 "tetra-stage-owner-v1\x00",
		"stage_root_identity":                       stageRoot,
		"original_stage_observation":                originalStageContextNonclaim,
		"validation_root_identity":                  validationRoot,
		"captured_git_head":                         strings.Repeat("1", 40),
		"input_inventory_sha256":                    inputInventory,
		"authority_registry_sha256":                 digestHex('6'),
		"staged_output_set_sha256":                  stagedInventory,
		"validation_root_inventory_sha256":          validationInventory,
		"expected_authority_pointer_sha256":         digestHex('7'),
		"plan_authority_sha256":                     planAuthority,
		"bootstrap_trust_bundle":                    trustBundle,
		"bootstrap_trust_bundle_sha256":             trustBundleDigest,
		"bootstrap_trust_bundle_digest_domain":      "tetra-bootstrap-trust-bundle-v1\x00",
		"workflow_execution_kernel_sha256":          workflowKernelDigest,
		"workflow_execution_kernel_path":            workflowKernelPath,
		"workflow_execution_kernel_digest_rule":     "SHA256_RAW_FILE_BYTES",
		"tool_capsule_tree_sha256":                  executable["capsule_tree_sha256"],
		"prepared_journal_core":                     journal,
		"prepared_journal_core_sha256":              journalDigest,
		"prepared_journal_core_digest_domain":       "tetra-prepared-journal-core-v2\x00",
		"stage_copy_receipt":                        stageCopy,
		"stage_copy_receipt_sha256":                 stageCopyDigest,
		"stage_copy_receipt_digest_domain":          "tetra-stage-copy-receipt-v1\x00",
		"validator_launch_binding":                  launch,
		"validator_launch_binding_sha256":           launchDigest,
		"validator_launch_binding_digest_domain":    "tetra-validator-launch-binding-v1\x00",
		"engine_a_verdict":                          engineA,
		"engine_a_verdict_sha256":                   engineADigest,
		"engine_a_verdict_digest_domain":            "tetra-staged-validation-engine-a-verdict-v1\x00",
		"engine_independence_policy":                engineIndependencePolicy(),
		"actor_p05_cohort_acceptance":               cohortAcceptance,
		"actor_p05_cohort_acceptance_sha256":        cohortAcceptanceDigest,
		"actor_p05_cohort_acceptance_digest_domain": "tetra-actor-p05-cohort-acceptance-v1\x00",
		"chronology_policy":                         validationChronologyPolicy,
		"inventory_digest_policy":                   inventoryDigestPolicy(),
		"authority_digest_policy":                   authorityDigestPolicy(),
		"resource_limits":                           validationResourceLimits(),
		"recovery_authority":                        recoveryAuthority,
		"file_rows":                                 stageFileRowsAsAny(fileRows),
	}
}

func validStagedValidationReport(context map[string]any) map[string]any {
	contextDigest := mustJCSDigest(
		"tetra-staged-validation-context-v2\x00",
		context,
	)
	launch := context["validator_launch_binding"].(map[string]any)
	engineA := context["engine_a_verdict"].(map[string]any)
	trustBundle := context["bootstrap_trust_bundle"].(map[string]any)
	engineBImplementation := trustBundle["staged_engine_b_implementation"].(map[string]any)
	engineBImplementationDigest := mustJCSDigest(
		"tetra-engine-b-implementation-binding-v1\x00",
		engineBImplementation,
	)
	engineB := map[string]any{
		"schema":                                     "tetra.v1.staged-validation-engine-b-verdict.v1",
		"producer":                                   "WK-EXE-06",
		"instance_status":                            "SCHEMA_ONLY_UNTIL_PRODUCED",
		"engine":                                     "ENGINE_B_FD_VALIDATOR",
		"implementation_binding":                     engineBImplementation,
		"implementation_binding_sha256":              engineBImplementationDigest,
		"implementation_binding_digest_domain":       "tetra-engine-b-implementation-binding-v1\x00",
		"engine_executable_binding_sha256":           launch["executable_binding_sha256"],
		"transaction_id":                             context["transaction_id"],
		"boot_id":                                    context["boot_id"],
		"staged_validation_context_sha256":           contextDigest,
		"input_inventory_sha256":                     context["input_inventory_sha256"],
		"staged_subset_pass1_sha256":                 context["staged_output_set_sha256"],
		"validation_full_pass1_sha256":               context["validation_root_inventory_sha256"],
		"staged_subset_pass2_sha256":                 context["staged_output_set_sha256"],
		"validation_full_pass2_sha256":               context["validation_root_inventory_sha256"],
		"authority_set_sha256":                       engineA["authority_set_sha256"],
		"plan_authority_sha256":                      context["plan_authority_sha256"],
		"product_task_count":                         136,
		"product_hard_edge_count":                    295,
		"conditional_edge_count":                     3,
		"bootstrap_node_count":                       6,
		"bootstrap_hard_edge_count":                  5,
		"product_bootstrap_boundary_hard_edge_count": 1,
		"unified_node_count":                         142,
		"unified_hard_edge_count":                    301,
		"cycle_count":                                0,
		"forward_contradiction_count":                0,
		"result":                                     "PASS",
		"pass1_started_monotonic_ns_u64":             "101",
		"pass1_finished_monotonic_ns_u64":            "105",
		"pass2_started_monotonic_ns_u64":             "106",
		"pass2_finished_monotonic_ns_u64":            "110",
	}
	engineBDigest := mustJCSDigest(
		"tetra-staged-validation-engine-b-verdict-v1\x00",
		engineB,
	)
	report := map[string]any{
		"schema":                                     "tetra.v1.staged-validation-report.v2",
		"profile":                                    "WK_EXE_06_FUTURE_RUNTIME_SCHEMA_ONLY",
		"producer":                                   "WK-EXE-06",
		"instance_status":                            "SCHEMA_ONLY_UNTIL_PRODUCED",
		"promotion_eligible":                         false,
		"decision_authority":                         decisionAuthority,
		"report_digest_domain":                       "tetra-staged-validation-report-v2\x00",
		"jcs_profile":                                runtimeJCSProfile(),
		"digest_preimage_framing":                    "DOMAIN_BYTES_THEN_JCS_OBJECT_BYTES",
		"state":                                      "SEALED_PENDING_CONTROLLER_ACCEPTANCE",
		"transaction_id":                             context["transaction_id"],
		"boot_id":                                    context["boot_id"],
		"staged_validation_context_sha256":           contextDigest,
		"validator_launch_binding_sha256":            context["validator_launch_binding_sha256"],
		"validator_executable_binding_sha256":        launch["executable_binding_sha256"],
		"validator_measurement_scope":                controllerMeasurementScope,
		"authority_fd_scope":                         authorityFDScope,
		"engine_a_verdict_sha256":                    context["engine_a_verdict_sha256"],
		"engine_b_verdict":                           engineB,
		"engine_b_verdict_sha256":                    engineBDigest,
		"engine_b_verdict_digest_domain":             "tetra-staged-validation-engine-b-verdict-v1\x00",
		"validation_full_pass1_sha256":               context["validation_root_inventory_sha256"],
		"staged_subset_pass1_sha256":                 context["staged_output_set_sha256"],
		"validation_full_pass2_sha256":               context["validation_root_inventory_sha256"],
		"staged_subset_pass2_sha256":                 context["staged_output_set_sha256"],
		"pass1_started_monotonic_ns_u64":             "101",
		"pass1_finished_monotonic_ns_u64":            "105",
		"pass2_started_monotonic_ns_u64":             "106",
		"pass2_finished_monotonic_ns_u64":            "110",
		"authority_set_sha256":                       engineA["authority_set_sha256"],
		"original_stage_observation_nonclaim":        originalStageReportNonclaim,
		"product_task_count":                         136,
		"product_hard_edge_count":                    295,
		"conditional_edge_count":                     3,
		"bootstrap_node_count":                       6,
		"bootstrap_hard_edge_count":                  5,
		"product_bootstrap_boundary_hard_edge_count": 1,
		"unified_node_count":                         142,
		"unified_hard_edge_count":                    301,
		"cycle_count":                                0,
		"forward_contradiction_count":                0,
		"result":                                     "PASS",
		"report_storage_policy":                      reportStoragePolicy,
		"report_jcs_bytes_u64":                       "0",
		"validator_readback_verified":                true,
		"report_memfd_seals": []any{
			"F_SEAL_WRITE", "F_SEAL_GROW", "F_SEAL_SHRINK", "F_SEAL_SEAL",
		},
		"controller_acceptance_requirement": "CONTROLLER_VALIDATION_ACCEPTANCE_V1_REQUIRED_FOR_PROMOTION",
		"resource_limits":                   validationResourceLimits(),
		"produced_monotonic_ns_u64":         "120",
	}
	for iteration := 0; iteration < 4; iteration++ {
		raw, err := boundedJCS(report)
		if err != nil {
			panic(err)
		}
		encodedLength := strconv.Itoa(len(raw))
		if report["report_jcs_bytes_u64"] == encodedLength {
			return report
		}
		report["report_jcs_bytes_u64"] = encodedLength
	}
	panic("report JCS length did not stabilize")
}

func validAuthoringValidationContext() map[string]any {
	rows := validStageFileRows()
	inputInventory := mustInventoryDigest(
		"tetra-staged-input-inventory-v2\x00",
		filterStageFileRows(rows, "SNAPSHOT"),
	)
	stagedInventory := mustInventoryDigest(
		"tetra-staged-output-inventory-v2\x00",
		filterStageFileRows(rows, "STAGED"),
	)
	validationInventory := mustInventoryDigest(
		"tetra-validation-root-inventory-v2\x00",
		rows,
	)
	root := validRootIdentity("20", "30")
	stageCopy := map[string]any{
		"schema":                                 "tetra.v1.authoring-stage-copy-receipt.v1",
		"provenance_scope":                       authoringCopyProvenance,
		"validation_root_identity":               root,
		"captured_git_head":                      strings.Repeat("2", 40),
		"input_inventory_sha256":                 inputInventory,
		"original_stage_inventory_before_sha256": stagedInventory,
		"original_stage_inventory_after_sha256":  stagedInventory,
		"copied_staged_subset_inventory_sha256":  stagedInventory,
		"validation_root_inventory_sha256":       validationInventory,
		"ordered_file_rows":                      stageFileRowsAsAny(rows),
		"transaction_output_count":               16,
		"projected_content_output_count":         15,
		"terminal_pointer_output_count":          1,
		"copy_policy":                            "NEW_INODE_BYTE_COPY_FSYNC_NO_SYMLINK_HARDLINK_REFLINK",
		"copied_bytes_u64":                       "1736",
		"copy_started_monotonic_ns_u64":          "1",
		"copy_finished_monotonic_ns_u64":         "2",
		"resource_limits":                        validationResourceLimits(),
	}
	return map[string]any{
		"schema":                            "tetra.v1.roadmap-authoring-validation-context.v1",
		"profile":                           "AUTHORING_NONPROMOTION",
		"promotion_eligible":                false,
		"decision_authority":                decisionAuthority,
		"context_digest_domain":             "tetra-roadmap-authoring-validation-context-v1\x00",
		"jcs_profile":                       runtimeJCSProfile(),
		"validation_root_identity":          root,
		"captured_git_head":                 strings.Repeat("2", 40),
		"authority_registry_sha256":         digestHex('1'),
		"expected_authority_pointer_sha256": digestHex('2'),
		"plan_authority_sha256":             digestHex('3'),
		"input_inventory_sha256":            inputInventory,
		"staged_subset_inventory_sha256":    stagedInventory,
		"validation_root_inventory_sha256":  validationInventory,
		"stage_copy_receipt":                stageCopy,
		"stage_copy_receipt_sha256": mustJCSDigest(
			"tetra-authoring-stage-copy-receipt-v1\x00",
			stageCopy,
		),
		"stage_copy_receipt_digest_domain": "tetra-authoring-stage-copy-receipt-v1\x00",
		"inventory_digest_policy":          inventoryDigestPolicy(),
		"resource_limits":                  validationResourceLimits(),
		"nonclaims":                        authoringNonclaims(),
		"file_rows":                        stageFileRowsAsAny(rows),
	}
}

func validAuthoringValidationReport(context map[string]any) map[string]any {
	return map[string]any{
		"schema":               "tetra.v1.roadmap-authoring-validation-report.v1",
		"profile":              "AUTHORING_NONPROMOTION",
		"promotion_eligible":   false,
		"state":                "AUTHORING_VALIDATION_ONLY",
		"report_digest_domain": "tetra-roadmap-authoring-validation-report-v1\x00",
		"jcs_profile":          runtimeJCSProfile(),
		"context_sha256": mustJCSDigest(
			"tetra-roadmap-authoring-validation-context-v1\x00",
			context,
		),
		"validation_root_identity":                   context["validation_root_identity"],
		"validation_full_pass1_sha256":               context["validation_root_inventory_sha256"],
		"staged_subset_pass1_sha256":                 context["staged_subset_inventory_sha256"],
		"validation_full_pass2_sha256":               context["validation_root_inventory_sha256"],
		"staged_subset_pass2_sha256":                 context["staged_subset_inventory_sha256"],
		"pass1_started_monotonic_ns_u64":             "10",
		"pass1_finished_monotonic_ns_u64":            "11",
		"pass2_started_monotonic_ns_u64":             "12",
		"pass2_finished_monotonic_ns_u64":            "13",
		"product_task_count":                         136,
		"product_hard_edge_count":                    295,
		"conditional_edge_count":                     3,
		"bootstrap_node_count":                       6,
		"bootstrap_hard_edge_count":                  5,
		"product_bootstrap_boundary_hard_edge_count": 1,
		"unified_node_count":                         142,
		"unified_hard_edge_count":                    301,
		"cycle_count":                                0,
		"forward_contradiction_count":                0,
		"result":                                     "PASS",
		"validator_observation_scope":                "COPIED_VALIDATION_ROOT_ONLY",
		"resource_limits":                            validationResourceLimits(),
		"nonclaims":                                  authoringNonclaims(),
		"produced_monotonic_ns_u64":                  "14",
	}
}

func validControllerValidationAcceptance(
	context map[string]any,
	report map[string]any,
) map[string]any {
	contextDigest := mustJCSDigest(
		"tetra-staged-validation-context-v2\x00",
		context,
	)
	reportDigest := mustJCSDigest(
		"tetra-staged-validation-report-v2\x00",
		report,
	)
	reportReadbackDigest := mustRawJCSDigest(report)
	stageCopy := context["stage_copy_receipt"].(map[string]any)
	rendererReceipt := map[string]any{
		"schema":                                   "tetra.v1.renderer-revalidation-receipt.v1",
		"producer":                                 "WK-EXE-06",
		"instance_status":                          "SCHEMA_ONLY_UNTIL_PRODUCED",
		"transaction_id":                           context["transaction_id"],
		"boot_id":                                  context["boot_id"],
		"execution_generation_id":                  context["execution_generation_id"],
		"execution_generation_sha256":              context["execution_generation_sha256"],
		"controller_identity_sha256":               context["controller_identity_sha256"],
		"staged_validation_context_sha256":         contextDigest,
		"staged_validation_report_sha256":          reportDigest,
		"stage_copy_receipt_sha256":                context["stage_copy_receipt_sha256"],
		"source_inventory_before_sha256":           context["input_inventory_sha256"],
		"source_inventory_after_sha256":            context["input_inventory_sha256"],
		"original_stage_inventory_before_sha256":   stageCopy["original_stage_inventory_before_sha256"],
		"original_stage_inventory_after_sha256":    stageCopy["original_stage_inventory_after_sha256"],
		"copied_staged_subset_report_pass2_sha256": report["staged_subset_pass2_sha256"],
		"copied_staged_subset_controller_sha256":   report["staged_subset_pass2_sha256"],
		"validation_full_report_pass2_sha256":      report["validation_full_pass2_sha256"],
		"validation_full_controller_sha256":        report["validation_full_pass2_sha256"],
		"expected_authority_pointer_sha256":        context["expected_authority_pointer_sha256"],
		"revalidation_started_monotonic_ns_u64":    "130",
		"revalidation_finished_monotonic_ns_u64":   "140",
		"recovery_state":                           "NO_RECOVERY_DURING_ACCEPTANCE",
		"result":                                   "PASS",
	}
	launch := context["validator_launch_binding"].(map[string]any)
	launchReceipt := launch["controller_launch_receipt"].(map[string]any)
	return map[string]any{
		"schema":                            "tetra.v1.controller-validation-acceptance.v1",
		"profile":                           "WK_EXE_06_FUTURE_RUNTIME_SCHEMA_ONLY",
		"producer":                          "WK-EXE-06",
		"instance_status":                   "SCHEMA_ONLY_UNTIL_PRODUCED",
		"technical_promotion_eligible":      true,
		"external_publication_authorized":   false,
		"transaction_id":                    context["transaction_id"],
		"boot_id":                           context["boot_id"],
		"execution_generation_id":           context["execution_generation_id"],
		"execution_generation_sha256":       context["execution_generation_sha256"],
		"controller_identity_sha256":        context["controller_identity_sha256"],
		"staged_validation_context_sha256":  contextDigest,
		"staged_validation_report_sha256":   reportDigest,
		"report_descriptor":                 launchReceipt["report_descriptor"],
		"report_jcs_bytes_u64":              report["report_jcs_bytes_u64"],
		"report_readback_sha256":            reportReadbackDigest,
		"report_readback_digest_rule":       "SHA256_EXACT_REPORT_JCS_BYTES",
		"report_serialization":              "RFC8785_CANONICAL_JSON",
		"report_eof_policy":                 "NO_TRAILING_LF_OR_OTHER_BYTES",
		"report_digest_separation_required": true,
		"controller_readback_timing":        "AFTER_CHILD_DEATH_AND_SEAL_VERIFICATION",
		"report_memfd_seals": []any{
			"F_SEAL_WRITE", "F_SEAL_GROW", "F_SEAL_SHRINK", "F_SEAL_SEAL",
		},
		"validator_exit_status":         "EXITED_ZERO_AFTER_SEAL_VERIFY",
		"renderer_revalidation_receipt": rendererReceipt,
		"renderer_revalidation_receipt_sha256": mustJCSDigest(
			"tetra-renderer-revalidation-receipt-v1\x00",
			rendererReceipt,
		),
		"renderer_revalidation_receipt_digest_domain": "tetra-renderer-revalidation-receipt-v1\x00",
		"final_validation_root_inventory_sha256":      report["validation_full_pass2_sha256"],
		"final_original_stage_inventory_sha256":       stageCopy["original_stage_inventory_after_sha256"],
		"accepted_monotonic_ns_u64":                   "150",
		"state":                                       "ACCEPTED",
		"decision_authority":                          decisionAuthority,
	}
}

func stabilizeStagedReportLength(report map[string]any) {
	for iteration := 0; iteration < 4; iteration++ {
		canonical, err := boundedJCS(report)
		if err != nil {
			panic(err)
		}
		encodedLength := strconv.Itoa(len(canonical))
		if report["report_jcs_bytes_u64"] == encodedLength {
			return
		}
		report["report_jcs_bytes_u64"] = encodedLength
	}
	panic("report JCS length did not stabilize")
}

func rebindFutureValidationEvidence(
	context map[string]any,
	report map[string]any,
	acceptance map[string]any,
) {
	launch := context["validator_launch_binding"].(map[string]any)
	launchReceipt := launch["controller_launch_receipt"].(map[string]any)
	launch["controller_launch_receipt_sha256"] = mustJCSDigest(
		"tetra-controller-launch-receipt-v1\x00",
		launchReceipt,
	)
	context["validator_launch_binding_sha256"] = mustJCSDigest(
		"tetra-validator-launch-binding-v1\x00",
		launch,
	)
	engineA := context["engine_a_verdict"].(map[string]any)
	context["engine_a_verdict_sha256"] = mustJCSDigest(
		"tetra-staged-validation-engine-a-verdict-v1\x00",
		engineA,
	)
	contextDigest := mustJCSDigest(
		"tetra-staged-validation-context-v2\x00",
		context,
	)
	report["staged_validation_context_sha256"] = contextDigest
	report["validator_launch_binding_sha256"] =
		context["validator_launch_binding_sha256"]
	report["engine_a_verdict_sha256"] = context["engine_a_verdict_sha256"]
	engineB := report["engine_b_verdict"].(map[string]any)
	engineB["staged_validation_context_sha256"] = contextDigest
	report["engine_b_verdict_sha256"] = mustJCSDigest(
		"tetra-staged-validation-engine-b-verdict-v1\x00",
		engineB,
	)
	stabilizeStagedReportLength(report)
	reportDigest := mustJCSDigest(
		"tetra-staged-validation-report-v2\x00",
		report,
	)
	renderer := acceptance["renderer_revalidation_receipt"].(map[string]any)
	renderer["staged_validation_context_sha256"] = contextDigest
	renderer["staged_validation_report_sha256"] = reportDigest
	acceptance["renderer_revalidation_receipt_sha256"] = mustJCSDigest(
		"tetra-renderer-revalidation-receipt-v1\x00",
		renderer,
	)
	acceptance["staged_validation_context_sha256"] = contextDigest
	acceptance["staged_validation_report_sha256"] = reportDigest
	acceptance["report_readback_sha256"] = mustRawJCSDigest(report)
	acceptance["report_jcs_bytes_u64"] = report["report_jcs_bytes_u64"]
}

func rebindContextAfterTrustBundleMutation(context map[string]any) {
	bundle := context["bootstrap_trust_bundle"].(map[string]any)
	bundleDigest := mustJCSDigest("tetra-bootstrap-trust-bundle-v1\x00", bundle)
	context["bootstrap_trust_bundle_sha256"] = bundleDigest
	generation := context["execution_generation"].(map[string]any)
	generation["bootstrap_trust_bundle_sha256"] = bundleDigest
	bindExecutionGenerationID(generation)
	context["execution_generation_id"] = generation["execution_generation_id"]
	context["execution_generation_sha256"] = mustJCSDigest(
		"tetra-execution-generation-v1\x00",
		generation,
	)
	owner := context["stage_owner"].(map[string]any)
	owner["execution_generation_id"] = context["execution_generation_id"]
	context["stage_owner_sha256"] = mustJCSDigest("tetra-stage-owner-v1\x00", owner)
	journal := context["prepared_journal_core"].(map[string]any)
	journal["stage_owner_sha256"] = context["stage_owner_sha256"]
	context["prepared_journal_core_sha256"] = mustJCSDigest(
		"tetra-prepared-journal-core-v2\x00",
		journal,
	)
	launch := context["validator_launch_binding"].(map[string]any)
	launch["bootstrap_trust_bundle_sha256"] = bundleDigest
	launchReceipt := launch["controller_launch_receipt"].(map[string]any)
	launchReceipt["execution_generation_id"] = context["execution_generation_id"]
	launchReceipt["execution_generation_sha256"] =
		context["execution_generation_sha256"]
	launch["controller_launch_receipt_sha256"] = mustJCSDigest(
		"tetra-controller-launch-receipt-v1\x00",
		launchReceipt,
	)
	context["validator_launch_binding_sha256"] = mustJCSDigest(
		"tetra-validator-launch-binding-v1\x00",
		launch,
	)
}

func validStageFileRows() []map[string]any {
	rows := make([]map[string]any, 0, 31)
	rows = append(rows, map[string]any{
		"path":      "docs/contracts/release/v1-roadmap-execution-kernel.v1.schema.json",
		"source":    "SNAPSHOT",
		"bytes_u64": "2244",
		"sha256":    digestHex('8'),
	})
	for index := 0; index < 14; index++ {
		rows = append(rows, map[string]any{
			"path":      fmt.Sprintf("inputs/source-%02d.json", index),
			"source":    "SNAPSHOT",
			"bytes_u64": strconv.Itoa(index + 1),
			"sha256":    digestIndex(index),
		})
	}
	for index := 0; index < 16; index++ {
		rows = append(rows, map[string]any{
			"path":      fmt.Sprintf("docs/generated/output-%02d.json", index),
			"source":    "STAGED",
			"bytes_u64": strconv.Itoa(index + 101),
			"sha256":    digestIndex(index + 100),
		})
	}
	return rows
}

func stageFileRowsAsAny(rows []map[string]any) []any {
	result := make([]any, len(rows))
	for index, row := range rows {
		result[index] = row
	}
	return result
}

func filterStageFileRows(rows []map[string]any, source string) []map[string]any {
	var result []map[string]any
	for _, row := range rows {
		if row["source"] == source {
			result = append(result, row)
		}
	}
	return result
}

func absentPathDigest(path string, root map[string]any) string {
	return mustJCSDigest(
		"tetra-path-absence-v1\x00",
		map[string]any{"path": path, "root_identity": root, "state": "ABSENT"},
	)
}

func validAbsentBackupPreimage(
	transactionID string,
	stageRoot map[string]any,
	path string,
	capturedTime string,
) map[string]any {
	return map[string]any{
		"schema":                    "tetra.v1.backup-preimage.absent.v1",
		"profile":                   "WK_EXE_06_FUTURE_RUNTIME_SCHEMA_ONLY",
		"producer":                  "WK-EXE-06",
		"instance_status":           "SCHEMA_ONLY_UNTIL_PRODUCED",
		"transaction_id":            transactionID,
		"stage_root_identity":       stageRoot,
		"path":                      path,
		"old_target_state":          "ABSENT",
		"old_target_absence_sha256": absentPathDigest(path, stageRoot),
		"backup_state":              "ABSENT_MARKER",
		"new_inode_proof":           "NO_PRIOR_INODE",
		"captured_monotonic_ns_u64": capturedTime,
	}
}

func validJournalOutputRows(transactionID string, stageRoot map[string]any) []any {
	rows := make([]any, 0, 16)
	for index := 0; index < 16; index++ {
		path := fmt.Sprintf("docs/generated/output-%02d.json", index)
		backup := validAbsentBackupPreimage(
			transactionID,
			stageRoot,
			path,
			strconv.Itoa(20+index),
		)
		rows = append(rows, map[string]any{
			"path":          path,
			"old_exists":    false,
			"old_bytes_u64": "0",
			"old_sha256":    backup["old_target_absence_sha256"],
			"new_target_identity": map[string]any{
				"device_u64": "10", "inode_u64": strconv.Itoa(1000 + index),
				"owner_uid_u64": "1000", "mode": "0644", "nlink_u64": "1",
			},
			"new_bytes_u64":                 strconv.Itoa(index + 101),
			"new_sha256":                    digestIndex(index + 100),
			"backup_preimage":               backup,
			"backup_preimage_sha256":        mustJCSDigest("tetra-backup-preimage-v1\x00", backup),
			"backup_preimage_digest_domain": "tetra-backup-preimage-v1\x00",
		})
	}
	return rows
}

func rebindJournalBackupPreimages(
	journal map[string]any,
	transactionID string,
	stageRoot map[string]any,
) {
	for _, rawRow := range journal["ordered_output_rows"].([]any) {
		row := rawRow.(map[string]any)
		backup := row["backup_preimage"].(map[string]any)
		backup["transaction_id"] = transactionID
		backup["stage_root_identity"] = stageRoot
		backup["old_target_absence_sha256"] = absentPathDigest(
			row["path"].(string),
			stageRoot,
		)
		row["old_sha256"] = backup["old_target_absence_sha256"]
		row["backup_preimage_sha256"] = mustJCSDigest(
			"tetra-backup-preimage-v1\x00",
			backup,
		)
	}
}

func validRecoveryActionReceipt(context map[string]any) map[string]any {
	journal := context["prepared_journal_core"].(map[string]any)
	row := journal["ordered_output_rows"].([]any)[0].(map[string]any)
	backup := row["backup_preimage"].(map[string]any)
	path := row["path"].(string)
	return map[string]any{
		"schema":                     "tetra.v1.recovery-action-receipt.v1",
		"profile":                    "WK_EXE_06_FUTURE_RUNTIME_SCHEMA_ONLY",
		"producer":                   "WK-EXE-06",
		"instance_status":            "SCHEMA_ONLY_UNTIL_PRODUCED",
		"execution_generation_id":    context["execution_generation_id"],
		"controller_identity_sha256": context["controller_identity_sha256"],
		"transaction_id":             context["transaction_id"],
		"boot_id":                    context["boot_id"],
		"stage_root_identity":        context["stage_root_identity"],
		"journal_output_row_sha256": mustJCSDigest(
			"tetra-journal-output-row-v2\x00",
			row,
		),
		"backup_preimage":               backup,
		"backup_preimage_sha256":        row["backup_preimage_sha256"],
		"backup_preimage_digest_domain": "tetra-backup-preimage-v1\x00",
		"chosen_state":                  "OLD",
		"restored_state": map[string]any{
			"state":          "ABSENT",
			"path":           path,
			"root_identity":  context["stage_root_identity"],
			"absence_sha256": backup["old_target_absence_sha256"],
		},
		"result":                     "PASS",
		"recovered_monotonic_ns_u64": "200",
	}
}

func verifyRecoveryActionReceipt(
	context map[string]any,
	receipt map[string]any,
) error {
	if receipt["profile"] != "WK_EXE_06_FUTURE_RUNTIME_SCHEMA_ONLY" ||
		receipt["producer"] != "WK-EXE-06" ||
		receipt["instance_status"] != "SCHEMA_ONLY_UNTIL_PRODUCED" {
		return fmt.Errorf("recovery action authority mismatch")
	}
	if receipt["execution_generation_id"] != context["execution_generation_id"] ||
		receipt["controller_identity_sha256"] !=
			context["controller_identity_sha256"] ||
		receipt["transaction_id"] != context["transaction_id"] ||
		receipt["boot_id"] != context["boot_id"] ||
		!reflect.DeepEqual(
			receipt["stage_root_identity"],
			context["stage_root_identity"],
		) {
		return fmt.Errorf("recovery action ancestry mismatch")
	}
	backup := receipt["backup_preimage"].(map[string]any)
	if err := verifyObjectDigest(
		receipt,
		"backup_preimage_sha256",
		"tetra-backup-preimage-v1\x00",
		backup,
	); err != nil {
		return err
	}
	journal := context["prepared_journal_core"].(map[string]any)
	var matchedRow map[string]any
	for _, rawRow := range journal["ordered_output_rows"].([]any) {
		row := rawRow.(map[string]any)
		rowDigest := mustJCSDigest("tetra-journal-output-row-v2\x00", row)
		if rowDigest == receipt["journal_output_row_sha256"] {
			matchedRow = row
			break
		}
	}
	if matchedRow == nil ||
		!reflect.DeepEqual(matchedRow["backup_preimage"], backup) ||
		matchedRow["backup_preimage_sha256"] != receipt["backup_preimage_sha256"] {
		return fmt.Errorf("recovery action is not bound to one journal row")
	}
	restored := receipt["restored_state"].(map[string]any)
	if restored["path"] != matchedRow["path"] ||
		!reflect.DeepEqual(restored["root_identity"], context["stage_root_identity"]) {
		return fmt.Errorf("recovery restored-path binding mismatch")
	}
	switch receipt["chosen_state"] {
	case "OLD":
		if matchedRow["old_exists"] == false {
			if restored["state"] != "ABSENT" ||
				restored["absence_sha256"] != backup["old_target_absence_sha256"] {
				return fmt.Errorf("recovery did not restore typed old absence")
			}
		} else if restored["state"] != "PRESENT" ||
			restored["bytes_u64"] != matchedRow["old_bytes_u64"] ||
			restored["sha256"] != matchedRow["old_sha256"] {
			return fmt.Errorf("recovery did not restore typed old content")
		}
	case "NEW":
		if restored["state"] != "PRESENT" ||
			!reflect.DeepEqual(
				restored["file_identity"],
				matchedRow["new_target_identity"],
			) || restored["bytes_u64"] != matchedRow["new_bytes_u64"] ||
			restored["sha256"] != matchedRow["new_sha256"] {
			return fmt.Errorf("recovery did not retain typed new state")
		}
	default:
		return fmt.Errorf("recovery state choice is invalid")
	}
	if err := verifyMonotonicOrder([]any{
		backup["captured_monotonic_ns_u64"],
		receipt["recovered_monotonic_ns_u64"],
	}); err != nil {
		return err
	}
	return nil
}

func inventoryDigestPolicy() map[string]any {
	return map[string]any{
		"input_domain":         "tetra-staged-input-inventory-v2\x00",
		"staged_domain":        "tetra-staged-output-inventory-v2\x00",
		"validation_domain":    "tetra-validation-root-inventory-v2\x00",
		"hash":                 "SHA-256",
		"row_count_encoding":   "U32BE",
		"record_length_prefix": "U32BE",
		"source_mapping":       map[string]any{"SNAPSHOT": 0, "STAGED": 1},
		"path_encoding":        "UTF8_NFC",
		"path_profile":         "PORTABLE_ASCII_NFC_SUBSET",
		"path_length_prefix":   "U32BE",
		"bytes_encoding":       "PARSED_SEMANTIC_U64_AS_U64BE",
		"digest_encoding":      "LOWER_HEX_TO_RAW32",
		"row_order":            "SOURCE_U8_THEN_PATH_UTF8_NFC_BYTES",
		"path_uniqueness":      "ONE_ROW_PER_LOGICAL_PATH",
		"input_subset":         "SOURCE_EQUALS_SNAPSHOT",
		"staged_subset":        "SOURCE_EQUALS_STAGED",
		"validation_subset":    "ALL_ROWS",
	}
}

func authorityDigestPolicy() map[string]any {
	return map[string]any{
		"registry_domain":        "tetra-authority-registry-v2\x00",
		"authority_set_domain":   "tetra-authority-set-v2\x00",
		"hash":                   "SHA-256",
		"canonicalization":       "RFC8785",
		"jcs_length_encoding":    "U64BE",
		"registry_preimage":      "DOMAIN_U64BE_JCS_LENGTH_JCS_REGISTRY",
		"authority_set_preimage": "DOMAIN_U64BE_JCS_LENGTH_JCS_NORMALIZED_ENTRIES",
		"entry_order":            "PATH_UTF8_NFC_BYTES_ASCENDING",
		"set_member_order":       "UTF8_NFC_BYTES_ASCENDING",
		"duplicate_policy":       "REJECT",
	}
}

func runtimeJCSProfile() map[string]any {
	return map[string]any{
		"specification":                 "RFC8785",
		"object_key_order":              "UTF16_CODE_UNITS_ASCENDING",
		"string_serialization":          "ECMASCRIPT_JSON_NO_HTML_ESCAPES_UNICODE_SCALARS_ONLY",
		"integer_range":                 "NEGATIVE_9007199254740991_TO_POSITIVE_9007199254740991",
		"noninteger_numbers":            "FORBIDDEN",
		"negative_zero":                 "FORBIDDEN",
		"semantic_u64_encoding":         "CANONICAL_DECIMAL_STRING",
		"duplicate_keys":                "REJECT",
		"identity_string_normalization": "UTF8_NFC",
		"maximum_nesting_depth":         64,
		"maximum_serialized_bytes_u64":  "16777216",
	}
}

func validationResourceLimits() map[string]any {
	return map[string]any{
		"maximum_context_bytes_u64":          "16777216",
		"maximum_report_bytes_u64":           "16777216",
		"maximum_embedded_receipt_bytes_u64": "16777216",
		"maximum_file_rows":                  4096,
		"maximum_total_entries":              1048576,
		"maximum_entries_per_directory":      16384,
		"maximum_nesting_depth":              64,
		"maximum_path_bytes":                 4096,
		"maximum_path_components":            64,
		"stream_chunk_bytes":                 1048576,
		"maximum_inventory_bytes_u64":        "536870912",
		"deadline_seconds":                   300,
		"deadline_clock":                     "CLOCK_MONOTONIC_SAME_BOOT",
		"overflow_policy":                    "CHECKED_FAIL_CLOSED_BEFORE_ALLOCATION",
	}
}

func authoringNonclaims() map[string]any {
	return map[string]any{
		"runtime_trust":                        "NOT_CLAIMED_BY_AUTHORING_PROFILE",
		"tool_capsule":                         "NOT_CLAIMED_BY_AUTHORING_PROFILE",
		"engine_independence":                  "NOT_CLAIMED_BY_AUTHORING_PROFILE",
		"controller_postflight":                "NOT_CLAIMED_BY_AUTHORING_PROFILE",
		"execution_authority":                  "NOT_CLAIMED_BY_AUTHORING_PROFILE",
		"path_sterility":                       "NOT_CLAIMED_BY_AUTHORING_PROFILE",
		"original_stage_validator_observation": "NOT_CLAIMED_BY_AUTHORING_PROFILE",
		"publication_eligibility":              "NOT_CLAIMED_BY_AUTHORING_PROFILE",
	}
}

func verifyActorP05CohortAcceptance(acceptance map[string]any) error {
	plan := acceptance["cohort_plan"].(map[string]any)
	if err := verifyObjectDigest(
		acceptance,
		"cohort_plan_sha256",
		"tetra-actor-p05-parallel-cohort-plan-v1\x00",
		plan,
	); err != nil {
		return err
	}
	if !reflect.DeepEqual(plan, validActorP05CohortPlan()) {
		return fmt.Errorf("Actor P05 cohort plan is not the closed P53 plan")
	}
	if acceptance["technical_promotion_eligible"] != false {
		return fmt.Errorf("cohort slice evidence claimed project promotion")
	}

	members := []struct {
		name string
		id   string
	}{
		{"b", "V1-066B"},
		{"c", "V1-066C"},
		{"d", "V1-066D"},
	}
	identityRoots := make(map[string]string)
	writePaths := make(map[string]string)
	writeRoots := make(map[string]string)
	for _, member := range members {
		receiptField := "member_" + member.name + "_receipt"
		digestField := receiptField + "_sha256"
		receipt := acceptance[receiptField].(map[string]any)
		if err := verifyObjectDigest(
			acceptance,
			digestField,
			"tetra-actor-p05-cohort-member-receipt-v1\x00",
			receipt,
		); err != nil {
			return err
		}
		if receipt["member_id"] != member.id ||
			receipt["common_base_commit"] != acceptance["common_base_commit"] ||
			receipt["common_base_tree_sha256"] !=
				acceptance["common_base_tree_sha256"] {
			return fmt.Errorf("cohort member %s common-base binding mismatch", member.id)
		}
		for _, rootField := range []string{
			"isolated_worktree_root_sha256",
			"go_cache_root_sha256",
			"scratch_root_sha256",
			"raw_evidence_root_sha256",
		} {
			root := receipt[rootField].(string)
			if owner, exists := identityRoots[root]; exists {
				return fmt.Errorf(
					"cohort mutable root aliases %s and %s/%s",
					owner,
					member.id,
					rootField,
				)
			}
			identityRoots[root] = member.id + "/" + rootField
		}
		writeRoot := receipt["explicit_write_set_root_sha256"].(string)
		if owner, exists := writeRoots[writeRoot]; exists {
			return fmt.Errorf("cohort write roots alias %s and %s", owner, member.id)
		}
		writeRoots[writeRoot] = member.id
		paths := receipt["explicit_write_paths"].([]any)
		if receipt["explicit_write_count"] != len(paths) {
			return fmt.Errorf("cohort member %s write count mismatch", member.id)
		}
		for _, rawPath := range paths {
			path := rawPath.(string)
			if err := verifyRepositoryPath(path); err != nil {
				return err
			}
			if owner, exists := writePaths[path]; exists {
				return fmt.Errorf("cohort write overlap %s and %s", owner, member.id)
			}
			writePaths[path] = member.id
		}
		proof := receipt["sibling_absence_proof"].(map[string]any)
		if err := verifyObjectDigest(
			receipt,
			"sibling_absence_proof_sha256",
			"tetra-actor-p05-sibling-absence-proof-v1\x00",
			proof,
		); err != nil {
			return err
		}
		if proof["member_id"] != member.id ||
			proof["common_base_commit"] != acceptance["common_base_commit"] ||
			proof["common_base_tree_sha256"] != acceptance["common_base_tree_sha256"] ||
			!reflect.DeepEqual(proof["absent_paths"], actorP05SiblingPaths(member.id)) ||
			proof["observed_path_count"] != len(proof["absent_paths"].([]any)) {
			return fmt.Errorf("cohort member %s absence proof mismatch", member.id)
		}
		if err := verifyMonotonicOrder([]any{
			proof["observed_monotonic_ns_u64"],
			receipt["produced_monotonic_ns_u64"],
			acceptance["accepted_monotonic_ns_u64"],
		}); err != nil {
			return err
		}
	}
	return nil
}

func verifyJournalBackupPreimages(
	transactionID any,
	stageRoot map[string]any,
	journal map[string]any,
) error {
	rows := journal["ordered_output_rows"].([]any)
	for index, rawRow := range rows {
		row := rawRow.(map[string]any)
		path := row["path"].(string)
		if err := verifyRepositoryPath(path); err != nil {
			return err
		}
		backup := row["backup_preimage"].(map[string]any)
		if err := verifyObjectDigest(
			row,
			"backup_preimage_sha256",
			"tetra-backup-preimage-v1\x00",
			backup,
		); err != nil {
			return err
		}
		if backup["transaction_id"] != transactionID ||
			backup["path"] != path ||
			!reflect.DeepEqual(backup["stage_root_identity"], stageRoot) {
			return fmt.Errorf("journal backup row %d ancestry mismatch", index)
		}
		if row["old_exists"] == false {
			wantAbsence := absentPathDigest(path, stageRoot)
			if backup["old_target_state"] != "ABSENT" ||
				backup["old_target_absence_sha256"] != wantAbsence ||
				row["old_bytes_u64"] != "0" || row["old_sha256"] != wantAbsence {
				return fmt.Errorf("journal absent backup row %d mismatch", index)
			}
			continue
		}
		if backup["old_target_state"] != "PRESENT" ||
			backup["old_target_bytes_u64"] != row["old_bytes_u64"] ||
			backup["old_target_sha256"] != row["old_sha256"] ||
			backup["backup_bytes_u64"] != row["old_bytes_u64"] ||
			backup["backup_sha256"] != row["old_sha256"] {
			return fmt.Errorf("journal present backup row %d content mismatch", index)
		}
		oldIdentity := backup["old_target_identity"].(map[string]any)
		backupIdentity := backup["backup_identity"].(map[string]any)
		if oldIdentity["device_u64"] == backupIdentity["device_u64"] &&
			oldIdentity["inode_u64"] == backupIdentity["inode_u64"] {
			return fmt.Errorf("journal backup row %d reuses the old inode", index)
		}
	}
	return nil
}

func verifyStagedValidationContext(context map[string]any) error {
	if context["original_stage_observation"] != originalStageContextNonclaim {
		return fmt.Errorf("context claims live original-stage observation")
	}
	owner := context["stage_owner"].(map[string]any)
	if err := verifyObjectDigest(
		context,
		"stage_owner_sha256",
		"tetra-stage-owner-v1\x00",
		owner,
	); err != nil {
		return err
	}
	journal := context["prepared_journal_core"].(map[string]any)
	if err := verifyObjectDigest(
		context,
		"prepared_journal_core_sha256",
		"tetra-prepared-journal-core-v2\x00",
		journal,
	); err != nil {
		return err
	}
	if err := verifyJournalBackupPreimages(
		context["transaction_id"],
		context["stage_root_identity"].(map[string]any),
		journal,
	); err != nil {
		return err
	}
	launch := context["validator_launch_binding"].(map[string]any)
	if err := verifyObjectDigest(
		context,
		"validator_launch_binding_sha256",
		"tetra-validator-launch-binding-v1\x00",
		launch,
	); err != nil {
		return err
	}
	engineA := context["engine_a_verdict"].(map[string]any)
	if err := verifyObjectDigest(
		context,
		"engine_a_verdict_sha256",
		"tetra-staged-validation-engine-a-verdict-v1\x00",
		engineA,
	); err != nil {
		return err
	}
	cohortAcceptance := context["actor_p05_cohort_acceptance"].(map[string]any)
	if err := verifyObjectDigest(
		context,
		"actor_p05_cohort_acceptance_sha256",
		"tetra-actor-p05-cohort-acceptance-v1\x00",
		cohortAcceptance,
	); err != nil {
		return err
	}
	if err := verifyActorP05CohortAcceptance(cohortAcceptance); err != nil {
		return err
	}
	transactionID := context["transaction_id"]
	for name, object := range map[string]map[string]any{
		"owner": owner, "journal": journal, "engine A": engineA,
	} {
		if object["transaction_id"] != transactionID {
			return fmt.Errorf("%s transaction mismatch", name)
		}
	}
	if !reflect.DeepEqual(owner["root_identity"], context["stage_root_identity"]) {
		return fmt.Errorf("stage owner root identity mismatch")
	}
	wantTransactionID, preimageBytes, err := roadmapTransactionID(
		owner["controller_identity_sha256"].(string),
		owner["boot_id"].(string),
		owner["plan_authority_sha256"].(string),
		owner["nonce_256_sha256"].(string),
		owner["captured_git_head"].(string),
	)
	if err != nil || preimageBytes != 184 || wantTransactionID != transactionID {
		return fmt.Errorf("transaction ID preimage mismatch")
	}
	if context["boot_id"] != owner["boot_id"] ||
		context["captured_git_head"] != owner["captured_git_head"] {
		return fmt.Errorf("context owner boot or head mismatch")
	}
	if owner["plan_authority_sha256"] != context["plan_authority_sha256"] ||
		owner["execution_generation_id"] != context["execution_generation_id"] ||
		owner["controller_identity_sha256"] != context["controller_identity_sha256"] {
		return fmt.Errorf("stage owner plan mismatch")
	}
	trustBundle := context["bootstrap_trust_bundle"].(map[string]any)
	if err := verifyObjectDigest(
		context,
		"bootstrap_trust_bundle_sha256",
		"tetra-bootstrap-trust-bundle-v1\x00",
		trustBundle,
	); err != nil {
		return err
	}
	if trustBundle["workflow_execution_kernel_sha256"] !=
		context["workflow_execution_kernel_sha256"] ||
		trustBundle["tool_capsule_tree_sha256"] !=
			context["tool_capsule_tree_sha256"] {
		return fmt.Errorf("bootstrap trust bundle static binding mismatch")
	}
	generation := context["execution_generation"].(map[string]any)
	if err := verifyObjectDigest(
		context,
		"execution_generation_sha256",
		"tetra-execution-generation-v1\x00",
		generation,
	); err != nil {
		return err
	}
	wantGenerationID := mustJCSDigest(
		"tetra-execution-generation-id-v1\x00",
		executionGenerationProjection(generation),
	)
	if generation["execution_generation_id"] != wantGenerationID ||
		context["execution_generation_id"] != wantGenerationID ||
		generation["plan_authority_sha256"] != context["plan_authority_sha256"] ||
		generation["baseline_commit_git_oid"] != context["captured_git_head"] ||
		generation["bootstrap_trust_bundle_sha256"] !=
			context["bootstrap_trust_bundle_sha256"] ||
		generation["workflow_execution_kernel_sha256"] !=
			context["workflow_execution_kernel_sha256"] ||
		generation["created_boot_id"] != context["boot_id"] {
		return fmt.Errorf("execution generation ancestry mismatch")
	}
	runnerDigest := mustJCSDigest(
		"tetra-executable-binding-v1\x00",
		trustBundle["bootstrap_runner"].(map[string]any),
	)
	wantControllerID, err := controllerIdentityDigest(
		context["bootstrap_trust_bundle_sha256"].(string),
		runnerDigest,
		context["workflow_execution_kernel_sha256"].(string),
		context["tool_capsule_tree_sha256"].(string),
	)
	if err != nil || context["controller_identity_sha256"] != wantControllerID ||
		generation["controller_identity_sha256"] != wantControllerID {
		return fmt.Errorf("controller identity is not bootstrap anchored")
	}
	if journal["stage_owner_sha256"] != context["stage_owner_sha256"] {
		return fmt.Errorf("journal owner digest mismatch")
	}
	launchReceipt := launch["controller_launch_receipt"].(map[string]any)
	if launchReceipt["transaction_id"] != transactionID ||
		launchReceipt["execution_generation_id"] !=
			context["execution_generation_id"] ||
		launchReceipt["execution_generation_sha256"] !=
			context["execution_generation_sha256"] ||
		launchReceipt["controller_identity_sha256"] !=
			owner["controller_identity_sha256"] ||
		launchReceipt["boot_id"] != owner["boot_id"] {
		return fmt.Errorf("launch owner or transaction mismatch")
	}
	if err := verifyObjectDigest(
		launch,
		"controller_launch_receipt_sha256",
		"tetra-controller-launch-receipt-v1\x00",
		launchReceipt,
	); err != nil {
		return err
	}
	executable := launch["executable_binding"].(map[string]any)
	if err := verifyObjectDigest(
		launch,
		"executable_binding_sha256",
		"tetra-executable-binding-v1\x00",
		executable,
	); err != nil {
		return err
	}
	if launch["bootstrap_trust_bundle_sha256"] !=
		context["bootstrap_trust_bundle_sha256"] ||
		!reflect.DeepEqual(executable, trustBundle["bootstrap_validator"]) ||
		executable["capsule_tree_sha256"] != context["tool_capsule_tree_sha256"] {
		return fmt.Errorf("validator launch does not match bootstrap trust bundle")
	}
	trustedEngineA := trustBundle["proof_engine_a"].(map[string]any)
	trustedEngineADigest, err := jcsDigest(
		"tetra-executable-binding-v1\x00",
		trustedEngineA,
	)
	if err != nil {
		return err
	}
	if engineA["engine_executable_binding_sha256"] != trustedEngineADigest {
		return fmt.Errorf("Engine A executable is not bootstrap-trusted")
	}
	if !reflect.DeepEqual(
		engineA["implementation_binding"],
		trustBundle["staged_engine_a_implementation"],
	) {
		return fmt.Errorf("Engine A implementation binding is not bootstrap-trusted")
	}
	if err := verifyObjectDigest(
		engineA,
		"implementation_binding_sha256",
		"tetra-engine-a-implementation-binding-v1\x00",
		engineA["implementation_binding"].(map[string]any),
	); err != nil {
		return err
	}
	rootDescriptor := launchReceipt["validation_root_descriptor"].(map[string]any)
	if !descriptorMatchesRoot(rootDescriptor, context["validation_root_identity"].(map[string]any)) {
		return fmt.Errorf("validation root descriptor identity mismatch")
	}
	fdSet := make(map[uint64]struct{}, 3)
	objectSet := make(map[string]string, 3)
	for _, name := range []string{
		"validation_root_descriptor", "context_descriptor", "report_descriptor",
	} {
		descriptor := launchReceipt[name].(map[string]any)
		fd, err := integerAsUint64(descriptor["fd_u32"])
		if err != nil {
			return err
		}
		if _, exists := fdSet[fd]; exists {
			return fmt.Errorf("descriptor number aliases another role")
		}
		fdSet[fd] = struct{}{}
		objectIdentity := descriptor["device_u64"].(string) + "\x00" +
			descriptor["inode_u64"].(string)
		if owner, exists := objectSet[objectIdentity]; exists {
			return fmt.Errorf("descriptor object aliases %s and %s", owner, name)
		}
		objectSet[objectIdentity] = name
	}
	if engineA["engine_executable_binding_sha256"] == launch["executable_binding_sha256"] {
		return fmt.Errorf("Engine A aliases FD validator executable")
	}
	stageCopy := context["stage_copy_receipt"].(map[string]any)
	if err := verifyObjectDigest(
		context,
		"stage_copy_receipt_sha256",
		"tetra-stage-copy-receipt-v1\x00",
		stageCopy,
	); err != nil {
		return err
	}
	if stageCopy["transaction_id"] != transactionID ||
		stageCopy["boot_id"] != context["boot_id"] ||
		!reflect.DeepEqual(
			stageCopy["stage_root_identity"],
			context["stage_root_identity"],
		) ||
		!reflect.DeepEqual(
			stageCopy["validation_root_identity"],
			context["validation_root_identity"],
		) {
		return fmt.Errorf("stage copy context binding mismatch")
	}
	rows, err := stageFileRowsFromAny(context["file_rows"])
	if err != nil {
		return err
	}
	if err := verifyStageFileRowOrder(rows); err != nil {
		return err
	}
	if !reflect.DeepEqual(stageCopy["ordered_file_rows"], context["file_rows"]) ||
		!reflect.DeepEqual(stageCopy["resource_limits"], context["resource_limits"]) {
		return fmt.Errorf("stage-copy rows or resource profile mismatch")
	}
	kernelRowFound := false
	for _, row := range rows {
		if row["path"] != context["workflow_execution_kernel_path"] {
			continue
		}
		kernelRowFound = true
		if row["source"] != "SNAPSHOT" ||
			row["sha256"] != context["workflow_execution_kernel_sha256"] {
			return fmt.Errorf("workflow kernel file-row binding mismatch")
		}
	}
	if !kernelRowFound {
		return fmt.Errorf("workflow kernel file row is absent")
	}
	checks := []struct {
		field  string
		domain string
		rows   []map[string]any
	}{
		{
			"input_inventory_sha256",
			"tetra-staged-input-inventory-v2\x00",
			filterStageFileRows(rows, "SNAPSHOT"),
		},
		{
			"staged_output_set_sha256",
			"tetra-staged-output-inventory-v2\x00",
			filterStageFileRows(rows, "STAGED"),
		},
		{"validation_root_inventory_sha256", "tetra-validation-root-inventory-v2\x00", rows},
	}
	for _, check := range checks {
		digest, err := inventoryDigest(check.domain, check.rows)
		if err != nil {
			return err
		}
		if context[check.field] != digest {
			return fmt.Errorf("%s mismatch", check.field)
		}
	}
	if stageCopy["input_inventory_sha256"] != context["input_inventory_sha256"] ||
		stageCopy["original_stage_inventory_before_sha256"] !=
			context["staged_output_set_sha256"] ||
		stageCopy["original_stage_inventory_after_sha256"] !=
			context["staged_output_set_sha256"] ||
		stageCopy["copied_staged_subset_inventory_sha256"] !=
			context["staged_output_set_sha256"] ||
		stageCopy["validation_root_inventory_sha256"] !=
			context["validation_root_inventory_sha256"] {
		return fmt.Errorf("stage-copy inventory binding mismatch")
	}
	stagedRows := filterStageFileRows(rows, "STAGED")
	if stageCopy["transaction_output_count"] != len(stagedRows) ||
		stageCopy["projected_content_output_count"] != 15 ||
		stageCopy["terminal_pointer_output_count"] != 1 {
		return fmt.Errorf("stage-copy output partition mismatch")
	}
	var copiedBytes uint64
	for _, row := range stagedRows {
		rowBytes, err := semanticU64Value(row["bytes_u64"])
		if err != nil || ^uint64(0)-copiedBytes < rowBytes {
			return fmt.Errorf("stage-copy byte total overflow")
		}
		copiedBytes += rowBytes
	}
	if stageCopy["copied_bytes_u64"] != strconv.FormatUint(copiedBytes, 10) {
		return fmt.Errorf("stage-copy copied-byte total mismatch")
	}
	if journal["source_inventory_sha256"] != context["input_inventory_sha256"] ||
		journal["stage_inventory_sha256"] != context["staged_output_set_sha256"] ||
		journal["validation_root_inventory_sha256"] !=
			context["validation_root_inventory_sha256"] {
		return fmt.Errorf("journal inventory mismatch")
	}
	if engineA["input_inventory_sha256"] != context["input_inventory_sha256"] ||
		engineA["staged_subset_inventory_sha256"] != context["staged_output_set_sha256"] ||
		engineA["validation_root_inventory_sha256"] !=
			context["validation_root_inventory_sha256"] ||
		engineA["plan_authority_sha256"] != context["plan_authority_sha256"] {
		return fmt.Errorf("Engine A context binding mismatch")
	}
	launchTime, err := semanticU64Value(launchReceipt["launch_monotonic_ns_u64"])
	if err != nil {
		return err
	}
	engineAFinished, err := semanticU64Value(engineA["finished_monotonic_ns_u64"])
	if err != nil {
		return err
	}
	if engineA["boot_id"] != context["boot_id"] || engineAFinished > launchTime {
		return fmt.Errorf("Engine A did not finish before same-boot launch")
	}
	if err := verifyMonotonicOrder([]any{
		stageCopy["copy_started_monotonic_ns_u64"],
		stageCopy["copy_finished_monotonic_ns_u64"],
		engineA["finished_monotonic_ns_u64"],
	}); err != nil {
		return fmt.Errorf("stage-copy chronology: %w", err)
	}
	if err := verifyMonotonicOrder([]any{
		generation["created_monotonic_ns_u64"],
		cohortAcceptance["accepted_monotonic_ns_u64"],
		engineA["started_monotonic_ns_u64"],
	}); err != nil {
		return fmt.Errorf("cohort acceptance chronology: %w", err)
	}
	return nil
}

func verifyStagedValidationReport(
	context map[string]any,
	report map[string]any,
) error {
	if err := verifyStagedValidationContext(context); err != nil {
		return err
	}
	if report["original_stage_observation_nonclaim"] != originalStageReportNonclaim {
		return fmt.Errorf("report claims original-stage observation")
	}
	contextDigest, err := jcsDigest(
		"tetra-staged-validation-context-v2\x00",
		context,
	)
	if err != nil {
		return err
	}
	if report["staged_validation_context_sha256"] != contextDigest {
		return fmt.Errorf("report context digest mismatch")
	}
	if report["transaction_id"] != context["transaction_id"] ||
		report["boot_id"] != context["boot_id"] {
		return fmt.Errorf("report transaction mismatch")
	}
	if report["validator_launch_binding_sha256"] !=
		context["validator_launch_binding_sha256"] {
		return fmt.Errorf("report launch binding mismatch")
	}
	launch := context["validator_launch_binding"].(map[string]any)
	if report["validator_executable_binding_sha256"] !=
		launch["executable_binding_sha256"] {
		return fmt.Errorf("report validator executable mismatch")
	}
	if report["engine_a_verdict_sha256"] != context["engine_a_verdict_sha256"] {
		return fmt.Errorf("report Engine A verdict mismatch")
	}
	engineA := context["engine_a_verdict"].(map[string]any)
	engineB := report["engine_b_verdict"].(map[string]any)
	if err := verifyObjectDigest(
		report,
		"engine_b_verdict_sha256",
		"tetra-staged-validation-engine-b-verdict-v1\x00",
		engineB,
	); err != nil {
		return err
	}
	if engineB["engine_executable_binding_sha256"] !=
		report["validator_executable_binding_sha256"] {
		return fmt.Errorf("Engine B is not the FD validator executable")
	}
	if engineB["engine_executable_binding_sha256"] ==
		engineA["engine_executable_binding_sha256"] {
		return fmt.Errorf("Engine A and Engine B executable roles alias")
	}
	trustBundle := context["bootstrap_trust_bundle"].(map[string]any)
	if !reflect.DeepEqual(
		engineB["implementation_binding"],
		trustBundle["staged_engine_b_implementation"],
	) {
		return fmt.Errorf("Engine B implementation binding is not bootstrap-trusted")
	}
	if err := verifyObjectDigest(
		engineB,
		"implementation_binding_sha256",
		"tetra-engine-b-implementation-binding-v1\x00",
		engineB["implementation_binding"].(map[string]any),
	); err != nil {
		return err
	}
	if err := verifyEngineIndependence(
		engineA["implementation_binding"].(map[string]any),
		engineB["implementation_binding"].(map[string]any),
	); err != nil {
		return err
	}
	for _, field := range []string{
		"transaction_id",
		"boot_id",
		"input_inventory_sha256",
		"plan_authority_sha256",
	} {
		if engineB[field] != context[field] {
			return fmt.Errorf("Engine B %s mismatch", field)
		}
	}
	if engineB["staged_validation_context_sha256"] != contextDigest ||
		engineB["staged_subset_pass1_sha256"] != context["staged_output_set_sha256"] ||
		engineB["staged_subset_pass2_sha256"] != context["staged_output_set_sha256"] ||
		engineB["validation_full_pass1_sha256"] !=
			context["validation_root_inventory_sha256"] ||
		engineB["validation_full_pass2_sha256"] !=
			context["validation_root_inventory_sha256"] ||
		engineB["authority_set_sha256"] != engineA["authority_set_sha256"] {
		return fmt.Errorf("Engine B context evidence mismatch")
	}
	if report["staged_subset_pass1_sha256"] != context["staged_output_set_sha256"] ||
		report["staged_subset_pass2_sha256"] != context["staged_output_set_sha256"] ||
		report["validation_full_pass1_sha256"] !=
			context["validation_root_inventory_sha256"] ||
		report["validation_full_pass2_sha256"] !=
			context["validation_root_inventory_sha256"] ||
		report["authority_set_sha256"] != engineA["authority_set_sha256"] {
		return fmt.Errorf("report inventory or authority-set mismatch")
	}
	launchReceipt := launch["controller_launch_receipt"].(map[string]any)
	chronology := []any{
		engineA["finished_monotonic_ns_u64"],
		launchReceipt["launch_monotonic_ns_u64"],
		engineB["pass1_started_monotonic_ns_u64"],
		engineB["pass1_finished_monotonic_ns_u64"],
		engineB["pass2_started_monotonic_ns_u64"],
		engineB["pass2_finished_monotonic_ns_u64"],
		report["produced_monotonic_ns_u64"],
	}
	if err := verifyMonotonicOrder(chronology); err != nil {
		return fmt.Errorf("future report chronology: %w", err)
	}
	if report["state"] != "SEALED_PENDING_CONTROLLER_ACCEPTANCE" ||
		report["promotion_eligible"] != false {
		return fmt.Errorf("unaccepted report claimed promotion eligibility")
	}
	return nil
}

func verifyAuthoringValidation(context, report map[string]any) error {
	if context["profile"] != "AUTHORING_NONPROMOTION" ||
		context["promotion_eligible"] != false ||
		report["profile"] != "AUTHORING_NONPROMOTION" ||
		report["promotion_eligible"] != false {
		return fmt.Errorf("authoring profile claimed promotion eligibility")
	}
	stageCopy := context["stage_copy_receipt"].(map[string]any)
	if err := verifyObjectDigest(
		context,
		"stage_copy_receipt_sha256",
		"tetra-authoring-stage-copy-receipt-v1\x00",
		stageCopy,
	); err != nil {
		return err
	}
	if !reflect.DeepEqual(
		stageCopy["validation_root_identity"],
		context["validation_root_identity"],
	) || !reflect.DeepEqual(stageCopy["ordered_file_rows"], context["file_rows"]) ||
		!reflect.DeepEqual(stageCopy["resource_limits"], context["resource_limits"]) {
		return fmt.Errorf("authoring stage-copy identity, rows or limits mismatch")
	}
	rows, err := stageFileRowsFromAny(context["file_rows"])
	if err != nil || verifyStageFileRowOrder(rows) != nil {
		return fmt.Errorf("authoring stage-copy rows are invalid")
	}
	inputDigest, err := inventoryDigest(
		"tetra-staged-input-inventory-v2\x00",
		filterStageFileRows(rows, "SNAPSHOT"),
	)
	if err != nil {
		return err
	}
	stagedRows := filterStageFileRows(rows, "STAGED")
	stagedDigest, err := inventoryDigest(
		"tetra-staged-output-inventory-v2\x00",
		stagedRows,
	)
	if err != nil {
		return err
	}
	fullDigest, err := inventoryDigest(
		"tetra-validation-root-inventory-v2\x00",
		rows,
	)
	if err != nil {
		return err
	}
	if stageCopy["input_inventory_sha256"] != inputDigest ||
		stageCopy["original_stage_inventory_before_sha256"] != stagedDigest ||
		stageCopy["original_stage_inventory_after_sha256"] != stagedDigest ||
		stageCopy["copied_staged_subset_inventory_sha256"] != stagedDigest ||
		stageCopy["validation_root_inventory_sha256"] != fullDigest ||
		context["input_inventory_sha256"] != inputDigest ||
		context["staged_subset_inventory_sha256"] != stagedDigest ||
		context["validation_root_inventory_sha256"] != fullDigest ||
		stageCopy["transaction_output_count"] != len(stagedRows) ||
		stageCopy["projected_content_output_count"] != 15 ||
		stageCopy["terminal_pointer_output_count"] != 1 {
		return fmt.Errorf("authoring stage-copy inventory mismatch")
	}
	var copiedBytes uint64
	for _, row := range stagedRows {
		rowBytes, parseErr := semanticU64Value(row["bytes_u64"])
		if parseErr != nil || ^uint64(0)-copiedBytes < rowBytes {
			return fmt.Errorf("authoring stage-copy byte total overflow")
		}
		copiedBytes += rowBytes
	}
	if stageCopy["copied_bytes_u64"] != strconv.FormatUint(copiedBytes, 10) {
		return fmt.Errorf("authoring stage-copy byte total mismatch")
	}
	contextDigest := mustJCSDigest(
		"tetra-roadmap-authoring-validation-context-v1\x00",
		context,
	)
	if report["context_sha256"] != contextDigest ||
		!reflect.DeepEqual(
			report["validation_root_identity"],
			context["validation_root_identity"],
		) {
		return fmt.Errorf("authoring report context binding mismatch")
	}
	for _, field := range []string{
		"validation_full_pass1_sha256",
		"validation_full_pass2_sha256",
	} {
		if report[field] != context["validation_root_inventory_sha256"] {
			return fmt.Errorf("authoring %s mismatch", field)
		}
	}
	for _, field := range []string{
		"staged_subset_pass1_sha256",
		"staged_subset_pass2_sha256",
	} {
		if report[field] != context["staged_subset_inventory_sha256"] {
			return fmt.Errorf("authoring %s mismatch", field)
		}
	}
	if err := verifyMonotonicOrder([]any{
		stageCopy["copy_started_monotonic_ns_u64"],
		stageCopy["copy_finished_monotonic_ns_u64"],
		report["pass1_started_monotonic_ns_u64"],
		report["pass1_finished_monotonic_ns_u64"],
		report["pass2_started_monotonic_ns_u64"],
		report["pass2_finished_monotonic_ns_u64"],
		report["produced_monotonic_ns_u64"],
	}); err != nil {
		return err
	}
	return nil
}

func verifyControllerValidationAcceptance(
	context map[string]any,
	report map[string]any,
	acceptance map[string]any,
) error {
	if err := verifyStagedValidationReport(context, report); err != nil {
		return err
	}
	contextDigest := mustJCSDigest(
		"tetra-staged-validation-context-v2\x00",
		context,
	)
	reportDigest := mustJCSDigest(
		"tetra-staged-validation-report-v2\x00",
		report,
	)
	reportReadbackDigest := mustRawJCSDigest(report)
	if acceptance["staged_validation_context_sha256"] != contextDigest ||
		acceptance["staged_validation_report_sha256"] != reportDigest ||
		acceptance["report_readback_sha256"] != reportReadbackDigest {
		return fmt.Errorf("controller acceptance readback binding mismatch")
	}
	if reportReadbackDigest == reportDigest {
		return fmt.Errorf("raw readback hash aliases domain-separated report digest")
	}
	launch := context["validator_launch_binding"].(map[string]any)
	launchReceipt := launch["controller_launch_receipt"].(map[string]any)
	if !reflect.DeepEqual(
		acceptance["report_descriptor"],
		launchReceipt["report_descriptor"],
	) {
		return fmt.Errorf("controller acceptance report descriptor mismatch")
	}
	reportBytes, err := boundedJCS(report)
	if err != nil {
		return err
	}
	if acceptance["report_jcs_bytes_u64"] != strconv.Itoa(len(reportBytes)) {
		return fmt.Errorf("controller acceptance report length mismatch")
	}
	if acceptance["transaction_id"] != context["transaction_id"] ||
		acceptance["boot_id"] != context["boot_id"] ||
		acceptance["execution_generation_id"] !=
			context["execution_generation_id"] ||
		acceptance["execution_generation_sha256"] !=
			context["execution_generation_sha256"] ||
		acceptance["controller_identity_sha256"] !=
			context["controller_identity_sha256"] {
		return fmt.Errorf("controller acceptance transaction mismatch")
	}
	renderer := acceptance["renderer_revalidation_receipt"].(map[string]any)
	if err := verifyObjectDigest(
		acceptance,
		"renderer_revalidation_receipt_sha256",
		"tetra-renderer-revalidation-receipt-v1\x00",
		renderer,
	); err != nil {
		return err
	}
	stageCopy := context["stage_copy_receipt"].(map[string]any)
	if renderer["transaction_id"] != context["transaction_id"] ||
		renderer["boot_id"] != context["boot_id"] ||
		renderer["execution_generation_id"] != context["execution_generation_id"] ||
		renderer["execution_generation_sha256"] !=
			context["execution_generation_sha256"] ||
		renderer["controller_identity_sha256"] !=
			context["controller_identity_sha256"] ||
		renderer["staged_validation_context_sha256"] != contextDigest ||
		renderer["staged_validation_report_sha256"] != reportDigest ||
		renderer["stage_copy_receipt_sha256"] !=
			context["stage_copy_receipt_sha256"] ||
		renderer["source_inventory_before_sha256"] !=
			context["input_inventory_sha256"] ||
		renderer["source_inventory_after_sha256"] !=
			context["input_inventory_sha256"] ||
		renderer["original_stage_inventory_before_sha256"] !=
			stageCopy["original_stage_inventory_before_sha256"] ||
		renderer["original_stage_inventory_after_sha256"] !=
			stageCopy["original_stage_inventory_after_sha256"] ||
		renderer["expected_authority_pointer_sha256"] !=
			context["expected_authority_pointer_sha256"] {
		return fmt.Errorf("renderer revalidation ancestry mismatch")
	}
	if renderer["validation_full_controller_sha256"] !=
		report["validation_full_pass2_sha256"] ||
		renderer["copied_staged_subset_controller_sha256"] !=
			report["staged_subset_pass2_sha256"] ||
		renderer["validation_full_report_pass2_sha256"] !=
			report["validation_full_pass2_sha256"] ||
		renderer["copied_staged_subset_report_pass2_sha256"] !=
			report["staged_subset_pass2_sha256"] ||
		acceptance["final_validation_root_inventory_sha256"] !=
			renderer["validation_full_controller_sha256"] ||
		acceptance["final_original_stage_inventory_sha256"] !=
			renderer["original_stage_inventory_after_sha256"] {
		return fmt.Errorf("controller postflight inventory mismatch")
	}
	engineA := context["engine_a_verdict"].(map[string]any)
	engineB := report["engine_b_verdict"].(map[string]any)
	if err := verifyMonotonicOrder([]any{
		engineA["finished_monotonic_ns_u64"],
		launchReceipt["launch_monotonic_ns_u64"],
		engineB["pass1_started_monotonic_ns_u64"],
		engineB["pass1_finished_monotonic_ns_u64"],
		engineB["pass2_started_monotonic_ns_u64"],
		engineB["pass2_finished_monotonic_ns_u64"],
		report["produced_monotonic_ns_u64"],
		renderer["revalidation_started_monotonic_ns_u64"],
		renderer["revalidation_finished_monotonic_ns_u64"],
		acceptance["accepted_monotonic_ns_u64"],
	}); err != nil {
		return err
	}
	if acceptance["state"] != "ACCEPTED" ||
		acceptance["technical_promotion_eligible"] != true ||
		acceptance["external_publication_authorized"] != false {
		return fmt.Errorf("controller acceptance state mismatch")
	}
	return nil
}

func semanticU64Value(raw any) (uint64, error) {
	value, ok := raw.(string)
	if !ok {
		return 0, fmt.Errorf("semantic u64 is %T, want string", raw)
	}
	parsed, err := strconv.ParseUint(value, 10, 64)
	if err != nil {
		return 0, err
	}
	return parsed, nil
}

func verifyMonotonicOrder(values []any) error {
	var previous uint64
	for index, raw := range values {
		value, err := semanticU64Value(raw)
		if err != nil {
			return err
		}
		if index > 0 && value < previous {
			return fmt.Errorf("observation %d precedes observation %d", index, index-1)
		}
		previous = value
	}
	return nil
}

func verifyEngineIndependence(engineA, engineB map[string]any) error {
	distinctFields := []string{
		"executable_binding_sha256",
		"language",
		"implementation_family",
		"source_language_profile",
		"source_root_sha256",
		"build_recipe_sha256",
		"compile_toolchain_sha256",
		"runtime_toolchain_sha256",
		"dependency_closure_sha256",
	}
	for _, field := range distinctFields {
		if engineA[field] == engineB[field] {
			return fmt.Errorf("Engine implementations alias %s", field)
		}
	}
	for _, field := range []string{"algorithm_spec_sha256", "schema_set_sha256"} {
		if engineA[field] != engineB[field] {
			return fmt.Errorf("Engine shared input differs for %s", field)
		}
	}
	return nil
}

func verifyObjectDigest(
	container map[string]any,
	digestField string,
	domain string,
	object map[string]any,
) error {
	digest, err := jcsDigest(domain, object)
	if err != nil {
		return err
	}
	if container[digestField] != digest {
		return fmt.Errorf("%s does not bind embedded object", digestField)
	}
	return nil
}

func descriptorMatchesRoot(descriptor, root map[string]any) bool {
	for _, field := range []string{
		"device_u64", "inode_u64", "owner_uid_u64", "mode",
	} {
		if descriptor[field] != root[field] {
			return false
		}
	}
	return descriptor["role"] == "VALIDATION_ROOT" &&
		descriptor["file_type"] == "DIRECTORY" &&
		descriptor["access_mode"] == "READ_ONLY"
}

func stageFileRowsFromAny(raw any) ([]map[string]any, error) {
	array, ok := raw.([]any)
	if !ok {
		return nil, fmt.Errorf("file_rows is not an array")
	}
	rows := make([]map[string]any, len(array))
	for index, item := range array {
		row, ok := item.(map[string]any)
		if !ok {
			return nil, fmt.Errorf("file row %d is not an object", index)
		}
		rows[index] = row
	}
	return rows, nil
}

func verifyRepositoryPath(path string) error {
	if path == "" || !utf8.ValidString(path) {
		return fmt.Errorf("repository path is empty or invalid UTF-8")
	}
	if len([]byte(path)) > 4096 {
		return fmt.Errorf("repository path exceeds 4096 UTF-8 bytes")
	}
	if strings.HasPrefix(path, "/") || strings.Contains(path, "\\") {
		return fmt.Errorf("repository path is not slash-relative")
	}
	components := strings.Split(path, "/")
	if len(components) > 64 {
		return fmt.Errorf("repository path exceeds 64 components")
	}
	for _, component := range components {
		if component == "" || component == "." || component == ".." {
			return fmt.Errorf("repository path has an empty or dot component")
		}
		if len([]byte(component)) > 255 {
			return fmt.Errorf("repository path component exceeds 255 bytes")
		}
		for _, character := range component {
			portable := character >= 'a' && character <= 'z' ||
				character >= 'A' && character <= 'Z' ||
				character >= '0' && character <= '9' ||
				strings.ContainsRune("._+@=-", character)
			if !portable {
				return fmt.Errorf(
					"repository path is outside the portable ASCII NFC subset",
				)
			}
		}
	}
	return nil
}

func verifyStageFileRowOrder(rows []map[string]any) error {
	seen := make(map[string]struct{}, len(rows))
	previous := ""
	for index, row := range rows {
		path, _ := row["path"].(string)
		if err := verifyRepositoryPath(path); err != nil {
			return fmt.Errorf("file row %d: %w", index, err)
		}
		if row["source"] != "SNAPSHOT" && row["source"] != "STAGED" {
			return fmt.Errorf("file row %d has an invalid source", index)
		}
		if _, exists := seen[path]; exists {
			return fmt.Errorf("duplicate logical path %q", path)
		}
		seen[path] = struct{}{}
		sourceRank := "0"
		if row["source"] == "STAGED" {
			sourceRank = "1"
		}
		key := sourceRank + "\x00" + path
		if index > 0 && key <= previous {
			return fmt.Errorf("file rows are not strictly ordered")
		}
		previous = key
	}
	return nil
}

func mustJCSDigest(domain string, object map[string]any) string {
	digest, err := jcsDigest(domain, object)
	if err != nil {
		panic(err)
	}
	return digest
}

func mustRawJCSDigest(object map[string]any) string {
	canonical, err := boundedJCS(object)
	if err != nil {
		panic(err)
	}
	digest := sha256.Sum256(canonical)
	return hex.EncodeToString(digest[:])
}

func jcsDigest(domain string, object map[string]any) (string, error) {
	canonical, err := boundedJCS(object)
	if err != nil {
		return "", err
	}
	preimage := append([]byte(domain), canonical...)
	digest := sha256.Sum256(preimage)
	return hex.EncodeToString(digest[:]), nil
}

func boundedJCS(value any) ([]byte, error) {
	var output bytes.Buffer
	if err := appendBoundedJCS(&output, value, 0); err != nil {
		return nil, err
	}
	if output.Len() > 16777216 {
		return nil, fmt.Errorf("JCS object exceeds 16 MiB")
	}
	return output.Bytes(), nil
}

func appendBoundedJCS(output *bytes.Buffer, value any, depth int) error {
	if depth > 64 {
		return fmt.Errorf("JCS nesting exceeds 64")
	}
	switch typed := value.(type) {
	case nil:
		output.WriteString("null")
	case bool:
		if typed {
			output.WriteString("true")
		} else {
			output.WriteString("false")
		}
	case string:
		if err := appendJCSString(output, typed); err != nil {
			return err
		}
	case json.Number:
		return appendJCSInteger(output, typed.String())
	case int:
		return appendJCSInteger(output, strconv.FormatInt(int64(typed), 10))
	case int64:
		return appendJCSInteger(output, strconv.FormatInt(typed, 10))
	case uint64:
		return appendJCSInteger(output, strconv.FormatUint(typed, 10))
	case []any:
		output.WriteByte('[')
		for index, item := range typed {
			if index != 0 {
				output.WriteByte(',')
			}
			if err := appendBoundedJCS(output, item, depth+1); err != nil {
				return err
			}
		}
		output.WriteByte(']')
	case map[string]any:
		keys := make([]string, 0, len(typed))
		for key := range typed {
			keys = append(keys, key)
		}
		sort.Slice(keys, func(left, right int) bool {
			return compareUTF16(keys[left], keys[right]) < 0
		})
		output.WriteByte('{')
		for index, key := range keys {
			if index != 0 {
				output.WriteByte(',')
			}
			if err := appendJCSString(output, key); err != nil {
				return err
			}
			output.WriteByte(':')
			if err := appendBoundedJCS(output, typed[key], depth+1); err != nil {
				return err
			}
		}
		output.WriteByte('}')
	default:
		return fmt.Errorf("JCS profile rejects %T", value)
	}
	return nil
}

func appendJCSInteger(output *bytes.Buffer, encoded string) error {
	if strings.ContainsAny(encoded, ".eE+") || encoded == "-0" {
		return fmt.Errorf("JCS bounded profile rejects number %q", encoded)
	}
	value, err := strconv.ParseInt(encoded, 10, 64)
	if err != nil || value < -9007199254740991 || value > 9007199254740991 {
		return fmt.Errorf("JCS integer is outside I-JSON exact range")
	}
	if strconv.FormatInt(value, 10) != encoded {
		return fmt.Errorf("JCS integer is not canonical")
	}
	output.WriteString(encoded)
	return nil
}

func appendJCSString(output *bytes.Buffer, value string) error {
	if !utf8.ValidString(value) {
		return fmt.Errorf("JCS string is not valid UTF-8")
	}
	const hexDigits = "0123456789abcdef"
	output.WriteByte('"')
	for _, character := range value {
		switch character {
		case '"', '\\':
			output.WriteByte('\\')
			output.WriteRune(character)
		case '\b':
			output.WriteString(`\b`)
		case '\t':
			output.WriteString(`\t`)
		case '\n':
			output.WriteString(`\n`)
		case '\f':
			output.WriteString(`\f`)
		case '\r':
			output.WriteString(`\r`)
		default:
			if character < 0x20 {
				output.WriteString(`\u00`)
				output.WriteByte(hexDigits[byte(character)>>4])
				output.WriteByte(hexDigits[byte(character)&0x0f])
			} else {
				output.WriteRune(character)
			}
		}
	}
	output.WriteByte('"')
	return nil
}

func compareUTF16(left, right string) int {
	leftUnits := utf16.Encode([]rune(left))
	rightUnits := utf16.Encode([]rune(right))
	limit := len(leftUnits)
	if len(rightUnits) < limit {
		limit = len(rightUnits)
	}
	for index := 0; index < limit; index++ {
		if leftUnits[index] < rightUnits[index] {
			return -1
		}
		if leftUnits[index] > rightUnits[index] {
			return 1
		}
	}
	if len(leftUnits) < len(rightUnits) {
		return -1
	}
	if len(leftUnits) > len(rightUnits) {
		return 1
	}
	return 0
}

func mustInventoryDigest(domain string, rows []map[string]any) string {
	digest, err := inventoryDigest(domain, rows)
	if err != nil {
		panic(err)
	}
	return digest
}

func inventoryDigest(domain string, rows []map[string]any) (string, error) {
	if uint64(len(rows)) > uint64(^uint32(0)) {
		return "", fmt.Errorf("row count exceeds u32")
	}
	preimage := bytes.NewBufferString(domain)
	if err := binary.Write(preimage, binary.BigEndian, uint32(len(rows))); err != nil {
		return "", err
	}
	for _, row := range rows {
		record := &bytes.Buffer{}
		sourceByte := byte(0)
		switch row["source"] {
		case "SNAPSHOT":
		case "STAGED":
			sourceByte = 1
		default:
			return "", fmt.Errorf("invalid inventory source %v", row["source"])
		}
		record.WriteByte(sourceByte)
		path, ok := row["path"].(string)
		if !ok || !utf8.ValidString(path) || uint64(len(path)) > uint64(^uint32(0)) {
			return "", fmt.Errorf("invalid inventory path")
		}
		if err := binary.Write(record, binary.BigEndian, uint32(len(path))); err != nil {
			return "", err
		}
		record.WriteString(path)
		byteCount, err := strconv.ParseUint(row["bytes_u64"].(string), 10, 64)
		if err != nil {
			return "", err
		}
		if err := binary.Write(record, binary.BigEndian, byteCount); err != nil {
			return "", err
		}
		digest, err := hex.DecodeString(row["sha256"].(string))
		if err != nil || len(digest) != sha256.Size {
			return "", fmt.Errorf("invalid inventory row digest")
		}
		record.Write(digest)
		if uint64(record.Len()) > uint64(^uint32(0)) {
			return "", fmt.Errorf("inventory record exceeds u32")
		}
		if err := binary.Write(preimage, binary.BigEndian, uint32(record.Len())); err != nil {
			return "", err
		}
		preimage.Write(record.Bytes())
	}
	digest := sha256.Sum256(preimage.Bytes())
	return hex.EncodeToString(digest[:]), nil
}

func loadRoadmapSchemaStore(t *testing.T) *roadmapSchemaStore {
	return loadRoadmapSchemaStoreFromPaths(t, roadmapExecutionSchemaPaths)
}

func loadRoadmapSchemaStoreFromPaths(
	t *testing.T, paths []string,
) *roadmapSchemaStore {
	t.Helper()
	store := &roadmapSchemaStore{byID: make(map[string]map[string]any)}
	archive := releasefixture.Archive(t, "roadmap")
	seenPaths := make(map[string]struct{}, len(paths))
	for _, rel := range paths {
		if _, repeated := seenPaths[rel]; repeated {
			continue
		}
		seenPaths[rel] = struct{}{}
		raw, err := fs.ReadFile(archive, rel)
		if err != nil {
			t.Fatalf("read %s: %v", rel, err)
		}
		doc := decodeJSONDocument(t, raw)
		id, ok := doc["$id"].(string)
		if !ok || id == "" {
			t.Fatalf("%s must have string $id", rel)
		}
		if _, exists := store.byID[id]; exists {
			t.Fatalf("duplicate schema $id %q", id)
		}
		store.byID[id] = doc
	}
	return store
}

func decodeJSONDocument(t *testing.T, raw []byte) map[string]any {
	t.Helper()
	if err := rejectDuplicateJSONKeys(raw); err != nil {
		t.Fatalf("reject duplicate JSON keys: %v", err)
	}
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.UseNumber()
	var doc map[string]any
	if err := decoder.Decode(&doc); err != nil {
		t.Fatalf("decode JSON: %v", err)
	}
	if decoder.More() {
		t.Fatal("JSON document has trailing values")
	}
	return doc
}

// decodedRoadmapObject holds a document decoded by decodeJSONDocument.
type decodedRoadmapObject struct {
	fields map[string]any
}

func decodeRoadmapObject(t *testing.T, raw []byte) decodedRoadmapObject {
	t.Helper()
	return decodedRoadmapObject{fields: decodeJSONDocument(t, raw)}
}

func (doc decodedRoadmapObject) schemaValue() any {
	if doc.fields == nil {
		return nil // The root JSON value was null.
	}
	return doc.fields
}

func rejectDuplicateJSONKeys(raw []byte) error {
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.UseNumber()
	if err := consumeUniqueJSONValue(decoder, "$"); err != nil {
		return err
	}
	if _, err := decoder.Token(); !errors.Is(err, io.EOF) {
		if err == nil {
			return fmt.Errorf("trailing JSON value")
		}
		return err
	}
	return nil
}

func consumeUniqueJSONValue(decoder *json.Decoder, where string) error {
	token, err := decoder.Token()
	if err != nil {
		return err
	}
	delimiter, ok := token.(json.Delim)
	if !ok {
		return nil
	}
	switch delimiter {
	case '{':
		seen := make(map[string]struct{})
		for decoder.More() {
			keyToken, err := decoder.Token()
			if err != nil {
				return err
			}
			key, ok := keyToken.(string)
			if !ok {
				return fmt.Errorf("%s object key is not a string", where)
			}
			if _, exists := seen[key]; exists {
				return fmt.Errorf("%s duplicate key %q", where, key)
			}
			seen[key] = struct{}{}
			if err := consumeUniqueJSONValue(decoder, where+"/"+key); err != nil {
				return err
			}
		}
		closing, err := decoder.Token()
		if err != nil || closing != json.Delim('}') {
			return fmt.Errorf("%s object is not closed", where)
		}
	case '[':
		for index := 0; decoder.More(); index++ {
			if err := consumeUniqueJSONValue(
				decoder,
				fmt.Sprintf("%s/%d", where, index),
			); err != nil {
				return err
			}
		}
		closing, err := decoder.Token()
		if err != nil || closing != json.Delim(']') {
			return fmt.Errorf("%s array is not closed", where)
		}
	default:
		return fmt.Errorf("%s unexpected delimiter %q", where, delimiter)
	}
	return nil
}

func assertSchemaNodeClosedAndBounded(t *testing.T, where string, node any) {
	t.Helper()
	object, ok := node.(map[string]any)
	if !ok {
		if array, ok := node.([]any); ok {
			for i, child := range array {
				assertSchemaNodeClosedAndBounded(t, fmt.Sprintf("%s/%d", where, i), child)
			}
		}
		return
	}

	if schemaTypeIncludes(object["type"], "object") {
		if object["additionalProperties"] != false {
			t.Fatalf("%s object schema must set additionalProperties=false", where)
		}
		properties, ok := object["properties"].(map[string]any)
		if !ok {
			t.Fatalf("%s object schema must declare properties", where)
		}
		required := stringSet(t, where+"/required", object["required"])
		if len(required) != len(properties) {
			t.Fatalf("%s required set must equal property set", where)
		}
		for name := range properties {
			if _, ok := required[name]; !ok {
				t.Fatalf("%s property %q is optional", where, name)
			}
		}
	}

	if schemaTypeIncludes(object["type"], "array") {
		if _, ok := object["maxItems"]; !ok {
			t.Fatalf("%s array schema must have maxItems", where)
		}
	}
	if schemaTypeIncludes(object["type"], "string") && !hasFiniteValueSet(object) {
		if _, ok := object["maxLength"]; !ok {
			t.Fatalf("%s string schema must have maxLength", where)
		}
	}
	if schemaTypeIncludes(object["type"], "integer") && !hasFiniteValueSet(object) {
		if _, ok := object["minimum"]; !ok {
			t.Fatalf("%s integer schema must have minimum", where)
		}
		if _, ok := object["maximum"]; !ok {
			t.Fatalf("%s integer schema must have maximum", where)
		}
	}

	for key, child := range object {
		if key == "const" || key == "enum" || key == "required" {
			continue
		}
		assertSchemaNodeClosedAndBounded(t, where+"/"+key, child)
	}
}

func hasFiniteValueSet(schema map[string]any) bool {
	if _, ok := schema["const"]; ok {
		return true
	}
	_, ok := schema["enum"]
	return ok
}

func schemaTypeIncludes(raw any, want string) bool {
	switch value := raw.(type) {
	case string:
		return value == want
	case []any:
		for _, item := range value {
			if item == want {
				return true
			}
		}
	}
	return false
}

func stringSet(t *testing.T, where string, raw any) map[string]struct{} {
	t.Helper()
	array, ok := raw.([]any)
	if !ok {
		t.Fatalf("%s must be an array", where)
	}
	result := make(map[string]struct{}, len(array))
	for _, item := range array {
		value, ok := item.(string)
		if !ok || value == "" {
			t.Fatalf("%s contains invalid string %v", where, item)
		}
		if _, exists := result[value]; exists {
			t.Fatalf("%s contains duplicate %q", where, value)
		}
		result[value] = struct{}{}
	}
	return result
}

func assertSchemaRefsResolve(
	t *testing.T,
	store *roadmapSchemaStore,
	currentID string,
	where string,
	node any,
) {
	t.Helper()
	object, ok := node.(map[string]any)
	if !ok {
		if array, ok := node.([]any); ok {
			for i, child := range array {
				assertSchemaRefsResolve(
					t,
					store,
					currentID,
					fmt.Sprintf("%s/%d", where, i),
					child,
				)
			}
		}
		return
	}
	if ref, ok := object["$ref"].(string); ok {
		if _, _, err := store.resolve(currentID, ref); err != nil {
			t.Fatalf("%s unresolved $ref %q: %v", where, ref, err)
		}
	}
	for key, child := range object {
		assertSchemaRefsResolve(t, store, currentID, where+"/"+key, child)
	}
}

func (store *roadmapSchemaStore) resolve(
	currentID string,
	ref string,
) (map[string]any, string, error) {
	documentID, fragment, _ := strings.Cut(ref, "#")
	if documentID == "" {
		documentID = currentID
	} else {
		base, err := url.Parse(currentID)
		if err != nil {
			return nil, "", fmt.Errorf("parse base schema ID %q: %w", currentID, err)
		}
		reference, err := url.Parse(documentID)
		if err != nil {
			return nil, "", fmt.Errorf("parse schema reference %q: %w", documentID, err)
		}
		if !reference.IsAbs() {
			documentID = base.ResolveReference(reference).String()
		}
	}
	document, ok := store.byID[documentID]
	if !ok {
		return nil, "", fmt.Errorf("schema document %q is not loaded", documentID)
	}
	if fragment == "" {
		return document, documentID, nil
	}
	if !strings.HasPrefix(fragment, "/") {
		return nil, "", fmt.Errorf("unsupported fragment %q", fragment)
	}
	var cursor any = document
	for _, token := range strings.Split(strings.TrimPrefix(fragment, "/"), "/") {
		token = strings.ReplaceAll(strings.ReplaceAll(token, "~1", "/"), "~0", "~")
		object, ok := cursor.(map[string]any)
		if !ok {
			return nil, "", fmt.Errorf("pointer parent for %q is not an object", token)
		}
		cursor, ok = object[token]
		if !ok {
			return nil, "", fmt.Errorf("pointer token %q does not exist", token)
		}
	}
	resolved, ok := cursor.(map[string]any)
	if !ok {
		return nil, "", fmt.Errorf("resolved value is not a schema object")
	}
	return resolved, documentID, nil
}

func assertSchemaAccepts(
	t *testing.T,
	store *roadmapSchemaStore,
	documentID string,
	ref string,
	instance any,
) {
	t.Helper()
	assertSchemaAcceptsInput(t, store, documentID, ref, func() any {
		return normalizeJSON(t, instance)
	})
}

func assertDecodedSchemaAccepts(
	t *testing.T,
	store *roadmapSchemaStore,
	documentID string,
	ref string,
	instance decodedRoadmapObject,
) {
	t.Helper()
	assertSchemaAcceptsInput(t, store, documentID, ref, instance.schemaValue)
}

func assertSchemaAcceptsInput(
	t *testing.T,
	store *roadmapSchemaStore,
	documentID string,
	ref string,
	schemaValue func() any,
) {
	t.Helper()
	schema, resolvedID, err := store.resolve(documentID, ref)
	if err != nil {
		t.Fatal(err)
	}
	if err := store.validate(resolvedID, schema, schemaValue(), "$instance"); err != nil {
		t.Fatalf("valid instance rejected: %v", err)
	}
}

func assertSchemaRejects(
	t *testing.T,
	store *roadmapSchemaStore,
	documentID string,
	ref string,
	instance any,
) {
	t.Helper()
	schema, resolvedID, err := store.resolve(documentID, ref)
	if err != nil {
		t.Fatal(err)
	}
	if err := store.validate(resolvedID, schema, normalizeJSON(t, instance), "$instance"); err == nil {
		t.Fatal("invalid instance was accepted")
	}
}

func normalizeJSON(t *testing.T, value any) any {
	t.Helper()
	raw, err := json.Marshal(value)
	if err != nil {
		t.Fatal(err)
	}
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.UseNumber()
	var normalized any
	if err := decoder.Decode(&normalized); err != nil {
		t.Fatal(err)
	}
	return normalized
}

func (store *roadmapSchemaStore) validate(
	currentID string,
	schema map[string]any,
	instance any,
	where string,
) error {
	validation := roadmapSchemaValidation{roadmapSchemaStore: store}
	return validation.validate(currentID, schema, instance, where)
}

func (validation *roadmapSchemaValidation) validate(
	currentID string,
	schema map[string]any,
	instance any,
	where string,
) error {
	if ref, ok := schema["$ref"].(string); ok {
		resolved, resolvedID, err := validation.resolve(currentID, ref)
		if err != nil {
			return fmt.Errorf("%s: %w", where, err)
		}
		if err := validation.validate(resolvedID, resolved, instance, where); err != nil {
			return err
		}
	}
	if constant, ok := schema["const"]; ok && !reflect.DeepEqual(constant, instance) {
		return fmt.Errorf("%s: value differs from const", where)
	}
	if values, ok := schema["enum"].([]any); ok {
		matched := false
		for _, value := range values {
			if reflect.DeepEqual(value, instance) {
				matched = true
				break
			}
		}
		if !matched {
			return fmt.Errorf("%s: value is outside enum", where)
		}
	}
	if oneOf, ok := schema["oneOf"].([]any); ok {
		matches := 0
		for _, raw := range oneOf {
			candidate, ok := raw.(map[string]any)
			if ok && validation.validate(currentID, candidate, instance, where) == nil {
				matches++
			}
		}
		if matches != 1 {
			return fmt.Errorf("%s: oneOf matched %d branches", where, matches)
		}
	}
	if allOf, ok := schema["allOf"].([]any); ok {
		for _, raw := range allOf {
			candidate, ok := raw.(map[string]any)
			if !ok {
				return fmt.Errorf("%s: allOf branch is not an object", where)
			}
			if err := validation.validate(currentID, candidate, instance, where); err != nil {
				return err
			}
		}
	}
	if rawType, ok := schema["type"]; ok && !instanceMatchesType(rawType, instance) {
		return fmt.Errorf("%s: type mismatch", where)
	}

	switch value := instance.(type) {
	case map[string]any:
		if err := validation.validateObjectKeywords(currentID, schema, value, where); err != nil {
			return err
		}
	case []any:
		if err := validation.validateArrayKeywords(currentID, schema, value, where); err != nil {
			return err
		}
	case string:
		if err := validation.validateStringKeywords(schema, value, where); err != nil {
			return err
		}
	case json.Number:
		if err := validateNumberKeywords(schema, value, where); err != nil {
			return err
		}
	}
	return nil
}

func instanceMatchesType(rawType any, instance any) bool {
	types := []string{}
	switch value := rawType.(type) {
	case string:
		types = append(types, value)
	case []any:
		for _, item := range value {
			if text, ok := item.(string); ok {
				types = append(types, text)
			}
		}
	}
	for _, valueType := range types {
		switch valueType {
		case "null":
			if instance == nil {
				return true
			}
		case "object":
			_, ok := instance.(map[string]any)
			if ok {
				return true
			}
		case "array":
			_, ok := instance.([]any)
			if ok {
				return true
			}
		case "string":
			_, ok := instance.(string)
			if ok {
				return true
			}
		case "boolean":
			_, ok := instance.(bool)
			if ok {
				return true
			}
		case "integer":
			number, ok := instance.(json.Number)
			if ok && !strings.ContainsAny(number.String(), ".eE") {
				return true
			}
		}
	}
	return false
}

func (validation *roadmapSchemaValidation) validateObjectKeywords(
	currentID string,
	schema map[string]any,
	value map[string]any,
	where string,
) error {
	properties, _ := schema["properties"].(map[string]any)
	if required, ok := schema["required"].([]any); ok {
		for _, raw := range required {
			name, _ := raw.(string)
			if _, exists := value[name]; !exists {
				return fmt.Errorf("%s: missing required property %q", where, name)
			}
		}
	}
	for name, child := range value {
		rawSchema, exists := properties[name]
		if !exists {
			if schema["additionalProperties"] == false {
				return fmt.Errorf("%s: additional property %q", where, name)
			}
			continue
		}
		childSchema, ok := rawSchema.(map[string]any)
		if !ok {
			return fmt.Errorf("%s/%s: property schema is invalid", where, name)
		}
		if err := validation.validate(currentID, childSchema, child, where+"/"+name); err != nil {
			return err
		}
	}
	return nil
}

func (validation *roadmapSchemaValidation) validateArrayKeywords(
	currentID string,
	schema map[string]any,
	value []any,
	where string,
) error {
	if min, ok := integerKeyword(schema, "minItems"); ok && int64(len(value)) < min {
		return fmt.Errorf("%s: array shorter than minItems", where)
	}
	if max, ok := integerKeyword(schema, "maxItems"); ok && int64(len(value)) > max {
		return fmt.Errorf("%s: array longer than maxItems", where)
	}
	if schema["uniqueItems"] == true {
		seen := make(map[string]struct{}, len(value))
		for _, item := range value {
			raw, _ := json.Marshal(item)
			key := string(raw)
			if _, exists := seen[key]; exists {
				return fmt.Errorf("%s: duplicate array item", where)
			}
			seen[key] = struct{}{}
		}
	}
	prefixLength := 0
	if rawPrefix, ok := schema["prefixItems"].([]any); ok {
		prefixLength = len(rawPrefix)
		for index, rawSchema := range rawPrefix {
			if index >= len(value) {
				break
			}
			itemSchema, ok := rawSchema.(map[string]any)
			if !ok {
				return fmt.Errorf("%s/%d: prefixItems schema is invalid", where, index)
			}
			if err := validation.validate(
				currentID,
				itemSchema,
				value[index],
				fmt.Sprintf("%s/%d", where, index),
			); err != nil {
				return err
			}
		}
	}
	if schema["items"] == false && len(value) > prefixLength {
		return fmt.Errorf("%s: array has items beyond prefixItems", where)
	}
	if rawItems, ok := schema["items"].(map[string]any); ok {
		for i := prefixLength; i < len(value); i++ {
			item := value[i]
			if err := validation.validate(
				currentID,
				rawItems,
				item,
				fmt.Sprintf("%s/%d", where, i),
			); err != nil {
				return err
			}
		}
	}
	return nil
}

func (validation *roadmapSchemaValidation) validateStringKeywords(
	schema map[string]any, value string, where string,
) error {
	length := int64(utf8.RuneCountInString(value))
	if min, ok := integerKeyword(schema, "minLength"); ok && length < min {
		return fmt.Errorf("%s: string shorter than minLength", where)
	}
	if max, ok := integerKeyword(schema, "maxLength"); ok && length > max {
		return fmt.Errorf("%s: string longer than maxLength", where)
	}
	if pattern, ok := schema["pattern"].(string); ok {
		matcher := validation.patterns[pattern]
		if matcher == nil {
			var err error
			matcher, err = regexp.Compile(pattern)
			if err != nil {
				return fmt.Errorf("%s: invalid schema pattern: %w", where, err)
			}
			if validation.patterns == nil {
				validation.patterns = make(map[string]*regexp.Regexp)
			}
			validation.patterns[pattern] = matcher
		}
		if !matcher.MatchString(value) {
			return fmt.Errorf("%s: string does not match pattern", where)
		}
	}
	return nil
}

func validateNumberKeywords(schema map[string]any, value json.Number, where string) error {
	number, err := strconv.ParseInt(value.String(), 10, 64)
	if err != nil {
		return fmt.Errorf("%s: invalid integer: %w", where, err)
	}
	if min, ok := integerKeyword(schema, "minimum"); ok && number < min {
		return fmt.Errorf("%s: integer below minimum", where)
	}
	if max, ok := integerKeyword(schema, "maximum"); ok && number > max {
		return fmt.Errorf("%s: integer above maximum", where)
	}
	return nil
}

func integerKeyword(schema map[string]any, name string) (int64, bool) {
	raw, ok := schema[name]
	if !ok {
		return 0, false
	}
	number, ok := raw.(json.Number)
	if !ok {
		return 0, false
	}
	value, err := strconv.ParseInt(number.String(), 10, 64)
	if err != nil {
		return 0, false
	}
	return value, true
}

func sortedKeys(object map[string]any) []string {
	keys := make([]string, 0, len(object))
	for key := range object {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	return keys
}
