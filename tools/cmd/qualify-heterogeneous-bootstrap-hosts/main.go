package main

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"math/big"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"tetra_language/internal/strictjson"
	"tetra_language/tools/internal/nativebootstrapcapture"
)

const (
	contractLimit  = int64(nativebootstrapcapture.MaxContractBytes)
	instructionCap = uint64(17_592_186_044_416)
	minimumRate    = uint64(4_525_000)
	wallSeconds    = uint64(3_888_000)
	guestBytes     = uint64(8_589_934_592)
	outputBytes    = uint64(68_719_476_736)
	physicalRAMMin = uint64(17_179_869_184)
	memoryMax      = uint64(12_884_901_888)
	memoryHigh     = uint64(11_811_160_064)
	capabilityID   = "CAP-NATIVE-BOOTSTRAP-HOST-PAIR-V1"
	capabilityKind = "native-bootstrap-host-pair-v1"
	machineID      = "TETRA_DETERMINISTIC_MACHINE_V1"
)

var capabilityBindingKeys = []string{
	"intel-machine-id", "intel-tpm-quote", "intel-kernel", "qemu-root",
	"intel-backing-root", "amd-machine-id", "amd-tpm-quote", "amd-kernel",
	"bochs-root", "amd-backing-root", "independence-proof", "lease-pair",
}

type capabilityReceipt struct {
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

type hostProfile struct {
	Schema                string               `json:"schema"`
	ProfileID             string               `json:"profile_id"`
	SiteID                string               `json:"site_id"`
	CPU                   cpuProfile           `json:"cpu"`
	PhysicalRAMMin        uint64               `json:"physical_ram_min"`
	TPM                   tpmProfile           `json:"tpm"`
	IOMMU                 string               `json:"iommu"`
	MeasuredBoot          measuredBootProfile  `json:"measured_boot"`
	Isolation             isolationProfile     `json:"isolation"`
	VMM                   vmmProfile           `json:"vmm"`
	Machine               deterministicMachine `json:"machine"`
	Campaign              campaignProfile      `json:"campaign"`
	CapabilityBindingKeys []string             `json:"capability_binding_keys"`
	CrossSiteIndependence independenceProfile  `json:"cross_site_independence"`
}

type cpuProfile struct {
	Vendor             string `json:"vendor"`
	Family             int    `json:"family"`
	Model              int    `json:"model"`
	HypervisorCPUIDBit bool   `json:"hypervisor_cpuid_bit"`
}

type tpmProfile struct {
	Version       string `json:"version"`
	MeasuredBoot  bool   `json:"measured_boot"`
	CASNonceQuote bool   `json:"cas_nonce_quote"`
	FreshQuote    bool   `json:"fresh_quote"`
}

type measuredBootProfile struct {
	Kernel            string `json:"kernel"`
	KernelConfig      string `json:"kernel_config"`
	KernelRecipe      string `json:"kernel_recipe"`
	BuilderRoot       string `json:"builder_root"`
	BootPCRs          string `json:"boot_pcrs"`
	Initramfs         string `json:"initramfs"`
	HarnessSource     string `json:"harness_source"`
	HarnessExecutable string `json:"harness_executable"`
	SyscallTrace      string `json:"syscall_trace"`
	SignerChain       string `json:"signer_chain"`
	Launcher          string `json:"launcher"`
}

type isolationProfile struct {
	NetworkAbsent    bool   `json:"network_absent"`
	SwapAbsent       bool   `json:"swap_absent"`
	ZRAMAbsent       bool   `json:"zram_absent"`
	ZSwapEnabled     bool   `json:"zswap_enabled"`
	OvercommitMemory int    `json:"overcommit_memory"`
	OvercommitRatio  int    `json:"overcommit_ratio"`
	OvercommitKBytes int    `json:"overcommit_kbytes"`
	MemoryMax        uint64 `json:"memory_max"`
	MemoryHigh       uint64 `json:"memory_high"`
	MemorySwapMax    uint64 `json:"memory_swap_max"`
	MemoryOOMGroup   bool   `json:"memory_oom_group"`
	PIDsMax          uint64 `json:"pids_max"`
	ZeroMemoryEvents bool   `json:"zero_memory_events"`
}

type sourceArchive struct {
	SourceID string  `json:"source_id"`
	URL      string  `json:"url"`
	Bytes    *uint64 `json:"bytes"`
	SHA256   *string `json:"sha256"`
}

type patchBinding struct {
	Path   string `json:"path"`
	SHA256 string `json:"sha256"`
}

type vmmProfile struct {
	Backend              string        `json:"backend"`
	Version              string        `json:"version"`
	ExecutionCore        string        `json:"execution_core"`
	HardwareAcceleration bool          `json:"hardware_acceleration"`
	SourceArchive        sourceArchive `json:"source_archive"`
	Patch                patchBinding  `json:"patch"`
}

type deterministicMachine struct {
	Schema         string            `json:"schema"`
	MachineID      string            `json:"machine_id"`
	CPU            machineCPU        `json:"cpu"`
	Memory         machineMemory     `json:"memory"`
	Storage        machineStorage    `json:"storage"`
	Devices        machineDevices    `json:"devices"`
	Time           machineTime       `json:"time"`
	Randomness     machineRandomness `json:"randomness"`
	Execution      machineExecution  `json:"execution"`
	ResourceLimits machineLimits     `json:"resource_limits"`
}

type machineCPU struct {
	VendorID               string `json:"vendor_id"`
	ArchitectureLevel      string `json:"architecture_level"`
	VCPUs                  int    `json:"vcpus"`
	Sockets                int    `json:"sockets"`
	Cores                  int    `json:"cores"`
	Threads                int    `json:"threads"`
	OSXSAVE                bool   `json:"osxsave"`
	AVX                    bool   `json:"avx"`
	HostFeaturePassthrough bool   `json:"host_feature_passthrough"`
	UnknownLeafPolicy      string `json:"unknown_leaf_policy"`
	XCR0                   uint64 `json:"xcr0"`
}

type machineMemory struct {
	GuestBytes uint64 `json:"guest_bytes"`
	Hotplug    bool   `json:"hotplug"`
}
type machineStorage struct {
	Bus        string `json:"bus"`
	SourceDisk string `json:"source_disk"`
	OutputDisk string `json:"output_disk"`
}
type machineDevices struct {
	SerialConsole bool `json:"serial_console"`
	RTC           bool `json:"rtc"`
	HPET          bool `json:"hpet"`
	Network       bool `json:"network"`
	USB           bool `json:"usb"`
	Audio         bool `json:"audio"`
	Graphics      bool `json:"graphics"`
	Entropy       bool `json:"entropy"`
	Hotplug       bool `json:"hotplug"`
}
type machineTime struct {
	TSC           string `json:"tsc"`
	ClockSyscalls string `json:"clock_syscalls"`
	VDSOClockPage bool   `json:"vdso_clock_page"`
}
type machineRandomness struct {
	RDRAND        string `json:"rdrand"`
	RDSEED        string `json:"rdseed"`
	GetRandom     string `json:"getrandom"`
	RandomDevices string `json:"random_devices"`
}
type machineExecution struct {
	Nonpromoting         bool   `json:"nonpromoting"`
	CheckpointPolicy     string `json:"checkpoint_policy"`
	UnmanifestedAccess   string `json:"unmanifested_access"`
	NondeterministicExit string `json:"nondeterministic_exit"`
}
type machineLimits struct {
	InstructionCap uint64 `json:"instruction_cap"`
	MinimumRate    uint64 `json:"minimum_rate"`
	WallSeconds    uint64 `json:"wall_seconds"`
	OutputBytes    uint64 `json:"output_bytes"`
	Jobs           int    `json:"jobs"`
}

type campaignProfile struct {
	Seeds           []string `json:"seeds"`
	Nonpromoting    bool     `json:"nonpromoting"`
	DestroyOutput   bool     `json:"destroy_output"`
	CrossCellCache  bool     `json:"cross_cell_cache"`
	BaseCut         string   `json:"base_cut"`
	GoSuffix        string   `json:"go_suffix"`
	Jobs            int      `json:"jobs"`
	TaskWallSeconds uint64   `json:"task_wall_seconds"`
}

type independenceProfile struct {
	CPUVendor             string `json:"cpu_vendor"`
	TPMEK                 string `json:"tpm_ek"`
	KernelBuilder         string `json:"kernel_builder"`
	HarnessBuilder        string `json:"harness_builder"`
	HarnessImplementation string `json:"harness_implementation"`
	VMMCore               string `json:"vmm_core"`
	Storage               string `json:"storage"`
	BackingRoot           string `json:"backing_root"`
}

type harnessRequest struct {
	Schema                  string `json:"schema"`
	ProfilePath             string `json:"profile_path"`
	ProfileSHA256           string `json:"profile_sha256"`
	CapabilityReceiptPath   string `json:"capability_receipt_path"`
	CapabilityReceiptSHA256 string `json:"capability_receipt_sha256"`
	SourceCASRoot           string `json:"source_cas_root"`
	SourceLockPath          string `json:"source_lock_path"`
	SourceLockSHA256        string `json:"source_lock_sha256"`
	SourceCASReceiptPath    string `json:"source_cas_receipt_path"`
	SourceCASReceiptSHA256  string `json:"source_cas_receipt_sha256"`
	AuthorityPath           string `json:"authority_path"`
	AuthoritySHA256         string `json:"authority_sha256"`
	RecipeID                string `json:"recipe_id"`
	PatchPath               string `json:"patch_path"`
	PatchSHA256             string `json:"patch_sha256"`
	MachineID               string `json:"machine_id"`
	Backend                 string `json:"backend"`
	Seed                    string `json:"seed"`
	InstructionCap          uint64 `json:"instruction_cap"`
	MinimumRate             uint64 `json:"minimum_rate"`
	WallSeconds             uint64 `json:"wall_seconds"`
	GuestBytes              uint64 `json:"guest_bytes"`
	OutputBytes             uint64 `json:"output_bytes"`
	Jobs                    int    `json:"jobs"`
	Nonpromoting            bool   `json:"nonpromoting"`
	DestroyOutput           bool   `json:"destroy_output"`
}

type memoryEvents struct {
	High         uint64 `json:"high"`
	Max          uint64 `json:"max"`
	OOM          uint64 `json:"oom"`
	OOMKill      uint64 `json:"oom_kill"`
	OOMGroupKill uint64 `json:"oom_group_kill"`
}
type suffixResult struct {
	MaintainedBootstrapBuilt bool   `json:"maintained_bootstrap_built"`
	DistTestsPassed          bool   `json:"dist_tests_passed"`
	HelloPassed              bool   `json:"hello_passed"`
	HelloStdout              string `json:"hello_stdout"`
	Go11713Built             bool   `json:"go_1_17_13_built"`
	StdCmdTestsPassed        bool   `json:"std_cmd_tests_passed"`
	Go11713HelloPassed       bool   `json:"go_1_17_13_hello_passed"`
}

type qualificationReceipt struct {
	Schema                  string       `json:"schema"`
	CapabilityReceiptSHA256 string       `json:"capability_receipt_sha256"`
	LeaseID                 string       `json:"lease_id"`
	AttemptID               string       `json:"attempt_id"`
	ProfileID               string       `json:"profile_id"`
	ProfileSHA256           string       `json:"profile_sha256"`
	SiteID                  string       `json:"site_id"`
	Backend                 string       `json:"backend"`
	Seed                    string       `json:"seed"`
	MachineID               string       `json:"machine_id"`
	InstructionCount        uint64       `json:"instruction_count"`
	HostNanoseconds         uint64       `json:"host_nanoseconds"`
	IntegerRate             uint64       `json:"integer_rate"`
	GuestPeakRSS            uint64       `json:"guest_peak_rss"`
	CgroupMemoryPeak        uint64       `json:"cgroup_memory_peak"`
	PageCacheCharge         uint64       `json:"page_cache_charge"`
	MemoryEvents            memoryEvents `json:"memory_events"`
	OutputBytes             uint64       `json:"output_bytes"`
	ExitStatus              int          `json:"exit_status"`
	BaseCutComplete         bool         `json:"base_cut_complete"`
	Suffix                  suffixResult `json:"suffix"`
	TranscriptRootSHA256    string       `json:"transcript_root_sha256"`
	NonpromotingTreeSHA256  string       `json:"nonpromoting_tree_sha256"`
	IndependentDecodeAgrees bool         `json:"independent_decode_agrees"`
	OutputDestroyed         bool         `json:"output_destroyed"`
	CacheDestroyed          bool         `json:"cache_destroyed"`
	Nonpromoting            bool         `json:"nonpromoting"`
	Fixture                 bool         `json:"fixture"`
}

type limitedBuffer struct {
	bytes.Buffer
	limit int
}

func (b *limitedBuffer) Write(p []byte) (int, error) {
	if b.Len()+len(p) > b.limit {
		return 0, fmt.Errorf("HARNESS_OUTPUT_LIMIT_EXCEEDED")
	}
	return b.Buffer.Write(p)
}

func digestFile(path string) (string, error) {
	f, err := openRegularNoSymlink(path)
	if err != nil {
		return "", err
	}
	defer f.Close()
	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return "", err
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}

func openRegularNoSymlink(path string) (*os.File, error) {
	clean, err := filepath.Abs(path)
	if err != nil {
		return nil, err
	}
	for current := clean; ; current = filepath.Dir(current) {
		info, statErr := os.Lstat(current)
		if statErr != nil {
			return nil, statErr
		}
		if info.Mode()&os.ModeSymlink != 0 {
			return nil, fmt.Errorf("SYMLINK_PATH_REJECTED: %s", current)
		}
		parent := filepath.Dir(current)
		if parent == current {
			break
		}
	}
	info, err := os.Lstat(clean)
	if err != nil {
		return nil, err
	}
	if !info.Mode().IsRegular() {
		return nil, fmt.Errorf("REGULAR_FILE_REQUIRED: %s", clean)
	}
	return os.Open(clean)
}

func requireDirectoryNoSymlink(path string) (string, error) {
	clean, err := filepath.Abs(path)
	if err != nil {
		return "", err
	}
	for current := clean; ; current = filepath.Dir(current) {
		info, statErr := os.Lstat(current)
		if statErr != nil {
			return "", statErr
		}
		if info.Mode()&os.ModeSymlink != 0 {
			return "", fmt.Errorf("SYMLINK_PATH_REJECTED: %s", current)
		}
		if current == clean && !info.IsDir() {
			return "", fmt.Errorf("DIRECTORY_REQUIRED: %s", clean)
		}
		parent := filepath.Dir(current)
		if parent == current {
			break
		}
	}
	return clean, nil
}

func capabilityDigest(receipt capabilityReceipt) (string, error) {
	receipt.ReceiptSHA256 = ""
	payload, err := json.Marshal(receipt)
	if err != nil {
		return "", err
	}
	h := sha256.New()
	h.Write([]byte("tetra.external-capability-receipt.v1\x00"))
	h.Write(payload)
	return hex.EncodeToString(h.Sum(nil)), nil
}

func validateCapability(receipt capabilityReceipt, now time.Time) error {
	if receipt.Schema != "tetra.external-capability-receipt.v1" || receipt.CapabilityID != capabilityID || receipt.Profile != capabilityKind {
		return fmt.Errorf("CAPABILITY_PROFILE_MISMATCH")
	}
	if receipt.Fixture || !receipt.SingleAttempt || receipt.LeaseID == "" || receipt.AttemptID == "" {
		return fmt.Errorf("CAPABILITY_PROFILE_MISMATCH")
	}
	if len(receipt.CredentialNames) != 0 || len(receipt.AuthorizationClasses) != 1 || receipt.AuthorizationClasses[0] != "external-compute-lease" {
		return fmt.Errorf("CAPABILITY_AUTHORIZATION_MISMATCH")
	}
	issued, err := time.Parse(time.RFC3339, receipt.IssuedAt)
	if err != nil {
		return fmt.Errorf("CAPABILITY_TIME_INVALID")
	}
	expires, err := time.Parse(time.RFC3339, receipt.ExpiresAt)
	if err != nil || !expires.After(issued) || now.Before(issued) || !now.Before(expires) {
		return fmt.Errorf("CAPABILITY_EXPIRED")
	}
	if len(receipt.Binding) != len(capabilityBindingKeys) {
		return fmt.Errorf("CAPABILITY_BINDING_MISMATCH")
	}
	for _, key := range capabilityBindingKeys {
		if strings.TrimSpace(receipt.Binding[key]) == "" {
			return fmt.Errorf("CAPABILITY_BINDING_MISSING: %s", key)
		}
	}
	if receipt.Binding["intel-machine-id"] == receipt.Binding["amd-machine-id"] ||
		receipt.Binding["intel-tpm-quote"] == receipt.Binding["amd-tpm-quote"] ||
		receipt.Binding["intel-kernel"] == receipt.Binding["amd-kernel"] ||
		receipt.Binding["qemu-root"] == receipt.Binding["bochs-root"] ||
		receipt.Binding["intel-backing-root"] == receipt.Binding["amd-backing-root"] {
		return fmt.Errorf("BOOTSTRAP_HOSTS_NOT_HETEROGENEOUS")
	}
	digest, err := capabilityDigest(receipt)
	if err != nil || digest != receipt.ReceiptSHA256 {
		return fmt.Errorf("CAPABILITY_RECEIPT_DIGEST_MISMATCH")
	}
	return nil
}

func validateProfile(profile hostProfile, requested string) error {
	if profile.Schema != "tetra.release.heterogeneous-bootstrap-host-profile.v1" || profile.ProfileID != requested || profile.PhysicalRAMMin != physicalRAMMin || profile.IOMMU != "enabled" {
		return fmt.Errorf("HOST_PROFILE_INVALID")
	}
	if profile.CPU.HypervisorCPUIDBit || !profile.TPM.MeasuredBoot || !profile.TPM.CASNonceQuote || !profile.TPM.FreshQuote || profile.TPM.Version != "2.0" {
		return fmt.Errorf("HOST_PROFILE_ATTESTATION_INVALID")
	}
	boot := profile.MeasuredBoot
	if boot.Kernel != "required-distinct-digest" || boot.KernelConfig != "required-distinct-digest" || boot.KernelRecipe != "required-distinct-digest" || boot.BuilderRoot != "required-distinct-nonseed-ancestry" || boot.BootPCRs != "required" || boot.Initramfs != "required-distinct-digest" || boot.HarnessSource != "required-distinct-digest" || boot.HarnessExecutable != "required-distinct-digest" || boot.SyscallTrace != "required" || boot.SignerChain != "required-distinct-trust-root" {
		return fmt.Errorf("HOST_MEASURED_BOOT_PROFILE_INVALID")
	}
	if requested == "intel-qemu" {
		if profile.SiteID != "HOST_I" || profile.CPU.Vendor != "GenuineIntel" || profile.CPU.Family != 6 || profile.CPU.Model != 190 || profile.VMM.Backend != "qemu-tcg-11.0.2" || profile.VMM.Version != "11.0.2" || profile.VMM.ExecutionCore != "TCG" || profile.MeasuredBoot.Launcher != "BOOTSTRAP_LAUNCHER_ASM_V1" {
			return fmt.Errorf("HOST_PROFILE_INTEL_INVALID")
		}
		if profile.VMM.SourceArchive.SourceID != "SL-QEMU-11_0_2" || profile.VMM.SourceArchive.URL != "https://download.qemu.org/qemu-11.0.2.tar.xz" || profile.VMM.SourceArchive.Bytes == nil || *profile.VMM.SourceArchive.Bytes != 141_403_712 || profile.VMM.SourceArchive.SHA256 == nil || *profile.VMM.SourceArchive.SHA256 != "3745f6ea88e2e87fe0dc838b2b1d4e0a770bf48e01a1d5a186842a1fff76ccf5" || profile.VMM.Patch.Path != "tools/native-bootstrap/patches/qemu/0001-bootstrap-deterministic-machine-v1.patch" {
			return fmt.Errorf("HOST_PROFILE_QEMU_SOURCE_INVALID")
		}
	} else if requested == "amd-bochs" {
		if profile.SiteID != "HOST_A" || profile.CPU.Vendor != "AuthenticAMD" || profile.CPU.Family != 25 || profile.CPU.Model != 97 || profile.VMM.Backend != "bochs-3.0" || profile.VMM.Version != "3.0" || profile.VMM.ExecutionCore != "interpreter" || profile.MeasuredBoot.Launcher != "BOOTSTRAP_LAUNCHER_C_V1" {
			return fmt.Errorf("HOST_PROFILE_AMD_INVALID")
		}
		if profile.VMM.SourceArchive.SourceID != "SL-BOCHS-3_0" || profile.VMM.SourceArchive.URL != "https://downloads.sourceforge.net/project/bochs/bochs/3.0/bochs-3.0.tar.gz" || profile.VMM.SourceArchive.Bytes == nil || *profile.VMM.SourceArchive.Bytes != 5_680_930 || profile.VMM.SourceArchive.SHA256 == nil || *profile.VMM.SourceArchive.SHA256 != "cb6f542b51f35a2cc9206b2a980db5602b7cd1b7cf2e4ed4f116acd5507781aa" || profile.VMM.Patch.Path != "tools/native-bootstrap/patches/bochs/0001-bootstrap-deterministic-machine-v1.patch" {
			return fmt.Errorf("HOST_PROFILE_BOCHS_SOURCE_INVALID")
		}
	} else {
		return fmt.Errorf("HOST_PROFILE_UNKNOWN")
	}
	if profile.VMM.HardwareAcceleration {
		return fmt.Errorf("HARDWARE_ACCELERATION_FORBIDDEN")
	}
	iso := profile.Isolation
	if !iso.NetworkAbsent || !iso.SwapAbsent || !iso.ZRAMAbsent || iso.ZSwapEnabled || iso.OvercommitMemory != 2 || iso.OvercommitRatio != 100 || iso.OvercommitKBytes != 0 || iso.MemoryMax != memoryMax || iso.MemoryHigh != memoryHigh || iso.MemorySwapMax != 0 || !iso.MemoryOOMGroup || iso.PIDsMax != 64 || !iso.ZeroMemoryEvents {
		return fmt.Errorf("HOST_ISOLATION_INVALID")
	}
	m := profile.Machine
	if m.Schema != "tetra.release.deterministic-bootstrap-machine.v1" || m.MachineID != machineID || m.CPU.VendorID != "TetraV1CPU" || m.CPU.ArchitectureLevel != "x86-64-v2" || m.CPU.VCPUs != 1 || m.CPU.Sockets != 1 || m.CPU.Cores != 1 || m.CPU.Threads != 1 || m.CPU.OSXSAVE || m.CPU.AVX || m.CPU.HostFeaturePassthrough || m.CPU.UnknownLeafPolicy != "terminate" || m.CPU.XCR0 != 3 {
		return fmt.Errorf("MACHINE_CPU_INVALID")
	}
	if m.Memory.GuestBytes != guestBytes || m.Memory.Hotplug || m.Storage.Bus != "ide" || m.Storage.SourceDisk != "read-only" || m.Storage.OutputDisk != "fresh-private" {
		return fmt.Errorf("MACHINE_MEMORY_OR_STORAGE_INVALID")
	}
	if !m.Devices.SerialConsole || m.Devices.RTC || m.Devices.HPET || m.Devices.Network || m.Devices.USB || m.Devices.Audio || m.Devices.Graphics || m.Devices.Entropy || m.Devices.Hotplug {
		return fmt.Errorf("MACHINE_DEVICE_SET_INVALID")
	}
	if m.Time.TSC != "command-read-ordinal" || m.Time.ClockSyscalls != "deny-and-trace" || m.Time.VDSOClockPage || m.Randomness.RDRAND != "deterministic-failure-zero-destination" || m.Randomness.RDSEED != "deterministic-failure-zero-destination" || m.Randomness.GetRandom != "deny-and-trace" || m.Randomness.RandomDevices != "deny-and-trace" {
		return fmt.Errorf("MACHINE_NONDETERMINISM_INVALID")
	}
	if !m.Execution.Nonpromoting || m.Execution.CheckpointPolicy != "declared-command-boundaries-with-adjacent-event-root-replay" || m.Execution.UnmanifestedAccess != "terminate" || m.Execution.NondeterministicExit != "terminate" {
		return fmt.Errorf("MACHINE_EXECUTION_POLICY_INVALID")
	}
	if m.ResourceLimits.InstructionCap != instructionCap || m.ResourceLimits.MinimumRate != minimumRate || m.ResourceLimits.WallSeconds != wallSeconds || m.ResourceLimits.OutputBytes != outputBytes || m.ResourceLimits.Jobs != 1 {
		return fmt.Errorf("MACHINE_RESOURCE_LIMIT_INVALID")
	}
	if !equalStrings(profile.CapabilityBindingKeys, capabilityBindingKeys) {
		return fmt.Errorf("CAPABILITY_BINDING_KEYS_INVALID")
	}
	independence := profile.CrossSiteIndependence
	if independence.CPUVendor != "distinct" || independence.TPMEK != "distinct" || independence.KernelBuilder != "distinct" || independence.HarnessBuilder != "distinct" || independence.HarnessImplementation != "distinct" || independence.VMMCore != "source-disjoint" || independence.Storage != "distinct" || independence.BackingRoot != "distinct" {
		return fmt.Errorf("CROSS_SITE_INDEPENDENCE_INVALID")
	}
	if !profile.Campaign.Nonpromoting || !profile.Campaign.DestroyOutput || profile.Campaign.CrossCellCache || !equalStrings(profile.Campaign.Seeds, []string{"a", "b"}) || profile.Campaign.Jobs != 1 || profile.Campaign.TaskWallSeconds != 15_552_000 {
		return fmt.Errorf("CAMPAIGN_POLICY_INVALID")
	}
	if profile.Campaign.BaseCut != "BOOTSTRAP_CONVERGENCE_CAPSULE_V1:GCC-10.5.0" || profile.Campaign.GoSuffix != "GO_BOOTSTRAP_REHEARSAL_SUFFIX_V1:20260507+go1.17.13" {
		return fmt.Errorf("CAMPAIGN_CUT_INVALID")
	}
	patchDigest, err := digestFile(profile.VMM.Patch.Path)
	if err != nil || patchDigest != profile.VMM.Patch.SHA256 {
		return fmt.Errorf("VMM_PATCH_BINDING_INVALID")
	}
	return nil
}

func exactRate(instructions, nanoseconds uint64) (uint64, error) {
	if nanoseconds == 0 {
		return 0, fmt.Errorf("HOST_DURATION_INVALID")
	}
	n := new(big.Int).SetUint64(instructions)
	n.Mul(n, big.NewInt(1_000_000_000))
	n.Div(n, new(big.Int).SetUint64(nanoseconds))
	if !n.IsUint64() {
		return 0, fmt.Errorf("RATE_OVERFLOW")
	}
	return n.Uint64(), nil
}

func validSHA256(value string) bool {
	if len(value) != 64 {
		return false
	}
	_, err := hex.DecodeString(value)
	return err == nil && value == strings.ToLower(value)
}

func validateQualification(receipt qualificationReceipt, profile hostProfile, capability capabilityReceipt, profileDigest, seed string) error {
	if receipt.Schema != "tetra.release.bootstrap-vmm-feasibility.v1" || receipt.ProfileID != profile.ProfileID || receipt.ProfileSHA256 != profileDigest || receipt.SiteID != profile.SiteID || receipt.Backend != profile.VMM.Backend || receipt.Seed != seed || receipt.MachineID != machineID {
		return fmt.Errorf("QUALIFICATION_CONTEXT_MISMATCH")
	}
	if receipt.CapabilityReceiptSHA256 != capability.ReceiptSHA256 || receipt.LeaseID != capability.LeaseID || receipt.AttemptID != capability.AttemptID {
		return fmt.Errorf("QUALIFICATION_CAPABILITY_MISMATCH")
	}
	if receipt.Fixture || !receipt.Nonpromoting || receipt.ExitStatus != 0 || !receipt.BaseCutComplete || !receipt.IndependentDecodeAgrees || !receipt.OutputDestroyed || !receipt.CacheDestroyed {
		return fmt.Errorf("CAPSULE_GO_BOOTSTRAP_UNSUPPORTED")
	}
	if receipt.InstructionCount > instructionCap || receipt.HostNanoseconds > wallSeconds*1_000_000_000 || receipt.OutputBytes > outputBytes || receipt.GuestPeakRSS > guestBytes || receipt.CgroupMemoryPeak > memoryMax || receipt.PageCacheCharge > memoryMax {
		return fmt.Errorf("QUALIFICATION_RESOURCE_CAP_EXCEEDED")
	}
	rate, err := exactRate(receipt.InstructionCount, receipt.HostNanoseconds)
	if err != nil || rate != receipt.IntegerRate || rate < minimumRate {
		return fmt.Errorf("QUALIFICATION_RATE_INVALID")
	}
	events := receipt.MemoryEvents
	if events.High != 0 || events.Max != 0 || events.OOM != 0 || events.OOMKill != 0 || events.OOMGroupKill != 0 {
		return fmt.Errorf("QUALIFICATION_MEMORY_EVENT")
	}
	s := receipt.Suffix
	if !s.MaintainedBootstrapBuilt || !s.DistTestsPassed || !s.HelloPassed || s.HelloStdout != "hello, world\n" || !s.Go11713Built || !s.StdCmdTestsPassed || !s.Go11713HelloPassed {
		return fmt.Errorf("CAPSULE_GO_BOOTSTRAP_UNSUPPORTED")
	}
	if !validSHA256(receipt.TranscriptRootSHA256) || !validSHA256(receipt.NonpromotingTreeSHA256) {
		return fmt.Errorf("QUALIFICATION_DIGEST_INVALID")
	}
	return nil
}

func runHarness(harness string, request harnessRequest) ([]byte, error) {
	harnessPath, err := filepath.Abs(harness)
	if err != nil {
		return nil, err
	}
	harnessFile, err := openRegularNoSymlink(harnessPath)
	if err != nil {
		return nil, err
	}
	if err := harnessFile.Close(); err != nil {
		return nil, err
	}
	payload, err := json.Marshal(request)
	if err != nil {
		return nil, err
	}
	ctx, cancel := context.WithTimeout(context.Background(), time.Duration(wallSeconds)*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, harnessPath, "qualify-cell-v1")
	cmd.Env = []string{"HOME=/nonexistent", "LANG=C", "LC_ALL=C", "TZ=UTC", "PATH=/nonexistent", "TETRA_HOST_CONTROL_SCOPE=implementation-cell-only"}
	cmd.Stdin = bytes.NewReader(append(payload, '\n'))
	stdout := &limitedBuffer{limit: int(contractLimit)}
	stderr := &limitedBuffer{limit: 1 << 20}
	cmd.Stdout, cmd.Stderr = stdout, stderr
	if err := cmd.Run(); err != nil {
		if errors.Is(ctx.Err(), context.DeadlineExceeded) {
			return nil, fmt.Errorf("QUALIFICATION_WALL_CAP_EXCEEDED")
		}
		return nil, fmt.Errorf("HOST_HARNESS_FAILED: %w: %s", err, strings.TrimSpace(stderr.String()))
	}
	return stdout.Bytes(), nil
}

func decodeStrictBytes(payload []byte, destination any) error {
	if int64(len(payload)) < 1 || int64(len(payload)) > contractLimit {
		return fmt.Errorf("HARNESS_RECEIPT_SIZE_INVALID")
	}
	limits := strictjson.DefaultLimits()
	limits.MaxInputBytes = int(contractLimit)
	if err := strictjson.Decode(payload, destination, limits); err != nil {
		return fmt.Errorf("HARNESS_RECEIPT_INVALID: %w", err)
	}
	return nil
}

func writeNoReplace(path string, payload []byte) error {
	dir := filepath.Dir(path)
	if _, err := requireDirectoryNoSymlink(dir); err != nil {
		return fmt.Errorf("OUTPUT_DIRECTORY_INVALID")
	}
	tmp, err := os.CreateTemp(dir, ".qualification-*.tmp")
	if err != nil {
		return err
	}
	tmpPath := tmp.Name()
	defer os.Remove(tmpPath)
	if err := tmp.Chmod(0o600); err != nil {
		tmp.Close()
		return err
	}
	if _, err := tmp.Write(payload); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Sync(); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	if err := os.Link(tmpPath, path); err != nil {
		return fmt.Errorf("OUTPUT_NO_REPLACE_FAILED: %w", err)
	}
	d, err := os.Open(dir)
	if err != nil {
		return err
	}
	defer d.Close()
	return d.Sync()
}

func equalStrings(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

func envOr(value, name string) string {
	if value != "" {
		return value
	}
	return os.Getenv(name)
}

func resolveProfile(value string) (string, string, error) {
	switch value {
	case "intel-qemu":
		return value, "docs/release/v1_0/heterogeneous-bootstrap-host-profile-intel.json", nil
	case "amd-bochs":
		return value, "docs/release/v1_0/heterogeneous-bootstrap-host-profile-amd.json", nil
	case "":
		return "", "", fmt.Errorf("HOST_PROFILE_REQUIRED")
	default:
		var profile hostProfile
		if err := nativebootstrapcapture.LoadStrictJSON(value, &profile, contractLimit); err != nil {
			return "", "", err
		}
		return profile.ProfileID, value, nil
	}
}

func outputPath(out, profile, seed string) string {
	info, err := os.Stat(out)
	if err == nil && info.IsDir() {
		backend := "qemu"
		if profile == "amd-bochs" {
			backend = "bochs"
		}
		return filepath.Join(out, fmt.Sprintf("bootstrap-vmm-feasibility-%s-seed-%s.json", backend, seed))
	}
	return out
}

func selfTest() error {
	for _, item := range []struct {
		id   string
		path string
	}{
		{id: "intel-qemu", path: "docs/release/v1_0/heterogeneous-bootstrap-host-profile-intel.json"},
		{id: "amd-bochs", path: "docs/release/v1_0/heterogeneous-bootstrap-host-profile-amd.json"},
	} {
		var profile hostProfile
		if err := nativebootstrapcapture.LoadStrictJSON(item.path, &profile, contractLimit); err != nil {
			return fmt.Errorf("SELF_TEST_PROFILE_LOAD_FAILED: %s: %w", item.id, err)
		}
		if err := validateProfile(profile, item.id); err != nil {
			return fmt.Errorf("SELF_TEST_PROFILE_VALIDATION_FAILED: %s: %w", item.id, err)
		}
	}
	rate, err := exactRate(instructionCap, 3_887_775_000_000_000)
	if err != nil || rate < minimumRate {
		return fmt.Errorf("SELF_TEST_RATE_FLOOR_FAILED")
	}
	if _, err := exactRate(1, 0); err == nil {
		return fmt.Errorf("SELF_TEST_ZERO_DURATION_FAILED")
	}
	keys := append([]string(nil), capabilityBindingKeys...)
	sort.Strings(keys)
	if len(keys) != 12 || keys[0] != "amd-backing-root" {
		return fmt.Errorf("SELF_TEST_BINDING_SET_FAILED")
	}
	var duplicate map[string]any
	if err := decodeStrictBytes([]byte(`{"schema":"a","schema":"b"}`), &duplicate); err == nil {
		return fmt.Errorf("SELF_TEST_DUPLICATE_KEY_FAILED")
	}
	digest := strings.Repeat("a", 64)
	profile := hostProfile{ProfileID: "intel-qemu", SiteID: "HOST_I", VMM: vmmProfile{Backend: "qemu-tcg-11.0.2"}}
	capability := capabilityReceipt{LeaseID: "lease-i-a", AttemptID: "attempt-i-a", ReceiptSHA256: strings.Repeat("b", 64)}
	receipt := qualificationReceipt{
		Schema: "tetra.release.bootstrap-vmm-feasibility.v1", CapabilityReceiptSHA256: capability.ReceiptSHA256,
		LeaseID: capability.LeaseID, AttemptID: capability.AttemptID, ProfileID: profile.ProfileID,
		ProfileSHA256: digest, SiteID: profile.SiteID, Backend: profile.VMM.Backend, Seed: "a", MachineID: machineID,
		InstructionCount: minimumRate, HostNanoseconds: 1_000_000_000, IntegerRate: minimumRate,
		GuestPeakRSS: guestBytes, CgroupMemoryPeak: memoryMax, PageCacheCharge: memoryHigh,
		OutputBytes: outputBytes, ExitStatus: 0, BaseCutComplete: true,
		Suffix:               suffixResult{MaintainedBootstrapBuilt: true, DistTestsPassed: true, HelloPassed: true, HelloStdout: "hello, world\n", Go11713Built: true, StdCmdTestsPassed: true, Go11713HelloPassed: true},
		TranscriptRootSHA256: digest, NonpromotingTreeSHA256: digest, IndependentDecodeAgrees: true,
		OutputDestroyed: true, CacheDestroyed: true, Nonpromoting: true,
	}
	if err := validateQualification(receipt, profile, capability, digest, "a"); err != nil {
		return fmt.Errorf("SELF_TEST_VALID_RECEIPT_FAILED: %w", err)
	}
	rejections := []struct {
		name   string
		mutate func(*qualificationReceipt)
	}{
		{name: "INSTRUCTION_CAP", mutate: func(r *qualificationReceipt) { r.InstructionCount = instructionCap + 1 }},
		{name: "WALL_CAP", mutate: func(r *qualificationReceipt) { r.HostNanoseconds = wallSeconds*1_000_000_000 + 1 }},
		{name: "RATE_FLOOR", mutate: func(r *qualificationReceipt) {
			r.InstructionCount, r.HostNanoseconds, r.IntegerRate = minimumRate-1, 1_000_000_000, minimumRate-1
		}},
		{name: "GUEST_RAM_CAP", mutate: func(r *qualificationReceipt) { r.GuestPeakRSS = guestBytes + 1 }},
		{name: "CGROUP_RAM_CAP", mutate: func(r *qualificationReceipt) { r.CgroupMemoryPeak = memoryMax + 1 }},
		{name: "PAGE_CACHE_CAP", mutate: func(r *qualificationReceipt) { r.PageCacheCharge = memoryMax + 1 }},
		{name: "OUTPUT_CAP", mutate: func(r *qualificationReceipt) { r.OutputBytes = outputBytes + 1 }},
		{name: "MEMORY_EVENT", mutate: func(r *qualificationReceipt) { r.MemoryEvents.OOMKill = 1 }},
		{name: "FIXTURE", mutate: func(r *qualificationReceipt) { r.Fixture = true }},
		{name: "PROMOTION", mutate: func(r *qualificationReceipt) { r.Nonpromoting = false }},
		{name: "DECODE", mutate: func(r *qualificationReceipt) { r.IndependentDecodeAgrees = false }},
		{name: "OUTPUT_DESTRUCTION", mutate: func(r *qualificationReceipt) { r.OutputDestroyed = false }},
		{name: "CACHE_DESTRUCTION", mutate: func(r *qualificationReceipt) { r.CacheDestroyed = false }},
		{name: "SUFFIX", mutate: func(r *qualificationReceipt) { r.Suffix.Go11713Built = false }},
		{name: "DIGEST", mutate: func(r *qualificationReceipt) { r.TranscriptRootSHA256 = strings.Repeat("A", 64) }},
	}
	for _, rejection := range rejections {
		mutated := receipt
		rejection.mutate(&mutated)
		if err := validateQualification(mutated, profile, capability, digest, "a"); err == nil {
			return fmt.Errorf("SELF_TEST_%s_REJECTION_FAILED", rejection.name)
		}
	}
	return nil
}

func run(args []string, stdout, stderr io.Writer) error {
	flags := flag.NewFlagSet("qualify-heterogeneous-bootstrap-hosts", flag.ContinueOnError)
	flags.SetOutput(stderr)
	profileFlag := flags.String("profile", "", "profile alias or strict profile JSON")
	seed := flags.String("seed", "", "seed: a or b")
	destroyOutput := flags.Bool("destroy-output", false, "require rehearsal output and cache destruction")
	out := flags.String("out", "", "exclusive output receipt path or existing report directory")
	capabilityPath := flags.String("capability-receipt", "", "CAP-NATIVE-BOOTSTRAP-HOST-PAIR-V1 receipt")
	harness := flags.String("host-harness", "", "external measured-host harness executable")
	sourceCAS := flags.String("source-cas-root", "", "staged immutable V1-000A source CAS root")
	sourceLock := flags.String("source-lock", "", "staged V1-000A native source lock v2")
	sourceCASReceipt := flags.String("source-cas-receipt", "", "staged V1-000A source CAS root receipt")
	machine := flags.String("machine", machineID, "closed machine identity")
	backend := flags.String("backend", "", "closed backend identity")
	instructions := flags.Uint64("instruction-cap", instructionCap, "retired guest instruction cap")
	rate := flags.Uint64("minimum-rate", minimumRate, "minimum retired instructions per second")
	wall := flags.Uint64("wall-seconds", wallSeconds, "wall cap")
	guest := flags.Uint64("guest-bytes", guestBytes, "guest RAM")
	jobs := flags.Int("jobs", 1, "build parallelism")
	nonpromoting := flags.Bool("nonpromoting", true, "require nonpromoting rehearsal")
	self := flags.Bool("self-test", false, "run local validator arithmetic checks only")
	if err := flags.Parse(args); err != nil {
		return err
	}
	if flags.NArg() != 0 {
		return fmt.Errorf("UNEXPECTED_POSITIONAL_ARGUMENT")
	}
	if *self {
		if err := selfTest(); err != nil {
			return err
		}
		return json.NewEncoder(stdout).Encode(map[string]any{"qualification": false, "status": "self-test-pass"})
	}
	if *seed != "a" && *seed != "b" {
		return fmt.Errorf("SEED_INVALID")
	}
	if !*destroyOutput || !*nonpromoting {
		return fmt.Errorf("NONPROMOTING_DESTRUCTION_REQUIRED")
	}
	if *machine != machineID || *instructions != instructionCap || *rate != minimumRate || *wall != wallSeconds || *guest != guestBytes || *jobs != 1 {
		return fmt.Errorf("QUALIFICATION_LIMIT_OR_MACHINE_DRIFT")
	}
	profileID, profilePath, err := resolveProfile(*profileFlag)
	if err != nil {
		return err
	}
	var profile hostProfile
	if err := nativebootstrapcapture.LoadStrictJSON(profilePath, &profile, contractLimit); err != nil {
		return err
	}
	if err := validateProfile(profile, profileID); err != nil {
		return err
	}
	if *backend != "" && *backend != profile.VMM.Backend {
		return fmt.Errorf("BACKEND_PROFILE_MISMATCH")
	}
	capPath := envOr(*capabilityPath, "TETRA_BOOTSTRAP_HOST_CAPABILITY")
	harnessPath := envOr(*harness, "TETRA_BOOTSTRAP_HOST_HARNESS")
	sourceRoot := envOr(*sourceCAS, "TETRA_NATIVE_SOURCE_CAS_ROOT")
	sourceLockPath := envOr(*sourceLock, "TETRA_NATIVE_SOURCE_LOCK")
	sourceCASReceiptPath := envOr(*sourceCASReceipt, "TETRA_NATIVE_SOURCE_CAS_RECEIPT")
	if capPath == "" {
		return fmt.Errorf("CAPABILITY_ABSENT")
	}
	if harnessPath == "" {
		return fmt.Errorf("HOST_HARNESS_ABSENT")
	}
	if sourceRoot == "" || sourceLockPath == "" || sourceCASReceiptPath == "" {
		return fmt.Errorf("SOURCE_CAS_LOCK_AND_RECEIPT_REQUIRED")
	}
	if *out == "" {
		return fmt.Errorf("OUTPUT_PATH_REQUIRED")
	}
	var capability capabilityReceipt
	if err := nativebootstrapcapture.LoadStrictJSON(capPath, &capability, contractLimit); err != nil {
		return err
	}
	if err := validateCapability(capability, time.Now().UTC()); err != nil {
		return err
	}
	profileDigest, err := digestFile(profilePath)
	if err != nil {
		return err
	}
	sourceRootAbs, err := requireDirectoryNoSymlink(sourceRoot)
	if err != nil {
		return err
	}
	sourceLockDigest, err := digestFile(sourceLockPath)
	if err != nil {
		return err
	}
	sourceCASReceiptDigest, err := digestFile(sourceCASReceiptPath)
	if err != nil {
		return err
	}
	authorityPath := "docs/architecture/native_toolchain_capsule_v2.md"
	authorityDigest, err := digestFile(authorityPath)
	if err != nil {
		return err
	}
	request := harnessRequest{
		Schema: "tetra.release.bootstrap-host-harness-request.v1", ProfilePath: profilePath,
		ProfileSHA256: profileDigest, CapabilityReceiptPath: capPath, CapabilityReceiptSHA256: capability.ReceiptSHA256,
		SourceCASRoot: sourceRootAbs, SourceLockPath: sourceLockPath, SourceLockSHA256: sourceLockDigest,
		SourceCASReceiptPath: sourceCASReceiptPath, SourceCASReceiptSHA256: sourceCASReceiptDigest,
		AuthorityPath: authorityPath, AuthoritySHA256: authorityDigest,
		RecipeID:  "BOOTSTRAP_CONVERGENCE_CAPSULE_V1+GO_BOOTSTRAP_REHEARSAL_SUFFIX_V1",
		PatchPath: profile.VMM.Patch.Path, PatchSHA256: profile.VMM.Patch.SHA256,
		MachineID: machineID, Backend: profile.VMM.Backend, Seed: *seed,
		InstructionCap: instructionCap, MinimumRate: minimumRate, WallSeconds: wallSeconds,
		GuestBytes: guestBytes, OutputBytes: outputBytes, Jobs: 1, Nonpromoting: true, DestroyOutput: true,
	}
	payload, err := runHarness(harnessPath, request)
	if err != nil {
		return err
	}
	var receipt qualificationReceipt
	if err := decodeStrictBytes(payload, &receipt); err != nil {
		return err
	}
	if err := validateQualification(receipt, profile, capability, profileDigest, *seed); err != nil {
		return err
	}
	canonical, err := json.Marshal(receipt)
	if err != nil {
		return err
	}
	canonical = append(canonical, '\n')
	finalPath := outputPath(*out, profileID, *seed)
	if err := writeNoReplace(finalPath, canonical); err != nil {
		return err
	}
	return json.NewEncoder(stdout).Encode(map[string]any{
		"backend": profile.VMM.Backend, "output": finalPath, "profile": profileID,
		"promotion_eligible": false, "seed": *seed, "status": "qualified-nonpromoting-cell",
	})
}

func main() {
	if err := run(os.Args[1:], os.Stdout, os.Stderr); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
