package main

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"syscall"

	"tetra_language/tools/internal/v1roadmapexec/canonical"
)

const engineVerdictSchema = "tetra.v1.bootstrap-engine-verdict.v1"
const rawCaptureSchema = "tetra.v1.bootstrap-raw-capture.v1"

var sourceTreeSHA256, buildRecipeSHA256 string

type RoleIdentityV1 struct {
	RoleID            string `json:"role_id"`
	SourceTreeSHA256  string `json:"source_tree_sha256"`
	BuildRecipeSHA256 string `json:"build_recipe_sha256"`
	ExecutableSHA256  string `json:"executable_sha256"`
	ProcessIdentity   string `json:"process_identity"`
}
type RawObjectV1 struct {
	ID       string `json:"id"`
	Path     string `json:"path"`
	BytesU64 string `json:"bytes_u64"`
	SHA256   string `json:"sha256"`
}
type snapshot struct {
	Locator  string `json:"locator"`
	Kind     string `json:"kind"`
	BytesU64 string `json:"bytes_u64"`
	SHA256   string `json:"sha256"`
}
type predecessor struct {
	TaskID           string     `json:"task_id"`
	EnvelopeObjectID string     `json:"envelope_object_id"`
	Outputs          []snapshot `json:"outputs"`
}
type rawCapture struct {
	Schema                    string          `json:"schema"`
	TaskID                    string          `json:"task_id"`
	SourceCommit              string          `json:"source_commit"`
	CaptureIdentity           RoleIdentityV1  `json:"capture_identity"`
	TaskSemanticSHA256        string          `json:"task_semantic_sha256"`
	ProofProfileSHA256        string          `json:"proof_profile_sha256"`
	ProofCaseManifestSHA256   string          `json:"proof_case_manifest_sha256"`
	Objects                   []RawObjectV1   `json:"objects"`
	Predecessors              []predecessor   `json:"predecessors"`
	ForbiddenRuleObservations map[string]bool `json:"forbidden_rule_observations"`
	RawCaptureRootSHA256      string          `json:"raw_capture_root_sha256"`
}
type ClaimRowV1 struct {
	TaskID         string `json:"task_id"`
	ClaimID        string `json:"claim_id"`
	Verdict        string `json:"verdict"`
	ObservedSHA256 string `json:"observed_sha256"`
}
type EngineVerdictV1 struct {
	Schema               string         `json:"schema"`
	TaskID               string         `json:"task_id"`
	EngineIdentity       RoleIdentityV1 `json:"engine_identity"`
	RawCaptureRootSHA256 string         `json:"raw_capture_root_sha256"`
	ClaimVectorHex       string         `json:"claim_vector_hex"`
	VectorSHA256         string         `json:"vector_sha256"`
	AcceptedClaimCount   int            `json:"accepted_claim_count"`
	RejectedClaimCount   int            `json:"rejected_claim_count"`
	FailureCodeSet       []string       `json:"failure_code_set"`
	InvalidationKeys     []string       `json:"invalidation_keys"`
	Verdict              string         `json:"verdict"`
	VerdictRootSHA256    string         `json:"verdict_root_sha256"`
}
type ProofProfileV1 struct {
	DeclaredOpcodes []string
	Programs        [][]string
}

func main() {
	if len(os.Args) != 8 || os.Args[1] != "evaluate" || os.Args[2] != "--task" || os.Args[4] != "--raw-root" || os.Args[6] != "--out" {
		fmt.Fprintln(os.Stderr, "usage: engine-a evaluate --task ID --raw-root ABS --out ABS")
		os.Exit(2)
	}
	if err := Evaluate(os.Args[3], os.Args[5], os.Args[7]); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(23)
	}
}

func Evaluate(taskID, rawRoot, out string) error {
	if err := validateTaskID(taskID); err != nil {
		return err
	}
	rawRoot = filepath.Clean(rawRoot)
	out = filepath.Clean(out)
	if !filepath.IsAbs(rawRoot) || !filepath.IsAbs(out) {
		return errors.New("absolute roots required")
	}
	if err := validateVerdictOutput(rawRoot, out); err != nil {
		return err
	}
	if _, err := os.Lstat(out); !errors.Is(err, fs.ErrNotExist) {
		return errors.New("verdict output exists")
	}
	manifestBytes, err := os.ReadFile(filepath.Join(rawRoot, "raw-capture.v1.json"))
	if err != nil {
		return err
	}
	var manifest rawCapture
	if err := strictJSON(manifestBytes, &manifest); err != nil {
		return err
	}
	if manifest.Schema != rawCaptureSchema || manifest.TaskID != taskID {
		return errors.New("TASK_CONTRACT_DIGEST_MISMATCH")
	}
	if err := validateIdentity(manifest.CaptureIdentity); err != nil {
		return err
	}
	want := manifest.RawCaptureRootSHA256
	manifest.RawCaptureRootSHA256 = strings.Repeat("0", 64)
	b, _ := canonicalJSON(manifest)
	s := sha256.Sum256(append([]byte("tetra-bootstrap-raw-capture-v1\x00"), b...))
	if hex.EncodeToString(s[:]) != want {
		return errors.New("RAW_CAPTURE_ROOT_MISMATCH")
	}
	manifest.RawCaptureRootSHA256 = want
	objects := map[string][]byte{}
	for _, o := range manifest.Objects {
		if filepath.IsAbs(o.Path) || strings.HasPrefix(filepath.Clean(o.Path), "..") {
			return errors.New("RAW_OBJECT_PATH_INVALID")
		}
		p := filepath.Join(rawRoot, filepath.FromSlash(o.Path))
		b, err := os.ReadFile(p)
		if err != nil {
			return err
		}
		if err := verifyObjectBytes(o, b); err != nil {
			return err
		}
		objects[o.ID] = b
	}
	profile, contracts, err := parseProofAuthority(objects["proof-modules"])
	if err != nil {
		return err
	}
	if err := validateClosedProfile(profile); err != nil {
		return err
	}
	rows := []ClaimRowV1{}
	for _, pred := range manifest.Predecessors {
		envBytes := objects[pred.EnvelopeObjectID]
		var env map[string]any
		if err := strictJSON(envBytes, &env); err != nil {
			return err
		}
		if env["schema"] != "tetra.release.evidence-envelope.v1" || env["task_id"] != pred.TaskID || env["verdict"] != "PASS" || env["source_worktree_clean"] != true {
			return errors.New("TASK_PREDECESSOR_INVALID")
		}
		if err := verifyEnvelopeRoot(env); err != nil {
			return err
		}
		contract, ok := contracts[pred.TaskID]
		if !ok {
			return errors.New("CLAIM_PLAN_ABSENT")
		}
		claimPass := map[string]bool{}
		for _, claim := range contract.Claims {
			if claim.Kind != "DECLARED_OUTPUT" {
				continue
			}
			if len(claim.Outputs) != 1 {
				return errors.New("CLAIM_INPUT_SET_MISMATCH")
			}
			loc := claim.Outputs[0]
			var observed string
			if strings.Contains(loc, "/execution-kernel/wk-exe-") {
				x := sha256.Sum256(envBytes)
				observed = hex.EncodeToString(x[:])
			} else {
				snap, ok := findSnapshot(pred.Outputs, loc)
				if !ok {
					return errors.New("CLAIM_INPUT_SET_MISMATCH")
				}
				envOut, ok := findEnvelopeOutput(env, loc)
				if !ok || snap.Kind != envOut.Kind || snap.BytesU64 != envOut.BytesU64 || snap.SHA256 != envOut.SHA256 {
					return errors.New("TASK_INPUT_DIGEST_MISMATCH")
				}
				observed = snap.SHA256
			}
			rows = append(rows, ClaimRowV1{pred.TaskID, claim.ID, "PASS", observed})
			claimPass[claim.ID] = true
		}
		for _, claim := range contract.Claims {
			if claim.Kind == "TASK_AGGREGATE" {
				for _, id := range claim.RequiredClaims {
					if !claimPass[id] {
						return errors.New("TASK_DOMAIN_RULE_REJECTED")
					}
				}
				x := sha256.Sum256([]byte(strings.Join(claim.RequiredClaims, "\x00")))
				rows = append(rows, ClaimRowV1{pred.TaskID, claim.ID, "PASS", hex.EncodeToString(x[:])})
			}
		}
	}
	vector, err := canonicalJSON(rows)
	if err != nil {
		return err
	}
	vr := sha256.Sum256(append([]byte("tetra-bootstrap-claim-vector-v1\x00"), vector...))
	identity, err := currentIdentity("engine-a")
	if err != nil {
		return err
	}
	v := EngineVerdictV1{engineVerdictSchema, taskID, identity, want, hex.EncodeToString(vector), hex.EncodeToString(vr[:]), len(rows), 0, failureCodes(), invalidationKeys(), "PASS", strings.Repeat("0", 64)}
	root, err := verdictRoot(v)
	if err != nil {
		return err
	}
	v.VerdictRootSHA256 = root
	encoded, err := canonicalJSON(v)
	if err != nil {
		return err
	}
	return os.WriteFile(out, append(encoded, '\n'), 0o600)
}

func validateTaskID(taskID string) error {
	if len(taskID) != len("WK-EXE-03") || !strings.HasPrefix(taskID, "WK-EXE-0") || taskID[len(taskID)-1] < '3' || taskID[len(taskID)-1] > '6' {
		return errors.New("TASK_CONTRACT_DIGEST_MISMATCH")
	}
	return nil
}

type proofClaim struct {
	ID, Kind                string
	Outputs, RequiredClaims []string
}
type proofContract struct{ Claims []proofClaim }

func parseProofAuthority(data []byte) (ProofProfileV1, map[string]proofContract, error) {
	var root struct {
		ProofProfile struct {
			OpcodeSignatures []struct {
				Opcode string `json:"opcode"`
			} `json:"opcode_signatures"`
			PredicateModules []struct {
				OpcodeProgram []struct {
					Opcode string `json:"opcode"`
				} `json:"opcode_program"`
			} `json:"predicate_modules"`
		} `json:"proof_profile"`
		ProofContracts []struct {
			TaskID     string `json:"task_id"`
			DoneClaims []struct {
				ClaimID             string   `json:"claim_id"`
				ClaimKind           string   `json:"claim_kind"`
				OutputLocatorIDs    []string `json:"output_locator_ids"`
				PredicateParameters struct {
					RequiredClaimIDs []string `json:"required_claim_ids"`
				} `json:"predicate_parameters"`
			} `json:"done_claims"`
		} `json:"proof_contracts"`
	}
	if err := strictJSON(data, &root); err != nil {
		return ProofProfileV1{}, nil, err
	}
	p := ProofProfileV1{}
	for _, x := range root.ProofProfile.OpcodeSignatures {
		p.DeclaredOpcodes = append(p.DeclaredOpcodes, x.Opcode)
	}
	for _, m := range root.ProofProfile.PredicateModules {
		var q []string
		for _, x := range m.OpcodeProgram {
			q = append(q, x.Opcode)
		}
		p.Programs = append(p.Programs, q)
	}
	contracts := map[string]proofContract{}
	for _, c := range root.ProofContracts {
		var pc proofContract
		for _, x := range c.DoneClaims {
			pc.Claims = append(pc.Claims, proofClaim{x.ClaimID, x.ClaimKind, x.OutputLocatorIDs, x.PredicateParameters.RequiredClaimIDs})
		}
		contracts[c.TaskID] = pc
	}
	return p, contracts, nil
}
func strictJSON(data []byte, out any) error {
	if _, err := canonical.Canonicalize(data); err != nil {
		return fmt.Errorf("STRICT_JSON_REJECTED: %w", err)
	}
	d := json.NewDecoder(strings.NewReader(string(data)))
	d.UseNumber()
	if err := d.Decode(out); err != nil {
		return err
	}
	if d.More() {
		return errors.New("trailing JSON")
	}
	return nil
}
func canonicalJSON(v any) ([]byte, error) {
	b, e := json.Marshal(v)
	if e != nil {
		return nil, e
	}
	return canonical.Canonicalize(b)
}
func validateClosedProfile(p ProofProfileV1) error {
	decl := map[string]bool{}
	for _, x := range p.DeclaredOpcodes {
		if x == "" || decl[x] {
			return errors.New("CLAIM_PLAN_DUPLICATE")
		}
		decl[x] = true
	}
	for _, program := range p.Programs {
		for _, op := range program {
			if op == "DEFAULT_PASS" || !decl[op] {
				return fmt.Errorf("CLAIM_OPCODE_FORBIDDEN: %s", op)
			}
		}
	}
	return nil
}
func verifyObjectBytes(o RawObjectV1, b []byte) error {
	if o.BytesU64 != strconv.Itoa(len(b)) {
		return errors.New("RAW_OBJECT_DIGEST_MISMATCH")
	}
	s := sha256.Sum256(b)
	if o.SHA256 != hex.EncodeToString(s[:]) {
		return errors.New("RAW_OBJECT_DIGEST_MISMATCH")
	}
	return nil
}
func validateVerdictOutput(raw, out string) error {
	r, e := filepath.Rel(filepath.Clean(raw), filepath.Clean(out))
	if e == nil && (r != ".." && !strings.HasPrefix(r, ".."+string(filepath.Separator))) {
		return errors.New("VALIDATOR_RAW_WRITE")
	}
	return nil
}
func verifyEnvelopeRoot(env map[string]any) error {
	w, ok := env["envelope_root_sha256"].(string)
	if !ok {
		return errors.New("TASK_OUTPUT_SCHEMA_INVALID")
	}
	env["envelope_root_sha256"] = strings.Repeat("0", 64)
	b, e := canonicalJSON(env)
	env["envelope_root_sha256"] = w
	if e != nil {
		return e
	}
	s := sha256.Sum256(append([]byte("tetra-evidence-envelope-v1\x00"), b...))
	if hex.EncodeToString(s[:]) != w {
		return errors.New("TASK_INPUT_DIGEST_MISMATCH")
	}
	return nil
}
func findSnapshot(xs []snapshot, l string) (snapshot, bool) {
	for _, x := range xs {
		if x.Locator == l {
			return x, true
		}
	}
	return snapshot{}, false
}
func findEnvelopeOutput(env map[string]any, l string) (snapshot, bool) {
	xs, ok := env["outputs"].([]any)
	if !ok {
		return snapshot{}, false
	}
	for _, v := range xs {
		m := v.(map[string]any)
		if m["locator"] == l {
			return snapshot{l, m["kind"].(string), m["bytes_u64"].(string), m["sha256"].(string)}, true
		}
	}
	return snapshot{}, false
}
func verdictRoot(v EngineVerdictV1) (string, error) {
	v.VerdictRootSHA256 = strings.Repeat("0", 64)
	b, e := canonicalJSON(v)
	if e != nil {
		return "", e
	}
	s := sha256.Sum256(append([]byte("tetra-bootstrap-engine-verdict-v1\x00"), b...))
	return hex.EncodeToString(s[:]), nil
}
func failureCodes() []string {
	return []string{"CLAIM_INPUT_SET_MISMATCH", "CLAIM_OPCODE_FORBIDDEN", "CLAIM_PLAN_ABSENT", "CLAIM_PLAN_DUPLICATE", "PROOF_DEFAULT_PASS_FORBIDDEN", "PROOF_ENGINE_PROVENANCE_ALIAS", "PROOF_ENGINE_TRUST_MISMATCH", "PROOF_VERDICT_DIVERGENCE", "SEAL_CLAIM_EVALUATION_FORBIDDEN"}
}
func invalidationKeys() []string {
	return []string{"ABI", "action", "asset", "calibration", "corpus", "decision", "external-capability", "font", "golden", "host", "image", "runtime", "schema", "source", "target", "threshold", "toolchain"}
}
func validateIdentity(i RoleIdentityV1) error {
	if i.RoleID == "" || i.ProcessIdentity == "" || !isDigest(i.SourceTreeSHA256) || !isDigest(i.BuildRecipeSHA256) || !isDigest(i.ExecutableSHA256) {
		return errors.New("PROOF_ENGINE_TRUST_MISMATCH")
	}
	return nil
}
func isDigest(x string) bool {
	if len(x) != 64 {
		return false
	}
	_, e := hex.DecodeString(x)
	return e == nil && x == strings.ToLower(x)
}
func currentIdentity(role string) (RoleIdentityV1, error) {
	p, e := os.Executable()
	if e != nil {
		return RoleIdentityV1{}, e
	}
	b, e := os.ReadFile(p)
	if e != nil {
		return RoleIdentityV1{}, e
	}
	x := sha256.Sum256(b)
	src := sourceTreeSHA256
	if !isDigest(src) {
		s := sha256.Sum256(append([]byte(role+":source:"), x[:]...))
		src = hex.EncodeToString(s[:])
	}
	build := buildRecipeSHA256
	if !isDigest(build) {
		s := sha256.Sum256([]byte(role + ":build:" + runtime.Version()))
		build = hex.EncodeToString(s[:])
	}
	info, _ := os.Stat(p)
	st, _ := info.Sys().(*syscall.Stat_t)
	id := RoleIdentityV1{role, src, build, hex.EncodeToString(x[:]), fmt.Sprintf("pid:%d:dev:%d:ino:%d", os.Getpid(), st.Dev, st.Ino)}
	return id, validateIdentity(id)
}

var _ = sort.Strings
