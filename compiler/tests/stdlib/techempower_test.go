package stdlib_test

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"

	"tetra_language/compiler/tests/testkit"
)

func TestNativeTechEmpowerEndpoints(t *testing.T) {
	requireSystemTLS(t)
	entry := testkit.RepoPath(t, "benchmarks", "techempower", "tetra", "native", "server.tetra")
	native := buildSystemTLSProgram(t, entry, filepath.Join(t.TempDir(), "benchmark"), true)
	baseEnv := append(os.Environ(),
		"TETRA_TE_HOST=127.0.0.1",
		"TETRA_TE_PORT=0",
		"TETRA_TE_WORKERS=2",
		"TETRA_TE_TIMEOUT_MS=8000")
	t.Run("launcher", func(t *testing.T) {
		port, stop := startBenchmarkLauncher(t, native, baseEnv)
		checkBenchmarkHTTP(t, port)
		checkBenchmarkPipeline(t, port)
		stop()
	})
	t.Run("idle_keep_alive", func(t *testing.T) {
		env := append(append([]string(nil), baseEnv...), "TETRA_TE_WORKERS=1")
		port, stop := startBenchmarkLauncher(t, native, env)
		holdBenchmarkConnection(t, port)
		checkBenchmarkPipeline(t, port)
		stop()
	})
	for _, setting := range []string{
		"TETRA_TE_WORKERS=33", "TETRA_TE_TIMEOUT_MS=9", "TETRA_TE_PORT=65536",
	} {
		t.Run("reject_"+setting, func(t *testing.T) {
			env := append(append([]string(nil), baseEnv...), setting)
			checkBenchmarkStartupError(t, native, env, 2, "Invalid benchmark configuration")
		})
	}
}

func checkBenchmarkStartupError(
	t *testing.T, path string, env []string, code int, message string,
) {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), 15*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, path)
	cmd.Env = env
	cmd.WaitDelay = 3 * time.Second
	log, err := cmd.CombinedOutput()
	if cmd.ProcessState == nil || cmd.ProcessState.ExitCode() != code ||
		!bytes.Contains(log, []byte(message)) {
		t.Fatalf("wrong benchmark startup result: %v\n%s", err, log)
	}
}

func startBenchmarkLauncher(t *testing.T, path string, env []string) (int, func()) {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), 30*time.Second)
	t.Cleanup(cancel)
	cmd := exec.CommandContext(ctx, path)
	cmd.Env = env
	cmd.WaitDelay = 3 * time.Second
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
			_ = cmd.Process.Signal(syscall.SIGTERM)
			if err := cmd.Wait(); err != nil {
				t.Logf("benchmark launcher: %v\n%s", err, &stderr)
			}
		}
	})
	line, readErr := bufio.NewReader(stdout).ReadSlice('\n')
	port, portErr := strconv.Atoi(strings.TrimSpace(string(line)))
	if readErr != nil || portErr != nil || port < 1 || port > 65535 {
		cancel()
		waitErr := cmd.Wait()
		t.Fatalf("benchmark port: %q, %v; launcher: %v\n%s", line, readErr, waitErr, &stderr)
	}
	return port, func() {
		t.Helper()
		if err := cmd.Process.Signal(syscall.SIGTERM); err != nil {
			t.Fatal(err)
		}
		if err := cmd.Wait(); err != nil {
			t.Fatalf("benchmark shutdown: %v\n%s", err, &stderr)
		}
		address := fmt.Sprintf("127.0.0.1:%d", port)
		if client, err := net.DialTimeout("tcp4", address, time.Second); err == nil {
			client.Close()
			t.Fatal("benchmark listener still accepts after shutdown")
		}
	}
}

func holdBenchmarkConnection(t *testing.T, port int) {
	t.Helper()
	address := fmt.Sprintf("127.0.0.1:%d", port)
	conn, err := net.DialTimeout("tcp4", address, time.Second)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = conn.Close() })
	if err := conn.SetDeadline(time.Now().Add(5 * time.Second)); err != nil {
		t.Fatal(err)
	}
	const request = "GET /plaintext HTTP/1.1\r\nHost: localhost\r\n\r\n"
	if _, err := io.WriteString(conn, request); err != nil {
		t.Fatal(err)
	}
	response, err := http.ReadResponse(bufio.NewReader(conn), &http.Request{Method: "GET"})
	if err != nil {
		t.Fatal(err)
	}
	defer response.Body.Close()
	body, err := io.ReadAll(io.LimitReader(response.Body, 32))
	if err != nil || response.Close || string(body) != "Hello, World!" {
		t.Fatalf("keep-alive response: %q, %v", body, err)
	}
}

func checkBenchmarkHTTP(t *testing.T, port int) {
	t.Helper()
	base := fmt.Sprintf("http://127.0.0.1:%d", port)
	transport := &http.Transport{MaxConnsPerHost: 1}
	defer transport.CloseIdleConnections()
	client := &http.Client{Transport: transport, Timeout: 8 * time.Second}
	get := func(path, contentType string) string {
		t.Helper()
		response, err := client.Get(base + path)
		if err != nil {
			t.Fatal(err)
		}
		defer response.Body.Close()
		checkBenchmarkHeaders(t, path, contentType, response)
		body, err := io.ReadAll(io.LimitReader(response.Body, 2097153))
		if err != nil || len(body) > 2097152 {
			t.Fatalf("%s body: %d bytes, %v", path, len(body), err)
		}
		return string(body)
	}
	if body := get("/plaintext", "text/plain"); body != "Hello, World!" {
		t.Fatalf("/plaintext body = %q", body)
	}
	var message struct{ Message string }
	if err := json.Unmarshal([]byte(get("/json", "application/json")), &message); err != nil ||
		message.Message != "Hello, World!" {
		t.Fatalf("/json = %+v, %v", message, err)
	}
	response, err := client.Get(base + "/db")
	if err != nil {
		t.Fatal(err)
	}
	_ = response.Body.Close()
	if response.StatusCode != http.StatusNotFound {
		t.Fatalf("/db = %s, but the server has no database", response.Status)
	}
}

func checkBenchmarkHeaders(t *testing.T, path, contentType string, response *http.Response) {
	t.Helper()
	if response.StatusCode != 200 || response.Header.Get("Server") != "Tetra" ||
		response.Header.Get("Content-Type") != contentType || response.ContentLength < 1 {
		t.Fatalf("%s: unexpected response %s, %v", path, response.Status, response.Header)
	}
	stamp, err := http.ParseTime(response.Header.Get("Date"))
	if err != nil || time.Since(stamp) > 15*time.Second || time.Until(stamp) > time.Second {
		t.Fatalf("%s: invalid Date %q", path, response.Header.Get("Date"))
	}
}

func checkBenchmarkPipeline(t *testing.T, port int) {
	t.Helper()
	address := fmt.Sprintf("127.0.0.1:%d", port)
	conn, err := net.DialTimeout("tcp4", address, time.Second)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	if err := conn.SetDeadline(time.Now().Add(5 * time.Second)); err != nil {
		t.Fatal(err)
	}
	const request = "GET /plaintext HTTP/1.1\r\nHost: localhost\r\n"
	_, err = io.WriteString(conn, request+"\r\n"+request+"Connection: close\r\n\r\n")
	if err != nil {
		t.Fatal(err)
	}
	reader := bufio.NewReader(conn)
	for range 2 {
		resp, err := http.ReadResponse(reader, &http.Request{Method: "GET"})
		if err != nil {
			t.Fatal(err)
		}
		checkBenchmarkHeaders(t, "/plaintext pipeline", "text/plain", resp)
		body, err := io.ReadAll(resp.Body)
		_ = resp.Body.Close()
		if err != nil || string(body) != "Hello, World!" {
			t.Fatalf("pipelined body: %q, %v", body, err)
		}
	}
}
