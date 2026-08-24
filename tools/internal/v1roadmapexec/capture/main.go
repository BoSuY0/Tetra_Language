package main

import (
	"bytes"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"syscall"

	"tetra_language/tools/internal/v1roadmapexec/canonical"
)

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

type OutputSnapshotV1 struct {
	Locator, Kind, BytesU64, SHA256 string
}

func (s OutputSnapshotV1) MarshalJSON() ([]byte, error) {
	type wire struct {
		Locator  string `json:"locator"`
		Kind     string `json:"kind"`
		BytesU64 string `json:"bytes_u64"`
		SHA256   string `json:"sha256"`
	}
	return json.Marshal(wire{s.Locator, s.Kind, s.BytesU64, s.SHA256})
}

type PredecessorV1 struct {
	TaskID           string             `json:"task_id"`
	EnvelopeObjectID string             `json:"envelope_object_id"`
	Outputs          []OutputSnapshotV1 `json:"outputs"`
}

type predecessorSpec struct {
	TaskID   string
	ObjectID string
	Locator  string
}

var predecessorEnvelopeLocators = []string{
	".workflow/tetra-v1-roadmap-ultra-rearchitecture/execution-kernel/wk-exe-01-schema-replay.v1.json",
	".workflow/tetra-v1-roadmap-ultra-rearchitecture/execution-kernel/wk-exe-02-controller-replay.v1.json",
	".workflow/tetra-v1-roadmap-ultra-rearchitecture/execution-kernel/wk-exe-03-proof-replay.v1.json",
	".workflow/tetra-v1-roadmap-ultra-rearchitecture/execution-kernel/wk-exe-04-capability-replay.v1.json",
	".workflow/tetra-v1-roadmap-ultra-rearchitecture/execution-kernel/wk-exe-05-adversarial-report.v1.json",
}

type RawCaptureV1 struct {
	Schema                    string          `json:"schema"`
	TaskID                    string          `json:"task_id"`
	SourceCommit              string          `json:"source_commit,omitempty"`
	CaptureIdentity           RoleIdentityV1  `json:"capture_identity"`
	TaskSemanticSHA256        string          `json:"task_semantic_sha256,omitempty"`
	ProofProfileSHA256        string          `json:"proof_profile_sha256,omitempty"`
	ProofCaseManifestSHA256   string          `json:"proof_case_manifest_sha256,omitempty"`
	Objects                   []RawObjectV1   `json:"objects,omitempty"`
	Predecessors              []PredecessorV1 `json:"predecessors,omitempty"`
	ForbiddenRuleObservations map[string]bool `json:"forbidden_rule_observations,omitempty"`
	RawCaptureRootSHA256      string          `json:"raw_capture_root_sha256,omitempty"`
}

type envelope struct {
	Schema, TaskID, EnvelopeRootSHA256 string
	SourceWorktreeClean                bool
	Verdict                            string
	Outputs                            []envelopeOutput
}

type envelopeOutput struct {
	Locator  string `json:"locator"`
	Kind     string `json:"kind"`
	BytesU64 string `json:"bytes_u64"`
	SHA256   string `json:"sha256"`
}

func (e *envelope) UnmarshalJSON(data []byte) error {
	type wire struct {
		Schema              string           `json:"schema"`
		TaskID              string           `json:"task_id"`
		EnvelopeRootSHA256  string           `json:"envelope_root_sha256"`
		SourceWorktreeClean bool             `json:"source_worktree_clean"`
		Verdict             string           `json:"verdict"`
		Outputs             []envelopeOutput `json:"outputs"`
	}
	var w wire
	if err := json.Unmarshal(data, &w); err != nil {
		return err
	}
	e.Schema = w.Schema
	e.TaskID = w.TaskID
	e.EnvelopeRootSHA256 = w.EnvelopeRootSHA256
	e.SourceWorktreeClean = w.SourceWorktreeClean
	e.Verdict = w.Verdict
	e.Outputs = w.Outputs
	return nil
}

func main() {
	if len(os.Args) != 8 || os.Args[1] != "capture" || os.Args[2] != "--task" ||
		os.Args[4] != "--repo" ||
		os.Args[6] != "--raw-root" {
		fmt.Fprintln(os.Stderr, "usage: capture capture --task WK-EXE-03 --repo ABS --raw-root ABS")
		os.Exit(2)
	}
	if err := Capture(os.Args[3], os.Args[5], os.Args[7]); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(21)
	}
}

func Capture(taskID, repo, rawRoot string) error {
	predecessors, err := predecessorSpecs(taskID)
	if err != nil {
		return err
	}
	repo = filepath.Clean(repo)
	rawRoot = filepath.Clean(rawRoot)
	if !filepath.IsAbs(repo) || !filepath.IsAbs(rawRoot) || within(repo, rawRoot) {
		return errors.New("capture roots must be absolute and disjoint")
	}
	if err := realDirectory(repo); err != nil {
		return err
	}
	if err := realDirectory(rawRoot); err != nil {
		return err
	}
	out := filepath.Join(rawRoot, "raw-capture.v1.json")
	if _, err := os.Lstat(out); !errors.Is(err, fs.ErrNotExist) {
		return errors.New("raw capture output already exists")
	}
	if dirty, err := git(repo, "status", "--porcelain=v1", "-z", "--untracked-files=all"); err != nil ||
		len(dirty) != 0 {
		return errors.New("capture source repository must be clean")
	}
	commitBytes, err := git(repo, "rev-parse", "--verify", "HEAD")
	if err != nil {
		return err
	}
	commit := strings.TrimSpace(string(commitBytes))
	id, err := currentIdentity("capture")
	if err != nil {
		return err
	}
	manifest := RawCaptureV1{
		Schema:          rawCaptureSchema,
		TaskID:          taskID,
		SourceCommit:    commit,
		CaptureIdentity: id,
		ForbiddenRuleObservations: map[string]bool{
			taskID + ".R001": false,
			taskID + ".R002": false,
			taskID + ".R003": false,
		},
	}
	objectsDir := filepath.Join(rawRoot, "objects")
	if err := os.Mkdir(objectsDir, 0o700); err != nil {
		return err
	}
	complete := false
	defer func() {
		if !complete {
			_ = os.RemoveAll(objectsDir)
			_ = os.Remove(out)
		}
	}()
	files := []struct{ id, locator string }{
		{"proof-modules", "docs/contracts/release/v1-roadmap-proof-modules.v29.json"},
		{"proof-cases", "docs/contracts/release/v1-roadmap-proof-cases.v29.json"},
		{"authority-manifest", "docs/contracts/release/v1-authority-manifest.v29.json"},
		{
			"proof-registry-schema",
			"docs/contracts/release/v1-roadmap-proof-registry.v2.schema.json",
		},
		{"proof-cases-schema", "docs/contracts/release/v1-roadmap-proof-cases.v2.schema.json"},
		{"execution-kernel-schema", executionKernelSchemaPath(taskID)},
	}
	for _, predecessor := range predecessors {
		files = append(
			files,
			struct{ id, locator string }{predecessor.ObjectID, predecessor.Locator},
		)
	}
	for _, f := range files {
		b, err := os.ReadFile(filepath.Join(repo, filepath.FromSlash(f.locator)))
		if err != nil {
			return err
		}
		name := f.id + ".json"
		dest := filepath.Join(objectsDir, name)
		if err := os.WriteFile(dest, b, 0o600); err != nil {
			return err
		}
		sum := sha256.Sum256(b)
		manifest.Objects = append(
			manifest.Objects,
			RawObjectV1{f.id, "objects/" + name, strconv.Itoa(len(b)), hex.EncodeToString(sum[:])},
		)
	}
	proofBytes, _ := os.ReadFile(
		filepath.Join(repo, "docs/contracts/release/v1-roadmap-proof-modules.v29.json"),
	)
	casesBytes, _ := os.ReadFile(
		filepath.Join(repo, "docs/contracts/release/v1-roadmap-proof-cases.v29.json"),
	)
	semantic, profile, caseManifest, err := proofAuthorityBindings(proofBytes, casesBytes, taskID)
	if err != nil {
		return err
	}
	manifest.TaskSemanticSHA256 = semantic
	manifest.ProofProfileSHA256 = profile
	manifest.ProofCaseManifestSHA256 = caseManifest
	for _, predecessor := range predecessors {
		task := predecessor.TaskID
		objID := predecessor.ObjectID
		var object RawObjectV1
		for _, o := range manifest.Objects {
			if o.ID == objID {
				object = o
			}
		}
		b, err := os.ReadFile(filepath.Join(rawRoot, filepath.FromSlash(object.Path)))
		if err != nil {
			return err
		}
		if _, err := canonical.Canonicalize(b); err != nil {
			return err
		}
		var env envelope
		if err := json.Unmarshal(b, &env); err != nil {
			return err
		}
		if env.TaskID != task {
			return errors.New("predecessor envelope task mismatch")
		}
		p := PredecessorV1{TaskID: task, EnvelopeObjectID: objID}
		for _, o := range env.Outputs {
			d, n, err := digestOutput(filepath.Join(repo, filepath.FromSlash(o.Locator)), o.Kind)
			if err != nil {
				return err
			}
			p.Outputs = append(
				p.Outputs,
				OutputSnapshotV1{o.Locator, o.Kind, strconv.FormatUint(n, 10), d},
			)
		}
		manifest.Predecessors = append(manifest.Predecessors, p)
	}
	if manifest.TaskSemanticSHA256 == "" || manifest.ProofProfileSHA256 == "" ||
		manifest.ProofCaseManifestSHA256 == "" {
		return errors.New("proof authority binding absent")
	}
	manifest.RawCaptureRootSHA256 = strings.Repeat("0", 64)
	root, err := captureRoot(manifest)
	if err != nil {
		return err
	}
	manifest.RawCaptureRootSHA256 = root
	b, err := canonicalBytes(manifest)
	if err != nil {
		return err
	}
	if err := os.WriteFile(out, append(b, '\n'), 0o600); err != nil {
		return err
	}
	complete = true
	return nil
}

func executionKernelSchemaPath(taskID string) string {
	if taskID == "WK-EXE-06" {
		return "docs/contracts/release/v1-roadmap-execution-kernel.v4.schema.json"
	}
	return "docs/contracts/release/v1-roadmap-execution-kernel.v2.schema.json"
}

func predecessorSpecs(taskID string) ([]predecessorSpec, error) {
	if len(taskID) != len("WK-EXE-03") || !strings.HasPrefix(taskID, "WK-EXE-0") {
		return nil, fmt.Errorf("unsupported capture task %q", taskID)
	}
	current := int(taskID[len(taskID)-1] - '0')
	if current < 3 || current > 6 {
		return nil, fmt.Errorf("unsupported capture task %q", taskID)
	}
	result := make([]predecessorSpec, 0, current-1)
	for n := 1; n < current; n++ {
		result = append(result, predecessorSpec{
			TaskID:   fmt.Sprintf("WK-EXE-%02d", n),
			ObjectID: fmt.Sprintf("wk-exe-%02d-envelope", n),
			Locator:  predecessorEnvelopeLocators[n-1],
		})
	}
	return result, nil
}

func proofAuthorityBindings(
	proofBytes, casesBytes []byte,
	taskID string,
) (string, string, string, error) {
	var registry struct {
		ProofProfile struct {
			ProofProfileSHA256 string `json:"proof_profile_sha256"`
		} `json:"proof_profile"`
		ProofContracts []struct {
			TaskID             string `json:"task_id"`
			TaskSemanticSHA256 string `json:"task_semantic_sha256"`
		} `json:"proof_contracts"`
	}
	if err := json.Unmarshal(proofBytes, &registry); err != nil {
		return "", "", "", err
	}
	var cases struct {
		TaskCaseManifests []struct {
			TaskID                     string `json:"task_id"`
			ExpandedCaseManifestSHA256 string `json:"expanded_case_manifest_sha256"`
		} `json:"task_case_manifests"`
	}
	if err := json.Unmarshal(casesBytes, &cases); err != nil {
		return "", "", "", err
	}
	var semantic, caseManifest string
	for _, contract := range registry.ProofContracts {
		if contract.TaskID == taskID {
			semantic = contract.TaskSemanticSHA256
		}
	}
	for _, manifest := range cases.TaskCaseManifests {
		if manifest.TaskID == taskID {
			caseManifest = manifest.ExpandedCaseManifestSHA256
		}
	}
	if !digest(semantic) || !digest(registry.ProofProfile.ProofProfileSHA256) ||
		!digest(caseManifest) {
		return "", "", "", errors.New("proof authority binding absent")
	}
	return semantic, registry.ProofProfile.ProofProfileSHA256, caseManifest, nil
}

func canonicalBytes(v any) ([]byte, error) {
	b, err := json.Marshal(v)
	if err != nil {
		return nil, err
	}
	return canonical.Canonicalize(b)
}
func captureRoot(v RawCaptureV1) (string, error) {
	v.RawCaptureRootSHA256 = strings.Repeat("0", 64)
	b, err := canonicalBytes(v)
	if err != nil {
		return "", err
	}
	s := sha256.Sum256(append([]byte("tetra-bootstrap-raw-capture-v1\x00"), b...))
	return hex.EncodeToString(s[:]), nil
}
func validateRoleIdentity(i RoleIdentityV1) error {
	if i.RoleID == "" || i.ProcessIdentity == "" || !digest(i.SourceTreeSHA256) ||
		!digest(i.BuildRecipeSHA256) ||
		!digest(i.ExecutableSHA256) {
		return errors.New("EVIDENCE_ROLE_IDENTITY_MISMATCH")
	}
	return nil
}
func validateDisjointOutput(repo, raw, out string) error {
	if !filepath.IsAbs(out) || within(repo, out) || within(raw, out) {
		return errors.New("CANDIDATE_VERDICT_WRITE")
	}
	return nil
}
func within(root, path string) bool {
	r, e := filepath.Rel(filepath.Clean(root), filepath.Clean(path))
	return e == nil && r != ".." && !strings.HasPrefix(r, ".."+string(filepath.Separator))
}
func digest(v string) bool {
	if len(v) != 64 {
		return false
	}
	_, e := hex.DecodeString(v)
	return e == nil && v == strings.ToLower(v)
}
func realDirectory(p string) error {
	i, e := os.Lstat(p)
	if e != nil {
		return e
	}
	if !i.IsDir() || i.Mode()&os.ModeSymlink != 0 {
		return errors.New("path is not a real directory")
	}
	return nil
}
func git(repo string, args ...string) ([]byte, error) {
	c := exec.Command("/usr/bin/git", args...)
	c.Dir = repo
	c.Env = []string{
		"HOME=/nonexistent",
		"GIT_CONFIG_NOSYSTEM=1",
		"GIT_CONFIG_GLOBAL=/dev/null",
		"LC_ALL=C",
		"TZ=UTC",
	}
	b, e := c.CombinedOutput()
	if e != nil {
		return nil, fmt.Errorf("git: %w: %s", e, b)
	}
	return b, nil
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
	if !digest(src) {
		s := sha256.Sum256(append([]byte(role+":source:"), x[:]...))
		src = hex.EncodeToString(s[:])
	}
	build := buildRecipeSHA256
	if !digest(build) {
		s := sha256.Sum256([]byte(role + ":build:" + runtime.Version()))
		build = hex.EncodeToString(s[:])
	}
	info, _ := os.Stat(p)
	st, _ := info.Sys().(*syscall.Stat_t)
	id := RoleIdentityV1{
		role,
		src,
		build,
		hex.EncodeToString(x[:]),
		fmt.Sprintf("pid:%d:dev:%d:ino:%d", os.Getpid(), st.Dev, st.Ino),
	}
	return id, validateRoleIdentity(id)
}
func digestOutput(path, kind string) (string, uint64, error) {
	if kind == "FILE" {
		i, e := os.Lstat(path)
		if e != nil {
			return "", 0, e
		}
		if !i.Mode().IsRegular() {
			return "", 0, errors.New("file output invalid")
		}
		b, e := os.ReadFile(path)
		if e != nil {
			return "", 0, e
		}
		s := sha256.Sum256(b)
		return hex.EncodeToString(s[:]), uint64(len(b)), nil
	}
	if kind != "TREE" {
		return "", 0, errors.New("output kind invalid")
	}
	return treeDigest(path)
}

type treeRecord struct {
	path       string
	kind, mode byte
	size       uint64
	content    [32]byte
	linkCount  uint32
}

func treeDigest(root string) (string, uint64, error) {
	ri, e := os.Lstat(root)
	if e != nil {
		return "", 0, e
	}
	rs := ri.Sys().(*syscall.Stat_t)
	var rec []treeRecord
	var total uint64
	e = filepath.WalkDir(root, func(p string, d fs.DirEntry, we error) error {
		if we != nil {
			return we
		}
		if p == root {
			return nil
		}
		rel, _ := filepath.Rel(root, p)
		rel = filepath.ToSlash(rel)
		i, e := os.Lstat(p)
		if e != nil {
			return e
		}
		if i.Mode()&os.ModeSymlink != 0 {
			return errors.New("symlink forbidden")
		}
		st := i.Sys().(*syscall.Stat_t)
		if st.Dev != rs.Dev {
			return errors.New("mount crossing")
		}
		r := treeRecord{path: rel}
		if i.IsDir() {
			r.kind = 0
		} else if i.Mode().IsRegular() {
			if st.Nlink != 1 {
				return errors.New("hardlink forbidden")
			}
			r.kind = 1
			r.linkCount = 1
			if i.Mode().Perm()&0o111 != 0 {
				r.mode = 1
			}
			r.size = uint64(i.Size())
			total += r.size
			f, e := os.Open(p)
			if e != nil {
				return e
			}
			h := sha256.New()
			_, ce := io.Copy(h, f)
			cl := f.Close()
			if e = errors.Join(ce, cl); e != nil {
				return e
			}
			copy(r.content[:], h.Sum(nil))
		} else {
			return errors.New("special file forbidden")
		}
		rec = append(rec, r)
		return nil
	})
	if e != nil {
		return "", 0, e
	}
	sort.Slice(rec, func(i, j int) bool { return rec[i].path < rec[j].path })
	h := sha256.New()
	h.Write([]byte("tetra-path-tree-v2\x00"))
	var u4 [4]byte
	binary.BigEndian.PutUint32(u4[:], uint32(len(rec)))
	h.Write(u4[:])
	for _, r := range rec {
		var b bytes.Buffer
		b.WriteByte(r.kind)
		binary.Write(&b, binary.BigEndian, uint32(len(r.path)))
		b.WriteString(r.path)
		b.WriteByte(r.mode)
		binary.Write(&b, binary.BigEndian, r.size)
		b.Write(r.content[:])
		binary.Write(&b, binary.BigEndian, r.linkCount)
		b.Write(make([]byte, 32))
		x := b.Bytes()
		binary.BigEndian.PutUint32(u4[:], uint32(len(x)))
		h.Write(u4[:])
		h.Write(x)
	}
	return hex.EncodeToString(h.Sum(nil)), total, nil
}
