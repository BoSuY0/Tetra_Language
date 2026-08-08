package ramcontract

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"strings"
)

const DiagnosticCode = "TETRA4100"

type EnforcementOptions struct {
	FailIfHeap        bool
	FailIfCopy        bool
	FailIfUnbounded   bool
	MemoryBudgetBytes int64
	ContractFile      string
}

type ContractFile struct {
	SchemaVersion     string      `json:"schema_version"`
	MaxGrade          MemoryGrade `json:"max_grade,omitempty"`
	FailIfHeap        bool        `json:"fail_if_heap,omitempty"`
	FailIfCopy        bool        `json:"fail_if_copy,omitempty"`
	FailIfUnbounded   bool        `json:"fail_if_unbounded,omitempty"`
	MemoryBudgetBytes int64       `json:"memory_budget_bytes,omitempty"`
}

type EnforcementError struct {
	Rule              string
	SiteID            string
	Function          string
	Grade             MemoryGrade
	ContractMaxGrade  MemoryGrade
	Blockers          []string
	ProofIDs          []string
	BudgetBytes       int64
	MemoryBudgetBytes int64
	Message           string
}

func (e EnforcementError) Error() string {
	if e.Message != "" {
		return e.Message
	}
	parts := []string{e.Rule}
	if e.Function != "" {
		parts = append(parts, "function="+e.Function)
	}
	if e.SiteID != "" {
		parts = append(parts, "site="+e.SiteID)
	}
	if e.Grade != "" {
		parts = append(parts, "grade="+string(e.Grade))
	}
	if len(e.Blockers) > 0 {
		parts = append(parts, "blockers="+strings.Join(e.Blockers, ","))
	}
	return strings.Join(parts, " ")
}

func (e EnforcementError) DiagnosticCode() string {
	return DiagnosticCode
}

func (e EnforcementError) DiagnosticDetails() map[string]any {
	details := map[string]any{}
	if e.Rule != "" {
		details["rule"] = e.Rule
	}
	if e.SiteID != "" {
		details["site_id"] = e.SiteID
	}
	if e.Function != "" {
		details["function"] = e.Function
	}
	if e.Grade != "" {
		details["grade"] = string(e.Grade)
	}
	if e.ContractMaxGrade != "" {
		details["contract_max_grade"] = string(e.ContractMaxGrade)
	}
	if len(e.Blockers) > 0 {
		details["blockers"] = append([]string(nil), e.Blockers...)
	}
	if len(e.ProofIDs) > 0 {
		details["proof_ids"] = append([]string(nil), e.ProofIDs...)
	}
	if e.BudgetBytes > 0 {
		details["budget_bytes"] = e.BudgetBytes
	}
	if e.MemoryBudgetBytes > 0 {
		details["memory_budget_bytes"] = e.MemoryBudgetBytes
	}
	return details
}

func Enforce(report Report, opt EnforcementOptions) error {
	if strings.TrimSpace(opt.ContractFile) != "" {
		contract, err := ReadContractFile(opt.ContractFile)
		if err != nil {
			return err
		}
		if contract.FailIfHeap {
			opt.FailIfHeap = true
		}
		if contract.FailIfCopy {
			opt.FailIfCopy = true
		}
		if contract.FailIfUnbounded {
			opt.FailIfUnbounded = true
		}
		if contract.MemoryBudgetBytes > 0 {
			opt.MemoryBudgetBytes = contract.MemoryBudgetBytes
		}
		if contract.MaxGrade != "" && gradeRank(report.Summary.ArtifactGrade) > gradeRank(contract.MaxGrade) {
			return EnforcementError{
				Rule:             "RAM_CONTRACT_GRADE",
				Grade:            report.Summary.ArtifactGrade,
				ContractMaxGrade: contract.MaxGrade,
				Message:          fmt.Sprintf("RAM_CONTRACT_GRADE artifact grade %s exceeds contract max_grade %s", report.Summary.ArtifactGrade, contract.MaxGrade),
			}
		}
	}
	if err := ValidateReport(report); err != nil {
		return err
	}
	if opt.MemoryBudgetBytes > 0 && report.Summary.BudgetBytes > opt.MemoryBudgetBytes {
		return EnforcementError{
			Rule:              "RAM_CONTRACT_BUDGET",
			Grade:             report.Summary.ArtifactGrade,
			BudgetBytes:       report.Summary.BudgetBytes,
			MemoryBudgetBytes: opt.MemoryBudgetBytes,
			Message:           fmt.Sprintf("RAM_CONTRACT_BUDGET budget_bytes %d exceeds memory_budget %d", report.Summary.BudgetBytes, opt.MemoryBudgetBytes),
		}
	}
	for _, row := range report.Rows {
		if opt.FailIfHeap && isHeapPlacement(row.Placement) {
			return EnforcementError{Rule: "RAM_CONTRACT_HEAP", SiteID: row.SiteID, Function: row.Function, Grade: row.ContractGrade, Blockers: row.Blockers, ProofIDs: row.ProofIDs}
		}
		if opt.FailIfCopy && isCopyIntent(row.Intent) {
			return EnforcementError{Rule: "RAM_CONTRACT_COPY", SiteID: row.SiteID, Function: row.Function, Grade: row.ContractGrade, Blockers: diagnosticBlockersForRow(row), ProofIDs: row.ProofIDs}
		}
		if opt.FailIfUnbounded && (row.Placement == PlacementHeapUnbounded || row.ContractGrade == GradeM5 || row.ContractGrade == GradeM6) {
			return EnforcementError{Rule: "RAM_CONTRACT_UNBOUNDED", SiteID: row.SiteID, Function: row.Function, Grade: row.ContractGrade, Blockers: row.Blockers, ProofIDs: row.ProofIDs}
		}
	}
	return nil
}

func diagnosticBlockersForRow(row Row) []string {
	blockers := append([]string(nil), row.Blockers...)
	if strings.TrimSpace(row.CopyReason) != "" {
		blockers = append(blockers, row.CopyReason)
	}
	return blockers
}

func ReadContractFile(path string) (ContractFile, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return ContractFile{}, err
	}
	var contract ContractFile
	if err := json.Unmarshal(raw, &contract); err != nil {
		return ContractFile{}, err
	}
	if contract.SchemaVersion != "" && contract.SchemaVersion != "tetra.ram-contract-file.v1" {
		return ContractFile{}, fmt.Errorf("ram contract file schema_version is %q, want tetra.ram-contract-file.v1", contract.SchemaVersion)
	}
	if contract.MaxGrade != "" && !knownGrade(contract.MaxGrade) {
		return ContractFile{}, fmt.Errorf("ram contract file max_grade %q is unknown", contract.MaxGrade)
	}
	if contract.MemoryBudgetBytes < 0 {
		return ContractFile{}, errors.New("ram contract file memory_budget_bytes must not be negative")
	}
	return contract, nil
}
