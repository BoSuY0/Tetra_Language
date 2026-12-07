package main

import (
	"bufio"
	"bytes"
	"encoding/json"
	"fmt"
	"net"
	"net/url"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestWorkspaceLSPIncrementalNavigation(t *testing.T) {
	root := t.TempDir()
	workspace := filepath.Join(root, "workspace")
	writeCLIProjectFile(t, workspace, "Tetra.workspace", "workspace \"tetra.workspace.v1\"\n"+
		"member \"app\"\nmember \"model\"\n")
	app := filepath.Join(workspace, "app")
	writeCLIProjectFile(t, app, "Capsule.t4", `capsule App:
    id "tetra://app"
    version "1.0.0"
    entry "src/main.t4"
    source "src"
    dependency "tetra://model" "1.0.0" "../model"
    dependency "tetra://external" "1.0.0" "../../external"
`)
	const mainSource = `module main
import model as geo
import external as ext
func main() -> Int
uses io:
    let point = geo.make(3)
    return point.x + ext.bias()
`
	writeCLIProjectFile(t, app, "src/main.t4", mainSource)
	writeCLIProjectFile(t, app, "src/closed.t4", `module closed
import model as g
func closed() -> g.Point
uses io:
    return g.make(2)
`)
	model := filepath.Join(workspace, "model")
	writeCLIProjectFile(t, model, "Capsule.t4", `capsule Model:
    id "tetra://model"
    version "1.0.0"
    entry "src/model.t4"
    source "src"
`)
	writeCLIProjectFile(t, model, "src/model.t4", `module model
pub struct Point:
    pub x: Int

pub extension Point:
    func value(self: Point) -> Int:
        return self.x

/// Build a point.
pub func make(x: Int) -> Point
uses io:
    return Point(x: x)
`)
	external := filepath.Join(root, "external")
	writeCLIProjectFile(t, external, "Capsule.t4", `capsule External:
    id "tetra://external"
    version "1.0.0"
    source "src"
`)
	writeCLIProjectFile(t, external, "src/external.t4", `module external
pub func bias() -> Int:
    return 2
`)

	srv, client := net.Pipe()
	defer client.Close()
	defer srv.Close()
	if err := client.SetDeadline(time.Now().Add(15 * time.Second)); err != nil {
		t.Fatal(err)
	}
	var stderr bytes.Buffer
	done := make(chan int, 1)
	go func() { done <- runLSPStdio(srv, srv, &stderr) }()
	received := make(chan map[string]any, 48)
	readErr := make(chan error, 1)
	go func() {
		reader := bufio.NewReader(client)
		for {
			raw, err := readLSPMessage(reader)
			if err != nil {
				readErr <- err
				return
			}
			var reply map[string]any
			if err := json.Unmarshal(raw, &reply); err != nil {
				readErr <- err
				return
			}
			received <- reply
		}
	}()
	uri := workspaceTestURI(filepath.Join(app, "src", "main.t4"))
	send := func(id any, method string, params any) {
		t.Helper()
		m := map[string]any{"jsonrpc": "2.0", "method": method, "params": params}
		if id != nil {
			m["id"] = id
		}
		if err := writeLSPMessage(client, m); err != nil {
			t.Fatal(err)
		}
	}
	wait := func(id int, method string) map[string]any {
		t.Helper()
		for {
			select {
			case msg := <-received:
				if id != 0 && msg["id"] == float64(id) || id == 0 && msg["method"] == method {
					return msg
				}
			case err := <-readErr:
				t.Fatalf("read LSP id %d notification %q: %v", id, method, err)
				return nil
			}
		}
	}
	request := func(id int, method string, line, col int, extra map[string]any) map[string]any {
		t.Helper()
		params := toolingLSPPositionParams(uri, line, col)
		for key, value := range extra {
			params[key] = value
		}
		send(id, "textDocument/"+method, params)
		reply := wait(id, "")
		if reply["error"] != nil {
			t.Fatalf("%s: %v", method, reply)
		}
		return reply
	}
	send(1, "initialize", map[string]any{"rootUri": workspaceTestURI(workspace)})
	if answer := fmt.Sprint(wait(1, "")); !strings.Contains(answer, "textDocumentSync:2") {
		t.Fatal(answer)
	}
	send(nil, "initialized", map[string]any{})
	send(nil, "textDocument/didOpen", map[string]any{"textDocument": map[string]any{
		"uri": uri, "text": mainSource, "version": 1,
	}})
	const publish = "textDocument/publishDiagnostics"
	if got := fmt.Sprint(wait(0, publish)); !strings.Contains(got, "diagnostics:[]") {
		t.Fatalf("unexpected initial diagnostics: %s", got)
	}
	assertContains := func(reply map[string]any, wanted ...string) {
		t.Helper()
		text := fmt.Sprint(reply)
		for _, each := range wanted {
			if !strings.Contains(text, each) {
				t.Fatalf("result lacks %q: %s", each, text)
			}
		}
	}
	assertContains(request(2, "definition", 5, 21, nil), "model/src/model.t4", "line:9")
	assertContains(request(3, "hover", 5, 21, nil), "Build a point", "uses io", "Point")
	assertContains(request(4, "definition", 6, 26, nil), "external/src/external.t4")
	assertContains(request(5, "completion", 6, 17, nil), "label:x", "label:value")
	assertContains(request(6, "completion", 5, 20, nil), "label:Point", "label:make")
	assertContains(request(7, "references", 5, 21, map[string]any{
		"context": map[string]bool{"includeDeclaration": true},
	}), "closed.t4", "main.t4", "model.t4")
	assertContains(request(8, "rename", 5, 21, map[string]any{"newName": "makePoint"}),
		"closed.t4", "main.t4", "model.t4", "newText:makePoint")
	assertContains(request(9, "definition", 6, 17, nil), "model/src/model.t4", "line:2")
	assertContains(request(10, "definition", 6, 12, nil), "main.t4", "line:5")
	assertContains(request(11, "inlayHint", 5, 20, map[string]any{"range": lspRange{
		Start: lspPosition{Line: 0}, End: lspPosition{Line: 7},
	}}), "label:: Point", "label:x:")
	replace := func(version, line, start, end int, text string) {
		t.Helper()
		send(nil, "textDocument/didChange", map[string]any{
			"textDocument": map[string]any{"uri": uri, "version": version},
			"contentChanges": []lspTextChange{{Text: text, Range: &lspRange{
				Start: lspPosition{line, start}, End: lspPosition{line, end},
			}}},
		})
	}
	replace(2, 5, 20, 24, "obsolete")
	replace(3, 5, 20, 28, "missing")
	assertContains(wait(0, publish), "version:3", "missing")
	replace(4, 5, 20, 27, "make")
	assertContains(wait(0, publish), "version:4", "diagnostics:[]")
	send(12, "shutdown", nil)
	wait(12, "")
	send(nil, "exit", nil)
	if code := <-done; code != 0 || stderr.Len() != 0 {
		t.Fatalf("LSP exited with %d: %s", code, &stderr)
	}
}

func workspaceTestURI(path string) string { return (&url.URL{Scheme: "file", Path: path}).String() }
