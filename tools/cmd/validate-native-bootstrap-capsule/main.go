package main

import (
	"bytes"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"

	contract "tetra_language/tools/internal/nativebootstrapcontract"
)

const (
	expectedDecision = "TD-010F-A8-PRODUCT-CAPSULE-V3"
	activeDecision   = "TD-010F-A8-PRODUCT-CAPSULE-V14"
	commandRowID     = "2a4ce90545764bfdf8b8ed5182006beb9805778a0d57d3883aa57677c1eb6909"
	inputLimit       = 512 << 20
)

type options struct {
	sourceLockFD, recipeFD, matrixFD, patchSetFD int
	capsuleFD, phaseRootFD, reportFD             int
	decisionID                                   string
	expectedCells                                int
}

type inputDocuments struct {
	sourceLock, recipe, matrix, patchSet, capsule contract.Document
	signature                                     map[string]any
}

func run(args []string) error {
	o, err := parseOptions(args)
	if err != nil {
		return err
	}
	if err := contract.RequireNewFD(o.reportFD); err != nil {
		return err
	}
	documents, err := readInputs(o)
	if err != nil {
		return fail(o, "NATIVE_SCHEMA_MISMATCH", err, nil)
	}
	checks, err := validateCapsule(o, documents)
	if err != nil {
		return fail(o, classify(err), err, &documents)
	}
	report := validationReport(documents, checks)
	reportRaw := contract.Canonical(report)
	if _, err := contract.ValidateDocument(reportRaw, contract.SchemaPrefix+"validation-report.v1.schema.json", 16<<20); err != nil {
		return fail(o, "NATIVE_SCHEMA_MISMATCH", fmt.Errorf("output report contract violation: %w", err), &documents)
	}
	return contract.WriteNewFD(o.reportFD, reportRaw)
}

func parseOptions(args []string) (options, error) {
	flags := flag.NewFlagSet("validate-native-bootstrap-capsule", flag.ContinueOnError)
	flags.SetOutput(io.Discard)
	var o options
	flags.IntVar(&o.sourceLockFD, "source-lock-fd", -1, "")
	flags.IntVar(&o.recipeFD, "recipe-fd", -1, "")
	flags.IntVar(&o.matrixFD, "matrix-fd", -1, "")
	flags.IntVar(&o.patchSetFD, "patch-set-fd", -1, "")
	flags.IntVar(&o.capsuleFD, "capsule-fd", -1, "")
	flags.IntVar(&o.phaseRootFD, "phase-p-root-fd", -1, "")
	flags.IntVar(&o.reportFD, "report-fd", -1, "")
	flags.StringVar(&o.decisionID, "expected-decision-id", "", "")
	flags.IntVar(&o.expectedCells, "expected-cell-count", -1, "")
	if err := flags.Parse(args); err != nil || flags.NArg() != 0 {
		return o, errors.New("NATIVE_SCHEMA_MISMATCH: invalid argument grammar")
	}
	if o.sourceLockFD != 3 || o.recipeFD != 4 || o.matrixFD != 5 || o.patchSetFD != 6 ||
		o.capsuleFD != 7 || o.phaseRootFD != 8 || o.reportFD != 9 ||
		o.decisionID != expectedDecision || o.expectedCells != 8 {
		return o, errors.New("NATIVE_SCHEMA_MISMATCH: descriptor profile mismatch")
	}
	return o, nil
}

func readInputs(o options) (inputDocuments, error) {
	specs := []struct {
		fd     int
		schema string
		max    int
	}{
		{o.sourceLockFD, contract.SchemaPrefix + "native-bootstrap-source-lock.v2.schema.json", inputLimit},
		{o.recipeFD, contract.SchemaPrefix + "native-bootstrap-recipe.v3.schema.json", 32 << 20},
		{o.matrixFD, contract.SchemaPrefix + "phase-p-matrix.v3.schema.json", 16 << 20},
		{o.patchSetFD, contract.SchemaPrefix + "native-patch-set.v1.schema.json", 16 << 20},
		{o.capsuleFD, contract.SchemaPrefix + "native-bootstrap-capsule.v2.schema.json", inputLimit},
	}
	docs := make([]contract.Document, len(specs))
	for index, spec := range specs {
		raw, err := contract.ReadFD(spec.fd, spec.max)
		if err != nil {
			return inputDocuments{}, err
		}
		docs[index], err = contract.ValidateDocument(raw, spec.schema, spec.max)
		if err != nil {
			return inputDocuments{}, err
		}
	}
	signature, err := contract.FindRustSignature(docs[0].Value)
	if err != nil {
		return inputDocuments{}, err
	}
	return inputDocuments{sourceLock: docs[0], recipe: docs[1], matrix: docs[2], patchSet: docs[3], capsule: docs[4], signature: signature}, nil
}

func validateCapsule(o options, docs inputDocuments) ([]map[string]any, error) {
	lock := docs.sourceLock.Value
	if version, err := contract.Integer(lock, "schema_version"); err != nil || version != 2 {
		return nil, errors.New("RUST_SOURCE_LOCK_SUBSTITUTION: source-lock version mismatch")
	}
	if decision, _ := contract.String(lock, "decision_id"); decision != activeDecision {
		return nil, errors.New("RUST_SOURCE_LOCK_SUBSTITUTION: source-lock decision mismatch")
	}
	if err := contract.VerifyCount(lock, "row_count", "rows", -1); err != nil {
		return nil, fmt.Errorf("RUST_SOURCE_LOCK_SUBSTITUTION: %w", err)
	}
	if err := contract.VerifyOrderedDigest(lock, "rows", "ordered_rows_sha256", "tetra.release.native-bootstrap-source-lock.v2.ordered-rows"); err != nil {
		return nil, fmt.Errorf("RUST_SOURCE_LOCK_SUBSTITUTION: %w", err)
	}
	if err := contract.VerifyCount(lock, "historical_row_count", "historical_rows", -1); err != nil {
		return nil, fmt.Errorf("RUST_SOURCE_LOCK_SUBSTITUTION: %w", err)
	}
	if err := contract.VerifyOrderedDigest(lock, "historical_rows", "historical_rows_sha256", "tetra.release.native-bootstrap-source-lock.v2.historical-rows"); err != nil {
		return nil, fmt.Errorf("RUST_SOURCE_LOCK_SUBSTITUTION: %w", err)
	}
	if decision, _ := contract.String(docs.recipe.Value, "decision_id"); decision != activeDecision {
		return nil, errors.New("NATIVE_BUILD_DAG_MISMATCH: recipe decision mismatch")
	}
	if err := contract.VerifyCount(docs.matrix.Value, "row_count", "rows", o.expectedCells); err != nil {
		return nil, fmt.Errorf("NATIVE_BUILD_DAG_MISMATCH: %w", err)
	}
	if err := contract.VerifyOrderedDigest(docs.matrix.Value, "rows", "ordered_rows_sha256", "tetra.release.phase-p-matrix.v3.ordered-rows"); err != nil {
		return nil, fmt.Errorf("NATIVE_BUILD_DAG_MISMATCH: %w", err)
	}
	if err := contract.VerifyCount(docs.patchSet.Value, "patch_count", "patches", 3); err != nil {
		return nil, fmt.Errorf("NATIVE_BUILD_DAG_MISMATCH: %w", err)
	}
	if err := contract.VerifyOrderedDigest(docs.patchSet.Value, "patches", "ordered_rows_sha256", "tetra.release.native-patch-set.v1.ordered-rows"); err != nil {
		return nil, fmt.Errorf("NATIVE_BUILD_DAG_MISMATCH: %w", err)
	}
	expectedRecipe, err := contract.DeriveRecipeV2(docs.recipe.Value, lock)
	if err != nil {
		return nil, fmt.Errorf("NATIVE_BUILD_DAG_MISMATCH: %w", err)
	}
	capsule := docs.capsule.Value
	if decision, _ := contract.String(capsule, "decision_id"); decision != expectedDecision {
		return nil, errors.New("NATIVE_BUILD_DAG_MISMATCH: capsule decision mismatch")
	}
	comparisons := []struct {
		key      string
		expected any
		left     contract.Document
		kind     string
	}{
		{"source_lock", lock, docs.sourceLock, "SOURCE_LOCK_EQUALITY"},
		{"recipe", expectedRecipe, docs.recipe, "RECIPE_DERIVATION_EQUALITY"},
		{"patch_set", docs.patchSet.Value, docs.patchSet, "PATCH_SET_EQUALITY"},
	}
	checks := make([]map[string]any, 0, 5)
	for _, comparison := range comparisons {
		actual, ok := capsule[comparison.key]
		if !ok || !bytes.Equal(contract.Canonical(actual), contract.Canonical(comparison.expected)) {
			return nil, fmt.Errorf("NATIVE_BUILD_DAG_MISMATCH: capsule %s mismatch", comparison.key)
		}
		checks = append(checks, validationCheck(len(checks), comparison.kind, comparison.left, docs.capsule, docs.signature, "IDENTICAL", "IDENTICAL"))
	}
	phaseP, err := contract.Array(capsule, "phase_p")
	if err != nil || len(phaseP) != o.expectedCells {
		return nil, errors.New("NATIVE_BUILD_DAG_MISMATCH: capsule phase-P cardinality mismatch")
	}
	if err := validatePhaseRoot(o.phaseRootFD, docs.matrix.Value); err != nil {
		return nil, fmt.Errorf("NATIVE_BUILD_DAG_MISMATCH: %w", err)
	}
	checks = append(checks,
		validationCheck(len(checks), "PHASE_P_CARDINALITY", docs.matrix, docs.capsule, docs.signature, "8", "8"),
		validationCheck(len(checks)+1, "PHASE_P_ROOT_CLOSURE", docs.matrix, docs.capsule, docs.signature, "COMPLETE", "COMPLETE"),
	)
	return checks, nil
}

func validatePhaseRoot(fd int, matrix map[string]any) error {
	root := os.NewFile(uintptr(fd), "phase-p-root")
	if root == nil {
		return errors.New("phase-P root descriptor is invalid")
	}
	info, err := root.Stat()
	if err != nil || !info.IsDir() {
		return errors.New("phase-P root is not a directory")
	}
	entries, err := root.ReadDir(-1)
	if err != nil {
		return err
	}
	names := make([]string, 0, len(entries))
	for _, entry := range entries {
		if !entry.IsDir() {
			if entry.Name() == "capsule.v2.json" && entry.Type().IsRegular() {
				continue
			}
			return errors.New("phase-P root contains an unexpected non-directory entry")
		}
		names = append(names, entry.Name())
	}
	sort.Strings(names)
	rows, _ := contract.Array(matrix, "rows")
	expected := make([]string, 0, len(rows))
	for _, raw := range rows {
		row, ok := raw.(map[string]any)
		if !ok {
			return errors.New("matrix row is not an object")
		}
		backing, _ := contract.String(row, "backing_root")
		alias := filepath.Base(filepath.Dir(backing))
		if alias == "." || alias == "/" || alias == "" {
			return errors.New("matrix backing root alias is invalid")
		}
		expected = append(expected, alias)
	}
	sort.Strings(expected)
	if !bytes.Equal(contract.Canonical(names), contract.Canonical(expected)) {
		return errors.New("phase-P directory set differs from matrix")
	}
	return nil
}

func validationCheck(ordinal int, kind string, left, right contract.Document, signature map[string]any, expected, actual string) map[string]any {
	body := map[string]any{
		"ordinal": ordinal, "check_kind": kind,
		"left_binding":  contract.ObjectBinding(left, "VALIDATION_INPUT", kind+"/left.json", signature),
		"right_binding": contract.ObjectBinding(right, "VALIDATION_INPUT", kind+"/right.json", signature),
		"expected":      expected, "actual": actual, "result": "PASS",
	}
	body["row_id"] = contract.ObjectID("tetra.release.validation-check-row.v1", body)
	return body
}

func validationReport(docs inputDocuments, checks []map[string]any) map[string]any {
	inputIDs := []any{docs.sourceLock.ObjectID, docs.recipe.ObjectID, docs.matrix.ObjectID, docs.patchSet.ObjectID, docs.capsule.ObjectID}
	body := map[string]any{
		"schema":    contract.SchemaPrefix + "validation-report.v1.schema.json",
		"validator": "validate-native-bootstrap-capsule", "validator_sha256": contract.ExecutableSHA256(),
		"subject": "NATIVE_BOOTSTRAP_CAPSULE", "subject_id": docs.capsule.ObjectID,
		"input_set_id": contract.OrderedDigest("tetra.release.validation-report.v1.input-ids", inputIDs),
		"check_count":  len(checks), "checks": checks, "mismatch_count": 0,
		"result": "PASS", "failure": nil,
		"limits":    contract.LimitProfile("NATIVE_CAPSULE_VALIDATION_V1", 16<<20),
		"nonclaims": contract.NonclaimSet([]string{"NO_EXTERNAL_PUBLICATION", "NO_PRODUCT_QUALIFICATION"}),
	}
	body["report_id"] = contract.ObjectID("tetra.release.validation-report.v1", body)
	return body
}

func classify(err error) string {
	for _, class := range []string{"RUST_SOURCE_LOCK_SUBSTITUTION", "NATIVE_BUILD_DAG_MISMATCH", "NATIVE_ID_PREIMAGE_MISMATCH"} {
		if bytes.Contains([]byte(err.Error()), []byte(class)) {
			return class
		}
	}
	return "NATIVE_SCHEMA_MISMATCH"
}

func fail(o options, class string, cause error, docs *inputDocuments) error {
	inputSet := contract.SHA256([]byte(cause.Error()))
	if docs != nil {
		inputSet = contract.OrderedDigest("tetra.release.validation-report.v1.input-ids", []any{
			docs.sourceLock.ObjectID, docs.recipe.ObjectID, docs.matrix.ObjectID, docs.patchSet.ObjectID, docs.capsule.ObjectID,
		})
	}
	receipt := contract.FailureReceipt(expectedDecision, "validate-native-bootstrap-capsule", commandRowID, class, inputSet, cause.Error())
	_ = contract.WriteNewFD(o.reportFD, contract.Canonical(receipt))
	return fmt.Errorf("%s: %w", class, cause)
}

func main() {
	if err := run(os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
