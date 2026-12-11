package cmd

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"tetra_language/compiler"
)

func TestProveChecksCompiledContracts(t *testing.T) {
	path := filepath.Join("..", "..", "..", "examples", "cli", "contracts", "main.t4")
	src, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	input := filepath.Join(dir, "main.t4")
	check := func(op, source, want string, success bool) {
		t.Helper()
		writeCLIProjectFile(t, dir, "main.t4", source)
		var out, diag bytes.Buffer
		code := runCLI([]string{op, input}, &out, &diag)
		if (code == 0) != success || !strings.Contains(out.String()+diag.String(), want) {
			t.Fatalf("%s: %d: %s %s; expected %q", op, code, out.String(), diag.String(), want)
		}
	}
	check("run", string(src), "contracts passed", true)
	check("prove", string(src), "Proved 7 obligations", true)
	viaLocal := strings.Replace(string(src), "let port: Port = endpoint(443u16)",
		"let chosen = 443u16\n    let port: Port = endpoint(chosen)", 1)
	check("prove", viaLocal, "Proved 7 obligations", true)
	for _, tc := range []struct{ old, new, want string }{
		{"func endpoint", "struct Record:\n    port: Port\n\nfunc endpoint", "where requires"},
		{"let port: Port", "let f: fn(u16) -> u16 = endpoint\n    let port: Port",
			"check its where contract"},
		{"endpoint(443u16)", "endpoint(0u16)", "where contract for port"},
		{"transfer(23u64)", "transfer(1001u64)", "requires [1, 1000]; inferred 1001"},
		{"return port", "return 0u16", "where contract for result"},
		{"value >= 1", "value > 65535", "empty where range"},
		{"amount > 0", "other > 0", "where must compare 'amount'"},
		{"value > 0 && value <= 1000", "value <= 1000", "where contract for amount"},
		{"value > 0 && value <= 1000", "value > 0", "where contract for amount"},
		{"return 0u64", "return transfer(value)", "where contract for amount"},
	} {
		mutated := strings.Replace(string(src), tc.old, tc.new, 1)
		check("check", mutated, tc.want, false)
		check("prove", mutated, tc.want, false)
	}
	unchecked := strings.Replace(string(src), " where divisor > 0", "", 1)
	check("check", unchecked, "Checked:", true)
	check("prove", unchecked, "cannot prove divisor is nonzero", false)
	check("prove", "module main\nfunc main() -> Int:\n    return 0\n", "no where", false)
}

func TestWhereInterfaceIdentity(t *testing.T) {
	src := []byte(`module counter
pub func count(n: u64 where n >= 1) -> u64:
    return n
`)
	iface, err := compiler.GenerateInterfaceFromSource(src, "counter.t4")
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Contains(iface, []byte("where n >= 1")) {
		t.Fatal("interface lost where clause")
	}
	changed := bytes.Replace(src, []byte(">= 1"), []byte(">= 2"), 1)
	if err := compiler.ValidateInterfaceAgainstSource(changed, iface, "counter.t4"); err == nil {
		t.Fatal("old interface accepted a different lower bound")
	}
}
