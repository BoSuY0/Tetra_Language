package proxy

import (
	"context"
	"crypto/sha256"
	"crypto/x509"
	"encoding/hex"
	"encoding/pem"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"os/exec"
	"strings"
	"testing"

	"tetra_language/tools/internal/v1roadmapexec/broker"
)

type discardCloser struct{}

func (discardCloser) Close() error { return nil }

func testAttempt(t *testing.T) broker.Attempt {
	t.Helper()
	a, err := broker.NewAttempt(broker.ChannelRC, strings.Repeat("1", 64), strings.Repeat("2", 64), strings.Repeat("3", 64))
	if err != nil {
		t.Fatal(err)
	}
	return a
}

func tlsPolicy(t *testing.T, server *httptest.Server, maxResponse uint64) Policy {
	t.Helper()
	u, _ := url.Parse(server.URL)
	cert := server.Certificate()
	pemBytes := pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: cert.Raw})
	spki := sha256.Sum256(cert.RawSubjectPublicKeyInfo)
	policy, err := NewPolicy(PolicyConfig{
		DestinationHost:  u.Hostname(),
		DestinationPort:  mustPort(t, u.Port()),
		ServerName:       u.Hostname(),
		RootCAPEM:        pemBytes,
		SPKISHA256:       hex.EncodeToString(spki[:]),
		AllowedMethods:   []string{http.MethodPost},
		AllowedPaths:     []string{"/v1/publish"},
		MaxRequestBytes:  64,
		MaxResponseBytes: maxResponse,
	})
	if err != nil {
		t.Fatal(err)
	}
	return policy
}

func mustPort(t *testing.T, value string) int {
	t.Helper()
	var port int
	if _, err := fmt.Sscanf(value, "%d", &port); err != nil {
		t.Fatal(err)
	}
	return port
}

func newHarness(t *testing.T, server *httptest.Server, maxResponse uint64) (*Proxy, broker.Attempt, broker.Descriptor, []byte) {
	t.Helper()
	secretBytes := []byte("wk04-secret-never-log")
	secret, err := broker.NewSealedSecret(secretBytes)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = secret.Close() })
	registry, err := broker.NewRegistry(broker.CampaignPerProcessNOFILE, broker.ReservedBrokerFDs+broker.ReservedProxyFDs)
	if err != nil {
		t.Fatal(err)
	}
	attempt := testAttempt(t)
	if err := registry.RegisterCandidate(attempt, os.Getpid()); err != nil {
		t.Fatal(err)
	}
	descriptor, err := registry.Register(broker.DescriptorSemanticProxy, attempt.Binding(), discardCloser{})
	if err != nil {
		t.Fatal(err)
	}
	p, err := New(tlsPolicy(t, server, maxResponse), registry, secret)
	if err != nil {
		t.Fatal(err)
	}
	return p, attempt, descriptor, secretBytes
}

func TestProxyTLSExactDestinationAndSecretIsolation(t *testing.T) {
	var authorization string
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		authorization = r.Header.Get("Authorization")
		_, _ = io.WriteString(w, "accepted")
	}))
	defer server.Close()
	p, attempt, descriptor, secret := newHarness(t, server, 64)
	response, err := p.Handle(context.Background(), SemanticRequest{DescriptorID: descriptor.ID, Binding: attempt.Binding(), Sequence: 1, Method: http.MethodPost, Path: "/v1/publish", Body: []byte("payload")})
	if err != nil {
		t.Fatal(err)
	}
	if string(response.Body) != "accepted" || authorization != "Bearer "+string(secret) {
		t.Fatalf("response/auth = %q/%q", response.Body, authorization)
	}
	if strings.Contains(response.ErrorCode+response.ErrorMessage, string(secret)) {
		t.Fatal("secret leaked through semantic response")
	}
}

func TestProxyRejectsSemanticEscapesReplayRedirectAndOversize(t *testing.T) {
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/v1/publish" {
			http.Redirect(w, r, "https://example.com/escape", http.StatusFound)
			return
		}
		_, _ = io.WriteString(w, strings.Repeat("x", 65))
	}))
	defer server.Close()
	p, attempt, descriptor, _ := newHarness(t, server, 64)
	tests := []SemanticRequest{
		{DescriptorID: descriptor.ID, Binding: attempt.Binding(), Sequence: 1, Method: http.MethodGet, Path: "/v1/publish"},
		{DescriptorID: descriptor.ID, Binding: attempt.Binding(), Sequence: 1, Method: http.MethodPost, Path: "/../admin"},
		{DescriptorID: descriptor.ID, Binding: attempt.Binding(), Sequence: 1, Method: http.MethodPost, Path: "/v1/publish", Host: "example.com"},
		{DescriptorID: descriptor.ID, Binding: attempt.Binding(), Sequence: 1, Method: http.MethodPost, Path: "/v1/publish", Body: []byte(strings.Repeat("x", 65))},
	}
	for _, request := range tests {
		if _, err := p.Handle(context.Background(), request); err == nil {
			t.Fatalf("escape accepted: %+v", request)
		}
	}
	redirect := SemanticRequest{DescriptorID: descriptor.ID, Binding: attempt.Binding(), Sequence: 1, Method: http.MethodPost, Path: "/v1/publish"}
	if _, err := p.Handle(context.Background(), redirect); !IsCode(err, "PROXY_REDIRECT_FORBIDDEN") {
		t.Fatalf("redirect error = %v", err)
	}
	if _, err := p.Handle(context.Background(), redirect); !broker.IsCode(err, "DESCRIPTOR_SEQUENCE_REPLAY") {
		t.Fatalf("replay error = %v", err)
	}
}

func TestProxyRejectsOversizedResponseAndUnpinnedPeer(t *testing.T) {
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.WriteString(w, strings.Repeat("x", 65))
	}))
	defer server.Close()
	p, attempt, descriptor, _ := newHarness(t, server, 64)
	request := SemanticRequest{DescriptorID: descriptor.ID, Binding: attempt.Binding(), Sequence: 1, Method: http.MethodPost, Path: "/v1/publish"}
	if _, err := p.Handle(context.Background(), request); !IsCode(err, "PROXY_RESPONSE_TOO_LARGE") {
		t.Fatalf("oversize error = %v", err)
	}
	policy := tlsPolicy(t, server, 64)
	policy.spkiSHA256 = strings.Repeat("0", 64)
	secret, _ := broker.NewSealedSecret([]byte("hidden"))
	defer secret.Close()
	registry, _ := broker.NewRegistry(broker.CampaignPerProcessNOFILE, broker.ReservedBrokerFDs+broker.ReservedProxyFDs)
	other := testAttempt(t)
	_ = registry.RegisterCandidate(other, os.Getpid())
	d, _ := registry.Register(broker.DescriptorSemanticProxy, other.Binding(), discardCloser{})
	unpinned, _ := New(policy, registry, secret)
	_, err := unpinned.Handle(context.Background(), SemanticRequest{DescriptorID: d.ID, Binding: other.Binding(), Sequence: 1, Method: http.MethodPost, Path: "/v1/publish"})
	if !IsCode(err, "PROXY_TLS_PIN_MISMATCH") {
		t.Fatalf("pin error = %v", err)
	}
}

func TestProxyRejectsSecretEchoInCandidateResponse(t *testing.T) {
	var echoed string
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		echoed = strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer ")
		_, _ = io.WriteString(w, echoed)
	}))
	defer server.Close()
	p, attempt, descriptor, secret := newHarness(t, server, 64)
	_, err := p.Handle(context.Background(), SemanticRequest{DescriptorID: descriptor.ID, Binding: attempt.Binding(), Sequence: 1, Method: http.MethodPost, Path: "/v1/publish"})
	if !IsCode(err, "PROXY_SECRET_ECHO_FORBIDDEN") {
		t.Fatalf("secret echo error = %v", err)
	}
	if echoed != string(secret) || strings.Contains(err.Error(), string(secret)) {
		t.Fatal("secret was not delivered only to the pinned peer")
	}
}

func TestProxySOCKSEQPACKETRoundTripAndFrameBound(t *testing.T) {
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { _, _ = io.WriteString(w, "ok") }))
	defer server.Close()
	p, attempt, descriptor, _ := newHarness(t, server, 64)
	brokerSide, candidateSide, err := NewSemanticSocketPair()
	if err != nil {
		t.Fatal(err)
	}
	defer brokerSide.Close()
	defer candidateSide.Close()
	request := SemanticRequest{DescriptorID: descriptor.ID, Binding: attempt.Binding(), Sequence: 1, Method: http.MethodPost, Path: "/v1/publish"}
	done := make(chan error, 1)
	go func() { done <- ServeOne(context.Background(), brokerSide, p) }()
	response, err := Call(candidateSide, request)
	if err != nil {
		t.Fatal(err)
	}
	if err := <-done; err != nil {
		t.Fatal(err)
	}
	if string(response.Body) != "ok" {
		t.Fatalf("body=%q", response.Body)
	}
	if err := sendPacket(candidateSide, make([]byte, MaxSemanticFrameBytes+1)); !IsCode(err, "PROXY_FRAME_TOO_LARGE") {
		t.Fatalf("large frame error = %v", err)
	}
}

func TestProxyChannelRevokesOnlyAfterCandidatePIDFDDeath(t *testing.T) {
	registry, err := broker.NewRegistry(broker.CampaignPerProcessNOFILE, broker.ReservedBrokerFDs+broker.ReservedProxyFDs)
	if err != nil {
		t.Fatal(err)
	}
	attempt := testAttempt(t)
	command := exec.Command("/bin/sh", "-c", "sleep 30")
	if err := command.Start(); err != nil {
		t.Fatal(err)
	}
	if err := registry.RegisterCandidate(attempt, command.Process.Pid); err != nil {
		_ = command.Process.Kill()
		_ = command.Wait()
		t.Fatal(err)
	}
	brokerSide, candidateSide, err := NewSemanticSocketPair()
	if err != nil {
		t.Fatal(err)
	}
	defer candidateSide.Close()
	descriptor, err := registry.Register(broker.DescriptorSemanticProxy, attempt.Binding(), brokerSide)
	if err != nil {
		t.Fatal(err)
	}
	if err := registry.Authorize(descriptor.ID, broker.DescriptorSemanticProxy, attempt.Binding(), 1); err != nil {
		t.Fatal(err)
	}
	if err := command.Process.Kill(); err != nil {
		t.Fatal(err)
	}
	_ = command.Wait()
	if err := registry.RevokeAfterDeath(attempt.ID, broker.DeathProof{PID: command.Process.Pid, Waited: true, DescendantsZero: true}); err != nil {
		t.Fatal(err)
	}
	buffer := make([]byte, 1)
	if n, err := candidateSide.Read(buffer); n != 0 || !errors.Is(err, io.EOF) {
		t.Fatalf("revoked channel read n=%d err=%v", n, err)
	}
}

func TestPolicyRejectsNonLoopbackAndInvalidCA(t *testing.T) {
	_, err := NewPolicy(PolicyConfig{DestinationHost: "example.com", DestinationPort: 443, ServerName: "example.com", RootCAPEM: []byte("bad"), SPKISHA256: strings.Repeat("0", 64), AllowedMethods: []string{"POST"}, AllowedPaths: []string{"/"}, MaxRequestBytes: 1, MaxResponseBytes: 1})
	if err == nil {
		t.Fatal("non-loopback policy accepted")
	}
	if _, err := x509.SystemCertPool(); err != nil {
		t.Skip("system certificate pool unavailable")
	}
}
