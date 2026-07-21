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
	"slices"
	"strings"
	"syscall"

	"tetra_language/tools/internal/v1roadmapexec/canonical"
)

const engineVerdictSchema = "tetra.v1.bootstrap-engine-verdict.v1"
const sealSchema = "tetra.v1.bootstrap-proof-seal.v1"

var sourceTreeSHA256, buildRecipeSHA256 string

type RoleIdentityV1 struct {
	RoleID            string `json:"role_id"`
	SourceTreeSHA256  string `json:"source_tree_sha256"`
	BuildRecipeSHA256 string `json:"build_recipe_sha256"`
	ExecutableSHA256  string `json:"executable_sha256"`
	ProcessIdentity   string `json:"process_identity"`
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
type ProofSealV1 struct {
	Schema               string         `json:"schema"`
	TaskID               string         `json:"task_id"`
	CaptureIdentity      RoleIdentityV1 `json:"capture_identity"`
	EngineAIdentity      RoleIdentityV1 `json:"engine_a_identity"`
	EngineBIdentity      RoleIdentityV1 `json:"engine_b_identity"`
	SealIdentity         RoleIdentityV1 `json:"seal_identity"`
	RawCaptureRootSHA256 string         `json:"raw_capture_root_sha256"`
	EngineAVerdictSHA256 string         `json:"engine_a_verdict_sha256"`
	EngineBVerdictSHA256 string         `json:"engine_b_verdict_sha256"`
	VectorSHA256         string         `json:"vector_sha256"`
	AcceptedClaimCount   int            `json:"accepted_claim_count"`
	FailureCodeSet       []string       `json:"failure_code_set"`
	InvalidationKeys     []string       `json:"invalidation_keys"`
	Agreement            string         `json:"agreement"`
	SealRootSHA256       string         `json:"seal_root_sha256"`
}

func main() {
	if len(os.Args) != 12 || os.Args[1] != "verify-bootstrap" || os.Args[2] != "--task" || os.Args[4] != "--raw-root" || os.Args[6] != "--engine-a" || os.Args[8] != "--engine-b" || os.Args[10] != "--out" {
		fmt.Fprintln(os.Stderr, "usage: seal verify-bootstrap --task ID --raw-root ABS --engine-a ABS --engine-b ABS --out ABS")
		os.Exit(2)
	}
	if err := Verify(os.Args[3], os.Args[5], os.Args[7], os.Args[9], os.Args[11]); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(24)
	}
}
func Verify(task, raw, aPath, bPath, out string) error {
	for _, p := range []string{raw, aPath, bPath, out} {
		if !filepath.IsAbs(p) {
			return errors.New("absolute paths required")
		}
	}
	if within(raw, aPath) || within(raw, bPath) || within(raw, out) || filepath.Clean(aPath) == filepath.Clean(bPath) || filepath.Clean(out) == filepath.Clean(aPath) || filepath.Clean(out) == filepath.Clean(bPath) {
		return errors.New("VALIDATOR_CROSS_WRITE")
	}
	if _, e := os.Lstat(out); !errors.Is(e, fs.ErrNotExist) {
		return errors.New("seal output exists")
	}
	manifestBytes, e := os.ReadFile(filepath.Join(raw, "raw-capture.v1.json"))
	if e != nil {
		return e
	}
	var m struct {
		TaskID               string         `json:"task_id"`
		CaptureIdentity      RoleIdentityV1 `json:"capture_identity"`
		RawCaptureRootSHA256 string         `json:"raw_capture_root_sha256"`
	}
	if e := strict(manifestBytes, &m); e != nil {
		return e
	}
	ab, e := os.ReadFile(aPath)
	if e != nil {
		return e
	}
	bb, e := os.ReadFile(bPath)
	if e != nil {
		return e
	}
	var a, b EngineVerdictV1
	if e := strict(ab, &a); e != nil {
		return e
	}
	if e := strict(bb, &b); e != nil {
		return e
	}
	if e := verifyVerdictRoot(a); e != nil {
		return e
	}
	if e := verifyVerdictRoot(b); e != nil {
		return e
	}
	sealID, e := currentIdentity("seal")
	if e != nil {
		return e
	}
	result, e := verifyAgreement(task, m.CaptureIdentity, a, b, sealID)
	if e != nil {
		return e
	}
	if m.TaskID != task || m.RawCaptureRootSHA256 != a.RawCaptureRootSHA256 {
		return errors.New("PROOF_VERDICT_DIVERGENCE")
	}
	sa := sha256.Sum256(ab)
	sb := sha256.Sum256(bb)
	result.EngineAVerdictSHA256 = hex.EncodeToString(sa[:])
	result.EngineBVerdictSHA256 = hex.EncodeToString(sb[:])
	result.SealRootSHA256 = strings.Repeat("0", 64)
	root, e := sealRoot(result)
	if e != nil {
		return e
	}
	result.SealRootSHA256 = root
	encoded, e := canon(result)
	if e != nil {
		return e
	}
	return os.WriteFile(out, append(encoded, '\n'), 0o600)
}
func verifyAgreement(task string, capture RoleIdentityV1, a, b EngineVerdictV1, sealID RoleIdentityV1) (ProofSealV1, error) {
	if a.Schema != engineVerdictSchema || b.Schema != engineVerdictSchema || a.TaskID != task || b.TaskID != task || a.Verdict != "PASS" || b.Verdict != "PASS" || a.RejectedClaimCount != 0 || b.RejectedClaimCount != 0 {
		return ProofSealV1{}, errors.New("PROOF_VERDICT_DIVERGENCE")
	}
	if a.RawCaptureRootSHA256 != b.RawCaptureRootSHA256 || a.ClaimVectorHex != b.ClaimVectorHex || a.VectorSHA256 != b.VectorSHA256 || a.AcceptedClaimCount != b.AcceptedClaimCount || !slices.Equal(a.FailureCodeSet, b.FailureCodeSet) || !slices.Equal(a.InvalidationKeys, b.InvalidationKeys) {
		return ProofSealV1{}, errors.New("PROOF_VERDICT_DIVERGENCE")
	}
	vector, e := hex.DecodeString(a.ClaimVectorHex)
	if e != nil {
		return ProofSealV1{}, errors.New("PROOF_VERDICT_DIVERGENCE")
	}
	s := sha256.Sum256(append([]byte("tetra-bootstrap-claim-vector-v1\x00"), vector...))
	if hex.EncodeToString(s[:]) != a.VectorSHA256 {
		return ProofSealV1{}, errors.New("PROOF_VERDICT_DIVERGENCE")
	}
	var rows []json.RawMessage
	if e := strict(vector, &rows); e != nil || len(rows) != a.AcceptedClaimCount {
		return ProofSealV1{}, errors.New("PROOF_VERDICT_DIVERGENCE")
	}
	ids := []RoleIdentityV1{capture, a.EngineIdentity, b.EngineIdentity, sealID}
	for _, i := range ids {
		if e := validateIdentity(i); e != nil {
			return ProofSealV1{}, e
		}
	}
	for i := range ids {
		for j := i + 1; j < len(ids); j++ {
			if ids[i].RoleID == ids[j].RoleID || ids[i].SourceTreeSHA256 == ids[j].SourceTreeSHA256 || ids[i].BuildRecipeSHA256 == ids[j].BuildRecipeSHA256 || ids[i].ExecutableSHA256 == ids[j].ExecutableSHA256 || ids[i].ProcessIdentity == ids[j].ProcessIdentity {
				return ProofSealV1{}, errors.New("PROOF_ENGINE_PROVENANCE_ALIAS")
			}
		}
	}
	return ProofSealV1{Schema: sealSchema, TaskID: task, CaptureIdentity: capture, EngineAIdentity: a.EngineIdentity, EngineBIdentity: b.EngineIdentity, SealIdentity: sealID, RawCaptureRootSHA256: a.RawCaptureRootSHA256, VectorSHA256: a.VectorSHA256, AcceptedClaimCount: a.AcceptedClaimCount, FailureCodeSet: a.FailureCodeSet, InvalidationKeys: a.InvalidationKeys, Agreement: "BYTE_IDENTICAL_CLAIM_VECTOR", SealRootSHA256: strings.Repeat("0", 64)}, nil
}
func strict(b []byte, v any) error {
	if _, e := canonical.Canonicalize(b); e != nil {
		return e
	}
	return json.Unmarshal(b, v)
}
func canon(v any) ([]byte, error) {
	b, e := json.Marshal(v)
	if e != nil {
		return nil, e
	}
	return canonical.Canonicalize(b)
}
func verifyVerdictRoot(v EngineVerdictV1) error {
	w := v.VerdictRootSHA256
	v.VerdictRootSHA256 = strings.Repeat("0", 64)
	b, e := canon(v)
	if e != nil {
		return e
	}
	s := sha256.Sum256(append([]byte("tetra-bootstrap-engine-verdict-v1\x00"), b...))
	if hex.EncodeToString(s[:]) != w {
		return errors.New("PROOF_VERDICT_DIVERGENCE")
	}
	return nil
}
func sealRoot(v ProofSealV1) (string, error) {
	v.SealRootSHA256 = strings.Repeat("0", 64)
	b, e := canon(v)
	if e != nil {
		return "", e
	}
	s := sha256.Sum256(append([]byte("tetra-bootstrap-proof-seal-v1\x00"), b...))
	return hex.EncodeToString(s[:]), nil
}
func within(root, p string) bool {
	r, e := filepath.Rel(filepath.Clean(root), filepath.Clean(p))
	return e == nil && r != ".." && !strings.HasPrefix(r, ".."+string(filepath.Separator))
}
func validateIdentity(i RoleIdentityV1) error {
	if i.RoleID == "" || i.ProcessIdentity == "" || !dig(i.SourceTreeSHA256) || !dig(i.BuildRecipeSHA256) || !dig(i.ExecutableSHA256) {
		return errors.New("EVIDENCE_ROLE_IDENTITY_MISMATCH")
	}
	return nil
}
func dig(x string) bool {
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
	if !dig(src) {
		s := sha256.Sum256(append([]byte(role+":source:"), x[:]...))
		src = hex.EncodeToString(s[:])
	}
	build := buildRecipeSHA256
	if !dig(build) {
		s := sha256.Sum256([]byte(role + ":build:" + runtime.Version()))
		build = hex.EncodeToString(s[:])
	}
	info, _ := os.Stat(p)
	st, _ := info.Sys().(*syscall.Stat_t)
	id := RoleIdentityV1{role, src, build, hex.EncodeToString(x[:]), fmt.Sprintf("pid:%d:dev:%d:ino:%d", os.Getpid(), st.Dev, st.Ino)}
	return id, validateIdentity(id)
}
