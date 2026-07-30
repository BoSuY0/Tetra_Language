package dynamicbootstrap

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"
)

type testCapabilityReceipt struct {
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

func testRoot(t *testing.T) string {
	t.Helper()
	_, file, _, ok := runtime.Caller(0)
	if !ok {
		t.Fatal("caller unavailable")
	}
	return filepath.Clean(filepath.Join(filepath.Dir(file), "..", "..", ".."))
}

func testDigest(label string) string {
	sum := sha256.Sum256([]byte(label))
	return hex.EncodeToString(sum[:])
}

func testIdentity(domain string, value map[string]any, key string) string {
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
	for index := 0; index < 8; index++ {
		size[7-index] = byte(uint64(len(payload)) >> (index * 8))
	}
	h.Write(size[:])
	h.Write(payload)
	return hex.EncodeToString(h.Sum(nil))
}

func testObservationRaw(t *testing.T, vendor, suffix string) []byte {
	t.Helper()
	value := map[string]any{
		"schema":         ObservationSchema,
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
			"ek_sha256":          testDigest(suffix + ":tpm-ek"),
			"nonce_quote_sha256": testDigest(suffix + ":tpm-quote"),
		},
		"iommu": "enabled",
		"measured_boot": map[string]any{
			"kernel_sha256":                 testDigest(suffix + ":kernel"),
			"kernel_config_sha256":          testDigest(suffix + ":kernel-config"),
			"kernel_recipe_sha256":          testDigest(suffix + ":kernel-recipe"),
			"kernel_builder_root_sha256":    testDigest(suffix + ":kernel-builder"),
			"boot_pcrs_sha256":              testDigest(suffix + ":pcrs"),
			"initramfs_sha256":              testDigest(suffix + ":initramfs"),
			"harness_source_sha256":         testDigest(suffix + ":harness-source"),
			"harness_executable_sha256":     testDigest(suffix + ":harness-executable"),
			"harness_builder_root_sha256":   testDigest(suffix + ":harness-builder"),
			"harness_implementation_sha256": testDigest(suffix + ":harness-implementation"),
			"syscall_trace":                 true,
			"signer_chain_sha256":           testDigest(suffix + ":signer-chain"),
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
	value["observation_id"] = testIdentity(ObservationSchema, value, "observation_id")
	raw, err := json.Marshal(value)
	if err != nil {
		t.Fatal(err)
	}
	return raw
}

func mutateObservation(t *testing.T, raw []byte, mutate func(map[string]any)) []byte {
	t.Helper()
	var value map[string]any
	if err := json.Unmarshal(raw, &value); err != nil {
		t.Fatal(err)
	}
	mutate(value)
	value["observation_id"] = testIdentity(ObservationSchema, value, "observation_id")
	result, err := json.Marshal(value)
	if err != nil {
		t.Fatal(err)
	}
	return result
}

func loadAuthorities(t *testing.T) (ProfileDocument, RegistryDocument) {
	t.Helper()
	root := testRoot(t)
	profile, err := LoadProfile(filepath.Join(root, "docs/release/v1_0/dynamic-heterogeneous-bootstrap-host-profile.v2.json"))
	if err != nil {
		t.Fatal(err)
	}
	registry, err := LoadRegistry(filepath.Join(root, "docs/release/v1_0/bootstrap-vmm-backend-registry.v1.json"), root)
	if err != nil {
		t.Fatal(err)
	}
	return profile, registry
}

func capabilityRaw(t *testing.T, binding map[string]string, issued, expires time.Time) []byte {
	t.Helper()
	value := testCapabilityReceipt{
		Schema:               "tetra.external-capability-receipt.v1",
		CapabilityID:         CapabilityID,
		LeaseID:              "fixture-pair-lease",
		AttemptID:            "fixture-attempt",
		Profile:              ProfileID,
		IssuedAt:             issued.UTC().Format(time.RFC3339),
		ExpiresAt:            expires.UTC().Format(time.RFC3339),
		SingleAttempt:        true,
		CredentialNames:      []string{},
		AuthorizationClasses: []string{"external-compute-lease"},
		Fixture:              true,
		Binding:              binding,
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

func selectedFixture(t *testing.T) (SelectionDocument, []ObservationDocument, RegistryDocument, ProfileDocument, time.Time) {
	t.Helper()
	now := time.Date(2026, 7, 30, 12, 0, 0, 0, time.UTC)
	first, err := DecodeObservation(testObservationRaw(t, "GenuineIntel", "same-vendor-a"), true)
	if err != nil {
		t.Fatal(err)
	}
	second, err := DecodeObservation(testObservationRaw(t, "GenuineIntel", "same-vendor-b"), true)
	if err != nil {
		t.Fatal(err)
	}
	profile, registry := loadAuthorities(t)
	observations := []ObservationDocument{first, second}
	binding, err := ExpectedCapabilityBindings(observations, registry)
	if err != nil {
		t.Fatal(err)
	}
	capability, err := DecodeCapability(capabilityRaw(t, binding, now.Add(-time.Hour), now.Add(time.Hour)), now, true)
	if err != nil {
		t.Fatal(err)
	}
	selection, err := SelectPair(observations, registry, profile, capability)
	if err != nil {
		t.Fatal(err)
	}
	return selection, observations, registry, profile, now
}

func TestObservationAcceptsArbitraryPhysicalX8664CPUIdentity(t *testing.T) {
	for _, test := range []struct {
		vendor string
		suffix string
	}{
		{"GenuineIntel", "intel-i9-14900hx"},
		{"AuthenticAMD", "arbitrary-amd"},
		{"UnknownVndr!", "unknown-vendor"},
	} {
		observation, err := DecodeObservation(testObservationRaw(t, test.vendor, test.suffix), true)
		if err != nil {
			t.Fatalf("%s: %v", test.suffix, err)
		}
		if observation.Value.CPU.VendorRawHex != hex.EncodeToString([]byte(test.vendor)) {
			t.Fatalf("%s: vendor bytes changed", test.suffix)
		}
	}
}

func TestObservationRejectsInvalidPhysicalCapabilityGates(t *testing.T) {
	base := testObservationRaw(t, "GenuineIntel", "invalid")
	tests := map[string]func(map[string]any){
		"architecture": func(value map[string]any) { value["architecture"] = "aarch64" },
		"hypervisor": func(value map[string]any) {
			value["cpu"].(map[string]any)["hypervisor_cpuid_bit"] = true
		},
		"long-mode": func(value map[string]any) {
			value["cpu"].(map[string]any)["long_mode"] = false
		},
		"sse2":  func(value map[string]any) { value["cpu"].(map[string]any)["sse2"] = false },
		"ram":   func(value map[string]any) { value["physical_ram_bytes"] = float64(1024) },
		"tpm":   func(value map[string]any) { value["tpm"].(map[string]any)["fresh_quote"] = false },
		"iommu": func(value map[string]any) { value["iommu"] = "disabled" },
		"isolation": func(value map[string]any) {
			value["isolation"].(map[string]any)["network_absent"] = false
		},
		"unknown-field": func(value map[string]any) { value["unexpected"] = true },
	}
	for name, mutate := range tests {
		t.Run(name, func(t *testing.T) {
			if _, err := DecodeObservation(mutateObservation(t, base, mutate), true); err == nil {
				t.Fatal("invalid observation accepted")
			}
		})
	}
}

func TestSelectionAcceptsSameVendorIndependentHostsAndIsDeterministic(t *testing.T) {
	selection, observations, registry, _, _ := selectedFixture(t)
	if selection.Value.Hosts[0].ObservationSHA256 > selection.Value.Hosts[1].ObservationSHA256 {
		t.Fatal("hosts are not digest sorted")
	}
	if selection.Value.Hosts[0].BackendOrdinal != 0 || selection.Value.Hosts[1].BackendOrdinal != 1 {
		t.Fatal("backends are not assigned by stable ordinal")
	}
	reversed := []ObservationDocument{observations[1], observations[0]}
	binding, err := ExpectedCapabilityBindings(reversed, registry)
	if err != nil {
		t.Fatal(err)
	}
	now := time.Date(2026, 7, 30, 12, 0, 0, 0, time.UTC)
	capability, err := DecodeCapability(capabilityRaw(t, binding, now.Add(-time.Hour), now.Add(time.Hour)), now, true)
	if err != nil {
		t.Fatal(err)
	}
	profile, _ := loadAuthorities(t)
	again, err := SelectPair(reversed, registry, profile, capability)
	if err != nil {
		t.Fatal(err)
	}
	if string(selection.Canonical) != string(again.Canonical) {
		t.Fatal("input order changed deterministic selection")
	}
}

func TestSelectionRejectsAliasedHostIdentities(t *testing.T) {
	firstRaw := testObservationRaw(t, "GenuineIntel", "alias-a")
	secondRaw := testObservationRaw(t, "AuthenticAMD", "alias-b")
	tests := map[string]func(map[string]any, map[string]any){
		"machine": func(first, second map[string]any) {
			second["identities"].(map[string]any)["machine_id"] = first["identities"].(map[string]any)["machine_id"]
		},
		"tpm-ek": func(first, second map[string]any) {
			second["tpm"].(map[string]any)["ek_sha256"] = first["tpm"].(map[string]any)["ek_sha256"]
		},
		"tpm-quote": func(first, second map[string]any) {
			second["tpm"].(map[string]any)["nonce_quote_sha256"] = first["tpm"].(map[string]any)["nonce_quote_sha256"]
		},
		"lease": func(first, second map[string]any) { second["host_lease_id"] = first["host_lease_id"] },
		"kernel": func(first, second map[string]any) {
			second["measured_boot"].(map[string]any)["kernel_sha256"] = first["measured_boot"].(map[string]any)["kernel_sha256"]
		},
		"kernel-ancestry": func(first, second map[string]any) {
			second["measured_boot"].(map[string]any)["kernel_builder_root_sha256"] = first["measured_boot"].(map[string]any)["kernel_builder_root_sha256"]
		},
		"harness": func(first, second map[string]any) {
			second["measured_boot"].(map[string]any)["harness_source_sha256"] = first["measured_boot"].(map[string]any)["harness_source_sha256"]
		},
		"harness-ancestry": func(first, second map[string]any) {
			second["measured_boot"].(map[string]any)["harness_builder_root_sha256"] = first["measured_boot"].(map[string]any)["harness_builder_root_sha256"]
		},
		"storage": func(first, second map[string]any) {
			second["identities"].(map[string]any)["storage_id"] = first["identities"].(map[string]any)["storage_id"]
		},
		"backing-root": func(first, second map[string]any) {
			second["identities"].(map[string]any)["backing_root_id"] = first["identities"].(map[string]any)["backing_root_id"]
		},
	}
	for name, mutate := range tests {
		t.Run(name, func(t *testing.T) {
			var first, second map[string]any
			if err := json.Unmarshal(firstRaw, &first); err != nil {
				t.Fatal(err)
			}
			if err := json.Unmarshal(secondRaw, &second); err != nil {
				t.Fatal(err)
			}
			mutate(first, second)
			second["observation_id"] = testIdentity(ObservationSchema, second, "observation_id")
			firstBytes, _ := json.Marshal(first)
			secondBytes, _ := json.Marshal(second)
			firstDocument, err := DecodeObservation(firstBytes, true)
			if err != nil {
				t.Fatal(err)
			}
			secondDocument, err := DecodeObservation(secondBytes, true)
			if err != nil {
				t.Fatal(err)
			}
			_, registry := loadAuthorities(t)
			if _, err := ExpectedCapabilityBindings([]ObservationDocument{firstDocument, secondDocument}, registry); err == nil {
				t.Fatal("aliased pair accepted")
			}
		})
	}
}

func TestRegistryAndCapabilityMutationsFailClosed(t *testing.T) {
	selection, observations, registry, profile, now := selectedFixture(t)
	if _, _, err := DecodeSelection(selection.Canonical, testRoot(t), now, true); err != nil {
		t.Fatalf("baseline selection rejected: %v", err)
	}
	t.Run("expired", func(t *testing.T) {
		binding, err := ExpectedCapabilityBindings(observations, registry)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := DecodeCapability(capabilityRaw(t, binding, now.Add(-2*time.Hour), now.Add(-time.Hour)), now, true); err == nil {
			t.Fatal("expired capability accepted")
		}
	})
	t.Run("omission", func(t *testing.T) {
		binding, err := ExpectedCapabilityBindings(observations, registry)
		if err != nil {
			t.Fatal(err)
		}
		delete(binding, "lease_pair_sha256")
		if _, err := DecodeCapability(capabilityRaw(t, binding, now.Add(-time.Hour), now.Add(time.Hour)), now, true); err == nil {
			t.Fatal("incomplete capability accepted")
		}
	})
	t.Run("binding-substitution", func(t *testing.T) {
		binding, err := ExpectedCapabilityBindings(observations, registry)
		if err != nil {
			t.Fatal(err)
		}
		binding["host_0_observation_sha256"] = strings.Repeat("0", 64)
		capability, err := DecodeCapability(capabilityRaw(t, binding, now.Add(-time.Hour), now.Add(time.Hour)), now, true)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := SelectPair(observations, registry, profile, capability); err == nil {
			t.Fatal("substituted observation digest accepted")
		}
	})
	t.Run("lease-substitution", func(t *testing.T) {
		binding, err := ExpectedCapabilityBindings(observations, registry)
		if err != nil {
			t.Fatal(err)
		}
		binding["lease_pair_sha256"] = strings.Repeat("3", 64)
		capability, err := DecodeCapability(capabilityRaw(t, binding, now.Add(-time.Hour), now.Add(time.Hour)), now, true)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := SelectPair(observations, registry, profile, capability); err == nil {
			t.Fatal("substituted lease pair accepted")
		}
	})
	t.Run("backend-registry-binding-substitution", func(t *testing.T) {
		binding, err := ExpectedCapabilityBindings(observations, registry)
		if err != nil {
			t.Fatal(err)
		}
		binding["backend_registry_sha256"] = strings.Repeat("4", 64)
		capability, err := DecodeCapability(capabilityRaw(t, binding, now.Add(-time.Hour), now.Add(time.Hour)), now, true)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := SelectPair(observations, registry, profile, capability); err == nil {
			t.Fatal("substituted backend registry binding accepted")
		}
	})
	t.Run("selection-replay-after-lease-expiry", func(t *testing.T) {
		if _, _, err := DecodeSelection(selection.Canonical, testRoot(t), now.Add(2*time.Hour), true); err == nil {
			t.Fatal("selection replay after capability expiry accepted")
		}
	})
	t.Run("registry-row-substitution", func(t *testing.T) {
		var value map[string]any
		if err := json.Unmarshal(registry.Canonical, &value); err != nil {
			t.Fatal(err)
		}
		rows := value["rows"].([]any)
		rows[0].(map[string]any)["backend_id"] = "unregistered-vmm"
		value["registry_id"] = testIdentity(RegistrySchema, value, "registry_id")
		raw, _ := json.Marshal(value)
		if _, err := DecodeRegistry(raw, testRoot(t)); err == nil {
			t.Fatal("substituted backend accepted")
		}
	})
	t.Run("selection-host-swap", func(t *testing.T) {
		var value map[string]any
		if err := json.Unmarshal(selection.Canonical, &value); err != nil {
			t.Fatal(err)
		}
		hosts := value["hosts"].([]any)
		hosts[0], hosts[1] = hosts[1], hosts[0]
		value["selection_id"] = testIdentity(SelectionSchema, value, "selection_id")
		raw, _ := json.Marshal(value)
		if _, _, err := DecodeSelection(raw, testRoot(t), now, true); err == nil {
			t.Fatal("swapped slots accepted")
		}
	})
	t.Run("selection-backend-substitution", func(t *testing.T) {
		var value map[string]any
		if err := json.Unmarshal(selection.Canonical, &value); err != nil {
			t.Fatal(err)
		}
		hosts := value["hosts"].([]any)
		hosts[0].(map[string]any)["backend_id"] = "bochs-3.0"
		value["selection_id"] = testIdentity(SelectionSchema, value, "selection_id")
		raw, _ := json.Marshal(value)
		if _, _, err := DecodeSelection(raw, testRoot(t), now, true); err == nil {
			t.Fatal("substituted backend accepted")
		}
	})
}

func TestInitialRegistryRejectsInPlaceBackendAppend(t *testing.T) {
	_, registry := loadAuthorities(t)
	value := registry.Value
	row := BackendRow{
		Ordinal:       2,
		BackendID:     "unapproved-vmm-1.0",
		Version:       "1.0",
		ExecutionCore: "independent-interpreter",
		SourceArchive: SourceArchive{
			SourceID: "SL-UNAPPROVED-1_0",
			URL:      "https://invalid.example/unapproved-vmm-1.0.tar.xz",
			Bytes:    1234,
			SHA256:   testDigest("unapproved-source"),
		},
		Patch: PatchBinding{
			Path:   value.Rows[0].Patch.Path,
			SHA256: value.Rows[0].Patch.SHA256,
		},
		Launcher: "UNAPPROVED_LAUNCHER",
	}
	var err error
	row.SourceRootSHA256, err = backendSourceRoot(row)
	if err != nil {
		t.Fatal(err)
	}
	rowRaw, err := canonicalValue(row)
	if err != nil {
		t.Fatal(err)
	}
	row.RowID, err = identityFromRaw(
		"tetra.release.vmm-backend-row.v1", rowRaw, "row_id",
	)
	if err != nil {
		t.Fatal(err)
	}
	value.Rows = append(value.Rows, row)
	value.RowCount = uint64(len(value.Rows))
	value.RegistryID = ""
	raw, err := canonicalValue(value)
	if err != nil {
		t.Fatal(err)
	}
	value.RegistryID, err = identityFromRaw(
		RegistrySchema, raw, "registry_id",
	)
	if err != nil {
		t.Fatal(err)
	}
	raw, err = canonicalValue(value)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := DecodeRegistry(raw, testRoot(t)); err == nil {
		t.Fatal("initial registry accepted an in-place appended backend")
	}
}
