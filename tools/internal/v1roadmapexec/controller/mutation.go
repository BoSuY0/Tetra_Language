package controller

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"syscall"
	"time"

	"tetra_language/tools/internal/v1roadmapexec/canonical"
)

const (
	MutationCorpusSchema          = "tetra.v1.bootstrap-mutation-corpus.v1"
	MutationSummarySchema         = "tetra.v1.bootstrap-mutation-summary.v1"
	mutationResultSchema          = "tetra.v1.bootstrap-mutation-run-result.v1"
	MutationClassException        = "EXCEPTION"
	MutationClassPrecommitDeath   = "PRECOMMIT_DEATH"
	MutationClassPostPointerDeath = "POST_POINTER_DEATH"
	mutationCorpusLocator         = ".workflow/tetra-v1-roadmap-ultra-rearchitecture/execution-kernel/mutation-corpus.v1.json"
	mutationHarnessLocator        = "tools/scriptstest/release_v10/roadmap_execution_kernel_test.py"
	mutationWorkerLocator         = "tools/roadmapexec/mutation-corpus/recovery_worker.go"
	maxMutationOutputBytes        = 1 << 20
)

type MutationCaseV1 struct {
	ID            string `json:"id"`
	Class         string `json:"class"`
	FailureCode   string `json:"failure_code"`
	Checkpoint    string `json:"checkpoint"`
	ExpectedExit  int    `json:"expected_exit"`
	Postcondition string `json:"postcondition"`
}

type MutationCorpusV1 struct {
	Schema           string           `json:"schema"`
	TaskID           string           `json:"task_id"`
	RunnerArgv       []string         `json:"runner_argv"`
	Cases            []MutationCaseV1 `json:"cases"`
	CorpusRootSHA256 string           `json:"corpus_root_sha256"`
}

type MutationSummaryV1 struct {
	Schema                string   `json:"schema"`
	TaskID                string   `json:"task_id"`
	CorpusRootSHA256      string   `json:"corpus_root_sha256"`
	ExceptionCount        int      `json:"exception_count"`
	PrecommitDeathCount   int      `json:"precommit_death_count"`
	PostPointerDeathCount int      `json:"post_pointer_death_count"`
	FailureCodes          []string `json:"failure_codes"`
	Verdict               string   `json:"verdict"`
}

type MutationRunResultV1 struct {
	Schema                string `json:"schema"`
	TaskID                string `json:"task_id"`
	SourceCommit          string `json:"source_commit"`
	SourceTreeSHA256      string `json:"source_tree_sha256"`
	CorpusSHA256          string `json:"corpus_sha256"`
	CorpusRootSHA256      string `json:"corpus_root_sha256"`
	PrivateStageSHA256    string `json:"private_stage_sha256"`
	HarnessSHA256         string `json:"harness_sha256"`
	InterpreterSHA256     string `json:"interpreter_sha256"`
	StdoutSHA256          string `json:"stdout_sha256"`
	StderrSHA256          string `json:"stderr_sha256"`
	ExceptionCount        int    `json:"exception_count"`
	PrecommitDeathCount   int    `json:"precommit_death_count"`
	PostPointerDeathCount int    `json:"post_pointer_death_count"`
	SourceZeroWrite       bool   `json:"source_zero_write"`
	StageUnchanged        bool   `json:"stage_unchanged"`
	DescendantsZero       bool   `json:"descendants_zero"`
	Verdict               string `json:"verdict"`
	ResultRootSHA256      string `json:"result_root_sha256"`
}

type MutationRunOptions struct {
	RepoRoot, GitPath, TaskID, CorpusPath, PrivateStage, RawResult string
	Timeout                                                        time.Duration
}

func canonicalMutationRunnerArgv() []string {
	return []string{"python3", "-I", "-S", mutationHarnessLocator, "--suite", "all"}
}

func formatOrdinal(index int) string               { return fmt.Sprintf("%03d", index) }
func formatCaseID(prefix string, index int) string { return prefix + "-" + formatOrdinal(index) }

func mutationCorpusRoot(corpus MutationCorpusV1) (string, error) {
	corpus.CorpusRootSHA256 = strings.Repeat("0", 64)
	encoded, err := json.Marshal(corpus)
	if err != nil {
		return "", err
	}
	jcs, err := canonical.Canonicalize(encoded)
	if err != nil {
		return "", err
	}
	digest := sha256.Sum256(append([]byte("tetra-bootstrap-mutation-corpus-v1\x00"), jcs...))
	return hex.EncodeToString(digest[:]), nil
}

func validateMutationCorpus(corpus MutationCorpusV1) error {
	if corpus.Schema != MutationCorpusSchema || corpus.TaskID != "WK-EXE-05" || !slices.Equal(corpus.RunnerArgv, canonicalMutationRunnerArgv()) {
		return errors.New("MUTATION_CORPUS_IDENTITY_MISMATCH")
	}
	root, err := mutationCorpusRoot(corpus)
	if err != nil || root != corpus.CorpusRootSHA256 {
		return errors.New("MUTATION_CORPUS_ROOT_MISMATCH")
	}
	if len(corpus.Cases) != 85 {
		return errors.New("MUTATION_CASE_COUNT_MISMATCH")
	}
	seenID := make(map[string]struct{}, len(corpus.Cases))
	seenCheckpoint := make(map[string]struct{}, len(corpus.Cases))
	counts := map[string]int{}
	for index, item := range corpus.Cases {
		if _, duplicate := seenID[item.ID]; duplicate || item.ID == "" {
			return errors.New("MUTATION_CASE_DUPLICATE")
		}
		seenID[item.ID] = struct{}{}
		if _, duplicate := seenCheckpoint[item.Checkpoint]; duplicate || item.Checkpoint == "" {
			return errors.New("MUTATION_CHECKPOINT_DUPLICATE")
		}
		seenCheckpoint[item.Checkpoint] = struct{}{}
		if !validFailureCode(item.FailureCode) || item.ExpectedExit < 1 || item.ExpectedExit > 255 {
			return errors.New("MUTATION_EXPECTATION_INVALID")
		}
		var wantID, wantPostcondition string
		switch {
		case index < 51:
			wantID = formatCaseID("EXCEPTION", index+1)
			wantPostcondition = "CANONICAL_STATE_UNCHANGED_V1"
			if item.Class != MutationClassException {
				return errors.New("MUTATION_CASE_ORDER_MISMATCH")
			}
		case index < 84:
			wantID = formatCaseID("PRECOMMIT-DEATH", index-50)
			wantPostcondition = "ALL_OLD_AUTHORITY_V1"
			if item.Class != MutationClassPrecommitDeath {
				return errors.New("MUTATION_CASE_ORDER_MISMATCH")
			}
		default:
			wantID = "POST-POINTER-DEATH-001"
			wantPostcondition = "ALL_NEW_AUTHORITY_V1"
			if item.Class != MutationClassPostPointerDeath {
				return errors.New("MUTATION_CASE_ORDER_MISMATCH")
			}
		}
		if item.ID != wantID || item.Postcondition != wantPostcondition {
			return errors.New("MUTATION_CASE_ORDER_MISMATCH")
		}
		counts[item.Class]++
	}
	if counts[MutationClassException] != 51 || counts[MutationClassPrecommitDeath] != 33 || counts[MutationClassPostPointerDeath] != 1 {
		return errors.New("MUTATION_CASE_COUNT_MISMATCH")
	}
	return nil
}

func validFailureCode(code string) bool {
	if code == "" || code == "PASS" {
		return false
	}
	for _, ch := range code {
		if !((ch >= 'A' && ch <= 'Z') || (ch >= '0' && ch <= '9') || ch == '_') {
			return false
		}
	}
	return true
}

func RunBootstrapMutationCorpus(ctx context.Context, options MutationRunOptions) (MutationRunResultV1, error) {
	if options.TaskID != "WK-EXE-05" && options.TaskID != "WK-EXE-06" {
		return MutationRunResultV1{}, errors.New("MUTATION_TASK_IDENTITY_MISMATCH")
	}
	repo, err := cleanAbsoluteDirectory(options.RepoRoot)
	if err != nil {
		return MutationRunResultV1{}, err
	}
	stage, err := cleanAbsoluteDirectory(options.PrivateStage)
	if err != nil || pathWithin(repo, stage) {
		return MutationRunResultV1{}, errors.New("MUTATION_STAGE_INVALID")
	}
	resultPath, err := cleanAbsolutePath(options.RawResult)
	if err != nil || pathWithin(repo, resultPath) || pathWithin(stage, resultPath) {
		return MutationRunResultV1{}, errors.New("MUTATION_RESULT_PATH_INVALID")
	}
	if err := rejectSymlinkAncestors(resultPath); err != nil {
		return MutationRunResultV1{}, err
	}
	if err := requireAbsent(resultPath); err != nil {
		return MutationRunResultV1{}, err
	}
	corpusPath := options.CorpusPath
	if !filepath.IsAbs(corpusPath) {
		corpusPath = filepath.Join(repo, filepath.FromSlash(corpusPath))
	}
	if !samePath(corpusPath, filepath.Join(repo, filepath.FromSlash(mutationCorpusLocator))) {
		return MutationRunResultV1{}, errors.New("MUTATION_CORPUS_PATH_INVALID")
	}
	contract, err := loadBootstrapTaskContract(repo, options.TaskID)
	if err != nil {
		return MutationRunResultV1{}, err
	}
	commit, sourceTree, err := inspectCleanGitSource(ctx, options.GitPath, repo)
	if err != nil {
		return MutationRunResultV1{}, err
	}
	sourceRootBefore, _, err := digestTree(repo)
	if err != nil {
		return MutationRunResultV1{}, err
	}
	before, err := currentOutputDigests(repo, contract)
	if err != nil {
		return MutationRunResultV1{}, err
	}
	if err := verifyStagedOutputs(stage, contract, before); err != nil {
		return MutationRunResultV1{}, err
	}
	stageDigest, _, err := digestTree(stage)
	if err != nil {
		return MutationRunResultV1{}, err
	}
	corpusBytes, err := os.ReadFile(corpusPath)
	if err != nil {
		return MutationRunResultV1{}, err
	}
	canonicalCorpus, err := canonical.Canonicalize(corpusBytes)
	if err != nil || !bytes.Equal(bytes.TrimSpace(corpusBytes), canonicalCorpus) {
		return MutationRunResultV1{}, errors.New("MUTATION_CORPUS_CANONICALIZATION_REJECTED")
	}
	var corpus MutationCorpusV1
	decoder := json.NewDecoder(bytes.NewReader(canonicalCorpus))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&corpus); err != nil {
		return MutationRunResultV1{}, err
	}
	if err := validateMutationCorpus(corpus); err != nil {
		return MutationRunResultV1{}, err
	}
	harnessPath := filepath.Join(stage, filepath.FromSlash(mutationHarnessLocator))
	harnessDigest, err := digestFile(harnessPath)
	if err != nil {
		return MutationRunResultV1{}, err
	}
	interpreterPath, err := filepath.EvalSymlinks("/usr/bin/python3")
	if err != nil || !filepath.IsAbs(interpreterPath) {
		return MutationRunResultV1{}, errors.New("MUTATION_INTERPRETER_INVALID")
	}
	interpreterDigest, err := digestFile(interpreterPath)
	if err != nil {
		return MutationRunResultV1{}, err
	}
	timeout := options.Timeout
	if timeout <= 0 {
		timeout = time.Hour
	}
	runContext, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	stdout := &boundedBuffer{limit: maxMutationOutputBytes}
	stderr := &boundedBuffer{limit: maxMutationOutputBytes}
	command := exec.CommandContext(runContext, interpreterPath, "-I", "-S", harnessPath, "--suite", "all")
	command.Dir = repo
	command.Env = []string{"HOME=/nonexistent", "LC_ALL=C", "PATH=/usr/bin:/bin", "PYTHONDONTWRITEBYTECODE=1", "TZ=UTC"}
	command.Stdout = stdout
	command.Stderr = stderr
	command.SysProcAttr = &syscall.SysProcAttr{Setpgid: true, Pdeathsig: syscall.SIGKILL}
	command.WaitDelay = 5 * time.Second
	command.Cancel = func() error {
		if command.Process == nil {
			return nil
		}
		return syscall.Kill(-command.Process.Pid, syscall.SIGKILL)
	}
	if err := command.Run(); err != nil {
		if errors.Is(runContext.Err(), context.DeadlineExceeded) {
			return MutationRunResultV1{}, errors.New("MUTATION_TIMEOUT_NOT_PASS")
		}
		if stdout.overflow || stderr.overflow {
			return MutationRunResultV1{}, errors.New("STREAM_LIMIT_EXCEEDED")
		}
		return MutationRunResultV1{}, fmt.Errorf("MUTATION_RUNNER_REJECTED: %w", err)
	}
	if stdout.overflow || stderr.overflow {
		return MutationRunResultV1{}, errors.New("STREAM_LIMIT_EXCEEDED")
	}
	if command.Process != nil {
		if err := syscall.Kill(-command.Process.Pid, 0); err == nil || !errors.Is(err, syscall.ESRCH) {
			return MutationRunResultV1{}, errors.New("MUTATION_DESCENDANT_SURVIVED")
		}
	}
	if len(bytes.TrimSpace(stderr.Bytes())) != 0 {
		return MutationRunResultV1{}, errors.New("MUTATION_RUNNER_STDERR_NONEMPTY")
	}
	var summary MutationSummaryV1
	summaryBytes := bytes.TrimSpace(stdout.Bytes())
	canonicalSummary, err := canonical.Canonicalize(summaryBytes)
	if err != nil || !bytes.Equal(summaryBytes, canonicalSummary) {
		return MutationRunResultV1{}, errors.New("MUTATION_SUMMARY_CANONICALIZATION_REJECTED")
	}
	decoder = json.NewDecoder(bytes.NewReader(summaryBytes))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&summary); err != nil {
		return MutationRunResultV1{}, err
	}
	if summary.Schema != MutationSummarySchema || summary.TaskID != corpus.TaskID || summary.CorpusRootSHA256 != corpus.CorpusRootSHA256 || summary.ExceptionCount != 51 || summary.PrecommitDeathCount != 33 || summary.PostPointerDeathCount != 1 || len(summary.FailureCodes) != 0 || summary.Verdict != "PASS" {
		return MutationRunResultV1{}, errors.New("MUTATION_SUMMARY_REJECTED")
	}
	after, err := currentOutputDigests(repo, contract)
	if err != nil || !slices.Equal(before, after) {
		return MutationRunResultV1{}, errors.New("SOURCE_ROOT_WRITE")
	}
	if dirty, err := runGit(ctx, options.GitPath, repo, "status", "--porcelain=v1", "-z", "--untracked-files=all"); err != nil || len(dirty) != 0 {
		return MutationRunResultV1{}, errors.New("SOURCE_ROOT_WRITE")
	}
	sourceRootAfter, _, err := digestTree(repo)
	if err != nil || sourceRootAfter != sourceRootBefore {
		return MutationRunResultV1{}, errors.New("SOURCE_ROOT_WRITE")
	}
	if err := verifyStagedOutputs(stage, contract, before); err != nil {
		return MutationRunResultV1{}, errors.New("MUTATION_STAGE_DRIFT")
	}
	stageAfter, _, err := digestTree(stage)
	if err != nil || stageAfter != stageDigest {
		return MutationRunResultV1{}, errors.New("MUTATION_STAGE_DRIFT")
	}
	corpusDigest := sha256.Sum256(corpusBytes)
	stdoutDigest := sha256.Sum256(stdout.Bytes())
	stderrDigest := sha256.Sum256(stderr.Bytes())
	result := MutationRunResultV1{
		Schema: mutationResultSchema, TaskID: options.TaskID, SourceCommit: commit, SourceTreeSHA256: sourceTree,
		CorpusSHA256: hex.EncodeToString(corpusDigest[:]), CorpusRootSHA256: corpus.CorpusRootSHA256, PrivateStageSHA256: stageDigest,
		HarnessSHA256: harnessDigest, InterpreterSHA256: interpreterDigest, StdoutSHA256: hex.EncodeToString(stdoutDigest[:]), StderrSHA256: hex.EncodeToString(stderrDigest[:]),
		ExceptionCount: 51, PrecommitDeathCount: 33, PostPointerDeathCount: 1, SourceZeroWrite: true, StageUnchanged: true, DescendantsZero: true,
		Verdict: "PASS", ResultRootSHA256: strings.Repeat("0", 64),
	}
	root, err := mutationResultRoot(result)
	if err != nil {
		return MutationRunResultV1{}, err
	}
	result.ResultRootSHA256 = root
	if err := writeCanonicalAtomic(resultPath, result, 0o600); err != nil {
		return MutationRunResultV1{}, err
	}
	return result, nil
}

func verifyStagedOutputs(stage string, contract bootstrapTaskContract, want []EvidenceOutputDigestV1) error {
	if len(want) != len(contract.outputs) {
		return errors.New("MUTATION_STAGE_OUTPUT_MISMATCH")
	}
	for index, output := range contract.outputs {
		digest, size, err := digestOutput(filepath.Join(stage, filepath.FromSlash(output.locator)), output.kind)
		if err != nil || digest != want[index].SHA256 || fmt.Sprint(size) != want[index].BytesU64 {
			return errors.New("MUTATION_STAGE_OUTPUT_MISMATCH")
		}
	}
	return nil
}

func mutationResultRoot(result MutationRunResultV1) (string, error) {
	result.ResultRootSHA256 = strings.Repeat("0", 64)
	encoded, err := json.Marshal(result)
	if err != nil {
		return "", err
	}
	jcs, err := canonical.Canonicalize(encoded)
	if err != nil {
		return "", err
	}
	digest := sha256.Sum256(append([]byte("tetra-bootstrap-mutation-run-result-v1\x00"), jcs...))
	return hex.EncodeToString(digest[:]), nil
}

type boundedBuffer struct {
	bytes.Buffer
	limit    int
	overflow bool
}

func (b *boundedBuffer) Write(input []byte) (int, error) {
	if b.Buffer.Len()+len(input) > b.limit {
		remaining := b.limit - b.Buffer.Len()
		if remaining > 0 {
			_, _ = b.Buffer.Write(input[:remaining])
		}
		b.overflow = true
		return len(input), nil
	}
	return b.Buffer.Write(input)
}
