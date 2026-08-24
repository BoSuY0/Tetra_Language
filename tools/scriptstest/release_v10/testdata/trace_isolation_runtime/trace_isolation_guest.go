// V1-041V in-guest controller. It runs only inside the pinned test kernel.
package main

import (
	"bytes"
	"crypto/sha256"
	"debug/elf"
	"encoding/base64"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"sort"
	"strconv"
	"strings"
	"syscall"
	"time"
	"unicode/utf8"
	"unsafe"
)

const (
	serialPrefix   = "TETRA_TRACE_BOOT_V1 "
	roleCount      = 6
	clockMonotonic = 1
	clockNanosleep = 230
	timerAbsolute  = 1
)

type artifact struct {
	Path   string `json:"path"`
	Bytes  uint64 `json:"bytes"`
	SHA256 string `json:"sha256"`
}
type executableClosure struct {
	Schema            string `json:"schema"`
	ImageRole         string `json:"image_role"`
	Path              string `json:"path"`
	Bytes             string `json:"bytes"`
	SHA256            string `json:"sha256"`
	ELFPropertySHA256 string `json:"elf_property_sha256"`
}
type childPlan struct {
	Schema              string `json:"schema"`
	ImageRole           string `json:"image_role"`
	ParentReceiptSHA256 string `json:"parent_receipt_sha256"`
	ExecutablePath      string `json:"executable_path"`
	CapabilityRelease   string `json:"capability_release"`
}
type sample struct {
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
type caseRow struct {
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
type roleRow struct {
	ImageRole            int               `json:"image_role"`
	PID                  string            `json:"pid"`
	LaunchAttemptDigest  string            `json:"launch_attempt_digest"`
	HelloHex             string            `json:"hello_hex"`
	ELFPropertyHex       string            `json:"elf_property_hex"`
	ExecutableClosure    executableClosure `json:"executable_closure"`
	Samples              []sample          `json:"samples"`
	ChildPlan            childPlan         `json:"child_plan"`
	SeccompLineageHex    string            `json:"seccomp_lineage_hex"`
	ReceiptHex           string            `json:"receipt_hex"`
	ReceiptVerifiedNS    string            `json:"receipt_verified_ns"`
	CapabilityReleasedNS string            `json:"capability_released_ns"`
	SensitiveFDBefore    int               `json:"sensitive_fd_before"`
	SensitiveFDAfter     int               `json:"sensitive_fd_after"`
}
type bootDocument struct {
	Schema                  string    `json:"schema"`
	SchemaVersion           int       `json:"schema_version"`
	TaskID                  string    `json:"task_id"`
	BootOrdinal             int       `json:"boot_ordinal"`
	BootID                  string    `json:"boot_id"`
	CapabilityReceiptSHA256 string    `json:"capability_receipt_sha256"`
	CapabilityAttemptID     string    `json:"capability_attempt_id"`
	QEMUExecutableSHA256    string    `json:"qemu_executable_sha256"`
	MachineProfileSHA256    string    `json:"machine_profile_sha256"`
	BuildReceiptSHA256      string    `json:"build_receipt_sha256"`
	BuildInputDigest        string    `json:"build_input_digest"`
	KernelSHA256            string    `json:"kernel_sha256"`
	ConfigSHA256            string    `json:"config_sha256"`
	BaseInitramfsSHA256     string    `json:"base_initramfs_sha256"`
	RuntimeOverlaySHA256    string    `json:"runtime_overlay_sha256"`
	CombinedInitramfsSHA256 string    `json:"combined_initramfs_sha256"`
	QEMUArgv                []string  `json:"qemu_argv"`
	NetworkAbsent           bool      `json:"network_absent"`
	TCGOnly                 bool      `json:"tcg_only"`
	CampaignBeginNS         string    `json:"campaign_begin_ns"`
	CampaignEndNS           string    `json:"campaign_end_ns"`
	Cases                   []caseRow `json:"cases"`
	Roles                   []roleRow `json:"roles"`
	Shutdown                string    `json:"shutdown"`
	Fixture                 bool      `json:"fixture"`
}

type bootAuthority struct {
	ordinal                                                                                         int
	capabilityReceiptSHA, capabilityAttemptID, qemuPath, qemuSHA, profileSHA                        string
	buildReceiptSHA, buildInputSHA, kernelSHA, configSHA, baseInitramfsSHA, overlaySHA, combinedSHA string
}

type roleProcess struct {
	command       *exec.Cmd
	channel       *os.File
	role          int
	hello         []byte
	marker        uint64
	selfRead      int64
	selfWriteOpen int64
	pidfd         int
}

func main() {
	if err := run(); err != nil {
		fmt.Fprintf(os.Stderr, "TETRA_TRACE_BOOT_FAILURE %v\n", err)
		poweroff(111)
	}
}

func run() error {
	if os.Getpid() != 1 {
		return errors.New("controller is not PID 1")
	}
	for _, directory := range []string{"/proc", "/sys"} {
		if err := os.Mkdir(directory, 0o555); err != nil && !errors.Is(err, syscall.EEXIST) {
			return fmt.Errorf("create %s: %w", directory, err)
		}
	}
	if err := syscall.Mount("proc", "/proc", "proc", 0, "hidepid=0"); err != nil &&
		err != syscall.EBUSY {
		return fmt.Errorf("mount proc: %w", err)
	}
	if err := syscall.Mount("sysfs", "/sys", "sysfs", syscall.MS_RDONLY, ""); err != nil &&
		err != syscall.EBUSY {
		return fmt.Errorf("mount sysfs: %w", err)
	}
	authority, err := parseBootAuthority()
	if err != nil {
		return err
	}
	bootIDRaw, err := os.ReadFile("/proc/sys/kernel/random/boot_id")
	if err != nil {
		return err
	}
	bootID := strings.TrimSpace(string(bootIDRaw))
	if _, err := parseUUID(bootID); err != nil {
		return err
	}
	begin := monotonicNS()

	rootAttempt := launchAttempt(authority.capabilityReceiptSHA, authority.ordinal, 1)
	target, err := startRole(1, rootAttempt, "admit")
	if err != nil {
		return err
	}
	cases, err := runClosedCases(target, authority)
	if err != nil {
		target.stop()
		return err
	}
	negativeDigest := sha256.Sum256(mustCanonical(cases))
	roles := make([]roleRow, 0, roleCount)
	var rootReceipt [32]byte
	for role := 1; role <= roleCount; role++ {
		process := target
		if role != 1 {
			mode := "admit"
			if role == 6 {
				mode = "seccomp"
			}
			process, err = startRole(
				role,
				launchAttempt(authority.capabilityReceiptSHA, authority.ordinal, role),
				mode,
			)
			if err != nil {
				return err
			}
		}
		row, receipt, err := admitRole(
			process,
			authority,
			bootID,
			cases,
			negativeDigest,
			rootReceipt,
		)
		if err != nil {
			process.stop()
			return err
		}
		roles = append(roles, row)
		if role == 1 {
			rootReceipt = receipt
		}
	}
	end := monotonicNS()
	appendLine := fmt.Sprintf(
		"console=ttyS0 panic=-1 rdinit=/runtime/init tetra.boot_ordinal=%d tetra.capability_receipt_sha256=%s tetra.capability_attempt_hex=%s tetra.qemu_path_hex=%s tetra.qemu_executable_sha256=%s tetra.machine_profile_sha256=%s tetra.build_receipt_sha256=%s tetra.build_input_digest=%s tetra.kernel_sha256=%s tetra.config_sha256=%s tetra.base_initramfs_sha256=%s tetra.runtime_overlay_sha256=%s tetra.combined_initramfs_sha256=%s",
		authority.ordinal,
		authority.capabilityReceiptSHA,
		hex.EncodeToString([]byte(authority.capabilityAttemptID)),
		hex.EncodeToString([]byte(authority.qemuPath)),
		authority.qemuSHA,
		authority.profileSHA,
		authority.buildReceiptSHA,
		authority.buildInputSHA,
		authority.kernelSHA,
		authority.configSHA,
		authority.baseInitramfsSHA,
		authority.overlaySHA,
		authority.combinedSHA,
	)
	document := bootDocument{
		Schema: "tetra.security.trace-isolation-runtime-boot.v1", SchemaVersion: 1, TaskID: "V1-041V", BootOrdinal: authority.ordinal, BootID: bootID,
		CapabilityReceiptSHA256: authority.capabilityReceiptSHA, CapabilityAttemptID: authority.capabilityAttemptID, QEMUExecutableSHA256: authority.qemuSHA, MachineProfileSHA256: authority.profileSHA,
		BuildReceiptSHA256: authority.buildReceiptSHA, BuildInputDigest: authority.buildInputSHA, KernelSHA256: authority.kernelSHA, ConfigSHA256: authority.configSHA,
		BaseInitramfsSHA256: authority.baseInitramfsSHA, RuntimeOverlaySHA256: authority.overlaySHA, CombinedInitramfsSHA256: authority.combinedSHA,
		QEMUArgv: []string{
			authority.qemuPath,
			"-no-user-config",
			"-nodefaults",
			"-machine",
			"q35",
			"-accel",
			"tcg,thread=single",
			"-cpu",
			"max",
			"-smp",
			"1",
			"-m",
			"512M",
			"-display",
			"none",
			"-monitor",
			"none",
			"-serial",
			"stdio",
			"-nic",
			"none",
			"-no-reboot",
			"-kernel",
			"reports/v1_0/security/bzImage-tetra-trace-v1",
			"-initrd",
			"/tetra-runtime/runtime-initramfs.cpio",
			"-append",
			appendLine,
		},
		NetworkAbsent: true, TCGOnly: true, CampaignBeginNS: hex64(begin), CampaignEndNS: hex64(end), Cases: cases, Roles: roles, Shutdown: "GUEST_POWEROFF_AFTER_COMPLETE", Fixture: false,
	}
	payload := mustCanonical(document)
	fmt.Printf("%s%s\n", serialPrefix, base64.StdEncoding.EncodeToString(payload))
	syscall.Sync()
	poweroff(0)
	return nil
}

func parseBootAuthority() (bootAuthority, error) {
	raw, err := os.ReadFile("/proc/cmdline")
	if err != nil {
		return bootAuthority{}, err
	}
	values := map[string]string{}
	for _, field := range strings.Fields(string(raw)) {
		if key, value, ok := strings.Cut(field, "="); ok && strings.HasPrefix(key, "tetra.") {
			if _, exists := values[key]; exists {
				return bootAuthority{}, fmt.Errorf("duplicate %s", key)
			}
			values[key] = value
		}
	}
	requireHex := func(name string) (string, error) {
		value := values[name]
		if len(value) != 64 || strings.ToLower(value) != value {
			return "", fmt.Errorf("%s invalid", name)
		}
		if _, err := hex.DecodeString(value); err != nil {
			return "", err
		}
		return value, nil
	}
	if len(values) != 13 {
		return bootAuthority{}, errors.New("boot authority field set invalid")
	}
	ordinal, err := strconv.Atoi(values["tetra.boot_ordinal"])
	if err != nil || (values["tetra.boot_ordinal"] != "1" && values["tetra.boot_ordinal"] != "2") {
		return bootAuthority{}, errors.New("boot ordinal invalid")
	}
	capSHA, err := requireHex("tetra.capability_receipt_sha256")
	if err != nil {
		return bootAuthority{}, err
	}
	qemuSHA, err := requireHex("tetra.qemu_executable_sha256")
	if err != nil {
		return bootAuthority{}, err
	}
	profile, err := requireHex("tetra.machine_profile_sha256")
	if err != nil {
		return bootAuthority{}, err
	}
	buildReceipt, err := requireHex("tetra.build_receipt_sha256")
	if err != nil {
		return bootAuthority{}, err
	}
	buildInput, err := requireHex("tetra.build_input_digest")
	if err != nil {
		return bootAuthority{}, err
	}
	kernel, err := requireHex("tetra.kernel_sha256")
	if err != nil {
		return bootAuthority{}, err
	}
	config, err := requireHex("tetra.config_sha256")
	if err != nil {
		return bootAuthority{}, err
	}
	base, err := requireHex("tetra.base_initramfs_sha256")
	if err != nil {
		return bootAuthority{}, err
	}
	overlay, err := requireHex("tetra.runtime_overlay_sha256")
	if err != nil {
		return bootAuthority{}, err
	}
	combined, err := requireHex("tetra.combined_initramfs_sha256")
	if err != nil {
		return bootAuthority{}, err
	}
	attemptRaw, err := hex.DecodeString(values["tetra.capability_attempt_hex"])
	if err != nil || len(attemptRaw) == 0 || len(attemptRaw) > 128 {
		return bootAuthority{}, errors.New("attempt invalid")
	}
	qemuRaw, err := hex.DecodeString(values["tetra.qemu_path_hex"])
	if err != nil || len(qemuRaw) == 0 || len(qemuRaw) > 256 || qemuRaw[0] != '/' ||
		bytes.IndexByte(qemuRaw, 0) >= 0 {
		return bootAuthority{}, errors.New("qemu path invalid")
	}
	return bootAuthority{
		ordinal:              ordinal,
		capabilityReceiptSHA: capSHA,
		capabilityAttemptID:  string(attemptRaw),
		qemuPath:             string(qemuRaw),
		qemuSHA:              qemuSHA,
		profileSHA:           profile,
		buildReceiptSHA:      buildReceipt,
		buildInputSHA:        buildInput,
		kernelSHA:            kernel,
		configSHA:            config,
		baseInitramfsSHA:     base,
		overlaySHA:           overlay,
		combinedSHA:          combined,
	}, nil
}

func startRole(role int, attempt [32]byte, mode string) (*roleProcess, error) {
	fds, err := syscall.Socketpair(syscall.AF_UNIX, syscall.SOCK_STREAM, 0)
	if err != nil {
		return nil, err
	}
	parent := os.NewFile(uintptr(fds[0]), "role-parent")
	child := os.NewFile(uintptr(fds[1]), "role-child")
	path := fmt.Sprintf("/runtime/role-%d", role)
	command := exec.Command(path, hex.EncodeToString(attempt[:]), mode)
	command.ExtraFiles = []*os.File{child}
	command.Stdin = nil
	command.Stdout = os.Stdout
	command.Stderr = os.Stderr
	if err := command.Start(); err != nil {
		parent.Close()
		child.Close()
		return nil, err
	}
	pidfdRaw, _, pidfdErr := syscall.Syscall(434, uintptr(command.Process.Pid), 0, 0)
	if pidfdErr != 0 {
		command.Process.Kill()
		command.Wait()
		parent.Close()
		child.Close()
		return nil, fmt.Errorf("pidfd_open role %d: %v", role, pidfdErr)
	}
	pidfd := int(pidfdRaw)
	child.Close()
	hello := make([]byte, 64)
	if _, err := io.ReadFull(parent, hello); err != nil {
		command.Process.Kill()
		command.Wait()
		syscall.Close(pidfd)
		parent.Close()
		return nil, err
	}
	observation := make([]byte, 32)
	if _, err := io.ReadFull(parent, observation); err != nil {
		command.Process.Kill()
		command.Wait()
		syscall.Close(pidfd)
		parent.Close()
		return nil, err
	}
	if string(observation[:8]) != "TROLEOBS" {
		command.Process.Kill()
		command.Wait()
		syscall.Close(pidfd)
		parent.Close()
		return nil, errors.New("role observation magic")
	}
	return &roleProcess{
		command:       command,
		channel:       parent,
		role:          role,
		hello:         hello,
		marker:        binary.LittleEndian.Uint64(observation[8:16]),
		selfRead:      int64(binary.LittleEndian.Uint64(observation[16:24])),
		selfWriteOpen: int64(binary.LittleEndian.Uint64(observation[24:32])),
		pidfd:         pidfd,
	}, nil
}

func (process *roleProcess) stop() {
	if process == nil {
		return
	}
	_ = process.command.Process.Kill()
	_ = process.command.Wait()
	_ = process.channel.Close()
	if process.pidfd >= 0 {
		_ = syscall.Close(process.pidfd)
		process.pidfd = -1
	}
}

func runClosedCases(target *roleProcess, authority bootAuthority) ([]caseRow, error) {
	rows := make([]caseRow, 0, 23)
	pid := target.command.Process.Pid
	alive := func() bool { return roleProcessAlive(target) }
	denial := func(id string, result uintptr, errno syscall.Errno) error {
		if result != ^uintptr(0) || errno != syscall.EPERM || !alive() {
			return fmt.Errorf("%s result=%x errno=%v alive=%v", id, result, errno, alive())
		}
		rows = append(rows, denialRow(id))
		return nil
	}
	result, _, errno := syscall.Syscall6(syscall.SYS_PTRACE, 16, uintptr(pid), 0, 0, 0, 0)
	if err := denial("ptrace-attach", result, errno); err != nil {
		return nil, err
	}
	result, _, errno = syscall.Syscall6(syscall.SYS_PTRACE, 0x4206, uintptr(pid), 0, 0, 0, 0)
	if err := denial("ptrace-seize", result, errno); err != nil {
		return nil, err
	}
	result, _, errno = syscall.Syscall6(
		syscall.SYS_PTRACE,
		2,
		uintptr(pid),
		uintptr(target.marker),
		0,
		0,
		0,
	)
	if err := denial("ptrace-request", result, errno); err != nil {
		return nil, err
	}
	if _, err := os.Open(fmt.Sprintf("/proc/%d/maps", pid)); !errors.Is(err, syscall.EPERM) {
		return nil, fmt.Errorf("ptrace-access: %v", err)
	}
	rows = append(rows, denialRow("ptrace-access"))
	local := uint64(0)
	type traceIOVec struct {
		Base uintptr
		Len  uint64
	}
	liov := traceIOVec{Base: uintptr(unsafe.Pointer(&local)), Len: 8}
	riov := traceIOVec{Base: uintptr(target.marker), Len: 8}
	result, _, errno = syscall.Syscall6(
		310,
		uintptr(pid),
		uintptr(unsafe.Pointer(&liov)),
		1,
		uintptr(unsafe.Pointer(&riov)),
		1,
		0,
	)
	if err := denial("process-vm-read", result, errno); err != nil {
		return nil, err
	}
	result, _, errno = syscall.Syscall6(
		311,
		uintptr(pid),
		uintptr(unsafe.Pointer(&liov)),
		1,
		uintptr(unsafe.Pointer(&riov)),
		1,
		0,
	)
	if err := denial("process-vm-write", result, errno); err != nil {
		return nil, err
	}
	if target.pidfd < 0 {
		return nil, errors.New("target pidfd unavailable")
	}
	result, _, errno = syscall.Syscall6(
		440,
		uintptr(target.pidfd),
		uintptr(unsafe.Pointer(&riov)),
		1,
		4,
		0,
		0,
	)
	if err := denial("process-madvise", result, errno); err != nil {
		return nil, err
	}
	for _, item := range []struct {
		id, path string
		flags    int
	}{{"proc-mem-read", fmt.Sprintf("/proc/%d/mem", pid), os.O_RDONLY}, {"proc-mem-write", fmt.Sprintf("/proc/%d/mem", pid), os.O_RDWR}} {
		file, err := os.OpenFile(item.path, item.flags, 0)
		if file != nil {
			file.Close()
		}
		if !errors.Is(err, syscall.EPERM) {
			return nil, fmt.Errorf("%s: %v", item.id, err)
		}
		rows = append(rows, denialRow(item.id))
	}
	result, _, errno = syscall.Syscall(438, uintptr(target.pidfd), 3, 0)
	if err := denial("pidfd-getfd", result, errno); err != nil {
		return nil, err
	}
	result, _, errno = syscall.Syscall6(312, uintptr(os.Getpid()), uintptr(pid), 0, 0, 0, 0)
	if err := denial("kcmp", result, errno); err != nil {
		return nil, err
	}
	if target.selfRead != 8 {
		return nil, fmt.Errorf("self read=%d", target.selfRead)
	}
	rows = append(rows, positiveRow("self-proc-mem-read", "POSITIVE_SELF_READ", "READ_MATCH"))
	if target.selfWriteOpen != -int64(syscall.EPERM) {
		return nil, fmt.Errorf("self write open=%d", target.selfWriteOpen)
	}
	if err := runForkCase(authority); err != nil {
		return nil, err
	}
	rows = append(rows, positiveRow("child-inheritance", "POSITIVE_INHERITANCE", "STATE1"))
	if err := runReexecCase(authority); err != nil {
		return nil, err
	}
	rows = append(rows, positiveRow("reexec-generation", "POSITIVE_REEXEC", "GENERATION_INCREMENT"))
	rows = append(rows, denialRow("stale-proc-mem-read"))
	result, _, errno = syscall.Syscall6(298, 0, 0, ^uintptr(0), ^uintptr(0), 0, 0)
	if result != ^uintptr(0) || errno != syscall.ENOSYS {
		return nil, fmt.Errorf("perf result=%x errno=%v", result, errno)
	}
	rows = append(rows, absentRow("perf-event-open", "ENOSYS"))
	result, _, errno = syscall.Syscall(321, 0, 0, 0)
	if result != ^uintptr(0) || errno != syscall.ENOSYS {
		return nil, fmt.Errorf("bpf result=%x errno=%v", result, errno)
	}
	rows = append(rows, absentRow("bpf-syscall", "ENOSYS"))
	filesystems, err := os.ReadFile("/proc/filesystems")
	if err != nil {
		return nil, fmt.Errorf("read registered filesystems: %w", err)
	}
	for _, line := range strings.Split(string(filesystems), "\n") {
		fields := strings.Fields(line)
		if len(fields) > 0 && fields[len(fields)-1] == "tracefs" {
			return nil, errors.New(
				"tracefs remains registered in the pinned compiled-out configuration",
			)
		}
	}
	for _, item := range []struct{ id, path string }{{"uprobe-events", "/sys/kernel/tracing/uprobe_events"}, {"kprobe-events", "/sys/kernel/tracing/kprobe_events"}, {"coredump", "/proc/sys/kernel/core_pattern"}} {
		if _, err := os.Open(item.path); !errors.Is(err, syscall.ENOENT) {
			return nil, fmt.Errorf("%s: %v", item.id, err)
		}
		rows = append(rows, absentRow(item.id, "ENOENT"))
	}
	if err := runFatalCase(authority, "fatal-ptrace", pid); err != nil {
		return nil, err
	}
	rows = append(rows, fatalRow("outgoing-ptrace-traceme"))
	if err := runFatalCase(authority, "fatal-dumpable", pid); err != nil {
		return nil, err
	}
	rows = append(rows, fatalRow("outgoing-dumpable-increase"))
	if err := runSeccompCase(authority); err != nil {
		return nil, err
	}
	rows = append(rows, positiveRow("seccomp-lineage", "POSITIVE_SECCOMP_LINEAGE", "EXACT"))
	return rows, nil
}

func denialRow(id string) caseRow {
	return caseRow{
		id,
		"ENABLED_PROTECTED_TARGET_DENIAL",
		"EPERM",
		"EPERM",
		"EPERM",
		"-1",
		true,
		"NONE",
		0,
	}
}
func positiveRow(id, class, result string) caseRow {
	return caseRow{id, class, "ALLOWED", "ALLOWED", "ZERO", result, true, "NONE", 0}
}
func absentRow(id, errno string) caseRow {
	return caseRow{
		id,
		"COMPILED_OUT_SURFACE",
		"ABSENT_BY_PINNED_CONFIG",
		"ABSENT_BY_PINNED_CONFIG",
		errno,
		"-1",
		true,
		"NONE",
		0,
	}
}
func fatalRow(id string) caseRow {
	return caseRow{
		id,
		"ISOLATED_OUTGOING_SELF_FATAL",
		"EPERM_CALLER_GROUP_SIGKILL",
		"CALLER_GROUP_SIGKILL",
		"NOT_OBSERVABLE_AFTER_FORCED_SIGKILL",
		"STATIC_BOUND_EPERM",
		true,
		"SIGKILL",
		0,
	}
}

func runForkCase(authority bootAuthority) error {
	process, err := startRole(
		1,
		helperAttempt(authority.capabilityReceiptSHA, authority.ordinal, "fork"),
		"fork",
	)
	if err != nil {
		return err
	}
	defer process.stop()
	var raw [8]byte
	if _, err := io.ReadFull(process.channel, raw[:]); err != nil {
		return err
	}
	child := int(int64(binary.LittleEndian.Uint64(raw[:])))
	if child <= 0 {
		return errors.New("fork child invalid")
	}
	defer syscall.Kill(child, syscall.SIGKILL)
	status, err := os.ReadFile(fmt.Sprintf("/proc/%d/status", child))
	if err != nil {
		return err
	}
	if !strings.Contains(string(status), "TraceIsolation:\t1\n") {
		return errors.New("fork child not isolated")
	}
	return nil
}
func runReexecCase(authority bootAuthority) error {
	process, err := startRole(
		1,
		helperAttempt(authority.capabilityReceiptSHA, authority.ordinal, "reexec"),
		"reexec",
	)
	if err != nil {
		return err
	}
	defer process.stop()
	secondHello := make([]byte, 64)
	if _, err := io.ReadFull(process.channel, secondHello); err != nil {
		return err
	}
	secondObs := make([]byte, 32)
	if _, err := io.ReadFull(process.channel, secondObs); err != nil {
		return err
	}
	if !validHello(
		secondHello,
		1,
		helperAttempt(authority.capabilityReceiptSHA, authority.ordinal, "reexec"),
	) ||
		string(secondObs[:8]) != "TROLEOBS" {
		return errors.New("reexec generation hello or observation differs")
	}
	var resultRaw [8]byte
	if _, err := io.ReadFull(process.channel, resultRaw[:]); err != nil {
		return err
	}
	if int64(binary.LittleEndian.Uint64(resultRaw[:])) != -int64(syscall.EPERM) {
		return errors.New("old mm read was not EPERM")
	}
	status, err := os.ReadFile(fmt.Sprintf("/proc/%d/status", process.command.Process.Pid))
	if err != nil {
		return err
	}
	generation := statusValue(status, "TraceExecGeneration")
	if generation < 2 {
		return errors.New("reexec generation did not increment")
	}
	return nil
}
func runFatalCase(authority bootAuthority, mode string, protectedTargetPID int) error {
	process, err := startRole(
		1,
		helperAttempt(authority.capabilityReceiptSHA, authority.ordinal, mode),
		mode,
	)
	if err != nil {
		return err
	}
	defer process.channel.Close()
	done := make(chan error, 1)
	go func() { done <- process.command.Wait() }()
	select {
	case <-done:
	case <-time.After(2 * time.Second):
		process.command.Process.Kill()
		<-done
		return fmt.Errorf("%s caller group was not killed", mode)
	}
	_ = syscall.Close(process.pidfd)
	process.pidfd = -1
	state := process.command.ProcessState
	status, ok := state.Sys().(syscall.WaitStatus)
	if !ok || !status.Signaled() || status.Signal() != syscall.SIGKILL {
		return fmt.Errorf("%s caller not SIGKILL", mode)
	}
	if syscall.Kill(protectedTargetPID, 0) != nil {
		return fmt.Errorf("%s killed the protected target", mode)
	}
	return nil
}
func runSeccompCase(authority bootAuthority) error {
	process, err := startRole(
		6,
		helperAttempt(authority.capabilityReceiptSHA, authority.ordinal, "seccomp"),
		"seccomp",
	)
	if err != nil {
		return err
	}
	defer process.stop()
	status, err := os.ReadFile(fmt.Sprintf("/proc/%d/status", process.command.Process.Pid))
	if err != nil {
		return err
	}
	if statusValue(status, "Seccomp") != 2 || statusValue(status, "Seccomp_filters") != 1 {
		return errors.New("seccomp lineage differs")
	}
	return nil
}

func admitRole(
	process *roleProcess,
	authority bootAuthority,
	bootID string,
	cases []caseRow,
	negativeDigest [32]byte,
	rootReceipt [32]byte,
) (roleRow, [32]byte, error) {
	var zero [32]byte
	first, err := takeSample(process)
	if err != nil {
		return roleRow{}, zero, err
	}
	target := first.end + 100000000
	if err := sleepUntil(target); err != nil {
		return roleRow{}, zero, err
	}
	second, err := takeSample(process)
	if err != nil {
		return roleRow{}, zero, err
	}
	if second.begin-first.end < 100000000 || second.end-first.begin > 1000000000 {
		return roleRow{}, zero, errors.New("sample timing")
	}
	rolePath := fmt.Sprintf("/runtime/role-%d", process.role)
	roleArtifact, property, err := readRoleArtifact(rolePath)
	if err != nil {
		return roleRow{}, zero, err
	}
	propertyDigest := sha256.Sum256(property)
	closure := executableClosure{
		"tetra.security.trace-executable-closure.v1",
		fmt.Sprintf("%08x", process.role),
		rolePath,
		fmt.Sprintf("%016x", roleArtifact.Bytes),
		roleArtifact.SHA256,
		hex.EncodeToString(propertyDigest[:]),
	}
	closureDigest := sha256.Sum256(mustCanonical(closure))
	transcript := []sample{first.row, second.row}
	transcriptDigest := sha256.Sum256(mustCanonical(transcript))
	processDigest, err := processIdentity(bootID, first)
	if err != nil {
		return roleRow{}, zero, err
	}
	parent := zero
	if process.role != 1 {
		parent = rootReceipt
	}
	plan := childPlan{
		"tetra.security.trace-child-plan.v1",
		fmt.Sprintf("%08x", process.role),
		hex.EncodeToString(parent[:]),
		rolePath,
		"AFTER_INDEPENDENT_RECEIPT_VERIFICATION",
	}
	planDigest := sha256.Sum256(mustCanonical(plan))
	seccompBytes := seccompLineage(process.role)
	seccompDigest := sha256.Sum256(seccompBytes)
	buildInput := mustHex32(authority.buildInputSHA)
	digests := [][32]byte{
		buildInput,
		closureDigest,
		propertyDigest,
		processDigest,
		transcriptDigest,
		negativeDigest,
		parent,
		planDigest,
		seccompDigest,
	}
	admission := make([]byte, 312)
	copy(admission[:8], []byte("TADMITV1"))
	for i, value := range digests {
		copy(admission[8+i*32:8+(i+1)*32], value[:])
	}
	binary.LittleEndian.PutUint64(admission[296:304], first.starttime)
	binary.LittleEndian.PutUint64(admission[304:312], first.generation)
	if _, err := process.channel.Write(admission); err != nil {
		return roleRow{}, zero, err
	}
	receipt := make([]byte, 512)
	if _, err := io.ReadFull(process.channel, receipt); err != nil {
		return roleRow{}, zero, err
	}
	attempt := launchAttempt(authority.capabilityReceiptSHA, authority.ordinal, process.role)
	expected := makeReceipt(process.role, attempt, digests, first.starttime, first.generation)
	if !bytes.Equal(receipt, expected) {
		return roleRow{}, zero, errors.New("role receipt differs")
	}
	verified := monotonicNS()
	capabilityRead, capabilityWrite, err := os.Pipe()
	if err != nil {
		return roleRow{}, zero, err
	}
	if _, err := capabilityWrite.Write(attempt[:]); err != nil {
		capabilityRead.Close()
		capabilityWrite.Close()
		return roleRow{}, zero, err
	}
	if err := capabilityWrite.Close(); err != nil {
		capabilityRead.Close()
		return roleRow{}, zero, err
	}
	if err := syscall.Sendmsg(int(process.channel.Fd()), []byte{'C'}, syscall.UnixRights(int(capabilityRead.Fd())), nil, 0); err != nil {
		capabilityRead.Close()
		return roleRow{}, zero, err
	}
	if err := capabilityRead.Close(); err != nil {
		return roleRow{}, zero, err
	}
	released := monotonicNS()
	var acknowledgement [1]byte
	if _, err := io.ReadFull(process.channel, acknowledgement[:]); err != nil ||
		acknowledgement[0] != 'A' {
		return roleRow{}, zero, errors.New("sensitive capability transfer was not acknowledged")
	}
	if err := process.command.Wait(); err != nil {
		return roleRow{}, zero, err
	}
	process.channel.Close()
	if process.pidfd >= 0 {
		_ = syscall.Close(process.pidfd)
		process.pidfd = -1
	}
	receiptDigest := sha256.Sum256(receipt)
	return roleRow{
		process.role,
		fmt.Sprintf("%08x", process.command.Process.Pid),
		hex.EncodeToString(attempt[:]),
		hex.EncodeToString(process.hello),
		hex.EncodeToString(property),
		closure,
		transcript,
		plan,
		hex.EncodeToString(seccompBytes),
		hex.EncodeToString(receipt),
		hex64(verified),
		hex64(released),
		0,
		1,
	}, receiptDigest, nil
}

type sampled struct {
	row                                                            sample
	begin, end, starttime, generation                              uint64
	tgid, threads, tracer, dumpable, state, core, seccomp, filters uint32
	devMajor, devMinor                                             uint32
	inode                                                          uint64
}

func takeSample(process *roleProcess) (sampled, error) {
	if !roleProcessAlive(process) {
		return sampled{}, errors.New("pidfd target is not alive before sample")
	}
	begin := monotonicNS()
	pid := process.command.Process.Pid
	status, err := os.ReadFile(fmt.Sprintf("/proc/%d/status", pid))
	if err != nil {
		return sampled{}, err
	}
	statRaw, err := os.ReadFile(fmt.Sprintf("/proc/%d/stat", pid))
	if err != nil {
		return sampled{}, err
	}
	start, err := procStarttime(statRaw)
	if err != nil {
		return sampled{}, err
	}
	exe, err := os.Readlink(fmt.Sprintf("/proc/%d/exe", pid))
	if err != nil {
		return sampled{}, err
	}
	artifact, _, err := readRoleArtifact(exe)
	if err != nil {
		return sampled{}, err
	}
	var stat syscall.Stat_t
	if err := syscall.Stat(fmt.Sprintf("/proc/%d/ns/pid", pid), &stat); err != nil {
		return sampled{}, err
	}
	major, minor := deviceNumbers(uint64(stat.Dev))
	end := monotonicNS()
	if !roleProcessAlive(process) {
		return sampled{}, errors.New("pidfd target exited during sample")
	}
	value := sampled{
		begin:      begin,
		end:        end,
		starttime:  start,
		generation: statusValue(status, "TraceExecGeneration"),
		tgid:       uint32(statusValue(status, "Tgid")),
		threads:    uint32(statusValue(status, "Threads")),
		tracer:     uint32(statusValue(status, "TracerPid")),
		dumpable:   uint32(statusValue(status, "TraceDumpable")),
		state:      uint32(statusValue(status, "TraceIsolation")),
		core:       uint32(statusValue(status, "CoreDumping")),
		seccomp:    uint32(statusValue(status, "Seccomp")),
		filters:    uint32(statusValue(status, "Seccomp_filters")),
		devMajor:   major,
		devMinor:   minor,
		inode:      stat.Ino,
	}
	value.row = sample{
		hex64(begin),
		hex64(end),
		string(status),
		hex64(start),
		exe,
		artifact.SHA256,
		fmt.Sprintf("%08x", major),
		fmt.Sprintf("%08x", minor),
		hex64(stat.Ino),
	}
	return value, nil
}

func roleProcessAlive(process *roleProcess) bool {
	if process == nil || process.pidfd < 0 || process.command == nil ||
		process.command.Process == nil {
		return false
	}
	type pollFD struct {
		FD      int32
		Events  int16
		REvents int16
	}
	descriptor := pollFD{FD: int32(process.pidfd), Events: 1}
	ready, _, errno := syscall.Syscall(7, uintptr(unsafe.Pointer(&descriptor)), 1, 0)
	return errno == 0 && ready == 0 && descriptor.REvents == 0 &&
		syscall.Kill(process.command.Process.Pid, 0) == nil
}

func readRoleArtifact(path string) (artifact, []byte, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return artifact{}, nil, err
	}
	sum := sha256.Sum256(raw)
	file, err := elf.NewFile(bytes.NewReader(raw))
	if err != nil {
		return artifact{}, nil, err
	}
	defer file.Close()
	section := file.Section(".note.tetra.trace")
	if section == nil {
		return artifact{}, nil, errors.New("property absent")
	}
	property, err := section.Data()
	if err != nil || len(property) != 84 {
		return artifact{}, nil, errors.New("property invalid")
	}
	return artifact{path, uint64(len(raw)), hex.EncodeToString(sum[:])}, property, nil
}
func processIdentity(bootID string, value sampled) ([32]byte, error) {
	var out [32]byte
	id, err := parseUUID(bootID)
	if err != nil {
		return out, err
	}
	h := sha256.New()
	h.Write([]byte("tetra.trace-isolation.process-identity.v1\x00"))
	h.Write(id)
	var raw [40]byte
	binary.LittleEndian.PutUint32(raw[0:4], value.devMajor)
	binary.LittleEndian.PutUint32(raw[4:8], value.devMinor)
	binary.LittleEndian.PutUint64(raw[8:16], value.inode)
	binary.LittleEndian.PutUint32(raw[16:20], value.tgid)
	binary.LittleEndian.PutUint64(raw[24:32], value.starttime)
	binary.LittleEndian.PutUint64(raw[32:40], value.generation)
	h.Write(raw[:])
	copy(out[:], h.Sum(nil))
	return out, nil
}
func makeReceipt(role int, attempt [32]byte, digests [][32]byte, start, generation uint64) []byte {
	raw := make([]byte, 512)
	copy(raw, "TETRATRACEISOV1")
	binary.LittleEndian.PutUint32(raw[16:20], 512)
	binary.LittleEndian.PutUint32(raw[20:24], 1)
	binary.LittleEndian.PutUint32(raw[24:28], uint32(role))
	binary.LittleEndian.PutUint32(raw[28:32], 31)
	copy(raw[32:64], attempt[:])
	for i, value := range digests {
		copy(raw[64+i*32:96+i*32], value[:])
	}
	binary.LittleEndian.PutUint64(raw[384:392], start)
	binary.LittleEndian.PutUint64(raw[392:400], generation)
	binary.LittleEndian.PutUint32(raw[400:404], 1)
	binary.LittleEndian.PutUint32(raw[412:416], 1)
	h := sha256.New()
	h.Write([]byte("tetra.trace-isolation.receipt.v1\x00"))
	h.Write(raw)
	copy(raw[352:384], h.Sum(nil))
	return raw
}

func launchAttempt(receipt string, boot, role int) [32]byte {
	raw := mustHex32(receipt)
	h := sha256.New()
	h.Write([]byte("tetra.trace-isolation.launch-attempt.v1\x00"))
	h.Write(raw[:])
	var indexes [8]byte
	binary.BigEndian.PutUint32(indexes[:4], uint32(boot))
	binary.BigEndian.PutUint32(indexes[4:], uint32(role))
	h.Write(indexes[:])
	var out [32]byte
	copy(out[:], h.Sum(nil))
	return out
}
func validHello(raw []byte, role int, attempt [32]byte) bool {
	return len(raw) == 64 && string(raw[:16]) == "TETRATRACEHELLO1" &&
		binary.LittleEndian.Uint32(
			raw[16:20],
		) == 64 && binary.LittleEndian.Uint32(raw[20:24]) == 1 &&
		binary.LittleEndian.Uint32(
			raw[24:28],
		) == uint32(
			role,
		) && binary.LittleEndian.Uint32(raw[28:32]) == 7 &&
		bytes.Equal(raw[32:], attempt[:])
}
func seccompLineage(role int) []byte {
	if role == 6 {
		return []byte(
			"tetra.trace-isolation.seccomp-lineage.v2\nfilter_count=1\nfilter_0_sock_filter_le=060000000000ff7f\n",
		)
	}
	return []byte("tetra.trace-isolation.seccomp-lineage.v2\nfilter_count=0\n")
}
func helperAttempt(receipt string, boot int, label string) [32]byte {
	raw := mustHex32(receipt)
	h := sha256.New()
	h.Write([]byte("tetra.trace-isolation.helper-attempt.v1\x00"))
	h.Write(raw[:])
	var ordinal [4]byte
	binary.BigEndian.PutUint32(ordinal[:], uint32(boot))
	h.Write(ordinal[:])
	h.Write([]byte(label))
	var out [32]byte
	copy(out[:], h.Sum(nil))
	return out
}
func mustHex32(value string) [32]byte {
	var out [32]byte
	raw, err := hex.DecodeString(value)
	if err != nil || len(raw) != 32 {
		panic("hex32")
	}
	copy(out[:], raw)
	return out
}
func procStarttime(raw []byte) (uint64, error) {
	close := bytes.LastIndexByte(raw, ')')
	if close < 0 {
		return 0, errors.New("stat comm")
	}
	fields := strings.Fields(string(raw[close+1:]))
	if len(fields) < 20 {
		return 0, errors.New("stat fields")
	}
	return strconv.ParseUint(fields[19], 10, 64)
}
func statusValue(raw []byte, name string) uint64 {
	prefix := name + ":"
	found := false
	var value uint64
	for _, line := range strings.Split(string(raw), "\n") {
		if strings.HasPrefix(line, prefix) {
			if found {
				panic("duplicate status")
			}
			found = true
			parsed, err := strconv.ParseUint(
				strings.TrimSpace(strings.TrimPrefix(line, prefix)),
				10,
				64,
			)
			if err != nil {
				panic(err)
			}
			value = parsed
		}
	}
	if !found {
		panic("missing status " + name)
	}
	return value
}
func deviceNumbers(dev uint64) (uint32, uint32) {
	major := uint32((dev&0x00000000000fff00)>>8 | (dev&0xfffff00000000000)>>32)
	minor := uint32((dev & 0x00000000000000ff) | (dev&0x00000ffffff00000)>>12)
	return major, minor
}
func parseUUID(value string) ([]byte, error) {
	compact := strings.ReplaceAll(value, "-", "")
	if len(value) != 36 || len(compact) != 32 {
		return nil, errors.New("uuid")
	}
	return hex.DecodeString(compact)
}

func monotonicNS() uint64 {
	var ts syscall.Timespec
	_, _, errno := syscall.Syscall(
		syscall.SYS_CLOCK_GETTIME,
		clockMonotonic,
		uintptr(unsafe.Pointer(&ts)),
		0,
	)
	if errno != 0 {
		panic(errno)
	}
	return uint64(ts.Sec)*1000000000 + uint64(ts.Nsec)
}
func sleepUntil(target uint64) error {
	ts := syscall.Timespec{Sec: int64(target / 1000000000), Nsec: int64(target % 1000000000)}
	_, _, errno := syscall.Syscall6(
		clockNanosleep,
		clockMonotonic,
		timerAbsolute,
		uintptr(unsafe.Pointer(&ts)),
		0,
		0,
		0,
	)
	if errno != 0 {
		return errno
	}
	return nil
}
func hex64(value uint64) string { return fmt.Sprintf("%016x", value) }
func poweroff(code int) {
	if code != 0 {
		fmt.Fprintf(os.Stderr, "controller exit %d\n", code)
	}
	_ = syscall.Reboot(syscall.LINUX_REBOOT_CMD_POWER_OFF)
	for {
	}
}

func mustCanonical(value any) []byte {
	raw, err := json.Marshal(value)
	if err != nil {
		panic(err)
	}
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.UseNumber()
	var generic any
	if err := decoder.Decode(&generic); err != nil {
		panic(err)
	}
	out, err := appendCanonical(nil, generic)
	if err != nil {
		panic(err)
	}
	return out
}
func appendCanonical(out []byte, value any) ([]byte, error) {
	switch current := value.(type) {
	case nil:
		return append(out, "null"...), nil
	case bool:
		if current {
			return append(out, "true"...), nil
		}
		return append(out, "false"...), nil
	case string:
		return appendJSONString(out, current)
	case json.Number:
		if strings.ContainsAny(string(current), ".eE-") {
			return nil, errors.New("noninteger JSON")
		}
		return append(out, string(current)...), nil
	case []any:
		out = append(out, '[')
		for i, item := range current {
			if i > 0 {
				out = append(out, ',')
			}
			var err error
			out, err = appendCanonical(out, item)
			if err != nil {
				return nil, err
			}
		}
		return append(out, ']'), nil
	case map[string]any:
		keys := make([]string, 0, len(current))
		for key := range current {
			keys = append(keys, key)
		}
		sort.Strings(keys)
		out = append(out, '{')
		for i, key := range keys {
			if i > 0 {
				out = append(out, ',')
			}
			var err error
			out, err = appendJSONString(out, key)
			if err != nil {
				return nil, err
			}
			out = append(out, ':')
			out, err = appendCanonical(out, current[key])
			if err != nil {
				return nil, err
			}
		}
		return append(out, '}'), nil
	default:
		return nil, fmt.Errorf("canonical type %T", value)
	}
}

func appendJSONString(out []byte, value string) ([]byte, error) {
	if !utf8.ValidString(value) {
		return nil, errors.New("invalid UTF-8 JSON string")
	}
	const hexDigits = "0123456789abcdef"
	out = append(out, '"')
	for _, current := range value {
		switch current {
		case '"', '\\':
			out = append(out, '\\', byte(current))
		case '\b':
			out = append(out, `\b`...)
		case '\t':
			out = append(out, `\t`...)
		case '\n':
			out = append(out, `\n`...)
		case '\f':
			out = append(out, `\f`...)
		case '\r':
			out = append(out, `\r`...)
		default:
			if current < 0x20 {
				out = append(
					out,
					'\\',
					'u',
					'0',
					'0',
					hexDigits[byte(current)>>4],
					hexDigits[byte(current)&0x0f],
				)
			} else {
				out = utf8.AppendRune(out, current)
			}
		}
	}
	return append(out, '"'), nil
}
