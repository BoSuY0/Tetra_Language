package stdlib_test

import (
	"bufio"
	"bytes"
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"encoding/pem"
	"fmt"
	"io"
	"math/big"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"sync/atomic"
	"testing"
	"time"

	"tetra_language/compiler"
	"tetra_language/compiler/tests/testkit"
)

func TestSystemTLS13Interoperability(t *testing.T) {
	requireSystemTLS(t)
	dir := t.TempDir()
	output := buildTLSFixture(t, dir, "tls_socket.tetra", false)
	serverCert, roots := tlsCertificate(t, dir)
	t.Run("client", func(t *testing.T) {
		var requests atomic.Int32
		handler := func(w http.ResponseWriter, r *http.Request) {
			if r.URL.Path != "/api" || r.Method != http.MethodGet || r.TLS == nil ||
				r.TLS.Version != tls.VersionTLS13 || r.TLS.ServerName != "localhost" {
				w.WriteHeader(http.StatusBadRequest)
				return
			}
			requests.Add(1)
			w.Header().Set("Content-Type", "application/json")
			_, _ = io.WriteString(w, `{"ok":true}`)
		}
		server := httptest.NewUnstartedServer(http.HandlerFunc(handler))
		server.TLS = &tls.Config{
			Certificates: []tls.Certificate{serverCert}, MinVersion: tls.VersionTLS13,
		}
		server.StartTLS()
		defer server.Close()
		for _, mode := range []string{"client", "mismatch", "untrusted"} {
			t.Run(mode, func(t *testing.T) {
				conn := dial(t, server.Listener.Addr().String())
				defer conn.Close()
				cmd := startTLSFixture(t, conn, output, mode)
				checkTLSFixture(t, cmd)
			})
		}
		if got := requests.Load(); got != 1 {
			t.Fatalf("authorized HTTP requests = %d, want 1", got)
		}
	})
	t.Run("server", func(t *testing.T) {
		listener, err := net.ListenTCP("tcp4", &net.TCPAddr{IP: net.IPv4(127, 0, 0, 1)})
		if err != nil {
			t.Fatal(err)
		}
		defer listener.Close()
		conn := dial(t, listener.Addr().String())
		defer conn.Close()
		peer, err := listener.AcceptTCP()
		if err != nil {
			t.Fatal(err)
		}
		defer peer.Close()
		cmd := startTLSFixture(t, peer, output, "server")
		client := tls.Client(conn, &tls.Config{
			ServerName: "localhost", RootCAs: roots, MinVersion: tls.VersionTLS13,
		})
		defer client.Close()
		if err := client.SetDeadline(time.Now().Add(5 * time.Second)); err != nil {
			t.Fatal(err)
		}
		if _, err := io.WriteString(client, "GET / HTTP/1.1\r\nHost: localhost\r\n\r\n"); err != nil {
			t.Fatal(err)
		}
		response, err := http.ReadResponse(bufio.NewReader(client), nil)
		if err != nil {
			t.Fatal(err)
		}
		defer response.Body.Close()
		body, err := io.ReadAll(io.LimitReader(response.Body, 32))
		if err != nil || response.StatusCode != 200 || string(body) != `{"ok":true}` {
			t.Fatalf("status %d, body %q, error %v", response.StatusCode, body, err)
		}
		checkTLSFixture(t, cmd)
	})
}

func requireSystemTLS(t *testing.T) {
	t.Helper()
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("system TLS socket fixture uses the Linux x86-64 ABI")
	}
	if pkgConfig, err := exec.LookPath("pkg-config"); err == nil {
		if err := exec.CommandContext(t.Context(), pkgConfig, "--exists", "openssl").Run(); err != nil {
			t.Skip("OpenSSL development libraries are required")
		}
	}
}

func buildTLSFixture(t *testing.T, dir, file string, optimize bool) string {
	t.Helper()
	entry := testkit.RepoPath(t, "examples", "cli", "stdlib", file)
	return buildSystemTLSProgram(t, entry, filepath.Join(dir, "fixture"), optimize)
}

func buildSystemTLSProgram(t *testing.T, entry, output string, optimize bool) string {
	t.Helper()
	options := compiler.BuildOptions{
		Jobs: 1, Linker: "cc", Libraries: []string{"ssl", "crypto"}, ReleaseOptimize: optimize,
	}
	if _, err := compiler.BuildFileWithStatsOpt(entry, output, "linux-x64", options); err != nil {
		t.Fatal(err)
	}
	return output
}

func dial(t *testing.T, address string) *net.TCPConn {
	t.Helper()
	conn, err := net.DialTimeout("tcp", address, 5*time.Second)
	if err != nil {
		t.Fatal(err)
	}
	return conn.(*net.TCPConn)
}

type tlsFixture struct {
	command *exec.Cmd
	output  *bytes.Buffer
}

func startTLSFixture(t *testing.T, socket *net.TCPConn, binary, mode string) tlsFixture {
	t.Helper()
	file, err := socket.File()
	if err != nil {
		t.Fatal(err)
	}
	defer file.Close()
	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	t.Cleanup(cancel)
	cmd := exec.CommandContext(ctx, binary)
	cmd.Dir = filepath.Dir(binary)
	cmd.Env = append(os.Environ(), "TETRA_TLS_TEST_MODE="+mode)
	cmd.ExtraFiles = []*os.File{file}
	log := new(bytes.Buffer)
	cmd.Stdout, cmd.Stderr = log, log
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if cmd.ProcessState == nil {
			cancel()
			_ = cmd.Wait()
		}
	})
	return tlsFixture{command: cmd, output: log}
}

func checkTLSFixture(t *testing.T, fixture tlsFixture) {
	t.Helper()
	if err := fixture.command.Wait(); err != nil {
		t.Fatalf("TLS fixture: %v: %s", err, fixture.output)
	}
}

func tlsCertificate(t *testing.T, dir string) (tls.Certificate, *x509.CertPool) {
	t.Helper()
	caDER, ca, caKey := issueCertificate(t, 1, nil, nil)
	wrongDER, _, _ := issueCertificate(t, 2, nil, nil)
	cert, _, key := issueCertificate(t, 3, ca, caKey)
	keyBytes, err := x509.MarshalPKCS8PrivateKey(key)
	if err != nil {
		t.Fatal(err)
	}
	for name, block := range map[string]pem.Block{
		"ca.pem":          {Type: "CERTIFICATE", Bytes: caDER},
		"wrong-ca.pem":    {Type: "CERTIFICATE", Bytes: wrongDER},
		"certificate.pem": {Type: "CERTIFICATE", Bytes: cert},
		"key.pem":         {Type: "PRIVATE KEY", Bytes: keyBytes},
	} {
		if err := os.WriteFile(filepath.Join(dir, name), pem.EncodeToMemory(&block), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	pool := x509.NewCertPool()
	pool.AddCert(ca)
	return tls.Certificate{Certificate: [][]byte{cert}, PrivateKey: key}, pool
}

func issueCertificate(
	t *testing.T, serial int64, signer *x509.Certificate, key ed25519.PrivateKey,
) ([]byte, *x509.Certificate, ed25519.PrivateKey) {
	t.Helper()
	public, private, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	template := &x509.Certificate{
		SerialNumber: big.NewInt(serial), NotBefore: time.Now().Add(-time.Hour),
		NotAfter: time.Now().Add(time.Hour), KeyUsage: x509.KeyUsageDigitalSignature,
	}
	if signer == nil {
		template.IsCA, template.BasicConstraintsValid = true, true
		template.KeyUsage |= x509.KeyUsageCertSign
		template.Subject.CommonName = fmt.Sprintf("local CA %d", serial)
		signer, key = template, private
	} else {
		template.DNSNames = []string{"localhost"}
		template.IPAddresses = []net.IP{net.IPv4(127, 0, 0, 1), net.IPv6loopback}
		template.ExtKeyUsage = []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth}
	}
	der, err := x509.CreateCertificate(rand.Reader, template, signer, public, key)
	if err != nil {
		t.Fatal(err)
	}
	cert, err := x509.ParseCertificate(der)
	if err != nil {
		t.Fatal(err)
	}
	return der, cert, private
}
