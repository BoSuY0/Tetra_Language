#!/usr/bin/env bash
set -euo pipefail

script_dir="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
repo_root="$(cd "$script_dir/../../.." && pwd)"
contract_rel="docs/contracts/actors/actor-adversarial-campaign.v1.json"
contract="$repo_root/$contract_rel"
report_dir_arg=""

usage() {
  cat <<'USAGE'
Usage: bash scripts/release/v1_0/actor-adversarial-incremental.sh --report-dir DIR

Runs the P21 scheduler checkpoint. The command records its fixed seed, config,
source identity, logs, and invariant results. It does not produce final P21
stability evidence.
USAGE
}

while [[ $# -gt 0 ]]; do
  case "$1" in
    --report-dir)
      if [[ $# -lt 2 ]]; then
        echo "actor_adversarial_incremental: --report-dir requires a value" >&2
        exit 2
      fi
      report_dir_arg="$2"
      shift 2
      ;;
    -h | --help)
      usage
      exit 0
      ;;
    *)
      echo "actor_adversarial_incremental: unknown argument: $1" >&2
      usage >&2
      exit 2
      ;;
  esac
done

if [[ -z "$report_dir_arg" ]]; then
  echo "actor_adversarial_incremental: --report-dir is required" >&2
  usage >&2
  exit 2
fi

cd "$repo_root"

source_head="$(git rev-parse --verify HEAD)"
source_tree_git_oid="$(git rev-parse --verify 'HEAD^{tree}')"
if [[ -n "$(git status --porcelain --untracked-files=all)" ]]; then
  echo "actor_adversarial_incremental: source checkout must be clean" >&2
  exit 1
fi

python3 - "$contract" <<'PY'
import json
import sys

path = sys.argv[1]
with open(path, "r", encoding="utf-8") as handle:
    contract = json.load(handle)

expected_command = [
    "go",
    "test",
    "-race",
    "-buildvcs=false",
    "./compiler/internal/actorsrt",
    "./cli/internal/actornet",
    "-count=20",
]
expected_order = [
    "scheduler",
    "mailbox",
    "supervision",
    "transport",
    "application",
    "packaging",
]
required_invariants = {
    "RACE_DETECTOR_CLEAN",
    "FAULT_PATHS_PASS",
    "RESOURCE_BOUNDS_PASS",
    "SHUTDOWN_PATHS_PASS",
    "SEED_RECORDED",
    "CONFIG_RECORDED",
    "SOURCE_RECORDED",
}

checks = {
    "schema": contract.get("schema") == "tetra.actor.adversarial_campaign.v1",
    "campaign_id": contract.get("campaign_id") == "P21_INCREMENTAL_ACTOR_V1",
    "campaign_mode": contract.get("campaign_mode") == "INCREMENTAL_NONFINAL",
    "active_checkpoint": contract.get("active_checkpoint") == "scheduler",
    "checkpoint_order": contract.get("checkpoint_order") == expected_order,
    "command": contract.get("active_checkpoint_command") == expected_command,
    "count": contract.get("active_checkpoint_config", {}).get("count") == 20,
    "network": (
        contract.get("active_checkpoint_config", {}).get("network_destination_set") == "none"
    ),
    "seed": contract.get("active_checkpoint_config", {}).get("seed") == "V1-083-P21-SCHEDULER-0001",
    "invariants": set(contract.get("required_invariants", [])) == required_invariants,
    "report_file": contract.get("report_file") == "actor-adversarial-incremental.json",
}
failed = [name for name, passed in checks.items() if not passed]
if failed:
    raise SystemExit("invalid actor adversarial campaign contract: " + ", ".join(failed))
PY

source "$repo_root/scripts/release/surface/report-dir-guard.sh"
report_dir="$(
  surface_release_require_fresh_report_dir \
    "$report_dir_arg" \
    "$repo_root" \
    "actor_adversarial_incremental:"
)"
log_dir="$report_dir/logs"
mkdir -p "$log_dir"

if [[ -z "${GOCACHE:-}" ]]; then
  export GOCACHE="$report_dir/gocache"
fi
if [[ -z "${GOTMPDIR:-}" ]]; then
  export GOTMPDIR="$report_dir/gotmp"
fi
mkdir -p "$GOCACHE" "$GOTMPDIR"

stdout_log="$log_dir/scheduler.stdout"
stderr_log="$log_dir/scheduler.stderr"
set +e
go test -race -buildvcs=false \
  ./compiler/internal/actorsrt \
  ./cli/internal/actornet \
  -count=20 \
  >"$stdout_log" \
  2>"$stderr_log"
checkpoint_exit=$?
set -e

contract_sha256="$(sha256sum "$contract" | awk '{print $1}')"
stdout_sha256="$(sha256sum "$stdout_log" | awk '{print $1}')"
stderr_sha256="$(sha256sum "$stderr_log" | awk '{print $1}')"
report="$report_dir/actor-adversarial-incremental.json"

python3 - \
  "$contract" \
  "$contract_sha256" \
  "$source_head" \
  "$source_tree_git_oid" \
  "$checkpoint_exit" \
  "$stdout_sha256" \
  "$stderr_sha256" \
  "$report" <<'PY'
import json
import sys

(
    contract_path,
    contract_sha256,
    source_head,
    source_tree_git_oid,
    exit_code_text,
    stdout_sha256,
    stderr_sha256,
    report_path,
) = sys.argv[1:]

with open(contract_path, "r", encoding="utf-8") as handle:
    contract = json.load(handle)

exit_code = int(exit_code_text)
passed = exit_code == 0
active = contract["active_checkpoint"]
checkpoint_rows = []
for checkpoint in contract["checkpoint_order"]:
    if checkpoint == active:
        checkpoint_rows.append(
            {
                "checkpoint": checkpoint,
                "activation_task": contract["activation_tasks"][checkpoint],
                "status": "PASS" if passed else "FAIL",
                "seed": contract["active_checkpoint_config"]["seed"],
                "config": contract["active_checkpoint_config"],
                "command": contract["active_checkpoint_command"],
                "exit_code": exit_code,
                "stdout": "logs/scheduler.stdout",
                "stdout_sha256": stdout_sha256,
                "stderr": "logs/scheduler.stderr",
                "stderr_sha256": stderr_sha256,
                "invariants": {
                    name: passed for name in contract["required_invariants"]
                },
            }
        )
    else:
        checkpoint_rows.append(
            {
                "checkpoint": checkpoint,
                "activation_task": contract["activation_tasks"][checkpoint],
                "status": "PENDING_ACTIVATION",
            }
        )

report = {
    "schema": "tetra.actor.adversarial_incremental_report.v1",
    "campaign_id": contract["campaign_id"],
    "campaign_mode": contract["campaign_mode"],
    "verdict": "PASS" if passed else "FAIL",
    "final_evidence": False,
    "source": {
        "git_head": source_head,
        "git_tree": source_tree_git_oid,
        "clean": True,
    },
    "contract": {
        "path": "docs/contracts/actors/actor-adversarial-campaign.v1.json",
        "sha256": contract_sha256,
    },
    "checkpoints": checkpoint_rows,
    "nonclaims": contract["nonclaims"],
}

with open(report_path, "x", encoding="utf-8") as handle:
    json.dump(report, handle, indent=2, sort_keys=True)
    handle.write("\n")
PY

if [[ "$checkpoint_exit" -ne 0 ]]; then
  echo "actor_adversarial_incremental: scheduler checkpoint failed; report: $report" >&2
  exit "$checkpoint_exit"
fi

echo "Actor adversarial incremental report: $report"
