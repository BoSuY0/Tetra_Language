package main

import (
	"bytes"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"sort"

	contract "tetra_language/tools/internal/nativebootstrapcontract"
	phase "tetra_language/tools/internal/nativebootstrapphase"
)

const (
	decisionID   = "TD-010F-A8-PRODUCT-CAPSULE-V3"
	commandRowID = "b46e47dece4fb43264d8e2eece214c9df3696912c5db3a64cc530b237745ea4a"
)

type options struct{ phaseFD, acquireFD, qualificationFD, sourceLockFD int }
type graphNode struct{ ID, Kind, Binding string }
type graphEdge struct{ From, To, Kind, Binding string }

func run(args []string) error {
	o, err := parseOptions(args)
	if err != nil {
		return err
	}
	if err := contract.RequireNewFD(o.acquireFD); err != nil {
		return err
	}
	qualification, err := readDocument(o.qualificationFD, "qualification.v2.schema.json", 512<<20)
	if err != nil {
		return fail(o, "TOOLCHAIN_LOCK_V3_MISMATCH", err, nil, nil)
	}
	sourceLock, err := readDocument(o.sourceLockFD, "native-bootstrap-source-lock.v2.schema.json", 512<<20)
	if err != nil {
		return fail(o, "TOOLCHAIN_LOCK_V3_MISMATCH", err, &qualification, nil)
	}
	tree, err := phase.Scan(o.phaseFD)
	if err != nil {
		return fail(o, "NATIVE_BUILD_DAG_MISMATCH", err, &qualification, &sourceLock)
	}
	acquire, err := reconstruct(qualification, sourceLock, tree)
	if err != nil {
		return fail(o, classify(err), err, &qualification, &sourceLock)
	}
	raw := contract.Canonical(acquire)
	if _, err := contract.ValidateDocument(raw, contract.SchemaPrefix+"native-bootstrap-acquire.v1.schema.json", 512<<20); err != nil {
		return fail(o, "NATIVE_BUILD_DAG_MISMATCH", fmt.Errorf("acquire contract violation: %w", err), &qualification, &sourceLock)
	}
	return contract.WriteNewFD(o.acquireFD, raw)
}

func parseOptions(args []string) (options, error) {
	flags := flag.NewFlagSet("verify-native-bootstrap-acquire", flag.ContinueOnError)
	flags.SetOutput(io.Discard)
	var o options
	flags.IntVar(&o.phaseFD, "phase-p-root-fd", -1, "")
	flags.IntVar(&o.acquireFD, "acquire-fd", -1, "")
	flags.IntVar(&o.qualificationFD, "qualification-fd", -1, "")
	flags.IntVar(&o.sourceLockFD, "source-lock-fd", -1, "")
	if err := flags.Parse(args); err != nil || flags.NArg() != 0 {
		return o, errors.New("TOOLCHAIN_LOCK_V3_MISMATCH: invalid argument grammar")
	}
	if o.phaseFD != 10 || o.acquireFD != 11 || o.qualificationFD != 12 || o.sourceLockFD != 13 {
		return o, errors.New("TOOLCHAIN_LOCK_V3_MISMATCH: descriptor profile mismatch")
	}
	return o, nil
}

func readDocument(fd int, name string, limit int) (contract.Document, error) {
	raw, err := contract.ReadFD(fd, limit)
	if err != nil {
		return contract.Document{}, err
	}
	return contract.ValidateDocument(raw, contract.SchemaPrefix+name, limit)
}

func reconstruct(qualification, sourceLock contract.Document, tree phase.Tree) (map[string]any, error) {
	matrix, err := treeOne(tree, "phase-p-matrix.v3.schema.json")
	if err != nil {
		return nil, fmt.Errorf("NATIVE_BUILD_DAG_MISMATCH: %w", err)
	}
	builds, err := treeDocuments(tree, "native-build-receipt.v2.schema.json", 8)
	if err != nil {
		return nil, fmt.Errorf("RUST_CROSS_CELL_MISMATCH: %w", err)
	}
	manifests, err := treeDocuments(tree, "output-manifest.v2.schema.json", 8)
	if err != nil {
		return nil, fmt.Errorf("RUST_CROSS_CELL_MISMATCH: %w", err)
	}
	if err := contract.VerifyCount(matrix.Value, "row_count", "rows", 8); err != nil {
		return nil, fmt.Errorf("NATIVE_BUILD_DAG_MISMATCH: %w", err)
	}
	if !bytes.Equal(contract.Canonical(qualification.Value["source_digest_set"]), contract.Canonical(singleValue(tree, "source-digest-set.v1.schema.json"))) || !bytes.Equal(contract.Canonical(qualification.Value["command_registry"]), contract.Canonical(singleValue(tree, "native-command-source-registry.v1.schema.json"))) {
		return nil, errors.New("TOOLCHAIN_LOCK_V3_MISMATCH: qualification closure differs")
	}
	rows, _ := contract.Array(matrix.Value, "rows")
	buildByCell := make(map[string]contract.Document, 8)
	manifestByCell := make(map[string]contract.Document, 8)
	for _, build := range builds {
		id, _ := contract.String(build.Value, "cell")
		if _, exists := buildByCell[id]; exists {
			return nil, errors.New("RUST_CROSS_CELL_MISMATCH: duplicate build cell")
		}
		if !bytes.Equal(contract.Canonical(build.Value["matrix"]), matrix.Canonical) || !bytes.Equal(contract.Canonical(build.Value["source_lock"]), sourceLock.Canonical) {
			return nil, errors.New("TOOLCHAIN_LOCK_V3_MISMATCH: build authority differs")
		}
		buildByCell[id] = build
	}
	for _, manifest := range manifests {
		id, _ := contract.String(manifest.Value, "cell")
		if _, exists := manifestByCell[id]; exists {
			return nil, errors.New("RUST_CROSS_CELL_MISMATCH: duplicate manifest cell")
		}
		manifestByCell[id] = manifest
	}

	seedBindings := []string{"SEED_A_DEBIAN_SIGNED_CLOSURE", "SEED_B_LIVE_BOOTSTRAP_TO_GCC_10_5_0"}
	seedIDs := []string{contract.OrderedDigest("tetra.release.native-bootstrap-acquire.v1.seed", seedBindings[0]), contract.OrderedDigest("tetra.release.native-bootstrap-acquire.v1.seed", seedBindings[1])}
	nodes := map[string]graphNode{seedIDs[0]: {seedIDs[0], "SEED", seedBindings[0]}, seedIDs[1]: {seedIDs[1], "SEED", seedBindings[1]}}
	edges := make([]graphEdge, 0, 1024)
	phaseC := make([]string, 0, 8)
	phaseP := make([]string, 0, 8)
	for _, raw := range rows {
		row, ok := raw.(map[string]any)
		if !ok {
			return nil, errors.New("NATIVE_BUILD_DAG_MISMATCH: invalid matrix row")
		}
		cellID, _ := contract.String(row, "cell_id")
		lineage, _ := contract.String(row, "lineage")
		build, ok := buildByCell[cellID]
		if !ok || manifestByCell[cellID].ObjectID == "" {
			return nil, errors.New("RUST_CROSS_CELL_MISMATCH: matrix cell evidence absent")
		}
		lineageRoot, _ := contract.String(build.Value, "lineage_root")
		outputRoot, _ := contract.String(build.Value, "output_tree")
		phaseC = append(phaseC, lineageRoot)
		phaseP = append(phaseP, outputRoot)
		phaseCID := contract.OrderedDigest("tetra.release.native-bootstrap-acquire.v1.phase-c", []any{cellID, lineageRoot})
		phasePID := contract.OrderedDigest("tetra.release.native-bootstrap-acquire.v1.phase-p", []any{cellID, outputRoot})
		nodes[phaseCID] = graphNode{phaseCID, "PHASE_C_ROOT", lineageRoot}
		nodes[phasePID] = graphNode{phasePID, "PHASE_P_ROOT", outputRoot}
		seedIndex := 0
		if lineage == "B" {
			seedIndex = 1
		}
		edges = append(edges, graphEdge{seedIDs[seedIndex], phaseCID, "CONVERGES_TO", lineageRoot})
		commandNodes, _ := contract.Array(build.Value, "command_nodes")
		commandEdges, _ := contract.Array(build.Value, "edges")
		incoming := map[string]int{}
		outgoing := map[string]int{}
		for _, value := range commandNodes {
			node, ok := value.(map[string]any)
			if !ok {
				return nil, errors.New("NATIVE_BUILD_DAG_MISMATCH: invalid command node")
			}
			id, _ := contract.String(node, "node_id")
			kind, _ := contract.String(node, "kind")
			binding, _ := contract.String(node, "binding")
			if previous, exists := nodes[id]; exists && previous != (graphNode{id, kind, binding}) {
				return nil, errors.New("NATIVE_BUILD_DAG_MISMATCH: node identity collision")
			}
			nodes[id] = graphNode{id, kind, binding}
		}
		for _, value := range commandEdges {
			edge, ok := value.(map[string]any)
			if !ok {
				return nil, errors.New("NATIVE_BUILD_DAG_MISMATCH: invalid command edge")
			}
			from, _ := contract.String(edge, "from_node_id")
			to, _ := contract.String(edge, "to_node_id")
			kind, _ := contract.String(edge, "edge_kind")
			binding, _ := contract.String(edge, "artifact_binding")
			if _, ok := nodes[from]; !ok {
				return nil, errors.New("NATIVE_BUILD_DAG_MISMATCH: edge source absent")
			}
			if _, ok := nodes[to]; !ok {
				return nil, errors.New("NATIVE_BUILD_DAG_MISMATCH: edge target absent")
			}
			edges = append(edges, graphEdge{from, to, kind, binding})
			incoming[to]++
			outgoing[from]++
		}
		if len(commandNodes) == 0 {
			edges = append(edges, graphEdge{phaseCID, phasePID, "CONVERGES_TO", outputRoot})
		} else {
			for _, value := range commandNodes {
				node := value.(map[string]any)
				id, _ := contract.String(node, "node_id")
				binding, _ := contract.String(node, "binding")
				if incoming[id] == 0 {
					edges = append(edges, graphEdge{phaseCID, id, "SELECTS", binding})
				}
				if outgoing[id] == 0 {
					edges = append(edges, graphEdge{id, phasePID, "CONVERGES_TO", outputRoot})
				}
			}
		}
	}
	order, predecessors, err := topological(nodes, edges)
	if err != nil {
		return nil, fmt.Errorf("NATIVE_BUILD_DAG_MISMATCH: %w", err)
	}
	ordinal := make(map[string]int, len(order))
	acquireNodes := make([]any, len(order))
	for index, id := range order {
		ordinal[id] = index
		predecessor := index
		if values := predecessors[id]; len(values) != 0 {
			predecessor = ordinal[values[0]]
		}
		node := nodes[id]
		body := map[string]any{"ordinal": index, "node_kind": node.Kind, "node_id": node.ID, "artifact_binding": node.Binding, "first_predecessor_ordinal": predecessor}
		body["row_id"] = contract.ObjectID("tetra.release.acquire-node-row.v1", body)
		acquireNodes[index] = body
	}
	sort.Slice(edges, func(i, j int) bool {
		if ordinal[edges[i].From] != ordinal[edges[j].From] {
			return ordinal[edges[i].From] < ordinal[edges[j].From]
		}
		if ordinal[edges[i].To] != ordinal[edges[j].To] {
			return ordinal[edges[i].To] < ordinal[edges[j].To]
		}
		return edges[i].Kind < edges[j].Kind
	})
	acquireEdges := make([]any, len(edges))
	for index, edge := range edges {
		body := map[string]any{"ordinal": index, "from_ordinal": ordinal[edge.From], "to_ordinal": ordinal[edge.To], "edge_kind": edge.Kind, "artifact_binding": edge.Binding}
		body["row_id"] = contract.ObjectID("tetra.release.acquire-edge-row.v1", body)
		acquireEdges[index] = body
	}
	seedRows := make([]any, 2)
	for index := range seedIDs {
		body := map[string]any{"ordinal": index, "seed_kind": []string{"LINEAGE_A", "LINEAGE_B"}[index], "source_binding": seedBindings[index], "root_node_id": seedIDs[index]}
		body["row_id"] = contract.ObjectID("tetra.release.acquire-seed-row.v1", body)
		seedRows[index] = body
	}
	lanes, err := exactLanes(manifestByCell, rows)
	if err != nil {
		return nil, fmt.Errorf("RUST_CROSS_CELL_MISMATCH: %w", err)
	}
	body := map[string]any{"schema": contract.SchemaPrefix + "native-bootstrap-acquire.v1.schema.json", "decision_id": decisionID, "qualification": qualification.Value, "source_lock": sourceLock.Value, "matrix": matrix.Value, "seed_count": 2, "seeds": seedRows, "phase_c_root_count": 8, "phase_c_roots": toAny(phaseC), "phase_p_root_count": 8, "phase_p_roots": toAny(phaseP), "reachable_node_count": len(acquireNodes), "reachable_nodes": acquireNodes, "reachable_edge_count": len(acquireEdges), "reachable_edges": acquireEdges, "lane_count": 5, "lanes": toAny(lanes), "source_digest_set": qualification.Value["source_digest_set"], "command_registry": qualification.Value["command_registry"], "result": "PASS", "failure": nil, "limits": contract.LimitProfile("NATIVE_ACQUIRE_V1", 512<<20), "nonclaims": contract.NonclaimSet([]string{"NO_EXTERNAL_PUBLICATION"})}
	body["acquire_id"] = contract.ObjectID("tetra.release.native-bootstrap-acquire.v1", body)
	return body, nil
}

func topological(nodes map[string]graphNode, edges []graphEdge) ([]string, map[string][]string, error) {
	incoming := map[string]int{}
	successors := map[string][]string{}
	predecessors := map[string][]string{}
	for id := range nodes {
		incoming[id] = 0
	}
	for _, edge := range edges {
		incoming[edge.To]++
		successors[edge.From] = append(successors[edge.From], edge.To)
		predecessors[edge.To] = append(predecessors[edge.To], edge.From)
	}
	for id := range successors {
		sort.Strings(successors[id])
	}
	for id := range predecessors {
		sort.Strings(predecessors[id])
	}
	ready := []string{}
	for id, count := range incoming {
		if count == 0 {
			ready = append(ready, id)
		}
	}
	sort.Strings(ready)
	order := []string{}
	for len(ready) > 0 {
		id := ready[0]
		ready = ready[1:]
		order = append(order, id)
		for _, target := range successors[id] {
			incoming[target]--
			if incoming[target] == 0 {
				ready = append(ready, target)
				sort.Strings(ready)
			}
		}
	}
	if len(order) != len(nodes) {
		return nil, nil, errors.New("reachable graph contains a cycle")
	}
	return order, predecessors, nil
}
func exactLanes(manifests map[string]contract.Document, rows []any) ([]string, error) {
	var expected []string
	for _, raw := range rows {
		row := raw.(map[string]any)
		cell, _ := contract.String(row, "cell_id")
		manifest := manifests[cell]
		if err := contract.VerifyCount(manifest.Value, "lane_count", "lane_rows", 5); err != nil {
			return nil, err
		}
		laneRows, _ := contract.Array(manifest.Value, "lane_rows")
		current := make([]string, len(laneRows))
		for index, value := range laneRows {
			lane := value.(map[string]any)
			current[index], _ = contract.String(lane, "tree_id")
		}
		if expected == nil {
			expected = current
		} else if !bytes.Equal(contract.Canonical(expected), contract.Canonical(current)) {
			return nil, errors.New("lane roots differ across cells")
		}
	}
	return expected, nil
}
func treeDocuments(tree phase.Tree, name string, count int) ([]contract.Document, error) {
	entries, err := tree.Exactly(contract.SchemaPrefix+name, count)
	if err != nil {
		return nil, err
	}
	result := make([]contract.Document, len(entries))
	for i := range entries {
		result[i] = entries[i].Document
	}
	return result, nil
}
func treeOne(tree phase.Tree, name string) (contract.Document, error) {
	values, err := treeDocuments(tree, name, 1)
	if err != nil {
		return contract.Document{}, err
	}
	return values[0], nil
}
func singleValue(tree phase.Tree, name string) map[string]any {
	document, _ := treeOne(tree, name)
	return document.Value
}
func toAny(values []string) []any {
	result := make([]any, len(values))
	for i := range values {
		result[i] = values[i]
	}
	return result
}
func classify(err error) string {
	for _, class := range []string{"NATIVE_BUILD_DAG_MISMATCH", "RUST_CROSS_CELL_MISMATCH", "TOOLCHAIN_LOCK_V3_MISMATCH"} {
		if bytes.Contains([]byte(err.Error()), []byte(class)) {
			return class
		}
	}
	return "NATIVE_BUILD_DAG_MISMATCH"
}
func fail(o options, class string, cause error, qualification, sourceLock *contract.Document) error {
	ids := []any{contract.SHA256([]byte(cause.Error()))}
	if qualification != nil {
		ids = append(ids, qualification.ObjectID)
	}
	if sourceLock != nil {
		ids = append(ids, sourceLock.ObjectID)
	}
	receipt := contract.FailureReceipt(decisionID, "verify-native-bootstrap-acquire", commandRowID, class, contract.OrderedDigest("tetra.release.native-bootstrap-acquire.v1.input-ids", ids), cause.Error())
	_ = contract.WriteNewFD(o.acquireFD, contract.Canonical(receipt))
	return fmt.Errorf("%s: %w", class, cause)
}
func main() {
	if err := run(os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
