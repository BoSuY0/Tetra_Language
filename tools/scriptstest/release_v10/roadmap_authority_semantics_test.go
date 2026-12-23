package release_v10

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"reflect"
	"sort"
	"strconv"
	"strings"
	"testing"

	"tetra_language/tools/internal/releasefixture"
)

func TestRoadmapAuthoritySemanticOwnerAndDispatchParity(t *testing.T) {
	root := releasefixture.Root(t, "roadmap")
	graphRaw := mustReadRoadmapAuthority(t, root,
		"docs/contracts/release/v1-roadmap-task-graph.v1.json")
	taskIORaw := mustReadRoadmapAuthority(t, root,
		"docs/contracts/release/v1-roadmap-task-io.v1.json")
	evidenceRaw := mustReadRoadmapAuthority(t, root,
		"docs/contracts/release/v1-roadmap-evidence-contracts.v1.json")
	if err := validateRoadmapAuthoritySemantics(graphRaw, taskIORaw, evidenceRaw); err != nil {
		t.Fatal(err)
	}

	var taskIO map[string]any
	if err := json.Unmarshal(taskIORaw, &taskIO); err != nil {
		t.Fatal(err)
	}
	for _, rawTask := range taskIO["tasks"].([]any) {
		task := rawTask.(map[string]any)
		if task["task_id"] != "V1-080" {
			continue
		}
		for _, rawPath := range task["paths"].([]any) {
			path := rawPath.(map[string]any)
			if path["output_owner"] == "V1-080" {
				path["output_owner"] = "V1-068"
			}
		}
	}
	mutatedTaskIO, err := json.MarshalIndent(taskIO, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	mutatedTaskIO = append(mutatedTaskIO, '\n')
	var evidence map[string]any
	if err := json.Unmarshal(evidenceRaw, &evidence); err != nil {
		t.Fatal(err)
	}
	taskIODigest := sha256.Sum256(mutatedTaskIO)
	evidence["task_io_sha256"] = hex.EncodeToString(taskIODigest[:])
	coherentEvidence, err := json.MarshalIndent(evidence, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	coherentEvidence = append(coherentEvidence, '\n')
	if err := validateRoadmapAuthoritySemantics(
		graphRaw, mutatedTaskIO, coherentEvidence,
	); err == nil {
		t.Fatal("coherent V1-080 output-owner substitution was accepted")
	}

	if err := json.Unmarshal(evidenceRaw, &evidence); err != nil {
		t.Fatal(err)
	}
	for _, rawContract := range evidence["contracts"].([]any) {
		contract := rawContract.(map[string]any)
		if contract["task_id"] != "V1-080" {
			continue
		}
		contract["task_dispatch_id"] = "V1-068"
		dispatch := contract["validator_dispatch"].(map[string]any)
		dispatch["task_dispatch_id"] = "V1-068"
	}
	mutatedEvidence, err := json.MarshalIndent(evidence, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	mutatedEvidence = append(mutatedEvidence, '\n')
	if err := validateRoadmapAuthoritySemantics(
		graphRaw, taskIORaw, mutatedEvidence,
	); err == nil {
		t.Fatal("coherent V1-080 evidence-dispatch substitution was accepted")
	}

	for _, mutation := range []struct {
		name   string
		mutate func(map[string]any, map[string]any)
	}{
		{
			name: "unknown producer-closure principal",
			mutate: func(taskIO, _ map[string]any) {
				path := roadmapAuthorityMutationPath(t, taskIO, "V1-080",
					"reports/v1_0/actors/flagship-native-app.json")
				path["producer_closure"] = append(
					path["producer_closure"].([]any), "V1-BOGUS",
				)
			},
		},
		{
			name: "owned producer substitution",
			mutate: func(taskIO, _ map[string]any) {
				path := roadmapAuthorityMutationPath(t, taskIO, "V1-080",
					"reports/v1_0/actors/flagship-native-app.json")
				path["producer"] = "V1-068"
			},
		},
		{
			name: "evidence output retargeted to source",
			mutate: func(taskIO, evidence map[string]any) {
				roadmapAuthoritySetMutationOutputs(
					t, taskIO, evidence, "V1-080",
					[]any{"docs/user/examples/tetra_studio.md"},
				)
			},
		},
		{
			name: "global exact-output collision",
			mutate: func(taskIO, evidence map[string]any) {
				const collision = "reports/v1_0/actors/actor-supervision.json"
				path := roadmapAuthorityMutationPath(t, taskIO, "V1-080",
					"reports/v1_0/actors/flagship-native-app.json")
				path["locator"] = collision
				roadmapAuthoritySetMutationOutputs(
					t, taskIO, evidence, "V1-080", []any{collision},
				)
				for _, rawContract := range evidence["contracts"].([]any) {
					contract := rawContract.(map[string]any)
					if contract["task_id"] == "V1-080" {
						contract["evidence_artifact"] = collision
					}
				}
			},
		},
	} {
		t.Run(mutation.name, func(t *testing.T) {
			var mutatedIO, mutatedEvidence map[string]any
			if err := json.Unmarshal(taskIORaw, &mutatedIO); err != nil {
				t.Fatal(err)
			}
			if err := json.Unmarshal(evidenceRaw, &mutatedEvidence); err != nil {
				t.Fatal(err)
			}
			mutation.mutate(mutatedIO, mutatedEvidence)
			ioRaw, err := json.MarshalIndent(mutatedIO, "", "  ")
			if err != nil {
				t.Fatal(err)
			}
			ioRaw = append(ioRaw, '\n')
			digest := sha256.Sum256(ioRaw)
			mutatedEvidence["task_io_sha256"] = hex.EncodeToString(digest[:])
			evidenceBytes, err := json.MarshalIndent(mutatedEvidence, "", "  ")
			if err != nil {
				t.Fatal(err)
			}
			evidenceBytes = append(evidenceBytes, '\n')
			if err := validateRoadmapAuthoritySemantics(
				graphRaw, ioRaw, evidenceBytes,
			); err == nil {
				t.Fatalf("coherent %s mutation was accepted", mutation.name)
			}
		})
	}
}

func roadmapAuthorityMutationPath(
	t *testing.T, taskIO map[string]any, taskID, locator string,
) map[string]any {
	t.Helper()
	for _, rawTask := range taskIO["tasks"].([]any) {
		task := rawTask.(map[string]any)
		if task["task_id"] != taskID {
			continue
		}
		for _, rawPath := range task["paths"].([]any) {
			path := rawPath.(map[string]any)
			if path["locator"] == locator {
				return path
			}
		}
	}
	t.Fatalf("mutation path absent: %s:%s", taskID, locator)
	return nil
}

func roadmapAuthoritySetMutationOutputs(
	t *testing.T, taskIO, evidence map[string]any, taskID string, outputs []any,
) {
	t.Helper()
	foundIO := false
	for _, rawTask := range taskIO["tasks"].([]any) {
		task := rawTask.(map[string]any)
		if task["task_id"] == taskID {
			task["generated_outputs"] = outputs
			foundIO = true
		}
	}
	foundEvidence := false
	for _, rawContract := range evidence["contracts"].([]any) {
		contract := rawContract.(map[string]any)
		if contract["task_id"] == taskID {
			contract["generated_outputs"] = outputs
			foundEvidence = true
		}
	}
	if !foundIO || !foundEvidence {
		t.Fatalf("mutation output task absent: %s", taskID)
	}
}

func mustReadRoadmapAuthority(t *testing.T, root, relative string) []byte {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(relative)))
	if err != nil {
		t.Fatal(err)
	}
	return raw
}

type roadmapAuthorityTaskBinding struct {
	ioID                 string
	evidenceID           string
	predecessors         []string
	externalRequirements []string
}

type roadmapAuthorityIOBinding struct {
	generatedOutputs []string
	negativeTests    []string
	rollback         string
	writeRoles       map[string]string
}

func validateRoadmapAuthoritySemantics(graphRaw, taskIORaw, evidenceRaw []byte) error {
	graph, err := decodeRoadmapAuthorityObject(graphRaw, "task graph")
	if err != nil {
		return err
	}
	taskIO, err := decodeRoadmapAuthorityObject(taskIORaw, "task I/O")
	if err != nil {
		return err
	}
	evidence, err := decodeRoadmapAuthorityObject(evidenceRaw, "evidence")
	if err != nil {
		return err
	}
	if err := exactRoadmapAuthorityKeys(
		graph, roadmapAuthorityGraphTopKeys(graph), "task graph",
	); err != nil {
		return err
	}
	if err := exactRoadmapAuthorityKeys(
		taskIO, roadmapAuthorityIOTopKeys(taskIO), "task I/O",
	); err != nil {
		return err
	}
	if err := exactRoadmapAuthorityKeys(
		evidence, roadmapAuthorityEvidenceTopKeys(evidence), "evidence",
	); err != nil {
		return err
	}
	expectedGraphSchema := "tetra.v1.roadmap.task-graph.v1"
	if graph["product_task_count"] != nil {
		expectedGraphSchema = "tetra.v1.roadmap.task-graph.v2"
	}
	if err := requireRoadmapAuthorityString(
		graph, "schema", expectedGraphSchema, "task graph",
	); err != nil {
		return err
	}
	if err := requireRoadmapAuthorityString(
		taskIO, "schema", "tetra.v1.roadmap.task-io.v1", "task I/O",
	); err != nil {
		return err
	}
	if err := requireRoadmapAuthorityString(
		evidence, "schema", "tetra.v1.roadmap.evidence-contracts.v1", "evidence",
	); err != nil {
		return err
	}
	if err := validateRoadmapAuthorityGraphTopology(graph); err != nil {
		return err
	}
	graphDigest := sha256.Sum256(graphRaw)
	if err := requireRoadmapAuthorityString(
		taskIO, "graph_sha256", hex.EncodeToString(graphDigest[:]), "task I/O",
	); err != nil {
		return err
	}
	taskIODigest := sha256.Sum256(taskIORaw)
	if err := requireRoadmapAuthorityString(
		evidence, "task_io_sha256", hex.EncodeToString(taskIODigest[:]), "evidence",
	); err != nil {
		return err
	}

	graphTasks, err := roadmapAuthorityTaskMap(graph)
	if err != nil {
		return err
	}
	ioTasks, err := roadmapAuthorityIOMap(taskIO, graphTasks)
	if err != nil {
		return err
	}
	if err := roadmapAuthorityEvidenceClosure(evidence, graphTasks, ioTasks); err != nil {
		return err
	}
	return roadmapAuthorityCountClosure(graph, taskIO, evidence, graphTasks)
}

func decodeRoadmapAuthorityObject(raw []byte, label string) (map[string]any, error) {
	if len(raw) == 0 || raw[0] == 0xef || bytes.Contains(raw, []byte{'\r'}) ||
		!bytes.HasSuffix(raw, []byte{'\n'}) {
		return nil, fmt.Errorf("%s is not strict LF JSON", label)
	}
	if err := rejectDuplicateJSONKeys(raw); err != nil {
		return nil, fmt.Errorf("%s duplicate-key rejection: %w", label, err)
	}
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.UseNumber()
	var value any
	if err := decoder.Decode(&value); err != nil {
		return nil, fmt.Errorf("%s decode: %w", label, err)
	}
	var trailing any
	if err := decoder.Decode(&trailing); err != io.EOF {
		return nil, fmt.Errorf("%s has trailing JSON", label)
	}
	object, ok := value.(map[string]any)
	if !ok {
		return nil, fmt.Errorf("%s is not an object", label)
	}
	return object, nil
}

func roadmapAuthorityTaskMap(
	graph map[string]any,
) (map[string]roadmapAuthorityTaskBinding, error) {
	successor := graph["product_task_count"] != nil
	taskKeys := roadmapAuthorityLegacyGraphTaskKeys
	if successor {
		taskKeys = roadmapAuthoritySuccessorGraphTaskKeys
	}
	result := make(map[string]roadmapAuthorityTaskBinding)
	if err := collectRoadmapAuthorityGraphTasks(
		graph["tasks"], taskKeys, result, "product task",
	); err != nil {
		return nil, err
	}
	if successor {
		if err := collectRoadmapAuthorityGraphTasks(
			graph["bootstrap_tasks"], roadmapAuthorityBootstrapGraphTaskKeys,
			result, "bootstrap task",
		); err != nil {
			return nil, err
		}
	}
	return result, nil
}

func collectRoadmapAuthorityGraphTasks(
	raw any,
	expectedKeys []string,
	result map[string]roadmapAuthorityTaskBinding,
	label string,
) error {
	rows, ok := raw.([]any)
	if !ok {
		return fmt.Errorf("%s rows are not an array", label)
	}
	for index, rawRow := range rows {
		row, ok := rawRow.(map[string]any)
		if !ok {
			return fmt.Errorf("%s %d is not an object", label, index)
		}
		if err := exactRoadmapAuthorityKeys(row, expectedKeys, label); err != nil {
			return err
		}
		id, err := roadmapAuthorityString(row, "id", label)
		if err != nil {
			return err
		}
		if _, exists := result[id]; exists {
			return fmt.Errorf("duplicate graph task %s", id)
		}
		ioID, err := roadmapAuthorityString(row, "io_contract_id", label)
		if err != nil {
			return err
		}
		evidenceID, err := roadmapAuthorityString(row, "evidence_contract_id", label)
		if err != nil {
			return err
		}
		if ioID != "IO-"+id || evidenceID != "EV-"+id {
			return fmt.Errorf("%s has mismatched contract IDs", id)
		}
		predecessorField := "hard_predecessors"
		if row["unified_hard_predecessors"] != nil {
			predecessorField = "unified_hard_predecessors"
		}
		predecessors, err := roadmapAuthorityStringSlice(row[predecessorField], id)
		if err != nil && row[predecessorField] != nil {
			return err
		}
		if row[predecessorField] == nil {
			predecessors = []string{}
		}
		external, err := roadmapAuthorityStringSlice(row["external_requirements"], id)
		if err != nil && row["external_requirements"] != nil {
			return err
		}
		if row["external_requirements"] == nil {
			external = []string{}
		}
		result[id] = roadmapAuthorityTaskBinding{
			ioID: ioID, evidenceID: evidenceID,
			predecessors: predecessors, externalRequirements: external,
		}
	}
	return nil
}

func roadmapAuthorityIOMap(
	taskIO map[string]any,
	graphTasks map[string]roadmapAuthorityTaskBinding,
) (map[string]roadmapAuthorityIOBinding, error) {
	result := make(map[string]roadmapAuthorityIOBinding)
	if err := collectRoadmapAuthorityIOTasks(
		taskIO["tasks"], roadmapAuthorityIOTaskKeys, graphTasks, result, false,
	); err != nil {
		return nil, err
	}
	if taskIO["product_task_count"] != nil {
		if err := collectRoadmapAuthorityIOTasks(
			taskIO["bootstrap_tasks"], roadmapAuthorityBootstrapIOTaskKeys,
			graphTasks, result, true,
		); err != nil {
			return nil, err
		}
	}
	if err := roadmapAuthorityGlobalPathClosure(taskIO, graphTasks, result); err != nil {
		return nil, err
	}
	return result, nil
}

func collectRoadmapAuthorityIOTasks(
	raw any,
	expectedKeys []string,
	graphTasks map[string]roadmapAuthorityTaskBinding,
	result map[string]roadmapAuthorityIOBinding,
	bootstrap bool,
) error {
	rows, ok := raw.([]any)
	if !ok {
		return fmt.Errorf("task I/O rows are not an array")
	}
	for index, rawRow := range rows {
		row, ok := rawRow.(map[string]any)
		if !ok {
			return fmt.Errorf("task I/O row %d is not an object", index)
		}
		if err := exactRoadmapAuthorityKeys(row, expectedKeys, "task I/O row"); err != nil {
			return err
		}
		taskID, err := roadmapAuthorityString(row, "task_id", "task I/O row")
		if err != nil {
			return err
		}
		binding, exists := graphTasks[taskID]
		if !exists {
			return fmt.Errorf("task I/O references unknown task %s", taskID)
		}
		id, err := roadmapAuthorityString(row, "id", "task I/O row")
		if err != nil || id != binding.ioID {
			return fmt.Errorf("task I/O ID mismatch for %s", taskID)
		}
		if _, exists := result[taskID]; exists {
			return fmt.Errorf("duplicate task I/O row %s", taskID)
		}
		writeRoles, err := roadmapAuthorityPathClosure(row, taskID)
		if err != nil {
			return err
		}
		outputs, err := roadmapAuthorityStringSlice(row["generated_outputs"], taskID)
		if err != nil {
			return err
		}
		negative, err := roadmapAuthorityStringSlice(row["negative_tests"], taskID)
		if err != nil {
			return err
		}
		rollback, err := roadmapAuthorityString(row, "runtime_failure_rollback", taskID)
		if err != nil {
			return err
		}
		if bootstrap && row["proof_ownership"] == nil {
			return fmt.Errorf("bootstrap task %s has no proof ownership", taskID)
		}
		result[taskID] = roadmapAuthorityIOBinding{
			generatedOutputs: outputs,
			negativeTests:    negative,
			rollback:         rollback,
			writeRoles:       writeRoles,
		}
	}
	return nil
}

func roadmapAuthorityPathClosure(
	row map[string]any, taskID string,
) (map[string]string, error) {
	rawPaths, ok := row["paths"].([]any)
	if !ok || len(rawPaths) == 0 {
		return nil, fmt.Errorf("task %s has no path rows", taskID)
	}
	owned := make(map[string]int)
	writeRoles := make(map[string]string)
	seenLocators := make(map[string]bool)
	for index, rawPath := range rawPaths {
		path, ok := rawPath.(map[string]any)
		if !ok {
			return nil, fmt.Errorf("task %s path %d is not an object", taskID, index)
		}
		if err := exactRoadmapAuthorityKeys(
			path, roadmapAuthorityPathKeys, "task path",
		); err != nil {
			return nil, err
		}
		locator, err := roadmapAuthorityString(path, "locator", "task path")
		if err != nil {
			return nil, err
		}
		if seenLocators[locator] {
			return nil, fmt.Errorf("task %s duplicates path %s", taskID, locator)
		}
		seenLocators[locator] = true
		access, err := roadmapAuthorityString(path, "access", "task path")
		if err != nil {
			return nil, err
		}
		owner, ownerIsString := path["output_owner"].(string)
		switch access {
		case "read":
			if path["output_owner"] != nil {
				return nil, fmt.Errorf("read-only path %s has an output owner", locator)
			}
		case "write", "read_write":
			if !ownerIsString || owner != taskID {
				return nil, fmt.Errorf("path %s owner is not task %s", locator, taskID)
			}
			closure, err := roadmapAuthorityStringSlice(path["producer_closure"], locator)
			if err != nil || !roadmapAuthorityContains(closure, taskID) {
				return nil, fmt.Errorf("path %s producer closure omits owner %s", locator, taskID)
			}
			owned[locator]++
			role, err := roadmapAuthorityString(path, "role", "task path")
			if err != nil {
				return nil, err
			}
			writeRoles[locator] = role
		default:
			return nil, fmt.Errorf("path %s has invalid access %q", locator, access)
		}
	}
	outputs, err := roadmapAuthorityStringSlice(
		row["declared_output_locators"], taskID,
	)
	if err != nil {
		return nil, err
	}
	for _, output := range outputs {
		if owned[output] != 1 {
			return nil, fmt.Errorf(
				"task %s declared output %s has no exact owner", taskID, output,
			)
		}
	}
	return writeRoles, nil
}

type roadmapAuthorityTopologyNode struct {
	id           string
	predecessors []string
	barrier      int
}

func validateRoadmapAuthorityGraphTopology(graph map[string]any) error {
	if graph["product_task_count"] == nil {
		return nil
	}
	product, err := roadmapAuthorityTopologyNodes(graph["tasks"], "product", false)
	if err != nil {
		return err
	}
	bootstrap, err := roadmapAuthorityTopologyNodes(
		graph["bootstrap_tasks"], "bootstrap", false,
	)
	if err != nil {
		return err
	}
	if len(product) != 140 || len(bootstrap) != 6 {
		return fmt.Errorf(
			"successor topology rows = %d/%d, want 140/6", len(product), len(bootstrap),
		)
	}
	productEdges, err := roadmapAuthorityValidateTopologySet(product, nil, "product")
	if err != nil {
		return err
	}
	bootstrapEdges, err := roadmapAuthorityValidateTopologySet(
		bootstrap, nil, "bootstrap",
	)
	if err != nil {
		return err
	}
	if productEdges != 306 || bootstrapEdges != 5 {
		return fmt.Errorf(
			"successor hard edges = %d/%d, want 306/5", productEdges, bootstrapEdges,
		)
	}
	unified, err := roadmapAuthorityTopologyNodes(graph["tasks"], "product", true)
	if err != nil {
		return err
	}
	unifiedBootstrap, err := roadmapAuthorityTopologyNodes(
		graph["bootstrap_tasks"], "bootstrap", true,
	)
	if err != nil {
		return err
	}
	for id, node := range unifiedBootstrap {
		if _, duplicate := unified[id]; duplicate {
			return fmt.Errorf("unified topology duplicates %s", id)
		}
		unified[id] = node
	}
	unifiedEdges, err := roadmapAuthorityValidateTopologySet(unified, nil, "unified")
	if err != nil {
		return err
	}
	if len(unified) != 146 || unifiedEdges != 312 {
		return fmt.Errorf(
			"unified topology = %d/%d, want 146/312", len(unified), unifiedEdges,
		)
	}
	for field, expected := range map[string]int{
		"task_count": 140, "product_task_count": 140,
		"product_hard_edge_count": 306, "bootstrap_task_count": 6,
		"bootstrap_hard_edge_count": 5, "boundary_hard_edge_count": 1,
		"unified_node_count": 146, "unified_hard_edge_count": 312,
	} {
		actual, err := roadmapAuthorityInt(graph, field, "task graph")
		if err != nil || actual != expected {
			return fmt.Errorf("task graph %s = %d, want %d", field, actual, expected)
		}
	}
	conditional, ok := graph["conditional_edges"].([]any)
	if !ok {
		return fmt.Errorf("task graph conditional edges are not an array")
	}
	conditionalCount, err := roadmapAuthorityInt(
		graph, "conditional_edge_count", "task graph",
	)
	if err != nil || conditionalCount != len(conditional) {
		return fmt.Errorf("task graph conditional-edge count is not derived")
	}
	return nil
}

func roadmapAuthorityTopologyNodes(
	raw any, label string, unified bool,
) (map[string]roadmapAuthorityTopologyNode, error) {
	rows, ok := raw.([]any)
	if !ok {
		return nil, fmt.Errorf("%s topology rows are not an array", label)
	}
	result := make(map[string]roadmapAuthorityTopologyNode, len(rows))
	for index, rawRow := range rows {
		row, ok := rawRow.(map[string]any)
		if !ok {
			return nil, fmt.Errorf("%s topology row %d is not an object", label, index)
		}
		id, err := roadmapAuthorityString(row, "id", label)
		if err != nil {
			return nil, err
		}
		if _, duplicate := result[id]; duplicate {
			return nil, fmt.Errorf("%s topology duplicates %s", label, id)
		}
		predecessorField := "hard_predecessors"
		barrierField := "barrier"
		if unified {
			predecessorField = "unified_hard_predecessors"
			barrierField = "unified_barrier"
		}
		predecessors, err := roadmapAuthorityStringSlice(row[predecessorField], id)
		if err != nil {
			return nil, err
		}
		barrier, err := roadmapAuthorityInt(row, barrierField, id)
		if err != nil {
			return nil, err
		}
		result[id] = roadmapAuthorityTopologyNode{
			id: id, predecessors: predecessors, barrier: barrier,
		}
	}
	return result, nil
}

func roadmapAuthorityValidateTopologySet(
	nodes map[string]roadmapAuthorityTopologyNode,
	additional map[string]bool,
	label string,
) (int, error) {
	indegree := make(map[string]int, len(nodes))
	successors := make(map[string][]string, len(nodes))
	edges := 0
	for id, node := range nodes {
		indegree[id] = len(node.predecessors)
		edges += len(node.predecessors)
		for _, predecessor := range node.predecessors {
			if predecessor == id {
				return 0, fmt.Errorf("%s topology self edge %s", label, id)
			}
			predecessorNode, exists := nodes[predecessor]
			if !exists && (additional == nil || !additional[predecessor]) {
				return 0, fmt.Errorf(
					"%s topology %s has unknown predecessor %s", label, id, predecessor,
				)
			}
			if exists && predecessorNode.barrier >= node.barrier {
				return 0, fmt.Errorf(
					"%s topology barrier is not increasing: %s -> %s", label, predecessor, id,
				)
			}
			successors[predecessor] = append(successors[predecessor], id)
		}
	}
	ready := make([]string, 0)
	for id, degree := range indegree {
		if degree == 0 {
			ready = append(ready, id)
		}
	}
	sort.Strings(ready)
	visited := 0
	for len(ready) > 0 {
		id := ready[0]
		ready = ready[1:]
		visited++
		for _, successor := range successors[id] {
			indegree[successor]--
			if indegree[successor] == 0 {
				ready = append(ready, successor)
				sort.Strings(ready)
			}
		}
	}
	if visited != len(nodes) {
		return 0, fmt.Errorf("%s topology contains a cycle", label)
	}
	return edges, nil
}

type roadmapAuthorityWriter struct {
	taskID     string
	role       string
	scope      string
	digestRule string
}

func roadmapAuthorityGlobalPathClosure(
	taskIO map[string]any,
	graphTasks map[string]roadmapAuthorityTaskBinding,
	ioTasks map[string]roadmapAuthorityIOBinding,
) error {
	successor := taskIO["product_task_count"] != nil
	allowed := map[string]bool{"authority-baseline": true}
	if successor {
		allowed["roadmap-static-authority"] = true
	}
	for taskID, binding := range graphTasks {
		allowed[taskID] = true
		for _, capability := range binding.externalRequirements {
			allowed[capability] = true
		}
	}
	writers := make(map[string][]roadmapAuthorityWriter)
	generatedReads := make([]struct {
		taskID, locator, producer, scope, digestRule string
	}, 0)
	arrays := []any{taskIO["tasks"]}
	if taskIO["bootstrap_tasks"] != nil {
		arrays = append(arrays, taskIO["bootstrap_tasks"])
	}
	for _, rawArray := range arrays {
		rows, ok := rawArray.([]any)
		if !ok {
			return fmt.Errorf("task I/O path rows are not an array")
		}
		for _, rawTask := range rows {
			task := rawTask.(map[string]any)
			taskID := task["task_id"].(string)
			binding, exists := graphTasks[taskID]
			if !exists {
				return fmt.Errorf("path task %s is absent from graph", taskID)
			}
			for _, rawPath := range task["paths"].([]any) {
				path := rawPath.(map[string]any)
				locator := path["locator"].(string)
				role := path["role"].(string)
				scope := path["scope"].(string)
				access := path["access"].(string)
				kind := path["kind"].(string)
				baselineState := path["baseline_state"].(string)
				digestRule := path["digest_rule"].(string)
				producer, producerOK := path["producer"].(string)
				baselineProducer, baselineOK := path["baseline_producer"].(string)
				owner, ownerOK := path["output_owner"].(string)
				closure, err := roadmapAuthorityStringSlice(
					path["producer_closure"], taskID+":"+locator,
				)
				if err != nil {
					return err
				}
				for _, principal := range closure {
					if !allowed[principal] {
						return fmt.Errorf("path %s has unknown closure principal %s", locator, principal)
					}
					if _, isTask := graphTasks[principal]; isTask && principal != taskID &&
						!roadmapAuthorityIsAncestor(principal, taskID, graphTasks) {
						return fmt.Errorf("path %s has non-ancestor principal %s", locator, principal)
					}
				}
				for _, principal := range []struct {
					value string
					ok    bool
				}{{producer, producerOK}, {baselineProducer, baselineOK}, {owner, ownerOK}} {
					if principal.ok && !roadmapAuthorityContains(closure, principal.value) {
						return fmt.Errorf("path %s closure omits principal %s", locator, principal.value)
					}
				}
				if role == "external" {
					if kind != "external" || scope != "exact" || access != "read" ||
						producer != locator || baselineProducer != locator || ownerOK ||
						baselineState != "capability_registry" ||
						digestRule != "capability-receipt-sha256" ||
						!roadmapAuthorityContains(binding.externalRequirements, locator) {
						return fmt.Errorf("external path %s has an invalid state", locator)
					}
					continue
				}
				if role == "external_effect" {
					if (taskID != "V1-135B" && taskID != "V1-144B") ||
						!strings.HasPrefix(locator, "publication-effect://") ||
						kind != "external" || scope != "exact" || access != "write" ||
						producer != taskID || baselineOK || !ownerOK || owner != taskID ||
						len(closure) != 1 || closure[0] != taskID ||
						baselineState != "must_be_absent_before_authenticated_external_commit" ||
						digestRule != "remote-receipt-sha256" {
						return fmt.Errorf("external effect %s has an invalid state", locator)
					}
					continue
				}
				expectedKind := "file"
				expectedDigest := "sha256-exact-bytes"
				if scope == "recursive" {
					expectedKind = "directory"
					expectedDigest = "canonical-tree-sha256"
				}
				if (scope != "exact" && scope != "recursive") || kind != expectedKind ||
					digestRule != expectedDigest {
					return fmt.Errorf("path %s kind/scope/digest state is invalid", locator)
				}
				switch role {
				case "existing_read", "existing_modify":
					expectedAccess := "read"
					if role == "existing_modify" {
						expectedAccess = "read_write"
					}
					if access != expectedAccess || ownerOK != (role == "existing_modify") ||
						(ownerOK && owner != taskID) {
						return fmt.Errorf("existing path %s access/owner state is invalid", locator)
					}
					switch baselineState {
					case "must_exist":
						expectedAuthority := "authority-baseline"
						if successor && strings.HasPrefix(taskID, "WK-EXE-") {
							expectedAuthority = "roadmap-static-authority"
						}
						if producer != expectedAuthority ||
							baselineProducer != expectedAuthority {
							return fmt.Errorf("existing path %s baseline authority is invalid", locator)
						}
					case "must_exist_from_predecessor":
						if !producerOK || producer != baselineProducer ||
							!roadmapAuthorityIsAncestor(producer, taskID, graphTasks) {
							return fmt.Errorf("imported path %s producer is invalid", locator)
						}
					case "must_exist_with_producer_closure":
						if baselineProducer != "authority-baseline" ||
							(producer != "authority-baseline" && producer != taskID &&
								!roadmapAuthorityIsAncestor(producer, taskID, graphTasks)) {
							return fmt.Errorf("closure-bound path %s producer is invalid", locator)
						}
					default:
						return fmt.Errorf("existing path %s baseline state is invalid", locator)
					}
				case "new":
					if producer != taskID || baselineOK || owner != taskID ||
						access != "write" || baselineState != "must_be_absent" {
						return fmt.Errorf("new path %s state is invalid", locator)
					}
				case "generated":
					bootstrapTask := successor && strings.HasPrefix(taskID, "WK-EXE-")
					if !producerOK || !baselineOK || !allowed[producer] ||
						!allowed[baselineProducer] {
						return fmt.Errorf("generated path %s producer is invalid", locator)
					}
					if access == "read" {
						if ownerOK || producer == taskID ||
							!roadmapAuthorityIsAncestor(producer, taskID, graphTasks) {
							return fmt.Errorf("generated read %s owner is invalid", locator)
						}
						generatedReads = append(generatedReads, struct {
							taskID, locator, producer, scope, digestRule string
						}{taskID, locator, producer, scope, digestRule})
					} else if access == "write" || access == "read_write" {
						if producer != taskID || owner != taskID {
							return fmt.Errorf("generated write %s owner is invalid", locator)
						}
					} else {
						return fmt.Errorf("generated path %s access is invalid", locator)
					}
					if baselineState == "producer_owned" {
						if bootstrapTask && access == "read" {
							if baselineProducer == taskID ||
								!roadmapAuthorityIsAncestor(baselineProducer, taskID, graphTasks) {
								return fmt.Errorf(
									"bootstrap generated path %s baseline owner is invalid", locator,
								)
							}
						} else if baselineProducer != producer {
							return fmt.Errorf("generated path %s baseline owner is invalid", locator)
						}
					} else if baselineState == "producer_tree_closure" {
						if baselineProducer == taskID ||
							!roadmapAuthorityIsAncestor(baselineProducer, taskID, graphTasks) {
							return fmt.Errorf("generated tree %s baseline is invalid", locator)
						}
					} else {
						return fmt.Errorf("generated path %s baseline state is invalid", locator)
					}
				default:
					return fmt.Errorf("path %s has unknown role %s", locator, role)
				}
				if access == "write" || access == "read_write" {
					writers[locator] = append(writers[locator], roadmapAuthorityWriter{
						taskID: taskID, role: role, scope: scope, digestRule: digestRule,
					})
				}
			}
		}
	}
	for locator, rows := range writers {
		for left := 0; left < len(rows); left++ {
			for right := left + 1; right < len(rows); right++ {
				a, b := rows[left], rows[right]
				if a.taskID == b.taskID {
					continue
				}
				if a.scope != b.scope || a.digestRule != b.digestRule {
					return fmt.Errorf("path %s writer scope/digest drifts", locator)
				}
				if successor && a.scope == "exact" &&
					(a.role == "new" || a.role == "generated" ||
						b.role == "new" || b.role == "generated") {
					return fmt.Errorf("path %s has multiple exact output owners", locator)
				}
			}
		}
	}
	for _, read := range generatedReads {
		if read.scope != "exact" {
			continue
		}
		rows := writers[read.locator]
		matches := 0
		for _, writer := range rows {
			if writer.taskID == read.producer && writer.scope == read.scope &&
				writer.digestRule == read.digestRule {
				matches++
			}
		}
		if matches != 1 {
			return fmt.Errorf("generated read %s has no unique producer", read.locator)
		}
	}
	for taskID := range ioTasks {
		if _, exists := graphTasks[taskID]; !exists {
			return fmt.Errorf("task I/O has unknown global task %s", taskID)
		}
	}
	return nil
}

func roadmapAuthorityIsAncestor(
	ancestor, taskID string, graphTasks map[string]roadmapAuthorityTaskBinding,
) bool {
	if ancestor == taskID {
		return false
	}
	pending := append([]string(nil), graphTasks[taskID].predecessors...)
	seen := make(map[string]bool)
	for len(pending) > 0 {
		current := pending[len(pending)-1]
		pending = pending[:len(pending)-1]
		if current == ancestor {
			return true
		}
		if seen[current] {
			continue
		}
		seen[current] = true
		if binding, exists := graphTasks[current]; exists {
			pending = append(pending, binding.predecessors...)
		}
	}
	return false
}

func roadmapAuthorityEvidenceClosure(
	evidence map[string]any,
	graphTasks map[string]roadmapAuthorityTaskBinding,
	ioTasks map[string]roadmapAuthorityIOBinding,
) error {
	seen := make(map[string]bool)
	if err := collectRoadmapAuthorityEvidence(
		evidence["contracts"], roadmapAuthorityEvidenceContractKeys,
		graphTasks, ioTasks, seen, false,
	); err != nil {
		return err
	}
	if evidence["product_task_count"] != nil {
		if err := collectRoadmapAuthorityEvidence(
			evidence["bootstrap_contracts"], roadmapAuthorityBootstrapEvidenceKeys,
			graphTasks, ioTasks, seen, true,
		); err != nil {
			return err
		}
	}
	if len(seen) != len(graphTasks) {
		return fmt.Errorf("evidence covers %d of %d graph tasks", len(seen), len(graphTasks))
	}
	return nil
}

func collectRoadmapAuthorityEvidence(
	raw any,
	expectedKeys []string,
	graphTasks map[string]roadmapAuthorityTaskBinding,
	ioTasks map[string]roadmapAuthorityIOBinding,
	seen map[string]bool,
	bootstrap bool,
) error {
	rows, ok := raw.([]any)
	if !ok {
		return fmt.Errorf("evidence contracts are not an array")
	}
	for index, rawRow := range rows {
		row, ok := rawRow.(map[string]any)
		if !ok {
			return fmt.Errorf("evidence row %d is not an object", index)
		}
		rowKeys := expectedKeys
		if _, hasNativePrefixChain := row["native_prefix_proof_chain"]; !hasNativePrefixChain {
			rowKeys = make([]string, 0, len(expectedKeys)-1)
			for _, key := range expectedKeys {
				if key != "native_prefix_proof_chain" {
					rowKeys = append(rowKeys, key)
				}
			}
		}
		if err := exactRoadmapAuthorityKeys(row, rowKeys, "evidence row"); err != nil {
			return err
		}
		taskID, err := roadmapAuthorityString(row, "task_id", "evidence row")
		if err != nil {
			return err
		}
		binding, exists := graphTasks[taskID]
		if !exists || seen[taskID] {
			return fmt.Errorf("evidence task %s is unknown or duplicated", taskID)
		}
		seen[taskID] = true
		id, err := roadmapAuthorityString(row, "id", "evidence row")
		if err != nil || id != binding.evidenceID {
			return fmt.Errorf("evidence ID mismatch for %s", taskID)
		}
		dispatchID, err := roadmapAuthorityString(row, "task_dispatch_id", taskID)
		if err != nil || dispatchID != taskID {
			return fmt.Errorf("evidence dispatch mismatch for %s", taskID)
		}
		ioBinding, exists := ioTasks[taskID]
		if !exists {
			return fmt.Errorf("evidence task %s has no task I/O", taskID)
		}
		outputs, err := roadmapAuthorityStringSlice(row["generated_outputs"], taskID)
		if err != nil || !reflect.DeepEqual(outputs, ioBinding.generatedOutputs) {
			return fmt.Errorf("evidence generated outputs mismatch for %s", taskID)
		}
		artifact, err := roadmapAuthorityString(row, "evidence_artifact", taskID)
		if err != nil || !roadmapAuthorityContains(outputs, artifact) {
			return fmt.Errorf("evidence artifact/output mismatch for %s", taskID)
		}
		if _, exists := ioBinding.writeRoles[artifact]; !exists {
			return fmt.Errorf("evidence artifact is not an owned write for %s", taskID)
		}
		negative, err := roadmapAuthorityStringSlice(row["negative_tests"], taskID)
		if err != nil || !reflect.DeepEqual(negative, ioBinding.negativeTests) {
			return fmt.Errorf("evidence negative tests mismatch for %s", taskID)
		}
		rollback, err := roadmapAuthorityString(row, "runtime_failure_rollback", taskID)
		if err != nil || rollback != ioBinding.rollback {
			return fmt.Errorf("evidence rollback mismatch for %s", taskID)
		}
		if bootstrap {
			continue
		}
		validator, ok := row["validator_dispatch"].(map[string]any)
		if !ok {
			return fmt.Errorf("evidence validator dispatch absent for %s", taskID)
		}
		if err := exactRoadmapAuthorityKeys(
			validator, roadmapAuthorityValidatorDispatchKeys, "validator dispatch",
		); err != nil {
			return err
		}
		validatorTask, err := roadmapAuthorityString(
			validator, "task_dispatch_id", "validator dispatch",
		)
		if err != nil || validatorTask != taskID {
			return fmt.Errorf("validator dispatch mismatch for %s", taskID)
		}
		if err := roadmapAuthorityProducerIndependence(row, taskID); err != nil {
			return err
		}
	}
	return nil
}

func roadmapAuthorityProducerIndependence(row map[string]any, taskID string) error {
	roles := []struct {
		name string
		keys []string
	}{
		{"producer", roadmapAuthorityProducerKeys},
		{"domain_validator", roadmapAuthorityDomainValidatorKeys},
		{"seal_verifier", roadmapAuthoritySealVerifierKeys},
	}
	seen := map[string]string{}
	for _, role := range roles {
		value, ok := row[role.name].(map[string]any)
		if !ok {
			return fmt.Errorf("%s %s is absent", taskID, role.name)
		}
		if err := exactRoadmapAuthorityKeys(value, role.keys, role.name); err != nil {
			return err
		}
		for _, field := range []string{
			"source_package", "binary_name", "process_identity", "ci_job_id",
		} {
			identity, err := roadmapAuthorityString(value, field, role.name)
			if err != nil {
				return err
			}
			key := field + "\x00" + identity
			if prior, exists := seen[key]; exists {
				return fmt.Errorf("%s roles %s/%s alias %s", taskID, prior, role.name, field)
			}
			seen[key] = role.name
		}
	}
	return nil
}

func roadmapAuthorityCountClosure(
	graph, taskIO, evidence map[string]any,
	graphTasks map[string]roadmapAuthorityTaskBinding,
) error {
	for label, object := range map[string]map[string]any{
		"task graph": graph, "task I/O": taskIO, "evidence": evidence,
	} {
		count, err := roadmapAuthorityInt(object, "task_count", label)
		if err != nil {
			return err
		}
		rows, ok := object[map[string]string{
			"task graph": "tasks", "task I/O": "tasks", "evidence": "contracts",
		}[label]].([]any)
		if !ok || count != len(rows) {
			return fmt.Errorf("%s task count is not derived", label)
		}
	}
	if graph["product_task_count"] == nil {
		if len(graphTasks) != len(graph["tasks"].([]any)) {
			return fmt.Errorf("legacy graph task closure mismatch")
		}
		return nil
	}
	for label, object := range map[string]map[string]any{
		"task graph": graph, "task I/O": taskIO, "evidence": evidence,
	} {
		product, err := roadmapAuthorityInt(object, "product_task_count", label)
		if err != nil {
			return err
		}
		bootstrap, err := roadmapAuthorityInt(object, "bootstrap_task_count", label)
		if err != nil {
			return err
		}
		unified, err := roadmapAuthorityInt(object, "unified_task_count", label)
		if label == "task graph" {
			unified, err = roadmapAuthorityInt(object, "unified_node_count", label)
		}
		if err != nil || product+bootstrap != unified || unified != len(graphTasks) {
			return fmt.Errorf("%s unified count closure mismatch", label)
		}
	}
	return nil
}

func exactRoadmapAuthorityKeys(
	object map[string]any, expected []string, label string,
) error {
	actual := make([]string, 0, len(object))
	for key := range object {
		actual = append(actual, key)
	}
	sort.Strings(actual)
	want := append([]string(nil), expected...)
	sort.Strings(want)
	if !reflect.DeepEqual(actual, want) {
		return fmt.Errorf("%s fields = %v, want %v", label, actual, want)
	}
	return nil
}

func requireRoadmapAuthorityString(
	object map[string]any, field, expected, label string,
) error {
	value, err := roadmapAuthorityString(object, field, label)
	if err != nil {
		return err
	}
	if value != expected {
		return fmt.Errorf("%s %s = %q, want %q", label, field, value, expected)
	}
	return nil
}

func roadmapAuthorityString(object map[string]any, field, label string) (string, error) {
	value, ok := object[field].(string)
	if !ok || value == "" {
		return "", fmt.Errorf("%s %s is not a nonempty string", label, field)
	}
	return value, nil
}

func roadmapAuthorityInt(object map[string]any, field, label string) (int, error) {
	value, ok := object[field].(json.Number)
	if !ok {
		return 0, fmt.Errorf("%s %s is not an integer", label, field)
	}
	parsed, err := strconv.Atoi(string(value))
	if err != nil || parsed < 0 {
		return 0, fmt.Errorf("%s %s is invalid", label, field)
	}
	return parsed, nil
}

func roadmapAuthorityStringSlice(raw any, label string) ([]string, error) {
	values, ok := raw.([]any)
	if !ok {
		return nil, fmt.Errorf("%s string list is not an array", label)
	}
	result := make([]string, len(values))
	seen := make(map[string]bool, len(values))
	for index, rawValue := range values {
		value, ok := rawValue.(string)
		if !ok || value == "" || seen[value] {
			return nil, fmt.Errorf("%s string list row %d is invalid", label, index)
		}
		seen[value] = true
		result[index] = value
	}
	return result, nil
}

func roadmapAuthorityContains(values []string, expected string) bool {
	for _, value := range values {
		if value == expected {
			return true
		}
	}
	return false
}

func roadmapAuthorityGraphTopKeys(value map[string]any) []string {
	if value["product_task_count"] != nil {
		return roadmapAuthoritySuccessorGraphTopKeys
	}
	return roadmapAuthorityLegacyGraphTopKeys
}

func roadmapAuthorityIOTopKeys(value map[string]any) []string {
	if value["product_task_count"] != nil {
		return roadmapAuthoritySuccessorIOTopKeys
	}
	return roadmapAuthorityLegacyIOTopKeys
}

func roadmapAuthorityEvidenceTopKeys(value map[string]any) []string {
	if value["product_task_count"] != nil {
		return roadmapAuthoritySuccessorEvidenceTopKeys
	}
	return roadmapAuthorityLegacyEvidenceTopKeys
}

var roadmapAuthorityLegacyGraphTopKeys = []string{
	"conditional_edges", "coverage_authority", "evidence_contract_authority",
	"external_action_allowlist", "external_capability_authority",
	"iteration_contract", "max_concurrent_task_worktrees", "scheduler_states",
	"schema", "selection_algorithm", "selection_order", "task_count",
	"task_io_authority", "tasks", "wait_rule",
}

var roadmapAuthoritySuccessorGraphTopKeys = []string{
	"bootstrap_boundary", "bootstrap_hard_edge_count", "bootstrap_task_count",
	"bootstrap_tasks", "boundary_hard_edge_count", "conditional_edge_count",
	"conditional_edges", "coverage_authority", "evidence_contract_authority",
	"external_action_allowlist", "external_capability_authority",
	"iteration_contract", "lane_order", "lane_order_sha256",
	"max_concurrent_task_worktrees",
	"product_hard_edge_count", "product_task_count", "publication_attempt_identity",
	"scheduler_states", "schema", "selection_algorithm", "selection_order",
	"task_count", "task_io_authority", "tasks", "unified_hard_edge_count",
	"unified_node_count", "wait_rule",
}

var roadmapAuthorityLegacyGraphTaskKeys = []string{
	"barrier", "decisions", "evidence_contract_id", "external_gate",
	"external_requirements", "hard_predecessors", "id", "io_contract_id",
	"lane", "lane_rank", "next_tasks", "phase", "required_outcomes", "title",
}

var roadmapAuthoritySuccessorGraphTaskKeys = []string{
	"authored_task_detail", "barrier", "bootstrap_requirements", "decisions",
	"evidence_contract_id",
	"execution_epoch", "external_gate", "external_requirements",
	"hard_predecessors", "id", "io_contract_id", "lane", "lane_rank",
	"next_tasks", "phase", "required_outcomes", "scope", "title",
	"unified_barrier", "unified_hard_predecessors",
}

var roadmapAuthorityBootstrapGraphTaskKeys = []string{
	"authored_task_detail", "barrier", "decisions", "evidence_contract_id",
	"execution_epoch",
	"external_gate", "external_requirements", "hard_predecessors", "id",
	"integration_acceptance_after", "io_contract_id", "lane", "lane_rank",
	"next_task_rule", "next_tasks", "parallel_sublanes_after", "phase",
	"proof_ownership", "required_outcomes", "resource_profile", "scope", "title",
	"unified_barrier", "unified_hard_predecessors",
}

var roadmapAuthorityLegacyIOTopKeys = []string{
	"environment_bindings", "execution_model", "graph_sha256", "lock_rule",
	"network_destination_sets", "path_roles", "path_rule", "resource_profiles",
	"rollback_profiles", "schema", "task_count", "tasks",
}

var roadmapAuthoritySuccessorIOTopKeys = []string{
	"bootstrap_task_count", "bootstrap_tasks", "environment_bindings",
	"execution_model", "fd_accounting_rule", "graph_sha256", "lock_rule",
	"network_destination_sets", "parallel_cohorts", "path_roles", "path_rule",
	"product_task_count", "resource_profiles", "rollback_profiles", "schema",
	"task_count", "tasks", "unified_task_count",
}

var roadmapAuthorityIOTaskKeys = []string{
	"command_output_edges", "commands", "cwd", "declared_output_locators",
	"evidence_requirements", "failure_policy", "generated_outputs", "id",
	"locks", "negative_tests", "network_destination_set", "paths",
	"proof_contract_ref", "resource_profile", "rollback_profile",
	"runtime_failure_rollback", "task_id",
}

var roadmapAuthorityBootstrapIOTaskKeys = append(
	append([]string(nil), roadmapAuthorityIOTaskKeys...),
	"next_task_rule", "proof_ownership", "scope",
)

var roadmapAuthorityPathKeys = []string{
	"access", "baseline_producer", "baseline_state", "digest_rule", "kind",
	"locator", "output_owner", "producer", "producer_closure", "role", "scope",
}

var roadmapAuthorityLegacyEvidenceTopKeys = []string{
	"contracts", "development_evidence_rule", "independence_rule", "schema",
	"task_count", "task_io_sha256",
}

var roadmapAuthoritySuccessorEvidenceTopKeys = []string{
	"bootstrap_contracts", "bootstrap_task_count", "contracts",
	"development_evidence_rule", "independence_rule", "product_task_count",
	"schema", "task_count", "task_io_sha256", "unified_task_count",
}

var roadmapAuthorityEvidenceContractKeys = []string{
	"claim_ids", "domain_validator", "envelope_schema", "evidence_artifact",
	"evidence_class", "failure_behavior", "generated_outputs", "id",
	"invalidation_axes", "native_prefix_proof_chain", "negative_tests",
	"path_closure_binding", "producer", "promotion_eligible",
	"proof_contract_ref", "raw_input_binding", "runtime_failure_rollback",
	"seal_verifier", "task_dispatch_id", "task_id", "task_specific_requirements",
	"validator_dispatch",
}

var roadmapAuthorityBootstrapEvidenceKeys = []string{
	"capture_producer_command_id", "claim_ids", "evidence_artifact",
	"evidence_class", "evidence_requirements", "failure_behavior",
	"generated_outputs", "id", "negative_tests", "proof_engine_command_ids",
	"proof_contract_ref", "proof_ownership", "raw_input_binding", "resource_profile",
	"runtime_failure_rollback", "scope", "seal_verifier_command_id",
	"task_dispatch_id", "task_id", "task_specific_requirements",
	"validator_dispatch",
}

var roadmapAuthorityValidatorDispatchKeys = []string{
	"artifact_contracts", "dispatch_id", "ordered_task_command_ids",
	"pass_predicate", "raw_command_result_schema", "source_digest_binding",
	"source_package", "task_dispatch_id", "validator_argv_command_id",
}

var roadmapAuthorityProducerKeys = []string{
	"binary_name", "ci_job_id", "command_id", "process_identity", "reads",
	"source_package", "writes",
}

var roadmapAuthorityDomainValidatorKeys = []string{
	"binary_name", "ci_job_id", "command_id", "process_identity",
	"producer_verdict_visible", "raw_input", "source_package", "writes",
}

var roadmapAuthoritySealVerifierKeys = []string{
	"binary_name", "candidate_execution", "ci_job_id", "command_id",
	"process_identity", "source_package", "writes",
}
