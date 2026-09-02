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

func TestActiveNativeV62AuthorityConstants(t *testing.T) {
	if recipePath != "docs/release/v1_0/native-bootstrap-recipe.v48.json" ||
		recipeSHA256 != "d1e6077ed5f360d49da35ebf315d5bf570b03da591c4654f71763f24174978d4" ||
		recipeID != "a524d4e9fd83bdaac06afbb020f3fd0c286e5ecee67e4f09eddaaa278c75597f" ||
		registryID != "028b65f126cff88f16091566d2afd2c412e17f8b2206064de5eead9d740757eb" ||
		destinationSetSHA256 != "7c216c0496852d08141eb0f28fcaf23623fcac5bd05ee136a554c018a05062d5" ||
		intelOutput != "reports/v1_0/provenance/native-toolchain-v62/source-intel" ||
		amdOutput != "reports/v1_0/provenance/native-toolchain-v62/source-amd" {
		t.Fatal("active Native V62 authority constants drifted")
	}
	if v61RecipePath == "" || v61RecipeSHA256 == "" || v61RegistryID == "" ||
		v61DestinationSetSHA256 == "" || v61IntelOutput == "" || v61AMDOutput == "" ||
		v60RecipePath == "" || v60RecipeSHA256 == "" || v60RegistryID == "" ||
		v60DestinationSetSHA256 == "" || v60IntelOutput == "" || v60AMDOutput == "" ||
		v59RecipePath == "" || v59RecipeSHA256 == "" || v59RegistryID == "" ||
		v59DestinationSetSHA256 == "" || v59IntelOutput == "" || v59AMDOutput == "" ||
		v58RecipePath == "" || v58RecipeSHA256 == "" || v58RegistryID == "" ||
		v58DestinationSetSHA256 == "" || v58IntelOutput == "" || v58AMDOutput == "" ||
		v57RecipePath == "" || v57RecipeSHA256 == "" || v57RegistryID == "" ||
		v57DestinationSetSHA256 == "" || v57IntelOutput == "" || v57AMDOutput == "" ||
		v56RecipePath == "" || v56RecipeSHA256 == "" || v56RegistryID == "" ||
		v56DestinationSetSHA256 == "" || v56IntelOutput == "" || v56AMDOutput == "" ||
		v55RecipePath == "" || v55RecipeSHA256 == "" || v55RegistryID == "" ||
		v55DestinationSetSHA256 == "" || v55IntelOutput == "" || v55AMDOutput == "" ||
		v54RecipePath == "" || v54RecipeSHA256 == "" || v54RegistryID == "" ||
		v54DestinationSetSHA256 == "" || v54IntelOutput == "" || v54AMDOutput == "" ||
		v53RecipePath == "" || v53RecipeSHA256 == "" || v53RegistryID == "" ||
		v53DestinationSetSHA256 == "" || v53IntelOutput == "" || v53AMDOutput == "" ||
		v52RecipePath == "" || v52RecipeSHA256 == "" || v52RegistryID == "" ||
		v52DestinationSetSHA256 == "" || v52IntelOutput == "" || v52AMDOutput == "" ||
		v51RecipePath == "" || v51RecipeSHA256 == "" || v51RegistryID == "" ||
		v51DestinationSetSHA256 == "" || v51IntelOutput == "" || v51AMDOutput == "" ||
		v50RecipePath == "" || v50RecipeSHA256 == "" || v50RegistryID == "" ||
		v50DestinationSetSHA256 == "" || v50IntelOutput == "" || v50AMDOutput == "" ||
		v49RecipePath == "" || v49RecipeSHA256 == "" || v49RegistryID == "" ||
		v49DestinationSetSHA256 == "" || v49IntelOutput == "" || v49AMDOutput == "" ||
		v48RecipePath == "" || v48RecipeSHA256 == "" || v48RegistryID == "" ||
		v48DestinationSetSHA256 == "" || v48IntelOutput == "" || v48AMDOutput == "" ||
		v47RecipePath == "" || v47RecipeSHA256 == "" || v47RegistryID == "" ||
		v47DestinationSetSHA256 == "" || v47IntelOutput == "" || v47AMDOutput == "" ||
		v46RecipePath == "" || v46RecipeSHA256 == "" || v46RegistryID == "" ||
		v46DestinationSetSHA256 == "" || v46IntelOutput == "" || v46AMDOutput == "" ||
		v45RecipePath == "" || v45RecipeSHA256 == "" || v45RegistryID == "" ||
		v45DestinationSetSHA256 == "" || v45IntelOutput == "" || v45AMDOutput == "" ||
		v44RecipePath == "" || v44RecipeSHA256 == "" || v44RegistryID == "" ||
		v44DestinationSetSHA256 == "" || v44IntelOutput == "" || v44AMDOutput == "" ||
		v43RecipePath == "" || v43RecipeSHA256 == "" || v43RegistryID == "" ||
		v43DestinationSetSHA256 == "" || v43IntelOutput == "" || v43AMDOutput == "" ||
		v42RecipePath == "" || v42RecipeSHA256 == "" || v42RegistryID == "" ||
		v42DestinationSetSHA256 == "" || v42IntelOutput == "" || v42AMDOutput == "" ||
		v41RecipePath == "" || v41RecipeSHA256 == "" || v41RegistryID == "" ||
		v41DestinationSetSHA256 == "" || v41IntelOutput == "" || v41AMDOutput == "" ||
		v40RecipePath == "" || v40RecipeSHA256 == "" || v40RegistryID == "" ||
		v40DestinationSetSHA256 == "" || v40IntelOutput == "" || v40AMDOutput == "" ||
		v39RecipePath == "" || v39RecipeSHA256 == "" || v39RegistryID == "" ||
		v39DestinationSetSHA256 == "" || v39IntelOutput == "" || v39AMDOutput == "" ||
		v38RecipePath == "" || v38RecipeSHA256 == "" || v38RegistryID == "" ||
		v38DestinationSetSHA256 == "" || v38IntelOutput == "" || v38AMDOutput == "" ||
		v37RecipePath == "" || v37RecipeSHA256 == "" || v37RegistryID == "" ||
		v37DestinationSetSHA256 == "" || v37IntelOutput == "" || v37AMDOutput == "" ||
		v36RecipePath == "" || v36RecipeSHA256 == "" || v36RegistryID == "" ||
		v36DestinationSetSHA256 == "" || v36IntelOutput == "" || v36AMDOutput == "" ||
		v35RecipePath == "" || v35RecipeSHA256 == "" || v35RegistryID == "" ||
		v35DestinationSetSHA256 == "" || v35IntelOutput == "" || v35AMDOutput == "" ||
		v34RecipePath == "" || v34RecipeSHA256 == "" || v34RegistryID == "" ||
		v34DestinationSetSHA256 == "" || v34IntelOutput == "" || v34AMDOutput == "" ||
		v31RecipePath == "" || v31IntelOutput == "" || v31AMDOutput == "" {
		t.Fatal("historical Native authority constants are absent")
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
