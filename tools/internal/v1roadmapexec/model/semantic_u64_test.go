package model

import (
	"encoding/hex"
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"testing"
)

type semanticU64Corpus struct {
	Schema   string `json:"schema"`
	Positive []struct {
		Text     string `json:"text"`
		BinaryBE string `json:"binary_be_hex"`
	} `json:"positive"`
	Negative []struct {
		Name      string          `json:"name"`
		JSONValue json.RawMessage `json:"json_value"`
		Code      string          `json:"error_code"`
	} `json:"negative"`
}

func loadSemanticU64Corpus(t *testing.T) semanticU64Corpus {
	t.Helper()
	_, file, _, _ := runtime.Caller(0)
	input, err := os.ReadFile(filepath.Join(filepath.Dir(file), "testdata", "semantic_u64_vectors.v1.json"))
	if err != nil {
		t.Fatal(err)
	}
	var corpus semanticU64Corpus
	if err := json.Unmarshal(input, &corpus); err != nil {
		t.Fatal(err)
	}
	if corpus.Schema != "tetra.v1.semantic-u64-vectors.v1" {
		t.Fatalf("corpus schema = %q", corpus.Schema)
	}
	return corpus
}

func TestSemanticU64BoundaryVectors(t *testing.T) {
	t.Parallel()
	for _, test := range loadSemanticU64Corpus(t).Positive {
		test := test
		t.Run(test.Text, func(t *testing.T) {
			value, err := ParseSemanticU64(test.Text)
			if err != nil {
				t.Fatalf("ParseSemanticU64(%q): %v", test.Text, err)
			}
			if value.String() != test.Text {
				t.Fatalf("round trip = %q, want %q", value.String(), test.Text)
			}
			binary := value.Binary()
			if got := hex.EncodeToString(binary[:]); got != test.BinaryBE {
				t.Fatalf("binary = %s, want %s", got, test.BinaryBE)
			}
			decoded, err := ParseSemanticU64Binary(binary[:])
			if err != nil || decoded != value {
				t.Fatalf("binary round trip = (%d, %v), want (%d, nil)", decoded, err, value)
			}
			encoded, err := json.Marshal(value)
			if err != nil || string(encoded) != `"`+test.Text+`"` {
				t.Fatalf("JSON = (%s, %v), want quoted decimal", encoded, err)
			}
		})
	}
}

func TestSemanticU64RejectsClosedNegativeClasses(t *testing.T) {
	t.Parallel()
	for _, test := range loadSemanticU64Corpus(t).Negative {
		test := test
		t.Run(test.Name, func(t *testing.T) {
			var value SemanticU64
			err := json.Unmarshal(test.JSONValue, &value)
			if ErrorCode(err) != test.Code {
				t.Fatalf("error = %v (%q), want code %q", err, ErrorCode(err), test.Code)
			}
		})
	}
	if _, err := ParseSemanticU64Binary(make([]byte, 7)); ErrorCode(err) != "JCS_U64_BINARY_WIDTH_MISMATCH" {
		t.Fatalf("short binary error = %v, want width mismatch", err)
	}
}

func TestReceiptModelInventoryMatchesClosedSchemaUnion(t *testing.T) {
	t.Parallel()
	want := []string{
		"ActorP05CohortAcceptanceV1", "ActorP05CohortMemberReceiptV1", "ActorP05SiblingAbsenceProofV1",
		"AuthoringStageCopyReceiptV1", "AuthorizedLegalPolicyReceiptV1", "BootstrapTransitionV2",
		"CandidateExitReceiptV1", "CapacityLeaseV1", "CapacitySnapshotV1", "ControllerLaunchReceiptV1",
		"ControllerValidationAcceptanceV1", "DomainVerdictReceiptV1", "EvidenceSealReceiptV1",
		"ExecutionAuthorityV1", "ExecutionGenerationV1", "GitHubDispatchRunReceiptV1",
		"GitHubDispatcherIdentityV2", "LegalAuthorizationInputV2", "PathMutationTransactionV1",
		"PathSnapshotReceiptV2", "PreparedJournalCoreV2", "PreparedJournalEnvelopeV2",
		"PublicationAttemptTransitionV1", "PublicationAttemptV1", "RawEvidenceCaptureReceiptV1",
		"RecoveryActionReceiptV1", "RendererRevalidationReceiptV1", "RepositoryIdentityReceiptV1",
		"RoadmapAuthoringValidationContextV1", "RoadmapAuthoringValidationReportV2", "SourceProvenanceReceiptV1", "StageOwnerV1",
		"StagedValidationContextV2", "StagedValidationEngineAVerdictV2", "StagedValidationEngineBVerdictV2",
		"StagedValidationReportV3", "StalenessRecordV2", "TaskAttemptBindingV1", "TaskResultBindingV1",
	}
	if got := ReceiptModelNames(); !reflect.DeepEqual(got, want) {
		t.Fatalf("receipt model inventory drift:\n got: %v\nwant: %v", got, want)
	}
}
