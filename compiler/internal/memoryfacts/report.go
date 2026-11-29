package memoryfacts

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"sort"
	"strconv"
	"strings"
	"unicode/utf8"
)

const ReportSchemaV2 = "tetra.memory-report.v2"

const (
	ReportBudgetFinite             = "finite"
	ReportBudgetUnlimited          = "unlimited"
	reportMaxExactJSONInt          = uint64(1<<53 - 1)
	reportTaskBudgetBytesV2        = uint64(16 * 1024 * 1024)
	reportActorBudgetBytesV2       = uint64(8_650_752)
	reportRequestBudgetBytesV2     = uint64(1024 * 1024)
	reportIslandCapacityMaxBytesV2 = uint64(2_147_483_631)
)

type Report struct {
	BudgetRollup    ReportBudgetRollup    `json:"budget_rollup"`
	DomainSummaries []ReportDomainSummary `json:"domain_summaries"`
	Rows            []ReportRow           `json:"rows"`
	SchemaVersion   string                `json:"schema_version"`
}

type ReportDomainSummary struct {
	BudgetBytes   uint64     `json:"budget_bytes"`
	BudgetMode    string     `json:"budget_mode"`
	DomainID      string     `json:"domain_id"`
	DomainKind    DomainKind `json:"domain_kind"`
	DomainOwnerID string     `json:"domain_owner_id"`
	RowCount      int        `json:"row_count"`
}

type ReportBudgetRollup struct {
	FiniteBudgetBytesSum uint64 `json:"finite_budget_bytes_sum"`
	UnlimitedDomainCount uint64 `json:"unlimited_domain_count"`
}

type ReportRow struct {
	ProgramID                   string          `json:"program_id,omitempty"`
	FunctionID                  string          `json:"function_id,omitempty"`
	ContractSchema              string          `json:"contract_schema,omitempty"`
	ContractDigest              string          `json:"contract_digest,omitempty"`
	ValueID                     string          `json:"value_id,omitempty"`
	IslandID                    string          `json:"island_id,omitempty"`
	Epoch                       int             `json:"epoch,omitempty"`
	BaseID                      string          `json:"base_id,omitempty"`
	SiteID                      string          `json:"site_id,omitempty"`
	SourceSpan                  string          `json:"source_span,omitempty"`
	SourceFactID                FactID          `json:"source_fact_id,omitempty"`
	ParentFactID                FactID          `json:"parent_fact_id,omitempty"`
	LoweredArtifactID           string          `json:"lowered_artifact_id,omitempty"`
	SourceStage                 SourceStage     `json:"source_stage,omitempty"`
	Claim                       string          `json:"claim,omitempty"`
	ClaimLevel                  ClaimLevel      `json:"claim_level,omitempty"`
	ProvenanceClass             ProvenanceClass `json:"provenance_class,omitempty"`
	OwnerID                     string          `json:"owner_id,omitempty"`
	DomainKind                  DomainKind      `json:"domain_kind,omitempty"`
	DomainID                    string          `json:"domain_id,omitempty"`
	DomainOwnerID               string          `json:"domain_owner_id,omitempty"`
	BudgetMode                  string          `json:"budget_mode,omitempty"`
	BudgetBytes                 *uint64         `json:"budget_bytes,omitempty"`
	TransferKind                TransferKind    `json:"transfer_kind,omitempty"`
	TransferProofID             string          `json:"transfer_proof_id,omitempty"`
	SourceConsumed              bool            `json:"source_consumed,omitempty"`
	LiveBorrowCrossing          bool            `json:"live_borrow_crossing,omitempty"`
	DestinationActive           bool            `json:"destination_active,omitempty"`
	ParamIndex                  *int            `json:"param_index,omitempty"`
	ParamPath                   string          `json:"param_path,omitempty"`
	BorrowState                 BorrowState     `json:"borrow_state,omitempty"`
	EscapeState                 EscapeState     `json:"escape_state,omitempty"`
	AliasState                  AliasState      `json:"alias_state,omitempty"`
	UnsafeClass                 UnsafeClass     `json:"unsafe_class,omitempty"`
	AllocationSiteID            string          `json:"allocation_site_id,omitempty"`
	ReleaseDescriptorID         string          `json:"release_descriptor_id,omitempty"`
	ReleaseBindingID            string          `json:"release_binding_id,omitempty"`
	ReleaseBindingDigest        string          `json:"release_binding_digest,omitempty"`
	ReleaseValueID              string          `json:"release_value_id,omitempty"`
	ReleaseBirthID              string          `json:"release_birth_id,omitempty"`
	ReleaseAction               string          `json:"release_action,omitempty"`
	ReleaseUseRole              string          `json:"release_use_role,omitempty"`
	ReleaseGuardIDs             []string        `json:"release_guard_ids,omitempty"`
	ReleaseLeafPath             string          `json:"release_leaf_path,omitempty"`
	ReleaseTokenValueID         string          `json:"release_token_value_id,omitempty"`
	ReleaseTokenOrdinal         *uint32         `json:"release_token_ordinal,omitempty"`
	ReleaseAllocationKind       string          `json:"release_allocation_kind,omitempty"`
	ReleaseAllocationValueID    string          `json:"release_allocation_value_id,omitempty"`
	ReleaseDropFlagID           string          `json:"release_drop_flag_id,omitempty"`
	ReleaseDropFlagMode         string          `json:"release_drop_flag_mode,omitempty"`
	ReleaseDropFlagStateValueID string          `json:"release_drop_flag_state_value_id,omitempty"`
	ReleaseDropFlagWordIndex    *uint32         `json:"release_drop_flag_word_index,omitempty"`
	ReleaseDropFlagBitIndex     *uint8          `json:"release_drop_flag_bit_index,omitempty"`
	EarlyReleaseSafe            bool            `json:"early_release_safe,omitempty"`
	PlannedStorage              StorageClass    `json:"planned_storage,omitempty"`
	ActualLoweringStorage       StorageClass    `json:"actual_lowering_storage,omitempty"`
	ProofID                     string          `json:"proof_id,omitempty"`
	ProofKind                   string          `json:"proof_kind,omitempty"`
	ProofSubjectBaseID          string          `json:"proof_subject_base_id,omitempty"`
	ProofIndexValueID           string          `json:"proof_index_value_id,omitempty"`
	ProofOperation              string          `json:"proof_operation,omitempty"`
	ProofRange                  string          `json:"proof_range,omitempty"`
	ValidatorName               string          `json:"validator_name,omitempty"`
	ValidatorStatus             ValidatorStatus `json:"validator_status,omitempty"`
	CostClass                   CostClass       `json:"cost_class,omitempty"`
	NormalBuildCheck            bool            `json:"normal_build_check,omitempty"`
	Reason                      string          `json:"reason,omitempty"`
}

func BuildReportFromGraph(graph *Graph) Report {
	report := Report{SchemaVersion: ReportSchemaV2, Rows: []ReportRow{}}
	if graph == nil {
		populateReportDomainProjection(&report)
		return report
	}
	for _, fact := range graph.Facts() {
		report.Rows = append(report.Rows, rowFromFact(fact))
	}
	sortReportRows(report.Rows)
	populateReportDomainProjection(&report)
	return report
}

func ValidateReportJSON(raw []byte) error {
	if err := validateReportJSONTokens(raw); err != nil {
		return err
	}
	var report Report
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&report); err != nil {
		return err
	}
	if err := decoder.Decode(&struct{}{}); err != io.EOF {
		if err == nil {
			return errors.New("trailing data after memory report JSON")
		}
		return fmt.Errorf("trailing data after memory report JSON: %w", err)
	}
	if err := ValidateReport(report); err != nil {
		return err
	}
	canonical, err := MarshalReportCanonical(report)
	if err != nil {
		return err
	}
	if !bytes.Equal(raw, canonical) {
		return errors.New("memory report is not exact canonical LF-terminated JSON")
	}
	return nil
}

func validateReportJSONTokens(raw []byte) error {
	if len(raw) == 0 || !utf8.Valid(raw) {
		return errors.New("memory report must be nonempty valid UTF-8 JSON")
	}
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.UseNumber()
	if err := validateReportJSONValue(decoder); err != nil {
		return err
	}
	if _, err := decoder.Token(); err != io.EOF {
		if err == nil {
			return errors.New("trailing data after memory report JSON")
		}
		return fmt.Errorf("trailing data after memory report JSON: %w", err)
	}
	return nil
}

func validateReportJSONValue(decoder *json.Decoder) error {
	token, err := decoder.Token()
	if err != nil {
		return err
	}
	switch value := token.(type) {
	case json.Number:
		text := value.String()
		if text == "" || strings.ContainsAny(text, "-.eE") ||
			(len(text) > 1 && text[0] == '0') {
			return fmt.Errorf("memory report number %q is not a canonical nonnegative integer", text)
		}
		parsed, err := strconv.ParseUint(text, 10, 64)
		if err != nil || parsed > reportMaxExactJSONInt {
			return fmt.Errorf("memory report number %q exceeds exact JSON integer range", text)
		}
	case json.Delim:
		switch value {
		case '[':
			for decoder.More() {
				if err := validateReportJSONValue(decoder); err != nil {
					return err
				}
			}
			closing, err := decoder.Token()
			if err != nil || closing != json.Delim(']') {
				return fmt.Errorf("invalid memory report array: %w", err)
			}
		case '{':
			seen := map[string]bool{}
			for decoder.More() {
				keyToken, err := decoder.Token()
				if err != nil {
					return err
				}
				key, ok := keyToken.(string)
				if !ok {
					return errors.New("memory report object key is not a string")
				}
				if seen[key] {
					return fmt.Errorf("memory report contains duplicate key %q", key)
				}
				seen[key] = true
				if err := validateReportJSONValue(decoder); err != nil {
					return err
				}
			}
			closing, err := decoder.Token()
			if err != nil || closing != json.Delim('}') {
				return fmt.Errorf("invalid memory report object: %w", err)
			}
		default:
			return fmt.Errorf("unexpected memory report delimiter %q", value)
		}
	}
	return nil
}

// MarshalReportCanonical emits the exact report-v2 wire form. Object keys are
// lexicographic, arrays retain their validated order, and one LF terminates the
// compact UTF-8 JSON document.
func MarshalReportCanonical(report Report) ([]byte, error) {
	if err := ValidateReport(report); err != nil {
		return nil, err
	}
	intermediate, err := json.Marshal(report)
	if err != nil {
		return nil, err
	}
	decoder := json.NewDecoder(bytes.NewReader(intermediate))
	decoder.UseNumber()
	var generic any
	if err := decoder.Decode(&generic); err != nil {
		return nil, err
	}
	var output bytes.Buffer
	encoder := json.NewEncoder(&output)
	encoder.SetEscapeHTML(false)
	if err := encoder.Encode(generic); err != nil {
		return nil, err
	}
	return output.Bytes(), nil
}

func ValidateReport(report Report) error {
	var issues []string
	if report.SchemaVersion != ReportSchemaV2 {
		issues = append(
			issues,
			fmt.Sprintf(
				"schema_version is %q, want %q",
				report.SchemaVersion,
				ReportSchemaV2,
			),
		)
	}
	if report.Rows == nil {
		issues = append(issues, "rows must be a present JSON array")
	}
	if report.DomainSummaries == nil {
		issues = append(issues, "domain_summaries must be a present JSON array")
	}
	if len(report.Rows) == 0 {
		issues = append(issues, "rows are required")
	}
	for i, row := range report.Rows {
		issues = append(issues, validateReportRow(i, row)...)
	}
	expectedSummaries, expectedRollup, projectionErr := reportDomainProjection(report.Rows)
	if projectionErr != nil {
		issues = append(issues, projectionErr.Error())
	}
	issues = append(
		issues,
		validateReportDomainProjection(
			report.DomainSummaries,
			report.BudgetRollup,
			expectedSummaries,
			expectedRollup,
		)...,
	)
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
	seenFactIDs := map[FactID]int{}
	for i, row := range report.Rows {
		sourceFactID := FactID(strings.TrimSpace(string(row.SourceFactID)))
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

func sortReportRows(rows []ReportRow) {
	sort.SliceStable(rows, func(i, j int) bool {
		return compareReportRows(rows[i], rows[j]) < 0
	})
}

func firstNonDeterministicReportRow(
	rows []ReportRow,
) (int, ReportRow, ReportRow, bool) {
	for i := 1; i < len(rows); i++ {
		if compareReportRows(rows[i-1], rows[i]) > 0 {
			return i, rows[i-1], rows[i], true
		}
	}
	return 0, ReportRow{}, ReportRow{}, false
}

func compareReportRows(a ReportRow, b ReportRow) int {
	for _, pair := range []struct {
		a string
		b string
	}{
		{string(a.SourceFactID), string(b.SourceFactID)},
		{a.ProgramID, b.ProgramID},
		{a.FunctionID, b.FunctionID},
		{a.IslandID, b.IslandID},
		{fmt.Sprintf("%010d", a.Epoch), fmt.Sprintf("%010d", b.Epoch)},
		{a.BaseID, b.BaseID},
		{a.ProofID, b.ProofID},
		{a.SiteID, b.SiteID},
		{a.ValueID, b.ValueID},
		{a.Claim, b.Claim},
		{string(a.SourceStage), string(b.SourceStage)},
		{string(a.ParentFactID), string(b.ParentFactID)},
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

func ValidateReportProjection(graph *Graph, report Report) error {
	var issues []string
	if graph == nil {
		issues = append(issues, "graph is required")
	} else if err := graph.Validate(); err != nil {
		issues = append(issues, "graph validation failed: "+err.Error())
	}
	if err := ValidateReport(report); err != nil {
		issues = append(issues, err.Error())
	}
	expectedRows := map[FactID]ReportRow{}
	if graph != nil {
		for _, fact := range graph.Facts() {
			expectedRows[fact.ID] = rowFromFact(fact)
		}
	}
	seenRows := map[FactID]bool{}
	for index, row := range report.Rows {
		sourceFactID := FactID(strings.TrimSpace(string(row.SourceFactID)))
		if sourceFactID == "" {
			continue
		}
		expected, ok := expectedRows[sourceFactID]
		if !ok {
			issues = append(
				issues,
				fmt.Sprintf(
					"row %d: unknown source_fact_id %q in MemoryFactGraph",
					index,
					sourceFactID,
				),
			)
			continue
		}
		seenRows[sourceFactID] = true
		issues = append(issues, validateReportProjectionRow(index, row, expected)...)
	}
	for _, fact := range graphFactsOrNil(graph) {
		if !seenRows[fact.ID] {
			issues = append(
				issues,
				fmt.Sprintf("missing report row for source_fact_id %q", fact.ID),
			)
		}
	}
	if len(issues) > 0 {
		return errors.New(strings.Join(issues, "; "))
	}
	return nil
}

func rowFromFact(fact Fact) ReportRow {
	level := ClaimEvidenceOnly
	status := ValidatorNotRun
	if isConservativeUnknownFact(fact) {
		level = ClaimConservative
		status = ValidatorNotApplicable
	}
	if fact.ValidationState == ValidationPass {
		level = ClaimValidated
		status = ValidatorPass
	}
	if fact.ValidationState == ValidationFail ||
		fact.ValidationState == ValidationInvalidated {
		level = ClaimRejected
		status = ValidatorFail
	}
	budgetMode, budgetBytes := reportBudgetForFact(fact)
	return ReportRow{
		ProgramID:                   fact.ProgramID,
		FunctionID:                  fact.FunctionID,
		ContractSchema:              fact.ContractSchema,
		ContractDigest:              fact.ContractDigest,
		ValueID:                     fact.ValueID,
		IslandID:                    fact.IslandID,
		Epoch:                       fact.Epoch,
		BaseID:                      fact.BaseID,
		SiteID:                      fact.SiteID,
		SourceSpan:                  fact.SourceSpan,
		SourceFactID:                fact.ID,
		ParentFactID:                fact.ParentFactID,
		LoweredArtifactID:           fact.LoweredArtifactID,
		SourceStage:                 fact.SourceStage,
		Claim:                       fact.Claim,
		ClaimLevel:                  level,
		ProvenanceClass:             fact.ProvenanceClass,
		OwnerID:                     fact.OwnerID,
		DomainKind:                  fact.DomainKind,
		DomainID:                    fact.DomainID,
		DomainOwnerID:               fact.DomainOwnerID,
		BudgetMode:                  budgetMode,
		BudgetBytes:                 budgetBytes,
		TransferKind:                fact.TransferKind,
		TransferProofID:             fact.TransferProofID,
		SourceConsumed:              fact.SourceConsumed,
		LiveBorrowCrossing:          fact.LiveBorrowCrossing,
		DestinationActive:           fact.DestinationActive,
		ParamIndex:                  fact.ParamIndex,
		ParamPath:                   fact.ParamPath,
		BorrowState:                 fact.BorrowState,
		EscapeState:                 fact.EscapeState,
		AliasState:                  fact.AliasState,
		UnsafeClass:                 fact.UnsafeClass,
		AllocationSiteID:            fact.AllocationSiteID,
		ReleaseDescriptorID:         fact.ReleaseDescriptorID,
		ReleaseBindingID:            fact.ReleaseBindingID,
		ReleaseBindingDigest:        fact.ReleaseBindingDigest,
		ReleaseValueID:              fact.ReleaseValueID,
		ReleaseBirthID:              fact.ReleaseBirthID,
		ReleaseAction:               fact.ReleaseAction,
		ReleaseUseRole:              fact.ReleaseUseRole,
		ReleaseGuardIDs:             append([]string(nil), fact.ReleaseGuardIDs...),
		ReleaseLeafPath:             fact.ReleaseLeafPath,
		ReleaseTokenValueID:         fact.ReleaseTokenValueID,
		ReleaseTokenOrdinal:         cloneOptionalUint32(fact.ReleaseTokenOrdinal),
		ReleaseAllocationKind:       fact.ReleaseAllocationKind,
		ReleaseAllocationValueID:    fact.ReleaseAllocationValueID,
		ReleaseDropFlagID:           fact.ReleaseDropFlagID,
		ReleaseDropFlagMode:         fact.ReleaseDropFlagMode,
		ReleaseDropFlagStateValueID: fact.ReleaseDropFlagStateValueID,
		ReleaseDropFlagWordIndex:    cloneOptionalUint32(fact.ReleaseDropFlagWordIndex),
		ReleaseDropFlagBitIndex:     cloneOptionalUint8(fact.ReleaseDropFlagBitIndex),
		EarlyReleaseSafe:            fact.EarlyReleaseSafe,
		PlannedStorage:              fact.StoragePlan,
		ActualLoweringStorage:       fact.ActualLoweringStorage,
		ProofID:                     fact.ProofID,
		ProofKind:                   fact.ProofKind,
		ProofSubjectBaseID:          fact.ProofSubjectBaseID,
		ProofIndexValueID:           fact.ProofIndexValueID,
		ProofOperation:              fact.ProofOperation,
		ProofRange:                  fact.ProofRange,
		ValidatorName:               fact.ValidatorName,
		ValidatorStatus:             status,
		CostClass:                   fact.CostClass,
		NormalBuildCheck:            fact.NormalBuildCheck,
		Reason:                      fact.Reason,
	}
}

func reportBudgetForFact(fact Fact) (string, *uint64) {
	if strings.TrimSpace(fact.DomainID) == "" {
		return "", nil
	}
	mode := strings.TrimSpace(fact.BudgetMode)
	if fact.BudgetBytes == nil {
		return mode, nil
	}
	return mode, optionalReportUint64(*fact.BudgetBytes)
}

func optionalReportUint64(value uint64) *uint64 {
	copy := value
	return &copy
}

func populateReportDomainProjection(report *Report) {
	if report == nil {
		return
	}
	summaries, rollup, _ := reportDomainProjection(report.Rows)
	report.DomainSummaries = summaries
	report.BudgetRollup = rollup
}

func reportDomainProjection(
	rows []ReportRow,
) ([]ReportDomainSummary, ReportBudgetRollup, error) {
	summaries := map[string]ReportDomainSummary{
		"domain:process": {
			DomainID:      "domain:process",
			DomainKind:    DomainProcess,
			DomainOwnerID: "current",
			BudgetMode:    ReportBudgetUnlimited,
			BudgetBytes:   0,
		},
	}
	var issues []string
	for index, row := range rows {
		domainID := strings.TrimSpace(row.DomainID)
		if domainID == "" {
			continue
		}
		if row.BudgetBytes == nil {
			issues = append(issues, fmt.Sprintf("row %d: domain budget is absent", index))
			continue
		}
		candidate := ReportDomainSummary{
			BudgetBytes:   *row.BudgetBytes,
			BudgetMode:    row.BudgetMode,
			DomainID:      domainID,
			DomainKind:    row.DomainKind,
			DomainOwnerID: row.DomainOwnerID,
			RowCount:      1,
		}
		if domainID == "domain:process" {
			candidate.DomainKind = DomainProcess
			candidate.DomainOwnerID = "current"
		}
		current, exists := summaries[domainID]
		if !exists {
			summaries[domainID] = candidate
			continue
		}
		if current.DomainKind != candidate.DomainKind ||
			current.DomainOwnerID != candidate.DomainOwnerID ||
			current.BudgetMode != candidate.BudgetMode ||
			current.BudgetBytes != candidate.BudgetBytes {
			issues = append(
				issues,
				fmt.Sprintf("row %d: domain %q identity or budget drift", index, domainID),
			)
			continue
		}
		current.RowCount++
		summaries[domainID] = current
	}
	ids := make([]string, 0, len(summaries))
	for id := range summaries {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	out := make([]ReportDomainSummary, 0, len(ids))
	var rollup ReportBudgetRollup
	for _, id := range ids {
		summary := summaries[id]
		out = append(out, summary)
		switch summary.BudgetMode {
		case ReportBudgetUnlimited:
			rollup.UnlimitedDomainCount++
		case ReportBudgetFinite:
			if rollup.FiniteBudgetBytesSum > reportMaxExactJSONInt ||
				summary.BudgetBytes > reportMaxExactJSONInt-rollup.FiniteBudgetBytesSum {
				issues = append(issues, "finite domain budget rollup overflows exact JSON range")
				continue
			}
			rollup.FiniteBudgetBytesSum += summary.BudgetBytes
		}
	}
	if len(issues) > 0 {
		return out, rollup, errors.New(strings.Join(issues, "; "))
	}
	return out, rollup, nil
}

func validateReportDomainProjection(
	gotSummaries []ReportDomainSummary,
	gotRollup ReportBudgetRollup,
	wantSummaries []ReportDomainSummary,
	wantRollup ReportBudgetRollup,
) []string {
	var issues []string
	if len(gotSummaries) != len(wantSummaries) {
		issues = append(
			issues,
			fmt.Sprintf(
				"domain_summaries count is %d, want %d",
				len(gotSummaries),
				len(wantSummaries),
			),
		)
	} else {
		for index := range wantSummaries {
			if gotSummaries[index] != wantSummaries[index] {
				issues = append(
					issues,
					fmt.Sprintf(
						"domain_summaries[%d] mismatch got %+v want %+v",
						index,
						gotSummaries[index],
						wantSummaries[index],
					),
				)
			}
		}
	}
	if gotRollup != wantRollup {
		issues = append(
			issues,
			fmt.Sprintf("budget_rollup mismatch got %+v want %+v", gotRollup, wantRollup),
		)
	}
	return issues
}

func graphFactsOrNil(graph *Graph) []Fact {
	if graph == nil {
		return nil
	}
	return graph.Facts()
}

func validateReportProjectionRow(
	index int,
	row ReportRow,
	expected ReportRow,
) []string {
	var issues []string
	issues = appendProjectionMismatch(
		issues,
		index,
		"program_id",
		row.ProgramID,
		expected.ProgramID,
	)
	issues = appendProjectionMismatch(
		issues,
		index,
		"function_id",
		row.FunctionID,
		expected.FunctionID,
	)
	issues = appendProjectionMismatch(
		issues,
		index,
		"contract_schema",
		row.ContractSchema,
		expected.ContractSchema,
	)
	issues = appendProjectionMismatch(
		issues,
		index,
		"contract_digest",
		row.ContractDigest,
		expected.ContractDigest,
	)
	issues = appendProjectionMismatch(
		issues,
		index,
		"value_id",
		row.ValueID,
		expected.ValueID,
	)
	issues = appendProjectionMismatch(
		issues,
		index,
		"island_id",
		row.IslandID,
		expected.IslandID,
	)
	issues = appendProjectionMismatch(issues, index, "epoch", row.Epoch, expected.Epoch)
	issues = appendProjectionMismatch(
		issues,
		index,
		"base_id",
		row.BaseID,
		expected.BaseID,
	)
	issues = appendProjectionMismatch(
		issues,
		index,
		"site_id",
		row.SiteID,
		expected.SiteID,
	)
	issues = appendProjectionMismatch(
		issues,
		index,
		"source_span",
		row.SourceSpan,
		expected.SourceSpan,
	)
	issues = appendProjectionMismatch(
		issues,
		index,
		"source_fact_id",
		row.SourceFactID,
		expected.SourceFactID,
	)
	issues = appendProjectionMismatch(
		issues,
		index,
		"parent_fact_id",
		row.ParentFactID,
		expected.ParentFactID,
	)
	issues = appendProjectionMismatch(
		issues,
		index,
		"lowered_artifact_id",
		row.LoweredArtifactID,
		expected.LoweredArtifactID,
	)
	issues = appendProjectionMismatch(
		issues,
		index,
		"source_stage",
		row.SourceStage,
		expected.SourceStage,
	)
	issues = appendProjectionMismatch(issues, index, "claim", row.Claim, expected.Claim)
	issues = appendProjectionMismatch(
		issues,
		index,
		"claim_level",
		row.ClaimLevel,
		expected.ClaimLevel,
	)
	issues = appendProjectionMismatch(
		issues,
		index,
		"provenance_class",
		row.ProvenanceClass,
		expected.ProvenanceClass,
	)
	issues = appendProjectionMismatch(
		issues,
		index,
		"owner_id",
		row.OwnerID,
		expected.OwnerID,
	)
	issues = appendProjectionMismatch(
		issues,
		index,
		"domain_kind",
		row.DomainKind,
		expected.DomainKind,
	)
	issues = appendProjectionMismatch(
		issues,
		index,
		"domain_id",
		row.DomainID,
		expected.DomainID,
	)
	issues = appendProjectionMismatch(
		issues,
		index,
		"domain_owner_id",
		row.DomainOwnerID,
		expected.DomainOwnerID,
	)
	issues = appendProjectionMismatch(
		issues,
		index,
		"budget_mode",
		row.BudgetMode,
		expected.BudgetMode,
	)
	if !sameOptionalUint64(row.BudgetBytes, expected.BudgetBytes) {
		issues = append(
			issues,
			fmt.Sprintf("row %d: budget_bytes projection mismatch", index),
		)
	}
	issues = appendProjectionMismatch(
		issues,
		index,
		"transfer_kind",
		row.TransferKind,
		expected.TransferKind,
	)
	issues = appendProjectionMismatch(
		issues,
		index,
		"transfer_proof_id",
		row.TransferProofID,
		expected.TransferProofID,
	)
	issues = appendProjectionMismatch(
		issues,
		index,
		"source_consumed",
		row.SourceConsumed,
		expected.SourceConsumed,
	)
	issues = appendProjectionMismatch(
		issues,
		index,
		"live_borrow_crossing",
		row.LiveBorrowCrossing,
		expected.LiveBorrowCrossing,
	)
	issues = appendProjectionMismatch(
		issues,
		index,
		"destination_active",
		row.DestinationActive,
		expected.DestinationActive,
	)
	if !sameOptionalInt(row.ParamIndex, expected.ParamIndex) {
		issues = append(
			issues,
			fmt.Sprintf(
				"row %d: param_index projection mismatch got %v want %v",
				index,
				optionalIntValue(row.ParamIndex),
				optionalIntValue(expected.ParamIndex),
			),
		)
	}
	issues = appendProjectionMismatch(
		issues,
		index,
		"param_path",
		row.ParamPath,
		expected.ParamPath,
	)
	issues = appendProjectionMismatch(
		issues,
		index,
		"borrow_state",
		row.BorrowState,
		expected.BorrowState,
	)
	issues = appendProjectionMismatch(
		issues,
		index,
		"escape_state",
		row.EscapeState,
		expected.EscapeState,
	)
	issues = appendProjectionMismatch(
		issues,
		index,
		"alias_state",
		row.AliasState,
		expected.AliasState,
	)
	issues = appendProjectionMismatch(
		issues,
		index,
		"unsafe_class",
		row.UnsafeClass,
		expected.UnsafeClass,
	)
	issues = appendProjectionMismatch(
		issues,
		index,
		"allocation_site_id",
		row.AllocationSiteID,
		expected.AllocationSiteID,
	)
	issues = appendProjectionMismatch(
		issues,
		index,
		"release_descriptor_id",
		row.ReleaseDescriptorID,
		expected.ReleaseDescriptorID,
	)
	issues = appendProjectionMismatch(
		issues,
		index,
		"release_binding_id",
		row.ReleaseBindingID,
		expected.ReleaseBindingID,
	)
	issues = appendProjectionMismatch(
		issues,
		index,
		"release_binding_digest",
		row.ReleaseBindingDigest,
		expected.ReleaseBindingDigest,
	)
	issues = appendProjectionMismatch(
		issues,
		index,
		"release_value_id",
		row.ReleaseValueID,
		expected.ReleaseValueID,
	)
	issues = appendProjectionMismatch(
		issues,
		index,
		"release_birth_id",
		row.ReleaseBirthID,
		expected.ReleaseBirthID,
	)
	issues = appendProjectionMismatch(
		issues,
		index,
		"release_action",
		row.ReleaseAction,
		expected.ReleaseAction,
	)
	issues = appendProjectionMismatch(
		issues,
		index,
		"release_use_role",
		row.ReleaseUseRole,
		expected.ReleaseUseRole,
	)
	if !sameStrings(row.ReleaseGuardIDs, expected.ReleaseGuardIDs) {
		issues = append(issues, fmt.Sprintf(
			"row %d: release_guard_ids projection mismatch got %v want %v",
			index,
			row.ReleaseGuardIDs,
			expected.ReleaseGuardIDs,
		))
	}
	issues = appendProjectionMismatch(
		issues,
		index,
		"release_leaf_path",
		row.ReleaseLeafPath,
		expected.ReleaseLeafPath,
	)
	issues = appendProjectionMismatch(
		issues,
		index,
		"release_token_value_id",
		row.ReleaseTokenValueID,
		expected.ReleaseTokenValueID,
	)
	if !sameOptionalUint32(row.ReleaseTokenOrdinal, expected.ReleaseTokenOrdinal) {
		issues = append(issues, fmt.Sprintf(
			"row %d: release_token_ordinal projection mismatch",
			index,
		))
	}
	issues = appendProjectionMismatch(
		issues,
		index,
		"release_allocation_kind",
		row.ReleaseAllocationKind,
		expected.ReleaseAllocationKind,
	)
	issues = appendProjectionMismatch(
		issues,
		index,
		"release_allocation_value_id",
		row.ReleaseAllocationValueID,
		expected.ReleaseAllocationValueID,
	)
	issues = appendProjectionMismatch(
		issues,
		index,
		"release_drop_flag_id",
		row.ReleaseDropFlagID,
		expected.ReleaseDropFlagID,
	)
	issues = appendProjectionMismatch(
		issues,
		index,
		"release_drop_flag_mode",
		row.ReleaseDropFlagMode,
		expected.ReleaseDropFlagMode,
	)
	issues = appendProjectionMismatch(
		issues,
		index,
		"release_drop_flag_state_value_id",
		row.ReleaseDropFlagStateValueID,
		expected.ReleaseDropFlagStateValueID,
	)
	if !sameOptionalUint32(
		row.ReleaseDropFlagWordIndex,
		expected.ReleaseDropFlagWordIndex,
	) {
		issues = append(issues, fmt.Sprintf(
			"row %d: release_drop_flag_word_index projection mismatch",
			index,
		))
	}
	if !sameOptionalUint8(
		row.ReleaseDropFlagBitIndex,
		expected.ReleaseDropFlagBitIndex,
	) {
		issues = append(issues, fmt.Sprintf(
			"row %d: release_drop_flag_bit_index projection mismatch",
			index,
		))
	}
	issues = appendProjectionMismatch(
		issues,
		index,
		"early_release_safe",
		row.EarlyReleaseSafe,
		expected.EarlyReleaseSafe,
	)
	issues = appendProjectionMismatch(
		issues,
		index,
		"planned_storage",
		row.PlannedStorage,
		expected.PlannedStorage,
	)
	issues = appendProjectionMismatch(
		issues,
		index,
		"actual_lowering_storage",
		row.ActualLoweringStorage,
		expected.ActualLoweringStorage,
	)
	issues = appendProjectionMismatch(
		issues,
		index,
		"proof_id",
		row.ProofID,
		expected.ProofID,
	)
	issues = appendProjectionMismatch(
		issues,
		index,
		"proof_kind",
		row.ProofKind,
		expected.ProofKind,
	)
	issues = appendProjectionMismatch(
		issues,
		index,
		"proof_subject_base_id",
		row.ProofSubjectBaseID,
		expected.ProofSubjectBaseID,
	)
	issues = appendProjectionMismatch(
		issues,
		index,
		"proof_index_value_id",
		row.ProofIndexValueID,
		expected.ProofIndexValueID,
	)
	issues = appendProjectionMismatch(
		issues,
		index,
		"proof_operation",
		row.ProofOperation,
		expected.ProofOperation,
	)
	issues = appendProjectionMismatch(
		issues,
		index,
		"proof_range",
		row.ProofRange,
		expected.ProofRange,
	)
	issues = appendProjectionMismatch(
		issues,
		index,
		"validator_name",
		row.ValidatorName,
		expected.ValidatorName,
	)
	issues = appendProjectionMismatch(
		issues,
		index,
		"validator_status",
		row.ValidatorStatus,
		expected.ValidatorStatus,
	)
	issues = appendProjectionMismatch(
		issues,
		index,
		"cost_class",
		row.CostClass,
		expected.CostClass,
	)
	issues = appendProjectionMismatch(
		issues,
		index,
		"normal_build_check",
		row.NormalBuildCheck,
		expected.NormalBuildCheck,
	)
	issues = appendProjectionMismatch(
		issues,
		index,
		"reason",
		row.Reason,
		expected.Reason,
	)
	return issues
}

func appendProjectionMismatch[T comparable](
	issues []string,
	index int,
	field string,
	got T,
	want T,
) []string {
	if got != want {
		return append(
			issues,
			fmt.Sprintf(
				"row %d: %s projection mismatch got %v want %v",
				index,
				field,
				got,
				want,
			),
		)
	}
	return issues
}

func sameOptionalInt(got *int, want *int) bool {
	if got == nil || want == nil {
		return got == nil && want == nil
	}
	return *got == *want
}

func sameOptionalUint64(got *uint64, want *uint64) bool {
	if got == nil || want == nil {
		return got == nil && want == nil
	}
	return *got == *want
}

func cloneOptionalUint32(value *uint32) *uint32 {
	if value == nil {
		return nil
	}
	cloned := *value
	return &cloned
}

func cloneOptionalUint8(value *uint8) *uint8 {
	if value == nil {
		return nil
	}
	cloned := *value
	return &cloned
}

func sameOptionalUint32(got *uint32, want *uint32) bool {
	if got == nil || want == nil {
		return got == nil && want == nil
	}
	return *got == *want
}

func sameOptionalUint8(got *uint8, want *uint8) bool {
	if got == nil || want == nil {
		return got == nil && want == nil
	}
	return *got == *want
}

func sameStrings(got []string, want []string) bool {
	if len(got) != len(want) {
		return false
	}
	for index := range got {
		if got[index] != want[index] {
			return false
		}
	}
	return true
}

func optionalIntValue(value *int) any {
	if value == nil {
		return nil
	}
	return *value
}

func isConservativeUnknownFact(fact Fact) bool {
	if fact.ProvenanceClass != ProvenanceUnsafeUnknown &&
		fact.UnsafeClass != UnsafeUnknown {
		return false
	}
	return true
}

func validateReportRow(index int, row ReportRow) []string {
	prefix := fmt.Sprintf("row %d", index)
	var issues []string
	if strings.TrimSpace(string(row.SourceFactID)) == "" {
		issues = append(issues, prefix+": source_fact_id is required")
	}
	if strings.TrimSpace(row.SiteID) == "" {
		issues = append(issues, fmt.Sprintf("%s: site_id is required for source_fact_id %q", prefix, row.SourceFactID))
	}
	if strings.TrimSpace(row.Claim) == "" {
		issues = append(issues, prefix+": claim is required")
	} else if !knownReportClaim(row.Claim) {
		issues = append(issues, fmt.Sprintf("%s: unknown memory report claim %q", prefix, row.Claim))
	} else if err := validateReleaseReportRow(row); err != nil {
		issues = append(issues, prefix+": "+err.Error())
	}
	if !knownSourceStage(row.SourceStage) {
		issues = append(
			issues,
			fmt.Sprintf("%s: unknown source_stage %q", prefix, row.SourceStage),
		)
	}
	if !knownProvenanceClass(row.ProvenanceClass) {
		issues = append(
			issues,
			fmt.Sprintf("%s: unknown provenance_class %q", prefix, row.ProvenanceClass),
		)
	}
	if !knownUnsafeClass(row.UnsafeClass) {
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
	issues = append(issues, validateReportRowBudget(index, row)...)
	if dynamicRawRuntimeCheckCostDisallowed(row.Claim, row.CostClass) {
		issues = append(
			issues,
			fmt.Sprintf(
				"%s: dynamic raw check claim %q must use %s, got %s",
				prefix,
				row.Claim,
				CostDynamicCheckRequired,
				row.CostClass,
			),
		)
	}
	if ZeroCostProvenClaimDisallowed(
		row.Claim,
		string(row.CostClass),
		string(row.ClaimLevel),
		string(row.PlannedStorage),
		string(row.ActualLoweringStorage),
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
	if row.CostClass == CostDynamicCheckRequired && !row.NormalBuildCheck {
		issues = append(
			issues,
			prefix+": dynamic_check_required requires normal_build_check",
		)
	}
	if row.Claim == "protocol_dispatch_report_integrity" {
		if row.CostClass != CostDynamicCheckRequired {
			issues = append(
				issues,
				prefix+": protocol_dispatch_report_integrity requires cost_class dynamic_check_required",
			)
		}
		if !row.NormalBuildCheck {
			issues = append(
				issues,
				prefix+": protocol_dispatch_report_integrity requires normal_build_check",
			)
		}
	}
	if row.ClaimLevel == ClaimValidated && row.ValidatorStatus != ValidatorPass {
		issues = append(
			issues,
			prefix+": validated claim requires validator_status pass",
		)
	}
	if row.ClaimLevel == ClaimValidated &&
		strings.TrimSpace(string(row.SourceFactID)) == "" {
		issues = append(issues, prefix+": validated claim requires source_fact_id")
	}
	if row.ClaimLevel == ClaimValidated && strings.TrimSpace(row.ValidatorName) == "" {
		issues = append(issues, prefix+": validated claim requires validator_name")
	}
	if row.ClaimLevel == ClaimValidated && boundsTypedProofClaim(row.Claim) {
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
	if row.ClaimLevel == ClaimValidated &&
		IslandKernelClaimValidatorMismatch(row.Claim, row.ValidatorName) {
		issues = append(
			issues,
			fmt.Sprintf(
				"%s: validated island claim %q requires validator_name %q",
				prefix,
				row.Claim,
				RequiredIslandKernelClaimValidator(row.Claim),
			),
		)
	}
	if hasSafeProvenanceFromUnsafeUnknown(row.ProvenanceClass, row.UnsafeClass) {
		issues = append(
			issues,
			fmt.Sprintf(
				"%s: %s claim cannot be sourced from unsafe_unknown",
				prefix,
				row.ProvenanceClass,
			),
		)
	}
	if hasUnsafeUnknownClass(row.ProvenanceClass, row.UnsafeClass) &&
		unsafeUnknownOptimizationClaim(row.Claim, row.AliasState) {
		issues = append(
			issues,
			fmt.Sprintf(
				"%s: unsafe_unknown cannot authorize optimization claim %q",
				prefix,
				row.Claim,
			),
		)
	}
	if broadNoAliasClaim(row.Claim) {
		issues = append(
			issues,
			fmt.Sprintf(
				"%s: broad noalias claim %q is outside Memory Ideal v0",
				prefix,
				row.Claim,
			),
		)
	}
	if row.ClaimLevel == ClaimValidated && conservativeNoAliasBoundaryClaim(row.Claim) {
		issues = append(
			issues,
			fmt.Sprintf(
				"%s: conservative noalias boundary claim %q cannot be validated",
				prefix,
				row.Claim,
			),
		)
	}
	if claimRequiresParentFactID(row.Claim) && row.ParentFactID == "" {
		issues = append(
			issues,
			fmt.Sprintf(
				"%s: derived claim %q requires parent_fact_id",
				prefix,
				row.Claim,
			),
		)
	}
	if row.Claim == "copy_owned" && row.ProvenanceClass != ProvenanceSafeOwned {
		issues = append(
			issues,
			fmt.Sprintf("%s: copy_owned requires safe_owned provenance", prefix),
		)
	}
	if hasUnsafeUnknownClass(row.ProvenanceClass, row.UnsafeClass) &&
		row.CostClass == CostZeroCostProven {
		issues = append(
			issues,
			fmt.Sprintf("%s: unsafe_unknown cannot claim %s", prefix, row.CostClass),
		)
	}
	if row.CostClass == CostDynamicCheckRequired &&
		memoryOptimizationClaim(row.Claim, row.AliasState) &&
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
	if bareBoundsCheckEliminatedClaim(row.Claim) {
		issues = append(
			issues,
			fmt.Sprintf(
				("%s: bounds_check_eliminated requires compiler-owned proof id; "+
					"use bounds_check_removed_with_proof_id"),
				prefix,
			),
		)
	}
	if unsafeVerifiedRootDisallowedClaim(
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
	if unsafeCheckedDisallowedClaim(row.ProvenanceClass, row.UnsafeClass, row.Claim) {
		issues = append(
			issues,
			fmt.Sprintf(
				"%s: unsafe_checked cannot claim %q outside checked runtime/bounds evidence",
				prefix,
				row.Claim,
			),
		)
	}
	if capMemDisallowedProofClaim(row.Claim, row.ValidatorName, row.Reason) {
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
	if row.ClaimLevel == ClaimValidated &&
		unsafeExternalRootTrustedStorage(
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
	if row.ClaimLevel == ClaimValidated && strings.Contains(row.Claim, "no_alias") &&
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
	issues = append(issues, validateReportRowStorage(index, row)...)
	if reportRowRequiresArtifact(row) && row.LoweredArtifactID == "" {
		issues = append(
			issues,
			prefix+": storage/lowering claim requires lowered_artifact_id",
		)
	}
	if row.ClaimLevel == ClaimValidated &&
		validatedTrustedStorageHeapFallback(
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
	if row.ClaimLevel == ClaimValidated &&
		runtimeProofRequiredStorage(row.PlannedStorage, row.ActualLoweringStorage) {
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
	if storageFallbackRequiresReason(
		row.PlannedStorage,
		row.ActualLoweringStorage,
		row.CostClass,
	) &&
		strings.TrimSpace(row.Reason) == "" {
		issues = append(
			issues,
			prefix+": storage/conservative fallback requires reason",
		)
	}
	return issues
}

func validateReportRowBudget(index int, row ReportRow) []string {
	prefix := fmt.Sprintf("row %d", index)
	domainID := strings.TrimSpace(row.DomainID)
	if domainID == "" {
		var issues []string
		if row.BudgetMode != "" {
			issues = append(issues, prefix+": domain_id absent forbids budget_mode")
		}
		if row.BudgetBytes != nil {
			issues = append(issues, prefix+": domain_id absent forbids budget_bytes")
		}
		return issues
	}
	var issues []string
	if domainID != row.DomainID {
		issues = append(issues, prefix+": domain_id must be trimmed")
	}
	if row.DomainKind == "" {
		issues = append(issues, prefix+": domain_id requires domain_kind")
	} else if !KnownDomainKind(string(row.DomainKind)) {
		issues = append(issues, prefix+": unknown domain_kind")
	} else if !strings.HasPrefix(domainID, "domain:"+string(row.DomainKind)+":") &&
		domainID != "domain:"+string(row.DomainKind) {
		issues = append(issues, prefix+": domain_id and domain_kind mismatch")
	}
	if strings.TrimSpace(row.DomainOwnerID) == "" {
		issues = append(issues, prefix+": domain_id requires domain_owner_id")
	} else if row.DomainOwnerID != strings.TrimSpace(row.DomainOwnerID) {
		issues = append(issues, prefix+": domain_owner_id must be trimmed")
	}
	if row.BudgetMode == "" {
		issues = append(issues, prefix+": domain_id requires budget_mode")
	}
	if row.BudgetBytes == nil {
		issues = append(issues, prefix+": domain_id requires budget_bytes")
		return issues
	}
	budget := *row.BudgetBytes
	if budget > reportMaxExactJSONInt {
		issues = append(issues, prefix+": budget_bytes exceeds exact JSON integer range")
	}
	process := domainID == "domain:process" || row.DomainKind == DomainProcess
	if process {
		if domainID != "domain:process" || row.DomainKind != DomainProcess {
			issues = append(issues, prefix+": process domain id/kind mismatch")
		}
		if row.DomainOwnerID != "current" {
			issues = append(issues, prefix+": process domain_owner_id must be current")
		}
		if row.BudgetMode != ReportBudgetUnlimited || budget != 0 {
			issues = append(issues, prefix+": process budget must be unlimited with zero bytes")
		}
		return issues
	}
	domainOwnerPrefix := "domain:" + string(row.DomainKind) + ":"
	if !strings.HasPrefix(domainID, domainOwnerPrefix) {
		issues = append(issues, prefix+": nonprocess domain_id requires typed owner identity")
	} else if strings.TrimPrefix(domainID, domainOwnerPrefix) != row.DomainOwnerID {
		issues = append(issues, prefix+": domain_id and domain_owner_id mismatch")
	}
	if row.BudgetMode != ReportBudgetFinite {
		issues = append(issues, prefix+": nonprocess budget_mode must be finite")
	}
	switch row.DomainKind {
	case DomainTask:
		if budget != reportTaskBudgetBytesV2 {
			issues = append(issues, prefix+": task budget_bytes differs from MemoryDomainSlotV2")
		}
	case DomainActor:
		if budget != reportActorBudgetBytesV2 {
			issues = append(issues, prefix+": actor budget_bytes differs from MemoryDomainSlotV2")
		}
	case DomainRequest:
		if budget != reportRequestBudgetBytesV2 {
			issues = append(issues, prefix+": request budget_bytes differs from MemoryDomainSlotV2")
		}
	case DomainIsland:
		if budget > reportIslandCapacityMaxBytesV2 {
			issues = append(issues, prefix+": Island budget_bytes exceeds MemoryDomainSlotV2 capacity")
		}
		if !authenticatedIslandReportRow(row) {
			issues = append(issues, prefix+": Island budget requires authenticated Island identity")
		}
	}
	if budget == 0 && !authenticatedZeroCapacityIslandReportRow(row) {
		issues = append(
			issues,
			prefix+": finite zero budget requires an authenticated zero-capacity Island domain",
		)
	}
	return issues
}

func authenticatedZeroCapacityIslandReportRow(row ReportRow) bool {
	return row.DomainKind == DomainIsland && authenticatedIslandReportRow(row)
}

func authenticatedIslandReportRow(row ReportRow) bool {
	return strings.HasPrefix(strings.TrimSpace(row.DomainID), "domain:island:") &&
		strings.TrimSpace(row.DomainOwnerID) != "" &&
		strings.TrimSpace(row.IslandID) != "" &&
		row.Epoch > 0 &&
		strings.TrimSpace(row.BaseID) != ""
}

func validateReleaseReportRow(row ReportRow) error {
	switch row.Claim {
	case ClaimReleaseDescriptor,
		ClaimReleaseBinding,
		ClaimReleaseTokenBinding,
		ClaimReleaseDropFlagBinding,
		ClaimReleaseUse,
		ClaimEarlyReleaseSafe,
		ClaimMayRelease:
	default:
		return nil
	}
	return validateReleaseFact(&Fact{
		ID:                          row.SourceFactID,
		FunctionID:                  row.FunctionID,
		Claim:                       Claim(row.Claim),
		ReleaseDescriptorID:         row.ReleaseDescriptorID,
		ReleaseBindingID:            row.ReleaseBindingID,
		ReleaseBindingDigest:        row.ReleaseBindingDigest,
		ReleaseValueID:              row.ReleaseValueID,
		ReleaseBirthID:              row.ReleaseBirthID,
		ReleaseAction:               row.ReleaseAction,
		ReleaseUseRole:              row.ReleaseUseRole,
		ReleaseGuardIDs:             append([]string(nil), row.ReleaseGuardIDs...),
		ReleaseLeafPath:             row.ReleaseLeafPath,
		ReleaseTokenValueID:         row.ReleaseTokenValueID,
		ReleaseTokenOrdinal:         cloneOptionalUint32(row.ReleaseTokenOrdinal),
		ReleaseAllocationKind:       row.ReleaseAllocationKind,
		ReleaseAllocationValueID:    row.ReleaseAllocationValueID,
		ReleaseDropFlagID:           row.ReleaseDropFlagID,
		ReleaseDropFlagMode:         row.ReleaseDropFlagMode,
		ReleaseDropFlagStateValueID: row.ReleaseDropFlagStateValueID,
		ReleaseDropFlagWordIndex: cloneOptionalUint32(
			row.ReleaseDropFlagWordIndex,
		),
		ReleaseDropFlagBitIndex: cloneOptionalUint8(
			row.ReleaseDropFlagBitIndex,
		),
		EarlyReleaseSafe: row.EarlyReleaseSafe,
	})
}

func validateReportRowStorage(index int, row ReportRow) []string {
	prefix := fmt.Sprintf("row %d", index)
	var issues []string
	if (row.PlannedStorage == "") != (row.ActualLoweringStorage == "") {
		issues = append(
			issues,
			prefix+": planned_storage and actual_lowering_storage must be present together",
		)
	}
	if row.PlannedStorage != "" && !knownStorageClass(row.PlannedStorage) {
		issues = append(
			issues,
			fmt.Sprintf("%s: unknown planned_storage %q", prefix, row.PlannedStorage),
		)
	}
	if row.ActualLoweringStorage != "" &&
		!knownStorageClass(row.ActualLoweringStorage) {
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

func islandBackedReportRow(row ReportRow) bool {
	return strings.TrimSpace(row.IslandID) != "" ||
		row.PlannedStorage == StorageExplicitIsland ||
		row.ActualLoweringStorage == StorageExplicitIsland
}

func reportRowRequiresArtifact(row ReportRow) bool {
	return RowRequiresArtifact(
		string(row.PlannedStorage),
		string(row.ActualLoweringStorage),
		row.Claim,
	)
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
