#!/usr/bin/env python3
import hashlib
import json
import os
import pathlib
import sys

ENGINE_SCHEMA = "tetra.v1.bootstrap-engine-verdict.v1"
RAW_SCHEMA = "tetra.v1.bootstrap-raw-capture.v1"


def _pairs(pairs):
    result = {}
    for key, value in pairs:
        if key in result:
            raise ValueError("duplicate JSON key")
        result[key] = value
    return result


def strict_loads(data):
    value = json.loads(data, object_pairs_hook=_pairs, parse_constant=lambda x: (_ for _ in ()).throw(ValueError("non-finite JSON")))
    return value


def canonical(value):
    return json.dumps(value, ensure_ascii=False, sort_keys=True, separators=(",", ":")).encode("utf-8")


def sha(data):
    return hashlib.sha256(data).hexdigest()


def generation_commitment(ledger, capsule, report, vector):
    preimage = bytearray(b"tetra-bootstrap-generation-commitment-v2\0")
    for value in (ledger, capsule, report, vector):
        if len(value) != 64 or value != value.lower():
            raise ValueError("BOOTSTRAP_GENERATION_COMMITMENT_INPUT_INVALID")
        try:
            decoded = bytes.fromhex(value)
        except ValueError as error:
            raise ValueError("BOOTSTRAP_GENERATION_COMMITMENT_INPUT_INVALID") from error
        if len(decoded) != 32:
            raise ValueError("BOOTSTRAP_GENERATION_COMMITMENT_INPUT_INVALID")
        preimage.extend(decoded)
    return sha(bytes(preimage))


def verify_object_bytes(row, data):
    if row.get("bytes_u64") != str(len(data)) or row.get("sha256") != sha(data):
        raise ValueError("RAW_OBJECT_DIGEST_MISMATCH")


def validate_closed_profile(profile):
    declared = profile["declared_opcodes"]
    if len(set(declared)) != len(declared):
        raise ValueError("CLAIM_PLAN_DUPLICATE")
    for program in profile["programs"]:
        for opcode in program:
            if opcode == "DEFAULT_PASS" or opcode not in declared:
                raise ValueError("CLAIM_OPCODE_FORBIDDEN: " + opcode)


def _proof_authority(data):
    root = strict_loads(data.decode("utf-8"))
    profile = root["proof_profile"]
    closed = {
        "declared_opcodes": [row["opcode"] for row in profile["opcode_signatures"]],
        "programs": [[row["opcode"] for row in module["opcode_program"]] for module in profile["predicate_modules"]],
    }
    validate_closed_profile(closed)
    contracts = {}
    for contract in root["proof_contracts"]:
        claims = []
        for item in contract["done_claims"]:
            claims.append({
                "id": item["claim_id"],
                "kind": item["claim_kind"],
                "outputs": item["output_locator_ids"],
                "required": item.get("predicate_parameters", {}).get("required_claim_ids", []),
            })
        contracts[contract["task_id"]] = claims
    return contracts


def _verify_envelope(envelope):
    if envelope.get("schema") != "tetra.release.evidence-envelope.v1" or envelope.get("verdict") != "PASS" or envelope.get("source_worktree_clean") is not True:
        raise ValueError("TASK_PREDECESSOR_INVALID")
    want = envelope["envelope_root_sha256"]
    clone = dict(envelope)
    clone["envelope_root_sha256"] = "0" * 64
    got = sha(b"tetra-evidence-envelope-v1\0" + canonical(clone))
    if got != want:
        raise ValueError("TASK_INPUT_DIGEST_MISMATCH")


def _snapshot(rows, locator):
    for row in rows:
        if row["locator"] == locator:
            return row
    raise ValueError("CLAIM_INPUT_SET_MISMATCH")


def _identity():
    path = pathlib.Path(__file__).resolve()
    data = path.read_bytes()
    stat = path.stat()
    return {
        "role_id": "engine-b",
        "source_tree_sha256": sha(b"engine-b-source\0" + data),
        "build_recipe_sha256": sha(b"python3.14\0-I\0-S\0engine.py"),
        "executable_sha256": sha(data),
        "process_identity": f"pid:{os.getpid()}:dev:{stat.st_dev}:ino:{stat.st_ino}",
    }


def failure_codes():
    return ["CLAIM_INPUT_SET_MISMATCH", "CLAIM_OPCODE_FORBIDDEN", "CLAIM_PLAN_ABSENT", "CLAIM_PLAN_DUPLICATE", "PROOF_DEFAULT_PASS_FORBIDDEN", "PROOF_ENGINE_PROVENANCE_ALIAS", "PROOF_ENGINE_TRUST_MISMATCH", "PROOF_VERDICT_DIVERGENCE", "SEAL_CLAIM_EVALUATION_FORBIDDEN"]


def invalidation_keys():
    return ["ABI", "action", "asset", "calibration", "corpus", "decision", "external-capability", "font", "golden", "host", "image", "runtime", "schema", "source", "target", "threshold", "toolchain"]


def validate_task_id(task_id):
    if task_id not in ("WK-EXE-03", "WK-EXE-04", "WK-EXE-05", "WK-EXE-06"):
        raise ValueError("TASK_CONTRACT_DIGEST_MISMATCH")


def evaluate(task_id, raw_root, output):
    validate_task_id(task_id)
    raw_root = pathlib.Path(raw_root).resolve()
    output = pathlib.Path(output).resolve()
    if raw_root == output or raw_root in output.parents:
        raise ValueError("VALIDATOR_RAW_WRITE")
    if output.exists() or output.is_symlink():
        raise ValueError("verdict output exists")
    manifest = strict_loads((raw_root / "raw-capture.v1.json").read_text(encoding="utf-8"))
    if manifest.get("schema") != RAW_SCHEMA or manifest.get("task_id") != task_id:
        raise ValueError("TASK_CONTRACT_DIGEST_MISMATCH")
    want_root = manifest["raw_capture_root_sha256"]
    root_copy = dict(manifest)
    root_copy["raw_capture_root_sha256"] = "0" * 64
    if sha(b"tetra-bootstrap-raw-capture-v1\0" + canonical(root_copy)) != want_root:
        raise ValueError("RAW_CAPTURE_ROOT_MISMATCH")
    objects = {}
    for row in manifest["objects"]:
        relative = pathlib.PurePosixPath(row["path"])
        if relative.is_absolute() or ".." in relative.parts:
            raise ValueError("RAW_OBJECT_PATH_INVALID")
        data = (raw_root / pathlib.Path(*relative.parts)).read_bytes()
        verify_object_bytes(row, data)
        objects[row["id"]] = data
    contracts = _proof_authority(objects["proof-modules"])
    rows = []
    for predecessor in manifest["predecessors"]:
        task = predecessor["task_id"]
        envelope_bytes = objects[predecessor["envelope_object_id"]]
        envelope = strict_loads(envelope_bytes.decode("utf-8"))
        if envelope.get("task_id") != task:
            raise ValueError("TASK_PREDECESSOR_INVALID")
        _verify_envelope(envelope)
        claims = contracts.get(task)
        if claims is None:
            raise ValueError("CLAIM_PLAN_ABSENT")
        passed = set()
        for claim in claims:
            if claim["kind"] != "DECLARED_OUTPUT":
                continue
            if len(claim["outputs"]) != 1:
                raise ValueError("CLAIM_INPUT_SET_MISMATCH")
            locator = claim["outputs"][0]
            if "/execution-kernel/wk-exe-" in locator:
                observed = sha(envelope_bytes)
            else:
                captured = _snapshot(predecessor["outputs"], locator)
                declared = _snapshot(envelope["outputs"], locator)
                for key in ("kind", "bytes_u64", "sha256"):
                    if captured[key] != declared[key]:
                        raise ValueError("TASK_INPUT_DIGEST_MISMATCH")
                observed = captured["sha256"]
            rows.append({"task_id": task, "claim_id": claim["id"], "verdict": "PASS", "observed_sha256": observed})
            passed.add(claim["id"])
        for claim in claims:
            if claim["kind"] == "TASK_AGGREGATE":
                if any(item not in passed for item in claim["required"]):
                    raise ValueError("TASK_DOMAIN_RULE_REJECTED")
                observed = sha("\0".join(claim["required"]).encode("utf-8"))
                rows.append({"task_id": task, "claim_id": claim["id"], "verdict": "PASS", "observed_sha256": observed})
    vector = canonical(rows)
    verdict = {
        "schema": ENGINE_SCHEMA,
        "task_id": task_id,
        "engine_identity": _identity(),
        "raw_capture_root_sha256": want_root,
        "claim_vector_hex": vector.hex(),
        "vector_sha256": sha(b"tetra-bootstrap-claim-vector-v1\0" + vector),
        "accepted_claim_count": len(rows),
        "rejected_claim_count": 0,
        "failure_code_set": failure_codes(),
        "invalidation_keys": invalidation_keys(),
        "verdict": "PASS",
        "verdict_root_sha256": "0" * 64,
    }
    verdict["verdict_root_sha256"] = sha(b"tetra-bootstrap-engine-verdict-v1\0" + canonical(verdict))
    output.parent.mkdir(parents=True, exist_ok=True)
    fd = os.open(output, os.O_WRONLY | os.O_CREAT | os.O_EXCL, 0o600)
    with os.fdopen(fd, "wb") as stream:
        stream.write(canonical(verdict) + b"\n")


def main(argv):
    if len(argv) != 7 or argv[0] != "evaluate" or argv[1] != "--task" or argv[3] != "--raw-root" or argv[5] != "--out":
        print("usage: engine.py evaluate --task ID --raw-root ABS --out ABS", file=sys.stderr)
        return 2
    try:
        evaluate(argv[2], argv[4], argv[6])
    except Exception as error:
        print(error, file=sys.stderr)
        return 23
    return 0


if __name__ == "__main__":
    raise SystemExit(main(sys.argv[1:]))
