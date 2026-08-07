package nativebootstrapcapture

import (
	"context"
	"crypto/sha256"
	"crypto/tls"
	"encoding/hex"
	"encoding/json"
	"encoding/pem"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func digestOf(value string) string {
	sum := sha256.Sum256([]byte(value))
	return hex.EncodeToString(sum[:])
}

func validLock() SourceLock {
	return SourceLock{
		Schema:        "tetra.release.native-bootstrap-source-lock.v2",
		SchemaVersion: 2,
		Rows: []SourceRow{{
			SourceID: "go-bootstrap", Kind: "archive", Project: "go",
			Version:  "6dea79a07ad81332253a1ea1d52bbdbb50a3ed2f",
			Filename: "go-bootstrap.tar.gz", InitialURL: "https://example.invalid/go.tar.gz",
			RedirectStatuses: []int{}, TerminalHost: "example.invalid",
			TerminalNormalizedPath: "/go.tar.gz", ExpectedSize: 3,
			SHA256: strings.Repeat("a", 64), AuthenticationMode: "WEBPKI_COUNCIL_DIGEST",
			AuthenticationObjects: []string{"council-digest"}, VerificationLevel: "V1_000A_AUTHENTICATED",
			DirectConsumers: []string{"V1-000H"}, InvalidationDescendants: []string{"V1-000H"},
		}},
	}
}

func validCapture(site, lease, attempt string, fixture bool) CaptureReceipt {
	capabilityHash := strings.Repeat("1", 64)
	if site == "amd" {
		capabilityHash = strings.Repeat("2", 64)
	}
	return CaptureReceipt{
		Schema: "tetra.release.native-bootstrap-capture-receipt.v1",
		SiteID: site, LeaseID: lease, AttemptID: attempt,
		CapabilityID:            "CAP-NATIVE-SOURCE-CAPTURE-V1",
		CapabilityReceiptSHA256: capabilityHash,
		SourceLockSHA256:        strings.Repeat("b", 64), ProxyOnly: true,
		AuthenticationMatrixHash: strings.Repeat("c", 64),
		SingleAttempt:            true, Fixture: fixture,
		Rows: []CapturedSource{{SourceID: "go-bootstrap", Bytes: 3,
			SHA256: strings.Repeat("a", 64), CASPath: "sha256/aa/" + strings.Repeat("a", 62),
			AuthenticationVerdict: "PASS"}},
	}
}

func TestValidateSourceLockAndPair(t *testing.T) {
	lock := validLock()
	if err := ValidateSourceLock(lock); err != nil {
		t.Fatal(err)
	}
	intel := validCapture("intel", "lease-intel", "attempt-intel", false)
	amd := validCapture("amd", "lease-amd", "attempt-amd", false)
	result, err := VerifyPair(lock, intel, amd)
	if err != nil {
		t.Fatal(err)
	}
	if result.PromotionEligible || result.Verdict != "CAPTURE_MATCH" {
		t.Fatalf("unexpected pair result: %#v", result)
	}
}

func TestPairRejectsAliasingAndFixturePromotion(t *testing.T) {
	lock := validLock()
	intel := validCapture("intel", "same", "attempt-intel", false)
	amd := validCapture("amd", "same", "attempt-amd", false)
	if _, err := VerifyPair(lock, intel, amd); err == nil || !strings.Contains(err.Error(), "LEASE_ALIAS") {
		t.Fatalf("lease alias error = %v", err)
	}
	intel = validCapture("intel", "lease-intel", "attempt-intel", true)
	amd = validCapture("amd", "lease-amd", "attempt-amd", true)
	result, err := VerifyPair(lock, intel, amd)
	if err != nil {
		t.Fatal(err)
	}
	if result.PromotionEligible || result.Verdict != "FIXTURE_ONLY" {
		t.Fatalf("fixture promoted: %#v", result)
	}
}

func TestStrictJSONRejectsDuplicateAndUnknownFields(t *testing.T) {
	directory := t.TempDir()
	for name, body := range map[string]string{
		"duplicate.json":        `{"schema":"x","schema":"x"}`,
		"unknown.json":          `{"schema":"tetra.release.native-bootstrap-source-lock.v2","schema_version":2,"rows":[],"unknown":true}`,
		"omitted-nullable.json": `{"schema":"tetra.release.native-bootstrap-source-lock.v2","schema_version":2,"rows":[{"source_id":"x","kind":"archive","project":"x","version":"1","filename":"x.tar","initial_url":"https://example.invalid/x.tar","redirect_statuses":[],"terminal_host":"example.invalid","terminal_normalized_path":"/x.tar","expected_size":1,"sha256":"aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa","authentication_mode":"WEBPKI_PLUS_COUNCIL_SHA256","authentication_objects":["x"],"verification_level":"AUDIT_BYTES_VERIFIED","direct_consumers":["V1-000H"],"invalidation_descendants":["V1-000H"]}]}`,
	} {
		path := filepath.Join(directory, name)
		if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
		var value SourceLock
		if err := LoadStrictJSON(path, &value, 1<<20); err == nil {
			t.Fatalf("%s accepted", name)
		}
	}
}

func TestStreamCASPublishesOnlyExactContent(t *testing.T) {
	root := t.TempDir()
	content := "abc\n"
	row := SourceRow{SourceID: "go-bootstrap", ExpectedSize: uint64(len(content)), SHA256: digestOf(content)}
	relative, err := streamCAS(strings.NewReader(content), root, row)
	if err != nil {
		t.Fatal(err)
	}
	payload, err := os.ReadFile(filepath.Join(root, relative))
	if err != nil || string(payload) != content {
		t.Fatalf("CAS payload = %q, %v", payload, err)
	}
	if _, err := streamCAS(strings.NewReader(content), root, row); err != nil {
		t.Fatalf("identical CAS replay rejected: %v", err)
	}
	bad := row
	bad.SourceID = "bad"
	bad.SHA256 = strings.Repeat("f", 64)
	if _, err := streamCAS(strings.NewReader(content), root, bad); err == nil || !strings.Contains(err.Error(), "SOURCE_CONTENT_MISMATCH") {
		t.Fatalf("content mismatch error = %v", err)
	}
	if _, err := os.Stat(filepath.Join(root, "sha256", "ff", strings.Repeat("f", 62))); !os.IsNotExist(err) {
		t.Fatalf("mismatched content published: %v", err)
	}
}

func TestWriteJSONAtomicRejectsSameGenerationRewrite(t *testing.T) {
	path := filepath.Join(t.TempDir(), "receipt.json")
	if err := WriteJSONAtomic(path, map[string]string{"state": "first"}); err != nil {
		t.Fatal(err)
	}
	if err := WriteJSONAtomic(path, map[string]string{"state": "second"}); err == nil || !strings.Contains(err.Error(), "OUTPUT_ALREADY_EXISTS") {
		t.Fatalf("rewrite error = %v", err)
	}
	payload, err := os.ReadFile(path)
	if err != nil || !strings.Contains(string(payload), "first") || strings.Contains(string(payload), "second") {
		t.Fatalf("output changed: %q, %v", payload, err)
	}
}

func TestValidateAuthenticationMatrixRejectsModeDowngrade(t *testing.T) {
	lock := validLock()
	matrix := AuthenticationMatrix{Schema: "tetra.release.source-authentication-matrix.v1", Rows: []AuthenticationRow{{
		SourceID: "go-bootstrap", Mode: "WEBPKI_ONLY", ObjectSHA256: []string{strings.Repeat("c", 64)}, Verdict: "PASS",
	}}}
	if err := ValidateAuthenticationMatrix(lock, matrix); err == nil || !strings.Contains(err.Error(), "SOURCE_ATTESTATION_INVALID") {
		t.Fatalf("mode downgrade error = %v", err)
	}
}

func TestPublishedSchemaIdentities(t *testing.T) {
	root := filepath.Join("..", "..", "..", "docs", "contracts", "release")
	expected := map[string]string{
		"external-capability-receipt.v1.schema.json":      "https://tetra-lang.org/schemas/release/external-capability-receipt.v1.schema.json",
		"native-bootstrap-source-lock.v2.schema.json":     "https://tetra-lang.org/schemas/release/native-bootstrap-source-lock.v2.schema.json",
		"source-authentication-matrix.v1.schema.json":     "https://tetra-lang.org/schemas/release/source-authentication-matrix.v1.schema.json",
		"native-bootstrap-capture-receipt.v1.schema.json": "https://tetra-lang.org/schemas/release/native-bootstrap-capture-receipt.v1.schema.json",
	}
	for name, schemaID := range expected {
		payload, err := os.ReadFile(filepath.Join(root, name))
		if err != nil {
			t.Fatal(err)
		}
		var schema map[string]any
		if err := json.Unmarshal(payload, &schema); err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		if schema["$schema"] != "https://json-schema.org/draft/2020-12/schema" || schema["$id"] != schemaID || schema["additionalProperties"] != false {
			t.Fatalf("%s identity/closure mismatch", name)
		}
	}
}

func TestDestinationSetBindsVCSAndSelectedRowIdentity(t *testing.T) {
	lock := validLock()
	ref := "refs/tags/v1"
	rowDigest := strings.Repeat("d", 64)
	rowSize := uint64(7)
	lock.Rows[0].VCSRef = &ref
	lock.Rows[0].SelectedRowSize = &rowSize
	lock.Rows[0].SelectedRowSHA256 = &rowDigest
	baseline := DestinationSetSHA256(lock)
	changed := "refs/tags/v2"
	lock.Rows[0].VCSRef = &changed
	if baseline == DestinationSetSHA256(lock) {
		t.Fatal("VCS ref mutation did not invalidate destination set")
	}
	lock.Rows[0].VCSRef = &ref
	otherSize := uint64(8)
	lock.Rows[0].SelectedRowSize = &otherSize
	if baseline == DestinationSetSHA256(lock) {
		t.Fatal("selected-row mutation did not invalidate destination set")
	}
}

func TestCaptureLiveUsesExplicitProxyFrozenCAAndCAS(t *testing.T) {
	content := "live-source\n"
	destination := httptest.NewUnstartedServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		if request.URL.Path == "/redirect" {
			http.Redirect(writer, request, "/artifact.tar", http.StatusFound)
			return
		}
		if request.URL.Path != "/artifact.tar" || request.Header.Get("Accept-Encoding") != "identity" {
			http.Error(writer, "unexpected request", http.StatusBadRequest)
			return
		}
		_, _ = io.WriteString(writer, content)
	}))
	destination.TLS = &tls.Config{MinVersion: tls.VersionTLS13}
	destination.StartTLS()
	defer destination.Close()

	proxy := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		if request.Method != http.MethodConnect {
			http.Error(writer, "CONNECT required", http.StatusMethodNotAllowed)
			return
		}
		upstream, err := net.DialTimeout("tcp", request.Host, 2*time.Second)
		if err != nil {
			http.Error(writer, "dial failed", http.StatusBadGateway)
			return
		}
		hijacker, ok := writer.(http.Hijacker)
		if !ok {
			upstream.Close()
			http.Error(writer, "hijack unavailable", http.StatusInternalServerError)
			return
		}
		client, _, err := hijacker.Hijack()
		if err != nil {
			upstream.Close()
			return
		}
		_, _ = io.WriteString(client, "HTTP/1.1 200 Connection Established\r\n\r\n")
		done := make(chan struct{})
		go func() {
			_, _ = io.Copy(upstream, client)
			_ = upstream.Close()
			close(done)
		}()
		_, _ = io.Copy(client, upstream)
		_ = client.Close()
		<-done
	}))
	defer proxy.Close()

	parsed, err := url.Parse(destination.URL)
	if err != nil {
		t.Fatal(err)
	}
	lock := SourceLock{Schema: "tetra.release.native-bootstrap-source-lock.v2", SchemaVersion: 2, Rows: []SourceRow{{
		SourceID: "live-source", Kind: "archive", Project: "fixture", Version: "1",
		Filename: "artifact.tar", InitialURL: destination.URL + "/artifact.tar",
		RedirectStatuses: []int{}, TerminalHost: parsed.Hostname(), TerminalNormalizedPath: "/artifact.tar",
		ExpectedSize: uint64(len(content)), SHA256: digestOf(content),
		AuthenticationMode: "WEBPKI_PLUS_COUNCIL_SHA256", AuthenticationObjects: []string{"fixture-council"},
		VerificationLevel: "V1_000A_AUTHENTICATED", DirectConsumers: []string{"V1-000H"},
		InvalidationDescendants: []string{"V1-000H"},
	}}}
	matrix := AuthenticationMatrix{Schema: "tetra.release.source-authentication-matrix.v1", Rows: []AuthenticationRow{{
		SourceID: "live-source", Mode: "WEBPKI_PLUS_COUNCIL_SHA256",
		ObjectSHA256: []string{strings.Repeat("a", 64)}, Verdict: "PASS",
	}}}
	now := time.Now().UTC()
	capability := CapabilityReceipt{
		Schema: "tetra.external-capability-receipt.v1", CapabilityID: "CAP-NATIVE-SOURCE-CAPTURE-V1",
		LeaseID: "live-lease-intel", AttemptID: "live-attempt-intel", Profile: "native-source-capture-v1",
		IssuedAt: now.Add(-time.Minute).Format(time.RFC3339), ExpiresAt: now.Add(5 * time.Minute).Format(time.RFC3339),
		SingleAttempt: true, AuthorizationClasses: []string{"external-network-read"},
		Binding: CapabilityBinding{SiteID: "intel", ProxyURL: proxy.URL, DestinationSetSHA256: DestinationSetSHA256(lock)},
	}
	capability.ReceiptSHA256 = CapabilityReceiptSHA256(capability)

	root := t.TempDir()
	lockPath := filepath.Join(root, "source-lock.json")
	capabilityPath := filepath.Join(root, "capability.json")
	matrixPath := filepath.Join(root, "matrix.json")
	caPath := filepath.Join(root, "ca.pem")
	if err := WriteJSONAtomic(lockPath, lock); err != nil {
		t.Fatal(err)
	}
	if err := WriteJSONAtomic(capabilityPath, capability); err != nil {
		t.Fatal(err)
	}
	if err := WriteJSONAtomic(matrixPath, matrix); err != nil {
		t.Fatal(err)
	}
	caPEM := pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: destination.Certificate().Raw})
	if err := WriteAtomic(caPath, caPEM); err != nil {
		t.Fatal(err)
	}
	receipt, err := CaptureLive(context.Background(), lockPath, lock, capabilityPath, capability, matrixPath, matrix, caPath, filepath.Join(root, "cas"))
	if err != nil {
		t.Fatal(err)
	}
	if receipt.Fixture || receipt.SiteID != "intel" || len(receipt.Rows) != 1 {
		t.Fatalf("receipt = %#v", receipt)
	}
	casPayload, err := os.ReadFile(filepath.Join(root, "cas", filepath.FromSlash(receipt.Rows[0].CASPath)))
	if err != nil || string(casPayload) != content {
		t.Fatalf("CAS payload = %q, %v", casPayload, err)
	}

	badLock := lock
	badLock.Rows = append([]SourceRow(nil), lock.Rows...)
	badLock.Rows[0].InitialURL = destination.URL + "/redirect"
	badCapability := capability
	badCapability.LeaseID = "live-lease-unlisted-redirect"
	badCapability.AttemptID = "live-attempt-unlisted-redirect"
	badCapability.Binding.DestinationSetSHA256 = DestinationSetSHA256(badLock)
	badCapability.ReceiptSHA256 = CapabilityReceiptSHA256(badCapability)
	badLockPath := filepath.Join(root, "source-lock-unlisted-redirect.json")
	badCapabilityPath := filepath.Join(root, "capability-unlisted-redirect.json")
	if err := WriteJSONAtomic(badLockPath, badLock); err != nil {
		t.Fatal(err)
	}
	if err := WriteJSONAtomic(badCapabilityPath, badCapability); err != nil {
		t.Fatal(err)
	}
	if _, err := CaptureLive(context.Background(), badLockPath, badLock, badCapabilityPath, badCapability, matrixPath, matrix, caPath, filepath.Join(root, "bad-cas")); err == nil || !strings.Contains(err.Error(), "SOURCE_REDIRECT_UNLISTED") {
		t.Fatalf("unlisted redirect error = %v", err)
	}
}
