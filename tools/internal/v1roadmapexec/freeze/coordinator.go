package freeze

import (
	"archive/zip"
	"context"
	"crypto/sha256"
	"debug/elf"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"tetra_language/tools/internal/v1roadmapexec/runner"
)

type Options struct {
	RepoRoot         string
	Capsule          string
	VerificationRoot string
}

type Result struct {
	SourceDigestLedger SourceDigestLedgerV1 `json:"source_digest_ledger"`
	ToolCapsule        ToolCapsuleV1        `json:"tool_capsule"`
	VerificationReport VerificationReportV2 `json:"verification_report"`
	TrustInputs        TrustInputsV1        `json:"trust_inputs"`
}

type buildSpec struct {
	id, packagePath, destination string
}

type builtExecutable struct {
	spec              buildSpec
	path              string
	digest            string
	sourceTreeSHA256  string
	buildRecipeSHA256 string
	build             CapsuleBuildV1
}

type capsuleAssembler struct {
	root       string
	objects    []CapsuleObjectV1
	objectByID map[string]CapsuleObjectV1
}

var ledgerPaths = []string{
	".workflow/tetra-v1-roadmap-ultra-rearchitecture/decisions/P40-plan-authority-cycle-v1.md",
	".workflow/tetra-v1-roadmap-ultra-rearchitecture/decisions/P41-jcs-uint64-encoding-v1.md",
	".workflow/tetra-v1-roadmap-ultra-rearchitecture/decisions/P43-workflow-bootstrap-scope-v1.md",
	".workflow/tetra-v1-roadmap-ultra-rearchitecture/decisions/P44-fd-capacity-profile-v1.md",
	".workflow/tetra-v1-roadmap-ultra-rearchitecture/decisions/P45-publication-attempt-id-v1.md",
	".workflow/tetra-v1-roadmap-ultra-rearchitecture/execution-kernel/mutation-corpus.v1.json",
	".workflow/tetra-v1-roadmap-ultra-rearchitecture/execution-kernel/wk-exe-01-schema-replay.v1.json",
	".workflow/tetra-v1-roadmap-ultra-rearchitecture/execution-kernel/wk-exe-02-controller-replay.v1.json",
	".workflow/tetra-v1-roadmap-ultra-rearchitecture/execution-kernel/wk-exe-03-proof-replay.v1.json",
	".workflow/tetra-v1-roadmap-ultra-rearchitecture/execution-kernel/wk-exe-04-capability-replay.v1.json",
	".workflow/tetra-v1-roadmap-ultra-rearchitecture/execution-kernel/wk-exe-05-adversarial-report.v1.json",
	".workflow/tetra-v1-roadmap-ultra-rearchitecture/results/P39-execution-contract-corrected-adjudication.md",
	".workflow/tetra-v1-roadmap-ultra-rearchitecture/results/P42-workflow-kernel-preflight.md",
	"docs/architecture/ARCHITECTURE_FREEZE.md",
	"docs/contracts/release/v1-roadmap-evidence-contracts.v1.json",
	"docs/contracts/release/v1-roadmap-execution-kernel.v3.schema.json",
	"docs/contracts/release/v1-roadmap-execution-kernel.v4.schema.json",
	"docs/plans/2026-07-22-wk-exe-06-trust-bundle-v4-successor-design.md",
	"docs/contracts/release/v1-roadmap-proof-cases.v1.json",
	"docs/contracts/release/v1-roadmap-proof-modules.v1.json",
	"docs/contracts/release/v1-roadmap-task-graph.v1.json",
	"docs/contracts/release/v1-roadmap-task-io.v1.json",
	"docs/plans/2026-07-13-tetra-v1-release-state-master-roadmap.md",
	"docs/release/v1_0/technical_decision_ledger.md",
	"tools/cmd/v1-roadmap-exec",
	"tools/internal/v1roadmapexec",
	"tools/roadmapexec/engine-b",
	"tools/roadmapexec/mutation-corpus",
	"tools/scriptstest/release_v10/roadmap_execution_kernel_test.py",
}

var pythonModuleFiles = []string{
	"_collections_abc.py", "abc.py", "codecs.py", "collections/__init__.py", "contextlib.py",
	"copyreg.py", "encodings/__init__.py", "encodings/aliases.py", "encodings/utf_8.py",
	"enum.py", "fnmatch.py", "functools.py", "genericpath.py", "glob.py", "hashlib.py",
	"importlib/__init__.py", "importlib/_abc.py", "importlib/_bootstrap.py",
	"importlib/_bootstrap_external.py", "importlib/util.py", "io.py", "json/__init__.py",
	"json/decoder.py", "json/encoder.py", "json/scanner.py", "keyword.py", "linecache.py",
	"ntpath.py", "operator.py", "os.py", "pathlib/__init__.py", "pathlib/_os.py",
	"posixpath.py", "re/__init__.py", "re/_casefix.py", "re/_compiler.py", "re/_constants.py",
	"re/_parser.py", "reprlib.py", "stat.py", "types.py", "zipimport.py",
}

var pythonExtensionPrefixes = []string{"_blake2.", "_hashlib.", "_json.", "_sha2.", "fcntl.", "grp.", "zlib."}

func Run(ctx context.Context, options Options) (Result, error) {
	repo, capsule, verification, err := validateOptions(options)
	if err != nil {
		return Result{}, err
	}
	outputs := []string{
		filepath.Join(verification, "source-digest-ledger.v1.json"),
		filepath.Join(verification, "tool-capsule.v1.json"),
		filepath.Join(verification, "verification-report.v1.json"),
		filepath.Join(verification, "bootstrap-trust-inputs.v1.json"),
		capsule,
	}
	for _, output := range outputs {
		if _, err := os.Lstat(output); !errors.Is(err, fs.ErrNotExist) {
			if err == nil {
				return Result{}, fmt.Errorf("freeze output already exists: %s", output)
			}
			return Result{}, err
		}
	}
	commit, err := cleanCommit(ctx, repo)
	if err != nil {
		return Result{}, err
	}
	authorityDigest, predecessorCommit, err := predecessorBindings(repo, verification)
	if err != nil {
		return Result{}, err
	}
	rawRoot, err := retrospectiveRawRoot(predecessorCommit)
	if err != nil {
		return Result{}, err
	}
	cacheBase := "/home/tetra/.cache/tetra-language"
	if info, err := os.Stat(cacheBase); err != nil || !info.IsDir() {
		return Result{}, errors.New("persistent tetra-language cache root is unavailable")
	}
	stage, err := os.MkdirTemp(cacheBase, "wk-exe-06-freeze-stage-")
	if err != nil {
		return Result{}, err
	}
	defer os.RemoveAll(stage)
	stageVerification := filepath.Join(stage, "verification")
	stageCapsule := filepath.Join(stage, "capsule")
	if err := os.MkdirAll(stageVerification, 0o700); err != nil {
		return Result{}, err
	}

	ledger, err := buildSourceLedger(repo, commit, authorityDigest)
	if err != nil {
		return Result{}, err
	}
	ledgerPath := filepath.Join(stageVerification, "source-digest-ledger.v1.json")
	if err := writeCanonicalNew(ledgerPath, ledger, 0o644); err != nil {
		return Result{}, err
	}
	ledgerSHA, _, err := digestRegularFile(ledgerPath)
	if err != nil {
		return Result{}, err
	}

	assembler := &capsuleAssembler{root: stageCapsule, objectByID: map[string]CapsuleObjectV1{}}
	builds, executableByID, err := buildGoCapsule(ctx, repo, stage, assembler)
	if err != nil {
		return Result{}, err
	}
	closure, err := assembleHostClosure(repo, assembler)
	if err != nil {
		return Result{}, err
	}
	replay, err := replayRetrospective(ctx, repo, rawRoot, stage, assembler, executableByID, closure.pythonPath)
	if err != nil {
		return Result{}, err
	}
	producer, err := finalizeProducerReceipt(CapsuleProducerReceiptV1{
		Schema: producerSchema, SourceCommit: commit, SourceDigestLedgerSHA256: ledgerSHA,
		RetrospectiveRawRootSHA256:   replay.rawRootSHA256,
		RetrospectiveEngineASHA256:   replay.engineASHA256,
		RetrospectiveEngineBSHA256:   replay.engineBSHA256,
		RetrospectiveProofSealSHA256: replay.sealSHA256, Builds: builds,
	})
	if err != nil {
		return Result{}, err
	}
	producerPath := filepath.Join(stageCapsule, "producer-receipt.v1.json")
	if err := writeCanonicalNew(producerPath, producer, 0o444); err != nil {
		return Result{}, err
	}
	producerObject, err := assembler.addExisting("producer-receipt", "CONFIGURATION", "producer-receipt.v1.json")
	if err != nil {
		return Result{}, err
	}
	treeSHA, _, err := digestTreeV2(stageCapsule)
	if err != nil {
		return Result{}, err
	}
	executables, err := executableBindings(assembler, executableByID, closure, treeSHA, producerObject.SHA256)
	if err != nil {
		return Result{}, err
	}
	sort.Slice(assembler.objects, func(i, j int) bool { return assembler.objects[i].ObjectID < assembler.objects[j].ObjectID })
	capsuleManifest := ToolCapsuleV1{
		Schema: capsuleSchema, Target: "linux-x64", TreeSHA256: treeSHA,
		Objects: assembler.objects, Executables: executables,
		DynamicDependencySetSHA256: dynamicDependencyDigest(assembler.objects),
		CABundleSHA256:             closure.caSHA256, ProducerReceiptSHA256: producerObject.SHA256,
	}
	if err := validateToolCapsule(capsuleManifest); err != nil {
		return Result{}, err
	}
	capsuleManifestPath := filepath.Join(stageVerification, "tool-capsule.v1.json")
	if err := writeCanonicalNew(capsuleManifestPath, capsuleManifest, 0o644); err != nil {
		return Result{}, err
	}
	capsuleManifestSHA, _, err := digestRegularFile(capsuleManifestPath)
	if err != nil {
		return Result{}, err
	}
	mutationCorpusSHA, _, err := digestRegularFile(filepath.Join(verification, "mutation-corpus.v1.json"))
	if err != nil {
		return Result{}, err
	}
	report, err := finalizeReport(VerificationReportV2{
		Schema: reportSchema, ProofProfileSHA256: replay.proofProfileSHA256, MutationCorpusSHA256: mutationCorpusSHA,
		SourceDigestLedgerSHA256: ledgerSHA, ToolCapsuleSHA256: capsuleManifestSHA,
		EngineA: replay.engineA, EngineB: replay.engineB, EngineDivergenceCount: 0,
		ExceptionCheckpointCount: 51, PrecommitDeathCheckpointCount: 33, PostPointerDeathCaseCount: 1,
		SourceWriteCount: 0, SurvivingProcessCount: 0, SurvivingDescriptorCount: 0, SurvivingReservationCount: 0,
	})
	if err != nil {
		return Result{}, err
	}
	reportPath := filepath.Join(stageVerification, "verification-report.v1.json")
	if err := writeCanonicalNew(reportPath, report, 0o644); err != nil {
		return Result{}, err
	}
	reportSHA, _, err := digestRegularFile(reportPath)
	if err != nil {
		return Result{}, err
	}
	inputs, err := FinalizeTrustInputs("1", []TrustInputV1{
		{SequenceU64: "1", Locator: trustInputOrder[0].Locator, Kind: trustInputOrder[0].Kind, SHA256: ledgerSHA},
		{SequenceU64: "2", Locator: trustInputOrder[1].Locator, Kind: trustInputOrder[1].Kind, SHA256: capsuleManifestSHA},
		{SequenceU64: "3", Locator: trustInputOrder[2].Locator, Kind: trustInputOrder[2].Kind, SHA256: reportSHA},
		{SequenceU64: "4", Locator: trustInputOrder[3].Locator, Kind: trustInputOrder[3].Kind, SHA256: replay.engineA.VectorRootSHA256},
		{SequenceU64: "5", Locator: trustInputOrder[4].Locator, Kind: trustInputOrder[4].Kind, SHA256: mutationCorpusSHA},
		{SequenceU64: "6", Locator: trustInputOrder[5].Locator, Kind: trustInputOrder[5].Kind, SHA256: treeSHA},
	})
	if err != nil {
		return Result{}, err
	}
	inputsPath := filepath.Join(stageVerification, "bootstrap-trust-inputs.v1.json")
	if err := writeCanonicalNew(inputsPath, inputs, 0o644); err != nil {
		return Result{}, err
	}
	if err := publishFreezeOutputs(stageVerification, stageCapsule, verification, capsule); err != nil {
		return Result{}, err
	}
	return Result{ledger, capsuleManifest, report, inputs}, nil
}

func validateOptions(options Options) (string, string, string, error) {
	repo, err := filepath.Abs(options.RepoRoot)
	if err != nil {
		return "", "", "", err
	}
	info, err := os.Lstat(repo)
	if err != nil || !info.IsDir() || info.Mode()&os.ModeSymlink != 0 {
		return "", "", "", errors.New("repository root must be a real directory")
	}
	resolve := func(value string) string {
		if filepath.IsAbs(value) {
			return filepath.Clean(value)
		}
		return filepath.Join(repo, filepath.Clean(value))
	}
	capsule := resolve(options.Capsule)
	verification := resolve(options.VerificationRoot)
	verificationInfo, err := os.Lstat(verification)
	if err != nil || !verificationInfo.IsDir() || verificationInfo.Mode()&os.ModeSymlink != 0 {
		return "", "", "", errors.New("verification root must be a real directory")
	}
	if !within(repo, capsule) || !within(repo, verification) || within(capsule, verification) || within(verification, capsule) {
		return "", "", "", errors.New("freeze output roots are not disjoint repository paths")
	}
	return repo, capsule, verification, nil
}

func within(root, path string) bool {
	relative, err := filepath.Rel(filepath.Clean(root), filepath.Clean(path))
	return err == nil && relative != ".." && !strings.HasPrefix(relative, ".."+string(filepath.Separator))
}

func cleanCommit(ctx context.Context, repo string) (string, error) {
	status, err := commandOutput(ctx, repo, []string{"PATH=/usr/bin:/bin", "LC_ALL=C", "GIT_CONFIG_GLOBAL=/dev/null", "GIT_CONFIG_NOSYSTEM=1"}, "/usr/bin/git", "status", "--porcelain=v1", "--untracked-files=all")
	if err != nil {
		return "", err
	}
	if len(status) != 0 {
		return "", errors.New("freeze requires a clean source worktree")
	}
	commit, err := commandOutput(ctx, repo, []string{"PATH=/usr/bin:/bin", "LC_ALL=C", "GIT_CONFIG_GLOBAL=/dev/null", "GIT_CONFIG_NOSYSTEM=1"}, "/usr/bin/git", "rev-parse", "HEAD")
	if err != nil {
		return "", err
	}
	value := strings.TrimSpace(string(commit))
	if len(value) != 40 {
		return "", errors.New("source commit is not SHA-1")
	}
	return value, nil
}

func predecessorBindings(repo, verification string) (string, string, error) {
	path := filepath.Join(verification, "wk-exe-05-adversarial-report.v1.json")
	data, err := os.ReadFile(path)
	if err != nil {
		return "", "", err
	}
	var envelope struct {
		SourceCommit     string `json:"source_commit"`
		DecisionBindings []struct {
			ID     string `json:"id"`
			SHA256 string `json:"sha256"`
		} `json:"decision_bindings"`
	}
	if err := json.Unmarshal(data, &envelope); err != nil {
		return "", "", err
	}
	for _, binding := range envelope.DecisionBindings {
		if binding.ID == "docs/contracts/release/v1-authority-manifest.v1.json" {
			if _, err := decodeDigest(binding.SHA256); err != nil || len(envelope.SourceCommit) != 40 {
				return "", "", errors.New("predecessor authority binding is invalid")
			}
			return binding.SHA256, envelope.SourceCommit, nil
		}
	}
	return "", "", errors.New("predecessor authority binding is absent")
}

func retrospectiveRawRoot(sourceCommit string) (string, error) {
	root := filepath.Join("/home/tetra/.cache/tetra-language", "wk-exe-05-"+sourceCommit[:8]+"-raw")
	info, err := os.Lstat(root)
	if err != nil || !info.IsDir() || info.Mode()&os.ModeSymlink != 0 {
		return "", errors.New("immutable WK-EXE-05 retrospective raw root is unavailable")
	}
	return root, nil
}

func buildSourceLedger(repo, commit, authorityDigest string) (SourceDigestLedgerV1, error) {
	entries := make([]SourceDigestRowV1, 0, len(ledgerPaths))
	for _, relative := range ledgerPaths {
		row, err := digestPath(filepath.Join(repo, filepath.FromSlash(relative)))
		if err != nil {
			return SourceDigestLedgerV1{}, fmt.Errorf("source ledger %s: %w", relative, err)
		}
		row.Path = relative
		entries = append(entries, row)
	}
	sort.Slice(entries, func(i, j int) bool { return entries[i].Path < entries[j].Path })
	return finalizeLedger(SourceDigestLedgerV1{Schema: ledgerSchema, SourceCommit: commit, AuthorityManifestSHA256: authorityDigest, OrderedEntryCount: len(entries), Entries: entries})
}

func buildGoCapsule(ctx context.Context, repo, stage string, assembler *capsuleAssembler) ([]CapsuleBuildV1, map[string]builtExecutable, error) {
	specs := []buildSpec{
		{"controller", "./tools/cmd/v1-roadmap-exec", "bin/v1-roadmap-exec"},
		{"capture", "./tools/internal/v1roadmapexec/capture", "bin/bootstrap-capture"},
		{"engine-a", "./tools/internal/v1roadmapexec/enginea", "bin/proof-engine-a"},
		{"proof-seal", "./tools/internal/v1roadmapexec/seal", "bin/proof-seal"},
		{"mutation-recovery", "./tools/roadmapexec/mutation-corpus", "bin/mutation-recovery"},
	}
	result := make(map[string]builtExecutable, len(specs))
	builds := make([]CapsuleBuildV1, 0, len(specs))
	for _, spec := range specs {
		sourceDirectory := filepath.Join(repo, filepath.FromSlash(strings.TrimPrefix(spec.packagePath, "./")))
		sourceDigest, _, err := digestTreeV2(sourceDirectory)
		if err != nil {
			return nil, nil, err
		}
		recipeValue := strings.Join([]string{"go1-reproducible", spec.packagePath, "CGO_ENABLED=0", "-trimpath", "-buildvcs=false", sourceDigest}, "\x00")
		recipeSum := sha256.Sum256([]byte(recipeValue))
		recipeDigest := hex.EncodeToString(recipeSum[:])
		paths := []string{filepath.Join(stage, "build-a", spec.id), filepath.Join(stage, "build-b", spec.id)}
		for index, path := range paths {
			if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
				return nil, nil, err
			}
			cache := filepath.Join("/home/tetra/.cache/tetra-language", fmt.Sprintf("go-build-wk-exe-06-%s-%c", spec.id, 'a'+index))
			if err := os.MkdirAll(cache, 0o700); err != nil {
				return nil, nil, err
			}
			ldflags := "-X main.sourceTreeSHA256=" + sourceDigest + " -X main.buildRecipeSHA256=" + recipeDigest
			env := []string{"PATH=/usr/bin:/bin", "HOME=/nonexistent", "LC_ALL=C", "TZ=UTC", "CGO_ENABLED=0", "GOTOOLCHAIN=local", "GOFLAGS=", "GOCACHE=" + cache}
			if _, err := commandOutput(ctx, repo, env, "/usr/bin/go", "build", "-trimpath", "-buildvcs=false", "-ldflags", ldflags, "-o", path, spec.packagePath); err != nil {
				return nil, nil, err
			}
		}
		first, _, err := digestRegularFile(paths[0])
		if err != nil {
			return nil, nil, err
		}
		second, _, err := digestRegularFile(paths[1])
		if err != nil || first != second {
			return nil, nil, fmt.Errorf("reproducible build mismatch for %s", spec.id)
		}
		object, err := assembler.copyObject(spec.id, "EXECUTABLE", paths[0], spec.destination, 0o555)
		if err != nil {
			return nil, nil, err
		}
		built := builtExecutable{spec: spec, path: filepath.Join(assembler.root, filepath.FromSlash(spec.destination)), digest: object.SHA256, sourceTreeSHA256: sourceDigest, buildRecipeSHA256: recipeDigest}
		built.build = CapsuleBuildV1{spec.id, spec.packagePath, sourceDigest, recipeDigest, first, second}
		result[spec.id] = built
		builds = append(builds, built.build)
	}
	return builds, result, nil
}

type hostClosure struct {
	pythonPath, loaderID, caSHA256 string
	pythonDependencyIDs            []string
	gitDependencyIDs               []string
	configurationIDs               []string
}

func assembleHostClosure(repo string, assembler *capsuleAssembler) (hostClosure, error) {
	caSource, err := filepath.EvalSymlinks("/etc/ssl/certs/ca-certificates.crt")
	if err != nil {
		return hostClosure{}, err
	}
	ca, err := assembler.copyObject("ca-bundle", "CA_BUNDLE", caSource, "ca/ca-bundle.pem", 0o444)
	if err != nil {
		return hostClosure{}, err
	}
	if _, err := assembler.copyObject("timezone-utc", "TIMEZONE", "/usr/share/zoneinfo/UTC", "share/zoneinfo/UTC", 0o444); err != nil {
		return hostClosure{}, err
	}
	if _, err := assembler.copyObject("locale-c-utf8", "LOCALE", "/usr/lib/locale/C.utf8/LC_CTYPE", "share/locale/C.utf8/LC_CTYPE", 0o444); err != nil {
		return hostClosure{}, err
	}
	python, err := assembler.copyObject("python314", "INTERPRETER", "/usr/bin/python3.14", "bin/python3.14", 0o555)
	if err != nil {
		return hostClosure{}, err
	}
	engineB, err := assembler.copyObject("engine-b", "EXECUTABLE", filepath.Join(repo, "tools/roadmapexec/engine-b/engine.py"), "bin/engine-b.py", 0o555)
	if err != nil {
		return hostClosure{}, err
	}
	_ = engineB
	git, err := assembler.copyObject("git", "EXECUTABLE", "/usr/bin/git", "bin/git", 0o555)
	if err != nil {
		return hostClosure{}, err
	}
	_ = git
	zipPath := filepath.Join(assembler.root, "lib/python314.zip")
	if err := writePythonStdlibZip(zipPath); err != nil {
		return hostClosure{}, err
	}
	pythonModules, err := assembler.addExisting("python314-stdlib", "MODULE_CACHE", "lib/python314.zip")
	if err != nil {
		return hostClosure{}, err
	}
	pythonRoots := []string{"/usr/bin/python3.14"}
	entries, err := os.ReadDir("/usr/lib/python3.14/lib-dynload")
	if err != nil {
		return hostClosure{}, err
	}
	for _, entry := range entries {
		if entry.Type().IsRegular() && selectedPythonExtension(entry.Name()) {
			source := filepath.Join("/usr/lib/python3.14/lib-dynload", entry.Name())
			id := "python-ext-" + boundedName(entry.Name())
			object, err := assembler.copyObject(id, "SHARED_LIBRARY", source, "lib/python3.14/lib-dynload/"+entry.Name(), 0o444)
			if err != nil {
				return hostClosure{}, err
			}
			pythonRoots = append(pythonRoots, source)
			_ = object
		}
	}
	gitRoots := []string{"/usr/bin/git"}
	var gitConfigurationIDs []string
	gitEntries, err := os.ReadDir("/usr/lib/git-core")
	if err != nil {
		return hostClosure{}, err
	}
	for _, entry := range gitEntries {
		source := filepath.Join("/usr/lib/git-core", entry.Name())
		info, err := os.Stat(source)
		if err != nil || !info.Mode().IsRegular() {
			continue
		}
		object, err := assembler.copyObject("git-core-"+boundedName(entry.Name()), "CONFIGURATION", source, "libexec/git-core/"+entry.Name(), info.Mode().Perm())
		if err != nil {
			return hostClosure{}, err
		}
		gitConfigurationIDs = append(gitConfigurationIDs, object.ObjectID)
		if isELF(source) {
			gitRoots = append(gitRoots, source)
			_ = object
		}
	}
	loaderPath, pythonLibraries, err := copyELFClosure(assembler, pythonRoots)
	if err != nil {
		return hostClosure{}, err
	}
	gitLoader, gitLibraries, err := copyELFClosure(assembler, gitRoots)
	if err != nil {
		return hostClosure{}, err
	}
	if loaderPath != gitLoader {
		return hostClosure{}, errors.New("host executable loaders diverge")
	}
	config := map[string]any{
		"schema": "tetra.v1.tool-capsule-environment.v1", "clear_environment": true,
		"path": "/capsule/bin", "python_home": "/capsule", "git_exec_path": "/capsule/libexec/git-core",
		"ssl_cert_file": "/capsule/ca/ca-bundle.pem", "timezone": "UTC", "locale": "C.UTF-8",
	}
	configPath := filepath.Join(assembler.root, "config/environment.v1.json")
	if err := writeCanonicalNew(configPath, config, 0o444); err != nil {
		return hostClosure{}, err
	}
	configObject, err := assembler.addExisting("environment-config", "CONFIGURATION", "config/environment.v1.json")
	if err != nil {
		return hostClosure{}, err
	}
	pythonIDs := append([]string{pythonModules.ObjectID}, pythonLibraries...)
	sort.Strings(pythonIDs)
	sort.Strings(gitLibraries)
	configurationIDs := append([]string{configObject.ObjectID}, gitConfigurationIDs...)
	sort.Strings(configurationIDs)
	return hostClosure{filepath.Join(assembler.root, filepath.FromSlash(python.Path)), "elf-loader", ca.SHA256, pythonIDs, gitLibraries, configurationIDs}, nil
}

func writePythonStdlibZip(path string) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	file, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o444)
	if err != nil {
		return err
	}
	archive := zip.NewWriter(file)
	files := append([]string(nil), pythonModuleFiles...)
	sort.Strings(files)
	for _, relative := range files {
		source := filepath.Join("/usr/lib/python3.14", filepath.FromSlash(relative))
		info, err := os.Lstat(source)
		if err != nil || !info.Mode().IsRegular() || info.Mode()&os.ModeSymlink != 0 {
			archive.Close()
			file.Close()
			return fmt.Errorf("pinned Python module is unavailable: %s", relative)
		}
		header := &zip.FileHeader{Name: filepath.ToSlash(relative), Method: zip.Deflate}
		header.SetMode(0o444)
		header.SetModTime(time.Date(1980, 1, 1, 0, 0, 0, 0, time.UTC))
		writer, err := archive.CreateHeader(header)
		if err != nil {
			archive.Close()
			file.Close()
			return err
		}
		input, err := os.Open(source)
		if err != nil {
			archive.Close()
			file.Close()
			return err
		}
		_, copyErr := io.Copy(writer, input)
		closeErr := input.Close()
		if err := errors.Join(copyErr, closeErr); err != nil {
			archive.Close()
			file.Close()
			return err
		}
	}
	return errors.Join(archive.Close(), file.Sync(), file.Close())
}

func selectedPythonExtension(name string) bool {
	if !strings.HasSuffix(name, ".so") {
		return false
	}
	for _, prefix := range pythonExtensionPrefixes {
		if strings.HasPrefix(name, prefix) {
			return true
		}
	}
	return false
}

func copyELFClosure(assembler *capsuleAssembler, roots []string) (string, []string, error) {
	search := []string{"/usr/lib", "/usr/lib64", "/lib", "/lib64", "/usr/lib/x86_64-linux-gnu", "/lib/x86_64-linux-gnu"}
	queue := append([]string(nil), roots...)
	seen := map[string]bool{}
	libraryIDs := map[string]bool{}
	loaderPath := ""
	for len(queue) > 0 {
		path := queue[0]
		queue = queue[1:]
		resolved, err := filepath.EvalSymlinks(path)
		if err != nil {
			return "", nil, err
		}
		if seen[resolved] || !isELF(resolved) {
			continue
		}
		seen[resolved] = true
		binary, err := elf.Open(resolved)
		if err != nil {
			return "", nil, err
		}
		libraries, err := binary.ImportedLibraries()
		if err != nil {
			binary.Close()
			return "", nil, err
		}
		for _, program := range binary.Progs {
			if program.Type == elf.PT_INTERP {
				data := make([]byte, program.Filesz)
				if _, err := program.ReadAt(data, 0); err != nil && err != io.EOF {
					binary.Close()
					return "", nil, err
				}
				candidate := strings.TrimRight(string(data), "\x00")
				candidate, err = filepath.EvalSymlinks(candidate)
				if err != nil {
					binary.Close()
					return "", nil, err
				}
				if loaderPath == "" {
					loaderPath = candidate
				} else if loaderPath != candidate {
					binary.Close()
					return "", nil, errors.New("ELF loader closure diverges")
				}
			}
		}
		binary.Close()
		for _, name := range libraries {
			dependency, err := findLibrary(name, search)
			if err != nil {
				return "", nil, err
			}
			resolvedDependency, err := filepath.EvalSymlinks(dependency)
			if err != nil {
				return "", nil, err
			}
			if resolvedDependency == loaderPath {
				continue
			}
			queue = append(queue, dependency)
			id := "lib-" + boundedName(name)
			if !libraryIDs[id] {
				if _, exists := assembler.objectByID[id]; !exists {
					if _, err := assembler.copyObject(id, "SHARED_LIBRARY", dependency, "lib/"+name, 0o444); err != nil {
						return "", nil, err
					}
				}
				libraryIDs[id] = true
			}
		}
	}
	if loaderPath == "" {
		return "", nil, errors.New("dynamic ELF closure lacks a loader")
	}
	if _, exists := assembler.objectByID["elf-loader"]; !exists {
		if _, err := assembler.copyObject("elf-loader", "LOADER", loaderPath, "lib/"+filepath.Base(loaderPath), 0o555); err != nil {
			return "", nil, err
		}
	}
	ids := make([]string, 0, len(libraryIDs))
	for id := range libraryIDs {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	return loaderPath, ids, nil
}

func findLibrary(name string, search []string) (string, error) {
	for _, directory := range search {
		candidate := filepath.Join(directory, name)
		if info, err := os.Stat(candidate); err == nil && info.Mode().IsRegular() {
			return candidate, nil
		}
	}
	return "", fmt.Errorf("shared library is unavailable: %s", name)
}

func isELF(path string) bool {
	file, err := os.Open(path)
	if err != nil {
		return false
	}
	defer file.Close()
	var magic [4]byte
	_, err = io.ReadFull(file, magic[:])
	return err == nil && string(magic[:]) == "\x7fELF"
}

func boundedName(value string) string {
	var result strings.Builder
	for _, r := range value {
		if (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') || strings.ContainsRune("._-", r) {
			result.WriteRune(r)
		} else {
			result.WriteByte('-')
		}
	}
	return result.String()
}

type replayResult struct {
	rawRootSHA256, proofProfileSHA256        string
	engineASHA256, engineBSHA256, sealSHA256 string
	engineA, engineB                         EngineVerdictV1
}

func replayRetrospective(ctx context.Context, repo, predecessorRawRoot, stage string, assembler *capsuleAssembler, executables map[string]builtExecutable, pythonPath string) (replayResult, error) {
	corpusPath := filepath.Join(repo, ".workflow/tetra-v1-roadmap-ultra-rearchitecture/execution-kernel/mutation-corpus.v1.json")
	if err := validateMutationOutcome(predecessorRawRoot, corpusPath); err != nil {
		return replayResult{}, err
	}
	resultRoot := filepath.Join(stage, "retrospective")
	if err := os.MkdirAll(resultRoot, 0o700); err != nil {
		return replayResult{}, err
	}
	rawRoot := filepath.Join(stage, "retrospective-raw")
	if err := os.Mkdir(rawRoot, 0o700); err != nil {
		return replayResult{}, err
	}
	if _, err := commandOutput(ctx, "", []string{"PATH=/usr/bin:/bin", "HOME=/nonexistent", "LC_ALL=C", "TZ=UTC", "GIT_CONFIG_GLOBAL=/dev/null", "GIT_CONFIG_NOSYSTEM=1"}, executables["capture"].path, "capture", "--task", "WK-EXE-06", "--repo", repo, "--raw-root", rawRoot); err != nil {
		return replayResult{}, err
	}
	engineAPath := filepath.Join(resultRoot, "engine-a.json")
	engineBPath := filepath.Join(resultRoot, "engine-b.json")
	sealPath := filepath.Join(resultRoot, "seal.json")
	if _, err := commandOutput(ctx, "", []string{"PATH=/usr/bin:/bin", "LC_ALL=C", "TZ=UTC"}, executables["engine-a"].path, "evaluate", "--task", "WK-EXE-06", "--raw-root", rawRoot, "--out", engineAPath); err != nil {
		return replayResult{}, err
	}
	engineBScript := filepath.Join(assembler.root, "bin/engine-b.py")
	pythonLibrary := filepath.Join(assembler.root, "lib")
	pythonEnvironment := []string{"PATH=/usr/bin:/bin", "LC_ALL=C", "TZ=UTC", "LD_LIBRARY_PATH=" + pythonLibrary, "PYTHONHASHSEED=0", "PYTHONDONTWRITEBYTECODE=1", "PYTHONNOUSERSITE=1", "PYTHONUTF8=1", "PYTHONSAFEPATH=1"}
	if _, err := commandOutput(ctx, "", pythonEnvironment, pythonPath, "-I", "-S", engineBScript, "evaluate", "--task", "WK-EXE-06", "--raw-root", rawRoot, "--out", engineBPath); err != nil {
		return replayResult{}, err
	}
	if _, err := commandOutput(ctx, "", []string{"PATH=/usr/bin:/bin", "LC_ALL=C", "TZ=UTC"}, executables["proof-seal"].path, "verify-bootstrap", "--task", "WK-EXE-06", "--raw-root", rawRoot, "--engine-a", engineAPath, "--engine-b", engineBPath, "--out", sealPath); err != nil {
		return replayResult{}, err
	}
	var rawManifest struct {
		RawCaptureRootSHA256 string `json:"raw_capture_root_sha256"`
		ProofProfileSHA256   string `json:"proof_profile_sha256"`
	}
	if err := decodeCanonicalJSON(filepath.Join(rawRoot, "raw-capture.v1.json"), &rawManifest); err != nil {
		return replayResult{}, err
	}
	var rawA, rawB rawEngineVerdict
	if err := decodeCanonicalJSON(engineAPath, &rawA); err != nil {
		return replayResult{}, err
	}
	if err := decodeCanonicalJSON(engineBPath, &rawB); err != nil {
		return replayResult{}, err
	}
	if rawA.Verdict != "PASS" || rawB.Verdict != "PASS" || rawA.VectorSHA256 != rawB.VectorSHA256 || rawA.AcceptedClaimCount != rawB.AcceptedClaimCount || rawA.RejectedClaimCount != 0 || rawB.RejectedClaimCount != 0 {
		return replayResult{}, errors.New("retrospective proof engines diverged")
	}
	aSHA, _, _ := digestRegularFile(engineAPath)
	bSHA, _, _ := digestRegularFile(engineBPath)
	sealSHA, _, _ := digestRegularFile(sealPath)
	for _, item := range []struct{ id, kind, source, destination string }{
		{"replay-engine-a", "CONFIGURATION", engineAPath, "replay/wk-exe-06/engine-a.json"},
		{"replay-engine-b", "CONFIGURATION", engineBPath, "replay/wk-exe-06/engine-b.json"},
		{"replay-proof-seal", "CONFIGURATION", sealPath, "replay/wk-exe-06/seal.json"},
	} {
		if _, err := assembler.copyObject(item.id, item.kind, item.source, item.destination, 0o444); err != nil {
			return replayResult{}, err
		}
	}
	return replayResult{
		rawManifest.RawCaptureRootSHA256, rawManifest.ProofProfileSHA256, aSHA, bSHA, sealSHA,
		EngineVerdictV1{"engine-a", rawA.EngineIdentity.ExecutableSHA256, rawA.EngineIdentity.SourceTreeSHA256, "PASS", rawA.AcceptedClaimCount, 0, rawA.VectorSHA256},
		EngineVerdictV1{"engine-b", rawB.EngineIdentity.ExecutableSHA256, rawB.EngineIdentity.SourceTreeSHA256, "PASS", rawB.AcceptedClaimCount, 0, rawB.VectorSHA256},
	}, nil
}

func validateMutationOutcome(rawRoot, corpusPath string) error {
	var result struct {
		CorpusSHA256          string `json:"corpus_sha256"`
		ExceptionCount        int    `json:"exception_count"`
		PrecommitDeathCount   int    `json:"precommit_death_count"`
		PostPointerDeathCount int    `json:"post_pointer_death_count"`
		SourceZeroWrite       bool   `json:"source_zero_write"`
		DescendantsZero       bool   `json:"descendants_zero"`
		StageUnchanged        bool   `json:"stage_unchanged"`
		Verdict               string `json:"verdict"`
	}
	if err := decodeCanonicalJSON(filepath.Join(rawRoot, "mutation-run-result.v1.json"), &result); err != nil {
		return err
	}
	corpusSHA, _, err := digestRegularFile(corpusPath)
	if err != nil {
		return err
	}
	if result.CorpusSHA256 != corpusSHA || result.ExceptionCount != 51 || result.PrecommitDeathCount != 33 || result.PostPointerDeathCount != 1 || !result.SourceZeroWrite || !result.DescendantsZero || !result.StageUnchanged || result.Verdict != "PASS" {
		return errors.New("WK-EXE-05_MUTATION_OUTCOME_MISMATCH")
	}
	return nil
}

func decodeCanonicalJSON(path string, target any) error {
	data, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	var value any
	if err := json.Unmarshal(data, &value); err != nil {
		return err
	}
	want, err := canonicalBytes(value)
	if err != nil || string(want) != string(data) {
		return errors.New("noncanonical JSON evidence")
	}
	return json.Unmarshal(data, target)
}

func executableBindings(assembler *capsuleAssembler, executables map[string]builtExecutable, closure hostClosure, tree, producer string) ([]runner.ExecutableBindingV1, error) {
	ca := "ca-bundle"
	config := append([]string(nil), closure.configurationIDs...)
	static := func(id string, subprocess []string) runner.ExecutableBindingV1 {
		item := executables[id]
		subprocess = append([]string{}, subprocess...)
		sort.Strings(subprocess)
		return runner.ExecutableBindingV1{
			ExecutableID: id, TargetOS: "linux", TargetArch: "x86_64",
			ObjectSHA256: item.digest, SourceTreeSHA256: item.sourceTreeSHA256,
			BuildRecipeSHA256: item.buildRecipeSHA256, Format: "ELF_STATIC",
			DependencyObjectIDs: []string{}, SubprocessExecutableIDs: subprocess,
			ConfigurationObjectIDs: config, CABundleObjectID: ca,
			CapsuleTreeSHA256: tree, ProducerReceiptSHA256: producer,
		}
	}
	bindings := []runner.ExecutableBindingV1{
		static("controller", []string{"capture", "engine-a", "engine-b", "git", "mutation-recovery", "proof-seal"}),
		static("capture", []string{"git"}), static("engine-a", nil), static("proof-seal", nil), static("mutation-recovery", nil),
	}
	pythonObject := assembler.objectByID["python314"].SHA256
	engineBObject := assembler.objectByID["engine-b"].SHA256
	gitObject := assembler.objectByID["git"].SHA256
	loader := closure.loaderID
	pythonSource := sha256.Sum256([]byte("python314-host-interpreter-source-v1\x00" + pythonObject))
	pythonRecipe := sha256.Sum256([]byte("python314-capsule-copy-v1\x00"))
	bindings = append(bindings, runner.ExecutableBindingV1{
		ExecutableID: "python314", TargetOS: "linux", TargetArch: "x86_64",
		ObjectSHA256: pythonObject, SourceTreeSHA256: hex.EncodeToString(pythonSource[:]),
		BuildRecipeSHA256: hex.EncodeToString(pythonRecipe[:]), Format: "ELF_DYNAMIC",
		InterpreterOrLoaderID: &loader, DependencyObjectIDs: closure.pythonDependencyIDs,
		SubprocessExecutableIDs: []string{}, ConfigurationObjectIDs: config,
		CABundleObjectID: ca, CapsuleTreeSHA256: tree, ProducerReceiptSHA256: producer,
	})
	engineBBytes, err := os.ReadFile(filepath.Join(assembler.root, "bin/engine-b.py"))
	if err != nil {
		return nil, err
	}
	engineBSourceBytes := sha256.Sum256(append([]byte("engine-b-source\x00"), engineBBytes...))
	engineBRecipe := sha256.Sum256([]byte("python3.14\x00-I\x00-S\x00engine.py"))
	bindings = append(bindings, runner.ExecutableBindingV1{
		ExecutableID: "engine-b", TargetOS: "linux", TargetArch: "x86_64",
		ObjectSHA256: engineBObject, SourceTreeSHA256: hex.EncodeToString(engineBSourceBytes[:]),
		BuildRecipeSHA256: hex.EncodeToString(engineBRecipe[:]), Format: "INTERPRETER",
		InterpreterOrLoaderID: stringPointer("python314"), DependencyObjectIDs: closure.pythonDependencyIDs,
		SubprocessExecutableIDs: []string{}, ConfigurationObjectIDs: config,
		CABundleObjectID: ca, CapsuleTreeSHA256: tree, ProducerReceiptSHA256: producer,
	})
	gitSource := sha256.Sum256([]byte("git-host-executable-source-v1\x00" + gitObject))
	gitRecipe := sha256.Sum256([]byte("git-capsule-copy-v1\x00"))
	bindings = append(bindings, runner.ExecutableBindingV1{
		ExecutableID: "git", TargetOS: "linux", TargetArch: "x86_64",
		ObjectSHA256: gitObject, SourceTreeSHA256: hex.EncodeToString(gitSource[:]),
		BuildRecipeSHA256: hex.EncodeToString(gitRecipe[:]), Format: "ELF_DYNAMIC",
		InterpreterOrLoaderID: &loader, DependencyObjectIDs: closure.gitDependencyIDs,
		SubprocessExecutableIDs: []string{}, ConfigurationObjectIDs: config,
		CABundleObjectID: ca, CapsuleTreeSHA256: tree, ProducerReceiptSHA256: producer,
	})
	for index := range bindings {
		sort.Strings(bindings[index].DependencyObjectIDs)
		sort.Strings(bindings[index].ConfigurationObjectIDs)
		sort.Strings(bindings[index].SubprocessExecutableIDs)
	}
	sort.Slice(bindings, func(i, j int) bool { return bindings[i].ExecutableID < bindings[j].ExecutableID })
	return bindings, nil
}

func stringPointer(value string) *string { return &value }

func publishFreezeOutputs(stageVerification, stageCapsule, verification, capsule string) error {
	files := []string{"source-digest-ledger.v1.json", "tool-capsule.v1.json", "verification-report.v1.json", "bootstrap-trust-inputs.v1.json"}
	var published []string
	rollback := func() {
		for index := len(published) - 1; index >= 0; index-- {
			_ = os.RemoveAll(published[index])
		}
	}
	if err := os.MkdirAll(filepath.Dir(capsule), 0o755); err != nil {
		return err
	}
	if err := os.Rename(stageCapsule, capsule); err != nil {
		return err
	}
	published = append(published, capsule)
	if err := syncDirectory(filepath.Dir(capsule)); err != nil {
		rollback()
		return err
	}
	for _, name := range files {
		target := filepath.Join(verification, name)
		if err := os.Rename(filepath.Join(stageVerification, name), target); err != nil {
			rollback()
			return err
		}
		published = append(published, target)
		// Every member rename is followed by a parent-directory fsync. The later
		// capture phase durably writes the bundle before release can publish its
		// activation pointer.
		if err := syncDirectory(verification); err != nil {
			rollback()
			return err
		}
	}
	return nil
}

func syncDirectory(path string) error {
	directory, err := os.Open(path)
	if err != nil {
		return err
	}
	return errors.Join(directory.Sync(), directory.Close())
}

func (assembler *capsuleAssembler) copyObject(id, kind, source, destination string, mode fs.FileMode) (CapsuleObjectV1, error) {
	if _, exists := assembler.objectByID[id]; exists {
		return CapsuleObjectV1{}, fmt.Errorf("duplicate capsule object id: %s", id)
	}
	resolved, err := filepath.EvalSymlinks(source)
	if err != nil {
		return CapsuleObjectV1{}, err
	}
	target := filepath.Join(assembler.root, filepath.FromSlash(destination))
	if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
		return CapsuleObjectV1{}, err
	}
	input, err := os.Open(resolved)
	if err != nil {
		return CapsuleObjectV1{}, err
	}
	output, err := os.OpenFile(target, os.O_WRONLY|os.O_CREATE|os.O_EXCL, mode)
	if err != nil {
		input.Close()
		return CapsuleObjectV1{}, err
	}
	_, copyErr := io.Copy(output, input)
	err = errors.Join(copyErr, input.Close(), output.Sync(), output.Close())
	if err != nil {
		return CapsuleObjectV1{}, err
	}
	return assembler.addExisting(id, kind, destination)
}

func (assembler *capsuleAssembler) addExisting(id, kind, relative string) (CapsuleObjectV1, error) {
	if _, exists := assembler.objectByID[id]; exists {
		return CapsuleObjectV1{}, fmt.Errorf("duplicate capsule object id: %s", id)
	}
	digest, size, err := digestRegularFile(filepath.Join(assembler.root, filepath.FromSlash(relative)))
	if err != nil {
		return CapsuleObjectV1{}, err
	}
	object := CapsuleObjectV1{id, kind, filepath.ToSlash(relative), fmt.Sprint(size), digest}
	assembler.objects = append(assembler.objects, object)
	assembler.objectByID[id] = object
	return object, nil
}

func commandOutput(ctx context.Context, directory string, environment []string, executable string, argv ...string) ([]byte, error) {
	command := exec.CommandContext(ctx, executable, argv...)
	if directory != "" {
		command.Dir = directory
	}
	command.Env = append([]string(nil), environment...)
	command.Stdin = nil
	output, err := command.CombinedOutput()
	if err != nil {
		return nil, fmt.Errorf("%s %s: %w: %s", executable, strings.Join(argv, " "), err, strings.TrimSpace(string(output)))
	}
	return output, nil
}
