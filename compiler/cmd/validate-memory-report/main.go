package main

import (
	"crypto/sha256"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"tetra_language/internal/strictjson"

	memoryfacts "tetra_language/compiler/internal/memoryfacts"
	runtimeabi "tetra_language/compiler/internal/runtimeabi"
	"tetra_language/tools/cmd/validate-evidence-envelope/envelope"
)

const reportSchemaV2 = "tetra.memory-report.v2"

type memoryReport struct {
	BudgetRollup    memoryfacts.ReportBudgetRollup    `json:"budget_rollup"`
	DomainSummaries []memoryfacts.ReportDomainSummary `json:"domain_summaries"`
	Rows            []memoryReportRow                 `json:"rows"`
	SchemaVersion   string                            `json:"schema_version"`
	raw             []byte                            `json:"-"`
}

type memoryReportRow struct {
	ProgramID                   string   `json:"program_id,omitempty"`
	FunctionID                  string   `json:"function_id,omitempty"`
	ContractSchema              string   `json:"contract_schema,omitempty"`
	ContractDigest              string   `json:"contract_digest,omitempty"`
	ValueID                     string   `json:"value_id,omitempty"`
	IslandID                    string   `json:"island_id,omitempty"`
	Epoch                       int      `json:"epoch,omitempty"`
	BaseID                      string   `json:"base_id,omitempty"`
	SiteID                      string   `json:"site_id,omitempty"`
	SourceSpan                  string   `json:"source_span,omitempty"`
	SourceFactID                string   `json:"source_fact_id,omitempty"`
	ParentFactID                string   `json:"parent_fact_id,omitempty"`
	LoweredArtifactID           string   `json:"lowered_artifact_id,omitempty"`
	SourceStage                 string   `json:"source_stage,omitempty"`
	Claim                       string   `json:"claim,omitempty"`
	ClaimLevel                  string   `json:"claim_level,omitempty"`
	ProvenanceClass             string   `json:"provenance_class,omitempty"`
	OwnerID                     string   `json:"owner_id,omitempty"`
	DomainKind                  string   `json:"domain_kind,omitempty"`
	DomainID                    string   `json:"domain_id,omitempty"`
	DomainOwnerID               string   `json:"domain_owner_id,omitempty"`
	BudgetMode                  string   `json:"budget_mode,omitempty"`
	BudgetBytes                 *uint64  `json:"budget_bytes,omitempty"`
	TransferKind                string   `json:"transfer_kind,omitempty"`
	TransferProofID             string   `json:"transfer_proof_id,omitempty"`
	SourceConsumed              bool     `json:"source_consumed,omitempty"`
	LiveBorrowCrossing          bool     `json:"live_borrow_crossing,omitempty"`
	DestinationActive           bool     `json:"destination_active,omitempty"`
	ParamIndex                  *int     `json:"param_index,omitempty"`
	ParamPath                   string   `json:"param_path,omitempty"`
	BorrowState                 string   `json:"borrow_state,omitempty"`
	EscapeState                 string   `json:"escape_state,omitempty"`
	AliasState                  string   `json:"alias_state,omitempty"`
	UnsafeClass                 string   `json:"unsafe_class,omitempty"`
	AllocationSiteID            string   `json:"allocation_site_id,omitempty"`
	ReleaseDescriptorID         string   `json:"release_descriptor_id,omitempty"`
	ReleaseBindingID            string   `json:"release_binding_id,omitempty"`
	ReleaseBindingDigest        string   `json:"release_binding_digest,omitempty"`
	ReleaseValueID              string   `json:"release_value_id,omitempty"`
	ReleaseBirthID              string   `json:"release_birth_id,omitempty"`
	ReleaseAction               string   `json:"release_action,omitempty"`
	ReleaseUseRole              string   `json:"release_use_role,omitempty"`
	ReleaseGuardIDs             []string `json:"release_guard_ids,omitempty"`
	ReleaseLeafPath             string   `json:"release_leaf_path,omitempty"`
	ReleaseTokenValueID         string   `json:"release_token_value_id,omitempty"`
	ReleaseTokenOrdinal         *uint32  `json:"release_token_ordinal,omitempty"`
	ReleaseAllocationKind       string   `json:"release_allocation_kind,omitempty"`
	ReleaseAllocationValueID    string   `json:"release_allocation_value_id,omitempty"`
	ReleaseDropFlagID           string   `json:"release_drop_flag_id,omitempty"`
	ReleaseDropFlagMode         string   `json:"release_drop_flag_mode,omitempty"`
	ReleaseDropFlagStateValueID string   `json:"release_drop_flag_state_value_id,omitempty"`
	ReleaseDropFlagWordIndex    *uint32  `json:"release_drop_flag_word_index,omitempty"`
	ReleaseDropFlagBitIndex     *uint8   `json:"release_drop_flag_bit_index,omitempty"`
	EarlyReleaseSafe            bool     `json:"early_release_safe,omitempty"`
	PlannedStorage              string   `json:"planned_storage,omitempty"`
	ActualLoweringStorage       string   `json:"actual_lowering_storage,omitempty"`
	ProofID                     string   `json:"proof_id,omitempty"`
	ProofKind                   string   `json:"proof_kind,omitempty"`
	ProofSubjectBaseID          string   `json:"proof_subject_base_id,omitempty"`
	ProofIndexValueID           string   `json:"proof_index_value_id,omitempty"`
	ProofOperation              string   `json:"proof_operation,omitempty"`
	ProofRange                  string   `json:"proof_range,omitempty"`
	ValidatorName               string   `json:"validator_name,omitempty"`
	ValidatorStatus             string   `json:"validator_status,omitempty"`
	CostClass                   string   `json:"cost_class,omitempty"`
	NormalBuildCheck            bool     `json:"normal_build_check,omitempty"`
	Reason                      string   `json:"reason,omitempty"`
}

type allocationPlanReport struct {
	SchemaVersion int                        `json:"schema_version"`
	Kind          string                     `json:"kind"`
	Functions     []allocationReportFunction `json:"functions,omitempty"`
}

type allocationReportFunction struct {
	Name        string                       `json:"name"`
	Allocations []allocationReportAllocation `json:"allocations,omitempty"`
}

type allocationReportAllocation struct {
	ID                    string                  `json:"id"`
	SiteID                string                  `json:"site_id"`
	LoweredArtifactID     string                  `json:"lowered_artifact_id,omitempty"`
	Builtin               string                  `json:"builtin,omitempty"`
	LengthStatus          string                  `json:"length_status,omitempty"`
	ZeroGuardStatus       string                  `json:"zero_guard_status,omitempty"`
	NegativeGuardStatus   string                  `json:"negative_guard_status,omitempty"`
	OverflowGuardStatus   string                  `json:"overflow_guard_status,omitempty"`
	PlannedStorage        string                  `json:"planned_storage"`
	ActualLoweringStorage string                  `json:"actual_lowering_storage"`
	ValidationStatus      string                  `json:"validation_status,omitempty"`
	LoweringStatus        string                  `json:"lowering_status,omitempty"`
	ReasonCodes           []string                `json:"reason_codes,omitempty"`
	HeapReasonCodes       []string                `json:"heap_reason_codes,omitempty"`
	Domain                *allocationMemoryDomain `json:"domain,omitempty"`
	Reason                string                  `json:"reason,omitempty"`
}

type allocationMemoryDomain struct {
	DomainID       string `json:"domain_id"`
	ParentDomainID string `json:"parent_domain_id,omitempty"`
	Kind           string `json:"kind"`
	OwnerKind      string `json:"owner_kind"`
	OwnerID        string `json:"owner_id"`
	Lifetime       string `json:"lifetime"`
	BudgetBytes    int64  `json:"budget_bytes,omitempty"`
	RequestedBytes int64  `json:"requested_bytes,omitempty"`
	ReservedBytes  int64  `json:"reserved_bytes,omitempty"`
	CommittedBytes int64  `json:"committed_bytes,omitempty"`
	ReleasedBytes  int64  `json:"released_bytes,omitempty"`
	CurrentBytes   int64  `json:"current_bytes,omitempty"`
	PeakBytes      int64  `json:"peak_bytes,omitempty"`
	CopyCount      int    `json:"copy_count,omitempty"`
	BytesCopied    int64  `json:"bytes_copied,omitempty"`
}

func main() {
	contractsOnly := flag.Bool(
		"contracts-only",
		false,
		"validate the V1-023A memrt v2 contract evidence envelope only",
	)
	reportPath := flag.String(
		"report",
		"",
		"path to tetra.memory-report.v2 canonical JSON report",
	)
	allocReportPath := flag.String(
		"alloc-report",
		"",
		"optional path to paired allocation report for lowered_artifact_id validation",
	)
	telemetrySnapshotPath := flag.String(
		"telemetry-snapshot",
		"",
		"path to a tetra.runtime.memory.v4 binary snapshot",
	)
	flag.Parse()
	if flag.NArg() != 0 {
		fmt.Fprintln(os.Stderr, "error: positional arguments are forbidden")
		os.Exit(2)
	}
	if strings.TrimSpace(*telemetrySnapshotPath) != "" {
		if *contractsOnly || strings.TrimSpace(*reportPath) != "" ||
			strings.TrimSpace(*allocReportPath) != "" {
			fmt.Fprintln(
				os.Stderr,
				"error: --telemetry-snapshot is mutually exclusive with report modes",
			)
			os.Exit(2)
		}
		if err := validateMemoryTelemetrySnapshot(*telemetrySnapshotPath); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		return
	}
	if strings.TrimSpace(*reportPath) == "" {
		fmt.Fprintln(os.Stderr, "error: --report is required")
		os.Exit(2)
	}
	if *contractsOnly && strings.TrimSpace(*allocReportPath) != "" {
		fmt.Fprintln(os.Stderr, "error: --alloc-report is forbidden with --contracts-only")
		os.Exit(2)
	}
	if *contractsOnly {
		repoRoot, err := os.Getwd()
		if err == nil {
			err = validateMemoryRuntimeV2ContractsReport(*reportPath, repoRoot)
		}
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		return
	}
	if err := validateMemoryReportWithAllocReport(*reportPath, *allocReportPath); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func validateMemoryTelemetrySnapshot(path string) error {
	raw, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	if err := runtimeabi.ValidateMemoryTelemetryV4Snapshot(raw); err != nil {
		return fmt.Errorf("validate telemetry snapshot structure: %w", err)
	}
	if err := runtimeabi.ValidateMemoryTelemetryV4FunctionalInvariants(raw); err != nil {
		return fmt.Errorf("validate telemetry snapshot invariants: %w", err)
	}
	return nil
}

func validateMemoryReport(path string) error {
	return validateMemoryReportWithAllocReport(path, "")
}

func validateMemoryReportWithAllocReport(path string, allocReportPath string) error {
	report, err := readMemoryReport(path)
	if err != nil {
		return err
	}
	if err := validateReport(report); err != nil {
		return err
	}
	if strings.TrimSpace(allocReportPath) == "" {
		return nil
	}
	allocReport, err := readAllocationReport(allocReportPath)
	if err != nil {
		return err
	}
	return validateLoweredArtifactsAgainstAllocationReport(report, allocReport)
}

func readMemoryReport(path string) (memoryReport, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return memoryReport{}, err
	}
	var report memoryReport
	decoder := strictjson.NewDecoder(raw, strictjson.DefaultLimits())
	if err := decoder.Decode(&report); err != nil {
		if errors.Is(err, strictjson.ErrMultipleTopLevelValues) {
			return memoryReport{}, errors.New("trailing data after memory report JSON")
		}
		return memoryReport{}, err
	}
	if err := decoder.Decode(&struct{}{}); err != io.EOF {
		if err == nil {
			return memoryReport{}, errors.New("trailing data after memory report JSON")
		}
		return memoryReport{}, fmt.Errorf(
			"trailing data after memory report JSON: %w",
			err,
		)
	}
	report.raw = append([]byte(nil), raw...)
	return report, nil
}

func readAllocationReport(path string) (allocationPlanReport, error) {
	var report allocationPlanReport
	if err := strictjson.DecodeExtensibleFile(
		path,
		&report,
		strictjson.DefaultLimits(),
	); err != nil {
		return allocationPlanReport{}, fmt.Errorf("parse allocation report: %w", err)
	}
	return report, nil
}

func memoryRuntimeV2ContractsOnlyLocators() []string {
	locators := runtimeabi.MemoryRuntimeV2ContractArtifactLocators()
	return append(
		locators,
		"docs/contracts/memory/memrt-worker-tls-control.v1.json",
	)
}

func validateMemoryRuntimeV2ContractsReport(reportPath, repoRoot string) error {
	raw, err := os.ReadFile(reportPath)
	if err != nil {
		return fmt.Errorf("contracts-only read report: %w", err)
	}
	document, err := envelope.Validate(raw)
	if err != nil {
		return fmt.Errorf("contracts-only evidence envelope: %w", err)
	}
	if document.TaskID != "V1-023A" {
		return fmt.Errorf(
			"contracts-only task_id = %q, want V1-023A",
			document.TaskID,
		)
	}
	if document.ProducerIdentity != "V1-023A/producer" {
		return fmt.Errorf(
			"contracts-only producer_identity = %q, want V1-023A/producer",
			document.ProducerIdentity,
		)
	}
	if document.Verdict != "PASS" {
		return fmt.Errorf(
			"contracts-only verdict = %q, want PASS",
			document.Verdict,
		)
	}
	if err := validateMemoryRuntimeV2ContractNonclaims(document.Nonclaims); err != nil {
		return err
	}
	technical := sha256.Sum256([]byte("technical"))
	if !hasMemoryRuntimeV2DigestBinding(
		document.ProfileBindings,
		"evidence-class:technical",
		fmt.Sprintf("%x", technical),
	) {
		return errors.New(
			"contracts-only profile binding lacks exact technical evidence class",
		)
	}

	architecture, err := os.ReadFile(filepath.Join(
		repoRoot,
		filepath.FromSlash("docs/architecture/execution_kernel_memrt_binding_v1.md"),
	))
	if err != nil {
		return fmt.Errorf("contracts-only read memrt authority: %w", err)
	}
	generatedLocators := runtimeabi.MemoryRuntimeV2ContractArtifactLocators()
	generated := make(map[string][]byte, len(generatedLocators))
	allArtifacts := make(map[string][]byte, len(generatedLocators)+1)
	for _, locator := range generatedLocators {
		artifact, err := os.ReadFile(filepath.Join(
			repoRoot,
			filepath.FromSlash(locator),
		))
		if err != nil {
			return fmt.Errorf("contracts-only read %s: %w", locator, err)
		}
		generated[locator] = artifact
		allArtifacts[locator] = artifact
	}
	if err := runtimeabi.ValidateMemoryRuntimeV2ContractArtifacts(
		architecture,
		generated,
	); err != nil {
		return err
	}
	tlsLocator := "docs/contracts/memory/memrt-worker-tls-control.v1.json"
	tlsArtifact, err := os.ReadFile(filepath.Join(
		repoRoot,
		filepath.FromSlash(tlsLocator),
	))
	if err != nil {
		return fmt.Errorf("contracts-only read %s: %w", tlsLocator, err)
	}
	if !runtimeabi.ValidateMemrtWorkerTLSControlProjectionV1(tlsArtifact) {
		return fmt.Errorf("contracts-only stale or mutated %s", tlsLocator)
	}
	allArtifacts[tlsLocator] = tlsArtifact

	outputByLocator := make(map[string]envelope.OutputDigest, len(document.Outputs))
	for _, output := range document.Outputs {
		if strings.HasPrefix(output.Locator, "reports/v1_0/memory/") {
			return fmt.Errorf(
				"contracts-only runtime claim output is forbidden: %s",
				output.Locator,
			)
		}
		outputByLocator[output.Locator] = output
	}
	for _, locator := range memoryRuntimeV2ContractsOnlyLocators() {
		output, ok := outputByLocator[locator]
		if !ok {
			return fmt.Errorf("contracts-only missing contract output %s", locator)
		}
		artifact := allArtifacts[locator]
		digest := sha256.Sum256(artifact)
		if output.Kind != "FILE" ||
			output.BytesU64 != strconv.Itoa(len(artifact)) ||
			output.SHA256 != fmt.Sprintf("%x", digest) {
			return fmt.Errorf("contracts-only output digest mismatch for %s", locator)
		}
	}
	return nil
}

func validateMemoryRuntimeV2ContractNonclaims(nonclaims []string) error {
	required := map[string]bool{
		"PRODUCER_VERDICT_IS_NOT_INDEPENDENT_ACCEPTANCE": false,
		"NO_RELEASE_OR_PROMOTION_AUTHORITY":              false,
	}
	if len(nonclaims) != len(required) {
		return errors.New("contracts-only nonclaims must be the exact closed set")
	}
	for _, nonclaim := range nonclaims {
		if _, ok := required[nonclaim]; !ok {
			return fmt.Errorf("contracts-only nonclaims contain %q", nonclaim)
		}
		required[nonclaim] = true
	}
	for nonclaim, present := range required {
		if !present {
			return fmt.Errorf("contracts-only nonclaims lack %q", nonclaim)
		}
	}
	return nil
}

func hasMemoryRuntimeV2DigestBinding(
	bindings []envelope.DigestBinding,
	id string,
	digest string,
) bool {
	for _, binding := range bindings {
		if binding.ID == id && binding.SHA256 == digest {
			return true
		}
	}
	return false
}

type allocationArtifact struct {
	functionName string
	allocation   allocationReportAllocation
}

func validateLoweredArtifactsAgainstAllocationReport(
	report memoryReport,
	allocReport allocationPlanReport,
) error {
	var issues []string
	if allocReport.SchemaVersion != 2 || allocReport.Kind != "allocation_plan" {
		issues = append(
			issues,
			fmt.Sprintf(
				"allocation report schema_version/kind = %d/%q, want 2/allocation_plan",
				allocReport.SchemaVersion,
				allocReport.Kind,
			),
		)
	}
	artifacts := map[string]allocationArtifact{}
	for _, fn := range allocReport.Functions {
		for _, alloc := range fn.Allocations {
			if strings.TrimSpace(fn.Name) == "" || strings.TrimSpace(alloc.ID) == "" ||
				strings.TrimSpace(alloc.ActualLoweringStorage) == "" {
				continue
			}
			issues = append(
				issues,
				validateAllocationArtifactContract(
					fmt.Sprintf("allocation report %s/%s", fn.Name, alloc.ID),
					alloc,
				)...)
			artifact := allocationArtifact{functionName: fn.Name, allocation: alloc}
			if id := strings.TrimSpace(alloc.LoweredArtifactID); id != "" {
				artifacts[id] = artifact
			}
			legacyID := fmt.Sprintf(
				"ir:%s:%s:%s",
				fn.Name,
				alloc.ID,
				alloc.ActualLoweringStorage,
			)
			artifacts[legacyID] = artifact
		}
	}
	for i, row := range report.Rows {
		if !memoryfacts.RowRequiresArtifact(
			row.PlannedStorage,
			row.ActualLoweringStorage,
			row.Claim,
		) ||
			strings.TrimSpace(row.LoweredArtifactID) == "" {
			continue
		}
		artifact, ok := artifacts[row.LoweredArtifactID]
		if !ok {
			issues = append(
				issues,
				fmt.Sprintf(
					"row %d: lowered_artifact_id %q is not present in allocation report",
					i,
					row.LoweredArtifactID,
				),
			)
			continue
		}
		issues = append(
			issues,
			validateRowAgainstAllocationArtifact(i, row, artifact)...)
	}
	if len(issues) > 0 {
		return errors.New(strings.Join(issues, "; "))
	}
	return nil
}

func validateAllocationArtifactContract(
	prefix string,
	alloc allocationReportAllocation,
) []string {
	var issues []string
	builtin := strings.TrimSpace(alloc.Builtin)
	lengthStatus := strings.TrimSpace(alloc.LengthStatus)
	zeroGuard := strings.TrimSpace(alloc.ZeroGuardStatus)
	negativeGuard := strings.TrimSpace(alloc.NegativeGuardStatus)
	overflowGuard := strings.TrimSpace(alloc.OverflowGuardStatus)
	if builtin == "" {
		issues = append(
			issues,
			fmt.Sprintf(
				"%s: builtin is required for allocation length contract evidence",
				prefix,
			),
		)
	}
	if lengthStatus == "" {
		issues = append(
			issues,
			fmt.Sprintf(
				"%s: length_status is required for allocation length contract evidence",
				prefix,
			),
		)
	} else if !knownAllocationLengthStatus(lengthStatus) {
		issues = append(issues, fmt.Sprintf("%s: unknown length_status %q", prefix, lengthStatus))
	}
	if zeroGuard == "" {
		issues = append(
			issues,
			fmt.Sprintf(
				"%s: zero_guard_status is required for allocation length contract evidence",
				prefix,
			),
		)
	} else if !knownAllocationZeroGuard(zeroGuard) {
		issues = append(issues, fmt.Sprintf("%s: unknown zero_guard_status %q", prefix, zeroGuard))
	}
	if negativeGuard == "" {
		issues = append(
			issues,
			fmt.Sprintf(
				"%s: negative_guard_status is required for allocation length contract evidence",
				prefix,
			),
		)
	} else if !knownAllocationRejectGuard(negativeGuard) {
		issues = append(
			issues,
			fmt.Sprintf("%s: unknown negative_guard_status %q", prefix, negativeGuard),
		)
	}
	if overflowGuard == "" {
		issues = append(
			issues,
			fmt.Sprintf(
				"%s: overflow_guard_status is required for allocation length contract evidence",
				prefix,
			),
		)
	} else if !knownAllocationRejectGuard(overflowGuard) {
		issues = append(
			issues,
			fmt.Sprintf("%s: unknown overflow_guard_status %q", prefix, overflowGuard),
		)
	}
	if allocationArtifactUsesHeap(alloc) {
		if len(alloc.HeapReasonCodes) == 0 {
			issues = append(
				issues,
				fmt.Sprintf("%s: heap allocation requires heap_reason_codes", prefix),
			)
		}
		issues = append(
			issues,
			validateAllocationReasonCodes(
				prefix,
				alloc.ReasonCodes,
				alloc.HeapReasonCodes,
			)...)
	} else if len(alloc.HeapReasonCodes) > 0 {
		issues = append(issues, fmt.Sprintf("%s: heap_reason_codes require heap storage", prefix))
	}
	if builtin == "" || zeroGuard == "" || negativeGuard == "" || overflowGuard == "" {
		return issues
	}
	wantZero, wantNegative, wantOverflow, ok := allocationGuardContractForBuiltin(
		builtin,
	)
	if !ok {
		return issues
	}
	if zeroGuard != wantZero {
		issues = append(
			issues,
			fmt.Sprintf(
				"%s: builtin %q zero_guard_status %q does not match contract %q",
				prefix,
				builtin,
				zeroGuard,
				wantZero,
			),
		)
	}
	if negativeGuard != wantNegative {
		issues = append(
			issues,
			fmt.Sprintf(
				"%s: builtin %q negative_guard_status %q does not match contract %q",
				prefix,
				builtin,
				negativeGuard,
				wantNegative,
			),
		)
	}
	if overflowGuard != wantOverflow {
		issues = append(
			issues,
			fmt.Sprintf(
				"%s: builtin %q overflow_guard_status %q does not match contract %q",
				prefix,
				builtin,
				overflowGuard,
				wantOverflow,
			),
		)
	}
	issues = append(issues, validateAllocationMemoryDomain(prefix, alloc.Domain)...)
	return issues
}

func validateAllocationMemoryDomain(
	prefix string,
	domain *allocationMemoryDomain,
) []string {
	if domain == nil {
		return nil
	}
	var issues []string
	if strings.TrimSpace(domain.DomainID) == "" {
		issues = append(issues, prefix+": domain_id is required")
	}
	if !knownAllocationDomainKind(domain.Kind) {
		issues = append(
			issues,
			fmt.Sprintf("%s: unknown domain kind %q", prefix, domain.Kind),
		)
	}
	if strings.TrimSpace(domain.OwnerKind) == "" {
		issues = append(issues, prefix+": domain owner_kind is required")
	}
	if strings.TrimSpace(domain.OwnerID) == "" {
		issues = append(issues, prefix+": domain owner_id is required")
	}
	if strings.TrimSpace(domain.Lifetime) == "" {
		issues = append(issues, prefix+": domain lifetime is required")
	}
	for name, value := range map[string]int64{
		"budget_bytes":    domain.BudgetBytes,
		"requested_bytes": domain.RequestedBytes,
		"reserved_bytes":  domain.ReservedBytes,
		"committed_bytes": domain.CommittedBytes,
		"released_bytes":  domain.ReleasedBytes,
		"current_bytes":   domain.CurrentBytes,
		"peak_bytes":      domain.PeakBytes,
		"bytes_copied":    domain.BytesCopied,
	} {
		if value < 0 {
			issues = append(
				issues,
				fmt.Sprintf("%s: domain %s must not be negative", prefix, name),
			)
		}
	}
	if domain.CopyCount < 0 {
		issues = append(issues, prefix+": domain copy_count must not be negative")
	}
	if domain.PeakBytes < domain.CurrentBytes {
		issues = append(issues, prefix+": domain peak_bytes must be >= current_bytes")
	}
	if domain.BytesCopied > 0 && domain.CopyCount == 0 {
		issues = append(issues, prefix+": domain bytes_copied requires copy_count")
	}
	return issues
}

func allocationArtifactUsesHeap(alloc allocationReportAllocation) bool {
	return alloc.PlannedStorage == "Heap" || alloc.ActualLoweringStorage == "Heap"
}

func validateAllocationReasonCodes(
	prefix string,
	reasonCodes []string,
	heapReasonCodes []string,
) []string {
	var issues []string
	seen := map[string]bool{}
	for _, code := range reasonCodes {
		if strings.TrimSpace(code) == "" {
			issues = append(
				issues,
				fmt.Sprintf("%s: reason_codes contains an empty entry", prefix),
			)
			continue
		}
		if strings.TrimSpace(code) != code {
			issues = append(
				issues,
				fmt.Sprintf(
					"%s: reason_codes contains untrimmed entry %q",
					prefix,
					code,
				),
			)
		}
		if seen[code] {
			issues = append(
				issues,
				fmt.Sprintf(
					"%s: reason_codes contains duplicate entry %q",
					prefix,
					code,
				),
			)
		}
		seen[code] = true
	}
	heapSeen := map[string]bool{}
	for _, code := range heapReasonCodes {
		if strings.TrimSpace(code) == "" {
			issues = append(
				issues,
				fmt.Sprintf("%s: heap_reason_codes contains an empty entry", prefix),
			)
			continue
		}
		if strings.TrimSpace(code) != code {
			issues = append(
				issues,
				fmt.Sprintf(
					"%s: heap_reason_codes contains untrimmed entry %q",
					prefix,
					code,
				),
			)
		}
		if heapSeen[code] {
			issues = append(
				issues,
				fmt.Sprintf(
					"%s: heap_reason_codes contains duplicate entry %q",
					prefix,
					code,
				),
			)
		}
		heapSeen[code] = true
		if !knownHeapReasonCode(code) {
			issues = append(
				issues,
				fmt.Sprintf("%s: unknown heap_reason_code %q", prefix, code),
			)
		}
		if !seen[code] {
			issues = append(
				issues,
				fmt.Sprintf(
					"%s: heap_reason_code %q missing from reason_codes",
					prefix,
					code,
				),
			)
		}
	}
	return issues
}

func knownHeapReasonCode(code string) bool {
	switch code {
	case "heap.required_escape_return",
		"heap.required_unknown_call",
		"heap.required_actor_boundary",
		"heap.required_task_boundary",
		"heap.required_dynamic_lifetime",
		"heap.required_large_object",
		"heap.required_ffi_external",
		"heap.required_backend_lowering_unavailable",
		"heap.required_region_lowering_unavailable":
		return true
	default:
		return false
	}
}

func knownAllocationDomainKind(kind string) bool {
	switch kind {
	case "process", "task", "actor", "island", "request", "external":
		return true
	default:
		return false
	}
}

func knownAllocationLengthStatus(status string) bool {
	switch status {
	case "runtime_guarded",
		"valid_empty_allocation",
		"normal_allocation",
		"rejected_negative_length",
		"rejected_byte_size_overflow",
		"invalid_length_contract":
		return true
	default:
		return false
	}
}

func knownAllocationZeroGuard(status string) bool {
	switch status {
	case "invalid_precondition",
		"valid_empty_no_allocator",
		"valid_empty_no_metadata_access":
		return true
	default:
		return false
	}
}

func knownAllocationRejectGuard(status string) bool {
	switch status {
	case "reject_before_allocation", "reject_before_metadata_access":
		return true
	default:
		return false
	}
}

func allocationGuardContractForBuiltin(
	builtin string,
) (zero string, negative string, overflow string, ok bool) {
	switch {
	case builtin == "core.__alloc_bytes_internal":
		return "invalid_precondition", "reject_before_allocation", "reject_before_allocation", true
	case strings.HasPrefix(builtin, "core.island_make_"):
		return ("valid_empty_no_metadat" +
				"a_access"), ("reject_before_metadata" +
				"_access"), ("reject_before_metadata" +
				"_access"), true
	case strings.HasPrefix(builtin, "core.make_"),
		strings.HasPrefix(builtin, "core.slice_copy_"),
		builtin == "core.string_copy":
		return "valid_empty_no_allocator", "reject_before_allocation", "reject_before_allocation", true
	default:
		return "", "", "", false
	}
}

func validateRowAgainstAllocationArtifact(
	index int,
	row memoryReportRow,
	artifact allocationArtifact,
) []string {
	prefix := fmt.Sprintf("row %d", index)
	var issues []string
	alloc := artifact.allocation
	if row.FunctionID != "" && row.FunctionID != artifact.functionName {
		issues = append(
			issues,
			fmt.Sprintf(
				"%s: function_id %q does not match allocation report function %q for lowered_artifact_id %q",
				prefix,
				row.FunctionID,
				artifact.functionName,
				row.LoweredArtifactID,
			),
		)
	}
	if shouldCompareAllocationSiteID(row.AllocationSiteID) &&
		row.AllocationSiteID != alloc.ID {
		issues = append(
			issues,
			fmt.Sprintf(
				"%s: allocation_site_id %q does not match allocation report id %q for lowered_artifact_id %q",
				prefix,
				row.AllocationSiteID,
				alloc.ID,
				row.LoweredArtifactID,
			),
		)
	}
	if shouldCompareReportSiteID(row.SiteID) && alloc.SiteID != "" &&
		row.SiteID != alloc.SiteID {
		issues = append(
			issues,
			fmt.Sprintf(
				"%s: site_id %q does not match allocation report site_id %q for lowered_artifact_id %q",
				prefix,
				row.SiteID,
				alloc.SiteID,
				row.LoweredArtifactID,
			),
		)
	}
	if row.PlannedStorage != "" && row.PlannedStorage != alloc.PlannedStorage {
		issues = append(
			issues,
			fmt.Sprintf(
				("%s: planned_storage %q does not match allocation report planned_"+
					"storage %q for lowered_artifact_id %q"),
				prefix,
				row.PlannedStorage,
				alloc.PlannedStorage,
				row.LoweredArtifactID,
			),
		)
	}
	if row.ActualLoweringStorage != "" &&
		row.ActualLoweringStorage != alloc.ActualLoweringStorage {
		issues = append(
			issues,
			fmt.Sprintf(
				("%s: actual_lowering_storage %q does not match allocation report "+
					"actual_lowering_storage %q for lowered_artifact_id %q"),
				prefix,
				row.ActualLoweringStorage,
				alloc.ActualLoweringStorage,
				row.LoweredArtifactID,
			),
		)
	}
	return issues
}

func shouldCompareAllocationSiteID(id string) bool {
	id = strings.TrimSpace(id)
	return id != "" && !strings.HasPrefix(id, "core.")
}

func shouldCompareReportSiteID(id string) bool {
	return strings.HasPrefix(strings.TrimSpace(id), "allocsite:")
}

func validateReport(report memoryReport) error {
	if len(report.raw) > 0 {
		return memoryfacts.ValidateReportJSON(report.raw)
	}
	var issues []string
	if report.SchemaVersion != reportSchemaV2 {
		issues = append(
			issues,
			fmt.Sprintf(
				"schema_version is %q, want %q",
				report.SchemaVersion,
				reportSchemaV2,
			),
		)
	}
	if len(report.Rows) == 0 {
		issues = append(issues, "rows are required")
	}
	for i, row := range report.Rows {
		issues = append(issues, validateRow(i, row)...)
	}
	if index, previous, current, ok := firstNonDeterministicReportRow(report.Rows); ok {
		issues = append(
			issues,
			fmt.Sprintf(
				("row %d: non-deterministic memory report row order: source_fact_"+
					"id %q sorts before previous source_fact_id %q"),
				index,
				current.SourceFactID,
				previous.SourceFactID,
			),
		)
	}
	seenFactIDs := map[string]int{}
	for i, row := range report.Rows {
		sourceFactID := strings.TrimSpace(row.SourceFactID)
		if sourceFactID == "" {
			continue
		}
		if previous, ok := seenFactIDs[sourceFactID]; ok {
			issues = append(
				issues,
				fmt.Sprintf(
					"row %d: duplicate source_fact_id %q also used by row %d",
					i,
					sourceFactID,
					previous,
				),
			)
			continue
		}
		seenFactIDs[sourceFactID] = i
	}
	if len(issues) > 0 {
		return errors.New(strings.Join(issues, "; "))
	}
	return nil
}

func firstNonDeterministicReportRow(
	rows []memoryReportRow,
) (int, memoryReportRow, memoryReportRow, bool) {
	for i := 1; i < len(rows); i++ {
		if compareMemoryReportRows(rows[i-1], rows[i]) > 0 {
			return i, rows[i-1], rows[i], true
		}
	}
	return 0, memoryReportRow{}, memoryReportRow{}, false
}

func compareMemoryReportRows(a memoryReportRow, b memoryReportRow) int {
	for _, pair := range []struct {
		a string
		b string
	}{
		{a.SourceFactID, b.SourceFactID},
		{a.ProgramID, b.ProgramID},
		{a.FunctionID, b.FunctionID},
		{a.SiteID, b.SiteID},
		{a.ValueID, b.ValueID},
		{a.Claim, b.Claim},
		{a.SourceStage, b.SourceStage},
		{a.ParentFactID, b.ParentFactID},
		{a.LoweredArtifactID, b.LoweredArtifactID},
	} {
		if pair.a < pair.b {
			return -1
		}
		if pair.a > pair.b {
			return 1
		}
	}
	return 0
}

func validateRow(index int, row memoryReportRow) []string {
	prefix := fmt.Sprintf("row %d", index)
	var issues []string
	if strings.TrimSpace(row.SourceFactID) == "" {
		issues = append(issues, prefix+": source_fact_id is required")
	}
	if strings.TrimSpace(row.SiteID) == "" {
		issues = append(issues, prefix+": site_id is required")
	}
	if strings.TrimSpace(row.Claim) == "" {
		issues = append(issues, prefix+": claim is required")
	} else if !knownReportClaim(row.Claim) {
		issues = append(issues, fmt.Sprintf("%s: unknown memory report claim %q", prefix, row.Claim))
	}
	if !knownSourceStage(row.SourceStage) {
		issues = append(
			issues,
			fmt.Sprintf("%s: unknown source_stage %q", prefix, row.SourceStage),
		)
	}
	if !knownProvenance(row.ProvenanceClass) {
		issues = append(
			issues,
			fmt.Sprintf("%s: unknown provenance_class %q", prefix, row.ProvenanceClass),
		)
	}
	if !knownUnsafe(row.UnsafeClass) {
		issues = append(
			issues,
			fmt.Sprintf("%s: unknown unsafe_class %q", prefix, row.UnsafeClass),
		)
	}
	if !knownClaimLevel(row.ClaimLevel) {
		issues = append(
			issues,
			fmt.Sprintf("%s: unknown claim_level %q", prefix, row.ClaimLevel),
		)
	}
	if !knownValidatorStatus(row.ValidatorStatus) {
		issues = append(
			issues,
			fmt.Sprintf("%s: unknown validator_status %q", prefix, row.ValidatorStatus),
		)
	}
	if !knownAliasState(row.AliasState) {
		issues = append(
			issues,
			fmt.Sprintf("%s: unknown alias_state %q", prefix, row.AliasState),
		)
	}
	if !knownCostClass(row.CostClass) {
		issues = append(
			issues,
			fmt.Sprintf("%s: unknown cost_class %q", prefix, row.CostClass),
		)
	}
	if islandBackedReportRow(row) && row.Epoch <= 0 {
		issues = append(issues, prefix+": island-backed row requires positive epoch")
	}
	if row.Epoch > 0 && strings.TrimSpace(row.IslandID) == "" {
		issues = append(issues, prefix+": epoch requires island_id")
	}
	if strings.TrimSpace(row.IslandID) != "" && strings.TrimSpace(row.BaseID) == "" {
		issues = append(issues, prefix+": island_id requires base_id")
	}
	if memoryfacts.DynamicRawRuntimeCheckCostDisallowed(row.Claim, row.CostClass) {
		issues = append(
			issues,
			fmt.Sprintf(
				"%s: dynamic raw check claim %q must use dynamic_check_required, got %s",
				prefix,
				row.Claim,
				row.CostClass,
			),
		)
	}
	if memoryfacts.ZeroCostProvenClaimDisallowed(
		row.Claim,
		row.CostClass,
		row.ClaimLevel,
		row.PlannedStorage,
		row.ActualLoweringStorage,
	) {
		issues = append(
			issues,
			fmt.Sprintf(
				"%s: zero_cost_proven requires validated compiler-owned proof for claim %q",
				prefix,
				row.Claim,
			),
		)
	}
	if row.CostClass == "dynamic_check_required" && !row.NormalBuildCheck {
		issues = append(
			issues,
			prefix+": dynamic_check_required requires normal_build_check",
		)
	}
	if row.ClaimLevel == "validated" && row.ValidatorStatus != "pass" {
		issues = append(
			issues,
			prefix+": validated claim requires validator_status pass",
		)
	}
	if row.ClaimLevel == "validated" && strings.TrimSpace(row.ValidatorName) == "" {
		issues = append(issues, prefix+": validated claim requires validator_name")
	}
	if row.ClaimLevel == "validated" && boundsTypedProofClaim(row.Claim) {
		if missing := missingTypedProofFields(
			row.ProofID,
			row.ProofKind,
			row.ProofSubjectBaseID,
			row.ProofIndexValueID,
			row.ProofOperation,
			row.ProofRange,
		); len(
			missing,
		) > 0 {
			issues = append(
				issues,
				fmt.Sprintf(
					"%s: validated bounds proof claim %q requires typed proof fields: %s",
					prefix,
					row.Claim,
					strings.Join(missing, ", "),
				),
			)
		}
	}
	if row.ClaimLevel == "validated" &&
		memoryfacts.IslandKernelClaimValidatorMismatch(row.Claim, row.ValidatorName) {
		issues = append(
			issues,
			fmt.Sprintf(
				"%s: validated island claim %q requires validator_name %q",
				prefix,
				row.Claim,
				memoryfacts.RequiredIslandKernelClaimValidator(row.Claim),
			),
		)
	}
	if safeProvenance(row.ProvenanceClass) && row.UnsafeClass == "unsafe_unknown" {
		issues = append(
			issues,
			fmt.Sprintf(
				"%s: %s claim cannot be sourced from unsafe_unknown",
				prefix,
				row.ProvenanceClass,
			),
		)
	}
	if unsafeUnknownRow(row) &&
		memoryfacts.UnsafeUnknownOptimizationClaim(row.Claim, row.AliasState) {
		issues = append(
			issues,
			fmt.Sprintf(
				"%s: unsafe_unknown cannot authorize optimization claim %q",
				prefix,
				row.Claim,
			),
		)
	}
	if memoryfacts.BroadNoAliasClaim(row.Claim) {
		issues = append(
			issues,
			fmt.Sprintf(
				"%s: broad noalias claim %q is outside Memory Ideal v0",
				prefix,
				row.Claim,
			),
		)
	}
	if row.ClaimLevel == "validated" &&
		memoryfacts.ConservativeNoAliasBoundaryClaim(row.Claim) {
		issues = append(
			issues,
			fmt.Sprintf(
				"%s: conservative noalias boundary claim %q cannot be validated",
				prefix,
				row.Claim,
			),
		)
	}
	if claimRequiresParentFactID(row.Claim) &&
		strings.TrimSpace(row.ParentFactID) == "" {
		issues = append(
			issues,
			fmt.Sprintf(
				"%s: derived claim %q requires parent_fact_id",
				prefix,
				row.Claim,
			),
		)
	}
	if row.Claim == "copy_owned" && row.ProvenanceClass != "safe_owned" {
		issues = append(issues, prefix+": copy_owned requires safe_owned provenance")
	}
	if unsafeUnknownRow(row) && row.CostClass == "zero_cost_proven" {
		issues = append(
			issues,
			fmt.Sprintf("%s: unsafe_unknown cannot claim %s", prefix, row.CostClass),
		)
	}
	if row.CostClass == "dynamic_check_required" &&
		memoryfacts.MemoryOptimizationClaim(row.Claim, row.AliasState) &&
		!row.NormalBuildCheck {
		issues = append(
			issues,
			fmt.Sprintf(
				"%s: dynamic_check_required optimization claim %q requires normal_build_check",
				prefix,
				row.Claim,
			),
		)
	}
	if memoryfacts.BareBoundsCheckEliminatedClaim(row.Claim) {
		issues = append(
			issues,
			fmt.Sprintf(
				("%s: bounds_check_eliminated requires compiler-owned proof id; "+
					"use bounds_check_removed_with_proof_id"),
				prefix,
			),
		)
	}
	if memoryfacts.UnsafeVerifiedRootDisallowedClaim(
		row.ProvenanceClass,
		row.UnsafeClass,
		row.Claim,
	) {
		issues = append(
			issues,
			fmt.Sprintf(
				"%s: unsafe_verified_root cannot claim %q without bounded raw metadata",
				prefix,
				row.Claim,
			),
		)
	}
	if memoryfacts.UnsafeCheckedDisallowedClaim(
		row.ProvenanceClass,
		row.UnsafeClass,
		row.Claim,
	) {
		issues = append(
			issues,
			fmt.Sprintf(
				"%s: unsafe_checked cannot claim %q outside checked runtime/bounds evidence",
				prefix,
				row.Claim,
			),
		)
	}
	if memoryfacts.CapMemDisallowedProofClaim(
		row.Claim,
		row.ValidatorName,
		row.Reason,
	) {
		issues = append(
			issues,
			fmt.Sprintf(
				("%s: cap.mem authorization cannot claim %q; cap.mem authorizes "+
					"raw operations only and does not prove pointer validity, bounds, "+
					"ownership, noalias, or safe provenance"),
				prefix,
				row.Claim,
			),
		)
	}
	if row.ClaimLevel == "validated" &&
		memoryfacts.UnsafeExternalRootTrustedStorage(
			row.ProvenanceClass,
			row.UnsafeClass,
			row.PlannedStorage,
			row.ActualLoweringStorage,
		) {
		issues = append(
			issues,
			fmt.Sprintf(
				"%s: unsafe/external root %s/%s cannot validate trusted storage lowering %q/%q",
				prefix,
				row.ProvenanceClass,
				row.UnsafeClass,
				row.PlannedStorage,
				row.ActualLoweringStorage,
			),
		)
	}
	if row.ClaimLevel == "validated" && strings.Contains(row.Claim, "no_alias") &&
		!validatedNoAliasState(row.AliasState) {
		issues = append(
			issues,
			fmt.Sprintf(
				"%s: validated no_alias requires unique or mutable_exclusive alias_state, got %q",
				prefix,
				row.AliasState,
			),
		)
	}
	if row.ParamIndex != nil && *row.ParamIndex < 0 {
		issues = append(
			issues,
			fmt.Sprintf("%s: negative param_index %d", prefix, *row.ParamIndex),
		)
	}
	issues = append(issues, validateRowStorage(index, row)...)
	if memoryfacts.RowRequiresArtifact(
		row.PlannedStorage,
		row.ActualLoweringStorage,
		row.Claim,
	) &&
		row.LoweredArtifactID == "" {
		issues = append(
			issues,
			prefix+": storage/lowering claim requires lowered_artifact_id",
		)
	}
	if row.ClaimLevel == "validated" &&
		memoryfacts.ValidatedTrustedStorageHeapFallback(
			row.PlannedStorage,
			row.ActualLoweringStorage,
		) {
		issues = append(
			issues,
			fmt.Sprintf(
				"%s: validated %s claim cannot lower as Heap",
				prefix,
				row.PlannedStorage,
			),
		)
	}
	if row.ClaimLevel == "validated" &&
		memoryfacts.RuntimeProofRequiredStorage(
			row.PlannedStorage,
			row.ActualLoweringStorage,
		) {
		issues = append(
			issues,
			fmt.Sprintf(
				"%s: validated runtime boundary storage %q/%q requires production runtime proof",
				prefix,
				row.PlannedStorage,
				row.ActualLoweringStorage,
			),
		)
	}
	return issues
}

func validateRowStorage(index int, row memoryReportRow) []string {
	prefix := fmt.Sprintf("row %d", index)
	var issues []string
	if (row.PlannedStorage == "") != (row.ActualLoweringStorage == "") {
		issues = append(
			issues,
			prefix+": planned_storage and actual_lowering_storage must be present together",
		)
	}
	if row.PlannedStorage != "" && !knownStorage(row.PlannedStorage) {
		issues = append(
			issues,
			fmt.Sprintf("%s: unknown planned_storage %q", prefix, row.PlannedStorage),
		)
	}
	if row.ActualLoweringStorage != "" && !knownStorage(row.ActualLoweringStorage) {
		issues = append(
			issues,
			fmt.Sprintf(
				"%s: unknown actual_lowering_storage %q",
				prefix,
				row.ActualLoweringStorage,
			),
		)
	}
	return issues
}

func boundsTypedProofClaim(claim string) bool {
	return claim == "bounds_proof_id" || claim == "bounds_check_removed_with_proof_id"
}

func missingTypedProofFields(
	proofID string,
	proofKind string,
	subjectBaseID string,
	indexValueID string,
	operation string,
	proofRange string,
) []string {
	var missing []string
	if strings.TrimSpace(proofID) == "" {
		missing = append(missing, "proof_id")
	}
	if strings.TrimSpace(proofKind) == "" {
		missing = append(missing, "proof_kind")
	}
	if strings.TrimSpace(subjectBaseID) == "" {
		missing = append(missing, "proof_subject_base_id")
	}
	if strings.TrimSpace(indexValueID) == "" {
		missing = append(missing, "proof_index_value_id")
	}
	if strings.TrimSpace(operation) == "" {
		missing = append(missing, "proof_operation")
	}
	if strings.TrimSpace(proofRange) == "" {
		missing = append(missing, "proof_range")
	}
	return missing
}

func knownSourceStage(value string) bool {
	return memoryfacts.KnownSourceStage(value)
}

func knownProvenance(value string) bool {
	return memoryfacts.KnownProvenanceClass(value)
}

func safeProvenance(value string) bool {
	return memoryfacts.SafeProvenanceClass(value)
}

func unsafeUnknownRow(row memoryReportRow) bool {
	return memoryfacts.UnsafeUnknownRow(row.ProvenanceClass, row.UnsafeClass)
}

func claimRequiresParentFactID(claim string) bool {
	return memoryfacts.ClaimRequiresParentFactID(claim)
}

func knownCostClass(value string) bool {
	return memoryfacts.KnownCostClass(value)
}

func knownReportClaim(value string) bool {
	return memoryfacts.KnownReportClaim(value)
}

func knownStorage(value string) bool {
	return memoryfacts.KnownStorageClass(value)
}

func knownAliasState(value string) bool {
	return memoryfacts.KnownAliasState(value)
}

func validatedNoAliasState(value string) bool {
	return memoryfacts.ValidatedNoAliasState(value)
}

func knownUnsafe(value string) bool {
	return memoryfacts.KnownUnsafeClass(value)
}

func knownClaimLevel(value string) bool {
	return memoryfacts.KnownClaimLevel(value)
}

func knownValidatorStatus(value string) bool {
	return memoryfacts.KnownValidatorStatus(value)
}

func islandBackedReportRow(row memoryReportRow) bool {
	return strings.TrimSpace(row.IslandID) != "" ||
		row.PlannedStorage == string(memoryfacts.StorageExplicitIsland) ||
		row.ActualLoweringStorage == string(memoryfacts.StorageExplicitIsland)
}
