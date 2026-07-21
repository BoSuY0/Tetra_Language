package controller

import (
	"bytes"
	"context"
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
	"unicode"
	"unicode/utf8"

	"tetra_language/tools/internal/v1roadmapexec/canonical"
)

const (
	ProvisionalReceiptFilename = "wk-exe-02-provisional-receipt.v1.json"
	wkEXE02EvidenceLocator     = ".workflow/tetra-v1-roadmap-ultra-rearchitecture/execution-kernel/wk-exe-02-controller-replay.v1.json"
)

var wkEXE02OutputLocators = []string{
	"tools/cmd/v1-roadmap-exec",
	"tools/internal/v1roadmapexec/controller",
	"tools/internal/v1roadmapexec/gitcapture",
	"tools/internal/v1roadmapexec/recovery",
	"tools/internal/v1roadmapexec/runner",
	"tools/internal/v1roadmapexec/scheduler",
}

var wkEXE02BindingPaths = []string{
	".workflow/tetra-v1-roadmap-ultra-rearchitecture/decisions/P40-plan-authority-cycle-v1.md",
	".workflow/tetra-v1-roadmap-ultra-rearchitecture/decisions/P41-jcs-uint64-encoding-v1.md",
	".workflow/tetra-v1-roadmap-ultra-rearchitecture/decisions/P43-workflow-bootstrap-scope-v1.md",
	".workflow/tetra-v1-roadmap-ultra-rearchitecture/decisions/P44-fd-capacity-profile-v1.md",
	".workflow/tetra-v1-roadmap-ultra-rearchitecture/decisions/P45-publication-attempt-id-v1.md",
	".workflow/tetra-v1-roadmap-ultra-rearchitecture/results/P39-execution-contract-corrected-adjudication.md",
	".workflow/tetra-v1-roadmap-ultra-rearchitecture/results/P42-workflow-kernel-preflight.md",
	"docs/contracts/release/v1-roadmap-execution-kernel.v2.schema.json",
	"docs/contracts/release/v1-roadmap-execution-receipts.v2.schema.json",
	"docs/contracts/release/v1-roadmap-execution-receipts.v3.schema.json",
	"docs/contracts/release/v1-roadmap-task-io.v1.json",
	"docs/release/v1_0/technical_decision_ledger.md",
}

func WKEXE02OutputLocators() []string { return append([]string(nil), wkEXE02OutputLocators...) }
func WKEXE02BindingPaths() []string   { return append([]string(nil), wkEXE02BindingPaths...) }

type EvidenceDigestBindingV1 struct {
	ID     string `json:"id"`
	SHA256 string `json:"sha256"`
}

type EvidenceOutputDigestV1 struct {
	Locator  string `json:"locator"`
	Kind     string `json:"kind"`
	BytesU64 string `json:"bytes_u64"`
	SHA256   string `json:"sha256"`
}

type EvidenceEnvelopeV1 struct {
	Schema                string                    `json:"schema"`
	TaskID                string                    `json:"task_id"`
	RunID                 string                    `json:"run_id"`
	SourceCommit          string                    `json:"source_commit"`
	SourceTreeSHA256      string                    `json:"source_tree_sha256"`
	SourceWorktreeClean   bool                      `json:"source_worktree_clean"`
	ScopedInputRootSHA256 string                    `json:"scoped_input_root_sha256"`
	ProducerIdentity      string                    `json:"producer_identity"`
	Argv                  []string                  `json:"argv"`
	EnvironmentBindings   []EvidenceDigestBindingV1 `json:"environment_bindings"`
	DecisionBindings      []EvidenceDigestBindingV1 `json:"decision_bindings"`
	ABIBindings           []EvidenceDigestBindingV1 `json:"abi_bindings"`
	SchemaBindings        []EvidenceDigestBindingV1 `json:"schema_bindings"`
	ToolchainBindings     []EvidenceDigestBindingV1 `json:"toolchain_bindings"`
	ProfileBindings       []EvidenceDigestBindingV1 `json:"profile_bindings"`
	Outputs               []EvidenceOutputDigestV1  `json:"outputs"`
	ParentEvidenceSHA256  []string                  `json:"parent_evidence_sha256"`
	RawEvidenceRootSHA256 string                    `json:"raw_evidence_root_sha256"`
	Verdict               string                    `json:"verdict"`
	Nonclaims             []string                  `json:"nonclaims"`
	EnvelopeRootSHA256    string                    `json:"envelope_root_sha256"`
}

type ProvisionalBootstrapReceiptV1 struct {
	Schema              string                   `json:"schema"`
	TaskID              string                   `json:"task_id"`
	SourceCommit        string                   `json:"source_commit"`
	SourceTreeSHA256    string                   `json:"source_tree_sha256"`
	SourceWorktreeClean bool                     `json:"source_worktree_clean"`
	ProducerSHA256      string                   `json:"producer_sha256"`
	PrivateStage        string                   `json:"private_stage"`
	Outputs             []EvidenceOutputDigestV1 `json:"outputs"`
	ReceiptRootSHA256   string                   `json:"receipt_root_sha256"`
}

type BootstrapTaskOptions struct {
	RepoRoot, GitPath, TaskID, PrivateStage, ProvisionalReceipt string
}

type CaptureBootstrapOptions struct {
	RepoRoot, GitPath, TaskID, RawRoot, Out string
	Argv                                    []string
}

func ExecuteBootstrapTask(ctx context.Context, options BootstrapTaskOptions) (ProvisionalBootstrapReceiptV1, error) {
	if options.TaskID != "WK-EXE-02" {
		return ProvisionalBootstrapReceiptV1{}, fmt.Errorf("unsupported bootstrap task %q", options.TaskID)
	}
	repo, err := cleanAbsoluteDirectory(options.RepoRoot)
	if err != nil {
		return ProvisionalBootstrapReceiptV1{}, fmt.Errorf("repository root: %w", err)
	}
	stage, err := cleanAbsolutePath(options.PrivateStage)
	if err != nil {
		return ProvisionalBootstrapReceiptV1{}, fmt.Errorf("private stage: %w", err)
	}
	receiptPath, err := cleanAbsolutePath(options.ProvisionalReceipt)
	if err != nil {
		return ProvisionalBootstrapReceiptV1{}, fmt.Errorf("provisional receipt: %w", err)
	}
	if pathWithin(repo, stage) || pathWithin(repo, receiptPath) {
		return ProvisionalBootstrapReceiptV1{}, errors.New("private stage and provisional receipt must be outside source repository")
	}
	if err := rejectSymlinkAncestors(stage); err != nil {
		return ProvisionalBootstrapReceiptV1{}, fmt.Errorf("private stage: %w", err)
	}
	if err := rejectSymlinkAncestors(receiptPath); err != nil {
		return ProvisionalBootstrapReceiptV1{}, fmt.Errorf("provisional receipt: %w", err)
	}
	commit, sourceTree, err := inspectCleanGitSource(ctx, options.GitPath, repo)
	if err != nil {
		return ProvisionalBootstrapReceiptV1{}, err
	}
	if _, err := os.Lstat(stage); !errors.Is(err, fs.ErrNotExist) {
		if err == nil {
			return ProvisionalBootstrapReceiptV1{}, fmt.Errorf("private stage already exists: %s", stage)
		}
		return ProvisionalBootstrapReceiptV1{}, err
	}
	if err := os.MkdirAll(stage, 0o700); err != nil {
		return ProvisionalBootstrapReceiptV1{}, err
	}
	complete := false
	defer func() {
		if !complete {
			_ = os.RemoveAll(stage)
		}
	}()
	if err := requireAbsent(receiptPath); err != nil {
		return ProvisionalBootstrapReceiptV1{}, err
	}
	var outputs []EvidenceOutputDigestV1
	for _, locator := range wkEXE02OutputLocators {
		source := filepath.Join(repo, filepath.FromSlash(locator))
		destination := filepath.Join(stage, filepath.FromSlash(locator))
		digest, size, err := copyAndDigestTree(source, destination)
		if err != nil {
			return ProvisionalBootstrapReceiptV1{}, fmt.Errorf("stage %s: %w", locator, err)
		}
		outputs = append(outputs, EvidenceOutputDigestV1{Locator: locator, Kind: "TREE", BytesU64: strconv.FormatUint(size, 10), SHA256: digest})
	}
	producerDigest, err := executableDigest()
	if err != nil {
		return ProvisionalBootstrapReceiptV1{}, err
	}
	receipt := ProvisionalBootstrapReceiptV1{
		Schema: "tetra.v1.wk-exe-02-provisional-receipt.v1", TaskID: options.TaskID,
		SourceCommit: commit, SourceTreeSHA256: sourceTree, SourceWorktreeClean: true,
		ProducerSHA256: producerDigest, PrivateStage: stage, Outputs: outputs,
		ReceiptRootSHA256: strings.Repeat("0", 64),
	}
	root, err := provisionalReceiptRoot(receipt)
	if err != nil {
		return ProvisionalBootstrapReceiptV1{}, err
	}
	receipt.ReceiptRootSHA256 = root
	if err := writeCanonicalAtomic(receiptPath, receipt, 0o600); err != nil {
		return ProvisionalBootstrapReceiptV1{}, err
	}
	complete = true
	return receipt, nil
}

func CaptureBootstrap(ctx context.Context, options CaptureBootstrapOptions) (EvidenceEnvelopeV1, error) {
	if options.TaskID != "WK-EXE-02" {
		return EvidenceEnvelopeV1{}, fmt.Errorf("unsupported bootstrap task %q", options.TaskID)
	}
	repo, err := cleanAbsoluteDirectory(options.RepoRoot)
	if err != nil {
		return EvidenceEnvelopeV1{}, fmt.Errorf("repository root: %w", err)
	}
	rawRoot, err := cleanAbsoluteDirectory(options.RawRoot)
	if err != nil {
		return EvidenceEnvelopeV1{}, fmt.Errorf("raw evidence root: %w", err)
	}
	out, err := cleanAbsolutePath(options.Out)
	if err != nil {
		return EvidenceEnvelopeV1{}, fmt.Errorf("evidence output: %w", err)
	}
	if pathWithin(repo, rawRoot) || !samePath(out, filepath.Join(repo, filepath.FromSlash(wkEXE02EvidenceLocator))) {
		return EvidenceEnvelopeV1{}, errors.New("raw evidence must be external and output must equal the declared WK-EXE-02 locator")
	}
	if err := rejectSymlinkAncestors(rawRoot); err != nil {
		return EvidenceEnvelopeV1{}, fmt.Errorf("raw evidence root: %w", err)
	}
	if err := rejectSymlinkAncestors(out); err != nil {
		return EvidenceEnvelopeV1{}, fmt.Errorf("evidence output: %w", err)
	}
	if err := requireAbsent(out); err != nil {
		return EvidenceEnvelopeV1{}, err
	}
	commit, sourceTree, err := inspectCleanGitSource(ctx, options.GitPath, repo)
	if err != nil {
		return EvidenceEnvelopeV1{}, err
	}
	receiptBytes, err := os.ReadFile(filepath.Join(rawRoot, ProvisionalReceiptFilename))
	if err != nil {
		return EvidenceEnvelopeV1{}, fmt.Errorf("read provisional receipt: %w", err)
	}
	if _, err := canonical.Canonicalize(receiptBytes); err != nil {
		return EvidenceEnvelopeV1{}, fmt.Errorf("canonical provisional receipt: %w", err)
	}
	var receipt ProvisionalBootstrapReceiptV1
	if err := json.Unmarshal(receiptBytes, &receipt); err != nil {
		return EvidenceEnvelopeV1{}, fmt.Errorf("decode provisional receipt: %w", err)
	}
	if err := validateProvisionalReceipt(receipt, commit, sourceTree); err != nil {
		return EvidenceEnvelopeV1{}, err
	}
	producerDigest, err := executableDigest()
	if err != nil {
		return EvidenceEnvelopeV1{}, err
	}
	if receipt.ProducerSHA256 != producerDigest {
		return EvidenceEnvelopeV1{}, errors.New("capture producer differs from provisional producer")
	}
	privateStage, err := cleanAbsoluteDirectory(receipt.PrivateStage)
	if err != nil || pathWithin(repo, privateStage) {
		return EvidenceEnvelopeV1{}, errors.New("provisional private stage is not a valid external directory")
	}
	outputs, err := currentOutputDigests(repo)
	if err != nil {
		return EvidenceEnvelopeV1{}, err
	}
	if !equalOutputs(outputs, receipt.Outputs) {
		return EvidenceEnvelopeV1{}, errors.New("current outputs differ from the private staged receipt")
	}
	for _, output := range receipt.Outputs {
		digest, size, err := digestTree(filepath.Join(privateStage, filepath.FromSlash(output.Locator)))
		if err != nil || digest != output.SHA256 || strconv.FormatUint(size, 10) != output.BytesU64 {
			return EvidenceEnvelopeV1{}, fmt.Errorf("private staged output %s no longer matches receipt", output.Locator)
		}
	}
	rawDigest, _, err := digestTree(rawRoot)
	if err != nil {
		return EvidenceEnvelopeV1{}, fmt.Errorf("digest raw evidence: %w", err)
	}
	bindings, err := evidenceBindings(repo, rawRoot, rawDigest)
	if err != nil {
		return EvidenceEnvelopeV1{}, err
	}
	scopedRoot, err := scopedInputRoot(commit, sourceTree, rawDigest, bindings)
	if err != nil {
		return EvidenceEnvelopeV1{}, err
	}
	envelope := EvidenceEnvelopeV1{
		Schema: "tetra.release.evidence-envelope.v1", TaskID: options.TaskID,
		RunID: "wk-exe-02-" + rawDigest[:24], SourceCommit: commit, SourceTreeSHA256: sourceTree,
		SourceWorktreeClean: true, ScopedInputRootSHA256: scopedRoot,
		ProducerIdentity: "v1-roadmap-exec/capture-bootstrap", Argv: append([]string(nil), options.Argv...),
		EnvironmentBindings: bindings.environment, DecisionBindings: bindings.decision,
		ABIBindings: bindings.abi, SchemaBindings: bindings.schema,
		ToolchainBindings: bindings.toolchain, ProfileBindings: bindings.profile,
		Outputs: outputs, ParentEvidenceSHA256: []string{}, RawEvidenceRootSHA256: rawDigest,
		Verdict: "PASS",
		Nonclaims: []string{
			"WK-EXE-03 independent proof engines and claim-blind seal have not yet accepted this retrospective capture.",
			"This provisional bootstrap evidence grants no Tetra product execution or release authority.",
			"The known historical authoring projection residual remains outside this implementation evidence.",
		},
		EnvelopeRootSHA256: strings.Repeat("0", 64),
	}
	if len(envelope.Argv) == 0 {
		return EvidenceEnvelopeV1{}, errors.New("capture argv must be non-empty")
	}
	root, err := evidenceEnvelopeRoot(envelope)
	if err != nil {
		return EvidenceEnvelopeV1{}, err
	}
	envelope.EnvelopeRootSHA256 = root
	if err := writeCanonicalAtomic(out, envelope, 0o644); err != nil {
		return EvidenceEnvelopeV1{}, err
	}
	return envelope, nil
}

func ValidateEvidenceEnvelopeRoot(envelope EvidenceEnvelopeV1) error {
	want := envelope.EnvelopeRootSHA256
	envelope.EnvelopeRootSHA256 = strings.Repeat("0", 64)
	got, err := evidenceEnvelopeRoot(envelope)
	if err != nil {
		return err
	}
	if want != got {
		return fmt.Errorf("evidence envelope root = %s, want %s", want, got)
	}
	return nil
}

type bindingGroups struct {
	environment, decision, abi, schema, toolchain, profile []EvidenceDigestBindingV1
}

func evidenceBindings(repo, rawRoot, rawDigest string) (bindingGroups, error) {
	byPath := make(map[string]string, len(wkEXE02BindingPaths))
	for _, relative := range wkEXE02BindingPaths {
		digest, err := digestFile(filepath.Join(repo, filepath.FromSlash(relative)))
		if err != nil {
			return bindingGroups{}, fmt.Errorf("bind %s: %w", relative, err)
		}
		byPath[relative] = digest
	}
	decisions := append([]string(nil), wkEXE02BindingPaths[:7]...)
	authorityManifestDigest, err := digestFile(filepath.Join(rawRoot, "v1-authority-manifest.v1.json"))
	if err != nil {
		return bindingGroups{}, fmt.Errorf("bind raw authority manifest: %w", err)
	}
	decisions = append(decisions, "docs/release/v1_0/technical_decision_ledger.md")
	group := bindingGroups{
		environment: []EvidenceDigestBindingV1{
			{ID: "raw-evidence-root", SHA256: rawDigest},
			{ID: "runtime-platform", SHA256: digestValue(runtime.GOOS + "/" + runtime.GOARCH)},
		},
		decision: append(pathBindings(byPath, decisions), EvidenceDigestBindingV1{ID: "docs/contracts/release/v1-authority-manifest.v1.json", SHA256: authorityManifestDigest}),
		abi: pathBindings(byPath, []string{
			"docs/contracts/release/v1-roadmap-execution-receipts.v2.schema.json",
			"docs/contracts/release/v1-roadmap-execution-receipts.v3.schema.json",
		}),
		schema: pathBindings(byPath, []string{
			"docs/contracts/release/v1-roadmap-execution-kernel.v2.schema.json",
			"docs/contracts/release/v1-roadmap-task-io.v1.json",
		}),
		toolchain: []EvidenceDigestBindingV1{
			{ID: "go-runtime-version", SHA256: digestValue(runtime.Version())},
		},
		profile: []EvidenceDigestBindingV1{
			{ID: "campaign", SHA256: digestValue("campaign")},
			{ID: "network-destination-set:none", SHA256: digestValue("none")},
			{ID: "P44-fd-capacity-profile-v1", SHA256: byPath[".workflow/tetra-v1-roadmap-ultra-rearchitecture/decisions/P44-fd-capacity-profile-v1.md"]},
		},
	}
	producerDigest, err := executableDigest()
	if err != nil {
		return bindingGroups{}, err
	}
	group.toolchain = append(group.toolchain, EvidenceDigestBindingV1{ID: "v1-roadmap-exec", SHA256: producerDigest})
	for _, bindings := range [][]EvidenceDigestBindingV1{group.environment, group.decision, group.abi, group.schema, group.toolchain, group.profile} {
		sort.Slice(bindings, func(i, j int) bool { return bindings[i].ID < bindings[j].ID })
	}
	return group, nil
}

func pathBindings(digests map[string]string, paths []string) []EvidenceDigestBindingV1 {
	bindings := make([]EvidenceDigestBindingV1, 0, len(paths))
	for _, path := range paths {
		bindings = append(bindings, EvidenceDigestBindingV1{ID: path, SHA256: digests[path]})
	}
	return bindings
}

func currentOutputDigests(repo string) ([]EvidenceOutputDigestV1, error) {
	outputs := make([]EvidenceOutputDigestV1, 0, len(wkEXE02OutputLocators))
	for _, locator := range wkEXE02OutputLocators {
		digest, size, err := digestTree(filepath.Join(repo, filepath.FromSlash(locator)))
		if err != nil {
			return nil, fmt.Errorf("digest %s: %w", locator, err)
		}
		outputs = append(outputs, EvidenceOutputDigestV1{Locator: locator, Kind: "TREE", BytesU64: strconv.FormatUint(size, 10), SHA256: digest})
	}
	return outputs, nil
}

func validateProvisionalReceipt(receipt ProvisionalBootstrapReceiptV1, commit, sourceTree string) error {
	if receipt.Schema != "tetra.v1.wk-exe-02-provisional-receipt.v1" || receipt.TaskID != "WK-EXE-02" || !receipt.SourceWorktreeClean {
		return errors.New("provisional receipt identity is invalid")
	}
	if receipt.SourceCommit != commit || receipt.SourceTreeSHA256 != sourceTree {
		return errors.New("provisional receipt source binding is stale")
	}
	want := receipt.ReceiptRootSHA256
	receipt.ReceiptRootSHA256 = strings.Repeat("0", 64)
	got, err := provisionalReceiptRoot(receipt)
	if err != nil {
		return err
	}
	if want != got {
		return errors.New("provisional receipt root is invalid")
	}
	return nil
}

func inspectCleanGitSource(ctx context.Context, gitPath, repo string) (string, string, error) {
	if !filepath.IsAbs(gitPath) {
		return "", "", errors.New("git executable must be absolute")
	}
	status, err := runGit(ctx, gitPath, repo, "status", "--porcelain=v1", "-z", "--untracked-files=all")
	if err != nil {
		return "", "", err
	}
	if len(status) != 0 {
		return "", "", errors.New("source worktree must be clean before bootstrap capture")
	}
	commitBytes, err := runGit(ctx, gitPath, repo, "rev-parse", "--verify", "HEAD")
	if err != nil {
		return "", "", err
	}
	commit := strings.TrimSpace(string(commitBytes))
	if len(commit) != 40 {
		return "", "", fmt.Errorf("source commit is not a full SHA-1: %q", commit)
	}
	command := exec.CommandContext(ctx, gitPath, "archive", "--format=tar", "HEAD")
	command.Dir = repo
	command.Env = isolatedGitEnvironment()
	hasher := sha256.New()
	var stderr bytes.Buffer
	command.Stdout = hasher
	command.Stderr = &stderr
	if err := command.Run(); err != nil {
		return "", "", fmt.Errorf("git archive: %w: %s", err, strings.TrimSpace(stderr.String()))
	}
	return commit, hex.EncodeToString(hasher.Sum(nil)), nil
}

func runGit(ctx context.Context, gitPath, repo string, argv ...string) ([]byte, error) {
	command := exec.CommandContext(ctx, gitPath, argv...)
	command.Dir = repo
	command.Env = isolatedGitEnvironment()
	output, err := command.CombinedOutput()
	if err != nil {
		return nil, fmt.Errorf("git %s: %w: %s", strings.Join(argv, " "), err, strings.TrimSpace(string(output)))
	}
	return output, nil
}

func isolatedGitEnvironment() []string {
	return []string{
		"HOME=/nonexistent", "GIT_CONFIG_NOSYSTEM=1", "GIT_CONFIG_GLOBAL=/dev/null",
		"GIT_ATTR_NOSYSTEM=1", "LC_ALL=C", "TZ=UTC",
	}
}

func copyAndDigestTree(source, destination string) (string, uint64, error) {
	if err := copyTree(source, destination); err != nil {
		return "", 0, err
	}
	sourceDigest, sourceSize, err := digestTree(source)
	if err != nil {
		return "", 0, err
	}
	destinationDigest, destinationSize, err := digestTree(destination)
	if err != nil {
		return "", 0, err
	}
	if sourceDigest != destinationDigest || sourceSize != destinationSize {
		return "", 0, errors.New("private stage copy digest mismatch")
	}
	return sourceDigest, sourceSize, nil
}

func copyTree(source, destination string) error {
	info, err := os.Lstat(source)
	if err != nil {
		return err
	}
	if !info.IsDir() {
		return errors.New("declared tree output is not a directory")
	}
	return filepath.WalkDir(source, func(path string, entry fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		relative, err := filepath.Rel(source, path)
		if err != nil {
			return err
		}
		target := destination
		if relative != "." {
			target = filepath.Join(destination, relative)
		}
		entryInfo, err := os.Lstat(path)
		if err != nil {
			return err
		}
		if entryInfo.Mode()&os.ModeSymlink != 0 {
			return fmt.Errorf("symlink is forbidden: %s", path)
		}
		if entry.IsDir() {
			if err := os.MkdirAll(target, entryInfo.Mode().Perm()); err != nil {
				return err
			}
			return os.Chmod(target, entryInfo.Mode().Perm())
		}
		if !entryInfo.Mode().IsRegular() {
			return fmt.Errorf("non-regular output is forbidden: %s", path)
		}
		return copyRegularFile(path, target, entryInfo.Mode().Perm())
	})
}

func copyRegularFile(source, destination string, mode fs.FileMode) error {
	input, err := os.Open(source)
	if err != nil {
		return err
	}
	defer input.Close()
	output, err := os.OpenFile(destination, os.O_WRONLY|os.O_CREATE|os.O_EXCL, mode)
	if err != nil {
		return err
	}
	_, copyErr := io.Copy(output, input)
	syncErr := output.Sync()
	closeErr := output.Close()
	return errors.Join(copyErr, syncErr, closeErr)
}

type treeDigestRecord struct {
	path      string
	kind      byte
	modeClass byte
	size      uint64
	content   [32]byte
	linkCount uint32
	hardlinks [32]byte
}

const (
	campaignMaxPathBytes      = 4096
	campaignMaxComponentBytes = 255
	campaignMaxComponents     = 256
	campaignMaxTreeEntries    = 1048576
	campaignMaxFileBytes      = uint64(16) << 30
	campaignMaxTreeBytes      = uint64(64) << 30
)

func digestTree(root string) (string, uint64, error) {
	info, err := os.Lstat(root)
	if err != nil {
		return "", 0, err
	}
	if !info.IsDir() {
		return "", 0, errors.New("tree digest root is not a directory")
	}
	rootStat, ok := info.Sys().(*syscall.Stat_t)
	if !ok {
		return "", 0, errors.New("tree root lacks Unix identity")
	}
	var total uint64
	records := make([]treeDigestRecord, 0, 128)
	err = filepath.WalkDir(root, func(path string, entry fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if samePath(path, root) {
			return nil
		}
		relative, err := filepath.Rel(root, path)
		if err != nil {
			return err
		}
		relative = filepath.ToSlash(relative)
		if err := validateTreePath(relative); err != nil {
			return err
		}
		info, err := os.Lstat(path)
		if err != nil {
			return err
		}
		if info.Mode()&os.ModeSymlink != 0 {
			return fmt.Errorf("symlink is forbidden: %s", path)
		}
		stat, ok := info.Sys().(*syscall.Stat_t)
		if !ok {
			return fmt.Errorf("tree entry lacks Unix identity: %s", path)
		}
		if stat.Dev != rootStat.Dev {
			return fmt.Errorf("mount crossing is forbidden: %s", path)
		}
		record := treeDigestRecord{path: relative}
		switch {
		case info.IsDir():
			record.kind = 0
		case info.Mode().IsRegular():
			record.kind = 1
			if info.Mode().Perm()&0o111 != 0 {
				record.modeClass = 1
			}
			if info.Size() < 0 {
				return errors.New("negative file size")
			}
			record.size = uint64(info.Size())
			if record.size > campaignMaxFileBytes || total > campaignMaxTreeBytes-record.size {
				return errors.New("campaign tree byte limit exceeded")
			}
			total += record.size
			if stat.Nlink != 1 {
				return fmt.Errorf("writable hardlink is forbidden: %s", path)
			}
			record.linkCount = 1
			file, err := os.Open(path)
			if err != nil {
				return err
			}
			fileHasher := sha256.New()
			_, copyErr := io.Copy(fileHasher, file)
			closeErr := file.Close()
			if err := errors.Join(copyErr, closeErr); err != nil {
				return err
			}
			copy(record.content[:], fileHasher.Sum(nil))
		default:
			return fmt.Errorf("non-regular tree entry is forbidden: %s", path)
		}
		records = append(records, record)
		if len(records) > campaignMaxTreeEntries {
			return errors.New("campaign tree entry limit exceeded")
		}
		return nil
	})
	if err != nil {
		return "", 0, err
	}
	sort.Slice(records, func(i, j int) bool { return records[i].path < records[j].path })
	hasher := sha256.New()
	hasher.Write([]byte("tetra-path-tree-v2\x00"))
	var u32 [4]byte
	binary.BigEndian.PutUint32(u32[:], uint32(len(records)))
	hasher.Write(u32[:])
	for _, record := range records {
		encoded := encodeTreeDigestRecord(record)
		binary.BigEndian.PutUint32(u32[:], uint32(len(encoded)))
		hasher.Write(u32[:])
		hasher.Write(encoded)
	}
	return hex.EncodeToString(hasher.Sum(nil)), total, nil
}

func encodeTreeDigestRecord(record treeDigestRecord) []byte {
	encoded := make([]byte, 0, 1+4+len(record.path)+1+8+32+4+32)
	encoded = append(encoded, record.kind)
	var u32 [4]byte
	binary.BigEndian.PutUint32(u32[:], uint32(len(record.path)))
	encoded = append(encoded, u32[:]...)
	encoded = append(encoded, record.path...)
	encoded = append(encoded, record.modeClass)
	var u64 [8]byte
	binary.BigEndian.PutUint64(u64[:], record.size)
	encoded = append(encoded, u64[:]...)
	encoded = append(encoded, record.content[:]...)
	binary.BigEndian.PutUint32(u32[:], record.linkCount)
	encoded = append(encoded, u32[:]...)
	encoded = append(encoded, record.hardlinks[:]...)
	return encoded
}

func validateTreePath(path string) error {
	if path == "" || len(path) > campaignMaxPathBytes || !utf8.ValidString(path) || strings.ContainsRune(path, '\x00') {
		return errors.New("invalid canonical tree path")
	}
	components := strings.Split(path, "/")
	if len(components) > campaignMaxComponents {
		return errors.New("campaign path component count exceeded")
	}
	for _, component := range components {
		if component == "" || component == "." || component == ".." || len(component) > campaignMaxComponentBytes {
			return errors.New("invalid canonical tree path component")
		}
		for _, runeValue := range component {
			if unicode.IsControl(runeValue) {
				return errors.New("control character in canonical tree path")
			}
		}
	}
	return nil
}

func digestFile(path string) (string, error) {
	info, err := os.Lstat(path)
	if err != nil {
		return "", err
	}
	if !info.Mode().IsRegular() {
		return "", errors.New("binding is not a regular file")
	}
	file, err := os.Open(path)
	if err != nil {
		return "", err
	}
	hasher := sha256.New()
	_, copyErr := io.Copy(hasher, file)
	closeErr := file.Close()
	if err := errors.Join(copyErr, closeErr); err != nil {
		return "", err
	}
	return hex.EncodeToString(hasher.Sum(nil)), nil
}

func executableDigest() (string, error) {
	path, err := os.Executable()
	if err != nil {
		return "", err
	}
	return digestFile(path)
}

func digestValue(value string) string {
	digest := sha256.Sum256([]byte(value))
	return hex.EncodeToString(digest[:])
}

func scopedInputRoot(commit, sourceTree, rawDigest string, bindings bindingGroups) (string, error) {
	value := struct {
		SourceCommit, SourceTreeSHA256, RawEvidenceRootSHA256  string
		Environment, Decision, ABI, Schema, Toolchain, Profile []EvidenceDigestBindingV1
	}{commit, sourceTree, rawDigest, bindings.environment, bindings.decision, bindings.abi, bindings.schema, bindings.toolchain, bindings.profile}
	encoded, err := json.Marshal(value)
	if err != nil {
		return "", err
	}
	jcs, err := canonical.Canonicalize(encoded)
	if err != nil {
		return "", err
	}
	digest := sha256.Sum256(append([]byte("tetra-wk-exe-02-scoped-input-v1\x00"), jcs...))
	return hex.EncodeToString(digest[:]), nil
}

func evidenceEnvelopeRoot(envelope EvidenceEnvelopeV1) (string, error) {
	encoded, err := json.Marshal(envelope)
	if err != nil {
		return "", err
	}
	jcs, err := canonical.Canonicalize(encoded)
	if err != nil {
		return "", err
	}
	digest := sha256.Sum256(append([]byte("tetra-evidence-envelope-v1\x00"), jcs...))
	return hex.EncodeToString(digest[:]), nil
}

func provisionalReceiptRoot(receipt ProvisionalBootstrapReceiptV1) (string, error) {
	encoded, err := json.Marshal(receipt)
	if err != nil {
		return "", err
	}
	jcs, err := canonical.Canonicalize(encoded)
	if err != nil {
		return "", err
	}
	digest := sha256.Sum256(append([]byte("tetra-wk-exe-02-provisional-receipt-v1\x00"), jcs...))
	return hex.EncodeToString(digest[:]), nil
}

func writeCanonicalAtomic(path string, value any, mode fs.FileMode) error {
	encoded, err := json.Marshal(value)
	if err != nil {
		return err
	}
	jcs, err := canonical.Canonicalize(encoded)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	temporary, err := os.CreateTemp(filepath.Dir(path), ".tetra-capture-*")
	if err != nil {
		return err
	}
	temporaryPath := temporary.Name()
	defer os.Remove(temporaryPath)
	if err := temporary.Chmod(mode); err != nil {
		temporary.Close()
		return err
	}
	_, writeErr := temporary.Write(append(jcs, '\n'))
	syncErr := temporary.Sync()
	closeErr := temporary.Close()
	if err := errors.Join(writeErr, syncErr, closeErr); err != nil {
		return err
	}
	if err := os.Rename(temporaryPath, path); err != nil {
		return err
	}
	directory, err := os.Open(filepath.Dir(path))
	if err != nil {
		return err
	}
	syncErr = directory.Sync()
	closeErr = directory.Close()
	return errors.Join(syncErr, closeErr)
}

func cleanAbsoluteDirectory(path string) (string, error) {
	clean, err := cleanAbsolutePath(path)
	if err != nil {
		return "", err
	}
	info, err := os.Lstat(clean)
	if err != nil {
		return "", err
	}
	if !info.IsDir() || info.Mode()&os.ModeSymlink != 0 {
		return "", errors.New("path is not a real directory")
	}
	if err := rejectSymlinkAncestors(clean); err != nil {
		return "", err
	}
	return clean, nil
}

func cleanAbsolutePath(path string) (string, error) {
	if !filepath.IsAbs(path) {
		return "", errors.New("path must be absolute")
	}
	clean := filepath.Clean(path)
	if clean == string(filepath.Separator) {
		return "", errors.New("root path is forbidden")
	}
	return clean, nil
}

func pathWithin(root, path string) bool {
	relative, err := filepath.Rel(root, path)
	return err == nil && relative != ".." && !strings.HasPrefix(relative, ".."+string(filepath.Separator))
}

func samePath(left, right string) bool { return filepath.Clean(left) == filepath.Clean(right) }

func requireAbsent(path string) error {
	_, err := os.Lstat(path)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	return fmt.Errorf("output already exists: %s", path)
}

func rejectSymlinkAncestors(path string) error {
	current := filepath.Clean(path)
	for {
		info, err := os.Lstat(current)
		if err == nil {
			if info.Mode()&os.ModeSymlink != 0 {
				return fmt.Errorf("symlinked path component is forbidden: %s", current)
			}
		} else if !errors.Is(err, fs.ErrNotExist) {
			return err
		}
		parent := filepath.Dir(current)
		if parent == current {
			return nil
		}
		current = parent
	}
}

func equalOutputs(left, right []EvidenceOutputDigestV1) bool {
	if len(left) != len(right) {
		return false
	}
	for index := range left {
		if left[index] != right[index] {
			return false
		}
	}
	return true
}
