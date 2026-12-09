package command

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"
)

type authorityOptions struct {
	Repository        string
	QEMU              string
	QEMUOpened        string
	CapabilityReceipt string
	BuildReceipt      string
	Overlay           string
	CombinedInitramfs string
	Verifier          string
	Output            string
	Now               time.Time
	AllowFixtures     bool
}

func prepareAuthority(options authorityOptions) error {
	repository, err := findRuntimeRepository(options.Repository)
	if err != nil {
		return err
	}
	authority, err := buildRuntimeAuthority(repository, options)
	if err != nil {
		return err
	}
	return writeCanonicalRuntimeJSON(options.Output, authority)
}

func buildRuntimeAuthority(repository string, options authorityOptions) (runtimeAuthority, error) {
	manifest, err := artifactForPath(
		runtimeAuthorityManifestPath,
		filepath.Join(repository, runtimeAuthorityManifestPath),
		1<<20,
	)
	if err != nil {
		return runtimeAuthority{}, err
	}
	capabilities, err := artifactForPath(
		runtimeCapabilitiesPath,
		filepath.Join(repository, runtimeCapabilitiesPath),
		4<<20,
	)
	if err != nil {
		return runtimeAuthority{}, err
	}
	if err := validateActiveRuntimeAuthority(repository); err != nil {
		return runtimeAuthority{}, err
	}

	if !filepath.IsAbs(options.QEMU) || len(options.QEMU) > 256 {
		return runtimeAuthority{}, failRuntime("QEMU_ABSOLUTE_PATH_REQUIRED", options.QEMU)
	}
	openedQEMU := options.QEMU
	if options.QEMUOpened != "" {
		openedQEMU = options.QEMUOpened
	}
	var qemu artifactIdentity
	if options.QEMUOpened != "" {
		qemu, err = digestOpenedRuntimeDescriptor(openedQEMU)
	} else {
		qemu, err = digestOpenedExecutable(openedQEMU)
	}
	if err != nil {
		return runtimeAuthority{}, err
	}
	qemu.Path = options.QEMU
	capabilityRaw, err := readRuntimeRegular(options.CapabilityReceipt, 1<<20)
	if err != nil {
		return runtimeAuthority{}, err
	}
	capabilityArtifact := artifactIdentity{
		Path:   "capability-receipt.json",
		Bytes:  uint64(len(capabilityRaw)),
		SHA256: digestRuntimeBytes(capabilityRaw),
	}
	capability, err := validateRuntimeCapability(
		capabilityRaw,
		qemu.SHA256,
		options.Now,
		options.AllowFixtures,
	)
	if err != nil {
		return runtimeAuthority{}, err
	}

	buildRaw, err := readRuntimeRegular(options.BuildReceipt, 8<<20)
	if err != nil {
		return runtimeAuthority{}, err
	}
	var build traceBuildReceipt
	if err := decodeStrictJSON(buildRaw, &build); err != nil {
		return runtimeAuthority{}, err
	}
	buildArtifact := artifactIdentity{
		Path:   "trace-isolation-build.json",
		Bytes:  uint64(len(buildRaw)),
		SHA256: digestRuntimeBytes(buildRaw),
	}
	buildInputDigest, outputs, toolchain, err := validateTraceBuildReceipt(repository, build)
	if err != nil {
		return runtimeAuthority{}, err
	}

	overlayRaw, err := readRuntimeRegular(options.Overlay, 64<<20)
	if err != nil {
		return runtimeAuthority{}, err
	}
	combinedRaw, err := readRuntimeRegular(options.CombinedInitramfs, 256<<20)
	if err != nil {
		return runtimeAuthority{}, err
	}
	baseRaw, err := readRuntimeRegular(filepath.Join(repository, runtimeBaseInitramfsPath), 192<<20)
	if err != nil {
		return runtimeAuthority{}, err
	}
	if len(combinedRaw) != len(baseRaw)+len(overlayRaw) ||
		!bytes.Equal(combinedRaw[:len(baseRaw)], baseRaw) ||
		!bytes.Equal(combinedRaw[len(baseRaw):], overlayRaw) {
		return runtimeAuthority{}, failRuntime(
			"RUNTIME_INITRAMFS_PREFIX_MISMATCH",
			options.CombinedInitramfs,
		)
	}
	entries, err := parseRuntimeOverlay(overlayRaw)
	if err != nil {
		return runtimeAuthority{}, err
	}
	if err := validateRuntimeControllerELF(entries["runtime/init"].Data); err != nil {
		return runtimeAuthority{}, err
	}
	controller := runtimeEntryArtifact("runtime/init", entries["runtime/init"].Data)
	roles := make([]artifactIdentity, 0, 6)
	for role := 1; role <= 6; role++ {
		name := fmt.Sprintf("runtime/role-%d", role)
		roles = append(roles, runtimeEntryArtifact(name, entries[name].Data))
	}
	runtimeSources := make([]artifactIdentity, 0, 2)
	for _, relative := range []string{runtimeGuestSourcePath, runtimeRoleSourcePath} {
		artifact, artifactErr := artifactForPath(
			relative,
			filepath.Join(repository, relative),
			4<<20,
		)
		if artifactErr != nil {
			return runtimeAuthority{}, artifactErr
		}
		runtimeSources = append(runtimeSources, artifact)
	}
	bootProducer, err := artifactForPath(
		"scripts/release/boot-trace-isolation-kernel.sh",
		filepath.Join(repository, "scripts/release/boot-trace-isolation-kernel.sh"),
		4<<20,
	)
	if err != nil {
		return runtimeAuthority{}, err
	}
	verifier, err := artifactForPath("verify-trace-isolation-runtime", options.Verifier, 64<<20)
	if err != nil {
		return runtimeAuthority{}, err
	}
	verifierSources := make([]artifactIdentity, 0, 7)
	for _, name := range []string{
		"authority.go", "cpio.go", "io.go", "main.go", "receipt.go", "types.go", "verify.go",
	} {
		relative := filepath.ToSlash(
			filepath.Join("tools/internal/repocmd/verify-trace-isolation-runtime", name),
		)
		artifact, artifactErr := artifactForPath(
			relative,
			filepath.Join(repository, filepath.FromSlash(relative)),
			4<<20,
		)
		if artifactErr != nil {
			return runtimeAuthority{}, artifactErr
		}
		verifierSources = append(verifierSources, artifact)
	}

	return runtimeAuthority{
		Schema:               runtimeAuthoritySchema,
		SchemaVersion:        1,
		TaskID:               runtimeTaskID,
		ClaimScope:           runtimeClaimScope,
		VerifiedAt:           options.Now.UTC().Format(time.RFC3339Nano),
		AuthorityManifest:    manifest,
		ExternalCapabilities: capabilities,
		CapabilityReceipt:    capabilityArtifact,
		CapabilityLeaseID:    capability.LeaseID,
		CapabilityAttemptID:  capability.AttemptID,
		CapabilityIssuedAt:   capability.IssuedAt,
		CapabilityExpiresAt:  capability.ExpiresAt,
		QEMU:                 qemu,
		MachineProfileSHA256: runtimeMachineProfileSHA256,
		BuildReceipt:         buildArtifact,
		BuildInputDigest:     buildInputDigest,
		Kernel:               outputs[runtimeKernelPath],
		BaseInitramfs:        outputs[runtimeBaseInitramfsPath],
		Config:               outputs[runtimeConfigPath],
		ToolchainLock:        toolchain,
		RuntimeOverlay:       runtimeFileArtifact("runtime-overlay.cpio", overlayRaw),
		CombinedInitramfs:    runtimeFileArtifact("runtime-initramfs.cpio", combinedRaw),
		RuntimeSources:       runtimeSources,
		BootProducer:         bootProducer,
		Verifier:             verifier,
		VerifierSources:      verifierSources,
		Controller:           controller,
		Roles:                roles,
		FreshBootCount:       2,
		RoleCount:            6,
		Fixture:              options.AllowFixtures,
		Nonclaims: []string{
			"NO_PRODUCT_HARDWARE_QUALIFICATION_CLAIM",
			"NO_HYPERVISOR_OR_FIRMWARE_COMPROMISE_CLAIM",
		},
	}, nil
}

func validateActiveRuntimeAuthority(repository string) error {
	profileDocument, err := readRuntimeRegular(filepath.Join(repository, runtimeHarnessPath), 1<<20)
	if err != nil {
		return err
	}
	profileBegin := []byte("<!-- BEGIN QEMU_TRACE_RUNTIME_PROFILE_V1 -->\n```text\n")
	profileEnd := []byte("```\n<!-- END QEMU_TRACE_RUNTIME_PROFILE_V1 -->")
	begin := bytes.Index(profileDocument, profileBegin)
	end := bytes.Index(profileDocument, profileEnd)
	if begin < 0 || end < 0 || begin+len(profileBegin) > end ||
		bytes.Count(
			profileDocument,
			profileBegin,
		) != 1 || bytes.Count(profileDocument, profileEnd) != 1 {
		return failRuntime("MACHINE_PROFILE_PREIMAGE_INVALID", runtimeHarnessPath)
	}
	profile := profileDocument[begin+len(profileBegin) : end]
	if len(profile) != 347 || len(profile) == 0 || profile[len(profile)-1] != '\n' ||
		bytes.Contains(profile, []byte{'\r'}) ||
		digestRuntimeBytes(profile) != runtimeMachineProfileSHA256 {
		return failRuntime("MACHINE_PROFILE_PREIMAGE_INVALID", runtimeHarnessPath)
	}
	manifestRaw, err := readRuntimeRegular(
		filepath.Join(repository, runtimeAuthorityManifestPath),
		1<<20,
	)
	if err != nil {
		return err
	}
	var manifest struct {
		Schema          string `json:"schema"`
		ManifestVersion int    `json:"manifest_version"`
		Generation      string `json:"generation"`
		Active          bool   `json:"active"`
		ContentRows     []struct {
			Path   string `json:"path"`
			SHA256 string `json:"sha256"`
		} `json:"content_rows"`
		ContentRowCount int `json:"content_row_count"`
	}
	if err := decodeExtensibleJSON(manifestRaw, &manifest); err != nil {
		return err
	}
	if manifest.Schema != "tetra.v1.authority-manifest.v48" || manifest.ManifestVersion != 48 ||
		manifest.Generation != "product-orchestration-v48" || !manifest.Active ||
		manifest.ContentRowCount != len(manifest.ContentRows) {
		return failRuntime("AUTHORITY_MANIFEST_MISMATCH", runtimeAuthorityManifestPath)
	}
	capabilityRaw, err := readRuntimeRegular(
		filepath.Join(repository, runtimeCapabilitiesPath),
		4<<20,
	)
	if err != nil {
		return err
	}
	capabilityManifestMatches := 0
	capabilityDigest := digestRuntimeBytes(capabilityRaw)
	for _, row := range manifest.ContentRows {
		if row.Path == runtimeCapabilitiesPath {
			capabilityManifestMatches++
			if row.SHA256 != capabilityDigest {
				return failRuntime("AUTHORITY_MANIFEST_MISMATCH", runtimeCapabilitiesPath)
			}
		}
	}
	if capabilityManifestMatches != 1 {
		return failRuntime("AUTHORITY_MANIFEST_MISMATCH", runtimeCapabilitiesPath)
	}
	var capabilityRegistry struct {
		Schema          string `json:"schema"`
		CapabilityCount int    `json:"capability_count"`
		Capabilities    []struct {
			CapabilityID         string `json:"capability_id"`
			ProfileInput         string `json:"profile_input"`
			ReceiptProfile       string `json:"receipt_profile"`
			MachineProfileSHA256 string `json:"machine_profile_sha256"`
		} `json:"capabilities"`
	}
	if err := decodeExtensibleJSON(capabilityRaw, &capabilityRegistry); err != nil {
		return err
	}
	if capabilityRegistry.Schema != "tetra.v1.external-capabilities.v47" ||
		capabilityRegistry.CapabilityCount != len(capabilityRegistry.Capabilities) {
		return failRuntime("EXTERNAL_CAPABILITY_AUTHORITY_MISMATCH", runtimeCapabilitiesPath)
	}
	matches := 0
	for _, row := range capabilityRegistry.Capabilities {
		if row.CapabilityID == runtimeCapabilityID {
			matches++
			if row.ReceiptProfile != runtimeCapabilityProfile ||
				row.MachineProfileSHA256 != runtimeMachineProfileSHA256 ||
				row.ProfileInput != "docs/architecture/linux_trace_isolation_runtime_harness_successor_v1.md" {
				return failRuntime("CAPABILITY_PROFILE_MISMATCH", row.CapabilityID)
			}
		}
	}
	if matches != 1 {
		return failRuntime("CAPABILITY_AUTHORITY_AMBIGUOUS", runtimeCapabilityID)
	}
	registryArtifact, err := artifactForPath(
		runtimeBackendRegistryPath,
		filepath.Join(repository, runtimeBackendRegistryPath),
		1<<20,
	)
	if err != nil {
		return err
	}
	if registryArtifact.SHA256 != runtimeQEMURegistrySHA256 {
		return failRuntime("QEMU_BACKEND_AUTHORITY_MISMATCH", "registry digest")
	}
	registryRaw, err := readRuntimeRegular(
		filepath.Join(repository, runtimeBackendRegistryPath),
		1<<20,
	)
	if err != nil {
		return err
	}
	var registry struct {
		Schema     string `json:"schema"`
		DecisionID string `json:"decision_id"`
		RowCount   int    `json:"row_count"`
		Rows       []struct {
			Ordinal              int    `json:"ordinal"`
			RowID                string `json:"row_id"`
			BackendID            string `json:"backend_id"`
			Version              string `json:"version"`
			ExecutionCore        string `json:"execution_core"`
			HardwareAcceleration bool   `json:"hardware_acceleration"`
			SourceRootSHA256     string `json:"source_root_sha256"`
			SourceArchive        struct {
				SourceID string `json:"source_id"`
				Bytes    uint64 `json:"bytes"`
				SHA256   string `json:"sha256"`
			} `json:"source_archive"`
			Patch struct {
				Path   string `json:"path"`
				SHA256 string `json:"sha256"`
			} `json:"patch"`
		} `json:"rows"`
	}
	if err := decodeExtensibleJSON(registryRaw, &registry); err != nil {
		return err
	}
	if registry.Schema != "tetra.release.vmm-backend-registry.v1" ||
		registry.DecisionID != runtimeDecisionID ||
		registry.RowCount != len(registry.Rows) {
		return failRuntime("QEMU_BACKEND_AUTHORITY_MISMATCH", "registry identity")
	}
	rowMatches := 0
	for _, row := range registry.Rows {
		if row.RowID != runtimeQEMURegistryRowID {
			continue
		}
		rowMatches++
		if row.Ordinal != 0 || row.BackendID != "qemu-tcg-11.0.2" || row.Version != "11.0.2" ||
			row.ExecutionCore != "TCG" || row.HardwareAcceleration || row.SourceRootSHA256 != runtimeQEMUSourceRootSHA256 ||
			row.SourceArchive.SourceID != "SL-QEMU-11_0_2" || row.SourceArchive.Bytes != 141403712 ||
			row.SourceArchive.SHA256 != runtimeQEMUSourceSHA256 || row.Patch.Path != runtimeQEMUPatchPath ||
			row.Patch.SHA256 != runtimeQEMUPatchSHA256 {
			return failRuntime("QEMU_BACKEND_AUTHORITY_MISMATCH", "registry row")
		}
	}
	if rowMatches != 1 {
		return failRuntime("QEMU_BACKEND_AUTHORITY_MISMATCH", "registry row cardinality")
	}
	patchArtifact, err := artifactForPath(
		runtimeQEMUPatchPath,
		filepath.Join(repository, runtimeQEMUPatchPath),
		8<<20,
	)
	if err != nil {
		return err
	}
	if patchArtifact.SHA256 != runtimeQEMUPatchSHA256 {
		return failRuntime("QEMU_BACKEND_AUTHORITY_MISMATCH", "patch digest")
	}
	return nil
}

func validateRuntimeCapability(
	raw []byte,
	qemuSHA string,
	now time.Time,
	allowFixtures bool,
) (externalCapabilityReceipt, error) {
	var receipt externalCapabilityReceipt
	if err := decodeStrictJSON(raw, &receipt); err != nil {
		return receipt, err
	}
	if receipt.Schema != "tetra.external-capability-receipt.v1" ||
		receipt.CapabilityID != runtimeCapabilityID || receipt.Profile != runtimeCapabilityProfile ||
		!receipt.SingleAttempt || receipt.Fixture != allowFixtures || receipt.LeaseID == "" ||
		receipt.AttemptID == "" || len(receipt.LeaseID) > 128 || len(receipt.AttemptID) > 128 {
		return receipt, failRuntime("CAPABILITY_PROFILE_MISMATCH", receipt.CapabilityID)
	}
	if !equalStringSet(receipt.CredentialNames, []string{
		"TETRA_QEMU_CAPABILITY_RECEIPT", "TETRA_QEMU_X86_64",
	}) || !equalStringSet(receipt.AuthorizationClasses, []string{"external-compute-lease"}) {
		return receipt, failRuntime(
			"CAPABILITY_PROFILE_MISMATCH",
			"credential or authorization class",
		)
	}
	issued, err := time.Parse(time.RFC3339, receipt.IssuedAt)
	if err != nil {
		return receipt, failRuntime("CAPABILITY_TIME_INVALID", "issued_at")
	}
	expires, err := time.Parse(time.RFC3339, receipt.ExpiresAt)
	if err != nil || !issued.Before(expires) || now.Before(issued) || !now.Before(expires) {
		return receipt, failRuntime("CAPABILITY_EXPIRED", receipt.ExpiresAt)
	}
	expectedBindings := map[string]string{
		"authority_decision_id":   runtimeDecisionID,
		"source_lock_id":          "SL-QEMU-11_0_2",
		"qemu_version":            "11.0.2",
		"qemu_source_bytes_u64":   "141403712",
		"qemu_source_sha256":      runtimeQEMUSourceSHA256,
		"backend_registry_row_id": runtimeQEMURegistryRowID,
		"backend_registry_sha256": runtimeQEMURegistrySHA256,
		"qemu_patch_sha256":       runtimeQEMUPatchSHA256,
		"qemu_source_root_sha256": runtimeQEMUSourceRootSHA256,
		"qemu_executable_sha256":  qemuSHA,
		"machine_profile_sha256":  runtimeMachineProfileSHA256,
		"tcg_only":                "true",
		"network_absent":          "true",
		"lease_id":                receipt.LeaseID,
		"attempt_id":              receipt.AttemptID,
	}
	if len(receipt.Binding) != len(expectedBindings) {
		return receipt, failRuntime("QEMU_BACKEND_AUTHORITY_MISMATCH", "binding cardinality")
	}
	for name, expected := range expectedBindings {
		if receipt.Binding[name] != expected {
			return receipt, failRuntime("QEMU_BACKEND_AUTHORITY_MISMATCH", name)
		}
	}
	declared := receipt.ReceiptSHA256
	if _, err := decodeHexExact(declared, 32, "receipt_sha256"); err != nil {
		return receipt, err
	}
	receipt.ReceiptSHA256 = ""
	payload, err := json.Marshal(receipt)
	if err != nil {
		return receipt, err
	}
	h := sha256.New()
	h.Write([]byte("tetra.external-capability-receipt.v1\x00"))
	h.Write(payload)
	if hex.EncodeToString(h.Sum(nil)) != declared {
		return receipt, failRuntime("CAPABILITY_RECEIPT_SELF_HASH_MISMATCH", declared)
	}
	receipt.ReceiptSHA256 = declared
	return receipt, nil
}

func validateTraceBuildReceipt(
	repository string,
	receipt traceBuildReceipt,
) (string, map[string]artifactIdentity, artifactIdentity, error) {
	if receipt.Schema != "tetra.security.trace-isolation-build.v1" || receipt.SchemaVersion != 1 ||
		receipt.TaskID != "V1-041T" || receipt.ClaimScope != "STATIC_BUILD_CONSISTENCY_ONLY" ||
		receipt.KernelSource.SourceID != "SL-LINUX-6_18_38" || receipt.KernelSource.Version != "6.18.38" ||
		receipt.KernelSource.ArchiveBytes <= 0 || receipt.KernelSource.ArchiveSHA256 != runtimeLinuxSourceSHA256 {
		return "", nil, artifactIdentity{}, failRuntime(
			"BUILD_RECEIPT_IDENTITY_MISMATCH",
			receipt.Schema,
		)
	}
	if receipt.Build.NetworkPolicy != "DENY" || receipt.Build.CleanRootCount != 2 || !receipt.Build.DoubleClean ||
		receipt.Build.ModuleCount != 0 || !receipt.Build.ConfigEqual || !receipt.Build.KernelEqual ||
		!receipt.Build.InitramfsEqual || !receipt.Build.ManifestEqual ||
		receipt.Build.Jobs != 16 {
		return "", nil, artifactIdentity{}, failRuntime("BUILD_RECEIPT_POLICY_MISMATCH", "build")
	}
	expectedBuildEnvironment := map[string]string{
		"KBUILD_BUILD_HOST": "tetra", "KBUILD_BUILD_TIMESTAMP": "1970-01-01 00:00:00 +0000",
		"KBUILD_BUILD_USER": "tetra", "KBUILD_BUILD_VERSION": "1", "LC_ALL": "C",
		"SOURCE_DATE_EPOCH": "0", "TZ": "UTC",
	}
	if len(receipt.Build.Argv) != 9 || receipt.Build.Argv[0] != "bash" ||
		receipt.Build.Argv[1] != "scripts/release/build-trace-isolation-kernel.sh" ||
		receipt.Build.Argv[2] != "--network" || receipt.Build.Argv[3] != "deny" ||
		receipt.Build.Argv[4] != "--double-clean" || receipt.Build.Argv[5] != "--source" ||
		receipt.Build.Argv[6] == "" || receipt.Build.Argv[7] != "--out" || receipt.Build.Argv[8] == "" ||
		len(receipt.Build.Environment) != len(expectedBuildEnvironment) {
		return "", nil, artifactIdentity{}, failRuntime(
			"BUILD_RECEIPT_POLICY_MISMATCH",
			"argv or environment",
		)
	}
	for name, value := range expectedBuildEnvironment {
		if receipt.Build.Environment[name] != value {
			return "", nil, artifactIdentity{}, failRuntime(
				"BUILD_RECEIPT_POLICY_MISMATCH",
				"environment "+name,
			)
		}
	}
	if !equalStringSet(receipt.Nonclaims, []string{
		"NO_BOOT_OR_RUNTIME_ISOLATION_CLAIM", "NO_HARDWARE_QUALIFICATION_CLAIM",
	}) {
		return "", nil, artifactIdentity{}, failRuntime(
			"BUILD_RECEIPT_POLICY_MISMATCH",
			"nonclaims",
		)
	}
	if receipt.ToolchainLock.Path != runtimeToolchainPath ||
		receipt.ToolchainLock.LaneKind != "LINUX_TRACE_KERNEL_NATIVE" {
		return "", nil, artifactIdentity{}, failRuntime(
			"TOOLCHAIN_LOCK_MISMATCH",
			receipt.ToolchainLock.Path,
		)
	}
	toolchain, err := artifactForPath(
		runtimeToolchainPath,
		filepath.Join(repository, runtimeToolchainPath),
		8<<20,
	)
	if err != nil {
		return "", nil, artifactIdentity{}, err
	}
	if toolchain.SHA256 != receipt.ToolchainLock.SHA256 {
		return "", nil, artifactIdentity{}, failRuntime("TOOLCHAIN_LOCK_MISMATCH", "digest")
	}
	if _, err := decodeHexExact(receipt.ToolchainLock.LockID, 32, "toolchain lock id"); err != nil {
		return "", nil, artifactIdentity{}, err
	}
	if _, err := decodeHexExact(receipt.ToolchainLock.LaneRowID, 32, "toolchain lane row id"); err != nil {
		return "", nil, artifactIdentity{}, err
	}
	toolchainRaw, err := readRuntimeRegular(filepath.Join(repository, runtimeToolchainPath), 8<<20)
	if err != nil {
		return "", nil, artifactIdentity{}, err
	}
	var lock struct {
		Schema        string `json:"schema"`
		SchemaVersion int    `json:"schema_version"`
		LockID        string `json:"lock_id"`
		LaneCount     int    `json:"lane_count"`
		Lanes         []struct {
			LaneKind string `json:"lane_kind"`
			RowID    string `json:"row_id"`
		} `json:"lanes"`
	}
	if err := decodeExtensibleJSON(toolchainRaw, &lock); err != nil {
		return "", nil, artifactIdentity{}, err
	}
	laneMatches := 0
	for _, lane := range lock.Lanes {
		if lane.LaneKind == "LINUX_TRACE_KERNEL_NATIVE" {
			laneMatches++
			if lane.RowID != receipt.ToolchainLock.LaneRowID {
				return "", nil, artifactIdentity{}, failRuntime(
					"TOOLCHAIN_LOCK_MISMATCH",
					"lane row",
				)
			}
		}
	}
	if lock.Schema != "tetra.release.toolchain-lock.v2" || lock.SchemaVersion != 2 || lock.LockID != receipt.ToolchainLock.LockID ||
		lock.LaneCount != len(lock.Lanes) ||
		laneMatches != 1 {
		return "", nil, artifactIdentity{}, failRuntime("TOOLCHAIN_LOCK_MISMATCH", "lock identity")
	}

	expectedOutputs := []string{
		runtimeConfigPath,
		"reports/v1_0/security/trace-isolation-hook-manifest.v1.json",
		runtimeKernelPath,
		runtimeBaseInitramfsPath,
	}
	if len(receipt.Outputs) != len(expectedOutputs) {
		return "", nil, artifactIdentity{}, failRuntime(
			"BUILD_OUTPUT_SET_MISMATCH",
			fmt.Sprint(len(receipt.Outputs)),
		)
	}
	outputs := make(map[string]artifactIdentity, len(receipt.Outputs))
	for index, row := range receipt.Outputs {
		if row.Ordinal != index || row.Path != expectedOutputs[index] || row.Bytes <= 0 {
			return "", nil, artifactIdentity{}, failRuntime("BUILD_OUTPUT_SET_MISMATCH", row.Path)
		}
		if _, err := decodeHexExact(row.SHA256, 32, "build output"); err != nil {
			return "", nil, artifactIdentity{}, err
		}
		outputs[row.Path] = artifactIdentity{
			Path:   row.Path,
			Bytes:  uint64(row.Bytes),
			SHA256: row.SHA256,
		}
		actual, err := artifactForPath(row.Path, filepath.Join(repository, row.Path), 256<<20)
		if err != nil {
			return "", nil, artifactIdentity{}, err
		}
		if actual != outputs[row.Path] {
			return "", nil, artifactIdentity{}, failRuntime(
				"BUILD_OUTPUT_DIGEST_MISMATCH",
				row.Path,
			)
		}
	}
	if err := validateRuntimePinnedConfig(filepath.Join(repository, runtimeConfigPath)); err != nil {
		return "", nil, artifactIdentity{}, err
	}
	expectedInputs := []string{
		"docs/contracts/release/trace-isolation-build.v1.schema.json",
		"docs/contracts/release/trace-isolation-hook-manifest.v1.schema.json",
		"docs/contracts/release/trace-isolation-receipt.v1.schema.json",
		"runtime/kernel/linux_x64/patches/linux-6.18.38-tetra-trace-isolation.patch",
		"runtime/kernel/linux_x64/configs/linux-6.18.38-tetra-v1.fragment",
		runtimeConfigPath,
		"runtime/kernel/linux_x64/include/tetra_trace_isolation_v1.h",
		"docs/architecture/linux_trace_isolation_v1.md",
		"tools/scriptstest/release_v10/testdata/trace_isolation/abi_layout.c",
		"tools/scriptstest/release_v10/testdata/trace_isolation/mutations.json",
		"tools/scriptstest/release_v10/testdata/trace_isolation/trace_isolation_fixture.h",
		"tools/scriptstest/release_v10/testdata/trace_isolation/trace_isolation_init.c",
		"tools/scriptstest/release_v10/testdata/trace_isolation/trace_role_fixture.S",
		"scripts/release/build-trace-isolation-kernel.sh",
		"tools/internal/repocmd/verify-trace-isolation-build/build.go",
		"tools/internal/repocmd/verify-trace-isolation-build/elf.go",
		"tools/internal/repocmd/verify-trace-isolation-build/main.go",
		"tools/internal/repocmd/verify-trace-isolation-build/receipt.go",
		"tools/internal/repocmd/verify-trace-isolation-build/verify.go",
	}
	if len(receipt.Inputs) != len(expectedInputs) {
		return "", nil, artifactIdentity{}, failRuntime(
			"BUILD_INPUT_SET_MISMATCH",
			fmt.Sprint(len(receipt.Inputs)),
		)
	}
	patchDigest := ""
	for index, row := range receipt.Inputs {
		if row.Ordinal != index || row.Path != expectedInputs[index] || row.Bytes <= 0 {
			return "", nil, artifactIdentity{}, failRuntime("BUILD_INPUT_SET_MISMATCH", row.Path)
		}
		actual, err := artifactForPath(row.Path, filepath.Join(repository, row.Path), 64<<20)
		if err != nil {
			return "", nil, artifactIdentity{}, err
		}
		if actual.Bytes != uint64(row.Bytes) || actual.SHA256 != row.SHA256 {
			return "", nil, artifactIdentity{}, failRuntime("BUILD_INPUT_DIGEST_MISMATCH", row.Path)
		}
		if row.Path == "runtime/kernel/linux_x64/patches/linux-6.18.38-tetra-trace-isolation.patch" {
			patchDigest = row.SHA256
		}
	}
	if patchDigest == "" {
		return "", nil, artifactIdentity{}, failRuntime(
			"BUILD_INPUT_SET_MISMATCH",
			"trace patch absent",
		)
	}
	hookDigest := outputs["reports/v1_0/security/trace-isolation-hook-manifest.v1.json"].SHA256
	bundleDigest := ""
	expectedProjections := []buildProjection{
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
			SHA256:  runtimeBundleProjectionSHA256,
		},
	}
	if len(receipt.Projections) != len(expectedProjections) {
		return "", nil, artifactIdentity{}, failRuntime(
			"BUILD_PROJECTION_SET_MISMATCH",
			fmt.Sprint(len(receipt.Projections)),
		)
	}
	for index, row := range receipt.Projections {
		if row != expectedProjections[index] {
			return "", nil, artifactIdentity{}, failRuntime(
				"BUILD_PROJECTION_SET_MISMATCH",
				row.Name,
			)
		}
		if row.Name == "TRACE_ISOLATION_BUNDLE_V1" {
			bundleDigest = row.SHA256
		}
	}
	if bundleDigest != runtimeBundleProjectionSHA256 {
		return "", nil, artifactIdentity{}, failRuntime("BUILD_PROJECTION_SET_MISMATCH", "bundle")
	}
	configDigest := outputs[runtimeConfigPath].SHA256
	for _, value := range []string{runtimeLinuxSourceSHA256, configDigest, patchDigest, hookDigest, bundleDigest} {
		if _, err := decodeHexExact(value, 32, "build input digest member"); err != nil {
			return "", nil, artifactIdentity{}, err
		}
	}
	h := sha256.New()
	h.Write([]byte("tetra.trace-isolation.build-inputs.v1\x00"))
	for _, value := range []string{runtimeLinuxSourceSHA256, configDigest, patchDigest, hookDigest, bundleDigest} {
		raw, _ := hex.DecodeString(value)
		h.Write(raw)
	}
	return hex.EncodeToString(h.Sum(nil)), outputs, toolchain, nil
}

func validateRuntimePinnedConfig(path string) error {
	raw, err := readRuntimeRegular(path, 2<<20)
	if err != nil {
		return err
	}
	if bytes.Contains(raw, []byte{'\r'}) || len(raw) == 0 || raw[len(raw)-1] != '\n' {
		return failRuntime("PINNED_CONFIG_MISMATCH", "framing")
	}
	required := []string{
		"CONFIG_SECURITY_TETRA_TRACE_ISOLATION=y", "CONFIG_PROC_FS=y", "CONFIG_SECCOMP=y", "CONFIG_SECCOMP_FILTER=y",
		"# CONFIG_PERF_EVENTS is not set", "# CONFIG_KPROBES is not set",
		"# CONFIG_DEBUG_FS is not set", "# CONFIG_COREDUMP is not set", "# CONFIG_MODULES is not set",
		"# CONFIG_USER_NS is not set", "# CONFIG_BPF_SYSCALL is not set",
	}
	lines := make(map[string]int)
	for _, line := range strings.Split(strings.TrimSuffix(string(raw), "\n"), "\n") {
		lines[line]++
	}
	for _, line := range required {
		if lines[line] != 1 {
			return failRuntime("PINNED_CONFIG_MISMATCH", line)
		}
	}
	for _, forbiddenPrefix := range []string{
		"CONFIG_KPROBE_EVENTS=", "CONFIG_UPROBES=", "CONFIG_UPROBE_EVENTS=", "CONFIG_TRACING=",
		"CONFIG_FUNCTION_TRACER=", "CONFIG_FTRACE=", "CONFIG_BPF_EVENTS=", "CONFIG_BPF_JIT=",
	} {
		for line := range lines {
			if strings.HasPrefix(line, forbiddenPrefix) {
				return failRuntime("PINNED_CONFIG_MISMATCH", line)
			}
		}
	}
	return nil
}

func runtimeEntryArtifact(name string, raw []byte) artifactIdentity {
	return artifactIdentity{Path: name, Bytes: uint64(len(raw)), SHA256: digestRuntimeBytes(raw)}
}

func runtimeFileArtifact(name string, raw []byte) artifactIdentity {
	return artifactIdentity{Path: name, Bytes: uint64(len(raw)), SHA256: digestRuntimeBytes(raw)}
}

func digestRuntimeBytes(raw []byte) string {
	sum := sha256.Sum256(raw)
	return hex.EncodeToString(sum[:])
}

func sortedRuntimeKeys[V any](value map[string]V) []string {
	keys := make([]string, 0, len(value))
	for key := range value {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	return keys
}

func parseRuntimeDecimal(value string, label string) (uint64, error) {
	if value == "" || (len(value) > 1 && value[0] == '0') {
		return 0, failRuntime("DECIMAL_FIELD_INVALID", label)
	}
	parsed, err := strconv.ParseUint(value, 10, 64)
	if err != nil {
		return 0, failRuntime("DECIMAL_FIELD_INVALID", label)
	}
	return parsed, nil
}
