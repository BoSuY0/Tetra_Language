package stdlib_test

import (
	"bufio"
	"bytes"
	"context"
	"crypto/tls"
	"crypto/x509"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptrace"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func TestNativeHTTPSession(t *testing.T) {
	requireSystemTLS(t)
	program := buildTLSFixture(t, t.TempDir(), "http_session.tetra", true)
	run(t, program, 0, "")
}

func TestNativeHTTPSJSONPostgres(t *testing.T) {
	requireSystemTLS(t)
	dir := t.TempDir()
	// Both optimized executables share the source-module cache but use different APIs.
	server := buildTLSFixture(t, t.TempDir(), "https_json_server.tetra", true)
	client := buildTLSFixture(t, t.TempDir(), "https_json_client.tetra", true)
	certificate, trust := tlsCertificate(t, dir)
	password := randomPassword(t)
	defer clear(password)
	t.Run("wire_peer", func(t *testing.T) {
		pgPort := startPostgresWirePeer(t, certificate, password)
		checkNativeAPI(t, dir, server, client, pgPort, password, trust)
	})
	t.Run("local_postgres", func(t *testing.T) {
		initdb, initErr := exec.LookPath("initdb")
		ctl, ctlErr := exec.LookPath("pg_ctl")
		if initErr != nil || ctlErr != nil || os.Geteuid() == 0 {
			t.Skip("isolated PostgreSQL unavailable; the wire-peer subtest covers the exchange")
		}
		pgPort := startPostgres(t, dir, initdb, ctl, password)
		checkNativeAPI(t, dir, server, client, pgPort, password, trust)
	})
}

func checkNativeAPI(
	t *testing.T, dir, server, client string, pgPort int, password []byte, trust *x509.CertPool,
) {
	t.Helper()
	port, wait := startNativeAPIServer(t, dir, server, pgPort, 2, password)
	ctx, cancel := context.WithTimeout(t.Context(), 12*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, client)
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), "TETRA_TEST_HTTP_PORT="+strconv.Itoa(port))
	if log, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("Tetra HTTPS client: %v\n%s", err, log)
	}
	checkNativeAPIWithGo(t, trust, port)
	wait()
}

func startNativeAPIServer(t *testing.T, dir, binary string, pgPort, clients int, password []byte,
) (int, func()) {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), 25*time.Second)
	t.Cleanup(cancel)
	cmd := exec.CommandContext(ctx, binary)
	cmd.Dir = dir
	cmd.Env = append(os.Environ(),
		"TETRA_TEST_DB_PORT="+strconv.Itoa(pgPort),
		"TETRA_TEST_HTTP_CONNECTIONS="+strconv.Itoa(clients))
	cmd.Stdin = bytes.NewReader(password)
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if cmd.ProcessState == nil {
			cancel()
			if err := cmd.Wait(); err != nil && stderr.Len() != 0 {
				t.Logf("Tetra HTTPS server: %v\n%s", err, &stderr)
			}
		}
	})
	reader := bufio.NewReader(stdout)
	line, err := reader.ReadSlice('\n')
	if err != nil {
		cancel()
		waitErr := cmd.Wait()
		t.Fatalf("read HTTPS listener port: %v; server: %v\n%s", err, waitErr, &stderr)
	}
	port, err := strconv.Atoi(strings.TrimSpace(string(line)))
	if err != nil || port < 1 || port > 65535 {
		t.Fatalf("invalid HTTPS listener port: %q", line)
	}
	return port, func() {
		t.Helper()
		if err := cmd.Wait(); err != nil {
			t.Fatalf("Tetra HTTPS server: %v\n%s", err, &stderr)
		}
	}
}

func checkNativeAPIWithGo(t *testing.T, trust *x509.CertPool, port int) {
	t.Helper()
	transport := &http.Transport{
		TLSClientConfig: &tls.Config{
			ServerName: "localhost", RootCAs: trust, MinVersion: tls.VersionTLS13,
		},
		ExpectContinueTimeout: 2 * time.Second,
	}
	defer transport.CloseIdleConnections()
	client := &http.Client{Transport: transport, Timeout: 8 * time.Second}
	url := fmt.Sprintf("https://127.0.0.1:%d/items?copies=4", port)
	body := io.NopCloser(strings.NewReader(`{"name":"Go ☀"}`))
	req, err := http.NewRequestWithContext(t.Context(), "POST", url, body)
	if err != nil {
		t.Fatal(err)
	}
	req.ContentLength = -1
	req.Close = true
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Expect", "100-continue")
	var receivedContinue atomic.Bool
	trace := &httptrace.ClientTrace{Got100Continue: func() { receivedContinue.Store(true) }}
	req = req.WithContext(httptrace.WithClientTrace(req.Context(), trace))
	resp, err := client.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if !receivedContinue.Load() {
		t.Fatal("the server did not send 100 Continue")
	}
	contentType := resp.Header.Get("Content-Type")
	if resp.StatusCode != 200 || resp.TLS == nil || resp.TLS.Version != tls.VersionTLS13 ||
		contentType != "application/json" || strings.Join(resp.TransferEncoding, ",") != "chunked" {
		t.Fatalf("unexpected API response: %s, content type %q, encoding %v",
			resp.Status, contentType, resp.TransferEncoding)
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, 4097))
	if err != nil || len(data) > 4096 {
		t.Fatalf("read API body: %d bytes, %v", len(data), err)
	}
	var result struct{ Item string }
	if err := json.Unmarshal(data, &result); err != nil || result.Item != strings.Repeat("Go ☀", 4) {
		t.Fatalf("database result = %q: %v", data, err)
	}
}
