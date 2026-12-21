package native

import (
	"bytes"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func TestAffectedFiles(t *testing.T) {
	a := entry{identity{"examples/a.t4", 0, "first"}, strings.Repeat("a", 64)}
	b := entry{identity{"lib/b.t4", 1, "second"}, strings.Repeat("b", 64)}
	before := []entry{a, b}
	if err := validateEntries(before); err != nil {
		t.Fatal(err)
	}
	for _, bad := range [][]entry{nil, {a, a}, {b, a}, {{a.identity, ""}}} {
		if validateEntries(bad) == nil {
			t.Fatalf("accepted invalid inventory: %v", bad)
		}
	}
	if _, got := affected(before, before); len(got) != 0 {
		t.Fatal("unchanged inputs ran")
	}
	b.Hash = strings.Repeat("c", 64)
	paths, got := affected(before, []entry{a, b})
	if !slices.Equal(paths, []string{b.Filename}) || !slices.Equal(got, []entry{b}) {
		t.Fatalf("wrong affected tests: %v %v", paths, got)
	}
	if paths, _ := affected(before, []entry{a}); !slices.Equal(paths, roots) {
		t.Fatal("deletion did not force full run")
	}
}

func TestNativeClassification(t *testing.T) {
	id := identity{"examples/a.t4", 0, "sample"}
	mixed := outcomes{id: pass}
	mixed[id] |= fail
	if mixed.status() != "flaky" {
		t.Fatal("mixed run must not pass")
	}
	var out bytes.Buffer
	v := engine{out: &out}
	e := entry{id, strings.Repeat("a", 64)}
	r := run{record{Inventory: []entry{e}}, outcomes{id: pass}}
	prior := run{r.record, outcomes{id: fail}}
	seen := observations{}
	seen.add(prior)
	v.describe(r, seen)
	if !strings.Contains(out.String(), "flaky: examples/a.t4:0 sample") {
		t.Fatal(out.String())
	}
	if _, err := v.bisect([]run{r, prior}); err == nil ||
		!strings.Contains(err.Error(), "inconsistent outcomes") {
		t.Fatalf("accepted a flaky regression boundary: %v", err)
	}
	out.Reset()
	r.Inventory = []entry{{id, strings.Repeat("b", 64)}}
	v.describe(r, seen)
	if strings.Contains(out.String(), "flaky") {
		t.Fatal("classified changed inputs as flaky")
	}
}

func TestNativeExperiments(t *testing.T) {
	src := []byte(`// true
func value() -> Bool:
    print("true - false ==")
    return true
test "case":
    expect value() == true
`)
	changes, err := candidates(src, 10)
	if err != nil || len(changes) != 1 || changes[0].line != 4 || changes[0].to != "false" {
		t.Fatalf("bad token mutations: %+v %v", changes, err)
	}
	expr := "func ok() -> Bool:\n    return 1 + 1 == 2\n"
	ops, err := candidates([]byte(expr), 2)
	if err != nil || len(ops) != 2 || ops[1].line != 2 ||
		ops[1].offset != strings.Index(expr, "==") || ops[1].to != "!=" {
		t.Fatalf("bad comparison mutation: %+v %v", ops, err)
	}
	if !slices.Equal(samples(5, 20, 60), samples(5, 20, 60)) {
		t.Fatal("unstable seed")
	}
	for _, value := range []int{-80, 80} {
		got, err := shrink(value, func(x int) (bool, error) { return x <= -7 || x >= 7, nil })
		if err != nil || got != value/80*7 {
			t.Fatalf("shrink(%d) = %d %v", value, got, err)
		}
	}
}

func TestNativeEndToEnd(t *testing.T) {
	binary := os.Getenv("TETRA_NATIVE_TEST_COMPILER")
	if binary == "" {
		t.Skip("set TETRA_NATIVE_TEST_COMPILER to the bootstrapped CLI")
	}
	root := t.TempDir()
	files := sources{
		"examples/a.t4": []byte("import lib.value as v\ntest \"dependent\":\n    expect v.ok()\n"),
		"lib/value.t4":  []byte("module lib.value\npub func ok() -> Bool:\n    return true\n"),
		"packages/b.t4": []byte("test \"independent\":\n    expect true\n"),
	}
	if err := files.write(root); err != nil {
		t.Fatal(err)
	}
	invoke := func(code int, action string, args ...string) string {
		t.Helper()
		var out, diag bytes.Buffer
		command := []string{action}
		if action != "history" {
			command = append(command, "--compiler="+binary)
		}
		got := Run(root, append(command, args...), &out, &diag)
		if got != code {
			t.Fatalf("%s: exit %d, want %d\n%s%s", action, got, code, out.String(), diag.String())
		}
		return out.String()
	}
	good := strings.Fields(invoke(0, "run", "--jobs=2", "--repeat=2"))[0]
	if !strings.Contains(invoke(1, "run", "--jobs=2", "--affected"), "skipped") {
		t.Fatal("unchanged run hid empty selection")
	}
	invoke(0, "mutate", "--file=lib/value.t4", "--limit=1")
	files["lib/value.t4"] = append(files["lib/value.t4"], []byte("// changed\n")...)
	if err := files.write(root); err != nil {
		t.Fatal(err)
	}
	if out := invoke(0, "run", "--jobs=2", "--affected"); !strings.Contains(out, "tests=1/2") {
		t.Fatal("missing transitive selection: " + out)
	}
	files["lib/value.t4"] = bytes.ReplaceAll(files["lib/value.t4"], []byte("true"), []byte("false"))
	if err := files.write(root); err != nil {
		t.Fatal(err)
	}
	bad := strings.Fields(invoke(1, "run", "--jobs=2"))[0]
	invoke(0, "repro", good)
	invoke(1, "repro", bad)
	if out := invoke(0, "bisect", good, bad); !strings.Contains(out, "first-fail="+bad) {
		t.Fatal(out)
	}
	if out := invoke(0, "history"); strings.Count(out, "image=") != 3 {
		t.Fatal(out)
	}
	fixture := []byte("func invariant(value: Int) -> Bool:\n    return value < 7\n")
	if err := os.WriteFile(filepath.Join(root, "sample.t4"), fixture, 0600); err != nil {
		t.Fatal(err)
	}
	out := invoke(1, "property", "--file=sample.t4", "--cases=8", "--seed=4", "--bound=99")
	if !strings.Contains(out, "input=99 shrunk=7") {
		t.Fatal(out)
	}
	binaryHash, err := binaryDigest(binary)
	if err != nil {
		t.Fatal(err)
	}
	v := engine{home: filepath.Join(root, ".cache", "verify", "native"), binary: binary,
		compiler: binaryHash, out: io.Discard, diag: io.Discard}
	history, err := v.history()
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(v.home, history[0].Image, "lib", "value.t4")
	if err := os.WriteFile(path, []byte("changed"), 0600); err != nil {
		t.Fatal(err)
	}
	invoke(2, "repro", good)
}
