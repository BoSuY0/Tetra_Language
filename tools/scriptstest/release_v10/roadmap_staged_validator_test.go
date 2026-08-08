package release_v10

import (
	"bytes"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"syscall"
	"testing"
	"unsafe"
)

func stagedValidatorPath(t *testing.T) string {
	t.Helper()
	return filepath.Join(
		repoRoot(t), "scripts", "release", "v1_0", "validate-v1-roadmap.py",
	)
}

func runValidatorPython(t *testing.T, program string, args ...string) []byte {
	t.Helper()
	commandArgs := append([]string{"-c", program, stagedValidatorPath(t)}, args...)
	cmd := exec.Command("python3", commandArgs...)
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("python validator probe failed: %v\n%s", err, out)
	}
	return out
}

type authoringValidatorFixture struct {
	root        string
	contextPath string
}

func newSealableMemfd(t *testing.T) *os.File {
	t.Helper()
	if runtime.GOOS != "linux" {
		t.Skip("authoring FD contract requires Linux memfd seals")
	}
	var syscallNumber uintptr
	switch runtime.GOARCH {
	case "amd64":
		syscallNumber = 319
	case "arm64":
		syscallNumber = 279
	case "386":
		syscallNumber = 356
	default:
		t.Skipf("memfd_create syscall number is not frozen for %s", runtime.GOARCH)
	}
	name := append([]byte("tetra-roadmap-authoring-report"), 0)
	descriptor, _, errno := syscall.Syscall(
		syscallNumber,
		uintptr(unsafe.Pointer(&name[0])),
		uintptr(0x0001|0x0002), // MFD_CLOEXEC | MFD_ALLOW_SEALING
		0,
	)
	if errno != 0 {
		t.Fatalf("memfd_create: %v", errno)
	}
	file := os.NewFile(descriptor, "tetra-roadmap-authoring-report")
	if file == nil {
		t.Fatal("os.NewFile returned nil for memfd")
	}
	if err := file.Chmod(0o600); err != nil {
		file.Close()
		t.Fatalf("chmod report memfd: %v", err)
	}
	return file
}

func runAuthoringValidator(
	t *testing.T, fixture authoringValidatorFixture,
) ([]byte, []byte, error) {
	t.Helper()
	rootFile, err := os.Open(fixture.root)
	if err != nil {
		t.Fatal(err)
	}
	defer rootFile.Close()
	contextFile, err := os.Open(fixture.contextPath)
	if err != nil {
		t.Fatal(err)
	}
	defer contextFile.Close()
	reportFile := newSealableMemfd(t)
	defer reportFile.Close()

	cmd := exec.Command(
		"python3", stagedValidatorPath(t),
		"--root-fd", "3", "--context-fd", "4", "--report-fd", "5", "--all",
	)
	cmd.ExtraFiles = []*os.File{rootFile, contextFile, reportFile}
	var stdout bytes.Buffer
	var stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	runErr := cmd.Run()
	if stdout.Len() != 0 {
		t.Fatalf("authoring FD validator wrote stdout: %s", stdout.Bytes())
	}
	info, statErr := reportFile.Stat()
	if statErr != nil {
		t.Fatal(statErr)
	}
	payload := make([]byte, info.Size())
	if len(payload) != 0 {
		if _, err := reportFile.ReadAt(payload, 0); err != nil {
			t.Fatalf("read authoring report memfd: %v", err)
		}
	}
	if runErr == nil {
		if _, err := reportFile.WriteAt([]byte("X"), 0); err == nil {
			t.Fatal("successful authoring report remained writable after PASS")
		}
		sealedPayload := make([]byte, len(payload))
		if _, err := reportFile.ReadAt(sealedPayload, 0); err != nil {
			t.Fatalf("post-write-attempt report readback: %v", err)
		}
		if !bytes.Equal(sealedPayload, payload) {
			t.Fatal("sealed report bytes changed after rejected rival write")
		}
	} else if info.Size() == 0 {
		if _, err := reportFile.WriteAt([]byte("F"), 0); err != nil {
			t.Fatalf("empty failed report was unexpectedly sealed: %v", err)
		}
		if err := reportFile.Truncate(0); err != nil {
			t.Fatalf("restore failed report memfd to empty: %v", err)
		}
	}
	return payload, stderr.Bytes(), runErr
}

func buildAuthoringValidatorFixture(t *testing.T) authoringValidatorFixture {
	t.Helper()
	return buildAuthoringValidatorFixtureWithMutation(t, "none")
}

func buildAuthoringValidatorFixtureWithTopologyMutation(
	t *testing.T, mutateTopology bool,
) authoringValidatorFixture {
	t.Helper()
	if mutateTopology {
		return buildAuthoringValidatorFixtureWithMutation(t, "topology")
	}
	return buildAuthoringValidatorFixtureWithMutation(t, "none")
}

func buildAuthoringValidatorFixtureWithMutation(
	t *testing.T, fixtureMutation string,
) authoringValidatorFixture {
	t.Helper()
	base := t.TempDir()
	root := filepath.Join(base, "validation-root")
	contextPath := filepath.Join(base, "authoring-context.json")
	program := `
import copy, hashlib, json, os, pathlib, re, runpy, struct, subprocess, sys, textwrap, time

validator_path, source_text, root_text, context_text, fixture_mutation = sys.argv[1:]
source = pathlib.Path(source_text)
root = pathlib.Path(root_text)
context_path = pathlib.Path(context_text)
if fixture_mutation not in {"none", "topology", "copy-chronology"}:
    raise RuntimeError("unrecognized fixture mutation: " + fixture_mutation)
root.mkdir(mode=0o700)
os.chmod(root, 0o700)
m = runpy.run_path(validator_path)
copy_started = time.monotonic_ns()

def target(relative):
    return root.joinpath(*pathlib.PurePosixPath(relative).parts)

def put(relative, payload):
    path = target(relative)
    path.parent.mkdir(parents=True, exist_ok=True, mode=0o700)
    if path.exists() or path.is_symlink():
        if path.is_dir() and not path.is_symlink():
            raise RuntimeError("fixture file collides with directory: " + relative)
        path.unlink()
    path.write_bytes(payload)
    os.chmod(path, 0o600)

def jput(relative, value):
    put(relative, m["jcs_canonicalize"](value, relative))

def sha(payload):
    return hashlib.sha256(payload).hexdigest()

def file_sha(relative):
    return sha(target(relative).read_bytes())

def sanitize_text(text):
    replacements = (
        (r"\bunknown\s+status\b", "unrecognized status"),
        (r"\bunknown\s+value\b", "unrecognized value"),
        (r"\bTODO\b", "planned-work marker"),
        (r"\bTBD\b", "predeclared marker"),
        (r"\bopen questions?\b", "resolved inquiry"),
        (r"\bask user\b", "use the external-action gate"),
        (r"\bask owner\b", "use the declared owner contract"),
        (r"\bneeds architecture approval\b", "consumes the frozen decision"),
        (r"\bhuman[- ]approved\b", "externally authorized"),
        (r"\breviewer TBD\b", "reviewer recorded"),
        (r"\bthreshold TBD\b", "threshold fixed"),
        (r"\bdecide later\b", "follow the frozen decision"),
    )
    for pattern, replacement in replacements:
        text = re.sub(pattern, replacement, text, flags=re.IGNORECASE)
    return (
        text.replace("\u200b", "").replace("\u200c", "")
        .replace("\u200d", "").replace("\u2060", "").replace("\ufeff", "")
    )

def wrap_active_markdown(text):
    result = []
    fenced = False
    for line in sanitize_text(text).splitlines():
        if line.startswith(chr(96) * 3):
            fenced = not fenced
            result.append(line)
            continue
        if fenced or len(line) <= 96 or line.startswith("|") or not line:
            result.append(line)
            continue
        leading = line[:len(line) - len(line.lstrip())]
        continuation = leading + ("  " if line.lstrip().startswith(("- ", "* ")) else "")
        wrapped = textwrap.wrap(
            line, width=96, subsequent_indent=continuation,
            break_long_words=False, break_on_hyphens=False,
        )
        for piece in wrapped:
            if len(piece) > 100:
                result.extend([chr(96) * 3 + "text", piece, chr(96) * 3])
            else:
                result.append(piece)
    return "\n".join(result) + ("\n" if text.endswith("\n") else "")

def normalize_child_decision(text):
    text = text.replace("Decision ID: TD-005-L", "Decision ID: " + tick + "TD-005-L" + tick)
    projections = (
        (
            "observed state",
            "- Current observed state: projected from the decision's repository provenance.",
        ),
        (
            "Hard constraints",
            "- Hard constraints: projected from its numbered normative requirements.",
        ),
        (
            "Affected modules",
            "- Affected modules/contracts: projected from its exact path and contract tables.",
        ),
        (
            "weighted",
            "- Alternatives and weighted matrix: projected from its scored adjudication.",
        ),
        (
            "Selected design",
            "- Selected design and invariants: projected from its normative selected contract.",
        ),
        (
            "invariants",
            "- Exact invariants: projected from its normative MUST and numbered invariants.",
        ),
        (
            "Concurrency",
            "- Concurrency/memory ordering: projected from its lifecycle ordering rules.",
        ),
        (
            "limit",
            "- Resource limits: projected from its exact bounded counts and byte ceilings.",
        ),
        (
            "Migration",
            "- Migration: projected from its implementation and transition sequence.",
        ),
        (
            "Compatibility",
            "- Compatibility: projected from its version and target boundary.",
        ),
        (
            "Rejected alternatives",
            "- Rejected alternatives: projected from alternatives marked rejected in the matrix.",
        ),
        (
            "Residual",
            "- Residual risks: projected from its remaining risks and nonclaims.",
        ),
    )
    missing = [line for term, line in projections if term.casefold() not in text.casefold()]
    if missing:
        text += (
            "\n## Fixture-local closed decision field projection\n\n"
            "This copied-root test index names existing semantic\n"
            "sections; it does not alter the production decision.\n\n"
            + "\n".join(missing) + "\n"
        )
    return text

def source_bytes(relative, semantic=False):
    path = source.joinpath(*pathlib.PurePosixPath(relative).parts)
    if semantic:
        if not path.is_file():
            raise RuntimeError("required semantic fixture source absent: " + relative)
        payload = path.read_bytes()
        if relative.endswith(".md") and relative != legacy_path:
            payload = sanitize_text(payload.decode("utf-8")).encode("utf-8")
        return payload
    if relative.endswith(".json"):
        return b"{}"
    if relative.endswith(".md"):
        return b"fixture contract\n"
    return b"fixture\n"

schema_paths = tuple(m["SCHEMA_DOCUMENT_IDS"])
workflow_graph_path = ".workflow/tetra-v1-roadmap-ultra-rearchitecture/task-graph.json"
actor_manifest_path = "docs/contracts/actors/actor-capability-manifest.v1.json"
legacy_path = (
    ".workflow/tetra-v1-roadmap-ultra-rearchitecture/legacy/"
    "roadmap-3bcbaace766234b6e4b841f721c41c368e6d3555b8d454dc85fc26fb6fb90bb6.md"
)
ledger_path = "docs/release/v1_0/technical_decision_ledger.md"
decision_paths = {
    decision_id: path.relative_to(m["ROOT"]).as_posix()
    for decision_id, path in m["DECISION_DOCUMENTS"].items()
}
semantic_paths = set(schema_paths) | {
    workflow_graph_path, actor_manifest_path, legacy_path, ledger_path,
    *decision_paths.values(), *m["CANONICAL_PREIMAGES"].keys(),
}

tick = chr(96)
repo_prefix = r"(?:\.workflow|\.github|docs|compiler|cli|tools|scripts|lib|examples)"
repo_pair = re.compile(
    tick + r"(?P<path>" + repo_prefix + r"/[^" + tick + r"\n]+)" + tick
    + r"\s*(?:=|:)\s*(?:\n\s*)?" + tick
    + r"(?P<digest>[0-9a-f]{64})" + tick
)
root_pair = re.compile(
    tick + r"(?P<path>(?:Dockerfile|install\.sh))" + tick
    + r"\s*(?:=|:)\s*(?:\n\s*)?" + tick
    + r"(?P<digest>[0-9a-f]{64})" + tick
)
decision_source_texts = {
    ledger_path: (source / ledger_path).read_text(encoding="utf-8"),
}
for relative in decision_paths.values():
    decision_source_texts[relative] = (source / relative).read_text(encoding="utf-8")
for text in decision_source_texts.values():
    for pattern in (repo_pair, root_pair):
        semantic_paths.update(match.group("path") for match in pattern.finditer(text))

for relative in sorted(semantic_paths, key=lambda item: item.encode("utf-8")):
    put(relative, source_bytes(relative, semantic=True))

product = json.loads((source / m["TASK_GRAPH_PATH"]).read_text(encoding="utf-8"))
seen_decisions = {
    decision for row in product["tasks"] for decision in row["decisions"]
}
product["tasks"][0]["decisions"].extend(sorted(m["ALL_DECISIONS"] - seen_decisions))
v2_graph = copy.deepcopy(product)
v2_graph.update({
    "schema": "tetra.v1.roadmap.task-graph.v2",
    "product_hard_edge_count": 240,
    "bootstrap_task_count": 6,
    "bootstrap_hard_edge_count": 5,
    "boundary_hard_edge_count": 1,
    "unified_node_count": 127,
    "unified_hard_edge_count": 246,
    "conditional_edge_count": 3,
    "bootstrap_boundary": {
        "from": "WK-EXE-06", "to": "V1-000",
        "kind": "BOOTSTRAP_TRUST_READY",
        "required_receipt": "BootstrapTrustBundleV1",
    },
})
v2_graph["bootstrap_tasks"] = []
for index in range(1, 7):
    task_id = "WK-EXE-%02d" % index
    predecessors = [] if index == 1 else ["WK-EXE-%02d" % (index - 1)]
    v2_graph["bootstrap_tasks"].append({
        "id": task_id,
        "barrier": index - 1,
        "unified_barrier": index - 1,
        "hard_predecessors": predecessors,
        "unified_hard_predecessors": predecessors,
    })
for row in v2_graph["tasks"]:
    row["unified_barrier"] = row["barrier"] + 6
    row["unified_hard_predecessors"] = (
        ["WK-EXE-06"] if row["id"] == "V1-000"
        else list(row["hard_predecessors"])
    )
if fixture_mutation == "topology":
    v2_graph["unified_hard_edge_count"] = 243
graph_raw = m["jcs_canonicalize"](v2_graph, "fixture V2 graph")
put(m["TASK_GRAPH_PATH"], graph_raw)

task_io = json.loads((source / m["CANONICAL_TASK_IO_PATH"]).read_text(encoding="utf-8"))
task_io["parallel_cohorts"] = [{
    "id": "ACTOR-P05-BCD-V1", "base_task": "V1-066A",
    "members": ["V1-066B", "V1-066C", "V1-066D"],
    "merge_order": ["V1-066B", "V1-066C", "V1-066D"],
    "integrator": "V1-066E", "member_base_policy": "EXACT_COMMON_BASE",
    "child_reseal_policy": "FORBIDDEN_AFTER_SIBLING_MERGE",
}]
per_process = {"standard": 512, "campaign": 1024, "external-publication": 512}
for name, profile in task_io["resource_profiles"].items():
    profile.pop("file_descriptors", None)
    profile["per_process_nofile"] = per_process[name]
    profile["fd_upper_bound"] = profile["pids"] * per_process[name]
for task in task_io["tasks"]:
    if task["task_id"] in {"V1-066B", "V1-066C", "V1-066D"}:
        for row in task["paths"]:
            if row["scope"] == "recursive" and row["access"] in {"write", "read_write"}:
                if row["role"] != "existing_modify":
                    raise RuntimeError(
                        "fixture refuses to hide an explicit recursive cohort output: "
                        + task["task_id"] + ":" + row["locator"]
                    )
                row.update({
                    "role": "existing_read", "access": "read",
                    "producer": "authority-baseline",
                    "baseline_producer": "authority-baseline",
                    "output_owner": None,
                    "producer_closure": ["authority-baseline"],
                    "baseline_state": "must_exist",
                })
task_io["graph_sha256"] = sha(graph_raw)
task_io_raw = m["jcs_canonicalize"](task_io, "fixture task IO")
put(m["WORKFLOW_TASK_IO_PATH"], task_io_raw)
put(m["CANONICAL_TASK_IO_PATH"], task_io_raw)

capabilities = json.loads((source / m["PLAN_CONTENT_PATHS"][3]).read_text(encoding="utf-8"))
jput(m["PLAN_CONTENT_PATHS"][3], capabilities)
evidence = json.loads((source / m["EVIDENCE_CONTRACTS_PATH"]).read_text(encoding="utf-8"))
evidence["task_io_sha256"] = sha(task_io_raw)
jput(m["EVIDENCE_CONTRACTS_PATH"], evidence)
coverage = json.loads((source / m["CANONICAL_COVERAGE_PATH"]).read_text(encoding="utf-8"))
coverage_raw = m["jcs_canonicalize"](coverage, "fixture coverage")
put(m["COVERAGE_MAP_PATH"], coverage_raw)
put(m["CANONICAL_COVERAGE_PATH"], coverage_raw)
put(
    m["PLAN_CONTENT_PATHS"][10],
    b"# Coverage matrix\n\nThe canonical JSON coverage map is the fixture authority.\n",
)
put(
    m["PLAN_CONTENT_PATHS"][11],
    b"# Dependency DAG\n\nThe canonical JSON graph is the fixture authority.\n",
)
put(
    m["ROADMAP_PATH"],
    wrap_active_markdown((source / m["ROADMAP_PATH"]).read_text(encoding="utf-8")).encode("utf-8"),
)

proof = {
    "schema": "tetra.v1.proof-policy.v1",
    "task_claim_plan_count": 121,
    "engine_count": 2,
    "engine_implementation_policy": "INDEPENDENT_PARSERS_NO_SHARED_TASK_CLAIM_LIBRARY",
    "seal_claim_evaluation": False,
    "claim_opcode_set": [
        "FILE_EXISTS", "FILE_ABSENT", "DIGEST_EQUALS", "BYTES_EQUALS",
        "JSON_SCHEMA_VALID", "JSON_POINTER_EQUALS", "SET_EQUALS",
        "ORDER_EQUALS", "DAG_ACYCLIC", "COMMAND_RESULT_EQUALS",
        "REGEX_MATCHES", "INTEGER_COMPARE", "RATIO_COMPARE",
        "MERKLE_ROOT_EQUALS", "MUTATION_CORPUS_ALL_REJECTED",
    ],
    "task_claim_plans": [],
}
for row in product["tasks"]:
    task_id = row["id"]
    proof["task_claim_plans"].append({
        "task_id": task_id,
        "claim_ids": ["claim:" + task_id],
        "claim_spec_sha256": sha(("claim:" + task_id).encode("ascii")),
        "claim_spec_operations": ["FILE_EXISTS"],
        "static_input_ids": [], "raw_object_schema_ids": [],
        "threshold_ids": [], "corpus_ids": [], "golden_ids": [],
        "native_plugins": [], "failure_code_set": ["FAIL:" + task_id],
    })
jput(m["PROOF_POLICY_PATH"], proof)

# Only baseline inputs are materialized. Planned new/generated paths remain
# absent so the validator exercises the roadmap's actual existence semantics.
recursive_baselines = set()
for task in task_io["tasks"]:
    for row in task["paths"]:
        if row["role"] not in {"existing_read", "existing_modify"}:
            continue
        relative = row["locator"]
        if relative in m["TRANSACTION_OUTPUT_PATHS"]:
            continue
        if row["scope"] == "recursive":
            recursive_baselines.add(relative)
        elif not target(relative).exists():
            put(relative, source_bytes(relative))

for relative in sorted(recursive_baselines, key=lambda item: item.encode("utf-8")):
    prefix = relative.rstrip("/") + "/"
    materialized = any(
        path.is_file() and path.relative_to(root).as_posix().startswith(prefix)
        for path in root.rglob("*")
    )
    if not materialized:
        put(prefix + ".tetra-authoring-fixture", b"fixture\n")

# Rebind every decision source row to the exact bytes inside this copied-root
# fixture. Multiple passes resolve the acyclic decision-document references.
for relative, text in decision_source_texts.items():
    text = sanitize_text(text)
    if relative != ledger_path:
        text = normalize_child_decision(text)
        text = text.replace(
            "Affected contracts and paths", "Affected modules and contracts",
        )
        text = text.replace(
            "Alternatives and weighted adjudication",
            "Alternatives, weighted adjudication, and rejected alternatives",
        )
        if not repo_pair.search(text) and not root_pair.search(text):
            text += (
                "\n## Fixture-local source digest binding\n\n- " + tick
                + "docs/contracts/release/"
                "v1-roadmap-execution-receipts.v1.schema.json" + tick
                + ":\n  " + tick + "0" * 64 + tick + ";\n"
            )
    if relative == ledger_path:
        before, marker, td015 = text.partition("## TD-015 —")
        if not marker:
            raise RuntimeError("fixture cannot locate TD-015")
        if "- Reviewers:" not in td015:
            td015 = td015.replace(
                "- Independent reviewers:", "- Reviewers:", 1,
            )
        receipt_binding = (
            "  - " + tick + "docs/contracts/release/"
            "v1-roadmap-execution-receipts.v1.schema.json" + tick
            + ":\n    " + tick
        )
        if receipt_binding not in td015:
            td015 = td015.replace(
                "- Source digests:\n",
                "- Source digests:\n" + receipt_binding + "0" * 64 + tick + ";\n",
                1,
            )
        text = before + marker + td015
    put(relative, text.encode("utf-8"))

# Sanitizing fixture prose may touch bytes inside a canonical preimage. Rebind
# each immediately following declaration before any path-digest cascade.
for relative, markers in m["CANONICAL_PREIMAGES"].items():
    text = target(relative).read_text(encoding="utf-8")
    for marker in markers:
        opener = tick * 3 + "text\n" + marker + "\n"
        if text.count(opener) == 0:
            text += (
                "\n## Fixture-local canonical preimage\n\n" + opener
                + "fixture_scope=validator-boundary-only\n" + tick * 3 + "\n\n"
            )
        elif text.count(opener) != 1:
            raise RuntimeError("fixture canonical marker is ambiguous: " + marker)
        payload, declaration_start = m["canonical_preimage_payload"](
            relative, text, marker,
        )
        declaration = text[declaration_start:declaration_start + 1024]
        next_fence = declaration.find(tick * 3 + "text\n")
        if next_fence >= 0:
            declaration = declaration[:next_fence]
        match = re.search(
            r"(?<![0-9a-f])[0-9a-f]{64}(?![0-9a-f])", declaration,
        )
        if match is None:
            declaration_line = (
                "Canonical SHA-256: " + tick + sha(payload) + tick + ".\n\n"
            )
            text = (
                text[:declaration_start] + declaration_line
                + text[declaration_start:]
            )
            continue
        start = declaration_start + match.start()
        end = declaration_start + match.end()
        text = text[:start] + sha(payload) + text[end:]
    put(relative, text.encode("utf-8"))

for iteration in range(64):
    changed = False
    for relative in sorted(decision_source_texts, key=lambda item: item.encode("utf-8")):
        text = target(relative).read_text(encoding="utf-8")
        matches = [*repo_pair.finditer(text), *root_pair.finditer(text)]
        for match in sorted(matches, key=lambda item: item.start("digest"), reverse=True):
            referenced = match.group("path")
            if not target(referenced).is_file():
                put(referenced, source_bytes(referenced))
            digest = file_sha(referenced)
            start, end = match.span("digest")
            text = text[:start] + digest + text[end:]
        payload = text.encode("utf-8")
        if payload != target(relative).read_bytes():
            put(relative, payload)
            changed = True
    if not changed:
        break
else:
    raise RuntimeError("decision digest rebinding did not converge")

def inventory_rows(include_pointer=True):
    rows = []
    for path in root.rglob("*"):
        if not path.is_file():
            continue
        relative = path.relative_to(root).as_posix()
        if not include_pointer and relative == m["PLAN_POINTER_PATH"]:
            continue
        payload = path.read_bytes()
        rows.append({
            "path": relative,
            "source": (
                "STAGED" if relative in m["TRANSACTION_OUTPUT_PATHS"]
                else "SNAPSHOT"
            ),
            "bytes_u64": str(len(payload)), "sha256": sha(payload),
        })
    rows.sort(key=lambda row: (
        0 if row["source"] == "SNAPSHOT" else 1,
        row["path"].encode("utf-8"),
    ))
    return rows

input_digest = m["inventory_digest"](inventory_rows(False), "INPUT")
task_row = v2_graph["tasks"][0]
task_id = task_row["id"]
declaration_ref = {
    "source_output_index":5, "row_kind":"TASK", "row_id":task_id,
}
key = b"fixture-root"
adjacency_root = sha(
    b"\x00" + struct.pack(">I", len(key)) + key + struct.pack(">I", 0)
)
invalidation = {
    "schema": "tetra.v1.invalidation-graph.v3",
    "plan_authority_sha256": "0" * 64,
    "task_io_sha256": sha(task_io_raw),
    "proof_registry_sha256": file_sha(m["PROOF_POLICY_PATH"]),
    "nodes": [{
        "node_key": "fixture-root", "node_kind": 1,
        "generation_ref": {
            "tag":2, "renderer_input_inventory_sha256":input_digest,
        },
        "declaration_ref": declaration_ref,
        "content_sha256": m["static_declaration_digest"](
            1, 5, "TASK", task_id, task_row,
        ),
    }],
    "direct_edges": [], "topological_order": ["fixture-root"],
    "adjacency_merkle_root_sha256": adjacency_root,
    "limits": {
        "max_nodes": 16384, "max_direct_edges": 65536,
        "max_out_degree": 512, "max_direct_inputs_per_task": 4096,
        "max_node_key_bytes": 256, "max_receipt_id_bytes": 256,
        "max_serialized_graph_bytes": 16777216,
        "max_traversal_node_visits": 16384,
        "max_traversal_edge_visits": 65536,
        "max_staleness_record_bytes": 16777216,
    },
}

reserved = {
    m["AUTHORITY_REGISTRY_PATH"], m["PLAN_INVALIDATION_PATH"],
    m["PLAN_POINTER_PATH"],
}
all_paths = {
    path.relative_to(root).as_posix()
    for path in root.rglob("*") if path.is_file()
} | reserved
entries = []
for relative in sorted(all_paths, key=lambda item: item.encode("utf-8")):
    pointer = relative == m["PLAN_POINTER_PATH"]
    entries.append({
        "path": relative, "kind": "FILE",
        "authority_class": "GENERATION_POINTER" if pointer else "CONTENT_AUTHORITY",
        "schema_id": "fixture.file.v1",
        "producer_id": "WK-EXE-04" if pointer else "WK-EXE-02",
        "required_by_ids": ["WK-EXE-05" if pointer else "WK-EXE-03"],
        "digest_rule": "SHA256_BYTES", "derivation_rule_ids": ["P40"],
        "excluded_from_manifest_content_rows": pointer,
    })
registry = {
    "schema": "tetra.v1.roadmap-authority-registry.v2",
    "registry_version": 2,
    "bootstrap_anchors": sorted(schema_paths, key=lambda item: item.encode("utf-8")),
    "derivation_rule_ids": ["P40", "P43"],
    "entries": entries,
}
jput(m["AUTHORITY_REGISTRY_PATH"], registry)

projected_invalidation = copy.deepcopy(invalidation)
projected_invalidation.pop("plan_authority_sha256")
projected_raw = m["jcs_canonicalize"](projected_invalidation, "projected invalidation")
projection_rows = []
for relative in m["PLAN_CONTENT_PATHS"]:
    payload = (
        projected_raw if relative == m["PLAN_INVALIDATION_PATH"]
        else target(relative).read_bytes()
    )
    path_bytes = relative.encode("utf-8")
    projection_rows.append(
        struct.pack(">I", len(path_bytes)) + path_bytes
        + struct.pack(">Q", len(payload)) + hashlib.sha256(payload).digest()
    )
content_root = hashlib.sha256(
    b"tetra-roadmap-plan-content-root-v1\x00"
    + struct.pack(">H", len(projection_rows)) + b"".join(projection_rows)
).digest()
plan_authority = hashlib.sha256(
    b"tetra-roadmap-plan-authority-v2\x00" + content_root
).hexdigest()
invalidation["plan_authority_sha256"] = plan_authority
jput(m["PLAN_INVALIDATION_PATH"], invalidation)

input_digest = m["inventory_digest"](inventory_rows(False), "INPUT")
content_rows = []
for entry in entries:
    if entry["authority_class"] != "CONTENT_AUTHORITY":
        continue
    relative = entry["path"]
    payload = target(relative).read_bytes()
    content_rows.append({
        "path": relative, "kind": "FILE", "schema_id": entry["schema_id"],
        "bytes_u64": str(len(payload)), "digest_rule": "SHA256_BYTES",
        "sha256": sha(payload),
    })
pointer = {
    "schema": "tetra.v1.authority-manifest.v2",
    "plan_generation_u64": "1",
    "captured_git_head": subprocess.check_output(
        ["git", "-C", str(source), "rev-parse", "HEAD"], text=True,
    ).strip(),
    "authority_registry_sha256": m["authority_registry_digest"](registry),
    "content_rows": content_rows,
    "content_row_count": len(content_rows),
    "content_merkle_root_sha256": m["authority_content_merkle"](content_rows),
    "content_merkle_policy": {
        "leaf_domain": "tetra-authority-content-row-v2\x00",
        "empty_domain": "tetra-authority-content-empty-v2\x00",
        "leaf_prefix": "00", "internal_prefix": "01",
        "path_length_prefix": "U32BE", "schema_id_length_prefix": "U32BE",
        "bytes_encoding": "PARSED_SEMANTIC_U64_AS_U64BE",
        "bytes_semantics": {
            "FILE": "RAW_FILE_PAYLOAD_BYTES",
            "TREE": "CHECKED_SUM_OF_REGULAR_FILE_PAYLOAD_BYTES",
        },
        "digest_encoding": "LOWER_HEX_TO_RAW32",
        "kind_mapping": {"FILE": 0, "TREE": 1},
        "digest_rule_mapping": {"SHA256_BYTES": 0, "TREE_V2": 1},
        "tree_shape": "RFC6962_LARGEST_POWER_OF_TWO_SPLIT",
    },
    "renderer_source_inventory_sha256": input_digest,
    "plan_authority_sha256": plan_authority,
}
jput(m["PLAN_POINTER_PATH"], pointer)

rows = inventory_rows()
input_digest = m["inventory_digest"](rows, "INPUT")
staged_digest = m["inventory_digest"](rows, "STAGED")
full_digest = m["inventory_digest"](rows, "VALIDATION")
root_info = root.stat()
root_identity = {
    "device_u64": str(root_info.st_dev), "inode_u64": str(root_info.st_ino),
    "owner_uid_u64": str(root_info.st_uid), "mode": "0700",
}
copy_finished = time.monotonic_ns()
copy_receipt = {
    "schema": "tetra.v1.authoring-stage-copy-receipt.v1",
    "provenance_scope": "CONTEXT_BOUND_RENDERER_PRODUCED_NOT_SOURCE_OR_STAGE_OBSERVED_BY_VALIDATOR",
    "validation_root_identity": root_identity,
    "captured_git_head": pointer["captured_git_head"],
    "input_inventory_sha256": input_digest,
    "original_stage_inventory_before_sha256": staged_digest,
    "original_stage_inventory_after_sha256": staged_digest,
    "copied_staged_subset_inventory_sha256": staged_digest,
    "validation_root_inventory_sha256": full_digest,
    "ordered_file_rows": rows,
    "transaction_output_count": 16,
    "projected_content_output_count": 15,
    "terminal_pointer_output_count": 1,
    "copy_policy": "NEW_INODE_BYTE_COPY_FSYNC_NO_SYMLINK_HARDLINK_REFLINK",
    "copied_bytes_u64": str(sum(
        int(row["bytes_u64"]) for row in rows if row["source"] == "STAGED"
    )),
    "copy_started_monotonic_ns_u64": str(copy_started),
    "copy_finished_monotonic_ns_u64": str(copy_finished),
    "resource_limits": m["AUTHORING_RESOURCE_LIMITS"],
}
if fixture_mutation == "copy-chronology":
    copy_receipt["copy_started_monotonic_ns_u64"] = str(copy_finished + 1)
context = {
    "schema": "tetra.v1.roadmap-authoring-validation-context.v1",
    "profile": "AUTHORING_NONPROMOTION", "promotion_eligible": False,
    "decision_authority": "user-delegated autonomous technical adjudication by GPT-5.6 Sol Ultra",
    "context_digest_domain": "tetra-roadmap-authoring-validation-context-v1\x00",
    "jcs_profile": m["AUTHORING_JCS_PROFILE"],
    "validation_root_identity": root_identity,
    "captured_git_head": pointer["captured_git_head"],
    "authority_registry_sha256": pointer["authority_registry_sha256"],
    "expected_authority_pointer_sha256": file_sha(m["PLAN_POINTER_PATH"]),
    "plan_authority_sha256": plan_authority,
    "input_inventory_sha256": input_digest,
    "staged_subset_inventory_sha256": staged_digest,
    "validation_root_inventory_sha256": full_digest,
    "stage_copy_receipt": copy_receipt,
    "stage_copy_receipt_sha256": m["domain_jcs_digest"](
        m["AUTHORING_STAGE_COPY_DOMAIN"], copy_receipt, "fixture copy receipt",
    ),
    "stage_copy_receipt_digest_domain": "tetra-authoring-stage-copy-receipt-v1\x00",
    "inventory_digest_policy": m["AUTHORING_INVENTORY_POLICY"],
    "resource_limits": m["AUTHORING_RESOURCE_LIMITS"],
    "nonclaims": m["AUTHORING_NONCLAIMS"], "file_rows": rows,
}
context_path.write_bytes(m["jcs_canonicalize"](context, "fixture authoring context"))
os.chmod(context_path, 0o400)
os.chmod(root, 0o700)
print(json.dumps({"files": len(rows), "staged": sum(row["source"] == "STAGED" for row in rows)}))
`
	cmd := exec.Command(
		"python3", "-c", program, stagedValidatorPath(t), repoRoot(t), root,
		contextPath, fixtureMutation,
	)
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("build authoring validator fixture: %v\n%s", err, out)
	}
	var summary struct {
		Files  int `json:"files"`
		Staged int `json:"staged"`
	}
	if err := json.Unmarshal(out, &summary); err != nil {
		t.Fatalf("decode fixture summary: %v\n%s", err, out)
	}
	if summary.Files < 16 || summary.Files > 4096 || summary.Staged != 16 {
		t.Fatalf("fixture inventory summary = %#v", summary)
	}
	return authoringValidatorFixture{root: root, contextPath: contextPath}
}

func TestRoadmapStagedValidatorAuthoringFDProfile(t *testing.T) {
	fixture := buildAuthoringValidatorFixture(t)
	payload, stderr, err := runAuthoringValidator(t, fixture)
	if err != nil {
		t.Fatalf("authoring FD validation failed: %v\n%s", err, stderr)
	}
	if len(stderr) != 0 {
		t.Fatalf("authoring FD validation wrote stderr: %s", stderr)
	}
	var report struct {
		Schema                 string            `json:"schema"`
		Profile                string            `json:"profile"`
		PromotionEligible      bool              `json:"promotion_eligible"`
		State                  string            `json:"state"`
		Result                 string            `json:"result"`
		ValidatorScope         string            `json:"validator_observation_scope"`
		ProductTasks           int               `json:"product_task_count"`
		ProductEdges           int               `json:"product_hard_edge_count"`
		ConditionalEdges       int               `json:"conditional_edge_count"`
		BootstrapNodes         int               `json:"bootstrap_node_count"`
		BootstrapEdges         int               `json:"bootstrap_hard_edge_count"`
		BoundaryEdges          int               `json:"product_bootstrap_boundary_hard_edge_count"`
		UnifiedNodes           int               `json:"unified_node_count"`
		UnifiedEdges           int               `json:"unified_hard_edge_count"`
		FullPass1              string            `json:"validation_full_pass1_sha256"`
		FullPass2              string            `json:"validation_full_pass2_sha256"`
		StagedPass1            string            `json:"staged_subset_pass1_sha256"`
		StagedPass2            string            `json:"staged_subset_pass2_sha256"`
		Nonclaims              map[string]string `json:"nonclaims"`
		Pass1Started           string            `json:"pass1_started_monotonic_ns_u64"`
		Pass1Finished          string            `json:"pass1_finished_monotonic_ns_u64"`
		Pass2Started           string            `json:"pass2_started_monotonic_ns_u64"`
		Pass2Finished          string            `json:"pass2_finished_monotonic_ns_u64"`
		ProducedMonotonicNSU64 string            `json:"produced_monotonic_ns_u64"`
	}
	if err := json.Unmarshal(payload, &report); err != nil {
		t.Fatalf("decode authoring report: %v\n%s", err, payload)
	}
	if report.Schema != "tetra.v1.roadmap-authoring-validation-report.v1" ||
		report.Profile != "AUTHORING_NONPROMOTION" || report.PromotionEligible ||
		report.State != "AUTHORING_VALIDATION_ONLY" || report.Result != "PASS" ||
		report.ValidatorScope != "COPIED_VALIDATION_ROOT_ONLY" {
		t.Fatalf("wrong authoring report identity: %#v", report)
	}
	if report.ProductTasks != 121 || report.ProductEdges != 240 ||
		report.ConditionalEdges != 3 || report.BootstrapNodes != 6 ||
		report.BootstrapEdges != 5 || report.BoundaryEdges != 1 ||
		report.UnifiedNodes != 127 || report.UnifiedEdges != 246 {
		t.Fatalf("wrong authoring topology counts: %#v", report)
	}
	if report.FullPass1 == "" || report.FullPass1 != report.FullPass2 ||
		report.StagedPass1 == "" || report.StagedPass1 != report.StagedPass2 {
		t.Fatalf("two-pass inventory mismatch: %#v", report)
	}
	if len(report.Nonclaims) != 8 {
		t.Fatalf("authoring report nonclaim count = %d", len(report.Nonclaims))
	}
	for name, value := range report.Nonclaims {
		if value != "NOT_CLAIMED_BY_AUTHORING_PROFILE" {
			t.Fatalf("nonclaim %s = %q", name, value)
		}
	}
	timestamps := []string{
		report.Pass1Started, report.Pass1Finished, report.Pass2Started,
		report.Pass2Finished, report.ProducedMonotonicNSU64,
	}
	for index := 1; index < len(timestamps); index++ {
		if len(timestamps[index]) < len(timestamps[index-1]) ||
			len(timestamps[index]) == len(timestamps[index-1]) &&
				timestamps[index] < timestamps[index-1] {
			t.Fatalf("nonmonotonic report timestamps: %v", timestamps)
		}
	}
}

func TestRoadmapStagedValidatorRejectsCoherentlyBoundTopologyMutation(t *testing.T) {
	fixture := buildAuthoringValidatorFixtureWithTopologyMutation(t, true)
	payload, stderr, runErr := runAuthoringValidator(t, fixture)
	if runErr == nil {
		t.Fatal("coherently bound unified-edge-count mutation unexpectedly passed")
	}
	if len(payload) != 0 {
		t.Fatalf("topology failure left %d unsealed report bytes", len(payload))
	}
	if !bytes.Contains(stderr, []byte("unified_hard_edge_count must equal 246")) {
		t.Fatalf("missing topology recomputation diagnostic: %s", stderr)
	}
}

func TestRoadmapStagedValidatorRejectsCopyChronologyInversion(t *testing.T) {
	fixture := buildAuthoringValidatorFixtureWithMutation(t, "copy-chronology")
	payload, stderr, runErr := runAuthoringValidator(t, fixture)
	if runErr == nil {
		t.Fatal("stage-copy chronology inversion unexpectedly passed")
	}
	if len(payload) != 0 {
		t.Fatalf("chronology failure left %d report bytes", len(payload))
	}
	if !bytes.Contains(stderr, []byte("stage-copy/validation chronology mismatch")) {
		t.Fatalf("missing copy-chronology diagnostic: %s", stderr)
	}
}

func TestRoadmapStagedValidatorCanonicalPrimitives(t *testing.T) {
	program := `
import json, runpy, sys
m = runpy.run_path(sys.argv[1])

duplicate_rejected = False
try:
    m["strict_json_loads"](b'{"a":1,"a":2}', "fixture")
except m["ValidationError"] as exc:
    duplicate_rejected = exc.category == "schema"

u64_rejections = []
for value in (0, "01", "18446744073709551616"):
    try:
        m["parse_semantic_u64"](value, "fixture")
    except m["ValidationError"]:
        u64_rejections.append(value)

fd_overflow_rejected = False
try:
    m["derive_fd_upper_bound"](2**63, 3)
except m["ValidationError"] as exc:
    fd_overflow_rejected = exc.category == "profiles"

preimage, attempt_id = m["publication_attempt_identity"](
    "FINAL", "11" * 32, "22" * 32, "33" * 32,
)
print(json.dumps({
    "duplicate_rejected": duplicate_rejected,
    "u64_max": m["parse_semantic_u64"]("18446744073709551615", "fixture"),
    "u64_rejections": u64_rejections,
    "fd_upper_bound": m["derive_fd_upper_bound"](512, 1024),
    "fd_overflow_rejected": fd_overflow_rejected,
    "preimage_hex": preimage.hex(),
    "attempt_id": attempt_id,
}, sort_keys=True))
`
	var got struct {
		DuplicateRejected  bool   `json:"duplicate_rejected"`
		U64Max             uint64 `json:"u64_max"`
		U64Rejections      []any  `json:"u64_rejections"`
		FDUpperBound       uint64 `json:"fd_upper_bound"`
		FDOverflowRejected bool   `json:"fd_overflow_rejected"`
		PreimageHex        string `json:"preimage_hex"`
		AttemptID          string `json:"attempt_id"`
	}
	if err := json.Unmarshal(runValidatorPython(t, program), &got); err != nil {
		t.Fatal(err)
	}
	if !got.DuplicateRejected {
		t.Fatal("strict JSON parser accepted a duplicate object key")
	}
	if got.U64Max != ^uint64(0) || len(got.U64Rejections) != 3 {
		t.Fatalf("semantic u64 result = %#v", got)
	}
	if got.FDUpperBound != 524288 || !got.FDOverflowRejected {
		t.Fatalf("FD derivation result = %#v", got)
	}
	domain := append([]byte("tetra-publication-attempt-v1\x00"), byte(1))
	preimage := append(domain, make([]byte, 0, 96)...)
	for _, value := range []byte{0x11, 0x22, 0x33} {
		preimage = append(preimage, repeatByte(value, 32)...)
	}
	if len(preimage) != 126 {
		t.Fatalf("test preimage length = %d, want 126", len(preimage))
	}
	wantID := sha256.Sum256(preimage)
	if got.PreimageHex != hex.EncodeToString(preimage) ||
		got.AttemptID != hex.EncodeToString(wantID[:]) {
		t.Fatalf("P45 preimage mismatch: %#v", got)
	}
}

func TestRoadmapStagedValidatorPrefixItemsSemantics(t *testing.T) {
	program := `
import json, runpy, sys
m = runpy.run_path(sys.argv[1])
schema_id = "https://tetra.invalid/schema/test/closed-tuple"
document = {
    "$schema": "https://json-schema.org/draft/2020-12/schema",
    "$id": schema_id,
    "type": "array",
    "minItems": 2,
    "maxItems": 2,
    "prefixItems": [
        {"type": "integer", "minimum": 1, "maximum": 1},
        {"type": "string", "const": "x"},
    ],
    "items": False,
}
store = m["ClosedSchemaStore"]({"fixture": document})
checked = store.verify_documents()
store.validate(schema_id, document, [1, "x"], "valid")

def rejected(value):
    try:
        store.validate(schema_id, document, value, "invalid")
    except m["ValidationError"] as exc:
        return exc.category == "schema"
    return False

print(json.dumps({
    "checked": checked,
    "wrong_first_rejected": rejected([2, "x"]),
    "wrong_second_rejected": rejected([1, "y"]),
    "extra_rejected": rejected([1, "x", "trailer"]),
}, sort_keys=True))
`
	var got struct {
		Checked             int  `json:"checked"`
		WrongFirstRejected  bool `json:"wrong_first_rejected"`
		WrongSecondRejected bool `json:"wrong_second_rejected"`
		ExtraRejected       bool `json:"extra_rejected"`
	}
	if err := json.Unmarshal(runValidatorPython(t, program), &got); err != nil {
		t.Fatal(err)
	}
	if got.Checked < 3 || !got.WrongFirstRejected ||
		!got.WrongSecondRejected || !got.ExtraRejected {
		t.Fatalf("prefixItems result = %#v", got)
	}
}

func TestRoadmapStagedValidatorTD016HistoricalSchemaAuthority(t *testing.T) {
	program := `
import hashlib, json, pathlib, re, runpy, sys
m = runpy.run_path(sys.argv[1])
ledger = (m["ROOT"] / "docs/release/v1_0/technical_decision_ledger.md").read_text(
    encoding="utf-8",
)
section = re.search(
    r"(?ms)^## TD-016\b.*?(?=^## TD-|\Z)",
    ledger,
)
if section is None:
    raise RuntimeError("TD-016 section absent")
section = section.group(0)

def repo_digest(relative):
    return hashlib.sha256((m["ROOT"] / relative).read_bytes()).hexdigest()

tick = chr(96)

def pair_pattern(path):
    return re.compile(
        re.escape(tick) + re.escape(path) + re.escape(tick)
        + r"\s*(?:=|:)\s*(?:\n\s*)?"
        + re.escape(tick) + r"(?P<digest>[0-9a-f]{64})" + re.escape(tick),
    )

def drop_pair(candidate, path):
    mutated, count = pair_pattern(path).subn("", candidate, count=1)
    if count != 1:
        raise RuntimeError("TD-016 fixture path absent: " + path)
    return mutated

def rejected(candidate):
    try:
        m["validate_td016_historical_schema_store_authority"](
            candidate,
            repo_digest_reader=repo_digest,
            verify_external=False,
        )
    except m["ValidationError"] as exc:
        return exc.category == "decisions"
    return False

v3 = "scripts/release/v1_0/roadmap_schema_stores_v3.py"
v2 = "scripts/release/v1_0/roadmap_schema_stores_v2.py"
p434_review = (
    ".workflow/tetra-v1-roadmap-ultra-rearchitecture/reviews/"
    "P434-nonauthor.md"
)
historical_go = "tools/internal/roadmapschemastore/historical_v1.go"
schema_test = "tools/scriptstest/release_v10/roadmap_v2_schema_test.go"

missing_v3 = drop_pair(section, v3)
v2_as_v5, v2_as_v5_count = re.subn(
    re.escape(tick) + re.escape(v3) + re.escape(tick),
    tick + v2 + tick,
    section,
    count=1,
)
if v2_as_v5_count != 1:
    raise RuntimeError("TD-016 v3 path absent for substitution")
missing_review = drop_pair(section, p434_review)
missing_go_and_test = drop_pair(drop_pair(section, historical_go), schema_test)
match = pair_pattern(v3).search(section)
if match is None:
    raise RuntimeError("TD-016 v3 digest absent")
duplicate_path = section[:match.end()] + "\n" + match.group(0) + section[match.end():]
heading = m["TD016_HISTORICAL_SCHEMA_STORE_AUTHORITY_HEADING"]
duplicate_heading = section.replace(heading, heading + "\n\n" + heading, 1)
external_injection = section.replace(
    heading + "\n",
    heading + "\nExternal source path: /forbidden/td016; SHA-256: "
    + "2" * 64 + "\n",
    1,
)
replacement = "0" * 64 if match.group("digest") != "0" * 64 else "1" * 64
digest_drift = (
    section[:match.start("digest")] + replacement + section[match.end("digest"):]
)

count = m["validate_td016_historical_schema_store_authority"](
    section,
    repo_digest_reader=repo_digest,
    verify_external=False,
)
print(json.dumps({
    "count": count,
    "missing_v3_rejected": rejected(missing_v3),
    "v2_as_v5_rejected": rejected(v2_as_v5),
    "missing_review_rejected": rejected(missing_review),
    "missing_go_and_test_rejected": rejected(missing_go_and_test),
    "digest_drift_rejected": rejected(digest_drift),
    "duplicate_path_rejected": rejected(duplicate_path),
    "duplicate_heading_rejected": rejected(duplicate_heading),
    "external_injection_rejected": rejected(external_injection),
}, sort_keys=True))
`
	var got struct {
		Count                     int  `json:"count"`
		MissingV3Rejected         bool `json:"missing_v3_rejected"`
		V2AsV5Rejected            bool `json:"v2_as_v5_rejected"`
		MissingReviewRejected     bool `json:"missing_review_rejected"`
		MissingGoAndTestRejected  bool `json:"missing_go_and_test_rejected"`
		DigestDriftRejected       bool `json:"digest_drift_rejected"`
		DuplicatePathRejected     bool `json:"duplicate_path_rejected"`
		DuplicateHeadingRejected  bool `json:"duplicate_heading_rejected"`
		ExternalInjectionRejected bool `json:"external_injection_rejected"`
	}
	if err := json.Unmarshal(runValidatorPython(t, program), &got); err != nil {
		t.Fatal(err)
	}
	if got.Count != 25 || !got.MissingV3Rejected || !got.V2AsV5Rejected ||
		!got.MissingReviewRejected || !got.MissingGoAndTestRejected ||
		!got.DigestDriftRejected || !got.DuplicatePathRejected ||
		!got.DuplicateHeadingRejected || !got.ExternalInjectionRejected {
		t.Fatalf("TD-016 historical authority result = %#v", got)
	}
}

func TestRoadmapStagedValidatorTransactionIdentityCrossLanguageVector(t *testing.T) {
	sequence := func(first byte, count int) []byte {
		value := make([]byte, count)
		for index := range value {
			value[index] = first + byte(index)
		}
		return value
	}
	controller := sequence(0x00, 32)
	boot := sequence(0x20, 16)
	plan := sequence(0x30, 32)
	nonce := sequence(0x50, 32)
	head := sequence(0x70, 20)
	const bootID = "20212223-2425-2627-2829-2a2b2c2d2e2f"

	var framed bytes.Buffer
	framed.WriteString("tetra-roadmap-transaction-id-v1\x00")
	for _, field := range [][]byte{controller, boot, plan, nonce, head} {
		if err := binary.Write(&framed, binary.BigEndian, uint32(len(field))); err != nil {
			t.Fatal(err)
		}
		framed.Write(field)
	}
	if framed.Len() != 184 {
		t.Fatalf("transaction preimage bytes = %d, want 184", framed.Len())
	}
	wantDigest := sha256.Sum256(framed.Bytes())
	const frozenDigest = "7a34c20b5fe292243d77f74884cf0765c95bcc98c3f422ca09faaab17a8e21e6"
	if hex.EncodeToString(wantDigest[:]) != frozenDigest {
		t.Fatalf("independent Go transaction vector drifted: %x", wantDigest)
	}
	unframed := append([]byte("tetra-roadmap-transaction-id-v1\x00"), controller...)
	unframed = append(unframed, boot...)
	unframed = append(unframed, plan...)
	unframed = append(unframed, nonce...)
	unframed = append(unframed, head...)
	if len(unframed) != 164 {
		t.Fatalf("legacy unframed control bytes = %d, want 164", len(unframed))
	}
	if sha256.Sum256(unframed) == wantDigest {
		t.Fatal("framed and legacy unframed transaction vectors alias")
	}

	program := `
import json, runpy, sys
m = runpy.run_path(sys.argv[1])
preimage, digest = m["roadmap_transaction_identity"](*sys.argv[2:7])
legacy_shape_rejected = False
try:
    m["roadmap_transaction_identity"](
        sys.argv[2], sys.argv[3].replace("-", ""),
        sys.argv[4], sys.argv[5], sys.argv[6],
    )
except m["ValidationError"] as exc:
    legacy_shape_rejected = exc.category == "schema"
print(json.dumps({
    "preimage_hex": preimage.hex(), "digest": digest,
    "preimage_bytes": len(preimage),
    "legacy_shape_rejected": legacy_shape_rejected,
}, sort_keys=True))
`
	var got struct {
		PreimageHex         string `json:"preimage_hex"`
		Digest              string `json:"digest"`
		PreimageBytes       int    `json:"preimage_bytes"`
		LegacyShapeRejected bool   `json:"legacy_shape_rejected"`
	}
	if err := json.Unmarshal(runValidatorPython(
		t, program, hex.EncodeToString(controller), bootID,
		hex.EncodeToString(plan), hex.EncodeToString(nonce),
		hex.EncodeToString(head),
	), &got); err != nil {
		t.Fatal(err)
	}
	if got.PreimageHex != hex.EncodeToString(framed.Bytes()) ||
		got.Digest != frozenDigest || got.PreimageBytes != 184 ||
		!got.LegacyShapeRejected {
		t.Fatalf("Python/Go transaction identity mismatch: %#v", got)
	}
}

func TestRoadmapStagedValidatorInventoryPositiveByteVector(t *testing.T) {
	program := `
import json, runpy, sys
m = runpy.run_path(sys.argv[1])
row = [{"path":"a", "source":"SNAPSHOT", "bytes_u64":"1", "sha256":"11" * 32}]
print(json.dumps({"digest":m["inventory_digest"](row, "INPUT")}))
`
	var got struct {
		Digest string `json:"digest"`
	}
	if err := json.Unmarshal(runValidatorPython(t, program), &got); err != nil {
		t.Fatal(err)
	}
	const want = "45a55e70b1b3e5ec48ad2d466bce54fdcdaeb79f7745d4532d4d0d3b96e333e3"
	if got.Digest != want {
		t.Fatalf("inventory vector = %s, want %s", got.Digest, want)
	}
}

func TestRoadmapStagedValidatorStaticGenerationCrossLanguageVector(t *testing.T) {
	rowDigest := repeatByte(0x11, 32)
	var row bytes.Buffer
	row.WriteByte(0)
	if err := binary.Write(&row, binary.BigEndian, uint32(1)); err != nil {
		t.Fatal(err)
	}
	row.WriteByte('a')
	if err := binary.Write(&row, binary.BigEndian, uint64(1)); err != nil {
		t.Fatal(err)
	}
	row.Write(rowDigest)
	var inputPreimage bytes.Buffer
	inputPreimage.WriteString("tetra-staged-input-inventory-v2\x00")
	if err := binary.Write(&inputPreimage, binary.BigEndian, uint32(1)); err != nil {
		t.Fatal(err)
	}
	if err := binary.Write(
		&inputPreimage, binary.BigEndian, uint32(row.Len()),
	); err != nil {
		t.Fatal(err)
	}
	inputPreimage.Write(row.Bytes())
	inputDigest := sha256.Sum256(inputPreimage.Bytes())
	const frozenInput = "45a55e70b1b3e5ec48ad2d466bce54fdcdaeb79f7745d4532d4d0d3b96e333e3"
	if hex.EncodeToString(inputDigest[:]) != frozenInput {
		t.Fatalf("independent Go INPUT vector drifted: %x", inputDigest)
	}
	staticPreimage := append([]byte{2}, inputDigest[:]...)
	runtimeInternal := append([]byte{0}, make([]byte, 8)...)
	runtimeInternal[len(runtimeInternal)-1] = 1
	var runtimeExternal bytes.Buffer
	runtimeExternal.WriteByte(1)
	if err := binary.Write(
		&runtimeExternal, binary.BigEndian, uint16(len("receipt-A")),
	); err != nil {
		t.Fatal(err)
	}
	runtimeExternal.WriteString("receipt-A")
	runtimeExternal.Write(repeatByte(0x22, 32))

	program := `
import json, runpy, sys
m = runpy.run_path(sys.argv[1])
rows = [{
    "path":"a", "source":"SNAPSHOT", "bytes_u64":"1",
    "sha256":"11" * 32,
}]
input_digest = m["inventory_digest"](rows, "INPUT")
static = m["static_plan_generation_preimage"]({
    "tag":2, "renderer_input_inventory_sha256":input_digest,
}, input_digest)
runtime0 = m["runtime_generation_preimage"]({
    "tag":0, "integration_generation_u64":"1",
})
runtime1 = m["runtime_generation_preimage"]({
    "tag":1, "receipt_id":"receipt-A", "receipt_sha256":"22" * 32,
})
static_runtime_rejected = False
try:
    m["runtime_generation_preimage"]({
        "tag":2, "renderer_input_inventory_sha256":input_digest,
    })
except m["ValidationError"] as exc:
    static_runtime_rejected = (
        exc.category == "invalidation"
        and "INVALIDATION_STATIC_TAG_IN_RUNTIME_RECEIPT" in exc.message
    )
print(json.dumps({
    "input_digest":input_digest, "static_hex":static.hex(),
    "runtime0_hex":runtime0.hex(), "runtime1_hex":runtime1.hex(),
    "static_runtime_rejected":static_runtime_rejected,
}, sort_keys=True))
`
	var got struct {
		InputDigest           string `json:"input_digest"`
		StaticHex             string `json:"static_hex"`
		Runtime0Hex           string `json:"runtime0_hex"`
		Runtime1Hex           string `json:"runtime1_hex"`
		StaticRuntimeRejected bool   `json:"static_runtime_rejected"`
	}
	if err := json.Unmarshal(runValidatorPython(t, program), &got); err != nil {
		t.Fatal(err)
	}
	if got.InputDigest != frozenInput ||
		got.StaticHex != hex.EncodeToString(staticPreimage) ||
		got.Runtime0Hex != hex.EncodeToString(runtimeInternal) ||
		got.Runtime1Hex != hex.EncodeToString(runtimeExternal.Bytes()) ||
		!got.StaticRuntimeRejected {
		t.Fatalf("P54 Go/Python generation vector mismatch: %#v", got)
	}
}

func TestRoadmapStagedValidatorStaticGenerationMalformedCorpus(t *testing.T) {
	program := `
import json, runpy, sys
m = runpy.run_path(sys.argv[1])
expected = "11" * 32

def rejected(value, code):
    try:
        m["static_plan_generation_preimage"](value, expected)
    except m["ValidationError"] as exc:
        return exc.category == "invalidation" and code in exc.message
    return False

cases = {
    "runtime_tag0": rejected(
        {"tag":0, "integration_generation_u64":"1"},
        "INVALIDATION_RUNTIME_TAG_IN_STATIC_PLAN",
    ),
    "runtime_tag1": rejected(
        {"tag":1, "receipt_id":"x", "receipt_sha256":"22" * 32},
        "INVALIDATION_RUNTIME_TAG_IN_STATIC_PLAN",
    ),
    "bool_tag": rejected(
        {"tag":True, "renderer_input_inventory_sha256":expected},
        "INVALIDATION_STATIC_GENERATION_TAG_INVALID",
    ),
    "float_tag": rejected(
        {"tag":2.0, "renderer_input_inventory_sha256":expected},
        "INVALIDATION_STATIC_GENERATION_TAG_INVALID",
    ),
    "missing_tag": rejected(
        {"renderer_input_inventory_sha256":expected},
        "INVALIDATION_STATIC_GENERATION_TAG_INVALID",
    ),
    "missing_digest": rejected(
        {"tag":2}, "INVALIDATION_STATIC_GENERATION_TAG_INVALID",
    ),
    "extra_field": rejected(
        {"tag":2, "renderer_input_inventory_sha256":expected, "extra":0},
        "INVALIDATION_STATIC_GENERATION_TAG_INVALID",
    ),
    "uppercase": rejected(
        {"tag":2, "renderer_input_inventory_sha256":"AA" * 32},
        "INVALIDATION_STATIC_INVENTORY_DIGEST_INVALID",
    ),
    "short": rejected(
        {"tag":2, "renderer_input_inventory_sha256":"11"},
        "INVALIDATION_STATIC_INVENTORY_DIGEST_INVALID",
    ),
    "all_zero": rejected(
        {"tag":2, "renderer_input_inventory_sha256":"00" * 32},
        "INVALIDATION_STATIC_INVENTORY_DIGEST_INVALID",
    ),
    "mismatch": rejected(
        {"tag":2, "renderer_input_inventory_sha256":"22" * 32},
        "INVALIDATION_STATIC_INVENTORY_MISMATCH",
    ),
}
duplicate_rejected = False
try:
    m["strict_json_loads"](
        '{"tag":2,"tag":2,"renderer_input_inventory_sha256":"' + expected + '"}',
        "static-generation", category="invalidation",
    )
except m["ValidationError"] as exc:
    duplicate_rejected = exc.category == "invalidation"
cases["duplicate_tag"] = duplicate_rejected
print(json.dumps(cases, sort_keys=True))
`
	var got map[string]bool
	if err := json.Unmarshal(runValidatorPython(t, program), &got); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{
		"runtime_tag0", "runtime_tag1", "bool_tag", "float_tag",
		"missing_tag", "missing_digest", "extra_field", "uppercase", "short",
		"all_zero", "mismatch", "duplicate_tag",
	} {
		if !got[name] {
			t.Fatalf("P54 malformed case %s did not fail closed: %#v", name, got)
		}
	}
}

func TestRoadmapStagedValidatorStaticInvalidationSnapshotBinding(t *testing.T) {
	program := `
import copy, hashlib, json, runpy, struct, sys
m = runpy.run_path(sys.argv[1])
snapshot = [{
    "path":"a", "source":"SNAPSHOT", "bytes_u64":"1",
    "sha256":"11" * 32,
}]
input_digest = m["inventory_digest"](snapshot, "INPUT")

def leaf(key):
    raw = key.encode("utf-8")
    framed = struct.pack(">I", len(raw)) + raw + struct.pack(">I", 0)
    return hashlib.sha256(b"\x00" + framed).digest()

left, right = leaf("a"), leaf("b")
adjacency = hashlib.sha256(b"\x01" + left + right).hexdigest()
generation = {"tag":2, "renderer_input_inventory_sha256":input_digest}
task_row = {"id":"V1-000"}
task_io_row = {"id":"IO-V1-000", "task_id":"V1-000"}
sources = {
    1:{"entries":[]}, 2:{"task_claim_plans":[]},
    4:{"capabilities":[]}, 5:{"tasks":[task_row]},
    7:{"tasks":[task_io_row]}, 8:{"contracts":[]},
    10:{"mappings":[], "new_task_coverage":{}, "cross_phase_references":{}},
}
input_ref = {
    "source_output_index":7, "row_kind":"TASK_INPUT", "row_id":"V1-000",
}
task_ref = {
    "source_output_index":5, "row_kind":"TASK", "row_id":"V1-000",
}
graph = {
    "schema":"tetra.v1.invalidation-graph.v3",
    "plan_authority_sha256":"21" * 32,
    "task_io_sha256":"22" * 32,
    "proof_registry_sha256":"23" * 32,
    "nodes":[
        {"node_key":"a", "node_kind":0, "generation_ref":generation,
         "declaration_ref":input_ref,
         "content_sha256":m["static_declaration_digest"](
             0, 7, "TASK_INPUT", "V1-000", task_io_row,
         )},
        {"node_key":"b", "node_kind":1, "generation_ref":generation,
         "declaration_ref":task_ref,
         "content_sha256":m["static_declaration_digest"](
             1, 5, "TASK", "V1-000", task_row,
         )},
    ],
    "direct_edges":[], "topological_order":["a", "b"],
    "adjacency_merkle_root_sha256":adjacency,
    "limits":{
        "max_nodes":16384, "max_direct_edges":65536, "max_out_degree":512,
        "max_direct_inputs_per_task":4096, "max_node_key_bytes":256,
        "max_receipt_id_bytes":256, "max_serialized_graph_bytes":16777216,
        "max_traversal_node_visits":16384, "max_traversal_edge_visits":65536,
        "max_staleness_record_bytes":16777216,
    },
}
stats = m["validate_invalidation_graph_structure"](
    graph, input_digest, sources,
)

one_node_mismatch = copy.deepcopy(graph)
one_node_mismatch["nodes"][1]["generation_ref"] = {
    "tag":2, "renderer_input_inventory_sha256":"44" * 32,
}
one_node_rejected = False
try:
    m["validate_invalidation_graph_structure"](
        one_node_mismatch, input_digest, sources,
    )
except m["ValidationError"] as exc:
    one_node_rejected = "INVALIDATION_STATIC_INVENTORY_MISMATCH" in exc.message

old_schema = copy.deepcopy(graph)
old_schema["schema"] = "tetra.v1.invalidation-graph.v2"
old_schema_rejected = False
try:
    m["validate_invalidation_graph_structure"](
        old_schema, input_digest, sources,
    )
except m["ValidationError"] as exc:
    old_schema_rejected = "INVALIDATION_GRAPH_SCHEMA_VERSION" in exc.message

mutated_snapshot = copy.deepcopy(snapshot)
mutated_snapshot[0]["sha256"] = "12" * 32
mutated_input = m["inventory_digest"](mutated_snapshot, "INPUT")
input_mutation_rejected = False
try:
    m["validate_invalidation_graph_structure"](graph, mutated_input, sources)
except m["ValidationError"] as exc:
    input_mutation_rejected = "INVALIDATION_STATIC_INVENTORY_MISMATCH" in exc.message

future_content = copy.deepcopy(graph)
future_content["nodes"][0]["content_sha256"] = hashlib.sha256(
    b"future-materialized-task-result"
).hexdigest()
future_content_rejected = False
try:
    m["validate_invalidation_graph_structure"](
        future_content, input_digest, sources,
    )
except m["ValidationError"] as exc:
    future_content_rejected = (
        "INVALIDATION_DECLARATION_DIGEST_MISMATCH" in exc.message
    )

output_path = m["TRANSACTION_OUTPUT_PATHS"][0]
with_output = snapshot + [{
    "path":output_path, "source":"STAGED", "bytes_u64":"2",
    "sha256":"51" * 32,
}]
changed_output = copy.deepcopy(with_output)
changed_output[1]["sha256"] = "52" * 32
output_stable = (
    m["inventory_digest"](with_output, "INPUT") == input_digest
    and m["inventory_digest"](changed_output, "INPUT") == input_digest
)
output_as_input_rejected = False
wrong_source = copy.deepcopy(with_output)
wrong_source[1]["source"] = "SNAPSHOT"
try:
    m["inventory_digest"](wrong_source, "INPUT")
except m["ValidationError"] as exc:
    output_as_input_rejected = exc.category == "inventory"

alternate_bindings_rejected = True
alternate_digests = (
    m["inventory_digest"](with_output, "STAGED"),
    m["inventory_digest"](with_output, "VALIDATION"),
    graph["plan_authority_sha256"],
    hashlib.sha256(b"output-3-invalidation-authority").hexdigest(),
    hashlib.sha256(b"generation-pointer-authority").hexdigest(),
)
for digest in alternate_digests:
    try:
        m["static_plan_generation_preimage"]({
            "tag":2, "renderer_input_inventory_sha256":digest,
        }, input_digest)
    except m["ValidationError"] as exc:
        alternate_bindings_rejected = (
            alternate_bindings_rejected
            and "INVALIDATION_STATIC_INVENTORY_MISMATCH" in exc.message
        )
    else:
        alternate_bindings_rejected = False

cross_bound = m["cross_bind_static_input_inventory"](
    input_digest, input_digest, input_digest, input_digest,
) == input_digest
cross_mismatch_rejected = False
try:
    m["cross_bind_static_input_inventory"](
        input_digest, input_digest, "66" * 32, input_digest,
    )
except m["ValidationError"] as exc:
    cross_mismatch_rejected = "INVALIDATION_STATIC_INVENTORY_MISMATCH" in exc.message

print(json.dumps({
    "nodes":stats["nodes"], "one_node_rejected":one_node_rejected,
    "old_schema_rejected":old_schema_rejected,
    "input_mutation_rejected":input_mutation_rejected,
    "output_stable":output_stable,
    "output_as_input_rejected":output_as_input_rejected,
    "alternate_bindings_rejected":alternate_bindings_rejected,
    "future_content_rejected":future_content_rejected,
    "cross_bound":cross_bound,
    "cross_mismatch_rejected":cross_mismatch_rejected,
}, sort_keys=True))
`
	var got struct {
		Nodes                     int  `json:"nodes"`
		OneNodeRejected           bool `json:"one_node_rejected"`
		OldSchemaRejected         bool `json:"old_schema_rejected"`
		InputMutationRejected     bool `json:"input_mutation_rejected"`
		OutputStable              bool `json:"output_stable"`
		OutputAsInputRejected     bool `json:"output_as_input_rejected"`
		AlternateBindingsRejected bool `json:"alternate_bindings_rejected"`
		FutureContentRejected     bool `json:"future_content_rejected"`
		CrossBound                bool `json:"cross_bound"`
		CrossMismatchRejected     bool `json:"cross_mismatch_rejected"`
	}
	if err := json.Unmarshal(runValidatorPython(t, program), &got); err != nil {
		t.Fatal(err)
	}
	if got.Nodes != 2 || !got.OneNodeRejected || !got.OldSchemaRejected ||
		!got.InputMutationRejected || !got.OutputStable ||
		!got.OutputAsInputRejected || !got.AlternateBindingsRejected ||
		!got.FutureContentRejected || !got.CrossBound ||
		!got.CrossMismatchRejected {
		t.Fatalf("P54 snapshot binding result = %#v", got)
	}
}

func TestRoadmapStagedValidatorStaticDeclarationCrossLanguageVector(t *testing.T) {
	rowJCS := []byte(`{"id":"V1-000"}`)
	var preimage bytes.Buffer
	preimage.WriteString("tetra-static-declaration-row-v1\x00")
	preimage.WriteByte(1)
	preimage.WriteByte(7)
	for _, field := range [][]byte{[]byte("TASK"), []byte("V1-000"), rowJCS} {
		if err := binary.Write(
			&preimage, binary.BigEndian, uint32(len(field)),
		); err != nil {
			t.Fatal(err)
		}
		preimage.Write(field)
	}
	wantDigest := sha256.Sum256(preimage.Bytes())
	const frozenDigest = "7594f8f4934fbc8fa1f5ad589df1eebd3dbd9a04711612c3a58d0e2684a658c6"
	if hex.EncodeToString(wantDigest[:]) != frozenDigest {
		t.Fatalf("independent declaration vector drifted: %x", wantDigest)
	}

	program := `
import json, runpy, sys
m = runpy.run_path(sys.argv[1])
row = {"id":"V1-000"}
preimage = m["static_declaration_preimage"](
    1, 7, "TASK", "V1-000", row,
)
print(json.dumps({
    "preimage_hex":preimage.hex(),
    "digest":m["static_declaration_digest"](
        1, 7, "TASK", "V1-000", row,
    ),
    "node_domain_separated":m["static_declaration_digest"](
        3, 10, "EVIDENCE_CONTRACT", "V1-000",
        {"id":"EV-V1-000", "task_id":"V1-000"},
    ) != m["static_declaration_digest"](
        4, 10, "EVIDENCE_CONTRACT", "V1-000",
        {"id":"EV-V1-000", "task_id":"V1-000"},
    ),
}, sort_keys=True))
`
	var got struct {
		PreimageHex         string `json:"preimage_hex"`
		Digest              string `json:"digest"`
		NodeDomainSeparated bool   `json:"node_domain_separated"`
	}
	if err := json.Unmarshal(runValidatorPython(t, program), &got); err != nil {
		t.Fatal(err)
	}
	if got.PreimageHex != hex.EncodeToString(preimage.Bytes()) ||
		got.Digest != frozenDigest || !got.NodeDomainSeparated {
		t.Fatalf("P54 declaration Go/Python vector mismatch: %#v", got)
	}
}

func TestRoadmapStagedValidatorStaticDeclarationNegativeCorpus(t *testing.T) {
	program := `
import copy, json, runpy, sys
m = runpy.run_path(sys.argv[1])
content = {
    "path":"docs/a", "authority_class":"CONTENT_AUTHORITY",
}
pointer = {
    "path":"docs/p", "authority_class":"GENERATION_POINTER",
}
proof = {"task_id":"V1-000"}
output_content = {"task_id":"V1-000", "locator":"result"}
capability = {"capability_id":"CAP-A"}
task = {"id":"V1-000"}
task_io = {"id":"IO-V1-000", "task_id":"V1-000"}
evidence = {"id":"EV-V1-000", "task_id":"V1-000"}
sources = {
    1:{"entries":[content, pointer]},
    2:{"rows":[output_content]},
    3:{"proof_contracts":[proof]},
    6:{"capabilities":[capability]},
    7:{"bootstrap_tasks":[], "tasks":[task]},
    9:{"bootstrap_tasks":[], "tasks":[task_io]},
    10:{"bootstrap_contracts":[], "contracts":[evidence]},
    12:{
        "mappings":[{"old_id":"REL-0.1"}],
        "new_task_coverage":{"V1-000":["REL-0.1"]},
        "cross_phase_references":{
            "A7-RC":{"new_task_ids":["V1-135A"], "external":True},
        },
    },
}

def ref(output, kind, row_id):
    return {
        "source_output_index":output, "row_kind":kind, "row_id":row_id,
    }

def rejects(function, code):
    try:
        function()
    except m["ValidationError"] as exc:
        return exc.category == "invalidation" and code in exc.message
    return False

valid = []
for node_kind, output, row_kind, row_id in [
    (0, 1, "AUTHORITY_ENTRY", "docs/a"),
    (0, 2, "OUTPUT_CONTENT", "V1-000:result"),
    (0, 3, "PROOF_CONTRACT", "V1-000"),
    (0, 6, "EXTERNAL_CAPABILITY", "CAP-A"),
    (0, 9, "TASK_INPUT", "V1-000"),
    (0, 12, "OLD_TASK_COVERAGE", "REL-0.1"),
    (0, 12, "NEW_TASK_COVERAGE", "V1-000"),
    (0, 12, "CROSS_PHASE_REFERENCE", "A7-RC"),
    (1, 7, "TASK", "V1-000"),
    (2, 9, "TASK_OUTPUT", "V1-000"),
    (3, 10, "EVIDENCE_CONTRACT", "V1-000"),
    (6, 1, "AUTHORITY_ENTRY", "docs/a"),
    (7, 6, "EXTERNAL_CAPABILITY", "CAP-A"),
    (8, 1, "AUTHORITY_ENTRY", "docs/p"),
    (9, 10, "EVIDENCE_CONTRACT", "V1-000"),
    (10, 10, "EVIDENCE_CONTRACT", "V1-000"),
]:
    declaration, row = m["resolve_static_declaration_row"](
        ref(output, row_kind, row_id), node_kind, sources,
    )
    valid.append(bool(m["static_declaration_digest"](
        node_kind, output, row_kind, row_id, row,
    )))

duplicate = copy.deepcopy(sources)
duplicate[7]["tasks"].append(copy.deepcopy(task))
bad_io = copy.deepcopy(sources)
bad_io[9]["tasks"][0]["id"] = "IO-V1-999"
forbidden = copy.deepcopy(task)
forbidden["generation_ref"] = {
    "tag":0, "integration_generation_u64":"1",
}
forbidden_rows = []
for field in (
    "plan_authority_sha256", "transaction_id",
    "producer_result_receipt_sha256", "integration_generation_u64",
):
    row = copy.deepcopy(task)
    row[field] = "1"
    forbidden_rows.append(row)
bad_wrapper = copy.deepcopy(sources)
bad_wrapper[12]["cross_phase_references"]["A7-RC"]["extra"] = 1
forbidden_output_aliases = all(
    rejects(
        lambda output=output:m["resolve_static_declaration_row"](
            ref(output, "TASK", "V1-000"), 1, sources,
        ),
        "INVALIDATION_DECLARATION_REF_INVALID",
    )
    for output in (1, 2, 3, 4, 5, 6, 8, 9, 10, 11, 12, 13, 14, 15, 16)
)
cases = {
    "forbidden_output_aliases":forbidden_output_aliases,
    "wrong_source_pair": rejects(
        lambda:m["resolve_static_declaration_row"](
            ref(7, "TASK_INPUT", "V1-000"), 0, sources,
        ), "INVALIDATION_DECLARATION_REF_INVALID",
    ),
    "wrong_node_pair": rejects(
        lambda:m["resolve_static_declaration_row"](
            ref(9, "TASK_INPUT", "V1-000"), 1, sources,
        ), "INVALIDATION_DECLARATION_KIND_MISMATCH",
    ),
    "missing": rejects(
        lambda:m["resolve_static_declaration_row"](
            ref(7, "TASK", "V1-999"), 1, sources,
        ), "INVALIDATION_DECLARATION_ROW_MISSING",
    ),
    "duplicate": rejects(
        lambda:m["resolve_static_declaration_row"](
            ref(7, "TASK", "V1-000"), 1, duplicate,
        ), "INVALIDATION_DECLARATION_ROW_DUPLICATE",
    ),
    "mismatched_task_io": rejects(
        lambda:m["resolve_static_declaration_row"](
            ref(9, "TASK_INPUT", "V1-000"), 0, bad_io,
        ), "INVALIDATION_DECLARATION_KIND_MISMATCH",
    ),
    "wrong_authority_class": rejects(
        lambda:m["resolve_static_declaration_row"](
            ref(1, "AUTHORITY_ENTRY", "docs/a"), 8, sources,
        ), "INVALIDATION_DECLARATION_KIND_MISMATCH",
    ),
    "runtime_field": rejects(
        lambda:m["static_declaration_digest"](
            1, 7, "TASK", "V1-000", forbidden,
        ), "INVALIDATION_DECLARATION_FIELD_FORBIDDEN",
    ),
    "all_forbidden_field_classes": all(
        rejects(
            lambda row=row:m["static_declaration_digest"](
                1, 7, "TASK", "V1-000", row,
            ),
            "INVALIDATION_DECLARATION_FIELD_FORBIDDEN",
        )
        for row in forbidden_rows
    ),
    "extra_wrapper_field": rejects(
        lambda:m["resolve_static_declaration_row"](
            ref(12, "CROSS_PHASE_REFERENCE", "A7-RC"), 0, bad_wrapper,
        ), "INVALIDATION_DECLARATION_REF_INVALID",
    ),
}
cases["all_valid"] = all(valid)
print(json.dumps(cases, sort_keys=True))
`
	var got map[string]bool
	if err := json.Unmarshal(runValidatorPython(t, program), &got); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{
		"all_valid", "forbidden_output_aliases", "wrong_source_pair",
		"wrong_node_pair", "all_forbidden_field_classes",
		"missing", "duplicate", "mismatched_task_io",
		"wrong_authority_class", "runtime_field", "extra_wrapper_field",
	} {
		if !got[name] {
			t.Fatalf("P54 declaration case %s did not fail closed: %#v", name, got)
		}
	}
}

func TestRoadmapStagedValidatorRFC8785CrossLanguageVector(t *testing.T) {
	program := `
import hashlib, json, runpy, sys
m = runpy.run_path(sys.argv[1])
fixture = {
    "😀":"😀", "€":"€", "é":"é",
    "control":"\b\t\n\f\r\x00", "<>&":"<>&",
    "n":9007199254740991,
}
canonical = m["jcs_canonicalize"](fixture, "cross-language vector")
digest = hashlib.sha256(
    b"tetra-rfc8785-cross-language-vector-v1\x00" + canonical
).hexdigest()
non_nfc_rejected = False
try:
    m["RepoView"]._parts("e\u0301/path")
except m["ValidationError"] as exc:
    non_nfc_rejected = exc.category == "staged-root"
print(json.dumps({
    "canonical_hex": canonical.hex(), "digest": digest,
    "non_nfc_rejected": non_nfc_rejected,
}, sort_keys=True))
`
	var got struct {
		CanonicalHex   string `json:"canonical_hex"`
		Digest         string `json:"digest"`
		NonNFCRejected bool   `json:"non_nfc_rejected"`
	}
	if err := json.Unmarshal(runValidatorPython(t, program), &got); err != nil {
		t.Fatal(err)
	}
	want := `{"<>&":"<>&","control":"\b\t\n\f\r\u0000",` +
		`"n":9007199254740991,"é":"é","€":"€","😀":"😀"}`
	if got.CanonicalHex != hex.EncodeToString([]byte(want)) {
		t.Fatalf("Python RFC8785 bytes = %s, want %x", got.CanonicalHex, want)
	}
	const wantDigest = "e4d3cc5074e964b8955dafea90b8e7edc33d43325941797d7a3f5cb274310c9b"
	if got.Digest != wantDigest || !got.NonNFCRejected {
		t.Fatalf("Python RFC8785/non-NFC result = %#v", got)
	}
}

func TestRoadmapStagedValidatorEmbeddedDigestSubstitutionRejected(t *testing.T) {
	program := `
import json, runpy, sys
m = runpy.run_path(sys.argv[1])
receipt = {"schema":"fixture", "copied_bytes_u64":"1"}
bound = m["domain_jcs_digest"](
    m["AUTHORING_STAGE_COPY_DOMAIN"], receipt, "copy receipt"
)
receipt["copied_bytes_u64"] = "2"
rejected = bound != m["domain_jcs_digest"](
    m["AUTHORING_STAGE_COPY_DOMAIN"], receipt, "copy receipt"
)
print(json.dumps({"substitution_rejected":rejected}))
`
	var got struct {
		SubstitutionRejected bool `json:"substitution_rejected"`
	}
	if err := json.Unmarshal(runValidatorPython(t, program), &got); err != nil {
		t.Fatal(err)
	}
	if !got.SubstitutionRejected {
		t.Fatal("embedded control-object substitution was accepted")
	}
}

func TestRoadmapStagedValidatorAuthoringProfileIsNonPromotional(t *testing.T) {
	raw, err := os.ReadFile(filepath.Join(
		repoRoot(t), "docs", "contracts", "release",
		"v1-roadmap-execution-receipts.v1.schema.json",
	))
	if err != nil {
		t.Fatal(err)
	}
	var schema struct {
		Defs map[string]struct {
			Required   []string                  `json:"required"`
			Properties map[string]map[string]any `json:"properties"`
		} `json:"$defs"`
	}
	if err := json.Unmarshal(raw, &schema); err != nil {
		t.Fatal(err)
	}
	copyReceipt := schema.Defs["AuthoringStageCopyReceiptV1"]
	context := schema.Defs["RoadmapAuthoringValidationContextV1"]
	journal := schema.Defs["PreparedJournalCoreV2"]
	report := schema.Defs["RoadmapAuthoringValidationReportV1"]
	for _, forbidden := range []string{
		"staged_validation_context_sha256",
		"staged_validation_report_sha256",
		"prepared_journal_envelope_sha256",
	} {
		if _, exists := journal.Properties[forbidden]; exists {
			t.Fatalf("journal core reintroduced digest cycle field %q", forbidden)
		}
	}
	if got := context.Properties["profile"]["const"]; got != "AUTHORING_NONPROMOTION" {
		t.Fatalf("context profile = %v", got)
	}
	if got := report.Properties["promotion_eligible"]["const"]; got != false {
		t.Fatalf("report promotion eligibility = %v", got)
	}
	if got := copyReceipt.Properties["provenance_scope"]["const"]; got !=
		"CONTEXT_BOUND_RENDERER_PRODUCED_NOT_SOURCE_OR_STAGE_OBSERVED_BY_VALIDATOR" {
		t.Fatalf("stage-copy provenance scope = %v", got)
	}
	for _, field := range []string{
		"stage_copy_receipt", "stage_copy_receipt_sha256",
		"stage_copy_receipt_digest_domain", "nonclaims",
	} {
		if _, exists := context.Properties[field]; !exists {
			t.Fatalf("authoring context lacks %q", field)
		}
	}
	for _, field := range []string{
		"validation_full_pass1_sha256", "staged_subset_pass1_sha256",
		"validation_full_pass2_sha256", "staged_subset_pass2_sha256",
		"validator_observation_scope", "nonclaims",
	} {
		if _, exists := report.Properties[field]; !exists {
			t.Fatalf("authoring report lacks %q", field)
		}
	}
	for _, forbidden := range []string{
		"bootstrap_trust_bundle", "engine_a_verdict", "engine_b_verdict",
		"controller_reverified", "execution_authority",
	} {
		if _, exists := context.Properties[forbidden]; exists {
			t.Fatalf("authoring context contains runtime field %q", forbidden)
		}
		if _, exists := report.Properties[forbidden]; exists {
			t.Fatalf("authoring report contains runtime field %q", forbidden)
		}
	}
}

func repeatByte(value byte, count int) []byte {
	result := make([]byte, count)
	for index := range result {
		result[index] = value
	}
	return result
}

func TestRoadmapStagedValidatorRepoViewIsDescriptorRelativeAndNoFollow(t *testing.T) {
	root := t.TempDir()
	if err := os.MkdirAll(filepath.Join(root, "safe"), 0o700); err != nil {
		t.Fatal(err)
	}
	valuePath := filepath.Join(root, "safe", "value.json")
	if err := os.WriteFile(valuePath, []byte("{}\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("value.json", filepath.Join(root, "safe", "escape.json")); err != nil {
		t.Fatal(err)
	}
	rootFile, err := os.Open(root)
	if err != nil {
		t.Fatal(err)
	}
	defer rootFile.Close()

	program := `
import json, runpy, sys
m = runpy.run_path(sys.argv[1])
view = m["RepoView"](int(sys.argv[2]))
safe = view.read_bytes("safe/value.json", 1024)
symlink_rejected = False
try:
    view.read_bytes("safe/escape.json", 1024)
except m["ValidationError"] as exc:
    symlink_rejected = exc.category == "staged-root"
print(json.dumps({"safe": safe.decode("ascii"), "symlink_rejected": symlink_rejected}))
`
	cmd := exec.Command(
		"python3", "-c", program, stagedValidatorPath(t), "3",
	)
	cmd.ExtraFiles = []*os.File{rootFile}
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("RepoView probe failed: %v\n%s", err, out)
	}
	var got struct {
		Safe            string `json:"safe"`
		SymlinkRejected bool   `json:"symlink_rejected"`
	}
	if err := json.Unmarshal(out, &got); err != nil {
		t.Fatal(err)
	}
	if got.Safe != "{}\n" || !got.SymlinkRejected {
		t.Fatalf("RepoView result = %#v", got)
	}
}

func TestRoadmapStagedValidatorTraversalLimitsFailClosed(t *testing.T) {
	root := t.TempDir()
	rootFile, err := os.Open(root)
	if err != nil {
		t.Fatal(err)
	}
	defer rootFile.Close()
	program := `
import json, runpy, sys, time
m = runpy.run_path(sys.argv[1])

def rejected(call, category="staged-root"):
    try:
        call()
    except m["ValidationError"] as exc:
        return exc.category == category
    return False

depth = rejected(lambda: m["RepoView"]._parts("/".join(["a"] * 65)))
path_profile = rejected(lambda: m["RepoView"]._parts("docs/name:escape"))
json_depth = rejected(
    lambda: m["strict_json_loads"]("[" * 65 + "0" + "]" * 65, "nested"),
    "schema",
)
nested = 0
for _ in range(65):
    nested = [nested]
jcs_depth = rejected(lambda: m["jcs_canonicalize"](nested, "nested"), "schema")
rows = rejected(lambda: m["checked_limit_add"](4096, 1, 4096, "rows"))
entries = rejected(lambda: m["checked_limit_add"](1048576, 1, 1048576, "entries"))
aggregate = rejected(lambda: m["checked_limit_add"](536870912, 1, 536870912, "bytes"))

with m["RepoView"](int(sys.argv[2])) as view:
    original = m["os"].listdir
    m["os"].listdir = lambda descriptor: ["x"] * 16385
    per_directory = rejected(view.inventory_file_rows)
    m["os"].listdir = original

with m["RepoView"](int(sys.argv[2])) as view:
    view.set_deadline(0, 1)
    deadline = rejected(view.inventory_file_rows)

print(json.dumps({
    "depth": depth, "path_profile": path_profile,
    "json_depth": json_depth, "jcs_depth": jcs_depth,
    "rows": rows, "entries": entries,
    "aggregate": aggregate, "per_directory": per_directory,
    "deadline": deadline,
}, sort_keys=True))
`
	cmd := exec.Command("python3", "-c", program, stagedValidatorPath(t), "3")
	cmd.ExtraFiles = []*os.File{rootFile}
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("resource-limit probe failed: %v\n%s", err, out)
	}
	var got map[string]bool
	if err := json.Unmarshal(out, &got); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{
		"depth", "path_profile", "json_depth", "jcs_depth", "rows", "entries", "aggregate",
		"per_directory", "deadline",
	} {
		if !got[name] {
			t.Fatalf("resource limit %s did not fail closed: %#v", name, got)
		}
	}
}

func TestRoadmapStagedValidatorRejectsReadbackSealWindowMutation(t *testing.T) {
	reportFile := newSealableMemfd(t)
	defer reportFile.Close()
	program := `
import fcntl, json, os, runpy, sys
m = runpy.run_path(sys.argv[1])
descriptor = int(sys.argv[2])
original_fcntl = fcntl.fcntl
injected = False

def rival_write_before_seal(fd, operation, argument=0):
    global injected
    if operation == fcntl.F_ADD_SEALS and not injected:
        os.pwrite(fd, b"X", 0)
        injected = True
    return original_fcntl(fd, operation, argument)

fcntl.fcntl = rival_write_before_seal
rejected = False
try:
    m["publish_report_descriptor"](descriptor, {"schema":"fixture", "result":"PASS"})
except m["ValidationError"] as exc:
    rejected = exc.category == "report"
finally:
    fcntl.fcntl = original_fcntl
seals = original_fcntl(descriptor, fcntl.F_GET_SEALS)
size = os.fstat(descriptor).st_size
print(json.dumps({
    "injected": injected, "rejected": rejected, "seals": seals,
    "size": size,
}))
`
	cmd := exec.Command("python3", "-c", program, stagedValidatorPath(t), "3")
	cmd.ExtraFiles = []*os.File{reportFile}
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("seal-window mutation probe failed: %v\n%s", err, out)
	}
	var got struct {
		Injected bool `json:"injected"`
		Rejected bool `json:"rejected"`
		Seals    int  `json:"seals"`
		Size     int  `json:"size"`
	}
	if err := json.Unmarshal(out, &got); err != nil {
		t.Fatal(err)
	}
	if !got.Injected || !got.Rejected || got.Seals == 0 || got.Size == 0 {
		t.Fatalf("seal-window mutation result = %#v", got)
	}
}

func TestRoadmapStagedValidatorP40Projection(t *testing.T) {
	paths := []string{
		"docs/contracts/release/v1-roadmap-authority-registry.v1.json",
		"docs/contracts/release/v1-roadmap-proof-modules.v1.json",
		"docs/contracts/release/v1-roadmap-invalidation-dag.v1.json",
		"docs/contracts/release/v1-external-capabilities.v1.json",
		"docs/contracts/release/v1-roadmap-task-graph.v1.json",
		".workflow/tetra-v1-roadmap-ultra-rearchitecture/task-io.json",
		"docs/contracts/release/v1-roadmap-task-io.v1.json",
		"docs/contracts/release/v1-roadmap-evidence-contracts.v1.json",
		".workflow/tetra-v1-roadmap-ultra-rearchitecture/coverage-map.json",
		"docs/contracts/release/v1-roadmap-coverage.v2.json",
		".workflow/tetra-v1-roadmap-ultra-rearchitecture/coverage-matrix.md",
		".workflow/tetra-v1-roadmap-ultra-rearchitecture/dependency-dag.md",
		"docs/plans/2026-07-13-tetra-v1-release-state-master-roadmap.md",
	}
	projectedInvalidation := []byte(`{"nodes":[],"schema":"fixture"}`)
	var rows bytes.Buffer
	for _, path := range paths {
		content := []byte("row:" + path + "\n")
		if strings.Contains(path, "invalidation-dag") {
			content = projectedInvalidation
		}
		pathBytes := []byte(path)
		_ = binary.Write(&rows, binary.BigEndian, uint32(len(pathBytes)))
		rows.Write(pathBytes)
		_ = binary.Write(&rows, binary.BigEndian, uint64(len(content)))
		digest := sha256.Sum256(content)
		rows.Write(digest[:])
	}
	var rootPreimage bytes.Buffer
	rootPreimage.WriteString("tetra-roadmap-plan-content-root-v1\x00")
	_ = binary.Write(&rootPreimage, binary.BigEndian, uint16(len(paths)))
	rootPreimage.Write(rows.Bytes())
	rootDigest := sha256.Sum256(rootPreimage.Bytes())
	planPreimage := append([]byte("tetra-roadmap-plan-authority-v2\x00"), rootDigest[:]...)
	planDigest := sha256.Sum256(planPreimage)

	program := `
import json, runpy, sys
m = runpy.run_path(sys.argv[1])
files = {path: ("row:" + path + "\n").encode("utf-8") for path in m["PLAN_CONTENT_PATHS"]}
files[m["PLAN_INVALIDATION_PATH"]] = json.dumps({
    "schema": "fixture", "plan_authority_sha256": sys.argv[2], "nodes": []
}, indent=2, sort_keys=True).encode("utf-8") + b"\n"
root, plan = m["compute_plan_projection"](files)
print(json.dumps({"root": root, "plan": plan}))
`
	out := runValidatorPython(t, program, hex.EncodeToString(planDigest[:]))
	var got struct {
		Root string `json:"root"`
		Plan string `json:"plan"`
	}
	if err := json.Unmarshal(out, &got); err != nil {
		t.Fatal(err)
	}
	if got.Root != hex.EncodeToString(rootDigest[:]) ||
		got.Plan != hex.EncodeToString(planDigest[:]) {
		t.Fatalf("P40 projection mismatch: %#v", got)
	}
}

func TestRoadmapStagedValidatorP43UnifiedTopology(t *testing.T) {
	program := `
import json, runpy, sys
m = runpy.run_path(sys.argv[1])
ids = [f"V1-{index:03d}" for index in range(114)] + [
    "V1-135A", "V1-135B", "V1-136", "V1-140", "V1-144A", "V1-144B",
]
tasks = []
for index, task_id in enumerate(ids):
    predecessors = []
    if index >= 1:
        predecessors.append(ids[index - 1])
    if index >= 2:
        predecessors.append(ids[index - 2])
    if index == len(ids) - 1:
        predecessors.append(ids[index - 3])
    tasks.append({
        "id": task_id,
        "barrier": index,
        "unified_barrier": index + 6,
        "hard_predecessors": predecessors,
        "unified_hard_predecessors": (
            ["WK-EXE-06"] if task_id == "V1-000" else predecessors
        ),
    })
bootstrap = []
for index in range(6):
    task_id = f"WK-EXE-{index + 1:02d}"
    predecessors = [] if index == 0 else [f"WK-EXE-{index:02d}"]
    bootstrap.append({
        "id": task_id,
        "barrier": index,
        "unified_barrier": index,
        "hard_predecessors": predecessors,
        "unified_hard_predecessors": predecessors,
    })
graph = {
    "schema": "tetra.v1.roadmap.task-graph.v2",
    "task_count": 121,
    "product_hard_edge_count": 240,
    "bootstrap_task_count": 6,
    "bootstrap_hard_edge_count": 5,
    "boundary_hard_edge_count": 1,
    "unified_node_count": 127,
    "unified_hard_edge_count": 246,
    "conditional_edge_count": 3,
    "conditional_edges": [
        {"from": "V1-135A", "outcome": "A7_RC_GO", "to": "V1-135B"},
        {"from": "V1-136", "outcome": "FINAL_ELIGIBLE", "to": "V1-140"},
        {"from": "V1-144A", "outcome": "A7_FINAL_GO", "to": "V1-144B"},
    ],
    "bootstrap_boundary": {
        "from": "WK-EXE-06", "to": "V1-000",
        "kind": "BOOTSTRAP_TRUST_READY",
        "required_receipt": "BootstrapTrustBundleV1",
    },
    "bootstrap_tasks": bootstrap,
    "tasks": tasks,
}
stats = m["validate_unified_graph_contract"](graph)
rejected = False
graph["unified_hard_edge_count"] = 243
try:
    m["validate_unified_graph_contract"](graph)
except m["ValidationError"] as exc:
    rejected = exc.category == "graph"
print(json.dumps({"stats": stats, "mutation_rejected": rejected}, sort_keys=True))
`
	var got struct {
		Stats struct {
			ProductNodes   int `json:"product_nodes"`
			ProductEdges   int `json:"product_edges"`
			BootstrapNodes int `json:"bootstrap_nodes"`
			BootstrapEdges int `json:"bootstrap_edges"`
			BoundaryEdges  int `json:"boundary_edges"`
			UnifiedNodes   int `json:"unified_nodes"`
			UnifiedEdges   int `json:"unified_edges"`
		} `json:"stats"`
		MutationRejected bool `json:"mutation_rejected"`
	}
	if err := json.Unmarshal(runValidatorPython(t, program), &got); err != nil {
		t.Fatal(err)
	}
	if got.Stats.ProductNodes != 121 || got.Stats.ProductEdges != 240 ||
		got.Stats.BootstrapNodes != 6 || got.Stats.BootstrapEdges != 5 ||
		got.Stats.BoundaryEdges != 1 || got.Stats.UnifiedNodes != 127 ||
		got.Stats.UnifiedEdges != 246 || !got.MutationRejected {
		t.Fatalf("unified topology result = %#v", got)
	}
}

func TestRoadmapStagedValidatorAuthorityContentMerkle(t *testing.T) {
	rows := []struct {
		Path       string
		Kind       byte
		SchemaID   string
		Bytes      uint64
		DigestRule byte
		Digest     [32]byte
	}{
		{
			Path: "a.json", Kind: 0, SchemaID: "schema-a", Bytes: 7,
			DigestRule: 0, Digest: sha256.Sum256([]byte("alpha")),
		},
		{
			Path: "tree", Kind: 1, SchemaID: "schema-tree", Bytes: 19,
			DigestRule: 1, Digest: sha256.Sum256([]byte("tree")),
		},
	}
	leaves := make([][32]byte, 0, len(rows))
	for _, row := range rows {
		var framed bytes.Buffer
		_ = binary.Write(&framed, binary.BigEndian, uint32(len(row.Path)))
		framed.WriteString(row.Path)
		framed.WriteByte(row.Kind)
		_ = binary.Write(&framed, binary.BigEndian, uint32(len(row.SchemaID)))
		framed.WriteString(row.SchemaID)
		_ = binary.Write(&framed, binary.BigEndian, row.Bytes)
		framed.WriteByte(row.DigestRule)
		framed.Write(row.Digest[:])
		leafPreimage := append(
			[]byte{0}, []byte("tetra-authority-content-row-v2\x00")...,
		)
		leafPreimage = append(leafPreimage, framed.Bytes()...)
		leaves = append(leaves, sha256.Sum256(leafPreimage))
	}
	internal := append([]byte{1}, leaves[0][:]...)
	internal = append(internal, leaves[1][:]...)
	want := sha256.Sum256(internal)

	program := `
import hashlib, json, runpy, sys
m = runpy.run_path(sys.argv[1])
rows = [
    {"path":"a.json", "kind":"FILE", "schema_id":"schema-a", "bytes_u64":"7",
     "digest_rule":"SHA256_BYTES", "sha256":hashlib.sha256(b"alpha").hexdigest()},
    {"path":"tree", "kind":"TREE", "schema_id":"schema-tree", "bytes_u64":"19",
     "digest_rule":"TREE_V2", "sha256":hashlib.sha256(b"tree").hexdigest()},
]
print(json.dumps({"root":m["authority_content_merkle"](rows)}))
`
	var got struct {
		Root string `json:"root"`
	}
	if err := json.Unmarshal(runValidatorPython(t, program), &got); err != nil {
		t.Fatal(err)
	}
	if got.Root != hex.EncodeToString(want[:]) {
		t.Fatalf("authority content Merkle root = %s, want %x", got.Root, want)
	}
}

func TestRoadmapStagedValidatorRegistryAndAuthoritySetDomains(t *testing.T) {
	paths := []string{
		"docs/contracts/release/v1-roadmap-authority-registry.v1.json",
		"docs/contracts/release/v1-roadmap-proof-modules.v1.json",
		"docs/contracts/release/v1-roadmap-invalidation-dag.v1.json",
		"docs/contracts/release/v1-external-capabilities.v1.json",
		"docs/contracts/release/v1-roadmap-task-graph.v1.json",
		".workflow/tetra-v1-roadmap-ultra-rearchitecture/task-io.json",
		"docs/contracts/release/v1-roadmap-task-io.v1.json",
		"docs/contracts/release/v1-roadmap-evidence-contracts.v1.json",
		".workflow/tetra-v1-roadmap-ultra-rearchitecture/coverage-map.json",
		"docs/contracts/release/v1-roadmap-coverage.v2.json",
		".workflow/tetra-v1-roadmap-ultra-rearchitecture/coverage-matrix.md",
		".workflow/tetra-v1-roadmap-ultra-rearchitecture/dependency-dag.md",
		"docs/plans/2026-07-13-tetra-v1-release-state-master-roadmap.md",
		"docs/contracts/release/v1-authority-manifest.v1.json",
	}
	sort.Strings(paths)
	entries := make([]map[string]any, 0, len(paths))
	for _, path := range paths {
		pointer := path == "docs/contracts/release/v1-authority-manifest.v1.json"
		class := "CONTENT_AUTHORITY"
		if pointer {
			class = "GENERATION_POINTER"
		}
		entries = append(entries, map[string]any{
			"path":                                path,
			"kind":                                "FILE",
			"authority_class":                     class,
			"schema_id":                           "fixture.schema.v1",
			"producer_id":                         "WK-EXE-02",
			"required_by_ids":                     []string{"WK-EXE-03", "WK-EXE-04"},
			"digest_rule":                         "SHA256_BYTES",
			"derivation_rule_ids":                 []string{"P40", "P43"},
			"excluded_from_manifest_content_rows": pointer,
		})
	}
	registry := map[string]any{
		"schema":              "tetra.v1.roadmap-authority-registry.v2",
		"registry_version":    2,
		"bootstrap_anchors":   []string{paths[0]},
		"derivation_rule_ids": []string{"P40", "P43"},
		"entries":             entries,
	}
	canonical, err := json.Marshal(registry)
	if err != nil {
		t.Fatal(err)
	}
	entriesCanonical, err := json.Marshal(entries)
	if err != nil {
		t.Fatal(err)
	}
	framedDigest := func(domain string, payload []byte) string {
		var preimage bytes.Buffer
		preimage.WriteString(domain)
		_ = binary.Write(&preimage, binary.BigEndian, uint64(len(payload)))
		preimage.Write(payload)
		digest := sha256.Sum256(preimage.Bytes())
		return hex.EncodeToString(digest[:])
	}

	program := `
import json, runpy, sys
m = runpy.run_path(sys.argv[1])
registry = m["strict_json_loads"](sys.argv[2], "registry")
registry_digest = m["authority_registry_digest"](registry)
set_digest = m["authority_set_digest"](registry)
registry["entries"][0]["required_by_ids"].reverse()
reorder_rejected = False
try:
    m["authority_set_digest"](registry)
except m["ValidationError"]:
    reorder_rejected = True
print(json.dumps({
    "registry":registry_digest, "set":set_digest,
    "reorder_rejected":reorder_rejected,
}))
`
	var got struct {
		Registry        string `json:"registry"`
		Set             string `json:"set"`
		ReorderRejected bool   `json:"reorder_rejected"`
	}
	if err := json.Unmarshal(
		runValidatorPython(t, program, string(canonical)), &got,
	); err != nil {
		t.Fatal(err)
	}
	if got.Registry != framedDigest("tetra-authority-registry-v2\x00", canonical) ||
		got.Set != framedDigest("tetra-authority-set-v2\x00", entriesCanonical) ||
		!got.ReorderRejected {
		t.Fatalf("registry authority result = %#v", got)
	}
}

func TestRoadmapStagedValidatorInvalidationAdjacencyMerkle(t *testing.T) {
	leaf := func(key string, outgoing []struct {
		kind   byte
		target string
	}) [32]byte {
		var framed bytes.Buffer
		_ = binary.Write(&framed, binary.BigEndian, uint32(len(key)))
		framed.WriteString(key)
		_ = binary.Write(&framed, binary.BigEndian, uint32(len(outgoing)))
		for _, edge := range outgoing {
			framed.WriteByte(edge.kind)
			_ = binary.Write(&framed, binary.BigEndian, uint32(len(edge.target)))
			framed.WriteString(edge.target)
		}
		return sha256.Sum256(append([]byte{0}, framed.Bytes()...))
	}
	leaves := [][32]byte{
		leaf("a", []struct {
			kind   byte
			target string
		}{{0, "bb"}, {1, "ccc"}}),
		leaf("bb", []struct {
			kind   byte
			target string
		}{{2, "ccc"}}),
		leaf("ccc", nil),
	}
	leftPreimage := append([]byte{1}, leaves[0][:]...)
	leftPreimage = append(leftPreimage, leaves[1][:]...)
	left := sha256.Sum256(leftPreimage)
	rootPreimage := append([]byte{1}, left[:]...)
	rootPreimage = append(rootPreimage, leaves[2][:]...)
	want := sha256.Sum256(rootPreimage)

	program := `
import json, runpy, sys
m = runpy.run_path(sys.argv[1])
zero = "0" * 64
input_digest = "11" * 32
generation = {"tag":2, "renderer_input_inventory_sha256":input_digest}
task_row = {"id":"V1-000"}
task_io_row = {"id":"IO-V1-000", "task_id":"V1-000"}
sources = {
    1:{"entries":[]}, 2:{"task_claim_plans":[]},
    4:{"capabilities":[]}, 5:{"tasks":[task_row]},
    7:{"tasks":[task_io_row]}, 8:{"contracts":[]},
    10:{"mappings":[], "new_task_coverage":{}, "cross_phase_references":{}},
}
input_ref = {"source_output_index":7, "row_kind":"TASK_INPUT", "row_id":"V1-000"}
task_ref = {"source_output_index":5, "row_kind":"TASK", "row_id":"V1-000"}
output_ref = {"source_output_index":7, "row_kind":"TASK_OUTPUT", "row_id":"V1-000"}
graph = {
    "schema": "tetra.v1.invalidation-graph.v3",
    "plan_authority_sha256": zero,
    "task_io_sha256": zero,
    "proof_registry_sha256": zero,
    "nodes": [
        {"node_key":"a", "node_kind":0, "generation_ref":generation,
         "declaration_ref":input_ref,
         "content_sha256":m["static_declaration_digest"](
             0, 7, "TASK_INPUT", "V1-000", task_io_row)},
        {"node_key":"bb", "node_kind":1, "generation_ref":generation,
         "declaration_ref":task_ref,
         "content_sha256":m["static_declaration_digest"](
             1, 5, "TASK", "V1-000", task_row)},
        {"node_key":"ccc", "node_kind":2, "generation_ref":generation,
         "declaration_ref":output_ref,
         "content_sha256":m["static_declaration_digest"](
             2, 7, "TASK_OUTPUT", "V1-000", task_io_row)},
    ],
    "direct_edges": [
        {"source_key":"a", "edge_kind":0, "target_key":"bb"},
        {"source_key":"a", "edge_kind":1, "target_key":"ccc"},
        {"source_key":"bb", "edge_kind":2, "target_key":"ccc"},
    ],
    "topological_order": ["a", "bb", "ccc"],
    "adjacency_merkle_root_sha256": sys.argv[2],
    "limits": {
        "max_nodes":16384, "max_direct_edges":65536, "max_out_degree":512,
        "max_direct_inputs_per_task":4096, "max_node_key_bytes":256,
        "max_receipt_id_bytes":256, "max_serialized_graph_bytes":16777216,
        "max_traversal_node_visits":16384, "max_traversal_edge_visits":65536,
        "max_staleness_record_bytes":16777216,
    },
}
stats = m["validate_invalidation_graph_structure"](
    graph, input_digest, sources,
)
graph["direct_edges"][0]["target_key"] = "ccc"
rejected = False
try:
    m["validate_invalidation_graph_structure"](
        graph, input_digest, sources,
    )
except m["ValidationError"] as exc:
    rejected = exc.category == "invalidation"
print(json.dumps({"stats":stats, "mutation_rejected":rejected}))
`
	var got struct {
		Stats struct {
			Nodes int `json:"nodes"`
			Edges int `json:"edges"`
		} `json:"stats"`
		MutationRejected bool `json:"mutation_rejected"`
	}
	if err := json.Unmarshal(
		runValidatorPython(t, program, hex.EncodeToString(want[:])), &got,
	); err != nil {
		t.Fatal(err)
	}
	if got.Stats.Nodes != 3 || got.Stats.Edges != 3 || !got.MutationRejected {
		t.Fatalf("invalidation graph result = %#v", got)
	}
}

func TestRoadmapStagedValidatorTreeV2(t *testing.T) {
	root := t.TempDir()
	tree := filepath.Join(root, "tree")
	if err := os.MkdirAll(filepath.Join(tree, "d"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(tree, "d", "x"), []byte("hi"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(tree, "z"), nil, 0o700); err != nil {
		t.Fatal(err)
	}
	rootFile, err := os.Open(root)
	if err != nil {
		t.Fatal(err)
	}
	defer rootFile.Close()

	type record struct {
		kind    byte
		path    string
		mode    byte
		size    uint64
		content [32]byte
		links   uint32
	}
	records := []record{
		{path: "d"},
		{kind: 1, path: "d/x", size: 2, content: sha256.Sum256([]byte("hi")), links: 1},
		{kind: 1, path: "z", mode: 1, content: sha256.Sum256(nil), links: 1},
	}
	var preimage bytes.Buffer
	preimage.WriteString("tetra-path-tree-v2\x00")
	_ = binary.Write(&preimage, binary.BigEndian, uint32(len(records)))
	for _, item := range records {
		var framed bytes.Buffer
		framed.WriteByte(item.kind)
		_ = binary.Write(&framed, binary.BigEndian, uint32(len(item.path)))
		framed.WriteString(item.path)
		framed.WriteByte(item.mode)
		_ = binary.Write(&framed, binary.BigEndian, item.size)
		framed.Write(item.content[:])
		_ = binary.Write(&framed, binary.BigEndian, item.links)
		framed.Write(make([]byte, 32))
		_ = binary.Write(&preimage, binary.BigEndian, uint32(framed.Len()))
		preimage.Write(framed.Bytes())
	}
	want := sha256.Sum256(preimage.Bytes())

	program := `
import json, runpy, sys
m = runpy.run_path(sys.argv[1])
with m["RepoView"](int(sys.argv[2])) as view:
    digest, payload, entries = view.digest_tree_v2("tree")
print(json.dumps({"digest":digest, "payload":payload, "entries":entries}))
`
	cmd := exec.Command("python3", "-c", program, stagedValidatorPath(t), "3")
	cmd.ExtraFiles = []*os.File{rootFile}
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("TREE_V2 probe failed: %v\n%s", err, out)
	}
	var got struct {
		Digest  string `json:"digest"`
		Payload uint64 `json:"payload"`
		Entries int    `json:"entries"`
	}
	if err := json.Unmarshal(out, &got); err != nil {
		t.Fatal(err)
	}
	if got.Digest != hex.EncodeToString(want[:]) || got.Payload != 2 || got.Entries != 3 {
		t.Fatalf("TREE_V2 result = %#v, want digest %x", got, want)
	}
}

func TestRoadmapStagedValidatorRejectsPartialOrMixedAuthorityMode(t *testing.T) {
	script := stagedValidatorPath(t)
	tests := [][]string{
		{"--root-fd", "3", "--all"},
		{"--context-fd", "4", "--all"},
		{"--report-fd", "5", "--all"},
		{"--root-fd", "3", "--context-fd", "4", "--report-fd", "5", "--graph"},
		{"--root-fd", "3", "--context-fd", "4", "--report-fd", "5", "--all", "--graph"},
	}
	for _, args := range tests {
		args := args
		t.Run(strings.Join(args, "_"), func(t *testing.T) {
			cmd := exec.Command("python3", append([]string{script}, args...)...)
			out, err := cmd.CombinedOutput()
			if err == nil {
				t.Fatalf("invalid authority CLI unexpectedly passed:\n%s", out)
			}
			if !strings.Contains(string(out), "authoritative FD mode requires exactly") {
				t.Fatalf("wrong rejection for %v:\n%s", args, out)
			}
		})
	}
}

func TestRoadmapStagedValidatorFailureLeavesReportEmpty(t *testing.T) {
	fixture := buildAuthoringValidatorFixture(t)
	manifest := filepath.Join(
		fixture.root, "docs", "contracts", "actors",
		"actor-capability-manifest.v1.json",
	)
	file, err := os.OpenFile(manifest, os.O_WRONLY|os.O_APPEND, 0)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := file.Write([]byte(" ")); err != nil {
		file.Close()
		t.Fatal(err)
	}
	if err := file.Close(); err != nil {
		t.Fatal(err)
	}
	payload, stderr, runErr := runAuthoringValidator(t, fixture)
	if runErr == nil {
		t.Fatal("post-context copied-root mutation unexpectedly passed")
	}
	if len(payload) != 0 {
		t.Fatalf("late failed authoritative run left %d report bytes", len(payload))
	}
	if !bytes.Contains(stderr, []byte("roadmap-authoritative-failure")) ||
		!bytes.Contains(stderr, []byte("context file rows differ")) {
		t.Fatalf("missing late-failure inventory diagnostic: %s", stderr)
	}
}

func TestRoadmapStagedValidatorDeveloperOutputIsNotStageEvidence(t *testing.T) {
	cmd := exec.Command("python3", stagedValidatorPath(t), "--graph")
	cmd.Dir = repoRoot(t)
	out, _ := cmd.CombinedOutput()
	var report struct {
		Schema            string `json:"schema"`
		AuthorityMode     string `json:"authority_mode"`
		PromotionEligible bool   `json:"promotion_eligible"`
	}
	if err := json.Unmarshal(out, &report); err != nil {
		t.Fatalf("developer output is not JSON: %v\n%s", err, out)
	}
	if report.Schema != "tetra.v1.roadmap-developer-diagnostic.v1" ||
		report.AuthorityMode != "NON_AUTHORITATIVE_DEVELOPER_PATH" ||
		report.PromotionEligible {
		t.Fatalf("developer output could be confused with stage evidence: %#v", report)
	}
}
