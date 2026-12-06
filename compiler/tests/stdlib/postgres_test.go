package stdlib_test

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/pbkdf2"
	"crypto/rand"
	"crypto/sha256"
	"crypto/tls"
	"encoding/base64"
	"encoding/binary"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"
)

func TestNativePostgresTLS(t *testing.T) {
	requireSystemTLS(t)
	dir := t.TempDir()
	fixture := buildTLSFixture(t, dir, "postgres_tls.tetra", true)
	certificate, _ := tlsCertificate(t, dir)
	password := randomPassword(t)
	defer clear(password)
	t.Run("local_postgres", func(t *testing.T) {
		initdb, err := exec.LookPath("initdb")
		if err != nil || os.Geteuid() == 0 {
			t.Skip("the isolated cluster requires PostgreSQL initdb and a non-root user")
		}
		ctl, err := exec.LookPath("pg_ctl")
		if err != nil {
			t.Skip("the isolated cluster requires pg_ctl")
		}
		port := startPostgres(t, dir, initdb, ctl, password)
		runPostgresFixture(t, fixture, port, "query", password)
		wrong := randomPassword(t)
		defer clear(wrong)
		runPostgresFixture(t, fixture, port, "bad", wrong)
	})
	t.Run("no_plaintext_fallback", func(t *testing.T) {
		withPostgresPeer(t, func(conn net.Conn) error {
			if err := sslRequest(conn); err != nil {
				return err
			}
			if _, err := io.WriteString(conn, "N"); err != nil {
				return err
			}
			return expectDisconnect(conn)
		}, func(port int) {
			runPostgresFixture(t, fixture, port, "tls_required", password)
		})
	})
	for _, rejection := range []string{"weak_iterations", "forged_verifier"} {
		t.Run(rejection, func(t *testing.T) {
			withPostgresPeer(t, func(raw net.Conn) error {
				if err := sslRequest(raw); err != nil {
					return err
				}
				if _, err := io.WriteString(raw, "S"); err != nil {
					return err
				}
				conn := tls.Server(raw, &tls.Config{
					Certificates: []tls.Certificate{certificate}, MinVersion: tls.VersionTLS13,
				})
				return authenticateSCRAM(conn, rejection, password)
			}, func(port int) {
				runPostgresFixture(t, fixture, port, "bad", password)
			})
		})
	}
}

func TestNativePostgresPool(t *testing.T) {
	requireSystemTLS(t)
	dir := t.TempDir()
	program := buildTLSFixture(t, dir, "postgres_pool.tetra", true)
	initdb, initErr := exec.LookPath("initdb")
	ctl, ctlErr := exec.LookPath("pg_ctl")
	if initErr != nil || ctlErr != nil || os.Geteuid() == 0 {
		t.Skip("session reset and transaction rollback require a local PostgreSQL instance")
	}
	tlsCertificate(t, dir)
	password := randomPassword(t)
	defer clear(password)
	port := startPostgres(t, dir, initdb, ctl, password)
	runPostgresFixture(t, program, port, "pool", password)
}

func randomPassword(t *testing.T) []byte {
	t.Helper()
	raw := make([]byte, 24)
	if _, err := rand.Read(raw); err != nil {
		t.Fatal(err)
	}
	defer clear(raw)
	return hex.AppendEncode(nil, raw)
}

func localListener(t *testing.T) *net.TCPListener {
	t.Helper()
	listener, err := net.ListenTCP("tcp4", &net.TCPAddr{IP: net.IPv4(127, 0, 0, 1)})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = listener.Close() })
	return listener
}

func startPostgres(t *testing.T, root, initdb, ctl string, password []byte) int {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), 25*time.Second)
	defer cancel()
	dir := filepath.Join(root, "cluster")
	passwordFile := filepath.Join(root, "init-password")
	pwline := append(bytes.Clone(password), '\n')
	err := os.WriteFile(passwordFile, pwline, 0o600)
	clear(pwline)
	if err != nil {
		t.Fatal(err)
	}
	defer os.Remove(passwordFile)
	cmd := exec.CommandContext(ctx, initdb, "-D", dir, "-U", "tetra_db_probe",
		"--auth=scram-sha-256", "--pwfile="+passwordFile, "--no-locale", "-E", "UTF8", "--no-sync")
	if log, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("initdb: %v\n%s", err, log)
	}
	if err := os.WriteFile(filepath.Join(dir, "pg_hba.conf"),
		[]byte("hostssl all all 127.0.0.1/32 scram-sha-256\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	listener := localListener(t)
	port := listener.Addr().(*net.TCPAddr).Port
	settings := fmt.Sprintf(`listen_addresses = '127.0.0.1'
port = %d
unix_socket_directories = ''
ssl = on
ssl_cert_file = '../certificate.pem'
ssl_key_file = '../key.pem'
ssl_min_protocol_version = 'TLSv1.3'
`, port)
	configPath := filepath.Join(dir, "postgresql.auto.conf")
	if err := os.WriteFile(configPath, []byte(settings), 0o600); err != nil {
		t.Fatal(err)
	}
	logPath := filepath.Join(root, "postgres.log")
	t.Cleanup(func() {
		if _, err := os.Stat(filepath.Join(dir, "postmaster.pid")); err != nil {
			return
		}
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		cmd := exec.CommandContext(ctx, ctl, "-D", dir, "-m", "fast", "-w", "-t", "10", "stop")
		if log, err := cmd.CombinedOutput(); err != nil {
			t.Errorf("stop isolated PostgreSQL: %v\n%s", err, log)
		}
	})
	if err := listener.Close(); err != nil {
		t.Fatal(err)
	}
	cmd = exec.CommandContext(ctx, ctl, "-D", dir, "-l", logPath, "-w", "-t", "10", "start")
	if log, err := cmd.CombinedOutput(); err != nil {
		server, _ := os.ReadFile(logPath)
		t.Fatalf("start isolated PostgreSQL: %v\n%s\n%s", err, log, server)
	}
	return port
}

func runPostgresFixture(t *testing.T, binary string, port int, mode string, password []byte) {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), 12*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, binary)
	cmd.Dir = filepath.Dir(binary)
	cmd.Env = append(os.Environ(),
		"TETRA_TEST_DB_PORT="+strconv.Itoa(port), "TETRA_TEST_DB_MODE="+mode)
	cmd.Stdin = bytes.NewReader(password)
	if log, err := cmd.CombinedOutput(); err != nil {
		t.Errorf("client %s: %v\n%s", mode, err, log)
	}
}

func withPostgresPeer(t *testing.T, handle func(net.Conn) error, client func(int)) {
	t.Helper()
	listener := localListener(t)
	deadline := time.Now().Add(10 * time.Second)
	if err := listener.SetDeadline(deadline); err != nil {
		t.Fatal(err)
	}
	done := make(chan error, 1)
	go func() {
		conn, err := listener.Accept()
		if err != nil {
			done <- err
			return
		}
		defer conn.Close()
		if err := conn.SetDeadline(deadline); err != nil {
			done <- err
			return
		}
		done <- handle(conn)
	}()
	client(listener.Addr().(*net.TCPAddr).Port)
	if err := <-done; err != nil {
		t.Fatal(err)
	}
}

func sslRequest(conn net.Conn) error {
	var request [8]byte
	if _, err := io.ReadFull(conn, request[:]); err != nil {
		return fmt.Errorf("read SSLRequest: %w", err)
	}
	if binary.BigEndian.Uint32(request[:4]) != 8 || binary.BigEndian.Uint32(request[4:]) != 80877103 {
		return errors.New("expected the PostgreSQL SSLRequest")
	}
	return nil
}

func expectDisconnect(conn net.Conn) error {
	var data [1]byte
	n, err := conn.Read(data[:])
	if n != 0 || err == nil {
		return errors.New("client sent more data after authentication failed")
	}
	if timeout, ok := err.(net.Error); ok && timeout.Timeout() {
		return errors.New("client did not close after authentication failed")
	}
	return nil
}

func sendAuthentication(conn net.Conn, code uint32, body string) error {
	frame := binary.BigEndian.AppendUint32([]byte{'R'}, uint32(8+len(body)))
	frame = binary.BigEndian.AppendUint32(frame, code)
	_, err := conn.Write(append(frame, body...))
	return err
}

func readPgBody(conn net.Conn, expected byte) ([]byte, error) {
	var head [5]byte
	if _, err := io.ReadFull(conn, head[:]); err != nil {
		return nil, err
	}
	length := binary.BigEndian.Uint32(head[1:])
	if head[0] != expected || length < 4 || length > 4096 {
		return nil, fmt.Errorf("unexpected PostgreSQL frame: type %q, want %q", head[0], expected)
	}
	payload := make([]byte, length-4)
	_, err := io.ReadFull(conn, payload)
	return payload, err
}

func authenticateSCRAM(conn net.Conn, rejection string, password []byte) error {
	var header [8]byte
	if _, err := io.ReadFull(conn, header[:]); err != nil {
		return err
	}
	length := binary.BigEndian.Uint32(header[:4])
	if length < 8 || length > 4096 || binary.BigEndian.Uint32(header[4:]) != 196608 {
		return errors.New("expected a protocol 3.0 StartupMessage inside TLS")
	}
	startup := make([]byte, length-8)
	if _, err := io.ReadFull(conn, startup); err != nil {
		return err
	}
	if !bytes.Contains(startup, []byte("user\x00tetra_db_probe\x00")) ||
		!bytes.Contains(startup, []byte("database\x00postgres\x00")) {
		return errors.New("missing expected StartupMessage parameters")
	}
	if err := sendAuthentication(conn, 10, "SCRAM-SHA-256\x00\x00"); err != nil {
		return err
	}
	initial, err := readPgBody(conn, 'p')
	if err != nil {
		return err
	}
	mechanism, message, ok := bytes.Cut(initial, []byte{0})
	if !ok || string(mechanism) != "SCRAM-SHA-256" || len(message) < 4 {
		return errors.New("expected a SASLInitialResponse")
	}
	first := string(message[4:])
	nonce, ok := strings.CutPrefix(first, "n,,n=,r=")
	if !ok || len(nonce) != 24 || binary.BigEndian.Uint32(message[:4]) != uint32(len(first)) {
		return errors.New("invalid SCRAM client-first message")
	}
	nonce += "peerNonce"
	salt := []byte("local test salt!")
	iteration := "4096"
	if rejection == "weak_iterations" {
		iteration = "1"
	}
	serverFirst := "r=" + nonce + ",s=" + base64.StdEncoding.EncodeToString(salt) + ",i=" + iteration
	if err := sendAuthentication(conn, 11, serverFirst); err != nil {
		return err
	}
	if rejection == "weak_iterations" {
		return expectDisconnect(conn)
	}
	final, err := readPgBody(conn, 'p')
	if err != nil {
		return err
	}
	bare, proof, ok := strings.Cut(string(final), ",p=")
	if !ok || bare != "c=biws,r="+nonce {
		return errors.New("invalid SCRAM client-final message")
	}
	transcript := strings.TrimPrefix(first, "n,,") + "," + serverFirst + "," + bare
	verifier, valid := scramServerSignature(password, salt, transcript, proof)
	if !valid {
		return errors.New("SCRAM client proof did not verify")
	}
	if rejection == "forged_verifier" {
		verifier = base64.StdEncoding.EncodeToString(make([]byte, 32))
	}
	if err := sendAuthentication(conn, 12, "v="+verifier); err != nil {
		return err
	}
	if rejection == "forged_verifier" {
		return expectDisconnect(conn)
	}
	if err := sendAuthentication(conn, 0, ""); err != nil {
		return err
	}
	ready := []byte{'Z', 0, 0, 0, 5, 'I'}
	_, err = conn.Write(ready)
	return err
}

func scramServerSignature(password, salt []byte, transcript, proof64 string) (string, bool) {
	derived, err := pbkdf2.Key(sha256.New, string(password), salt, 4096, sha256.Size)
	if err != nil {
		return "", false
	}
	defer clear(derived)
	decoded, err := base64.StdEncoding.Strict().DecodeString(proof64)
	if err != nil {
		return "", false
	}
	client := hmac.New(sha256.New, derived)
	_, _ = io.WriteString(client, "Client Key")
	key := client.Sum(nil)
	stored := sha256.Sum256(key)
	transcriptMAC := hmac.New(sha256.New, stored[:])
	_, _ = io.WriteString(transcriptMAC, transcript)
	signature := transcriptMAC.Sum(nil)
	for i := range signature {
		signature[i] ^= key[i]
	}
	if !hmac.Equal(signature, decoded) {
		return "", false
	}
	server := hmac.New(sha256.New, derived)
	_, _ = io.WriteString(server, "Server Key")
	serverKey := server.Sum(nil)
	defer clear(serverKey)
	serverMAC := hmac.New(sha256.New, serverKey)
	_, _ = io.WriteString(serverMAC, transcript)
	return base64.StdEncoding.EncodeToString(serverMAC.Sum(nil)), true
}
