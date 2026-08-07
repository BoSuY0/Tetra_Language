package nativepublication

import (
	"testing"

	contract "tetra_language/tools/internal/nativebootstrapcontract"
)

func documentForPreflight(id string, value map[string]any) contract.Document {
	raw := contract.Canonical(value)
	return contract.Document{
		Raw: raw, Canonical: raw, Value: value, ObjectID: id,
	}
}

func TestProductPreflightRejectsSourceSetBeforeMutation(t *testing.T) {
	inputs := ProductInputs{
		Candidate: documentForPreflight(hexID('1'), map[string]any{
			"gate_kind":         "A8-PRODUCT",
			"source_digest_set": map[string]any{"source_set_id": hexID('2')},
		}),
		SourceSet: documentForPreflight(
			hexID('3'), map[string]any{"source_set_id": hexID('4')},
		),
	}
	if _, err := ValidateProductInputs(inputs); err == nil {
		t.Fatal("stale source set passed publication preflight")
	}
}

func TestCandidateCapsuleUsesBoundCapsuleObjectID(t *testing.T) {
	inputs := ProductInputs{
		Candidate: documentForPreflight(hexID('1'), map[string]any{
			"capsule": map[string]any{"object_id": hexID('2')},
		}),
	}
	value, err := CandidateCapsuleID(inputs)
	if err != nil {
		t.Fatal(err)
	}
	if value != hexID('2') {
		t.Fatal("candidate capsule identity differs")
	}
}
