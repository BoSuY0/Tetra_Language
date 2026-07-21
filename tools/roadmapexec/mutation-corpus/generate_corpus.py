#!/usr/bin/python3
"""Generate the closed canonical WK-EXE-05 mutation corpus."""

import argparse
import hashlib
import json
from pathlib import Path


DOMAIN = b"tetra-bootstrap-mutation-corpus-v1\x00"


def canonical(value):
    return json.dumps(
        value, ensure_ascii=False, allow_nan=False, sort_keys=True, separators=(",", ":")
    ).encode("utf-8")


def case(identifier, classification, code, checkpoint, postcondition):
    return {
        "checkpoint": checkpoint,
        "class": classification,
        "expected_exit": 23 if classification == "EXCEPTION" else 137,
        "failure_code": code,
        "id": identifier,
        "postcondition": postcondition,
    }


def build():
    cases = []
    checkpoints = []
    checkpoints.extend((f"stage-{index:02d}", f"STAGE_EXCEPTION_{index:02d}") for index in range(1, 17))
    checkpoints.append(("journal-prepared", "JOURNAL_PREPARED_EXCEPTION"))
    checkpoints.extend((f"prepublish-{index:02d}", f"PREPUBLISH_EXCEPTION_{index:02d}") for index in range(1, 17))
    checkpoints.extend((("pointer-before", "POINTER_BEFORE_EXCEPTION"), ("pointer-after", "POINTER_AFTER_EXCEPTION")))
    checkpoints.extend((f"postreplace-{index:02d}", f"POSTREPLACE_EXCEPTION_{index:02d}") for index in range(1, 17))
    for index, (checkpoint, code) in enumerate(checkpoints, 1):
        cases.append(case(f"EXCEPTION-{index:03d}", "EXCEPTION", code, checkpoint, "CANONICAL_STATE_UNCHANGED_V1"))
    death_checkpoints = [(f"stage-{index:02d}", f"STAGE_DEATH_{index:02d}") for index in range(1, 17)]
    death_checkpoints.append(("journal-prepared", "JOURNAL_PREPARED_DEATH"))
    death_checkpoints.extend((f"prepublish-{index:02d}", f"PREPUBLISH_DEATH_{index:02d}") for index in range(1, 17))
    for index, (checkpoint, code) in enumerate(death_checkpoints, 1):
        cases.append(case(f"PRECOMMIT-DEATH-{index:03d}", "PRECOMMIT_DEATH", code, checkpoint, "ALL_OLD_AUTHORITY_V1"))
    cases.append(case("POST-POINTER-DEATH-001", "POST_POINTER_DEATH", "POST_POINTER_PROCESS_KILLED", "death-post-pointer", "ALL_NEW_AUTHORITY_V1"))
    corpus = {
        "cases": cases,
        "corpus_root_sha256": "0" * 64,
        "runner_argv": ["python3", "-I", "-S", "tools/scriptstest/release_v10/roadmap_execution_kernel_test.py", "--suite", "all"],
        "schema": "tetra.v1.bootstrap-mutation-corpus.v1",
        "task_id": "WK-EXE-05",
    }
    corpus["corpus_root_sha256"] = hashlib.sha256(DOMAIN + canonical(corpus)).hexdigest()
    return corpus


def main():
    parser = argparse.ArgumentParser()
    parser.add_argument("--out", type=Path, required=True)
    args = parser.parse_args()
    output = canonical(build()) + b"\n"
    args.out.parent.mkdir(mode=0o755, parents=True, exist_ok=True)
    args.out.write_bytes(output)


if __name__ == "__main__":
    main()
