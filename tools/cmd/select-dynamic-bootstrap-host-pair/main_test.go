package main

import (
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
	"time"

	"tetra_language/tools/internal/dynamicbootstrap"
)

type selectorCapabilityReceipt struct {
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

func selectorDigest(value string) string {
	sum := sha256.Sum256([]byte(value))
	return hex.EncodeToString(sum[:])
}

func selectorIdentity(domain string, value map[string]any, key string) string {
	body := make(map[string]any, len(value)-1)
	for name, item := range value {
		if name != key {
			body[name] = item
		}
	}
	payload, err := json.Marshal(body)
	if err != nil {
		panic(err)
	}
	h := sha256.New()
	h.Write([]byte(domain))
	h.Write([]byte{0})
	var size [8]byte
	binary.BigEndian.PutUint64(size[:], uint64(len(payload)))
	h.Write(size[:])
	h.Write(payload)
	return hex.EncodeToString(h.Sum(nil))
}

func selectorObservation(t *testing.T, vendor, suffix string) []byte {
	t.Helper()
	value := map[string]any{
		"schema":         dynamicbootstrap.ObservationSchema,
		"observation_id": "",
		"captured_at":    "2026-07-30T12:00:00Z",
		"host_lease_id":  "fixture-host-lease-" + suffix,
		"architecture":   "x86_64",
		"cpu": map[string]any{
			"vendor_raw_hex":       hex.EncodeToString([]byte(vendor)),
			"family":               6,
			"model":                183,
			"stepping":             1,
			"long_mode":            true,
			"sse2":                 true,
			"hypervisor_cpuid_bit": false,
		},
		"physical_ram_bytes": uint64(17_179_869_184),
		"tpm": map[string]any{
			"version":            "2.0",
			"measured_boot":      true,
			"cas_nonce_quote":    true,
			"fresh_quote":        true,
			"ek_sha256":          selectorDigest(suffix + ":tpm-ek"),
			"nonce_quote_sha256": selectorDigest(suffix + ":tpm-quote"),
		},
		"iommu": "enabled",
		"measured_boot": map[string]any{
			"kernel_sha256":                 selectorDigest(suffix + ":kernel"),
			"kernel_config_sha256":          selectorDigest(suffix + ":kernel-config"),
			"kernel_recipe_sha256":          selectorDigest(suffix + ":kernel-recipe"),
			"kernel_builder_root_sha256":    selectorDigest(suffix + ":kernel-builder"),
			"boot_pcrs_sha256":              selectorDigest(suffix + ":pcrs"),
			"initramfs_sha256":              selectorDigest(suffix + ":initramfs"),
			"harness_source_sha256":         selectorDigest(suffix + ":harness-source"),
			"harness_executable_sha256":     selectorDigest(suffix + ":harness-executable"),
			"harness_builder_root_sha256":   selectorDigest(suffix + ":harness-builder"),
			"harness_implementation_sha256": selectorDigest(suffix + ":harness-implementation"),
			"syscall_trace":                 true,
			"signer_chain_sha256":           selectorDigest(suffix + ":signer-chain"),
		},
		"isolation": map[string]any{
			"network_absent":     true,
			"swap_absent":        true,
			"zram_absent":        true,
			"zswap_enabled":      false,
			"overcommit_memory":  2,
			"overcommit_ratio":   100,
			"overcommit_kbytes":  0,
			"memory_max":         uint64(12_884_901_888),
			"memory_high":        uint64(11_811_160_064),
			"memory_swap_max":    0,
			"memory_oom_group":   true,
			"pids_max":           64,
			"zero_memory_events": true,
		},
		"identities": map[string]any{
			"machine_id":      "fixture-machine-" + suffix,
			"storage_id":      "fixture-storage-" + suffix,
			"backing_root_id": "fixture-backing-" + suffix,
		},
		"fixture": true,
	}
	value["observation_id"] = selectorIdentity(
		dynamicbootstrap.ObservationSchema, value, "observation_id",
	)
	raw, err := json.Marshal(value)
	if err != nil {
		t.Fatal(err)
	}
	return raw
}

func selectorCapability(t *testing.T, bindings map[string]string, now time.Time) []byte {
	t.Helper()
	value := selectorCapabilityReceipt{
		Schema:               "tetra.external-capability-receipt.v1",
		CapabilityID:         dynamicbootstrap.CapabilityID,
		LeaseID:              "fixture-pair-lease",
		AttemptID:            "fixture-attempt",
		Profile:              dynamicbootstrap.ProfileID,
		IssuedAt:             now.Add(-time.Hour).Format(time.RFC3339),
		ExpiresAt:            now.Add(time.Hour).Format(time.RFC3339),
		SingleAttempt:        true,
		CredentialNames:      []string{},
		AuthorizationClasses: []string{"external-compute-lease"},
		Fixture:              true,
		Binding:              bindings,
	}
	payload, err := json.Marshal(value)
	if err != nil {
		t.Fatal(err)
	}
	h := sha256.New()
	h.Write([]byte("tetra.external-capability-receipt.v1\x00"))
	h.Write(payload)
	value.ReceiptSHA256 = hex.EncodeToString(h.Sum(nil))
	payload, err = json.Marshal(value)
	if err != nil {
		t.Fatal(err)
	}
	return payload
}

func TestSelectorRequiresExactlyTwoObservationFlags(t *testing.T) {
	for name, args := range map[string][]string{
		"zero": {},
		"one": {
			"--host-observation", "one.json",
			"--backend-registry", "registry.json",
			"--capability-receipt", "capability.json",
			"--out", "selection.json",
		},
		"three": {
			"--host-observation", "one.json",
			"--host-observation", "two.json",
			"--host-observation", "three.json",
			"--backend-registry", "registry.json",
			"--capability-receipt", "capability.json",
			"--out", "selection.json",
		},
	} {
		t.Run(name, func(t *testing.T) {
			if err := execute(args, time.Now(), true); err == nil {
				t.Fatal("invalid host-observation cardinality accepted")
			}
		})
	}
}

func TestSelectorRejectsLegacyProfileAliases(t *testing.T) {
	args := []string{
		"--host-observation", "one.json",
		"--host-observation", "two.json",
		"--backend-registry", "registry.json",
		"--capability-receipt", "capability.json",
		"--out", "selection.json",
		"--profile", "intel-qemu",
	}
	if err := execute(args, time.Now(), true); err == nil {
		t.Fatal("legacy profile alias accepted")
	}
}

func TestSelectorWritesAValidatedNoReplaceSelection(t *testing.T) {
	root := filepath.Clean(filepath.Join("..", "..", ".."))
	profile, err := dynamicbootstrap.LoadProfile(
		filepath.Join(root, "docs/release/v1_0/dynamic-heterogeneous-bootstrap-host-profile.v2.json"),
	)
	if err != nil {
		t.Fatal(err)
	}
	registryPath := filepath.Join(root, "docs/release/v1_0/bootstrap-vmm-backend-registry.v1.json")
	registry, err := dynamicbootstrap.LoadRegistry(registryPath, root)
	if err != nil {
		t.Fatal(err)
	}
	now := time.Date(2026, 7, 30, 12, 0, 0, 0, time.UTC)
	first, err := dynamicbootstrap.DecodeObservation(selectorObservation(t, "GenuineIntel", "selector-a"), true)
	if err != nil {
		t.Fatal(err)
	}
	second, err := dynamicbootstrap.DecodeObservation(selectorObservation(t, "GenuineIntel", "selector-b"), true)
	if err != nil {
		t.Fatal(err)
	}
	bindings, err := dynamicbootstrap.ExpectedCapabilityBindings(
		[]dynamicbootstrap.ObservationDocument{first, second}, registry,
	)
	if err != nil {
		t.Fatal(err)
	}
	capability, err := dynamicbootstrap.DecodeCapability(
		selectorCapability(t, bindings, now), now, true,
	)
	if err != nil {
		t.Fatal(err)
	}
	expected, err := dynamicbootstrap.SelectPair(
		[]dynamicbootstrap.ObservationDocument{first, second},
		registry,
		profile,
		capability,
	)
	if err != nil {
		t.Fatal(err)
	}
	temp := t.TempDir()
	firstPath := filepath.Join(temp, "first.json")
	secondPath := filepath.Join(temp, "second.json")
	capabilityPath := filepath.Join(temp, "capability.json")
	out := filepath.Join(temp, "selection.json")
	if err := os.WriteFile(firstPath, first.Canonical, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(secondPath, second.Canonical, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(capabilityPath, capability.Canonical, 0o600); err != nil {
		t.Fatal(err)
	}
	args := []string{
		"--host-observation", secondPath,
		"--host-observation", firstPath,
		"--backend-registry", registryPath,
		"--capability-receipt", capabilityPath,
		"--out", out,
	}
	if err := execute(args, now, true); err != nil {
		t.Fatal(err)
	}
	actual, err := os.ReadFile(out)
	if err != nil {
		t.Fatal(err)
	}
	if string(actual) != string(append(expected.Canonical, '\n')) {
		t.Fatal("selector output differs from deterministic selection")
	}
	if err := execute(args, now, true); err == nil {
		t.Fatal("selector replaced an existing output")
	}
}
