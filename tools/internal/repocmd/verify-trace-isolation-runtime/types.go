package command

const (
	runtimeAuthoritySchema        = "tetra.security.trace-isolation-runtime-authority.v1"
	runtimeBootSchema             = "tetra.security.trace-isolation-runtime-boot.v1"
	runtimeTaskID                 = "V1-041V"
	runtimeClaimScope             = "QEMU_TCG_RUNTIME_NON_HARDWARE"
	runtimeCapabilityID           = "CAP-A8-QEMU-11-0-2-TCG-V1"
	runtimeCapabilityProfile      = "a8-qemu-11.0.2-tcg-trace-isolation-v1"
	runtimeDecisionID             = "TD-010F-A8-PRODUCT-CAPSULE-V17"
	runtimeMachineProfileSHA256   = "612796d195d76b25f6921e38edbd3240e98da123dfa77f367e5798e197ddfe69"
	runtimeQEMUSourceSHA256       = "3745f6ea88e2e87fe0dc838b2b1d4e0a770bf48e01a1d5a186842a1fff76ccf5"
	runtimeQEMUSourceRootSHA256   = "0060d97571aff2a77caa602c20f835d90cf0d0e48fb86bbca639bd0f5e0f1767"
	runtimeQEMUPatchSHA256        = "5d93880c7e91c390fa79ca81544702f493214b8950e7cce4af0d263fce5d140e"
	runtimeQEMURegistryRowID      = "2deef43adb22a507185611cb879d47ad9226165308238333720b083edc2eb5b4"
	runtimeQEMURegistrySHA256     = "e995a4809baeb885abf65970ce5b447c6d3c928b9b544c662e9ab61750a0fa75"
	runtimeLinuxSourceSHA256      = "ac26e508abd56e9f8b89872b6e10c49fc823bcc70d8068a5d8504c1a7c4ff045"
	runtimeBundleProjectionSHA256 = "ca94b0b1bca2eafaaf9a1a468779a0f85a36bfcbe4bf3c343f094435bf679c7c"
	runtimeAuthorityManifestPath  = "docs/contracts/release/v1-authority-manifest.v48.json"
	runtimeCapabilitiesPath       = "docs/contracts/release/v1-external-capabilities.v47.json"
	runtimeBackendRegistryPath    = "docs/release/v1_0/bootstrap-vmm-backend-registry.v1.json"
	runtimeQEMUPatchPath          = "tools/native-bootstrap/patches/qemu/0001-bootstrap-deterministic-machine-v1.patch"
	runtimeKernelPath             = "reports/v1_0/security/bzImage-tetra-trace-v1"
	runtimeBaseInitramfsPath      = "reports/v1_0/security/trace-isolation-initramfs.v1.cpio"
	runtimeConfigPath             = "runtime/kernel/linux_x64/configs/linux-6.18.38-tetra-v1.config"
	runtimeToolchainPath          = "docs/release/v1_0/toolchain-lock.v2.json"
	runtimeHarnessPath            = "docs/architecture/linux_trace_isolation_runtime_harness_successor_v1.md"
	runtimeRoleSourcePath         = "tools/scriptstest/release_v10/testdata/trace_isolation_runtime/trace_isolation_role.c"
	runtimeGuestSourcePath        = "tools/scriptstest/release_v10/testdata/trace_isolation_runtime/trace_isolation_guest.go"
	runtimeSerialPrefix           = "TETRA_TRACE_BOOT_V1 "
)

type runtimeError struct {
	Code   string
	Detail string
}

func (err *runtimeError) Error() string { return err.Code + ": " + err.Detail }

func failRuntime(code, detail string) error {
	return &runtimeError{Code: code, Detail: detail}
}

type artifactIdentity struct {
	Path   string `json:"path"`
	Bytes  uint64 `json:"bytes"`
	SHA256 string `json:"sha256"`
}

type runtimeAuthority struct {
	Schema               string             `json:"schema"`
	SchemaVersion        int                `json:"schema_version"`
	TaskID               string             `json:"task_id"`
	ClaimScope           string             `json:"claim_scope"`
	VerifiedAt           string             `json:"verified_at"`
	AuthorityManifest    artifactIdentity   `json:"authority_manifest"`
	ExternalCapabilities artifactIdentity   `json:"external_capabilities"`
	CapabilityReceipt    artifactIdentity   `json:"capability_receipt"`
	CapabilityLeaseID    string             `json:"capability_lease_id"`
	CapabilityAttemptID  string             `json:"capability_attempt_id"`
	CapabilityIssuedAt   string             `json:"capability_issued_at"`
	CapabilityExpiresAt  string             `json:"capability_expires_at"`
	QEMU                 artifactIdentity   `json:"qemu"`
	MachineProfileSHA256 string             `json:"machine_profile_sha256"`
	BuildReceipt         artifactIdentity   `json:"build_receipt"`
	BuildInputDigest     string             `json:"build_input_digest"`
	Kernel               artifactIdentity   `json:"kernel"`
	BaseInitramfs        artifactIdentity   `json:"base_initramfs"`
	Config               artifactIdentity   `json:"config"`
	ToolchainLock        artifactIdentity   `json:"toolchain_lock"`
	RuntimeOverlay       artifactIdentity   `json:"runtime_overlay"`
	CombinedInitramfs    artifactIdentity   `json:"combined_initramfs"`
	RuntimeSources       []artifactIdentity `json:"runtime_sources"`
	BootProducer         artifactIdentity   `json:"boot_producer"`
	Verifier             artifactIdentity   `json:"verifier"`
	VerifierSources      []artifactIdentity `json:"verifier_sources"`
	Controller           artifactIdentity   `json:"controller"`
	Roles                []artifactIdentity `json:"roles"`
	FreshBootCount       int                `json:"fresh_boot_count"`
	RoleCount            int                `json:"role_count"`
	Fixture              bool               `json:"fixture"`
	Nonclaims            []string           `json:"nonclaims"`
}

type runtimeBoot struct {
	Schema                  string        `json:"schema"`
	SchemaVersion           int           `json:"schema_version"`
	TaskID                  string        `json:"task_id"`
	BootOrdinal             int           `json:"boot_ordinal"`
	BootID                  string        `json:"boot_id"`
	CapabilityReceiptSHA256 string        `json:"capability_receipt_sha256"`
	CapabilityAttemptID     string        `json:"capability_attempt_id"`
	QEMUExecutableSHA256    string        `json:"qemu_executable_sha256"`
	MachineProfileSHA256    string        `json:"machine_profile_sha256"`
	BuildReceiptSHA256      string        `json:"build_receipt_sha256"`
	BuildInputDigest        string        `json:"build_input_digest"`
	KernelSHA256            string        `json:"kernel_sha256"`
	ConfigSHA256            string        `json:"config_sha256"`
	BaseInitramfsSHA256     string        `json:"base_initramfs_sha256"`
	RuntimeOverlaySHA256    string        `json:"runtime_overlay_sha256"`
	CombinedInitramfsSHA256 string        `json:"combined_initramfs_sha256"`
	QEMUArgv                []string      `json:"qemu_argv"`
	NetworkAbsent           bool          `json:"network_absent"`
	TCGOnly                 bool          `json:"tcg_only"`
	CampaignBeginNS         string        `json:"campaign_begin_ns"`
	CampaignEndNS           string        `json:"campaign_end_ns"`
	Cases                   []runtimeCase `json:"cases"`
	Roles                   []runtimeRole `json:"roles"`
	Shutdown                string        `json:"shutdown"`
	Fixture                 bool          `json:"fixture"`
}

type runtimeRole struct {
	ImageRole            int                      `json:"image_role"`
	PID                  string                   `json:"pid"`
	LaunchAttemptDigest  string                   `json:"launch_attempt_digest"`
	HelloHex             string                   `json:"hello_hex"`
	ELFPropertyHex       string                   `json:"elf_property_hex"`
	ExecutableClosure    runtimeExecutableClosure `json:"executable_closure"`
	Samples              []runtimeSample          `json:"samples"`
	ChildPlan            runtimeChildPlan         `json:"child_plan"`
	SeccompLineageHex    string                   `json:"seccomp_lineage_hex"`
	ReceiptHex           string                   `json:"receipt_hex"`
	ReceiptVerifiedNS    string                   `json:"receipt_verified_ns"`
	CapabilityReleasedNS string                   `json:"capability_released_ns"`
	SensitiveFDBefore    int                      `json:"sensitive_fd_before"`
	SensitiveFDAfter     int                      `json:"sensitive_fd_after"`
}

type runtimeExecutableClosure struct {
	Schema            string `json:"schema"`
	ImageRole         string `json:"image_role"`
	Path              string `json:"path"`
	Bytes             string `json:"bytes"`
	SHA256            string `json:"sha256"`
	ELFPropertySHA256 string `json:"elf_property_sha256"`
}

type runtimeChildPlan struct {
	Schema              string `json:"schema"`
	ImageRole           string `json:"image_role"`
	ParentReceiptSHA256 string `json:"parent_receipt_sha256"`
	ExecutablePath      string `json:"executable_path"`
	CapabilityRelease   string `json:"capability_release"`
}

type runtimeSample struct {
	BeginNS           string `json:"begin_ns"`
	EndNS             string `json:"end_ns"`
	Status            string `json:"status"`
	StarttimeTicks    string `json:"starttime_ticks"`
	ExecutablePath    string `json:"executable_path"`
	ExecutableSHA256  string `json:"executable_sha256"`
	PIDNamespaceMajor string `json:"pid_namespace_major"`
	PIDNamespaceMinor string `json:"pid_namespace_minor"`
	PIDNamespaceInode string `json:"pid_namespace_inode"`
}

type runtimeCase struct {
	ID              string `json:"id"`
	Class           string `json:"class"`
	ExpectedOutcome string `json:"expected_outcome"`
	ObservedOutcome string `json:"observed_outcome"`
	Errno           string `json:"errno"`
	Result          string `json:"result"`
	TargetAlive     bool   `json:"target_alive"`
	CallerSignal    string `json:"caller_signal"`
	RetryCount      int    `json:"retry_count"`
}

type externalCapabilityReceipt struct {
	Schema               string            `json:"schema"`
	CapabilityID         string            `json:"capability_id"`
	LeaseID              string            `json:"lease_id"`
	AttemptID            string            `json:"attempt_id"`
	Profile              string            `json:"profile"`
	IssuedAt             string            `json:"issued_at"`
	ExpiresAt            string            `json:"expires_at"`
	SingleAttempt        bool              `json:"single_attempt"`
	CredentialNames      []string          `json:"credential_names"`
	AuthorizationClasses []string          `json:"authorization_classes"`
	ReceiptSHA256        string            `json:"receipt_sha256"`
	Fixture              bool              `json:"fixture"`
	Binding              map[string]string `json:"binding"`
}

type traceBuildReceipt struct {
	Schema        string             `json:"schema"`
	SchemaVersion int                `json:"schema_version"`
	TaskID        string             `json:"task_id"`
	ClaimScope    string             `json:"claim_scope"`
	KernelSource  buildSource        `json:"kernel_source"`
	ToolchainLock buildToolchainLock `json:"toolchain_lock"`
	Inputs        []buildArtifact    `json:"inputs"`
	Projections   []buildProjection  `json:"projections"`
	Build         buildSettings      `json:"build"`
	Outputs       []buildArtifact    `json:"outputs"`
	Nonclaims     []string           `json:"nonclaims"`
}

type buildSource struct {
	SourceID      string `json:"source_id"`
	Version       string `json:"version"`
	ArchiveBytes  int64  `json:"archive_bytes"`
	ArchiveSHA256 string `json:"archive_sha256"`
}

type buildToolchainLock struct {
	Path      string `json:"path"`
	SHA256    string `json:"sha256"`
	LockID    string `json:"lock_id"`
	LaneKind  string `json:"lane_kind"`
	LaneRowID string `json:"lane_row_id"`
}

type buildArtifact struct {
	Ordinal int    `json:"ordinal"`
	Path    string `json:"path"`
	Bytes   int64  `json:"bytes"`
	SHA256  string `json:"sha256"`
}

type buildProjection struct {
	Ordinal int    `json:"ordinal"`
	Name    string `json:"name"`
	Bytes   int    `json:"bytes"`
	SHA256  string `json:"sha256"`
}

type buildSettings struct {
	NetworkPolicy  string            `json:"network_policy"`
	CleanRootCount int               `json:"clean_root_count"`
	DoubleClean    bool              `json:"double_clean"`
	Jobs           int               `json:"jobs"`
	Argv           []string          `json:"argv"`
	Environment    map[string]string `json:"environment"`
	ModuleCount    int               `json:"module_count"`
	ConfigEqual    bool              `json:"config_equal"`
	KernelEqual    bool              `json:"kernel_equal"`
	InitramfsEqual bool              `json:"initramfs_equal"`
	ManifestEqual  bool              `json:"manifest_equal"`
}
