package entryledger

import (
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"

	"tetra_language/internal/strictjson"
)

const EnvironmentSchema = "tetra.test.environment.v1"

// EnvironmentReference binds a build to its process's private environment snapshot.
type EnvironmentReference struct {
	File   string `json:"file"`
	Digest string `json:"digest"`
}

// EnvironmentSnapshot contains only explicitly allowed, set variables.
type EnvironmentSnapshot struct {
	Schema      string   `json:"schema"`
	Values      []string `json:"values"`
	LedgerPath  string   `json:"recorder_ledger"`
	TestName    string   `json:"recorder_test,omitempty"`
	TestNameSet bool     `json:"recorder_test_set"`
}

// These names are passed by the runner or used as environment names in the tree.
// Recorder controls are stored separately and excluded from the aggregate digest.
var environmentNames = makeNameSet(`
PATH HOME LANG TZ TMPDIR PWD _
GOCACHE GOTMPDIR GOTOOLCHAIN GOEXPERIMENT CGO_ENABLED GOAMD64 GOPROXY
GOTELEMETRY GOENV GOFLAGS GOROOT GOPATH GOWORK GOMOD GOOS GOARCH GOMODCACHE
GOBIN GODEBUG GOMAXPROCS GOTRACEBACK GOGC GOMEMLIMIT GO111MODULE GOSUMDB
GONOSUMDB GONOPROXY GOINSECURE GIT_OPTIONAL_LOCKS
TETRA_ACCEPTANCE_LAUNCHER TETRA_ADMISSION_DESC_READY TETRA_ADMISSION_GATE
TETRA_ADMISSION_INTEGRATION TETRA_ADMISSION_OWNER_CHILD TETRA_ADMISSION_WORKER_READY
TETRA_ATOMIC_STRESS_ITERS TETRA_BIDI_CASE_END TETRA_BIDI_CASE_START
TETRA_BILLION_COUNT_TIMEOUT TETRA_BIND_STAGE0_HELPER TETRA_BOOTSTRAP_RESOURCE_HELPER
TETRA_BUDGET_OWNER_CHILD TETRA_BUDGET_READY TETRA_CAPTURE_ACTIVATION_CONTROLLER_PID
TETRA_CONTROL_SEAL_BOOTSTRAP_ENDPOINT_TEST TETRA_CONTROL_SEAL_BOOTSTRAP_ROLE
TETRA_CONTROL_SEAL_BOOTSTRAP_SUBSET TETRA_CONTROL_SEAL_C8_EXEC_CHILD
TETRA_CONTROL_SEAL_C8_EXEC_SHA256 TETRA_CONTROL_SEAL_CAPTURE_READY_SEND_RIGHT
TETRA_CONTROL_SEAL_CAPTURE_READY_TEST TETRA_DERIVE_RUST_HELPER
TETRA_ELF_PUBLICATION_HELPER TETRA_ELF_PUBLICATION_READY
TETRA_EMIT_AUTHORITY_BLOCK_MANIFEST_V1 TETRA_EVIDENCE_RESTRICTED_TRACE
TETRA_EVIDENCE_TRACE_HELPER TETRA_EVIDENCE_TRACE_ROOT TETRA_FULL_INTEGRATION_DIR
TETRA_GLIBC_EXPECTED_ARCHIVE TETRA_GLIBC_UNPREFIXED_ARCHIVE
TETRA_ISLAND_NATIVE_RSS_V10 TETRA_LEDGER_BUILD_CHILD TETRA_LEDGER_INPUT
TETRA_LEDGER_OUTPUT TETRA_LEDGER_TEST_CHILD TETRA_LIGHT_SOAK_FIXTURE_V19
TETRA_LIGHT_SOAK_LOW_LIMIT_V19 TETRA_MEMORY_SOAK_CALIBRATE TETRA_MEMORY_SOAK_TIER
TETRA_MEMRT_REMOTE_CHURN_ROUNDS TETRA_METADATA_HELPER TETRA_MUTATION_REAL_SAMPLE
TETRA_MUTATION_REPO TETRA_MUTATION_TEST_DIR TETRA_MUTATION_WATCH_SAMPLE
TETRA_NATIVE_RSS_PROBE_V1 TETRA_NOTICE_CRASH_DIR TETRA_ORACLE_ENV_CONTROL
TETRA_ORCA_ROOT TETRA_OUTBOX_CRASH_DIR TETRA_PARALLEL_ENTRY_CHILD
TETRA_PARALLEL_ENTRY_INPUT TETRA_PARALLEL_ENTRY_OUTPUT TETRA_PARITY_SOURCE
TETRA_PLATFORM_RUNTIME_TIMEOUT_HELPER TETRA_PLATFORM_RUNTIME_TIMEOUT_HELPER_MODE
TETRA_PROOF_SAMPLE TETRA_REAL_HYPRLAND_E2E TETRA_REAL_ORCA_E2E
TETRA_REAL_WAYLAND_E2E TETRA_REAL_WEBGPU_DISABLE_VULKAN TETRA_REAL_WEBGPU_E2E
TETRA_REAL_WEBGPU_HEADED TETRA_REAL_WEBGPU_OZONE TETRA_REAL_WEBGPU_PRESENTATION_E2E
TETRA_REMOTE_LIFECYCLE_REQUEST_FIFO TETRA_REMOTE_LIFECYCLE_RESPONSE_FIFO
TETRA_RTM_DISPOSABLE_PROBE_DIR TETRA_RUN_BILLION_COUNT TETRA_RUN_CONFINEMENT_ACCEPTANCE
TETRA_RUST_ARCHIVE TETRA_RUST_MANIFEST_OUT TETRA_RUST_REPLAY_ROOT TETRA_SECCOMP_HELPER
TETRA_SHARE_CHILD_ROOT TETRA_STANDALONE_STATIC_V2_KEEP_SHADOW
TETRA_STANDALONE_STATIC_V2_SEED_CACHE TETRA_SURFACE2_EXHAUSTIVE_UNICODE
TETRA_SURFACE2_SOURCES TETRA_SURFACE_GUARD_PROBE TETRA_TEST_ALL_ASSERT_EVIDENCE_HELPER
TETRA_TEST_BUILD_MEMO_VERIFY TETRA_TEST_DEBIAN_ROOTS_DIR TETRA_TEST_LINUX_ARCHIVE
TETRA_TEST_LINUX_SIGNATURE TETRA_TEST_LIVE_BOOTSTRAP_ARCHIVE TETRA_TEST_QEMU_ARCHIVE
TETRA_TEST_QEMU_SIGNATURE TETRA_TEST_SOURCEWARE_GIT TETRA_TEST_UNKNOWN_SOAK_TIER_V19
TETRA_TEST_UPSTREAM_ARCHIVE TETRA_TEST_UPSTREAM_SIGNATURE TETRA_TEST_ENTRY_LEDGER
TETRA_TEST_ENTRY_TEST TETRA_THROWING_RESULT_RSS_PROBE_V1
TETRA_TRUST_CACHE TETRA_TRUST_GO TETRA_TRUST_HEAVY TETRA_TRUST_INTEGRATION
TETRA_TRUST_ROOT TETRA_TRUST_SLOT TETRA_TRUST_TMP TETRA_UCD13_NORMALIZATION_TEST
TETRA_UPDATE_SURFACE_TEXT_RUNTIME_V1 TETRA_VENDOR_CLOSURE_HELPER TETRA_VERIFY_ADMISSION
TETRA_VERIFY_CACHE_ROOT TETRA_VERIFY_IMAGE_ROOT
TETRA_VERIFY_LOCK_TEST_HELPER TETRA_VERIFY_ROOT TETRA_VERIFY_SERIAL_CLEANUP
TETRA_VERIFY_SLOT_TEST_DIR TETRA_WINDOWS_PROBE_HELPER TETRA_WORKSPACE_MODULES_SUBPROCESS
`)

func makeNameSet(list string) map[string]bool {
	names := make(map[string]bool)
	for _, name := range strings.Fields(list) {
		names[name] = true
	}
	return names
}

// EnvironmentAllowed does not treat arbitrary TETRA_ names as safe.
func EnvironmentAllowed(name string) bool {
	if name == "" || strings.ContainsAny(name, "=\x00") {
		return false
	}
	upper := strings.ToUpper(name)
	for _, secret := range []string{"TOKEN", "SECRET", "PASSWORD", "CREDENTIAL", "API_KEY"} {
		if strings.Contains(upper, secret) {
			return false
		}
	}
	if strings.HasPrefix(name, "LC_") {
		for _, char := range name[3:] {
			if (char < 'A' || char > 'Z') && (char < '0' || char > '9') && char != '_' {
				return false
			}
		}
		return len(name) > 3
	}
	return environmentNames[name]
}

// RecorderControl names the non-secret variables that direct the recorder itself.
func RecorderControl(name string) bool {
	return name == "TETRA_TEST_ENTRY_LEDGER" || name == "TETRA_TEST_ENTRY_TEST"
}

type processEnvironmentState struct {
	snapshot  EnvironmentSnapshot
	digest    string
	outside   []string
	available bool
}

func captureProcessEnvironment(environ []string) processEnvironmentState {
	state := processEnvironmentState{snapshot: EnvironmentSnapshot{Schema: EnvironmentSchema},
		available: true}
	var all []string
	for _, item := range environ {
		name, value, found := strings.Cut(item, "=")
		if !found {
			continue
		}
		if RecorderControl(name) {
			if name == "TETRA_TEST_ENTRY_LEDGER" {
				state.snapshot.LedgerPath = value
			} else {
				state.snapshot.TestName, state.snapshot.TestNameSet = value, true
			}
			continue
		}
		all = append(all, item)
		if EnvironmentAllowed(name) {
			state.snapshot.Values = append(state.snapshot.Values, item)
		} else {
			state.outside = append(state.outside, name)
		}
	}
	sort.Strings(all)
	sort.Strings(state.snapshot.Values)
	sort.Strings(state.outside)
	raw, _ := json.Marshal(all)
	state.digest = Digest(raw)
	return state
}

// Capture before a test can change the environment. Enabling later cannot prove it.
var initialProcessEnvironment = func() processEnvironmentState {
	if !Enabled() {
		return processEnvironmentState{}
	}
	return captureProcessEnvironment(os.Environ())
}()

var processEnvironmentFiles = struct {
	sync.Mutex
	files map[string]snapshotResult
}{files: make(map[string]snapshotResult)}

type snapshotResult struct {
	reference *EnvironmentReference
	err       error
}

func (build *Build) attachEnvironmentSnapshot() {
	current := captureProcessEnvironment(os.Environ())
	if !build.matchesStartEnvironment(current) || build.entry.EnvDigest != current.digest {
		build.entry.Reason += "; test changed the environment"
	}
	seen := make(map[string]bool)
	for _, names := range [][]string{initialProcessEnvironment.outside, current.outside} {
		for _, name := range names {
			if !seen[name] {
				build.entry.Reason += "; environment variable outside the allowlist: " + name
				seen[name] = true
			}
		}
	}
	if !initialProcessEnvironment.available {
		build.entry.Reason += "; environment snapshot unavailable: recorder enabled after startup"
		return
	}
	if current.snapshot.LedgerPath != initialProcessEnvironment.snapshot.LedgerPath ||
		current.snapshot.TestName != initialProcessEnvironment.snapshot.TestName ||
		current.snapshot.TestNameSet != initialProcessEnvironment.snapshot.TestNameSet {
		build.entry.Reason += "; recorder controls changed during test"
	}
	if current.digest != initialProcessEnvironment.digest {
		build.entry.Reason += "; test changed the environment"
	}
	ref, err := writeProcessEnvironment(build.path)
	if err != nil {
		build.entry.Reason += "; environment snapshot unavailable"
		return
	}
	build.entry.Build.Environment = ref
}

func (build *Build) matchesStartEnvironment(current processEnvironmentState) bool {
	return current.digest == build.startEnvDigest &&
		current.snapshot.LedgerPath == build.startLedger &&
		current.snapshot.TestName == build.startTest &&
		current.snapshot.TestNameSet == build.startTestSet
}

func writeProcessEnvironment(ledger string) (*EnvironmentReference, error) {
	processEnvironmentFiles.Lock()
	defer processEnvironmentFiles.Unlock()
	if result, ok := processEnvironmentFiles.files[ledger]; ok {
		return result.reference, result.err
	}
	result := snapshotResult{}
	defer func() { processEnvironmentFiles.files[ledger] = result }()
	raw, err := json.Marshal(initialProcessEnvironment.snapshot)
	if err != nil {
		result.err = err
		return nil, err
	}
	f, err := os.CreateTemp(filepath.Dir(ledger), "."+filepath.Base(ledger)+".environment-")
	if err != nil {
		result.err = err
		return nil, err
	}
	n, writeErr := f.Write(raw)
	closeErr := f.Close()
	if writeErr != nil || n != len(raw) || closeErr != nil {
		result.err = fmt.Errorf("write environment snapshot failed")
		return nil, result.err
	}
	result.reference = &EnvironmentReference{File: filepath.Base(f.Name()), Digest: Digest(raw)}
	return result.reference, nil
}

// ReadEnvironmentSnapshot checks the reference, permissions and digest before decoding.
func ReadEnvironmentSnapshot(
	ledger string, ref *EnvironmentReference,
) (EnvironmentSnapshot, error) {
	var snapshot EnvironmentSnapshot
	if ref == nil || filepath.Base(ref.File) != ref.File ||
		!strings.HasPrefix(ref.File, "."+filepath.Base(ledger)+".environment-") {
		return snapshot, fmt.Errorf("environment snapshot reference unavailable")
	}
	path := filepath.Join(filepath.Dir(ledger), ref.File)
	before, err := os.Lstat(path)
	if err != nil || !before.Mode().IsRegular() || before.Mode().Perm() != 0o600 {
		return snapshot, fmt.Errorf("environment snapshot is unavailable or not private")
	}
	f, err := os.Open(path)
	if err != nil {
		return snapshot, fmt.Errorf("environment snapshot unavailable")
	}
	defer f.Close()
	opened, err := f.Stat()
	if err != nil || !os.SameFile(before, opened) {
		return snapshot, fmt.Errorf("environment snapshot changed while opening")
	}
	raw, err := io.ReadAll(io.LimitReader(f, 16*1024*1024+1))
	if err != nil || len(raw) > 16*1024*1024 || Digest(raw) != ref.Digest {
		return snapshot, fmt.Errorf("environment snapshot digest differs")
	}
	if err := strictjson.DecodeExtensible(raw, &snapshot, strictjson.UnlimitedLimits()); err != nil ||
		snapshot.Schema != EnvironmentSchema {
		return EnvironmentSnapshot{}, fmt.Errorf("invalid environment snapshot")
	}
	return snapshot, nil
}
