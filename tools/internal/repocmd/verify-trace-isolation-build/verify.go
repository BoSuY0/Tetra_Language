package command

import (
	"bufio"
	"bytes"
	"crypto/sha256"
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
	"strconv"
	"strings"

	"tetra_language/internal/strictjson"
)

const (
	linuxSourceSHA256 = "ac26e508abd56e9f8b89872b6e10c49fc823bcc70d8068a5d8504c1a7c4ff045"
	tracePatchPath    = "runtime/kernel/linux_x64/patches/linux-6.18.38-tetra-trace-isolation.patch"
	traceFragmentPath = "runtime/kernel/linux_x64/configs/linux-6.18.38-tetra-v1.fragment"
	traceConfigPath   = "runtime/kernel/linux_x64/configs/linux-6.18.38-tetra-v1.config"
	traceABIPath      = "runtime/kernel/linux_x64/include/tetra_trace_isolation_v1.h"
	traceFixtureRoot  = "tools/scriptstest/release_v10/testdata/trace_isolation"
	traceArchPath     = "docs/architecture/linux_trace_isolation_v1.md"
	toolchainLockPath = "docs/release/v1_0/toolchain-lock.v2.json"
)

type staticOptions struct {
	Repo        string
	Source      string
	Patch       string
	Lock        string
	RequireLock bool
}

type staticResult struct {
	Schema              string             `json:"schema"`
	SchemaVersion       int                `json:"schema_version"`
	ClaimScope          string             `json:"claim_scope"`
	KernelSourceSHA256  string             `json:"kernel_source_sha256"`
	PatchSHA256         string             `json:"patch_sha256"`
	FullConfigSHA256    string             `json:"full_config_sha256"`
	ABIHeaderSHA256     string             `json:"abi_header_sha256"`
	HookCount           int                `json:"hook_count"`
	PtraceCallsiteCount int                `json:"ptrace_callsite_count"`
	ProjectionCount     int                `json:"projection_count"`
	Projections         []projectionResult `json:"projections"`
	RoleFixtureCount    int                `json:"role_fixture_count"`
	MutationCaseCount   int                `json:"mutation_case_count"`
	ToolchainLock       *toolchainBinding  `json:"toolchain_lock,omitempty"`
	Nonclaims           []string           `json:"nonclaims"`
}

type projectionResult struct {
	Ordinal int    `json:"ordinal"`
	Name    string `json:"name"`
	Bytes   int    `json:"bytes"`
	SHA256  string `json:"sha256"`
}

type hookManifest struct {
	Schema              string            `json:"schema"`
	SchemaVersion       int               `json:"schema_version"`
	KernelSource        string            `json:"kernel_source"`
	KernelSourceSHA256  string            `json:"kernel_source_sha256"`
	PatchSHA256         string            `json:"patch_sha256"`
	HooksProjectionSHA  string            `json:"hooks_projection_sha256"`
	HookCount           int               `json:"hook_count"`
	Hooks               []hookManifestRow `json:"hooks"`
	PtraceCallsiteCount int               `json:"ptrace_callsite_count"`
	PtraceCallsites     []ptraceCallsite  `json:"ptrace_callsites"`
}

type hookManifestRow struct {
	Ordinal        int    `json:"ordinal"`
	ID             string `json:"id"`
	Source         string `json:"source"`
	Symbol         string `json:"symbol"`
	Classification string `json:"classification"`
	Line           int    `json:"line"`
	SourceSHA256   string `json:"source_sha256"`
}

type hookSpec struct {
	ID             string
	Source         string
	Symbol         string
	Classification string
	Line           int
}

type ptraceCallsite struct {
	Ordinal int    `json:"ordinal"`
	Source  string `json:"source"`
	Line    int    `json:"line"`
	Symbol  string `json:"symbol"`
	Mode    string `json:"mode"`
}

type toolchainBinding struct {
	Path      string `json:"path"`
	SHA256    string `json:"sha256"`
	LockID    string `json:"lock_id"`
	LaneKind  string `json:"lane_kind"`
	LaneRowID string `json:"lane_row_id"`
}

type toolchainEnvironmentRow struct {
	Ordinal int    `json:"ordinal"`
	Name    string `json:"name"`
	Value   string `json:"value"`
}

type toolchainLane struct {
	Ordinal                     int                       `json:"ordinal"`
	LaneKind                    string                    `json:"lane_kind"`
	CapsuleMemberCount          int                       `json:"capsule_member_count"`
	CapsuleMembers              []string                  `json:"capsule_members"`
	ProductMaterializerCount    int                       `json:"product_materializer_count"`
	ProductMaterializers        []string                  `json:"product_materializers"`
	DirectConsumerCount         int                       `json:"direct_consumer_count"`
	DirectConsumers             []string                  `json:"direct_consumers"`
	ByteProducer                string                    `json:"byte_producer"`
	SourceInputCount            int                       `json:"source_input_count"`
	SourceInputs                []string                  `json:"source_inputs"`
	SemanticInputCount          int                       `json:"semantic_input_count"`
	SemanticInputs              []string                  `json:"semantic_inputs"`
	Argv                        []string                  `json:"argv"`
	Environment                 []toolchainEnvironmentRow `json:"environment"`
	OutputCount                 int                       `json:"output_count"`
	Outputs                     []string                  `json:"outputs"`
	RelinkContract              string                    `json:"relink_contract"`
	InvalidationDescendantCount int                       `json:"invalidation_descendant_count"`
	InvalidationDescendants     []string                  `json:"invalidation_descendants"`
	NetworkPolicy               string                    `json:"network_policy"`
	RowID                       string                    `json:"row_id"`
}

var projectionSpecs = []projectionResult{
	{
		Ordinal: 0,
		Name:    "LINUX_TRACE_ISOLATION_V1",
		Bytes:   1677,
		SHA256:  "298fa5b02eb3db265080db937cdc70e49cd322eacd1be396521c715375fa5f7f",
	},
	{
		Ordinal: 1,
		Name:    "TRACE_ISOLATION_HOOKS_V1",
		Bytes:   2595,
		SHA256:  "179f19099dd4623c34eb34d39d1dbff96df27114064ca3c7794ab1d64b04d7f1",
	},
	{
		Ordinal: 2,
		Name:    "TRACE_ISOLATION_CONFIG_POLICY_V1",
		Bytes:   1419,
		SHA256:  "5093142fe2366cd702df6995f47024637dc2c0b505d1a0e7c0425ae0d7bb5b7b",
	},
	{
		Ordinal: 3,
		Name:    "TRACE_ISOLATION_RECEIPT_HASHES_V1",
		Bytes:   1453,
		SHA256:  "95dbe378a59cccd9184c6bd9dcd6c3683e3160fb4441b169786e59aa057cbd69",
	},
	{
		Ordinal: 4,
		Name:    "TRACE_ISOLATION_BUNDLE_V1",
		Bytes:   679,
		SHA256:  "ca94b0b1bca2eafaaf9a1a468779a0f85a36bfcbe4bf3c343f094435bf679c7c",
	},
}

var baselineSourceDigests = map[string]string{
	"fs/exec.c":                         "08569e409280653fe47c1bc44835297cfd9621094bde7cd487f10239b46eff1d",
	"fs/binfmt_elf.c":                   "94de8efdef946d505dec15a2b9cf6e41dcdde21791dceeeca7d8f2e8fdf60d45",
	"kernel/ptrace.c":                   "fb526a024bcc0d5b20e2dd42bc8424b6525ec50c3bbfeaf48976ffd0bff71f15",
	"kernel/fork.c":                     "37ebc3eb4cacdbb793da99adba7e17778fa15d7af5cef972fd703349f9bf8cd0",
	"fs/proc/base.c":                    "1d4df0fff4e3994bc2c4ad86df54157755b3ece2ea4259ebc2cef01d27c9ac88",
	"kernel/kcmp.c":                     "c2457942d431853bc14b4a30e2145221f43ae2d2a5986015aca9dee6b0fb3734",
	"kernel/sys.c":                      "0b656f8809d781b7e684a1a4c4144d925684c69e9f6050c41c6374c5206d2c8d",
	"fs/coredump.c":                     "16d99dd3a40a22fe93d303cbb7386f7b2dfe91ad7f798dc69a97dd848a1a16df",
	"arch/x86/configs/x86_64_defconfig": "f157c1c162578abba4d6e9490aef0588e26aaa2331f47023fda03c42e7c66f02",
	"scripts/kconfig/merge_config.sh":   "fecdeb0747c88f818f0d5d39333b948cdf83d9aca11c422253da17f5cc36e6f1",
}

var hookSpecs = []hookSpec{
	{
		ID:             "H01",
		Source:         "include/linux/binfmts.h",
		Symbol:         "linux_binprm",
		Classification: "STAGING",
		Line:           72,
	},
	{
		ID:             "H02",
		Source:         "fs/binfmt_elf.c",
		Symbol:         "load_elf_binary",
		Classification: "EXEC_PRECONDITION",
		Line:           1142,
	},
	{
		ID:             "H03",
		Source:         "fs/exec.c",
		Symbol:         "begin_new_exec",
		Classification: "EXEC_PRECONDITION",
		Line:           1107,
	},
	{ID: "H04", Source: "fs/exec.c", Symbol: "exec_mmap", Classification: "EXEC_COMMIT", Line: 877},
	{
		ID:             "H05",
		Source:         "fs/exec.c",
		Symbol:         "set_dumpable",
		Classification: "CENTRAL_CLAMP",
		Line:           2008,
	},
	{
		ID:             "H06",
		Source:         "fs/proc/array.c",
		Symbol:         "proc_pid_status",
		Classification: "STATUS",
		Line:           457,
	},
	{
		ID:             "H07",
		Source:         "kernel/fork.c",
		Symbol:         "copy_signal",
		Classification: "INHERITANCE",
		Line:           1710,
	},
	{
		ID:             "H08",
		Source:         "kernel/fork.c",
		Symbol:         "dup_mm",
		Classification: "INHERITANCE",
		Line:           1504,
	},
	{
		ID:             "H09",
		Source:         "kernel/fork.c",
		Symbol:         "copy_process",
		Classification: "OUTGOING_DENIAL",
		Line:           1948,
	},
	{
		ID:             "H10",
		Source:         "kernel/ptrace.c",
		Symbol:         "ptrace_attach",
		Classification: "TARGET_DENIAL",
		Line:           438,
	},
	{
		ID:             "H11",
		Source:         "kernel/ptrace.c",
		Symbol:         "ptrace_traceme",
		Classification: "OUTGOING_DENIAL",
		Line:           518,
	},
	{
		ID:             "H12",
		Source:         "kernel/ptrace.c",
		Symbol:         "__ptrace_may_access",
		Classification: "TARGET_DENIAL",
		Line:           307,
	},
	{
		ID:             "H13",
		Source:         "kernel/ptrace.c",
		Symbol:         "ptrace_request",
		Classification: "TARGET_DENIAL",
		Line:           1177,
	},
	{
		ID:             "H14",
		Source:         "kernel/ptrace.c",
		Symbol:         "compat_ptrace_request",
		Classification: "TARGET_DENIAL",
		Line:           1492,
	},
	{
		ID:             "H15",
		Source:         "kernel/ptrace.c",
		Symbol:         "ptrace_access_vm",
		Classification: "TARGET_DENIAL",
		Line:           51,
	},
	{
		ID:             "H16",
		Source:         "kernel/fork.c",
		Symbol:         "may_access_mm",
		Classification: "TARGET_DENIAL",
		Line:           1344,
	},
	{
		ID:             "H17",
		Source:         "fs/proc/base.c",
		Symbol:         "mem_open",
		Classification: "PROC_MEM_CAPABILITY",
		Line:           903,
	},
	{
		ID:             "H18",
		Source:         "fs/proc/base.c",
		Symbol:         "mem_rw",
		Classification: "PROC_MEM_REVOCATION",
		Line:           992,
	},
	{
		ID:             "H19",
		Source:         "mm/process_vm_access.c",
		Symbol:         "process_vm_rw_core",
		Classification: "TARGET_DENIAL",
		Line:           203,
	},
	{
		ID:             "H20",
		Source:         "mm/madvise.c",
		Symbol:         "process_madvise",
		Classification: "TARGET_DENIAL",
		Line:           2089,
	},
	{
		ID:             "H21",
		Source:         "kernel/pid.c",
		Symbol:         "__pidfd_fget",
		Classification: "TARGET_DENIAL",
		Line:           836,
	},
	{
		ID:             "H22",
		Source:         "kernel/kcmp.c",
		Symbol:         "SYSCALL_DEFINE5_kcmp",
		Classification: "TARGET_DENIAL",
		Line:           156,
	},
	{
		ID:             "H23",
		Source:         "kernel/events/core.c",
		Symbol:         "SYSCALL_DEFINE5_perf_event_open",
		Classification: "TARGET_DENIAL",
		Line:           13562,
	},
	{
		ID:             "H24",
		Source:         "kernel/sys.c",
		Symbol:         "SYSCALL_DEFINE5_prctl",
		Classification: "OUTGOING_DENIAL",
		Line:           2561,
	},
	{
		ID:             "H25",
		Source:         "fs/coredump.c",
		Symbol:         "vfs_coredump",
		Classification: "TARGET_DENIAL",
		Line:           1114,
	},
	{
		ID:             "H26",
		Source:         "kernel/tetra_trace_isolation.c",
		Symbol:         "TETRA_TRACE_HOOK_COUNT",
		Classification: "CALLSITE_CLOSURE",
		Line:           20,
	},
}

var expectedPtraceCallsites = []ptraceCallsite{
	{Source: "fs/pidfs.c", Line: 495, Symbol: "pidfd_get_namespace", Mode: "FSCREDS"},
	{Source: "fs/proc/array.c", Line: 490, Symbol: "do_task_stat", Mode: "FSCREDS"},
	{Source: "fs/proc/base.c", Line: 428, Symbol: "proc_pid_wchan", Mode: "FSCREDS"},
	{Source: "fs/proc/base.c", Line: 448, Symbol: "lock_trace", Mode: "ATTACH"},
	{Source: "fs/proc/base.c", Line: 719, Symbol: "proc_fd_access_allowed", Mode: "FSCREDS"},
	{Source: "fs/proc/base.c", Line: 756, Symbol: "has_pid_permissions", Mode: "FSCREDS"},
	{Source: "fs/proc/base.c", Line: 762, Symbol: "has_pid_permissions", Mode: "FSCREDS"},
	{Source: "fs/proc/base.c", Line: 2481, Symbol: "proc_map_files_lookup", Mode: "FSCREDS"},
	{Source: "fs/proc/base.c", Line: 2541, Symbol: "proc_map_files_readdir", Mode: "FSCREDS"},
	{Source: "fs/proc/base.c", Line: 3158, Symbol: "do_io_accounting", Mode: "FSCREDS"},
	{Source: "fs/proc/fd.c", Line: 94, Symbol: "proc_fdinfo_permission", Mode: "FSCREDS"},
	{Source: "fs/proc/namespaces.c", Line: 58, Symbol: "proc_ns_get_link", Mode: "FSCREDS"},
	{Source: "fs/proc/namespaces.c", Line: 83, Symbol: "proc_ns_readlink", Mode: "FSCREDS"},
	{
		Source: "kernel/events/core.c",
		Line:   13440,
		Symbol: "perf_event_task_permission",
		Mode:   "MIXED",
	},
	{Source: "kernel/fork.c", Line: 1349, Symbol: "may_access_mm", Mode: "MIXED"},
	{
		Source: "kernel/futex/syscalls.c",
		Line:   75,
		Symbol: "futex_get_robust_list_common",
		Mode:   "REALCREDS",
	},
	{Source: "kernel/kcmp.c", Line: 170, Symbol: "SYSCALL_DEFINE5_kcmp", Mode: "REALCREDS"},
	{Source: "kernel/kcmp.c", Line: 171, Symbol: "SYSCALL_DEFINE5_kcmp", Mode: "REALCREDS"},
	{Source: "kernel/nsproxy.c", Line: 382, Symbol: "validate_nsset", Mode: "REALCREDS"},
	{Source: "kernel/pid.c", Line: 844, Symbol: "__pidfd_fget", Mode: "REALCREDS"},
	{
		Source: "kernel/sched/core_sched.c",
		Line:   167,
		Symbol: "sched_core_share_pid",
		Mode:   "REALCREDS",
	},
	{
		Source: "kernel/sched/core_sched.c",
		Line:   221,
		Symbol: "sched_core_share_pid",
		Mode:   "REALCREDS",
	},
	{Source: "mm/mempolicy.c", Line: 1833, Symbol: "kernel_mbind", Mode: "REALCREDS"},
	{Source: "mm/migrate.c", Line: 2559, Symbol: "migrate_to_node", Mode: "REALCREDS"},
}

func verifyStaticClosure(options staticOptions) (staticResult, hookManifest, error) {
	var emptyResult staticResult
	var emptyManifest hookManifest

	archiveDigest, archiveBytes, err := digestFile(options.Source)
	if err != nil {
		return emptyResult, emptyManifest, fmt.Errorf("source archive: %w", err)
	}
	if archiveDigest != linuxSourceSHA256 {
		return emptyResult, emptyManifest, fmt.Errorf(
			"source archive sha256 %s, want %s",
			archiveDigest,
			linuxSourceSHA256,
		)
	}
	patchDigest, _, err := digestFile(options.Patch)
	if err != nil {
		return emptyResult, emptyManifest, fmt.Errorf("patch: %w", err)
	}
	if err := verifyPatchText(options.Patch); err != nil {
		return emptyResult, emptyManifest, err
	}
	projections, err := verifyProjections(
		filepath.Join(options.Repo, filepath.FromSlash(traceArchPath)),
	)
	if err != nil {
		return emptyResult, emptyManifest, err
	}
	if err := verifySchemaContracts(options.Repo); err != nil {
		return emptyResult, emptyManifest, err
	}
	mutationCount, err := verifyMutationCorpus(options.Repo)
	if err != nil {
		return emptyResult, emptyManifest, err
	}

	cacheRoot, err := verifierCacheRoot()
	if err != nil {
		return emptyResult, emptyManifest, err
	}
	temporaryRoot, err := os.MkdirTemp(cacheRoot, "static-")
	if err != nil {
		return emptyResult, emptyManifest, fmt.Errorf("create verification root: %w", err)
	}
	defer os.RemoveAll(temporaryRoot)

	sourceRoot, err := extractLinuxArchive(options.Source, temporaryRoot)
	if err != nil {
		return emptyResult, emptyManifest, err
	}
	if err := verifyBaselineSource(sourceRoot); err != nil {
		return emptyResult, emptyManifest, err
	}
	if err := applyPatch(sourceRoot, options.Patch); err != nil {
		return emptyResult, emptyManifest, err
	}

	hooks, err := verifyHooks(sourceRoot)
	if err != nil {
		return emptyResult, emptyManifest, err
	}
	ptraceCallsites, err := verifyPtraceCallsites(sourceRoot)
	if err != nil {
		return emptyResult, emptyManifest, err
	}
	if err := verifyPatchedSemantics(sourceRoot); err != nil {
		return emptyResult, emptyManifest, err
	}
	fullConfigDigest, err := verifyGeneratedConfig(options.Repo, sourceRoot, temporaryRoot)
	if err != nil {
		return emptyResult, emptyManifest, err
	}
	abiDigest, err := verifyABIFixtures(options.Repo, temporaryRoot)
	if err != nil {
		return emptyResult, emptyManifest, err
	}
	roleCount, err := verifyRoleFixtures(options.Repo, temporaryRoot)
	if err != nil {
		return emptyResult, emptyManifest, err
	}

	var lockBinding *toolchainBinding
	if options.RequireLock {
		binding, err := verifyToolchainLock(options.Repo, options.Lock)
		if err != nil {
			return emptyResult, emptyManifest, err
		}
		lockBinding = &binding
	} else if _, err := os.Stat(options.Lock); err == nil {
		binding, verifyErr := verifyToolchainLock(options.Repo, options.Lock)
		if verifyErr != nil {
			return emptyResult, emptyManifest, verifyErr
		}
		lockBinding = &binding
	} else if !errors.Is(err, fs.ErrNotExist) {
		return emptyResult, emptyManifest, fmt.Errorf("stat toolchain lock: %w", err)
	}

	manifest := hookManifest{
		Schema:              "tetra.security.trace-isolation-hook-manifest.v1",
		SchemaVersion:       1,
		KernelSource:        "linux-6.18.38",
		KernelSourceSHA256:  linuxSourceSHA256,
		PatchSHA256:         patchDigest,
		HooksProjectionSHA:  projectionSpecs[1].SHA256,
		HookCount:           len(hooks),
		Hooks:               hooks,
		PtraceCallsiteCount: len(ptraceCallsites),
		PtraceCallsites:     ptraceCallsites,
	}
	result := staticResult{
		Schema:              "tetra.security.trace-isolation-static-verification.v1",
		SchemaVersion:       1,
		ClaimScope:          "STATIC_BUILD_CONSISTENCY_ONLY",
		KernelSourceSHA256:  archiveDigest,
		PatchSHA256:         patchDigest,
		FullConfigSHA256:    fullConfigDigest,
		ABIHeaderSHA256:     abiDigest,
		HookCount:           len(hooks),
		PtraceCallsiteCount: len(ptraceCallsites),
		ProjectionCount:     len(projections),
		Projections:         projections,
		RoleFixtureCount:    roleCount,
		MutationCaseCount:   mutationCount,
		ToolchainLock:       lockBinding,
		Nonclaims: []string{
			"NO_BOOT_OR_RUNTIME_ISOLATION_CLAIM",
			"NO_HARDWARE_QUALIFICATION_CLAIM",
		},
	}
	_ = archiveBytes
	return result, manifest, nil
}

func findRepositoryRoot() (string, error) {
	current, err := os.Getwd()
	if err != nil {
		return "", err
	}
	for {
		if regularFile(filepath.Join(current, "go.mod")) &&
			regularFile(filepath.Join(current, filepath.FromSlash(traceArchPath))) {
			return current, nil
		}
		parent := filepath.Dir(current)
		if parent == current {
			return "", errors.New("go.mod and trace-isolation architecture were not found")
		}
		current = parent
	}
}

func verifierCacheRoot() (string, error) {
	base, err := os.UserCacheDir()
	if err != nil {
		return "", fmt.Errorf("resolve cache directory: %w", err)
	}
	root := filepath.Join(base, "tetra-language", "verify-trace-isolation")
	if err := os.MkdirAll(root, 0o700); err != nil {
		return "", fmt.Errorf("create cache directory: %w", err)
	}
	return root, nil
}

func extractLinuxArchive(archivePath, destination string) (string, error) {
	command := exec.Command("tar", "-xJf", archivePath, "-C", destination,
		"--no-same-owner", "--no-same-permissions")
	if output, err := command.CombinedOutput(); err != nil {
		return "", fmt.Errorf("extract exact source archive: %w: %s", err, limitOutput(output))
	}
	root := filepath.Join(destination, "linux-6.18.38")
	if !regularFile(filepath.Join(root, "Makefile")) {
		return "", errors.New("source archive does not contain the exact linux-6.18.38 root")
	}
	return root, nil
}

func verifyBaselineSource(root string) error {
	for relative, expected := range baselineSourceDigests {
		actual, _, err := digestFile(filepath.Join(root, filepath.FromSlash(relative)))
		if err != nil {
			return fmt.Errorf("baseline source %s: %w", relative, err)
		}
		if actual != expected {
			return fmt.Errorf("baseline source %s sha256 %s, want %s", relative, actual, expected)
		}
	}
	mmTypes, err := os.ReadFile(filepath.Join(root, "include/linux/mm_types.h"))
	if err != nil {
		return err
	}
	fsHeader, err := os.ReadFile(filepath.Join(root, "include/linux/fs.h"))
	if err != nil {
		return err
	}
	if bytes.Contains(mmTypes, []byte("MMF_TETRA_TRACE")) ||
		!bytes.Contains(mmTypes, []byte("#define MMF_TOPDOWN\t\t31")) {
		return errors.New("baseline mm flag bits 32 and 33 are not proven free")
	}
	if bytes.Contains(fsHeader, []byte("FMODE_TETRA_TRACE_SELF_MEM")) ||
		!bytes.Contains(fsHeader, []byte("FMODE_NOACCOUNT\t\t((__force fmode_t)(1 << 29))")) {
		return errors.New("baseline fmode bit 30 is not proven free")
	}
	return nil
}

func applyPatch(root, patch string) error {
	for _, dryRun := range []bool{true, false} {
		input, err := os.Open(patch)
		if err != nil {
			return fmt.Errorf("open patch: %w", err)
		}
		arguments := []string{
			"--batch", "--forward", "--fuzz=0", "--no-backup-if-mismatch",
		}
		if dryRun {
			arguments = append(arguments, "--dry-run")
		}
		arguments = append(arguments, "-p1")
		command := exec.Command("patch", arguments...)
		command.Dir = root
		command.Stdin = input
		output, commandErr := command.CombinedOutput()
		closeErr := input.Close()
		if commandErr != nil {
			return fmt.Errorf(
				"patch does not apply with zero fuzz: %w: %s",
				commandErr,
				limitOutput(output),
			)
		}
		if closeErr != nil {
			return fmt.Errorf("close patch: %w", closeErr)
		}
	}
	return nil
}

func verifyPatchText(path string) error {
	raw, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	for ordinal := 1; ordinal <= 26; ordinal++ {
		token := fmt.Sprintf("TETRA_TRACE_HOOK_H%02d", ordinal)
		if !bytes.Contains(raw, []byte(token)) {
			return fmt.Errorf("patch lacks %s", token)
		}
	}
	for _, required := range []string{
		"MMF_TETRA_TRACE_ISOLATED", "MMF_TETRA_TRACE_REVOKED",
		"FMODE_TETRA_TRACE_SELF_MEM", "tetra_trace_exec_generation",
		"tetra_trace_required_zero_padding", "atomic64_set_release",
		"smp_store_release", "force_sig(SIGKILL)",
		"CONFIG_SECURITY_TETRA_TRACE_ISOLATION",
	} {
		if !bytes.Contains(raw, []byte(required)) {
			return fmt.Errorf("patch lacks mandatory semantic token %q", required)
		}
	}
	for _, forbidden := range []string{
		"PR_SET_PTRACER", "process_vm_readv(", "compatibility fallback",
		"best effort", "allow stale",
	} {
		if bytes.Contains(bytes.ToLower(raw), []byte(strings.ToLower(forbidden))) {
			return fmt.Errorf("patch contains forbidden substitute %q", forbidden)
		}
	}
	return nil
}

func verifyHooks(root string) ([]hookManifestRow, error) {
	rows := make([]hookManifestRow, 0, len(hookSpecs))
	if len(hookSpecs) != 26 {
		return nil, errors.New("internal hook inventory is not 26 rows")
	}
	for ordinal, spec := range hookSpecs {
		path := filepath.Join(root, filepath.FromSlash(spec.Source))
		raw, err := os.ReadFile(path)
		if err != nil {
			return nil, fmt.Errorf("read hook source %s: %w", spec.Source, err)
		}
		lines := strings.Split(string(raw), "\n")
		if spec.Line <= 0 || spec.Line > len(lines) {
			return nil, fmt.Errorf("%s line %d is outside %s", spec.ID, spec.Line, spec.Source)
		}
		token := "TETRA_TRACE_HOOK_" + spec.ID
		if !strings.Contains(lines[spec.Line-1], token) {
			return nil, fmt.Errorf("%s moved from exact %s:%d", spec.ID, spec.Source, spec.Line)
		}
		digest := sha256.Sum256(raw)
		rows = append(rows, hookManifestRow{
			Ordinal:        ordinal + 1,
			ID:             spec.ID,
			Source:         spec.Source,
			Symbol:         spec.Symbol,
			Classification: spec.Classification,
			Line:           spec.Line,
			SourceSHA256:   hex.EncodeToString(digest[:]),
		})
	}
	occurrences := make(map[string]int, len(hookSpecs))
	err := filepath.WalkDir(root, func(path string, entry fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if entry.IsDir() {
			switch entry.Name() {
			case ".git", "Documentation", "tools":
				return filepath.SkipDir
			}
			return nil
		}
		if filepath.Ext(path) != ".c" && filepath.Ext(path) != ".h" {
			return nil
		}
		raw, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		for ordinal := 1; ordinal <= 26; ordinal++ {
			token := fmt.Sprintf("TETRA_TRACE_HOOK_H%02d", ordinal)
			occurrences[token] += bytes.Count(raw, []byte(token))
		}
		return nil
	})
	if err != nil {
		return nil, fmt.Errorf("scan exact hook inventory: %w", err)
	}
	for ordinal := 1; ordinal <= 26; ordinal++ {
		token := fmt.Sprintf("TETRA_TRACE_HOOK_H%02d", ordinal)
		want := 2
		switch ordinal {
		case 1, 22, 23:
			want = 3
		case 26:
			want = 4
		}
		if occurrences[token] != want {
			return nil, fmt.Errorf(
				"%s occurrence count %d, want %d",
				token,
				occurrences[token],
				want,
			)
		}
	}
	return rows, nil
}

func verifyPtraceCallsites(root string) ([]ptraceCallsite, error) {
	actual := make(map[string]string)
	err := filepath.WalkDir(root, func(path string, entry fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if entry.IsDir() {
			name := entry.Name()
			if name == ".git" || name == "Documentation" || name == "tools" {
				return filepath.SkipDir
			}
			return nil
		}
		if filepath.Ext(path) != ".c" {
			return nil
		}
		file, err := os.Open(path)
		if err != nil {
			return err
		}
		defer file.Close()
		scanner := bufio.NewScanner(file)
		line := 0
		for scanner.Scan() {
			line++
			text := strings.TrimSpace(scanner.Text())
			if !strings.Contains(text, "ptrace_may_access(") ||
				strings.Contains(text, "__ptrace_may_access(") ||
				strings.HasPrefix(text, "bool ptrace_may_access(") ||
				strings.HasPrefix(text, "*") || strings.HasPrefix(text, "/*") ||
				strings.HasPrefix(text, "//") {
				continue
			}
			relative, err := filepath.Rel(root, path)
			if err != nil {
				return err
			}
			key := filepath.ToSlash(relative) + ":" + strconv.Itoa(line)
			actual[key] = text
		}
		return scanner.Err()
	})
	if err != nil {
		return nil, fmt.Errorf("scan ptrace callsites: %w", err)
	}
	want := make(map[string]ptraceCallsite, len(expectedPtraceCallsites))
	for _, row := range expectedPtraceCallsites {
		key := row.Source + ":" + strconv.Itoa(row.Line)
		want[key] = row
	}
	if len(actual) != len(want) {
		return nil, fmt.Errorf(
			"ptrace_may_access callsite count %d, want %d",
			len(actual),
			len(want),
		)
	}
	for key := range want {
		text, exists := actual[key]
		if !exists {
			return nil, fmt.Errorf("missing or moved ptrace_may_access callsite %s", key)
		}
		row := want[key]
		if !ptraceCallsiteModeMatches(row, text) {
			return nil, fmt.Errorf("reclassified ptrace_may_access callsite %s", key)
		}
	}
	for key := range actual {
		if _, exists := want[key]; !exists {
			return nil, fmt.Errorf("extra or unclassified ptrace_may_access callsite %s", key)
		}
	}
	rows := append([]ptraceCallsite(nil), expectedPtraceCallsites...)
	sort.Slice(rows, func(left, right int) bool {
		if rows[left].Source != rows[right].Source {
			return rows[left].Source < rows[right].Source
		}
		return rows[left].Line < rows[right].Line
	})
	for index := range rows {
		rows[index].Ordinal = index
	}
	return rows, nil
}

func ptraceCallsiteModeMatches(row ptraceCallsite, text string) bool {
	switch row.Mode {
	case "FSCREDS":
		return strings.Contains(text, "PTRACE_MODE_") && strings.Contains(text, "FSCREDS")
	case "ATTACH":
		return strings.Contains(text, "PTRACE_MODE_ATTACH_FSCREDS")
	case "REALCREDS":
		return strings.Contains(text, "PTRACE_MODE_") && strings.Contains(text, "REALCREDS")
	case "MIXED":
		if row.Source == "kernel/events/core.c" {
			return strings.Contains(text, "ptrace_mode")
		}
		if row.Source == "kernel/fork.c" {
			return strings.Contains(text, "task, mode")
		}
	}
	return false
}

func verifyPatchedSemantics(root string) error {
	requirements := map[string][]string{
		"include/linux/mm_types.h": {
			"#define MMF_TETRA_TRACE_ISOLATED\t32",
			"#define MMF_TETRA_TRACE_REVOKED\t\t33",
		},
		"include/linux/fs.h": {
			"FMODE_TETRA_TRACE_SELF_MEM ((__force fmode_t)(1U << 30))",
		},
		"include/linux/sched/signal.h": {
			"u8 tetra_trace_isolated;",
			"u8 tetra_trace_required_zero_padding[7];",
			"atomic64_t tetra_trace_exec_generation;",
		},
		"kernel/tetra_trace_isolation.c": {
			"signal->nr_threads != 1",
			"atomic_read(&old_mm->mm_users) != 1",
			"current->ptrace || (bprm->unsafe & LSM_UNSAFE_PTRACE)",
			"mm_flags_set(MMF_TETRA_TRACE_REVOKED, old_mm)",
			"__mm_flags_set_mask_dumpable(bprm->mm, SUID_DUMP_DISABLE)",
			"generation == U64_MAX",
			"clone_flags & CLONE_UNTRACED",
			"force_sig(SIGKILL)",
		},
		"fs/binfmt_elf.c": {
			"main_trace_present != interp_trace_present",
			"memcmp(main_trace_property, interp_trace_property",
			"tetra_trace_validate_elf_file(interpreter)",
		},
		"fs/exec.c": {
			"tetra_trace_commit_exec(bprm, old_mm)",
			"active_mm = tsk->active_mm",
		},
		"fs/proc/base.c": {
			"(file->f_flags & O_ACCMODE) != O_RDONLY",
			"file->f_mode |= FMODE_TETRA_TRACE_SELF_MEM",
			"tetra_trace_mm_revoked(mm)",
		},
		"arch/x86/Kconfig": {
			"select PERF_EVENTS if !SECURITY_TETRA_TRACE_ISOLATION",
			"depends on KPROBES || PERF_EVENTS || UPROBES || SECURITY_TETRA_TRACE_ISOLATION",
		},
	}
	for relative, tokens := range requirements {
		raw, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(relative)))
		if err != nil {
			return fmt.Errorf("read patched source %s: %w", relative, err)
		}
		for _, token := range tokens {
			if !bytes.Contains(raw, []byte(token)) {
				return fmt.Errorf("patched source %s lacks %q", relative, token)
			}
		}
	}
	return nil
}

func verifyGeneratedConfig(repo, sourceRoot, temporaryRoot string) (string, error) {
	output := filepath.Join(temporaryRoot, "config-output")
	if err := os.MkdirAll(output, 0o700); err != nil {
		return "", err
	}
	lockedShell, err := exec.LookPath("sh")
	if err != nil {
		return "", fmt.Errorf("resolve configured shell: %w", err)
	}
	lockedShell, err = filepath.Abs(lockedShell)
	if err != nil {
		return "", fmt.Errorf("resolve configured shell path: %w", err)
	}
	makePrefix := []string{
		"-s",
		"O=" + output,
		"SHELL=" + lockedShell,
		"CONFIG_SHELL=" + lockedShell,
	}
	if err := runCommand(sourceRoot, deterministicEnvironment(), "make",
		append(append([]string(nil), makePrefix...), "x86_64_defconfig")...); err != nil {
		return "", fmt.Errorf("generate x86_64_defconfig: %w", err)
	}
	fragment := filepath.Join(repo, filepath.FromSlash(traceFragmentPath))
	baseConfig := filepath.Join(output, ".config")
	merge := filepath.Join(sourceRoot, "scripts/kconfig/merge_config.sh")
	if err := runCommand(sourceRoot, deterministicEnvironment(), lockedShell,
		merge, "-m", "-r", "-O", output, baseConfig, fragment); err != nil {
		return "", fmt.Errorf("merge exact config fragment: %w", err)
	}
	if err := runCommand(sourceRoot, deterministicEnvironment(), "make",
		append(append([]string(nil), makePrefix...), "olddefconfig")...); err != nil {
		return "", fmt.Errorf("resolve exact config: %w", err)
	}
	generated, err := os.ReadFile(filepath.Join(output, ".config"))
	if err != nil {
		return "", err
	}
	declared, err := os.ReadFile(filepath.Join(repo, filepath.FromSlash(traceConfigPath)))
	if err != nil {
		return "", err
	}
	if !bytes.Equal(generated, declared) {
		return "", errors.New("generated full config differs from the declared exact config")
	}
	if err := verifyConfigPolicy(declared); err != nil {
		return "", err
	}
	digest := sha256.Sum256(declared)
	return hex.EncodeToString(digest[:]), nil
}

func verifyConfigPolicy(config []byte) error {
	requiredY := []string{
		"CONFIG_PROC_FS=y", "CONFIG_CGROUPS=y", "CONFIG_CPUSETS=y",
		"CONFIG_CGROUP_PIDS=y", "CONFIG_SECURITY_TETRA_TRACE_ISOLATION=y",
		"CONFIG_X86_USER_SHADOW_STACK=y", "CONFIG_SECCOMP=y",
		"CONFIG_SECCOMP_FILTER=y", "CONFIG_SECURITY_YAMA=y",
		"CONFIG_STRICT_KERNEL_RWX=y", "CONFIG_RANDOMIZE_BASE=y",
		"CONFIG_PROC_MEM_NO_FORCE=y",
	}
	requiredN := []string{
		"CONFIG_BPF_SYSCALL", "CONFIG_BPF_JIT", "CONFIG_BPF_EVENTS",
		"CONFIG_PERF_EVENTS", "CONFIG_KPROBES", "CONFIG_KPROBE_EVENTS",
		"CONFIG_UPROBES", "CONFIG_UPROBE_EVENTS", "CONFIG_FUNCTION_TRACER",
		"CONFIG_FTRACE", "CONFIG_TRACING", "CONFIG_KGDB", "CONFIG_DEBUG_FS",
		"CONFIG_PROC_KCORE", "CONFIG_PROC_VMCORE", "CONFIG_PROC_PAGE_MONITOR",
		"CONFIG_COREDUMP", "CONFIG_CRASH_DUMP", "CONFIG_MODULES",
		"CONFIG_LIVEPATCH", "CONFIG_KEXEC", "CONFIG_KEXEC_FILE",
		"CONFIG_CHECKPOINT_RESTORE", "CONFIG_USERFAULTFD", "CONFIG_DEVMEM",
		"CONFIG_USER_NS", "CONFIG_IA32_EMULATION", "CONFIG_X86_X32_ABI",
		"CONFIG_BINFMT_MISC", "CONFIG_IKCONFIG",
	}
	text := string(config)
	for _, row := range requiredY {
		if !containsExactLine(text, row) {
			return fmt.Errorf("full config lacks exact policy row %q", row)
		}
	}
	for _, symbol := range requiredN {
		if !configSymbolDisabled(text, symbol) {
			return fmt.Errorf("full config enables policy-forbidden symbol %s", symbol)
		}
	}
	return nil
}

func configSymbolDisabled(text, symbol string) bool {
	assignmentPrefix := symbol + "="
	for _, line := range strings.Split(text, "\n") {
		if strings.HasPrefix(line, assignmentPrefix) {
			return false
		}
	}
	return true
}

func verifyABIFixtures(repo, temporaryRoot string) (string, error) {
	header := filepath.Join(repo, filepath.FromSlash(traceABIPath))
	digest, _, err := digestFile(header)
	if err != nil {
		return "", err
	}
	fixture := filepath.Join(repo, filepath.FromSlash(traceFixtureRoot), "abi_layout.c")
	binary := filepath.Join(temporaryRoot, "abi-layout")
	if err := runCommand(repo, deterministicEnvironment(), "cc", "-std=c11", "-Wall", "-Wextra", "-Werror", "-I", repo, fixture, "-o", binary); err != nil {
		return "", fmt.Errorf("compile ABI fixture: %w", err)
	}
	if err := runCommand(repo, deterministicEnvironment(), binary); err != nil {
		return "", fmt.Errorf("execute ABI fixture: %w", err)
	}
	return digest, nil
}

func verifyRoleFixtures(repo, temporaryRoot string) (int, error) {
	fixture := filepath.Join(repo, filepath.FromSlash(traceFixtureRoot), "trace_role_fixture.S")
	for role := uint32(1); role <= 6; role++ {
		binary := filepath.Join(temporaryRoot, fmt.Sprintf("trace-role-%d", role))
		arguments := []string{
			"-nostdlib", "-static-pie", "-fPIE", "-Wl,--build-id=none,-e,_start",
			fmt.Sprintf("-DTETRA_TRACE_ROLE=%d", role), fixture, "-o", binary,
		}
		if err := runCommand(repo, deterministicEnvironment(), "cc", arguments...); err != nil {
			return 0, fmt.Errorf("compile role %d fixture: %w", role, err)
		}
		note, err := readExactTetraELFProperty(binary)
		if err != nil {
			return 0, fmt.Errorf("parse role %d fixture: %w", role, err)
		}
		if err := validateTetraELFProperty(note, role); err != nil {
			return 0, fmt.Errorf("validate role %d fixture: %w", role, err)
		}
	}
	return 6, nil
}

func verifyProjections(path string) ([]projectionResult, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("read trace architecture: %w", err)
	}
	if bytes.Contains(raw, []byte{'\r'}) || bytes.HasPrefix(raw, []byte{0xef, 0xbb, 0xbf}) {
		return nil, errors.New("trace architecture is not canonical UTF-8 LF text")
	}
	results := make([]projectionResult, 0, len(projectionSpecs))
	for _, spec := range projectionSpecs {
		projection, err := extractProjection(raw, spec.Name)
		if err != nil {
			return nil, err
		}
		digest := sha256.Sum256(projection)
		actual := projectionResult{
			Ordinal: spec.Ordinal,
			Name:    spec.Name,
			Bytes:   len(projection),
			SHA256:  hex.EncodeToString(digest[:]),
		}
		if actual.Bytes != spec.Bytes || actual.SHA256 != spec.SHA256 {
			return nil, fmt.Errorf(
				"projection %s identity is bytes=%d sha256=%s, want bytes=%d sha256=%s",
				spec.Name,
				actual.Bytes,
				actual.SHA256,
				spec.Bytes,
				spec.SHA256,
			)
		}
		results = append(results, actual)
	}
	return results, nil
}

func extractProjection(document []byte, name string) ([]byte, error) {
	begin := []byte("<!-- BEGIN " + name + " -->\n```text\n")
	end := []byte("```\n<!-- END " + name + " -->")
	start := bytes.Index(document, begin)
	if start < 0 || bytes.Index(document[start+len(begin):], begin) >= 0 {
		return nil, fmt.Errorf("projection %s begin marker is not unique", name)
	}
	start += len(begin)
	relativeEnd := bytes.Index(document[start:], end)
	if relativeEnd < 0 {
		return nil, fmt.Errorf("projection %s end marker is missing", name)
	}
	projection := append([]byte(nil), document[start:start+relativeEnd]...)
	if len(projection) == 0 || projection[len(projection)-1] != '\n' {
		return nil, fmt.Errorf("projection %s lacks exactly one final LF", name)
	}
	return projection, nil
}

func verifySchemaContracts(repo string) error {
	paths := []string{
		"docs/contracts/release/trace-isolation-build.v1.schema.json",
		"docs/contracts/release/trace-isolation-hook-manifest.v1.schema.json",
		"docs/contracts/release/trace-isolation-receipt.v1.schema.json",
	}
	for _, relative := range paths {
		raw, err := os.ReadFile(filepath.Join(repo, filepath.FromSlash(relative)))
		if err != nil {
			return fmt.Errorf("read schema %s: %w", relative, err)
		}
		var schema map[string]any
		limits := strictjson.Limits{
			MaxInputBytes:  1 << 20,
			MaxDepth:       128,
			MaxArrayItems:  4096,
			MaxObjectKeys:  4096,
			MaxValues:      65536,
			MaxStringBytes: 1 << 16,
		}
		if err := strictjson.DecodeUseNumber(raw, &schema, limits); err != nil {
			return fmt.Errorf("decode schema %s: %w", relative, err)
		}
		if schema["$schema"] != "https://json-schema.org/draft/2020-12/schema" ||
			schema["additionalProperties"] != false {
			return fmt.Errorf("schema %s is not a closed Draft 2020-12 contract", relative)
		}
		if err := verifyExactP74SchemaNode(schema, "#", 0); err != nil {
			return fmt.Errorf("schema %s is outside the exact P74 profile: %w", relative, err)
		}
	}
	return nil
}

var exactP74SchemaKeywords = map[string]bool{
	"$defs": true, "$id": true, "$ref": true, "$schema": true,
	"additionalProperties": true, "const": true, "enum": true, "items": true,
	"maxItems": true, "maxLength": true, "maximum": true, "minItems": true,
	"minimum": true, "minLength": true, "oneOf": true, "pattern": true,
	"properties": true, "required": true, "title": true, "type": true,
	"uniqueItems": true,
}

func verifyExactP74SchemaNode(node any, location string, depth int) error {
	if depth > 64 {
		return fmt.Errorf("schema depth exceeds 64 at %s", location)
	}
	if _, ok := node.(bool); ok {
		return nil
	}
	schema, ok := node.(map[string]any)
	if !ok {
		return fmt.Errorf("schema node at %s is neither an object nor boolean", location)
	}
	for keyword := range schema {
		if !exactP74SchemaKeywords[keyword] {
			return fmt.Errorf("unsupported keyword %q at %s", keyword, location)
		}
	}
	if reference, exists := schema["$ref"]; exists {
		value, ok := reference.(string)
		if !ok || (value != "#" && !strings.HasPrefix(value, "#/")) {
			return fmt.Errorf("external or malformed reference at %s", location)
		}
	}
	for _, keyword := range []string{"properties", "$defs"} {
		raw, exists := schema[keyword]
		if !exists {
			continue
		}
		children, ok := raw.(map[string]any)
		if !ok {
			return fmt.Errorf("%s at %s is not an object", keyword, location)
		}
		for name, child := range children {
			if err := verifyExactP74SchemaNode(child,
				location+"/"+keyword+"/"+name, depth+1); err != nil {
				return err
			}
		}
	}
	for _, keyword := range []string{"additionalProperties", "items"} {
		if child, exists := schema[keyword]; exists {
			if err := verifyExactP74SchemaNode(child,
				location+"/"+keyword, depth+1); err != nil {
				return err
			}
		}
	}
	if raw, exists := schema["oneOf"]; exists {
		children, ok := raw.([]any)
		if !ok || len(children) == 0 {
			return fmt.Errorf("oneOf at %s is not a nonempty array", location)
		}
		for index, child := range children {
			if err := verifyExactP74SchemaNode(child,
				location+"/oneOf/"+strconv.Itoa(index), depth+1); err != nil {
				return err
			}
		}
	}
	return nil
}

func verifyMutationCorpus(repo string) (int, error) {
	path := filepath.Join(repo, filepath.FromSlash(traceFixtureRoot), "mutations.json")
	raw, err := os.ReadFile(path)
	if err != nil {
		return 0, err
	}
	var corpus struct {
		Schema        string `json:"schema"`
		SchemaVersion int    `json:"schema_version"`
		CaseCount     int    `json:"case_count"`
		Cases         []struct {
			ID       string `json:"id"`
			Surface  string `json:"surface"`
			Mutation string `json:"mutation"`
			Expected string `json:"expected"`
		} `json:"cases"`
	}
	if err := strictjson.Decode(raw, &corpus, strictjson.DefaultLimits()); err != nil {
		return 0, fmt.Errorf("decode mutation corpus: %w", err)
	}
	if corpus.Schema != "tetra.security.trace-isolation-static-mutations.v1" ||
		corpus.SchemaVersion != 1 || corpus.CaseCount != len(corpus.Cases) ||
		corpus.CaseCount != 45 {
		return 0, errors.New("mutation corpus identity or cardinality mismatch")
	}
	seen := make(map[string]bool, len(corpus.Cases))
	for _, item := range corpus.Cases {
		if item.ID == "" || item.Surface == "" || item.Mutation == "" || item.Expected == "" ||
			seen[item.ID] {
			return 0, errors.New("mutation corpus has an empty or duplicate row")
		}
		seen[item.ID] = true
	}
	return len(corpus.Cases), nil
}

func verifyToolchainLock(repo, path string) (toolchainBinding, error) {
	var empty toolchainBinding
	raw, err := os.ReadFile(path)
	if err != nil {
		return empty, fmt.Errorf("required ToolchainLockV2 %s: %w", path, err)
	}
	validator := filepath.Join(repo, "tools/bootstrap/v1-toolchain.sh")
	schema := filepath.Join(repo, "docs/schemas/release/toolchain-lock.v2.schema.json")
	command := exec.Command("bash", validator, "--verify-lock", path,
		"--schema", schema, "--expected-lanes", "5")
	command.Dir = repo
	command.Env = append(os.Environ(), deterministicEnvironment()...)
	if output, err := command.CombinedOutput(); err != nil {
		return empty, fmt.Errorf(
			"validate canonical ToolchainLockV2: %w: %s",
			err,
			limitOutput(output),
		)
	}
	var lock struct {
		Schema        string          `json:"schema"`
		SchemaVersion int             `json:"schema_version"`
		DecisionID    string          `json:"decision_id"`
		LaneCount     int             `json:"lane_count"`
		LockID        string          `json:"lock_id"`
		Lanes         []toolchainLane `json:"lanes"`
	}
	if err := strictjson.DecodeExtensible(
		raw, &lock, strictjson.DefaultLimits(),
	); err != nil {
		return empty, fmt.Errorf("decode ToolchainLockV2: %w", err)
	}
	if lock.Schema != "https://tetra-lang.org/schemas/release/toolchain-lock.v2.schema.json" ||
		lock.SchemaVersion != 2 || lock.DecisionID != "TD-010" ||
		lock.LaneCount != 5 || len(lock.Lanes) != 5 || !isHexDigest(lock.LockID) {
		return empty, errors.New("ToolchainLockV2 identity or five-lane cardinality mismatch")
	}
	expectedOrder := []string{
		"GO_RELEASE_TOOLS",
		"TETRA_NATIVE",
		"LINUX_TRACE_KERNEL_NATIVE",
		"SURFACE_HOST_NATIVE",
		"ACTOR_BROKER_NATIVE",
	}
	var lane *toolchainLane
	for index := range lock.Lanes {
		row := &lock.Lanes[index]
		if row.Ordinal != index || row.LaneKind != expectedOrder[index] ||
			row.CapsuleMemberCount != len(row.CapsuleMembers) ||
			row.ProductMaterializerCount != len(row.ProductMaterializers) ||
			row.DirectConsumerCount != len(row.DirectConsumers) ||
			row.SourceInputCount != len(row.SourceInputs) ||
			row.SemanticInputCount != len(row.SemanticInputs) ||
			row.OutputCount != len(row.Outputs) ||
			row.InvalidationDescendantCount != len(row.InvalidationDescendants) ||
			!isHexDigest(row.RowID) {
			return empty, fmt.Errorf("ToolchainLockV2 lane %d is not closed", index)
		}
		if index == 2 {
			lane = row
		}
	}
	if lane == nil || lane.NetworkPolicy != "NO_SOCKET" ||
		lane.ProductMaterializerCount != 1 ||
		len(lane.ProductMaterializers) != 1 ||
		lane.ProductMaterializers[0] != "V1-041T" ||
		lane.ByteProducer == "" || len(lane.Argv) == 0 || lane.RelinkContract == "" ||
		(!containsString(lane.SourceInputs, "SL-LINUX-6_18_38") &&
			!containsString(lane.CapsuleMembers, "SL-LINUX-6_18_38")) {
		return empty, errors.New(
			"LINUX_TRACE_KERNEL_NATIVE row lacks its exact materializer, producer, NO_SOCKET policy, or pinned Linux source",
		)
	}
	expectedConsumers := []string{"V1-041S", "V1-041V", "V1-050", "V1-064S", "V1-069C"}
	if !equalStringSlices(lane.DirectConsumers, expectedConsumers) {
		return empty, fmt.Errorf("LINUX_TRACE_KERNEL_NATIVE direct consumers %v, want %v",
			lane.DirectConsumers, expectedConsumers)
	}
	if err := verifyTraceLaneEnvironment(lane.Environment); err != nil {
		return empty, err
	}
	digest := sha256.Sum256(raw)
	relative, err := filepath.Rel(repo, path)
	if err != nil {
		return empty, err
	}
	return toolchainBinding{
		Path:      filepath.ToSlash(relative),
		SHA256:    hex.EncodeToString(digest[:]),
		LockID:    lock.LockID,
		LaneKind:  lane.LaneKind,
		LaneRowID: lane.RowID,
	}, nil
}

func verifyTraceLaneEnvironment(rows []toolchainEnvironmentRow) error {
	values := make(map[string]string, len(rows))
	for index, row := range rows {
		if row.Ordinal != index || row.Name == "" || row.Value == "" {
			return errors.New("LINUX_TRACE_KERNEL_NATIVE environment row is empty or out of order")
		}
		if _, duplicate := values[row.Name]; duplicate {
			return fmt.Errorf("LINUX_TRACE_KERNEL_NATIVE environment duplicates %s", row.Name)
		}
		values[row.Name] = row.Value
	}
	for name, expected := range map[string]string{"LANG": "C", "LC_ALL": "C", "TZ": "UTC"} {
		if values[name] != expected {
			return fmt.Errorf(
				"LINUX_TRACE_KERNEL_NATIVE %s=%q, want %q",
				name,
				values[name],
				expected,
			)
		}
	}
	if !filepath.IsAbs(values["HOME"]) || values["SOURCE_DATE_EPOCH"] == "" {
		return errors.New("LINUX_TRACE_KERNEL_NATIVE HOME or SOURCE_DATE_EPOCH is not exact")
	}
	pathParts := strings.Split(values["PATH"], ":")
	if len(pathParts) != 1 || !filepath.IsAbs(pathParts[0]) {
		return errors.New("LINUX_TRACE_KERNEL_NATIVE PATH is not one absolute wrapper directory")
	}
	return nil
}

func equalStringSlices(left, right []string) bool {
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

func writeJSONFile(path string, value any) error {
	encoded, err := json.MarshalIndent(value, "", "  ")
	if err != nil {
		return err
	}
	encoded = append(encoded, '\n')
	directory := filepath.Dir(path)
	if err := os.MkdirAll(directory, 0o755); err != nil {
		return err
	}
	temporary, err := os.CreateTemp(directory, ".trace-manifest-")
	if err != nil {
		return err
	}
	temporaryPath := temporary.Name()
	defer os.Remove(temporaryPath)
	if err := temporary.Chmod(0o644); err != nil {
		temporary.Close()
		return err
	}
	if _, err := temporary.Write(encoded); err != nil {
		temporary.Close()
		return err
	}
	if err := temporary.Sync(); err != nil {
		temporary.Close()
		return err
	}
	if err := temporary.Close(); err != nil {
		return err
	}
	return os.Rename(temporaryPath, path)
}

func runCommand(directory string, environment []string, name string, arguments ...string) error {
	command := exec.Command(name, arguments...)
	command.Dir = directory
	command.Env = append(os.Environ(), environment...)
	output, err := command.CombinedOutput()
	if err != nil {
		return fmt.Errorf(
			"%s %s: %w: %s",
			name,
			strings.Join(arguments, " "),
			err,
			limitOutput(output),
		)
	}
	return nil
}

func deterministicEnvironment() []string {
	return []string{
		"KBUILD_BUILD_HOST=tetra",
		"KBUILD_BUILD_TIMESTAMP=1970-01-01 00:00:00 +0000",
		"KBUILD_BUILD_USER=tetra",
		"KBUILD_BUILD_VERSION=1",
		"LC_ALL=C",
		"SOURCE_DATE_EPOCH=0",
		"TZ=UTC",
	}
}

func digestFile(path string) (string, int64, error) {
	file, err := os.Open(path)
	if err != nil {
		return "", 0, err
	}
	defer file.Close()
	info, err := file.Stat()
	if err != nil {
		return "", 0, err
	}
	if !info.Mode().IsRegular() || info.Size() <= 0 {
		return "", 0, errors.New("not a nonempty regular file")
	}
	hash := sha256.New()
	if _, err := io.Copy(hash, file); err != nil {
		return "", 0, err
	}
	return hex.EncodeToString(hash.Sum(nil)), info.Size(), nil
}

func regularFile(path string) bool {
	info, err := os.Stat(path)
	return err == nil && info.Mode().IsRegular()
}

func containsExactLine(text, line string) bool {
	for _, candidate := range strings.Split(text, "\n") {
		if candidate == line {
			return true
		}
	}
	return false
}

func containsString(values []string, expected string) bool {
	for _, value := range values {
		if value == expected {
			return true
		}
	}
	return false
}

func isHexDigest(value string) bool {
	if len(value) != 64 {
		return false
	}
	_, err := hex.DecodeString(value)
	return err == nil && strings.ToLower(value) == value
}

func limitOutput(raw []byte) string {
	const maximum = 4096
	if len(raw) <= maximum {
		return strings.TrimSpace(string(raw))
	}
	return strings.TrimSpace(string(raw[len(raw)-maximum:]))
}
