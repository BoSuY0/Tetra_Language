package actorcorev1

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const testCommit = "87ffd06e64af38cdcc24541c65b4ed47832f6413"

func TestActorCoreEvidenceSchema(t *testing.T) {
	raw := validActorCoreEvidenceReport(t, func(*Report) {})
	if err := ValidateReport(raw); err != nil {
		t.Fatalf("ValidateReport failed: %v\n%s", err, raw)
	}

	err := ValidateReport(validActorCoreEvidenceReport(t, func(report *Report) {
		report.Schema = "tetra.actors.actor_core_v1.evidence.v0"
	}))
	if err == nil {
		t.Fatalf("expected schema rejection")
	}
	if !strings.Contains(err.Error(), "schema") {
		t.Fatalf("error = %v, want schema rejection", err)
	}
}

func TestActorCoreEvidenceRejectsDistributedClaim(t *testing.T) {
	err := ValidateReport(validActorCoreEvidenceReport(t, func(report *Report) {
		report.DistributedClaim = true
	}))
	if err == nil {
		t.Fatalf("expected distributed claim rejection")
	}
	if !strings.Contains(err.Error(), "distributed_claim") {
		t.Fatalf("error = %v, want distributed_claim rejection", err)
	}
}

func TestActorCoreEvidenceRequiresOwnershipTransfer(t *testing.T) {
	err := ValidateReport(validActorCoreEvidenceReport(t, func(report *Report) {
		report.OwnershipTransfer = "not_run"
	}))
	if err == nil {
		t.Fatalf("expected ownership transfer rejection")
	}
	if !strings.Contains(err.Error(), "ownership_transfer") {
		t.Fatalf("error = %v, want ownership_transfer rejection", err)
	}
}

func TestActorCoreEvidenceRequiresMailboxDomain(t *testing.T) {
	err := ValidateReport(validActorCoreEvidenceReport(t, func(report *Report) {
		report.MailboxDomain = ""
	}))
	if err == nil {
		t.Fatalf("expected mailbox domain rejection")
	}
	if !strings.Contains(err.Error(), "mailbox_domain") {
		t.Fatalf("error = %v, want mailbox_domain rejection", err)
	}
}

func TestActorCoreEvidenceRequiresNegativeTests(t *testing.T) {
	err := ValidateReport(validActorCoreEvidenceReport(t, func(report *Report) {
		report.NegativeTests = "fail"
	}))
	if err == nil {
		t.Fatalf("expected negative tests rejection")
	}
	if !strings.Contains(err.Error(), "negative_tests") {
		t.Fatalf("error = %v, want negative_tests rejection", err)
	}
}

func TestActorCoreEvidenceRejectsMissingLocalOnly(t *testing.T) {
	err := ValidateReport(validActorCoreEvidenceReport(t, func(report *Report) {
		report.LocalOnly = false
	}))
	if err == nil {
		t.Fatalf("expected local_only rejection")
	}
	if !strings.Contains(err.Error(), "local_only") {
		t.Fatalf("error = %v, want local_only rejection", err)
	}
}

func TestActorCoreEvidenceRejectsUnsupportedTargetNonclaims(t *testing.T) {
	err := ValidateReport(validActorCoreEvidenceReport(t, func(report *Report) {
		report.UnsupportedTargetsNonclaim = []string{"windows-x64"}
	}))
	if err == nil {
		t.Fatalf("expected unsupported_targets_nonclaim rejection")
	}
	if !strings.Contains(err.Error(), "unsupported_targets_nonclaim") {
		t.Fatalf("error = %v, want unsupported_targets_nonclaim rejection", err)
	}
}

func TestActorCoreEvidenceReportFile(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, filepath.FromSlash(SuggestedReportPath))
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatalf("mkdir: %v", err)
	}
	raw := validActorCoreEvidenceReport(t, func(*Report) {})
	if err := os.WriteFile(path, raw, 0o644); err != nil {
		t.Fatalf("write report: %v", err)
	}
	if err := ValidateReportFile(path); err != nil {
		t.Fatalf("ValidateReportFile failed: %v", err)
	}
}

func validActorCoreEvidenceReport(t *testing.T, mutate func(*Report)) []byte {
	t.Helper()
	report := PassingReport(testCommit)
	mutate(&report)
	raw, err := EncodeReport(report)
	if err != nil {
		t.Fatalf("EncodeReport failed: %v", err)
	}
	return raw
}
