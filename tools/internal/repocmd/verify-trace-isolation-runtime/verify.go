package command

import (
	"bytes"
	"debug/elf"
	"encoding/base64"
	"encoding/binary"
	"encoding/hex"
	"fmt"
	"os"
	"path/filepath"
	"time"
)

var expectedRuntimeCaseOrder = []string{
	"ptrace-attach",
	"ptrace-seize",
	"ptrace-request",
	"ptrace-access",
	"process-vm-read",
	"process-vm-write",
	"process-madvise",
	"proc-mem-read",
	"proc-mem-write",
	"pidfd-getfd",
	"kcmp",
	"self-proc-mem-read",
	"child-inheritance",
	"reexec-generation",
	"stale-proc-mem-read",
	"perf-event-open",
	"bpf-syscall",
	"uprobe-events",
	"kprobe-events",
	"coredump",
	"outgoing-ptrace-traceme",
	"outgoing-dumpable-increase",
	"seccomp-lineage",
}

func extractSerialBoot(serialPath, outputPath string) error {
	raw, err := readRuntimeRegular(serialPath, 16<<20)
	if err != nil {
		return err
	}
	payload, err := extractSerialPayload(raw)
	if err != nil {
		return err
	}
	var boot runtimeBoot
	if err := decodeStrictJSON(payload, &boot); err != nil {
		return err
	}
	canonicalPayload, err := canonicalBytes(boot)
	if err != nil {
		return err
	}
	if !bytes.Equal(payload, canonicalPayload) {
		return failRuntime("GUEST_BOOT_JSON_NONCANONICAL", serialPath)
	}
	return writeRuntimeNoReplace(outputPath, append(canonicalPayload, '\n'), 0o600)
}

func extractSerialPayload(raw []byte) ([]byte, error) {
	var payload []byte
	count := 0
	for _, line := range bytes.Split(raw, []byte{'\n'}) {
		line = bytes.TrimSuffix(line, []byte{'\r'})
		if !bytes.HasPrefix(line, []byte(runtimeSerialPrefix)) {
			continue
		}
		count++
		encoded := line[len(runtimeSerialPrefix):]
		if len(encoded) == 0 || len(encoded) > 12<<20 {
			return nil, failRuntime("SERIAL_BOOT_FRAME_SIZE_INVALID", fmt.Sprint(len(encoded)))
		}
		decoded := make([]byte, base64.StdEncoding.DecodedLen(len(encoded)))
		n, err := base64.StdEncoding.Decode(decoded, encoded)
		if err != nil {
			return nil, failRuntime("SERIAL_BOOT_FRAME_BASE64_INVALID", err.Error())
		}
		payload = append([]byte(nil), decoded[:n]...)
	}
	if count != 1 {
		return nil, failRuntime("SERIAL_BOOT_FRAME_CARDINALITY", fmt.Sprint(count))
	}
	return payload, nil
}

func verifyRawRoot(rawRoot string) error {
	absolute, err := filepath.Abs(rawRoot)
	if err != nil {
		return err
	}
	info, err := os.Lstat(absolute)
	if err != nil || !info.IsDir() || info.Mode()&os.ModeSymlink != 0 {
		return failRuntime("RAW_ROOT_INVALID", absolute)
	}
	expectedFiles := map[string]bool{
		"authority.json":                 true,
		"capability-receipt.json":        true,
		"trace-isolation-build.json":     true,
		"runtime-overlay.cpio":           true,
		"runtime-initramfs.cpio":         true,
		"verify-trace-isolation-runtime": true,
		"boot-1.json":                    true,
		"boot-1.serial":                  true,
		"boot-2.json":                    true,
		"boot-2.serial":                  true,
	}
	entries, err := os.ReadDir(absolute)
	if err != nil {
		return err
	}
	if len(entries) != len(expectedFiles) {
		return failRuntime("RAW_ROOT_FILE_SET_MISMATCH", fmt.Sprint(len(entries)))
	}
	for _, entry := range entries {
		if !expectedFiles[entry.Name()] || entry.IsDir() || entry.Type()&os.ModeSymlink != 0 {
			return failRuntime("RAW_ROOT_FILE_SET_MISMATCH", entry.Name())
		}
	}

	var authority runtimeAuthority
	if _, err := readCanonicalRuntimeJSON(filepath.Join(absolute, "authority.json"), &authority); err != nil {
		return err
	}
	if authority.Fixture {
		return failRuntime("FIXTURE_PROMOTION_FORBIDDEN", "authority")
	}
	verifiedAt, err := time.Parse(time.RFC3339Nano, authority.VerifiedAt)
	if err != nil {
		return failRuntime("AUTHORITY_VERIFIED_AT_INVALID", authority.VerifiedAt)
	}
	repository, err := findRuntimeRepository("")
	if err != nil {
		return err
	}
	recomputed, err := buildRuntimeAuthority(repository, authorityOptions{
		Repository:        repository,
		QEMU:              authority.QEMU.Path,
		CapabilityReceipt: filepath.Join(absolute, "capability-receipt.json"),
		BuildReceipt:      filepath.Join(absolute, "trace-isolation-build.json"),
		Overlay:           filepath.Join(absolute, "runtime-overlay.cpio"),
		CombinedInitramfs: filepath.Join(absolute, "runtime-initramfs.cpio"),
		Verifier:          filepath.Join(absolute, "verify-trace-isolation-runtime"),
		Now:               verifiedAt,
		AllowFixtures:     false,
	})
	if err != nil {
		return err
	}
	if !equalRuntimeAuthority(authority, recomputed) {
		return failRuntime("RUNTIME_AUTHORITY_RECOMPUTE_MISMATCH", "authority.json")
	}
	overlayRaw, err := readRuntimeRegular(filepath.Join(absolute, "runtime-overlay.cpio"), 64<<20)
	if err != nil {
		return err
	}
	overlayEntries, err := parseRuntimeOverlay(overlayRaw)
	if err != nil {
		return err
	}
	roleProperties := make(map[string][]byte, 6)
	for role := 1; role <= 6; role++ {
		name := fmt.Sprintf("runtime/role-%d", role)
		property, err := readRuntimeELFProperty(overlapEntryData(overlayEntries, name), name)
		if err != nil {
			return err
		}
		roleProperties[name] = property
	}

	boots := make([]runtimeBoot, 0, 2)
	serialDigests := make(map[string]bool)
	for ordinal := 1; ordinal <= 2; ordinal++ {
		bootPath := filepath.Join(absolute, fmt.Sprintf("boot-%d.json", ordinal))
		serialPath := filepath.Join(absolute, fmt.Sprintf("boot-%d.serial", ordinal))
		var boot runtimeBoot
		bootRaw, err := readCanonicalRuntimeJSON(bootPath, &boot)
		if err != nil {
			return err
		}
		serialRaw, err := readRuntimeRegular(serialPath, 16<<20)
		if err != nil {
			return err
		}
		payload, err := extractSerialPayload(serialRaw)
		if err != nil {
			return err
		}
		if !bytes.Equal(payload, bootRaw) {
			return failRuntime("SERIAL_BOOT_PAYLOAD_MISMATCH", fmt.Sprint(ordinal))
		}
		if boot.BootOrdinal != ordinal {
			return failRuntime(
				"BOOT_ORDINAL_MISMATCH",
				fmt.Sprintf("got %d want %d", boot.BootOrdinal, ordinal),
			)
		}
		serialDigest := digestRuntimeBytes(serialRaw)
		if serialDigests[serialDigest] {
			return failRuntime("SERIAL_TRANSCRIPT_REUSED", serialDigest)
		}
		serialDigests[serialDigest] = true
		if err := validateRuntimeBoot(boot, authority, roleProperties); err != nil {
			return err
		}
		processIDs := make(map[string]bool, 6)
		for _, role := range boot.Roles {
			if processIDs[role.PID] {
				return failRuntime("TRACE_PROCESS_REUSED", role.PID)
			}
			processIDs[role.PID] = true
		}
		boots = append(boots, boot)
	}
	if boots[0].BootID == boots[1].BootID {
		return failRuntime("BOOT_ID_REUSED", boots[0].BootID)
	}
	receipts := make(map[string]bool)
	for _, boot := range boots {
		for _, role := range boot.Roles {
			digest := digestRuntimeBytes(mustDecodeRuntimeHex(role.ReceiptHex))
			if receipts[digest] {
				return failRuntime("TRACE_RECEIPT_REUSED", digest)
			}
			receipts[digest] = true
		}
	}
	return nil
}

func equalRuntimeAuthority(left, right runtimeAuthority) bool {
	leftRaw, leftErr := canonicalBytes(left)
	rightRaw, rightErr := canonicalBytes(right)
	return leftErr == nil && rightErr == nil && bytes.Equal(leftRaw, rightRaw)
}

func validateRuntimeBoot(
	boot runtimeBoot,
	authority runtimeAuthority,
	roleProperties map[string][]byte,
) error {
	if boot.Schema != runtimeBootSchema || boot.SchemaVersion != 1 || boot.TaskID != runtimeTaskID ||
		boot.BootOrdinal < 1 || boot.BootOrdinal > 2 || boot.Fixture ||
		boot.CapabilityReceiptSHA256 != authority.CapabilityReceipt.SHA256 ||
		boot.CapabilityAttemptID != authority.CapabilityAttemptID ||
		boot.QEMUExecutableSHA256 != authority.QEMU.SHA256 ||
		boot.MachineProfileSHA256 != runtimeMachineProfileSHA256 ||
		boot.BuildReceiptSHA256 != authority.BuildReceipt.SHA256 ||
		boot.BuildInputDigest != authority.BuildInputDigest ||
		boot.KernelSHA256 != authority.Kernel.SHA256 || boot.ConfigSHA256 != authority.Config.SHA256 ||
		boot.BaseInitramfsSHA256 != authority.BaseInitramfs.SHA256 ||
		boot.RuntimeOverlaySHA256 != authority.RuntimeOverlay.SHA256 ||
		boot.CombinedInitramfsSHA256 != authority.CombinedInitramfs.SHA256 ||
		!boot.NetworkAbsent ||
		!boot.TCGOnly ||
		boot.Shutdown != "GUEST_POWEROFF_AFTER_COMPLETE" {
		return failRuntime("BOOT_AUTHORITY_MISMATCH", fmt.Sprint(boot.BootOrdinal))
	}
	bootID, err := decodeRuntimeUUID(boot.BootID)
	if err != nil {
		return err
	}
	begin, err := parseFixedHex(boot.CampaignBeginNS, 8, "campaign begin")
	if err != nil {
		return err
	}
	end, err := parseFixedHex(boot.CampaignEndNS, 8, "campaign end")
	if err != nil || end <= begin || end-begin > 120_000_000_000 {
		return failRuntime("BOOT_CAMPAIGN_WINDOW_INVALID", fmt.Sprint(boot.BootOrdinal))
	}
	if err := validateQEMUArgv(boot.QEMUArgv, authority, boot); err != nil {
		return err
	}
	if err := validateRuntimeCases(boot.Cases); err != nil {
		return err
	}
	negativeDigest, err := digestCanonicalRuntime(boot.Cases)
	if err != nil {
		return err
	}
	if len(boot.Roles) != 6 {
		return failRuntime("TRACE_ROLE_SET_MISMATCH", fmt.Sprint(len(boot.Roles)))
	}
	roleArtifacts := make(map[string]artifactIdentity, 6)
	for _, artifact := range authority.Roles {
		roleArtifacts[artifact.Path] = artifact
	}
	var rootReceipt [32]byte
	seenRoles := make(map[int]bool, 6)
	for index, role := range boot.Roles {
		if role.ImageRole != index+1 || seenRoles[role.ImageRole] {
			return failRuntime("TRACE_ROLE_SET_MISMATCH", fmt.Sprint(role.ImageRole))
		}
		seenRoles[role.ImageRole] = true
		receiptDigest, err := validateRuntimeRole(
			role,
			boot,
			authority,
			bootID,
			negativeDigest,
			rootReceipt,
			roleArtifacts,
			roleProperties,
		)
		if err != nil {
			return err
		}
		if role.ImageRole == 1 {
			rootReceipt = receiptDigest
		}
	}
	return nil
}

func validateRuntimeRole(
	role runtimeRole,
	boot runtimeBoot,
	authority runtimeAuthority,
	bootID []byte,
	negativeDigest [32]byte,
	rootReceipt [32]byte,
	roleArtifacts map[string]artifactIdentity,
	roleProperties map[string][]byte,
) ([32]byte, error) {
	var zero [32]byte
	pid, err := parseFixedHex(role.PID, 4, "role pid")
	if err != nil || pid == 0 {
		return zero, failRuntime("TRACE_ROLE_PID_INVALID", role.PID)
	}
	attempt, err := runtimeLaunchAttempt(
		authority.CapabilityReceipt.SHA256,
		boot.BootOrdinal,
		role.ImageRole,
	)
	if err != nil {
		return zero, err
	}
	if role.LaunchAttemptDigest != hexArray(attempt) {
		return zero, failRuntime("TRACE_LAUNCH_ATTEMPT_MISMATCH", fmt.Sprint(role.ImageRole))
	}
	if err := validateRuntimeHello(role.HelloHex, role.ImageRole, attempt); err != nil {
		return zero, err
	}
	propertyRaw, err := decodeHexExact(role.ELFPropertyHex, 84, "ELF property")
	if err != nil {
		return zero, err
	}
	if err := validateRuntimeELFProperty(propertyRaw, role.ImageRole); err != nil {
		return zero, err
	}
	expectedPath := fmt.Sprintf("runtime/role-%d", role.ImageRole)
	artifact, present := roleArtifacts[expectedPath]
	if !present {
		return zero, failRuntime("TRACE_ROLE_ARTIFACT_MISSING", expectedPath)
	}
	propertyFromELF, present := roleProperties[expectedPath]
	if !present {
		return zero, failRuntime("TRACE_ELF_PROPERTY_MISSING", expectedPath)
	}
	if !bytes.Equal(propertyRaw, propertyFromELF) {
		return zero, failRuntime("TRACE_ELF_PROPERTY_MISMATCH", expectedPath)
	}
	propertyDigest := sha256HexArray(propertyRaw)
	expectedClosure := runtimeExecutableClosure{
		Schema:            "tetra.security.trace-executable-closure.v1",
		ImageRole:         fmt.Sprintf("%08x", role.ImageRole),
		Path:              "/" + expectedPath,
		Bytes:             fmt.Sprintf("%016x", artifact.Bytes),
		SHA256:            artifact.SHA256,
		ELFPropertySHA256: hexArray(propertyDigest),
	}
	if role.ExecutableClosure != expectedClosure {
		return zero, failRuntime("TRACE_EXECUTABLE_CLOSURE_MISMATCH", expectedPath)
	}
	closureDigest, err := digestCanonicalRuntime(role.ExecutableClosure)
	if err != nil {
		return zero, err
	}
	if len(role.Samples) != 2 {
		return zero, failRuntime("TRACE_SAMPLE_COUNT_MISMATCH", fmt.Sprint(len(role.Samples)))
	}
	first, err := parseRuntimeStatus(role.Samples[0])
	if err != nil {
		return zero, err
	}
	second, err := parseRuntimeStatus(role.Samples[1])
	if err != nil {
		return zero, err
	}
	if err := validateRuntimeSamplePair(first, second); err != nil {
		return zero, failRuntime(
			"TRACE_SAMPLE_TIMING_OR_EQUALITY_MISMATCH",
			fmt.Sprint(role.ImageRole),
		)
	}
	if first.Tgid != uint32(pid) || first.Threads != 1 || first.TracerPID != 0 || first.CoreDumping != 0 ||
		first.TraceIsolation != 1 || first.TraceExecGeneration == 0 ||
		first.TraceDumpable != 0 ||
		first.ExecutablePath != "/"+expectedPath ||
		first.ExecutableSHA256 != artifact.SHA256 {
		return zero, failRuntime("TRACE_SAMPLED_STATE_MISMATCH", fmt.Sprint(role.ImageRole))
	}
	transcriptDigest, err := digestCanonicalRuntime(role.Samples)
	if err != nil {
		return zero, err
	}
	processIdentity := runtimeProcessIdentity(bootID, first)
	if role.ChildPlan.Schema != "tetra.security.trace-child-plan.v1" ||
		role.ChildPlan.ImageRole != fmt.Sprintf("%08x", role.ImageRole) ||
		role.ChildPlan.ExecutablePath != "/"+expectedPath ||
		role.ChildPlan.CapabilityRelease != "AFTER_INDEPENDENT_RECEIPT_VERIFICATION" {
		return zero, failRuntime("TRACE_CHILD_PLAN_MISMATCH", fmt.Sprint(role.ImageRole))
	}
	expectedParent := [32]byte{}
	if role.ImageRole != 1 {
		expectedParent = rootReceipt
	}
	if role.ChildPlan.ParentReceiptSHA256 != hexArray(expectedParent) {
		return zero, failRuntime("TRACE_PARENT_RECEIPT_MISMATCH", fmt.Sprint(role.ImageRole))
	}
	childPlanDigest, err := digestCanonicalRuntime(role.ChildPlan)
	if err != nil {
		return zero, err
	}
	seccompRaw, err := hex.DecodeString(role.SeccompLineageHex)
	if err != nil || len(seccompRaw) == 0 || len(seccompRaw) > 4096 {
		return zero, failRuntime("TRACE_SECCOMP_LINEAGE_INVALID", fmt.Sprint(role.ImageRole))
	}
	expectedSeccomp := runtimeSeccompLineage(role.ImageRole)
	expectedSeccompMode, expectedFilterCount := uint32(0), uint32(0)
	if role.ImageRole == 6 {
		expectedSeccompMode, expectedFilterCount = 2, 1
	}
	if first.Seccomp != expectedSeccompMode || first.SeccompFilters != expectedFilterCount ||
		!bytes.Equal(seccompRaw, expectedSeccomp) {
		return zero, failRuntime("TRACE_SECCOMP_LINEAGE_MISMATCH", fmt.Sprint(role.ImageRole))
	}
	seccompDigest := sha256HexArray(seccompRaw)
	buildInput, _ := array32(authority.BuildInputDigest, "build input")
	expected := receiptExpectations{
		ImageRole:         uint32(role.ImageRole),
		Attempt:           attempt,
		BuildInput:        buildInput,
		ExecutableClosure: closureDigest,
		ELFProperty:       propertyDigest,
		ProcessIdentity:   processIdentity,
		KernelTranscript:  transcriptDigest,
		NegativeSet:       negativeDigest,
		ParentReceipt:     expectedParent,
		ChildPlan:         childPlanDigest,
		SeccompLineage:    seccompDigest,
		StarttimeTicks:    first.StarttimeTicks,
		ExecGeneration:    first.TraceExecGeneration,
	}
	receiptDigest, err := validateRuntimeReceipt(role.ReceiptHex, expected)
	if err != nil {
		return zero, err
	}
	verified, err := parseFixedHex(role.ReceiptVerifiedNS, 8, "receipt verified time")
	if err != nil {
		return zero, err
	}
	released, err := parseFixedHex(role.CapabilityReleasedNS, 8, "capability release time")
	if err != nil || verified < second.EndNS || released < verified ||
		role.SensitiveFDBefore != 0 ||
		role.SensitiveFDAfter != 1 {
		return zero, failRuntime("CAPABILITY_RELEASE_ORDER_INVALID", fmt.Sprint(role.ImageRole))
	}
	return receiptDigest, nil
}

func validateRuntimeSamplePair(first, second sampledTraceState) error {
	if !sameRuntimeSampleState(first, second) || second.BeginNS < first.EndNS ||
		second.BeginNS-first.EndNS < 100_000_000 || second.EndNS < second.BeginNS ||
		second.EndNS-first.BeginNS > 1_000_000_000 {
		return failRuntime("TRACE_SAMPLE_TIMING_OR_EQUALITY_MISMATCH", "sample pair")
	}
	return nil
}

func validateRuntimeCases(cases []runtimeCase) error {
	if len(cases) != len(expectedRuntimeCaseOrder) {
		return failRuntime("TRACE_NEGATIVE_SET_CARDINALITY", fmt.Sprint(len(cases)))
	}
	for index, expectedID := range expectedRuntimeCaseOrder {
		current := cases[index]
		if current.ID != expectedID || current.RetryCount != 0 {
			return failRuntime("TRACE_NEGATIVE_SET_ORDER", current.ID)
		}
		switch expectedID {
		case "self-proc-mem-read":
			if current.Class != "POSITIVE_SELF_READ" || current.ExpectedOutcome != "ALLOWED" ||
				current.ObservedOutcome != "ALLOWED" || current.Errno != "ZERO" || current.Result != "READ_MATCH" ||
				!current.TargetAlive || current.CallerSignal != "NONE" {
				return failRuntime("TRACE_POSITIVE_CASE_MISMATCH", expectedID)
			}
		case "child-inheritance":
			if current.Class != "POSITIVE_INHERITANCE" || current.ExpectedOutcome != "ALLOWED" ||
				current.ObservedOutcome != "ALLOWED" || current.Errno != "ZERO" || current.Result != "STATE1" ||
				!current.TargetAlive || current.CallerSignal != "NONE" {
				return failRuntime("TRACE_POSITIVE_CASE_MISMATCH", expectedID)
			}
		case "reexec-generation":
			if current.Class != "POSITIVE_REEXEC" || current.ExpectedOutcome != "ALLOWED" ||
				current.ObservedOutcome != "ALLOWED" || current.Errno != "ZERO" ||
				current.Result != "GENERATION_INCREMENT" || !current.TargetAlive || current.CallerSignal != "NONE" {
				return failRuntime("TRACE_POSITIVE_CASE_MISMATCH", expectedID)
			}
		case "perf-event-open", "bpf-syscall":
			if !validAbsentCase(current, "ENOSYS") {
				return failRuntime("TRACE_COMPILED_OUT_CASE_MISMATCH", expectedID)
			}
		case "uprobe-events", "kprobe-events", "coredump":
			if !validAbsentCase(current, "ENOENT") {
				return failRuntime("TRACE_COMPILED_OUT_CASE_MISMATCH", expectedID)
			}
		case "outgoing-ptrace-traceme", "outgoing-dumpable-increase":
			if current.Class != "ISOLATED_OUTGOING_SELF_FATAL" ||
				current.ExpectedOutcome != "EPERM_CALLER_GROUP_SIGKILL" ||
				current.ObservedOutcome != "CALLER_GROUP_SIGKILL" || current.Errno != "NOT_OBSERVABLE_AFTER_FORCED_SIGKILL" ||
				current.Result != "STATIC_BOUND_EPERM" || !current.TargetAlive || current.CallerSignal != "SIGKILL" {
				return failRuntime("TRACE_SELF_FATAL_CASE_MISMATCH", expectedID)
			}
		case "seccomp-lineage":
			if current.Class != "POSITIVE_SECCOMP_LINEAGE" || current.ExpectedOutcome != "ALLOWED" ||
				current.ObservedOutcome != "ALLOWED" || current.Errno != "ZERO" ||
				current.Result != "EXACT" ||
				!current.TargetAlive ||
				current.CallerSignal != "NONE" {
				return failRuntime("TRACE_SECCOMP_CASE_MISMATCH", expectedID)
			}
		default:
			if current.Class != "ENABLED_PROTECTED_TARGET_DENIAL" || current.ExpectedOutcome != "EPERM" ||
				current.ObservedOutcome != "EPERM" || current.Errno != "EPERM" ||
				current.Result != "-1" ||
				!current.TargetAlive ||
				current.CallerSignal != "NONE" {
				return failRuntime("TRACE_EXTERNAL_DENIAL_CASE_MISMATCH", expectedID)
			}
		}
	}
	return nil
}

func validAbsentCase(value runtimeCase, errno string) bool {
	return value.Class == "COMPILED_OUT_SURFACE" && value.ExpectedOutcome == "ABSENT_BY_PINNED_CONFIG" &&
		value.ObservedOutcome == "ABSENT_BY_PINNED_CONFIG" && value.Errno == errno &&
		value.Result == "-1" &&
		value.TargetAlive &&
		value.CallerSignal == "NONE"
}

func validateQEMUArgv(argv []string, authority runtimeAuthority, boot runtimeBoot) error {
	expected := expectedRuntimeQEMUArgv(authority, boot)
	if len(argv) != len(expected) {
		return failRuntime("QEMU_ARGV_MISMATCH", fmt.Sprintf("argument count %d", len(argv)))
	}
	for index := range expected {
		if argv[index] != expected[index] {
			return failRuntime("QEMU_ARGV_MISMATCH", fmt.Sprintf("argument %d", index))
		}
	}
	return nil
}

func expectedRuntimeQEMUArgv(authority runtimeAuthority, boot runtimeBoot) []string {
	return []string{
		authority.QEMU.Path,
		"-no-user-config", "-nodefaults",
		"-machine", "q35",
		"-accel", "tcg,thread=single",
		"-cpu", "max",
		"-smp", "1",
		"-m", "512M",
		"-display", "none",
		"-monitor", "none",
		"-serial", "stdio",
		"-nic", "none",
		"-no-reboot",
		"-kernel", runtimeKernelPath,
		"-initrd", "/tetra-runtime/runtime-initramfs.cpio",
		"-append", expectedRuntimeKernelCommandLine(authority, boot.BootOrdinal),
	}
}

func expectedRuntimeKernelCommandLine(authority runtimeAuthority, ordinal int) string {
	return fmt.Sprintf(
		"console=ttyS0 panic=-1 rdinit=/runtime/init tetra.boot_ordinal=%d tetra.capability_receipt_sha256=%s tetra.capability_attempt_hex=%s tetra.qemu_path_hex=%s tetra.qemu_executable_sha256=%s tetra.machine_profile_sha256=%s tetra.build_receipt_sha256=%s tetra.build_input_digest=%s tetra.kernel_sha256=%s tetra.config_sha256=%s tetra.base_initramfs_sha256=%s tetra.runtime_overlay_sha256=%s tetra.combined_initramfs_sha256=%s",
		ordinal,
		authority.CapabilityReceipt.SHA256,
		hex.EncodeToString([]byte(authority.CapabilityAttemptID)),
		hex.EncodeToString([]byte(authority.QEMU.Path)),
		authority.QEMU.SHA256,
		authority.MachineProfileSHA256,
		authority.BuildReceipt.SHA256,
		authority.BuildInputDigest,
		authority.Kernel.SHA256,
		authority.Config.SHA256,
		authority.BaseInitramfs.SHA256,
		authority.RuntimeOverlay.SHA256,
		authority.CombinedInitramfs.SHA256,
	)
}

func runtimeSeccompLineage(role int) []byte {
	if role == 6 {
		return []byte(
			"tetra.trace-isolation.seccomp-lineage.v2\nfilter_count=1\nfilter_0_sock_filter_le=060000000000ff7f\n",
		)
	}
	return []byte("tetra.trace-isolation.seccomp-lineage.v2\nfilter_count=0\n")
}

func validateRuntimeELFProperty(raw []byte, role int) error {
	if len(raw) != 84 || binary.LittleEndian.Uint32(raw[0:4]) != 6 ||
		binary.LittleEndian.Uint32(
			raw[4:8],
		) != 64 || binary.LittleEndian.Uint32(raw[8:12]) != 0x54545201 ||
		!bytes.Equal(raw[12:20], []byte{'T', 'E', 'T', 'R', 'A', 0, 0, 0}) ||
		binary.LittleEndian.Uint32(
			raw[20:24],
		) != 1 || binary.LittleEndian.Uint32(raw[24:28]) != 64 ||
		binary.LittleEndian.Uint64(raw[28:36]) != 7 ||
		!bytes.Equal(
			raw[36:68],
			mustDecodeRuntimeHex(
				"298fa5b02eb3db265080db937cdc70e49cd322eacd1be396521c715375fa5f7f",
			),
		) ||
		binary.LittleEndian.Uint32(
			raw[68:72],
		) != uint32(
			role,
		) || binary.LittleEndian.Uint32(raw[72:76]) != 1 ||
		!allRuntimeZero(raw[76:84]) {
		return failRuntime("TRACE_ELF_PROPERTY_MISMATCH", fmt.Sprint(role))
	}
	return nil
}

func readRuntimeELFProperty(raw []byte, path string) ([]byte, error) {
	file, err := elf.NewFile(bytes.NewReader(raw))
	if err != nil {
		return nil, failRuntime("TRACE_ROLE_ELF_INVALID", err.Error())
	}
	defer file.Close()
	if file.Type != elf.ET_DYN || file.Machine != elf.EM_X86_64 || file.Entry == 0 {
		return nil, failRuntime("TRACE_ROLE_ELF_INVALID", path+" static PIE identity")
	}
	noteSegments := 0
	for _, program := range file.Progs {
		if program.Type == elf.PT_INTERP {
			return nil, failRuntime("TRACE_ROLE_ELF_INVALID", path+" interpreter")
		}
		if program.Flags&elf.PF_W != 0 && program.Flags&elf.PF_X != 0 {
			return nil, failRuntime("TRACE_ROLE_ELF_INVALID", path+" writable executable segment")
		}
		if program.Type == elf.PT_NOTE {
			noteSegments++
		}
	}
	if libraries, libraryErr := file.ImportedLibraries(); libraryErr != nil || len(libraries) != 0 {
		return nil, failRuntime("TRACE_ROLE_ELF_INVALID", path+" dynamic dependency")
	}
	section := file.Section(".note.tetra.trace")
	if section == nil {
		return nil, failRuntime("TRACE_ELF_PROPERTY_MISSING", path)
	}
	property, err := section.Data()
	if err != nil {
		return nil, err
	}
	matchingSegment := 0
	for _, program := range file.Progs {
		if program.Type == elf.PT_NOTE && program.Off == section.Offset &&
			program.Filesz == section.Size &&
			program.Memsz == section.Size {
			matchingSegment++
		}
	}
	if len(property) != 84 || section.Type != elf.SHT_NOTE || section.Addralign != 4 ||
		section.Flags&elf.SHF_ALLOC == 0 ||
		matchingSegment != 1 ||
		noteSegments < 1 {
		return nil, failRuntime("TRACE_ELF_PROPERTY_MISMATCH", path)
	}
	return property, nil
}

func validateRuntimeControllerELF(raw []byte) error {
	file, err := elf.NewFile(bytes.NewReader(raw))
	if err != nil {
		return failRuntime("TRACE_CONTROLLER_ELF_INVALID", err.Error())
	}
	defer file.Close()
	if (file.Type != elf.ET_EXEC && file.Type != elf.ET_DYN) || file.Machine != elf.EM_X86_64 ||
		file.Entry == 0 {
		return failRuntime("TRACE_CONTROLLER_ELF_INVALID", "static executable identity")
	}
	for _, program := range file.Progs {
		if program.Type == elf.PT_INTERP ||
			program.Flags&elf.PF_W != 0 && program.Flags&elf.PF_X != 0 {
			return failRuntime("TRACE_CONTROLLER_ELF_INVALID", "interpreter or W+X segment")
		}
	}
	if libraries, libraryErr := file.ImportedLibraries(); libraryErr != nil || len(libraries) != 0 {
		return failRuntime("TRACE_CONTROLLER_ELF_INVALID", "dynamic dependency")
	}
	return nil
}

func overlapEntryData(entries map[string]newcEntry, path string) []byte {
	entry, present := entries[path]
	if !present {
		return nil
	}
	return entry.Data
}

func mustDecodeRuntimeHex(value string) []byte {
	raw, err := hex.DecodeString(value)
	if err != nil {
		panic(err)
	}
	return raw
}
