package command

import (
	"strings"
	"testing"
)

func TestValidateStartupBlockerAcceptsZeroJobStartupFailure(t *testing.T) {
	raw := []byte(("{\n  \"schema\": \"tetra.actions.startup-blocker.v1\",\n  \"st" +
		"atus\": \"blocked\",\n  \"repo\": \"BoSuY0/Tetra_Language\",\n" +
		"  \"branch\": \"codex/full-platform-ui-runtime\",\n  \"workflo" +
		"w\": \"ci\",\n  \"summary\": \"GitHub Actions created runs but" +
		" no jobs or logs were available.\",\n  \"diagnostics\": {\n   " +
		" \"repo_actions_enabled\": true,\n    \"repo_allowed_actions\"" +
		": \"all\",\n    \"self_hosted_runner_count\": 0,\n    \"billin" +
		"g_actions_status\": \"unavailable_missing_user_scope\",\n    " +
		"\"billing_actions_detail\": \"requires gh auth refresh -h gith" +
		"ub.com -s user\",\n    \"minimal_canary\": {\n      \"branch\"" +
		": \"codex/actions-canary\",\n      \"workflow\": \"ci\",\n    " +
		"  \"id\": 26246587622,\n      \"event\": \"workflow_dispatch\"" +
		",\n      \"conclusion\": \"startup_failure\",\n      \"head_sh" +
		"a\": \"57650e5324754acc828dad90adcc67bc0dd2499b\",\n      \"jo" +
		"bs\": 0,\n      \"logs_available\": false\n    }\n  },\n  \"ru" +
		"ns\": [\n    {\n      \"id\": 26246281021,\n      \"event\": " +
		"\"workflow_dispatch\",\n      \"conclusion\": \"startup_failur" +
		"e\",\n      \"head_sha\": \"160a68184fd779bcc3797acf2bed65a6c9" +
		"c83d78\",\n      \"jobs\": 0,\n      \"logs_available\": false" +
		"\n    },\n    {\n      \"id\": 26246557763,\n      \"event\": " +
		"\"push\",\n      \"conclusion\": \"startup_failure\",\n      " +
		"\"head_sha\": \"57650e5324754acc828dad90adcc67bc0dd2499b\",\n " +
		"     \"jobs\": 0,\n      \"logs_available\": false\n    }\n  ]" +
		",\n  \"next_action\": \"Use manual or self-hosted target-host " +
		"Windows/macOS reports; do not count startup_failure as runtime" +
		" evidence.\"\n}"))
	if err := validateStartupBlocker(raw); err != nil {
		t.Fatalf("validateStartupBlocker: %v", err)
	}
}

func TestValidateStartupBlockerRequiresRepositoryDiagnostics(t *testing.T) {
	raw := []byte(("{\n  \"schema\": \"tetra.actions.startup-blocker.v1\",\n  \"st" +
		"atus\": \"blocked\",\n  \"repo\": \"BoSuY0/Tetra_Language\",\n" +
		"  \"branch\": \"codex/full-platform-ui-runtime\",\n  \"workflo" +
		"w\": \"ci\",\n  \"summary\": \"GitHub Actions created runs but" +
		" no jobs or logs were available.\",\n  \"runs\": [\n    {\n   " +
		"   \"id\": 26246281021,\n      \"event\": \"workflow_dispatch" +
		"\",\n      \"conclusion\": \"startup_failure\",\n      \"head_" +
		"sha\": \"160a68184fd779bcc3797acf2bed65a6c9c83d78\",\n      \"" +
		"jobs\": 0,\n      \"logs_available\": false\n    }\n  ],\n  \"" +
		"next_action\": \"Use manual or self-hosted target-host Windows" +
		"/macOS reports; do not count startup_failure as runtime eviden" +
		"ce.\"\n}"))
	err := validateStartupBlocker(raw)
	if err == nil {
		t.Fatalf("expected missing diagnostics to fail")
	}
	if !strings.Contains(err.Error(), "diagnostics") {
		t.Fatalf("error missing diagnostics detail: %v", err)
	}
}

func TestValidateStartupBlockerRejectsPassingOrJobBackedEvidence(t *testing.T) {
	raw := []byte(`{
  "schema": "tetra.actions.startup-blocker.v1",
  "status": "pass",
  "repo": "BoSuY0/Tetra_Language",
  "branch": "codex/full-platform-ui-runtime",
  "workflow": "ci",
  "summary": "fake pass",
  "diagnostics": {
    "repo_actions_enabled": true,
    "repo_allowed_actions": "all",
    "self_hosted_runner_count": 0,
    "billing_actions_status": "available",
    "billing_actions_detail": "billing API available",
    "minimal_canary": null
  },
  "runs": [
    {
      "id": 1,
      "event": "workflow_dispatch",
      "conclusion": "success",
      "head_sha": "abcdef1234567890",
      "jobs": 1,
      "logs_available": true
    }
  ],
  "next_action": "READY"
}`)
	err := validateStartupBlocker(raw)
	if err == nil {
		t.Fatalf("expected passing/job-backed startup blocker report to fail")
	}
	for _, want := range []string{
		"status",
		"startup_failure",
		"jobs",
		"logs_available",
		"next_action",
	} {
		if !strings.Contains(err.Error(), want) {
			t.Fatalf("error missing %q: %v", want, err)
		}
	}
}
