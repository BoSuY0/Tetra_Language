package semantics

import (
	"bytes"
	"fmt"
	"io/fs"
	"math/rand"
	"os"
	"path/filepath"
	"reflect"
	"strconv"
	"strings"
	"testing"

	"tetra_language/compiler/frontend/module"
	"tetra_language/compiler/frontend/syntax"
)

// ownedStringConcatReferenceV15 is the operand pass in its plainest form. It
// enters every exported field of every node, keeps the entered addresses in a
// map, and reads the mutable captures of a function when it enters it. The
// pass under test must leave every syntax tree exactly as this one does.
type ownedStringConcatReferenceV15 struct {
	seen            map[uintptr]bool
	returnsString   bool
	mutableCaptures map[string]bool
	counts          *ownedStringConcatReferenceCountsV15
}

// ownedStringConcatReferenceCountsV15 says what the reference pass decided,
// so a test can tell that its inputs reached each decision.
type ownedStringConcatReferenceCountsV15 struct {
	hoisted         int
	captureRefusals int
	mentionRefusals int
	nestedFunctions int
}

func prepareOwnedStringConcatOperandsReferenceV15(
	world *module.World,
) ownedStringConcatReferenceCountsV15 {
	var counts ownedStringConcatReferenceCountsV15
	if world == nil {
		return counts
	}
	for _, file := range world.Files {
		if file == nil {
			continue
		}
		pass := &ownedStringConcatReferenceV15{seen: map[uintptr]bool{}, counts: &counts}
		for _, fn := range file.Funcs {
			pass.visit(reflect.ValueOf(fn))
		}
		for _, impl := range file.Impls {
			pass.visit(reflect.ValueOf(impl))
		}
		for _, ext := range file.Extensions {
			pass.visit(reflect.ValueOf(ext))
		}
		for _, actor := range file.Actors {
			pass.visit(reflect.ValueOf(actor))
		}
		for _, test := range file.Tests {
			pass.visit(reflect.ValueOf(test))
		}
	}
	return counts
}

func (s *ownedStringConcatReferenceV15) visit(value reflect.Value) {
	switch value.Kind() {
	case reflect.Interface:
		if !value.IsNil() {
			s.visit(value.Elem())
		}
	case reflect.Pointer:
		if value.IsNil() {
			return
		}
		if s.seen[value.Pointer()] {
			return
		}
		s.seen[value.Pointer()] = true
		s.visit(value.Elem())
	case reflect.Struct:
		if value.Type() == reflect.TypeOf(frontend.FuncDecl{}) {
			s.visitFunc(value)
			return
		}
		s.visitFields(value)
	case reflect.Slice:
		for i := 0; i < value.Len(); i++ {
			s.visit(value.Index(i))
		}
		if value.Type() == reflect.TypeOf([]frontend.Stmt(nil)) && value.CanSet() {
			value.Set(reflect.ValueOf(s.split(value.Interface().([]frontend.Stmt))))
		}
	}
}

func (s *ownedStringConcatReferenceV15) visitFields(value reflect.Value) {
	for i := 0; i < value.NumField(); i++ {
		if value.Type().Field(i).IsExported() {
			s.visit(value.Field(i))
		}
	}
}

func (s *ownedStringConcatReferenceV15) visitFunc(value reflect.Value) {
	decl, ok := value.Addr().Interface().(*frontend.FuncDecl)
	if !ok || decl == nil {
		return
	}
	if s.mutableCaptures != nil {
		s.counts.nestedFunctions++
	}
	savedReturns, savedCaptures := s.returnsString, s.mutableCaptures
	s.returnsString = ownedStringConcatTypeV15(decl.ReturnType)
	s.mutableCaptures = map[string]bool{}
	collectMutableCapturesReferenceV15(
		reflect.ValueOf(decl.Body), s.mutableCaptures, map[uintptr]bool{},
	)
	s.visitFields(value)
	s.returnsString, s.mutableCaptures = savedReturns, savedCaptures
}

func collectMutableCapturesReferenceV15(
	value reflect.Value, out map[string]bool, seen map[uintptr]bool,
) {
	switch value.Kind() {
	case reflect.Interface:
		if !value.IsNil() {
			collectMutableCapturesReferenceV15(value.Elem(), out, seen)
		}
	case reflect.Pointer:
		if value.IsNil() || seen[value.Pointer()] {
			return
		}
		seen[value.Pointer()] = true
		collectMutableCapturesReferenceV15(value.Elem(), out, seen)
	case reflect.Struct:
		if capture, ok := value.Interface().(frontend.ClosureCapture); ok {
			if capture.Mutable {
				out[capture.Name] = true
			}
			return
		}
		for i := 0; i < value.NumField(); i++ {
			if value.Type().Field(i).IsExported() {
				collectMutableCapturesReferenceV15(value.Field(i), out, seen)
			}
		}
	case reflect.Slice:
		for i := 0; i < value.Len(); i++ {
			collectMutableCapturesReferenceV15(value.Index(i), out, seen)
		}
	}
}

func (s *ownedStringConcatReferenceV15) split(body []frontend.Stmt) []frontend.Stmt {
	var out []frontend.Stmt
	changed := false
	for _, raw := range body {
		lets := s.hoist(raw)
		changed = changed || len(lets) != 0
		out = append(out, lets...)
		out = append(out, raw)
	}
	if !changed {
		return body
	}
	return out
}

func (s *ownedStringConcatReferenceV15) hoist(stmt frontend.Stmt) []frontend.Stmt {
	var root *frontend.BinaryExpr
	switch typed := stmt.(type) {
	case *frontend.LetStmt:
		if typed.Const || !ownedStringConcatTypeV15(typed.Type) {
			return nil
		}
		root, _ = typed.Value.(*frontend.BinaryExpr)
	case *frontend.ReturnStmt:
		if !s.returnsString {
			return nil
		}
		root, _ = typed.Value.(*frontend.BinaryExpr)
	}
	if root == nil || root.Op != frontend.TokenPlus || !s.hoistableTree(root) {
		return nil
	}
	var lets []frontend.Stmt
	s.hoistOperands(root, &lets)
	s.counts.hoisted += len(lets)
	return lets
}

func (s *ownedStringConcatReferenceV15) hoistableTree(root *frontend.BinaryExpr) bool {
	leaves := map[string]bool{}
	var calls []*frontend.CallExpr
	var walk func(frontend.Expr, bool)
	nested, repeated := false, false
	walk = func(expr frontend.Expr, top bool) {
		switch typed := expr.(type) {
		case *frontend.BinaryExpr:
			if typed.Op == frontend.TokenPlus {
				if !top {
					nested = true
				}
				walk(typed.Left, false)
				walk(typed.Right, false)
			}
		case *frontend.IdentExpr:
			if leaves[typed.Name] {
				repeated = true
			}
			leaves[typed.Name] = true
		case *frontend.CallExpr:
			calls = append(calls, typed)
		}
	}
	walk(root, true)
	if len(calls) == 0 && !nested || repeated {
		return false
	}
	for name := range leaves {
		if s.mutableCaptures[name] {
			s.counts.captureRefusals++
			return false
		}
	}
	for _, call := range calls {
		if ownedStringConcatMentionsAnyReferenceV15(
			reflect.ValueOf(call), leaves, map[uintptr]bool{},
		) {
			s.counts.mentionRefusals++
			return false
		}
	}
	return true
}

func ownedStringConcatMentionsAnyReferenceV15(
	value reflect.Value, names map[string]bool, seen map[uintptr]bool,
) bool {
	switch value.Kind() {
	case reflect.Interface:
		return !value.IsNil() && ownedStringConcatMentionsAnyReferenceV15(value.Elem(), names, seen)
	case reflect.Pointer:
		if value.IsNil() || seen[value.Pointer()] {
			return false
		}
		seen[value.Pointer()] = true
		return ownedStringConcatMentionsAnyReferenceV15(value.Elem(), names, seen)
	case reflect.Struct:
		switch typed := value.Interface().(type) {
		case frontend.IdentExpr:
			return names[typed.Name]
		case frontend.ClosureCapture:
			return names[typed.Name]
		}
		for i := 0; i < value.NumField(); i++ {
			if value.Type().Field(i).IsExported() &&
				ownedStringConcatMentionsAnyReferenceV15(value.Field(i), names, seen) {
				return true
			}
		}
	case reflect.Slice:
		for i := 0; i < value.Len(); i++ {
			if ownedStringConcatMentionsAnyReferenceV15(value.Index(i), names, seen) {
				return true
			}
		}
	}
	return false
}

func (s *ownedStringConcatReferenceV15) hoistOperands(
	node *frontend.BinaryExpr, lets *[]frontend.Stmt,
) {
	node.Left = s.hoistOperand(node.Left, lets)
	node.Right = s.hoistOperand(node.Right, lets)
}

func (s *ownedStringConcatReferenceV15) hoistOperand(
	expr frontend.Expr, lets *[]frontend.Stmt,
) frontend.Expr {
	switch typed := expr.(type) {
	case *frontend.BinaryExpr:
		if typed.Op != frontend.TokenPlus {
			return expr
		}
		s.hoistOperands(typed, lets)
	case *frontend.CallExpr:
	default:
		return expr
	}
	at := expr.Pos()
	name := "__tetra_concat_v15_" + strconv.Itoa(at.Line) + "_" + strconv.Itoa(at.Col)
	*lets = append(*lets, &frontend.LetStmt{
		At:    at,
		Name:  name,
		Type:  frontend.TypeRef{At: at, Kind: frontend.TypeRefNamed, Name: "str"},
		Value: expr,
	})
	return &frontend.IdentExpr{At: at, Name: name}
}

// ownedStringConcatSameTreeV15 compares two syntax trees value by value and
// requires that they share nodes in the same places: an address met again on
// one side must be met again on the other, at the matching address.
type ownedStringConcatSameTreeV15 struct {
	leftToRight map[ownedStringConcatNodeKeyV15]uintptr
	rightToLeft map[ownedStringConcatNodeKeyV15]uintptr
}

// ownedStringConcatNodeKeyV15 names a node. A struct and its first field
// share an address, so the type is part of the name.
type ownedStringConcatNodeKeyV15 struct {
	nodeType reflect.Type
	address  uintptr
}

func ownedStringConcatSameTreesV15(left, right any) error {
	same := &ownedStringConcatSameTreeV15{
		leftToRight: map[ownedStringConcatNodeKeyV15]uintptr{},
		rightToLeft: map[ownedStringConcatNodeKeyV15]uintptr{},
	}
	return same.compare(reflect.ValueOf(left), reflect.ValueOf(right), "tree")
}

func (c *ownedStringConcatSameTreeV15) compare(left, right reflect.Value, path string) error {
	if left.IsValid() != right.IsValid() {
		return fmt.Errorf("%s: one side holds no value", path)
	}
	if !left.IsValid() {
		return nil
	}
	if left.Type() != right.Type() {
		return fmt.Errorf("%s: %s against %s", path, left.Type(), right.Type())
	}
	switch left.Kind() {
	case reflect.Interface:
		if left.IsNil() != right.IsNil() {
			return fmt.Errorf("%s: nil on one side only", path)
		}
		return c.compare(left.Elem(), right.Elem(), path)
	case reflect.Pointer:
		if left.IsNil() != right.IsNil() {
			return fmt.Errorf("%s: nil on one side only", path)
		}
		if left.IsNil() {
			return nil
		}
		leftKey := ownedStringConcatNodeKeyV15{left.Type(), left.Pointer()}
		rightKey := ownedStringConcatNodeKeyV15{right.Type(), right.Pointer()}
		partner, leftMet := c.leftToRight[leftKey]
		back, rightMet := c.rightToLeft[rightKey]
		if leftMet != rightMet ||
			leftMet && (partner != right.Pointer() || back != left.Pointer()) {
			return fmt.Errorf("%s: the two trees share nodes differently", path)
		}
		if leftMet {
			return nil
		}
		c.leftToRight[leftKey], c.rightToLeft[rightKey] = right.Pointer(), left.Pointer()
		return c.compare(left.Elem(), right.Elem(), path)
	case reflect.Struct:
		for i := 0; i < left.NumField(); i++ {
			name := left.Type().Field(i).Name
			if err := c.compare(left.Field(i), right.Field(i), path+"."+name); err != nil {
				return err
			}
		}
		return nil
	case reflect.Slice:
		if left.IsNil() != right.IsNil() || left.Len() != right.Len() {
			return fmt.Errorf("%s: %d elements (nil: %v) against %d (nil: %v)",
				path, left.Len(), left.IsNil(), right.Len(), right.IsNil())
		}
		if left.Type().Elem().Kind() == reflect.Uint8 {
			if !bytes.Equal(left.Bytes(), right.Bytes()) {
				return fmt.Errorf("%s: bytes differ", path)
			}
			return nil
		}
		fallthrough
	case reflect.Array:
		for i := 0; i < left.Len(); i++ {
			at := path + "[" + strconv.Itoa(i) + "]"
			if err := c.compare(left.Index(i), right.Index(i), at); err != nil {
				return err
			}
		}
		return nil
	case reflect.String:
		if left.String() != right.String() {
			return fmt.Errorf("%s: %q against %q", path, left.String(), right.String())
		}
		return nil
	case reflect.Bool:
		if left.Bool() != right.Bool() {
			return fmt.Errorf("%s: %v against %v", path, left.Bool(), right.Bool())
		}
		return nil
	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64:
		if left.Int() != right.Int() {
			return fmt.Errorf("%s: %d against %d", path, left.Int(), right.Int())
		}
		return nil
	case reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64:
		if left.Uint() != right.Uint() {
			return fmt.Errorf("%s: %d against %d", path, left.Uint(), right.Uint())
		}
		return nil
	case reflect.Float32, reflect.Float64:
		if left.Float() != right.Float() {
			return fmt.Errorf("%s: %v against %v", path, left.Float(), right.Float())
		}
		return nil
	}
	return fmt.Errorf("%s: no comparison for kind %s", path, left.Kind())
}

// ownedStringConcatClosuresV15 lists the closures of a file in the order a
// walk over its exported fields meets them.
func ownedStringConcatClosuresV15(file *frontend.FileAST) []*frontend.ClosureExpr {
	var closures []*frontend.ClosureExpr
	seen := map[ownedStringConcatNodeKeyV15]bool{}
	var walk func(reflect.Value)
	walk = func(value reflect.Value) {
		switch value.Kind() {
		case reflect.Interface:
			if !value.IsNil() {
				walk(value.Elem())
			}
		case reflect.Pointer:
			key := ownedStringConcatNodeKeyV15{value.Type(), value.Pointer()}
			if value.IsNil() || seen[key] {
				return
			}
			seen[key] = true
			if closure, ok := value.Interface().(*frontend.ClosureExpr); ok {
				closures = append(closures, closure)
			}
			walk(value.Elem())
		case reflect.Struct:
			for i := 0; i < value.NumField(); i++ {
				if value.Type().Field(i).IsExported() {
					walk(value.Field(i))
				}
			}
		case reflect.Slice:
			for i := 0; i < value.Len(); i++ {
				walk(value.Index(i))
			}
		}
	}
	walk(reflect.ValueOf(file))
	return closures
}

// checkOwnedStringConcatAgainstReferenceV15 parses source twice, lets change
// make the same change to both trees, runs the pass on one and the reference
// on the other, and requires equal trees.
func checkOwnedStringConcatAgainstReferenceV15(
	t *testing.T, name string, source []byte, change func(*frontend.FileAST),
) ownedStringConcatReferenceCountsV15 {
	t.Helper()
	var files [2]*frontend.FileAST
	for i := range files {
		file, err := frontend.ParseFile(source, name)
		if err != nil {
			t.Fatalf("%s: parse: %v\n%s", name, err, source)
		}
		if change != nil {
			change(file)
		}
		files[i] = file
	}
	if err := ownedStringConcatSameTreesV15(files[0], files[1]); err != nil {
		t.Fatalf("%s: the two parses differ before any pass: %v", name, err)
	}
	prepareOwnedStringConcatOperandsV15(&module.World{Files: []*frontend.FileAST{nil, files[0]}})
	counts := prepareOwnedStringConcatOperandsReferenceV15(
		&module.World{Files: []*frontend.FileAST{nil, files[1]}},
	)
	if err := ownedStringConcatSameTreesV15(files[0], files[1]); err != nil {
		t.Fatalf("%s: pass and reference differ: %v\n%s", name, err, source)
	}
	if !reflect.DeepEqual(files[0], files[1]) {
		t.Fatalf("%s: pass and reference trees are not deeply equal\n%s", name, source)
	}
	return counts
}

func (c *ownedStringConcatReferenceCountsV15) add(more ownedStringConcatReferenceCountsV15) {
	c.hoisted += more.hoisted
	c.captureRefusals += more.captureRefusals
	c.mentionRefusals += more.mentionRefusals
	c.nestedFunctions += more.nestedFunctions
}

// Every Tetra source of the library and the examples must come out of the
// pass exactly as it comes out of the reference.
func TestOwnedStringConcatMatchesReferenceOnRepositorySourcesV15(t *testing.T) {
	parsed := 0
	var total ownedStringConcatReferenceCountsV15
	for _, root := range []string{"../../../lib", "../../../examples"} {
		err := filepath.WalkDir(root, func(path string, entry fs.DirEntry, err error) error {
			if err != nil || entry.IsDir() || !strings.HasSuffix(path, ".tetra") {
				return err
			}
			source, err := os.ReadFile(path)
			if err != nil {
				return err
			}
			if _, err := frontend.ParseFile(source, path); err != nil {
				return nil
			}
			parsed++
			total.add(checkOwnedStringConcatAgainstReferenceV15(t, path, source, nil))
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
	}
	t.Logf("%d sources: %+v", parsed, total)
	if parsed < 500 {
		t.Fatalf("only %d sources parsed", parsed)
	}
	if total.nestedFunctions == 0 {
		t.Fatal("no source has a function inside a function")
	}
}

// ownedStringConcatSourceWriterV15 writes random functions full of String `+`
// trees, closures and nested blocks. The pass reads syntax only, so the
// sources need to parse and nothing more.
type ownedStringConcatSourceWriterV15 struct {
	random *rand.Rand
	out    strings.Builder
	next   int
}

var ownedStringConcatSourceNamesV15 = []string{"a", "b", "c", "d", "p", "q", "v"}

func (w *ownedStringConcatSourceWriterV15) name() string {
	return ownedStringConcatSourceNamesV15[w.random.Intn(len(ownedStringConcatSourceNamesV15))]
}

func (w *ownedStringConcatSourceWriterV15) fresh() string {
	w.next++
	return "t" + strconv.Itoa(w.next)
}

func (w *ownedStringConcatSourceWriterV15) operand(depth int) string {
	switch pick := w.random.Intn(12); {
	case pick < 4:
		return w.name()
	case pick < 5:
		return `"s"`
	case pick < 6:
		return "mk()"
	case pick < 7:
		return "id(" + w.name() + ")"
	case pick < 8 && depth > 0:
		return "two(" + w.tree(depth-1) + ", " + w.name() + ")"
	case pick < 9 && depth > 0:
		return "(" + w.tree(depth-1) + ")"
	case pick < 10 && depth > 0:
		return "(" + w.operand(depth-1) + " * " + w.operand(depth-1) + ")"
	case pick < 11 && depth > 0:
		return "run(fn(v: String) -> String = " + w.tree(depth-1) + ")"
	}
	return w.name() + ".copy()"
}

func (w *ownedStringConcatSourceWriterV15) tree(depth int) string {
	text := w.operand(depth)
	for count := w.random.Intn(4); count > 0; count-- {
		text += " + " + w.operand(depth)
	}
	return text
}

func (w *ownedStringConcatSourceWriterV15) block(indent string, depth int) {
	for count := 1 + w.random.Intn(5); count > 0; count-- {
		switch pick := w.random.Intn(12); {
		case pick < 5:
			fmt.Fprintf(&w.out, "%slet %s: String = %s\n", indent, w.fresh(), w.tree(2))
		case pick < 6:
			fmt.Fprintf(&w.out, "%slet %s: Int = 1\n", indent, w.fresh())
		case pick < 7:
			fmt.Fprintf(&w.out, "%sreturn %s\n", indent, w.tree(2))
		case pick < 8 && depth > 0:
			fmt.Fprintf(&w.out, "%sif true:\n", indent)
			w.block(indent+"    ", depth-1)
		case pick < 9 && depth > 0:
			fmt.Fprintf(&w.out, "%swhile false:\n", indent)
			w.block(indent+"    ", depth-1)
		case pick < 11 && depth > 0:
			result := []string{"String", "Int"}[w.random.Intn(2)]
			fmt.Fprintf(&w.out, "%slet %s = fn(v: String) -> %s:\n", indent, w.fresh(), result)
			w.block(indent+"    ", depth-1)
		default:
			fmt.Fprintf(&w.out, "%slet %s: String = %s\n", indent, w.name(), w.tree(1))
		}
	}
}

func ownedStringConcatRandomSourceV15(random *rand.Rand) []byte {
	w := &ownedStringConcatSourceWriterV15{random: random}
	w.out.WriteString("module app.main\n\nfunc mk() -> String:\n    return \"m\"\n")
	for count := 1 + random.Intn(4); count > 0; count-- {
		result := []string{"String", "Int"}[random.Intn(2)]
		fmt.Fprintf(&w.out, "func %s(p: String, q: String) -> %s:\n", w.fresh(), result)
		w.block("    ", 3)
	}
	return []byte(w.out.String())
}

// Random sources reach what repository sources rarely do: trees the pass
// rewrites, trees it refuses for a mutable capture or for a leaf named in a
// moved call, and all of that inside closures inside closures. The parser
// leaves captures empty, so the test fills them in.
func TestOwnedStringConcatMatchesReferenceOnRandomSourcesV15(t *testing.T) {
	var total ownedStringConcatReferenceCountsV15
	for seed := int64(0); seed < 400; seed++ {
		source := ownedStringConcatRandomSourceV15(rand.New(rand.NewSource(seed)))
		captures := func(file *frontend.FileAST) {
			random := rand.New(rand.NewSource(seed))
			for _, closure := range ownedStringConcatClosuresV15(file) {
				for count := random.Intn(3) * int(seed%3); count > 0; count-- {
					name := ownedStringConcatSourceNamesV15[random.Intn(4)]
					closure.Captures = append(closure.Captures, frontend.ClosureCapture{
						At: closure.At, Name: name, Mutable: random.Intn(2) == 0,
					})
				}
			}
		}
		name := "random" + strconv.FormatInt(seed, 10) + ".tetra"
		total.add(checkOwnedStringConcatAgainstReferenceV15(t, name, source, captures))
	}
	t.Logf("%+v", total)
	if total.hoisted < 1000 || total.captureRefusals < 100 || total.mentionRefusals < 100 ||
		total.nestedFunctions < 100 {
		t.Fatalf("random sources reached too little: %+v", total)
	}
}

// A node that two parents share is entered once, and a statement list that
// two functions share is split once for each of them.
func TestOwnedStringConcatMatchesReferenceOnSharedNodesV15(t *testing.T) {
	source := []byte(`module app.main

func mk() -> String:
    return "m"
func first(a: String, b: String) -> String:
    let x: String = a + mk() + b
    let h = fn(v: String) -> String:
        let y: String = v + mk() + "s"
        return y + mk()
    return x + mk()
func second(a: String, b: String) -> Int:
    let z: String = a + (b + mk())
    return 0
func third(a: String) -> String:
    return a + mk() + "t"
`)
	changes := map[string]func(*frontend.FileAST){
		"function listed twice": func(file *frontend.FileAST) {
			file.Funcs = append(file.Funcs, file.Funcs[1], nil, file.Funcs[1])
		},
		"statement in two bodies": func(file *frontend.FileAST) {
			file.Funcs[2].Body = append(file.Funcs[2].Body, file.Funcs[1].Body[0])
			file.Funcs[3].Body = append(
				[]frontend.Stmt{file.Funcs[1].Body[2]}, file.Funcs[3].Body...,
			)
		},
		"statement list in two functions": func(file *frontend.FileAST) {
			file.Funcs[2].Body = file.Funcs[1].Body
			file.Funcs[3].Body = file.Funcs[1].Body[:2]
		},
		"function in itself": func(file *frontend.FileAST) {
			closure := ownedStringConcatClosuresV15(file)[0]
			closure.Decl = file.Funcs[1]
			closure.Captures = []frontend.ClosureCapture{{Name: "b", Mutable: true}}
		},
		"no functions": func(file *frontend.FileAST) { file.Funcs = nil },
	}
	var total ownedStringConcatReferenceCountsV15
	for name, change := range changes {
		counts := checkOwnedStringConcatAgainstReferenceV15(t, name, source, change)
		if name != "no functions" && counts.hoisted == 0 {
			t.Errorf("%s: nothing was rewritten", name)
		}
		total.add(counts)
	}
	if total.captureRefusals == 0 {
		t.Error("no tree was refused for a mutable capture")
	}
	prepareOwnedStringConcatOperandsV15(nil)
	prepareOwnedStringConcatOperandsV15(&module.World{})
}

// A statement list is also the body of a match case, which a slice holds by
// value, and the body of a test, which is inside no function.
func TestOwnedStringConcatMatchesReferenceInCasesAndTestsV15(t *testing.T) {
	source := []byte(`module app.main

enum Kind:
    case one
    case two(String)

func mk() -> String:
    return "m"
func pick(kind: Kind, a: String) -> String:
    match kind:
    case Kind.one:
        let x: String = a + mk() + "s"
        return x + mk()
    case Kind.two(text):
        return text + mk() + a
    return a
test "concat outside a function":
    let a: String = mk()
    let b: String = a + mk() + "t"
    let h = fn(v: String) -> String:
        return v + mk() + "u"
`)
	changes := map[string]func(*frontend.FileAST){
		"cases": func(file *frontend.FileAST) { file.Tests = nil },
		"tests": func(file *frontend.FileAST) { file.Funcs = nil },
		"both":  func(*frontend.FileAST) {},
	}
	// The closure of the test is also a function of the file.
	want := map[string]int{"cases": 7, "tests": 4, "both": 9}
	for name, change := range changes {
		counts := checkOwnedStringConcatAgainstReferenceV15(t, name, source, change)
		if counts.hoisted != want[name] {
			t.Errorf("%s: %d operands named, want %d", name, counts.hoisted, want[name])
		}
	}
}
