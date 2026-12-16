package cmd

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func copyMesh(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	if err := os.CopyFS(root, os.DirFS(shopRoot(t))); err != nil {
		t.Fatal(err)
	}
	return root
}

func editMesh(t *testing.T, path, old, next string) {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(b), old) {
		t.Fatalf("missing %s in %s", old, path)
	}
	raw := strings.ReplaceAll(string(b), old, next)
	if err := os.WriteFile(path, []byte(raw), 0600); err != nil {
		t.Fatal(err)
	}
}

func historyRun(t *testing.T, dir string, pass bool, args ...string) string {
	t.Helper()
	var out bytes.Buffer
	code := runCLIWithDeps(args, dir, cliDeps{}, &out, &out)
	if (code == 0) != pass {
		t.Fatalf("%v: code=%d %s", args, code, out.String())
	}
	return out.String()
}

func TestServiceScopeHistory(t *testing.T) {
	t.Setenv("XDG_CACHE_HOME", t.TempDir())
	dir := filepath.Join(copyMesh(t), "auth")
	manifest := filepath.Join(dir, "Capsule.t4")
	commit := func(message string) string {
		out := historyRun(t, dir, true, "eco", "commit", "-m", message)
		return strings.Fields(out)[0]
	}
	base := commit("initial")
	editMesh(t, manifest, "ffi.deny", "ffi.deny\n        fs.read(\"./data\")")
	read := commit("read data")
	diff := historyRun(t, dir, false, "eco", "diff", base, read)
	if !strings.Contains(diff, `allow escalation: fs.read("./data")`) {
		t.Fatal(diff)
	}
	editMesh(t, manifest, "./data", "./data/store")
	narrow := commit("narrow scope")
	historyRun(t, dir, true, "eco", "diff", read, narrow)
	if _, err := defaultCLI().resolveTodexInput(dir); err == nil ||
		!strings.Contains(err.Error(), "unsupported Capsule permission") {
		t.Fatalf("standalone Todex dropped a service scope: %v", err)
	}
}

func TestServiceHistory(t *testing.T) {
	t.Setenv("XDG_CACHE_HOME", t.TempDir())
	root := copyMesh(t)
	dir := filepath.Join(root, "billing")
	file := filepath.Join(dir, "billing.t4")
	manifest := filepath.Join(dir, "Capsule.t4")
	eco := func(pass bool, args ...string) string {
		t.Helper()
		return historyRun(t, dir, pass, append([]string{"eco"}, args...)...)
	}
	check := func(pass bool) {
		t.Helper()
		s := historyRun(t, root, pass, "check", "gateway")
		if !pass && !strings.Contains(s, "incompatible wire schema") {
			t.Fatal(s)
		}
	}
	check(true)
	first := strings.Fields(eco(true, "commit", "-m", "first"))[0]
	eco(true, "branch", "change")
	editMesh(t, file, "invoice.units * invoice.price", "invoice.price * invoice.units")
	second := strings.Fields(eco(true, "commit", "-m", "internal"))[0]
	if first == second || eco(true, "diff", first, second) != "internal\n" {
		t.Fatal("missing internal diff")
	}
	eco(true, "branch", "main")
	eco(true, "merge", "change")
	if !strings.Contains(eco(true, "log"), "internal") {
		t.Fatal("missing fast-forward")
	}
	eco(true, "branch", "extension")
	extended := "    func tax(price: Int) -> Int:\n        return price / 3\n\nfunc main()"
	editMesh(t, file, "func main()", extended)
	eco(true, "commit", "-m", "tax")
	if !strings.Contains(eco(true, "diff", "main", "extension"), "extension: billing.tax") {
		t.Fatal("missing API extension")
	}
	editMesh(t, file, extended, "func main()")
	eco(true, "branch", "unsafe", "main")
	editMesh(t, manifest, "ffi.deny", "ffi.deny\n        io")
	eco(true, "commit", "-m", "extra io")
	if !strings.Contains(eco(false, "diff", "main", "unsafe"), "allow escalation: io") {
		t.Fatal("missing grant")
	}
	check(false)
	editMesh(t, file, "Invoice) -> Int:", "Invoice) -> Int\n    uses io:")
	editMesh(t, file, "main() -> Int:", "main() -> Int\nuses io:")
	eco(true, "commit", "-m", "io effect")
	changes := eco(false, "diff", "main", "unsafe")
	if !strings.Contains(changes, "effect escalation: billing.charge io") {
		t.Fatal("missing effect")
	}
	editMesh(t, file, "Invoice) -> Int\n    uses io:", "Invoice) -> Int:")
	editMesh(t, file, "main() -> Int\nuses io:", "main() -> Int:")
	editMesh(t, manifest, "ffi.deny\n        io", "ffi.deny")
	editMesh(t, file, "pub price: Int", "pub price: i64")
	editMesh(t, file, "invoice.price * invoice.units", "(invoice.price as Int) * invoice.units")
	eco(true, "commit", "-m", "new layout")
	if !strings.Contains(eco(false, "diff", "main", "unsafe"), "breaking: struct Invoice") {
		t.Fatal("missing record break")
	}
	check(false)
	eco(true, "branch", "main")
	eco(false, "merge", "unsafe")
	editMesh(t, file, "pub price: i64", "pub price: Int")
	editMesh(t, file, "(invoice.price as Int)", "invoice.price")
	eco(true, "commit", "-m", "another parent")
	eco(false, "merge", "extension")
	editMesh(t, file, "func main()", extended)
	eco(true, "merge", "--resolved", "extension")
	if got := eco(true, "log"); !strings.Contains(strings.Split(got, "\n")[0], ",") {
		t.Fatal("two-parent merge missing", got)
	}
	pack := filepath.Join(t.TempDir(), "billing.teco")
	eco(true, "push", pack)
	clone := filepath.Join(copyMesh(t), "billing")
	historyRun(t, clone, true, "eco", "pull", pack)
	if historyRun(t, clone, true, "eco", "log") != eco(true, "log") {
		t.Fatal("history changed in transit")
	}
	raw, err := os.ReadFile(pack)
	if err != nil {
		t.Fatal(err)
	}
	raw[len(raw)/2] ^= 1
	if err := os.WriteFile(pack, raw, 0600); err != nil {
		t.Fatal(err)
	}
	historyRun(t, clone, false, "eco", "pull", pack)
	if historyRun(t, clone, true, "eco", "log") != eco(true, "log") {
		t.Fatal("failed pull changed HEAD")
	}
}
