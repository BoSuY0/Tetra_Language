package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"syscall"
	"testing"
	"time"

	"tetra_language/tools/internal/v1roadmapexec/canonical"
)

func validReceipt(t *testing.T, site, lease, attempt, domain string) []byte {
	t.Helper()
	receipt := capabilityReceipt{
		Schema: "tetra.external-capability-receipt.v1", CapabilityID: capabilityID,
		LeaseID: lease, AttemptID: attempt, Profile: profileID,
		IssuedAt: "2026-08-26T00:00:00Z", ExpiresAt: "2026-08-27T00:00:00Z",
		SingleAttempt: true, CredentialNames: []string{},
		AuthorizationClasses: []string{"external-network-read"}, Fixture: false,
		Binding: capabilityBinding{
			SiteID: site, IndependenceDomain: domain, DestinationSetSHA256: destinationSetSHA256,
			RecipeID: recipeID, CommandRegistryID: registryID, NetworkPolicy: networkPolicy,
			CredentialAbsenceProof: keyringSHA256, RepositoryAbsenceProof: caBundleSHA256,
			SingleDNSResolution: true,
		},
	}
	identity, err := capabilityReceiptIdentity(receipt)
	if err != nil {
		t.Fatal(err)
	}
	receipt.ReceiptSHA256 = identity
	raw, err := json.Marshal(receipt)
	if err != nil {
		t.Fatal(err)
	}
	jcs, err := canonical.Canonicalize(raw)
	if err != nil {
		t.Fatal(err)
	}
	return append(jcs, '\n')
}

func TestParseExactCommandGrammar(t *testing.T) {
	if _, err := parseCaptureOptions([]string{
		"--site", "HOST_I", "--capability-receipt", "/r", "--keyring", "/k",
		"--output-root", intelOutput,
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := parsePairOptions([]string{
		"--intel-root", intelOutput, "--amd-root", amdOutput,
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := parseCaptureOptions([]string{
		"--site", "intel", "--capability-receipt", "/r", "--keyring", "/k",
		"--output-root", intelOutput,
	}); err == nil {
		t.Fatal("lowercase legacy site unexpectedly accepted")
	}
}

func TestActiveNativeV33AuthorityConstants(t *testing.T) {
	if recipePath != "docs/release/v1_0/native-bootstrap-recipe.v19.json" ||
		recipeSHA256 != "ca9fa224e37f24352b6228ee3f04f050a4ea2e98bbea636ea0a82beb9874ef6f" ||
		recipeID != "6a08c489183bfbf73754a80d5f5cb415078611aaf9ae6281dac9a4835b543930" ||
		registryID != "014d58aabb617ae62ffe375c642702352e7f489ee442786a067942934c13db60" ||
		destinationSetSHA256 != "8df992410d371b455fca1601260c010fd7cb9d267ae082a82cd77570eb393417" ||
		intelOutput != "reports/v1_0/provenance/native-toolchain-v33/source-intel" ||
		amdOutput != "reports/v1_0/provenance/native-toolchain-v33/source-amd" {
		t.Fatal("active Native V33 authority constants drifted")
	}
	if v31RecipePath == "" || v31IntelOutput == "" || v31AMDOutput == "" {
		t.Fatal("historical Native V31 authority constants are absent")
	}
}

func TestCapabilityReceiptIsExactAndCurrent(t *testing.T) {
	root := t.TempDir()
	path := root + "/receipt.json"
	if err := os.WriteFile(
		path, validReceipt(t, "HOST_I", "lease-i", "attempt-i", "domain-i"), 0o600,
	); err != nil {
		t.Fatal(err)
	}
	now := time.Date(2026, 8, 26, 12, 0, 0, 0, time.UTC)
	_, receipt, err := loadCapabilityReceipt(path, "HOST_I", now, true)
	if err != nil {
		t.Fatal(err)
	}
	if receipt.Binding.NetworkPolicy != networkPolicy || receipt.Fixture {
		t.Fatalf("unexpected receipt: %#v", receipt)
	}

	var value map[string]any
	if err := json.Unmarshal(
		validReceipt(t, "HOST_I", "lease-i", "attempt-i", "domain-i"), &value,
	); err != nil {
		t.Fatal(err)
	}
	value["binding"].(map[string]any)["proxy_url"] = "http://127.0.0.1:1"
	mutated, _ := json.Marshal(value)
	mutated, _ = canonical.Canonicalize(mutated)
	if err := os.WriteFile(path, append(mutated, '\n'), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, _, err := loadCapabilityReceipt(path, "HOST_I", now, true); err == nil {
		t.Fatal("proxy-bearing receipt unexpectedly accepted")
	}
}

func TestPairReadbackAcceptsReceiptAfterLeaseExpiry(t *testing.T) {
	root := t.TempDir()
	path := root + "/receipt.json"
	if err := os.WriteFile(
		path, validReceipt(t, "HOST_I", "lease-i", "attempt-i", "domain-i"), 0o600,
	); err != nil {
		t.Fatal(err)
	}
	afterExpiry := time.Date(2026, 8, 28, 0, 0, 0, 0, time.UTC)
	if _, _, err := loadCapabilityReceipt(path, "HOST_I", afterExpiry, true); err == nil {
		t.Fatal("expired receipt unexpectedly authorized capture")
	}
	if _, _, err := loadCapabilityReceipt(path, "HOST_I", afterExpiry, false); err != nil {
		t.Fatalf("historical pair readback rejected: %v", err)
	}
}

func TestPairRequiresIndependentSites(t *testing.T) {
	intel := capabilityReceipt{
		LeaseID: "lease-i", AttemptID: "attempt-i",
		Binding: capabilityBinding{SiteID: "HOST_I", IndependenceDomain: "domain-i"},
	}
	amd := capabilityReceipt{
		LeaseID: "lease-a", AttemptID: "attempt-a",
		Binding: capabilityBinding{SiteID: "HOST_A", IndependenceDomain: "domain-a"},
	}
	if err := validatePairIndependence(intel, amd); err != nil {
		t.Fatal(err)
	}
	amd.Binding.IndependenceDomain = intel.Binding.IndependenceDomain
	if err := validatePairIndependence(intel, amd); err == nil {
		t.Fatal("aliased independence domain unexpectedly accepted")
	}
}

func TestSealedMemfdHasAllSeals(t *testing.T) {
	if testing.Short() {
		t.Skip("requires Linux memfd")
	}
	file, err := sealedMemfd("test", []byte("sealed"))
	if err != nil {
		t.Fatal(err)
	}
	defer file.Close()
	seals, _, errno := syscall.Syscall(syscall.SYS_FCNTL, file.Fd(), fGetSeals, 0)
	if errno != 0 || seals&allSeals != allSeals {
		t.Fatalf("seals=%x errno=%v", seals, errno)
	}
	flags, _, errno := syscall.Syscall(syscall.SYS_FCNTL, file.Fd(), syscall.F_GETFL, 0)
	if errno != 0 || int(flags)&syscall.O_ACCMODE != syscall.O_RDONLY {
		t.Fatalf("sealed input access=%x errno=%v", flags, errno)
	}
}

func TestNewWriteOnlyOutputHasRequiredAccess(t *testing.T) {
	file, err := newWriteOnlyOutput(filepath.Join(t.TempDir(), "output"))
	if err != nil {
		t.Fatal(err)
	}
	defer file.Close()
	flags, _, errno := syscall.Syscall(syscall.SYS_FCNTL, file.Fd(), syscall.F_GETFL, 0)
	if errno != 0 || int(flags)&syscall.O_ACCMODE != syscall.O_WRONLY {
		t.Fatalf("output access=%x errno=%v", flags, errno)
	}
}

func TestBuildEnvironmentReplacesSensitiveControls(t *testing.T) {
	environment := replacedEnvironment(
		[]string{"HOME=/home/test", "GOCACHE=/wrong", "GOPROXY=https://proxy.invalid"},
		map[string]string{"GOCACHE": "/exact", "GOPROXY": "off"},
	)
	want := map[string]int{"GOCACHE=/exact": 1, "GOPROXY=off": 1}
	for _, row := range environment {
		if row == "GOCACHE=/wrong" || row == "GOPROXY=https://proxy.invalid" {
			t.Fatalf("stale environment row retained: %s", row)
		}
		if _, ok := want[row]; ok {
			want[row]--
		}
	}
	for row, count := range want {
		if count != 0 {
			t.Fatalf("replacement row count for %s: %d", row, count)
		}
	}
}
