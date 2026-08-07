package main

import (
	"bytes"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"

	contract "tetra_language/tools/internal/nativebootstrapcontract"
)

const (
	productDecision = "TD-010F-A8-PRODUCT-CAPSULE-V3"
	productGate     = "A8-PRODUCT"
	commandRowID    = "aca0124d57879765c5b08ce98210a5fc33e4d1415e3168352371f1d12bfdb477"
	maxInput        = 512 << 20
)

type options struct {
	candidateFD, qualificationFD, architectureFD, productionFD int
	sourceSetFD, reportFD                                      int
	gateKind, decisionID                                       string
}

type productInputs struct {
	candidate, qualification, architecture, production, sourceSet contract.Document
	signature                                                     map[string]any
}

func run(args []string) error {
	o, err := parseOptions(args)
	if err != nil {
		return err
	}
	if err := contract.RequireNewFD(o.reportFD); err != nil {
		return err
	}
	inputs, err := readInputs(o)
	if err != nil {
		return fail(o, "A8_PRODUCT_BINDING_STALE", err, nil)
	}
	checks, err := validateProduct(inputs)
	if err != nil {
		return fail(o, classify(err), err, &inputs)
	}
	report := buildReport(inputs, checks)
	reportRaw := contract.Canonical(report)
	if _, err := contract.ValidateDocument(reportRaw, contract.SchemaPrefix+"validation-report.v1.schema.json", 16<<20); err != nil {
		return fail(o, "A8_PRODUCT_BINDING_STALE", fmt.Errorf("output report contract violation: %w", err), &inputs)
	}
	return contract.WriteNewFD(o.reportFD, reportRaw)
}

func parseOptions(args []string) (options, error) {
	flags := flag.NewFlagSet("validate-a8-product-binding", flag.ContinueOnError)
	flags.SetOutput(io.Discard)
	var o options
	flags.IntVar(&o.candidateFD, "candidate-binding-fd", -1, "")
	flags.IntVar(&o.qualificationFD, "qualification-fd", -1, "")
	flags.IntVar(&o.architectureFD, "architecture-review-set-fd", -1, "")
	flags.IntVar(&o.productionFD, "production-review-set-fd", -1, "")
	flags.IntVar(&o.sourceSetFD, "source-digest-set-fd", -1, "")
	flags.IntVar(&o.reportFD, "report-fd", -1, "")
	flags.StringVar(&o.gateKind, "expected-gate-kind", "", "")
	flags.StringVar(&o.decisionID, "expected-decision-id", "", "")
	if err := flags.Parse(args); err != nil || flags.NArg() != 0 {
		return o, errors.New("A8_PRODUCT_BINDING_KIND_MISMATCH: invalid argument grammar")
	}
	if o.candidateFD != 3 || o.qualificationFD != 4 || o.architectureFD != 5 || o.productionFD != 6 ||
		o.sourceSetFD != 7 || o.reportFD != 8 || o.gateKind != productGate || o.decisionID != productDecision {
		return o, errors.New("A8_PRODUCT_BINDING_KIND_MISMATCH: descriptor profile mismatch")
	}
	return o, nil
}

func readInputs(o options) (productInputs, error) {
	specs := []struct {
		fd, max int
		schema  string
	}{
		{o.candidateFD, maxInput, contract.SchemaPrefix + "accepted-a8-product-binding.v3.schema.json"},
		{o.qualificationFD, maxInput, contract.SchemaPrefix + "qualification.v2.schema.json"},
		{o.architectureFD, 64 << 20, contract.SchemaPrefix + "a8-product-review-set.v1.schema.json"},
		{o.productionFD, 64 << 20, contract.SchemaPrefix + "a8-product-review-set.v1.schema.json"},
		{o.sourceSetFD, 64 << 20, contract.SchemaPrefix + "source-digest-set.v1.schema.json"},
	}
	documents := make([]contract.Document, len(specs))
	for index, spec := range specs {
		raw, err := contract.ReadFD(spec.fd, spec.max)
		if err != nil {
			return productInputs{}, err
		}
		documents[index], err = contract.ValidateDocument(raw, spec.schema, spec.max)
		if err != nil {
			return productInputs{}, err
		}
	}
	signature, err := contract.FindRustSignature(documents[4].Value)
	if err != nil {
		return productInputs{}, err
	}
	return productInputs{candidate: documents[0], qualification: documents[1], architecture: documents[2], production: documents[3], sourceSet: documents[4], signature: signature}, nil
}

func validateProduct(inputs productInputs) ([]map[string]any, error) {
	candidate := inputs.candidate.Value
	if gate, _ := contract.String(candidate, "gate_kind"); gate != productGate {
		return nil, errors.New("A8_PRODUCT_BINDING_KIND_MISMATCH: candidate gate arm differs")
	}
	if !bytes.Equal(contract.Canonical(candidate["source_digest_set"]), inputs.sourceSet.Canonical) {
		return nil, errors.New("A8_PRODUCT_BINDING_STALE: source digest set differs")
	}
	bindings := []struct {
		key      string
		document contract.Document
		kind     string
		path     string
	}{
		{"qualification", inputs.qualification, "QUALIFICATION", "reports/v1_0/provenance/native-toolchain-v14/qualification.v2.json"},
		{"architecture_review_set", inputs.architecture, "ARCHITECTURE_REVIEW_SET", "reports/v1_0/provenance/native-toolchain-v14/architecture-review-set.v1.json"},
		{"production_review_set", inputs.production, "PRODUCTION_REVIEW_SET", "reports/v1_0/provenance/native-toolchain-v14/production-review-set.v1.json"},
	}
	checks := make([]map[string]any, 0, 8)
	for _, binding := range bindings {
		expected := contract.ObjectBinding(binding.document, binding.kind, binding.path, inputs.signature)
		if !bytes.Equal(contract.Canonical(candidate[binding.key]), contract.Canonical(expected)) {
			return nil, fmt.Errorf("A8_PRODUCT_BINDING_STALE: %s binding differs", binding.key)
		}
		checks = append(checks, check(len(checks), "CANDIDATE_"+binding.kind, inputs.candidate, binding.document, inputs.signature, "BOUND", "BOUND"))
	}
	for _, review := range []struct {
		document contract.Document
		kind     string
		idKey    string
	}{
		{inputs.architecture, "ARCHITECTURE", "architecture_review_set_id"},
		{inputs.production, "PRODUCTION", "production_review_set_id"},
	} {
		if kind, _ := contract.String(review.document.Value, "review_kind"); kind != review.kind {
			return nil, errors.New("A8_PRODUCT_REVIEW_INCOMPLETE: review kind mismatch")
		}
		if err := contract.VerifyCount(review.document.Value, "reviewer_count", "reviews", 2); err != nil {
			return nil, fmt.Errorf("A8_PRODUCT_REVIEW_INCOMPLETE: %w", err)
		}
		reviews, _ := contract.Array(review.document.Value, "reviews")
		for _, raw := range reviews {
			row, ok := raw.(map[string]any)
			if !ok || row["verdict"] != "ACCEPT" {
				return nil, errors.New("A8_PRODUCT_REVIEW_INCOMPLETE: non-ACCEPT review")
			}
		}
		if !bytes.Equal(contract.Canonical(review.document.Value["source_digest_set"]), inputs.sourceSet.Canonical) {
			return nil, errors.New("A8_PRODUCT_BINDING_STALE: review source set differs")
		}
		if candidate[review.idKey] != review.document.ObjectID {
			return nil, errors.New("A8_PRODUCT_BINDING_STALE: review set ID differs")
		}
		disjointness, err := contract.Object(review.document.Value, "author_disjointness")
		if err != nil || disjointness["result"] != "PASS" {
			return nil, errors.New("A8_PRODUCT_REVIEW_INCOMPLETE: author disjointness failed")
		}
		checks = append(checks, check(len(checks), review.kind+"_REVIEWS", inputs.candidate, review.document, inputs.signature, "2_ACCEPT", "2_ACCEPT"))
	}
	if inputs.architecture.Value["review_subject_id"] != candidate["architecture_review_subject_id"] ||
		inputs.production.Value["review_subject_id"] != candidate["production_review_subject_id"] {
		return nil, errors.New("A8_PRODUCT_BINDING_STALE: review subject ID differs")
	}
	checks = append(checks, check(len(checks), "SOURCE_DIGEST_SET", inputs.candidate, inputs.sourceSet, inputs.signature, "IDENTICAL", "IDENTICAL"))
	return checks, nil
}

func check(ordinal int, kind string, left, right contract.Document, signature map[string]any, expected, actual string) map[string]any {
	body := map[string]any{
		"ordinal": ordinal, "check_kind": kind,
		"left_binding":  contract.ObjectBinding(left, "VALIDATION_INPUT", kind+"/left.json", signature),
		"right_binding": contract.ObjectBinding(right, "VALIDATION_INPUT", kind+"/right.json", signature),
		"expected":      expected, "actual": actual, "result": "PASS",
	}
	body["row_id"] = contract.ObjectID("tetra.release.validation-check-row.v1", body)
	return body
}

func buildReport(inputs productInputs, checks []map[string]any) map[string]any {
	ids := []any{inputs.candidate.ObjectID, inputs.qualification.ObjectID, inputs.architecture.ObjectID, inputs.production.ObjectID, inputs.sourceSet.ObjectID}
	body := map[string]any{
		"schema":    contract.SchemaPrefix + "validation-report.v1.schema.json",
		"validator": "validate-a8-product-binding", "validator_sha256": contract.ExecutableSHA256(),
		"subject": "ACCEPTED_A8_PRODUCT_BINDING", "subject_id": inputs.candidate.ObjectID,
		"input_set_id": contract.OrderedDigest("tetra.release.validation-report.v1.input-ids", ids),
		"check_count":  len(checks), "checks": checks, "mismatch_count": 0,
		"result": "PASS", "failure": nil,
		"limits":    contract.LimitProfile("A8_PRODUCT_VALIDATION_V1", 16<<20),
		"nonclaims": contract.NonclaimSet([]string{"NO_EXTERNAL_PUBLICATION"}),
	}
	body["report_id"] = contract.ObjectID("tetra.release.validation-report.v1", body)
	return body
}

func classify(err error) string {
	for _, class := range []string{"A8_PRODUCT_BINDING_KIND_MISMATCH", "A8_PRODUCT_REVIEW_INCOMPLETE", "A8_PRODUCT_BINDING_STALE"} {
		if bytes.Contains([]byte(err.Error()), []byte(class)) {
			return class
		}
	}
	return "A8_PRODUCT_BINDING_STALE"
}

func fail(o options, class string, cause error, inputs *productInputs) error {
	inputSet := contract.SHA256([]byte(cause.Error()))
	if inputs != nil {
		inputSet = contract.OrderedDigest("tetra.release.validation-report.v1.input-ids", []any{
			inputs.candidate.ObjectID, inputs.qualification.ObjectID, inputs.architecture.ObjectID, inputs.production.ObjectID, inputs.sourceSet.ObjectID,
		})
	}
	receipt := contract.FailureReceipt(productDecision, "validate-a8-product-binding", commandRowID, class, inputSet, cause.Error())
	_ = contract.WriteNewFD(o.reportFD, contract.Canonical(receipt))
	return fmt.Errorf("%s: %w", class, cause)
}

func main() {
	if err := run(os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
