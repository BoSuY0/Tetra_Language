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

	"tetra_language/compiler/internal/testkit"
)

type world struct {
	ID           int `json:"id"`
	RandomNumber int `json:"randomNumber"`
}

func TestNativeTechEmpowerEndpoints(t *testing.T) {
	requireSystemTLS(t)
	dir := t.TempDir()
	program := buildTLSFixture(t, dir, "techempower_server.tetra", true)
	initdb, initErr := exec.LookPath("initdb")
	ctl, ctlErr := exec.LookPath("pg_ctl")
	psql, psqlErr := exec.LookPath("psql")
	if initErr != nil || ctlErr != nil || psqlErr != nil || os.Geteuid() == 0 {
		t.Skip("benchmark endpoints require a local PostgreSQL instance and psql")
	}
	tlsCertificate(t, dir)
	password := randomPassword(t)
	defer clear(password)
	pgPort := startPostgres(t, dir, initdb, ctl, password)
	schema := testkit.RepoPath(t, "benchmarks", "techempower", "tetra", "setup-postgres.sql")
	source, err := os.ReadFile(schema)
	if err != nil {
		t.Fatal(err)
	}
	// The test owns a fresh cluster. Load only the create and seed statements.
	_, tables, ok := strings.Cut(string(source), "CREATE TABLE World")
	if !ok {
		t.Fatal("benchmark schema has no World table")
	}
	extra := `INSERT INTO Fortune (id, message) SELECT i, repeat('z', 1500)
FROM generate_series(101, 103) AS i;`
	query := func(sql string) string { return benchmarkSQL(t, psql, dir, pgPort, password, sql) }
	query("CREATE TABLE World" + tables + "\n" + extra)
	port, wait := startNativeAPIServer(t, dir, program, pgPort, 2, password)
	checkBenchmarkHTTP(t, port, query)
	checkBenchmarkPipeline(t, port)
	wait()

	entry := testkit.RepoPath(t, "benchmarks", "techempower", "tetra", "native", "server.tetra")
	native := buildSystemTLSProgram(t, entry, filepath.Join(dir, "benchmark"), true)
	baseEnv := append(os.Environ(),
		"TETRA_TE_HOST=127.0.0.1",
		"TETRA_TE_PORT=0",
		"TETRA_TE_WORKERS=2",
		"TETRA_TE_TIMEOUT_MS=8000",
		"TETRA_TE_PG_HOST=localhost",
		"TETRA_TE_PG_TLS_NAME=127.0.0.1",
		"TETRA_TE_PG_PORT="+strconv.Itoa(pgPort),
		"TETRA_TE_PG_USER=tetra_db_probe",
		"TETRA_TE_PG_DATABASE=postgres",
		"TETRA_TE_PG_POOL=4",
		"TETRA_TE_PG_CA_FILE="+filepath.Join(dir, "ca.pem"),
		"TETRA_TE_PG_PASSWORD="+string(password))
	t.Run("launcher", func(t *testing.T) {
		query("UPDATE World SET randomNumber = id;")
		port, stop := startBenchmarkLauncher(t, native, baseEnv)
		checkBenchmarkHTTP(t, port, query)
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
	t.Run("reject_tls_identity", func(t *testing.T) {
		env := append(append([]string(nil), baseEnv...), "TETRA_TE_PG_TLS_NAME=bad.example")
		checkBenchmarkStartupError(t, native, env, password, 1, "verified PostgreSQL")
	})
	t.Run("reject_tls_authority", func(t *testing.T) {
		badCA := "TETRA_TE_PG_CA_FILE=" + filepath.Join(dir, "wrong-ca.pem")
		env := append(append([]string(nil), baseEnv...), badCA)
		checkBenchmarkStartupError(t, native, env, password, 1, "verified PostgreSQL")
	})
	t.Run("reject_pool_smaller_than_worker_count", func(t *testing.T) {
		env := append(append([]string(nil), baseEnv...), "TETRA_TE_PG_POOL=1")
		checkBenchmarkStartupError(t, native, env, password, 2, "Invalid benchmark configuration")
	})
}

func checkBenchmarkStartupError(
	t *testing.T, path string, env []string, password []byte, code int, message string,
) {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), 15*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, path)
	cmd.Env = env
	cmd.WaitDelay = 3 * time.Second
	log, err := cmd.CombinedOutput()
	if bytes.Contains(log, password) {
		t.Fatal("benchmark startup output included the password")
	}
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

func benchmarkSQL(t *testing.T, psql, dir string, port int, password []byte, sql string) string {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, psql, "-XqAt", "-F,", "-v", "ON_ERROR_STOP=1",
		"-w", "-h", "localhost", "-p", strconv.Itoa(port), "-U", "tetra_db_probe", "-d", "postgres")
	// Keep certificate verification on. This test cluster's Ed25519 certificate has no
	// digest identifier for the libpq tls-server-end-point channel binding method.
	cmd.Env = append(os.Environ(),
		"PGHOSTADDR=127.0.0.1", "PGSSLMODE=verify-full", "PGPASSWORD="+string(password),
		"PGCHANNELBINDING=disable", "PGCLIENTENCODING=UTF8",
		"PGSSLROOTCERT="+filepath.Join(dir, "ca.pem"))
	cmd.Stdin = strings.NewReader(sql)
	result, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("benchmark setup or verification via psql: %v\n%s", err, result)
	}
	return strings.TrimSpace(string(result))
}

func checkBenchmarkHTTP(t *testing.T, port int, sql func(string) string) {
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
	var selected world
	if err := json.Unmarshal([]byte(get("/db", "application/json")), &selected); err != nil ||
		selected.ID < 1 || selected.ID > 10000 || selected.RandomNumber != selected.ID {
		t.Fatalf("/db = %+v, %v", selected, err)
	}
	checkWorldRows(t, get("/queries?queries=4", "application/json"), 4)
	checkWorldRows(t, get("/queries?queries=-1", "application/json"), 1)
	updated := checkWorldRows(t, get("/updates?queries=5", "application/json"), 5)
	checkPersisted(t, sql, updated)
	page := get("/fortunes", "text/html; charset=utf-8")
	checkFortunes(t, page)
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

func checkWorldRows(t *testing.T, body string, count int) []world {
	t.Helper()
	var rows []world
	if err := json.Unmarshal([]byte(body), &rows); err != nil || len(rows) != count {
		t.Fatalf("expected %d world rows: %q, %v", count, body, err)
	}
	for _, row := range rows {
		if row.ID < 1 || row.ID > 10000 || row.RandomNumber < 1 || row.RandomNumber > 10000 {
			t.Fatalf("invalid world row: %+v", row)
		}
	}
	return rows
}

func checkPersisted(t *testing.T, sql func(string) string, rows []world) {
	t.Helper()
	ids := make([]string, len(rows))
	want := make(map[int]int, len(rows))
	for i, row := range rows {
		ids[i] = strconv.Itoa(row.ID)
		want[row.ID] = row.RandomNumber
	}
	if len(want) != len(rows) {
		t.Fatal("the update response repeats an id")
	}
	query := "SELECT id, randomNumber FROM World WHERE id IN (" + strings.Join(ids, ",") + ");"
	result := strings.Split(sql(query), "\n")
	if len(result) != len(rows) {
		t.Fatalf("unexpected row count after updates: %q", result)
	}
	for _, record := range result {
		var id, number int
		if _, err := fmt.Sscanf(record, "%d,%d", &id, &number); err != nil || want[id] != number {
			t.Fatalf("update not stored: %q, response %+v", record, rows)
		}
	}
}

func checkFortunes(t *testing.T, page string) {
	t.Helper()
	if strings.Contains(page, "<script") || strings.Count(page, "<tr><td>") != 16 {
		t.Fatal("Fortunes contains unescaped markup or omits rows")
	}
	need := []string{
		"&lt;script&gt;alert(&quot;", "A bad random number generator:",
		"Additional fortune added at request time.", strings.Repeat("z", 1500),
		"フレームワークのベンチマーク",
	}
	for _, fragment := range need {
		_, rest, found := strings.Cut(page, fragment)
		if !found {
			t.Fatalf("Fortunes missing or out of order: %.24q", fragment)
		}
		page = rest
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
