package validationreceipt

import (
	"bytes"
	"strings"
	"testing"
)

func TestSealValidateBindsValidationOnlyReceipt(t *testing.T) {
	binding := Binding{
		TaskID: "V1-012", EvidenceArtifact: "reports/v1_0/integration/memory-revalidation.json",
		SourceCommit: strings.Repeat("1", 40), SourceTreeSHA256: strings.Repeat("2", 64),
		RawEvidenceRootSHA256: strings.Repeat("3", 64), EvidenceContractSHA256: strings.Repeat("4", 64),
	}
	raw, err := Seal(binding)
	if err != nil {
		t.Fatal(err)
	}
	receipt, err := Validate(raw, binding)
	if err != nil {
		t.Fatal(err)
	}
	if receipt.ReceiptLocator != "reports/v1_0/integration/v1-012-validation-receipt.json" ||
		receipt.ProducerCommandID != "V1-012.producer.0" {
		t.Fatalf("receipt = %+v", receipt)
	}
}

func TestValidateRejectsBindingAndRootMutation(t *testing.T) {
	binding := Binding{
		TaskID: "V1-114E", EvidenceArtifact: "reports/v1_0/evidence/required-ci-operational.json",
		SourceCommit: strings.Repeat("1", 40), SourceTreeSHA256: strings.Repeat("2", 64),
		RawEvidenceRootSHA256: strings.Repeat("3", 64), EvidenceContractSHA256: strings.Repeat("4", 64),
	}
	raw, err := Seal(binding)
	if err != nil {
		t.Fatal(err)
	}
	wrong := binding
	wrong.RawEvidenceRootSHA256 = strings.Repeat("5", 64)
	if _, err := Validate(raw, wrong); err == nil {
		t.Fatal("binding mutation was accepted")
	}
	mutated := bytes.Replace(raw, []byte(strings.Repeat("1", 40)), []byte(strings.Repeat("6", 40)), 1)
	if _, err := Validate(mutated, binding); err == nil {
		t.Fatal("root mutation was accepted")
	}
}

func TestExpectedSchemaIDIsTaskAndLocatorBound(t *testing.T) {
	a, err := ExpectedSchemaID("V1-012", "reports/v1_0/integration/v1-012-validation-receipt.json")
	if err != nil {
		t.Fatal(err)
	}
	b, err := ExpectedSchemaID(
		"V1-013",
		"reports/v1_0/integration/baseline/v1-013-validation-receipt.json",
	)
	if err != nil {
		t.Fatal(err)
	}
	if a == b || !strings.HasPrefix(a, "urn:tetra:task-domain-json:v1:V1-012:") {
		t.Fatalf("schema ids = %q, %q", a, b)
	}
}
