package proof

import (
	"bytes"
	"encoding/json"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestTypedProcessClassificationSources(t *testing.T) {
	root := t.TempDir()
	dir := filepath.Join(root, "compiler", "tests", "example")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	source := `package example
import ("context"; "encoding/json"; "flag"; "fmt"; "os"; "os/exec"; "reflect"; "strings"; "syscall";
 "testing"; "time"; "unsafe";
 api "tetra_language/compiler/exampleapi"; "tetra_language/compiler/internal/nodes")
type result struct { CacheHits int }
func read() { var r result; _ = r.CacheHits }
func plain() {}
var hook = read
var table = map[string]func(){"read": read}
var harmless = map[string]func(){"plain": plain}
var built = api.Make()
type failure struct { r result }
func (e *failure) Error() string { _ = e.r.CacheHits; return "failure" }
type fileInfo struct { r result }
func (fileInfo) Name() string { return "" }
func (fileInfo) Size() int64 { return 0 }
func (f fileInfo) Mode() os.FileMode { _ = f.r.CacheHits; return 0 }
func (fileInfo) ModTime() time.Time { return time.Time{} }
func (fileInfo) IsDir() bool { return false }
func (fileInfo) Sys() any { return nil }
type absent interface { Missing() }
type popper interface { Pop() }
type holder struct { fn func() }
func invoke(fn func()) { fn() }
func TestError() { var e error = &failure{}; _ = e.Error() }
func TestStandardInterface(ctx context.Context) { _ = ctx.Err() }
func TestFileInfoInterface(info os.FileInfo) { _ = info.Mode() }
func TestMissingMethod(e absent) { e.Missing() }
func TestHook() { hook() }
func TestTable() { table["read"]() }
func TestHarmlessTable() { harmless["plain"]() }
func TestFactoryValue() { built() }
func TestImportedMethod() { var p popper = api.Provider{}; p.Pop() }
func TestNamedParameterMethod() { var p api.Cross = &nodes.CrossValue{}; _ = p.Match(api.Arg{}) }
func TestParameter() { invoke(read) }
func TestField() { h := holder{fn: read}; h.fn() }
func TestImportedFunctionValue() { fn := api.Read; fn() }
func TestReflect() { reflect.ValueOf(read).Interface().(func())() }
func TestReflectFunctionPointer() { _ = reflect.ValueOf(plain).Pointer() }
func TestReflectResultPointer() { _ = reflect.ValueOf(&result{}).Pointer() }
func TestReflectFunctionEscape() { _ = reflect.ValueOf(read).Interface() }
func TestReflectSealed() { _ = reflect.DeepEqual(nodes.Holder{}, nodes.Holder{}) }
func TestReflectAnonymousClosed() {
 var v struct { Item interface { UniqueUntyped() } }
 v.Item = nodes.UntypedSafe{}; _ = reflect.DeepEqual(v, v)
}
func TestReflectAnonymousProcess() {
 var v struct { Item interface { UniqueProcessUntyped() } }
 v.Item = nodes.UntypedProcess{}; _ = reflect.DeepEqual(v, v)
}
func TestReflectErrorWithReflectedResult() {
 var v struct { Err error }
 v.Err = &json.UnsupportedValueError{Value: reflect.ValueOf(result{})}
 _ = reflect.DeepEqual(v, v)
}
func TestReflectOpenSafe() { var v api.OpenSafe = nodes.SafeValue{}; _ = reflect.ValueOf(v).Kind() }
func TestReflectOpenProcess() {
 var v api.OpenProcess = nodes.ProcessValue{}; _ = reflect.ValueOf(v).Kind()
}
func TestReflectOpenUnknown() { var v api.OpenUnknown; _ = reflect.ValueOf(v).Kind() }
func TestReflectSealedProcess() {
 _ = reflect.DeepEqual(nodes.ProcessHolder{}, nodes.ProcessHolder{})
}
func TestReflectEmbeddedProcess() {
 _ = reflect.DeepEqual(nodes.WrappedHolder{}, nodes.WrappedHolder{})
}
func TestReflectUnknownDynamic() { _ = reflect.DeepEqual(nodes.AnyHolder{}, nodes.AnyHolder{}) }
func TestReflectKnownReceiver() { v := reflect.ValueOf("x"); _ = v.IsValid() }
func TestReflectDynamicReceiver(v any) { _ = reflect.ValueOf(v).IsValid() }
func TestReflectEscapedReceiver() { v := reflect.ValueOf("x"); fmt.Println(v); _ = v.IsValid() }
func TestReflectMutatedReceiver() {
 v := reflect.ValueOf("x"); v = reflect.ValueOf(read); _ = v.IsValid()
}
func TestReflectRecursiveVisitor() {
 var walk func(reflect.Value)
 walk = func(v reflect.Value) {
  if v.IsValid() && v.Kind() == reflect.Pointer { next := v.Elem(); walk(next) }
 }
 walk(reflect.ValueOf(&nodes.SafeValue{}))
}
func TestReflectRecursiveDynamic(v any) {
 var walk func(reflect.Value)
 walk = func(value reflect.Value) { if value.IsValid() { walk(value.Elem()) } }
 walk(reflect.ValueOf(v))
}
func TestReflectRecursiveCallback() {
 var walk func(reflect.Value)
 walk = func(value reflect.Value) { fmt.Println(value); if value.IsValid() { walk(value.Elem()) } }
 walk(reflect.ValueOf(&nodes.SafeValue{}))
}
func TestReflectRecursiveMutation() {
 var walk func(reflect.Value)
 walk = func(value reflect.Value) {
  value = reflect.ValueOf(&result{}); if value.IsValid() { walk(value.Elem()) }
 }
 walk(reflect.ValueOf(&nodes.SafeValue{}))
}
func TestReflectMultipleParameters() {
 var walk func(reflect.Value, reflect.Value)
 walk = func(a, b reflect.Value) { if a.IsValid() { walk(b, a) } }
 walk(reflect.ValueOf(&nodes.SafeValue{}), reflect.ValueOf(&nodes.SafeValue{}))
}
func fixtureReviewedWalker(root any) { v := reflect.ValueOf(root); _ = v.Kind() }
func TestReviewedWalkerSafe() { fixtureReviewedWalker(nodes.SafeValue{}) }
func TestReviewedWalkerAny(value any) { fixtureReviewedWalker(value) }
func TestReviewedWalkerProcess() { fixtureReviewedWalker(result{}) }
func TestReflectDecodedJSON() {
 var value any; _ = json.Unmarshal([]byte("{}"), &value); _ = reflect.DeepEqual(value, value)
}
func TestReflectDecodedJSONMixed() {
 var value any; _ = json.Unmarshal([]byte("{}"), &value); value = result{}
 _ = reflect.DeepEqual(value, value)
}
func TestReflectDecodedJSONInitialProject() {
 var value any = &result{}; _ = json.Unmarshal([]byte("{}"), &value)
 _ = reflect.DeepEqual(value, value)
}
func TestReflectDecodedJSONEscaped() {
 var value any; _ = json.Unmarshal([]byte("{}"), &value); fmt.Println(value)
 _ = reflect.DeepEqual(value, value)
}
func TestProgramPath() { cmd := exec.Command(os.Args[0]); _ = cmd.Run() }
func TestProgramPathLocal() {
 p := os.Args[0]; cmd := exec.CommandContext(context.Background(), p); _ = cmd.Run()
}
func TestProgramPathChildArgs() {
 p := os.Args[0]; argv := []string{p, "child"}
 _, _ = os.StartProcess("child", argv, &os.ProcAttr{})
}
func TestProgramPathCmdPath() { cmd := &exec.Cmd{}; cmd.Path = os.Args[0]; _ = cmd.Run() }
func TestProgramPathCmdArgs() { cmd := &exec.Cmd{}; cmd.Args = []string{os.Args[0]}; _ = cmd.Run() }
func TestProgramPathCmdIndex() {
 cmd := &exec.Cmd{Args: []string{"child"}}; cmd.Args[0] = os.Args[0]; _ = cmd.Run()
}
func TestProgramPathSyscall() { _ = syscall.Exec(os.Args[0], nil, nil) }
func makeSafeCommand() *exec.Cmd { return exec.Command(os.Args[0]) }
func TestProgramPathReturnedCommand() { cmd := makeSafeCommand(); _ = cmd.Run() }
func makeObservedCommand() *exec.Cmd { return exec.Command(os.Args[0]) }
func TestProgramPathReturnedLeak() { cmd := makeObservedCommand(); fmt.Println(cmd.Path) }
func TestProgramPathDiscard() { _ = os.Args[0] }
func TestProgramPathPrint() { fmt.Println(os.Args[0]) }
func TestProgramPathCompare() { _ = os.Args[0] == "child" }
func TestProgramPathDerived() { _ = "prefix" + os.Args[0] }
func TestProgramPathCommandString() { _ = exec.Command(os.Args[0]).String() }
func TestProgramPathCommandRead() { cmd := exec.Command(os.Args[0]); fmt.Println(cmd.Path) }
func TestProgramPathLocalLeak() { p := os.Args[0]; fmt.Println(p); _ = exec.Command(p) }
func TestProgramArgument() { _ = os.Args[1] }
func TestSelfChildArgs(t *testing.T) {
 if os.Getenv("SELF_ARGS") == "1" {
  if len(os.Args) < 3 || os.Args[len(os.Args)-2] != "--" { t.Fatal("bad args") }
  _ = os.Args[len(os.Args)-1]; return
 }
 cmd := exec.Command(os.Args[0], "-test.run=^TestSelfChildArgs$", "--", "data")
 cmd.Env = append(os.Environ(), "SELF_ARGS=1"); _ = cmd.Run()
}
func selfFactory(args ...string) *exec.Cmd { return exec.Command(os.Args[0], args...) }
func TestSelfChildFactory(t *testing.T) {
 if os.Getenv("SELF_FACTORY") == "1" {
  if len(os.Args) < 3 || os.Args[len(os.Args)-2] != "--" { t.Fatal("bad args") }
  _ = os.Args[len(os.Args)-1]; return
 }
 cmd := selfFactory("-test.run=^TestSelfChildFactory$", "--", "data")
 cmd.Env = append(os.Environ(), "SELF_FACTORY=1"); _ = cmd.Run()
}
func TestSelfChildUnsafe(t *testing.T) {
 if os.Getenv("SELF_UNSAFE") == "1" {
  if len(os.Args) < 3 || os.Args[len(os.Args)-2] != "--" { t.Fatal("bad args") }
  _ = os.Args[1]; return
 }
 cmd := exec.Command(os.Args[0], "-test.run=^TestSelfChildUnsafe$", "--", "data")
 cmd.Env = append(os.Environ(), "SELF_UNSAFE=1"); _ = cmd.Run()
}
func TestSelfChildWrongMarker(t *testing.T) {
 if os.Getenv("SELF_WRONG") == "1" {
  if len(os.Args) < 3 || os.Args[len(os.Args)-2] != "--" { t.Fatal("bad args") }
  _ = os.Args[len(os.Args)-1]; return
 }
 cmd := exec.Command(os.Args[0], "-test.run=^TestSelfChildWrongMarker$", "--", "data")
 cmd.Env = append(os.Environ(), "SOME_OTHER_MARKER=1"); _ = cmd.Run()
}
func TestSelfChildWrite(t *testing.T) {
 if os.Getenv("SELF_WRITE") == "1" {
  if len(os.Args) < 3 || os.Args[len(os.Args)-2] != "--" { t.Fatal("bad args") }
  (os.Args[len(os.Args)-1]) = "changed"; return
 }
 cmd := exec.Command(os.Args[0], "-test.run=^TestSelfChildWrite$", "--", "data")
 cmd.Env = append(os.Environ(), "SELF_WRITE=1"); _ = cmd.Run()
}
func rewriteFactory(args ...string) *exec.Cmd {
 args = []string{"--", os.Getenv("TETRA_TEST_ENTRY_LEDGER")}
 return exec.Command(os.Args[0], args...)
}
func TestSelfChildRewritten(t *testing.T) {
 if os.Getenv("SELF_REWRITTEN") == "1" {
  if len(os.Args) < 3 || os.Args[len(os.Args)-2] != "--" { t.Fatal("bad args") }
  _ = os.Args[len(os.Args)-1]; return
 }
 cmd := rewriteFactory("-test.run=^TestSelfChildRewritten$", "--", "data")
 cmd.Env = append(os.Environ(), "SELF_REWRITTEN=1"); _ = cmd.Run()
}
func TestProgramPathWrite() { os.Args[0] = "changed" }
func TestParenthesizedProgramPathWrite() { (os.Args[0]) = "changed" }
func TestParenthesizedProgramPathAddress() { _ = &(os.Args[0]) }
func TestLocalFlagSet() {
 fs := flag.NewFlagSet("fixture", flag.ContinueOnError)
 if err := fs.Parse([]string{"one"}); err == flag.ErrHelp { return }
}
func useFlagSet(fs *flag.FlagSet) { fs.Visit(func(v *flag.Flag) { _ = v.Name }) }
func TestLocalFlagSetParameter() {
 fs := flag.NewFlagSet("fixture", flag.ContinueOnError); useFlagSet(fs)
}
func TestGlobalFlagSetParameter() { useFlagSet(flag.CommandLine) }
func TestImportedFlagSetParameter() { useFlagSet(api.Flags()) }
func TestGlobalFlagSet() { flag.Parse() }
func TestFlagSetProcessArguments() {
 fs := flag.NewFlagSet("fixture", flag.ContinueOnError); _ = fs.Parse(os.Args[1:])
}
func TestUnsafeSize() { _ = unsafe.Sizeof(1) }
func TestEnvironmentField() { _ = &os.ProcAttr{Env: os.Environ()} }
func TestEnvironmentSyscall() { _ = &syscall.ProcAttr{Env: os.Environ()} }
func TestEnvironmentLiteralStart() {
 _, _ = os.StartProcess("x", nil, &os.ProcAttr{Env: os.Environ()})
}
func start(attr *os.ProcAttr) { _, _ = os.StartProcess("x", nil, attr) }
func forward(attr *os.ProcAttr) { start(attr) }
func observe(attr *os.ProcAttr) { fmt.Println(attr); start(attr) }
func TestEnvironmentHelperStart() { forward(&os.ProcAttr{Env: os.Environ()}) }
func TestEnvironmentHelperLeak() { observe(&os.ProcAttr{Env: os.Environ()}) }
func TestEnvironmentLiteralPrint() { fmt.Println(os.ProcAttr{Env: os.Environ()}) }
func TestEnvironmentAttributeRead() {
 attr := &os.ProcAttr{Env: os.Environ()}; fmt.Println(attr.Env)
}
func TestEnvironmentLocal() {
 e := os.Environ(); e = append(e, "X=1"); cmd := &exec.Cmd{}; cmd.Env = e
}
func TestEnvironmentFilter() {
 var entries []string
 for _, item := range os.Environ() {
  if strings.HasPrefix(item, "SKIP=") { continue }
  entries = append(entries, item)
 }
 cmd := &exec.Cmd{}; cmd.Env = entries
}
func TestEnvironmentPrint() { fmt.Println(os.Environ()) }
func TestEnvironmentCompare() { _ = len(os.Environ()) == 0 }
func TestEnvironmentNoSink() { e := os.Environ(); e = append(e, "X=1") }
func TestEnvironmentFieldRead() { cmd := &exec.Cmd{}; cmd.Env = os.Environ(); fmt.Println(cmd.Env) }
func TestEnvironmentReassignedCommand() {
 cmd := &exec.Cmd{}; cmd.Env = os.Environ(); cmd = &exec.Cmd{}
 cmd.Env = os.Environ(); _ = cmd.Run()
}
func TestEnvironmentReassignedLeak() {
 cmd := &exec.Cmd{}; cmd.Env = os.Environ(); fmt.Println(cmd.Env); cmd = &exec.Cmd{}; _ = cmd.Run()
}
func TestEnvironmentEscapes() { e := os.Environ(); fmt.Println(e); _ = &os.ProcAttr{Env:e} }
func TestEnvironmentFilterLeak() {
 var entries []string
 for _, item := range os.Environ() { fmt.Println(item); entries = append(entries, item) }
 _ = &os.ProcAttr{Env:entries}
}
func childEnvironment(entries []string) {
 cmd := &exec.Cmd{}; cmd.Env = entries; _ = cmd.Run()
}
func returnedEnvironment() []string { entries := os.Environ(); return entries }
func TestEnvironmentReturned() { childEnvironment(returnedEnvironment()) }
func sharedEnvironment() []string { return os.Environ() }
func observeSharedEnvironment() { fmt.Println(sharedEnvironment()) }
func TestEnvironmentReturnedWithOtherObserver() { childEnvironment(sharedEnvironment()) }
func childEnvironmentLeak(entries []string) { fmt.Println(entries); childEnvironment(entries) }
func leakedEnvironment() []string { return os.Environ() }
func TestEnvironmentReturnedHelperLeak() { childEnvironmentLeak(leakedEnvironment()) }
`
	apiDir := filepath.Join(root, "compiler", "exampleapi")
	otherDir := filepath.Join(root, "compiler", "another")
	nodesDir := filepath.Join(root, "compiler", "internal", "nodes")
	if err := os.MkdirAll(apiDir, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(otherDir, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(nodesDir, 0o700); err != nil {
		t.Fatal(err)
	}
	for name, data := range map[string]string{
		filepath.Join(root, "go.mod"):    "module tetra_language\n\ngo 1.26\n",
		filepath.Join(dir, "example.go"): source,
		filepath.Join(apiDir, "api.go"): `package exampleapi
import ("flag"; "tetra_language/compiler/another")
type result struct { CacheHits int }
func Read() { var r result; _ = r.CacheHits }
func Flags() *flag.FlagSet { return flag.CommandLine }
func Make() func() { return func() { another.Read() } }
type Provider struct{}
func (Provider) Pop() { another.Read() }
type Arg struct{}
type Cross interface { Match(Arg) int }
type OpenSafe interface { UniqueSafeFixture(Arg) }
type OpenProcess interface { UniqueProcessFixture(Arg) }
type OpenUnknown interface { String() string }
`,
		filepath.Join(otherDir, "other.go"): `package another
type result struct { CacheHits int }
func Read() { var r result; _ = r.CacheHits }
`,
		filepath.Join(nodesDir, "nodes.go"): `package nodes
import api "tetra_language/compiler/exampleapi"
type CrossValue struct { CacheHits int }
func (v *CrossValue) Match(arg api.Arg) int { return v.CacheHits }
type SafeValue struct { Text string }
func (SafeValue) UniqueSafeFixture(api.Arg) {}
type UntypedSafe struct { Text string }
func (UntypedSafe) UniqueUntyped() {}
type UntypedProcess struct { CacheHits int }
func (UntypedProcess) UniqueProcessUntyped() {}
type ProcessValue struct { CacheHits int }
func (ProcessValue) UniqueProcessFixture(api.Arg) {}
type Safe interface { safe() }
type safeValue struct { Text string }
func (*safeValue) safe() {}
type Holder struct { Value Safe }
type Process interface { process() }
type processValue struct { CacheHits int }
func (*processValue) process() {}
type ProcessHolder struct { Value Process }
type Wrapped interface { wrapped() }
type wrappedValue struct { Name string }
func (*wrappedValue) wrapped() {}
type embedded struct { Wrapped; CacheHits int }
type WrappedHolder struct { Value Wrapped }
type AnyHolder struct { Value any }
`,
	} {
		if err := os.WriteFile(name, []byte(data), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	cmd := exec.Command("go", "list", "-p=1", "-deps", "-export", "-json", ".")
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), "GOWORK=off")
	raw, err := cmd.Output()
	if err != nil {
		if exit, ok := err.(*exec.ExitError); ok {
			t.Fatalf("list fixture: %v: %s", err, exit.Stderr)
		}
		t.Fatal(err)
	}
	decoder := json.NewDecoder(bytes.NewReader(raw))
	var metadata bytes.Buffer
	encoder := json.NewEncoder(&metadata)
	for {
		var pkg listedPackage
		if err := decoder.Decode(&pkg); err == io.EOF {
			break
		} else if err != nil {
			t.Fatal(err)
		}
		if pkg.Dir == dir {
			pkg.ForTest = pkg.ImportPath
			pkg.ImportPath += " [fixture.test]"
		}
		if err := encoder.Encode(pkg); err != nil {
			t.Fatal(err)
		}
	}
	scan, err := NewTypedProcessClassifier(root, metadata.Bytes())
	if err != nil {
		t.Fatal(err)
	}
	var fixture *typedPackage
	for _, meta := range scan.packages {
		if meta.ForTest != "" && meta.Dir == dir {
			fixture, err = scan.check(meta)
			if err != nil {
				t.Fatal(err)
			}
			break
		}
	}
	if fixture == nil || fixture.functions["fixtureReviewedWalker"] == nil {
		t.Fatal("reviewed walker fixture is missing")
	}
	key := "tetra_language/compiler/tests/example.fixtureReviewedWalker"
	reviewedReflectionWalkers[key] = reviewedReflectionWalker{
		digest: sourceNodeDigest(fixture, fixture.functions["fixtureReviewedWalker"]),
		roots: []string{"tetra_language/compiler/internal/nodes.SafeValue", "any",
			"tetra_language/compiler/tests/example.result"},
	}
	t.Cleanup(func() { delete(reviewedReflectionWalkers, key) })
	for _, tc := range []struct {
		name              string
		complete, process bool
	}{
		{"TestError", true, true},
		{"TestStandardInterface", true, false},
		{"TestFileInfoInterface", true, true},
		{"TestMissingMethod", false, false},
		{"TestHook", true, true},
		{"TestTable", true, true},
		{"TestHarmlessTable", true, false},
		{"TestFactoryValue", true, true},
		{"TestImportedMethod", true, true},
		{"TestNamedParameterMethod", true, true},
		{"TestParameter", true, true},
		{"TestField", true, true},
		{"TestImportedFunctionValue", true, true},
		{"TestReflect", false, false},
		{"TestReflectFunctionPointer", true, false},
		{"TestReflectResultPointer", false, false},
		{"TestReflectFunctionEscape", false, false},
		{"TestReflectSealed", true, false},
		{"TestReflectAnonymousClosed", true, false},
		{"TestReflectAnonymousProcess", false, false},
		{"TestReflectErrorWithReflectedResult", false, true},
		{"TestReflectOpenSafe", true, false},
		{"TestReflectOpenProcess", false, false},
		{"TestReflectOpenUnknown", false, false},
		{"TestReflectSealedProcess", false, false},
		{"TestReflectEmbeddedProcess", false, false},
		{"TestReflectUnknownDynamic", false, false},
		{"TestReflectKnownReceiver", true, false},
		{"TestReflectDynamicReceiver", false, false},
		{"TestReflectEscapedReceiver", false, false},
		{"TestReflectMutatedReceiver", false, false},
		{"TestReflectRecursiveVisitor", true, false},
		{"TestReflectRecursiveDynamic", false, false},
		{"TestReflectRecursiveCallback", false, false},
		{"TestReflectRecursiveMutation", false, true},
		{"TestReflectMultipleParameters", false, false},
		{"TestReviewedWalkerSafe", true, false},
		{"TestReviewedWalkerAny", false, false},
		{"TestReviewedWalkerProcess", false, false},
		{"TestReflectDecodedJSON", true, false},
		{"TestReflectDecodedJSONMixed", false, false},
		{"TestReflectDecodedJSONInitialProject", false, false},
		{"TestReflectDecodedJSONEscaped", false, false},
		{"TestProgramPath", true, false},
		{"TestProgramPathLocal", true, false},
		{"TestProgramPathChildArgs", true, false},
		{"TestProgramPathCmdPath", true, false},
		{"TestProgramPathCmdArgs", true, false},
		{"TestProgramPathCmdIndex", true, false},
		{"TestProgramPathSyscall", true, false},
		{"TestProgramPathReturnedCommand", true, false},
		{"TestProgramPathReturnedLeak", false, false},
		{"TestProgramPathDiscard", false, false},
		{"TestProgramPathPrint", false, false},
		{"TestProgramPathCompare", false, false},
		{"TestProgramPathDerived", false, false},
		{"TestProgramPathCommandString", false, false},
		{"TestProgramPathCommandRead", false, false},
		{"TestProgramPathLocalLeak", false, false},
		{"TestProgramArgument", false, false},
		{"TestSelfChildArgs", true, false},
		{"TestSelfChildFactory", true, false},
		{"TestSelfChildUnsafe", false, false},
		{"TestSelfChildWrongMarker", false, false},
		{"TestSelfChildWrite", false, false},
		{"TestSelfChildRewritten", false, false},
		{"TestProgramPathWrite", false, false},
		{"TestParenthesizedProgramPathWrite", false, false},
		{"TestParenthesizedProgramPathAddress", false, false},
		{"TestLocalFlagSet", true, false},
		{"TestLocalFlagSetParameter", true, false},
		{"TestGlobalFlagSetParameter", false, false},
		{"TestImportedFlagSetParameter", false, false},
		{"TestGlobalFlagSet", false, false},
		{"TestFlagSetProcessArguments", false, false},
		{"TestUnsafeSize", true, false},
		{"TestEnvironmentField", true, false},
		{"TestEnvironmentSyscall", true, false},
		{"TestEnvironmentLiteralStart", true, false},
		{"TestEnvironmentHelperStart", true, false},
		{"TestEnvironmentHelperLeak", false, false},
		{"TestEnvironmentLiteralPrint", false, false},
		{"TestEnvironmentAttributeRead", false, false},
		{"TestEnvironmentLocal", true, false},
		{"TestEnvironmentFilter", true, false},
		{"TestEnvironmentPrint", false, false},
		{"TestEnvironmentCompare", false, false},
		{"TestEnvironmentNoSink", false, false},
		{"TestEnvironmentFieldRead", false, false},
		{"TestEnvironmentReassignedCommand", true, false},
		{"TestEnvironmentReassignedLeak", false, false},
		{"TestEnvironmentEscapes", false, false},
		{"TestEnvironmentFilterLeak", false, false},
		{"TestEnvironmentReturned", true, false},
		{"TestEnvironmentReturnedWithOtherObserver", false, false},
		{"TestEnvironmentReturnedHelperLeak", false, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got := scan.Classify("./compiler/tests/example/" + tc.name)
			if got.Complete != tc.complete || got.ProcessBehavior != tc.process {
				t.Fatalf("classification = %+v", got)
			}
		})
	}
	changed := strings.Replace(source, "func fixtureReviewedWalker(root any) {",
		"func fixtureReviewedWalker(root any) { /* edited */", 1)
	if changed == source {
		t.Fatal("walker edit was not applied")
	}
	if err := os.WriteFile(filepath.Join(dir, "example.go"), []byte(changed), 0o600); err != nil {
		t.Fatal(err)
	}
	edited, err := NewTypedProcessClassifier(root, metadata.Bytes())
	if err != nil {
		t.Fatal(err)
	}
	if got := edited.Classify("./compiler/tests/example/TestReviewedWalkerSafe"); got.Complete {
		t.Fatalf("edited walker was classified: %+v", got)
	}
}
