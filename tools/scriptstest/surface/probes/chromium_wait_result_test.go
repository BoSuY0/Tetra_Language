package surface_probes

import (
	"context"
	"crypto/sha1"
	"encoding/base64"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestChromiumWaitResultBoundsStalledCDPCommand(t *testing.T) {
	node, err := exec.LookPath("node")
	if err != nil {
		t.Skip("node is not installed")
	}

	release := make(chan struct{})
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, request *http.Request) {
		hijacker, ok := w.(http.Hijacker)
		if !ok {
			t.Error("test HTTP server does not support hijacking")
			return
		}
		connection, buffer, hijackErr := hijacker.Hijack()
		if hijackErr != nil {
			t.Errorf("hijack WebSocket connection: %v", hijackErr)
			return
		}
		defer connection.Close()
		key := request.Header.Get("Sec-WebSocket-Key")
		digest := sha1.Sum([]byte(key + "258EAFA5-E914-47DA-95CA-C5AB0DC85B11"))
		accept := base64.StdEncoding.EncodeToString(digest[:])
		_, _ = fmt.Fprintf(buffer, "HTTP/1.1 101 Switching Protocols\r\n"+
			"Upgrade: websocket\r\nConnection: Upgrade\r\n"+
			"Sec-WebSocket-Accept: %s\r\n\r\n", accept)
		_ = buffer.Flush()
		<-release
	}))
	defer func() {
		close(release)
		server.Close()
	}()

	endpoint := "ws" + strings.TrimPrefix(server.URL, "http") + "/devtools/page/stalled"
	helper := filepath.Join(repoRoot(t), "scripts", "tools", "chromium_wait_result.mjs")
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, node, helper, endpoint, "100", "", server.URL)
	started := time.Now()
	output, err := cmd.CombinedOutput()
	if ctx.Err() != nil {
		t.Fatalf("chromium result helper exceeded outer timeout: %v\n%s", ctx.Err(), output)
	}
	if err == nil {
		t.Fatalf("stalled CDP command unexpectedly passed\n%s", output)
	}
	if elapsed := time.Since(started); elapsed > 2*time.Second {
		t.Fatalf("stalled CDP command took %s, want at most 2s\n%s", elapsed, output)
	}
	if !strings.Contains(string(output), "CDP command timed out: Emulation.setDeviceMetricsOverride") {
		t.Fatalf("stalled CDP timeout diagnostic missing:\n%s", output)
	}
}
