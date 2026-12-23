package proof

import (
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

type nativeSourceSnippets struct {
	clone, call, assign, compare, keys string
}

const changedProcessField = "var observed struct { CacheHits int }; _ = observed.CacheHits"

func nativeReviewedSnippets(t *testing.T) nativeSourceSnippets {
	t.Helper()
	path := filepath.Join("..", "..", "..", "..", "compiler",
		"driver", "compiler_loop_current_owner_native_candidate.go")
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	fset := token.NewFileSet()
	file, err := parser.ParseFile(fset, path, raw, 0)
	if err != nil {
		t.Fatal(err)
	}
	pkg := &typedPackage{fset: fset, sources: map[string][]byte{path: raw}}
	var snippets nativeSourceSnippets
	counts := map[string]int{}
	ast.Inspect(file, func(node ast.Node) bool {
		if node == nil {
			return true
		}
		digest := sourceNodeDigest(pkg, node)
		var dst *string
		switch digest {
		case nativeSourceDigests.clone:
			dst = &snippets.clone
		case nativeSourceDigests.call:
			dst = &snippets.call
		case nativeSourceDigests.assign:
			dst = &snippets.assign
		case nativeSourceDigests.compare:
			dst = &snippets.compare
		case nativeSourceDigests.keys:
			dst = &snippets.keys
		}
		if dst != nil {
			counts[digest]++
			f := fset.File(node.Pos())
			*dst = string(raw[f.Offset(node.Pos()):f.Offset(node.End())])
		}
		return true
	})
	for _, digest := range []string{nativeSourceDigests.clone, nativeSourceDigests.call,
		nativeSourceDigests.assign, nativeSourceDigests.compare, nativeSourceDigests.keys} {
		if counts[digest] != 1 {
			t.Fatalf("reviewed source %s matched %d nodes", digest, counts[digest])
		}
	}
	return snippets
}

func nativeFixtureSource(parts nativeSourceSnippets) string {
	return fmt.Sprintf(`package driver
import ("fmt"; "reflect")
type input struct { value int }
type fixtureBuild struct { world *input; checked *input }
type loopCurrentOwnerNativeSourcesV1 struct { World *input; Checked *input }
type otherSources struct { World *input; Checked *input }
type loopCurrentOwnerNativePointerV1 struct { typ reflect.Type; address uintptr }
type loopCurrentOwnerNativeMapKeyV1 struct { live any; copy any }
type loopCurrentOwnerNativeSourceIROriginV1 struct {
 build fixtureBuild
 options int
 sources any
 mapKeys []loopCurrentOwnerNativeMapKeyV1
 alternate []loopCurrentOwnerNativeMapKeyV1
}
type loopCurrentOwnerNativeSourceIRPermitV1 struct {
 origin *loopCurrentOwnerNativeSourceIROriginV1
 options int
 build fixtureBuild
}
func cloneLoopCurrentOwnerNativeOptionsV1(v int) int { return v }
%s
func prepareLoopCurrentOwnerNativeSourceIRPermitV1() error {
 build := fixtureBuild{}
 opt := 0
 origin := &loopCurrentOwnerNativeSourceIROriginV1{
  build: build, options: cloneLoopCurrentOwnerNativeOptionsV1(opt),
 }
 %s
 if err != nil { return err }
 %s
 return nil
}
func (permit *loopCurrentOwnerNativeSourceIRPermitV1) verifySourceIRV1() error {
 origin := permit.origin
 if !reflect.DeepEqual(permit.options, origin.options) ||
  %s {
  return fmt.Errorf("changed")
 }
 %s
 return nil
}
`, parts.clone, parts.call, parts.assign, parts.compare, parts.keys)
}

func nativeReplace(t *testing.T, input, old, replacement string) string {
	t.Helper()
	if strings.Count(input, old) != 1 {
		t.Fatalf("fixture replacement matched %d times: %q", strings.Count(input, old), old)
	}
	return strings.Replace(input, old, replacement, 1)
}

func nativeFixtureListing(t *testing.T, root string) []byte {
	t.Helper()
	cmd := exec.Command("go", "list", "-p=1", "-deps", "-export", "-json", "./compiler/driver")
	cmd.Dir = root
	cmd.Env = append(os.Environ(), "GOWORK=off")
	raw, err := cmd.Output()
	if err != nil {
		if exit, ok := err.(*exec.ExitError); ok {
			t.Fatalf("list fixture: %v: %s", err, exit.Stderr)
		}
		t.Fatal(err)
	}
	decoder := json.NewDecoder(bytes.NewReader(raw))
	var data bytes.Buffer
	encoder := json.NewEncoder(&data)
	variants := 0
	for {
		var meta listedPackage
		if err := decoder.Decode(&meta); err == io.EOF {
			break
		} else if err != nil {
			t.Fatal(err)
		}
		if err := encoder.Encode(meta); err != nil {
			t.Fatal(err)
		}
		if meta.ImportPath == nativePackage {
			meta.ForTest = meta.ImportPath
			meta.ImportPath += " [fixture.test]"
			meta.GoFiles = append(meta.GoFiles, "fixture_test.go")
			if err := encoder.Encode(meta); err != nil {
				t.Fatal(err)
			}
			variants++
		}
	}
	if variants != 1 {
		t.Fatalf("fixture package variants = %d", variants)
	}
	return data.Bytes()
}

func TestReviewedNativeSourceStatements(t *testing.T) {
	parts := nativeReviewedSnippets(t)
	root := t.TempDir()
	dir := filepath.Join(root, "compiler", "driver")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	write := func(name, text string) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(dir, name), []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(filepath.Join(root, "go.mod"), []byte("module tetra_language\n\ngo 1.26\n"),
		0o600); err != nil {
		t.Fatal(err)
	}
	base := nativeFixtureSource(parts)
	const testFile = `package driver
import "reflect"
var _ = reflect.ValueOf
func TestPrepare() { _ = prepareLoopCurrentOwnerNativeSourceIRPermitV1() }
func TestVerify() { p := &loopCurrentOwnerNativeSourceIRPermitV1{}; _ = p.verifySourceIRV1() }
`
	write("fixture.go", base)
	write("fixture_test.go", testFile)
	listing := nativeFixtureListing(t, root)
	type mutation func(*testing.T, string, string) (string, string)
	unchanged := func(_ *testing.T, source, test string) (string, string) { return source, test }
	edit := func(old, replacement string) mutation {
		return func(t *testing.T, source, test string) (string, string) {
			return nativeReplace(t, source, old, replacement), test
		}
	}
	appendTest := func(extra string) mutation {
		return func(_ *testing.T, source, test string) (string, string) {
			return source, test + "\n" + extra + "\n"
		}
	}
	callShape := func(old, replacement, prefix string) mutation {
		return func(t *testing.T, source, test string) (string, string) {
			changed := nativeReplace(t, parts.call, old, replacement)
			nativeSourceDigests.call = fmt.Sprintf("%x", sha256.Sum256([]byte(changed)))
			return nativeReplace(t, source, parts.call, prefix+changed), test
		}
	}
	callObserver := func(after string) mutation {
		return func(t *testing.T, source, test string) (string, string) {
			source = nativeReplace(t, source, after, after+"\n observeProcess()")
			return source + "\nfunc observeProcess() { " + changedProcessField + " }\n", test
		}
	}
	environmentRead := func(after string) mutation {
		return func(t *testing.T, source, test string) (string, string) {
			source = nativeReplace(t, source, `import ("fmt"; "reflect")`,
				`import ("fmt"; "reflect"; "os")`)
			return nativeReplace(t, source, after, after+"\n _ = os.Environ()"), test
		}
	}
	missingBody := func(function, next string) mutation {
		return func(t *testing.T, source, test string) (string, string) {
			start, end := strings.Index(source, function), len(source)
			if next != "" {
				end = strings.Index(source, next)
			}
			if start < 0 || end <= start {
				t.Fatal("fixture function boundary missing")
			}
			return source[:start] + function + "\n" + source[end:], test
		}
	}
	const makeMap = "make(map[loopCurrentOwnerNativePointerV1]reflect.Value)"
	const changedValue = changedProcessField
	for _, tc := range []struct {
		name    string
		mutate  mutation
		prepare bool
		verify  bool
		process bool
	}{
		{"safe", unchanged, true, true, false},
		{"edited_clone", edit("if !in.IsValid() {", "if !in.IsValid() { /* edited */"),
			false, false, false},
		{"edited_call", edit(parts.call, strings.Replace(parts.call, "reflect.ValueOf(",
			"reflect.ValueOf(/* edited */", 1)), false, false, false},
		{"edited_assignment", edit(parts.assign, strings.Replace(parts.assign, "copy.Interface()",
			"copy.Interface(/* edited */)", 1)), false, false, false},
		{"edited_compare", edit(parts.compare, strings.Replace(parts.compare, "origin.sources)",
			"origin.sources /* edited */)", 1)), false, false, false},
		{"edited_keys_loop", edit(parts.keys, strings.Replace(parts.keys, "key.live, key.copy",
			"key.live /* edited */, key.copy", 1)), false, false, false},
		{"different_root", callShape("loopCurrentOwnerNativeSourcesV1{",
			"otherSources{", ""), false, false, false},
		{"process_root", edit("type input struct { value int }",
			"type input struct { CacheHits int }"), false, false, true},
		{"error_root", edit("type input struct { value int }",
			"type input struct { err error }"), false, false, false},
		{"nonfresh_seen", callShape(makeMap, "seen", "seen := "+makeMap+"\n "),
			false, false, false},
		{"other_key_field", callShape("&origin.mapKeys", "&origin.alternate", ""),
			false, false, false},
		{"second_caller", appendTest(`func otherCall() {
 var keys []loopCurrentOwnerNativeMapKeyV1
 _, _ = cloneLoopCurrentOwnerNativeValueV1(reflect.ValueOf(0),
  make(map[loopCurrentOwnerNativePointerV1]reflect.Value), &keys)
}`), false, false, false},
		{"second_source_write", appendTest(`func otherWrite(o *loopCurrentOwnerNativeSourceIROriginV1) {
 o.sources = 4
}`), false, false, false},
		{"test_file_keys_write", appendTest(`func mutateKeys(o *loopCurrentOwnerNativeSourceIROriginV1) {
 o.mapKeys = nil
}`), false, false, false},
		{"same_named_other_fields", appendTest(`type otherOrigin struct { sources any; mapKeys []int }
func otherWrite(o *otherOrigin) { o.sources = 4; o.mapKeys = nil }`), true, true, false},
		{"copy_reassigned", edit(parts.assign, "copy = reflect.ValueOf(3)\n "+parts.assign),
			false, false, false},
		{"whole_origin_write", appendTest(`func replaceOrigin(o *loopCurrentOwnerNativeSourceIROriginV1) {
 *o = loopCurrentOwnerNativeSourceIROriginV1{}
}`), false, false, false},
		{"source_in_literal", appendTest(`var forged = loopCurrentOwnerNativeSourceIROriginV1{
 sources: 5,
}`), false, false, false},
		{"clone_function_value", appendTest("var cloneAlias = cloneLoopCurrentOwnerNativeValueV1"),
			false, false, false},
		{"prepare_without_body", missingBody(
			"func prepareLoopCurrentOwnerNativeSourceIRPermitV1() error",
			"func (permit *loopCurrentOwnerNativeSourceIRPermitV1) verifySourceIRV1() error"),
			false, false, false},
		{"verify_without_body", missingBody(
			"func (permit *loopCurrentOwnerNativeSourceIRPermitV1) verifySourceIRV1() error",
			""), false, false, false},
		{"process_outside_prepare", edit(parts.assign, parts.assign+"\n "+changedValue),
			true, true, true},
		{"process_outside_verify", edit(parts.keys, parts.keys+"\n "+changedValue),
			true, true, true},
		{"process_callee_prepare", callObserver(parts.assign), true, true, true},
		{"process_callee_verify", callObserver(parts.keys), true, true, true},
		{"environment_outside_prepare", environmentRead(parts.assign), false, true, false},
		{"environment_outside_verify", environmentRead(parts.keys), true, false, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			original := nativeSourceDigests
			defer func() { nativeSourceDigests = original }()
			source, tests := tc.mutate(t, base, testFile)
			write("fixture.go", source)
			write("fixture_test.go", tests)
			scan, err := NewTypedProcessClassifier(root, listing)
			if err != nil {
				t.Fatal(err)
			}
			for _, target := range []struct {
				name string
				want bool
			}{{"TestPrepare", tc.prepare}, {"TestVerify", tc.verify}} {
				got := scan.Classify("./compiler/driver/" + target.name)
				wantProcess := tc.process && (tc.name == "process_root" ||
					(strings.HasSuffix(tc.name, "_prepare") && target.name == "TestPrepare") ||
					(strings.HasSuffix(tc.name, "_verify") && target.name == "TestVerify"))
				if got.Complete != target.want || got.ProcessBehavior != wantProcess {
					t.Errorf("%s: classification = %+v; want complete=%t process=%t",
						target.name, got, target.want, wantProcess)
				}
			}
		})
	}
}
