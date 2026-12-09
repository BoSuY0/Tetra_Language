package command

import (
	"strings"
	"testing"
)

func TestValidateActionsAvailabilityAcceptsJobBackedSuccess(t *testing.T) {
	raw := []byte(("{\n  \"schema\": \"tetra.actions.availability.v1\",\n  \"statu" +
		"s\": \"pass\",\n  \"repo\": \"BoSuY0/Tetra_Language\",\n  \"br" +
		"anch\": \"codex/full-platform-ui-runtime\",\n  \"workflow\": " +
		"\"ci\",\n  \"expected_git_head\": \"abcdef1234567890\",\n  \"r" +
		"un_selection\": \"workflow_name\",\n  \"summary\": \"GitHub Ac" +
		"tions can start jobs and expose logs.\",\n  \"production_evide" +
		"nce\": false,\n  \"repo_actions_enabled\": true,\n  \"repo_all" +
		"owed_actions\": \"all\",\n  \"self_hosted_runner_count\": 0,\n" +
		"  \"billing_actions_status\": \"available\",\n  \"billing_acti" +
		"ons_detail\": \"billing API available\",\n  \"workflows\": {\n" +
		"    \"total_count\": 1,\n    \"active_count\": 1,\n    \"entri" +
		"es\": [\n      {\n        \"id\": 220876851,\n        \"name\"" +
		": \"ci\",\n        \"path\": \".github/workflows/ci.yml\",\n  " +
		"      \"state\": \"active\"\n      }\n    ]\n  },\n  \"run\": " +
		"{\n    \"id\": 26250000001,\n    \"event\": \"workflow_dispatc" +
		"h\",\n    \"status\": \"completed\",\n    \"conclusion\": \"su" +
		"ccess\",\n    \"head_sha\": \"abcdef1234567890\",\n    \"workf" +
		"low_name\": \"ci\",\n    \"workflow_path\": \".github/workflow" +
		"s/ci.yml\",\n    \"workflow_id\": 220876851,\n    \"check_suit" +
		"e_id\": 70197691298,\n    \"check_suite\": {\n      \"id\": 70" +
		"197691298,\n      \"app\": \"github-actions\",\n      \"status" +
		"\": \"completed\",\n      \"conclusion\": \"success\",\n      " +
		"\"latest_check_runs_count\": 1,\n      \"head_sha\": \"abcdef1" +
		"234567890\"\n    },\n    \"jobs\": 1,\n    \"logs_available\":" +
		" true\n  },\n  \"next_action\": \"Proceed to target-host Windo" +
		"ws/macOS UI runtime reports; this is not runtime evidence.\"\n" +
		"}"))
	if err := validateActionsAvailability(raw); err != nil {
		t.Fatalf("validateActionsAvailability: %v", err)
	}
}

func TestValidateActionsAvailabilityRejectsZeroJobStartupFailure(t *testing.T) {
	raw := []byte(("{\n  \"schema\": \"tetra.actions.availability.v1\",\n  \"statu" +
		"s\": \"blocked\",\n  \"repo\": \"BoSuY0/Tetra_Language\",\n  " +
		"\"branch\": \"codex/full-platform-ui-runtime\",\n  \"workflow" +
		"\": \"ci\",\n  \"expected_git_head\": \"ecd8e2fcd06d26b4e79f60" +
		"3788ecb8842f641a32\",\n  \"run_selection\": \"empty_workflow_f" +
		"allback\",\n  \"summary\": \"GitHub Actions cannot start jobs." +
		"\",\n  \"production_evidence\": false,\n  \"repo_actions_enabl" +
		"ed\": true,\n  \"repo_allowed_actions\": \"all\",\n  \"self_ho" +
		"sted_runner_count\": 0,\n  \"billing_actions_status\": \"unava" +
		"ilable_missing_user_scope\",\n  \"billing_actions_detail\": \"" +
		"requires gh auth refresh -h github.com -s user\",\n  \"workflo" +
		"ws\": {\n    \"total_count\": 2,\n    \"active_count\": 1,\n  " +
		"  \"entries\": [\n      {\n        \"id\": 220876851,\n       " +
		" \"name\": \"ci\",\n        \"path\": \".github/workflows/ci.y" +
		"ml\",\n        \"state\": \"active\"\n      },\n      {\n     " +
		"   \"id\": 220876857,\n        \"name\": \"\",\n        \"path" +
		"\": \"BuildFailed\",\n        \"state\": \"deleted\"\n      }" +
		"\n    ]\n  },\n  \"run\": {\n    \"id\": 26248635631,\n    \"e" +
		"vent\": \"push\",\n    \"status\": \"completed\",\n    \"concl" +
		"usion\": \"startup_failure\",\n    \"head_sha\": \"ecd8e2fcd06" +
		"d26b4e79f603788ecb8842f641a32\",\n    \"workflow_name\": \"\"," +
		"\n    \"workflow_path\": \"BuildFailed\",\n    \"workflow_id\"" +
		": 220876857,\n    \"check_suite_id\": 70197691298,\n    \"chec" +
		"k_suite\": {\n      \"id\": 70197691298,\n      \"app\": \"git" +
		"hub-actions\",\n      \"status\": \"completed\",\n      \"conc" +
		"lusion\": \"startup_failure\",\n      \"latest_check_runs_coun" +
		"t\": 0,\n      \"head_sha\": \"ecd8e2fcd06d26b4e79f603788ecb88" +
		"42f641a32\"\n    },\n    \"jobs\": 0,\n    \"logs_available\":" +
		" false\n  },\n  \"next_action\": \"Refresh the GitHub CLI user" +
		" scope or use self-hosted target-host runners; this is not run" +
		"time evidence.\"\n}"))
	err := validateActionsAvailability(raw)
	if err == nil {
		t.Fatalf("expected startup_failure availability report to fail")
	}
	for _, want := range []string{
		"status",
		"success",
		"jobs",
		"logs_available",
		"billing_actions_status",
		"BuildFailed",
		"check_suite",
	} {
		if !strings.Contains(err.Error(), want) {
			t.Fatalf("availability error missing %q: %v", want, err)
		}
	}
}

func TestValidateActionsAvailabilityRejectsStaleWorkflowRun(t *testing.T) {
	raw := []byte(("{\n  \"schema\": \"tetra.actions.availability.v1\",\n  \"statu" +
		"s\": \"pass\",\n  \"repo\": \"BoSuY0/Tetra_Language\",\n  \"br" +
		"anch\": \"codex/full-platform-ui-runtime\",\n  \"workflow\": " +
		"\"ci\",\n  \"expected_git_head\": \"current1234567890\",\n  \"" +
		"run_selection\": \"workflow_name_stale\",\n  \"summary\": \"Gi" +
		"tHub Actions can start jobs and expose logs.\",\n  \"productio" +
		"n_evidence\": false,\n  \"repo_actions_enabled\": true,\n  \"r" +
		"epo_allowed_actions\": \"all\",\n  \"self_hosted_runner_count" +
		"\": 0,\n  \"billing_actions_status\": \"available\",\n  \"bill" +
		"ing_actions_detail\": \"billing API available\",\n  \"workflow" +
		"s\": {\n    \"total_count\": 1,\n    \"active_count\": 1,\n   " +
		" \"entries\": [\n      {\n        \"id\": 220876851,\n        " +
		"\"name\": \"ci\",\n        \"path\": \".github/workflows/ci.ym" +
		"l\",\n        \"state\": \"active\"\n      }\n    ]\n  },\n  " +
		"\"run\": {\n    \"id\": 26250000001,\n    \"event\": \"workflo" +
		"w_dispatch\",\n    \"status\": \"completed\",\n    \"conclusio" +
		"n\": \"success\",\n    \"head_sha\": \"stale1234567890\",\n   " +
		" \"workflow_name\": \"ci\",\n    \"workflow_path\": \".github/" +
		"workflows/ci.yml\",\n    \"workflow_id\": 220876851,\n    \"ch" +
		"eck_suite_id\": 70197691298,\n    \"check_suite\": {\n      \"" +
		"id\": 70197691298,\n      \"app\": \"github-actions\",\n      " +
		"\"status\": \"completed\",\n      \"conclusion\": \"success\"," +
		"\n      \"latest_check_runs_count\": 1,\n      \"head_sha\": " +
		"\"stale1234567890\"\n    },\n    \"jobs\": 1,\n    \"logs_avai" +
		"lable\": true\n  },\n  \"next_action\": \"Proceed to target-ho" +
		"st Windows/macOS UI runtime reports; this is not runtime evide" +
		"nce.\"\n}"))
	err := validateActionsAvailability(raw)
	if err == nil {
		t.Fatalf("expected stale workflow run to fail")
	}
	for _, want := range []string{
		"run_selection",
		"workflow_name_stale",
		"run.head_sha",
		"run.check_suite.head_sha",
		"expected_git_head",
	} {
		if !strings.Contains(err.Error(), want) {
			t.Fatalf("availability error missing %q: %v", want, err)
		}
	}
}

func TestValidateActionsAvailabilityRejectsProductionEvidenceClaim(t *testing.T) {
	raw := []byte(`{
  "schema": "tetra.actions.availability.v1",
  "status": "pass",
  "repo": "BoSuY0/Tetra_Language",
  "branch": "codex/full-platform-ui-runtime",
  "workflow": "ci",
  "expected_git_head": "abcdef1234567890",
  "run_selection": "workflow_name",
  "summary": "READY production evidence",
  "production_evidence": true,
  "repo_actions_enabled": true,
  "repo_allowed_actions": "all",
  "self_hosted_runner_count": 0,
  "billing_actions_status": "available",
  "billing_actions_detail": "billing API available",
  "workflows": {
    "total_count": 1,
    "active_count": 1,
    "entries": [
      {
        "id": 220876851,
        "name": "ci",
        "path": ".github/workflows/ci.yml",
        "state": "active"
      }
    ]
  },
  "run": {
    "id": 26250000001,
    "event": "workflow_dispatch",
    "status": "completed",
    "conclusion": "success",
    "head_sha": "abcdef1234567890",
    "workflow_name": "ci",
    "workflow_path": ".github/workflows/ci.yml",
    "workflow_id": 220876851,
    "check_suite_id": 70197691298,
    "check_suite": {
      "id": 70197691298,
      "app": "github-actions",
      "status": "completed",
      "conclusion": "success",
      "latest_check_runs_count": 1,
      "head_sha": "abcdef1234567890"
    },
    "jobs": 1,
    "logs_available": true
  },
  "next_action": "READY"
}`)
	err := validateActionsAvailability(raw)
	if err == nil {
		t.Fatalf("expected production evidence claim to fail")
	}
	for _, want := range []string{"production_evidence", "READY"} {
		if !strings.Contains(err.Error(), want) {
			t.Fatalf("availability error missing %q: %v", want, err)
		}
	}
}
