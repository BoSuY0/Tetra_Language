#!/usr/bin/env bash
set -euo pipefail

usage() {
  printf '%s\n' \
    'usage: v1-toolchain.sh --verify' \
    '       v1-toolchain.sh --verify-lock LOCK --schema SCHEMA --expected-lanes 5' \
    '       v1-toolchain.sh --exec [--lane LANE] [--] COMMAND [ARG ...]' \
    '       v1-toolchain.sh --exec-trace [--lane LANE] [--] COMMAND [ARG ...]' >&2
}

if [[ $# -eq 0 ]]; then
  usage
  exit 64
fi

script_path=${BASH_SOURCE[0]}
script_dir=${script_path%/*}
if [[ ${script_dir} == "${script_path}" ]]; then
  script_dir=.
fi
cd -- "${script_dir}/../.."
repo_root=${PWD}

mode=
lock_path=docs/release/v1_0/toolchain-lock.v2.json
schema_path=docs/contracts/release/toolchain-lock.v2.schema.json
expected_lanes=5
lane_kind=GO_RELEASE_TOOLS
command_argv=()

case $1 in
  --verify)
    mode=verify
    shift
    ;;
  --verify-lock)
    mode=verify
    shift
    if [[ $# -eq 0 ]]; then
      usage
      exit 64
    fi
    lock_path=$1
    shift
    ;;
  --exec)
    mode=exec
    shift
    ;;
  --exec-trace)
    mode=exec-trace
    shift
    ;;
  *)
    usage
    exit 64
    ;;
esac

while [[ $# -gt 0 ]]; do
  case $1 in
    --schema)
      [[ $# -ge 2 ]] || { usage; exit 64; }
      schema_path=$2
      shift 2
      ;;
    --lock)
      [[ $# -ge 2 ]] || { usage; exit 64; }
      lock_path=$2
      shift 2
      ;;
    --expected-lanes)
      [[ $# -ge 2 ]] || { usage; exit 64; }
      expected_lanes=$2
      shift 2
      ;;
    --lane)
      [[ $# -ge 2 ]] || { usage; exit 64; }
      lane_kind=$2
      shift 2
      ;;
    --)
      shift
      command_argv=("$@")
      break
      ;;
    *)
      if [[ ${mode} == exec || ${mode} == exec-trace ]]; then
        command_argv=("$@")
        break
      fi
      usage
      exit 64
      ;;
  esac
done

if [[ ${mode} == exec || ${mode} == exec-trace ]]; then
  if [[ ${#command_argv[@]} -eq 0 ]]; then
    usage
    exit 64
  fi
fi

python_source=
IFS= read -r -d '' python_source <<'PY' || true
from __future__ import annotations

import hashlib
import json
import os
from pathlib import Path
import re
import struct
import subprocess
import sys
import tempfile


SCHEMA_URI = "https://tetra-lang.org/schemas/release/toolchain-lock.v2.schema.json"
SCHEMA_PREFIX = "https://tetra-lang.org/schemas/release/"
SCHEMA_DIGESTS = {
    "a8-product-review-set.v1.schema.json": "f1f813cb6b72b9c30a78681779a99d78f52ba1e5c361dc8667904ee67fa2e60e",
    "a8-product-review-subject.v1.schema.json": "f39f327683abccf0f56bb3070b4220a491806df93cb0be2c64762607da5a8213",
    "a8-product-review.v1.schema.json": "77f333cc306dd1e3ce50519096936b01298d25602dd20ef9e35ec25e977be7db",
    "architecture-decision-binding.v1.schema.json": "4dab206ff30b07a9ffe903deddc7a31ccb56cdd3bbfbf1a4947c7763309449f2",
    "argv-profile.v1.schema.json": "b913d391ed591270cf69330386cff7252e5936d6133cbf10b9b4fa32507728e6",
    "argv-substitution.v1.schema.json": "55b37e5718c71b43adf5054232917e4448c2ac411bae5dd519f52ffc82d75a07",
    "authentication-object.v1.schema.json": "ef4ded6f7ec3588c9fab3506fea5ae5376061d8039a6cc8c555109cd867cd366",
    "author-disjointness.v1.schema.json": "ac39e0eeaf0e22d4abafde605d1d05a038f9e7917b015c9536f5e70ad89bb13e",
    "command-io-row.v1.schema.json": "2b9f291f40dfa2c02542cc8d6f8bd3d040d0c429c9f545fc97b8e8fa2736b7bc",
    "environment-row.v1.schema.json": "0f30e9ae27ad3cf24b9ee91dd1244c93f2fb3bcc6041ad75f337b73266d9274f",
    "failure-receipt.v1.schema.json": "6788bbab4dc6cc4b5739f1d8ac22db3d4364141457cfd1b8cb39f73b23d943e4",
    "fd-map-row.v1.schema.json": "6859158abd50c8e0a834d08c122b5877e169533f377d1c9d125bb3c91dbafeb2",
    "limit-profile.v1.schema.json": "7ee8da2fe9e7bd2ecf6fb92ec136a1d99b7167866463dbce2a62a25b0c7c2905",
    "mutation-receipt-set.v1.schema.json": "cfeb69632b75e9eb9377b04a3a7c844bab48dbbc25c1f06db28529d0f3a3962c",
    "mutation-receipt.v1.schema.json": "92746581dee88499f60df413f0af943d10dc8cbecf9c5951bea9720644123d02",
    "native-bootstrap-source-lock.v2.schema.json": "d5ce4b5d52676f140104d9d055a0787ee6c3cfc9d56c473368fd3f584f952ab5",
    "native-bootstrap-source-row.v2.schema.json": "4f98174e503b9f9f967453aef89527e371d98a37c476d9539603b8df6079fe73",
    "native-command-source-registry.v1.schema.json": "f1d17fbb485999321f8d016f3ddc452091ff64c81624e0cd2064f639703f7626",
    "native-command-source-row.v1.schema.json": "5c0610da75bdbccfb23ab739fcabc2cc3b177ba61ab9552e561aab95b33e00cd",
    "nonclaim-set.v1.schema.json": "edeb472417851f5152269566580429425b2d7ad05bf6988e26f6409efd34fe71",
    "object-binding.v1.schema.json": "af24c439438fb0e81135a36dfc06b34762a7b39d4292a895200b9560784dcbf0",
    "qualification-gate-row.v2.schema.json": "2dcb00f68c15327e0d24b44e402bc5eea770d7e2beaa27485920c94190690c2c",
    "qualification.v2.schema.json": "520eaf3992b97f1408532f30be304dedb7b1b1439965dabc2cd4f88b94b76fbb",
    "review-finding-row.v1.schema.json": "238ef0c169cf95e9ee7635ef19f29e5c823385b7f3dfdb884348af4c3f062def",
    "schema-result-row.v1.schema.json": "9d42f8d87777c22526a4e286260f3bd7b270d981d2cff877515ca40e3cb675af",
    "schema-validation-set.v1.schema.json": "1c7f402f449fb2da2b6646b7ad10bd3407c8119c1da4726c905f4038348e5665",
    "schema-vector-row.v1.schema.json": "959d19394581f009ea40d16a7c10e4df43eea925ff000984eacee76aebbc78af",
    "source-digest-row.v1.schema.json": "3ff5a01c080b0311b5e65892572bc6f9c0359cbd01083a27c7eff5d7f3a3c956",
    "source-digest-set.v1.schema.json": "57592596b67bf619d5f7d3c5642902257a615497ac0d7bacc8c63941d8424062",
    "source-file-binding.v1.schema.json": "ee2167edce3383c1ceb9d65068a2673451049b8d7d4d715228a38cac81151de9",
    "source-redirect-row.v1.schema.json": "105425f34c84407f0a7b1f1a1a774cee8e57fb42dca9a9aca0c06b50bdd9a684",
    "toolchain-lane-row.v2.schema.json": "fad217cfd47cbf0c015b7c20b71685d59468fe852b5a9971b68dcceff51ef901",
    "toolchain-lock.v2.schema.json": "c23365ad135acd9563ea63844a0730b614e799b57121df1e7c6b2ad1ce88b4a5",
}
LANE_ORDER = (
    "GO_RELEASE_TOOLS",
    "TETRA_NATIVE",
    "LINUX_TRACE_KERNEL_NATIVE",
    "SURFACE_HOST_NATIVE",
    "ACTOR_BROKER_NATIVE",
)
MAX_DOCUMENT_BYTES = 256 << 20
IDENTITY_COMMENT = re.compile(
    r"Identity domain (?P<domain>[^;]+); outer ID key (?P<key>[a-z0-9_]+);"
)
ENVIRONMENT_NAME = re.compile(r"^[A-Za-z_][A-Za-z0-9_]*$")
FORBIDDEN_EXECUTABLES = {"as", "cc", "gcc", "g++", "c++", "ld", "ld.bfd", "ld.gold"}


class ContractError(Exception):
    pass


def duplicate_reject(pairs):
    result = {}
    for key, value in pairs:
        if key in result:
            raise ContractError(f"duplicate JSON key: {key}")
        result[key] = value
    return result


def parse_json(raw: bytes, subject: str):
    if not raw or len(raw) > MAX_DOCUMENT_BYTES:
        raise ContractError(f"{subject} byte limit mismatch")
    try:
        text = raw.decode("utf-8")
    except UnicodeDecodeError as error:
        raise ContractError(f"{subject} is not UTF-8") from error
    if text.startswith("\ufeff"):
        raise ContractError(f"{subject} contains a BOM")
    try:
        value = json.loads(
            text,
            object_pairs_hook=duplicate_reject,
            parse_float=lambda _: (_ for _ in ()).throw(
                ContractError(f"{subject} contains a non-integer number")
            ),
            parse_constant=lambda _: (_ for _ in ()).throw(
                ContractError(f"{subject} contains a non-finite number")
            ),
        )
    except ContractError:
        raise
    except (json.JSONDecodeError, UnicodeError) as error:
        raise ContractError(f"{subject} is invalid JSON") from error
    return value


def string_jcs(value: str) -> bytes:
    try:
        return json.dumps(value, ensure_ascii=False, separators=(",", ":")).encode("utf-8")
    except UnicodeEncodeError as error:
        raise ContractError("string contains an invalid Unicode scalar") from error


def utf16_key(value: str) -> bytes:
    return value.encode("utf-16-be", "surrogatepass")


def canonical(value) -> bytes:
    if value is None:
        return b"null"
    if value is True:
        return b"true"
    if value is False:
        return b"false"
    if isinstance(value, int):
        if value < -9007199254740991 or value > 9007199254740991:
            raise ContractError("integer is outside the exact I-JSON range")
        return str(value).encode("ascii")
    if isinstance(value, str):
        return string_jcs(value)
    if isinstance(value, list):
        return b"[" + b",".join(canonical(item) for item in value) + b"]"
    if isinstance(value, dict):
        rows = []
        for key in sorted(value, key=utf16_key):
            if not isinstance(key, str):
                raise ContractError("JSON object key is not a string")
            rows.append(string_jcs(key) + b":" + canonical(value[key]))
        return b"{" + b",".join(rows) + b"}"
    raise ContractError(f"unsupported JSON value type: {type(value).__name__}")


def framed_digest(domain: str, value) -> str:
    payload = canonical(value)
    frame = domain.encode("ascii") + b"\0" + struct.pack(">Q", len(payload)) + payload
    return hashlib.sha256(frame).hexdigest()


def pointer(document, fragment: str):
    if fragment in ("", "#"):
        return document
    if not fragment.startswith("#/"):
        raise ContractError(f"unsupported schema fragment: {fragment}")
    current = document
    for token in fragment[2:].split("/"):
        token = token.replace("~1", "/").replace("~0", "~")
        if not isinstance(current, dict) or token not in current:
            raise ContractError(f"unresolved schema fragment: {fragment}")
        current = current[token]
    return current


class SchemaStore:
    def __init__(self, schema_path: Path):
        self.root = schema_path.parent.resolve()
        self.cache = {}
        self.root_name = schema_path.name

    def load(self, name: str):
        if not name:
            name = self.root_name
        expected_digest = SCHEMA_DIGESTS.get(name)
        if expected_digest is None:
            raise ContractError(f"schema is outside the frozen closure: {name}")
        candidate = (self.root / name).resolve()
        try:
            candidate.relative_to(self.root)
        except ValueError as error:
            raise ContractError("schema reference escapes the schema root") from error
        if candidate.suffix != ".json" or not candidate.is_file():
            raise ContractError(f"schema reference is unavailable: {name}")
        key = str(candidate)
        if key not in self.cache:
            raw = candidate.read_bytes()
            if hashlib.sha256(raw).hexdigest() != expected_digest:
                raise ContractError(f"schema digest mismatch: {name}")
            self.cache[key] = parse_json(raw, f"schema {name}")
        return self.cache[key]

    def resolve(self, reference: str, current_name: str):
        if reference.startswith(SCHEMA_PREFIX):
            reference = reference[len(SCHEMA_PREFIX):]
        elif "://" in reference:
            raise ContractError(f"external schema reference is forbidden: {reference}")
        name, separator, suffix = reference.partition("#")
        target_name = name or current_name
        document = self.load(target_name)
        fragment = "#" + suffix if separator else ""
        return pointer(document, fragment), target_name


def type_matches(value, expected: str) -> bool:
    if expected == "object":
        return isinstance(value, dict)
    if expected == "array":
        return isinstance(value, list)
    if expected == "string":
        return isinstance(value, str)
    if expected == "integer":
        return isinstance(value, int) and not isinstance(value, bool)
    if expected == "number":
        return isinstance(value, int) and not isinstance(value, bool)
    if expected == "boolean":
        return isinstance(value, bool)
    if expected == "null":
        return value is None
    raise ContractError(f"unsupported schema type: {expected}")


def identity_check(value, schema, path: str):
    if not isinstance(value, dict):
        return
    comment = schema.get("$comment", "")
    match = IDENTITY_COMMENT.search(comment)
    if match is None:
        return
    key = match.group("key")
    observed = value.get(key)
    if not isinstance(observed, str) or not re.fullmatch(r"[0-9a-f]{64}", observed):
        raise ContractError(f"{path}: {key} is absent or malformed")
    body = dict(value)
    del body[key]
    expected = framed_digest(match.group("domain"), body)
    if observed != expected:
        raise ContractError(f"{path}: {key} identity mismatch")


def validate(value, schema, store: SchemaStore, current_name: str, path: str):
    if not isinstance(schema, dict):
        raise ContractError(f"{path}: schema node is not an object")
    if "$ref" in schema:
        target, target_name = store.resolve(schema["$ref"], current_name)
        validate(value, target, store, target_name, path)

    for branch in schema.get("allOf", []):
        validate(value, branch, store, current_name, path)

    if "oneOf" in schema:
        matches = 0
        for branch in schema["oneOf"]:
            try:
                validate(value, branch, store, current_name, path)
                matches += 1
            except ContractError:
                pass
        if matches != 1:
            raise ContractError(f"{path}: oneOf matched {matches} branches")

    expected_type = schema.get("type")
    if expected_type is not None:
        expected_types = expected_type if isinstance(expected_type, list) else [expected_type]
        if not any(type_matches(value, item) for item in expected_types):
            raise ContractError(f"{path}: type mismatch")
    if "const" in schema and value != schema["const"]:
        raise ContractError(f"{path}: const mismatch")
    if "enum" in schema and value not in schema["enum"]:
        raise ContractError(f"{path}: enum mismatch")

    if isinstance(value, dict):
        required = schema.get("required", [])
        missing = [key for key in required if key not in value]
        if missing:
            raise ContractError(f"{path}: required field absent: {missing[0]}")
        properties = schema.get("properties", {})
        for key, child in value.items():
            if key in properties:
                validate(child, properties[key], store, current_name, f"{path}/{key}")
            elif schema.get("additionalProperties") is False:
                raise ContractError(f"{path}: additional field present: {key}")
            elif isinstance(schema.get("additionalProperties"), dict):
                validate(
                    child,
                    schema["additionalProperties"],
                    store,
                    current_name,
                    f"{path}/{key}",
                )
    elif isinstance(value, list):
        if len(value) < schema.get("minItems", 0):
            raise ContractError(f"{path}: too few array items")
        if len(value) > schema.get("maxItems", len(value)):
            raise ContractError(f"{path}: too many array items")
        if schema.get("uniqueItems"):
            rows = [canonical(item) for item in value]
            if len(rows) != len(set(rows)):
                raise ContractError(f"{path}: duplicate array item")
        item_schema = schema.get("items")
        if isinstance(item_schema, dict):
            for index, child in enumerate(value):
                validate(child, item_schema, store, current_name, f"{path}/{index}")
    elif isinstance(value, str):
        if len(value) < schema.get("minLength", 0):
            raise ContractError(f"{path}: string is too short")
        if len(value) > schema.get("maxLength", len(value)):
            raise ContractError(f"{path}: string is too long")
        pattern = schema.get("pattern")
        if pattern is not None and re.search(pattern, value) is None:
            raise ContractError(f"{path}: pattern mismatch")
    elif isinstance(value, int) and not isinstance(value, bool):
        if value < schema.get("minimum", value):
            raise ContractError(f"{path}: integer is below minimum")
        if value > schema.get("maximum", value):
            raise ContractError(f"{path}: integer is above maximum")

    identity_check(value, schema, path)


def require_count(row, count_key: str, array_key: str):
    array = row.get(array_key)
    if not isinstance(array, list) or row.get(count_key) != len(array):
        raise ContractError(f"{count_key}/{array_key} mismatch")


def semantic_validate(lock, expected_lanes: int):
    if not isinstance(lock, dict) or lock.get("schema") != SCHEMA_URI:
        raise ContractError("toolchain lock schema mismatch")
    if lock.get("schema_version") != 2:
        raise ContractError("toolchain lock version mismatch")
    if expected_lanes != 5 or lock.get("lane_count") != expected_lanes:
        raise ContractError("toolchain lock lane count mismatch")
    lanes = lock.get("lanes")
    if not isinstance(lanes, list) or len(lanes) != expected_lanes:
        raise ContractError("toolchain lock lanes are absent")
    if [lane.get("lane_kind") for lane in lanes] != list(LANE_ORDER):
        raise ContractError("toolchain lock lane order mismatch")
    generation = lock.get("capsule_generation")
    if not isinstance(generation, int) or isinstance(generation, bool) or generation <= 0:
        raise ContractError("toolchain lock capsule generation is invalid")
    for index, lane in enumerate(lanes):
        if lane.get("ordinal") != index:
            raise ContractError("toolchain lane ordinal mismatch")
        if lane.get("capsule_generation") != generation:
            raise ContractError("toolchain lane generation mismatch")
        if lane.get("network_policy") != "NO_SOCKET":
            raise ContractError("toolchain lane network policy mismatch")
        for count_key, array_key in (
            ("capsule_member_count", "capsule_members"),
            ("product_materializer_count", "product_materializers"),
            ("direct_consumer_count", "direct_consumers"),
            ("source_input_count", "source_inputs"),
            ("semantic_input_count", "semantic_inputs"),
            ("output_count", "outputs"),
            ("invalidation_descendant_count", "invalidation_descendants"),
        ):
            require_count(lane, count_key, array_key)
        environment = lane.get("environment")
        if not isinstance(environment, list):
            raise ContractError("toolchain lane environment is absent")
        names = set()
        for env_index, row in enumerate(environment):
            if row.get("ordinal") != env_index:
                raise ContractError("toolchain environment ordinal mismatch")
            name = row.get("name")
            if not isinstance(name, str) or ENVIRONMENT_NAME.fullmatch(name) is None:
                raise ContractError("toolchain environment name is invalid")
            if name in names:
                raise ContractError("duplicate toolchain environment name")
            names.add(name)
    expected_rows = framed_digest("tetra.release.toolchain-lock.v2.ordered-rows", lanes)
    if lock.get("ordered_rows_sha256") != expected_rows:
        raise ContractError("toolchain lock ordered lane digest mismatch")


def resolve_repo_path(root: Path, raw: str, subject: str) -> Path:
    candidate = Path(raw)
    if not candidate.is_absolute():
        candidate = root / candidate
    candidate = candidate.resolve()
    if not candidate.is_file():
        raise ContractError(f"{subject} file is unavailable: {raw}")
    return candidate


def load_and_validate(root: Path, lock_raw_path: str, schema_raw_path: str, expected: int):
    schema_path = resolve_repo_path(root, schema_raw_path, "schema")
    schema_raw = schema_path.read_bytes()
    root_digest = SCHEMA_DIGESTS.get(schema_path.name)
    if root_digest is None or hashlib.sha256(schema_raw).hexdigest() != root_digest:
        raise ContractError("toolchain lock schema digest mismatch")
    schema = parse_json(schema_raw, "toolchain lock schema")
    if schema.get("$id") != SCHEMA_URI:
        raise ContractError("toolchain lock schema identity mismatch")

    lock_path = resolve_repo_path(root, lock_raw_path, "lock")
    lock_raw = lock_path.read_bytes()
    lock = parse_json(lock_raw, "toolchain lock")
    if canonical(lock) != lock_raw:
        raise ContractError("toolchain lock is not canonical RFC 8785 JSON")
    store = SchemaStore(schema_path)
    store.cache[str(schema_path)] = schema
    for schema_name in sorted(SCHEMA_DIGESTS):
        store.load(schema_name)
    validate(lock, schema, store, schema_path.name, "$")
    semantic_validate(lock, expected)
    return lock


def lane_environment(lane):
    environment = {}
    for row in lane["environment"]:
        environment[row["name"]] = row["value"]
    path = environment.get("PATH")
    if path is None or not path:
        raise ContractError("locked lane PATH is absent")
    for element in path.split(":"):
        if not element or not os.path.isabs(element):
            raise ContractError("locked lane PATH is not absolute")
    return environment


def resolve_executable(command: str, environment):
    if "/" in command:
        candidate = Path(command)
        if not candidate.is_absolute():
            raise ContractError("relative executable paths are forbidden")
        candidates = [candidate]
    else:
        candidates = [Path(directory) / command for directory in environment["PATH"].split(":")]
    matches = []
    for candidate in candidates:
        try:
            stat = candidate.stat()
        except OSError:
            continue
        if candidate.is_file() and stat.st_mode & 0o111:
            matches.append(candidate.resolve())
    if len(matches) != 1:
        raise ContractError("locked executable resolution is absent or ambiguous")
    return str(matches[0])


def execute(lock, lane_kind: str, argv, trace: bool):
    lanes = [lane for lane in lock["lanes"] if lane["lane_kind"] == lane_kind]
    if len(lanes) != 1:
        raise ContractError("selected toolchain lane is absent or ambiguous")
    lane = lanes[0]
    environment = lane_environment(lane)
    executable = resolve_executable(argv[0], environment)
    locked_argv = lane.get("argv", [])
    if locked_argv and argv[0] != locked_argv[0] and executable != locked_argv[0]:
        raise ContractError("command executable is outside the locked lane argv")
    child_argv = [executable, *argv[1:]]
    if not trace:
        os.execve(executable, child_argv, environment)

    tracer = resolve_executable("strace", environment)
    trace_fd, trace_path = tempfile.mkstemp(prefix="tetra-v1-exec-", suffix=".trace")
    os.close(trace_fd)
    try:
        trace_argv = [
            tracer, "-f", "-qq", "-s", "4096",
            "-e", "trace=process,network",
            "-o", trace_path, "--", *child_argv,
        ]
        result = subprocess.run(trace_argv, env=environment, check=False)
        trace_bytes = Path(trace_path).read_bytes()
        sys.stderr.buffer.write(trace_bytes)
        text = trace_bytes.decode("utf-8", errors="replace")
        for line in text.splitlines():
            if "execve(" not in line and "execveat(" not in line:
                continue
            strings = re.findall(r'"([^"]*)"', line)
            executable_name = strings[0] if strings else ""
            if "execveat(" in line and not executable_name and len(strings) > 1:
                executable_name = strings[1]
            if Path(executable_name).name in FORBIDDEN_EXECUTABLES:
                raise ContractError("forbidden compiler/linker child observed in exec trace")
        if re.search(r"\b(?:socket|socketpair|connect|bind|listen|accept|accept4)\(", text):
            raise ContractError("network syscall observed in NO_SOCKET lane")
        raise SystemExit(result.returncode)
    finally:
        try:
            os.unlink(trace_path)
        except FileNotFoundError:
            pass


def main():
    if len(sys.argv) < 7:
        raise ContractError("internal wrapper argument mismatch")
    mode, root_raw, lock_path, schema_path, expected_raw, lane_kind, *argv = sys.argv[1:]
    try:
        expected = int(expected_raw)
    except ValueError as error:
        raise ContractError("expected lane count is not an integer") from error
    root = Path(root_raw).resolve()
    lock = load_and_validate(root, lock_path, schema_path, expected)
    if mode == "verify":
        print(lock["lock_id"])
        return
    execute(lock, lane_kind, argv, mode == "exec-trace")


try:
    main()
except ContractError as error:
    print(f"v1-toolchain: {error}", file=sys.stderr)
    raise SystemExit(23)
PY

exec /usr/bin/python3 -I -S -c "${python_source}" \
  "${mode}" "${repo_root}" "${lock_path}" "${schema_path}" \
  "${expected_lanes}" "${lane_kind}" "${command_argv[@]}"
