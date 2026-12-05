package compiler_test

import (
	"path/filepath"
	"strings"
	"testing"

	compiler "tetra_language/compiler"
)

func TestCoreValueVisibility(t *testing.T) {
	for _, tc := range []struct {
		name, expr, want string
	}{
		{"public", "item.open", ""},
		{"private", "item.hidden", "field 'hidden' of 'lib.values.Record' is private"},
		{"private construction", "values.Record{open: 1, hidden: 2}.open", "is private"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			writeTestFiles(t, dir, map[string]string{
				"lib/values.tetra": `module lib.values

pub struct Record:
    pub open: Int
    hidden: Int

pub typealias Value = Record

pub func record() -> Value:
    return Record{open: 3, hidden: 7}
`,
				"app/main.tetra": `module app.main
import lib.values as values

func main() -> Int:
    let item: values.Value = values.record()
    return ` + tc.expr + "\n",
			})
			world, err := compiler.LoadWorld(filepath.Join(dir, "app", "main.tetra"))
			if err != nil {
				t.Fatal(err)
			}
			_, err = compiler.CheckWorld(world)
			if tc.want == "" && err != nil {
				t.Fatal(err)
			}
			if tc.want != "" && (err == nil || !strings.Contains(err.Error(), tc.want)) {
				t.Fatalf("check error = %v; want %q", err, tc.want)
			}
		})
	}
}

func TestCoreValueDiagnostics(t *testing.T) {
	tests := []struct {
		name, source, want string
	}{
		{"cyclic alias", `typealias A = B
typealias B = A

func main() -> Int:
    return 0
`, "cyclic type alias"},
		{"dynamic value in table", `var n: Int = 1
const values = [1, n]

func main() -> Int:
    return 0
`, "table element is not a constant"},
		{"mutable closure escapes", `func main() -> Int:
    var n = 0
    let add: fn() -> Int = fn() -> Int:
        n += 1
        return n
    let alias: fn() -> Int = add
    return alias()
`, "can only be called directly"},
		{"OR binds different names", `enum Pair:
    case both(Int, Int)

func main() -> Int:
    match Pair.both(1, 2):
        case Pair.both(a, _) | Pair.both(_, b):
            return 0
        case _:
            return 1
`, "OR alternatives must bind the same names and types"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			parsed, err := compiler.Parse([]byte(tc.source))
			if tc.name == "dynamic value in table" {
				dir := t.TempDir()
				writeTestFiles(t, dir, map[string]string{"main.tetra": tc.source})
				world, loadErr := compiler.LoadWorld(filepath.Join(dir, "main.tetra"))
				if loadErr != nil {
					t.Fatal(loadErr)
				}
				_, err = compiler.CheckWorld(world)
			} else if err == nil {
				_, err = compiler.Check(parsed)
			}
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("check error = %v; want %q", err, tc.want)
			}
		})
	}
}
