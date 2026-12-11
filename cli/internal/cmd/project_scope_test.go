package cmd

import (
	"bytes"
	"path/filepath"
	"strings"
	"testing"
)

func TestProjectChecksResolvedScopes(t *testing.T) {
	dir := t.TempDir()
	writeCLIProjectFile(t, dir, "Capsule.t4", `capsule App:
    id "tetra://app"
    version "0.1.0"
    entry "main.t4"
    allow:
        fs.read("./data")
        net.connect("127.0.0.1:443")
        net.connect("api.example.com:443")
        env.read("PORT")
        io
        link
`)
	const source = `module main

func main() -> Int
uses io, capability:
    unsafe:
        let token: cap.io = core.cap_io()
        if core.fs_exists("./data/example", token):
            return 1
        if core.net_connect_tcp4_loopback(-1, 443, token) >= 0:
            return 2
    print("checked scopes")
    return 0
`
	run := func(src string, want string) {
		t.Helper()
		writeCLIProjectFile(t, dir, "main.t4", src)
		var out, diag bytes.Buffer
		code := runCLI([]string{"run", dir}, &out, &diag)
		if want == "" {
			if code != 0 || !strings.Contains(out.String(), "checked scopes") {
				t.Fatalf("valid scopes: %d: %s %s", code, out.String(), diag.String())
			}
		} else if code == 0 || !strings.Contains(diag.String(), want) {
			t.Errorf("expected %s: %d: %s %s", want, code, out.String(), diag.String())
		}
	}
	run(source, "")
	run(strings.Replace(source, "./data/example", "./database", 1), `fs.read("./database")`)
	run(strings.Replace(source, "443", "444", 1), `net.connect("127.0.0.1:444")`)
	const resolve = `module main
import lib.core.net.resolver as dns

func main() -> Int
uses io, link:
    var results = dns.resolve("api.example.com", 443, false)
    return dns.close(results)
`
	// Check the real resolver signature without doing a network lookup.
	for _, port := range []string{"443", "444"} {
		writeCLIProjectFile(t, dir, "main.t4", strings.Replace(resolve, "443", port, 1))
		var out, diag bytes.Buffer
		code := runCLI([]string{"check", dir}, &out, &diag)
		if port == "443" && code != 0 || port == "444" &&
			(code == 0 || !strings.Contains(diag.String(), `net.connect("api.example.com:444")`)) {
			t.Fatalf("resolver %s: %d %s", port, code, diag.String())
		}
	}
	run(`module main
import lib.core.os.environment as config
import lib.core.wire as wire

func main() -> Int
uses io, link:
    var storage = wire.empty()
    return config.env("OTHER", storage, 0, 1)
`, `env.read("OTHER")`)
}

func TestProjectRequiresRootForeignDelegation(t *testing.T) {
	dir := t.TempDir()
	const manifest = `capsule App:
    id "tetra://app"
    version "0.1.0"
    entry "main.t4"
    deps:
        tetra://helper 0.1.0 ../Helper
    allow:
        io
`
	writeCLIProjectFile(t, dir, "Helper/Capsule.t4", `capsule Helper:
    id "tetra://helper"
    version "0.1.0"
`)
	writeCLIProjectFile(t, dir, "Helper/helper.t4", `module helper
pub func value() -> Int:
    unsafe:
        return 17
    return 0
`)
	writeCLIProjectFile(t, dir, "App/main.t4", `module main
import helper as h
func main() -> Int
uses io:
    if h.value() != 17:
        return 1
    print("delegated")
    return 0
`)
	run := func(extra string) (int, string) {
		writeCLIProjectFile(t, dir, "App/Capsule.t4", manifest+extra)
		var out, diag bytes.Buffer
		code := runCLI([]string{"run", filepath.Join(dir, "App")}, &out, &diag)
		return code, out.String() + diag.String()
	}
	const grant = `ffi.allow("tetra://helper")`
	if code, text := run(""); code == 0 || !strings.Contains(text, grant) {
		t.Errorf("missing root grant: %d: %s", code, text)
	}
	code, text := run("        " + grant + "\n")
	if code != 0 || !strings.Contains(text, "delegated") {
		t.Errorf("explicit root grant: %d: %s", code, text)
	}
	writeCLIProjectFile(t, dir, "Helper/helper.t4", `module helper
extern "C":
    func getpid() -> Int

pub func value() -> Int:
    return 17
`)
	if code, text := run(""); code == 0 || !strings.Contains(text, "extern requires root") {
		t.Errorf("undelegated extern: %d: %s", code, text)
	}
}

func TestProjectTransitiveScopesWithoutLock(t *testing.T) {
	dir := t.TempDir()
	writeCLIProjectFile(t, dir, "App/Capsule.t4", `capsule App:
    id "tetra://app"
    version "0.1.0"
    entry "main.t4"
    deps:
        tetra://middle 0.1.0 ../Middle
    allow:
        fs.read("./data")
        env.read("PORT")
        io
`)
	writeCLIProjectFile(t, dir, "Middle/Capsule.t4", `capsule Middle:
    id "tetra://middle"
    version "0.1.0"
    deps:
        tetra://leaf 0.1.0 ../Leaf
    allow:
        fs.read("./data/records")
`)
	writeCLIProjectFile(t, dir, "App/main.t4", `module main
func main() -> Int
uses io:
    print("scopes accepted")
    return 0
`)
	const leaf = `capsule Leaf:
    id "tetra://leaf"
    version "0.1.0"
    allow:
        `
	app := filepath.Join(dir, "App")
	run := func(scope string) (int, string) {
		writeCLIProjectFile(t, dir, "Leaf/Capsule.t4", leaf+scope+"\n")
		var out, diag bytes.Buffer
		code := runCLI([]string{"run", app}, &out, &diag)
		return code, out.String() + diag.String()
	}
	if code, text := run(`fs.read("./data/records/input")`); code != 0 ||
		!strings.Contains(text, "scopes accepted") {
		t.Fatalf("valid delegation: %d: %s", code, text)
	}
	for _, scope := range []string{`env.read("PORT")`, `fs.read("./data/other")`,
		`net.connect("example.com:443")`, `ffi.allow("tetra://leaf")`} {
		code, text := run(scope)
		if code == 0 || !strings.Contains(text, "missing required permission "+scope) {
			t.Errorf("invalid delegation of %s: %d: %s", scope, code, text)
		}
	}
}
