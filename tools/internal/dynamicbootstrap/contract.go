// Package dynamicbootstrap validates and selects Native V17 physical x86-64 hosts.
package dynamicbootstrap

import (
	"bytes"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"reflect"
	"sort"
	"strings"
	"time"

	"tetra_language/internal/strictjson"
)

const (
	ObservationSchema = "tetra.release.bootstrap-host-observation.v1"
	ProfileSchema     = "tetra.release.heterogeneous-bootstrap-host-profile.v2"
	RegistrySchema    = "tetra.release.vmm-backend-registry.v1"
	SelectionSchema   = "tetra.release.dynamic-bootstrap-host-pair-selection.v1"
	FeasibilitySchema = "tetra.release.bootstrap-vmm-feasibility.v2"
	CapabilityID      = "CAP-NATIVE-BOOTSTRAP-HOST-PAIR-V2"
	ProfileID         = "dynamic-x86_64-bootstrap-host-pair-v2"
	DecisionID        = "TD-010F-A8-PRODUCT-CAPSULE-V17"
	MachineID         = "TETRA_DETERMINISTIC_MACHINE_V1"

	physicalRAMMin = uint64(17_179_869_184)
	memoryMax      = uint64(12_884_901_888)
	memoryHigh     = uint64(11_811_160_064)
	maxContract    = 64 << 20
)

var CapabilityBindingKeys = []string{
	"host_0_observation_sha256",
	"host_1_observation_sha256",
	"host_0_tpm_quote_sha256",
	"host_1_tpm_quote_sha256",
	"host_0_backing_root_id",
	"host_1_backing_root_id",
	"backend_registry_sha256",
	"independence_proof_sha256",
	"lease_pair_sha256",
}

var independenceFields = []string{
	"machine_id",
	"tpm_ek_sha256",
	"tpm_nonce_quote_sha256",
	"host_lease_id",
	"kernel_sha256",
	"kernel_config_sha256",
	"kernel_recipe_sha256",
	"kernel_builder_root_sha256",
	"harness_source_sha256",
	"harness_executable_sha256",
	"harness_builder_root_sha256",
	"harness_implementation_sha256",
	"storage_id",
	"backing_root_id",
}

type CPUObservation struct {
	VendorRawHex       string `json:"vendor_raw_hex"`
	Family             uint64 `json:"family"`
	Model              uint64 `json:"model"`
	Stepping           uint8  `json:"stepping"`
	LongMode           bool   `json:"long_mode"`
	SSE2               bool   `json:"sse2"`
	HypervisorCPUIDBit bool   `json:"hypervisor_cpuid_bit"`
}

type TPMObservation struct {
	Version          string `json:"version"`
	MeasuredBoot     bool   `json:"measured_boot"`
	CASNonceQuote    bool   `json:"cas_nonce_quote"`
	FreshQuote       bool   `json:"fresh_quote"`
	EKSHA256         string `json:"ek_sha256"`
	NonceQuoteSHA256 string `json:"nonce_quote_sha256"`
}

type MeasuredBootObservation struct {
	KernelSHA256                string `json:"kernel_sha256"`
	KernelConfigSHA256          string `json:"kernel_config_sha256"`
	KernelRecipeSHA256          string `json:"kernel_recipe_sha256"`
	KernelBuilderRootSHA256     string `json:"kernel_builder_root_sha256"`
	BootPCRsSHA256              string `json:"boot_pcrs_sha256"`
	InitramfsSHA256             string `json:"initramfs_sha256"`
	HarnessSourceSHA256         string `json:"harness_source_sha256"`
	HarnessExecutableSHA256     string `json:"harness_executable_sha256"`
	HarnessBuilderRootSHA256    string `json:"harness_builder_root_sha256"`
	HarnessImplementationSHA256 string `json:"harness_implementation_sha256"`
	SyscallTrace                bool   `json:"syscall_trace"`
	SignerChainSHA256           string `json:"signer_chain_sha256"`
}

type IsolationObservation struct {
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

type HostIdentities struct {
	MachineID     string `json:"machine_id"`
	StorageID     string `json:"storage_id"`
	BackingRootID string `json:"backing_root_id"`
}

type HostObservation struct {
	Schema           string                  `json:"schema"`
	ObservationID    string                  `json:"observation_id"`
	CapturedAt       string                  `json:"captured_at"`
	HostLeaseID      string                  `json:"host_lease_id"`
	Architecture     string                  `json:"architecture"`
	CPU              CPUObservation          `json:"cpu"`
	PhysicalRAMBytes uint64                  `json:"physical_ram_bytes"`
	TPM              TPMObservation          `json:"tpm"`
	IOMMU            string                  `json:"iommu"`
	MeasuredBoot     MeasuredBootObservation `json:"measured_boot"`
	Isolation        IsolationObservation    `json:"isolation"`
	Identities       HostIdentities          `json:"identities"`
	Fixture          bool                    `json:"fixture"`
}

type SourceArchive struct {
	SourceID string `json:"source_id"`
	URL      string `json:"url"`
	Bytes    uint64 `json:"bytes"`
	SHA256   string `json:"sha256"`
}

type PatchBinding struct {
	Path   string `json:"path"`
	SHA256 string `json:"sha256"`
}

type BackendRow struct {
	Ordinal              uint64        `json:"ordinal"`
	BackendID            string        `json:"backend_id"`
	Version              string        `json:"version"`
	ExecutionCore        string        `json:"execution_core"`
	HardwareAcceleration bool          `json:"hardware_acceleration"`
	SourceArchive        SourceArchive `json:"source_archive"`
	Patch                PatchBinding  `json:"patch"`
	Launcher             string        `json:"launcher"`
	SourceRootSHA256     string        `json:"source_root_sha256"`
	RowID                string        `json:"row_id"`
}

type BackendRegistry struct {
	Schema                string       `json:"schema"`
	DecisionID            string       `json:"decision_id"`
	Generation            uint64       `json:"generation"`
	PredecessorRegistryID *string      `json:"predecessor_registry_id"`
	AppendOnly            bool         `json:"append_only"`
	RowCount              uint64       `json:"row_count"`
	Rows                  []BackendRow `json:"rows"`
	RegistryID            string       `json:"registry_id"`
}

type CapabilityReceipt struct {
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

type IndependenceEntry struct {
	Field       string `json:"field"`
	Host0SHA256 string `json:"host_0_sha256"`
	Host1SHA256 string `json:"host_1_sha256"`
}

type IndependenceProof struct {
	Schema  string              `json:"schema"`
	Entries []IndependenceEntry `json:"entries"`
	ProofID string              `json:"proof_id"`
}

type SelectedHost struct {
	Slot                    string          `json:"slot"`
	ObservationSHA256       string          `json:"observation_sha256"`
	Observation             HostObservation `json:"observation"`
	BackendOrdinal          uint64          `json:"backend_ordinal"`
	BackendID               string          `json:"backend_id"`
	BackendRowID            string          `json:"backend_row_id"`
	BackendSourceRootSHA256 string          `json:"backend_source_root_sha256"`
}

type PairSelection struct {
	Schema                  string            `json:"schema"`
	Profile                 map[string]any    `json:"profile"`
	ProfileSHA256           string            `json:"profile_sha256"`
	BackendRegistry         BackendRegistry   `json:"backend_registry"`
	BackendRegistrySHA256   string            `json:"backend_registry_sha256"`
	CapabilityReceipt       CapabilityReceipt `json:"capability_receipt"`
	CapabilityReceiptSHA256 string            `json:"capability_receipt_sha256"`
	Hosts                   []SelectedHost    `json:"hosts"`
	IndependenceProof       IndependenceProof `json:"independence_proof"`
	IndependenceProofSHA256 string            `json:"independence_proof_sha256"`
	LeasePairSHA256         string            `json:"lease_pair_sha256"`
	SelectionID             string            `json:"selection_id"`
}

type ObservationDocument struct {
	Value     HostObservation
	Canonical []byte
	Digest    string
}

type RegistryDocument struct {
	Value     BackendRegistry
	Canonical []byte
	Digest    string
}

type ProfileDocument struct {
	Value         map[string]any
	Canonical     []byte
	Digest        string
	ProfileSHA256 string
}

type CapabilityDocument struct {
	Value     CapabilityReceipt
	Canonical []byte
	Digest    string
}

type SelectionDocument struct {
	Value     PairSelection
	Canonical []byte
	Digest    string
}

func DecodeObservation(raw []byte, allowFixture bool) (ObservationDocument, error) {
	var value HostObservation
	if err := decode(raw, &value); err != nil {
		return ObservationDocument{}, fmt.Errorf("HOST_OBSERVATION_INVALID: %w", err)
	}
	canonical, err := canonicalRaw(raw)
	if err != nil {
		return ObservationDocument{}, err
	}
	if err := validateObservation(value, canonical, allowFixture); err != nil {
		return ObservationDocument{}, err
	}
	return ObservationDocument{Value: value, Canonical: canonical, Digest: digest(canonical)}, nil
}

func validateObservation(value HostObservation, canonical []byte, allowFixture bool) error {
	if value.Schema != ObservationSchema || value.Architecture != "x86_64" {
		return fmt.Errorf("HOST_OBSERVATION_ARCHITECTURE_INVALID")
	}
	if value.Fixture && !allowFixture {
		return fmt.Errorf("HOST_OBSERVATION_FIXTURE_FORBIDDEN")
	}
	if _, err := time.Parse(time.RFC3339, value.CapturedAt); err != nil {
		return fmt.Errorf("HOST_OBSERVATION_TIME_INVALID")
	}
	if strings.TrimSpace(value.HostLeaseID) == "" || len(value.HostLeaseID) > 256 {
		return fmt.Errorf("HOST_OBSERVATION_LEASE_INVALID")
	}
	if len(value.CPU.VendorRawHex) != 24 || !validLowerHex(value.CPU.VendorRawHex) {
		return fmt.Errorf("HOST_OBSERVATION_CPUID_VENDOR_INVALID")
	}
	if !value.CPU.LongMode || !value.CPU.SSE2 || value.CPU.HypervisorCPUIDBit {
		return fmt.Errorf("HOST_OBSERVATION_CPU_CAPABILITY_INVALID")
	}
	if value.PhysicalRAMBytes < physicalRAMMin {
		return fmt.Errorf("HOST_OBSERVATION_RAM_INVALID")
	}
	if value.TPM.Version != "2.0" || !value.TPM.MeasuredBoot || !value.TPM.CASNonceQuote || !value.TPM.FreshQuote || !validSHA(value.TPM.EKSHA256) || !validSHA(value.TPM.NonceQuoteSHA256) {
		return fmt.Errorf("HOST_OBSERVATION_TPM_INVALID")
	}
	if value.IOMMU != "enabled" {
		return fmt.Errorf("HOST_OBSERVATION_IOMMU_INVALID")
	}
	bootDigests := []string{
		value.MeasuredBoot.KernelSHA256,
		value.MeasuredBoot.KernelConfigSHA256,
		value.MeasuredBoot.KernelRecipeSHA256,
		value.MeasuredBoot.KernelBuilderRootSHA256,
		value.MeasuredBoot.BootPCRsSHA256,
		value.MeasuredBoot.InitramfsSHA256,
		value.MeasuredBoot.HarnessSourceSHA256,
		value.MeasuredBoot.HarnessExecutableSHA256,
		value.MeasuredBoot.HarnessBuilderRootSHA256,
		value.MeasuredBoot.HarnessImplementationSHA256,
		value.MeasuredBoot.SignerChainSHA256,
	}
	if !value.MeasuredBoot.SyscallTrace {
		return fmt.Errorf("HOST_OBSERVATION_MEASURED_BOOT_INVALID")
	}
	for _, current := range bootDigests {
		if !validSHA(current) {
			return fmt.Errorf("HOST_OBSERVATION_MEASURED_BOOT_INVALID")
		}
	}
	expectedIsolation := IsolationObservation{
		NetworkAbsent: true, SwapAbsent: true, ZRAMAbsent: true,
		ZSwapEnabled: false, OvercommitMemory: 2, OvercommitRatio: 100,
		OvercommitKBytes: 0, MemoryMax: memoryMax, MemoryHigh: memoryHigh,
		MemorySwapMax: 0, MemoryOOMGroup: true, PIDsMax: 64,
		ZeroMemoryEvents: true,
	}
	if value.Isolation != expectedIsolation {
		return fmt.Errorf("HOST_OBSERVATION_ISOLATION_INVALID")
	}
	if !validIdentity(value.Identities.MachineID) || !validIdentity(value.Identities.StorageID) || !validIdentity(value.Identities.BackingRootID) {
		return fmt.Errorf("HOST_OBSERVATION_IDENTITY_INVALID")
	}
	actual, err := identityFromRaw(ObservationSchema, canonical, "observation_id")
	if err != nil || actual != value.ObservationID {
		return fmt.Errorf("HOST_OBSERVATION_SELF_DIGEST_INVALID")
	}
	return nil
}

func LoadRegistry(path, repositoryRoot string) (RegistryDocument, error) {
	raw, err := readRegular(path)
	if err != nil {
		return RegistryDocument{}, err
	}
	return DecodeRegistry(raw, repositoryRoot)
}

func DecodeRegistry(raw []byte, repositoryRoot string) (RegistryDocument, error) {
	var value BackendRegistry
	if err := decode(raw, &value); err != nil {
		return RegistryDocument{}, fmt.Errorf("BACKEND_REGISTRY_INVALID: %w", err)
	}
	canonical, err := canonicalRaw(raw)
	if err != nil {
		return RegistryDocument{}, err
	}
	if err := validateRegistry(value, canonical, repositoryRoot); err != nil {
		return RegistryDocument{}, err
	}
	return RegistryDocument{Value: value, Canonical: canonical, Digest: digest(canonical)}, nil
}

func validateRegistry(value BackendRegistry, canonical []byte, repositoryRoot string) error {
	if value.Schema != RegistrySchema || value.DecisionID != DecisionID || value.Generation != 1 || value.PredecessorRegistryID != nil || !value.AppendOnly || value.RowCount != uint64(len(value.Rows)) || len(value.Rows) < 2 {
		return fmt.Errorf("BACKEND_REGISTRY_HEADER_INVALID")
	}
	expectedInitial := []BackendRow{
		{
			Ordinal: 0, BackendID: "qemu-tcg-11.0.2", Version: "11.0.2",
			ExecutionCore: "TCG", HardwareAcceleration: false,
			SourceArchive: SourceArchive{
				SourceID: "SL-QEMU-11_0_2",
				URL:      "https://download.qemu.org/qemu-11.0.2.tar.xz",
				Bytes:    141_403_712,
				SHA256:   "3745f6ea88e2e87fe0dc838b2b1d4e0a770bf48e01a1d5a186842a1fff76ccf5",
			},
			Patch: PatchBinding{
				Path:   "tools/native-bootstrap/patches/qemu/0001-bootstrap-deterministic-machine-v1.patch",
				SHA256: "5d93880c7e91c390fa79ca81544702f493214b8950e7cce4af0d263fce5d140e",
			},
			Launcher: "BOOTSTRAP_LAUNCHER_ASM_V1",
		},
		{
			Ordinal: 1, BackendID: "bochs-3.0", Version: "3.0",
			ExecutionCore: "interpreter", HardwareAcceleration: false,
			SourceArchive: SourceArchive{
				SourceID: "SL-BOCHS-3_0",
				URL:      "https://downloads.sourceforge.net/project/bochs/bochs/3.0/bochs-3.0.tar.gz",
				Bytes:    5_680_930,
				SHA256:   "cb6f542b51f35a2cc9206b2a980db5602b7cd1b7cf2e4ed4f116acd5507781aa",
			},
			Patch: PatchBinding{
				Path:   "tools/native-bootstrap/patches/bochs/0001-bootstrap-deterministic-machine-v1.patch",
				SHA256: "4a5d5b88dc944cb960723c4e963f65c9dc02466a157951ffcb254120a8959f33",
			},
			Launcher: "BOOTSTRAP_LAUNCHER_C_V1",
		},
	}
	ids := map[string]bool{}
	roots := map[string]bool{}
	for index, row := range value.Rows {
		if row.Ordinal != uint64(index) || row.HardwareAcceleration || row.BackendID == "" || ids[row.BackendID] || row.SourceArchive.Bytes == 0 || !strings.HasPrefix(row.SourceArchive.URL, "https://") || !validSHA(row.SourceArchive.SHA256) || !validRelative(row.Patch.Path) || !validSHA(row.Patch.SHA256) {
			return fmt.Errorf("BACKEND_REGISTRY_ROW_INVALID")
		}
		ids[row.BackendID] = true
		sourceRoot, err := backendSourceRoot(row)
		if err != nil || sourceRoot != row.SourceRootSHA256 || roots[sourceRoot] {
			return fmt.Errorf("BACKEND_REGISTRY_SOURCE_ROOT_INVALID")
		}
		roots[sourceRoot] = true
		rowCanonical, err := canonicalValue(row)
		if err != nil {
			return err
		}
		rowID, err := identityFromRaw("tetra.release.vmm-backend-row.v1", rowCanonical, "row_id")
		if err != nil || rowID != row.RowID {
			return fmt.Errorf("BACKEND_REGISTRY_ROW_DIGEST_INVALID")
		}
		if index < len(expectedInitial) {
			expected := expectedInitial[index]
			expected.SourceRootSHA256 = row.SourceRootSHA256
			expected.RowID = row.RowID
			if row != expected {
				return fmt.Errorf("BACKEND_REGISTRY_PIN_SUBSTITUTED")
			}
		}
		if repositoryRoot != "" {
			patchPath := filepath.Join(repositoryRoot, filepath.FromSlash(row.Patch.Path))
			patchDigest, err := digestRegular(patchPath)
			if err != nil || patchDigest != row.Patch.SHA256 {
				return fmt.Errorf("BACKEND_REGISTRY_PATCH_INVALID")
			}
		}
	}
	registryID, err := identityFromRaw(RegistrySchema, canonical, "registry_id")
	if err != nil || registryID != value.RegistryID {
		return fmt.Errorf("BACKEND_REGISTRY_SELF_DIGEST_INVALID")
	}
	return nil
}

func LoadProfile(path string) (ProfileDocument, error) {
	raw, err := readRegular(path)
	if err != nil {
		return ProfileDocument{}, err
	}
	return DecodeProfile(raw)
}

func DecodeProfile(raw []byte) (ProfileDocument, error) {
	var value map[string]any
	if err := decode(raw, &value); err != nil {
		return ProfileDocument{}, fmt.Errorf("HOST_PROFILE_INVALID: %w", err)
	}
	canonical, err := canonicalRaw(raw)
	if err != nil {
		return ProfileDocument{}, err
	}
	required := []string{
		"schema", "profile_id", "decision_id", "generation", "architecture",
		"host_slots", "physical_ram_min", "required_cpu_features",
		"reject_hypervisor_cpuid_bit", "tpm", "iommu", "isolation",
		"machine", "campaign", "capability_binding_keys",
		"cross_host_independence", "profile_sha256",
	}
	if !exactKeys(value, required) || value["schema"] != ProfileSchema || value["profile_id"] != ProfileID || value["decision_id"] != DecisionID || value["architecture"] != "x86_64" || value["iommu"] != "enabled" || value["reject_hypervisor_cpuid_bit"] != true {
		return ProfileDocument{}, fmt.Errorf("HOST_PROFILE_HEADER_INVALID")
	}
	if !numberEquals(value["generation"], 2) || !numberEquals(value["physical_ram_min"], physicalRAMMin) || !stringSliceEquals(value["host_slots"], []string{"HOST_0", "HOST_1"}) || !stringSliceEquals(value["required_cpu_features"], []string{"long_mode", "sse2"}) || !stringSliceEquals(value["capability_binding_keys"], CapabilityBindingKeys) {
		return ProfileDocument{}, fmt.Errorf("HOST_PROFILE_POLICY_INVALID")
	}
	sha, ok := value["profile_sha256"].(string)
	if !ok {
		return ProfileDocument{}, fmt.Errorf("HOST_PROFILE_DIGEST_INVALID")
	}
	actual, err := identityFromRaw(ProfileSchema, canonical, "profile_sha256")
	if err != nil || actual != sha {
		return ProfileDocument{}, fmt.Errorf("HOST_PROFILE_DIGEST_INVALID")
	}
	return ProfileDocument{Value: value, Canonical: canonical, Digest: digest(canonical), ProfileSHA256: sha}, nil
}

func DecodeCapability(raw []byte, now time.Time, allowFixture bool) (CapabilityDocument, error) {
	var value CapabilityReceipt
	if err := decode(raw, &value); err != nil {
		return CapabilityDocument{}, fmt.Errorf("CAPABILITY_RECEIPT_INVALID: %w", err)
	}
	canonical, err := canonicalRaw(raw)
	if err != nil {
		return CapabilityDocument{}, err
	}
	if err := validateCapability(value, now, allowFixture); err != nil {
		return CapabilityDocument{}, err
	}
	return CapabilityDocument{Value: value, Canonical: canonical, Digest: digest(canonical)}, nil
}

func validateCapability(value CapabilityReceipt, now time.Time, allowFixture bool) error {
	if value.Schema != "tetra.external-capability-receipt.v1" || value.CapabilityID != CapabilityID || value.Profile != ProfileID || !value.SingleAttempt || strings.TrimSpace(value.LeaseID) == "" || strings.TrimSpace(value.AttemptID) == "" {
		return fmt.Errorf("CAPABILITY_PROFILE_MISMATCH")
	}
	if value.Fixture && !allowFixture {
		return fmt.Errorf("CAPABILITY_FIXTURE_FORBIDDEN")
	}
	if len(value.CredentialNames) != 0 || !reflect.DeepEqual(value.AuthorizationClasses, []string{"external-compute-lease"}) {
		return fmt.Errorf("CAPABILITY_AUTHORIZATION_MISMATCH")
	}
	issued, err := time.Parse(time.RFC3339, value.IssuedAt)
	if err != nil {
		return fmt.Errorf("CAPABILITY_TIME_INVALID")
	}
	expires, err := time.Parse(time.RFC3339, value.ExpiresAt)
	if err != nil || !expires.After(issued) || now.Before(issued) || !now.Before(expires) {
		return fmt.Errorf("CAPABILITY_EXPIRED")
	}
	if len(value.Binding) != len(CapabilityBindingKeys) {
		return fmt.Errorf("CAPABILITY_BINDING_MISMATCH")
	}
	for _, key := range CapabilityBindingKeys {
		if !validSHA(value.Binding[key]) {
			return fmt.Errorf("CAPABILITY_BINDING_MISSING: %s", key)
		}
	}
	copy := value
	copy.ReceiptSHA256 = ""
	payload, err := json.Marshal(copy)
	if err != nil {
		return err
	}
	h := sha256.New()
	h.Write([]byte("tetra.external-capability-receipt.v1\x00"))
	h.Write(payload)
	if hex.EncodeToString(h.Sum(nil)) != value.ReceiptSHA256 {
		return fmt.Errorf("CAPABILITY_RECEIPT_DIGEST_MISMATCH")
	}
	return nil
}

func ExpectedCapabilityBindings(observations []ObservationDocument, registry RegistryDocument) (map[string]string, error) {
	sorted, proof, leasePair, err := pairEvidence(observations)
	if err != nil {
		return nil, err
	}
	return map[string]string{
		"host_0_observation_sha256": sorted[0].Digest,
		"host_1_observation_sha256": sorted[1].Digest,
		"host_0_tpm_quote_sha256":   sorted[0].Value.TPM.NonceQuoteSHA256,
		"host_1_tpm_quote_sha256":   sorted[1].Value.TPM.NonceQuoteSHA256,
		"host_0_backing_root_id":    domainDigest("tetra.release.bootstrap-backing-root.v1", sorted[0].Value.Identities.BackingRootID),
		"host_1_backing_root_id":    domainDigest("tetra.release.bootstrap-backing-root.v1", sorted[1].Value.Identities.BackingRootID),
		"backend_registry_sha256":   registry.Digest,
		"independence_proof_sha256": proof.ProofID,
		"lease_pair_sha256":         leasePair,
	}, nil
}

func SelectPair(observations []ObservationDocument, registry RegistryDocument, profile ProfileDocument, capability CapabilityDocument) (SelectionDocument, error) {
	sorted, proof, leasePair, err := pairEvidence(observations)
	if err != nil {
		return SelectionDocument{}, err
	}
	expected, err := ExpectedCapabilityBindings(sorted, registry)
	if err != nil {
		return SelectionDocument{}, err
	}
	if !reflect.DeepEqual(expected, capability.Value.Binding) {
		return SelectionDocument{}, fmt.Errorf("CAPABILITY_SELECTION_BINDING_MISMATCH")
	}
	if len(registry.Value.Rows) < 2 {
		return SelectionDocument{}, fmt.Errorf("BACKEND_REGISTRY_TOO_SMALL")
	}
	hosts := make([]SelectedHost, 2)
	for index := range hosts {
		row := registry.Value.Rows[index]
		hosts[index] = SelectedHost{
			Slot:                    fmt.Sprintf("HOST_%d", index),
			ObservationSHA256:       sorted[index].Digest,
			Observation:             sorted[index].Value,
			BackendOrdinal:          row.Ordinal,
			BackendID:               row.BackendID,
			BackendRowID:            row.RowID,
			BackendSourceRootSHA256: row.SourceRootSHA256,
		}
	}
	value := PairSelection{
		Schema:                  SelectionSchema,
		Profile:                 cloneMap(profile.Value),
		ProfileSHA256:           profile.Digest,
		BackendRegistry:         registry.Value,
		BackendRegistrySHA256:   registry.Digest,
		CapabilityReceipt:       capability.Value,
		CapabilityReceiptSHA256: capability.Value.ReceiptSHA256,
		Hosts:                   hosts,
		IndependenceProof:       proof,
		IndependenceProofSHA256: proof.ProofID,
		LeasePairSHA256:         leasePair,
		SelectionID:             "",
	}
	raw, err := canonicalValue(value)
	if err != nil {
		return SelectionDocument{}, err
	}
	value.SelectionID, err = identityFromRaw(SelectionSchema, raw, "selection_id")
	if err != nil {
		return SelectionDocument{}, err
	}
	canonical, err := canonicalValue(value)
	if err != nil {
		return SelectionDocument{}, err
	}
	return SelectionDocument{Value: value, Canonical: canonical, Digest: digest(canonical)}, nil
}

func DecodeSelection(raw []byte, repositoryRoot string, now time.Time, allowFixture bool) (SelectionDocument, ProfileDocument, error) {
	var value PairSelection
	if err := decode(raw, &value); err != nil {
		return SelectionDocument{}, ProfileDocument{}, fmt.Errorf("HOST_SELECTION_INVALID: %w", err)
	}
	canonical, err := canonicalRaw(raw)
	if err != nil {
		return SelectionDocument{}, ProfileDocument{}, err
	}
	actualID, err := identityFromRaw(SelectionSchema, canonical, "selection_id")
	if err != nil || actualID != value.SelectionID {
		return SelectionDocument{}, ProfileDocument{}, fmt.Errorf("HOST_SELECTION_SELF_DIGEST_INVALID")
	}
	profileRaw, err := canonicalValue(value.Profile)
	if err != nil {
		return SelectionDocument{}, ProfileDocument{}, err
	}
	profile, err := DecodeProfile(profileRaw)
	if err != nil || profile.Digest != value.ProfileSHA256 {
		return SelectionDocument{}, ProfileDocument{}, fmt.Errorf("HOST_SELECTION_PROFILE_INVALID")
	}
	registryRaw, err := canonicalValue(value.BackendRegistry)
	if err != nil {
		return SelectionDocument{}, ProfileDocument{}, err
	}
	registry, err := DecodeRegistry(registryRaw, repositoryRoot)
	if err != nil || registry.Digest != value.BackendRegistrySHA256 {
		return SelectionDocument{}, ProfileDocument{}, fmt.Errorf("HOST_SELECTION_REGISTRY_INVALID")
	}
	capabilityRaw, err := json.Marshal(value.CapabilityReceipt)
	if err != nil {
		return SelectionDocument{}, ProfileDocument{}, err
	}
	capability, err := DecodeCapability(capabilityRaw, now, allowFixture)
	if err != nil || capability.Value.ReceiptSHA256 != value.CapabilityReceiptSHA256 {
		return SelectionDocument{}, ProfileDocument{}, fmt.Errorf("HOST_SELECTION_CAPABILITY_INVALID")
	}
	observations := make([]ObservationDocument, len(value.Hosts))
	for index, host := range value.Hosts {
		observationRaw, err := canonicalValue(host.Observation)
		if err != nil {
			return SelectionDocument{}, ProfileDocument{}, err
		}
		observation, err := DecodeObservation(observationRaw, allowFixture)
		if err != nil || observation.Digest != host.ObservationSHA256 {
			return SelectionDocument{}, ProfileDocument{}, fmt.Errorf("HOST_SELECTION_OBSERVATION_INVALID")
		}
		observations[index] = observation
	}
	expected, err := SelectPair(observations, registry, profile, capability)
	if err != nil || !bytes.Equal(expected.Canonical, canonical) {
		return SelectionDocument{}, ProfileDocument{}, fmt.Errorf("HOST_SELECTION_REPLAY_INVALID")
	}
	return SelectionDocument{Value: value, Canonical: canonical, Digest: digest(canonical)}, profile, nil
}

func pairEvidence(observations []ObservationDocument) ([]ObservationDocument, IndependenceProof, string, error) {
	if len(observations) != 2 {
		return nil, IndependenceProof{}, "", fmt.Errorf("EXACTLY_TWO_HOST_OBSERVATIONS_REQUIRED")
	}
	sorted := append([]ObservationDocument(nil), observations...)
	sort.Slice(sorted, func(i, j int) bool { return sorted[i].Digest < sorted[j].Digest })
	if sorted[0].Digest == sorted[1].Digest {
		return nil, IndependenceProof{}, "", fmt.Errorf("HOST_OBSERVATIONS_ALIASED")
	}
	left := proofValues(sorted[0].Value)
	right := proofValues(sorted[1].Value)
	entries := make([]IndependenceEntry, 0, len(independenceFields))
	for _, field := range independenceFields {
		if left[field] == right[field] {
			return nil, IndependenceProof{}, "", fmt.Errorf("HOST_INDEPENDENCE_ALIAS: %s", field)
		}
		entries = append(entries, IndependenceEntry{
			Field:       field,
			Host0SHA256: domainDigest("tetra.release.bootstrap-independence-field.v1:"+field, left[field]),
			Host1SHA256: domainDigest("tetra.release.bootstrap-independence-field.v1:"+field, right[field]),
		})
	}
	proof := IndependenceProof{
		Schema:  "tetra.release.bootstrap-host-independence-proof.v1",
		Entries: entries,
		ProofID: "",
	}
	raw, err := canonicalValue(proof)
	if err != nil {
		return nil, IndependenceProof{}, "", err
	}
	proof.ProofID, err = identityFromRaw("tetra.release.bootstrap-host-independence-proof.v1", raw, "proof_id")
	if err != nil {
		return nil, IndependenceProof{}, "", err
	}
	leasePair := domainDigest("tetra.release.bootstrap-host-lease-pair.v1", []string{sorted[0].Value.HostLeaseID, sorted[1].Value.HostLeaseID})
	return sorted, proof, leasePair, nil
}

func proofValues(value HostObservation) map[string]string {
	return map[string]string{
		"machine_id":                    value.Identities.MachineID,
		"tpm_ek_sha256":                 value.TPM.EKSHA256,
		"tpm_nonce_quote_sha256":        value.TPM.NonceQuoteSHA256,
		"host_lease_id":                 value.HostLeaseID,
		"kernel_sha256":                 value.MeasuredBoot.KernelSHA256,
		"kernel_config_sha256":          value.MeasuredBoot.KernelConfigSHA256,
		"kernel_recipe_sha256":          value.MeasuredBoot.KernelRecipeSHA256,
		"kernel_builder_root_sha256":    value.MeasuredBoot.KernelBuilderRootSHA256,
		"harness_source_sha256":         value.MeasuredBoot.HarnessSourceSHA256,
		"harness_executable_sha256":     value.MeasuredBoot.HarnessExecutableSHA256,
		"harness_builder_root_sha256":   value.MeasuredBoot.HarnessBuilderRootSHA256,
		"harness_implementation_sha256": value.MeasuredBoot.HarnessImplementationSHA256,
		"storage_id":                    value.Identities.StorageID,
		"backing_root_id":               value.Identities.BackingRootID,
	}
}

func backendSourceRoot(row BackendRow) (string, error) {
	value := struct {
		ExecutionCore string        `json:"execution_core"`
		SourceArchive SourceArchive `json:"source_archive"`
		Patch         PatchBinding  `json:"patch"`
	}{row.ExecutionCore, row.SourceArchive, row.Patch}
	return identityValue("tetra.release.vmm-backend-source-root.v1", value)
}

func identityValue(domain string, value any) (string, error) {
	payload, err := canonicalValue(value)
	if err != nil {
		return "", err
	}
	h := sha256.New()
	h.Write([]byte(domain))
	h.Write([]byte{0})
	var size [8]byte
	binary.BigEndian.PutUint64(size[:], uint64(len(payload)))
	h.Write(size[:])
	h.Write(payload)
	return hex.EncodeToString(h.Sum(nil)), nil
}

func identityFromRaw(domain string, raw []byte, key string) (string, error) {
	var value map[string]any
	if err := strictjson.Decode(raw, &value, strictjson.DefaultLimits()); err != nil {
		return "", err
	}
	delete(value, key)
	return identityValue(domain, value)
}

func domainDigest(domain string, value any) string {
	result, err := identityValue(domain, value)
	if err != nil {
		panic(err)
	}
	return result
}

func canonicalRaw(raw []byte) ([]byte, error) {
	if err := strictjson.Validate(raw, strictjson.DefaultLimits()); err != nil {
		return nil, err
	}
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.UseNumber()
	var value any
	if err := decoder.Decode(&value); err != nil {
		return nil, err
	}
	return json.Marshal(value)
}

func canonicalValue(value any) ([]byte, error) {
	raw, err := json.Marshal(value)
	if err != nil {
		return nil, err
	}
	return canonicalRaw(raw)
}

func decode(raw []byte, output any) error {
	limits := strictjson.DefaultLimits()
	limits.MaxInputBytes = maxContract
	return strictjson.Decode(raw, output, limits)
}

func digest(raw []byte) string {
	sum := sha256.Sum256(raw)
	return hex.EncodeToString(sum[:])
}

func validSHA(value string) bool {
	return len(value) == 64 && validLowerHex(value)
}

func validLowerHex(value string) bool {
	_, err := hex.DecodeString(value)
	return err == nil && value == strings.ToLower(value)
}

func validIdentity(value string) bool {
	return strings.TrimSpace(value) != "" && len(value) <= 256
}

func validRelative(value string) bool {
	if value == "" || filepath.IsAbs(value) || strings.ContainsRune(value, 0) {
		return false
	}
	clean := filepath.ToSlash(filepath.Clean(value))
	return clean == value && clean != "." && clean != ".." && !strings.HasPrefix(clean, "../")
}

func exactKeys(value map[string]any, keys []string) bool {
	if len(value) != len(keys) {
		return false
	}
	for _, key := range keys {
		if _, ok := value[key]; !ok {
			return false
		}
	}
	return true
}

func numberEquals(value any, expected uint64) bool {
	switch current := value.(type) {
	case json.Number:
		parsed, err := current.Int64()
		return err == nil && parsed >= 0 && uint64(parsed) == expected
	case float64:
		return current >= 0 && uint64(current) == expected && float64(uint64(current)) == current
	default:
		return false
	}
}

func stringSliceEquals(value any, expected []string) bool {
	items, ok := value.([]any)
	if !ok || len(items) != len(expected) {
		return false
	}
	for index := range items {
		if items[index] != expected[index] {
			return false
		}
	}
	return true
}

func cloneMap(value map[string]any) map[string]any {
	raw, err := json.Marshal(value)
	if err != nil {
		panic(err)
	}
	var result map[string]any
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.UseNumber()
	if err := decoder.Decode(&result); err != nil {
		panic(err)
	}
	return result
}

func readRegular(path string) ([]byte, error) {
	file, err := openRegular(path)
	if err != nil {
		return nil, err
	}
	defer file.Close()
	return io.ReadAll(io.LimitReader(file, maxContract+1))
}

func digestRegular(path string) (string, error) {
	file, err := openRegular(path)
	if err != nil {
		return "", err
	}
	defer file.Close()
	h := sha256.New()
	if _, err := io.Copy(h, file); err != nil {
		return "", err
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}

func openRegular(path string) (*os.File, error) {
	absolute, err := filepath.Abs(path)
	if err != nil {
		return nil, err
	}
	for current := absolute; ; current = filepath.Dir(current) {
		info, err := os.Lstat(current)
		if err != nil {
			return nil, err
		}
		if info.Mode()&os.ModeSymlink != 0 {
			return nil, fmt.Errorf("SYMLINK_PATH_REJECTED: %s", current)
		}
		parent := filepath.Dir(current)
		if parent == current {
			break
		}
	}
	info, err := os.Lstat(absolute)
	if err != nil {
		return nil, err
	}
	if !info.Mode().IsRegular() {
		return nil, fmt.Errorf("REGULAR_FILE_REQUIRED: %s", absolute)
	}
	return os.Open(absolute)
}
