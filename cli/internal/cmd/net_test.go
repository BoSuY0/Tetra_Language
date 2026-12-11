package cmd

import (
	"bufio"
	"context"
	"io"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestServiceDeploy(t *testing.T) {
	t.Setenv("XDG_CACHE_HOME", t.TempDir())
	root := copyMesh(t)
	ctx, cancel := context.WithCancel(t.Context())
	r, w := io.Pipe()
	defer r.Close()
	done := make(chan error, 1)
	go func() {
		err := defaultCLI().netCommand(ctx, root, "local", []string{"up"}, w)
		w.CloseWithError(err)
		done <- err
	}()
	defer func() {
		cancel()
		select {
		case err := <-done:
			if err != nil {
				t.Error(err)
			}
		case <-time.After(10 * time.Second):
			t.Error("net up did not shut down")
		}
	}()
	ready, err := bufio.NewReader(r).ReadString('\n')
	if err != nil || ready != "ready local gateway\n" {
		t.Fatalf("ready: %q %v", ready, err)
	}
	net := func(ok bool, args ...string) string {
		t.Helper()
		return historyRun(t, root, ok, append([]string{"net"}, args...)...)
	}
	if s := net(true, "status"); !strings.Contains(s, `"Healthy":true`) {
		t.Fatal(s)
	}
	call := func(want string) {
		t.Helper()
		if got := net(true, "call", "checkout", "42", "4"); got != want+"\n" {
			t.Fatal(got)
		}
	}
	call("28")
	if s := net(true, "trace"); !strings.Contains(s, "gateway.checkout") {
		t.Fatal(s)
	}
	file := filepath.Join(root, "billing", "billing.t4")
	manifest := filepath.Join(root, "billing", "Capsule.t4")
	editMesh(t, manifest, "ffi.deny", "ffi.deny\n        io")
	if got := net(false, "deploy"); !strings.Contains(got, "allow") {
		t.Fatal(got)
	}
	call("28")
	editMesh(t, manifest, "ffi.deny\n        io", "ffi.deny")
	editMesh(t, file, "invoice.units * invoice.price", "invoice.units * invoice.price + 1")
	editMesh(t, file, "charge(invoice) - 28", "charge(invoice) - 29")
	net(true, "deploy")
	call("29")
	editMesh(t, file, "pub price: Int", "pub price: i64")
	editMesh(t, file, "* invoice.price + 1", "* (invoice.price as Int) + 1")
	if got := net(false, "deploy"); !strings.Contains(got, "incompatible wire schema") {
		t.Fatal(got)
	}
	call("29")
}
