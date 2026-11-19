package main

import (
	"bytes"
	"context"
	"crypto/sha256"
	"debug/buildinfo"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"slices"
	"strings"
	"syscall"
	"time"

	"tetra_language/internal/strictjson"
	verifyexec "tetra_language/tools/internal/verify/exec"
	"tetra_language/tools/internal/verify/ledger"
)

const auditStep = "ownership production audit"
const auditPath = "docs/release/production/ownership_production_audit.md"
const auditTarget = "linux/amd64"
const auditToolchain = "go1.26.5-X:nodwarf5"
const auditExecutable = "validate-ownership-audit"
const auditBindingSchema = "tetra.verify.test-all-repro-binding.v1"
const auditBundleSchema = "tetra.verify.test-all-repro-bundle.v1"
const auditReplaySchema = "tetra.verify.test-all-diagnostic-replay.v1"

var auditOID = regexp.MustCompile(`^[a-f0-9]{40}([a-f0-9]{24})?$`)
var auditDigest = regexp.MustCompile(`^[a-f0-9]{64}$`)
var auditAttemptID = regexp.MustCompile(`^[a-zA-Z0-9][a-zA-Z0-9._-]{0,127}$`)

func auditArgv() []string {
	return []string{"./" + auditExecutable, "--audit", auditPath, "--expected-status", "achieved"}
}

func auditEnv() []string { return []string{"LANG=C", "TZ=UTC"} }

type auditIdentity struct {
	CandidateSHA  string `json:"candidate_sha"`
	CandidateTree string `json:"candidate_tree"`
	AttemptID     string `json:"attempt_id"`
	PlanSHA256    string `json:"plan_sha256"`
	Mode          string `json:"mode"`
	Profile       string `json:"profile"`
}

type auditBinding struct {
	Schema string `json:"schema"`
	auditIdentity
	Target           string   `json:"target"`
	Toolchain        string   `json:"toolchain"`
	ExecutableSHA256 string   `json:"executable_sha256"`
	InputSHA256      string   `json:"input_sha256"`
	DiagnosticSHA256 string   `json:"diagnostic_sha256"`
	OriginalSHA256   string   `json:"original_log_sha256"`
	Argv             []string `json:"argv"`
	Env              []string `json:"env"`
}

type auditFailure struct {
	Step     string `json:"step"`
	ExitCode int    `json:"exit_code"`
}

type auditBundle struct {
	Schema        string       `json:"schema"`
	BindingSHA256 string       `json:"binding_sha256"`
	Binding       auditBinding `json:"binding"`
	InputPath     string       `json:"input_path"`
	InputBlob     string       `json:"input_blob"`
	Original      auditFailure `json:"original_failure"`
}

type auditCause string

const auditUnknown auditCause = "unknown"

type auditReplay struct {
	Schema        string       `json:"schema"`
	ID            string       `json:"id"`
	AttemptID     string       `json:"original_attempt_id"`
	BindingSHA256 string       `json:"binding_sha256"`
	Original      auditFailure `json:"original_failure"`
	Cause         auditCause   `json:"cause"`
	Status        string       `json:"diagnostic_status"`
	ExitCode      *int         `json:"diagnostic_exit_code,omitempty"`
	OutputSHA256  string       `json:"diagnostic_output_sha256,omitempty"`
}

const auditLogLimit = 1 << 20

func reproTestAll(root string, args []string, out, diagnostic io.Writer) int {
	if len(args) != 5 || (args[0] != "record" && args[0] != "replay") {
		fmt.Fprintln(diagnostic, "usage: verify repro --test-all record|replay "+
			"BINDING.json FAILURE.json ORIGINAL.log EXECUTABLE")
		return 4
	}
	if runtime.GOOS+"/"+runtime.GOARCH != auditTarget {
		fmt.Fprintln(diagnostic, "test-all repro unavailable: unsupported host target")
		return 2
	}
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	bundle, source, executable, err := loadAuditBundle(ctx, root, args[1:])
	if err != nil {
		fmt.Fprintln(diagnostic, "test-all repro unavailable:", err)
		return 2
	}
	state, err := auditState(root, args[0] == "record")
	if err != nil {
		fmt.Fprintln(diagnostic, "test-all repro unavailable:", err)
		return 2
	}
	dir := filepath.Join(state, auditSHA([]byte(bundle.Binding.AttemptID)))
	path := filepath.Join(dir, "bundle.json")
	encoded, err := json.Marshal(bundle)
	if err != nil {
		fmt.Fprintln(diagnostic, "test-all repro unavailable: encode bundle")
		return 2
	}
	if args[0] == "record" {
		if err := os.Mkdir(dir, 0o700); err != nil {
			fmt.Fprintln(diagnostic, "test-all repro unavailable: attempt already recorded or inaccessible")
			return 2
		}
		if err := os.WriteFile(path, encoded, 0o600); err != nil {
			fmt.Fprintln(diagnostic, "test-all repro unavailable: retain bundle")
			return 2
		}
		if _, err := fmt.Fprintln(out, path); err != nil {
			return 2
		}
		return 0
	}
	if resolved, err := filepath.EvalSymlinks(dir); err != nil || resolved != dir {
		fmt.Fprintln(diagnostic, "test-all repro unavailable: attempt bundle directory")
		return 2
	}
	retained, err := auditRead(path, auditLogLimit)
	if err != nil || !bytes.Equal(retained, encoded) {
		fmt.Fprintln(diagnostic, "test-all repro unavailable: missing or conflicting retained bundle")
		return 2
	}
	result, err := runAuditReplay(ctx, dir, bundle, source, executable, verifyexec.Direct{})
	if err != nil {
		fmt.Fprintln(diagnostic, "test-all diagnostic unavailable:", err)
		if result.ID == "" {
			return 2
		}
	}
	if err := json.NewEncoder(out).Encode(result); err != nil {
		fmt.Fprintln(diagnostic, "test-all diagnostic output unavailable")
	}
	return 1
}

func loadAuditBundle(
	ctx context.Context, root string, paths []string,
) (auditBundle, []byte, []byte, error) {
	var bundle auditBundle
	known, err := auditRead(paths[0], auditLogLimit)
	var binding auditBinding
	if err != nil || strictjson.Decode(known, &binding, strictjson.DefaultLimits()) != nil ||
		!validAuditBinding(binding) {
		return bundle, nil, nil, errors.New("invalid or unsupported independent binding")
	}
	raw, err := auditRead(paths[1], auditLogLimit)
	var failure struct {
		Schema string
		auditIdentity
		First auditFailure `json:"first_required_failure"`
		Log   struct {
			Status string `json:"status"`
			SHA256 string `json:"sha256"`
		} `json:"log"`
	}
	if err != nil || auditSHA(raw) != binding.DiagnosticSHA256 ||
		strictjson.DecodeExtensible(raw, &failure, strictjson.DefaultLimits()) != nil ||
		failure.Schema != "tetra.test-all.shadow-failure.v1" ||
		failure.auditIdentity != binding.auditIdentity ||
		failure.First != (auditFailure{Step: auditStep, ExitCode: 1}) ||
		failure.Log.Status != "bound" || failure.Log.SHA256 != binding.OriginalSHA256 {
		return bundle, nil, nil, errors.New("missing, conflicting or foreign primary failure")
	}
	if log, err := auditRead(paths[2], auditLogLimit); err != nil ||
		auditSHA(log) != binding.OriginalSHA256 {
		return bundle, nil, nil, errors.New("original failure log missing or changed")
	}
	executable, err := auditRead(paths[3], 32<<20)
	if err != nil || auditSHA(executable) != binding.ExecutableSHA256 ||
		!validAuditToolchain(executable, binding.Toolchain) {
		return bundle, nil, nil, errors.New("missing, changed or unsupported pinned validator binary")
	}
	blob, source, err := auditInput(ctx, root, binding)
	if err != nil {
		return bundle, nil, nil, err
	}
	bundle = auditBundle{Schema: auditBundleSchema, BindingSHA256: auditSHA(known),
		Binding: binding, InputPath: auditPath, InputBlob: blob, Original: failure.First}
	return bundle, source, executable, nil
}

func validAuditBinding(b auditBinding) bool {
	if b.Schema != auditBindingSchema || b.Target != auditTarget ||
		!auditOID.MatchString(b.CandidateSHA) || !auditOID.MatchString(b.CandidateTree) ||
		len(b.CandidateSHA) != len(b.CandidateTree) || !auditAttemptID.MatchString(b.AttemptID) ||
		(b.Mode != "full" && b.Mode != "stabilization") || b.Profile != "separate.test-all-"+b.Mode ||
		b.Toolchain != auditToolchain || !slices.Equal(b.Argv, auditArgv()) ||
		!slices.Equal(b.Env, auditEnv()) {
		return false
	}
	for _, digest := range []string{b.PlanSHA256, b.InputSHA256, b.ExecutableSHA256,
		b.DiagnosticSHA256, b.OriginalSHA256} {
		if !auditDigest.MatchString(digest) {
			return false
		}
	}
	return true
}

func validAuditToolchain(data []byte, version string) bool {
	info, err := buildinfo.Read(bytes.NewReader(data))
	if err != nil || info.Path != "tetra_language/tools/cmd/validate-ownership-audit" ||
		info.GoVersion != version {
		return false
	}
	settings := make(map[string]string)
	for _, item := range info.Settings {
		settings[item.Key] = item.Value
	}
	return settings["CGO_ENABLED"] == "0" && settings["GOOS"] == "linux" &&
		settings["GOARCH"] == "amd64" && settings["GOAMD64"] == "v1"
}

func auditInput(ctx context.Context, root string, b auditBinding) (string, []byte, error) {
	git := func(args ...string) ([]byte, error) {
		return gitRead(ctx, root, nil, args...)
	}
	commit, err := git("rev-parse", "--verify", b.CandidateSHA+"^{commit}")
	if err != nil || strings.TrimSpace(string(commit)) != b.CandidateSHA {
		return "", nil, errors.New("expected candidate commit is unavailable")
	}
	tree, err := git("rev-parse", "--verify", b.CandidateSHA+"^{tree}")
	if err != nil || strings.TrimSpace(string(tree)) != b.CandidateTree {
		return "", nil, errors.New("expected candidate tree does not match")
	}
	entry, err := git("ls-tree", b.CandidateTree, "--", auditPath)
	left, path, _ := strings.Cut(strings.TrimSuffix(string(entry), "\n"), "\t")
	fields := strings.Fields(left)
	if err != nil || path != auditPath || len(fields) != 3 || fields[0] != "100644" ||
		fields[1] != "blob" || !auditOID.MatchString(fields[2]) {
		return "", nil, errors.New("expected audit input blob is unavailable")
	}
	blob := fields[2]
	size, err := git("cat-file", "-s", blob)
	var n int
	if _, numberErr := fmt.Sscan(string(size), &n); err != nil || numberErr != nil ||
		n <= 0 || n > auditLogLimit {
		return "", nil, errors.New("expected audit input exceeds limits or is unavailable")
	}
	raw, err := git("cat-file", "blob", blob)
	if err != nil || len(raw) != n || auditSHA(raw) != b.InputSHA256 {
		return "", nil, errors.New("expected audit input differs from the pinned bytes")
	}
	return blob, raw, nil
}

func auditState(root string, create bool) (string, error) {
	if resolved, err := filepath.EvalSymlinks(root); err != nil || resolved != root ||
		!filepath.IsAbs(root) {
		return "", errors.New("repository path is not canonical")
	}
	for _, name := range []string{".cache", "verify", "test-all-repro"} {
		root = filepath.Join(root, name)
		if create {
			if err := os.Mkdir(root, 0o700); err != nil && !os.IsExist(err) {
				return "", errors.New("cannot create replay state directory")
			}
		}
		if info, err := os.Lstat(root); err != nil || !info.IsDir() {
			return "", errors.New("replay state directory is not a real directory")
		}
	}
	return root, nil
}

func runAuditReplay(ctx context.Context, dir string, bundle auditBundle, source, executable []byte,
	executor verifyexec.Executor,
) (auditReplay, error) {
	id, err := newID()
	if err != nil {
		return auditReplay{}, errors.New("cannot allocate diagnostic ID")
	}
	replay := filepath.Join(dir, "diagnostic")
	if err := os.Mkdir(replay, 0o700); err != nil {
		return auditReplay{}, errors.New("diagnostic attempt already claimed or inaccessible")
	}
	result := auditReplay{Schema: auditReplaySchema, ID: id, AttemptID: bundle.Binding.AttemptID,
		BindingSHA256: bundle.BindingSHA256, Original: bundle.Original, Cause: auditUnknown,
		Status: "incomplete"}
	log, err := ledger.Open(filepath.Join(replay, "ledger.jsonl"))
	if err != nil {
		return result, errors.New("cannot retain diagnostic ledger")
	}
	defer log.Close()
	start := result
	start.Status = "started"
	if err := log.Append(start); err != nil {
		return result, errors.New("cannot retain diagnostic start")
	}
	work, err := os.MkdirTemp(replay, "work-")
	if err != nil {
		return result, errors.New("cannot stage diagnostic inputs")
	}
	defer os.RemoveAll(work)
	input := filepath.Join(work, auditPath)
	if err := os.MkdirAll(filepath.Dir(input), 0o700); err != nil {
		return result, errors.New("cannot stage diagnostic input")
	}
	if os.WriteFile(input, source, 0o400) != nil ||
		os.WriteFile(filepath.Join(work, auditExecutable), executable, 0o500) != nil {
		return result, errors.New("cannot stage diagnostic bytes")
	}
	hash := sha256.New()
	output := &auditOutput{Writer: hash, remaining: auditLogLimit}
	outcome, err := executor.Run(ctx, verifyexec.Job{RunKey: "test-all-diagnostic-" + id,
		Name: auditStep, Argv: auditArgv(), Env: auditEnv(), Dir: work,
		Stdout: output, Stderr: output})
	if err == nil && !output.exceeded && (outcome.ExitCode == 0 || outcome.ExitCode == 1) {
		result.Status = "failed"
		if outcome.ExitCode == 0 {
			result.Status = "passed"
		}
		result.ExitCode, result.OutputSHA256 = &outcome.ExitCode, fmt.Sprintf("%x", hash.Sum(nil))
	}
	if err := log.Append(result); err != nil {
		result.Status, result.ExitCode, result.OutputSHA256 = "incomplete", nil, ""
		return result, errors.New("cannot retain diagnostic outcome")
	}
	return result, nil
}

type auditOutput struct {
	io.Writer
	remaining int
	exceeded  bool
}

func (w *auditOutput) Write(data []byte) (int, error) {
	if len(data) > w.remaining {
		w.exceeded = true
		return 0, errors.New("diagnostic output exceeds limit")
	}
	w.remaining -= len(data)
	return w.Writer.Write(data)
}

func auditRead(path string, limit int64) ([]byte, error) {
	f, err := os.OpenFile(path, os.O_RDONLY|syscall.O_NOFOLLOW|syscall.O_NONBLOCK, 0)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	st, err := f.Stat()
	if err != nil || !st.Mode().IsRegular() || st.Size() > limit {
		return nil, errors.New("artifact is not a bounded regular file")
	}
	raw, err := io.ReadAll(io.LimitReader(f, limit+1))
	if err != nil || int64(len(raw)) > limit {
		return nil, errors.New("artifact cannot be read within limits")
	}
	return raw, nil
}

func auditSHA(data []byte) string { return fmt.Sprintf("%x", sha256.Sum256(data)) }
