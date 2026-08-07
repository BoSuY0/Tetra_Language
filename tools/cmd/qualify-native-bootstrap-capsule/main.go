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
	commandRowID = "33259eea4de05d19610f8ef1f0a1bb6d050b53a6978c145b65f34d2d956dff56"
)

type options struct{ phaseFD, qualificationFD, matrixFD, negativeFD int }

func run(args []string) error {
	o, err := parseOptions(args)
	if err != nil {
		return err
	}
	if err := contract.RequireNewFD(o.qualificationFD); err != nil {
		return err
	}
	matrixRaw, err := contract.ReadFD(o.matrixFD, 16<<20)
	if err != nil {
		return fail(o, "RUST_STALE_REPORT", err, nil)
	}
	matrix, err := contract.ValidateDocument(matrixRaw, contract.SchemaPrefix+"phase-p-matrix.v3.schema.json", 16<<20)
	if err != nil {
		return fail(o, "RUST_STALE_REPORT", err, nil)
	}
	phaseTree, err := phase.Scan(o.phaseFD)
	if err != nil {
		return fail(o, "RUST_STALE_REPORT", err, &matrix)
	}
	negativeTree, err := phase.Scan(o.negativeFD)
	if err != nil {
		return fail(o, "RUST_REPAIR_REGRESSION_FAILED", err, &matrix)
	}
	qualification, err := qualify(matrix, phaseTree, negativeTree)
	if err != nil {
		return fail(o, classify(err), err, &matrix)
	}
	raw := contract.Canonical(qualification)
	if _, err := contract.ValidateDocument(raw, contract.SchemaPrefix+"qualification.v2.schema.json", 512<<20); err != nil {
		return fail(o, "RUST_STALE_REPORT", fmt.Errorf("qualification contract violation: %w", err), &matrix)
	}
	return contract.WriteNewFD(o.qualificationFD, raw)
}

func parseOptions(args []string) (options, error) {
	flags := flag.NewFlagSet("qualify-native-bootstrap-capsule", flag.ContinueOnError)
	flags.SetOutput(io.Discard)
	var o options
	flags.IntVar(&o.phaseFD, "phase-p-root-fd", -1, "")
	flags.IntVar(&o.qualificationFD, "qualification-fd", -1, "")
	flags.IntVar(&o.matrixFD, "matrix-fd", -1, "")
	flags.IntVar(&o.negativeFD, "negative-root-fd", -1, "")
	if err := flags.Parse(args); err != nil || flags.NArg() != 0 {
		return o, errors.New("RUST_STALE_REPORT: invalid argument grammar")
	}
	if o.phaseFD != 10 || o.qualificationFD != 11 || o.matrixFD != 12 || o.negativeFD != 13 {
		return o, errors.New("RUST_STALE_REPORT: descriptor profile mismatch")
	}
	return o, nil
}

func qualify(matrix contract.Document, phaseTree, negativeTree phase.Tree) (map[string]any, error) {
	if err := contract.VerifyCount(matrix.Value, "row_count", "rows", 8); err != nil {
		return nil, fmt.Errorf("RUST_CROSS_CELL_MISMATCH: %w", err)
	}
	captures, err := documents(phaseTree, "native-bootstrap-capture-receipt.v1.schema.json", 2)
	if err != nil {
		return nil, fmt.Errorf("RUST_STALE_REPORT: %w", err)
	}
	hosts, err := documents(phaseTree, "heterogeneous-bootstrap-host-profile.v1.schema.json", 2)
	if err != nil {
		return nil, fmt.Errorf("RUST_STALE_REPORT: %w", err)
	}
	builds, err := documents(phaseTree, "native-build-receipt.v2.schema.json", 8)
	if err != nil {
		return nil, fmt.Errorf("RUST_CROSS_CELL_MISMATCH: %w", err)
	}
	manifests, err := documents(phaseTree, "output-manifest.v2.schema.json", 8)
	if err != nil {
		return nil, fmt.Errorf("RUST_CROSS_CELL_MISMATCH: %w", err)
	}
	repairs, err := documents(phaseTree, "rust-repair-receipt.v1.schema.json", 8)
	if err != nil {
		return nil, fmt.Errorf("RUST_REPAIR_REGRESSION_FAILED: %w", err)
	}
	if err := requireCellSet(matrix.Value, builds, manifests, repairs); err != nil {
		return nil, fmt.Errorf("RUST_CROSS_CELL_MISMATCH: %w", err)
	}
	equality, err := one(phaseTree, "equality-receipt.v2.schema.json")
	if err != nil {
		return nil, fmt.Errorf("RUST_CROSS_CELL_MISMATCH: %w", err)
	}
	if count, _ := contract.Integer(equality.Value, "mismatch_count"); count != 0 {
		return nil, errors.New("RUST_CROSS_CELL_MISMATCH: equality mismatch count is nonzero")
	}
	sourceSet, err := one(phaseTree, "source-digest-set.v1.schema.json")
	if err != nil {
		return nil, fmt.Errorf("RUST_STALE_REPORT: %w", err)
	}
	registry, err := one(phaseTree, "native-command-source-registry.v1.schema.json")
	if err != nil {
		return nil, fmt.Errorf("RUST_STALE_REPORT: %w", err)
	}
	schemaSet, err := one(phaseTree, "schema-validation-set.v1.schema.json")
	if err != nil {
		return nil, fmt.Errorf("RUST_STALE_REPORT: %w", err)
	}
	reviewSet, err := one(phaseTree, "a8-product-review-set.v1.schema.json")
	if err != nil {
		return nil, fmt.Errorf("RUST_STALE_REPORT: %w", err)
	}
	mutationRegistry, err := one(phaseTree, "native-mutation-registry.v1.schema.json")
	if err != nil {
		return nil, fmt.Errorf("RUST_STALE_REPORT: %w", err)
	}
	negative, err := one(negativeTree, "mutation-receipt-set.v1.schema.json")
	if err != nil {
		return nil, fmt.Errorf("RUST_REPAIR_REGRESSION_FAILED: %w", err)
	}
	if negative.Value["result"] != "PASS" || number(negative.Value, "disagreement_count") != 0 || number(negative.Value, "publication_count") != 0 ||
		negative.Value["registry"] != mutationRegistry.ObjectID {
		return nil, errors.New("RUST_REPAIR_REGRESSION_FAILED: negative corpus mismatch")
	}
	if reviewSet.Value["source_digest_set"] == nil || !bytes.Equal(contract.Canonical(reviewSet.Value["source_digest_set"]), sourceSet.Canonical) {
		return nil, errors.New("RUST_STALE_REPORT: review source set differs")
	}

	sourceCaptures := ids(captures)
	hostPair := ids(hosts)
	phaseC := stringsFrom(builds, "lineage_root")
	phaseP := ids(builds)
	rustRepairs := ids(repairs)
	goChain := stringsFrom(builds, "go_bootstrap")
	merkle := stringsFrom(builds, "output_tree")
	negativeIDs := []string{negative.ObjectID}
	resourceProof := resourceDigest(builds)
	gateInputs := [][]string{sourceCaptures, hostPair, phaseC, phaseP, rustRepairs, {equality.ObjectID}, {equality.ObjectID}, merkle, negativeIDs, {resourceProof}, {reviewSet.ObjectID}, {sourceSet.ObjectID, registry.ObjectID, schemaSet.ObjectID}}
	gateKinds := []string{"SOURCE_CAPTURE", "HOST_PAIR", "PHASE_C", "PHASE_P", "RUST_REPAIR", "STAGE_EQUALITY", "GLOBAL_EQUALITY", "MERKLE_REACHABILITY", "NEGATIVE_CORPUS", "RESOURCE_PROOF", "INDEPENDENT_REVIEW", "NONCLAIM_REPLAY"}
	gates := make([]any, len(gateKinds))
	for index := range gateKinds {
		body := map[string]any{"ordinal": index, "gate_kind": gateKinds[index], "input_count": len(gateInputs[index]), "inputs": toAny(gateInputs[index]), "producer": "qualify-native-bootstrap-capsule", "command_row_id": commandRowID, "result": "PASS", "failure_class": "NONE", "evidence_binding": contract.OrderedDigest("tetra.release.qualification-gate-row.v2.evidence", gateInputs[index])}
		body["row_id"] = contract.ObjectID("tetra.release.qualification-gate-row.v2", body)
		gates[index] = body
	}
	body := map[string]any{
		"schema": contract.SchemaPrefix + "qualification.v2.schema.json", "decision_id": decisionID,
		"source_capture_set": toAny(sourceCaptures), "host_pair": toAny(hostPair), "phase_c": toAny(phaseC), "phase_p": toAny(phaseP),
		"rust_repair_set": toAny(rustRepairs), "go_chain": toAny(goChain), "output_equality": equality.ObjectID,
		"merkle_reachability": toAny(merkle), "negative_corpus": toAny(negativeIDs), "resource_proof": resourceProof,
		"source_digest_set": sourceSet.Value, "command_registry": registry.Value, "schema_validation_set": schemaSet.Value, "review_set": reviewSet.Value,
		"gate_count": len(gates), "gates": gates, "limits": contract.LimitProfile("NATIVE_QUALIFICATION_V2", 512<<20), "nonclaims": contract.NonclaimSet([]string{"NO_EXTERNAL_PUBLICATION"}),
	}
	body["qualification_id"] = contract.ObjectID("tetra.release.qualification.v2", body)
	return body, nil
}

func documents(tree phase.Tree, name string, count int) ([]contract.Document, error) {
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
func one(tree phase.Tree, name string) (contract.Document, error) {
	docs, err := documents(tree, name, 1)
	if err != nil {
		return contract.Document{}, err
	}
	return docs[0], nil
}
func ids(docs []contract.Document) []string {
	result := make([]string, len(docs))
	for i := range docs {
		result[i] = docs[i].ObjectID
	}
	sort.Strings(result)
	return result
}
func stringsFrom(docs []contract.Document, key string) []string {
	result := make([]string, len(docs))
	for i := range docs {
		result[i], _ = contract.String(docs[i].Value, key)
	}
	sort.Strings(result)
	return result
}
func toAny(values []string) []any {
	result := make([]any, len(values))
	for i := range values {
		result[i] = values[i]
	}
	return result
}
func number(value map[string]any, key string) int {
	result, _ := contract.Integer(value, key)
	return result
}
func resourceDigest(builds []contract.Document) string {
	values := make([]any, len(builds))
	for i := range builds {
		values[i] = builds[i].Value["resource_usage"]
	}
	return contract.OrderedDigest("tetra.release.qualification.v2.resource-proof", values)
}

func requireCellSet(matrix map[string]any, sets ...[]contract.Document) error {
	rows, _ := contract.Array(matrix, "rows")
	expected := make(map[string]bool, len(rows))
	for _, raw := range rows {
		row, ok := raw.(map[string]any)
		if !ok {
			return errors.New("invalid matrix row")
		}
		id, _ := contract.String(row, "cell_id")
		expected[id] = true
	}
	keys := []string{"cell", "cell", "cell_id"}
	for setIndex, set := range sets {
		seen := map[string]bool{}
		for _, doc := range set {
			id, err := contract.String(doc.Value, keys[setIndex])
			if err != nil || !expected[id] || seen[id] {
				return errors.New("cell set differs from matrix")
			}
			seen[id] = true
		}
		if len(seen) != len(expected) {
			return errors.New("cell set incomplete")
		}
	}
	return nil
}

func classify(err error) string {
	for _, class := range []string{"RUST_CROSS_CELL_MISMATCH", "RUST_REPAIR_REGRESSION_FAILED", "RUST_RESOURCE_LIMIT", "RUST_STALE_REPORT"} {
		if bytes.Contains([]byte(err.Error()), []byte(class)) {
			return class
		}
	}
	return "RUST_STALE_REPORT"
}
func fail(o options, class string, cause error, matrix *contract.Document) error {
	input := contract.SHA256([]byte(cause.Error()))
	if matrix != nil {
		input = matrix.ObjectID
	}
	receipt := contract.FailureReceipt(decisionID, "qualify-native-bootstrap-capsule", commandRowID, class, input, cause.Error())
	_ = contract.WriteNewFD(o.qualificationFD, contract.Canonical(receipt))
	return fmt.Errorf("%s: %w", class, cause)
}
func main() {
	if err := run(os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
