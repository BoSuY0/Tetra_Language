package actorcorev1

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"strings"
	"tetra_language/internal/strictjson"
)

const SchemaV1 = "tetra.actors.actor_core_v1.evidence.v1"

const SuggestedReportPath = "reports/actor-core-v1-final/actor-core-v1-evidence.json"

type Report struct {
	Schema                     string   `json:"schema"`
	Commit                     string   `json:"commit"`
	LocalOnly                  bool     `json:"local_only"`
	DistributedClaim           bool     `json:"distributed_claim"`
	TypedHandles               string   `json:"typed_handles"`
	TypedMessages              string   `json:"typed_messages"`
	OwnershipTransfer          string   `json:"ownership_transfer"`
	MailboxDomain              string   `json:"mailbox_domain"`
	BoundedMailbox             string   `json:"bounded_mailbox"`
	Backpressure               string   `json:"backpressure"`
	Lifecycle                  string   `json:"lifecycle"`
	ShutdownCleanup            string   `json:"shutdown_cleanup"`
	Supervision                string   `json:"supervision"`
	NegativeTests              string   `json:"negative_tests"`
	LinuxX64RuntimeSmoke       string   `json:"linux_x64_runtime_smoke"`
	UnsupportedTargetsNonclaim []string `json:"unsupported_targets_nonclaim"`
}

func PassingReport(commit string) Report {
	return Report{
		Schema:                     SchemaV1,
		Commit:                     commit,
		LocalOnly:                  true,
		DistributedClaim:           false,
		TypedHandles:               "pass",
		TypedMessages:              "pass",
		OwnershipTransfer:          "pass",
		MailboxDomain:              "pass",
		BoundedMailbox:             "pass",
		Backpressure:               "pass",
		Lifecycle:                  "pass",
		ShutdownCleanup:            "pass",
		Supervision:                "pass",
		NegativeTests:              "pass",
		LinuxX64RuntimeSmoke:       "not_run",
		UnsupportedTargetsNonclaim: []string{},
	}
}

func EncodeReport(report Report) ([]byte, error) {
	raw, err := json.MarshalIndent(report, "", "  ")
	if err != nil {
		return nil, err
	}
	return append(raw, '\n'), nil
}

func ValidateReport(raw []byte) error {
	var report Report
	if err := decodeStrict(raw, &report); err != nil {
		return err
	}
	return ValidateDecodedReport(report)
}

func ValidateReportFile(path string) error {
	raw, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	return ValidateReport(raw)
}

func ValidateDecodedReport(report Report) error {
	var issues []string
	if report.Schema != SchemaV1 {
		issues = append(
			issues,
			fmt.Sprintf("schema is %q, want %q", report.Schema, SchemaV1),
		)
	}
	if !isHexCommit(report.Commit) {
		issues = append(
			issues,
			fmt.Sprintf(
				"commit is %q, want 40 lowercase hex characters",
				report.Commit,
			),
		)
	}
	if !report.LocalOnly {
		issues = append(issues, "local_only is false, want true")
	}
	if report.DistributedClaim {
		issues = append(issues, "distributed_claim is true, want false")
	}
	issues = append(issues, validatePassField("typed_handles", report.TypedHandles)...)
	issues = append(
		issues,
		validatePassField("typed_messages", report.TypedMessages)...)
	issues = append(
		issues,
		validatePassField("ownership_transfer", report.OwnershipTransfer)...)
	issues = append(
		issues,
		validatePassField("mailbox_domain", report.MailboxDomain)...)
	issues = append(
		issues,
		validatePassField("bounded_mailbox", report.BoundedMailbox)...)
	issues = append(issues, validatePassField("backpressure", report.Backpressure)...)
	issues = append(issues, validatePassField("lifecycle", report.Lifecycle)...)
	issues = append(
		issues,
		validatePassField("shutdown_cleanup", report.ShutdownCleanup)...)
	issues = append(issues, validatePassField("supervision", report.Supervision)...)
	issues = append(
		issues,
		validatePassField("negative_tests", report.NegativeTests)...)
	switch report.LinuxX64RuntimeSmoke {
	case "pass", "not_run":
	default:
		issues = append(
			issues,
			fmt.Sprintf(
				"linux_x64_runtime_smoke is %q, want pass or not_run",
				report.LinuxX64RuntimeSmoke,
			),
		)
	}
	if report.UnsupportedTargetsNonclaim == nil {
		issues = append(
			issues,
			"unsupported_targets_nonclaim is required and must be []",
		)
	} else if len(report.UnsupportedTargetsNonclaim) != 0 {
		issues = append(
			issues,
			fmt.Sprintf(("unsupported_targets_nonclaim has %d en"+
				"tries, want []"), len(report.UnsupportedTargetsNonclaim)),
		)
	}
	if len(issues) > 0 {
		return errors.New(strings.Join(issues, "; "))
	}
	return nil
}

func validatePassField(name string, value string) []string {
	if value == "pass" {
		return nil
	}
	return []string{fmt.Sprintf("%s is %q, want pass", name, value)}
}

func isHexCommit(value string) bool {
	if len(value) != 40 {
		return false
	}
	for _, ch := range value {
		if (ch >= '0' && ch <= '9') || (ch >= 'a' && ch <= 'f') {
			continue
		}
		return false
	}
	return true
}

func decodeStrict(raw []byte, out any) error {
	dec := strictjson.NewDecoder(raw, strictjson.DefaultLimits())
	if err := dec.Decode(out); err != nil {
		return err
	}
	if err := dec.Decode(&struct{}{}); !errors.Is(err, io.EOF) {
		return fmt.Errorf("unexpected trailing JSON data")
	}
	return nil
}
