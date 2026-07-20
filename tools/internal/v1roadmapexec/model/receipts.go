package model

import "encoding/json"

// ClosedReceipt is the common immutable JSON storage form for the distinct
// D01-D16 receipt models. SchemaSet binds every named type to its closed
// Draft 2020-12 definition; consumers must validate before conversion.
type ClosedReceipt map[string]json.RawMessage

type (
	ActorP05CohortAcceptanceV1          ClosedReceipt
	ActorP05CohortMemberReceiptV1       ClosedReceipt
	ActorP05SiblingAbsenceProofV1       ClosedReceipt
	AuthoringStageCopyReceiptV1         ClosedReceipt
	AuthorizedLegalPolicyReceiptV1      ClosedReceipt
	BootstrapTransitionV2               ClosedReceipt
	CandidateExitReceiptV1              ClosedReceipt
	CapacityLeaseV1                     ClosedReceipt
	CapacitySnapshotV1                  ClosedReceipt
	ControllerLaunchReceiptV1           ClosedReceipt
	ControllerValidationAcceptanceV1    ClosedReceipt
	DomainVerdictReceiptV1              ClosedReceipt
	EvidenceSealReceiptV1               ClosedReceipt
	ExecutionAuthorityV1                ClosedReceipt
	ExecutionGenerationV1               ClosedReceipt
	GitHubDispatchRunReceiptV1          ClosedReceipt
	GitHubDispatcherIdentityV2          ClosedReceipt
	LegalAuthorizationInputV2           ClosedReceipt
	PathMutationTransactionV1           ClosedReceipt
	PathSnapshotReceiptV2               ClosedReceipt
	PreparedJournalCoreV2               ClosedReceipt
	PreparedJournalEnvelopeV2           ClosedReceipt
	PublicationAttemptTransitionV1      ClosedReceipt
	PublicationAttemptV1                ClosedReceipt
	RawEvidenceCaptureReceiptV1         ClosedReceipt
	RecoveryActionReceiptV1             ClosedReceipt
	RendererRevalidationReceiptV1       ClosedReceipt
	RepositoryIdentityReceiptV1         ClosedReceipt
	RoadmapAuthoringValidationContextV1 ClosedReceipt
	RoadmapAuthoringValidationReportV2  ClosedReceipt
	SourceProvenanceReceiptV1           ClosedReceipt
	StageOwnerV1                        ClosedReceipt
	StagedValidationContextV2           ClosedReceipt
	StagedValidationEngineAVerdictV2    ClosedReceipt
	StagedValidationEngineBVerdictV2    ClosedReceipt
	StagedValidationReportV3            ClosedReceipt
	StalenessRecordV2                   ClosedReceipt
	TaskAttemptBindingV1                ClosedReceipt
	TaskResultBindingV1                 ClosedReceipt
)

var receiptModelNames = []string{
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

func ReceiptModelNames() []string { return append([]string(nil), receiptModelNames...) }
