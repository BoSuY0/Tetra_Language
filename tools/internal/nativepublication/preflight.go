package nativepublication

import (
	"bytes"
	"errors"
	"fmt"

	contract "tetra_language/tools/internal/nativebootstrapcontract"
)

const (
	publisherCommandRowID = "aca0124d57879765c5b08ce98210a5fc33e4d1415e3168352371f1d12bfdb477"
	maxProductInput       = 512 << 20
)

type ProductInputs struct {
	Candidate          contract.Document
	Qualification      contract.Document
	ArchitectureReview contract.Document
	ProductionReview   contract.Document
	SourceSet          contract.Document
	Signature          map[string]any
}

func ReadProductInputs(
	qualificationFD, architectureFD, productionFD, candidateFD, sourceSetFD int,
) (ProductInputs, error) {
	specs := []struct {
		fd, max int
		schema  string
	}{
		{candidateFD, maxProductInput, contract.SchemaPrefix + "accepted-a8-product-binding.v3.schema.json"},
		{qualificationFD, maxProductInput, contract.SchemaPrefix + "qualification.v2.schema.json"},
		{architectureFD, 64 << 20, contract.SchemaPrefix + "a8-product-review-set.v1.schema.json"},
		{productionFD, 64 << 20, contract.SchemaPrefix + "a8-product-review-set.v1.schema.json"},
		{sourceSetFD, 64 << 20, contract.SchemaPrefix + "source-digest-set.v1.schema.json"},
	}
	documents := make([]contract.Document, len(specs))
	for index, spec := range specs {
		raw, err := contract.ReadFD(spec.fd, spec.max)
		if err != nil {
			return ProductInputs{}, err
		}
		documents[index], err = contract.ValidateDocument(raw, spec.schema, spec.max)
		if err != nil {
			return ProductInputs{}, err
		}
	}
	signature, err := contract.FindRustSignature(documents[4].Value)
	if err != nil {
		return ProductInputs{}, err
	}
	return ProductInputs{
		Candidate: documents[0], Qualification: documents[1],
		ArchitectureReview: documents[2], ProductionReview: documents[3],
		SourceSet: documents[4], Signature: signature,
	}, nil
}

func ValidateProductInputs(inputs ProductInputs) (map[string]any, error) {
	candidate := inputs.Candidate.Value
	if gate, _ := contract.String(candidate, "gate_kind"); gate != "A8-PRODUCT" {
		return nil, errors.New("A8_PRODUCT_BINDING_KIND_MISMATCH: candidate gate arm differs")
	}
	if !bytes.Equal(
		contract.Canonical(candidate["source_digest_set"]),
		inputs.SourceSet.Canonical,
	) {
		return nil, errors.New("A8_PRODUCT_BINDING_STALE: source digest set differs")
	}
	bindings := []struct {
		key      string
		document contract.Document
		kind     string
		path     string
	}{
		{"qualification", inputs.Qualification, "QUALIFICATION", "reports/v1_0/provenance/native-toolchain-v14/qualification.v2.json"},
		{"architecture_review_set", inputs.ArchitectureReview, "ARCHITECTURE_REVIEW_SET", "reports/v1_0/provenance/native-toolchain-v14/architecture-review-set.v1.json"},
		{"production_review_set", inputs.ProductionReview, "PRODUCTION_REVIEW_SET", "reports/v1_0/provenance/native-toolchain-v14/production-review-set.v1.json"},
	}
	for _, binding := range bindings {
		expected := contract.ObjectBinding(
			binding.document, binding.kind, binding.path, inputs.Signature,
		)
		if !bytes.Equal(
			contract.Canonical(candidate[binding.key]),
			contract.Canonical(expected),
		) {
			return nil, fmt.Errorf(
				"A8_PRODUCT_BINDING_STALE: %s binding differs", binding.key,
			)
		}
	}
	for _, review := range []struct {
		document contract.Document
		kind     string
		idKey    string
	}{
		{inputs.ArchitectureReview, "ARCHITECTURE", "architecture_review_set_id"},
		{inputs.ProductionReview, "PRODUCTION", "production_review_set_id"},
	} {
		if kind, _ := contract.String(review.document.Value, "review_kind"); kind != review.kind {
			return nil, errors.New("A8_PRODUCT_REVIEW_INCOMPLETE: review kind mismatch")
		}
		if err := contract.VerifyCount(
			review.document.Value, "reviewer_count", "reviews", 2,
		); err != nil {
			return nil, fmt.Errorf("A8_PRODUCT_REVIEW_INCOMPLETE: %w", err)
		}
		reviews, _ := contract.Array(review.document.Value, "reviews")
		for _, raw := range reviews {
			row, ok := raw.(map[string]any)
			if !ok || row["verdict"] != "ACCEPT" {
				return nil, errors.New("A8_PRODUCT_REVIEW_INCOMPLETE: non-ACCEPT review")
			}
		}
		if !bytes.Equal(
			contract.Canonical(review.document.Value["source_digest_set"]),
			inputs.SourceSet.Canonical,
		) {
			return nil, errors.New("A8_PRODUCT_BINDING_STALE: review source set differs")
		}
		if candidate[review.idKey] != review.document.ObjectID {
			return nil, errors.New("A8_PRODUCT_BINDING_STALE: review set ID differs")
		}
		disjointness, err := contract.Object(
			review.document.Value, "author_disjointness",
		)
		if err != nil || disjointness["result"] != "PASS" {
			return nil, errors.New("A8_PRODUCT_REVIEW_INCOMPLETE: author disjointness failed")
		}
	}
	if inputs.ArchitectureReview.Value["review_subject_id"] !=
		candidate["architecture_review_subject_id"] ||
		inputs.ProductionReview.Value["review_subject_id"] !=
			candidate["production_review_subject_id"] {
		return nil, errors.New("A8_PRODUCT_BINDING_STALE: review subject ID differs")
	}
	body := map[string]any{
		"schema":           contract.SchemaPrefix + "validation-report.v1.schema.json",
		"validator":        "publish-a8-product-binding-preflight",
		"validator_sha256": contract.ExecutableSHA256(),
		"subject":          "ACCEPTED_A8_PRODUCT_BINDING",
		"subject_id":       inputs.Candidate.ObjectID,
		"input_set_id": contract.OrderedDigest(
			"tetra.release.validation-report.v1.input-ids",
			[]any{
				inputs.Candidate.ObjectID, inputs.Qualification.ObjectID,
				inputs.ArchitectureReview.ObjectID, inputs.ProductionReview.ObjectID,
				inputs.SourceSet.ObjectID,
			},
		),
		"check_count": 0, "checks": []any{}, "mismatch_count": 0,
		"result": "PASS", "failure": nil,
		"limits": contract.LimitProfile(
			"A8_PRODUCT_PUBLICATION_PREFLIGHT_V1", 16<<20,
		),
		"nonclaims": contract.NonclaimSet(
			[]string{"NO_EXTERNAL_PUBLICATION"},
		),
	}
	body["report_id"] = contract.ObjectID(
		"tetra.release.validation-report.v1", body,
	)
	return body, nil
}

func CandidateCapsuleID(inputs ProductInputs) (string, error) {
	capsule, err := contract.Object(inputs.Candidate.Value, "capsule")
	if err != nil {
		return "", err
	}
	value, _ := capsule["object_id"].(string)
	if _, err := raw32(value); err != nil {
		return "", errors.New("candidate capsule identity differs")
	}
	return value, nil
}
